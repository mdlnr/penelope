package tasks

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"go.opentelemetry.io/otel"
)

// Bound a manual sweep to one cron interval. A crashed worker must not block
// the normal trashcan sync or destination deletion indefinitely.
const trashcanCleanupTimeout = time.Hour

func newCleanupTrashcansService(ctx context.Context, tokens impersonate.TargetPrincipalForProjectProvider, credentials secret.SecretProvider) (*cleanupTrashcansService, error) {
	backups, err := repository.NewBackupRepository(ctx, credentials)
	if err != nil {
		return nil, err
	}
	return &cleanupTrashcansService{
		backupRepository: backups,
		newClient: func(ctx context.Context, project string) (gcs.CloudStorageClient, error) {
			return gcs.NewCloudStorageClient(ctx, tokens, project)
		},
	}, nil
}

type cleanupTrashcansService struct {
	backupRepository repository.BackupRepository
	newClient        func(context.Context, string) (gcs.CloudStorageClient, error)
}

func (s *cleanupTrashcansService) Run(ctxIn context.Context) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cleanupTrashcansService).Run")
	defer span.End()

	running, err := s.backupRepository.GetBackupsByCleanupTrashcanStatus(ctx, repository.InProgressCleanupTrashcanCleanupStatus)
	if err != nil {
		glog.Errorf("list running trashcan cleanups: %s", err)
	}
	for _, b := range running {
		started := b.TrashcanCleanup.StartRunningTimestamp
		if time.Since(started) > trashcanCleanupTimeout {
			// The timestamp prevents an old scan from finishing a new claim.
			s.finish(ctx, b.ID, started, errors.New("trashcan cleanup timed out"))
		}
	}

	backups, err := s.backupRepository.GetBackupsByCleanupTrashcanStatus(ctx, repository.ScheduledTrashcanCleanupStatus)
	if err != nil {
		glog.Errorf("list scheduled trashcan cleanups: %s", err)
		return
	}
	for _, backup := range backups {
		if ctx.Err() != nil {
			return
		}
		if !backup.SupportsTrashcan() {
			continue
		}
		started := time.Now().UTC().Truncate(time.Microsecond)
		err := s.backupRepository.MarkTrashcanCleanup(ctx, backup.ID, repository.TrashcanCleanup{
			Status:                repository.InProgressCleanupTrashcanCleanupStatus,
			StartRunningTimestamp: started,
		})
		if err != nil {
			if !errors.Is(err, repository.ErrTrashcanCleanupConflict) {
				glog.Errorf("claim trashcan cleanup for %s: %s", backup.ID, err)
			}
			continue
		}
		work, cancel := context.WithDeadline(ctx, started.Add(trashcanCleanupTimeout))
		err = s.sweep(work, backup)
		cancel()
		s.finish(ctx, backup.ID, started, err)
	}
}

func (s *cleanupTrashcansService) sweep(ctx context.Context, b *repository.Backup) error {
	client, err := s.newClient(ctx, b.TargetProject)
	if err != nil {
		return fmt.Errorf("create storage client: %w", err)
	}
	defer client.Close(ctx)
	prefix := b.GetTrashcanPath() + "/"
	if err := client.DeleteObjectWithPrefix(ctx, b.Sink, prefix); err != nil {
		return fmt.Errorf("delete trashcan objects: %w", err)
	}
	if err := client.CreateObject(ctx, b.Sink, prefix+"THIS_TRASHCAN_CONTAINS_DELETED_OBJECTS_FROM_SOURCE", ""); err != nil {
		return fmt.Errorf("create trashcan marker: %w", err)
	}
	return nil
}

func (s *cleanupTrashcansService) finish(ctx context.Context, id string, started time.Time, failure error) {
	result := repository.TrashcanCleanup{Status: repository.NoopCleanupTrashcanCleanupStatus, StartRunningTimestamp: started}
	if failure != nil {
		glog.Errorf("trashcan cleanup for %s failed: %s", id, failure)
		result.Status = repository.ErrorCleanupTrashcanCleanupStatus
		result.ErrorMessage = failure.Error()
	}
	// Record a retryable failure even when the caller cancelled the sweep.
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.backupRepository.MarkTrashcanCleanup(finish, id, result); err != nil {
		glog.Errorf("finish trashcan cleanup for %s: %s", id, err)
	} else if failure == nil {
		glog.Infof("trashcan cleanup for backup completed: %s", id)
	}
}
