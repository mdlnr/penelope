package gcs

import (
	"encoding/json"
	"net/http"
	"testing"

	"cloud.google.com/go/storage"
	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/option"
)

func TestBucketCreationUsesActualDualRegionPlacement(t *testing.T) {
	for _, tc := range []struct {
		primary, secondary, class string
		location, wantClass       string
		custom                    bool
	}{
		{"europe-west1", "", "REGIONAL", "europe-west1", "REGIONAL", false},
		{"eu", "", "REGIONAL", "eu", "STANDARD", false},
		{"europe-west1", "europe-west4", "REGIONAL", "EU", "STANDARD", true},
		{"europe-west10", "europe-west3", "NEARLINE", "DE", "NEARLINE", true},
		{"europe-west3", "europe-west10", "REGIONAL", "DE", "STANDARD", true},
		{"europe-west8", "europe-west12", "COLDLINE", "IT", "COLDLINE", true},
		{"europe-west12", "europe-west8", "REGIONAL", "IT", "STANDARD", true},
		{"europe-west4", "europe-north1", "REGIONAL", "EUR4", "STANDARD", false},
		{"europe-north1", "europe-west4", "ARCHIVE", "EUR4", "ARCHIVE", false},
	} {
		t.Run(tc.primary+"_"+tc.secondary, func(t *testing.T) {
			transport := httpmock.NewMockTransport()
			var got struct {
				StorageClass          string
				Location              string
				CustomPlacementConfig *struct{ DataLocations []string }
			}
			transport.RegisterNoResponder(func(r *http.Request) (*http.Response, error) {
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					return nil, err
				}
				return httpmock.NewStringResponse(200, "{}"), nil
			})
			client, err := storage.NewClient(t.Context(), option.WithHTTPClient(&http.Client{Transport: transport}))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, client.Close()) })
			gcs := &defaultGcsClient{client: client}
			err = gcs.CreateBucket(t.Context(), CloudStorageBucket{Project: "target", Bucket: "sink", Location: tc.primary, DualLocation: tc.secondary, StorageClass: tc.class, Labels: NewLabels("CloudStorage", "mirror", "source")})
			require.NoError(t, err)
			require.Equal(t, tc.location, got.Location)
			require.Equal(t, tc.wantClass, got.StorageClass)
			if tc.custom {
				require.NotNil(t, got.CustomPlacementConfig)
				require.Equal(t, []string{tc.primary, tc.secondary}, got.CustomPlacementConfig.DataLocations)
			} else {
				require.Nil(t, got.CustomPlacementConfig)
			}
		})
	}
}
