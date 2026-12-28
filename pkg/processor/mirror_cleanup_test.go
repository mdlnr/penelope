package processor

import (
	"errors"
	"testing"

	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/service/bigquery"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/googleapi"
)

func TestMirrorTableLookupFailureDoesNotRecordDeletion(t *testing.T) {
	for _, tc := range []struct {
		name        string
		err         error
		gone        bool
		partitioned bool
	}{
		{name: "empty metadata"},
		{name: "permission denied", err: &googleapi.Error{Code: 403}},
		{name: "timeout", err: errors.New("request timed out")},
		{name: "missing partition query job", err: &googleapi.Error{Code: 404}, partitioned: true},
		{name: "confirmed missing", err: &googleapi.Error{Code: 404}, gone: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			backup := newBigQueryMirrorBackup("mirror", "sales", []string{"orders"})
			fixture := givenATestContext()
			fixture.BigQuery.fDoesDatasetExists = true
			if tc.partitioned {
				fixture.BigQuery.fDoesTableHasPartitions = true
				fixture.BigQuery.Err = tc.err
			} else {
				fixture.BigQuery.fGetTableErr = tc.err
			}
			_, err := fixture.BackupRepository.AddBackup(ctx, backup)
			require.NoError(t, err)
			original := &repository.SourceMetadata{BackupID: backup.ID, Source: "orders", Operation: repository.Add.String()}
			_, err = fixture.SourceMetadataRepository.Add(ctx, []*repository.SourceMetadata{original})
			require.NoError(t, err)

			err = givenABigQueryJobCreatorWithTestContext(fixture).PrepareJobs(ctx, backup)
			last, readErr := fixture.SourceMetadataRepository.GetLastByBackupID(ctx, backup.ID)
			require.NoError(t, readErr)
			require.Len(t, last, 1)
			if tc.gone {
				require.NoError(t, err)
				require.Equal(t, repository.Delete.String(), last[0].Operation)
			} else {
				if tc.err == nil {
					require.ErrorContains(t, err, "empty table metadata")
				} else {
					require.ErrorIs(t, err, tc.err)
				}
				require.Equal(t, original, last[0])
			}
		})
	}
}

func TestMirrorRecreatedTableWithSameChecksumGetsNewExport(t *testing.T) {
	ctx := t.Context()
	backup := newBigQueryMirrorBackup("mirror", "sales", []string{"orders"})
	fixture := givenATestContext()
	fixture.BigQuery.fDoesDatasetExists = true
	fixture.BigQuery.fGetTable = &bigquery.Table{Name: "orders", Checksum: "unchanged"}
	_, err := fixture.BackupRepository.AddBackup(ctx, backup)
	require.NoError(t, err)
	_, err = fixture.SourceMetadataRepository.Add(ctx, []*repository.SourceMetadata{
		{BackupID: backup.ID, Source: "orders", Operation: repository.Delete.String(), SourceChecksum: "unchanged"},
	})
	require.NoError(t, err)
	require.NoError(t, givenABigQueryJobCreatorWithTestContext(fixture).PrepareJobs(ctx, backup))
	jobs, err := fixture.MemoryJobRepository.ListNotScheduledJobsForBackup(ctx, backup.ID)
	require.NoError(t, err)
	require.Len(t, jobs, 1)
	require.Equal(t, "orders", jobs[0].Source)
}
