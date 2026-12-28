package rest

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/ottogroup/penelope/pkg/http/auth/model"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/stretchr/testify/require"
)

func TestBackupHealth(t *testing.T) {
	store, err := service.NewStorageService(t.Context(), secret.NewEnvSecretProvider())
	require.NoError(t, err)
	db := store.DB()
	_, err = db.Exec(`
		INSERT INTO backups (id, project, type, status, strategy, bigquery_dataset, cloudstorage_bucket,
			recovery_point_objective, snapshot_frequency_in_hours, last_scheduled_timestamp, description) VALUES
		('health-a', 'health-reader', 'BigQuery', 'Prepared', 'Snapshot', 'sales', NULL, 4, 2, now()-interval '6 hours', 'private description'),
		('health-b', 'health-owner', 'CloudStorage', 'Prepared', 'Mirror', NULL, 'archive', 2, 0, now(), ''),
		('health-c', 'health-denied', 'BigQuery', 'Prepared', 'Snapshot', 'secret', NULL, 2, 1, now(), '');
		INSERT INTO jobs (id, backup_id, type, source, status, audit_created_timestamp) VALUES
		('old-success', 'health-a', 'BigQuery', 'orders', 'FinishedOk', now()-interval '30 hours'),
		('old-failure', 'health-a', 'BigQuery', 'orders', 'FinishedError', now()-interval '26 hours'),
		('pending', 'health-a', 'BigQuery', 'orders', 'Pending', now()-interval '3 hours'),
		('queued', 'health-a', 'BigQuery', 'orders', 'NotScheduled', now()-interval '2 hours'),
		('recent-failure', 'health-a', 'BigQuery', 'users', 'Error', now()-interval '2 hours'),
		('recent-success', 'health-a', 'BigQuery', 'users', 'FinishedOk', now()-interval '1 hour'),
		('hidden', 'health-c', 'BigQuery', 'orders', 'Error', now()-interval '1 hour')`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := db.Exec(`DELETE FROM jobs WHERE backup_id IN ('health-a','health-b','health-c');
			DELETE FROM backups WHERE id IN ('health-a','health-b','health-c')`)
		require.NoError(t, err)
	})

	const path = "/api/backups/health"
	server := restAPIFactoryWithRealFactory(t, []model.ProjectRoleBinding{
		{Project: "health-reader", Role: model.Viewer}, {Project: "health-owner", Role: model.Owner},
		{Project: "health-denied", Role: model.None}, {Project: "health-empty", Role: model.Viewer},
	}, nil, nil, nil)
	defer server.Close()
	read := func(query string) repository.HealthReport {
		t.Helper()
		resp, body := get(t, server, path+query)
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		require.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
		require.NotContains(t, body, "health-denied")
		require.NotContains(t, body, "private description")
		var report repository.HealthReport
		require.NoError(t, json.Unmarshal([]byte(body), &report))
		require.Equal(t, 24*time.Hour, report.AsOf.Sub(report.Since))
		return report
	}
	all := read("?size=1")
	require.Equal(t, repository.HealthTotals{
		TotalBackups: 2, OverdueBackups: 1, TotalRows: 3, FailedJobs: 1,
		UnresolvedSources: 1, StuckJobs: 2, AtRiskSources: 1, UnknownSources: 1,
	}, all.Totals)
	require.Equal(t, 3, all.MatchingRows)
	require.Len(t, all.Sources, 1)
	row := all.Sources[0]
	require.Equal(t, "health-reader", row.Project)
	require.Equal(t, "sales", row.Dataset)
	require.Equal(t, "old-failure", row.FailureID)
	require.Equal(t, "pending", row.StuckID)
	require.Zero(t, row.FailuresInWindow)
	require.Equal(t, "resolved", read("?size=1&page=1").Sources[0].Failure)
	for key, source := range map[string]string{
		"unresolved_sources": "orders", "stuck_jobs": "orders", "overdue_backups": "orders",
		"rpo_at_risk_sources": "orders", "failed_jobs_in_window": "users", "rpo_unknown_sources": "archive",
	} {
		filtered := read("?indicator=" + key)
		require.Equal(t, all.Totals, filtered.Totals, key)
		require.Equal(t, source, filtered.Sources[0].Source, key)
		require.Equal(t, len(filtered.Sources), filtered.MatchingRows)
	}
	noMatch := read("?project=health-owner&indicator=stuck_jobs")
	require.Equal(t, 1, noMatch.Totals.TotalBackups)
	require.Zero(t, noMatch.MatchingRows)
	require.Equal(t, []repository.ProjectSourceHealth{}, noMatch.Sources)
	require.Equal(t, repository.HealthTotals{}, read("?project=health-empty").Totals)
	for _, query := range []string{"?size=0", "?size=101", "?page=-1", "?page=oops", "?page=1000001", "?indicator=bad", "?project=a&project=b"} {
		resp, _ := get(t, server, path+query)
		require.Equal(t, http.StatusBadRequest, resp.StatusCode, query)
	}
	for _, project := range []string{"health-denied", "unlisted"} {
		resp, _ := get(t, server, path+"?project="+project)
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
	}
	noAccess := restAPIFactoryWithRealFactory(t, nil, nil, nil, nil)
	defer noAccess.Close()
	resp, _ := get(t, noAccess, path)
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}
