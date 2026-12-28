package repository

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDispatchClaimsAreExclusiveAndCheckParentState(t *testing.T) {
	ctx, db := prepareTest(t)
	repo := &defaultJobRepository{storageService: db}
	var parents []Backup
	var queue []Job
	for _, state := range []BackupStatus{NotStarted, Prepared, Paused, ToDelete, BackupDeleted, BackupSourceDeleted, Finished, Provisioning} {
		id := state.String()
		parents = append(parents, Backup{ID: id, Status: state, Type: BigQuery})
		queue = append(queue, Job{ID: id, BackupID: id, Type: BigQuery, Status: NotScheduled})
	}
	parents = append(parents, Backup{ID: "deleted", Status: Prepared, Type: BigQuery, EntityAudit: EntityAudit{DeletedTimestamp: time.Now()}})
	queue = append(queue, Job{ID: "deleted", BackupID: "deleted", Type: BigQuery, Status: NotScheduled})
	require.NoError(t, setDatabase(db, parents, queue, nil, nil))
	type result struct {
		jobs []*Job
		err  error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			<-start
			jobs, err := repo.ClaimForDispatch(ctx, BigQuery, 100)
			results <- result{jobs, err}
		})
	}
	close(start)
	wg.Wait()
	close(results)
	var claimed []string
	for r := range results {
		require.NoError(t, r.err)
		for _, job := range r.jobs {
			require.NotEmpty(t, job.DispatchToken)
			require.True(t, job.DispatchUntil.After(time.Now()))
			claimed = append(claimed, job.ID)
		}
	}
	require.ElementsMatch(t, []string{"NotStarted", "Prepared"}, claimed)
	more, err := repo.ClaimForDispatch(ctx, BigQuery, 100)
	require.NoError(t, err)
	require.Empty(t, more)
}

func TestDispatchCrashAndQuotaRetryUseDifferentGenerations(t *testing.T) {
	ctx, db := prepareTest(t)
	repo := &defaultJobRepository{storageService: db}
	require.NoError(t, setDatabase(db, []Backup{{ID: "backup", Status: Prepared, Type: BigQuery}}, []Job{{ID: "job", BackupID: "backup", Type: BigQuery, Status: NotScheduled}}, nil, nil))
	claim := func() *Job {
		t.Helper()
		jobs, err := repo.ClaimForDispatch(ctx, BigQuery, 1)
		require.NoError(t, err)
		require.Len(t, jobs, 1)
		return jobs[0]
	}
	stale := claim()
	_, err := db.DB().Exec("UPDATE jobs SET dispatch_until=clock_timestamp()-interval '1 second' WHERE id='job'")
	require.NoError(t, err)
	next := claim()
	require.NotEqual(t, stale.DispatchToken, next.DispatchToken)
	require.Equal(t, stale.DispatchGeneration, next.DispatchGeneration)
	patch := JobPatch{ID: stale.ID, Status: Scheduled, ExpectedStatus: NotScheduled, DispatchToken: stale.DispatchToken}
	require.ErrorIs(t, repo.PatchJobStatus(ctx, patch), ErrJobChanged)
	patch.DispatchToken = next.DispatchToken
	patch.BigQueryID = "EU.penelope_job_0"
	require.NoError(t, repo.PatchJobStatus(ctx, patch))
	require.NoError(t, repo.PatchJobStatus(ctx, JobPatch{ID: next.ID, ExpectedStatus: Scheduled, Status: FinishedQuotaError, ForeignJobID: patch.ForeignJobID}))
	retry := JobPatch{ID: next.ID, ExpectedStatus: FinishedQuotaError, Status: NotScheduled}
	require.NoError(t, repo.PatchJobStatus(ctx, retry))
	require.ErrorIs(t, repo.PatchJobStatus(ctx, retry), ErrJobChanged)
	renewed := claim()
	require.Equal(t, 1, renewed.DispatchGeneration)
	require.Empty(t, renewed.BigQueryID)
}

func TestPendingStatusFilterUsesAllStatusesAndSkipsDeleted(t *testing.T) {
	ctx, db := prepareTest(t)
	repo := &defaultJobRepository{storageService: db}
	require.NoError(t, setDatabase(db, []Backup{{ID: "backup", Status: Prepared, Type: BigQuery}}, []Job{
		{ID: "queued", BackupID: "backup", Source: "orders", Status: NotScheduled},
		{ID: "quota", BackupID: "backup", Source: "orders", Status: FinishedQuotaError},
		{ID: "retired", BackupID: "backup", Source: "orders", Status: NotScheduled, EntityAudit: EntityAudit{DeletedTimestamp: time.Now()}},
		{ID: "done", BackupID: "backup", Source: "orders", Status: FinishedOk},
	}, nil, nil))
	matches, err := repo.GetByBackupIdAndSourceAndStatus(ctx, "backup", "orders", NotScheduled, FinishedQuotaError)
	require.NoError(t, err)
	require.Len(t, matches, 2)
	require.ElementsMatch(t, []string{"queued", "quota"}, []string{matches[0].ID, matches[1].ID})
}

func TestCleanupWaitsForClaimedAndRunningJobs(t *testing.T) {
	ctx, db := prepareTest(t)
	jobs := &defaultJobRepository{storageService: db}
	backups := &defaultBackupRepository{storageService: db}
	require.NoError(t, setDatabase(db,
		[]Backup{{ID: "a", Type: CloudStorage, Strategy: Snapshot, Status: Prepared}},
		[]Job{{ID: "transfer", Type: CloudStorage, BackupID: "a", Status: NotScheduled}}, nil, nil))
	claimed, err := jobs.ClaimForDispatch(ctx, CloudStorage, 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	require.NoError(t, backups.UpdateBackup(ctx, UpdateFields{BackupID: "a", Status: ToDelete}))
	assertEligible := func(want int) {
		t.Helper()
		rows, err := backups.GetExpired(ctx, CloudStorage)
		require.NoError(t, err)
		require.Len(t, rows, want)
		wrongType, err := backups.GetExpired(ctx, BigQuery)
		require.NoError(t, err)
		require.Empty(t, wrongType)
	}
	assertEligible(0)
	patch := JobPatch{ID: claimed[0].ID, ExpectedStatus: NotScheduled, Status: Scheduled, DispatchToken: claimed[0].DispatchToken}
	require.NoError(t, jobs.PatchJobStatus(ctx, patch))
	assertEligible(0)
	require.NoError(t, jobs.PatchJobStatus(ctx, JobPatch{ID: "transfer", ExpectedStatus: Scheduled, Status: Pending}))
	assertEligible(0)
	require.NoError(t, jobs.PatchJobStatus(ctx, JobPatch{ID: "transfer", ExpectedStatus: Pending, Status: FinishedOk}))
	assertEligible(1)
	require.ErrorIs(t, jobs.PatchJobStatus(ctx, JobPatch{ID: "transfer", ExpectedStatus: Pending, Status: FinishedError}), ErrJobChanged)
	require.NoError(t, backups.MarkDeleted(ctx, "a"))
	assertEligible(0)
}

func TestDispatchSerializesTransferRunsPerBackup(t *testing.T) {
	ctx, db := prepareTest(t)
	jobs := &defaultJobRepository{storageService: db}
	now := time.Now().UTC()
	require.NoError(t, setDatabase(db,
		[]Backup{{ID: "a", Type: CloudStorage, Status: Prepared}, {ID: "b", Type: CloudStorage, Status: Prepared}},
		[]Job{
			{ID: "first", Type: CloudStorage, BackupID: "a", Status: NotScheduled, EntityAudit: EntityAudit{CreatedTimestamp: now.Add(-time.Hour)}},
			{ID: "second", Type: CloudStorage, BackupID: "a", Status: NotScheduled, EntityAudit: EntityAudit{CreatedTimestamp: now}},
			{ID: "other", Type: CloudStorage, BackupID: "b", Status: NotScheduled},
		}, nil, nil))
	claim := func() map[string]*Job {
		t.Helper()
		result, err := jobs.ClaimForDispatch(ctx, CloudStorage, 100)
		require.NoError(t, err)
		byID := map[string]*Job{}
		for _, j := range result {
			byID[j.ID] = j
		}
		return byID
	}
	initial := claim()
	require.Len(t, initial, 2)
	require.Contains(t, initial, "first")
	require.Contains(t, initial, "other")
	require.Empty(t, claim())
	require.NoError(t, jobs.PatchJobStatus(ctx, JobPatch{ID: "first", ExpectedStatus: NotScheduled, Status: Scheduled, DispatchToken: initial["first"].DispatchToken}))
	require.Empty(t, claim())
	require.NoError(t, jobs.PatchJobStatus(ctx, JobPatch{ID: "first", ExpectedStatus: Scheduled, Status: FinishedError}))
	next := claim()
	require.Len(t, next, 1)
	require.Contains(t, next, "second")
}

func TestAutomaticExpiryOnlySelectsTerminalOneShotsOfRequestedType(t *testing.T) {
	ctx, db := prepareTest(t)
	backups := &defaultBackupRepository{storageService: db}
	old := time.Now().UTC().Add(-48 * time.Hour)
	var rows []Backup
	for _, status := range []BackupStatus{Finished, BackupFailed, BackupIncomplete, Prepared, Paused, NotStarted, Provisioning} {
		b := Backup{ID: status.String(), Type: BigQuery, Status: status, Strategy: Snapshot}
		b.CreatedTimestamp = old
		b.SnapshotOptions.LifetimeInDays = 1
		rows = append(rows, b)
	}
	for _, id := range []string{"recurring", "other-type", "indefinite", "new", "mirror"} {
		b := rows[0]
		b.ID = id
		switch id {
		case "recurring":
			b.FrequencyInHours = 1
		case "other-type":
			b.Type = CloudStorage
		case "indefinite":
			b.SnapshotOptions.LifetimeInDays = 0
		case "new":
			b.CreatedTimestamp = time.Now().UTC()
		case "mirror":
			b.Strategy = Mirror
		}
		rows = append(rows, b)
	}
	require.NoError(t, setDatabase(db, rows, nil, nil, nil))
	expired, err := backups.GetExpired(ctx, BigQuery)
	require.NoError(t, err)
	var ids []string
	for _, b := range expired {
		ids = append(ids, b.ID)
	}
	require.ElementsMatch(t, []string{Finished.String(), BackupFailed.String(), BackupIncomplete.String()}, ids)
}
