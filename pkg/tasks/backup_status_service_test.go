package tasks

import (
	"context"
	"fmt"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/repository/memory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

const testBackupID = "1234-TestBackupStatusService_Run"

func TestBackupStatusService_Run_NoJobs(t *testing.T) {
	ctx := context.Background()
	testContext := GivenABackupServiceTestContext()
	testContext.backupRepository.AddBackup(ctx, &repository.Backup{
		ID:              testBackupID,
		Status:          repository.Prepared,
		Type:            repository.BigQuery,
		SnapshotOptions: repository.SnapshotOptions{},
	})
	testContext.service.Run(ctx)
	ExpectBackupWithStatus(testContext, t, 0, repository.Finished)
}

func TestBackupStatusService_Run_JobsInProgress(t *testing.T) {
	ctx := context.Background()
	testContext := GivenABackupServiceTestContext()
	testContext.backupRepository.AddBackup(ctx, &repository.Backup{
		ID:              testBackupID,
		Status:          repository.Prepared,
		Type:            repository.BigQuery,
		Strategy:        repository.Snapshot,
		SnapshotOptions: repository.SnapshotOptions{},
	})
	testContext.jobRepository.AddJob(ctx, &repository.Job{
		BackupID: testBackupID,
		Status:   repository.Scheduled,
	})
	testContext.service.Run(ctx)
	ExpectBackupWithStatus(testContext, t, 0, repository.Finished)
}

func TestBackupStatusService_Run_IgnoreMirror(t *testing.T) {
	ctx := context.Background()
	testContext := GivenABackupServiceTestContext()
	testContext.backupRepository.AddBackup(ctx, &repository.Backup{
		ID:              testBackupID,
		Status:          repository.Prepared,
		Type:            repository.BigQuery,
		Strategy:        repository.Mirror,
		SnapshotOptions: repository.SnapshotOptions{},
	})
	testContext.jobRepository.AddJob(ctx, &repository.Job{
		BackupID: testBackupID,
		Status:   repository.FinishedOk,
	})
	testContext.service.Run(ctx)
	ExpectBackupWithStatus(testContext, t, 0, repository.Finished)
}

func TestBackupStatusService_Run_IgnoreRegularSnapshot(t *testing.T) {
	ctx := context.Background()
	testContext := GivenABackupServiceTestContext()
	testContext.backupRepository.AddBackup(ctx, &repository.Backup{
		ID:              testBackupID,
		Status:          repository.Prepared,
		Type:            repository.BigQuery,
		Strategy:        repository.Snapshot,
		SnapshotOptions: repository.SnapshotOptions{FrequencyInHours: 1},
	})
	testContext.jobRepository.AddJob(ctx, &repository.Job{
		BackupID: testBackupID,
		Status:   repository.FinishedOk,
	})
	testContext.service.Run(ctx)
	ExpectBackupWithStatus(testContext, t, 0, repository.Finished)
}

func TestBackupStatusService_Run_JobsFinished(t *testing.T) {
	ctx := context.Background()
	testContext := GivenABackupServiceTestContext()
	testContext.backupRepository.AddBackup(ctx, &repository.Backup{
		ID:              testBackupID,
		Status:          repository.Prepared,
		Type:            repository.BigQuery,
		Strategy:        repository.Snapshot,
		SnapshotOptions: repository.SnapshotOptions{},
	})
	testContext.jobRepository.AddJob(ctx, &repository.Job{
		BackupID: testBackupID,
		Status:   repository.FinishedOk,
	})
	testContext.jobRepository.AddJob(ctx, &repository.Job{
		BackupID: testBackupID,
		Status:   repository.FinishedOk,
	})
	testContext.service.Run(ctx)
	ExpectBackupWithStatus(testContext, t, 1, repository.Finished)
}

func ExpectBackupWithStatus(testContext BackupServiceTestContext, t *testing.T, expected int, status repository.BackupStatus) {
	ctx := context.Background()
	backups, err := testContext.backupRepository.GetBackups(ctx, repository.BackupFilter{})
	require.NoError(t, err)
	counted := 0
	for _, backup := range backups {
		if status == backup.Status {
			counted++
		}
	}
	assert.Equal(t, expected, counted)
}

type BackupServiceTestContext struct {
	backupRepository repository.BackupRepository
	jobRepository    repository.JobRepository
	service          oneShotBackupStatusService
	ctx              context.Context
}

func GivenABackupServiceTestContext() BackupServiceTestContext {
	backupRepository := memory.BackupRepository{}
	jobRepository := memory.JobRepository{}
	service := oneShotBackupStatusService{
		backupRepository: &backupRepository,
		jobRepository:    &jobRepository,
	}
	return BackupServiceTestContext{
		backupRepository: &backupRepository,
		jobRepository:    &jobRepository,
		service:          service,
		ctx:              context.Background(),
	}
}

func TestOneShotOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		states []repository.JobStatus
		want   repository.BackupStatus
	}{
		{"empty", nil, repository.BackupFailed},
		{"slow transfer", []repository.JobStatus{repository.Pending}, repository.Prepared},
		{"all failed", []repository.JobStatus{repository.FinishedError, repository.Error}, repository.BackupFailed},
		{"partial", []repository.JobStatus{repository.FinishedOk, repository.FinishedError}, repository.BackupIncomplete},
		{"quota", []repository.JobStatus{repository.FinishedQuotaError, repository.FinishedOk}, repository.Prepared},
		{"successful", []repository.JobStatus{repository.FinishedOk}, repository.Finished},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			f := newPreparationFixture(t, repository.CloudStorage, repository.Snapshot)
			require.NoError(t, f.backups.UpdateLastScheduledTime(ctx, f.b.ID, time.Now().Add(-4*time.Hour), repository.Prepared))
			for i, state := range tc.states {
				require.NoError(t, f.jobs.AddJob(ctx, &repository.Job{ID: fmt.Sprint(i), BackupID: f.b.ID, Source: "bucket", Status: state, Type: f.b.Type}))
			}
			service := oneShotBackupStatusService{backupRepository: f.backups, jobRepository: f.jobs}
			service.Run(ctx)
			got, err := f.backups.GetBackup(ctx, f.b.ID)
			require.NoError(t, err)
			require.Equal(t, tc.want, got.Status)
			require.False(t, isNextScheduleTimeAt(got, getCurrentTime()))
			if tc.name == "quota" {
				require.NoError(t, f.jobs.PatchJobStatus(ctx, repository.JobPatch{ID: "0", Status: repository.FinishedOk}))
				service.Run(ctx)
				got, err = f.backups.GetBackup(ctx, f.b.ID)
				require.NoError(t, err)
				require.Equal(t, repository.Finished, got.Status)
			}
		})
	}
}

func TestOneShotResumeUsesExistingWork(t *testing.T) {
	ctx := t.Context()
	f := newPreparationFixture(t, repository.BigQuery, repository.Snapshot)
	require.NoError(t, f.creator("v1").PrepareJobs(ctx, f.b))
	require.NoError(t, f.backups.UpdateBackup(ctx, repository.UpdateFields{BackupID: f.b.ID, Status: repository.Paused}))
	require.NoError(t, f.backups.UpdateBackup(ctx, repository.UpdateFields{BackupID: f.b.ID, Status: repository.NotStarted}))
	got, err := f.backups.GetBackup(ctx, f.b.ID)
	require.NoError(t, err)
	require.Equal(t, repository.Prepared, got.Status)
	require.False(t, isNextScheduleTimeAt(got, getCurrentTime()))
}
