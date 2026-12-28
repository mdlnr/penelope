package provider

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ottogroup/penelope/pkg/config"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"go.opentelemetry.io/otel"
	"go.yaml.in/yaml/v4"
)

type AvailabilityClass string

const (
	A0Invalid    AvailabilityClass = ""
	A1Irrelevant AvailabilityClass = "A1"
	A2Aimed      AvailabilityClass = "A2"
	A3Guaranteed AvailabilityClass = "A3"
	A4Resilient  AvailabilityClass = "A4"
)

func (AvailabilityClass) ValidValues() []AvailabilityClass {
	return []AvailabilityClass{A1Irrelevant, A2Aimed, A3Guaranteed, A4Resilient}
}

type SourceGCPProject struct {
	AvailabilityClass AvailabilityClass `json:"availability_class"`
	DataOwner         string            `json:"data_owner"`
}

type SourceGCPProjectProvider interface {
	GetSourceGCPProject(ctxIn context.Context, gcpProjectID string) (SourceGCPProject, error)
}

type defaultSourceGCPProjectProvider struct {
	mu              sync.Mutex
	bucket, object  string
	client          gcs.CloudStorageClient
	lastFetch       time.Time
	refreshDuration time.Duration
	cache           []gcpSourceProject
}

type gcpSourceProject struct {
	Project           string            `yaml:"project"`
	AvailabilityClass AvailabilityClass `yaml:"availability_class"`
	DataOwner         string            `yaml:"data_owner"`
}

func (d *defaultSourceGCPProjectProvider) GetSourceGCPProject(ctxIn context.Context, gcpProjectID string) (SourceGCPProject, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "GetSourceGCPProject")
	defer span.End()

	// Serialize refreshes, including a simultaneous first lookup. Publish a
	// completely decoded slice and its timestamp together, never a partial file.
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.lastFetch.IsZero() || time.Since(d.lastFetch) >= d.refreshDuration {

		object, err := readProviderFile(ctx, d.client, d.bucket, d.object)
		if err != nil {
			return SourceGCPProject{}, err
		}

		var fresh []gcpSourceProject
		if err = yaml.Unmarshal(object, &fresh); err != nil {
			return SourceGCPProject{}, fmt.Errorf("parse source projects: %w", err)
		}
		d.cache = fresh
		d.lastFetch = time.Now()
	}

	for _, entry := range d.cache {
		if entry.Project == gcpProjectID {
			return SourceGCPProject{
				AvailabilityClass: entry.AvailabilityClass,
				DataOwner:         entry.DataOwner,
			}, nil
		}
	}

	return SourceGCPProject{}, fmt.Errorf("could not find GCP source project for %s in backupProjectsPath %s", gcpProjectID, d.object)
}

func NewDefaultSourceGCPBackupProvider(ctxIn context.Context, gcsClient gcs.CloudStorageClient) (SourceGCPProjectProvider, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "NewDefaultSourceGCPBackupProvider")
	defer span.End()

	if gcsClient == nil || !gcsClient.IsInitialized(ctx) {
		return nil, fmt.Errorf("source project provider needs an initialized storage client")
	}
	bucket := config.DefaultProviderBucketEnv.GetOrDefault("")
	object := config.DefaultProviderGCPSourceProjectPathEnv.GetOrDefault("")
	if strings.TrimSpace(bucket) == "" || strings.TrimSpace(object) == "" {
		return nil, fmt.Errorf("%s and %s are required", config.DefaultProviderBucketEnv, config.DefaultProviderGCPSourceProjectPathEnv)
	}
	ttl, err := defaultProviderCacheTTL()
	if err != nil {
		return nil, err
	}
	return &defaultSourceGCPProjectProvider{client: gcsClient, bucket: bucket, object: object, refreshDuration: ttl}, nil
}
