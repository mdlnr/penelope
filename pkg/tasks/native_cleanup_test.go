package tasks

import (
	"net/http"
	"testing"
	"time"

	"github.com/jarcoal/httpmock"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/stretchr/testify/require"
)

func TestNativeCleanupRetriesOnlyUnfinishedSnapshots(t *testing.T) {
	t.Setenv("PENELOPE_KEEP_BIGQUERY_JOB_HISTORY", "true")
	ctx := t.Context()
	httpMockHandler.Start()
	defer httpMockHandler.Stop()
	credentials := secret.NewEnvSecretProvider()
	backups, err := repository.NewBackupRepository(ctx, credentials)
	require.NoError(t, err)
	jobs, err := repository.NewJobRepository(ctx, credentials)
	require.NoError(t, err)
	backup := cleanupBackupServiceBackup("native-1", repository.ToDelete)
	backup.Dataset = "sales"
	backup.UseNativeTableSnapshots = true
	_, err = backups.AddBackup(ctx, backup)
	require.NoError(t, err)
	defer deleteBackup(backup.ID)
	defer dropJobs(backup.ID)
	require.NoError(t, jobs.AddJob(ctx, &repository.Job{
		ID: "job-1", BackupID: backup.ID, Source: "orders", Type: repository.BigQuery, Status: repository.FinishedOk,
		ForeignJobID: repository.ForeignJobID{BigQueryID: "keep-job-history"},
	}))
	const jobURL = "=~/jobs/keep-job-history"
	for _, method := range []string{"GET", "DELETE"} {
		httpmock.RegisterResponder(method, jobURL, func(req *http.Request) (*http.Response, error) {
			t.Errorf("unexpected access to remote job metadata: %s %s", req.Method, req.URL.Path)
			return httpmock.NewStringResponse(http.StatusForbidden, "{}"), nil
		})
		defer httpmock.RegisterResponder(method, jobURL, nil)
	}
	service, err := newCleanupExpiredSinkService(ctx, &MockImpersonatedTokenConfigProvider{}, credentials)
	require.NoError(t, err)
	var paths []string
	code := http.StatusForbidden
	httpmock.RegisterResponder("DELETE", "=~/datasets/.*?/tables/snapshot_job_1_orders", func(req *http.Request) (*http.Response, error) {
		paths = append(paths, req.URL.Path)
		return httpmock.NewStringResponse(code, "{}"), nil
	})
	defer httpmock.RegisterResponder("DELETE", "=~/datasets/.*?/tables/snapshot_job_1_orders", nil)
	require.Error(t, service.cleanupBackup(ctx, backup))
	pending, err := backups.GetBackup(ctx, backup.ID)
	require.NoError(t, err)
	require.Equal(t, repository.ToDelete, pending.Status)
	job, err := jobs.GetJob(ctx, "job-1")
	require.NoError(t, err)
	require.NotNil(t, job)
	code = http.StatusNotFound
	require.NoError(t, service.cleanupBackup(ctx, pending))
	done, err := backups.GetBackup(ctx, backup.ID)
	require.NoError(t, err)
	require.Equal(t, repository.BackupDeleted, done.Status)
	job, err = jobs.GetJob(ctx, "job-1")
	require.NoError(t, err)
	require.Nil(t, job)
	require.NoError(t, service.cleanupBackup(ctx, pending))
	require.Len(t, paths, 2)
	for _, path := range paths {
		require.Contains(t, path, "/projects/local-ability-backup/datasets/bkp_sales_native_1/tables/snapshot_job_1_orders")
	}
}

func TestOneShotCleanupRechecksRetentionBeforeDeleting(t *testing.T) {
	ctx := t.Context()
	httpMockHandler.Start()
	defer httpMockHandler.Stop()
	creds := secret.NewEnvSecretProvider()
	backups, err := repository.NewBackupRepository(ctx, creds)
	require.NoError(t, err)
	b := cleanupBackupServiceBackup("expired-native", repository.Finished)
	b.Dataset = "sales"
	b.UseNativeTableSnapshots = true
	b.Strategy = repository.Snapshot
	b.SnapshotOptions = repository.SnapshotOptions{LifetimeInDays: 1}
	b.CreatedTimestamp = time.Now().UTC().Add(-48 * time.Hour)
	_, err = backups.AddBackup(ctx, b)
	require.NoError(t, err)
	defer deleteBackup(b.ID)
	defer dropJobs(b.ID)
	jobs, err := repository.NewJobRepository(ctx, creds)
	require.NoError(t, err)
	require.NoError(t, jobs.AddJob(ctx, &repository.Job{ID: "expired-job", BackupID: b.ID, Type: b.Type, Source: "orders", Status: repository.FinishedOk}))
	cleanup, err := newCleanupExpiredSinkService(ctx, &MockImpersonatedTokenConfigProvider{}, creds)
	require.NoError(t, err)
	var deletes int
	const endpoint = "=~/datasets/bkp_sales_expired_native/tables/snapshot_expired_job_orders"
	httpmock.RegisterResponder("DELETE", endpoint, func(req *http.Request) (*http.Response, error) {
		deletes++
		return httpmock.NewStringResponse(204, ""), nil
	})
	defer httpmock.RegisterResponder("DELETE", endpoint, nil)
	expired, err := backups.GetExpired(ctx, b.Type)
	require.NoError(t, err)
	require.Len(t, expired, 1)
	require.NoError(t, backups.UpdateBackup(ctx, repository.UpdateFields{BackupID: b.ID, SnapshotTTL: new(uint(0))}))
	storage, err := service.NewStorageService(ctx, creds)
	require.NoError(t, err)
	defer func() {
		_, err := storage.DB().Exec("DELETE FROM backup_maintenance_tasks WHERE backup_id = ?", b.ID)
		require.NoError(t, err)
	}()
	require.Error(t, cleanup.cleanupBackup(ctx, expired[0]))
	require.Zero(t, deletes)
	current, err := backups.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	require.Equal(t, repository.Finished, current.Status)
	require.NoError(t, backups.UpdateBackup(ctx, repository.UpdateFields{BackupID: b.ID, SnapshotTTL: new(uint(1))}))
	expired, err = backups.GetExpired(ctx, b.Type)
	require.NoError(t, err)
	require.Len(t, expired, 1)
	require.NoError(t, cleanup.cleanupBackup(ctx, expired[0]))
	require.Equal(t, 1, deletes)
	current, err = backups.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	require.Equal(t, repository.BackupDeleted, current.Status)
}
