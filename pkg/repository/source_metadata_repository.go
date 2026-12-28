package repository

import (
	"context"
	"fmt"

	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"go.opentelemetry.io/otel"
)

// SourceMetadataRepository defines operation for SourceMetadata
type SourceMetadataRepository interface {
	Add(context.Context, []*SourceMetadata) ([]*SourceMetadata, error)
	GetLastByBackupID(ctxIn context.Context, backupID string) ([]*SourceMetadata, error)
	MarkDeleted(context.Context, int) error
}

// NewSourceMetadataRepository return instance of SourceMetadataRepository
func NewSourceMetadataRepository(ctxIn context.Context, credentialsProvider secret.SecretProvider) (SourceMetadataRepository, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "NewSourceMetadataRepository")
	defer span.End()

	storageService, err := service.NewStorageService(ctx, credentialsProvider)
	if err != nil {
		return nil, err
	}
	return &defaultSourceMetadataRepository{storageService: storageService}, nil
}

type defaultSourceMetadataRepository struct {
	storageService *service.Service
}

// Add new SourceMetadata entries
func (b *defaultSourceMetadataRepository) Add(ctxIn context.Context, sourceMetadata []*SourceMetadata) ([]*SourceMetadata, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultSourceMetadataRepository).Add")
	defer span.End()

	if len(sourceMetadata) == 0 {
		return sourceMetadata, nil
	}
	// A single multi-row INSERT is atomic even outside a preparation.
	_, err := preparationDB(ctx, b.storageService).ModelContext(ctx, &sourceMetadata).Returning("*").Insert()
	return sourceMetadata, err
}

// GetLastByBackupID picks one revision per source, including delete markers.
// An unlinked or failed export must be retried even when its checksum is unchanged.
func (b *defaultSourceMetadataRepository) GetLastByBackupID(ctxIn context.Context, backupID string) ([]*SourceMetadata, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultSourceMetadataRepository).GetLastByBackupID")
	defer span.End()
	var rows []struct {
		SourceMetadata
		Retry bool
	}
	_, err := preparationDB(ctx, b.storageService).QueryContext(ctx, &rows, `
 SELECT latest.*, (latest.operation <> ? AND latest.audit_deleted_timestamp IS NULL
                     AND (j.id IS NULL OR j.audit_deleted_timestamp IS NOT NULL OR j.status IN (?, ?, ?))) AS retry
 FROM (
      SELECT DISTINCT ON (source) * FROM source_metadata
      WHERE backup_id = ?
      ORDER BY source, audit_created_timestamp DESC, id DESC
 ) AS latest
 LEFT JOIN source_metadata_jobs AS link ON link.source_metadata_id = latest.id
 LEFT JOIN jobs AS j ON j.id = link.job_id AND j.backup_id = latest.backup_id AND j.source = latest.source`, Delete, Error, FinishedError, JobDeleted, backupID)
	if err != nil {
		return nil, err
	}
	result := make([]*SourceMetadata, len(rows))
	for i := range rows {
		rows[i].NeedsExport = rows[i].Retry
		result[i] = &rows[i].SourceMetadata
	}
	return result, nil
}

// MarkDeleted retires the revision and its linked export in one statement.
// A failed write must leave both visible for the next cleanup attempt.
func (b *defaultSourceMetadataRepository) MarkDeleted(ctx context.Context, id int) error {
	ctx, span := otel.Tracer("").Start(ctx, "(*defaultSourceMetadataRepository).MarkDeleted")
	defer span.End()

	_, err := b.storageService.DB().ExecContext(ctx, `
		WITH retired AS (
			UPDATE source_metadata SET audit_deleted_timestamp = NOW()
			WHERE id = ? AND audit_deleted_timestamp IS NULL
			RETURNING id, backup_id, source
		)
		UPDATE jobs j SET status = ?, audit_updated_timestamp = NOW(), audit_deleted_timestamp = NOW()
		FROM retired r JOIN source_metadata_jobs link ON link.source_metadata_id = r.id
		WHERE j.id = link.job_id AND j.backup_id = r.backup_id AND j.source = r.source
		  AND j.status = ? AND j.audit_deleted_timestamp IS NULL
	`, id, JobDeleted, FinishedOk)
	if err != nil {
		return fmt.Errorf("retiring mirror revision %d: %w", id, err)
	}
	return nil
}
