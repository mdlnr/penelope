package memory

import (
	"context"
	"fmt"
	"time"

	"github.com/ottogroup/penelope/pkg/repository"
	"go.opentelemetry.io/otel"
)

// BackupRepository access to stored state of backups
type BackupRepository struct {
	backups []*repository.Backup
}

func (r *BackupRepository) MarkTrashcanCleanup(_ context.Context, id string, status repository.TrashcanCleanup) error {
	for _, backup := range r.backups {
		if backup.ID == id {
			return backup.TransitionTrashcanCleanup(status, time.Now().UTC())
		}
	}
	return fmt.Errorf("backup %s not found", id)
}

func (r *BackupRepository) GetBackupsByCleanupTrashcanStatus(_ context.Context, status repository.TrashcanCleanupStatus) ([]*repository.Backup, error) {
	var backups []*repository.Backup
	for _, backup := range r.backups {
		if backup.SupportsTrashcan() && backup.TrashcanCleanup.Status == status {
			backups = append(backups, backup)
		}
	}
	return backups, nil
}

func (r *BackupRepository) UpdateBackup(ctxIn context.Context, updateFields repository.UpdateFields) error {
	_, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).UpdateBackupStatus")
	defer span.End()

	for _, backup := range r.backups {
		if backup.ID != updateFields.BackupID {
			continue
		}
		if updateFields.ExpectedStatus != "" && backup.Status != updateFields.ExpectedStatus {
			return fmt.Errorf("backup status changed")
		}
		if updateFields.ExpectedSnapshotTTL != nil && backup.SnapshotOptions.LifetimeInDays != *updateFields.ExpectedSnapshotTTL {
			return fmt.Errorf("backup retention changed")
		}
		updateFields.ApplyTo(backup)
		return nil
	}
	return fmt.Errorf("backup %s not found", updateFields.BackupID)
}

// GetOneShotSnapshots returns one-shot backups of either type
func (r *BackupRepository) GetOneShotSnapshots(ctxIn context.Context, status repository.BackupStatus) (backups []*repository.Backup, err error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).GetOneShotSnapshots")
	defer span.End()

	for _, backup := range r.backups {
		if backup.Status == status && backup.IsOneshot() && backup.DeletedTimestamp.IsZero() {
			backups = append(backups, backup)
		}
	}
	return backups, err
}

func (r *BackupRepository) PrepareJobs(ctx context.Context, b *repository.Backup, slot time.Time, write func(context.Context) error) error {
	if !b.CanSchedule() || (b.IsOneshot() && (b.Status == repository.Prepared || !b.LastScheduledTime.IsZero())) {
		return nil
	}
	if err := write(ctx); err != nil {
		return err
	}
	return r.UpdateLastScheduledTime(ctx, b.ID, slot.UTC().Truncate(time.Hour), repository.Prepared)
}

// UpdateLastCleanupTime is not implemented
func (r *BackupRepository) UpdateLastCleanupTime(ctxIn context.Context, backupID string, lastCleanupTime time.Time) error {
	_, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).UpdateLastCleanupTime")
	defer span.End()

	panic("implement me")
}

// GetExpiredBigQueryMirrorRevisions is not implemented
func (r *BackupRepository) GetExpiredBigQueryMirrorRevisions(ctxIn context.Context, maxRevisionLifetimeInWeeks int) ([]*repository.MirrorRevision, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).GetExpiredBigQueryMirrorRevisions")
	defer span.End()

	panic("implement me")
}

// AddBackup create new backup
func (r *BackupRepository) AddBackup(ctxIn context.Context, backup *repository.Backup) (*repository.Backup, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).AddBackup")
	defer span.End()

	r.backups = append(r.backups, backup)
	backup.CreatedTimestamp = time.Now().UTC()
	return backup, nil
}

// GetBackup get backup details
func (r *BackupRepository) GetBackup(ctxIn context.Context, backupID string) (*repository.Backup, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).GetBackup")
	defer span.End()

	for _, b := range r.backups {
		if b.ID == backupID {
			return b, nil
		}
	}
	return nil, fmt.Errorf("backup %s not found", backupID)
}

// GetBackups list backups with filtering
func (r *BackupRepository) GetBackups(ctxIn context.Context, backupFilter repository.BackupFilter) (backups []*repository.Backup, err error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).GetBackups")
	defer span.End()

	backups = append(backups, r.backups...)
	return backups, err
}

// MarkDeleted mark backup as deleted
func (r *BackupRepository) MarkDeleted(ctxIn context.Context, backupID string) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).MarkDeleted")
	defer span.End()

	b, err := r.GetBackup(ctx, backupID)
	if err != nil {
		return err
	}
	b.DeletedTimestamp = time.Now().UTC()
	return nil
}

// MarkStatus mark backup as status
func (r *BackupRepository) MarkStatus(ctxIn context.Context, backupID string, status repository.BackupStatus) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).MarkDeleted")
	defer span.End()

	b, err := r.GetBackup(ctx, backupID)
	if err != nil {
		return err
	}
	if b.Status == repository.BackupDeleted {
		b.DeletedTimestamp = time.Now().UTC()
	}
	b.Status = status
	return nil
}

// UpdateBackupStatus change backup status
func (r *BackupRepository) UpdateBackupStatus(ctxIn context.Context, backupID string, status repository.BackupStatus) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).UpdateBackupStatus")
	defer span.End()

	b, err := r.GetBackup(ctx, backupID)
	if err != nil {
		return err
	}
	b.Status = status
	return nil
}

// UpdateLastScheduledTime set last time when backup was scheduled
func (r *BackupRepository) UpdateLastScheduledTime(ctxIn context.Context, backupID string, lastScheduledTime time.Time, status repository.BackupStatus) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).UpdateLastScheduledTime")
	defer span.End()

	b, err := r.GetBackup(ctx, backupID)
	if err != nil {
		return err
	}
	b.LastScheduledTime = lastScheduledTime
	b.Status = status
	return nil
}

// GetByBackupStatus return backups by status
func (r *BackupRepository) GetByBackupStatus(ctxIn context.Context, status repository.BackupStatus) (backups []*repository.Backup, err error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).GetByBackupStatus")
	defer span.End()

	for _, b := range r.backups {
		if b.Status == status {
			backups = append(backups, b)
		}
	}
	return backups, err
}

// GetByBackupStrategy return backups by strategy
func (r *BackupRepository) GetByBackupStrategy(ctxIn context.Context, strategy repository.Strategy) (backups []*repository.Backup, err error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).GetByBackupStrategy")
	defer span.End()

	for _, b := range r.backups {
		if b.Strategy == strategy {
			backups = append(backups, b)
		}
	}
	return backups, err
}

// GetExpired returns backups that are expired
func (r *BackupRepository) GetExpired(context.Context, repository.BackupType) (backups []*repository.Backup, err error) {
	now := time.Now().UTC()
	for _, b := range r.backups {
		if b.SnapshotOptions.LifetimeInDays < 1 {
			continue
		}
		expireAt := b.CreatedTimestamp.UTC().Add(time.Duration(b.SnapshotOptions.LifetimeInDays) * 24 * time.Hour)
		if now.Unix() > expireAt.Unix() {
			backups = append(backups, b)
		}
	}
	return backups, err
}

// GetScheduledBackups list backups that can have a new job prepared
func (r *BackupRepository) GetScheduledBackups(ctxIn context.Context, backupType repository.BackupType) (backups []*repository.Backup, err error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*BackupRepository).GetScheduledBackups")
	defer span.End()

	for _, b := range r.backups {
		if b.Type == backupType && b.CanSchedule() {
			backups = append(backups, b)
		}
	}
	return backups, err
}
