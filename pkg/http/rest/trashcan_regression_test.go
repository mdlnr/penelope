package rest

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/ottogroup/penelope/pkg/http/auth/model"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"github.com/stretchr/testify/require"
)

func cleanupCandidate() *repository.Backup {
	b := deletingBackup()
	b.Type = repository.CloudStorage
	b.Strategy = repository.Mirror
	b.Bucket = "source"
	b.Status = repository.Prepared
	b.TrashcanCleanup.Status = repository.NoopCleanupTrashcanCleanupStatus
	return b
}

func TestTrashcanCleanupRejectsUnsupportedBackups(t *testing.T) {
	for name, change := range map[string]func(*repository.Backup){
		"native snapshot": func(b *repository.Backup) {
			b.Type = repository.BigQuery
			b.Strategy = repository.Snapshot
			b.UseNativeTableSnapshots = true
		},
		"BigQuery mirror":   func(b *repository.Backup) { b.Type = repository.BigQuery },
		"bucket snapshot":   func(b *repository.Backup) { b.Strategy = repository.Snapshot },
		"missing sink":      func(b *repository.Backup) { b.Sink = "" },
		"provisioning":      func(b *repository.Backup) { b.Status = repository.Provisioning },
		"pending deletion":  func(b *repository.Backup) { b.Status = repository.ToDelete },
		"deleted":           func(b *repository.Backup) { b.Status = repository.BackupDeleted },
		"deleted timestamp": func(b *repository.Backup) { b.DeletedTimestamp = time.Now().UTC() },
	} {
		t.Run(name, func(t *testing.T) {
			b := cleanupCandidate()
			change(b)
			server, repo := updateFixture(t, b)
			res, _ := post(t, server, "/api/trashcans/"+b.ID+"/clean_up", nil)
			require.Equal(t, http.StatusBadRequest, res.StatusCode)
			current, err := repo.GetBackup(t.Context(), b.ID)
			require.NoError(t, err)
			require.Equal(t, repository.NoopCleanupTrashcanCleanupStatus, current.TrashcanCleanup.Status)
		})
	}
}

func TestTrashcanCleanupOwnerRetryAndDuplicateRequests(t *testing.T) {
	b := cleanupCandidate()
	b.Status = repository.Paused
	b.TrashcanCleanup = repository.TrashcanCleanup{Status: repository.ErrorCleanupTrashcanCleanupStatus, ErrorMessage: "last attempt failed"}
	server, repo := updateFixture(t, b)
	url := "/api/trashcans/" + b.ID + "/clean_up"
	viewer := restAPIFactoryWithRealFactory(t, []model.ProjectRoleBinding{{Role: model.Viewer, Project: b.SourceProject}}, nil, nil, nil)
	defer viewer.Close()
	httpMockHandler.RegisterLocalServer(viewer.URL)
	res, _ := post(t, viewer, url, nil)
	require.Equal(t, http.StatusForbidden, res.StatusCode)
	res, _ = post(t, server, "/api/trashcans/missing/clean_up", nil)
	require.Equal(t, http.StatusNotFound, res.StatusCode)
	res, body := post(t, server, url, nil)
	require.Equal(t, http.StatusNoContent, res.StatusCode)
	require.Empty(t, body)
	ctx := t.Context()
	current, err := repo.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	require.Equal(t, repository.ScheduledTrashcanCleanupStatus, current.TrashcanCleanup.Status)
	require.Empty(t, current.TrashcanCleanup.ErrorMessage)
	require.False(t, current.TrashcanCleanup.LastScheduled.IsZero())
	res, _ = post(t, server, url, nil)
	require.Equal(t, http.StatusConflict, res.StatusCode)
	require.NoError(t, repo.MarkTrashcanCleanup(ctx, b.ID, repository.TrashcanCleanup{Status: repository.InProgressCleanupTrashcanCleanupStatus}))
	res, _ = post(t, server, url, nil)
	require.Equal(t, http.StatusConflict, res.StatusCode)
	running, err := repo.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	require.Equal(t, repository.InProgressCleanupTrashcanCleanupStatus, running.TrashcanCleanup.Status)
	require.Equal(t, current.TrashcanCleanup.LastScheduled, running.TrashcanCleanup.LastScheduled)
	require.False(t, running.TrashcanCleanup.StartRunningTimestamp.IsZero())
	res, raw := get(t, server, buildBackupRequestPath()+"/"+b.ID)
	require.Equal(t, http.StatusOK, res.StatusCode, raw)
	var view requestobjects.BackupResponse
	require.NoError(t, json.Unmarshal([]byte(raw), &view))
	require.Equal(t, "InProgress", view.TrashcanCleanupStatus)
	require.Equal(t, current.TrashcanCleanup.LastScheduled.Format(time.RFC3339), view.TrashcanCleanupLastScheduledTime)
	require.Empty(t, view.TrashcanCleanupErrorMessage)
}
