import { createMockFetch } from "@/mocks/api";
import {
  BackupStatus,
  BackupStrategy,
  BackupType,
  DefaultService,
  HealthIndicator,
  JobStatus,
  Role,
  TrashcanCleanupStatus,
} from "@/models/api";
import { afterEach, expect, it, vi } from "vitest";

afterEach(() => vi.unstubAllGlobals());

it("keeps the large scenario's sources available to the dialogs and isolated from other sessions", async () => {
  vi.stubGlobal("fetch", createMockFetch({ scenario: "large" }));
  const { backups } = await DefaultService.getBackups();
  expect(new Set(backups?.map((row) => row.id)).size).toBe(60);
  expect((await DefaultService.getDatasets("demo-analytics")).datasets).toContain("orders_production");
  expect((await DefaultService.getBuckets("demo-platform")).buckets).toContain("media-archive-production");
  vi.stubGlobal("fetch", createMockFetch());
  expect((await DefaultService.getDatasets("demo-analytics")).datasets).not.toContain("orders_production");
  expect((await DefaultService.getBackups()).backups).toHaveLength(12);
});

it("creates and edits a backup from the available project settings without sharing state across sessions", async () => {
  vi.stubGlobal("fetch", createMockFetch({ scenario: "empty" }));
  const { RoleBindings, User } = await DefaultService.getUsersMe();
  expect(User?.Email).toBe("demo@example.com");
  const project = RoleBindings!.find((binding) => binding.Role === Role.OWNER)!.Project!;
  const { source_project } = await DefaultService.getSourceProject(project);
  const { regions } = await DefaultService.getConfigRegions();
  const { storage_classes } = await DefaultService.getConfigStorageClasses();
  const { buckets } = await DefaultService.getBuckets(project);
  const bucket = buckets![0];
  const request = {
    project,
    type: BackupType.CLOUD_STORAGE,
    strategy: BackupStrategy.MIRROR,
    target: { region: regions![0], storage_class: storage_classes![0] },
    mirror_options: { lifetime_in_days: 14 },
    gcs_options: { bucket },
    recovery_point_objective: 1,
    recovery_time_objective: 60,
  };
  expect((await DefaultService.postBackupsCalculate(request)).costs).toHaveLength(12);
  expect((await DefaultService.postBackupsCompliance(request)).checks?.[0].passed).toBe(true);
  expect((await DefaultService.getBackups()).backups).toEqual([]);
  const created = await DefaultService.postBackups(request);
  expect(created).toMatchObject({
    ...request,
    data_owner: source_project!.data_owner,
    data_availability_class: source_project!.availability_class,
    status: BackupStatus.NOT_STARTED,
  });
  await DefaultService.patchBackups({
    backup_id: created.id!,
    description: "Updated",
    mirror_ttl: 0,
    include_path: ["reports/"],
    archive_ttm: 30,
  });
  await DefaultService.patchBackups({ backup_id: created.id!, status: BackupStatus.PAUSED });
  expect((await DefaultService.getBackups(project)).backups).toMatchObject([
    {
      id: created.id,
      description: "Updated",
      status: BackupStatus.PAUSED,
      gcs_options: { bucket, include_prefixes: ["reports/"] },
      mirror_options: { lifetime_in_days: 0 },
      target: { ...request.target, archive_ttm: 30 },
    },
  ]);
  expect((await DefaultService.getSingleBackup(created.id!)).jobs_total).toBe(0);
  vi.stubGlobal("fetch", createMockFetch({ scenario: "empty" }));
  expect((await DefaultService.getBackups()).backups).toEqual([]);
});

it("preserves native snapshots and schedules trashcan cleanup on the selected backup", async () => {
  vi.stubGlobal("fetch", createMockFetch());
  const { backups } = await DefaultService.getBackups("demo-analytics");
  expect(backups!.every((row) => row.project === "demo-analytics")).toBe(true);
  const native = backups!.find((row) => row.bigquery_options?.use_native_table_snapshots)!;
  expect((await DefaultService.getDatasets(native.project!)).datasets).toContain(native.bigquery_options!.dataset);
  await DefaultService.patchBackups({
    backup_id: native.id!,
    snapshot_ttl: 7,
    snapshot_frequency_in_hours: 6,
    table: ["orders"],
  });
  const edited = await DefaultService.getSingleBackup(native.id!);
  expect(edited.bigquery_options).toEqual({ ...native.bigquery_options, table: ["orders"] });
  expect(edited.snapshot_options).toMatchObject({ lifetime_in_days: 7, frequency_in_hours: 6 });
  expect(edited.target).toBeUndefined();
  await expect(DefaultService.postTrashcansCleanUp(native.id!)).rejects.toMatchObject({ status: 400 });
  const storage = (await DefaultService.getBackups()).backups!.find(
    (row) => row.gcs_options && row.strategy === BackupStrategy.MIRROR,
  )!;
  await DefaultService.postTrashcansCleanUp(storage.id!);
  await expect(DefaultService.postTrashcansCleanUp(storage.id!)).rejects.toMatchObject({ status: 409 });
  expect((await DefaultService.getSingleBackup(storage.id!)).trashcan_cleanup_status).toBe(
    TrashcanCleanupStatus.SCHEDULED,
  );
});

it("filters successful jobs before pagination and restores only a valid recovery point", async () => {
  vi.stubGlobal("fetch", createMockFetch());
  const id = "demo-1";
  const { jobs, jobs_total, recoverable_jobs_total } = await DefaultService.getSingleBackup(id);
  const successful = jobs!.filter((job) => job.status === JobStatus.FINISHED_OK);
  expect(jobs_total).toBeGreaterThan(successful.length);
  expect(recoverable_jobs_total).toBe(successful.length);
  expect(successful.length).toBeGreaterThan(10);
  const page = await DefaultService.getSingleBackup(id, 10, 1, JobStatus.FINISHED_OK);
  expect(page.jobs).toEqual(successful.slice(10, 20));
  const jobId = page.jobs![0].id!;
  expect((await DefaultService.getRestore(id, jobId)).actions?.[0].action).toContain(jobId);
  const failed = jobs!.find((job) => job.status === JobStatus.FINISHED_ERROR)!;
  await expect(DefaultService.getRestore(id, failed.id)).rejects.toMatchObject({ status: 400 });
});

it("previews only the most recent successful version of each table at the chosen cutoff", async () => {
  vi.stubGlobal("fetch", createMockFetch());
  const actions = async (id: string, job?: string) =>
    (await DefaultService.getRestore(id, job)).actions!.map(({ action }) => action!);
  const commands = await actions("demo-1", "demo-1-job-4");
  expect(commands).toHaveLength(2);
  expect(commands[0]).toContain("completed_orders/demo-1-job-4-*.avro");
  expect(commands[1]).toContain("open_orders/demo-1-job-5-*.avro");
  expect(await actions("demo-1", "demo-1-job-15")).toHaveLength(1);
  await expect(actions("demo-1", "demo-3-job-1")).rejects.toMatchObject({ status: 400 });
  const native = await actions("demo-3");
  expect(native[0]).toContain("bq cp --restore");
  expect(native[0]).toContain("demo-recovery:bkp_inventory_demo_3.snapshot_demo_3_job_1_inventory");
  expect(native[0]).not.toContain("gs://");
  for (const command of [...commands, ...native]) {
    expect(command.split("\n").every((line) => line.startsWith("# "))).toBe(true);
  }
  expect(await actions("demo-9")).toEqual([]);
});

it("allows retry after a simulated error and never forwards unknown API requests", async () => {
  const network = vi.fn();
  vi.stubGlobal("fetch", network);
  vi.stubGlobal("fetch", createMockFetch({ scenario: "error" }));
  await expect(DefaultService.getBackups()).rejects.toMatchObject({ status: 503 });
  expect((await DefaultService.getBackups()).backups?.length).toBeGreaterThan(0);
  await expect(DefaultService.getSingleBackup("missing")).rejects.toMatchObject({ status: 404 });
  expect((await fetch("/api/unknown")).status).toBe(404);
  expect(network).not.toHaveBeenCalled();
  await fetch("/@vite/client");
  expect(network).toHaveBeenCalledOnce();
});

it("does not apply an aborted write during simulated latency", async () => {
  vi.stubGlobal("fetch", createMockFetch({ delay: 1 }));
  const controller = new AbortController();
  const pending = fetch("/api/backups", {
    method: "PATCH",
    body: JSON.stringify({ backup_id: "demo-1", status: BackupStatus.PAUSED }),
    signal: controller.signal,
  });
  controller.abort();
  await expect(pending).rejects.toMatchObject({ name: "AbortError" });
  expect((await DefaultService.getSingleBackup("demo-1")).status).toBe(BackupStatus.RUNNING);
});

it("returns a PATCH receipt, handles the legacy frequency alias, and queues deletion", async () => {
  vi.stubGlobal("fetch", createMockFetch());
  const backup_id = "demo-1";
  await expect(
    DefaultService.patchBackups({ backup_id, snapshot_frequency: 6, snapshot_frequency_in_hours: 3 }),
  ).rejects.toMatchObject({ status: 400 });
  expect((await DefaultService.getSingleBackup(backup_id)).snapshot_options?.frequency_in_hours).toBe(24);
  const receipt = await DefaultService.patchBackups({ backup_id, snapshot_frequency: 6 });
  expect(receipt).toEqual({
    backup_id,
    status: BackupStatus.RUNNING,
    updated: expect.any(String),
    created: expect.any(String),
  });
  expect((await DefaultService.getSingleBackup(backup_id)).snapshot_options?.frequency_in_hours).toBe(6);
  const queued = await DefaultService.patchBackups({ backup_id: "demo-6", status: BackupStatus.TO_DELETE });
  expect(queued.status).toBe(BackupStatus.TO_DELETE);
  await expect(DefaultService.patchBackups({ backup_id: "demo-6", description: "late" })).rejects.toMatchObject({
    status: 400,
  });
});

it("reports scoped health totals before source filtering and paging", async () => {
  vi.stubGlobal("fetch", createMockFetch());
  const all = await DefaultService.getBackupHealth();
  expect(Date.parse(all.as_of) - Date.parse(all.since)).toBe(86400000);
  expect(all.totals).toEqual({
    total_backups: 12,
    total_rows: 13,
    unresolved_sources: 2,
    stuck_jobs: 1,
    overdue_backups: 2,
    failed_jobs_in_window: 7,
    rpo_at_risk_sources: 2,
    rpo_unknown_sources: 5,
  });
  const first = await DefaultService.getBackupHealth("demo-analytics", HealthIndicator.UNRESOLVED_SOURCES, 0, 1);
  const next = await DefaultService.getBackupHealth("demo-analytics", HealthIndicator.UNRESOLVED_SOURCES, 1, 1);
  expect(first.totals.total_backups).toBe(4);
  expect(first.totals).toEqual(next.totals);
  expect(first.matching_rows).toBe(2);
  expect(first.sources).toMatchObject([{ source: "completed_orders", failure: "unresolved", rpo_evidence: "at_risk" }]);
  expect(next.sources).toMatchObject([{ dataset: "warehouse", stuck_count: 1, failed_jobs_in_window: 0 }]);
  const unknown = await DefaultService.getBackupHealth("demo-platform", HealthIndicator.RPO_UNKNOWN_SOURCES);
  expect(unknown.sources).toContainEqual(
    expect.objectContaining({ source: "media-archive", failure: "resolved", rpo_evidence: "unknown" }),
  );
  const filtered = await DefaultService.getBackupHealth("demo-commerce", HealthIndicator.STUCK_JOBS);
  expect(filtered.totals.total_backups).toBe(4);
  expect(filtered.sources).toEqual([]);
  await expect(DefaultService.getBackupHealth("unlisted")).rejects.toMatchObject({ status: 403 });
  await expect(DefaultService.getBackupHealth(undefined, undefined, -1)).rejects.toMatchObject({ status: 400 });
});
