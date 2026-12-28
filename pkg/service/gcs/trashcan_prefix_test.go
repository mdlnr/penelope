package gcs

import (
	"net/http"
	"testing"

	"cloud.google.com/go/storage"
	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/option"
)

func TestManualCleanupOnlyDeletesListedTrashcanGeneration(t *testing.T) {
	for _, tc := range []struct {
		name, generation string
		deleteStatus     int
	}{
		{".trashcan_a/orders", "11", 204},
		{".trashcan_a/replaced", "12", 412},
		{".trashcan_ab/different", "13", 0},
		{".trashcan_a/unspecified", "0", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := httpmock.NewMockTransport()
			calls := 0
			transport.RegisterNoResponder(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodGet {
					assert.Equal(t, ".trashcan_a/", r.URL.Query().Get("prefix"))
					return httpmock.NewJsonResponse(200, map[string]any{"items": []any{map[string]string{"name": tc.name, "generation": tc.generation}}})
				}
				calls++
				assert.Equal(t, "DELETE", r.Method)
				assert.Equal(t, tc.generation, r.URL.Query().Get("ifGenerationMatch"))
				return httpmock.NewStringResponse(max(tc.deleteStatus, 204), "{}"), nil
			})
			client, err := storage.NewClient(t.Context(), option.WithHTTPClient(&http.Client{Transport: transport}))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, client.Close()) })
			gcs := &defaultGcsClient{client: client}
			require.Error(t, gcs.DeleteObjectWithPrefix(t.Context(), "sink", ""))
			err = gcs.DeleteObjectWithPrefix(t.Context(), "sink", ".trashcan_a/")
			if tc.deleteStatus == 204 {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
			require.Equal(t, tc.deleteStatus != 0, calls == 1)
		})
	}
}
