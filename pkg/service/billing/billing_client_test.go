package billing

import (
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/require"
)

func TestBillingNormalizesPagedEURPrices(t *testing.T) {
	t.Setenv("PENELOPE_USE_DEFAULT_HTTP_CLIENT", "true")
	httpmock.Activate()
	defer httpmock.DeactivateAndReset()
	var pages atomic.Int32
	sku := func(id string, factor float64, currency string) map[string]any {
		return map[string]any{"skuId": id, "pricingInfo": []any{map[string]any{
			"pricingExpression": map[string]any{
				"baseUnitConversionFactor": factor,
				"tieredRates":              []any{map[string]any{"unitPrice": map[string]any{"currencyCode": currency, "units": "1", "nanos": 250000000}}},
			},
		}}}
	}
	httpmock.RegisterResponder("GET", "=~/v1/services/95FF-2EF5-5EA1/skus", func(r *http.Request) (*http.Response, error) {
		pages.Add(1)
		require.Equal(t, "EUR", r.URL.Query().Get("currencyCode"))
		switch r.URL.Query().Get("pageToken") {
		case "":
			return httpmock.NewJsonResponse(200, map[string]any{"skus": []any{sku("storage", float64(1<<30)*24*3600, "EUR")}, "nextPageToken": "rest"})
		case "rest":
			return httpmock.NewJsonResponse(200, map[string]any{"skus": []any{sku("write", 2<<30, "EUR"), sku("invalid", 0, "EUR"), sku("usd", 1<<30, "USD"), map[string]string{"skuId": "missing"}}})
		}
		return httpmock.NewStringResponse(400, "bad token"), nil
	})
	client, err := NewCloudBillingClient(t.Context())
	require.NoError(t, err)
	storage, err := client.PricePerMonth("storage")
	require.NoError(t, err)
	require.InDelta(t, 1.25*30, storage, 1e-10)
	write, err := client.PricePerGB("write")
	require.NoError(t, err)
	require.InDelta(t, 1.25/2, write, 1e-10)
	for _, id := range []string{"unknown", "invalid", "usd", "missing"} {
		_, err = client.PricePerMonth(id)
		require.Error(t, err, id)
	}
	require.Equal(t, int32(2), pages.Load())
}
