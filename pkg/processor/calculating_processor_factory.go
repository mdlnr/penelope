package processor

import (
	"context"
	"fmt"

	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/provider"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"github.com/ottogroup/penelope/pkg/service/bigquery"
	"github.com/ottogroup/penelope/pkg/service/billing"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/pkg/errors"
	"go.opentelemetry.io/otel"
)

type CalculatingProcessorFactory interface {
	CreateProcessor(ctxIn context.Context) (Operation[requestobjects.CalculateRequest, requestobjects.CalculatedResponse], error)
}

// CalculatingProcessorFactory create Process for Calculating
type calculatingProcessorFactory struct {
	backupProvider      provider.SinkGCPProjectProvider
	tokenSourceProvider impersonate.TargetPrincipalForProjectProvider
}

func NewCalculatingProcessorFactory(backupProvider provider.SinkGCPProjectProvider, tokenSourceProvider impersonate.TargetPrincipalForProjectProvider) CalculatingProcessorFactory {
	return &calculatingProcessorFactory{
		backupProvider:      backupProvider,
		tokenSourceProvider: tokenSourceProvider,
	}
}

// CreateProcessor return instance of Operations for Calculating
func (c calculatingProcessorFactory) CreateProcessor(ctxIn context.Context) (Operation[requestobjects.CalculateRequest, requestobjects.CalculatedResponse], error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*CalculatingProcessorFactory).CreateProcessor")
	defer span.End()

	return &calculatingProcessor{
		backupProvider:      c.backupProvider,
		tokenSourceProvider: c.tokenSourceProvider,
	}, nil
}

type calculatingProcessor struct {
	backupProvider      provider.SinkGCPProjectProvider
	tokenSourceProvider impersonate.TargetPrincipalForProjectProvider
}

// Process request
func (c *calculatingProcessor) Process(ctxIn context.Context, args *Argument[requestobjects.CalculateRequest]) (requestobjects.CalculatedResponse, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*calculatingProcessor).Process")
	defer span.End()

	var request = &args.Request

	if !auth.CheckRequestIsAllowed(args.Principal, requestobjects.Calculating, request.Project) {
		return requestobjects.CalculatedResponse{}, fmt.Errorf("%s is not allowed for user %q on project %q", requestobjects.Calculating.String(), args.Principal.User.Email, request.Project)
	}

	if request.BigQueryOptions.UseNativeTableSnapshots {
		return requestobjects.CalculatedResponse{
			Costs:             []*requestobjects.Cost{},
			UnavailableReason: "Cost estimates are unavailable for native BigQuery snapshots.",
		}, nil
	}
	if target := request.TargetOptions; target.DualRegion != "" {
		for _, sku := range storageSKUs(target, forecastStorageClass(target)) {
			if sku.StorageSKU == "" {
				return requestobjects.CalculatedResponse{
					Costs:             []*requestobjects.Cost{},
					UnavailableReason: "Cost estimates are unavailable for this dual-region combination.",
				}, nil
			}
		}
	}
	sourceProject := request.Project
	targetProject, err := c.backupProvider.GetSinkGCPProjectID(ctx, sourceProject)
	if err != nil {
		return requestobjects.CalculatedResponse{}, err
	}

	result := requestobjects.CalculatedResponse{}
	if repository.BigQuery.EqualTo(request.Type) {
		bigQueryCalculator, err := c.newBigQueryCalculator(ctx, sourceProject, targetProject)
		if err != nil {
			return requestobjects.CalculatedResponse{}, errors.Wrap(err, "newBigQueryCalculator failed")
		}
		calculateResponse, err := bigQueryCalculator.calculateCost(ctx, request)
		if err != nil {
			return requestobjects.CalculatedResponse{}, errors.Wrap(err, "bigQueryCalculator.calculateCost failed")
		}
		result = calculateResponse
	}
	if repository.CloudStorage.EqualTo(request.Type) {
		cloudStorageCalculator, err := c.newCloudStorageCalculator(ctx, targetProject)
		if err != nil {
			return requestobjects.CalculatedResponse{}, errors.Wrap(err, "newCloudStorageCalculator failed")
		}
		defer cloudStorageCalculator.storageClient.Close(ctx)
		calculateResponse, err := cloudStorageCalculator.calculateCost(ctx, request)
		if err != nil {
			return requestobjects.CalculatedResponse{}, errors.Wrap(err, "cloudStorageCalculator.calculateCost failed")
		}
		result = calculateResponse
	}
	return result, nil
}

type baseCalculator struct {
	billingClient billing.Client
}

type cloudStorageCalculator struct {
	baseCalculator
	storageClient gcs.CloudStorageClient
}

type bigQueryCalculator struct {
	baseCalculator
	bigQueryClient bigquery.Client
}

func (c *calculatingProcessor) newCloudStorageCalculator(ctxIn context.Context, targetProjectID string) (*cloudStorageCalculator, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "newCloudStorageCalculator")
	defer span.End()

	storageClient, err := gcs.NewCloudStorageClient(ctx, c.tokenSourceProvider, targetProjectID)
	if err != nil {
		return nil, errors.Wrap(err, "NewCloudStorageClient failed")
	}
	billingClient, err := billing.NewCloudBillingClient(ctx)
	if err != nil {
		storageClient.Close(ctx)
		return nil, errors.Wrap(err, "NewCloudBillingClient failed")
	}
	CloudStorageCalculator := cloudStorageCalculator{baseCalculator: baseCalculator{billingClient: billingClient}, storageClient: storageClient}
	return &CloudStorageCalculator, nil
}

func (c *calculatingProcessor) newBigQueryCalculator(ctxIn context.Context, sourceProjectID, targetProjectID string) (*bigQueryCalculator, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "newBigQueryCalculator")
	defer span.End()

	bigQueryClient, err := bigquery.NewBigQueryClient(ctx, c.tokenSourceProvider, sourceProjectID, targetProjectID)
	if err != nil {
		return nil, errors.Wrap(err, "NewBigQueryClient failed")
	}
	billingClient, err := billing.NewCloudBillingClient(ctx)
	if err != nil {
		return nil, errors.Wrap(err, "NewCloudBillingClient failed")
	}
	BigQueryCalculator := bigQueryCalculator{baseCalculator: baseCalculator{billingClient: billingClient}, bigQueryClient: bigQueryClient}
	return &BigQueryCalculator, nil
}

func (c *cloudStorageCalculator) calculateCost(ctxIn context.Context, request *requestobjects.CalculateRequest) (requestobjects.CalculatedResponse, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cloudStorageCalculator).calculateCost")
	defer span.End()

	response := requestobjects.CalculatedResponse{}
	storageSize, err := c.storageClient.BucketUsageInBytes(ctx, request.Project, request.GCSOptions.Bucket)
	if errors.Is(err, gcs.ErrBucketUsageUnavailable) {
		return requestobjects.CalculatedResponse{
			Costs:             []*requestobjects.Cost{},
			UnavailableReason: "Cloud Monitoring has no recent size measurement for this bucket. Try again later.",
		}, nil
	}
	if err != nil {
		return requestobjects.CalculatedResponse{}, errors.Wrap(err, "getTotalStorageSize failed")
	}
	response.Costs, err = c.calculateCosts(request, storageSize)
	return response, err
}

func (c *bigQueryCalculator) calculateCost(ctxIn context.Context, request *requestobjects.CalculateRequest) (requestobjects.CalculatedResponse, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*bigQueryCalculator).calculateCost")
	defer span.End()

	response := requestobjects.CalculatedResponse{}
	storageSize, err := c.getTotalStorageSize(ctx, request)
	if err != nil {
		return requestobjects.CalculatedResponse{}, errors.Wrap(err, "getTotalStorageSize failed")
	}
	response.Costs, err = c.calculateCosts(request, storageSize)
	return response, err
}

func (c *bigQueryCalculator) getTotalStorageSize(ctxIn context.Context, request *requestobjects.CalculateRequest) (totalSize float64, err error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*bigQueryCalculator).getTotalStorageSize")
	defer span.End()

	opts := request.BigQueryOptions
	if len(opts.Table) == 0 {
		tables, err := selectedDatasetTables(ctx, c.bigQueryClient, request.Project, opts.Dataset, opts.ExcludedTables)
		if err != nil {
			return 0, err
		}
		for _, table := range tables {
			totalSize += table.SizeInBytes
		}
		return totalSize, nil
	}
	seen := make(map[string]bool)
	for _, name := range opts.Table {
		if seen[name] {
			continue
		}
		seen[name] = true
		table, err := c.bigQueryClient.GetTable(ctx, request.Project, opts.Dataset, name)
		if err != nil {
			return 0, fmt.Errorf("get table %s.%s.%s: %w", request.Project, opts.Dataset, name, err)
		}
		if table == nil {
			return 0, fmt.Errorf("no metadata for %s.%s.%s", request.Project, opts.Dataset, name)
		}
		totalSize += table.SizeInBytes
	}
	return totalSize, nil
}
