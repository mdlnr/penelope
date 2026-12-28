import { isOneTime, isReadOnly } from "@/helpers/backups";
import {
  type Backup,
  type BackupHealth,
  BackupStatus,
  BackupStrategy,
  BackupType,
  HealthIndicator,
  HealthSource,
  type Job,
  JobStatus,
} from "@/models/api";

const { schedule, failure, rpo_evidence: rpo } = HealthSource;
const hour = 3600000;
const failed = new Set([JobStatus.ERROR, JobStatus.FINISHED_ERROR, JobStatus.FINISHED_QUOTA_ERROR]);
const queued = new Set([JobStatus.NOT_SCHEDULED, JobStatus.SCHEDULED, JobStatus.PENDING]);
const activity = (job: Job) => Date.parse(job.updated || job.created || "");

function scheduleFor(backup: Backup, last: string | undefined, now: number) {
  switch (backup.status) {
    case BackupStatus.BACKUP_DELETED:
      return schedule.DELETED;
    case BackupStatus.TO_DELETE:
      return schedule.DELETING;
    case BackupStatus.PAUSED:
      return schedule.PAUSED;
    case BackupStatus.BACKUP_SOURCE_DELETED:
      return schedule.SOURCE_MISSING;
  }
  if (isOneTime(backup)) return schedule.ONE_TIME;
  if (!last)
    return Date.parse(backup.created!) < now - hour ? schedule.NEVER_SCHEDULED_OVERDUE : schedule.NEVER_SCHEDULED;
  const interval = backup.strategy === BackupStrategy.MIRROR ? 1 : (backup.snapshot_options?.frequency_in_hours ?? 0);
  return Date.parse(last) < now - (interval + 1) * hour ? schedule.OVERDUE : schedule.SCHEDULED;
}

// Mock history is already ordered newest first. The real report is computed in PostgreSQL.
function sampleSources(backup: Backup, history: Job[], now: number, since: number): HealthSource[] {
  const jobs = isReadOnly(backup) ? [] : history.filter((job) => !job.deleted);
  const last = history[0]?.created;
  const state = scheduleFor(backup, last, now);
  const sources = new Set(jobs.map((job) => job.source!));
  backup.bigquery_options?.table?.forEach((table) => sources.add(table));
  if (backup.gcs_options?.bucket) sources.add(backup.gcs_options.bucket);
  if (!sources.size) sources.add("");
  return [...sources].map((source) => {
    const rows = jobs.filter((job) => job.source === source);
    const success = rows.find((job) => job.status === JobStatus.FINISHED_OK)?.created;
    const failures = rows.filter((job) => failed.has(job.status!));
    const recent = failures.filter((job) => activity(job) >= since);
    const unresolved = failures.length > 0 && (!success || failures[0].created! >= success);
    const issue = unresolved || recent.length ? failures[0] : undefined;
    const stuck = rows.filter((job) => queued.has(job.status!) && activity(job) < now - hour);
    const oldest = stuck.at(-1);
    const target = backup.recovery_point_objective ?? 0;
    const ttl = backup.snapshot_options?.lifetime_in_days ?? 0;
    let evidence = rpo.NOT_APPLICABLE;
    if (target > 0 && !isReadOnly(backup) && !isOneTime(backup)) {
      if (
        backup.type === BackupType.CLOUD_STORAGE ||
        backup.strategy === BackupStrategy.MIRROR ||
        !success ||
        (ttl > 0 && Date.parse(success) <= now - ttl * 24 * hour)
      )
        evidence = rpo.UNKNOWN;
      else evidence = Date.parse(success) < now - target * hour ? rpo.AT_RISK : rpo.RECENT_JOB;
    }
    return {
      project: backup.project!,
      dataset: backup.bigquery_options?.dataset,
      backup_id: backup.id!,
      type: backup.type!,
      strategy: backup.strategy!,
      state: backup.status!,
      source,
      schedule: state,
      last_scheduled: last,
      last_success_job_created_at: success,
      rpo_hours: target,
      rpo_evidence: evidence,
      failure: unresolved ? failure.UNRESOLVED : issue ? failure.RESOLVED : failure.NONE,
      failed_jobs_in_window: recent.length,
      failure_job_id: issue?.id,
      failure_job_created_at: issue?.created,
      failure_status: issue?.status,
      stuck_count: stuck.length,
      oldest_stuck_job_id: oldest?.id,
      stuck_since: oldest?.updated ?? oldest?.created,
    };
  });
}

function overdue(row: HealthSource) {
  return row.schedule === schedule.OVERDUE || row.schedule === schedule.NEVER_SCHEDULED_OVERDUE;
}

function priority(row: HealthSource) {
  if (row.failure === failure.UNRESOLVED || row.stuck_count) return 0;
  if (overdue(row) || row.schedule === schedule.SOURCE_MISSING || row.rpo_evidence === rpo.AT_RISK) return 1;
  return row.failure === failure.RESOLVED ? 2 : 3;
}

export function sampleHealth(
  backups: Backup[],
  histories: Map<string, Job[]>,
  indicator: HealthIndicator | undefined,
  page: number,
  size: number,
): BackupHealth {
  const now = Date.now();
  const since = now - 24 * hour;
  const rows = backups.flatMap((backup) => sampleSources(backup, histories.get(backup.id!) ?? [], now, since));
  const tests: Record<HealthIndicator, (row: HealthSource) => boolean> = {
    unresolved_sources: (row) => row.failure === failure.UNRESOLVED,
    stuck_jobs: (row) => row.stuck_count > 0,
    overdue_backups: overdue,
    failed_jobs_in_window: (row) => row.failed_jobs_in_window > 0,
    rpo_at_risk_sources: (row) => row.rpo_evidence === rpo.AT_RISK,
    rpo_unknown_sources: (row) => row.rpo_evidence === rpo.UNKNOWN,
  };
  const matching = indicator ? rows.filter(tests[indicator]) : rows;
  matching.sort(
    (a, b) => priority(a) - priority(b) || a.backup_id.localeCompare(b.backup_id) || a.source.localeCompare(b.source),
  );
  return {
    as_of: new Date(now).toISOString(),
    since: new Date(since).toISOString(),
    totals: {
      total_backups: backups.length,
      total_rows: rows.length,
      overdue_backups: new Set(rows.filter(overdue).map((row) => row.backup_id)).size,
      unresolved_sources: rows.filter(tests.unresolved_sources).length,
      stuck_jobs: rows.reduce((total, row) => total + row.stuck_count, 0),
      failed_jobs_in_window: rows.reduce((total, row) => total + row.failed_jobs_in_window, 0),
      rpo_at_risk_sources: rows.filter(tests.rpo_at_risk_sources).length,
      rpo_unknown_sources: rows.filter(tests.rpo_unknown_sources).length,
    },
    matching_rows: matching.length,
    sources: matching.slice(page * size, (page + 1) * size),
  };
}
