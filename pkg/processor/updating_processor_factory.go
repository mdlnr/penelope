package processor

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-pg/pg/v10"
	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service/bigquery"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"go.opentelemetry.io/otel"
)

type UpdatingProcessorFactory interface {
	CreateProcessor(ctxIn context.Context) (Operation[requestobjects.UpdateRequest, requestobjects.UpdateResponse], error)
}

// UpdatingProcessorFactory factory for operation Updating
type updatingProcessorFactory struct {
	tokenSourceProvider impersonate.TargetPrincipalForProjectProvider
	credentialsProvider secret.SecretProvider
}

func NewUpdatingProcessorFactory(tokenSourceProvider impersonate.TargetPrincipalForProjectProvider, credentialsProvider secret.SecretProvider) UpdatingProcessorFactory {
	return &updatingProcessorFactory{tokenSourceProvider, credentialsProvider}
}

// CreateProcessor create instance of Operations
func (c updatingProcessorFactory) CreateProcessor(ctxIn context.Context) (Operation[requestobjects.UpdateRequest, requestobjects.UpdateResponse], error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "newUpdatingProcessor")
	defer span.End()

	backupRepository, err := repository.NewBackupRepository(ctx, c.credentialsProvider)
	if err != nil {
		glog.Error(err)
		return &updatingProcessor{}, err
	}

	return &updatingProcessor{BackupRepository: backupRepository, tokenSourceProvider: c.tokenSourceProvider}, nil
}

type updatingProcessor struct {
	BackupRepository    repository.BackupRepository
	tokenSourceProvider impersonate.TargetPrincipalForProjectProvider
}

func (c updatingProcessor) Process(ctxIn context.Context, args *Argument[requestobjects.UpdateRequest]) (requestobjects.UpdateResponse, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(updatingProcessor).Process")
	defer span.End()

	var request = args.Request
	backup, err := c.BackupRepository.GetBackup(ctx, request.BackupID)
	if err != nil {
		if errors.Is(err, pg.ErrNoRows) {
			return requestobjects.UpdateResponse{}, requestobjects.ApiError{
				Code:    404,
				Message: fmt.Sprintf("no backup with id %q found", request.BackupID),
			}
		}
		return requestobjects.UpdateResponse{}, fmt.Errorf("backup with id %s not found: %s", request.BackupID, err)
	}

	if !auth.CheckRequestIsAllowed(args.Principal, requestobjects.Updating, backup.SourceProject) {
		return requestobjects.UpdateResponse{}, fmt.Errorf("%s is not allowed for user '%s' on project '%s'", requestobjects.Updating.String(), args.Principal.User.Email, backup.TargetProject)
	}

	if request.Status != "" && backup.Status != repository.BackupStatus(request.Status) && !isBackupStatusTransitionValid(backup.Status, repository.BackupStatus(request.Status)) {
		return requestobjects.UpdateResponse{}, requestobjects.ApiError{Code: 400, Message: fmt.Sprintf("backup status update not allowed from %s to %s", backup.Status, request.Status)}
	}
	if backup.Status == repository.BackupDeleted || backup.Status == repository.ToDelete {
		if request.Status == backup.Status.String() {
			return prepareUpdateResponse(backup), nil
		}
		return requestobjects.UpdateResponse{}, requestobjects.ApiError{Code: 400, Message: "cannot edit a deleted backup or a backup pending deletion"}
	}
	frequency := request.SnapshotFrequencyInHours
	if frequency == nil {
		frequency = request.SnapshotFrequency
	} else if request.SnapshotFrequency != nil && *frequency != *request.SnapshotFrequency {
		return requestobjects.UpdateResponse{}, requestobjects.ApiError{Code: 400, Message: "conflicting snapshot frequencies"}
	}
	if frequency != nil && *frequency != backup.FrequencyInHours && (backup.Strategy != repository.Snapshot || backup.IsOneshot() || *frequency == 0) {
		return requestobjects.UpdateResponse{}, requestobjects.ApiError{Code: 400, Message: "frequency can only change between positive values for scheduled snapshots"}
	}
	fields := repository.UpdateFields{
		BackupID:               request.BackupID,
		ExpectedStatus:         backup.Status,
		Status:                 repository.BackupStatus(request.Status),
		Description:            request.Description,
		IncludePath:            request.IncludePath,
		ExcludePath:            request.ExcludePath,
		Table:                  request.Table,
		ExcludedTables:         request.ExcludedTables,
		MirrorTTL:              request.MirrorTTL,
		SnapshotTTL:            request.SnapshotTTL,
		SnapshotFrequency:      frequency,
		ArchiveTTM:             request.ArchiveTTM,
		RecoveryPointObjective: request.RecoveryPointObjective,
		RecoveryTimeObjective:  request.RecoveryTimeObjective,
	}
	proposed := *backup
	fields.ApplyTo(&proposed)
	if backup.Type == repository.BigQuery && (fields.Table != nil || fields.ExcludedTables != nil) {
		if hasIntersection(proposed.Table, proposed.ExcludedTables) {
			return requestobjects.UpdateResponse{}, requestobjects.ApiError{Code: 400, Message: "included and excluded tables overlap"}
		}
		if len(request.Table) > 0 {
			client, err := bigquery.NewBigQueryClient(ctx, c.tokenSourceProvider, backup.SourceProject, backup.TargetProject)
			if err != nil {
				return requestobjects.UpdateResponse{}, fmt.Errorf("create BigQuery client: %w", err)
			}
			for _, table := range request.Table {
				if _, err := client.GetTable(ctx, backup.SourceProject, backup.Dataset, table); err != nil {
					return requestobjects.UpdateResponse{}, fmt.Errorf("get table %s: %w", table, err)
				}
			}
		}
	}
	if backup.Type == repository.CloudStorage && (fields.IncludePath != nil || fields.ExcludePath != nil) && hasIntersection(proposed.IncludePath, proposed.ExcludePath) {
		return requestobjects.UpdateResponse{}, requestobjects.ApiError{Code: 400, Message: "included and excluded paths overlap"}
	}
	if err := c.BackupRepository.UpdateBackup(ctx, fields); err != nil {
		return requestobjects.UpdateResponse{}, err
	}
	backup, err = c.BackupRepository.GetBackup(ctx, request.BackupID)
	if err != nil {
		return requestobjects.UpdateResponse{}, err
	}
	lifecycleRequested := request.ArchiveTTM != nil || (backup.Strategy == repository.Snapshot && request.SnapshotTTL != nil) || (backup.Strategy == repository.Mirror && request.MirrorTTL != nil)
	if backup.UsesCloudStorageSink() && lifecycleRequested && backup.Status != repository.ToDelete && backup.Status != repository.BackupDeleted {
		client, err := gcs.NewCloudStorageClient(ctx, c.tokenSourceProvider, backup.TargetProject)
		if err != nil {
			return requestobjects.UpdateResponse{}, fmt.Errorf("create Cloud Storage client: %w", err)
		}
		defer client.Close(ctx)
		if err := client.UpdateBucket(ctx, backup.Sink, backup.RetentionDays(), backup.ArchiveTTM, nil); err != nil {
			return requestobjects.UpdateResponse{}, fmt.Errorf("retention settings saved, bucket update pending reconciliation: %w", err)
		}
	}
	return prepareUpdateResponse(backup), nil
}

func prepareUpdateResponse(backup *repository.Backup) requestobjects.UpdateResponse {
	updateResponse := requestobjects.UpdateResponse{}
	updateResponse.Status = backup.Status.String()
	updateResponse.BackupID = backup.ID
	updateResponse.CreatedTimestamp = formatTime(backup.CreatedTimestamp)
	updateResponse.UpdatedTimestamp = formatTime(backup.UpdatedTimestamp)
	updateResponse.DeletedTimestamp = formatTime(backup.DeletedTimestamp)
	return updateResponse
}
