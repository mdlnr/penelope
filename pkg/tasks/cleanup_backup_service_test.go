package tasks

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/go-pg/pg/v10"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	service2 "github.com/ottogroup/penelope/pkg/service"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/ottogroup/penelope/pkg/service/logging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	cleanupServiceJobID    = "cleanup-uuid-1234"
	cleanupServiceBackupID = "cleanup-uuid-5678"
)

func TestCleanupExpiredSinkService_WithoutValidJob(t *testing.T) {
	ctx := context.Background()
	service, err := newCleanupExpiredSinkService(ctx, nil, secret.NewEnvSecretProvider())
	require.NoError(t, err)
	service.scheduleProcessor = &MockScheduleProcessor{
		shouldReturnValidJob:    false,
		shouldReturnValidBackup: false,
		ctx:                     ctx,
	}

	_, stdErr, err := captureStderr(func() {
		service.Run(ctx)
	})

	require.NoError(t, err)
	logMsg := "could not get list of expired backup backups for backup type BigQuery"
	assert.Containsf(t, strings.TrimSpace(stdErr), logMsg, "Run should write log message %q but it logged\n\t%s", logMsg, stdErr)
}

func TestCleanupExpiredSinkService_WithValidJobValidBackup(t *testing.T) {
	httpMockHandler.Start()
	defer httpMockHandler.Stop()

	ctx := context.Background()

	configProvider := &MockImpersonatedTokenConfigProvider{
		TargetPrincipal: "backup-tooling@local-test-prod.iam.gserviceaccount.com",
		Error:           nil,
	}

	backupRepository, err := repository.NewBackupRepository(context.Background(), secret.NewEnvSecretProvider())
	require.NoErrorf(t, err, "backupRepository should be instantiate")

	service, err := newCleanupExpiredSinkService(context.Background(), configProvider, secret.NewEnvSecretProvider())
	require.NoErrorf(t, err, "CleanupBackupService should be instantiate")

	deletedTargetBackupID := cleanupServiceBackupID + "-deleted"
	expiredTargetBackupID := cleanupServiceBackupID + "-expired"
	nonTargetBackupID := cleanupServiceBackupID + "-should-not-be-cleaned"
	_, err = backupRepository.AddBackup(ctx, cleanupBackupServiceBackup(deletedTargetBackupID, repository.BackupDeleted))
	require.NoError(t, err)

	backup := cleanupBackupServiceBackup(expiredTargetBackupID, repository.ToDelete)
	backup.SnapshotOptions = repository.SnapshotOptions{LifetimeInDays: 1}
	backup.EntityAudit = repository.EntityAudit{CreatedTimestamp: time.Now().Add(-48 * time.Hour)}
	_, err = backupRepository.AddBackup(ctx, backup)
	require.NoError(t, err)

	_, err = backupRepository.AddBackup(ctx, cleanupBackupServiceBackup(nonTargetBackupID, repository.Prepared))
	require.NoError(t, err)

	defer func() {
		deleteBackup(expiredTargetBackupID)
		deleteBackup(deletedTargetBackupID)
		deleteBackup(nonTargetBackupID)
	}()

	_, stdErr, err := captureStderr(func() {
		service.Run(ctx)
	})

	require.NoError(t, err)
	logMsg := "Cleaning up 1 sinks for type BigQuery"
	assert.Containsf(t, strings.TrimSpace(stdErr), logMsg, "Run should write log message %q but it logged\n\t%s", logMsg, stdErr)

	updatedDeletedBackup, err := backupRepository.GetBackup(ctx, deletedTargetBackupID)
	require.NoError(t, err)
	updatedExpiredBackup, err := backupRepository.GetBackup(ctx, expiredTargetBackupID)
	require.NoError(t, err)

	assert.Equalf(t, repository.BackupDeleted, updatedDeletedBackup.Status, "Backup with id %q should be be cleaned up but has status %s", deletedTargetBackupID, updatedDeletedBackup.Status)
	assert.Equalf(t, repository.BackupDeleted, updatedExpiredBackup.Status, "Backup with id %q should be be cleaned up but has status %s", expiredTargetBackupID, updatedExpiredBackup.Status)

	storageService, err := service2.NewStorageService(ctx, secret.NewEnvSecretProvider())

	require.NoError(t, err)

	count, err := storageService.DB().Model((*repository.SourceMetadata)(nil)).WhereIn("backup_id in (?)", []string{deletedTargetBackupID, expiredTargetBackupID}).Count()
	require.NoError(t, err)

	assert.Equal(t, 0, count)
}

func TestCleanupExpiredSinkService_WithExpiredBigQueryMirrorRevisions(t *testing.T) {
	httpMockHandler.Start()
	defer httpMockHandler.Stop()

	ctx := context.Background()

	configProvider := &MockImpersonatedTokenConfigProvider{
		TargetPrincipal: "backup-tooling@local-test-prod.iam.gserviceaccount.com",
		Error:           nil,
	}

	defer func() {
		dropSourceMetadata(cleanupServiceBackupID)
		dropJobs(cleanupServiceBackupID)
		deleteBackup(cleanupServiceBackupID)
	}()

	backupRepository, err := repository.NewBackupRepository(ctx, secret.NewEnvSecretProvider())
	require.NoErrorf(t, err, "backupRepository should be instantiate")

	jobRepository, err := repository.NewJobRepository(ctx, secret.NewEnvSecretProvider())
	require.NoErrorf(t, err, "jobRepository should be instantiate")

	sourceMetadataRepository, err := repository.NewSourceMetadataRepository(ctx, secret.NewEnvSecretProvider())
	require.NoError(t, err, "sourceMetadataRepository should be instantiate")

	sourceMetadataJobRepository, err := repository.NewSourceMetadataJobRepository(ctx, secret.NewEnvSecretProvider())
	require.NoError(t, err, "sourceMetadataRepository should be instantiate")

	service, err := newCleanupExpiredSinkService(ctx, configProvider, secret.NewEnvSecretProvider())
	require.NoErrorf(t, err, "CleanupBackupService should be instantiate")

	backup := cleanupBackupServiceBackup(cleanupServiceBackupID, repository.Prepared)
	backup.Strategy = repository.Mirror
	_, err = backupRepository.AddBackup(ctx, backup)
	require.NoError(t, err, "should add new backup")

	nonTargetJob := cleanupServiceJobID + "-nonTarget"
	err = jobRepository.AddJob(ctx, cleanupServiceJob(nonTargetJob, repository.FinishedOk))
	require.NoError(t, err, "should add new job")

	targetJob := "daac5314-0472-4bf4-952c-7c418d4ef4f3"
	job := cleanupServiceJob(targetJob, repository.FinishedOk)
	job.Source = backup.Table[0]
	err = jobRepository.AddJob(ctx, job)
	require.NoError(t, err, "should add new job")

	sourceMetadataNonTarget, err := sourceMetadataRepository.Add(ctx, []*repository.SourceMetadata{
		{BackupID: cleanupServiceBackupID, Source: "amount_budget_plan_" + nonTargetJob, SourceChecksum: "checksum1", Operation: "Add"},
	})
	require.NoError(t, err, "sourceMetadata should be added")
	for _, m := range sourceMetadataNonTarget {
		err = sourceMetadataJobRepository.Add(ctx, m.ID, nonTargetJob)
		require.NoError(t, err)
	}

	sourceMetadatTarget, err := sourceMetadataRepository.Add(ctx, []*repository.SourceMetadata{
		{BackupID: cleanupServiceBackupID, Source: job.Source, SourceChecksum: "checksum2", Operation: "Add"},
		{BackupID: cleanupServiceBackupID, Source: job.Source, SourceChecksum: "checksum2", Operation: "Delete"},
	})
	require.NoError(t, err, "sourceMetadata should be added")
	for _, m := range sourceMetadatTarget {
		if m.Operation == "Add" {
			err = sourceMetadataJobRepository.Add(ctx, m.ID, targetJob)
			require.NoError(t, err)
		}
	}

	storageService, err := service2.NewStorageService(ctx, secret.NewEnvSecretProvider())

	require.NoError(t, err)

	_, err = storageService.DB().Model(&repository.Job{}).
		Set("audit_updated_timestamp=NOW()-interval '1 week'*?", maxMirrorRevisionLifetimeInWeeks+1).
		Where("id in (?)", pg.In([]interface{}{nonTargetJob, targetJob})).
		Update()
	require.NoError(t, err)

	_, err = storageService.DB().Model(&repository.SourceMetadata{}).
		Set("audit_created_timestamp=NOW()-interval '1 week'*?", maxMirrorRevisionLifetimeInWeeks+1).
		Where("backup_id = ? ", cleanupServiceBackupID).
		Update()
	require.NoError(t, err)

	_, stdErr, err := captureStderr(func() {
		service.Run(ctx)
	})
	require.NoError(t, err)

	logMsg := "No backups to clean up for type BigQuery"
	assert.Containsf(t, strings.TrimSpace(stdErr), logMsg, "Run should write log message '%s' but it logged\n\t%s", logMsg, stdErr)
	logMsg = "deleted 1 objects for backupID"
	assert.Containsf(t, strings.TrimSpace(stdErr), logMsg, "Run should write log message '%s' but it logged\n\t%s", logMsg, stdErr)

	count, err := storageService.DB().Model((*repository.SourceMetadata)(nil)).
		Where("id = ?", sourceMetadataNonTarget[0].ID).
		Where("audit_deleted_timestamp IS NULL").
		Count()
	require.NoError(t, err)

	assert.Equal(t, 1, count)

	count, err = storageService.DB().Model((*repository.SourceMetadata)(nil)).
		Where("id in (?)", pg.In([]interface{}{sourceMetadatTarget[0].ID, sourceMetadatTarget[1].ID})).
		Where("audit_deleted_timestamp IS NOT NULL").Count()
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	updatedTargetJob, err := jobRepository.GetJob(ctx, targetJob)
	require.NoError(t, err)
	assert.Nil(t, updatedTargetJob)

	updatedNonTargetJob, err := jobRepository.GetJob(ctx, nonTargetJob)
	require.NoError(t, err)
	assert.NotNil(t, updatedNonTargetJob)
}

func TestCleanupExpiredSinkService_WithoutExpiredGcsMirrorRevisions(t *testing.T) {
	httpMockHandler.Start()
	defer httpMockHandler.Stop()

	ctx := context.Background()

	backupRepository, err := repository.NewBackupRepository(context.Background(), secret.NewEnvSecretProvider())
	require.NoErrorf(t, err, "backupRepository should be instantiate")

	service, err := newCleanupExpiredSinkService(context.Background(), nil, secret.NewEnvSecretProvider())
	require.NoErrorf(t, err, "CleanupBackupService should be instantiate")

	backup := cleanupBackupServiceBackup(cleanupServiceBackupID, repository.Prepared)
	backup.Strategy = repository.Mirror
	_, err = backupRepository.AddBackup(ctx, backup)
	require.NoError(t, err, "should add new backup")
	defer func() { deleteBackup(cleanupServiceBackupID) }()

	_, stdErr, err := captureStderr(func() {
		service.Run(ctx)
	})

	require.NoError(t, err)
	logMsg := "[START] Deleting old CloudStorage revision"
	assert.NotContainsf(t, strings.TrimSpace(stdErr), logMsg, "Run should not write log message %q but it logged\n\t%s", logMsg, stdErr)
}

type mirrorEvents []logging.BucketObjectEvent

func (events mirrorEvents) Close() {}

func (events mirrorEvents) IterateOverBucketObjectEvents(_ context.Context, _ *repository.Backup, _ string, start, _ time.Time, consume func([]logging.BucketObjectEvent, logging.ObjectEvent) error) (time.Time, error) {
	for _, event := range events {
		if err := consume([]logging.BucketObjectEvent{event}, event.Type); err != nil {
			return start, err
		}
		start = event.Timestamp
	}
	return start, nil
}

type mirrorStorage struct {
	gcs.CloudStorageClient
	moves   [][3]string
	deletes []string
}

func (s *mirrorStorage) Close(context.Context) {}

func (s *mirrorStorage) MoveObject(_ context.Context, bucket, from, to string) error {
	s.moves = append(s.moves, [3]string{bucket, from, to})
	return nil
}

func (s *mirrorStorage) DeleteObject(_ context.Context, _ string, object string) error {
	s.deletes = append(s.deletes, object)
	return nil
}

const mirrorObject = "test_storage/2/10.txt"

func newMirrorCleanupTest(t *testing.T, events ...logging.BucketObjectEvent) (*cleanupBackupService, *repository.Backup, *mirrorStorage, repository.SourceTrashcanRepository) {
	t.Helper()
	ctx := context.Background()
	credentials := secret.NewEnvSecretProvider()
	backups, err := repository.NewBackupRepository(ctx, credentials)
	require.NoError(t, err)
	trash, err := repository.NewSourceTrashcanRepository(ctx, credentials)
	require.NoError(t, err)
	service, err := newCleanupExpiredSinkService(ctx, nil, credentials)
	require.NoError(t, err)

	storage := &mirrorStorage{}
	service.newEventReader = func(context.Context, *repository.Backup) (bucketEventReader, error) {
		return mirrorEvents(events), nil
	}
	service.newMirrorStorage = func(context.Context, string) (gcs.CloudStorageClient, error) {
		return storage, nil
	}

	backup := cleanupBackupServiceBackup(cleanupServiceBackupID, repository.Prepared)
	backup.Strategy = repository.Mirror
	backup.Type = repository.CloudStorage
	backup.CloudStorageOptions = repository.CloudStorageOptions{Bucket: "test-source"}
	backup.CreatedTimestamp = time.Now().AddDate(0, -2, 0)
	_, err = backups.AddBackup(ctx, backup)
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, trash.Delete(ctx, backup.ID, mirrorObject))
		assert.NoError(t, deleteBackup(backup.ID))
	})
	return service, backup, storage, trash
}

func TestCleanupExpiredSinkService_WithExpiredGcsMirrorRevisions(t *testing.T) {
	ctx := context.Background()
	service, backup, storage, trash := newMirrorCleanupTest(t)
	expired := time.Now().AddDate(0, 0, -7*maxMirrorRevisionLifetimeInWeeks-1)
	require.NoError(t, trash.Add(ctx, backup.ID, mirrorObject, expired))

	service.Run(ctx)

	assert.Equal(t, []string{backup.GetTrashcanPath() + "/" + mirrorObject}, storage.deletes)
	entries, err := trash.FilterExistingEntries(ctx, []repository.SourceTrashcan{{BackupID: backup.ID, Source: mirrorObject}})
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestCleanupExpiredSinkService_WithTrashcanedGcsMirrorRevisions(t *testing.T) {
	ctx := context.Background()
	event := logging.BucketObjectEvent{ObjectName: mirrorObject, Timestamp: time.Now().Add(-time.Hour), Type: logging.Delete}
	service, backup, storage, trash := newMirrorCleanupTest(t, event)

	service.Run(ctx)

	assert.Equal(t, [][3]string{{backup.Sink, mirrorObject, backup.GetTrashcanPath() + "/" + mirrorObject}}, storage.moves)
	assert.Empty(t, storage.deletes)
	entries, err := trash.FilterExistingEntries(ctx, []repository.SourceTrashcan{{BackupID: backup.ID, Source: mirrorObject}})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.WithinDuration(t, event.Timestamp, entries[0].CreatedTimestamp, time.Microsecond)
}

func cleanupBackupServiceBackup(id string, status repository.BackupStatus) *repository.Backup {
	return &repository.Backup{
		ID:            id,
		Status:        status,
		SourceProject: "local-ability",
		Strategy:      repository.Snapshot,
		Type:          repository.BigQuery,
		SinkOptions: repository.SinkOptions{
			TargetProject: "local-ability-backup",
			Sink:          id + "-sink",
			Region:        "europe-west1",
			StorageClass:  "NEARLINE",
		},
		BackupOptions: repository.BackupOptions{
			BigQueryOptions: repository.BigQueryOptions{
				Dataset:        "demo_delete_me_backup_target",
				Table:          []string{"gcp_billing_budget_amount_plan"},
				ExcludedTables: []string{},
			},
		},
		EntityAudit: repository.EntityAudit{
			CreatedTimestamp: time.Now(),
		},
	}
}

func cleanupServiceJob(id string, status repository.JobStatus) *repository.Job {
	return &repository.Job{
		ID:       id,
		Source:   "amount_budget_plan_" + id,
		Status:   status,
		BackupID: cleanupServiceBackupID,
		Type:     repository.BigQuery,
	}
}
