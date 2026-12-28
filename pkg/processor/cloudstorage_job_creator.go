package processor

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"go.opentelemetry.io/otel"
)

// CloudStorageJobCreator will create Transfer Jobs in GCP to backup GCS
type CloudStorageJobCreator struct {
	backupRepository repository.BackupRepository
	jobRepository    repository.JobRepository
	gcsClient        gcs.CloudStorageClient
}

var BucketNotFound = errors.New("error: bucket not found")

// NewCloudStorageJobCreator return instance of CloudStorageJobCreator
func NewCloudStorageJobCreator(ctxIn context.Context, backupRepository repository.BackupRepository, jobRepository repository.JobRepository, gcsClient gcs.CloudStorageClient) *CloudStorageJobCreator {
	_, span := otel.Tracer("").Start(ctxIn, "NewCloudStorageJobCreator")
	defer span.End()

	return &CloudStorageJobCreator{
		backupRepository: backupRepository,
		jobRepository:    jobRepository,
		gcsClient:        gcsClient,
	}
}

// PrepareJobs for GCS backup
func (b *CloudStorageJobCreator) PrepareJobs(ctxIn context.Context, backup *repository.Backup) error {
	return b.PrepareJobsAt(ctxIn, backup, time.Now().UTC().Truncate(time.Hour))
}

// PrepareJobsAt records the cron slot that triggered this inventory.
func (b *CloudStorageJobCreator) PrepareJobsAt(ctxIn context.Context, backup *repository.Backup, slot time.Time) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*CloudStorageJobCreator).PrepareJobs")
	defer span.End()

	bucketExists, err := b.gcsClient.DoesBucketExist(ctx, backup.SourceProject, backup.Bucket)
	if err != nil {
		return fmt.Errorf("check bucket %s: %w", backup.Bucket, err)
	}
	if !bucketExists {
		return BucketNotFound
	}

	if repository.Mirror == backup.Strategy || repository.Snapshot == backup.Strategy {
		return b.backupRepository.PrepareJobs(ctx, backup, slot, func(ctx context.Context) error { return b.prepareSnapshotJobs(ctx, backup) })
	}
	return fmt.Errorf("unsupported strategy %s", backup.Strategy)
}

func (b *CloudStorageJobCreator) prepareSnapshotJobs(ctxIn context.Context, backup *repository.Backup) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*CloudStorageJobCreator).prepareSnapshotJobs")
	defer span.End()

	// In a CloudStorageTransferJob Snapshot case defensively try to re-use an old Job.
	fjId := repository.ForeignJobID{}
	if backup.Strategy == repository.Snapshot {
		reusableJob, err := b.jobRepository.GetMostRecentJobForBackupID(ctx, backup.ID, repository.FinishedOk, repository.FinishedError)
		if err != nil {
			return fmt.Errorf("look up reusable transfer: %w", err)
		}
		if reusableJob != nil {
			fjId.CloudStorageID = reusableJob.CloudStorageID
		}
	}

	job := &repository.Job{
		ID:           generateNewID(),
		BackupID:     backup.ID,
		Status:       repository.NotScheduled,
		Source:       backup.CloudStorageOptions.Bucket,
		Type:         repository.CloudStorage,
		ForeignJobID: fjId,
	}

	return b.jobRepository.AddJob(ctx, job)
}
