package billing

import (
	"context"
	"fmt"
	"net/http"
	"sync"

	"github.com/ottogroup/penelope/pkg/config"
	"go.opentelemetry.io/otel"
	gcpBilling "google.golang.org/api/cloudbilling/v1"
	"google.golang.org/api/option"
)

// Use equal 30-day periods for both the rate and the forecast.
const (
	DaysPerMonth = 30
	BytesPerGiB  = 1 << 30
)

// Client represents a GCP billing catalog for one estimate.
type Client interface {
	GetServiceSkuBySKUId(ean string) (*gcpBilling.Sku, error)
	PricePerMonth(skuid string) (float64, error)
	PricePerGB(skuID string) (float64, error)
}

// defaultCloudBillingClient implements Client
type defaultCloudBillingClient struct {
	catalog func() (map[string]*gcpBilling.Sku, error)
}

// NewCloudBillingClient crete new instance of Client
func NewCloudBillingClient(ctxIn context.Context) (Client, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "NewCloudBillingClient")
	defer span.End()

	o := []option.ClientOption{option.WithScopes("https://www.googleapis.com/auth/cloud-platform")}
	if config.UseDefaultHttpClient.GetBoolOrDefault(false) {
		o = append(o, option.WithHTTPClient(http.DefaultClient))
	}
	client, err := gcpBilling.NewService(ctx, o...)
	if err != nil {
		return nil, fmt.Errorf("failed to create client: %w", err)
	}

	// One estimate can use several SKUs. Read all pages once so the rates
	// come from the same catalog and later pages are not silently omitted.
	catalog := sync.OnceValues(func() (map[string]*gcpBilling.Sku, error) {
		skus := make(map[string]*gcpBilling.Sku)
		err := client.Services.Skus.List("services/95FF-2EF5-5EA1").CurrencyCode("EUR").Pages(ctx, func(page *gcpBilling.ListSkusResponse) error {
			for _, sku := range page.Skus {
				if sku != nil {
					skus[sku.SkuId] = sku
				}
			}
			return nil
		})
		return skus, err
	})
	return &defaultCloudBillingClient{catalog: catalog}, nil
}

func (c *defaultCloudBillingClient) GetServiceSkuBySKUId(skuID string) (*gcpBilling.Sku, error) {
	skus, err := c.catalog()
	if err != nil {
		return nil, fmt.Errorf("list storage SKUs: %w", err)
	}
	sku := skus[skuID]
	if sku == nil {
		return nil, fmt.Errorf("SKU not found %s", skuID)
	}
	return sku, nil
}

// PricePerMonth returns the rate for one GiB stored for 30 days.
func (c *defaultCloudBillingClient) PricePerMonth(skuID string) (float64, error) {
	return c.price(skuID, BytesPerGiB*DaysPerMonth*24*3600)
}

// PricePerGB returns the rate for writing one GiB.
func (c *defaultCloudBillingClient) PricePerGB(skuID string) (float64, error) {
	return c.price(skuID, BytesPerGiB)
}

func (c *defaultCloudBillingClient) price(skuID string, baseUnits float64) (float64, error) {
	sku, err := c.GetServiceSkuBySKUId(skuID)
	if err != nil {
		return 0, err
	}
	if len(sku.PricingInfo) == 0 || sku.PricingInfo[0] == nil {
		return 0, fmt.Errorf("no pricing for SKU %s", skuID)
	}
	expr := sku.PricingInfo[0].PricingExpression
	if expr == nil || expr.BaseUnitConversionFactor <= 0 || len(expr.TieredRates) == 0 ||
		expr.TieredRates[0] == nil || expr.TieredRates[0].UnitPrice == nil {
		return 0, fmt.Errorf("incomplete pricing for SKU %s", skuID)
	}
	price := expr.TieredRates[0].UnitPrice
	if price.CurrencyCode != "EUR" {
		return 0, fmt.Errorf("expected EUR for SKU %s, got %q", skuID, price.CurrencyCode)
	}
	// A usage unit contains BaseUnitConversionFactor bytes or byte-seconds.
	return (float64(price.Units) + float64(price.Nanos)/1e9) * baseUnits / expr.BaseUnitConversionFactor, nil
}
