package tasks

import (
	"net/http"
	"testing"
	"time"

	"github.com/jarcoal/httpmock"
	"github.com/ottogroup/penelope/pkg/http/mock"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResumedTransferCleanupRetriesAndDeletesReusedJobOnce(t *testing.T) {
	ctx := t.Context()
	httpMockHandler.Start()
	defer httpMockHandler.Stop()
	creds := secret.NewEnvSecretProvider()
	backups, err := repository.NewBackupRepository(ctx, creds)
	require.NoError(t, err)
	jobs, err := repository.NewJobRepository(ctx, creds)
	require.NoError(t, err)
	b := cleanupBackupServiceBackup("resumed", repository.Paused)
	b.Type, b.Bucket, b.FrequencyInHours = repository.CloudStorage, "source", 24
	b.LastScheduledTime = time.Now().Add(-time.Hour)
	_, err = backups.AddBackup(ctx, b)
	require.NoError(t, err)
	defer deleteBackup(b.ID)
	defer dropJobs(b.ID)
	for _, id := range []string{"older", "newer"} {
		require.NoError(t, jobs.AddJob(ctx, &repository.Job{
			ID: id, BackupID: b.ID, Type: b.Type, Source: b.Bucket, Status: repository.FinishedOk,
			ForeignJobID: repository.ForeignJobID{CloudStorageID: "transferJobs/shared", CloudStorageOperationID: "transferOperations/" + id},
		}))
	}
	for _, status := range []repository.BackupStatus{repository.NotStarted, repository.ToDelete} {
		require.NoError(t, backups.UpdateBackup(ctx, repository.UpdateFields{BackupID: b.ID, Status: status}))
	}
	expired, err := backups.GetExpired(ctx, b.Type)
	require.NoError(t, err)
	require.Len(t, expired, 1)
	var removed []string
	bucketDeleted := false
	httpmock.RegisterResponder("GET", "=~/storage/v1/b/.*/o", func(r *http.Request) (*http.Response, error) {
		assert.Equal(t, "/storage/v1/b/resumed-sink/o", r.URL.Path)
		if bucketDeleted {
			return httpmock.NewStringResponse(404, `{"error":{"code":404,"message":"bucket gone"}}`), nil
		}
		if r.URL.Query().Get("prefix") == "" {
			return httpmock.NewStringResponse(200, `{"items":[{"name":"orders"}]}`), nil
		}
		return httpmock.NewStringResponse(200, "{}"), nil
	})
	defer httpMockHandler.Register(mock.ObjectsExistsHTTPMock)
	httpmock.RegisterResponder("DELETE", "=~/storage/v1/b", func(r *http.Request) (*http.Response, error) {
		removed = append(removed, r.URL.Path)
		if r.URL.Path == "/storage/v1/b/resumed-sink" {
			bucketDeleted = true
		}
		return httpmock.NewStringResponse(204, ""), nil
	})
	defer httpMockHandler.Register(mock.SinkDeletedHTTPMock)
	const endpoint = "https://storagetransfer.googleapis.com/v1/transferJobs/shared"
	attempts := 0
	httpmock.RegisterResponder("DELETE", endpoint, func(r *http.Request) (*http.Response, error) {
		assert.Equal(t, b.TargetProject, r.URL.Query().Get("projectId"))
		attempts++
		if attempts == 1 {
			return httpmock.NewStringResponse(403, `{"error":{"code":403,"message":"delete denied"}}`), nil
		}
		return httpmock.NewStringResponse(200, "{}"), nil
	})
	defer httpmock.RegisterResponder("DELETE", endpoint, nil)
	cleanup, err := newCleanupExpiredSinkService(ctx, &MockImpersonatedTokenConfigProvider{TargetPrincipal: "backup@example.com"}, creds)
	require.NoError(t, err)
	require.ErrorContains(t, cleanup.cleanupBackup(ctx, expired[0]), "delete denied")
	pending, err := backups.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	require.Equal(t, repository.ToDelete, pending.Status)
	require.NoError(t, cleanup.cleanupBackup(ctx, pending))
	done, err := backups.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	require.Equal(t, repository.BackupDeleted, done.Status)
	require.Equal(t, []string{"/storage/v1/b/resumed-sink/o/orders", "/storage/v1/b/resumed-sink"}, removed)
	require.Equal(t, 2, attempts, "one failed attempt and one successful deletion for both runs")
	for _, id := range []string{"older", "newer"} {
		job, err := jobs.GetJob(ctx, id)
		require.NoError(t, err)
		require.Nil(t, job)
	}
}
