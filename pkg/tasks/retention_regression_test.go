package tasks

import (
	"io"
	"net/http"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/stretchr/testify/require"
)

func TestMaintenanceAppliesTTLChangeMadeDuringSnapshotUpdate(t *testing.T) {
	ctx := t.Context()
	httpMockHandler.Start()
	defer httpMockHandler.Stop()
	secrets := secret.NewEnvSecretProvider()
	store, err := service.NewStorageService(ctx, secrets)
	require.NoError(t, err)
	backups, err := repository.NewBackupRepository(ctx, secrets)
	require.NoError(t, err)
	b := &repository.Backup{ID: "local-1", Type: repository.BigQuery, Strategy: repository.Snapshot, Status: repository.Finished}
	b.Dataset = "sales"
	b.TargetProject = "target"
	b.UseNativeTableSnapshots = true
	b.SnapshotOptions.LifetimeInDays = 10
	_, err = backups.AddBackup(ctx, b)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := store.DB().Exec("DELETE FROM backup_maintenance_tasks WHERE backup_id = ?", b.ID)
		require.NoError(t, err)
		require.NoError(t, deleteBackup(b.ID))
	})
	edit := func(days uint) error {
		return backups.UpdateBackup(ctx, repository.UpdateFields{BackupID: b.ID, SnapshotTTL: &days})
	}
	require.NoError(t, edit(30))

	const tables = "https://bigquery.googleapis.com/bigquery/v2/projects/target/datasets/bkp_sales_local_1/tables"
	const snapshot = tables + "/snapshot_job_orders"
	httpmock.RegisterResponder("GET", tables, httpmock.NewStringResponder(200, `{"tables":[{"type":"SNAPSHOT","tableReference":{"tableId":"snapshot_job_orders"}}]}`))
	defer httpmock.RegisterResponder("GET", tables, nil)
	httpmock.RegisterResponder("GET", snapshot, httpmock.NewStringResponder(200, `{"creationTime":"1700000000000","expirationTime":"1700864000000"}`))
	defer httpmock.RegisterResponder("GET", snapshot, nil)
	var patches []string
	httpmock.RegisterResponder("PATCH", snapshot, func(req *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		patches = append(patches, string(body))
		if len(patches) == 1 {
			// While the first worker holds the lease, the user removes expiration.
			if err := edit(0); err != nil {
				return nil, err
			}
		}
		return httpmock.NewStringResponse(200, "{}"), nil
	})
	defer httpmock.RegisterResponder("PATCH", snapshot, nil)
	worker, err := newMaintenanceService(ctx, &MockImpersonatedTokenConfigProvider{TargetPrincipal: "backup@example.com"}, secrets)
	require.NoError(t, err)
	require.NoError(t, worker.Run(ctx))
	require.Len(t, patches, 2)
	require.JSONEq(t, `{"expirationTime":"1702592000000"}`, patches[0])
	require.JSONEq(t, `{"expirationTime":null}`, patches[1])
	claimed, err := worker.worker.RunOnce(ctx)
	require.NoError(t, err)
	require.False(t, claimed)
}
