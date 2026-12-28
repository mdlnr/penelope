package tasks

import (
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/ottogroup/penelope/pkg/http/mock"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/stretchr/testify/require"
)

func TestTwoDispatchersSubmitOneExternalJob(t *testing.T) {
	ctx := t.Context()
	httpMockHandler.Start()
	defer httpMockHandler.Stop()
	defer httpMockHandler.Register(mock.TablePartitionJobHTTPMock)
	f := newPreparationFixture(t, repository.BigQuery, repository.Snapshot)
	require.NoError(t, f.jobs.AddJob(ctx, &repository.Job{ID: "dispatch", BackupID: f.b.ID, Source: "orders", Type: f.b.Type, Status: repository.NotScheduled}))
	var calls atomic.Int32
	httpmock.RegisterResponder("POST", "=~/bigquery/v2/projects/.*/jobs", func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		var body struct{ JobReference struct{ JobID string } }
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			return nil, err
		}
		if body.JobReference.JobID != "penelope_dispatch_0" {
			return httpmock.NewStringResponse(400, `{"error":{"message":"wrong ID"}}`), nil
		}
		return httpmock.NewStringResponse(200, `{"jobReference":{"projectId":"target","jobId":"penelope_dispatch_0","location":"EU"},"status":{"state":"RUNNING"}}`), nil
	})
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 2 {
		svc, err := newJobScheduleService(ctx, &MockImpersonatedTokenConfigProvider{TargetPrincipal: "backup@example.com"}, secret.NewEnvSecretProvider())
		require.NoError(t, err)
		wg.Go(func() { <-start; svc.Run(ctx) })
	}
	close(start)
	wg.Wait()
	require.Equal(t, int32(1), calls.Load())
	job, err := f.jobs.GetJob(ctx, "dispatch")
	require.NoError(t, err)
	require.Equal(t, repository.Scheduled, job.Status)
	require.Empty(t, job.DispatchToken)
	require.Equal(t, repository.ExtractJobID("EU.penelope_dispatch_0"), job.BigQueryID)
}

func TestDispatchChecksPauseAfterClaim(t *testing.T) {
	for _, typ := range []repository.BackupType{repository.BigQuery, repository.CloudStorage} {
		t.Run(typ.String(), func(t *testing.T) {
			ctx := t.Context()
			f := newPreparationFixture(t, typ, repository.Snapshot)
			require.NoError(t, f.jobs.AddJob(ctx, &repository.Job{ID: "dispatch", BackupID: f.b.ID, Source: "orders", Type: typ, Status: repository.NotScheduled}))
			svc, err := newJobScheduleService(ctx, nil, secret.NewEnvSecretProvider())
			require.NoError(t, err)
			jobs, err := svc.scheduleProcessor.GetNextBackupJobs(ctx, typ)
			require.NoError(t, err)
			require.Len(t, jobs, 1)
			require.NoError(t, f.backups.MarkStatus(ctx, f.b.ID, repository.Paused))
			require.NoError(t, svc.scheduleJob(ctx, jobs[0]))
			job, err := f.jobs.GetJob(ctx, "dispatch")
			require.NoError(t, err)
			require.Equal(t, repository.NotScheduled, job.Status)
			require.Empty(t, job.DispatchToken)
			jobs, err = svc.scheduleProcessor.GetNextBackupJobs(ctx, typ)
			require.NoError(t, err)
			require.Empty(t, jobs)
		})
	}
}

func TestOneShotTransferTracksItsOwnOperation(t *testing.T) {
	const serviceURL = "https://storagetransfer.googleapis.com/v1/"
	const jobID = "transferJobs/penelope-tracked"
	const operationID = "transferOperations/tracked"
	for _, tc := range []struct {
		name       string
		runStatus  int
		operation  string
		wantJob    repository.JobStatus
		wantBackup repository.BackupStatus
	}{
		{"denied run", 403, "", repository.Error, repository.BackupFailed},
		{"failed operation", 200, `{"name":"transferOperations/tracked","done":true,"error":{"code":3,"message":"failed"}}`, repository.FinishedError, repository.BackupFailed},
		{"successful operation", 200, `{"name":"transferOperations/tracked","done":true,"metadata":{"status":"SUCCESS"}}`, repository.FinishedOk, repository.Finished},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			httpMockHandler.Start()
			defer httpMockHandler.Stop()
			f := newPreparationFixture(t, repository.CloudStorage, repository.Snapshot)
			require.NoError(t, f.backups.MarkStatus(ctx, f.b.ID, repository.Prepared))
			require.NoError(t, f.jobs.AddJob(ctx, &repository.Job{ID: "tracked", BackupID: f.b.ID, Source: "bucket", Type: f.b.Type, Status: repository.NotScheduled}))
			httpmock.RegisterResponder("POST", serviceURL+"transferJobs", httpmock.NewStringResponder(200, `{"name":"transferJobs/penelope-tracked"}`))
			defer httpmock.RegisterResponder("POST", serviceURL+"transferJobs", nil)
			httpmock.RegisterResponder("POST", serviceURL+jobID+":run", httpmock.NewStringResponder(tc.runStatus, `{"name":"transferOperations/tracked"}`))
			defer httpmock.RegisterResponder("POST", serviceURL+jobID+":run", nil)
			provider := &MockImpersonatedTokenConfigProvider{TargetPrincipal: "backup@example.com"}
			secrets := secret.NewEnvSecretProvider()
			dispatch, err := newJobScheduleService(ctx, provider, secrets)
			require.NoError(t, err)
			status, err := newJobStatusService(ctx, provider, secrets)
			require.NoError(t, err)
			oneShot, err := newOneShotBackupStatusService(ctx, secrets)
			require.NoError(t, err)
			assertState := func(jobState repository.JobStatus, backupState repository.BackupStatus) {
				t.Helper()
				oneShot.Run(ctx)
				j, err := f.jobs.GetJob(ctx, "tracked")
				require.NoError(t, err)
				require.Equal(t, jobState, j.Status)
				require.Equal(t, jobID, j.CloudStorageID.String(), "cleanup needs the job ID even if the run was denied")
				if tc.runStatus == 200 {
					require.Equal(t, operationID, j.CloudStorageOperationID)
				} else {
					require.Empty(t, j.CloudStorageOperationID)
				}
				b, err := f.backups.GetBackup(ctx, f.b.ID)
				require.NoError(t, err)
				require.Equal(t, backupState, b.Status)
			}
			dispatch.Run(ctx)
			if tc.runStatus == 200 {
				assertState(repository.Scheduled, repository.Prepared)
				httpmock.RegisterResponder("GET", serviceURL+operationID, httpmock.NewStringResponder(404, "{}"))
				defer httpmock.RegisterResponder("GET", serviceURL+operationID, nil)
				status.Run(ctx)
				assertState(repository.Pending, repository.Prepared)
				httpmock.RegisterResponder("GET", serviceURL+operationID, httpmock.NewStringResponder(200, tc.operation))
				status.Run(ctx)
			}
			assertState(tc.wantJob, tc.wantBackup)
		})
	}
}

func TestOneShotBigQuerySubmissionQuotaResumesWithANewAttempt(t *testing.T) {
	ctx := t.Context()
	httpMockHandler.Start()
	defer httpMockHandler.Stop()
	defer httpMockHandler.Register(mock.TablePartitionJobHTTPMock)
	f := newPreparationFixture(t, repository.BigQuery, repository.Snapshot)
	require.NoError(t, f.creator("v1").PrepareJobs(ctx, f.b))
	rows, err := f.jobs.GetJobsForBackupID(ctx, f.b.ID, repository.Page{Size: repository.AllJobs})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	id := rows[0].ID
	var submitted []string
	httpmock.RegisterResponder("POST", "=~/bigquery/v2/projects/.*/jobs", func(req *http.Request) (*http.Response, error) {
		var body struct{ JobReference struct{ JobID string } }
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			return nil, err
		}
		submitted = append(submitted, body.JobReference.JobID)
		if len(submitted) == 1 {
			return httpmock.NewStringResponse(403, `{"error":{"code":403,"message":"quota exceeded","errors":[{"reason":"quotaExceeded"}]}}`), nil
		}
		return httpmock.NewStringResponse(200, `{"jobReference":{"projectId":"target","jobId":"`+body.JobReference.JobID+`","location":"EU"},"status":{"state":"RUNNING"}}`), nil
	})
	creds := secret.NewEnvSecretProvider()
	scheduler, err := newJobScheduleService(ctx, &MockImpersonatedTokenConfigProvider{TargetPrincipal: "backup@example.com"}, creds)
	require.NoError(t, err)
	oneShot, err := newOneShotBackupStatusService(ctx, creds)
	require.NoError(t, err)
	retry, err := newRescheduleJobsWithQuotaError(ctx, creds)
	require.NoError(t, err)
	scheduler.Run(ctx)
	oneShot.Run(ctx)
	got, err := f.jobs.GetJob(ctx, id)
	require.NoError(t, err)
	require.Equal(t, repository.FinishedQuotaError, got.Status)
	b, err := f.backups.GetBackup(ctx, f.b.ID)
	require.NoError(t, err)
	require.Equal(t, repository.Prepared, b.Status)

	storage, err := service.NewStorageService(ctx, creds)
	require.NoError(t, err)
	_, err = storage.DB().Exec("UPDATE jobs SET audit_updated_timestamp=NOW()-interval '2 days' WHERE id = ?", id)
	require.NoError(t, err)
	retry.Run(ctx)
	scheduler.Run(ctx)
	require.Equal(t, []string{"penelope_" + id + "_0", "penelope_" + id + "_1"}, submitted)
	got, err = f.jobs.GetJob(ctx, id)
	require.NoError(t, err)
	require.Equal(t, repository.Scheduled, got.Status)
	require.Equal(t, 1, got.DispatchGeneration)
	require.NoError(t, f.jobs.PatchJobStatus(ctx, jobStatusPatch(got, repository.FinishedOk)))
	oneShot.Run(ctx)
	b, err = f.backups.GetBackup(ctx, f.b.ID)
	require.NoError(t, err)
	require.Equal(t, repository.Finished, b.Status)
}
