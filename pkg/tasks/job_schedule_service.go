package tasks

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/processor"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service/bigquery"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"go.opentelemetry.io/otel"
	"google.golang.org/api/googleapi"
)

type jobScheduleService struct {
	scheduleProcessor   processor.ScheduleProcessor
	tokenSourceProvider impersonate.TargetPrincipalForProjectProvider
}

func newJobScheduleService(ctxIn context.Context, tokenSourceProvider impersonate.TargetPrincipalForProjectProvider, credentialsProvider secret.SecretProvider) (*jobScheduleService, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "newJobScheduleService")
	defer span.End()

	scheduleProcessor, err := processor.NewScheduleProcessor(ctx, credentialsProvider)
	if err != nil {
		return &jobScheduleService{}, fmt.Errorf("could not instantiate new ScheduleProcessor: %s", err)
	}

	return &jobScheduleService{
		scheduleProcessor:   scheduleProcessor,
		tokenSourceProvider: tokenSourceProvider,
	}, nil
}

func (j *jobScheduleService) Run(ctxIn context.Context) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*jobScheduleService).Run")
	defer span.End()

	for _, t := range repository.BackupTypes {
		jobs, err := j.scheduleProcessor.GetNextBackupJobs(ctx, t)
		if err != nil {
			glog.Errorf("could not get next backup jobs for backup type %s: %s", t.String(), err)
			return
		}
		if len(jobs) == 0 {
			glog.Infof("No jobs to schedule for type %s", t.String())
			continue
		}
		glog.Infof("Scheduling %d new jobs for type %s", len(jobs), t.String())
		for _, job := range jobs {
			if err := j.scheduleJob(ctx, job); err != nil {
				glog.Warningf("[FAIL] Error scheduling backup job %s: %s", job, err)
			}
		}
	}
}

func (j *jobScheduleService) scheduleJob(ctxIn context.Context, job *repository.Job) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*jobScheduleService).scheduleJob")
	defer span.End()

	// A batch may have waited while other jobs were submitted. Bound the
	// request by the claim and re-read the parent immediately before launching.
	if !job.DispatchUntil.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, job.DispatchUntil.Add(-5*time.Second))
		defer cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	backup, err := j.getBackup(ctx, job.BackupID)
	if err != nil {
		return err
	}
	patch := repository.JobPatch{ID: job.ID, Status: repository.Scheduled, ExpectedStatus: repository.NotScheduled,
		DispatchToken: job.DispatchToken, DispatchGeneration: job.DispatchGeneration, ForeignJobID: job.ForeignJobID}
	if !backup.CanSchedule() || backup.Type != job.Type {
		patch.Status = repository.NotScheduled
		return j.scheduleProcessor.UpdateJob(ctx, patch)
	}
	switch job.Type {
	case repository.BigQuery:
		patch.BigQueryID, err = j.scheduleBigQueryBackupJob(ctx, backup, job)
	case repository.CloudStorage:
		patch.ForeignJobID, err = j.scheduleCloudStorageBackupJob(ctx, backup, job)
	default:
		return &repository.InvalidBackupType{Type: job.Type}
	}
	if err != nil {
		// Ambiguous network/5xx failures must retry the same external execution.
		// Leave the claim to expire instead of losing the job after a lost response.
		var apiErr *googleapi.Error
		if !errors.As(err, &apiErr) || apiErr.Code >= 500 || apiErr.Code == http.StatusRequestTimeout ||
			apiErr.Code == http.StatusConflict || apiErr.Code == http.StatusTooManyRequests {
			return err
		}
		patch.Status = repository.Error
		// BigQuery can reject a submission for quota before returning a job.
		// Only a confirmed quota rejection should wait for the daily reset.
		if job.Type == repository.BigQuery && apiErr.Code == http.StatusForbidden {
			for _, detail := range apiErr.Errors {
				if detail.Reason == "quotaExceeded" {
					patch.Status = repository.FinishedQuotaError
					break
				}
			}
		}
		// If job creation succeeded but Run was denied, retain the remote
		// job ID so later cleanup can still remove it.
		if patch.CloudStorageID == "" {
			patch.ForeignJobID = job.ForeignJobID
		}
	}
	if updateErr := j.scheduleProcessor.UpdateJob(ctx, patch); updateErr != nil {
		return errors.Join(err, fmt.Errorf("save dispatch result for %s: %w", job.ID, updateErr))
	}
	return err
}

func (j *jobScheduleService) scheduleBigQueryBackupJob(ctx context.Context, backup *repository.Backup, job *repository.Job) (repository.ExtractJobID, error) {
	externalID := fmt.Sprintf("penelope_%s_%d", job.ID, job.DispatchGeneration)
	jobHandler, err := bigquery.NewExtractJobHandler(ctx, j.tokenSourceProvider, backup.SourceProject, backup.TargetProject)
	if err != nil {
		return "", fmt.Errorf("could not create ExtractJobHandler: %s", err)
	}

	bigQueryOptions := backup.BackupOptions.BigQueryOptions

	var extractJobID repository.ExtractJobID
	if bigQueryOptions.UseNativeTableSnapshots {
		dstDataset := repository.BuildSnapshotDatasetName(bigQueryOptions.Dataset, backup.ID)
		dstTable := repository.BuildSnapshotTableName(job.Source, job.ID)
		glog.Infof("Creating bigquery table snapshot job for %s.%s -> %s for job %s", bigQueryOptions.Dataset, job.Source, dstTable, job.ID)
		extractJobID, err = jobHandler.CreateTableSnapshotJob(ctx, bigquery.CreateTableSnapshotJobRequest{
			JobID:          externalID,
			LifetimeInDays: backup.SnapshotOptions.LifetimeInDays,
			Source: bigquery.SnapshotTable{
				Dataset: backup.Dataset,
				Name:    job.Source,
			},
			Target: bigquery.SnapshotTable{
				Dataset: dstDataset,
				Name:    dstTable,
			},
		})
		if err != nil {
			return "", fmt.Errorf("could not create table snapshot job: %w", err)
		}
	} else {
		sinkURI := repository.BuildFullObjectStoragePath(backup.Sink, bigQueryOptions.Dataset, job.Source, job.ID)
		glog.Infof("Creating bigquery extractJob with sink %s for job %s", sinkURI, job.ID)
		extractJobID, err = jobHandler.CreateAvroJob(ctx, bigQueryOptions.Dataset, job.Source, sinkURI, externalID)
		if err != nil {
			return "", fmt.Errorf("could not create avro job: %w", err)
		}
	}
	return extractJobID, nil
}

func (j *jobScheduleService) scheduleCloudStorageBackupJob(ctx context.Context, backup *repository.Backup, job *repository.Job) (repository.ForeignJobID, error) {
	handler, err := gcs.NewTransferJobHandler(ctx, j.tokenSourceProvider, backup.TargetProject)
	if err != nil {
		return repository.ForeignJobID{}, fmt.Errorf("create transfer job handler: %w", err)
	}
	defer handler.Close(ctx)
	return handler.StartTransfer(ctx, backup, job)
}

func (j *jobScheduleService) getBackup(ctxIn context.Context, backupID string) (*repository.Backup, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*jobScheduleService).getBackup")
	defer span.End()

	backup, err := j.scheduleProcessor.GetBackupForID(ctx, backupID)
	if err != nil {
		return nil, fmt.Errorf("could not get backup with id %s: %s", backupID, err)
	}

	if backup == nil {
		return nil, fmt.Errorf("got empty backup for id %s", backupID)
	}

	return backup, nil
}
