package tasks

import (
	"context"
	"errors"
	"testing"

	bq "cloud.google.com/go/bigquery"
	"cloud.google.com/go/iam"
	"cloud.google.com/go/resourcemanager/apiv3/resourcemanagerpb"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/service/bigquery"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/stretchr/testify/require"
)

type provisioningStorage struct {
	gcs.CloudStorageClient
	exists                   bool
	buckets, markers, grants int
	policy                   *iam.Policy
	ttl, archive             uint
}

func (c *provisioningStorage) Close(context.Context) {}
func (c *provisioningStorage) DoesBucketExist(context.Context, string, string) (bool, error) {
	return c.exists, nil
}
func (c *provisioningStorage) CreateBucket(_ context.Context, b gcs.CloudStorageBucket) error {
	c.buckets++
	c.exists = true
	c.ttl, c.archive = b.LifetimeInDays, b.ArchiveTTM
	return nil
}
func (c *provisioningStorage) UpdateBucket(_ context.Context, _ string, ttl, archive uint, _ gcs.LabelsProvider) error {
	c.ttl, c.archive = ttl, archive
	return nil
}
func (c *provisioningStorage) CreateObject(context.Context, string, string, string) error {
	c.markers++
	return nil
}
func (c *provisioningStorage) GetProject(context.Context, string) (*resourcemanagerpb.Project, error) {
	return &resourcemanagerpb.Project{Name: "projects/456"}, nil
}
func (c *provisioningStorage) EnsureBucketIAMPolicy(_ context.Context, _ string, p *iam.Policy) error {
	c.grants++
	if c.grants == 1 {
		return errors.New("permission denied")
	}
	c.policy = p
	return nil
}

func TestReconciliationResumesPermissionFailureBeforeScheduling(t *testing.T) {
	ctx := t.Context()
	f := newPreparationFixture(t, repository.CloudStorage, repository.Snapshot)
	require.NoError(t, f.backups.UpdateBackup(ctx, repository.UpdateFields{BackupID: f.b.ID, Status: repository.Provisioning, SnapshotTTL: new(uint(10)), ArchiveTTM: new(uint(5))}))
	client := &provisioningStorage{}
	service := &reconcileService{db: f.backups, cloudStorageClients: map[string]gcs.CloudStorageClient{"": client}}
	service.Run(ctx)
	b, err := f.backups.GetBackup(ctx, f.b.ID)
	require.NoError(t, err)
	require.Equal(t, repository.Provisioning, b.Status)
	runnable, err := f.backups.GetScheduledBackups(ctx, b.Type)
	require.NoError(t, err)
	for _, candidate := range runnable {
		require.NotEqual(t, b.ID, candidate.ID)
	}
	require.Equal(t, 1, client.buckets)
	require.Equal(t, 1, client.grants)
	require.Equal(t, uint(10), client.ttl)
	require.Equal(t, uint(5), client.archive)
	service.Run(ctx)
	b, err = f.backups.GetBackup(ctx, f.b.ID)
	require.NoError(t, err)
	require.Equal(t, repository.NotStarted, b.Status)
	require.Equal(t, 1, client.buckets)
	require.Zero(t, client.markers, "snapshots do not use a trashcan")
	require.Equal(t, 2, client.grants)
	account := "serviceAccount:project-456@storage-transfer-service.iam.gserviceaccount.com"
	require.True(t, client.policy.HasRole(account, "roles/storage.legacyBucketWriter"))
	require.True(t, client.policy.HasRole(account, "roles/storage.legacyBucketReader"))
	require.NoError(t, f.backups.UpdateBackup(ctx, repository.UpdateFields{BackupID: b.ID, SnapshotTTL: new(uint(0)), ArchiveTTM: new(uint(0))}))
	service.Run(ctx)
	require.Zero(t, client.ttl)
	require.Zero(t, client.archive)
	require.Zero(t, client.markers, "snapshots do not use a trashcan")
}

type provisioningDataset struct {
	bigquery.Client
	dataset, location string
}

func (c *provisioningDataset) DoesDatasetExists(context.Context, string, string) (bool, error) {
	return false, nil
}
func (c *provisioningDataset) GetDatasetDetails(context.Context, string, string) (*bq.DatasetMetadata, error) {
	return &bq.DatasetMetadata{Location: "EU"}, nil
}
func (c *provisioningDataset) CreateDataset(_ context.Context, _, dataset, location string) error {
	c.dataset, c.location = dataset, location
	return nil
}
func TestReconcileNativeProvisioningUsesSourceLocation(t *testing.T) {
	ctx := t.Context()
	f := newPreparationFixture(t, repository.BigQuery, repository.Snapshot)
	b := &repository.Backup{ID: "native-provision", Status: repository.Provisioning, Type: repository.BigQuery, Strategy: repository.Snapshot}
	b.TargetProject = "target"
	b.Dataset = "sales"
	b.UseNativeTableSnapshots = true
	_, err := f.backups.AddBackup(ctx, b)
	require.NoError(t, err)
	defer deleteBackup(b.ID)
	require.NoError(t, f.backups.MarkDeleted(ctx, f.b.ID))
	client := &provisioningDataset{}
	service := &reconcileService{db: f.backups, bigQueryClients: map[string]bigquery.Client{"target": client}}
	service.Run(ctx)
	got, err := f.backups.GetBackup(ctx, b.ID)
	require.NoError(t, err)
	require.Equal(t, repository.NotStarted, got.Status)
	require.Equal(t, "bkp_sales_native_provision", client.dataset)
	require.Equal(t, "EU", client.location)
}

func TestMirrorReconciliationRetriesMarkerDuringProvisioningOnly(t *testing.T) {
	ctx := t.Context()
	f := newPreparationFixture(t, repository.CloudStorage, repository.Mirror)
	require.NoError(t, f.backups.UpdateBackup(ctx, repository.UpdateFields{BackupID: f.b.ID, Status: repository.Provisioning}))
	client := &provisioningStorage{}
	service := &reconcileService{db: f.backups, cloudStorageClients: map[string]gcs.CloudStorageClient{"": client}}
	service.Run(ctx)
	require.Equal(t, 1, client.markers)
	service.Run(ctx)
	require.Equal(t, 2, client.markers)
	service.Run(ctx)
	require.Equal(t, 2, client.markers)
}
