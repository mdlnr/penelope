package tasks

import (
	"context"
	"fmt"
	"time"

	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/processor"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service/bigquery"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/pkg/errors"
	"go.opentelemetry.io/otel"
)

type prepareBackupJobsService struct {
	scheduleProcessor   processor.ScheduleProcessor
	tokenSourceProvider impersonate.TargetPrincipalForProjectProvider
}

func newPrepareBackupJobsService(ctxIn context.Context, tokenSourceProvider impersonate.TargetPrincipalForProjectProvider, credentialsProvider secret.SecretProvider) (*prepareBackupJobsService, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "newPrepareBackupJobsService")
	defer span.End()

	scheduleProcessor, err := processor.NewScheduleProcessor(ctx, credentialsProvider)
	if err != nil {
		return &prepareBackupJobsService{}, fmt.Errorf("could not instantiate new ScheduleProcessor: %s", err)
	}

	return &prepareBackupJobsService{scheduleProcessor: scheduleProcessor, tokenSourceProvider: tokenSourceProvider}, nil
}

func (j *prepareBackupJobsService) Run(ctxIn context.Context) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*prepareBackupJobsService).Run")
	defer span.End()

	// Every backup in this run belongs to the same cron slot, even if discovery
	// or committing an earlier backup takes us past the next hour.
	slot := getCurrentTime().UTC().Truncate(time.Hour)
	for _, t := range repository.BackupTypes {
		backups, err := j.scheduleProcessor.GetScheduledBackups(ctx, t)
		if err != nil {
			glog.Errorf("could not get list of scheduled backups for backup type %s: %s", t.String(), err)
			return
		}
		if len(backups) == 0 {
			glog.Infof("No backups to prepare for type %s", t.String())
			continue
		}
		glog.Infof("Preparing jobs for %d backups for type %s", len(backups), t.String())
		for _, backup := range backups {
			j.scheduleJob(ctx, t, backup, slot)
		}
	}
}

func (j *prepareBackupJobsService) scheduleJob(ctxIn context.Context, backupType repository.BackupType, backup *repository.Backup, slot time.Time) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*prepareBackupJobsService).scheduleJob")
	defer span.End()

	if !isNextScheduleTimeAt(backup, slot) {
		glog.Infof("Backup with id %s don't need to be scheduled", backup.ID)
		return
	}
	switch backupType {
	case repository.BigQuery:
		j.createBigQueryBackupJobs(ctx, backup, slot)
	case repository.CloudStorage:
		j.createCloudStorageBackupJobs(ctx, backup, slot)
	}
}

func (j *prepareBackupJobsService) createBigQueryBackupJobs(ctxIn context.Context, backup *repository.Backup, slot time.Time) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*prepareBackupJobsService).createBigQueryBackupJobs")
	defer span.End()

	glog.Infof("[START] Preparing backup jobs for backup %s", backup)
	bq, err := bigquery.NewBigQueryClient(ctx, j.tokenSourceProvider, backup.SourceProject, backup.SinkOptions.TargetProject)
	if err != nil {
		glog.Warningf("[FAIL] Error creating bigquery client for backup %s: %s", backup, err)
	} else {
		err = j.scheduleProcessor.CreateBigQueryJobCreator(ctx, bq).PrepareJobsAt(ctx, backup, slot)
		if err != nil {
			if errors.Is(err, processor.BackupSourceNotFoundErr) {
				err := j.scheduleProcessor.MarkBackupSourceDeleted(ctx, backup.ID)
				if err != nil {
					glog.Warningf("[FAIL] Error marking backup source as deleted %s: %s", backup, err)
				}
			}
			glog.Warningf("[FAIL] Error preparing backup jobs for backup %s: %s", backup, err)
		} else {
			glog.Infof("[SUCCESS] Persisting backup job finished successfully for backup %s", backup)
		}
	}
}

func (j *prepareBackupJobsService) createCloudStorageBackupJobs(ctxIn context.Context, backup *repository.Backup, slot time.Time) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*prepareBackupJobsService).createCloudStorageBackupJobs")
	defer span.End()

	gcsClient, err := gcs.NewCloudStorageClient(ctx, j.tokenSourceProvider, backup.TargetProject)
	if err != nil {
		glog.Warningf("[FAIL] Error creating cloud storage client for backup %s: %s", backup, err)
	} else {
		glog.Infof("[START] Preparing backup jobs for backup %s", backup)
		defer gcsClient.Close(ctx)
		err := j.scheduleProcessor.CreateCloudStorageJobCreator(ctx, gcsClient).PrepareJobsAt(ctx, backup, slot)
		if err != nil {
			if errors.Is(err, processor.BucketNotFound) {
				err := j.scheduleProcessor.MarkBackupSourceDeleted(ctx, backup.ID)
				if err != nil {
					glog.Warningf("[FAIL] Error marking backup source as deleted %s: %s", backup, err)
				}
			}
			glog.Warningf("[FAIL] Error preparing backup jobs for backup %s: %s", backup, err)
		} else {
			glog.Infof("[SUCCESS] Persisting backup job finished successfully for backup %s", backup)
		}
	}

}

var getCurrentTime = func() time.Time {
	return time.Now().UTC()
}

func isNextScheduleTimeAt(backup *repository.Backup, now time.Time) bool {
	if backup.IsOneshot() {
		return backup.Status == repository.NotStarted && backup.LastScheduledTime.IsZero()
	}
	hours := uint(1)
	switch backup.Strategy {
	case repository.Snapshot:
		hours = backup.FrequencyInHours
	case repository.Mirror:
		// Mirrors run every hour, independently of any old snapshot settings.
	default:
		return false
	}
	if backup.LastScheduledTime.IsZero() {
		return true
	}
	// Older rows recorded the completion time inside a slot. Dropping its
	// minutes and seconds keeps a slow tick from postponing the next one.
	elapsed := now.Sub(backup.LastScheduledTime.UTC().Truncate(time.Hour))
	return elapsed >= 0 && uint(elapsed/time.Hour) >= hours
}
