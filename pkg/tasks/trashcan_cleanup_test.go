package tasks

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cloud.google.com/go/storage"
	"github.com/ottogroup/penelope/pkg/processor"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/ottogroup/penelope/pkg/service/logging"
	"github.com/stretchr/testify/require"
)

type trashcanStorage struct {
	gcs.CloudStorageClient
	deleted []string
	moved   []string
	err     error
}

func (s *trashcanStorage) DeleteObject(_ context.Context, bucket, path string) error {
	s.deleted = append(s.deleted, bucket+"/"+path)
	return s.err
}

func (s *trashcanStorage) MoveObject(_ context.Context, bucket, from, to string) error {
	s.moved = append(s.moved, bucket+"/"+from+" -> "+to)
	return s.err
}

func trashcanFixture(t *testing.T) (*cleanupBackupService, *repository.Backup, repository.SourceTrashcanRepository) {
	t.Helper()
	ctx := t.Context()
	credentials := secret.NewEnvSecretProvider()
	service, err := newCleanupExpiredSinkService(ctx, nil, credentials)
	require.NoError(t, err)
	backups, err := repository.NewBackupRepository(ctx, credentials)
	require.NoError(t, err)
	trash, err := repository.NewSourceTrashcanRepository(ctx, credentials)
	require.NoError(t, err)
	var active *repository.Backup
	for _, id := range []string{"B", "A"} {
		backup := cleanupBackupServiceBackup(id, repository.Prepared)
		backup.Type, backup.Strategy = repository.CloudStorage, repository.Mirror
		backup.Bucket = "source-" + id
		_, err = backups.AddBackup(ctx, backup)
		require.NoError(t, err)
		t.Cleanup(func() {
			for _, name := range []string{"shared", "fresh", "expired", "new"} {
				require.NoError(t, trash.Delete(context.Background(), id, name))
			}
			require.NoError(t, deleteBackup(id))
		})
		active = backup
	}
	return service, active, trash
}

// Simulate a repository returning unrelated rows. The caller must independently
// restrict destructive operations to the backup and paths in the create batch.
type extraTrashcanResults struct {
	processor.ScheduleProcessor
}

type staleExpiryScan struct {
	processor.ScheduleProcessor
	entries []*repository.SourceTrashcan
}

func (s staleExpiryScan) GetEntriesInTrashcanBefore(context.Context, string, int) ([]*repository.SourceTrashcan, error) {
	return s.entries, nil
}

type failedTrashcanWrite struct {
	processor.ScheduleProcessor
	err error
}

func (p failedTrashcanWrite) ApplyTrashcanChange(_ context.Context, _ processor.TrashcanEntry, _ repository.Operation, change func() error) error {
	if err := change(); err != nil {
		return err
	}
	return p.err
}

type singleBucketEvent struct {
	event logging.BucketObjectEvent
}

func (singleBucketEvent) Close() {}

func (s singleBucketEvent) IterateOverBucketObjectEvents(_ context.Context, _ *repository.Backup, _ string, start, _ time.Time, consume func([]logging.BucketObjectEvent, logging.ObjectEvent) error) (time.Time, error) {
	if err := consume([]logging.BucketObjectEvent{s.event}, s.event.Type); err != nil {
		return start, err
	}
	return s.event.Timestamp, nil
}

func (p extraTrashcanResults) FilterExistingTrashcanEntries(ctx context.Context, filter []processor.TrashcanEntry) ([]processor.TrashcanEntry, error) {
	entries, err := p.ScheduleProcessor.FilterExistingTrashcanEntries(ctx, filter)
	return append(entries, processor.TrashcanEntry{BackupID: "B", Source: "shared"}, processor.TrashcanEntry{BackupID: "A", Source: "fresh"}), err
}

func TestTrashcanFirstDeletePreservesOtherEntries(t *testing.T) {
	ctx := t.Context()
	service, backup, trash := trashcanFixture(t)
	client := &trashcanStorage{}
	now := time.Now().UTC()
	require.NoError(t, trash.Add(ctx, "A", "fresh", now))
	require.NoError(t, trash.Add(ctx, "A", "shared", now))
	require.NoError(t, trash.Add(ctx, "B", "shared", now))
	service.scheduleProcessor = extraTrashcanResults{service.scheduleProcessor}

	require.NoError(t, service.processCloudStorageEvents(ctx, backup, client, nil, logging.Create))
	deletion := logging.BucketObjectEvent{Type: logging.Delete, ObjectName: "new", Timestamp: now}
	require.NoError(t, service.syncTrashcan(ctx, backup, singleBucketEvent{deletion}, client))
	require.Empty(t, client.deleted)
	require.Equal(t, []string{"A-sink/new -> .trashcan_A/new"}, client.moved)

	create := logging.BucketObjectEvent{Type: logging.Create, ObjectName: "shared", Timestamp: now.Add(time.Second)}
	require.NoError(t, service.processCloudStorageEvents(ctx, backup, client, []logging.BucketObjectEvent{create}, logging.Create))
	require.Equal(t, []string{"A-sink/.trashcan_A/shared"}, client.deleted)
	for _, entry := range []repository.SourceTrashcan{{BackupID: "A", Source: "fresh"}, {BackupID: "B", Source: "shared"}, {BackupID: "A", Source: "new"}} {
		found, err := trash.FilterExistingEntries(ctx, []repository.SourceTrashcan{entry})
		require.NoError(t, err)
		require.Len(t, found, 1)
	}
	found, err := trash.FilterExistingEntries(ctx, []repository.SourceTrashcan{{BackupID: "A", Source: "shared"}})
	require.NoError(t, err)
	require.Empty(t, found)
}

func TestTrashcanReplayCannotDeleteNewerEntry(t *testing.T) {
	ctx := t.Context()
	service, backup, trash := trashcanFixture(t)
	client := &trashcanStorage{}
	now := time.Now().UTC()
	require.NoError(t, trash.Add(ctx, "A", "new", now))
	create := logging.BucketObjectEvent{Type: logging.Create, ObjectName: "new", Timestamp: now.Add(-time.Hour)}
	require.NoError(t, service.processCloudStorageEvents(ctx, backup, client, []logging.BucketObjectEvent{create}, logging.Create))
	require.Empty(t, client.deleted)
}

func TestTrashcanDatabaseFailureStopsCheckpointAndExpiry(t *testing.T) {
	ctx := t.Context()
	service, backup, trash := trashcanFixture(t)
	client := &trashcanStorage{}
	sp := service.scheduleProcessor
	before, err := sp.GetBackupForID(ctx, backup.ID)
	require.NoError(t, err)
	now := before.LastCleanupTime.Add(time.Minute)
	require.NoError(t, trash.Add(ctx, backup.ID, "shared", now.AddDate(0, 0, -35)))
	reader := singleBucketEvent{logging.BucketObjectEvent{Type: logging.Delete, ObjectName: "shared", Timestamp: now}}
	failure := errors.New("database write failed")
	service.scheduleProcessor = failedTrashcanWrite{sp, failure}

	require.ErrorIs(t, service.syncTrashcan(ctx, backup, reader, client), failure)
	require.Len(t, client.moved, 1)
	require.Empty(t, client.deleted)
	after, err := sp.GetBackupForID(ctx, backup.ID)
	require.NoError(t, err)
	require.Equal(t, before.LastCleanupTime, after.LastCleanupTime)

	service.scheduleProcessor = sp
	require.NoError(t, service.syncTrashcan(ctx, backup, reader, client))
	require.Empty(t, client.deleted)
	after, err = sp.GetBackupForID(ctx, backup.ID)
	require.NoError(t, err)
	require.Equal(t, now, after.LastCleanupTime)
}

func TestTrashcanNewDeletionRestartsRecoveryPeriod(t *testing.T) {
	ctx := t.Context()
	service, backup, trash := trashcanFixture(t)
	client := &trashcanStorage{}
	now := time.Now().UTC().Truncate(time.Microsecond)
	require.NoError(t, trash.Add(ctx, "A", "shared", now.AddDate(0, 0, -35)))
	events := []logging.BucketObjectEvent{{Type: logging.Delete, ObjectName: "shared", Timestamp: now}}
	// A retry after saving the entry but before saving the cursor must be safe.
	for range 2 {
		require.NoError(t, service.processCloudStorageEvents(ctx, backup, client, events, logging.Delete))
	}
	require.Len(t, client.moved, 1)
	require.NoError(t, service.deleteExpiredTrashcanEntries(ctx, backup, client))
	require.Empty(t, client.deleted)
	found, err := trash.FilterExistingEntries(ctx, []repository.SourceTrashcan{{BackupID: "A", Source: "shared"}})
	require.NoError(t, err)
	require.Len(t, found, 1)
	require.Equal(t, now, found[0].CreatedTimestamp)
}

func TestTrashcanExpiryOnlyDeletesOwnedExpiredObjectsFromSink(t *testing.T) {
	ctx := t.Context()
	service, backup, trash := trashcanFixture(t)
	client := &trashcanStorage{}
	now := time.Now().UTC()
	old := now.AddDate(0, 0, -35)
	require.NoError(t, trash.Add(ctx, "A", "expired", old))
	require.NoError(t, trash.Add(ctx, "A", "shared", now))
	require.NoError(t, trash.Add(ctx, "B", "shared", old))

	require.NoError(t, service.deleteExpiredTrashcanEntries(ctx, backup, client))
	require.Equal(t, []string{"A-sink/.trashcan_A/expired"}, client.deleted)
	found, err := trash.FilterExistingEntries(ctx, []repository.SourceTrashcan{{BackupID: "A", Source: "shared"}, {BackupID: "B", Source: "shared"}})
	require.NoError(t, err)
	require.Len(t, found, 2)
	found, err = trash.FilterExistingEntries(ctx, []repository.SourceTrashcan{{BackupID: "A", Source: "expired"}})
	require.NoError(t, err)
	require.Empty(t, found)
}

func TestTrashcanExpiryCannotDeleteANewerMoveAtTheSamePath(t *testing.T) {
	ctx := t.Context()
	service, backup, trash := trashcanFixture(t)
	client := &trashcanStorage{}
	now := time.Now().UTC().Truncate(time.Microsecond)
	require.NoError(t, trash.Add(ctx, backup.ID, "shared", now.AddDate(0, 0, -35)))
	old, err := trash.GetBefore(ctx, backup.ID, 4)
	require.NoError(t, err)
	require.Len(t, old, 1)

	// A second worker replaced the tracked copy after the expiry scan.
	require.NoError(t, trash.Add(ctx, backup.ID, "shared", now))
	service.scheduleProcessor = staleExpiryScan{service.scheduleProcessor, old}
	require.NoError(t, service.deleteExpiredTrashcanEntries(ctx, backup, client))
	require.Empty(t, client.deleted)
	entries, err := trash.FilterExistingEntries(ctx, []repository.SourceTrashcan{{BackupID: backup.ID, Source: "shared"}})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, now, entries[0].CreatedTimestamp)
}

func TestConcurrentTrashcanMovesOnlyApplyTheSameDeletionOnce(t *testing.T) {
	ctx := t.Context()
	_, backup, trash := trashcanFixture(t)
	entry := repository.SourceTrashcan{BackupID: backup.ID, Source: "shared", CreatedTimestamp: time.Now().UTC().Truncate(time.Microsecond)}
	var moves atomic.Int32
	var workers sync.WaitGroup
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		workers.Go(func() {
			<-start
			results <- trash.Apply(ctx, entry, repository.Add, func() error {
				moves.Add(1)
				return nil
			})
		})
	}
	close(start)
	workers.Wait()
	close(results)
	for err := range results {
		require.NoError(t, err)
	}
	require.Equal(t, int32(1), moves.Load())
	tracked, err := trash.FilterExistingEntries(ctx, []repository.SourceTrashcan{entry})
	require.NoError(t, err)
	require.Equal(t, []repository.SourceTrashcan{entry}, tracked)
}

func TestTransientTrashcanMoveRollsBackAndRetriesTheAuditEvent(t *testing.T) {
	ctx := t.Context()
	service, backup, trash := trashcanFixture(t)
	before, err := service.scheduleProcessor.GetBackupForID(ctx, backup.ID)
	require.NoError(t, err)
	deletedAt := before.LastCleanupTime.Add(time.Minute)
	event := singleBucketEvent{logging.BucketObjectEvent{Type: logging.Delete, ObjectName: "new", Timestamp: deletedAt}}
	failure := errors.New("storage unavailable")
	client := &trashcanStorage{err: failure}
	filter := []repository.SourceTrashcan{{BackupID: backup.ID, Source: "new"}}
	require.ErrorIs(t, service.syncTrashcan(ctx, backup, event, client), failure)
	tracked, err := trash.FilterExistingEntries(ctx, filter)
	require.NoError(t, err)
	require.Empty(t, tracked)
	after, err := service.scheduleProcessor.GetBackupForID(ctx, backup.ID)
	require.NoError(t, err)
	require.Equal(t, before.LastCleanupTime, after.LastCleanupTime)

	client.err = nil
	require.NoError(t, service.syncTrashcan(ctx, after, event, client))
	after, err = service.scheduleProcessor.GetBackupForID(ctx, backup.ID)
	require.NoError(t, err)
	require.Equal(t, deletedAt, after.LastCleanupTime)
	tracked, err = trash.FilterExistingEntries(ctx, filter)
	require.NoError(t, err)
	require.Len(t, tracked, 1)
	require.Equal(t, deletedAt, tracked[0].CreatedTimestamp)
	require.Equal(t, []string{"A-sink/new -> .trashcan_A/new", "A-sink/new -> .trashcan_A/new"}, client.moved)
}

func TestTrashcanFailureKeepsTrackingUntilObjectIsGone(t *testing.T) {
	ctx := t.Context()
	service, backup, trash := trashcanFixture(t)
	failure := errors.New("storage unavailable")
	client := &trashcanStorage{err: failure}
	now := time.Now().UTC()
	require.NoError(t, trash.Add(ctx, "A", "expired", now.AddDate(0, 0, -35)))
	create := logging.BucketObjectEvent{Type: logging.Create, ObjectName: "expired", Timestamp: now}
	del := logging.BucketObjectEvent{Type: logging.Delete, ObjectName: "new", Timestamp: now}
	require.ErrorIs(t, service.processCloudStorageEvents(ctx, backup, client, []logging.BucketObjectEvent{del}, logging.Delete), failure)
	require.ErrorIs(t, service.processCloudStorageEvents(ctx, backup, client, []logging.BucketObjectEvent{create}, logging.Create), failure)
	require.ErrorIs(t, service.deleteExpiredTrashcanEntries(ctx, backup, client), failure)
	filter := []repository.SourceTrashcan{{BackupID: "A", Source: "expired"}}
	found, err := trash.FilterExistingEntries(ctx, filter)
	require.NoError(t, err)
	require.Len(t, found, 1)
	client.err = fmt.Errorf("already removed: %w", storage.ErrObjectNotExist)
	require.NoError(t, service.deleteExpiredTrashcanEntries(ctx, backup, client))
	found, err = trash.FilterExistingEntries(ctx, filter)
	require.NoError(t, err)
	require.Empty(t, found)
}
