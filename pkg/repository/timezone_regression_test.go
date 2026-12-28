package repository

import (
	"testing"
	"time"

	"github.com/go-pg/pg/v10"
	"github.com/stretchr/testify/require"
)

func TestUTCJobAgeAndExpiryAcrossConnections(t *testing.T) {
	ctx, store := prepareTest(t)
	// Keep both connections checked out to exercise initialization of each
	// session even when the database has a non-UTC timezone.
	for range 2 {
		conn := store.DB().Conn()
		var zone string
		_, err := conn.QueryOneContext(ctx, pg.Scan(&zone), "SHOW TIME ZONE")
		require.NoError(t, err)
		require.Equal(t, "UTC", zone)
		t.Cleanup(func() { require.NoError(t, conn.Close()) })
	}
	var now time.Time
	_, err := store.DB().QueryOneContext(ctx, pg.Scan(&now), "SELECT NOW() AT TIME ZONE 'UTC'")
	require.NoError(t, err)
	for i, id := range []string{"old", "recent"} {
		offset := time.Duration(2*i-1) * 15 * time.Minute
		// A one-hour offset in either direction would select the wrong rows.
		at := func(hours int) time.Time { return now.Add(offset - time.Duration(hours)*time.Hour) }
		require.NoError(t, setDatabase(store, []Backup{
			{ID: id, Type: CloudStorage, Strategy: Snapshot, Status: Finished,
				SnapshotOptions: SnapshotOptions{LifetimeInDays: 1}, EntityAudit: EntityAudit{CreatedTimestamp: at(24)}},
			{ID: "mirror-" + id, Type: BigQuery, Strategy: Mirror, Status: Prepared,
				MirrorOptions: MirrorOptions{LifetimeInDays: 1}},
		}, []Job{
			{ID: id, BackupID: id, Status: NotScheduled, EntityAudit: EntityAudit{CreatedTimestamp: at(1)}},
			{ID: "updated-" + id, BackupID: id, Status: NotScheduled, EntityAudit: EntityAudit{CreatedTimestamp: at(5), UpdatedTimestamp: at(1)}},
		}, []SourceMetadata{{BackupID: "mirror-" + id, Source: "orders", Operation: Delete.String(), CreatedTimestamp: at(24)}}, nil))
		_, err = store.DB().Model(&SourceTrashcan{BackupID: "old", Source: id, CreatedTimestamp: at(7 * 24)}).Insert()
		require.NoError(t, err)
	}
	jobs, err := (&defaultJobRepository{storageService: store}).GetByStatusAndBefore(ctx, []JobStatus{NotScheduled}, 1)
	require.NoError(t, err)
	require.Len(t, jobs, 2)
	require.ElementsMatch(t, []string{"old", "updated-old"}, []string{jobs[0].ID, jobs[1].ID})
	backups := &defaultBackupRepository{storageService: store}
	expired, err := backups.GetExpired(ctx, CloudStorage)
	require.NoError(t, err)
	require.Len(t, expired, 1)
	require.Equal(t, "old", expired[0].ID)
	revisions, err := backups.GetExpiredBigQueryMirrorRevisions(ctx, 4)
	require.NoError(t, err)
	require.Len(t, revisions, 1)
	require.Equal(t, "mirror-old", revisions[0].BackupID)
	trash, err := (&defaultSourceTrashcan{storageService: store}).GetBefore(ctx, "old", 1)
	require.NoError(t, err)
	require.Len(t, trash, 1)
	require.Equal(t, "old", trash[0].Source)
}
