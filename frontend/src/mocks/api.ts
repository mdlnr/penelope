import {
  canDeleteBackup,
  canResumeBackup,
  canScheduleCleanup,
  isActive,
  isReadOnly,
  nativeDatasetName,
  supportsTrashcan,
} from "@/helpers/backups";
import { canRecover } from "@/helpers/jobs";
import {
  type Backup,
  BackupStatus,
  BackupType,
  type CreateRequest,
  HealthIndicator,
  type Job,
  Role,
  TrashcanCleanupStatus,
  type UpdateRequest,
  type UpdateResponse,
  type UserResponse,
} from "@/models/api";

import { newBackup, projects, sampleBackups, sampleChecks, sampleCosts, sampleJobs } from "./data";
import { sampleHealth } from "./health";

function error(code: number, message: string) {
  return Response.json({ error: { code, message } }, { status: code });
}

function update(backup: Backup, patch: UpdateRequest) {
  backup.updated = new Date().toISOString();
  if (patch.status) backup.status = patch.status;
  backup.description = patch.description ?? backup.description;
  backup.recovery_point_objective = patch.recovery_point_objective ?? backup.recovery_point_objective;
  backup.recovery_time_objective = patch.recovery_time_objective ?? backup.recovery_time_objective;
  const {
    target,
    snapshot_options: snapshot,
    mirror_options: mirror,
    gcs_options: gcs,
    bigquery_options: query,
  } = backup;
  if (target) target.archive_ttm = patch.archive_ttm ?? target.archive_ttm;
  if (snapshot) {
    snapshot.lifetime_in_days = patch.snapshot_ttl ?? snapshot.lifetime_in_days;
    snapshot.frequency_in_hours =
      patch.snapshot_frequency_in_hours ?? patch.snapshot_frequency ?? snapshot.frequency_in_hours;
  }
  if (mirror) mirror.lifetime_in_days = patch.mirror_ttl ?? mirror.lifetime_in_days;
  if (gcs) {
    gcs.include_prefixes = patch.include_path ?? gcs.include_prefixes;
    gcs.exclude_prefixes = patch.exclude_path ?? gcs.exclude_prefixes;
  }
  if (query) {
    query.table = patch.table ?? query.table;
    query.excluded_tables = patch.excluded_tables ?? query.excluded_tables;
  }
}

function details(backup: Backup, jobs: Job[], params: URLSearchParams): Backup {
  const statuses = params.get("job_statuses")?.split(",");
  const filtered = statuses ? jobs.filter((job) => job.status && statuses.includes(job.status)) : jobs;
  const size = Number(params.get("size")) || 100;
  const start = Number(params.get("page")) * size;
  return {
    ...backup,
    jobs: filtered.slice(start, start + size),
    jobs_total: jobs.length,
    recoverable_jobs_total: jobs.filter((job) => canRecover(job, backup.id)).length,
  };
}

// Sample history is newest first. Show one example per table at the chosen cutoff.
// Comment every line so that copied demo output cannot start a real restore.
function recovery(backup: Backup, jobs: Job[], jobId: string | null) {
  const successful = jobs.filter((job) => canRecover(job, backup.id));
  const start = jobId ? successful.findIndex((job) => job.id === jobId) : 0;
  if (start < 0) return error(400, "Choose a successful job");
  const tables = new Set<string>();
  const dataset = backup.bigquery_options?.dataset;
  const actions = successful.slice(start).flatMap(({ id, source }) => {
    if (!dataset || !id || !source || tables.has(source)) return [];
    tables.add(source);
    const snapshot = `snapshot_${id.replaceAll("-", "_")}_${source}`;
    const command = backup.bigquery_options?.use_native_table_snapshots
      ? `bq cp --restore --project_id "${backup.project}" "${backup.sink_project}:${nativeDatasetName(backup)}.${snapshot}" "${backup.project}:${dataset}.${source}"`
      : `bq --location=EU load --project_id "${backup.project}" --source_format=AVRO "${dataset}.${source}" "gs://${backup.sink}/dataset/${dataset}/table/${source}/${id}-*.avro"`;
    const intro = tables.size === 1 ? `# Demo only — recovery for ${backup.id} through ${id}\n` : "";
    return [{ type: "bq", action: intro + "# " + command.replace(/[\r\n]/g, " ") }];
  });
  return Response.json({ backup_id: backup.id, actions });
}

type MockOptions = { scenario?: string | null; delay?: number };

// Each tab or test gets its own state. Only the API is mocked, so Vite can still fetch modules.
export function createMockFetch({ scenario, delay = 0 }: MockOptions = {}): typeof fetch {
  const originalFetch = globalThis.fetch;
  const backups = scenario === "empty" ? [] : sampleBackups(Date.now(), scenario === "large");
  const catalog = structuredClone(projects);
  for (const row of backups) {
    const project = catalog[row.project];
    const dataset = row.bigquery_options?.dataset;
    const bucket = row.gcs_options?.bucket;
    if (dataset && !project.datasets.includes(dataset)) project.datasets.push(dataset);
    if (bucket && !project.buckets.includes(bucket)) project.buckets.push(bucket);
  }
  const histories = new Map(
    backups.map((backup, i) => [backup.id, sampleJobs(backup, scenario === "large" && i === 0)]),
  );
  let nextId = backups.length + 1;
  let failHealth = scenario === "health-error";
  let failList = scenario === "error";
  let failEstimate = scenario === "cost-error";
  let failChecks = scenario === "checks-error";

  return async (input, init) => {
    const url = new URL(input instanceof Request ? input.url : input, "http://localhost");
    if (url.pathname !== "/api" && !url.pathname.startsWith("/api/")) return originalFetch(input, init);

    // jsdom's AbortSignal and Node's Request come from different implementations.
    const { signal, ...options } = init ?? {};
    const request = new Request(input instanceof Request ? input : url, options);
    if (delay) await new Promise((resolve) => setTimeout(resolve, delay));
    (signal ?? request.signal).throwIfAborted();
    const { method } = request;
    const path = url.pathname.slice(4);
    const params = url.searchParams;

    if (method === "GET" && path === "/users/me") {
      return Response.json({
        User: { Email: "demo@example.com" },
        RoleBindings: Object.keys(projects).map((Project) => ({ Project, Role: Role.OWNER })),
      } satisfies UserResponse);
    }

    if (method === "GET" && path === "/backups/health") {
      if (failHealth) {
        failHealth = false;
        return error(503, "Simulated health report outage.");
      }
      const project = params.get("project");
      if (project && !Object.hasOwn(projects, project)) return error(403, "Project access denied");
      const indicator = params.get("indicator") as HealthIndicator | null;
      const size = Number(params.get("size") ?? 25);
      const page = Number(params.get("page") ?? 0);
      if (
        (indicator && !Object.values(HealthIndicator).includes(indicator)) ||
        !Number.isInteger(size) ||
        size < 1 ||
        size > 100 ||
        !Number.isInteger(page) ||
        page < 0 ||
        page * size > 1_000_000
      ) {
        return error(400, "Invalid health query");
      }
      const scope = backups.filter((row) => !project || row.project === project);
      return Response.json(sampleHealth(scope, histories, indicator || undefined, page, size));
    }

    if (path === "/backups") {
      if (method === "GET") {
        if (failList) {
          failList = false;
          return error(503, "Simulated outage. Retry to load backups.");
        }
        const project = params.get("project");
        return Response.json({ backups: project ? backups.filter((row) => row.project === project) : backups });
      }
      if (method === "POST") {
        const body: CreateRequest = await request.json();
        const { project, type, strategy } = body;
        const source = type === BackupType.BIG_QUERY ? body.bigquery_options?.dataset : body.gcs_options?.bucket;
        if (!project || !Object.hasOwn(projects, project) || !type || !strategy || !source) {
          return error(400, "Choose a sample project, source and strategy.");
        }
        const backup = newBackup({ ...body, project }, `demo-${nextId++}`, new Date().toISOString());
        backups.unshift(backup);
        return Response.json(backup, { status: 201 });
      }
      if (method === "PATCH") {
        const patch: UpdateRequest = await request.json();
        if (!patch.backup_id) return error(400, "Missing backup_id");
        const backup = backups.find((item) => item.id === patch.backup_id);
        if (!backup) return error(404, "Backup not found");
        const { status, snapshot_frequency: legacy, snapshot_frequency_in_hours: hours } = patch;
        if (
          status &&
          status !== backup.status &&
          !(status === BackupStatus.PAUSED && isActive(backup)) &&
          !(status === BackupStatus.NOT_STARTED && canResumeBackup(backup)) &&
          !(status === BackupStatus.TO_DELETE && canDeleteBackup(backup))
        ) {
          return error(400, "Backup status update not allowed");
        }
        if (legacy != null && hours != null && legacy !== hours) return error(400, "Conflicting snapshot frequencies");
        const frequency = hours ?? legacy;
        const previous = backup.snapshot_options?.frequency_in_hours;
        if (frequency != null && frequency !== previous && (!previous || frequency <= 0)) {
          return error(400, "Only scheduled snapshot intervals can change");
        }
        if (isReadOnly(backup)) {
          if (status !== backup.status) return error(400, "Backup is read-only");
        } else {
          update(backup, patch);
        }
        return Response.json({
          backup_id: backup.id,
          status: backup.status!,
          created: backup.created,
          updated: backup.updated,
          deleted: backup.deleted,
        } satisfies UpdateResponse);
      }
    }

    if (method === "POST" && path === "/backups/calculate") {
      if (failEstimate) {
        failEstimate = false;
        return error(503, "Simulated billing outage. Retry the estimate.");
      }
      const body: CreateRequest = await request.json();
      if (body.bigquery_options?.use_native_table_snapshots) {
        return Response.json({ costs: [], unavailable_reason: "Native BigQuery snapshot costs are unavailable." });
      }
      return Response.json({ costs: sampleCosts(body) });
    }
    if (method === "POST" && path === "/backups/compliance") {
      if (failChecks) {
        failChecks = false;
        return error(503, "Simulated policy service outage. Retry the checks.");
      }
      return Response.json({ checks: sampleChecks(await request.json()) });
    }

    const [, resource, id, ...suffix] = path.split("/");
    if (method === "GET" && id && !suffix.length) {
      if (path === "/config/regions") return Response.json({ regions: ["EU", "EUROPE-WEST3", "EUROPE-WEST1"] });
      if (path === "/config/storage_classes") {
        return Response.json({ storage_classes: ["REGIONAL", "NEARLINE", "COLDLINE", "ARCHIVE"] });
      }
      if (Object.hasOwn(projects, id)) {
        const { datasets, buckets, ...source_project } = catalog[id];
        if (resource === "datasets") return Response.json({ datasets });
        if (resource === "buckets") return Response.json({ buckets });
        if (resource === "sourceProject") return Response.json({ source_project });
      }
      const backup = backups.find((item) => item.id === id);
      if (backup) {
        const jobs = histories.get(id) ?? [];
        if (resource === "backups") return Response.json(details(backup, jobs, params));
        if (resource === "restore") return recovery(backup, jobs, params.get("jobIDForTimestamp"));
      }
    }
    if (method === "POST" && path === `/trashcans/${id}/clean_up`) {
      const backup = backups.find((item) => item.id === id);
      if (!backup) return error(404, "Backup not found");
      if (!supportsTrashcan(backup)) return error(400, "Cleanup requires a Cloud Storage mirror");
      if (!canScheduleCleanup(backup)) return error(409, "Cleanup is already scheduled");
      backup.trashcan_cleanup_status = TrashcanCleanupStatus.SCHEDULED;
      backup.trashcan_cleanup_last_scheduled_time = new Date().toISOString();
      return new Response(null, { status: 204 });
    }
    return error(404, `Unknown mock request: ${method} ${path}`);
  };
}
