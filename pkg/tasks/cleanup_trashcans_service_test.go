package tasks

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jarcoal/httpmock"
	"github.com/ottogroup/penelope/pkg/http/mock"
	"github.com/ottogroup/penelope/pkg/provider"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func manualCleanupFixture(t *testing.T) *cleanupTrashcansService {
	t.Helper()
	svc, err := newCleanupTrashcansService(t.Context(), provider.NewDefaultImpersonatedTokenConfigProvider(), secret.NewEnvSecretProvider())
	require.NoError(t, err)
	return svc
}

func addTrashcanBackup(t *testing.T, svc *cleanupTrashcansService, id string, change func(*repository.Backup)) *repository.Backup {
	t.Helper()
	b := &repository.Backup{ID: id, Status: repository.Prepared, Type: repository.CloudStorage, Strategy: repository.Mirror,
		SourceProject: "source", SinkOptions: repository.SinkOptions{TargetProject: id, Sink: "sink-" + id},
		TrashcanCleanup: repository.TrashcanCleanup{Status: repository.ScheduledTrashcanCleanupStatus, LastScheduled: time.Now().UTC()},
	}
	if change != nil {
		change(b)
	}
	_, err := svc.backupRepository.AddBackup(t.Context(), b)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, deleteBackup(b.ID)) })
	return b
}

func TestCleanupTrashcansService_Schedule(t *testing.T) {
	httpMockHandler.Start()
	defer httpMockHandler.Stop()
	svc := manualCleanupFixture(t)
	b := addTrashcanBackup(t, svc, "manual", nil)
	defer httpMockHandler.Register(mock.ObjectsExistsHTTPMock)
	listed := false
	httpmock.RegisterResponder("GET", "=~/storage/v1/b/.*/o", func(req *http.Request) (*http.Response, error) {
		listed = true
		assert.Equal(t, ".trashcan_manual/", req.URL.Query().Get("prefix"))
		return httpmock.NewStringResponse(http.StatusOK, `{"items":[]}`), nil
	})
	svc.Run(t.Context())
	got, err := svc.backupRepository.GetBackup(t.Context(), b.ID)
	require.NoError(t, err)
	require.True(t, listed)
	require.Equal(t, repository.NoopCleanupTrashcanCleanupStatus, got.TrashcanCleanup.Status, got.TrashcanCleanup.ErrorMessage)
	require.True(t, got.TrashcanCleanup.StartRunningTimestamp.IsZero())
}

func TestCleanupTrashcansService_Noop(t *testing.T) {
	svc := manualCleanupFixture(t)
	for _, state := range []repository.TrashcanCleanupStatus{repository.NoopCleanupTrashcanCleanupStatus, repository.ErrorCleanupTrashcanCleanupStatus, repository.InProgressCleanupTrashcanCleanupStatus} {
		addTrashcanBackup(t, svc, state.String(), func(b *repository.Backup) {
			b.TrashcanCleanup.Status = state
			b.TrashcanCleanup.StartRunningTimestamp = time.Now().UTC()
		})
	}
	addTrashcanBackup(t, svc, "unsupported", func(b *repository.Backup) { b.Type = repository.BigQuery })
	addTrashcanBackup(t, svc, "crash", func(b *repository.Backup) {
		b.Status = repository.ToDelete
		b.TrashcanCleanup.Status = repository.InProgressCleanupTrashcanCleanupStatus
		b.TrashcanCleanup.StartRunningTimestamp = time.Now().UTC().Add(-2 * trashcanCleanupTimeout)
	})
	svc.newClient = func(context.Context, string) (gcs.CloudStorageClient, error) {
		t.Fatal("unexpected cloud operation")
		return nil, nil
	}
	svc.Run(t.Context())
	for _, state := range []repository.TrashcanCleanupStatus{repository.NoopCleanupTrashcanCleanupStatus, repository.ErrorCleanupTrashcanCleanupStatus, repository.InProgressCleanupTrashcanCleanupStatus} {
		b, err := svc.backupRepository.GetBackup(t.Context(), state.String())
		require.NoError(t, err)
		require.Equal(t, state, b.TrashcanCleanup.Status)
	}
	crashed, err := svc.backupRepository.GetBackup(t.Context(), "crash")
	require.NoError(t, err)
	require.Equal(t, repository.ErrorCleanupTrashcanCleanupStatus, crashed.TrashcanCleanup.Status)
	require.Contains(t, crashed.TrashcanCleanup.ErrorMessage, "timed out")
}

type manualTrashcanClient struct {
	gcs.CloudStorageClient
	prefix, marker       string
	deleteErr, markerErr error
	closed               bool
}

func (c *manualTrashcanClient) DeleteObjectWithPrefix(_ context.Context, bucket, prefix string) error {
	c.prefix = bucket + "/" + prefix
	return c.deleteErr
}
func (c *manualTrashcanClient) CreateObject(_ context.Context, bucket, name, _ string) error {
	c.marker = bucket + "/" + name
	return c.markerErr
}
func (c *manualTrashcanClient) Close(context.Context) { c.closed = true }

func TestTrashcanCleanupErrorsAllowRetryAndOtherBackups(t *testing.T) {
	svc := manualCleanupFixture(t)
	ctx := t.Context()
	clients := map[string]*manualTrashcanClient{
		"init":    nil,
		"delete":  {deleteErr: errors.New("cannot delete")},
		"marker":  {markerErr: errors.New("cannot create marker")},
		"success": {},
	}
	for id := range clients {
		addTrashcanBackup(t, svc, id, nil)
	}
	svc.newClient = func(ctx context.Context, id string) (gcs.CloudStorageClient, error) {
		current, err := svc.backupRepository.GetBackup(ctx, id)
		require.NoError(t, err)
		require.Equal(t, repository.InProgressCleanupTrashcanCleanupStatus, current.TrashcanCleanup.Status)
		if clients[id] == nil {
			return nil, errors.New("cannot initialize client")
		}
		return clients[id], nil
	}
	svc.Run(ctx)
	for id, client := range clients {
		b, err := svc.backupRepository.GetBackup(ctx, id)
		require.NoError(t, err)
		if client != nil {
			require.True(t, client.closed)
			require.Equal(t, "sink-"+id+"/.trashcan_"+id+"/", client.prefix)
			if client.deleteErr != nil {
				require.Empty(t, client.marker)
			} else {
				require.Equal(t, client.prefix+"THIS_TRASHCAN_CONTAINS_DELETED_OBJECTS_FROM_SOURCE", client.marker)
			}
		}
		if id == "success" {
			require.Equal(t, repository.NoopCleanupTrashcanCleanupStatus, b.TrashcanCleanup.Status)
			continue
		}
		require.Equal(t, repository.ErrorCleanupTrashcanCleanupStatus, b.TrashcanCleanup.Status)
		require.Contains(t, b.TrashcanCleanup.ErrorMessage, "cannot")
		require.True(t, b.TrashcanCleanup.StartRunningTimestamp.IsZero())
		require.NoError(t, svc.backupRepository.MarkTrashcanCleanup(ctx, id, repository.TrashcanCleanup{Status: repository.ScheduledTrashcanCleanupStatus}))
		clients[id] = &manualTrashcanClient{}
	}
	svc.Run(ctx)
	for id := range clients {
		b, err := svc.backupRepository.GetBackup(ctx, id)
		require.NoError(t, err)
		require.Equal(t, repository.NoopCleanupTrashcanCleanupStatus, b.TrashcanCleanup.Status)
		require.Empty(t, b.TrashcanCleanup.ErrorMessage)
	}
}
