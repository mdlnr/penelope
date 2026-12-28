import {
  AvailabilityClass,
  type Backup,
  BackupStatus,
  BackupStrategy,
  BackupType,
  type CreateRequest,
  type Job,
  JobStatus,
  type SourceProject,
  TrashcanCleanupStatus,
} from "@/models/api";

type Project = SourceProject & { datasets: string[]; buckets: string[] };
type SampleBackup = Backup & { id: string; project: string; updated: string };

export const projects: Record<string, Project> = {
  "demo-analytics": {
    data_owner: "Data team",
    availability_class: AvailabilityClass.A3,
    datasets: ["orders", "warehouse", "events"],
    buckets: ["audit-logs", "analytics-export"],
  },
  "demo-platform": {
    data_owner: "Platform team",
    availability_class: AvailabilityClass.A2,
    datasets: ["metrics", "usage"],
    buckets: ["media-archive", "reports-daily", "logs"],
  },
  "demo-commerce": {
    data_owner: "Commerce team",
    availability_class: AvailabilityClass.A4,
    datasets: ["inventory", "sales", "products"],
    buckets: ["event-stream", "receipts", "invoices"],
  },
};

export function newBackup(request: CreateRequest & { project: string }, id: string, created: string): SampleBackup {
  const project = projects[request.project];
  const native = request.bigquery_options?.use_native_table_snapshots;
  return {
    ...request,
    id,
    status: BackupStatus.NOT_STARTED,
    created,
    updated: created,
    sink: native ? undefined : `${id}-${request.gcs_options?.bucket ?? request.bigquery_options?.dataset}-backup`,
    sink_project: "demo-recovery",
    data_owner: project.data_owner,
    data_availability_class: project.availability_class,
    trashcan_cleanup_status: TrashcanCleanupStatus.NOOP,
  };
}

const hour = 3_600_000;

// Illustrative EUR prices for a stable source. Each point covers one 30-day month.
export function sampleCosts(request: CreateRequest) {
  const snapshot = request.strategy === BackupStrategy.SNAPSHOT ? request.snapshot_options : undefined;
  const month = 30 * 24;
  const interval = snapshot?.frequency_in_hours || 12 * month;
  const expiry = (snapshot?.lifetime_in_days || 360) * 24;
  return Array.from({ length: 12 }, (_, i) => {
    const start = i * month;
    let copyHours = 0;
    for (let time = start; time < start + month; time++) {
      const created = Math.floor(time / interval) + 1;
      const expired = time < expiry ? 0 : Math.floor((time - expiry) / interval) + 1;
      copyHours += created - expired;
    }
    return {
      name: "Storage",
      currency: "EUR",
      size_in_bytes: 100 * 2 ** 30,
      period: i + 1,
      cost: (0.6 * copyHours) / month,
    };
  });
}

export function sampleChecks(request: CreateRequest) {
  const mirror = request.strategy === BackupStrategy.MIRROR;
  const interval = mirror ? 1 : request.snapshot_options?.frequency_in_hours;
  const schedule = interval === 1 ? "hourly" : `every ${interval} h`;
  const objective = request.recovery_point_objective ?? 24;
  const native = request.bigquery_options?.use_native_table_snapshots;
  const restricted = request.bigquery_options?.dataset !== "orders";
  return [
    {
      field: interval && !mirror ? "snapshot_options.frequency_in_hours" : undefined,
      passed: !interval || interval <= objective,
      description: "Sample schedule check",
      details: interval
        ? `Backups run ${schedule}. The recovery point objective is ${objective} h.`
        : "This backup runs once.",
    },
    {
      field: "request.Project",
      passed: true,
      description: "Separate source and backup projects",
      details: `Data from ${request.project} is backed up in demo-recovery.`,
    },
    {
      field: "request.Target",
      passed: restricted,
      description: "Restricted write access",
      details: restricted
        ? "Only the backup service accounts can write to the destination."
        : "In this sample, an extra account can write to demo-recovery. Review the project’s write permissions.",
    },
    {
      field: "request.Project",
      passed: true,
      description: "Backup encryption",
      details: "The sample backup is encrypted at rest.",
    },
    {
      field: "request.Target",
      passed: true,
      description: "Approved services only",
      details: "The backup project only uses services on the approved list.",
    },
    ...(native
      ? [
          {
            field: "target.region",
            passed: false,
            description: "Separate storage location",
            details: "Native snapshots use the source dataset location.",
          },
        ]
      : []),
  ];
}

export function sampleBackups(now: number, large = false): SampleBackup[] {
  const { RUNNING, PAUSED, FINISHED, NOT_STARTED, TO_DELETE, BACKUP_DELETED, BACKUP_SOURCE_DELETED, PREPARED } =
    BackupStatus;
  const examples = [
    { project: "demo-analytics", dataset: "orders", status: RUNNING, table: ["open_orders", "completed_orders"] },
    { project: "demo-platform", bucket: "media-archive", status: RUNNING, mirror: true },
    { project: "demo-commerce", dataset: "inventory", status: PAUSED, native: true },
    { project: "demo-analytics", bucket: "audit-logs", status: RUNNING },
    { project: "demo-commerce", dataset: "sales", status: FINISHED },
    { project: "demo-commerce", bucket: "event-stream", status: NOT_STARTED },
    { project: "demo-analytics", dataset: "warehouse", status: RUNNING, native: true },
    { project: "demo-platform", bucket: "reports-daily", status: PAUSED, mirror: true },
    { project: "demo-platform", dataset: "metrics", status: PREPARED },
    { project: "demo-commerce", bucket: "receipts", status: TO_DELETE },
    { project: "demo-platform", dataset: "usage", status: BACKUP_SOURCE_DELETED },
    { project: "demo-analytics", bucket: "analytics-export", status: BACKUP_DELETED },
  ];
  const samples = [...examples];
  if (large) {
    for (const suffix of ["production", "staging", "europe-west", "historical-reconciliation-exports"]) {
      for (const example of examples) {
        if (example.dataset) {
          samples.push({ ...example, dataset: example.dataset + "_" + suffix.replaceAll("-", "_") });
        } else if (example.bucket) {
          samples.push({ ...example, bucket: example.bucket + "-" + suffix });
        }
      }
    }
  }
  return samples.map(({ project, dataset, table, bucket, status, native, mirror }, index) => {
    const filteredBucket = bucket?.endsWith("-production");
    const request = {
      project,
      description: `Sample backup for ${dataset ?? bucket}`,
      type: dataset ? BackupType.BIG_QUERY : BackupType.CLOUD_STORAGE,
      bigquery_options: dataset ? { dataset, table, use_native_table_snapshots: native } : undefined,
      gcs_options: bucket
        ? {
            bucket,
            include_prefixes: filteredBucket ? ["reports/", "imports/"] : undefined,
            exclude_prefixes: filteredBucket ? ["imports/staging/"] : undefined,
          }
        : undefined,
      target: native ? undefined : { region: "EU", storage_class: "REGIONAL" },
      recovery_point_objective: mirror ? 1 : 24,
      recovery_time_objective: 60,
      strategy: mirror ? BackupStrategy.MIRROR : BackupStrategy.SNAPSHOT,
      mirror_options: mirror ? { lifetime_in_days: 30 } : undefined,
      snapshot_options: mirror
        ? undefined
        : { frequency_in_hours: status === FINISHED ? 0 : large && index === 0 ? 4 : 24, lifetime_in_days: 30 },
    } satisfies CreateRequest;
    const created = new Date(now - (21 + index) * 24 * hour).toISOString();
    return {
      ...newBackup(request, `demo-${index + 1}`, created),
      status,
      updated: new Date(now - index * hour).toISOString(),
    };
  });
}

export function sampleJobs(backup: SampleBackup, large = false): Job[] {
  if (backup.status === BackupStatus.NOT_STARTED || backup.status === BackupStatus.PREPARED) return [];
  const count = backup.status === BackupStatus.FINISHED ? 1 : large ? 240 : 16;
  const interval = (backup.snapshot_options?.frequency_in_hours || 1) * hour;
  const tables = backup.bigquery_options?.table;
  const sources = tables?.length ? tables : [backup.bigquery_options?.dataset ?? backup.gcs_options?.bucket];
  const states: Partial<Record<number, JobStatus>> = {
    1: JobStatus.FINISHED_ERROR,
    6: JobStatus.FINISHED_QUOTA_ERROR,
    11: JobStatus.ERROR,
    15: JobStatus.JOB_DELETED,
  };
  if (backup.bigquery_options?.dataset === "warehouse") states[0] = JobStatus.PENDING;
  if (large) Object.assign(states, { 0: JobStatus.PENDING, 2: JobStatus.SCHEDULED, 3: JobStatus.NOT_SCHEDULED });
  return Array.from({ length: count }, (_, index) => {
    const status = states[index] ?? (index >= 16 && index % 7 === 5 ? JobStatus.FINISHED_ERROR : JobStatus.FINISHED_OK);
    const source = sources[index % sources.length];
    const created =
      Date.parse(backup.updated) -
      Math.floor(index / sources.length) * interval -
      300000 -
      (index % sources.length) * 15000;
    const updated = created + (30 + ((index * 47) % 235)) * 1000;
    const external = `sample-${backup.id}-${index + 1}`;
    return {
      id: `${backup.id}-job-${index + 1}`,
      backup_id: backup.id,
      foreign_job_id:
        status === JobStatus.NOT_SCHEDULED
          ? undefined
          : index === 4
            ? `${external}-daily-export-${source}-europe-west3-000000000000000042`
            : external,
      status,
      source,
      created: new Date(created).toISOString(),
      updated: new Date(updated).toISOString(),
      deleted: status === JobStatus.JOB_DELETED ? backup.updated : undefined,
    };
  });
}
