package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRestoreUsesLiveSuccessfulHistory(t *testing.T) {
	for _, strategy := range []Strategy{Snapshot, Mirror} {
		t.Run(strategy.String(), func(t *testing.T) {
			ctx, store := prepareTest(t)
			repo := &defaultJobRepository{storageService: store}
			start := time.Now().UTC().Add(-time.Hour)
			backups := []Backup{{ID: "a", Type: BigQuery, Strategy: strategy}, {ID: "b", Type: BigQuery, Strategy: strategy}}
			jobs := []Job{
				{ID: "ffff-old", BackupID: "a", Source: "orders", Status: FinishedOk},
				{ID: "bbbb-other", BackupID: "a", Source: "items", Status: FinishedOk},
				{ID: "0000-new", BackupID: "a", Source: "orders", Status: FinishedOk},
				{ID: "zzzz-failed", BackupID: "a", Source: "orders", Status: FinishedError},
				{ID: "zzzz-deleted", BackupID: "a", Source: "items", Status: FinishedOk, EntityAudit: EntityAudit{DeletedTimestamp: start.Add(time.Hour)}},
				{ID: "foreign", BackupID: "b", Source: "orders", Status: FinishedOk},
			}
			var metadata []SourceMetadata
			var links []SourceMetadataJob
			for i := range jobs {
				j := &jobs[i]
				j.CreatedTimestamp = start.Add(time.Duration(i) * time.Minute)
				if strategy == Mirror {
					metadata = append(metadata, SourceMetadata{ID: i + 1, BackupID: j.BackupID, Source: j.Source, Operation: Add.String(), CreatedTimestamp: j.CreatedTimestamp})
					links = append(links, SourceMetadataJob{SourceMetadataID: i + 1, JobId: j.ID})
				}
			}
			require.NoError(t, setDatabase(store, backups, jobs, metadata, links))
			for ref, want := range map[string][]string{
				"": {"0000-new", "bbbb-other"}, "ffff-old": {"ffff-old"}, "bbbb-other": {"ffff-old", "bbbb-other"},
			} {
				got, err := repo.GetBackupRestoreJobs(ctx, "a", ref)
				require.NoError(t, err)
				var ids []string
				for _, j := range got {
					ids = append(ids, j.ID)
				}
				require.ElementsMatch(t, want, ids, "reference %q", ref)
			}
			for _, ref := range []string{"foreign", "zzzz-failed", "zzzz-deleted", "unknown"} {
				got, err := repo.GetBackupRestoreJobs(ctx, "a", ref)
				require.Error(t, err, ref)
				require.Empty(t, got)
			}
		})
	}
}

func TestRestoreRespectsMirrorDeletionBoundary(t *testing.T) {
	ctx, store := prepareTest(t)
	repo := &defaultJobRepository{storageService: store}
	start := time.Now().UTC().Add(-time.Hour)
	require.NoError(t, setDatabase(store, []Backup{{ID: "a", Strategy: Mirror}},
		[]Job{{ID: "orders", BackupID: "a", Source: "orders", Status: FinishedOk}, {ID: "items", BackupID: "a", Source: "items", Status: FinishedOk}},
		[]SourceMetadata{
			{ID: 1, BackupID: "a", Source: "orders", Operation: Add.String(), CreatedTimestamp: start},
			{ID: 2, BackupID: "a", Source: "items", Operation: Add.String(), CreatedTimestamp: start.Add(time.Minute)},
			{ID: 3, BackupID: "a", Source: "orders", Operation: Delete.String(), CreatedTimestamp: start.Add(2 * time.Minute)},
		}, []SourceMetadataJob{{SourceMetadataID: 1, JobId: "orders"}, {SourceMetadataID: 2, JobId: "items"}}))
	jobs, err := repo.GetBackupRestoreJobs(ctx, "a", "")
	require.NoError(t, err)
	require.Len(t, jobs, 1)
	require.Equal(t, "items", jobs[0].ID)
	jobs, err = repo.GetBackupRestoreJobs(ctx, "a", "items")
	require.NoError(t, err)
	require.Len(t, jobs, 2)
	_, err = store.DB().Model(&SourceMetadata{ID: 4, BackupID: "a", Source: "orders", Operation: Add.String(), CreatedTimestamp: start.Add(3 * time.Minute)}).Insert()
	require.NoError(t, err)
	jobs, err = repo.GetBackupRestoreJobs(ctx, "a", "")
	require.Error(t, err, "an unexported recreation is incomplete")
	require.Len(t, jobs, 1)
	require.Equal(t, "items", jobs[0].ID)
}

func TestMirrorRecoveryPagesOnlyOfferValidRestorePoints(t *testing.T) {
	ctx, store := prepareTest(t)
	repo := &defaultJobRepository{storageService: store}
	now := time.Now().UTC()
	backups := []Backup{{ID: "a", Type: BigQuery, Strategy: Mirror}, {ID: "b", Type: BigQuery, Strategy: Mirror}}
	var jobs []Job
	for _, id := range []string{"valid1", "valid2", "unlinked", "wrong-backup", "wrong-source", "retired", "delete"} {
		jobs = append(jobs, Job{ID: id, BackupID: "a", Type: BigQuery, Status: FinishedOk, Source: id, EntityAudit: EntityAudit{CreatedTimestamp: now}})
	}
	metadata := []SourceMetadata{
		{ID: 1, BackupID: "a", Source: "valid1", Operation: Add.String(), CreatedTimestamp: now},
		{ID: 2, BackupID: "a", Source: "valid2", Operation: Add.String(), CreatedTimestamp: now},
		{ID: 3, BackupID: "b", Source: "wrong-backup", Operation: Add.String(), CreatedTimestamp: now},
		{ID: 4, BackupID: "a", Source: "another-table", Operation: Add.String(), CreatedTimestamp: now},
		{ID: 5, BackupID: "a", Source: "retired", Operation: Add.String(), CreatedTimestamp: now, DeletedTimestamp: now},
		{ID: 6, BackupID: "a", Source: "delete", Operation: Delete.String(), CreatedTimestamp: now},
	}
	var links []SourceMetadataJob
	for i, job := range []string{"valid1", "valid2", "wrong-backup", "wrong-source", "retired", "delete"} {
		links = append(links, SourceMetadataJob{SourceMetadataID: i + 1, JobId: job})
	}
	require.NoError(t, setDatabase(store, backups, jobs, metadata, links))
	count, err := repo.GetRecoverableJobCountForBackupID(ctx, "a")
	require.NoError(t, err)
	require.Equal(t, 2, count)
	for i, want := range []string{"valid2", "valid1"} {
		page, err := repo.GetJobsForBackupID(ctx, "a", Page{Size: 1, Number: i}, FinishedOk)
		require.NoError(t, err)
		require.Len(t, page, 1)
		require.Equal(t, want, page[0].ID)
		_, err = repo.GetBackupRestoreJobs(ctx, "a", page[0].ID)
		require.ErrorIs(t, err, ErrIncompleteRestore, "sources with retired or mismatched links are missing")
	}
	all, err := repo.GetJobsForBackupID(ctx, "a", Page{Size: AllJobs})
	require.NoError(t, err)
	require.Len(t, all, len(jobs), "job history remains available for diagnosis and cleanup")
}
