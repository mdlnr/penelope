package bigquery

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	bq "cloud.google.com/go/bigquery"
	"github.com/jarcoal/httpmock"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	bqapi "google.golang.org/api/bigquery/v2"
	"google.golang.org/api/option"
)

func recordingBigQueryClient(t *testing.T, respond httpmock.Responder) *defaultBigQueryClient {
	t.Helper()
	transport := httpmock.NewMockTransport()
	transport.RegisterNoResponder(respond)
	opt := option.WithHTTPClient(&http.Client{Transport: transport})
	client, err := bq.NewClient(t.Context(), "target", opt)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	api, err := bqapi.NewService(t.Context(), opt)
	require.NoError(t, err)
	return &defaultBigQueryClient{client: client, api: api, sourceProjectID: "source", targetProjectID: "target"}
}

func TestDuplicateDispatchRecoversTheExistingBigQueryJob(t *testing.T) {
	for _, kind := range []string{"avro", "snapshot"} {
		t.Run(kind, func(t *testing.T) {
			ctx := t.Context()
			const id = "penelope_local_0"
			var submitted bqapi.Job
			var inserts, reads int
			client := recordingBigQueryClient(t, func(r *http.Request) (*http.Response, error) {
				switch {
				case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/projects/source/datasets/sales"):
					return httpmock.NewStringResponse(200, `{"datasetReference":{"datasetId":"sales","projectId":"source"},"location":"europe-west1"}`), nil
				case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/projects/target/jobs"):
					inserts++
					if err := json.NewDecoder(r.Body).Decode(&submitted); err != nil {
						return nil, err
					}
					return httpmock.NewStringResponse(409, `{"error":{"code":409,"message":"already exists","errors":[{"reason":"duplicate"}]}}`), nil
				case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/projects/target/jobs/"+id):
					reads++
					assert.Equal(t, "europe-west1", r.URL.Query().Get("location"))
					if reads == 1 {
						return httpmock.NewStringResponse(404, `{"error":{"code":404,"message":"not visible yet"}}`), nil
					}
					submitted.JobReference.Location = "europe-west1"
					submitted.Status = &bqapi.JobStatus{State: "RUNNING"}
					return httpmock.NewJsonResponse(200, &submitted)
				default:
					return nil, fmt.Errorf("unexpected request %s %s", r.Method, r.URL)
				}
			})
			handler := &ExtractJobHandler{bq: client}
			submit := func() (repository.ExtractJobID, error) {
				if kind == "snapshot" {
					return handler.CreateTableSnapshotJob(ctx, CreateTableSnapshotJobRequest{
						JobID: id, Source: SnapshotTable{Dataset: "sales", Name: "orders"},
						Target: SnapshotTable{Dataset: "bkp_sales_local", Name: "snapshot_local_orders"},
					})
				}
				return handler.CreateAvroJob(ctx, "sales", "orders", "gs://sink/orders-*.avro", id)
			}
			_, err := submit()
			require.True(t, duplicateJob(err), "lookup failures must preserve the retryable conflict: %v", err)
			got, err := submit()
			require.NoError(t, err)
			require.Equal(t, repository.ExtractJobID("europe-west1."+id), got)
			require.Equal(t, 2, inserts)
			require.GreaterOrEqual(t, reads, 2)
			require.Equal(t, id, submitted.JobReference.JobId)
		})
	}
}

func TestBigQueryTerminalErrorNeedsExplicitQuotaReason(t *testing.T) {
	for _, tc := range []struct {
		reason string
		want   ExtractJobState
		label  string
	}{{"accessDenied", Failed, "Failed"}, {"quotaExceeded", FailedQuotaExceeded, "FailedQuotaExceeded"}} {
		t.Run(tc.reason, func(t *testing.T) {
			client := recordingBigQueryClient(t, func(r *http.Request) (*http.Response, error) {
				return httpmock.NewJsonResponse(200, &bqapi.Job{
					JobReference: &bqapi.JobReference{ProjectId: "target", JobId: "job", Location: "EU"},
					Status:       &bqapi.JobStatus{State: "DONE", ErrorResult: &bqapi.ErrorProto{Reason: tc.reason, Message: "failed"}},
				})
			})
			handler := &ExtractJobHandler{bq: client}
			state, err := handler.GetStatusOfJob(t.Context(), "EU.job")
			require.Error(t, err)
			require.Equal(t, tc.want, state)
			require.Equal(t, tc.label, state.String())
		})
	}
}

func TestPartitionDiscoveryFailsIfTheTableChangedDuringInspection(t *testing.T) {
	client := recordingBigQueryClient(t, func(r *http.Request) (*http.Response, error) {
		return httpmock.NewStringResponse(200, `{"type":"TABLE","tableReference":{"projectId":"source","datasetId":"sales","tableId":"orders"}}`), nil
	})
	_, err := client.GetTablePartitions(t.Context(), "source", "sales", "orders")
	require.ErrorContains(t, err, "no longer partitioned")
}
