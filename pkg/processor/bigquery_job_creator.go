package processor

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/service/bigquery"
	"go.opentelemetry.io/otel"
	"google.golang.org/api/googleapi"
)

const batchSize = 100

// BigQueryJobCreator prepares jobs for BigQuery
type BigQueryJobCreator struct {
	BackupRepository            repository.BackupRepository
	JobRepository               repository.JobRepository
	SourceMetadataRepository    repository.SourceMetadataRepository
	SourceMetadataJobRepository repository.SourceMetadataJobRepository
	BigQuery                    bigquery.Client
}

var BackupSourceNotFoundErr = errors.New("error: backup source not found")

// NewBigQueryJobCreator return instance of BigQueryJobCreator
func NewBigQueryJobCreator(ctxIn context.Context, backupRepository repository.BackupRepository, jobRepository repository.JobRepository, bigQueryClient bigquery.Client,
	sourceMetadataRepository repository.SourceMetadataRepository, sourceMetadataJobRepository repository.SourceMetadataJobRepository) *BigQueryJobCreator {
	_, span := otel.Tracer("").Start(ctxIn, "NewBigQueryJobCreator")
	defer span.End()

	return &BigQueryJobCreator{
		BackupRepository:            backupRepository,
		JobRepository:               jobRepository,
		SourceMetadataRepository:    sourceMetadataRepository,
		SourceMetadataJobRepository: sourceMetadataJobRepository,
		BigQuery:                    bigQueryClient,
	}
}

// PrepareJobs new BigQuery extract job
func (b *BigQueryJobCreator) PrepareJobs(ctxIn context.Context, backup *repository.Backup) error {
	return b.PrepareJobsAt(ctxIn, backup, time.Now().UTC().Truncate(time.Hour))
}

// PrepareJobsAt records the cron slot that triggered this inventory.
func (b *BigQueryJobCreator) PrepareJobsAt(ctxIn context.Context, backup *repository.Backup, slot time.Time) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*BigQueryJobCreator).PrepareJobs")
	defer span.End()

	datasetExists, err := b.BigQuery.DoesDatasetExists(ctx, backup.SourceProject, backup.Dataset)
	if err != nil {
		var apiErr *googleapi.Error
		if errors.As(err, &apiErr) && apiErr.Code == 404 {
			return BackupSourceNotFoundErr
		}
		return fmt.Errorf("check dataset %s: %w", backup.Dataset, err)
	}
	if !datasetExists {
		return BackupSourceNotFoundErr
	}
	if backup.Strategy != repository.Mirror && backup.Strategy != repository.Snapshot {
		return fmt.Errorf("unknown strategy %s", backup.Strategy)
	}
	tables, err := b.flattenTables(ctx, backup)
	if err != nil {
		return err
	}
	return b.BackupRepository.PrepareJobs(ctx, backup, slot, func(ctx context.Context) error {
		if backup.Strategy == repository.Mirror {
			return b.prepareMirrorJobs(ctx, backup, tables)
		}
		return b.prepareSnapshotJobs(ctx, backup, tables)
	})
}

func (b *BigQueryJobCreator) queued(ctx context.Context, id, source string) (bool, error) {
	jobs, err := b.JobRepository.GetByBackupIdAndSourceAndStatus(ctx, id, source, repository.NotScheduled, repository.FinishedQuotaError)
	if err != nil {
		return false, fmt.Errorf("check queued jobs for %s/%s: %w", id, source, err)
	}
	return len(jobs) > 0, nil
}

func (b *BigQueryJobCreator) prepareSnapshotJobs(ctx context.Context, backup *repository.Backup, tables []*bigquery.Table) error {
	for i := 0; i < len(tables); i += batchSize {
		var jobs []*repository.Job
		for _, table := range tables[i:min(i+batchSize, len(tables))] {
			queued, err := b.queued(ctx, backup.ID, table.Name)
			if err != nil {
				return err
			}
			if !queued {
				jobs = append(jobs, newJob(backup.ID, table.Name))
			}
		}
		if len(jobs) > 0 {
			if err := b.JobRepository.AddJobs(ctx, jobs); err != nil {
				return fmt.Errorf("insert snapshot jobs for %s: %w", backup.ID, err)
			}
		}
	}
	return nil
}

func (b *BigQueryJobCreator) prepareMirrorJobs(ctx context.Context, backup *repository.Backup, tables []*bigquery.Table) error {
	previous, err := b.SourceMetadataRepository.GetLastByBackupID(ctx, backup.ID)
	if err != nil {
		return fmt.Errorf("load previous revisions for %s: %w", backup.ID, err)
	}
	latest := make(map[string]*repository.SourceMetadata, len(previous))
	for _, meta := range previous {
		latest[meta.Source] = meta
	}
	var revisions []*repository.SourceMetadata
	jobs := make(map[string]*repository.Job)
	for _, table := range tables {
		meta := latest[table.Name]
		delete(latest, table.Name)
		op := repository.Add
		if meta != nil && !repository.Delete.EqualTo(meta.Operation) {
			modified := !meta.LastModifiedTime.IsZero() && table.LastModifiedTime.After(meta.LastModifiedTime)
			// A previously configured TTL may have removed the latest export.
			// Once expiration is disabled, an unchanged source needs a copy too.
			retired := !meta.DeletedTimestamp.IsZero() && backup.MirrorOptions.LifetimeInDays == 0
			if !meta.NeedsExport && !retired && table.Checksum == meta.SourceChecksum && !modified {
				continue
			}
			op = repository.Update
		}
		queued, err := b.queued(ctx, backup.ID, table.Name)
		if err != nil {
			return err
		}
		// Never publish a newer revision while the prior export is queued.
		// The next inventory after dispatch will see the outstanding change.
		if queued {
			continue
		}
		revisions = append(revisions, &repository.SourceMetadata{BackupID: backup.ID, Source: table.Name, SourceChecksum: table.Checksum, Operation: op.String(), LastModifiedTime: table.LastModifiedTime})
		jobs[table.Name] = newJob(backup.ID, table.Name)
	}
	for _, meta := range latest {
		if !repository.Delete.EqualTo(meta.Operation) {
			revisions = append(revisions, &repository.SourceMetadata{BackupID: backup.ID, Source: meta.Source, SourceChecksum: meta.SourceChecksum, Operation: repository.Delete.String()})
		}
	}
	for i := 0; i < len(revisions); i += batchSize {
		batch := revisions[i:min(i+batchSize, len(revisions))]
		added, err := b.SourceMetadataRepository.Add(ctx, batch)
		if err != nil {
			return fmt.Errorf("insert mirror revisions: %w", err)
		}
		if len(added) != len(batch) {
			return fmt.Errorf("inserted %d of %d mirror revisions", len(added), len(batch))
		}
		var exports []*repository.Job
		for _, meta := range added {
			if job := jobs[meta.Source]; job != nil {
				exports = append(exports, job)
			}
		}
		if len(exports) == 0 {
			continue
		}
		if err := b.JobRepository.AddJobs(ctx, exports); err != nil {
			return fmt.Errorf("insert mirror jobs: %w", err)
		}
		for _, meta := range added {
			if job := jobs[meta.Source]; job != nil {
				if err := b.SourceMetadataJobRepository.Add(ctx, meta.ID, job.ID); err != nil {
					return fmt.Errorf("link mirror export %s: %w", job.ID, err)
				}
			}
		}
	}
	return nil
}

func (b *BigQueryJobCreator) flattenTables(ctxIn context.Context, backup *repository.Backup) ([]*bigquery.Table, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*BigQueryJobCreator).flattenTables")
	defer span.End()

	var tablesToInspect []string

	// inspect only given tables
	if 0 < len(backup.BigQueryOptions.Table) {
		tablesToInspect = append(tablesToInspect, backup.BigQueryOptions.Table...)
	} else {
		// inspect whole dataset
		tablesInDataset, err := selectedDatasetTables(ctx, b.BigQuery, backup.SourceProject, backup.Dataset, backup.ExcludedTables)
		if err != nil {
			return nil, err
		}
		for _, t := range tablesInDataset {
			tablesToInspect = append(tablesToInspect, t.Name)
		}
	}

	var flattenedTables []*bigquery.Table
	seen := make(map[string]bool)
	for _, t := range tablesToInspect {
		resultingTables, err := b.listBigQueryTable(ctx, backup, t)
		if err != nil {
			// A partial inventory would record false deletions.
			return nil, fmt.Errorf("listing table %s for backup %s: %w", t, backup.ID, err)
		}
		for _, table := range resultingTables {
			if table == nil || table.Name == "" {
				return nil, fmt.Errorf("empty metadata for %s", t)
			}
			if !seen[table.Name] {
				seen[table.Name] = true
				flattenedTables = append(flattenedTables, table)
			}
		}
	}

	return flattenedTables, nil
}

func (b *BigQueryJobCreator) listBigQueryTable(ctxIn context.Context, backup *repository.Backup, table string) ([]*bigquery.Table, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*BigQueryJobCreator).listBigQueryTable")
	defer span.End()

	dataset := backup.BigQueryOptions.Dataset
	// Native snapshots already cover all partitions of the table.
	if !isSinglePartitionTable(table) && !backup.UseNativeTableSnapshots {
		partitioned, err := b.BigQuery.HasTablePartitions(ctx, backup.SourceProject, dataset, table)
		if err != nil {
			return nil, tableMetadataError(table, err)
		}
		if partitioned {
			// A 404 here can refer to the query job, not the table.
			return b.BigQuery.GetTablePartitions(ctx, backup.SourceProject, dataset, table)
		}
	}

	result, err := b.BigQuery.GetTable(ctx, backup.SourceProject, dataset, table)
	if err != nil {
		return nil, tableMetadataError(table, err)
	}
	if result == nil {
		return nil, fmt.Errorf("empty table metadata for %s", table)
	}
	return []*bigquery.Table{result}, nil
}

// Only a direct metadata lookup can confirm that a table is missing.
func tableMetadataError(table string, err error) error {
	var apiErr *googleapi.Error
	if errors.As(err, &apiErr) && apiErr.Code == 404 {
		glog.Warningf("404 Error: table with id %s not found", table)
		return nil
	}
	return err
}

func isSinglePartitionTable(table string) bool {
	return strings.Contains(table, "$")
}

func newJob(backupID string, table string) *repository.Job {
	return &repository.Job{
		ID:       generateNewID(),
		BackupID: backupID,
		Status:   repository.NotScheduled,
		Source:   table,
		Type:     repository.BigQuery,
	}
}

// Preparation and estimation use the same inventory when the user selects
// the whole dataset. An explicit table selection bypasses the exclusion list.
func selectedDatasetTables(ctx context.Context, client bigquery.Client, project, dataset string, excluded []string) ([]*bigquery.Table, error) {
	tables, err := client.GetTablesInDataset(ctx, project, dataset)
	if err != nil {
		return nil, fmt.Errorf("list tables in %s.%s: %w", project, dataset, err)
	}
	seen := make(map[string]bool, len(excluded))
	for _, name := range excluded {
		seen[name] = true
	}
	selected := make([]*bigquery.Table, 0, len(tables))
	for _, table := range tables {
		if table == nil || table.Name == "" {
			return nil, fmt.Errorf("empty table in dataset %s", dataset)
		}
		if !seen[table.Name] {
			selected = append(selected, table)
			seen[table.Name] = true
		}
	}
	return selected, nil
}
