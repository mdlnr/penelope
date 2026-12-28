package tasks

import (
	"net/http"
	"testing"
	"time"

	"github.com/jarcoal/httpmock"
	"github.com/ottogroup/penelope/pkg/http/mock"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/stretchr/testify/require"
)

func TestMirrorCleanupRechecksTTLBeforeDeletingTheOnlyExport(t *testing.T) {
	ctx := t.Context()
	httpMockHandler.Start()
	defer httpMockHandler.Stop()
	f := newPreparationFixture(t, repository.BigQuery, repository.Mirror)
	require.NoError(t, f.backups.UpdateBackup(ctx, repository.UpdateFields{BackupID: f.b.ID, MirrorTTL: new(uint(1))}))
	job := &repository.Job{ID: "only", BackupID: f.b.ID, Source: "orders", Type: f.b.Type, Status: repository.FinishedOk}
	require.NoError(t, f.jobs.AddJob(ctx, job))
	metadata, err := f.sources.Add(ctx, []*repository.SourceMetadata{{
		BackupID: f.b.ID, Source: job.Source, Operation: repository.Add.String(), CreatedTimestamp: time.Now().Add(-48 * time.Hour),
	}})
	require.NoError(t, err)
	require.NoError(t, f.links.Add(ctx, metadata[0].ID, job.ID))
	expired, err := f.backups.GetExpiredBigQueryMirrorRevisions(ctx, maxMirrorRevisionLifetimeInWeeks)
	require.NoError(t, err)
	require.Len(t, expired, 1)

	require.NoError(t, f.backups.UpdateBackup(ctx, repository.UpdateFields{BackupID: f.b.ID, MirrorTTL: new(uint(0))}))
	cleanup, err := newCleanupExpiredSinkService(ctx, &MockImpersonatedTokenConfigProvider{}, secret.NewEnvSecretProvider())
	require.NoError(t, err)
	httpmock.ZeroCallCounters()
	require.ErrorContains(t, cleanup.deleteBigQueryRevision(ctx, expired[0]), "retention changed")
	require.Zero(t, httpmock.GetTotalCallCount())
	jobs, err := f.jobs.GetBackupRestoreJobs(ctx, f.b.ID, "")
	require.NoError(t, err)
	require.Len(t, jobs, 1)
	require.Equal(t, job.ID, jobs[0].ID)
}

func TestPartitionCleanupRetiresOnlyTheDeletedExport(t *testing.T) {
	ctx := t.Context()
	httpMockHandler.Start()
	defer httpMockHandler.Stop()
	f := newPreparationFixture(t, repository.BigQuery, repository.Mirror)
	const partition = "orders$20260101"
	const objectPrefix = "dataset/sales/table/" + partition + "/job-"
	const shard = objectPrefix + "0000.avro"
	job := &repository.Job{ID: "job", BackupID: f.b.ID, Source: partition, Type: f.b.Type, Status: repository.FinishedOk}
	require.NoError(t, f.jobs.AddJob(ctx, job))
	metadata, err := f.sources.Add(ctx, []*repository.SourceMetadata{{
		BackupID: f.b.ID, Source: partition, Operation: repository.Add.String(),
	}})
	require.NoError(t, err)
	require.NoError(t, f.links.Add(ctx, metadata[0].ID, job.ID))
	revision := &repository.MirrorRevision{BackupID: f.b.ID, SourceMetadataID: metadata[0].ID, JobID: job.ID,
		BigqueryDataset: "sales", Source: partition, TargetProject: "local-project", TargetSink: "sink"}
	credentials := secret.NewEnvSecretProvider()
	cleanup, err := newCleanupExpiredSinkService(ctx, &MockImpersonatedTokenConfigProvider{}, credentials)
	require.NoError(t, err)
	var prefixes, deleted []string
	var removed bool
	httpmock.RegisterResponder("GET", "=~/storage/v1/b/.*/o", func(req *http.Request) (*http.Response, error) {
		prefixes = append(prefixes, req.URL.Query().Get("prefix"))
		items := []map[string]string{
			{"name": "dataset/sales/table/orders$20260102/job-0000.avro"},
			{"name": objectPrefix + "other-0000.avro"},
			{"name": shard + ".bak"},
		}
		if !removed {
			items = append(items, map[string]string{"name": shard})
		}
		return httpmock.NewJsonResponse(200, map[string]any{"items": items})
	})
	defer httpMockHandler.Register(mock.ObjectsExistsHTTPMock)
	code := http.StatusForbidden
	httpmock.RegisterResponder("DELETE", "=~/storage/v1/b", func(req *http.Request) (*http.Response, error) {
		deleted = append(deleted, req.URL.Path)
		removed = code == http.StatusNoContent
		return httpmock.NewStringResponse(code, "{}"), nil
	})
	defer httpMockHandler.Register(mock.SinkDeletedHTTPMock)
	assertTracked := func(live bool) {
		t.Helper()
		got, err := f.jobs.GetJob(ctx, job.ID)
		require.NoError(t, err)
		require.Equal(t, live, got != nil, "job visibility")
		latest, err := f.sources.GetLastByBackupID(ctx, f.b.ID)
		require.NoError(t, err)
		require.Len(t, latest, 1)
		require.Equal(t, live, latest[0].DeletedTimestamp.IsZero(), "metadata visibility")
	}
	require.Error(t, cleanup.deleteBigQueryRevision(ctx, revision))
	assertTracked(true)

	// A DB failure after deleting the object must leave the entire revision retryable.
	db, err := service.NewStorageService(ctx, credentials)
	require.NoError(t, err)
	_, err = db.DB().Exec("ALTER TABLE source_metadata ADD CONSTRAINT test_keep_revision CHECK (id <> ? OR audit_deleted_timestamp IS NULL)", revision.SourceMetadataID)
	require.NoError(t, err)
	func() {
		defer func() {
			_, err := db.DB().Exec("ALTER TABLE source_metadata DROP CONSTRAINT test_keep_revision")
			require.NoError(t, err)
		}()
		code = http.StatusNoContent
		require.ErrorContains(t, cleanup.deleteBigQueryRevision(ctx, revision), "test_keep_revision")
		assertTracked(true)
	}()
	require.NoError(t, cleanup.deleteBigQueryRevision(ctx, revision))
	assertTracked(false)
	require.Equal(t, []string{objectPrefix, objectPrefix, objectPrefix}, prefixes)
	const path = "/storage/v1/b/sink/o/" + shard
	require.Equal(t, []string{path, path}, deleted)
}
