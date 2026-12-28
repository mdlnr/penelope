package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/go-pg/pg/v10"
	"github.com/go-pg/pg/v10/orm"
	"github.com/google/uuid"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/pkg/errors"
	"go.opentelemetry.io/otel"
)

// JobStatistics for a job
type JobStatistics map[JobStatus]uint64

// AllJobs will fetch all jobs
const AllJobs = -101

// Page represent what subset of rows to fetch
type Page struct {
	// Size how many elements to fetch, value AllJobs will fetch all
	Size   int
	Number int
}

// JobRepository defines operation with backup job
type JobRepository interface {
	ClaimForDispatch(context.Context, BackupType, uint) ([]*Job, error)
	AddJob(context.Context, *Job) error
	AddJobs(ctxIn context.Context, jobs []*Job) error
	DeleteJob(context.Context, string) error
	GetJob(context.Context, string) (*Job, error)
	MarkDeleted(context.Context, string) error
	ListByTypeAndStatusWithLimit(context.Context, BackupType, JobStatus, uint) ([]*Job, error)
	GetByJobTypeAndStatus(context.Context, BackupType, ...JobStatus) ([]*Job, error)
	GetByBackupIdAndSourceAndStatus(context.Context, string, string, ...JobStatus) ([]*Job, error)
	GetByStatusAndBefore(context.Context, []JobStatus, int) ([]*Job, error)
	PatchJobStatus(ctx context.Context, patch JobPatch) error
	GetJobsForBackupID(ctx context.Context, backupID string, jobPage Page, status ...JobStatus) ([]*Job, error)
	GetMostRecentJobForBackupID(ctxIn context.Context, backupID string, status ...JobStatus) (*Job, error)
	GetBackupRestoreJobs(ctx context.Context, backupID, jobID string) ([]*Job, error)
	GetStatisticsForBackupID(ctx context.Context, backupID string) (JobStatistics, error)
	GetJobCountForBackupID(ctx context.Context, backupID string) (int, error)
	GetRecoverableJobCountForBackupID(ctx context.Context, backupID string) (int, error)
}

// defaultJobRepository implements JobRepository
type defaultJobRepository struct {
	storageService *service.Service
}

func (d *defaultJobRepository) GetByBackupIdAndSourceAndStatus(ctxIn context.Context, backupId string, source string, status ...JobStatus) ([]*Job, error) {
	_, span := otel.Tracer("").Start(ctxIn, "GetByBackupIdAndSourceAndStatus")
	defer span.End()
	var jobs []*Job
	if len(status) == 0 {
		return nil, nil
	}
	err := preparationDB(ctxIn, d.storageService).ModelContext(ctxIn, &jobs).
		Where("backup_id = ?", backupId).
		Where("source = ?", source).
		Where("status IN (?)", pg.In(status)).
		Where("audit_deleted_timestamp is null").
		Select()
	if err != nil {
		if errors.Is(err, pg.ErrNoRows) {
			return jobs, nil
		}
		return nil, fmt.Errorf("error during executing get job by status statement: %s", err)
	}
	return jobs, err
}

// NewJobRepository create new instance of JobRepository
func NewJobRepository(ctxIn context.Context, credentialsProvider secret.SecretProvider) (JobRepository, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "NewJobRepository")
	defer span.End()

	storageService, err := service.NewStorageService(ctx, credentialsProvider)
	if err != nil {
		return nil, err
	}
	return &defaultJobRepository{storageService: storageService}, nil
}

// AddJob add new backup job
func (d *defaultJobRepository) AddJob(ctxIn context.Context, job *Job) error {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).AddJob")
	defer span.End()

	_, err := preparationDB(ctxIn, d.storageService).ModelContext(ctxIn, job).Insert()
	if err != nil {
		return fmt.Errorf("error during executing add job statement: %s", err)
	}
	return nil
}

// AddJobs add new backup jobs
func (d *defaultJobRepository) AddJobs(ctxIn context.Context, jobs []*Job) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).AddJobs")
	defer span.End()

	if len(jobs) == 0 {
		return nil
	}
	_, err := preparationDB(ctx, d.storageService).ModelContext(ctx, &jobs).Insert()
	return err
}

// DeleteJob remove job
func (d *defaultJobRepository) DeleteJob(ctxIn context.Context, jobID string) error {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).DeleteJob")
	defer span.End()

	_, err := d.storageService.DB().Model(&Job{ID: jobID}).WherePK().Delete()
	if err != nil {
		return fmt.Errorf("delete job with id %s failed: %s", jobID, err)
	}
	return nil
}

// GetJob get backup job details
func (d *defaultJobRepository) GetJob(ctxIn context.Context, jobID string) (*Job, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).GetJob")
	defer span.End()

	job := &Job{ID: jobID}
	err := d.storageService.DB().
		Model(job).
		Where("id = ?", jobID).
		Where("audit_deleted_timestamp is null").
		Select()

	if err == pg.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("get job with id %s failed: %s", jobID, err)
	}

	return job, err
}

// The recovery picker, its page count and explicit restore points must
// agree. BigQuery mirror jobs need a live revision of the same source.
func recoverableJobs(q *orm.Query) *orm.Query {
	return q.Where("j.status = ? AND j.audit_deleted_timestamp IS NULL", FinishedOk).
		Where(`EXISTS (
			SELECT 1 FROM backups b WHERE b.id = j.backup_id AND b.audit_deleted_timestamp IS NULL
			AND (b.type IS DISTINCT FROM ? OR b.strategy IS DISTINCT FROM ? OR EXISTS (
				SELECT 1 FROM source_metadata_jobs link
				JOIN source_metadata sm ON sm.id = link.source_metadata_id
				WHERE link.job_id = j.id AND sm.backup_id = j.backup_id AND sm.source = j.source
				  AND sm.audit_deleted_timestamp IS NULL AND sm.operation IN (?, ?)
			))
		)`, BigQuery, Mirror, Add, Update)
}

// GetJobsForBackupID get all backup jobs
func (d *defaultJobRepository) GetJobsForBackupID(ctxIn context.Context, backupID string, jobPage Page, status ...JobStatus) ([]*Job, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).GetJobsForBackupID")
	defer span.End()

	var jobs []*Job
	db := d.storageService.DB()

	query := db.ModelContext(ctxIn, &jobs).Where("backup_id = ?", backupID).Order("audit_created_timestamp DESC", "id DESC")
	if jobPage.Size != AllJobs {
		offset := jobPage.Number * jobPage.Size
		query = query.Offset(offset).Limit(jobPage.Size)
	}
	if len(status) == 1 && status[0] == FinishedOk {
		query = recoverableJobs(query)
	} else if len(status) > 0 {
		query = query.Where("status in (?)", pg.In(status))
	}
	err := query.Select()
	if err != nil {
		return nil, fmt.Errorf("error during executing GetJobsForBackupID statement: %s", err)
	}
	return jobs, err
}

func (d *defaultJobRepository) GetMostRecentJobForBackupID(ctxIn context.Context, backupID string, status ...JobStatus) (*Job, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).GetMostRecentJobForBackupID")
	defer span.End()

	var jobs []*Job
	db := preparationDB(ctxIn, d.storageService)

	query := db.ModelContext(ctxIn, &jobs).
		Where("backup_id = ?", backupID).
		Order("audit_created_timestamp DESC").
		Order("audit_updated_timestamp DESC").
		Where("status in (?)", pg.In(status)).
		Where("audit_deleted_timestamp IS NULL").
		Limit(1)

	err := query.Select()
	if err != nil {
		return nil, fmt.Errorf("error during executing GetMostRecentJobForBackupID statement: %s", err)
	}
	if len(jobs) == 0 {
		return nil, err
	}
	return jobs[0], err
}

var (
	ErrInvalidRestorePoint = errors.New("restore point is not a successful live job of this backup")
	ErrIncompleteRestore   = errors.New("some sources have no recoverable export at this restore point")
)

// GetBackupRestoreJobs returns the last successful export per source. A partial
// result is returned with ErrIncompleteRestore so callers can warn the operator.
func (d *defaultJobRepository) GetBackupRestoreJobs(ctxIn context.Context, backupID, jobID string) ([]*Job, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).GetBackupRestoreJobs")
	defer span.End()
	db := d.storageService.DB()
	var strategy Strategy
	if _, err := db.QueryOneContext(ctx, pg.Scan(&strategy), "SELECT strategy FROM backups WHERE id = ?", backupID); err != nil {
		return nil, err
	}

	// "Until now" includes deletions recorded after the most recent export.
	// An explicit job pins the cutoff to that job's preparation time.
	var cutoff *time.Time
	if jobID != "" {
		var at time.Time
		query := `SELECT j.audit_created_timestamp FROM jobs j WHERE j.id = ? AND j.backup_id = ?
			AND j.status = ? AND j.audit_deleted_timestamp IS NULL`
		if strategy == Mirror {
			query = `SELECT sm.audit_created_timestamp FROM jobs j
				JOIN source_metadata_jobs link ON link.job_id = j.id
				JOIN source_metadata sm ON sm.id = link.source_metadata_id AND sm.backup_id = j.backup_id AND sm.source = j.source
				WHERE j.id = ? AND j.backup_id = ? AND j.status = ? AND j.audit_deleted_timestamp IS NULL
				  AND sm.audit_deleted_timestamp IS NULL AND sm.operation IN ('Add','Update')`
		}
		_, err := db.QueryOneContext(ctx, pg.Scan(&at), query, jobID, backupID, FinishedOk)
		if errors.Is(err, pg.ErrNoRows) {
			return nil, ErrInvalidRestorePoint
		}
		if err != nil {
			return nil, err
		}
		cutoff = &at
	}

	var rows []*Job
	var err error
	switch strategy {
	case Snapshot:
		// Prefer a usable job to a newer failed or retired one. A source
		// without any usable job is retained here to detect incomplete plans.
		_, err = db.QueryContext(ctx, &rows, `
			SELECT DISTINCT ON (source) * FROM jobs
			WHERE backup_id = ? AND audit_created_timestamp <= COALESCE(?::timestamp, 'infinity')
			ORDER BY source, (status = ? AND audit_deleted_timestamp IS NULL) DESC,
			         audit_created_timestamp DESC, (id = ?) DESC, audit_updated_timestamp DESC NULLS LAST, id DESC
		`, backupID, cutoff, FinishedOk, jobID)
	case Mirror:
		// A delete is a hard boundary even when the marker has since expired.
		// A later failed recreation cannot resurrect the pre-deletion data.
		_, err = db.QueryContext(ctx, &rows, `
			WITH history AS (
				SELECT sm.*, count(*) FILTER (WHERE operation = ?) OVER (
					PARTITION BY source ORDER BY audit_created_timestamp DESC, id DESC
				) AS later_deletes
				FROM source_metadata sm
				WHERE backup_id = ? AND audit_created_timestamp <= COALESCE(?::timestamp, 'infinity')
			)
			SELECT DISTINCT ON (h.source) j.* FROM history h
			LEFT JOIN source_metadata_jobs link ON link.source_metadata_id = h.id
			LEFT JOIN jobs j ON j.id = link.job_id AND j.backup_id = h.backup_id AND j.source = h.source
				AND j.status = ? AND j.audit_deleted_timestamp IS NULL AND h.audit_deleted_timestamp IS NULL
			WHERE h.later_deletes = 0 AND h.operation IN (?, ?)
			ORDER BY h.source, (j.id IS NOT NULL) DESC, h.audit_created_timestamp DESC, (j.id = ?) DESC, h.id DESC
		`, Delete, backupID, cutoff, FinishedOk, Add, Update, jobID)
	default:
		return nil, fmt.Errorf("unsupported restore strategy %q", strategy)
	}
	if err != nil {
		return nil, fmt.Errorf("selecting restore jobs: %w", err)
	}
	var jobs []*Job
	for _, row := range rows {
		if row.ID == "" || row.Status != FinishedOk || !row.DeletedTimestamp.IsZero() {
			err = ErrIncompleteRestore
			continue
		}
		jobs = append(jobs, row)
	}
	return jobs, err
}

// ClaimForDispatch leases eligible work in one statement. A crashed worker's
// claims expire. Serialize transfers for one backup so a reused job cannot be
// reconfigured while its previous execution is still running.
func (d *defaultJobRepository) ClaimForDispatch(ctx context.Context, typ BackupType, limit uint) ([]*Job, error) {
	var jobs []*Job
	_, err := d.storageService.DB().QueryContext(ctx, &jobs, `
 WITH candidates AS (
  SELECT j.id FROM jobs j
  JOIN backups b ON b.id=j.backup_id AND b.type=j.type
  WHERE j.type=? AND j.status=? AND j.audit_deleted_timestamp IS NULL
    AND b.status IN (?,?) AND b.audit_deleted_timestamp IS NULL
    AND (j.dispatch_until IS NULL OR j.dispatch_until <= clock_timestamp())
    AND (j.type <> ? OR NOT EXISTS (
      SELECT 1 FROM jobs other WHERE other.backup_id=j.backup_id AND other.audit_deleted_timestamp IS NULL
        AND (other.status IN (?,?) OR (other.status=? AND
             (other.audit_created_timestamp, other.id) < (j.audit_created_timestamp, j.id)))
    ))
  ORDER BY j.audit_created_timestamp, j.id
  LIMIT ? FOR UPDATE OF j SKIP LOCKED FOR SHARE OF b SKIP LOCKED
 )
 UPDATE jobs AS j SET dispatch_token=?, dispatch_until=clock_timestamp()+interval '15 minutes'
 FROM candidates WHERE j.id=candidates.id
 RETURNING j.*`, typ, NotScheduled, NotStarted, Prepared, CloudStorage, Scheduled, Pending, NotScheduled, limit, uuid.NewString())
	if err != nil {
		return nil, fmt.Errorf("claim %s jobs: %w", typ, err)
	}
	return jobs, nil
}

// GetByJobTypeAndStatusAndLimit filter backup jobs by status and type with limit
func (d *defaultJobRepository) ListByTypeAndStatusWithLimit(ctxIn context.Context, backupType BackupType, status JobStatus, limit uint) ([]*Job, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).ListByTypeAndStatusWithLimit")
	defer span.End()

	var jobs []*Job
	db := d.storageService.DB()

	err := db.Model(&jobs).
		Where("type = ?", backupType.String()).
		Where("audit_deleted_timestamp is null").
		Where("status = ?", status).
		Limit(int(limit)).
		Select()

	if err != nil {
		return jobs, fmt.Errorf("error during executing get job by status statement: %s", err)
	}

	return jobs, nil
}

// GetByJobTypeAndStatus filter backup jobs by status and type
func (d *defaultJobRepository) GetByJobTypeAndStatus(ctxIn context.Context, backupType BackupType, status ...JobStatus) ([]*Job, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).GetByJobTypeAndStatus")
	defer span.End()

	var jobs []*Job
	db := d.storageService.DB()

	err := db.Model(&jobs).
		Where("type = ?", backupType.String()).
		Where("audit_deleted_timestamp is null").
		Where("status in (?)", pg.In(status)).
		Select()

	if err != nil {
		return jobs, fmt.Errorf("error during executing get job by status statement: %s", err)
	}

	return jobs, nil
}

// GetByStatusAndBefore get job by status and before given time
func (d *defaultJobRepository) GetByStatusAndBefore(ctxIn context.Context, status []JobStatus, deltaHours int) ([]*Job, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).GetByStatusAndBefore")
	defer span.End()

	var jobs []*Job
	db := d.storageService.DB()

	err := db.Model(&jobs).
		Where("audit_deleted_timestamp is null").
		WhereGroup(func(sub *orm.Query) (*orm.Query, error) {
			return sub.
				WhereGroup(func(sub *orm.Query) (*orm.Query, error) {
					return sub.
						Where("audit_updated_timestamp is null").
						Where("audit_created_timestamp < NOW()-interval '1 hour'*?", deltaHours), nil
				}).
				WhereOrGroup(func(sub *orm.Query) (*orm.Query, error) {
					return sub.
						Where("audit_updated_timestamp is not null").
						Where("audit_updated_timestamp < NOW()-interval '1 hour'*?", deltaHours), nil
				}), nil
		}).
		Where("status in (?)", pg.In(status)).
		Select()

	if err != nil {
		return jobs, fmt.Errorf("error during executing get job by status statement: %s", err)
	}

	return jobs, nil
}

var ErrJobChanged = errors.New("job status or dispatch claim changed")

// PatchJobStatus prevents an expired dispatcher or stale poll from overwriting
// a more recent run. Only a confirmed quota retry advances the external job ID.
func (d *defaultJobRepository) PatchJobStatus(ctx context.Context, patch JobPatch) error {
	q := d.storageService.DB().ModelContext(ctx, (*Job)(nil)).
		Set("status = ?", patch.Status).
		Set("audit_updated_timestamp = clock_timestamp()").
		Set("bigquery_extract_job_id = NULLIF(?, '')", patch.BigQueryID).
		Set("cloudstorage_transfer_job_id = NULLIF(?, '')", patch.CloudStorageID).
		Set("cloudstorage_transfer_operation_id = NULLIF(?, '')", patch.CloudStorageOperationID).
		Set("dispatch_token = NULL").Set("dispatch_until = NULL").
		Where("audit_deleted_timestamp IS NULL").Where("id = ?", patch.ID)
	if patch.ExpectedStatus != "" {
		q = q.Where("status = ?", patch.ExpectedStatus).Where("dispatch_generation = ?", patch.DispatchGeneration)
	}
	if patch.DispatchToken != "" {
		q = q.Where("dispatch_token = ? AND dispatch_until > clock_timestamp()", patch.DispatchToken)
	} else {
		q = q.Where("dispatch_token IS NULL")
	}
	if patch.ExpectedStatus == FinishedQuotaError && patch.Status == NotScheduled {
		q = q.Set("dispatch_generation = dispatch_generation + 1")
	}
	result, err := q.Update()
	if err != nil {
		return fmt.Errorf("update job %s: %w", patch.ID, err)
	}
	if result.RowsAffected() == 0 && (patch.ExpectedStatus != "" || patch.DispatchToken != "") {
		return ErrJobChanged
	}
	return nil
}

// MarkDeleted mark BigQuery job as deleted
func (d *defaultJobRepository) MarkDeleted(ctxIn context.Context, id string) error {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).MarkDeleted")
	defer span.End()

	job := &Job{
		ID:     id,
		Status: JobDeleted,
		EntityAudit: EntityAudit{
			UpdatedTimestamp: time.Now(),
			DeletedTimestamp: time.Now(),
		},
	}

	_, err := d.storageService.DB().
		Model(job).
		Column("status", "audit_updated_timestamp", "audit_deleted_timestamp").
		WherePK().
		Where("audit_deleted_timestamp IS NULL").
		Update()

	if err != nil {
		return fmt.Errorf("error during executing updating job statemant: %s", err)
	}

	return nil
}

// GetStatisticsForBackupID prepare stats for a backup
func (d *defaultJobRepository) GetStatisticsForBackupID(ctxIn context.Context, backupID string) (JobStatistics, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).GetStatisticsForBackupID")
	defer span.End()

	var results []struct {
		Count  uint64
		Status JobStatus
	}

	err := d.storageService.DB().
		Model((*Job)(nil)).
		ColumnExpr("count(*) AS count").
		Column("status").
		Where("backup_id = ?", backupID).
		Group("status").
		Select(&results)

	if err != nil {
		return nil, err
	}

	jobStatistics := make(JobStatistics)
	for _, result := range results {
		jobStatistics[result.Status] = result.Count
	}
	return jobStatistics, nil
}

// GetJobCountForBackupID counts total job count for a backup
func (d *defaultJobRepository) GetJobCountForBackupID(ctxIn context.Context, backupID string) (int, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).GetJobCountForBackupID")
	defer span.End()

	var result int

	err := d.storageService.DB().
		Model((*Job)(nil)).
		ColumnExpr("count(*) AS count").
		Where("backup_id = ?", backupID).
		Select(&result)

	if err != nil {
		return -1, err
	}

	return result, nil
}

// GetRecoverableJobCountForBackupID counts total recoverable job count for a backup
func (d *defaultJobRepository) GetRecoverableJobCountForBackupID(ctxIn context.Context, backupID string) (int, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultJobRepository).GetRecoverableJobCountForBackupID")
	defer span.End()

	query := d.storageService.DB().ModelContext(ctxIn, (*Job)(nil)).Where("j.backup_id = ?", backupID)
	return recoverableJobs(query).Count()
}
