package gcs

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"cloud.google.com/go/iam"
	"cloud.google.com/go/iam/apiv1/iampb"
	resourcemanager "cloud.google.com/go/resourcemanager/apiv3"
	"cloud.google.com/go/resourcemanager/apiv3/resourcemanagerpb"

	monitoring "cloud.google.com/go/monitoring/apiv3/v2"
	"cloud.google.com/go/monitoring/apiv3/v2/monitoringpb"
	"cloud.google.com/go/storage"
	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/config"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/pkg/errors"
	"go.opentelemetry.io/otel"
	gimpersonate "google.golang.org/api/impersonate"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	providerLabel      = "provider"
	purposeLabel       = "purpose"
	typeLabel          = "type"
	idLabel            = "backup-id"
	projectSourceLabel = "backup-source-project"
)

type LabelsProvider interface {
	Labels() map[string]string
}

type labels struct {
	backupType          string
	backupID            string
	backupSourceProject string
}

func (l labels) Labels() map[string]string {
	return map[string]string{
		providerLabel:      "penelope",
		purposeLabel:       "backup",
		typeLabel:          l.backupType,
		idLabel:            l.backupID,
		projectSourceLabel: l.backupSourceProject,
	}
}

func NewLabels(backupType string, id string, project string) LabelsProvider {
	return labels{backupType: backupType, backupID: id, backupSourceProject: project}
}

type CloudStorageBucket struct {
	Project, Bucket, Location, DualLocation, StorageClass string
	LifetimeInDays, ArchiveTTM                            uint
	Labels                                                LabelsProvider
}

// CloudStorageClient define operations with the GCS
type CloudStorageClient interface {
	IsInitialized(ctxIn context.Context) bool
	DoesBucketExist(ctxIn context.Context, project string, bucket string) (bool, error)
	BucketUsageInBytes(ctxIn context.Context, project string, bucket string) (float64, error)
	CreateBucket(ctxIn context.Context, bucket CloudStorageBucket) error
	GetProject(ctxIn context.Context, projectID string) (*resourcemanagerpb.Project, error)
	EnsureBucketIAMPolicy(ctxIn context.Context, bucket string, policy *iam.Policy) error
	CreateObject(ctxIn context.Context, bucketName, objectName, content string) error
	DeleteBucket(ctxIn context.Context, bucket string) error
	DeleteObject(ctxIn context.Context, bucketName string, objectName string) error
	DeleteObjectsWithObjectMatch(ctxIn context.Context, bucketName string, prefix string, objectPattern *regexp.Regexp) (deleted int, err error)
	MoveObject(ctxIn context.Context, bucketName, oldObjectName, newObjectName string) error
	ReadObject(ctxIn context.Context, bucketName, objectName string) ([]byte, error)
	GetBuckets(ctxIn context.Context, project string) ([]string, error)
	Close(ctxIn context.Context)
	UpdateBucket(ctxIn context.Context, bucket string, lifetimeInDays uint, archiveTTM uint, labels LabelsProvider) error
	GetBucketDetails(ctxIn context.Context, bucket string) (*storage.BucketAttrs, error)
	DeleteObjectWithPrefix(ctxIn context.Context, bucket string, objectPrefixName string) error
}

// CloudStorageClientFactory creates a CloudStorageClient with the credentails for a specified project
type CloudStorageClientFactory interface {
	NewCloudStorageClient(targetProjectID string) (CloudStorageClient, error)
}

// defaultGcsClient defines client to interact with the GCS
type defaultGcsClient struct {
	client        *storage.Client
	metricClient  *monitoring.MetricClient
	projectClient *resourcemanager.ProjectsClient
}

func (c *defaultGcsClient) DeleteObjectWithPrefix(ctxIn context.Context, bucket string, objectPrefixName string) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).DeleteObjectWithPrefix")
	defer span.End()

	if bucket == "" || objectPrefixName == "" {
		return fmt.Errorf("a bucket and a nonempty prefix are required")
	}
	objectIterator := c.client.Bucket(bucket).Objects(ctx, &storage.Query{Prefix: objectPrefixName})
	for {
		objAttrs, err := objectIterator.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return errors.Wrap(err, fmt.Sprintf("DeleteObjectWithPrefix failed for bucket %s, prefix %s", bucket, objectPrefixName))
		}
		if !strings.HasPrefix(objAttrs.Name, objectPrefixName) || objAttrs.Generation == 0 {
			return fmt.Errorf("unexpected object or missing generation in prefix %q", objectPrefixName)
		}
		// Never delete a replacement that appeared after this page was listed.
		object := c.client.Bucket(bucket).Object(objAttrs.Name).If(storage.Conditions{GenerationMatch: objAttrs.Generation})
		if err := object.Delete(ctx); err != nil && !errors.Is(err, storage.ErrObjectNotExist) {
			return errors.Wrap(err, fmt.Sprintf("DeleteObjectWithPrefix failed for bucket %s, prefix %s", bucket, objectPrefixName))
		}
	}

	return nil
}

func (c *defaultGcsClient) GetProject(ctxIn context.Context, projectID string) (*resourcemanagerpb.Project, error) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).GetProject")
	defer span.End()

	return c.projectClient.GetProject(ctxIn, &resourcemanagerpb.GetProjectRequest{Name: fmt.Sprintf("projects/%s", projectID)})
}

// Close terminates all resources in use
func (c *defaultGcsClient) Close(ctxIn context.Context) {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).Close")
	defer span.End()

	c.client.Close()
	c.metricClient.Close()
	c.projectClient.Close()
}

// NewCloudStorageClient create a new CloudStorageClient
func NewCloudStorageClient(ctxIn context.Context, tokenSourceProvider impersonate.TargetPrincipalForProjectProvider, targetProjectID string) (CloudStorageClient, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "NewCloudStorageClient")
	defer span.End()

	if strings.EqualFold(targetProjectID, config.GCPProjectId.GetOrDefault("")) {
		return createCloudStorageClient(ctx)
	}
	return createImpersonatedCloudStorageClient(ctx, tokenSourceProvider, targetProjectID)
}

func createCloudStorageClient(ctxIn context.Context) (CloudStorageClient, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "createCloudStorageClient")
	defer span.End()

	var storageOptions []option.ClientOption
	if config.UseDefaultHttpClient.GetBoolOrDefault(false) {
		storageOptions = append(storageOptions, option.WithHTTPClient(http.DefaultClient))
	}

	var monitoringOptions = []option.ClientOption{option.WithScopes(metricAPIScope)}
	if config.UseGrpcWithoutAuthentication.GetBoolOrDefault(false) {
		monitoringOptions = append(monitoringOptions, option.WithoutAuthentication(), option.WithGRPCDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())))
	}

	// Resource Manager GetProject needs a Cloud Platform scope. A token
	// scoped to monitoring.read only works with the metrics client above.
	var projectsClientOptions = []option.ClientOption{option.WithScopes("https://www.googleapis.com/auth/cloud-platform.read-only")}
	if config.UseGrpcWithoutAuthentication.GetBoolOrDefault(false) {
		projectsClientOptions = append(projectsClientOptions, option.WithoutAuthentication(), option.WithGRPCDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())))
	}

	client, err := storage.NewClient(ctx, storageOptions...)
	if err != nil {
		return &defaultGcsClient{}, fmt.Errorf("failed to create storage.Client: %v", err)
	}

	metricClient, err := monitoring.NewMetricClient(ctx, monitoringOptions...)
	if err != nil {
		return &defaultGcsClient{}, fmt.Errorf("failed to create monitoring.MetricClient: %v", err)
	}

	projectClient, err := resourcemanager.NewProjectsClient(ctx, projectsClientOptions...)
	if err != nil {
		return &defaultGcsClient{}, fmt.Errorf("failed to create resourcemanager.ProjectsClient: %v", err)
	}

	return &defaultGcsClient{client: client, metricClient: metricClient, projectClient: projectClient}, nil
}

func createImpersonatedCloudStorageClient(ctxIn context.Context, targetPrincipalProvider impersonate.TargetPrincipalForProjectProvider, targetProjectID string) (CloudStorageClient, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "createImpersonatedCloudStorageClient")
	defer span.End()

	target, delegates, err := targetPrincipalProvider.GetTargetPrincipalForProject(ctx, targetProjectID)
	if err != nil {
		return nil, err
	}

	var storageOptions []option.ClientOption
	if config.UseDefaultHttpClient.GetBoolOrDefault(false) {
		storageOptions = []option.ClientOption{
			option.WithHTTPClient(http.DefaultClient),
		}
	} else {
		tokenSource, err := gimpersonate.CredentialsTokenSource(ctx, gimpersonate.CredentialsConfig{
			TargetPrincipal: target,
			Scopes:          []string{cloudPlatformAPIScope, defaultAPIScope},
			Delegates:       delegates,
		})
		if err != nil {
			return nil, err
		}

		storageOptions = []option.ClientOption{
			option.WithTokenSource(tokenSource),
		}
	}
	client, err := storage.NewClient(ctx, storageOptions...)
	if err != nil {
		return &defaultGcsClient{}, fmt.Errorf("failed to create storage.Client: %v", err)
	}

	var monitoringOptions []option.ClientOption
	if config.UseGrpcWithoutAuthentication.GetBoolOrDefault(false) {
		monitoringOptions = []option.ClientOption{
			option.WithoutAuthentication(),
			option.WithGRPCDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())),
		}
	} else {
		tokenSource, err := gimpersonate.CredentialsTokenSource(ctx, gimpersonate.CredentialsConfig{
			TargetPrincipal: target,
			Scopes:          []string{cloudPlatformAPIScope, defaultAPIScope, metricAPIScope},
		})
		if err != nil {
			return nil, err
		}

		monitoringOptions = []option.ClientOption{
			option.WithTokenSource(tokenSource),
		}
	}
	metricClient, err := monitoring.NewMetricClient(ctx, monitoringOptions...)
	if err != nil {
		return &defaultGcsClient{}, fmt.Errorf("failed to create monitoring.MetricClient: %v", err)
	}

	var projectsClientOptions []option.ClientOption
	if config.UseGrpcWithoutAuthentication.GetBoolOrDefault(false) {
		projectsClientOptions = []option.ClientOption{
			option.WithoutAuthentication(),
			option.WithGRPCDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())),
		}
	} else {
		tokenSource, err := gimpersonate.CredentialsTokenSource(ctx, gimpersonate.CredentialsConfig{
			TargetPrincipal: target,
			Scopes:          []string{cloudPlatformAPIScope, defaultAPIScope},
		})
		if err != nil {
			return nil, err
		}

		projectsClientOptions = []option.ClientOption{
			option.WithTokenSource(tokenSource),
		}
	}
	projectsClient, err := resourcemanager.NewProjectsClient(ctx, projectsClientOptions...)
	if err != nil {
		return &defaultGcsClient{}, fmt.Errorf("failed to create resourcemanager.NewProjectsClient: %v", err)
	}

	return &defaultGcsClient{client: client, metricClient: metricClient, projectClient: projectsClient}, nil
}

func (c *defaultGcsClient) EnsureBucketIAMPolicy(ctxIn context.Context, bucket string, policy *iam.Policy) error {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).EnsureBucketIAMPolicy")
	defer span.End()

	handle := c.client.Bucket(bucket).IAM().V3()
	current, err := handle.Policy(ctxIn)
	if err != nil {
		return err
	}
	if !mergeBucketGrants(current, policy) {
		return nil
	}
	return handle.SetPolicy(ctxIn, current)
}

// Keep unrelated grants, conditional bindings, and the policy etag intact.
func mergeBucketGrants(current *iam.Policy3, required *iam.Policy) bool {
	changed := false
	for _, role := range required.Roles() {
		var binding *iampb.Binding
		for _, existing := range current.Bindings {
			if existing.Role == string(role) && existing.Condition == nil {
				binding = existing
				break
			}
		}
		if binding == nil {
			binding = &iampb.Binding{Role: string(role)}
			current.Bindings = append(current.Bindings, binding)
		}
		for _, member := range required.Members(role) {
			if !slices.Contains(binding.Members, member) {
				binding.Members = append(binding.Members, member)
				changed = true
			}
		}
	}
	return changed
}

// IsInitialized check if client is initialized
func (c *defaultGcsClient) IsInitialized(ctxIn context.Context) bool {
	_, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).IsInitialized")
	defer span.End()

	return c.client != nil
}

// DoesBucketExist check if bucket exist
func (c *defaultGcsClient) DoesBucketExist(ctxIn context.Context, project string, bucket string) (bool, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).DoesBucketExist")
	defer span.End()

	bucketsIterator := c.client.Buckets(ctx, project)
	bucketsIterator.Prefix = bucket
	for {
		// error or not found
		b, err := bucketsIterator.Next()
		if err == iterator.Done {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		// bucket already exist
		if b.Name == bucket {
			return true, nil
		}
	}
}

// ErrBucketUsageUnavailable means Monitoring has no recent size measurement.
var ErrBucketUsageUnavailable = errors.New("no recent Cloud Storage bucket size measurement")

// BucketUsageInBytes reports the most recent measured size per storage class.
func (c *defaultGcsClient) BucketUsageInBytes(ctxIn context.Context, project string, bucket string) (totalSize float64, err error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).BucketUsageInBytes")
	defer span.End()

	endTime := time.Now().UTC()
	// Five-minute samples can take more than eleven minutes to appear.
	startTime := endTime.Add(-30 * time.Minute)
	req := &monitoringpb.ListTimeSeriesRequest{
		Name:   "projects/" + project,
		Filter: fmt.Sprintf(`metric.type="storage.googleapis.com/storage/total_bytes" resource.type="gcs_bucket" resource.label.bucket_name="%s"`, bucket),
		Interval: &monitoringpb.TimeInterval{
			StartTime: &timestamppb.Timestamp{
				Seconds: startTime.Unix(),
			},
			EndTime: &timestamppb.Timestamp{
				Seconds: endTime.Unix(),
			},
		},
		View: monitoringpb.ListTimeSeriesRequest_FULL,
	}
	return bucketUsage(c.metricClient.ListTimeSeries(ctx, req).Next)
}

func bucketUsage(next func() (*monitoringpb.TimeSeries, error)) (float64, error) {
	var totalSize float64
	storageClassCounted := make(map[string]bool)
	for {
		resp, err := next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return totalSize, errors.Wrap(err, "ListTimeSeries failed")
		}
		class, ok := resp.GetMetric().GetLabels()["storage_class"]
		if !ok || storageClassCounted[class] || len(resp.GetPoints()) == 0 {
			continue
		}
		storageClassCounted[class] = true
		totalSize += resp.GetPoints()[0].GetValue().GetDoubleValue()
	}
	if len(storageClassCounted) == 0 {
		return 0, ErrBucketUsageUnavailable
	}
	return totalSize, nil
}

func (c *defaultGcsClient) UpdateBucket(ctxIn context.Context, bucket string, lifetimeInDays uint, archiveTTM uint, labels LabelsProvider) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).UpdateBucket")
	defer span.End()

	attributes, err := c.client.Bucket(bucket).Attrs(ctx)
	if err != nil {
		return fmt.Errorf("UpdateBucket get Bucket attrs failed for %s: %v", bucket, err)
	}

	// The JSON client sends an explicit empty rule array when both policies are disabled.
	attrs := storage.BucketAttrsToUpdate{Lifecycle: bucketLifecycle(lifetimeInDays, archiveTTM)}

	// Only reconcile the labels owned by Penelope. Preserve operator labels.
	if labels != nil {
		want, have := labels.Labels(), attributes.Labels
		if owner := have[idLabel]; owner != "" && owner != want[idLabel] {
			return fmt.Errorf("bucket %s belongs to another backup", bucket)
		}
		if hasLabels(want, have) {
			current, desired := attributes.Lifecycle.Rules, attrs.Lifecycle.Rules
			if (len(current) == 0 && len(desired) == 0) || reflect.DeepEqual(current, desired) {
				return nil
			}
		} else {
			for k, v := range want {
				if existing, ok := have[k]; !ok || existing != v {
					attrs.SetLabel(k, v)
				}
			}
		}
	}

	handle := c.client.Bucket(bucket)
	if attributes.MetaGeneration > 0 {
		handle = handle.If(storage.BucketConditions{MetagenerationMatch: attributes.MetaGeneration})
	}
	if _, err = handle.Update(ctx, attrs); err != nil {
		return fmt.Errorf("update lifecycle for bucket %s: %w", bucket, err)
	}
	return nil
}

func bucketLifecycle(lifetimeInDays, archiveTTM uint) *storage.Lifecycle {
	lifecycle := &storage.Lifecycle{}
	if lifetimeInDays > 0 {
		lifecycle.Rules = append(lifecycle.Rules, storage.LifecycleRule{Action: storage.LifecycleAction{Type: "Delete"}, Condition: storage.LifecycleCondition{AgeInDays: int64(lifetimeInDays)}})
	}
	if archiveTTM > 0 {
		lifecycle.Rules = append(lifecycle.Rules, storage.LifecycleRule{Action: storage.LifecycleAction{Type: "SetStorageClass", StorageClass: "ARCHIVE"}, Condition: storage.LifecycleCondition{AgeInDays: int64(archiveTTM)}})
	}
	return lifecycle
}

func hasLabels(want, have map[string]string) bool {
	for k, v := range want {
		if hv, ok := have[k]; !ok || hv != v {
			return false
		}
	}
	return true
}

// DualRegionLocation returns the GCS location code and whether the two
// component regions must be sent in a custom placement configuration.
// The supported regions are listed at https://cloud.google.com/storage/docs/locations.
func DualRegionLocation(primary, secondary string) (code string, custom bool) {
	a, b := strings.ToLower(primary), strings.ToLower(secondary)
	if a > b {
		a, b = b, a
	}
	switch {
	case a == "europe-north1" && b == "europe-west4":
		return "EUR4", false
	case a == "europe-west10" && b == "europe-west3":
		return "DE", true
	case a == "europe-west12" && b == "europe-west8":
		return "IT", true
	default:
		return "EU", true
	}
}

// CreateBucket create new bucket in a given project
func (c *defaultGcsClient) CreateBucket(ctxIn context.Context, bucket CloudStorageBucket) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).CreateBucket")
	defer span.End()

	var bucketAttrs = storage.BucketAttrs{
		StorageClass:     bucket.StorageClass,
		BucketPolicyOnly: storage.BucketPolicyOnly{Enabled: true},
		Labels:           bucket.Labels.Labels(),
		UniformBucketLevelAccess: storage.UniformBucketLevelAccess{
			Enabled: config.UniformBucketLevelAccess.GetBoolOrDefault(false),
		},
	}
	bucketAttrs.Lifecycle = *bucketLifecycle(bucket.LifetimeInDays, bucket.ArchiveTTM)

	// Penelope's REGIONAL tier is standard storage. GCS only accepts the
	// legacy REGIONAL spelling for single-region buckets.
	if (bucket.DualLocation != "" || strings.EqualFold(bucket.Location, "eu")) && strings.EqualFold(bucket.StorageClass, "REGIONAL") {
		bucketAttrs.StorageClass = "STANDARD"
	}
	bucketAttrs.Location = bucket.Location
	if bucket.DualLocation != "" {
		code, custom := DualRegionLocation(bucket.Location, bucket.DualLocation)
		bucketAttrs.Location = code
		if custom {
			bucketAttrs.CustomPlacementConfig = &storage.CustomPlacementConfig{
				DataLocations: []string{bucket.Location, bucket.DualLocation},
			}
		}
	}

	err := c.client.Bucket(bucket.Bucket).Create(ctx, bucket.Project, &bucketAttrs)
	if err != nil {
		return err
	}

	return nil
}

// DeleteBucket remove whole bucket
func (c *defaultGcsClient) DeleteBucket(ctxIn context.Context, bucket string) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).DeleteBucket")
	defer span.End()

	err := c.client.Bucket(bucket).Delete(ctx)
	if err != nil {
		return err
	}

	return nil
}

// ReadObject get content of a bucket object
func (c *defaultGcsClient) ReadObject(ctxIn context.Context, bucketName, objectName string) ([]byte, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).ReadObject")
	defer span.End()

	rc, err := c.client.Bucket(bucketName).Object(objectName).ReadCompressed(true).NewReader(ctx)
	if err != nil {
		return nil, fmt.Errorf("unable to open file from bucket %q, file %q: %v", bucketName, objectName, err)
	}

	defer rc.Close()
	slurp, err := io.ReadAll(rc)
	if err != nil {
		return nil, fmt.Errorf("unable to read data from bucket %q, file %q: %v", bucketName, objectName, err)
	}

	return slurp, nil
}

// DeleteObjectsWithObjectMatch delete all bucket objects that have same prefix
func (c *defaultGcsClient) DeleteObjectsWithObjectMatch(ctxIn context.Context, bucketName string, prefix string, objectPattern *regexp.Regexp) (deleted int, err error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).DeleteObjectsWithObjectMatch")
	defer span.End()

	storageQuery := storage.Query{}
	storageQuery.Prefix = prefix
	bucket := c.client.Bucket(bucketName)
	objectsIterator := bucket.Objects(ctx, &storageQuery)
	for {
		objAttr, err := objectsIterator.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if !errors.Is(err, iterator.Done) && err != nil {
			return deleted, err
		}
		if objAttr == nil {
			if objectPattern == nil {
				glog.Warningf("objAttr is nil bucket/prefix/pattern %s/%s", bucketName, prefix)
			} else {
				glog.Warningf("objAttr is nil bucket/prefix/pattern %s/%s/%v", bucketName, prefix, objectPattern.String())
			}
			continue
		}
		if objectPattern == nil || objectPattern.MatchString(objAttr.Name) {
			err = bucket.Object(objAttr.Name).Delete(ctx)
			if err != nil && !errors.Is(err, storage.ErrObjectNotExist) {
				return deleted, err
			}
			deleted++
		}
	}
	return deleted, nil
}

// DeleteObject delete bucket object
func (c *defaultGcsClient) DeleteObject(ctxIn context.Context, bucketName string, objectName string) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).DeleteObject")
	defer span.End()

	return c.client.Bucket(bucketName).Object(objectName).Delete(ctx)

}

// CreateObject create new bucket object
func (c *defaultGcsClient) CreateObject(ctxIn context.Context, bucketName, objectName, content string) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).CreateObject")
	defer span.End()

	w := c.client.Bucket(bucketName).Object(objectName).NewWriter(ctx)
	if _, err := fmt.Fprint(w, content); err != nil {
		return err
	}

	return w.Close()
}

// MoveObject move bucket object
func (c *defaultGcsClient) MoveObject(ctxIn context.Context, bucketName, oldObjectName, newObjectName string) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).MoveObject")
	defer span.End()

	bucket := c.client.Bucket(bucketName)
	source := bucket.Object(oldObjectName)
	destination := bucket.Object(newObjectName)
	attrs, err := source.Attrs(ctx)
	if err == nil {
		if attrs.Generation == 0 {
			return fmt.Errorf("cannot move object %s without a generation", oldObjectName)
		}
		source = source.If(storage.Conditions{GenerationMatch: attrs.Generation})
		_, err = destination.CopierFrom(source).Run(ctx)
	}
	if errors.Is(err, storage.ErrObjectNotExist) {
		// The move may have completed before its database record was saved.
		// Only report the object missing if the destination is missing too.
		_, err = destination.Attrs(ctx)
		return errors.Wrapf(err, "checking move destination %s", newObjectName)
	}
	if err != nil {
		return errors.Wrapf(err, "copying object %s", oldObjectName)
	}
	// A concurrent transfer may already have replaced this path. The copied
	// generation is in the trashcan and the replacement must remain live.
	err = source.Delete(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) || hasHTTPCode(err, http.StatusPreconditionFailed) {
		return nil
	}
	return err
}

// GetBuckets list all buckets that belongs to a given project
func (c *defaultGcsClient) GetBuckets(ctxIn context.Context, project string) (buckets []string, err error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).GetBuckets")
	defer span.End()

	bucketsIterator := c.client.Buckets(ctx, project)
	for {
		// error or not found
		b, err := bucketsIterator.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return []string{}, errors.Wrap(err, fmt.Sprintf("Buckets.Next() failed for project %s", project))
		}
		buckets = append(buckets, b.Name)
	}
	return buckets, err
}

// GetBucketDetails get details of a bucket
func (c *defaultGcsClient) GetBucketDetails(ctxIn context.Context, bucket string) (*storage.BucketAttrs, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*defaultGcsClient).GetBucketDetails")
	defer span.End()

	return c.client.Bucket(bucket).Attrs(ctx)
}
