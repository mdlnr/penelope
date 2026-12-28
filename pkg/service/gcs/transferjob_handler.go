package gcs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ottogroup/penelope/pkg/config"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/repository"
	"go.opentelemetry.io/otel"
	"google.golang.org/api/googleapi"
	gimpersonate "google.golang.org/api/impersonate"
	"google.golang.org/api/option"
	"google.golang.org/api/storagetransfer/v1"
)

// TransferJobHandler represent api to deal with transfer jobs
type TransferJobHandler struct {
	client                  CloudStorageClient
	targetPrincipalProvider impersonate.TargetPrincipalForProjectProvider
}

// NewTransferJobHandler create new TransferJobHandler
func NewTransferJobHandler(ctxIn context.Context, tokenSourceProvider impersonate.TargetPrincipalForProjectProvider, targetProjectID string) (*TransferJobHandler, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "NewTransferJobHandler")
	defer span.End()

	storageClient, err := NewCloudStorageClient(ctx, tokenSourceProvider, targetProjectID)
	if err != nil || storageClient == nil || !storageClient.IsInitialized(ctx) {
		return &TransferJobHandler{}, fmt.Errorf("can not create instance of TransferJobHandler with unititialized Client")
	}

	return &TransferJobHandler{client: storageClient, targetPrincipalProvider: tokenSourceProvider}, nil
}

// Close terminates all resources in use
func (t *TransferJobHandler) Close(ctxIn context.Context) {
	t.client.Close(ctxIn)
}

func (t *TransferJobHandler) createClient(ctxIn context.Context, targetProjectID string) (*storagetransfer.Service, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*TransferJobHandler).createClient")
	defer span.End()

	var options []option.ClientOption

	target, delegates, err := t.targetPrincipalProvider.GetTargetPrincipalForProject(ctx, targetProjectID)
	if err != nil {
		return nil, err
	}

	ts, err := gimpersonate.CredentialsTokenSource(ctx, gimpersonate.CredentialsConfig{
		TargetPrincipal: target,
		Scopes:          []string{"https://www.googleapis.com/auth/cloud-platform"},
		Delegates:       delegates,
	})
	if err != nil {
		return nil, err
	}
	options = append(options, option.WithTokenSource(ts))

	if config.UseDefaultHttpClient.GetBoolOrDefault(false) {
		options = append(options, option.WithHTTPClient(http.DefaultClient))
	}
	storageTransferService, err := storagetransfer.NewService(ctx, options...)
	if err != nil {
		return nil, fmt.Errorf("failed to create new oauth2 client: %s", err)
	}

	return storageTransferService, nil
}

// StartTransfer records the exact operation, not just the reusable job name.
func (t *TransferJobHandler) StartTransfer(ctx context.Context, b *repository.Backup, job *repository.Job) (repository.ForeignJobID, error) {
	svc, err := t.createClient(ctx, b.TargetProject)
	if err != nil {
		return repository.ForeignJobID{}, err
	}
	return startTransfer(ctx, svc, b, job)
}

func startTransfer(ctx context.Context, svc *storagetransfer.Service, b *repository.Backup, job *repository.Job) (repository.ForeignJobID, error) {
	empty := repository.ForeignJobID{}
	config := newTransferJobObject(b.Bucket, b.TargetProject, b.Sink, b.IncludePath, b.ExcludePath)
	// Run has no request ID. Store the local execution and prior operation on
	// the remote job before invoking it. After an ambiguous response a retry can
	// adopt the new operation instead of starting another transfer.
	marker := fmt.Sprintf("Penelope job %s; previous operation: ", job.ID)
	name := job.CloudStorageID.String()
	if name != "" {
		remote, err := svc.TransferJobs.Get(name, b.TargetProject).Context(ctx).Do()
		if err != nil && !hasHTTPCode(err, http.StatusNotFound) {
			return empty, fmt.Errorf("read transfer job: %w", err)
		}
		if remote == nil || remote.ProjectId != b.TargetProject || remote.Status == "DELETED" {
			name = ""
		} else if previous, ours := strings.CutPrefix(remote.Description, marker); ours {
			if remote.LatestOperationName != "" && remote.LatestOperationName != previous {
				return transferIDs(name, remote.LatestOperationName), nil
			}
		} else {
			config.Description = marker + remote.LatestOperationName
			config.ProjectId = ""
			_, err = svc.TransferJobs.Patch(name, &storagetransfer.UpdateTransferJobRequest{
				ProjectId:                  b.TargetProject,
				TransferJob:                config,
				UpdateTransferJobFieldMask: "transferSpec,status,description",
			}).Context(ctx).Do()
			if err != nil {
				return empty, fmt.Errorf("update transfer job: %w", err)
			}
		}
	}
	if name == "" {
		// Named jobs and explicit runs avoid a second automatic transfer on retry.
		config.Name = "transferJobs/penelope-" + job.ID
		config.Description = marker
		remote, err := svc.TransferJobs.Create(config).Context(ctx).Do()
		if hasHTTPCode(err, http.StatusConflict) {
			conflict := err
			remote, err = svc.TransferJobs.Get(config.Name, b.TargetProject).Context(ctx).Do()
			if err != nil {
				return empty, fmt.Errorf("%w (could not verify existing transfer job %s: %v)", conflict, config.Name, err)
			}
			if remote.Description != marker || remote.ProjectId != b.TargetProject {
				return empty, fmt.Errorf("transfer job %s belongs to a different execution", config.Name)
			}
			if remote.LatestOperationName != "" {
				return transferIDs(config.Name, remote.LatestOperationName), nil
			}
		}
		if err != nil {
			return empty, fmt.Errorf("create transfer job: %w", err)
		}
		name = remote.Name
		if name == "" {
			return empty, fmt.Errorf("transfer response has no job name")
		}
	}
	op, err := svc.TransferJobs.Run(name, &storagetransfer.RunTransferJobRequest{ProjectId: b.TargetProject}).Context(ctx).Do()
	if err != nil {
		return transferIDs(name, ""), fmt.Errorf("start transfer %s: %w", name, err)
	}
	if !strings.HasPrefix(op.Name, "transferOperations/") {
		return transferIDs(name, ""), fmt.Errorf("transfer %s returned no operation name", name)
	}
	return transferIDs(name, op.Name), nil
}

func transferIDs(name, operation string) repository.ForeignJobID {
	return repository.ForeignJobID{CloudStorageID: repository.TransferJobID(name), CloudStorageOperationID: operation}
}

func hasHTTPCode(err error, code int) bool {
	var apiErr *googleapi.Error
	return errors.As(err, &apiErr) && apiErr.Code == code
}

func newTransferJobObject(srcBucket string, targetProjectID string, targetBucket string, includePath []string, excludePath []string) *storagetransfer.TransferJob {
	rb := &storagetransfer.TransferJob{
		ProjectId: targetProjectID,
		Status:    "ENABLED",
		TransferSpec: &storagetransfer.TransferSpec{
			GcsDataSink: &storagetransfer.GcsData{
				BucketName: targetBucket,
			},
			GcsDataSource: &storagetransfer.GcsData{
				BucketName: srcBucket,
			},
		},
	}

	objectConditions := &storagetransfer.ObjectConditions{}
	if len(includePath) > 0 {
		objectConditions.IncludePrefixes = includePath
	}
	if len(excludePath) > 0 {
		objectConditions.ExcludePrefixes = excludePath
	}
	rb.TransferSpec.ObjectConditions = objectConditions
	return rb
}

// GetStatusOfJob returns the latest operation for callers without a persisted run.
func (t *TransferJobHandler) GetStatusOfJob(ctx context.Context, project, name string) (TransferJobState, error) {
	return t.GetRunStatus(ctx, project, &repository.Job{ForeignJobID: transferIDs(name, "")})
}

func (t *TransferJobHandler) GetRunStatus(ctx context.Context, project string, job *repository.Job) (TransferJobState, error) {
	svc, err := t.createClient(ctx, project)
	if err != nil {
		return StateUnspecified, err
	}
	return transferRunStatus(ctx, svc, project, job)
}

func transferRunStatus(ctx context.Context, svc *storagetransfer.Service, project string, job *repository.Job) (TransferJobState, error) {
	name := job.CloudStorageID.String()
	if id := job.CloudStorageOperationID; id != "" {
		op, err := svc.TransferOperations.Get(id).Context(ctx).Do()
		if hasHTTPCode(err, http.StatusNotFound) {
			return Pending, nil
		}
		if err != nil {
			return StateUnspecified, fmt.Errorf("read transfer operation %s: %w", id, err)
		}
		if op.Name != id {
			return Pending, nil
		}
		return operationStatus(op, name)
	}
	// Pre-migration transfers only have a job name. Never use an operation
	// older than the local job, or infer success from an empty page.
	filter, err := json.Marshal(map[string]any{"project_id": project, "job_names": []string{name}})
	if err != nil {
		return StateUnspecified, err
	}
	var selected *storagetransfer.Operation
	var selectedTime time.Time
	err = svc.TransferOperations.List("transferOperations", string(filter)).Pages(ctx, func(page *storagetransfer.ListOperationsResponse) error {
		for _, op := range page.Operations {
			if op == nil {
				continue
			}
			meta, err := operationMetadata(op)
			if err != nil {
				return err
			}
			if meta.TransferJobName != "" && meta.TransferJobName != name {
				continue
			}
			started, err := time.Parse(time.RFC3339Nano, meta.StartTime)
			if !job.CreatedTimestamp.IsZero() && (err != nil || started.Before(job.CreatedTimestamp)) {
				continue
			}
			if selected == nil || (!job.CreatedTimestamp.IsZero() && started.Before(selectedTime)) || (job.CreatedTimestamp.IsZero() && started.After(selectedTime)) {
				selected, selectedTime = op, started
			}
		}
		return nil
	})
	if err != nil {
		return StateUnspecified, fmt.Errorf("list transfer operations: %w", err)
	}
	if selected == nil {
		return Pending, nil
	}
	return operationStatus(selected, name)
}

func operationMetadata(op *storagetransfer.Operation) (storagetransfer.TransferOperation, error) {
	var meta storagetransfer.TransferOperation
	if len(op.Metadata) > 0 {
		if err := json.Unmarshal(op.Metadata, &meta); err != nil {
			return meta, fmt.Errorf("decode transfer metadata: %w", err)
		}
	}
	return meta, nil
}

func operationStatus(op *storagetransfer.Operation, jobName string) (TransferJobState, error) {
	if op.Error != nil {
		return Failed, fmt.Errorf("transfer %s failed (%d): %s", op.Name, op.Error.Code, op.Error.Message)
	}
	meta, err := operationMetadata(op)
	if err != nil {
		return StateUnspecified, err
	}
	if meta.TransferJobName != "" && meta.TransferJobName != jobName {
		return StateUnspecified, fmt.Errorf("operation %s belongs to another transfer", op.Name)
	}
	switch meta.Status {
	case "FAILED", "ABORTED":
		return Failed, fmt.Errorf("transfer %s ended with %s", op.Name, meta.Status)
	case "SUCCESS":
	default:
		return Pending, nil
	}
	if !op.Done {
		return Pending, nil
	}
	for _, failure := range meta.ErrorBreakdowns {
		if failure != nil && failure.ErrorCount > 0 && failure.ErrorCode != "OK" {
			return Failed, fmt.Errorf("transfer %s completed with %d errors (%s)", op.Name, failure.ErrorCount, failure.ErrorCode)
		}
	}
	if c := meta.Counters; c != nil && (c.ObjectsFromSourceFailed > 0 || c.BytesFromSourceFailed > 0 ||
		c.ObjectsFailedToDeleteFromSink > 0 || c.BytesFailedToDeleteFromSink > 0) {
		return Failed, fmt.Errorf("transfer %s completed with failed objects", op.Name)
	}
	return Done, nil
}

// DeleteTransferJob delete transfer job
// If job does not exist, it returns nil
func (t *TransferJobHandler) DeleteTransferJob(ctxIn context.Context, targetProjectID, transferJobID string) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*TransferJobHandler).DeleteTransferJob")
	defer span.End()

	storageTransferService, err := t.createClient(ctx, targetProjectID)
	if err != nil {
		return fmt.Errorf("failed to create new oauth2 client: %s", err)
	}

	_, err = storageTransferService.TransferJobs.Delete(transferJobID, targetProjectID).Context(ctx).Do()
	var googleAPIErr *googleapi.Error
	if errors.As(err, &googleAPIErr) && googleAPIErr.Code == http.StatusNotFound {
		return nil
	}

	return err
}
