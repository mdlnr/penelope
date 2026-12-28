package repository

import (
	"context"
	_ "embed"
	"time"

	"github.com/go-pg/pg/v10"
)

// Inspection is the entire persistence surface available to the monitoring
// tools. Each call observes one snapshot, including the access check and any
// subsequent job lookups. The transaction and write repositories stay private.
type Inspection interface {
	Backups(project string, kind BackupType, state BackupStatus, after string, limit int) ([]Backup, error)
	Backup(id string, projects []string) (Backup, error)
	Jobs(backupID string, statuses []JobStatus, page Page) ([]Job, int, error)
	Health(filter HealthFilter) (HealthReport, error)
	RecoveryPoints(backup Backup, filter PointFilter) ([]RecoveryPoint, error)
}

type Inspect func(context.Context, func(Inspection) error) error

func NewInspection(db *pg.DB) Inspect {
	return func(ctx context.Context, read func(Inspection) error) error {
		return db.RunInTransaction(ctx, func(tx *pg.Tx) error {
			if _, err := tx.ExecContext(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY"); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "SET LOCAL statement_timeout = '5s'"); err != nil {
				return err
			}
			return read(inspection{ctx, tx})
		})
	}
}

type inspection struct {
	ctx context.Context
	tx  *pg.Tx
}

// Avoid loading descriptions, provider errors or unbounded table lists for inventory.
var inventoryColumns = []string{
	"id", "project", "type", "status", "strategy", "bigquery_dataset", "cloudstorage_bucket",
	"bigquery_use_native_table_snapshots", "snapshot_frequency_in_hours", "snapshot_lifetime_in_days",
	"mirror_lifetime_in_days", "recovery_point_objective", "last_scheduled_timestamp",
	"audit_created_timestamp", "audit_deleted_timestamp", "target_region", "target_dual_region",
}

func (r inspection) Backups(project string, kind BackupType, state BackupStatus, after string, limit int) ([]Backup, error) {
	var backups []Backup
	q := r.tx.ModelContext(r.ctx, &backups).Column(inventoryColumns...).
		Where("project = ?", project).Where("id > ?", after).Order("id ASC").Limit(limit)
	if kind != "" {
		q = q.Where("type = ?", kind)
	}
	if state != "" {
		q = q.Where("status = ?", state)
	}
	err := q.Select()
	return backups, err
}

func (r inspection) Backup(id string, projects []string) (Backup, error) {
	var b Backup
	if len(projects) == 0 {
		return b, pg.ErrNoRows
	}
	err := r.tx.ModelContext(r.ctx, &b).Column(inventoryColumns...).
		Column("target_project", "target_sink", "cloudstorage_include_path", "cloudstorage_exclude_path").
		Where("id = ?", id).Where("project IN (?)", pg.In(projects)).Select()
	return b, err
}

func (r inspection) Jobs(backupID string, statuses []JobStatus, page Page) ([]Job, int, error) {
	var jobs []Job
	q := r.tx.ModelContext(r.ctx, &jobs).Where("backup_id = ?", backupID)
	total, err := q.Count()
	if err != nil {
		return nil, 0, err
	}
	if len(statuses) != 0 {
		q = q.Where("status IN (?)", pg.In(statuses))
	}
	err = q.Column("id", "source", "status", "audit_created_timestamp", "audit_updated_timestamp", "audit_deleted_timestamp").
		OrderExpr("audit_created_timestamp DESC NULLS LAST, id DESC").
		Offset(page.Size * page.Number).Limit(page.Size + 1).Select()
	return jobs, total, err
}

type HealthTotals struct {
	TotalBackups      int `json:"total_backups"`
	OverdueBackups    int `json:"overdue_backups"`
	TotalRows         int `json:"total_rows"`
	FailedJobs        int `json:"failed_jobs_in_window"`
	UnresolvedSources int `json:"unresolved_sources"`
	StuckJobs         int `json:"stuck_jobs"`
	AtRiskSources     int `json:"rpo_at_risk_sources"`
	UnknownSources    int `json:"rpo_unknown_sources"`
}

type HealthFilter struct {
	Projects      []string
	Since, AsOf   time.Time
	Indicator     string
	Offset, Limit int
}

type HealthReport struct {
	AsOf         time.Time             `json:"as_of"`
	Since        time.Time             `json:"since"`
	Totals       HealthTotals          `json:"totals"`
	MatchingRows int                   `json:"matching_rows"`
	Sources      []ProjectSourceHealth `json:"sources"`
}

type ProjectSourceHealth struct {
	Project string `json:"project"`
	Dataset string `json:"dataset,omitempty"`
	SourceHealth
}

// SourceHealth is limited to metadata suitable for viewer access.
type SourceHealth struct {
	BackupID         string       `json:"backup_id"`
	Status           BackupStatus `json:"state"`
	Type             BackupType   `json:"type"`
	Strategy         Strategy     `json:"strategy"`
	Schedule         string       `json:"schedule"`
	LastScheduled    *time.Time   `json:"last_scheduled,omitempty"`
	Source           string       `json:"source"`
	SuccessAt        *time.Time   `json:"last_success_job_created_at,omitempty"`
	RPOHours         int          `json:"rpo_hours"`
	RPO              string       `json:"rpo_evidence"`
	Failure          string       `json:"failure"`
	FailuresInWindow int          `json:"failed_jobs_in_window"`
	FailureID        string       `json:"failure_job_id,omitempty"`
	FailureAt        *time.Time   `json:"failure_job_created_at,omitempty"`
	FailureStatus    JobStatus    `json:"failure_status,omitempty"`
	StuckCount       int          `json:"stuck_count"`
	StuckID          string       `json:"oldest_stuck_job_id,omitempty"`
	StuckSince       *time.Time   `json:"stuck_since,omitempty"`
}

//go:embed inspection_health.sql
var healthSQL string

func (r inspection) Health(filter HealthFilter) (HealthReport, error) {
	report := HealthReport{Since: filter.Since.UTC(), AsOf: filter.AsOf.UTC(), Sources: []ProjectSourceHealth{}}
	if len(filter.Projects) == 0 {
		return report, nil
	}
	type healthRow struct {
		HealthTotals
		MatchingRows int
		ProjectSourceHealth
		Priority int
	}
	var rows []healthRow
	_, err := r.tx.QueryContext(r.ctx, &rows, healthSQL, pg.In(filter.Projects), report.Since, report.AsOf,
		filter.Offset, filter.Limit, filter.Indicator)
	if err != nil {
		return HealthReport{}, err
	}
	for _, row := range rows {
		report.Totals, report.MatchingRows = row.HealthTotals, row.MatchingRows
		if row.BackupID != "" {
			report.Sources = append(report.Sources, row.ProjectSourceHealth)
		}
	}
	return report, nil
}

type PointFilter struct {
	Source, JobID string
	Before, AsOf  time.Time
	AfterID       string
	AfterTime     time.Time
	Limit         int
}

// RecoveryPoint is evidence of a reported job, never proof of data capture.
type RecoveryPoint struct {
	JobID       string     `json:"job_id"`
	CreatedAt   time.Time  `json:"job_created_at"`
	UpdatedAt   *time.Time `json:"job_updated_at,omitempty"`
	LastFailure *time.Time `json:"last_failed_job_created_at,omitempty"`
	Ambiguous   bool       `json:"ambiguous_time"`
}

//go:embed inspection_points.sql
var pointsSQL string

func (r inspection) RecoveryPoints(b Backup, f PointFilter) ([]RecoveryPoint, error) {
	var points []RecoveryPoint
	_, err := r.tx.QueryContext(r.ctx, &points, pointsSQL, b.ID, f.Source, f.Before.UTC(), f.AsOf.UTC(),
		f.JobID, f.AfterID, f.AfterTime.UTC(), f.Limit)
	return points, err
}
