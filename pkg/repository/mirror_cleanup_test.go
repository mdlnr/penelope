package repository

import (
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMirrorObjectPatternMatchesOnlySelectedPartitionAndJob(t *testing.T) {
	pattern := regexp.MustCompile(BuildObjectStoragePathPattern("sales", "orders$20240101", "job"))
	require.True(t, pattern.MatchString("dataset/sales/table/orders$20240101/job-000000000001.avro"))
	require.False(t, pattern.MatchString("dataset/sales/table/orders$20240102/job-000000000001.avro"))
	require.False(t, pattern.MatchString("dataset/sales/table/orders$20240101/job-other-000000000001.avro"))
	require.False(t, pattern.MatchString("dataset/sales/table/orders$20240101/job-000000000001.avro.bak"))
}

func TestMirrorCleanupRequiresConfirmedSuccessor(t *testing.T) {
	now := time.Now().UTC()
	old := now.AddDate(0, 0, -42)
	later := now.AddDate(0, 0, -35)
	recent := now.AddDate(0, 0, -1)
	withinGrace := now.AddDate(0, 0, -28).Add(30 * time.Minute)
	const source = "orders$20240101"
	type revision struct {
		created         time.Time
		status          JobStatus
		backup          string
		deleteMarker    bool
		deletedJob      bool
		deletedMetadata bool
	}
	good := revision{created: old, status: FinishedOk}
	failed := revision{created: later, status: FinishedError}
	replacement := revision{created: recent, status: FinishedOk}
	for _, tc := range []struct {
		name    string
		history []revision
		expired []int
	}{
		{"only copy", []revision{good}, nil},
		{"same source in another backup", []revision{good, {created: later, status: FinishedOk, backup: "B"}}, nil},
		{"failed export", []revision{good, failed}, nil},
		{"unfinished export", []revision{good, {created: later, status: Pending}}, nil},
		{"metadata without a job", []revision{good, {created: later}}, nil},
		{"soft-deleted job", []revision{good, {created: later, status: FinishedOk, deletedJob: true}}, nil},
		{"soft-deleted metadata", []revision{good, {created: later, status: FinishedOk, deletedMetadata: true}}, nil},
		{"successful retry", []revision{good, failed, replacement}, []int{1}},
		{"timestamp tie uses metadata ID", []revision{good, good}, []int{1}},
		{"young revision", []revision{replacement, replacement}, nil},
		{"recent deletion", []revision{good, {created: recent, deleteMarker: true}}, nil},
		{"last half hour of deletion grace", []revision{good, {created: withinGrace, deleteMarker: true}}, nil},
		{"failed then recent deletion", []revision{good, failed, {created: recent, deleteMarker: true}}, nil},
		{"expired deletion", []revision{good, {created: later, deleteMarker: true}}, []int{1, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, store := prepareTest(t)
			backups := []Backup{{ID: "A", Type: BigQuery, Strategy: Mirror}, {ID: "B", Type: BigQuery, Strategy: Mirror}}
			var metadata []SourceMetadata
			var jobs []Job
			var links []SourceMetadataJob
			for i, rev := range tc.history {
				if rev.backup == "" {
					rev.backup = "A"
				}
				sm := SourceMetadata{ID: i + 1, BackupID: rev.backup, Source: source, CreatedTimestamp: rev.created, Operation: Update.String()}
				if i == 0 {
					sm.Operation = Add.String()
				}
				if rev.deleteMarker {
					sm.Operation = Delete.String()
				}
				if rev.deletedMetadata {
					sm.DeletedTimestamp = now
				}
				metadata = append(metadata, sm)
				if rev.status != "" {
					job := Job{ID: fmt.Sprintf("job-%d", sm.ID), BackupID: sm.BackupID, Source: source, Type: BigQuery, Status: rev.status}
					if rev.deletedJob {
						job.DeletedTimestamp = now
					}
					jobs = append(jobs, job)
					links = append(links, SourceMetadataJob{SourceMetadataID: sm.ID, JobId: job.ID})
				}
			}
			require.NoError(t, setDatabase(store, backups, jobs, metadata, links))
			repo := &defaultBackupRepository{storageService: store}
			revisions, err := repo.GetExpiredBigQueryMirrorRevisions(ctx, 4)
			require.NoError(t, err)
			var expired []int
			for _, r := range revisions {
				expired = append(expired, r.SourceMetadataID)
				require.Equal(t, "A", r.BackupID)
				if tc.history[r.SourceMetadataID-1].deleteMarker {
					require.Empty(t, r.JobID)
				} else {
					require.Equal(t, fmt.Sprintf("job-%d", r.SourceMetadataID), r.JobID)
				}
			}
			require.ElementsMatch(t, tc.expired, expired)
		})
	}
}

func TestMirrorTTLOnlyExpiresOwnedLiveExportsAndDeleteMarkers(t *testing.T) {
	ctx, store := prepareTest(t)
	backup := Backup{ID: "A", Type: BigQuery, Strategy: Mirror, Status: Prepared, MirrorOptions: MirrorOptions{LifetimeInDays: 1}}
	other := backup
	other.ID = "B"
	other.MirrorOptions.LifetimeInDays = 0
	snapshot := backup
	snapshot.ID, snapshot.Strategy = "C", Snapshot
	old := time.Now().UTC().Add(-48 * time.Hour)
	var metadata []SourceMetadata
	var jobs []Job
	var links []SourceMetadataJob
	for i, tt := range []struct {
		backup, jobBackup, jobSource string
		status                       JobStatus
	}{
		{"A", "A", "orders", FinishedOk},
		{"A", "B", "orders", FinishedOk},
		{"A", "A", "another-table", FinishedOk},
		{"A", "A", "orders", FinishedError},
		{"B", "B", "orders", FinishedOk},
		{"C", "C", "orders", FinishedOk},
	} {
		id := fmt.Sprintf("export-%d", i)
		metadata = append(metadata, SourceMetadata{ID: i + 1, BackupID: tt.backup, Source: "orders", CreatedTimestamp: old, Operation: Add.String()})
		jobs = append(jobs, Job{ID: id, BackupID: tt.jobBackup, Type: BigQuery, Source: tt.jobSource, Status: tt.status})
		links = append(links, SourceMetadataJob{SourceMetadataID: i + 1, JobId: id})
	}
	metadata = append(metadata, SourceMetadata{ID: 7, BackupID: "A", Source: "dropped", CreatedTimestamp: old, Operation: Delete.String()},
		SourceMetadata{ID: 8, BackupID: "A", Source: "unlinked", CreatedTimestamp: old, Operation: Add.String()})
	require.NoError(t, setDatabase(store, []Backup{backup, other, snapshot}, jobs, metadata, links))
	repo := &defaultBackupRepository{storageService: store}
	revisions, err := repo.GetExpiredBigQueryMirrorRevisions(ctx, 4)
	require.NoError(t, err)
	require.Len(t, revisions, 2)
	got := map[int]string{}
	for _, r := range revisions {
		require.Equal(t, "A", r.BackupID)
		got[r.SourceMetadataID] = r.JobID
	}
	require.Equal(t, map[int]string{1: "export-0", 7: ""}, got)
	require.NoError(t, repo.UpdateBackup(ctx, UpdateFields{BackupID: backup.ID, MirrorTTL: new(uint(0))}))
	revisions, err = repo.GetExpiredBigQueryMirrorRevisions(ctx, 4)
	require.NoError(t, err)
	require.Empty(t, revisions)
}
