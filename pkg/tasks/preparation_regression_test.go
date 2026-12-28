package tasks

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/ottogroup/penelope/pkg/processor"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service/bigquery"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/googleapi"
)

type preparationBQ struct {
	bigquery.Client
	datasetErr error
	checksum   string
}

func (c preparationBQ) DoesDatasetExists(context.Context, string, string) (bool, error) {
	return c.datasetErr == nil, c.datasetErr
}
func (c preparationBQ) HasTablePartitions(context.Context, string, string, string) (bool, error) {
	return false, nil
}
func (c preparationBQ) GetTable(_ context.Context, _, _, name string) (*bigquery.Table, error) {
	return &bigquery.Table{Name: name, Checksum: c.checksum}, nil
}

type preparationGCS struct {
	gcs.CloudStorageClient
	err error
}

func (c preparationGCS) DoesBucketExist(context.Context, string, string) (bool, error) {
	return c.err == nil, c.err
}

type preparationFixture struct {
	b       *repository.Backup
	backups repository.BackupRepository
	jobs    repository.JobRepository
	sources repository.SourceMetadataRepository
	links   repository.SourceMetadataJobRepository
}

func newPreparationFixture(t *testing.T, typ repository.BackupType, strategy repository.Strategy) *preparationFixture {
	t.Helper()
	ctx := t.Context()
	s := secret.NewEnvSecretProvider()
	backups, err := repository.NewBackupRepository(ctx, s)
	require.NoError(t, err)
	jobs, err := repository.NewJobRepository(ctx, s)
	require.NoError(t, err)
	sources, err := repository.NewSourceMetadataRepository(ctx, s)
	require.NoError(t, err)
	links, err := repository.NewSourceMetadataJobRepository(ctx, s)
	require.NoError(t, err)
	b := &repository.Backup{ID: t.Name(), Type: typ, Strategy: strategy, Status: repository.NotStarted}
	b.Table = []string{"orders"}
	b.Bucket = "bucket"
	_, err = backups.AddBackup(ctx, b)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, dropSourceMetadata(b.ID))
		require.NoError(t, dropJobs(b.ID))
		require.NoError(t, deleteBackup(b.ID))
	})
	b, err = backups.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	return &preparationFixture{b, backups, jobs, sources, links}
}
func (f *preparationFixture) creator(checksum string) *processor.BigQueryJobCreator {
	return processor.NewBigQueryJobCreator(context.Background(), f.backups, f.jobs, preparationBQ{checksum: checksum}, f.sources, f.links)
}
func (f *preparationFixture) assertUnprepared(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	b, err := f.backups.GetBackup(ctx, f.b.ID)
	require.NoError(t, err)
	require.True(t, b.LastScheduledTime.IsZero())
	require.Equal(t, repository.NotStarted, b.Status)
	count, err := f.jobs.GetJobCountForBackupID(ctx, b.ID)
	require.NoError(t, err)
	require.Zero(t, count)
	metas, err := f.sources.GetLastByBackupID(ctx, b.ID)
	require.NoError(t, err)
	require.Empty(t, metas)
}

func TestPreparationRetriesTransientSourceLookups(t *testing.T) {
	ctx := t.Context()
	outage := errors.New("temporary timeout")
	f := newPreparationFixture(t, repository.BigQuery, repository.Snapshot)
	c := f.creator("v1")
	c.BigQuery = preparationBQ{datasetErr: outage}
	require.ErrorIs(t, c.PrepareJobs(ctx, f.b), outage)
	c.BigQuery = preparationBQ{datasetErr: &googleapi.Error{Code: 404}}
	require.ErrorIs(t, c.PrepareJobs(ctx, f.b), processor.BackupSourceNotFoundErr)
	g := processor.NewCloudStorageJobCreator(ctx, f.backups, f.jobs, preparationGCS{err: outage})
	require.ErrorIs(t, g.PrepareJobs(ctx, f.b), outage)
	g = processor.NewCloudStorageJobCreator(ctx, f.backups, f.jobs, preparationGCS{err: &googleapi.Error{Code: 404}})
	require.NotErrorIs(t, g.PrepareJobs(ctx, f.b), processor.BucketNotFound, "a failed project listing is not a bucket absence")
	f.assertUnprepared(t)
	require.NoError(t, f.creator("v1").PrepareJobs(ctx, f.b))
}

func TestPreparationDiscardsStaleInventoryAfterSelectionEdit(t *testing.T) {
	ctx := t.Context()
	f := newPreparationFixture(t, repository.BigQuery, repository.Mirror)
	creator := f.creator("v1")
	// Discovery started using f.b, then the owner removed orders from the backup.
	require.NoError(t, f.backups.UpdateBackup(ctx, repository.UpdateFields{BackupID: f.b.ID, Table: []string{"items"}}))
	require.NoError(t, creator.PrepareJobs(ctx, f.b))
	f.assertUnprepared(t)

	updated, err := f.backups.GetBackup(ctx, f.b.ID)
	require.NoError(t, err)
	require.NoError(t, creator.PrepareJobs(ctx, updated))
	jobs, err := f.jobs.GetJobsForBackupID(ctx, f.b.ID, repository.Page{Size: repository.AllJobs})
	require.NoError(t, err)
	require.Len(t, jobs, 1)
	require.Equal(t, "items", jobs[0].Source)
}

func TestConcurrentPreparationCommitsExactlyOneJob(t *testing.T) {
	for _, typ := range []repository.BackupType{repository.BigQuery, repository.CloudStorage} {
		t.Run(typ.String(), func(t *testing.T) {
			ctx := t.Context()
			f := newPreparationFixture(t, typ, repository.Snapshot)
			prepare := f.creator("v1").PrepareJobs
			if typ == repository.CloudStorage {
				prepare = processor.NewCloudStorageJobCreator(ctx, f.backups, f.jobs, preparationGCS{}).PrepareJobs
			}
			const workers = 6
			start := make(chan struct{})
			var wg sync.WaitGroup
			errs := make(chan error, workers)
			for range workers {
				wg.Go(func() { <-start; errs <- prepare(ctx, f.b) })
			}
			close(start)
			wg.Wait()
			close(errs)
			for err := range errs {
				require.NoError(t, err)
			}
			b, err := f.backups.GetBackup(ctx, f.b.ID)
			require.NoError(t, err)
			require.Equal(t, repository.Prepared, b.Status)
			require.False(t, isNextScheduleTimeAt(b, getCurrentTime()))
			require.NoError(t, prepare(ctx, b))
			n, err := f.jobs.GetJobCountForBackupID(ctx, b.ID)
			require.NoError(t, err)
			require.Equal(t, 1, n)
		})
	}
}

type failingLink struct {
	repository.SourceMetadataJobRepository
	err error
}

func (r failingLink) Add(context.Context, int, string) error { return r.err }
func TestMirrorLinkFailureRollsBackJobsAndMetadata(t *testing.T) {
	f := newPreparationFixture(t, repository.BigQuery, repository.Mirror)
	fail := errors.New("link failed")
	c := f.creator("v1")
	c.SourceMetadataJobRepository = failingLink{err: fail}
	require.ErrorIs(t, c.PrepareJobs(t.Context(), f.b), fail)
	f.assertUnprepared(t)
	require.NoError(t, f.creator("v1").PrepareJobs(t.Context(), f.b))
}

func TestMirrorRetriesUnchangedFailedOrMissingExport(t *testing.T) {
	for _, state := range []repository.JobStatus{"", repository.FinishedError, repository.Error, repository.JobDeleted, repository.FinishedOk, repository.FinishedQuotaError, repository.NotScheduled} {
		t.Run("job="+state.String(), func(t *testing.T) {
			ctx := t.Context()
			f := newPreparationFixture(t, repository.BigQuery, repository.Mirror)
			meta, err := f.sources.Add(ctx, []*repository.SourceMetadata{{BackupID: f.b.ID, Source: "orders", SourceChecksum: "v1", Operation: repository.Add.String()}})
			require.NoError(t, err)
			if state != "" {
				job := &repository.Job{ID: "first", BackupID: f.b.ID, Type: f.b.Type, Source: "orders", Status: state}
				require.NoError(t, f.jobs.AddJob(ctx, job))
				require.NoError(t, f.links.Add(ctx, meta[0].ID, job.ID))
			}
			require.NoError(t, f.creator("v1").PrepareJobs(ctx, f.b))
			queued, err := f.jobs.GetByBackupIdAndSourceAndStatus(ctx, f.b.ID, "orders", repository.NotScheduled, repository.FinishedQuotaError)
			require.NoError(t, err)
			if state == repository.FinishedOk {
				require.Empty(t, queued)
			} else {
				require.Len(t, queued, 1)
			}
			if state == repository.NotScheduled || state == repository.FinishedQuotaError {
				current, err := f.backups.GetBackup(ctx, f.b.ID)
				require.NoError(t, err)
				require.NoError(t, f.creator("v2").PrepareJobs(ctx, current))
				n, err := f.jobs.GetJobCountForBackupID(ctx, f.b.ID)
				require.NoError(t, err)
				require.Equal(t, 1, n)
				latest, err := f.sources.GetLastByBackupID(ctx, f.b.ID)
				require.NoError(t, err)
				require.Len(t, latest, 1)
				require.Equal(t, "v1", latest[0].SourceChecksum, "never advance a revision without its export")
			}
		})
	}
}

type batchFailure struct {
	repository.JobRepository
	calls  int
	failAt int
	err    error
}

func (r *batchFailure) AddJobs(ctx context.Context, jobs []*repository.Job) error {
	r.calls++
	if r.calls == r.failAt {
		return r.err
	}
	return r.JobRepository.AddJobs(ctx, jobs)
}
func (r *batchFailure) GetByBackupIdAndSourceAndStatus(ctx context.Context, id, source string, status ...repository.JobStatus) ([]*repository.Job, error) {
	if r.failAt == 0 {
		return nil, r.err
	}
	return r.JobRepository.GetByBackupIdAndSourceAndStatus(ctx, id, source, status...)
}
func TestSnapshotPreparationPropagatesLookupAndBatchFailures(t *testing.T) {
	for _, at := range []int{0, 1, 2} {
		t.Run(fmt.Sprint(at), func(t *testing.T) {
			f := newPreparationFixture(t, repository.BigQuery, repository.Snapshot)
			c := f.creator("v1")
			sentinel := errors.New("storage failed")
			c.JobRepository = &batchFailure{JobRepository: f.jobs, failAt: at, err: sentinel}
			for i := range 200 {
				f.b.Table = append(f.b.Table, fmt.Sprintf("orders%d", i))
			}
			require.ErrorIs(t, c.PrepareJobs(t.Context(), f.b), sentinel)
			f.assertUnprepared(t)
		})
	}
}

func TestRecurringPreparationIncludesExactScheduleBoundary(t *testing.T) {
	start := time.Date(2020, 1, 1, 10, 0, 0, 0, time.UTC)
	for _, strategy := range []repository.Strategy{repository.Mirror, repository.Snapshot} {
		b := &repository.Backup{Strategy: strategy, Status: repository.Prepared, LastScheduledTime: start}
		b.FrequencyInHours = 1
		check := func(now time.Time, due bool) {
			t.Helper()
			require.Equal(t, due, isNextScheduleTimeAt(b, now), "%s at %s", strategy, now)
		}
		check(start.Add(time.Hour-time.Nanosecond), false)
		check(start.Add(time.Hour), true)
		// Rows prepared before schedule slots were stored contain the completion time.
		b.LastScheduledTime = start.Add(20 * time.Second)
		check(start.Add(59*time.Minute), false)
		check(start.Add(time.Hour+5*time.Second), true)
		if strategy == repository.Snapshot {
			b.FrequencyInHours = 12
			check(start.Add(12*time.Hour-time.Second), false)
			check(start.Add(12*time.Hour), true)
		}
	}
}

func TestStorageMirrorRecordsHourlySlotInUTC(t *testing.T) {
	ctx := t.Context()
	f := newPreparationFixture(t, repository.CloudStorage, repository.Mirror)
	creator := processor.NewCloudStorageJobCreator(ctx, f.backups, f.jobs, preparationGCS{})
	tick := time.Date(2026, 8, 1, 12, 0, 20, 0, time.FixedZone("CEST", 2*60*60))
	require.NoError(t, creator.PrepareJobsAt(ctx, f.b, tick))
	stored, err := f.backups.GetBackup(ctx, f.b.ID)
	require.NoError(t, err)
	start := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)
	require.True(t, start.Equal(stored.LastScheduledTime), "stored %s", stored.LastScheduledTime)
	require.False(t, isNextScheduleTimeAt(stored, start.Add(time.Hour-time.Second)))
	require.True(t, isNextScheduleTimeAt(stored, start.Add(time.Hour+5*time.Second)))
}

func TestSlowPreparationKeepsOriginalHourlySlot(t *testing.T) {
	httpMockHandler.Start()
	defer httpMockHandler.Stop()
	ctx := t.Context()
	original := getCurrentTime
	t.Cleanup(func() { getCurrentTime = original })
	start := time.Date(2020, 1, 1, 10, 0, 0, 0, time.UTC)
	now := start.Add(20 * time.Second)
	getCurrentTime = func() time.Time { return now }
	secrets := secret.NewEnvSecretProvider()
	backups, err := repository.NewBackupRepository(ctx, secrets)
	require.NoError(t, err)
	b := prepareBackupServiceBigQueryBackup()
	b.Status = repository.NotStarted
	b.FrequencyInHours = 1
	_, err = backups.AddBackup(ctx, b)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, dropJobs(b.ID))
		require.NoError(t, deleteBackup(b.ID))
	})
	service, err := newPrepareBackupJobsService(ctx, &MockImpersonatedTokenConfigProvider{
		TargetPrincipal: "backup-tooling@local-test-prod.iam.gserviceaccount.com",
	}, secrets)
	require.NoError(t, err)
	service.Run(ctx)
	first, err := backups.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	require.True(t, start.Equal(first.LastScheduledTime), "stored %s", first.LastScheduledTime)
	require.True(t, first.UpdatedTimestamp.After(start))
	now = start.Add(59 * time.Minute)
	service.Run(ctx)
	unchanged, err := backups.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	require.Equal(t, first.UpdatedTimestamp, unchanged.UpdatedTimestamp)
	now = start.Add(time.Hour + 5*time.Second)
	service.Run(ctx)
	second, err := backups.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	require.True(t, start.Add(time.Hour).Equal(second.LastScheduledTime), "stored %s", second.LastScheduledTime)
}

func TestMirrorReexportsRetiredCopyWhenRetentionIsDisabled(t *testing.T) {
	ctx := t.Context()
	f := newPreparationFixture(t, repository.BigQuery, repository.Mirror)
	metadata, err := f.sources.Add(ctx, []*repository.SourceMetadata{{
		BackupID: f.b.ID, Source: "orders", Operation: repository.Add.String(), SourceChecksum: "same",
	}})
	require.NoError(t, err)
	require.NoError(t, f.jobs.AddJob(ctx, &repository.Job{ID: "first", BackupID: f.b.ID, Type: f.b.Type, Source: "orders", Status: repository.FinishedOk}))
	require.NoError(t, f.links.Add(ctx, metadata[0].ID, "first"))
	require.NoError(t, f.sources.MarkDeleted(ctx, metadata[0].ID))
	require.NoError(t, f.creator("same").PrepareJobs(ctx, f.b))
	queued, err := f.jobs.GetByBackupIdAndSourceAndStatus(ctx, f.b.ID, "orders", repository.NotScheduled)
	require.NoError(t, err)
	require.Len(t, queued, 1)
}
