package tasks

import (
	"context"
	"fmt"

	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/secret"
	"go.opentelemetry.io/otel"
)

const (
	// RunNewJobs is handled by task that start prepared jobs
	RunNewJobs = "run_new_jobs"
	// CheckJobsStatus is handled by task that update scheduled jobs status
	CheckJobsStatus = "check_jobs_status"
	// CheckOneShotBackupsStatus is handled by task that update jobs status for one shot backups
	CheckOneShotBackupsStatus = "check_backups_status"
	// CleanupExpiredSinks is handled by task that cleanup deleted backups or older files
	CleanupExpiredSinks = "cleanup_expired_sinks"
	// RescheduleJobsWithQuotaError is handled by task that start a new jobs that were interrupted due to quota exhaustion
	RescheduleJobsWithQuotaError = "reschedule_jobs_with_quota_error"
	// PrepareBackupJobs is handled by task that prepares new Jobs for scheduling
	PrepareBackupJobs = "prepare_backup_jobs"
	// CheckJobsStuck is handled by task that prepares check Jobs that are running to long
	CheckJobsStuck = "check_jobs_stuck"
	// CheckSinkProjectCompliance is handled by task that checks if backups are still immutable
	CheckSinkProjectCompliance = "check_sink_project_compliance"
	// CleanupTrashcans is handled by task that cleans up trashcan
	CleanupTrashcans = "cleanup_trashcans"
	// Reconcile is handled by task that make user that backup settings are in sync
	Reconcile = "reconcile"
	// RetryProvisioning repairs only pending destinations after initial setup.
	RetryProvisioning = "retry_provisioning"
	// Maintenance is handling ad-hoc tasks
	Maintenance = "maintenance"
)

// TaskRunner runs tasks
type TaskRunner interface {
	Run(context.Context)
}

// RunTask triggers specified task
func RunTask(task string, tokenSourceProvider impersonate.TargetPrincipalForProjectProvider, credentialsProvider secret.SecretProvider) {
	if err := RunTaskContext(context.Background(), task, tokenSourceProvider, credentialsProvider); err != nil {
		glog.Errorf("running %s: %v", task, err)
	}
}

// RunTaskContext waits for the task to finish. Individual backup failures are
// recorded by the task, while setup and worker errors go back to the caller.
func RunTaskContext(parent context.Context, task string, tokenSourceProvider impersonate.TargetPrincipalForProjectProvider, credentialsProvider secret.SecretProvider) error {
	ctx, span := otel.Tracer("").Start(parent, fmt.Sprintf("RunTask/%s", task))
	defer span.End()
	if err := ctx.Err(); err != nil {
		return err
	}
	glog.Infof("Running task for action %s", task)

	var runner TaskRunner
	var err error
	switch task {
	case RunNewJobs:
		runner, err = newJobScheduleService(ctx, tokenSourceProvider, credentialsProvider)
	case CheckJobsStatus:
		runner, err = newJobStatusService(ctx, tokenSourceProvider, credentialsProvider)
	case CheckOneShotBackupsStatus:
		runner, err = newOneShotBackupStatusService(ctx, credentialsProvider)
	case CleanupExpiredSinks:
		runner, err = newCleanupExpiredSinkService(ctx, tokenSourceProvider, credentialsProvider)
	case PrepareBackupJobs:
		runner, err = newPrepareBackupJobsService(ctx, tokenSourceProvider, credentialsProvider)
	case CheckJobsStuck:
		runner, err = newJobsStuckService(ctx, credentialsProvider)
	case RescheduleJobsWithQuotaError:
		runner, err = newRescheduleJobsWithQuotaError(ctx, credentialsProvider)
	case CleanupTrashcans:
		runner, err = newCleanupTrashcansService(ctx, tokenSourceProvider, credentialsProvider)
	case Reconcile, RetryProvisioning:
		reconciler, initErr := newReconcileService(ctx, tokenSourceProvider, credentialsProvider)
		if initErr != nil {
			return initErr
		}
		reconciler.pendingOnly = task == RetryProvisioning
		runner = reconciler
	case Maintenance:
		worker, err := newMaintenanceService(ctx, tokenSourceProvider, credentialsProvider)
		if err != nil {
			return err
		}
		return worker.Run(ctx)
	default:
		return fmt.Errorf("unknown task %q", task)
	}
	if err != nil {
		return fmt.Errorf("initialize %s: %w", task, err)
	}
	runner.Run(ctx)
	return ctx.Err()
}
