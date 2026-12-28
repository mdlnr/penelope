package processor

import (
	"context"
	"strings"
	"testing"

	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"github.com/stretchr/testify/require"
)

func TestNativeLocationCannotProveSeparation(t *testing.T) {
	for _, source := range []string{"europe-west4", "EU", "unknown"} {
		for _, target := range []string{"", "europe-north1"} {
			var req requestobjects.ComplianceRequest
			req.Type = "bigquery"
			req.Strategy = "Snapshot"
			req.BigQueryOptions.UseNativeTableSnapshots = true
			req.TargetOptions.Region = target
			result := locationCompliance(source, req)
			require.False(t, result.Passed)
			require.Contains(t, result.Details, "source dataset location")
			require.Contains(t, result.Details, source)
		}
	}
}

func TestLocationNeedsKnownCoordinatesAndReportsBothDistances(t *testing.T) {
	var req requestobjects.ComplianceRequest
	req.Type = "CloudStorage"
	req.TargetOptions.Region = "europe-west4"
	for _, source := range []string{"", "unmapped", "EUROPE-WEST4"} {
		check := locationCompliance(source, req)
		require.False(t, check.Passed)
		require.NotContains(t, check.Details, "NaN")
	}
	req.TargetOptions.DualRegion = "unknown"
	require.False(t, locationCompliance("europe-west4", req).Passed)
	req.TargetOptions.DualRegion = "europe-north1"
	result := locationCompliance("europe-west4", req)
	require.True(t, result.Passed)
	require.Contains(t, result.Details, "europe-west4 is 0.00 km")
	require.Contains(t, result.Details, "europe-north1")
	req.TargetOptions = requestobjects.TargetOptions{}
	require.False(t, locationCompliance("EU", req).Passed)
	req.TargetOptions.Region = "eu"
	require.True(t, locationCompliance("europe-west4", req).Passed)
}

type testDestination struct{}

func (testDestination) GetSinkGCPProjectID(context.Context, string) (string, error) {
	return "sink", nil
}

func TestNativeCreationIgnoresBucketPlacement(t *testing.T) {
	creator := creatingProcessor{backupProvider: testDestination{}}
	req := requestobjects.CreateRequest{
		Type: "BigQuery", Strategy: "Snapshot",
		BigQueryOptions: requestobjects.BigQueryOptions{UseNativeTableSnapshots: true},
		TargetOptions:   requestobjects.TargetOptions{StorageClass: "ARCHIVE", Region: "europe-west1", DualRegion: "europe-west4", ArchiveTTM: 30},
	}
	b, err := creator.prepareBackupFromRequest(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, "sink", b.TargetProject)
	require.Empty(t, b.Region)
	require.Empty(t, b.DualRegion)
	require.Empty(t, b.StorageClass)
	require.Zero(t, b.ArchiveTTM)
}

func TestCreationNormalizesAcceptedTypesAndStrategies(t *testing.T) {
	creator := creatingProcessor{backupProvider: testDestination{}}
	for _, typ := range []repository.BackupType{repository.CloudStorage, repository.BigQuery} {
		for _, strategy := range []repository.Strategy{repository.Mirror, repository.Snapshot} {
			req := requestobjects.CreateRequest{
				Type: strings.ToLower(typ.String()), Strategy: strings.ToUpper(strategy.String()),
				TargetOptions: requestobjects.TargetOptions{StorageClass: "regional", Region: "EUROPE-WEST1", DualRegion: "EUROPE-WEST4"},
			}
			b, err := creator.prepareBackupFromRequest(t.Context(), req)
			require.NoError(t, err)
			require.Equal(t, typ, b.Type)
			require.Equal(t, strategy, b.Strategy)
			require.Equal(t, "europe-west1", b.Region)
			require.Equal(t, "europe-west4", b.DualRegion)
		}
	}
}
