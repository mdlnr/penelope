package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/go-pg/pg/v10"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"go.opentelemetry.io/otel"
)

// TODO include defer .close() for .conn() in each method
// BackupFilter possible filtering for backups in Query
type BackupFilter struct {
	Project string
}

// UpdateFields what is changing
type UpdateFields struct {
	BackupID               string
	Description            *string
	Status                 BackupStatus
	ExpectedStatus         BackupStatus
	ExpectedSnapshotTTL    *uint
	IncludePath            []string
	ExcludePath            []string
	Table                  []string
	ExcludedTables         []string
	MirrorTTL              *uint
	SnapshotTTL            *uint
	SnapshotFrequency      *uint
	ArchiveTTM             *uint
	RecoveryPointObjective *int
	RecoveryTimeObjective  *int
}

// BackupRepository defines operations for a Backup
type BackupRepository interface {
	PrepareJobs(ctx context.Context, candidate *Backup, slot time.Time, write func(context.Context) error) error
	AddBackup(context.Context, *Backup) (*Backup, error)
	GetBackup(ctxIn context.Context, backupID string) (*Backup, error)
	GetBackups(context.Context, BackupFilter) ([]*Backup, error)
	MarkStatus(ctxIn context.Context, backupId string, status BackupStatus) error
	MarkDeleted(context.Context, string) error
	UpdateBackup(ctxIn context.Context, updateFields UpdateFields) error
	UpdateLastScheduledTime(ctxIn context.Context, backupID string, lastScheduledTime time.Time, status BackupStatus) error
	UpdateLastCleanupTime(ctxIn context.Context, backupID string, lastCleanupTime time.Time) error
	GetByBackupStatus(ctxIn context.Context, status BackupStatus) ([]*Backup, error)
	GetByBackupStrategy(ctxIn context.Context, strategy Strategy) ([]*Backup, error)
	GetExpired(context.Context, BackupType) ([]*Backup, error)
	GetExpiredBigQueryMirrorRevisions(ctxIn context.Context, maxRevisionLifetimeInWeeks int) ([]*MirrorRevision, error)
	GetOneShotSnapshots(ctxIn context.Context, status BackupStatus) ([]*Backup, error)
	GetScheduledBackups(context.Context, BackupType) ([]*Backup, error)
	GetBackupsByCleanupTrashcanStatus(ctx context.Context, status TrashcanCleanupStatus) ([]*Backup, error)
	MarkTrashcanCleanup(ctx context.Context, id string, trashcanCleanup TrashcanCleanup) error
}

// defaultBackupRepository implements BackupRepository
type defaultBackupRepository struct {
	storageService *service.Service
	ctx            context.Context
}

// NewBackupRepository return instance of BackupRepository
func NewBackupRepository(ctxIn context.Context, credentialsProvider secret.SecretProvider) (BackupRepository, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "NewBackupRepository")
	defer span.End()
	storageService, err := service.NewStorageService(ctx, credentialsProvider)
	if err != nil {
		return nil, err
	}

	return &defaultBackupRepository{storageService: storageService, ctx: ctx}, nil
}

// AddBackup create new backup
func (d *defaultBackupRepository) AddBackup(ctxIn context.Context, backup *Backup) (*Backup, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).AddBackup")
	defer span.End()

	_, err := d.storageService.DB().Model(backup).Insert()
	return backup, err
}

// GetBackups list backups with filtering
func (d *defaultBackupRepository) GetBackups(ctxIn context.Context, backupFilter BackupFilter) ([]*Backup, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).GetBackups")
	defer span.End()

	var backups []*Backup
	query := d.storageService.DB().Model(&backups)
	if 0 < len(backupFilter.Project) {
		query = query.Where("project = ?", backupFilter.Project)
	}
	err := query.Select()
	if err != nil {
		logQueryError("GetBackups", err)
		return nil, err
	}
	return backups, nil
}

// GetByBackupStrategy return backups by strategy
func (d *defaultBackupRepository) GetByBackupStrategy(ctxIn context.Context, strategy Strategy) ([]*Backup, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).GetByBackupStrategy")
	defer span.End()

	var backups []*Backup

	err := d.storageService.DB().Model(&backups).
		Where("strategy = ?", strategy).
		Where("audit_deleted_timestamp IS NULL").
		Select()

	if err != nil {
		logQueryError("GetByBackupStrategy", err)
		return nil, err
	}

	return backups, nil
}

// GetBackup get backup details
func (d *defaultBackupRepository) GetBackup(ctxIn context.Context, backupID string) (*Backup, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).GetBackup")
	defer span.End()

	backup := new(Backup)
	err := d.storageService.DB().Model(backup).Where("id = ?", backupID).Select()
	if err != nil {
		logQueryError("GetBackup", err)
		return nil, err
	}
	return backup, nil
}

// MarkDeleted mark backup as deleted
func (d *defaultBackupRepository) MarkDeleted(ctxIn context.Context, backupID string) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).MarkDeleted")
	defer span.End()

	err := d.MarkStatus(ctx, backupID, BackupDeleted)

	if err != nil {
		logQueryError("MarkDeleted", err)
		return fmt.Errorf("error during executing updating backup statemant: %s", err)
	}
	return nil
}

// MarkStatus marks backup as specified status
func (d *defaultBackupRepository) MarkStatus(ctxIn context.Context, id string, status BackupStatus) error {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).MarkStatus")
	defer span.End()

	backup := &Backup{
		ID:     id,
		Status: status,
		EntityAudit: EntityAudit{
			UpdatedTimestamp: time.Now(),
		},
	}

	if status == BackupDeleted {
		backup.DeletedTimestamp = time.Now()
	}

	query := d.storageService.DB().Model(backup).
		Column("status", "audit_updated_timestamp", "audit_deleted_timestamp")
	if status == BackupSourceDeleted {
		query = query.Where("status IN (?,?) AND audit_deleted_timestamp IS NULL", NotStarted, Prepared)
	}

	_, err := query.
		WherePK().
		Update()

	if err != nil {
		logQueryError("MarkStatus", err)
		return fmt.Errorf("error during executing updating backup statemant: %s", err)
	}
	return nil
}

// ApplyTo merges a partial update. Empty lists and zero values are explicit edits.
func (fields UpdateFields) ApplyTo(b *Backup) []string {
	columns := []string{"audit_updated_timestamp"}
	b.UpdatedTimestamp = time.Now()
	if fields.Status != "" {
		b.Status = fields.Status
		if b.Status == NotStarted && b.IsOneshot() && !b.LastScheduledTime.IsZero() {
			// Resume existing work without making this one-shot due a second time.
			b.Status = Prepared
		}
		columns = append(columns, "status")
		if b.Status == BackupDeleted {
			b.DeletedTimestamp = b.UpdatedTimestamp
			columns = append(columns, "audit_deleted_timestamp")
		}
	}
	if fields.Description != nil {
		b.Description = *fields.Description
		columns = append(columns, "description")
	}
	if fields.IncludePath != nil {
		b.IncludePath = fields.IncludePath
		columns = append(columns, "cloudstorage_include_path")
	}
	if fields.ExcludePath != nil {
		b.ExcludePath = fields.ExcludePath
		columns = append(columns, "cloudstorage_exclude_path")
	}
	if fields.Table != nil {
		b.Table = fields.Table
		columns = append(columns, "bigquery_table")
	}
	if fields.ExcludedTables != nil {
		b.ExcludedTables = fields.ExcludedTables
		columns = append(columns, "bigquery_excluded_tables")
	}
	if fields.SnapshotTTL != nil {
		b.SnapshotOptions.LifetimeInDays = *fields.SnapshotTTL
		columns = append(columns, "snapshot_lifetime_in_days")
	}
	if fields.SnapshotFrequency != nil {
		b.FrequencyInHours = *fields.SnapshotFrequency
		columns = append(columns, "snapshot_frequency_in_hours")
	}
	if fields.MirrorTTL != nil {
		b.MirrorOptions.LifetimeInDays = *fields.MirrorTTL
		columns = append(columns, "mirror_lifetime_in_days")
	}
	if fields.ArchiveTTM != nil {
		b.ArchiveTTM = *fields.ArchiveTTM
		columns = append(columns, "archive_ttm")
	}
	if fields.RecoveryPointObjective != nil {
		b.RecoveryPointObjective = *fields.RecoveryPointObjective
		columns = append(columns, "recovery_point_objective")
	}
	if fields.RecoveryTimeObjective != nil {
		b.RecoveryTimeObjective = *fields.RecoveryTimeObjective
		columns = append(columns, "recovery_time_objective")
	}
	return columns
}

func (d *defaultBackupRepository) UpdateBackup(ctxIn context.Context, fields UpdateFields) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).UpdateBackup")
	defer span.End()
	return d.storageService.DB().RunInTransaction(ctx, func(tx *pg.Tx) error {
		b := &Backup{ID: fields.BackupID}
		if err := tx.ModelContext(ctx, b).WherePK().For("UPDATE").Select(); err != nil {
			return fmt.Errorf("lock backup: %w", err)
		}
		if fields.ExpectedStatus != "" && b.Status != fields.ExpectedStatus {
			return fmt.Errorf("backup %s changed status to %s, reload and retry", b.ID, b.Status)
		}
		previousTTL := b.SnapshotOptions.LifetimeInDays
		if fields.ExpectedSnapshotTTL != nil && previousTTL != *fields.ExpectedSnapshotTTL {
			return fmt.Errorf("backup %s changed retention before cleanup", b.ID)
		}
		columns := fields.ApplyTo(b)
		if _, err := tx.ModelContext(ctx, b).Column(columns...).WherePK().Update(); err != nil {
			return fmt.Errorf("update backup: %w", err)
		}
		if !b.UsesCloudStorageSink() && previousTTL != b.SnapshotOptions.LifetimeInDays {
			return enqueueSnapshotExpiration(ctx, tx, b.ID, b.SnapshotOptions.LifetimeInDays)
		}
		return nil
	})
}

// UpdateLastScheduledTime set last time when backup was scheduled
func (d *defaultBackupRepository) UpdateLastScheduledTime(ctxIn context.Context, backupID string, lastScheduledTime time.Time, status BackupStatus) error {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).UpdateLastScheduledTime")
	defer span.End()

	backup := &Backup{
		ID:                backupID,
		Status:            status,
		LastScheduledTime: lastScheduledTime,
		EntityAudit: EntityAudit{
			UpdatedTimestamp: time.Now(),
		},
	}

	res, err := d.storageService.DB().Model(backup).
		Column("last_scheduled_timestamp", "status", "audit_updated_timestamp").
		WherePK().
		Where("audit_deleted_timestamp IS NULL").
		Update()

	if err != nil {
		return fmt.Errorf("error during executing updating backup statemant: %s", err)
	}

	rowsAffected := res.RowsAffected()
	if 1 < rowsAffected {
		return fmt.Errorf("error during validation of updating backup statemant:  expected one row to be updated but was %v", rowsAffected)
	}

	return nil
}

// UpdateLastCleanupTime update cleanup time operation
func (d *defaultBackupRepository) UpdateLastCleanupTime(ctxIn context.Context, backupID string, lastCleanupTime time.Time) error {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).UpdateLastCleanupTime")
	defer span.End()

	backup := &Backup{
		ID:              backupID,
		LastCleanupTime: lastCleanupTime,
		EntityAudit: EntityAudit{
			UpdatedTimestamp: time.Now(),
		},
	}

	res, err := d.storageService.DB().Model(backup).
		Column("last_cleanup_timestamp", "audit_updated_timestamp").
		WherePK().
		Where("audit_deleted_timestamp IS NULL").
		Update()

	if err != nil {
		return fmt.Errorf("error during executing updating backup statemant: %s", err)
	}

	rowsAffected := res.RowsAffected()
	if 1 < rowsAffected {
		return fmt.Errorf("error during validation of updating backup statemant:  expected one row to be updated but was %v", rowsAffected)
	}

	return nil
}

// GetByBackupStatus return backups by status
func (d *defaultBackupRepository) GetByBackupStatus(ctxIn context.Context, status BackupStatus) ([]*Backup, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).GetByBackupStatus")
	defer span.End()

	var backups []*Backup

	err := d.storageService.DB().Model(&backups).
		Where("status = ?", status).
		Where("audit_deleted_timestamp IS NULL").
		Select()

	if err != nil {
		logQueryError("GetByBackupStatus", err)
		return backups, fmt.Errorf("error during executing get backup by status statement: %s", err)
	}

	return backups, nil
}

// GetExpired returns backups that are expired
func (d *defaultBackupRepository) GetExpired(ctxIn context.Context, backupType BackupType) ([]*Backup, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).GetExpired")
	defer span.End()

	var backups []*Backup
	err := d.storageService.DB().Model(&backups).
		Where("type = ?", backupType).
		Where("audit_deleted_timestamp IS NULL").
		Where("(type <> ? OR strategy <> ? OR trashcan_cleanup_status IS DISTINCT FROM ?)", CloudStorage, Mirror, InProgressCleanupTrashcanCleanupStatus).
		Where(`NOT EXISTS (SELECT 1 FROM jobs j WHERE j.backup_id=b.id AND j.audit_deleted_timestamp IS NULL
		    AND (j.dispatch_until > clock_timestamp() OR j.status IN (?, ?)))`, Scheduled, Pending).
		Where(`(status = ? OR (status IN (?, ?, ?) AND strategy = ? AND snapshot_frequency_in_hours = 0
			AND snapshot_lifetime_in_days > 0
			AND audit_created_timestamp + INTERVAL '1 DAY' * snapshot_lifetime_in_days < NOW()))`, ToDelete, Finished, BackupFailed, BackupIncomplete, Snapshot).Select()

	if err != nil {
		logQueryError("GetExpired", err)
		return backups, fmt.Errorf("error during executing get backup by status statement: %s", err)
	}

	return backups, nil
}

// GetExpiredBigQueryMirrorRevisions applies both retention policies to the
// same validated history. Only an explicit TTL may expire the current copy.
func (d *defaultBackupRepository) GetExpiredBigQueryMirrorRevisions(ctxIn context.Context, maxRevisionLifetimeInWeeks int) ([]*MirrorRevision, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).GetExpiredBigQueryMirrorRevisions")
	defer span.End()
	// Filter before LEAD so only a live export or a deletion marker can
	// supersede a revision. A deletion starts its own recovery period.
	var revisions []*MirrorRevision
	_, err := d.storageService.DB().QueryContext(ctx, &revisions, `
		WITH history AS (
			SELECT sm.id, sm.backup_id, sm.source, sm.operation, sm.audit_created_timestamp, j.id AS job_id,
			       LEAD(sm.operation) OVER revisions AS next_operation,
			       LEAD(sm.audit_created_timestamp) OVER revisions AS next_created
			FROM source_metadata sm
			LEFT JOIN source_metadata_jobs smj ON smj.source_metadata_id = sm.id
			LEFT JOIN jobs j ON j.id = smj.job_id
			WHERE sm.audit_deleted_timestamp IS NULL
			  AND ((sm.operation = ? AND smj.job_id IS NULL)
			       OR (sm.operation IN (?, ?) AND j.status = ? AND j.audit_deleted_timestamp IS NULL
			           AND j.backup_id = sm.backup_id AND j.source = sm.source))
			WINDOW revisions AS (PARTITION BY sm.backup_id, sm.source ORDER BY sm.audit_created_timestamp, sm.id)
		)
		SELECT h.id AS source_metadata_id, h.job_id, h.backup_id, h.source,
		       b.bigquery_dataset, b.target_project, b.target_sink, b.mirror_lifetime_in_days
		FROM history h
		JOIN backups b ON b.id = h.backup_id
		WHERE b.type = ? AND b.strategy = ? AND b.status IS DISTINCT FROM ?
		  AND b.audit_deleted_timestamp IS NULL
		  AND (
		    (b.mirror_lifetime_in_days > 0
		     AND h.audit_created_timestamp < NOW() - interval '1 day' * b.mirror_lifetime_in_days)
		    OR (h.audit_created_timestamp < NOW() - interval '1 week' * ?
		        AND (h.operation = ? OR h.next_operation <> ?
		             OR h.next_created < NOW() - interval '1 week' * ?))
		  )
		ORDER BY h.audit_created_timestamp, h.id
	`, Delete, Add, Update, FinishedOk, BigQuery, Mirror, BackupDeleted,
		maxRevisionLifetimeInWeeks, Delete, Delete, maxRevisionLifetimeInWeeks)
	if err != nil {
		return nil, fmt.Errorf("getting expired BigQuery mirror history: %w", err)
	}
	return revisions, nil
}

// GetScheduledBackups list backups that can have a new job prepared
func (d *defaultBackupRepository) GetScheduledBackups(ctxIn context.Context, backupType BackupType) ([]*Backup, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).GetScheduledBackups")
	defer span.End()

	var backups []*Backup

	err := d.storageService.DB().Model(&backups).
		Where("status IN (?, ?)", NotStarted, Prepared).
		Where("type = ?", backupType).
		Where("audit_deleted_timestamp IS NULL").
		Select()

	if err != nil {
		return nil, fmt.Errorf("error during executing get scheduled backup by type %s", err)
	}

	return backups, nil
}

// GetOneShotSnapshots returns one-shot backups of either type
func (d *defaultBackupRepository) GetOneShotSnapshots(ctxIn context.Context, status BackupStatus) ([]*Backup, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultBackupRepository).GetOneShotSnapshots")
	defer span.End()

	var backups []*Backup

	err := d.storageService.DB().Model(&backups).
		Where("status = ?", status).
		Where("strategy = ?", Snapshot).
		Where("audit_deleted_timestamp IS NULL").
		Where("snapshot_frequency_in_hours = 0").
		Select()

	if err != nil {
		return nil, fmt.Errorf("error during executing get one shot snapshots by status statement: %s", err)
	}

	return backups, nil
}
