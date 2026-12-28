package gcs

import (
	"encoding/json"
	"net/http"
	"testing"

	"cloud.google.com/go/monitoring/apiv3/v2/monitoringpb"
	"cloud.google.com/go/storage"
	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
	"google.golang.org/genproto/googleapis/api/metric"
)

func TestBucketUsageDistinguishesZeroFromMissingMeasurements(t *testing.T) {
	read := func(series ...*monitoringpb.TimeSeries) (float64, error) {
		return bucketUsage(func() (*monitoringpb.TimeSeries, error) {
			if len(series) == 0 {
				return nil, iterator.Done
			}
			first := series[0]
			series = series[1:]
			return first, nil
		})
	}
	sample := func(class string, size float64) *monitoringpb.TimeSeries {
		return &monitoringpb.TimeSeries{
			Metric: &metric.Metric{Labels: map[string]string{"storage_class": class}},
			Points: []*monitoringpb.Point{{Value: &monitoringpb.TypedValue{
				Value: &monitoringpb.TypedValue_DoubleValue{DoubleValue: size},
			}}},
		}
	}
	_, err := read()
	require.ErrorIs(t, err, ErrBucketUsageUnavailable)
	zero, err := read(sample("STANDARD", 0))
	require.NoError(t, err)
	require.Zero(t, zero)
	size, err := read(sample("STANDARD", 54), sample("NEARLINE", 76))
	require.NoError(t, err)
	require.Equal(t, float64(130), size)
}

func TestMoveObjectRetryAfterTrashcanWriteFailure(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNotFound, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			transport := httpmock.NewMockTransport()
			var requests []string
			transport.RegisterNoResponder(func(req *http.Request) (*http.Response, error) {
				requests = append(requests, req.Method+" "+req.URL.Path)
				if req.URL.Path == "/storage/v1/b/sink/o/orders" || req.Method == http.MethodPost {
					return httpmock.NewStringResponse(http.StatusNotFound, "{}"), nil
				}
				return httpmock.NewStringResponse(status, "{}"), nil
			})
			client, err := storage.NewClient(t.Context(), option.WithHTTPClient(&http.Client{Transport: transport}))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, client.Close()) })
			gcs := &defaultGcsClient{client: client}
			err = gcs.MoveObject(t.Context(), "sink", "orders", ".trashcan_A/orders")
			switch status {
			case http.StatusOK:
				require.NoError(t, err)
			case http.StatusNotFound:
				require.ErrorIs(t, err, storage.ErrObjectNotExist)
			default:
				require.Error(t, err)
				require.NotErrorIs(t, err, storage.ErrObjectNotExist)
			}
			require.Len(t, requests, 2)
			require.Contains(t, requests[1], "GET /storage/v1/b/sink/o/.trashcan_A/orders")
		})
	}
}

func TestTrashcanMoveOnlyRemovesTheGenerationItCopied(t *testing.T) {
	for _, status := range []int{http.StatusNoContent, http.StatusNotFound, http.StatusPreconditionFailed, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			transport := httpmock.NewMockTransport()
			var methods []string
			transport.RegisterNoResponder(func(r *http.Request) (*http.Response, error) {
				methods = append(methods, r.Method)
				switch r.Method {
				case http.MethodGet:
					assert.Equal(t, "/storage/v1/b/sink/o/orders", r.URL.Path)
					return httpmock.NewStringResponse(200, `{"generation":"11"}`), nil
				case http.MethodPost:
					assert.Equal(t, "11", r.URL.Query().Get("ifSourceGenerationMatch"))
					return httpmock.NewStringResponse(200, `{"done":true,"resource":{"generation":"12","name":".trashcan_A/orders"}}`), nil
				default:
					assert.Equal(t, http.MethodDelete, r.Method)
					assert.Equal(t, "/storage/v1/b/sink/o/orders", r.URL.Path)
					assert.Equal(t, "11", r.URL.Query().Get("ifGenerationMatch"))
					return httpmock.NewStringResponse(status, "{}"), nil
				}
			})
			client, err := storage.NewClient(t.Context(), option.WithHTTPClient(&http.Client{Transport: transport}))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, client.Close()) })
			gcs := &defaultGcsClient{client: client}
			err = gcs.MoveObject(t.Context(), "sink", "orders", ".trashcan_A/orders")
			if status == http.StatusForbidden {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, []string{"GET", "POST", "DELETE"}, methods)
		})
	}
}

func TestMatchLabels(t *testing.T) {
	want := map[string]string{
		"env":   "prod",
		"owner": "team-a",
	}
	have := map[string]string{
		"env":   "prod",
		"owner": "team-a",
	}
	assert.True(t, hasLabels(want, have))
	have["owner"] = "team-b"
	assert.False(t, hasLabels(want, have))
}

func TestBucketReconciliationPreservesOtherLabelsAndUsesMetageneration(t *testing.T) {
	labels := NewLabels("big_query", "local", "source")
	current := labels.Labels()
	current["cost-center"] = "analytics"
	delete(current, providerLabel)
	transport := httpmock.NewMockTransport()
	var writes int
	transport.RegisterNoResponder(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodGet {
			return httpmock.NewJsonResponse(200, map[string]any{"labels": current, "metageneration": "42"})
		}
		assert.Equal(t, http.MethodPatch, req.Method)
		writes++
		var patch struct{ Labels map[string]any }
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&patch))
		assert.NotContains(t, patch.Labels, "cost-center")
		assert.Equal(t, "penelope", patch.Labels["provider"])
		assert.Equal(t, "42", req.URL.Query().Get("ifMetagenerationMatch"))
		current[providerLabel] = "penelope"
		return httpmock.NewStringResponse(200, "{}"), nil
	})
	client, err := storage.NewClient(t.Context(), option.WithHTTPClient(&http.Client{Transport: transport}))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	c := &defaultGcsClient{client: client}
	require.NoError(t, c.UpdateBucket(t.Context(), "sink", 0, 0, labels))
	require.NoError(t, c.UpdateBucket(t.Context(), "sink", 0, 0, labels))
	current[idLabel] = "another-backup"
	require.ErrorContains(t, c.UpdateBucket(t.Context(), "sink", 0, 0, labels), "another backup")
	require.Equal(t, 1, writes)
}
