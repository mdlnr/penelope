package repository

import (
	"context"
	"time"

	"github.com/go-pg/pg/v10"
	"github.com/go-pg/pg/v10/orm"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/pkg/errors"
	"go.opentelemetry.io/otel"
)

// SourceTrashcanRepository defines operation for SourceTrashcan
type SourceTrashcanRepository interface {
	Apply(ctx context.Context, entry SourceTrashcan, operation Operation, changeObject func() error) error
	Add(ctxIn context.Context, backupID string, source string, timestamp time.Time) error
	Delete(ctxIn context.Context, backupID string, source string) error
	FilterExistingEntries(ctxIn context.Context, sources []SourceTrashcan) ([]SourceTrashcan, error)
	GetBefore(ctxIn context.Context, backupID string, deltaWeeks int) ([]*SourceTrashcan, error)
}

// defaultSourceTrashcan implements SourceTrashcanRepository
type defaultSourceTrashcan struct {
	storageService *service.Service
}

// NewSourceTrashcanRepository return instance of SourceTrashcanRepository
func NewSourceTrashcanRepository(ctxIn context.Context, credentialsProvider secret.SecretProvider) (SourceTrashcanRepository, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "NewSourceTrashcanRepository")
	defer span.End()

	storageService, err := service.NewStorageService(ctx, credentialsProvider)
	if err != nil {
		return nil, err
	}

	return &defaultSourceTrashcan{storageService: storageService}, nil
}

// Add records a deletion. A newer deletion of the same path starts a new
// recovery period, but stale events must never shorten an existing one.
func (d *defaultSourceTrashcan) Add(ctxIn context.Context, backupID string, source string, timestamp time.Time) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultSourceTrashcan).Add")
	defer span.End()

	result, err := recordDeletion(ctx, d.storageService.DB(), SourceTrashcan{
		BackupID:         backupID,
		Source:           source,
		CreatedTimestamp: timestamp,
	})

	if err != nil {
		return errors.Wrap(err, "error during executing add statement")
	}
	if result.RowsAffected() == 0 {
		return errors.Errorf("trashcan already tracks an equal or newer deletion of %s for backup %s", source, backupID)
	}

	return nil
}

func recordDeletion(ctx context.Context, db pg.DBI, entry SourceTrashcan) (pg.Result, error) {
	return db.ModelContext(ctx, &entry).OnConflict("(backup_id, source) DO UPDATE").
		Set("audit_created_timestamp = EXCLUDED.audit_created_timestamp").
		Where("st.audit_created_timestamp < EXCLUDED.audit_created_timestamp").
		Insert()
}

// Apply serializes moves and removals for a single (backup, path). Stage the
// change first so a stale worker never touches a newer object. Commit the row
// only after the object operation succeeds. The callback must allow retries
// in case the object changed but the transaction failed to commit.
func (d *defaultSourceTrashcan) Apply(ctx context.Context, entry SourceTrashcan, operation Operation, changeObject func() error) error {
	if entry.BackupID == "" || entry.Source == "" || entry.CreatedTimestamp.IsZero() || changeObject == nil {
		return errors.New("incomplete trashcan change")
	}
	return d.storageService.DB().RunInTransaction(ctx, func(tx *pg.Tx) error {
		// A manual cleanup claims the backup under FOR UPDATE. Wait for a
		// pending claim and keep it from starting in the middle of a move.
		backup := &Backup{ID: entry.BackupID}
		if err := tx.ModelContext(ctx, backup).Column("trashcan_cleanup_status").WherePK().For("SHARE").Select(); err != nil {
			return errors.Wrap(err, "check trashcan cleanup status")
		}
		if backup.TrashcanCleanup.Status == InProgressCleanupTrashcanCleanupStatus {
			return ErrTrashcanCleanupConflict
		}
		var result pg.Result
		var err error
		switch operation {
		case Add:
			result, err = recordDeletion(ctx, tx, entry)
		case Delete:
			result, err = tx.ModelContext(ctx, &entry).
				Where("backup_id = ? AND source = ? AND audit_created_timestamp = ?", entry.BackupID, entry.Source, entry.CreatedTimestamp).
				Delete()
		default:
			return errors.Errorf("unsupported trashcan operation %q", operation)
		}
		if err != nil {
			return errors.Wrap(err, "stage trashcan change")
		}
		if result.RowsAffected() == 0 {
			return nil
		}
		return changeObject()
	})
}

// Delete delete source trashcan entry
func (d *defaultSourceTrashcan) Delete(ctxIn context.Context, backupID string, source string) error {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultSourceTrashcan).Delete")
	defer span.End()

	_, err := d.storageService.
		DB().
		Model(&SourceTrashcan{}).
		Where("backup_id = ?", backupID).
		Where("source = ?", source).
		Delete()

	if err != nil {
		return errors.Wrapf(err, "error during executing delete statement for backupID=%s and source=%s", backupID, source)
	}

	return nil
}

// FilterExistingEntries get source trashcan for a given sources
func (d *defaultSourceTrashcan) FilterExistingEntries(ctxIn context.Context, sources []SourceTrashcan) ([]SourceTrashcan, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultSourceTrashcan).FilterExistingEntries")
	defer span.End()

	if len(sources) == 0 {
		return nil, nil
	}

	var sourceTrashcans []SourceTrashcan
	query := d.storageService.
		DB().
		Model(&sourceTrashcans)

	for _, source := range sources {
		query = query.WhereOrGroup(func(query *orm.Query) (*orm.Query, error) {
			query = query.
				Where("backup_id = ?", source.BackupID).
				Where("source = ?", source.Source)
			return query, nil
		})
	}

	err := query.Select()
	if err != nil {
		return nil, errors.Wrapf(err, "error during executing filter existing entries")
	}

	return sourceTrashcans, nil
}

// GetBefore lists expired entries for a single backup.
func (d *defaultSourceTrashcan) GetBefore(ctxIn context.Context, backupID string, deltaWeeks int) ([]*SourceTrashcan, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultSourceTrashcan).GetBefore")
	defer span.End()

	var sourceTrashcans []*SourceTrashcan

	err := d.storageService.DB().
		Model(&sourceTrashcans).
		Where("backup_id = ?", backupID).
		Where("audit_created_timestamp < NOW() - (interval '1 week' * ?)", deltaWeeks).
		Select()

	if err != nil {
		return nil, errors.Wrapf(err, "error during executing get after delta weeks")
	}

	return sourceTrashcans, nil
}
