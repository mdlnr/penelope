package processor

import (
	"testing"

	"github.com/ottogroup/penelope/pkg/provider"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"github.com/stretchr/testify/require"
)

func TestLegacyBackupReadbackUsesActualSinkCapabilities(t *testing.T) {
	b := &repository.Backup{ID: "existing", Type: repository.CloudStorage, Strategy: repository.Mirror,
		Status: repository.Prepared, SinkOptions: repository.SinkOptions{
			TargetProject: "target", Sink: "sink", StorageClass: "REGIONAL", Region: "europe-west1", DualRegion: "europe-west4",
		}}
	view := mapBackupToResponse(b, nil, provider.SourceGCPProject{})
	require.Equal(t, "Noop", view.TrashcanCleanupStatus)
	require.Equal(t, "europe-west4", view.TargetOptions.DualRegion)

	// Older native backups can have bucket options left over from the form.
	b.Type, b.Strategy, b.UseNativeTableSnapshots = repository.BigQuery, repository.Snapshot, true
	view = mapBackupToResponse(b, nil, provider.SourceGCPProject{})
	require.Equal(t, requestobjects.TargetOptions{}, view.TargetOptions)
	require.Equal(t, "target", view.SinkProject)
	require.Equal(t, "europe-west1", b.Region)
}
