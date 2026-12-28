package gcs

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jarcoal/httpmock"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/option"
	"google.golang.org/api/storagetransfer/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

func transferService(t *testing.T, respond httpmock.Responder) *storagetransfer.Service {
	t.Helper()
	transport := httpmock.NewMockTransport()
	transport.RegisterNoResponder(respond)
	svc, err := storagetransfer.NewService(t.Context(), option.WithHTTPClient(&http.Client{Transport: transport}))
	require.NoError(t, err)
	return svc
}

func TestTransferOperationStatus(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		code       int
		want       TransferJobState
	}{
		{"not visible", "{}", 404, Pending},
		{"missing transfer result", `{"name":"transferOperations/current","done":true}`, 200, Pending},
		{"different run", `{"name":"transferOperations/prior","done":true}`, 200, Pending},
		{"running", `{"name":"transferOperations/current","metadata":{"status":"IN_PROGRESS"}}`, 200, Pending},
		{"completed error", `{"name":"transferOperations/current","done":true,"error":{"code":3}}`, 200, Failed},
		{"failed metadata", `{"name":"transferOperations/current","done":true,"metadata":{"status":"FAILED"}}`, 200, Failed},
		{"aborted", `{"name":"transferOperations/current","done":true,"metadata":{"status":"ABORTED"}}`, 200, Failed},
		{"incomplete", `{"name":"transferOperations/current","done":true,"metadata":{"status":"SUCCESS","counters":{"objectsFromSourceFailed":"1"}}}`, 200, Failed},
		{"failed sink deletion", `{"name":"transferOperations/current","done":true,"metadata":{"status":"SUCCESS","counters":{"bytesFailedToDeleteFromSink":"2"}}}`, 200, Failed},
		{"object errors", `{"name":"transferOperations/current","done":true,"metadata":{"status":"SUCCESS","errorBreakdowns":[{"errorCode":"PERMISSION_DENIED","errorCount":"1"}]}}`, 200, Failed},
		{"success", `{"name":"transferOperations/current","done":true,"metadata":{"status":"SUCCESS"}}`, 200, Done},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := transferService(t, func(r *http.Request) (*http.Response, error) {
				assert.Equal(t, "/v1/transferOperations/current", r.URL.Path)
				return httpmock.NewStringResponse(tc.code, tc.body), nil
			})
			job := &repository.Job{ForeignJobID: transferIDs("transferJobs/backup", "transferOperations/current")}
			state, err := transferRunStatus(t.Context(), svc, "project", job)
			require.Equal(t, tc.want, state)
			if tc.want == Failed {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestLegacyTransferDoesNotAdoptAnEarlierSuccess(t *testing.T) {
	job := &repository.Job{ForeignJobID: transferIDs("transferJobs/backup", "")}
	job.CreatedTimestamp = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, body := range []string{`{}`, `{"operations":[]}`, `{"operations":[{"done":true,"metadata":{"startTime":"2025-12-01T00:00:00Z"}}]}`, `{"operations":[{"done":true,"metadata":{"transferJobName":"transferJobs/other","startTime":"2026-02-01T00:00:00Z"}}]}`} {
		svc := transferService(t, func(r *http.Request) (*http.Response, error) { return httpmock.NewStringResponse(200, body), nil })
		state, err := transferRunStatus(t.Context(), svc, "project", job)
		require.NoError(t, err)
		require.Equal(t, Pending, state)
	}
}

func TestTransferRetryRecoversTheRunAfterLostResponse(t *testing.T) {
	for _, reuse := range []bool{false, true} {
		name := "create"
		if reuse {
			name = "reuse"
		}
		t.Run(name, func(t *testing.T) {
			b := &repository.Backup{}
			b.TargetProject = "target"
			b.Bucket = "source"
			b.Sink = "destination"
			b.IncludePath = []string{"orders/"}
			job := &repository.Job{ID: "local"}
			remote := &storagetransfer.TransferJob{ProjectId: b.TargetProject}
			if reuse {
				job.CloudStorageID = "transferJobs/existing"
				remote.Name = job.CloudStorageID.String()
				remote.LatestOperationName = "transferOperations/previous"
			}
			runs, reads := 0, 0
			svc := transferService(t, func(r *http.Request) (*http.Response, error) {
				switch r.Method {
				case "GET":
					reads++
					if !reuse && reads == 1 {
						return httpmock.NewStringResponse(404, `{"error":{"code":404,"message":"not visible yet"}}`), nil
					}
					return httpmock.NewJsonResponse(200, remote)
				case "PATCH":
					var patch storagetransfer.UpdateTransferJobRequest
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&patch))
					var mask fieldmaskpb.FieldMask
					wire, err := json.Marshal(patch.UpdateTransferJobFieldMask)
					assert.NoError(t, err)
					assert.NoError(t, protojson.Unmarshal(wire, &mask))
					assert.ElementsMatch(t, []string{"transfer_spec", "status", "description"}, mask.Paths)
					remote.Description = patch.TransferJob.Description
					remote.TransferSpec = patch.TransferJob.TransferSpec
					return httpmock.NewJsonResponse(200, remote)
				case "POST":
					if r.URL.Path == "/v1/transferJobs" {
						assert.False(t, reuse, "must not fall back to a second job on a lost response")
						if remote.Name != "" {
							return httpmock.NewStringResponse(409, "{}"), nil
						}
						assert.NoError(t, json.NewDecoder(r.Body).Decode(remote))
						assert.Equal(t, "transferJobs/penelope-local", remote.Name)
						assert.Nil(t, remote.Schedule)
						return httpmock.NewJsonResponse(200, remote)
					}
					assert.Equal(t, "/v1/"+remote.Name+":run", r.URL.Path)
					runs++
					remote.LatestOperationName = "transferOperations/current"
					return nil, errors.New("connection lost after submission")
				}
				return nil, errors.New("unexpected request")
			})
			_, err := startTransfer(t.Context(), svc, b, job)
			require.ErrorContains(t, err, "connection lost")
			if !reuse {
				_, err = startTransfer(t.Context(), svc, b, job)
				require.True(t, hasHTTPCode(err, http.StatusConflict), "lookup failures must preserve the retryable conflict: %v", err)
			}
			result, err := startTransfer(t.Context(), svc, b, job)
			require.NoError(t, err)
			require.Equal(t, 1, runs)
			require.Equal(t, remote.Name, result.CloudStorageID.String())
			require.Equal(t, "transferOperations/current", result.CloudStorageOperationID)
			require.Equal(t, b.IncludePath, remote.TransferSpec.ObjectConditions.IncludePrefixes)
		})
	}
}
