package processor

import (
	"testing"

	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/stretchr/testify/require"
)

func TestNativeRestoreUsesBackupDataset(t *testing.T) {
	backup := &repository.Backup{ID: "backup-1", Type: repository.BigQuery, SourceProject: "src"}
	backup.Dataset, backup.TargetProject, backup.UseNativeTableSnapshots = "sales", "dest", true
	res := mapToRestoreResponse(backup, []*repository.Job{{ID: "job-1", Source: "orders"}})
	require.Len(t, res.RestoreActions, 1)
	require.Contains(t, res.RestoreActions[0].Action, `"dest:bkp_sales_backup_1.snapshot_job_1_orders" "src:sales.orders"`)
}
