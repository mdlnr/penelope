package bigquery

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	bq "cloud.google.com/go/bigquery"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/repository"
	"go.opentelemetry.io/otel"
	"google.golang.org/api/googleapi"
)

// ExtractJobHandler represent exporting data from BigQuery
type ExtractJobHandler struct {
	bq Client
}

// NewExtractJobHandler create new instance of ExtractJobHandler
func NewExtractJobHandler(ctxIn context.Context, tokenSourceProvider impersonate.TargetPrincipalForProjectProvider, srcProjectID, targetProjectID string) (*ExtractJobHandler, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "NewExtractJobHandler")
	defer span.End()

	bgClient, err := NewBigQueryClient(ctx, tokenSourceProvider, srcProjectID, targetProjectID)
	if err != nil {
		return &ExtractJobHandler{}, fmt.Errorf("can not create instance of ExtractJobHandler: %s", err)
	}
	if bgClient == nil || !bgClient.IsInitialized(ctx) {
		return &ExtractJobHandler{}, fmt.Errorf("can not create instance of ExtractJobHandler with unititialized Client")
	}

	return &ExtractJobHandler{bq: bgClient}, nil
}

// CreateAvroJob start a BigQuery job that export data in AVRO format
func (e *ExtractJobHandler) CreateAvroJob(ctxIn context.Context, dataset, table, sinkURI, jobID string) (repository.ExtractJobID, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*ExtractJobHandler).CreateAvroJob")
	defer span.End()

	extractor := e.bq.ExtractTableToGcsAsAvro(ctx, dataset, table, sinkURI)

	extractor.JobID = jobID
	job, err := extractor.Run(ctx)
	if duplicateJob(err) && jobID != "" {
		// Once the insert has conflicted, a lookup error is not a rejection
		// of the original job. Keep the conflict retryable until it is visible.
		metadata, lookupErr := e.bq.GetDatasetDetails(ctx, extractor.Src.ProjectID, dataset)
		if lookupErr != nil {
			return "", fmt.Errorf("%w (could not locate existing job %s: %v)", err, jobID, lookupErr)
		}
		id := repository.NewExtractJobIDWithLocation(jobID, metadata.Location)
		if _, lookupErr := e.bq.GetExtractJobStatus(ctx, id); lookupErr != nil {
			return "", fmt.Errorf("%w (could not verify existing job %s: %v)", err, id, lookupErr)
		}
		return id, nil
	}
	if err != nil {
		return "", err
	}

	return repository.NewExtractJobIDWithLocation(job.ID(), job.Location()), nil
}

type SnapshotTable struct {
	Dataset string
	Name    string
}

type CreateTableSnapshotJobRequest struct {
	JobID          string
	Source         SnapshotTable
	Target         SnapshotTable
	LifetimeInDays uint
}

// CreateTableSnapshotJob start a BigQuery copy job that creates a native table snapshot
func (e *ExtractJobHandler) CreateTableSnapshotJob(ctxIn context.Context, req CreateTableSnapshotJobRequest) (repository.ExtractJobID, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*ExtractJobHandler).CreateTableSnapshotJob")
	defer span.End()

	return e.bq.CopyTableAsSnapshot(ctx, req)
}

// GetStatusOfJob get actual status for a BigQuery job
func (e *ExtractJobHandler) GetStatusOfJob(ctxIn context.Context, extractJobID repository.ExtractJobID) (ExtractJobState, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*ExtractJobHandler).GetStatusOfJob")
	defer span.End()

	jobStatus, err := e.bq.GetExtractJobStatus(ctx, extractJobID)
	if err != nil {
		return StateUnspecified, err
	}

	if jobStatus == nil {
		return StateUnspecified, fmt.Errorf("job %s has no status", extractJobID)
	}
	if err := jobStatus.Err(); err != nil {
		// errorResult is authoritative. The optional errors array may be
		// empty even when a job was denied or otherwise failed.
		var result *bq.Error
		if errors.As(err, &result) && result.Reason == "quotaExceeded" {
			return FailedQuotaExceeded, err
		}
		return Failed, err
	}

	return toJobState(jobStatus.State), nil
}

// DeleteExtractJob delete a BigQuery job
// If job does not exist, it returns nil
func (e *ExtractJobHandler) DeleteExtractJob(ctx context.Context, jobID repository.ExtractJobID) error {
	ctx, span := otel.Tracer("").Start(ctx, "(*ExtractJobHandler).DeleteExtractJob")
	defer span.End()

	err := e.bq.DeleteExtractJob(ctx, jobID)
	var googleAPIErr *googleapi.Error
	if err != nil && errors.As(err, &googleAPIErr) && googleAPIErr.Code == http.StatusNotFound {
		return nil
	}

	return err
}

// DeleteTable deletes a table, e.g. a native table snapshot when its backup is removed
// If table does not exist, it returns nil
func (e *ExtractJobHandler) DeleteTable(ctx context.Context, project, dataset, table string) error {
	ctx, span := otel.Tracer("").Start(ctx, "(*ExtractJobHandler).DeleteTable")
	defer span.End()

	err := e.bq.DeleteTable(ctx, project, dataset, table)
	var googleAPIErr *googleapi.Error
	if err != nil && errors.As(err, &googleAPIErr) && googleAPIErr.Code == http.StatusNotFound {
		return nil
	}

	return err
}

func duplicateJob(err error) bool {
	var apiErr *googleapi.Error
	return errors.As(err, &apiErr) && apiErr.Code == http.StatusConflict
}
