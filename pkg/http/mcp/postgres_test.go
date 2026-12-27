package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/go-pg/pg/v10"
	"github.com/google/uuid"
	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/ottogroup/penelope/pkg/http/auth/model"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/stretchr/testify/require"
)

// Use temporary, connection-local copies of just the migrated columns. Never
// clear or insert into the application's tables, even if a connection resets.
func fixtureDB(t *testing.T) *pg.DB {
	t.Helper()
	for _, key := range []string{"POSTGRES_HOST", "POSTGRES_PORT", "POSTGRES_USER", "POSTGRES_PASSWORD", "POSTGRES_DB"} {
		if os.Getenv(key) == "" {
			t.Skip("requires explicit disposable PostgreSQL settings and migrations")
		}
	}
	db := pg.Connect(&pg.Options{
		Addr: os.Getenv("POSTGRES_HOST") + ":" + os.Getenv("POSTGRES_PORT"),
		User: os.Getenv("POSTGRES_USER"), Password: os.Getenv("POSTGRES_PASSWORD"), Database: os.Getenv("POSTGRES_DB"),
		PoolSize: 1,
		OnConnect: func(ctx context.Context, c *pg.Conn) error {
			if _, err := c.ExecContext(ctx, "SET search_path = pg_temp"); err != nil {
				return err
			}
			for _, name := range []string{"backups", "jobs", "source_metadata", "source_metadata_jobs"} {
				if _, err := c.ExecContext(ctx, "CREATE TEMP TABLE ? AS SELECT * FROM public.? WITH NO DATA", pg.Ident(name), pg.Ident(name)); err != nil {
					return err
				}
			}
			return nil
		},
	})
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, db.Ping(t.Context()))
	return db
}

func backupFixture(when time.Time) repository.Backup {
	return repository.Backup{
		ID: uuid.NewString(), SourceProject: project, Type: repository.BigQuery, Strategy: repository.Snapshot, Status: repository.Prepared,
		Description: "private description", RecoveryPointObjective: 2, LastScheduledTime: when,
		BackupOptions:   repository.BackupOptions{BigQueryOptions: repository.BigQueryOptions{Dataset: "sales", Table: []string{"orders", "customers"}}},
		SnapshotOptions: repository.SnapshotOptions{FrequencyInHours: 1, LifetimeInDays: 7},
		SinkOptions:     repository.SinkOptions{TargetProject: "sales-archive", Sink: "sales-archive-bucket", Region: "us-central1"},
		EntityAudit:     repository.EntityAudit{CreatedTimestamp: when.Add(-time.Hour)},
	}
}

func jobFixture(b repository.Backup, source string, status repository.JobStatus, created time.Time) repository.Job {
	return repository.Job{ID: uuid.NewString(), BackupID: b.ID, Type: b.Type, Source: source, Status: status, EntityAudit: repository.EntityAudit{CreatedTimestamp: created}}
}

func insert(t *testing.T, db *pg.DB, models ...any) {
	t.Helper()
	for _, row := range models {
		_, err := db.Model(row).Insert()
		require.NoError(t, err)
	}
}

// Exercise the real transport, signed IAP validation, RBAC, database queries,
// output schema and recovery planning together. No listener or cloud client.
func TestMCPPostgres(t *testing.T) {
	db := fixtureDB(t)
	now := time.Now().UTC().Truncate(time.Minute)
	b := backupFixture(now)
	other := backupFixture(now)
	other.SourceProject = "other-project"
	early := jobFixture(b, "orders", repository.FinishedOk, now.Add(-3*time.Hour))
	later := jobFixture(b, "orders", repository.FinishedOk, now.Add(-time.Hour))
	early.ID = "ffffffff-0000-4000-8000-000000000001"
	later.ID = "00000000-0000-4000-8000-000000000001"
	failed := jobFixture(b, "orders", repository.FinishedError, now.Add(-2*time.Hour))
	stuck := jobFixture(b, "customers", repository.Pending, now.Add(-2*time.Hour))
	foreign := jobFixture(other, "orders", repository.FinishedOk, early.CreatedTimestamp)
	insert(t, db, &b, &other, &early, &later, &failed, &stuck, &foreign)
	h, _, k := fixture(t, true, repository.NewInspection(db))
	token := sign(t, k, "original", nil)
	run := func(name string, args any, output any) string {
		t.Helper()
		raw, err := json.Marshal(args)
		require.NoError(t, err)
		w := request(h, token, call(name, string(raw)))
		require.Equal(t, 200, w.Code, w.Body.String())
		require.NotContains(t, w.Body.String(), b.Description)
		require.NotContains(t, w.Body.String(), other.SourceProject)
		var rpc struct {
			Result struct {
				IsError           bool
				StructuredContent json.RawMessage
			}
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &rpc))
		if output == nil {
			require.True(t, rpc.Result.IsError, w.Body.String())
			require.Empty(t, rpc.Result.StructuredContent)
		} else {
			require.False(t, rpc.Result.IsError, w.Body.String())
			require.NotEmpty(t, rpc.Result.StructuredContent, w.Body.String())
			require.NoError(t, json.Unmarshal(rpc.Result.StructuredContent, output))
		}
		return w.Body.String()
	}
	var list inventory
	run("list_backups", map[string]any{"project": project, "type": "BigQuery"}, &list)
	require.Len(t, list.Backups, 1)
	require.Equal(t, b.ID, list.Backups[0].ID)
	var data detail
	run("get_backup", map[string]any{"backup_id": b.ID, "statuses": []string{"FinishedOk"}, "size": 1}, &data)
	require.Equal(t, 4, data.Total)
	require.Len(t, data.Jobs, 1)
	require.True(t, data.HasMore)
	require.Equal(t, later.ID, data.Jobs[0].ID)
	var health healthReport
	run("get_backup_health", map[string]any{"project": project, "size": 1}, &health)
	require.Len(t, health.Sources, 1)
	require.Equal(t, 1, health.Totals.TotalBackups)
	require.Equal(t, 1, health.Totals.StuckJobs)
	require.Equal(t, 0, health.Totals.UnresolvedSources)
	require.Equal(t, 1, health.Totals.FailedJobs)
	require.NotEmpty(t, health.Next)
	require.Equal(t, stuck.ID, health.Sources[0].StuckID)
	var next healthReport
	run("get_backup_health", map[string]any{"project": project, "cursor": health.Next}, &next)
	require.Equal(t, "resolved", next.Sources[0].Failure)
	require.Equal(t, "recent_job", next.Sources[0].RPO)

	args := map[string]any{"source": "orders", "backup_id": b.ID, "before": utc(failed.CreatedTimestamp.Add(15 * time.Minute))}
	var points pointList
	run("list_recovery_points", args, &points)
	require.Len(t, points.Points, 1)
	require.Equal(t, early.ID, points.Points[0].JobID)
	require.Contains(t, fmt.Sprint(points.Warnings), "failed")
	args["job_id"] = early.ID
	args["destination"] = destination{Project: project, Dataset: "rehearsal", Table: "orders"}
	var plan preview
	run("plan_recovery", args, &plan)
	require.True(t, plan.PreviewOnly)
	require.Equal(t, "load_avro", plan.Method)
	require.Equal(t, repository.BuildFullObjectStoragePath(b.Sink, "sales", "orders", early.ID), plan.Artifact)
	require.Equal(t, "us-central1", plan.Region)
	for _, id := range []string{failed.ID, later.ID, foreign.ID, uuid.NewString()} {
		args["job_id"] = id
		require.Contains(t, run("plan_recovery", args, nil), string(noPoint))
	}
	args["job_id"] = early.ID
	args["destination"] = destination{Project: project, Dataset: "sales", Table: "new_orders"}
	require.Contains(t, run("plan_recovery", args, nil), string(isolate))
	denied := run("get_backup", map[string]any{"backup_id": other.ID}, nil)
	missing := run("get_backup", map[string]any{"backup_id": uuid.NewString()}, nil)
	require.Equal(t, missing, denied)
	require.Contains(t, missing, string(unavailable))
	count, err := db.Model((*repository.Job)(nil)).Count()
	require.NoError(t, err)
	require.Equal(t, 5, count)
}

func scenario(t *testing.T) (*pg.DB, tools, context.Context, time.Time) {
	db := fixtureDB(t)
	now := time.Date(2026, 1, 7, 12, 0, 0, 0, time.UTC)
	p, err := (&identity{project: project}).GetPrincipalForEmail(t.Context(), email)
	require.NoError(t, err)
	return db, tools{repository.NewInspection(db), func() time.Time { return now }}, context.WithValue(t.Context(), auth.CtxPrincipalKey, p), now
}

func TestHealthAndInventory(t *testing.T) {
	db, service, ctx, now := scenario(t)
	old := now.Add(-26 * time.Hour)
	recurring := backupFixture(old)
	active := jobFixture(recurring, "orders", repository.FinishedQuotaError, old)
	done := jobFixture(recurring, "customers", repository.FinishedOk, now.Add(-time.Hour))
	stale := jobFixture(recurring, "orders", repository.FinishedOk, old.Add(-time.Hour))
	recentUpdate := jobFixture(recurring, "customers", repository.Scheduled, old)
	recentUpdate.UpdatedTimestamp = now.Add(-30 * time.Minute)
	mirror := backupFixture(now)
	mirror.Strategy = repository.Mirror
	mirror.Table = []string{"unchanged"}
	idle := jobFixture(mirror, "unchanged", repository.FinishedOk, old)
	paused := backupFixture(old)
	paused.Status = repository.Paused
	oneshot := backupFixture(old)
	oneshot.Status, oneshot.FrequencyInHours = repository.Finished, 0
	bad := jobFixture(oneshot, "customers", repository.Error, now.Add(-10*time.Hour))
	missing := backupFixture(old)
	missing.Status = repository.BackupSourceDeleted
	unrun := backupFixture(old)
	unrun.LastScheduledTime = time.Time{}
	unrun.Status = repository.NotStarted
	unrun.Table = nil
	insert(t, db, &recurring, &active, &done, &stale, &recentUpdate, &mirror, &idle, &paused, &oneshot, &bad, &missing, &unrun)

	args := healthInput{projectInput: projectInput{project}}
	report, err := service.health(ctx, args)
	require.NoError(t, err)
	require.Equal(t, 6, report.Totals.TotalBackups)
	require.Equal(t, 2, report.Totals.OverdueBackups)
	require.Equal(t, 2, report.Totals.UnresolvedSources)
	require.Equal(t, 1, report.Totals.FailedJobs)
	require.Equal(t, 1, report.Totals.AtRiskSources)
	require.Equal(t, 6, report.Totals.UnknownSources)
	require.Zero(t, report.Totals.StuckJobs)
	bySource := map[string]repository.SourceHealth{}
	for _, r := range report.Sources {
		bySource[r.BackupID+r.Source] = r
	}
	require.Equal(t, "unresolved", bySource[recurring.ID+"orders"].Failure)
	require.Equal(t, "at_risk", bySource[recurring.ID+"orders"].RPO)
	require.Equal(t, "recent_job", bySource[recurring.ID+"customers"].RPO)
	require.Equal(t, "unknown", bySource[mirror.ID+"unchanged"].RPO)
	require.Equal(t, "scheduled", bySource[mirror.ID+"unchanged"].Schedule)
	require.Equal(t, "paused", bySource[paused.ID+"customers"].Schedule)
	require.Equal(t, "unknown", bySource[paused.ID+"customers"].RPO)
	require.Equal(t, "one_time", bySource[oneshot.ID+"customers"].Schedule)
	require.Equal(t, bad.ID, bySource[oneshot.ID+"customers"].FailureID)
	require.Equal(t, "source_missing", bySource[missing.ID+"orders"].Schedule)
	require.Equal(t, "never_scheduled_overdue", bySource[unrun.ID].Schedule)

	list := listInput{projectInput: projectInput{project}, Size: 2}
	first, err := service.listBackups(ctx, list)
	require.NoError(t, err)
	require.Len(t, first.Backups, 2)
	require.NotEmpty(t, first.Next)
	list.Cursor = first.Next
	second, err := service.listBackups(ctx, list)
	require.NoError(t, err)
	require.Greater(t, second.Backups[0].ID, first.Backups[1].ID)
	list.State = repository.Paused
	_, err = service.listBackups(ctx, list)
	require.ErrorIs(t, err, badPage)
	list.Cursor = ""
	onlyPaused, err := service.listBackups(ctx, list)
	require.NoError(t, err)
	require.Len(t, onlyPaused.Backups, 1)
	require.Equal(t, paused.ID, onlyPaused.Backups[0].ID)
}

func TestRecoveryEligibility(t *testing.T) {
	db, service, ctx, now := scenario(t)
	b := backupFixture(now.Add(-48 * time.Hour))
	early := jobFixture(b, "orders$20260105", repository.FinishedOk, now.Add(-4*time.Hour))
	same := jobFixture(b, early.Source, repository.FinishedOk, early.CreatedTimestamp)
	late := jobFixture(b, early.Source, repository.FinishedOk, now.Add(-2*time.Hour))
	deleted := jobFixture(b, early.Source, repository.FinishedOk, now.Add(-time.Hour))
	deleted.DeletedTimestamp = now.Add(-time.Minute)
	expired := jobFixture(b, early.Source, repository.FinishedOk, now.Add(-7*24*time.Hour))
	quota := jobFixture(b, early.Source, repository.FinishedQuotaError, now.Add(-time.Hour))
	foreignType := jobFixture(b, early.Source, repository.FinishedOk, now.Add(-time.Hour))
	foreignType.Type = repository.CloudStorage
	insert(t, db, &b, &early, &same, &late, &deleted, &expired, &quota, &foreignType)
	input := pointsInput{pointInput: pointInput{backupInput: backupInput{b.ID}, Source: early.Source}, Size: 1}
	first, err := service.listPoints(ctx, input)
	require.NoError(t, err)
	require.Len(t, first.Points, 1)
	require.Equal(t, late.ID, first.Points[0].JobID)
	newest := jobFixture(b, early.Source, repository.FinishedOk, now.Add(-time.Minute))
	insert(t, db, &newest)
	input.Cursor = first.Next
	input.Size = 10
	next, err := service.listPoints(ctx, input)
	require.NoError(t, err)
	require.Len(t, next.Points, 2)
	require.True(t, next.Points[0].Ambiguous)
	require.True(t, next.Points[1].Ambiguous)
	require.Empty(t, next.Next)
	plan := planInput{pointInput: input.pointInput, JobID: late.ID, Destination: destination{Project: project, Dataset: "rehearsal", Table: "orders"}}
	pinned, err := service.plan(ctx, plan)
	require.NoError(t, err)
	require.Equal(t, late.ID, pinned.Evidence.JobID)
	plan.Before = utc(late.CreatedTimestamp)
	_, err = service.plan(ctx, plan)
	require.ErrorIs(t, err, noPoint)
	plan.Before = ""
	for _, id := range []string{deleted.ID, expired.ID, quota.ID, early.ID, same.ID, foreignType.ID} {
		plan.JobID = id
		_, err = service.plan(ctx, plan)
		require.ErrorIs(t, err, noPoint)
	}
	plan.JobID = late.ID
	plan.Source = "orders$20260106"
	_, err = service.plan(ctx, plan)
	require.ErrorIs(t, err, noPoint)
	plan.Source = early.Source
	_, err = db.Exec("UPDATE jobs SET audit_deleted_timestamp = ? WHERE id = ?", now, late.ID)
	require.NoError(t, err)
	_, err = service.plan(ctx, plan)
	require.ErrorIs(t, err, noPoint)
}

func TestMirrorBoundaryAndNativePath(t *testing.T) {
	db, service, ctx, now := scenario(t)
	b := backupFixture(now.Add(-10 * time.Hour))
	b.Strategy = repository.Mirror
	early := jobFixture(b, "orders", repository.FinishedOk, now.Add(-3*time.Hour))
	meta := repository.SourceMetadata{ID: 1, BackupID: b.ID, Source: early.Source, Operation: "Add", CreatedTimestamp: early.CreatedTimestamp}
	link := repository.SourceMetadataJob{SourceMetadataID: 1, JobId: early.ID}
	remove := repository.SourceMetadata{ID: -1, BackupID: b.ID, Source: early.Source, Operation: "Delete", CreatedTimestamp: now.Add(-time.Hour)}
	noLink := jobFixture(b, "orders", repository.FinishedOk, now.Add(-time.Minute))
	insert(t, db, &b, &early, &meta, &link, &remove, &noLink)
	plan := planInput{pointInput: pointInput{backupInput{b.ID}, "orders", ""}, JobID: early.ID, Destination: destination{Project: project, Dataset: "rehearsal", Table: "orders"}}
	_, err := service.plan(ctx, plan)
	require.ErrorIs(t, err, noPoint)
	plan.Before = utc(now.Add(-2 * time.Hour))
	_, err = service.plan(ctx, plan)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE source_metadata SET audit_deleted_timestamp = ? WHERE id = 1", now)
	require.NoError(t, err)
	_, err = service.plan(ctx, plan)
	require.ErrorIs(t, err, noPoint)
	plan.Before = ""
	plan.JobID = noLink.ID
	_, err = service.plan(ctx, plan)
	require.ErrorIs(t, err, noPoint)

	native := backupFixture(now.Add(-24 * time.Hour))
	native.UseNativeTableSnapshots = true
	native.Sink = ""
	native.Status = repository.BackupSourceDeleted
	job := jobFixture(native, "orders", repository.FinishedOk, now.Add(-time.Hour))
	insert(t, db, &native, &job)
	plan.BackupID = native.ID
	plan.JobID = job.ID
	p, err := service.plan(ctx, plan)
	require.NoError(t, err)
	expectedDataset := repository.BuildSnapshotDatasetName(native.Dataset, native.ID)
	require.Equal(t, native.TargetProject+"."+expectedDataset+"."+repository.BuildSnapshotTableName("orders", job.ID), p.Artifact)
	require.Equal(t, "restore_native_snapshot", p.Method)
	require.Contains(t, fmt.Sprint(p.Warnings), "original source is marked deleted")
	plan.Destination.Project = native.TargetProject
	plan.Destination.Dataset = expectedDataset
	_, err = service.plan(ctx, plan)
	require.ErrorIs(t, err, isolate)
}

func TestCloudStorageCurrentCopy(t *testing.T) {
	db, service, ctx, now := scenario(t)
	b := backupFixture(now.Add(-time.Hour))
	b.Type = repository.CloudStorage
	b.BackupOptions = repository.BackupOptions{CloudStorageOptions: repository.CloudStorageOptions{
		Bucket: "customer-uploads", IncludePath: []string{"invoices/"}, ExcludePath: []string{"invoices/private/"}}}
	j := jobFixture(b, b.Bucket, repository.FinishedOk, now.Add(-15*time.Minute))
	insert(t, db, &b, &j)
	plan := planInput{pointInput: pointInput{backupInput{b.ID}, b.Bucket, ""}, Prefix: "invoices/", Destination: destination{Bucket: "rehearsal-customer-uploads"}}
	list, err := service.listPoints(ctx, pointsInput{pointInput: plan.pointInput})
	require.NoError(t, err)
	require.Empty(t, list.Points)
	require.Contains(t, list.Warnings, transferWarning)
	report, err := service.health(ctx, healthInput{projectInput: projectInput{project}})
	require.NoError(t, err)
	require.Contains(t, report.Warnings, transferWarning)
	require.Equal(t, 1, report.Totals.UnknownSources)
	result, err := service.plan(ctx, plan)
	require.NoError(t, err)
	require.Equal(t, "copy_current_objects", result.Method)
	require.Equal(t, "gs://"+b.Sink+"/invoices/", result.Artifact)
	require.ElementsMatch(t, []string{b.GetTrashcanPath() + "/", "invoices/private/"}, result.Exclude)
	require.Contains(t, result.Warnings, transferWarning)
	plan.Before = utc(now)
	_, err = service.plan(ctx, plan)
	require.ErrorIs(t, err, currentOnly)
	plan.Before = ""
	plan.JobID = j.ID
	_, err = service.plan(ctx, plan)
	require.ErrorIs(t, err, currentOnly)
	plan.JobID = ""
	for _, prefix := range []string{"", "invoices/private/", "invoices/../", "invoices/*/", "uncovered/", b.GetTrashcanPath() + "/"} {
		plan.Prefix = prefix
		_, err = service.plan(ctx, plan)
		require.Error(t, err, prefix)
	}
	plan.Prefix = "invoices/"
	for _, target := range []string{b.Bucket, b.Sink, "oops/bucket", "x;bad", "192.0.2.1"} {
		plan.Destination.Bucket = target
		_, err = service.plan(ctx, plan)
		require.Error(t, err, target)
	}
	for _, status := range []repository.BackupStatus{repository.ToDelete, repository.BackupDeleted} {
		_, err = db.Exec("UPDATE backups SET status = ? WHERE id = ?", status, b.ID)
		require.NoError(t, err)
		_, err = service.plan(ctx, plan)
		require.ErrorIs(t, err, noPoint)
	}
}

func TestRejectInvalidInputsBeforeRead(t *testing.T) {
	s := tools{func(context.Context, func(repository.Inspection) error) error {
		t.Fatal("unexpected database read")
		return nil
	}, time.Now}
	p := &model.Principal{User: model.User{Email: email}, RoleBindings: []model.ProjectRoleBinding{{Project: project, Role: model.Viewer}}}
	ctx := context.WithValue(t.Context(), auth.CtxPrincipalKey, p)
	id := backupInput{uuid.NewString()}
	for _, in := range []detailInput{{backupInput: id, Page: -1}, {backupInput: id, Size: 101}, {backupInput: id, Statuses: []repository.JobStatus{"typo"}}, {backupInput: backupInput{"xx"}}} {
		_, err := s.getBackup(ctx, in)
		require.Error(t, err)
	}
	_, err := s.listBackups(ctx, listInput{projectInput: projectInput{"other-project"}})
	require.ErrorIs(t, err, unavailable)
	_, err = s.health(ctx, healthInput{projectInput: projectInput{project}, Since: "not-a-date"})
	require.ErrorIs(t, err, badTime)
	_, err = s.health(ctx, healthInput{projectInput: projectInput{project}, Cursor: "bad"})
	require.ErrorIs(t, err, badPage)
}
