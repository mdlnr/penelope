package processor

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/ottogroup/penelope/pkg/requestobjects"
	bq "github.com/ottogroup/penelope/pkg/service/bigquery"
	"github.com/ottogroup/penelope/pkg/service/billing"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/stretchr/testify/require"
)

type unmeasuredBucket struct{ gcs.CloudStorageClient }

func (unmeasuredBucket) BucketUsageInBytes(context.Context, string, string) (float64, error) {
	return 0, gcs.ErrBucketUsageUnavailable
}

func TestMissingBucketSizeDoesNotProduceFreeEstimate(t *testing.T) {
	calculator := cloudStorageCalculator{storageClient: unmeasuredBucket{}}
	result, err := calculator.calculateCost(t.Context(), &requestobjects.CalculateRequest{})
	require.NoError(t, err)
	require.Empty(t, result.Costs)
	require.Contains(t, result.UnavailableReason, "Cloud Monitoring")
}

type fixedPrices struct {
	billing.Client
	monthly        map[string]float64
	replication    float64
	replicationErr error
}

func (p fixedPrices) PricePerMonth(sku string) (float64, error) {
	value, ok := p.monthly[sku]
	if !ok {
		return 0, fmt.Errorf("unexpected SKU %s", sku)
	}
	return value, nil
}

func (p fixedPrices) PricePerGB(sku string) (float64, error) {
	if sku != "CB83-3C2D-160D" {
		return 0, fmt.Errorf("unexpected SKU %s", sku)
	}
	return p.replication, p.replicationErr
}

func estimateInput(days, hours uint) *requestobjects.CalculateRequest {
	var req requestobjects.CalculateRequest
	req.Type = "BigQuery"
	req.Strategy = "Snapshot"
	req.TargetOptions = requestobjects.TargetOptions{Region: "europe-west1", StorageClass: "REGIONAL"}
	req.SnapshotOptions = requestobjects.SnapshotOptions{LifetimeInDays: days, FrequencyInHours: hours}
	return &req
}

func TestSnapshotForecastUsesCopyHoursAndMonthlyPeriods(t *testing.T) {
	// One GiB costs €30 per 30 days, so a GiB-day costs exactly €1.
	calc := baseCalculator{billingClient: fixedPrices{monthly: map[string]float64{"A703-5CB6-E0BF": 30}}}
	for _, tc := range []struct {
		name                   string
		ttl, frequency         uint
		first, second, twelfth float64
	}{
		{"one shot retained", 0, 0, 30, 30, 30},
		{"one shot 20 days", 20, 0, 20, 0, 0},
		{"one shot 30 days", 30, 0, 30, 0, 0},
		{"one shot 45 days", 45, 0, 30, 15, 0},
		{"one shot past forecast", 400, 0, 30, 30, 30},
		{"daily retained", 0, 24, 465, 1365, 10365},
		{"daily expiring after 2 days", 2, 24, 59, 60, 60},
		{"hourly expiring after 1 day", 1, 1, 708.5, 720, 720},
		{"every 45 days", 0, 45 * 24, 30, 45, 240},
		{"very long interval", ^uint(0), ^uint(0), 30, 30, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			costs, err := calc.calculateCosts(estimateInput(tc.ttl, tc.frequency), 1<<30)
			require.NoError(t, err)
			require.Len(t, costs, 12)
			for i, point := range costs {
				require.Equal(t, int64(i+1), point.Period)
				require.Equal(t, "EUR", point.Currency)
				require.Equal(t, int64(1<<30), point.SizeInBytes)
			}
			require.InDelta(t, tc.first, costs[0].Cost, 1e-8)
			require.InDelta(t, tc.second, costs[1].Cost, 1e-8)
			require.InDelta(t, tc.twelfth, costs[11].Cost, 1e-8)
		})
	}
}

func TestForecastChargesOnlyRemainingMinimumAtExpiry(t *testing.T) {
	calc := baseCalculator{billingClient: fixedPrices{monthly: map[string]float64{
		"D78D-ECDE-752A": 30, "64AA-A2F3-3387": 60, // Nearline
		"DB5F-944C-9031": 30, "3BDD-5E66-FF01": 30, // Coldline
		"1A2D-77C9-8F73": 15, "7603-88E7-1A6E": 30, // Archive
		"A703-5CB6-E0BF": 30,
	}}}
	for _, tc := range []struct {
		class                string
		days, move           uint
		first, second, third float64
	}{
		{"NEARLINE", 20, 0, 20 + 2*10, 0, 0},
		{"NEARLINE", 30, 0, 30, 0, 0},
		{"COLDLINE", 45, 0, 30, 15 + 45, 0},
		{"COLDLINE", 0, 0, 30, 30, 30},
		{"ARCHIVE", 30, 0, 15 + 335, 0, 0},
		{"REGIONAL", 50, 20, 20 + 5, 10 + 315, 0},
		{"REGIONAL", 20, 20, 20, 0, 0},
	} {
		req := estimateInput(tc.days, 0)
		req.TargetOptions.StorageClass = tc.class
		req.TargetOptions.ArchiveTTM = tc.move
		costs, err := calc.calculateCosts(req, 1<<30)
		require.NoError(t, err)
		require.Len(t, costs, 12)
		for i, want := range []float64{tc.first, tc.second, tc.third} {
			require.InDelta(t, want, costs[i].Cost, 1e-8, "%s TTL %d period %d", tc.class, tc.days, i+1)
		}
	}
}

func TestForecastReplicationFollowsWritesAndPropagatesFailures(t *testing.T) {
	rates := fixedPrices{monthly: map[string]float64{"EC40-8747-D6FF": 30}, replication: 2}
	calc := baseCalculator{billingClient: rates}
	req := estimateInput(1, 24)
	req.TargetOptions.Region = "EU"
	costs, err := calc.calculateCosts(req, 1<<30)
	require.NoError(t, err)
	require.Len(t, costs, 12)
	for _, cost := range costs {
		require.InDelta(t, 30+30*2, cost.Cost, 1e-8)
	}
	req.Strategy = "Mirror"
	costs, err = calc.calculateCosts(req, 1<<30)
	require.NoError(t, err)
	require.InDelta(t, 32, costs[0].Cost, 1e-8)
	require.InDelta(t, 30, costs[1].Cost, 1e-8)
	rates.replicationErr = errors.New("replication unavailable")
	calc.billingClient = rates
	_, err = calc.calculateCosts(req, 1<<30)
	require.ErrorIs(t, err, rates.replicationErr)
	req.TargetOptions.Region = "unknown"
	_, err = calc.calculateCosts(req, 1<<30)
	require.Error(t, err)
}

func TestMirrorForecastReplacesExpiredCopiesWithoutAccumulatingSnapshots(t *testing.T) {
	calc := baseCalculator{billingClient: fixedPrices{
		monthly:     map[string]float64{"4CF0-069A-15D9": 30, "7BE5-EBE7-F791": 60},
		replication: 2,
	}}
	req := estimateInput(1, 1)
	req.Strategy = "Mirror"
	req.TargetOptions = requestobjects.TargetOptions{Region: "eu", StorageClass: "NEARLINE"}
	req.MirrorOptions.LifetimeInDays = 15
	costs, err := calc.calculateCosts(req, 1<<30)
	require.NoError(t, err)
	require.Len(t, costs, 12)
	// One GiB for 30 days, two 15-day early deletions and two writes.
	for _, monthly := range costs {
		require.InDelta(t, 30+2*30+2*2, monthly.Cost, 1e-8)
	}
}

func TestEstimateUsesSelectedDatasetTablesExactlyOnce(t *testing.T) {
	tables := []*bq.Table{{Name: "orders", SizeInBytes: 1 << 30}, {Name: "excluded", SizeInBytes: 20 << 30}, {Name: "orders", SizeInBytes: 1 << 30}}
	client := &testBigQueryClient{fGetTablesInDataset: tables, fGetTable: tables[0]}
	calc := bigQueryCalculator{bigQueryClient: client, baseCalculator: baseCalculator{billingClient: fixedPrices{monthly: map[string]float64{"A703-5CB6-E0BF": 0.017618}}}}
	req := estimateInput(30, 0)
	req.BigQueryOptions.ExcludedTables = []string{"excluded"}
	for _, names := range [][]string{nil, {"orders", "orders"}} {
		req.BigQueryOptions.Table = names
		result, err := calc.calculateCost(t.Context(), req)
		require.NoError(t, err)
		require.Equal(t, int64(1<<30), result.Costs[0].SizeInBytes)
		require.InDelta(t, 0.017618, result.Costs[0].Cost, 1e-10)
	}
	req.BigQueryOptions.Table = nil
	req.BigQueryOptions.ExcludedTables = []string{"orders", "excluded"}
	result, err := calc.calculateCost(t.Context(), req)
	require.NoError(t, err)
	for _, cost := range result.Costs {
		require.Zero(t, cost.Cost)
	}
	client.fGetTablesInDataset = []*bq.Table{nil}
	_, err = calc.calculateCost(t.Context(), req)
	require.Error(t, err)
}
