package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTrashcanCleanupHasOneSchedulerAndOneWorker(t *testing.T) {
	ctx, store := prepareTest(t)
	repo := &defaultBackupRepository{storageService: store}
	b := &Backup{ID: "primary", Status: Prepared, Type: CloudStorage, Strategy: Mirror, SinkOptions: SinkOptions{TargetProject: "sink-project", Sink: "sink"}}
	require.NoError(t, setBackups(store, []*Backup{b, {ID: "other"}}))
	entries := &defaultSourceTrashcan{storageService: store}
	for _, id := range []string{"primary", "other"} {
		require.NoError(t, entries.Add(ctx, id, "orders", time.Now().UTC().Add(-time.Hour)))
	}
	for _, next := range []TrashcanCleanupStatus{ScheduledTrashcanCleanupStatus, InProgressCleanupTrashcanCleanupStatus} {
		start := make(chan struct{})
		results := make(chan error, 8)
		for range cap(results) {
			go func() {
				<-start
				results <- repo.MarkTrashcanCleanup(ctx, b.ID, TrashcanCleanup{Status: next})
			}()
		}
		close(start)
		successes := 0
		for range cap(results) {
			if err := <-results; err == nil {
				successes++
			}
		}
		require.Equal(t, 1, successes, next)
	}
	moved := false
	entry := SourceTrashcan{BackupID: b.ID, Source: "new", CreatedTimestamp: time.Now().UTC()}
	err := entries.Apply(ctx, entry, Add, func() error { moved = true; return nil })
	require.Error(t, err)
	require.False(t, moved)
	current, err := repo.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	started := current.TrashcanCleanup.StartRunningTimestamp
	require.ErrorIs(t, repo.MarkTrashcanCleanup(ctx, b.ID, TrashcanCleanup{Status: NoopCleanupTrashcanCleanupStatus, StartRunningTimestamp: started.Add(-time.Hour)}), ErrTrashcanCleanupConflict)
	require.NoError(t, repo.MarkTrashcanCleanup(ctx, b.ID, TrashcanCleanup{Status: NoopCleanupTrashcanCleanupStatus, StartRunningTimestamp: started}))
	got, err := entries.GetBefore(ctx, b.ID, 0)
	require.NoError(t, err)
	require.Empty(t, got)
	got, err = entries.GetBefore(ctx, "other", 0)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.NoError(t, entries.Apply(ctx, entry, Add, func() error { moved = true; return nil }))
	require.True(t, moved)
}

func TestTrashcanWorkerRechecksEligibilityAfterScan(t *testing.T) {
	ctx, store := prepareTest(t)
	repo := &defaultBackupRepository{storageService: store}
	b := &Backup{ID: "scheduled", Type: CloudStorage, Strategy: Mirror, Status: Prepared, SinkOptions: SinkOptions{TargetProject: "target", Sink: "sink"}, TrashcanCleanup: TrashcanCleanup{Status: ScheduledTrashcanCleanupStatus}}
	require.NoError(t, setBackups(store, []*Backup{b}))
	queue, err := repo.GetBackupsByCleanupTrashcanStatus(ctx, ScheduledTrashcanCleanupStatus)
	require.NoError(t, err)
	require.Len(t, queue, 1)
	require.NoError(t, repo.MarkStatus(ctx, b.ID, ToDelete))
	require.Error(t, repo.MarkTrashcanCleanup(ctx, b.ID, TrashcanCleanup{Status: InProgressCleanupTrashcanCleanupStatus}))
	queue, err = repo.GetBackupsByCleanupTrashcanStatus(ctx, ScheduledTrashcanCleanupStatus)
	require.NoError(t, err)
	require.Empty(t, queue)
}

func TestPendingDeletionWaitsForRunningTrashcanCleanup(t *testing.T) {
	ctx, store := prepareTest(t)
	repo := &defaultBackupRepository{storageService: store}
	b := &Backup{ID: "deleting", Type: CloudStorage, Strategy: Mirror, Status: Prepared,
		SinkOptions: SinkOptions{TargetProject: "target", Sink: "sink"}}
	require.NoError(t, setBackups(store, []*Backup{b}))
	require.NoError(t, repo.MarkTrashcanCleanup(ctx, b.ID, TrashcanCleanup{Status: ScheduledTrashcanCleanupStatus}))
	start := time.Now().UTC().Truncate(time.Microsecond)
	require.NoError(t, repo.MarkTrashcanCleanup(ctx, b.ID, TrashcanCleanup{Status: InProgressCleanupTrashcanCleanupStatus, StartRunningTimestamp: start}))
	require.NoError(t, repo.MarkStatus(ctx, b.ID, ToDelete))
	expired, err := repo.GetExpired(ctx, CloudStorage)
	require.NoError(t, err)
	require.Empty(t, expired)
	require.NoError(t, repo.MarkTrashcanCleanup(ctx, b.ID, TrashcanCleanup{Status: NoopCleanupTrashcanCleanupStatus, StartRunningTimestamp: start}))
	expired, err = repo.GetExpired(ctx, CloudStorage)
	require.NoError(t, err)
	require.Len(t, expired, 1)
	require.Equal(t, b.ID, expired[0].ID)
}
