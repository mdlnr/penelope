package repository

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// Exercise the deployed v1.0.9 schema with existing work, independently of
// the fresh-install migration path exercised by each test package.
func TestDispatchMigrationPreservesRunningTransfersAndMaintenanceLeases(t *testing.T) {
	_, store := prepareTest(t)
	tx, err := store.DB().Begin()
	require.NoError(t, err)
	defer func() { require.NoError(t, tx.Rollback()) }()
	exec := func(sql string) {
		t.Helper()
		_, err := tx.Exec(sql)
		require.NoError(t, err)
	}
	exec("CREATE SCHEMA upgrade_test")
	exec("SET LOCAL search_path TO upgrade_test")
	const root = "../../resources/migrations"
	apply := func(path string) {
		t.Helper()
		script, err := os.ReadFile(path)
		require.NoError(t, err)
		exec(string(script))
	}
	files, err := filepath.Glob(filepath.Join(root, "V1.0.[0-9]__*.sql"))
	require.NoError(t, err)
	require.Len(t, files, 10)
	for _, path := range files {
		apply(path)
	}
	exec(`
INSERT INTO backups (id,type,status,strategy) VALUES ('old','CloudStorage','Prepared','Snapshot'), ('native','BigQuery','Prepared','Snapshot');
INSERT INTO jobs (id,backup_id,type,status,cloudstorage_transfer_job_id) VALUES
	('transfer','old','CloudStorage','Pending','transferJobs/existing'),('queued','native','BigQuery','NotScheduled',NULL);
INSERT INTO backup_maintenance_tasks (backup_id,task_name,locked_by,lock_token,lease_expires_at,last_heartbeat_at)
VALUES ('native','update_table_snapshot_expiration_date','worker','12345678-1234-1234-1234-123456789012',now()+interval '1 hour',now());`)
	apply(filepath.Join(root, "V1.1.0__coalesce_snapshot_expiration.sql"))
	apply(filepath.Join(root, "V1.1.1__job_dispatch_and_transfer_runs.sql"))
	var jobs []Job
	require.NoError(t, tx.Model(&jobs).Order("id ASC").Select())
	require.Len(t, jobs, 2)
	require.Equal(t, NotScheduled, jobs[0].Status)
	require.Equal(t, Pending, jobs[1].Status)
	require.Equal(t, "transferJobs/existing", jobs[1].CloudStorageID.String())
	for _, j := range jobs {
		require.Empty(t, j.CloudStorageOperationID)
		require.Empty(t, j.DispatchToken)
		require.True(t, j.DispatchUntil.IsZero())
		require.Zero(t, j.DispatchGeneration)
	}
	task := new(BackupMaintenanceTask)
	require.NoError(t, tx.Model(task).Select())
	require.Equal(t, "worker", *task.LockedBy)
	require.Equal(t, "12345678-1234-1234-1234-123456789012", task.LockToken.String())
	require.False(t, task.RerunRequested)
	require.Nil(t, task.FinishedTimestamp)
}
