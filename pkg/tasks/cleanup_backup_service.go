package tasks

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"cloud.google.com/go/storage"
	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/config"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/processor"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	bq "github.com/ottogroup/penelope/pkg/service/bigquery"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/ottogroup/penelope/pkg/service/logging"
	"go.opentelemetry.io/otel"
	"google.golang.org/api/googleapi"
)

const maxMirrorRevisionLifetimeInWeeks = 4

type bucketEventReader interface {
	IterateOverBucketObjectEvents(context.Context, *repository.Backup, string, time.Time, time.Time, func([]logging.BucketObjectEvent, logging.ObjectEvent) error) (time.Time, error)
	Close()
}

type cleanupBackupService struct {
	scheduleProcessor   processor.ScheduleProcessor
	tokenSourceProvider impersonate.TargetPrincipalForProjectProvider
	newEventReader      func(context.Context, *repository.Backup) (bucketEventReader, error)
	newMirrorStorage    func(context.Context, string) (gcs.CloudStorageClient, error)
}

func newCleanupExpiredSinkService(ctxIn context.Context, tokenSourceProvider impersonate.TargetPrincipalForProjectProvider, credentialsProvider secret.SecretProvider) (*cleanupBackupService, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "newCleanupExpiredSinkService")
	defer span.End()

	scheduleProcessor, err := processor.NewScheduleProcessor(ctx, credentialsProvider)
	if err != nil {
		return &cleanupBackupService{}, fmt.Errorf("could not instantiate new ScheduleProcessor: %s", err)
	}

	return &cleanupBackupService{
		scheduleProcessor:   scheduleProcessor,
		tokenSourceProvider: tokenSourceProvider,
		newEventReader: func(ctx context.Context, backup *repository.Backup) (bucketEventReader, error) {
			return logging.NewLoggingClient(ctx, tokenSourceProvider, backup.SourceProject, backup.TargetProject)
		},
		newMirrorStorage: func(ctx context.Context, project string) (gcs.CloudStorageClient, error) {
			return gcs.NewCloudStorageClient(ctx, tokenSourceProvider, project)
		},
	}, nil
}

func (j *cleanupBackupService) Run(ctxIn context.Context) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cleanupBackupService).Run")
	defer span.End()

	for _, t := range repository.BackupTypes {
		j.handleExpiredBackups(ctx, t)

		if repository.BigQuery.EqualTo(t.String()) {
			j.handleBigQueryMirror(ctx, t)
		} else if repository.CloudStorage.EqualTo(t.String()) {
			j.handleCloudStorageMirror(ctx, t)
		}
	}
}

func (j *cleanupBackupService) handleExpiredBackups(ctxIn context.Context, t repository.BackupType) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*handleExpiredBackups).handleExpiredBackups")
	defer span.End()

	backups, err := j.scheduleProcessor.GetExpired(ctx, t)
	if err != nil {
		glog.Errorf("could not get list of expired backup backups for backup type %s: %s", t.String(), err)
	}
	if len(backups) == 0 {
		glog.Infof("No backups to clean up for type %s", t.String())
	} else {
		glog.Infof("Cleaning up %d sinks for type %s", len(backups), t.String())
	}

	for _, backup := range backups {
		glog.Infof("[START] Deleting sink for backup %s", backup)
		err := j.cleanupBackup(ctx, backup)
		if err != nil {
			glog.Warningf("[FAIL] Error deleting sink for backup %s: %s", backup, err)
		} else {
			glog.Infof("[SUCCESS] Deleting sink finished for backup %s", backup)
		}
	}
}

func (j *cleanupBackupService) handleBigQueryMirror(ctxIn context.Context, t repository.BackupType) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cleanupBackupService).handleBigQueryMirror")
	defer span.End()

	revisions, err := j.scheduleProcessor.GetExpiredBigQueryMirrorRevisions(ctx, maxMirrorRevisionLifetimeInWeeks)
	if err != nil {
		glog.Errorf("could not get list of expired mirror revisions for backup type %s: %s", t.String(), err)
	} else if len(revisions) == 0 {
		glog.Infof("No revisions to clean up for type %s", t.String())
	} else {
		for _, revision := range revisions {
			glog.Infof("[START] Deleting old BigQuery revision %s", revision)
			err = j.deleteBigQueryRevision(ctx, revision)
			if err != nil {
				glog.Warningf("[FAIL] Error deleting old BigQuery revision %s: %s", revision, err)
			} else {
				glog.Infof("[SUCCESS] Deleting old BigQuery revision finished %s", revision)
			}
		}
	}
}

func (j *cleanupBackupService) handleCloudStorageMirror(ctxIn context.Context, t repository.BackupType) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cleanupBackupService).handleCloudStorageMirror")
	defer span.End()

	backups, err := j.scheduleProcessor.GetScheduledBackups(ctx, t)

	if err != nil {
		glog.Errorf("could not get list of scheduled backups for backup type %s: %s", t.String(), err)
	} else if len(backups) == 0 {
		glog.Infof("No CloudStorage objects to clean up for type %s", t.String())
	} else {
		glog.Info("[START] Deleting old CloudStorage revision")
		err = j.cleanupCloudStorageObjects(ctx, backups)
		if err != nil {
			glog.Warningf("[FAIL] Error deleting old CloudStorage revision: %s", err)
		} else {
			glog.Info("[SUCCESS] Deleting old CloudStorage revision finished")
		}
	}
}

func (j *cleanupBackupService) cleanupBackup(ctxIn context.Context, backup *repository.Backup) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cleanupBackupService).cleanupBackup")
	defer span.End()

	// A user may have changed expiration since the scan. Verify the policy
	// under the row lock and enter the non-editable state before any deletion.
	if backup.Status != repository.ToDelete {
		if !backup.IsOneshot() || backup.SnapshotOptions.LifetimeInDays == 0 ||
			(backup.Status != repository.Finished && backup.Status != repository.BackupFailed && backup.Status != repository.BackupIncomplete) {
			return fmt.Errorf("backup %s is not eligible for cleanup", backup.ID)
		}
		if err := j.scheduleProcessor.RequestExpiredCleanup(ctx, backup); err != nil {
			return err
		}
	}

	if backup.UsesCloudStorageSink() {
		if err := j.deleteSink(ctx, backup); err != nil {
			return err
		}
	}

	var err error
	switch backup.Type {
	case repository.CloudStorage:
		err = j.deleteTransferJobs(ctx, backup)
	case repository.BigQuery:
		err = j.deleteExtractJobs(ctx, backup)
	default:
		return fmt.Errorf("unsupported cleanup type %q", backup.Type)
	}
	if err != nil {
		return err
	}
	return j.scheduleProcessor.MarkBackupDeleted(ctx, backup.ID)
}

func (j *cleanupBackupService) deleteSink(ctxIn context.Context, backup *repository.Backup) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cleanupBackupService).deleteSink")
	defer span.End()

	gcsClient, err := gcs.NewCloudStorageClient(ctx, j.tokenSourceProvider, backup.SinkOptions.TargetProject)
	if err != nil {
		return fmt.Errorf("could not instantiate CloudStorageClient for project %s: %s", backup.SinkOptions.TargetProject, err)
	}
	defer gcsClient.Close(ctx)

	prefix := ""
	if repository.BigQuery == backup.Type {
		prefix = repository.BuildStoragePath(backup.BackupOptions.BigQueryOptions.Dataset, "")
	}

	for _, path := range []string{prefix, backup.GetTrashcanPath()} {
		if _, err := gcsClient.DeleteObjectsWithObjectMatch(ctx, backup.Sink, path, nil); err != nil {
			if errors.Is(err, storage.ErrBucketNotExist) || objectMissing(err) {
				return nil
			}
			return fmt.Errorf("deleting objects in %s: %w", backup.Sink, err)
		}
	}
	err = gcsClient.DeleteBucket(ctx, backup.Sink)
	if err != nil && !errors.Is(err, storage.ErrBucketNotExist) && !objectMissing(err) {
		return fmt.Errorf("deleting sink %s: %w", backup.Sink, err)
	}
	return nil
}

func (j *cleanupBackupService) deleteTransferJobs(ctxIn context.Context, backup *repository.Backup) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cleanupBackupService).deleteTransferJobs")
	defer span.End()

	jobHandler, err := gcs.NewTransferJobHandler(ctx, j.tokenSourceProvider, backup.TargetProject)
	if err != nil {
		return fmt.Errorf("could not create TransferJobHandler: %s", err)
	}

	defer jobHandler.Close(ctx)
	// Recurring snapshots may have many local runs of one remote transfer.
	// Delete that transfer once while retiring each run separately.
	removed := make(map[repository.TransferJobID]bool)
	return j.cleanupJobs(ctx, backup, func(job *repository.Job) error {
		id := job.CloudStorageID
		if id == "" || removed[id] {
			return nil
		}
		if err := jobHandler.DeleteTransferJob(ctx, backup.TargetProject, id.String()); err != nil {
			return err
		}
		removed[id] = true
		return nil
	})
}

func (j *cleanupBackupService) cleanupJobs(ctx context.Context, backup *repository.Backup, remove func(*repository.Job) error) error {
	jobs, err := j.scheduleProcessor.GetJobsForBackupID(ctx, backup.ID, repository.Page{Size: repository.AllJobs})
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if job.Status == repository.JobDeleted || !job.DeletedTimestamp.IsZero() {
			continue
		}
		if err := remove(job); err != nil {
			return fmt.Errorf("cleaning job %s: %w", job.ID, err)
		}
		if err := j.scheduleProcessor.MarkJobDeleted(ctx, job.ID); err != nil {
			return err
		}
	}
	return nil
}

func (j *cleanupBackupService) deleteBigQueryRevision(ctxIn context.Context, revision *repository.MirrorRevision) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cleanupBackupService).deleteBigQueryRevision")
	defer span.End()

	// Only a positive TTL can make the latest live export eligible. Recheck
	// before deleting it in case the owner relaxed retention after the scan.
	if revision.MirrorLifetimeInDays > 0 {
		current, err := j.scheduleProcessor.GetBackupForID(ctx, revision.BackupID)
		if err != nil {
			return fmt.Errorf("reload mirror backup %s: %w", revision.BackupID, err)
		}
		if current == nil || current.MirrorOptions.LifetimeInDays != revision.MirrorLifetimeInDays {
			return fmt.Errorf("mirror retention changed for backup %s, skipping stale cleanup", revision.BackupID)
		}
	}
	if revision.JobID != "" {
		if err := j.deleteObjects(ctx, revision); err != nil {
			return err
		}
	}
	return j.scheduleProcessor.MarkSourceMetadataDeleted(ctx, revision.SourceMetadataID)
}

func (j *cleanupBackupService) cleanupCloudStorageObjects(ctxIn context.Context, backups []*repository.Backup) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cleanupBackupService).cleanupCloudStorageObjects")
	defer span.End()

	var failures []error
	for _, backup := range backups {
		if backup.Strategy != repository.Mirror || backup.Status == repository.NotStarted {
			continue
		}
		if err := j.cleanupCloudStorageBackup(ctx, backup); err != nil {
			failures = append(failures, fmt.Errorf("cleaning backup %s: %w", backup.ID, err))
		}
	}
	return errors.Join(failures...)
}

func (j *cleanupBackupService) cleanupCloudStorageBackup(ctxIn context.Context, backup *repository.Backup) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cleanupBackupService).cleanupCloudStorageBackup")
	defer span.End()

	glog.Infof("Syncing cloud events storage objects for backup: %s", backup.ID)

	client, err := j.newEventReader(ctx, backup)
	if err != nil {
		return fmt.Errorf("creating logging client for project %s: %w", backup.TargetProject, err)
	}
	defer client.Close()

	gcsClient, err := j.newMirrorStorage(ctx, backup.TargetProject)
	if err != nil {
		return fmt.Errorf("creating storage client for project %s: %w", backup.TargetProject, err)
	}
	defer gcsClient.Close(ctx)
	return j.syncTrashcan(ctx, backup, client, gcsClient)
}

func (j *cleanupBackupService) syncTrashcan(ctx context.Context, backup *repository.Backup, client bucketEventReader, gcsClient gcs.CloudStorageClient) error {
	start := backup.LastCleanupTime
	if start.IsZero() {
		start = backup.CreatedTimestamp
	}
	deadline := time.Now().Add(3 * time.Hour)
	last, err := client.IterateOverBucketObjectEvents(ctx, backup, backup.Bucket, start, deadline, func(events []logging.BucketObjectEvent, kind logging.ObjectEvent) error {
		return j.processCloudStorageEvents(ctx, backup, gcsClient, events, kind)
	})
	if err != nil {
		return fmt.Errorf("processing bucket events: %w", err)
	}
	// A move may have replaced an old object before its new timestamp was
	// recorded. Never expire entries after an incomplete sync.
	if err := j.scheduleProcessor.UpdateLastCleanupTime(ctx, backup.ID, last); err != nil {
		return err
	}
	return j.deleteExpiredTrashcanEntries(ctx, backup, gcsClient)
}

func (j *cleanupBackupService) processCloudStorageEvents(ctx context.Context, backup *repository.Backup, gcsClient gcs.CloudStorageClient, objs []logging.BucketObjectEvent, eventType logging.ObjectEvent) error {
	if len(objs) == 0 {
		return nil
	}
	filter := make([]processor.TrashcanEntry, 0, len(objs))
	for _, obj := range objs {
		if obj.Type != eventType || obj.ObjectName == "" || obj.Timestamp.IsZero() {
			return fmt.Errorf("invalid %s event for backup %s: %s", eventType, backup.ID, obj)
		}
		filter = append(filter, processor.TrashcanEntry{BackupID: backup.ID, Source: obj.ObjectName})
	}
	entries, err := j.scheduleProcessor.FilterExistingTrashcanEntries(ctx, filter)
	if err != nil {
		return fmt.Errorf("looking up trashcan entries for backup %s: %w", backup.ID, err)
	}
	tracked := make(map[string]time.Time, len(entries))
	for _, entry := range entries {
		if entry.BackupID == backup.ID {
			tracked[entry.Source] = entry.CreatedTimestamp
		}
	}

	// Drive changes from the audit events, never from unrequested database rows.
	// Replayed events must not remove or overwrite a newer trashcan copy.
	for _, obj := range objs {
		previous, found := tracked[obj.ObjectName]
		if found && !obj.Timestamp.Truncate(time.Microsecond).After(previous) {
			continue
		}
		switch eventType {
		case logging.Create:
			if !found {
				continue
			}
			entry := processor.TrashcanEntry{BackupID: backup.ID, Source: obj.ObjectName, CreatedTimestamp: previous}
			if err := j.removeTrashcanObject(ctx, backup, gcsClient, entry); err != nil {
				return err
			}
			delete(tracked, obj.ObjectName)
		case logging.Delete:
			path := backup.GetTrashcanPath() + "/" + obj.ObjectName
			entry := processor.TrashcanEntry{BackupID: backup.ID, Source: obj.ObjectName, CreatedTimestamp: obj.Timestamp}
			err := j.scheduleProcessor.ApplyTrashcanChange(ctx, entry, repository.Add, func() error {
				return gcsClient.MoveObject(ctx, backup.Sink, obj.ObjectName, path)
			})
			if err != nil {
				if objectMissing(err) {
					// The source object was deleted before it was backed up.
					continue
				}
				return fmt.Errorf("moving object %s to trashcan for backup %s: %w", obj.ObjectName, backup.ID, err)
			}
			tracked[obj.ObjectName] = obj.Timestamp
		}
	}
	return nil
}

func objectMissing(err error) bool {
	var apiErr *googleapi.Error
	return errors.Is(err, storage.ErrObjectNotExist) || (errors.As(err, &apiErr) && apiErr.Code == 404)
}

func (j *cleanupBackupService) removeTrashcanObject(ctx context.Context, backup *repository.Backup, client gcs.CloudStorageClient, entry processor.TrashcanEntry) error {
	path := backup.GetTrashcanPath() + "/" + entry.Source
	return j.scheduleProcessor.ApplyTrashcanChange(ctx, entry, repository.Delete, func() error {
		if err := client.DeleteObject(ctx, backup.Sink, path); err != nil && !objectMissing(err) {
			return fmt.Errorf("deleting trashcan object %s/%s: %w", backup.Sink, path, err)
		}
		return nil
	})
}

func (j *cleanupBackupService) deleteExpiredTrashcanEntries(ctx context.Context, backup *repository.Backup, gcsClient gcs.CloudStorageClient) error {
	entries, err := j.scheduleProcessor.GetEntriesInTrashcanBefore(ctx, backup.ID, maxMirrorRevisionLifetimeInWeeks)
	if err != nil {
		return fmt.Errorf("getting expired trashcan entries for backup %s: %w", backup.ID, err)
	}
	for _, entry := range entries {
		if entry.BackupID != backup.ID {
			continue
		}
		if err := j.removeTrashcanObject(ctx, backup, gcsClient, *entry); err != nil {
			return err
		}
	}
	return nil
}

func (j *cleanupBackupService) deleteObjects(ctxIn context.Context, revision *repository.MirrorRevision) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cleanupBackupService).deleteObjects")
	defer span.End()

	gcsClient, err := gcs.NewCloudStorageClient(ctx, j.tokenSourceProvider, revision.TargetProject)
	if err != nil {
		return fmt.Errorf("could not instantiate CloudStorageClient for project %s: %s", revision.TargetProject, err)
	}
	defer gcsClient.Close(ctx)

	prefix := repository.BuildObjectStoragePrefix(revision.BigqueryDataset, revision.Source, revision.JobID)
	objectPattern := regexp.MustCompile(repository.BuildObjectStoragePathPattern(revision.BigqueryDataset, revision.Source, revision.JobID))
	deletedObjects, err := gcsClient.DeleteObjectsWithObjectMatch(ctx, revision.TargetSink, prefix, objectPattern)
	if err != nil {
		return err
	}

	glog.Infof("deleted %d objects for backupID=%s in %s", deletedObjects, revision.BackupID, prefix)
	return nil
}

func (j *cleanupBackupService) deleteExtractJobs(ctx context.Context, backup *repository.Backup) error {
	ctx, span := otel.Tracer("").Start(ctx, "(*cleanupBackupService).deleteExtractJobs")
	defer span.End()

	jobHandler, err := bq.NewExtractJobHandler(ctx, j.tokenSourceProvider, backup.SourceProject, backup.TargetProject)
	if err != nil {
		return fmt.Errorf("could not create ExtractJobHandler: %s", err)
	}

	return j.cleanupJobs(ctx, backup, func(job *repository.Job) error {
		if backup.UseNativeTableSnapshots {
			dataset := repository.BuildSnapshotDatasetName(backup.Dataset, backup.ID)
			table := repository.BuildSnapshotTableName(job.Source, job.ID)
			if err := jobHandler.DeleteTable(ctx, backup.TargetProject, dataset, table); err != nil {
				return fmt.Errorf("deleting native snapshot %s.%s: %w", dataset, table, err)
			}
		}
		// Deleting job metadata is separate from deleting the snapshot or
		// export. A shared project can retain its job history and avoid
		// granting the worker project-wide job deletion permissions.
		if job.BigQueryID != "" && !config.KeepBigQueryJobHistory.GetBoolOrDefault(false) {
			return jobHandler.DeleteExtractJob(ctx, job.BigQueryID)
		}
		return nil
	})
}
