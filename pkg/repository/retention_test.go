package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNativeRetentionEditsCoalesceEvenDuringMaintenance(t *testing.T) {
	ctx, storage := prepareTest(t)
	repo := &defaultBackupRepository{storageService: storage}
	queue := &defaultBackupMaintenanceTaskRepository{storageService: storage}
	b := createBackup("native", Prepared, BigQuery)
	b.UseNativeTableSnapshots = true
	b.Strategy = Snapshot
	b.SnapshotOptions.LifetimeInDays = 10
	_, err := repo.AddBackup(ctx, b)
	require.NoError(t, err)
	edit := func(days uint) {
		t.Helper()
		require.NoError(t, repo.UpdateBackup(ctx, UpdateFields{BackupID: b.ID, SnapshotTTL: &days}))
	}
	claim := func() *BackupMaintenanceTask {
		t.Helper()
		task, err := queue.Claim(ctx, "test", time.Minute)
		require.NoError(t, err)
		return task
	}
	edit(10)
	require.NoError(t, repo.UpdateBackup(ctx, UpdateFields{BackupID: b.ID, Status: Paused}))
	require.Nil(t, claim(), "pausing and unchanged retention must not enqueue work")
	edit(30)
	edit(15)
	first := claim()
	require.NotNil(t, first)
	require.Equal(t, UpdateTableSnapshotExpirationDate, first.TaskName)
	require.Equal(t, float64(15), first.TaskParameters[ExpirationInDays])
	edit(12)
	edit(0)
	require.Nil(t, claim(), "do not steal a running lease")
	require.NoError(t, queue.Finish(ctx, first.ID, *first.LockToken))
	next := claim()
	require.NotNil(t, next)
	require.Equal(t, first.ID, next.ID)
	require.Equal(t, float64(0), next.TaskParameters[ExpirationInDays])
	require.NoError(t, queue.Finish(ctx, next.ID, *next.LockToken))
	require.Nil(t, claim())
	got, err := repo.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	require.Zero(t, got.SnapshotOptions.LifetimeInDays)
}

func TestNativeRetentionFailureRollsBackBackup(t *testing.T) {
	ctx, storage := prepareTest(t)
	repo := &defaultBackupRepository{storageService: storage}
	b := createBackup("native-rollback", Prepared, BigQuery)
	b.UseNativeTableSnapshots = true
	b.Strategy = Snapshot
	b.SnapshotOptions.LifetimeInDays = 10
	_, err := repo.AddBackup(ctx, b)
	require.NoError(t, err)
	_, err = storage.DB().Exec("ALTER TABLE backup_maintenance_tasks ADD CONSTRAINT test_reject_task CHECK (backup_id <> ?)", b.ID)
	require.NoError(t, err)
	defer func() {
		_, err := storage.DB().Exec("ALTER TABLE backup_maintenance_tasks DROP CONSTRAINT test_reject_task")
		require.NoError(t, err)
	}()
	err = repo.UpdateBackup(ctx, UpdateFields{BackupID: b.ID, SnapshotTTL: new(uint(30))})
	require.ErrorContains(t, err, "test_reject_task")
	got, err := repo.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	require.Equal(t, uint(10), got.SnapshotOptions.LifetimeInDays)
}
