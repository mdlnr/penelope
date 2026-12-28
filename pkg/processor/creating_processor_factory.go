package processor

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"cloud.google.com/go/iam"
	"github.com/ottogroup/penelope/pkg/service/util"

	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/config"
	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/provider"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service/bigquery"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/pkg/errors"
	"go.opentelemetry.io/otel"
	"google.golang.org/api/googleapi"
)

const sinkSTSAccountScheme = "project-%s@storage-transfer-service.iam.gserviceaccount.com"

type CreatingProcessorFactory interface {
	CreateProcessor(ctxIn context.Context) (Operation[requestobjects.CreateRequest, requestobjects.BackupResponse], error)
}

// creatingProcessorFactory create Process for Creating
type creatingProcessorFactory struct {
	backupProvider           provider.SinkGCPProjectProvider
	tokenSourceProvider      impersonate.TargetPrincipalForProjectProvider
	credentialsProvider      secret.SecretProvider
	sourceGCPProjectProvider provider.SourceGCPProjectProvider
}

func NewCreatingProcessorFactory(backupProvider provider.SinkGCPProjectProvider, tokenSourceProvider impersonate.TargetPrincipalForProjectProvider, credentialsProvider secret.SecretProvider, sourceGCPProjectProvider provider.SourceGCPProjectProvider) CreatingProcessorFactory {
	return &creatingProcessorFactory{
		backupProvider:           backupProvider,
		tokenSourceProvider:      tokenSourceProvider,
		credentialsProvider:      credentialsProvider,
		sourceGCPProjectProvider: sourceGCPProjectProvider,
	}
}

// CreateProcessor return instance of Operations for Creating
func (c *creatingProcessorFactory) CreateProcessor(ctxIn context.Context) (Operation[requestobjects.CreateRequest, requestobjects.BackupResponse], error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*CreatingProcessorFactory).CreateProcessor")
	defer span.End()

	backupRepository, err := repository.NewBackupRepository(ctx, c.credentialsProvider)
	if err != nil {
		return nil, fmt.Errorf("could not create backup repository: %s", err)
	}

	jobRepository, err := repository.NewJobRepository(ctx, c.credentialsProvider)
	if err != nil {
		glog.Error(err)
		return &creatingProcessor{}, err
	}

	return &creatingProcessor{
		BackupRepository:         backupRepository,
		JobRepository:            jobRepository,
		backupProvider:           c.backupProvider,
		tokenSourceProvider:      c.tokenSourceProvider,
		sourceGCPProjectProvider: c.sourceGCPProjectProvider,
	}, nil
}

type creatingProcessor struct {
	BackupRepository         repository.BackupRepository
	JobRepository            repository.JobRepository
	backupProvider           provider.SinkGCPProjectProvider
	sourceGCPProjectProvider provider.SourceGCPProjectProvider
	tokenSourceProvider      impersonate.TargetPrincipalForProjectProvider
}

func (b *creatingProcessor) Process(ctxIn context.Context, args *Argument[requestobjects.CreateRequest]) (requestobjects.BackupResponse, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*creatingProcessor).Process")
	defer span.End()

	var request = args.Request

	if !auth.CheckRequestIsAllowed(args.Principal, requestobjects.Creating, request.Project) {
		return requestobjects.BackupResponse{}, fmt.Errorf("%s is not allowed for user %q on project %q", requestobjects.Creating.String(), args.Principal.User.Email, request.Project)
	}

	sourceGCPProject, err := b.sourceGCPProjectProvider.GetSourceGCPProject(ctx, request.Project)
	if err != nil {
		return requestobjects.BackupResponse{}, err
	}
	backup, err := b.prepareBackupFromRequest(ctx, request)
	if err != nil {
		return requestobjects.BackupResponse{}, err
	}
	var impl creatingProcessorImpl
	if repository.BigQuery.EqualTo(request.Type) {
		impl, err = b.createBigQueryImpl(ctx, request)
		if err != nil {
			return requestobjects.BackupResponse{}, err
		}
	}
	if repository.CloudStorage.EqualTo(request.Type) {
		impl, err = b.createCloudStorageImpl(ctx, request)
		if err != nil {
			return requestobjects.BackupResponse{}, err
		}
	}
	defer impl.close(ctx)

	processedBackup, err := impl.process(ctx, backup)
	if err != nil {
		return requestobjects.BackupResponse{}, err
	}
	return mapBackupToResponse(processedBackup, nil, sourceGCPProject), nil
}

func (b *creatingProcessor) prepareBackupFromRequest(ctxIn context.Context, request requestobjects.CreateRequest) (*repository.Backup, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*creatingProcessor).prepareBackupFromRequest")
	defer span.End()

	id := generateNewID()

	native := repository.BigQuery.EqualTo(request.Type) && request.BigQueryOptions.UseNativeTableSnapshots
	if native {
		// Native snapshots inherit placement from the source dataset.
		request.TargetOptions = requestobjects.TargetOptions{}
	}
	storageClass := request.TargetOptions.StorageClass
	if storageClass == "" && !native {
		storageClass = config.DefaultBucketStorageClass.MustGet()
	} else {
		for _, r := range StorageClasses {
			if strings.EqualFold(r.String(), storageClass) {
				storageClass = r.String()
				break
			}
		}
	}

	strategy := request.Strategy
	for _, r := range repository.Strategies {
		if strings.EqualFold(r.String(), strategy) {
			strategy = r.String()
			break
		}
	}

	region := request.TargetOptions.Region
	for _, r := range Regions {
		if strings.EqualFold(r.String(), region) {
			region = r.String()
			break
		}
	}

	dualRegion := request.TargetOptions.DualRegion
	for _, r := range Regions {
		if strings.EqualFold(r.String(), dualRegion) {
			dualRegion = r.String()
			break
		}
	}

	sourceProject := request.Project
	targetProject, err := b.backupProvider.GetSinkGCPProjectID(ctx, sourceProject)
	if err != nil {
		return nil, err
	}

	var typ repository.BackupType
	var suffix string
	switch {
	case repository.CloudStorage.EqualTo(request.Type):
		typ = repository.CloudStorage
		suffix = "gcs"
	case repository.BigQuery.EqualTo(request.Type):
		typ = repository.BigQuery
		suffix = "bq"
	default:
		return nil, fmt.Errorf("cannot process request for type %s", request.Type)
	}
	sinkName := fmt.Sprintf("bkp_%s_%s", suffix, id)
	backup := repository.Backup{
		ID:            id,
		Description:   request.Description,
		Status:        repository.Provisioning,
		Type:          typ,
		Strategy:      repository.Strategy(strategy),
		SourceProject: sourceProject,
		SinkOptions: repository.SinkOptions{
			TargetProject: targetProject,
			Region:        region,
			DualRegion:    dualRegion,
			Sink:          sinkName,
			StorageClass:  storageClass,
			ArchiveTTM:    request.TargetOptions.ArchiveTTM,
		},
		SnapshotOptions: repository.SnapshotOptions{
			LifetimeInDays:   request.SnapshotOptions.LifetimeInDays,
			FrequencyInHours: request.SnapshotOptions.FrequencyInHours,
		},
		MirrorOptions: repository.MirrorOptions{
			LifetimeInDays: request.MirrorOptions.LifetimeInDays,
		},
		BackupOptions: repository.BackupOptions{
			BigQueryOptions: repository.BigQueryOptions{
				Dataset:                 request.BigQueryOptions.Dataset,
				Table:                   request.BigQueryOptions.Table,
				ExcludedTables:          request.BigQueryOptions.ExcludedTables,
				UseNativeTableSnapshots: request.BigQueryOptions.UseNativeTableSnapshots,
			},
			CloudStorageOptions: repository.CloudStorageOptions{
				Bucket:      request.GCSOptions.Bucket,
				ExcludePath: normalizePath(request.GCSOptions.ExcludePath),
				IncludePath: normalizePath(request.GCSOptions.IncludePath),
			},
		},
		EntityAudit: repository.EntityAudit{
			CreatedTimestamp: time.Now(),
		},
		RecoveryPointObjective: request.RecoveryPointObjective,
		RecoveryTimeObjective:  request.RecoveryTimeObjective,
	}

	return &backup, nil
}

func normalizePath(pathList []string) []string {
	var updatedPathList []string

	for _, path := range pathList {
		if len(path) == 0 {
			continue
		}
		if !strings.HasSuffix(path, "/") {
			path += "/"
		}
		updatedPathList = append(updatedPathList, strings.TrimSpace(path))
	}

	return updatedPathList
}

func (b *creatingProcessor) createBigQueryImpl(ctxIn context.Context, request requestobjects.CreateRequest) (creatingProcessorImpl, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*creatingProcessor).createBigQueryImpl")
	defer span.End()

	sourceProject := request.Project
	targetProject, err := b.backupProvider.GetSinkGCPProjectID(ctx, request.Project)
	if err != nil {
		return nil, err
	}

	bq, err := bigquery.NewBigQueryClient(ctx, b.tokenSourceProvider, sourceProject, targetProject)
	if err != nil {
		return nil, err
	}

	bigQueryProcessor := &bigQueryProcessorImpl{
		BackupRepository: b.BackupRepository,
		JobRepository:    b.JobRepository,
		BigQuery:         bq,
	}
	if !request.BigQueryOptions.UseNativeTableSnapshots {
		bigQueryProcessor.CloudStorage, err = gcs.NewCloudStorageClient(ctx, b.tokenSourceProvider, targetProject)
		if err != nil {
			return nil, err
		}
	}
	return bigQueryProcessor, nil
}

func (b *creatingProcessor) createCloudStorageImpl(ctxIn context.Context, request requestobjects.CreateRequest) (creatingProcessorImpl, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*creatingProcessor).createCloudStorageImpl")
	defer span.End()

	targetProject, err := b.backupProvider.GetSinkGCPProjectID(ctx, request.Project)
	if err != nil {
		return nil, err
	}

	gcsClient, err := gcs.NewCloudStorageClient(ctx, b.tokenSourceProvider, targetProject)
	if err != nil {
		return nil, err
	}

	cloudStorageProcessor := &cloudStorageProcessorImpl{
		BackupRepository: b.BackupRepository,
		CloudStorage:     gcsClient,
	}
	return cloudStorageProcessor, nil
}

type creatingProcessorImpl interface {
	process(ctxIn context.Context, backup *repository.Backup) (*repository.Backup, error)
	close(context.Context)
}

type bigQueryProcessorImpl struct {
	BackupRepository repository.BackupRepository
	JobRepository    repository.JobRepository
	BigQuery         bigquery.Client
	CloudStorage     gcs.CloudStorageClient
}

type cloudStorageProcessorImpl struct {
	BackupRepository repository.BackupRepository
	CloudStorage     gcs.CloudStorageClient
}

func (b *bigQueryProcessorImpl) close(ctxIn context.Context) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*bigQueryProcessorImpl).close")
	defer span.End()

	if b.CloudStorage != nil {
		b.CloudStorage.Close(ctx)
	}
}

func (b *bigQueryProcessorImpl) process(ctxIn context.Context, backup *repository.Backup) (*repository.Backup, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*bigQueryProcessorImpl).process")
	defer span.End()

	err := b.validateSource(ctx, backup)
	if err != nil {
		return nil, err
	}
	err = validateIntersection(ctx, backup)
	if err != nil {
		return nil, err
	}
	if backup.BigQueryOptions.UseNativeTableSnapshots && backup.Strategy != repository.Snapshot {
		return nil, fmt.Errorf("native BigQuery table snapshots are only supported for strategy %q, got %q", repository.Snapshot, backup.Strategy)
	}
	return provisionBackup(ctx, b.BackupRepository, backup, b.CloudStorage, b.BigQuery)
}

// A saved definition is visible but cannot be scheduled until every setup
// step succeeds. Report its ID and pending state so clients do not POST it again.
func provisionBackup(ctx context.Context, repo repository.BackupRepository, b *repository.Backup, storage gcs.CloudStorageClient, bq bigquery.Client) (*repository.Backup, error) {
	b.Status = repository.Provisioning
	if _, err := repo.AddBackup(ctx, b); err != nil {
		return nil, err
	}
	var err error
	if b.UsesCloudStorageSink() {
		err = EnsureBucketSink(ctx, storage, b)
	} else {
		err = EnsureTargetDataset(ctx, bq, b)
	}
	if err == nil {
		err = repo.UpdateBackup(ctx, repository.UpdateFields{BackupID: b.ID, ExpectedStatus: repository.Provisioning, Status: repository.NotStarted})
	}
	if err != nil {
		glog.Errorf("backup %s is awaiting destination setup, reconciliation will retry: %s", b.ID, err)
	} else {
		b.Status = repository.NotStarted
	}
	return b, nil
}

// EnsureTargetDataset creates the backup's dataset in the target project if it is missing,
// using the source dataset's location, since the destination dataset isn't auto-created by a copy job
func EnsureTargetDataset(ctxIn context.Context, client bigquery.Client, backup *repository.Backup) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "EnsureTargetDataset")
	defer span.End()

	sinkDataset := repository.BuildSnapshotDatasetName(backup.Dataset, backup.ID)
	exists, err := client.DoesDatasetExists(ctx, backup.TargetProject, sinkDataset)
	var googleAPIErr *googleapi.Error
	if err != nil && !(errors.As(err, &googleAPIErr) && googleAPIErr.Code == http.StatusNotFound) {
		return err
	}
	if exists {
		return nil
	}

	sourceDataset, err := client.GetDatasetDetails(ctx, backup.SourceProject, backup.Dataset)
	if err != nil {
		return err
	}
	// table snapshots must be done in the same location as source
	return client.CreateDataset(ctx, backup.TargetProject, sinkDataset, sourceDataset.Location)
}

func (b *bigQueryProcessorImpl) validateSource(ctxIn context.Context, backup *repository.Backup) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*bigQueryProcessorImpl).validateSource")
	defer span.End()

	exists, err := b.BigQuery.DoesDatasetExists(ctx, backup.SourceProject, backup.Dataset)
	if err != nil {
		return err
	}

	if !exists {
		glog.Errorf("dataset %s not found in project %s", backup.Dataset, backup.SourceProject)
		return fmt.Errorf("dataset %s not found in project %s", backup.Dataset, backup.SourceProject)
	}

	for _, name := range backup.Table {
		table, err := b.BigQuery.GetTable(ctx, backup.SourceProject, backup.Dataset, name)
		if err != nil {
			return err
		}

		if table == nil {
			return fmt.Errorf("table %s not found in dataset %s and project %s", name, backup.Dataset, backup.SourceProject)
		}
	}

	return nil
}

func (c *cloudStorageProcessorImpl) close(ctxIn context.Context) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*bigQueryProcessorImpl).close")
	defer span.End()

	c.CloudStorage.Close(ctx)
}

func (c *cloudStorageProcessorImpl) process(ctxIn context.Context, backup *repository.Backup) (*repository.Backup, error) {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cloudStorageProcessorImpl).process")
	defer span.End()

	err := c.validateSource(ctx, backup)
	if err != nil {
		return nil, err
	}
	err = validateIntersection(ctx, backup)
	if err != nil {
		return nil, err
	}
	return provisionBackup(ctx, c.BackupRepository, backup, c.CloudStorage, nil)
}

func (c *cloudStorageProcessorImpl) validateSource(ctxIn context.Context, backup *repository.Backup) error {
	ctx, span := otel.Tracer("").Start(ctxIn, "(*cloudStorageProcessorImpl).validateSource")
	defer span.End()

	exists, err := c.CloudStorage.DoesBucketExist(ctx, backup.SourceProject, backup.CloudStorageOptions.Bucket)
	if err != nil {
		return errors.Wrap(err, "operation DoesBucketExist failed")
	}

	if !exists {
		glog.Errorf("bucket %s not found in project %s", backup.Bucket, backup.SourceProject)
		return fmt.Errorf("dataset %s not found in project %s", backup.Bucket, backup.SourceProject)
	}

	return nil
}

// EnsureBucketSink is shared by creation and reconciliation. An existing
// bucket may be the result of a previous setup that stopped before granting IAM.
func EnsureBucketSink(ctx context.Context, client gcs.CloudStorageClient, backup *repository.Backup) error {
	exists, err := client.DoesBucketExist(ctx, backup.TargetProject, backup.Sink)
	if err != nil {
		return fmt.Errorf("check sink bucket: %w", err)
	}
	labels := gcs.NewLabels(util.PascalCaseToSnakeCase(backup.Type.String()), backup.ID, backup.SourceProject)
	if !exists {
		if err := client.CreateBucket(ctx, gcs.CloudStorageBucket{
			Project: backup.TargetProject, Bucket: backup.Sink, Location: backup.Region, DualLocation: backup.DualRegion,
			StorageClass: backup.StorageClass, LifetimeInDays: backup.RetentionDays(), ArchiveTTM: backup.ArchiveTTM, Labels: labels,
		}); err != nil {
			return fmt.Errorf("create sink bucket %s: %w", backup.Sink, err)
		}
	} else if err := client.UpdateBucket(ctx, backup.Sink, backup.RetentionDays(), backup.ArchiveTTM, labels); err != nil {
		return fmt.Errorf("sync sink bucket %s: %w", backup.Sink, err)
	}
	if backup.Type == repository.CloudStorage && backup.Strategy == repository.Mirror && (!exists || backup.Status == repository.Provisioning) {
		marker := backup.GetTrashcanPath() + "/THIS_TRASHCAN_CONTAINS_DELETED_OBJECTS_FROM_SOURCE"
		if err := client.CreateObject(ctx, backup.Sink, marker, ""); err != nil {
			return fmt.Errorf("create trashcan marker: %w", err)
		}
	}
	if backup.Type != repository.CloudStorage {
		return nil
	}
	project, err := client.GetProject(ctx, backup.TargetProject)
	if err != nil {
		return fmt.Errorf("get sink project: %w", err)
	}
	projectNumber := strings.TrimPrefix(project.GetName(), "projects/")
	if projectNumber == "" {
		return fmt.Errorf("missing project number for %s", backup.TargetProject)
	}
	member := "serviceAccount:" + fmt.Sprintf(sinkSTSAccountScheme, projectNumber)
	policy := &iam.Policy{}
	policy.Add(member, "roles/storage.legacyBucketWriter")
	policy.Add(member, "roles/storage.legacyBucketReader")
	if err := client.EnsureBucketIAMPolicy(ctx, backup.Sink, policy); err != nil {
		return fmt.Errorf("grant storage transfer roles: %w", err)
	}
	return nil
}

func validateIntersection(ctxIn context.Context, backup *repository.Backup) error {
	if backup.Type == repository.BigQuery && hasIntersection(backup.Table, backup.ExcludedTables) {
		return fmt.Errorf("bigquery tables have intersections: %v, %v", backup.Table, backup.ExcludedTables)
	}
	if backup.Type == repository.CloudStorage && hasIntersection(backup.IncludePath, backup.ExcludePath) {
		return fmt.Errorf("bucket paths have intersections: %v, %v", backup.IncludePath, backup.ExcludePath)
	}
	return nil
}

func hasIntersection(a, b []string) bool {
	var c []string
	m := make(map[string]bool)

	for _, item := range a {
		m[item] = true
	}

	for _, item := range b {
		if _, ok := m[item]; ok {
			c = append(c, item)
		}
	}
	return len(c) > 0
}
