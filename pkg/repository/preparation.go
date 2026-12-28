package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/go-pg/pg/v10"
	"github.com/ottogroup/penelope/pkg/service"
)

type preparationTxKey struct{}

// The preparation callback spans the job, metadata and link repositories.
// Keep their queries on the same connection until the schedule is committed.
func preparationDB(ctx context.Context, s *service.Service) pg.DBI {
	if tx, ok := ctx.Value(preparationTxKey{}).(*pg.Tx); ok {
		return tx
	}
	return s.DB()
}

// PrepareJobs serializes the commit for one backup. Cloud discovery happens
// before taking this lock. Ignore a stale inventory if another worker prepared
// the backup, or the user changed it in the meantime.
func (d *defaultBackupRepository) PrepareJobs(ctx context.Context, candidate *Backup, slot time.Time, write func(context.Context) error) error {
	return d.storageService.DB().RunInTransaction(ctx, func(tx *pg.Tx) error {
		current := &Backup{ID: candidate.ID}
		if err := tx.ModelContext(ctx, current).WherePK().For("UPDATE").Select(); err != nil {
			return fmt.Errorf("lock backup %s for preparation: %w", candidate.ID, err)
		}
		if !current.CanSchedule() || current.Status != candidate.Status ||
			!current.LastScheduledTime.Equal(candidate.LastScheduledTime) ||
			!current.UpdatedTimestamp.Equal(candidate.UpdatedTimestamp) ||
			(current.IsOneshot() && (current.Status == Prepared || !current.LastScheduledTime.IsZero())) {
			return nil
		}
		if err := write(context.WithValue(ctx, preparationTxKey{}, tx)); err != nil {
			return err
		}
		current.Status = Prepared
		current.LastScheduledTime = slot.UTC().Truncate(time.Hour)
		current.UpdatedTimestamp = time.Now().UTC()
		_, err := tx.ModelContext(ctx, current).Column("status", "last_scheduled_timestamp", "audit_updated_timestamp").WherePK().Update()
		return err
	})
}
