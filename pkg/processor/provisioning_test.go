package processor

import (
	"context"
	"errors"
	"testing"

	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/repository/memory"
	"github.com/ottogroup/penelope/pkg/service/bigquery"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/stretchr/testify/require"
)

type unavailableSink struct{ gcs.CloudStorageClient }

func (unavailableSink) DoesBucketExist(_ context.Context, project, _ string) (bool, error) {
	return project == "source", nil
}
func (unavailableSink) CreateBucket(context.Context, gcs.CloudStorageBucket) error {
	return errors.New("cannot create bucket")
}

type unavailableDataset struct{ bigquery.Client }

func (unavailableDataset) DoesDatasetExists(_ context.Context, project, _ string) (bool, error) {
	if project == "source" {
		return true, nil
	}
	return false, errors.New("cannot create dataset")
}
func TestFailedInitialSetupDoesNotPublishRunnableBackup(t *testing.T) {
	for _, tc := range []struct {
		name   string
		typ    repository.BackupType
		native bool
	}{
		{"transfer", repository.CloudStorage, false}, {"extract", repository.BigQuery, false}, {"native", repository.BigQuery, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &memory.BackupRepository{}
			var creator creatingProcessorImpl
			if tc.typ == repository.CloudStorage {
				creator = &cloudStorageProcessorImpl{BackupRepository: repo, CloudStorage: unavailableSink{}}
			} else {
				creator = &bigQueryProcessorImpl{BackupRepository: repo, CloudStorage: unavailableSink{}, BigQuery: unavailableDataset{}}
			}
			b := &repository.Backup{ID: "backup", SourceProject: "source", Type: tc.typ, Strategy: repository.Snapshot, Status: repository.NotStarted}
			b.UseNativeTableSnapshots = tc.native
			got, err := creator.process(t.Context(), b)
			require.NoError(t, err)
			require.Equal(t, b.ID, got.ID)
			require.Equal(t, repository.Provisioning, got.Status)
			runnable, err := repo.GetScheduledBackups(t.Context(), tc.typ)
			require.NoError(t, err)
			require.Empty(t, runnable)
		})
	}
}
