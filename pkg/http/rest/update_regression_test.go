package rest

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jarcoal/httpmock"
	"github.com/ottogroup/penelope/pkg/http/auth/model"
	"github.com/ottogroup/penelope/pkg/http/mock"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func updateFixture(t *testing.T, backup *repository.Backup) (*httptest.Server, repository.BackupRepository) {
	t.Helper()
	return backupFixtureWithSource(t, backup, mockSourceTokenProvider)
}

func backupFixtureWithSource(t *testing.T, backup *repository.Backup, source *mockSourceGCPProjectProvider) (*httptest.Server, repository.BackupRepository) {
	t.Helper()
	httpMockHandler.Start()
	t.Cleanup(httpMockHandler.Stop)
	s := restAPIFactoryWithRealFactory(t, []model.ProjectRoleBinding{{Role: model.Owner, Project: defaultProjectID}},
		&mockBackupProvider{Backup: "gcp-project-backup"},
		&MockImpersonatedTokenConfigProvider{TargetPrincipal: "backup-project@local-test-prod.iam.gserviceaccount.com"}, source)
	t.Cleanup(s.Close)
	httpMockHandler.RegisterLocalServer(s.URL)
	repo, err := repository.NewBackupRepository(t.Context(), secret.NewEnvSecretProvider())
	require.NoError(t, err)
	_, err = repo.AddBackup(t.Context(), backup)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, deleteBackup(backup.ID)) })
	return s, repo
}

func updateViaAPI(t *testing.T, s *httptest.Server, fields map[string]any) {
	t.Helper()
	fields["backup_id"] = deletingBackupID
	resp, body := patch(t, s, buildBackupRequestPath(), fields)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
}

func TestStatusOnlyPatchPreservesSelectionAndRetention(t *testing.T) {
	b := deletingBackup()
	b.Status = repository.Prepared
	b.Table = []string{"orders"}
	b.ExcludedTables = []string{"secret"}
	b.IncludePath = []string{"in/"}
	b.ExcludePath = []string{"out/"}
	b.SnapshotOptions = repository.SnapshotOptions{LifetimeInDays: 10, FrequencyInHours: 24}
	b.ArchiveTTM = 7
	s, repo := updateFixture(t, b)
	httpmock.ZeroCallCounters()
	defer func() {
		for request, count := range httpmock.GetCallCountInfo() {
			if count > 0 {
				assert.NotContains(t, request, "/storage/v1/b/")
			}
		}
	}()
	for _, next := range []repository.BackupStatus{repository.Paused, repository.NotStarted, repository.ToDelete} {
		updateViaAPI(t, s, map[string]any{"status": next})
		got, err := repo.GetBackup(t.Context(), b.ID)
		require.NoError(t, err)
		assert.Equal(t, next, got.Status)
		assert.True(t, got.DeletedTimestamp.IsZero())
		assert.Equal(t, b.BackupOptions, got.BackupOptions)
		assert.Equal(t, b.SnapshotOptions, got.SnapshotOptions)
		assert.Equal(t, b.ArchiveTTM, got.ArchiveTTM)
	}
}

func TestLifecyclePatchPreservesOmittedValuesAndHonorsZero(t *testing.T) {
	for _, strategy := range []repository.Strategy{repository.Snapshot, repository.Mirror} {
		t.Run(strategy.String(), func(t *testing.T) {
			b := deletingBackup()
			b.Strategy = strategy
			b.Type = repository.CloudStorage
			b.IncludePath = []string{"orders/"}
			b.ExcludePath = []string{"orders/tmp/"}
			b.SnapshotOptions.LifetimeInDays = 10
			b.MirrorOptions.LifetimeInDays = 10
			b.ArchiveTTM = 7
			s, repo := updateFixture(t, b)
			httpMockHandler.Register(mock.BucketAttrsHTTPMock)
			var rules []json.RawMessage
			t.Cleanup(func() { httpMockHandler.Register(mock.PatchBucketAttrsHTTPMock) })
			httpmock.RegisterResponder("PATCH", "=~/storage/v1/b/.*", func(req *http.Request) (*http.Response, error) {
				var patch struct {
					Lifecycle struct{ Rule json.RawMessage }
				}
				if err := json.NewDecoder(req.Body).Decode(&patch); err != nil {
					return nil, err
				}
				rules = append(rules, patch.Lifecycle.Rule)
				return httpmock.NewStringResponse(200, "{}"), nil
			})
			key := "snapshot_ttl"
			if strategy == repository.Mirror {
				key = "mirror_ttl"
			}
			updateViaAPI(t, s, map[string]any{"archive_ttm": 0, "include_path": []string{}})
			got, err := repo.GetBackup(t.Context(), b.ID)
			require.NoError(t, err)
			assert.Empty(t, got.IncludePath)
			assert.Equal(t, b.ExcludePath, got.ExcludePath)
			assert.Zero(t, got.ArchiveTTM)
			assert.Equal(t, uint(10), got.SnapshotOptions.LifetimeInDays)
			assert.Equal(t, uint(10), got.MirrorOptions.LifetimeInDays)
			require.Len(t, rules, 1)
			assert.JSONEq(t, `[{"action":{"type":"Delete"},"condition":{"age":10}}]`, string(rules[0]))
			updateViaAPI(t, s, map[string]any{key: 0})
			got, err = repo.GetBackup(t.Context(), b.ID)
			require.NoError(t, err)
			if strategy == repository.Mirror {
				assert.Zero(t, got.MirrorOptions.LifetimeInDays)
			} else {
				assert.Zero(t, got.SnapshotOptions.LifetimeInDays)
			}
			require.Len(t, rules, 2)
			assert.JSONEq(t, "[]", string(rules[1]))
		})
	}
}

func TestSourceDeletedBackupCanResumeOrRetireButCannotBypassCleanup(t *testing.T) {
	b := deletingBackup()
	b.Status = repository.BackupSourceDeleted
	s, repo := updateFixture(t, b)
	updateViaAPI(t, s, map[string]any{"status": repository.NotStarted})
	resp, _ := patch(t, s, buildBackupRequestPath(), map[string]any{"backup_id": b.ID, "status": repository.BackupDeleted})
	resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	got, err := repo.GetBackup(t.Context(), b.ID)
	require.NoError(t, err)
	require.Equal(t, repository.NotStarted, got.Status)
	require.NoError(t, repo.MarkStatus(t.Context(), b.ID, repository.BackupSourceDeleted))
	updateViaAPI(t, s, map[string]any{"status": repository.ToDelete})
	got, err = repo.GetBackup(t.Context(), b.ID)
	require.NoError(t, err)
	assert.Equal(t, repository.ToDelete, got.Status)
}

func TestNativeRetentionPatchQueuesOnlyTTLEdits(t *testing.T) {
	for _, test := range []struct {
		name      string
		frequency uint
	}{{"one-shot", 0}, {"scheduled", 24}} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			b := deletingBackup()
			b.UseNativeTableSnapshots = true
			b.SnapshotOptions = repository.SnapshotOptions{LifetimeInDays: 10, FrequencyInHours: test.frequency}
			s, repo := updateFixture(t, b)
			storage, err := service.NewStorageService(ctx, secret.NewEnvSecretProvider())
			require.NoError(t, err)
			t.Cleanup(func() {
				_, err := storage.DB().Exec("DELETE FROM backup_maintenance_tasks WHERE backup_id = ?", b.ID)
				require.NoError(t, err)
			})
			pending := func() []repository.BackupMaintenanceTask {
				t.Helper()
				var tasks []repository.BackupMaintenanceTask
				err := storage.DB().Model(&tasks).Where("backup_id = ?", b.ID).Select()
				require.NoError(t, err)
				return tasks
			}
			if test.frequency != 0 {
				updateViaAPI(t, s, map[string]any{"snapshot_frequency_in_hours": 48})
				got, err := repo.GetBackup(ctx, b.ID)
				require.NoError(t, err)
				require.Equal(t, uint(48), got.FrequencyInHours)
			}
			updateViaAPI(t, s, map[string]any{"status": repository.Paused})
			require.Empty(t, pending())
			for _, days := range []uint{30, 0} {
				updateViaAPI(t, s, map[string]any{"snapshot_ttl": days})
				got, err := repo.GetBackup(ctx, b.ID)
				require.NoError(t, err)
				require.Equal(t, days, got.SnapshotOptions.LifetimeInDays)
				tasks := pending()
				require.Len(t, tasks, 1)
				require.Equal(t, repository.UpdateTableSnapshotExpirationDate, tasks[0].TaskName)
				require.Equal(t, float64(days), tasks[0].TaskParameters[repository.ExpirationInDays])
			}
			updateViaAPI(t, s, map[string]any{"status": repository.ToDelete})
			require.Len(t, pending(), 1)
		})
	}
}

func TestRestoreEndpointWarnsAboutPartialResultsAndRejectsFailedReferences(t *testing.T) {
	ctx := t.Context()
	b := deletingBackup()
	b.Status = repository.BackupSourceDeleted
	b.UseNativeTableSnapshots = true
	s, _ := updateFixture(t, b)
	storage, err := service.NewStorageService(ctx, secret.NewEnvSecretProvider())
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := storage.DB().Exec("DELETE FROM jobs WHERE backup_id = ?", b.ID)
		require.NoError(t, err)
	})
	jobs, err := repository.NewJobRepository(ctx, secret.NewEnvSecretProvider())
	require.NoError(t, err)
	restore := func(ref string, wantStatus int) requestobjects.RestoreResponse {
		t.Helper()
		resp, body := get(t, s, "/api/restore/"+b.ID+"?jobIDForTimestamp="+ref)
		resp.Body.Close()
		require.Equal(t, wantStatus, resp.StatusCode, body)
		var result requestobjects.RestoreResponse
		if wantStatus == http.StatusOK {
			require.NoError(t, json.Unmarshal([]byte(body), &result))
		}
		return result
	}
	empty := restore("", http.StatusOK)
	require.Contains(t, empty.Warning, "No recoverable exports")
	require.Equal(t, []requestobjects.RestoreAction{}, empty.RestoreActions)
	start := time.Now().UTC().Add(-time.Hour)
	require.NoError(t, jobs.AddJobs(ctx, []*repository.Job{
		{ID: "first", BackupID: b.ID, Type: b.Type, Source: "orders", Status: repository.FinishedOk, EntityAudit: repository.EntityAudit{CreatedTimestamp: start}},
		{ID: "failed", BackupID: b.ID, Type: b.Type, Source: "items", Status: repository.FinishedError, EntityAudit: repository.EntityAudit{CreatedTimestamp: start.Add(time.Minute)}},
	}))
	result := restore("", http.StatusOK)
	require.Contains(t, result.Warning, "Incomplete recovery")
	require.Len(t, result.RestoreActions, 1)
	require.Contains(t, result.RestoreActions[0].Action, b.TargetProject+":"+repository.BuildSnapshotDatasetName(b.Dataset, b.ID)+".snapshot_first_orders")
	require.Empty(t, restore("first", http.StatusOK).Warning)
	restore("failed", http.StatusNotFound)
	restore("missing", http.StatusNotFound)
}

func TestMissingSourceRegistryEntryDoesNotHideRecoverableBackup(t *testing.T) {
	b := deletingBackup()
	b.Status = repository.BackupSourceDeleted
	s, _ := backupFixtureWithSource(t, b, &mockSourceGCPProjectProvider{Error: errors.New("source project removed")})
	for _, status := range []repository.BackupStatus{repository.BackupSourceDeleted, repository.NotStarted, repository.Paused} {
		if status != b.Status {
			updateViaAPI(t, s, map[string]any{"status": status})
		}
		for _, path := range []string{"/api/backups", "/api/backups/" + b.ID} {
			resp, body := get(t, s, path)
			resp.Body.Close()
			require.Equal(t, http.StatusOK, resp.StatusCode, body)
			require.Contains(t, body, b.ID)
			require.Contains(t, body, status.String())
			require.NotContains(t, body, `"data_availability_class":""`)
		}
	}
}

func TestPatchResponseAndScheduleContract(t *testing.T) {
	b := deletingBackup()
	b.FrequencyInHours = 12
	s, repo := updateFixture(t, b)
	res, _ := patch(t, s, buildBackupRequestPath(), map[string]any{"snapshot_frequency_in_hours": 48})
	require.Equal(t, http.StatusBadRequest, res.StatusCode)
	for _, field := range []string{"snapshot_frequency", "snapshot_frequency_in_hours"} {
		hours := uint(24)
		if field == "snapshot_frequency_in_hours" {
			hours = 48
		}
		res, raw := patch(t, s, buildBackupRequestPath(), map[string]any{"backup_id": b.ID, field: hours})
		require.Equal(t, http.StatusOK, res.StatusCode, raw)
		var response map[string]string
		require.NoError(t, json.Unmarshal([]byte(raw), &response))
		require.Len(t, response, 4)
		require.Equal(t, b.ID, response["backup_id"])
		require.Equal(t, b.Status.String(), response["status"])
		for _, name := range []string{"created", "updated"} {
			_, err := time.Parse(time.RFC3339, response[name])
			require.NoError(t, err)
		}
		got, err := repo.GetBackup(t.Context(), b.ID)
		require.NoError(t, err)
		require.Equal(t, hours, got.FrequencyInHours)
	}
	res, _ = patch(t, s, buildBackupRequestPath(), map[string]any{"backup_id": b.ID, "snapshot_frequency": 12, "snapshot_frequency_in_hours": 24})
	require.Equal(t, http.StatusBadRequest, res.StatusCode)
	require.NoError(t, repo.MarkDeleted(t.Context(), b.ID))
	res, raw := patch(t, s, buildBackupRequestPath(), map[string]any{"backup_id": b.ID, "status": repository.BackupDeleted})
	require.Equal(t, http.StatusOK, res.StatusCode)
	var deleted requestobjects.UpdateResponse
	require.NoError(t, json.Unmarshal([]byte(raw), &deleted))
	require.NotEmpty(t, deleted.DeletedTimestamp)
}
