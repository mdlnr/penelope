package tasks

import (
	"context"
	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"go.opentelemetry.io/otel"
)

type oneShotBackupStatusService struct {
	backupRepository repository.BackupRepository
	jobRepository    repository.JobRepository
}

func newOneShotBackupStatusService(ctxIn context.Context, credentialsProvider secret.SecretProvider) (*oneShotBackupStatusService, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "newOneShotBackupStatusService")
	defer span.End()

	backupRepository, err := repository.NewBackupRepository(ctx, credentialsProvider)
	if err != nil {
		return nil, err
	}

	jobRepository, err := repository.NewJobRepository(ctx, credentialsProvider)
	if err != nil {
		return nil, err
	}

	return &oneShotBackupStatusService{backupRepository: backupRepository, jobRepository: jobRepository}, nil
}

func (b *oneShotBackupStatusService) Run(ctxIn context.Context) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*oneShotBackupStatusService).Run")
	defer span.End()

	backups, err := b.backupRepository.GetOneShotSnapshots(ctx, repository.Prepared)
	if err != nil {
		glog.Errorf("could not get prepared one shot snapshot backups: %s", err)
		return
	}
	for _, backup := range backups {
		jobStatistics, err := b.jobRepository.GetStatisticsForBackupID(ctx, backup.ID)
		if err != nil {
			glog.Errorf("could not get job statistics for backup %s: %s", backup.ID, err)
			continue
		}

		next := oneShotStatus(jobStatistics)
		if next == repository.Prepared {
			continue
		}
		err = b.backupRepository.UpdateBackup(ctx, repository.UpdateFields{BackupID: backup.ID, ExpectedStatus: repository.Prepared, Status: next})
		if err != nil {
			glog.Errorf("cannot set one-shot backup %s to %s: %s", backup.ID, next, err)
		}
	}
}

func oneShotStatus(jobs repository.JobStatistics) repository.BackupStatus {
	if jobs[repository.NotScheduled]+jobs[repository.Scheduled]+jobs[repository.Pending]+jobs[repository.FinishedQuotaError] > 0 {
		return repository.Prepared
	}
	if jobs[repository.FinishedOk] == 0 {
		return repository.BackupFailed
	}
	for status, count := range jobs {
		if status != repository.FinishedOk && count > 0 {
			return repository.BackupIncomplete
		}
	}
	return repository.Finished
}
