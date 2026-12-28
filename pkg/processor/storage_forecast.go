package processor

import (
	"fmt"
	"math"

	"github.com/ottogroup/penelope/pkg/config"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"github.com/ottogroup/penelope/pkg/service/billing"
	"github.com/ottogroup/penelope/pkg/service/gcs"
)

const (
	forecastMonths = 12
	monthHours     = 24 * billing.DaysPerMonth
	forecastHours  = forecastMonths * monthHours
	replicationSKU = "CB83-3C2D-160D"
)

// All amounts are EUR per GiB. earlyDeletion is a one-time charge for the
// unserved part of the minimum storage duration when the object expires.
type storageRates struct {
	monthly       float64
	earlyDeletion float64
}

// Minimum durations depend on storage class, independently of the region
// and the SKU. See https://cloud.google.com/storage/docs/storage-classes.
var minStorageDays = map[repository.StorageClass]int{
	"NEARLINE": 30,
	"COLDLINE": 90,
	"ARCHIVE":  365,
}

func storageSKUs(target requestobjects.TargetOptions, class string) []StorageConfiguration {
	if target.DualRegion == "" {
		return []StorageConfiguration{getStorageCost(class, target.Region, false)}
	}
	// A predefined pair is billed under a single location-specific SKU.
	if code, custom := gcs.DualRegionLocation(target.Region, target.DualRegion); !custom {
		return []StorageConfiguration{getStorageCost(class, code, false)}
	}
	return []StorageConfiguration{
		getStorageCost(class, target.Region, true),
		getStorageCost(class, target.DualRegion, true),
	}
}

func forecastStorageClass(target requestobjects.TargetOptions) string {
	if target.StorageClass == "" {
		return config.DefaultBucketStorageClass.MustGet()
	}
	return target.StorageClass
}

func (c *baseCalculator) rates(target requestobjects.TargetOptions, class string, expiryHours int) (storageRates, error) {
	var rates storageRates
	for _, sku := range storageSKUs(target, class) {
		if sku.StorageSKU == "" {
			return storageRates{}, fmt.Errorf("no storage rate for %s in the selected location", class)
		}
		price, err := c.billingClient.PricePerMonth(sku.StorageSKU)
		if err != nil {
			return storageRates{}, fmt.Errorf("storage rate: %w", err)
		}
		rates.monthly += price
		missingHours := minStorageDays[sku.StorageClass]*24 - expiryHours
		if expiryHours <= forecastHours && missingHours > 0 {
			early, err := c.billingClient.PricePerMonth(sku.EarlyDeleteSKU)
			if err != nil {
				return storageRates{}, fmt.Errorf("early deletion rate: %w", err)
			}
			rates.earlyDeletion += early * float64(missingHours) / monthHours
		}
	}
	return rates, nil
}

// Zero means the lifecycle action is disabled. Cap before multiplying so
// even the largest accepted TTL cannot wrap around into the forecast.
func lifecycleHour(days uint) int {
	if days == 0 || days > forecastMonths*billing.DaysPerMonth {
		return forecastHours + 1
	}
	return int(days) * 24
}

func (c *baseCalculator) calculateCosts(req *requestobjects.CalculateRequest, sizeBytes float64) ([]*requestobjects.Cost, error) {
	if sizeBytes < 0 || math.IsNaN(sizeBytes) || sizeBytes >= math.MaxInt64 {
		return nil, fmt.Errorf("invalid storage size %v", sizeBytes)
	}
	target := req.TargetOptions
	class := forecastStorageClass(target)
	// Start with one full copy. Only scheduled snapshots accumulate copies.
	interval, expiry := forecastHours, forecastHours+1
	if repository.Snapshot.EqualTo(req.Strategy) {
		expiry = lifecycleHour(req.SnapshotOptions.LifetimeInDays)
		if hours := req.SnapshotOptions.FrequencyInHours; hours > 0 && hours < forecastHours {
			interval = int(hours)
		}
	} else if repository.Mirror.EqualTo(req.Strategy) {
		// With a stable source, the next sync replaces an expired copy.
		expiry = lifecycleHour(req.MirrorOptions.LifetimeInDays)
		interval = expiry
	}

	move := lifecycleHour(target.ArchiveTTM)
	archive := move < expiry && !repository.StorageClass("ARCHIVE").EqualTo(class)
	// A lifecycle class change does not incur an early deletion charge.
	initialExpiry := expiry
	if archive {
		initialExpiry = forecastHours + 1
	}
	initial, err := c.rates(target, class, initialExpiry)
	if err != nil {
		return nil, err
	}
	final := initial
	if archive {
		// Minimum duration after a lifecycle transition includes the time
		// since creation, including time spent in the original class.
		final, err = c.rates(target, "ARCHIVE", expiry)
		if err != nil {
			return nil, err
		}
	}

	var replication float64
	if target.DualRegion != "" || getRegionConfiguration(target.Region).MultiRegion {
		replication, err = c.billingClient.PricePerGB(replicationSKU)
		if err != nil {
			return nil, fmt.Errorf("replication rate: %w", err)
		}
	}

	// Use half-open storage intervals [start, end). A copy written exactly
	// at a month boundary belongs to the new month.
	var monthly [forecastMonths]float64
	accrue := func(start, end int, rate float64) {
		for start < end && start < forecastHours {
			month := start / monthHours
			next := min(end, (month+1)*monthHours)
			monthly[month] += rate * float64(next-start) / monthHours
			start = next
		}
	}
	for start := 0; start < forecastHours; start += interval {
		monthly[start/monthHours] += replication
		end := start + expiry
		if archive {
			accrue(start, start+move, initial.monthly)
			accrue(start+move, end, final.monthly)
		} else {
			accrue(start, end, initial.monthly)
		}
		if end <= forecastHours {
			monthly[(end-1)/monthHours] += final.earlyDeletion
		}
	}
	costs := make([]*requestobjects.Cost, forecastMonths)
	for i, rate := range monthly {
		costs[i] = &requestobjects.Cost{Cost: rate * (sizeBytes / billing.BytesPerGiB), Currency: "EUR", Name: "Storage", Period: int64(i + 1), SizeInBytes: int64(sizeBytes)}
	}
	return costs, nil
}
