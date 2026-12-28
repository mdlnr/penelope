package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-pg/pg/v10"
)

var ErrTrashcanCleanupConflict = errors.New("trashcan cleanup is already scheduled, running or no longer available")

// Only Cloud Storage mirrors move deleted source objects into a trashcan.
// Pausing or losing the source does not remove an existing destination.
func (b Backup) SupportsTrashcan() bool {
	return b.Type == CloudStorage && b.Strategy == Mirror && !b.UseNativeTableSnapshots &&
		b.ID != "" && strings.TrimSpace(b.Sink) != "" && strings.TrimSpace(b.TargetProject) != "" &&
		b.DeletedTimestamp.IsZero() && b.Status != ToDelete && b.Status != BackupDeleted && b.Status != Provisioning
}

// TransitionTrashcanCleanup validates the previous state. Callers must lock the
// backup until the change has been persisted.
func (b *Backup) TransitionTrashcanCleanup(next TrashcanCleanup, now time.Time) error {
	current := b.TrashcanCleanup
	next.LastScheduled = current.LastScheduled
	started := next.StartRunningTimestamp
	next.StartRunningTimestamp = time.Time{}
	switch next.Status {
	case ScheduledTrashcanCleanupStatus:
		if !b.SupportsTrashcan() || (current.Status != "" && current.Status != NoopCleanupTrashcanCleanupStatus && current.Status != ErrorCleanupTrashcanCleanupStatus) {
			return ErrTrashcanCleanupConflict
		}
		next.LastScheduled = now
	case InProgressCleanupTrashcanCleanupStatus:
		if !b.SupportsTrashcan() || current.Status != ScheduledTrashcanCleanupStatus {
			return ErrTrashcanCleanupConflict
		}
		if started.IsZero() {
			started = now
		}
		next.StartRunningTimestamp = started.UTC().Truncate(time.Microsecond)
	case NoopCleanupTrashcanCleanupStatus, ErrorCleanupTrashcanCleanupStatus:
		// A pending deletion may have arrived after the worker claimed the
		// trashcan. Let the worker release it so sink removal can proceed.
		if current.Status != InProgressCleanupTrashcanCleanupStatus || !current.StartRunningTimestamp.Equal(started) {
			return ErrTrashcanCleanupConflict
		}
	default:
		return fmt.Errorf("unknown trashcan state %q", next.Status)
	}
	b.TrashcanCleanup = next
	return nil
}

func (d *defaultBackupRepository) MarkTrashcanCleanup(ctx context.Context, id string, next TrashcanCleanup) error {
	return d.storageService.DB().RunInTransaction(ctx, func(tx *pg.Tx) error {
		b := &Backup{ID: id}
		if err := tx.ModelContext(ctx, b).WherePK().For("UPDATE").Select(); err != nil {
			return fmt.Errorf("lock trashcan for %s: %w", id, err)
		}
		if err := b.TransitionTrashcanCleanup(next, time.Now().UTC()); err != nil {
			return err
		}
		if next.Status == NoopCleanupTrashcanCleanupStatus {
			// The sweep removed all entries. Application moves are excluded
			// while InProgress, so only this backup's old records are cleared.
			if _, err := tx.ModelContext(ctx, (*SourceTrashcan)(nil)).Where("backup_id = ?", id).Delete(); err != nil {
				return fmt.Errorf("clear trashcan records for %s: %w", id, err)
			}
		}
		_, err := tx.ModelContext(ctx, b).Column("trashcan_cleanup_status", "trashcan_cleanup_error_message",
			"trashcan_cleanup_start_running_timestamp", "trashcan_cleanup_last_scheduled_timestamp").WherePK().Update()
		return err
	})
}

func (d *defaultBackupRepository) GetBackupsByCleanupTrashcanStatus(ctx context.Context, status TrashcanCleanupStatus) ([]*Backup, error) {
	var backups []*Backup
	err := d.storageService.DB().ModelContext(ctx, &backups).Where("trashcan_cleanup_status = ?", status).
		Where("type = ? AND strategy = ?", CloudStorage, Mirror).Where("audit_deleted_timestamp IS NULL").Select()
	if err != nil {
		return nil, fmt.Errorf("list trashcan cleanups: %w", err)
	}
	eligible := backups[:0]
	for _, b := range backups {
		if status == InProgressCleanupTrashcanCleanupStatus || b.SupportsTrashcan() {
			eligible = append(eligible, b)
		}
	}
	return eligible, nil
}
