package tasks

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/processor"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service/bigquery"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"go.opentelemetry.io/otel"
)

type reconcileService struct {
	pendingOnly                       bool
	ctx                               context.Context
	db                                repository.BackupRepository
	targetPrincipalForProjectProvider impersonate.TargetPrincipalForProjectProvider
	cloudStorageClients               map[string]gcs.CloudStorageClient
	bigQueryClients                   map[string]bigquery.Client
}

func newReconcileService(ctxIn context.Context, provider impersonate.TargetPrincipalForProjectProvider, credentialsProvider secret.SecretProvider) (*reconcileService, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "newReconcileService")
	defer span.End()

	db, err := repository.NewBackupRepository(ctx, credentialsProvider)
	if err != nil {
		return &reconcileService{}, fmt.Errorf("could not instantiate new BackupRepository: %s", err)
	}

	return &reconcileService{db: db, ctx: ctx, targetPrincipalForProjectProvider: provider, cloudStorageClients: make(map[string]gcs.CloudStorageClient), bigQueryClients: make(map[string]bigquery.Client)}, nil
}

func (j *reconcileService) Run(ctxIn context.Context) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*reconcileService).Run")
	defer span.End()

	var backups []*repository.Backup
	var err error
	if j.pendingOnly {
		backups, err = j.db.GetByBackupStatus(ctx, repository.Provisioning)
	} else {
		backups, err = j.db.GetBackups(ctx, repository.BackupFilter{})
	}
	if err != nil {
		glog.Errorf("could not get list of backups: %s", err)
		return
	}
	if len(backups) == 0 {
		return
	}
	glog.Infof("[START] Reconcile backup")
	var failedBackups []string
	var successBackups []string
	for _, candidate := range backups {
		if !canReconcile(candidate) {
			continue
		}
		// Give the original create request time to finish before retrying.
		if j.pendingOnly && time.Since(candidate.CreatedTimestamp) < time.Minute {
			continue
		}
		// Reconciling preceding backups can take a long time. Never use a
		// policy from the initial scan to recreate a sink or set expiration.
		backup, err := j.db.GetBackup(ctx, candidate.ID)
		if err != nil {
			glog.Errorf("could not reload backup %s: %s", candidate.ID, err)
			failedBackups = append(failedBackups, candidate.ID)
			continue
		}
		if !canReconcile(backup) || (j.pendingOnly && backup.Status != repository.Provisioning) {
			continue
		}
		if backup.UsesCloudStorageSink() {
			err = j.syncSinkBucket(ctx, backup)
		} else {
			err = j.syncTableSnapshotExpiration(ctx, backup)
		}
		if err == nil && backup.Status == repository.Provisioning {
			err = j.db.UpdateBackup(ctx, repository.UpdateFields{BackupID: backup.ID, ExpectedStatus: repository.Provisioning, Status: repository.NotStarted})
		}
		if err != nil {
			glog.Errorf("could not sync sink for backup %s: %s", backup.ID, err)
			failedBackups = append(failedBackups, backup.ID)
			continue
		}
		successBackups = append(successBackups, backup.ID)
	}

	// cleanup clients
	for _, cloudStorageClient := range j.cloudStorageClients {
		cloudStorageClient.Close(ctx)
	}

	if len(failedBackups) == 0 {
		logMessage := "[SUCCESS] Synced backups"
		logMessage += strings.Join(successBackups, "|")
		glog.Info(logMessage)
		return
	}

	logMessage := "[FAIL] Reconcile backup:"
	logMessage += strings.Join(failedBackups, "|")
	glog.Info(logMessage)
}

func canReconcile(b *repository.Backup) bool {
	return b != nil && b.Status != repository.ToDelete && b.Status != repository.BackupDeleted && b.DeletedTimestamp.IsZero()
}

func (j *reconcileService) syncTableSnapshotExpiration(ctx context.Context, backup *repository.Backup) error {
	client, exists := j.bigQueryClients[backup.TargetProject]
	if !exists {
		var err error
		client, err = bigquery.NewBigQueryClient(ctx, j.targetPrincipalForProjectProvider, backup.SourceProject, backup.TargetProject)
		if err != nil {
			return fmt.Errorf("could not create bigquery client for backup %s: %w", backup.ID, err)
		}
		if j.bigQueryClients == nil {
			j.bigQueryClients = make(map[string]bigquery.Client)
		}
		j.bigQueryClients[backup.TargetProject] = client
	}

	if backup.Status == repository.Provisioning {
		return processor.EnsureTargetDataset(ctx, client, backup)
	}
	dataset := repository.BuildSnapshotDatasetName(backup.Dataset, backup.ID)
	if err := client.UpdateDatasetTableExpirations(ctx, backup.TargetProject, dataset, backup.SnapshotOptions.LifetimeInDays); err != nil {
		return fmt.Errorf("could not update table expirations for backup %s: %w", backup.ID, err)
	}
	return nil
}

func (j *reconcileService) syncSinkBucket(ctx context.Context, backup *repository.Backup) error {
	cloudStorageClient, err := j.prepareCloudStorageClient(ctx, backup)
	if err != nil {
		return fmt.Errorf("could not create cloud storage client for backup %s: %s", backup.ID, err)
	}

	return processor.EnsureBucketSink(ctx, cloudStorageClient, backup)
}

func (j *reconcileService) prepareCloudStorageClient(ctx context.Context, backup *repository.Backup) (gcs.CloudStorageClient, error) {
	if client, exists := j.cloudStorageClients[backup.TargetProject]; exists {
		return client, nil
	}
	cloudStorageClient, err := gcs.NewCloudStorageClient(ctx, j.targetPrincipalForProjectProvider, backup.TargetProject)
	if err != nil {
		return nil, fmt.Errorf("could not create cloud storage client for backup %s: %s", backup.ID, err)
	}
	j.cloudStorageClients[backup.TargetProject] = cloudStorageClient
	return cloudStorageClient, nil
}
