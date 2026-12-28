package logging

import (
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	cloudlogging "cloud.google.com/go/logging/apiv2"
	"cloud.google.com/go/logging/apiv2/loggingpb"
	"github.com/jarcoal/httpmock"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/option"
	"google.golang.org/genproto/googleapis/cloud/audit"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func loggingFixture(t *testing.T, events ...BucketObjectEvent) (*DefaultLoggingClient, *loggingpb.ListLogEntriesRequest) {
	t.Helper()
	response := &loggingpb.ListLogEntriesResponse{}
	for _, event := range events {
		method := "storage.objects.create"
		if event.Type == Delete {
			method = "storage.objects.delete"
		}
		payload, err := anypb.New(&audit.AuditLog{
			MethodName: method, ResourceName: "projects/_/buckets/source.bucket/objects/" + event.ObjectName,
		})
		require.NoError(t, err)
		response.Entries = append(response.Entries, &loggingpb.LogEntry{
			Payload: &loggingpb.LogEntry_ProtoPayload{ProtoPayload: payload}, Timestamp: timestamppb.New(event.Timestamp),
		})
	}
	return loggingResponse(t, response)
}

func loggingResponse(t *testing.T, response *loggingpb.ListLogEntriesResponse) (*DefaultLoggingClient, *loggingpb.ListLogEntriesRequest) {
	t.Helper()
	body, err := protojson.Marshal(response)
	require.NoError(t, err)
	request := &loggingpb.ListLogEntriesRequest{}
	transport := httpmock.NewMockTransport()
	transport.RegisterNoResponder(func(req *http.Request) (*http.Response, error) {
		data, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		if err := protojson.Unmarshal(data, request); err != nil {
			return nil, err
		}
		return httpmock.NewBytesResponse(http.StatusOK, body), nil
	})
	client, err := cloudlogging.NewRESTClient(t.Context(), option.WithHTTPClient(&http.Client{Transport: transport}))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	return &DefaultLoggingClient{client: client, srcProjectID: "source-project"}, request
}

func TestBucketEventsIgnoreFailedAuditOperations(t *testing.T) {
	start := time.Now().UTC().Add(-time.Hour)
	response := &loggingpb.ListLogEntriesResponse{}
	for _, method := range []string{"storage.objects.delete", "storage.objects.create"} {
		payload, err := anypb.New(&audit.AuditLog{
			MethodName:   method,
			ResourceName: "projects/_/buckets/source.bucket/objects/orders",
			Status:       status.New(codes.PermissionDenied, "denied").Proto(),
		})
		require.NoError(t, err)
		response.Entries = append(response.Entries, &loggingpb.LogEntry{
			Payload: &loggingpb.LogEntry_ProtoPayload{ProtoPayload: payload}, Timestamp: timestamppb.New(start.Add(time.Minute)),
		})
	}
	client, _ := loggingResponse(t, response)
	backup := &repository.Backup{LastScheduledTime: start.Add(2 * time.Minute)}
	last, err := client.IterateOverBucketObjectEvents(t.Context(), backup, "source.bucket", start, time.Now().Add(time.Minute),
		func([]BucketObjectEvent, ObjectEvent) error { return errors.New("failed operation reached cleanup") })
	require.NoError(t, err)
	require.Equal(t, backup.LastScheduledTime, last)
}

func TestBucketEventsRespectBatchLimit(t *testing.T) {
	start := time.Now().UTC().Add(-time.Hour)
	events := make([]BucketObjectEvent, 2001)
	for i := range events {
		events[i] = BucketObjectEvent{Type: Delete, ObjectName: "orders", Timestamp: start.Add(time.Duration(i+1) * time.Second)}
	}
	client, _ := loggingFixture(t, events...)
	backup := &repository.Backup{LastScheduledTime: start.Add(45 * time.Minute)}
	var sizes []int
	_, err := client.IterateOverBucketObjectEvents(t.Context(), backup, "source.bucket", start, time.Now().Add(time.Minute),
		func(batch []BucketObjectEvent, kind ObjectEvent) error {
			require.Equal(t, Delete, kind)
			sizes = append(sizes, len(batch))
			return nil
		})
	require.NoError(t, err)
	require.Equal(t, []int{2000, 1}, sizes)
}

func TestBucketEventsStartWithDelete(t *testing.T) {
	const view = "projects/source-project/locations/global/buckets/_Default/views/storage-writes"
	t.Setenv("PENELOPE_STORAGE_AUDIT_LOG_VIEW", view)
	start := time.Now().UTC().Add(-time.Hour)
	client, request := loggingFixture(t,
		BucketObjectEvent{Type: Delete, ObjectName: "data/a", Timestamp: start.Add(time.Minute)},
		BucketObjectEvent{Type: Delete, ObjectName: "data/b", Timestamp: start.Add(2 * time.Minute)},
		BucketObjectEvent{Type: Create, ObjectName: "data/a", Timestamp: start.Add(3 * time.Minute)},
	)
	backup := &repository.Backup{LastScheduledTime: start.Add(4 * time.Minute)}
	backup.Sink = "destination"
	backup.IncludePath = []string{"data/"}
	backup.ExcludePath = []string{"data/tmp/"}
	var types []ObjectEvent
	var paths [][]string
	last, err := client.IterateOverBucketObjectEvents(t.Context(), backup, "source.bucket", start, time.Now().Add(time.Minute),
		func(events []BucketObjectEvent, kind ObjectEvent) error {
			var names []string
			for _, event := range events {
				require.Equal(t, kind, event.Type)
				names = append(names, event.ObjectName)
			}
			types = append(types, kind)
			paths = append(paths, names)
			return nil
		})
	require.NoError(t, err)
	require.Equal(t, []ObjectEvent{Delete, Create}, types)
	require.Equal(t, [][]string{{"data/a", "data/b"}, {"data/a"}}, paths)
	require.Equal(t, start.Add(3*time.Minute), last)
	require.Equal(t, []string{view}, request.ResourceNames)
	require.Contains(t, request.Filter, "buckets/source.bucket/objects/data/")
	require.Contains(t, request.Filter, "buckets/source.bucket/objects/data/tmp/")
	require.NotContains(t, request.Filter, "destination")
}

func TestBucketEventCursorStopsAtLastSuccessfulBatch(t *testing.T) {
	start := time.Now().UTC().Add(-time.Hour)
	client, _ := loggingFixture(t,
		BucketObjectEvent{Type: Create, ObjectName: "a", Timestamp: start.Add(time.Minute)},
		BucketObjectEvent{Type: Delete, ObjectName: "b", Timestamp: start.Add(2 * time.Minute)},
	)
	backup := &repository.Backup{LastScheduledTime: start.Add(3 * time.Minute)}
	failure := errors.New("move failed")
	consume := func(_ []BucketObjectEvent, kind ObjectEvent) error {
		if kind == Delete {
			return failure
		}
		return nil
	}
	last, err := client.IterateOverBucketObjectEvents(t.Context(), backup, "source.bucket", start, time.Now().Add(time.Minute), consume)
	require.ErrorIs(t, err, failure)
	require.Equal(t, start.Add(time.Minute), last)
}

func TestBucketEventDeadlineDoesNotSkipUnreadEvents(t *testing.T) {
	start := time.Now().UTC().Add(-time.Hour)
	client, _ := loggingFixture(t)
	backup := &repository.Backup{LastScheduledTime: start.Add(time.Minute)}
	last, err := client.IterateOverBucketObjectEvents(t.Context(), backup, "source.bucket", start, time.Now().Add(-time.Minute), nil)
	require.NoError(t, err)
	require.Equal(t, start, last)
}
