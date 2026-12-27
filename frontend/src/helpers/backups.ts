import { ApiError, type Backup, BackupStatus, BackupStrategy, BackupType } from "@/models/api";
import type { Tone } from "@company/ui";

export const statusLabels: Record<BackupStatus, string> = {
  [BackupStatus.NOT_STARTED]: "Not started",
  [BackupStatus.PREPARED]: "Prepared",
  [BackupStatus.RUNNING]: "Running",
  [BackupStatus.FINISHED]: "Finished",
  [BackupStatus.PAUSED]: "Paused",
  [BackupStatus.TO_DELETE]: "Pending deletion",
  [BackupStatus.BACKUP_DELETED]: "Deleted",
  [BackupStatus.BACKUP_SOURCE_DELETED]: "Source deleted",
};

export const statusTones: Partial<Record<BackupStatus, Tone>> = {
  [BackupStatus.RUNNING]: "success",
  [BackupStatus.FINISHED]: "info",
  [BackupStatus.PAUSED]: "warning",
  [BackupStatus.TO_DELETE]: "danger",
  [BackupStatus.BACKUP_SOURCE_DELETED]: "danger",
};

export function isDeleted(backup: Backup) {
  return backup.status === BackupStatus.BACKUP_DELETED || backup.status === BackupStatus.BACKUP_SOURCE_DELETED;
}

export function isActive(backup: Backup) {
  return backup.status === BackupStatus.RUNNING || backup.status === BackupStatus.NOT_STARTED;
}

export function sourceName(backup: Backup) {
  return backup.type === BackupType.BIG_QUERY ? backup.bigquery_options?.dataset : backup.gcs_options?.bucket;
}

export function backupSchedule(backup: Backup) {
  if (!backup.strategy) return "—";
  if (backup.strategy === BackupStrategy.MIRROR) return "Hourly";
  const hours = backup.snapshot_options?.frequency_in_hours;
  if (backup.strategy === BackupStrategy.ONESHOT || !hours) return "Once";
  return hours === 1 ? "Hourly" : `Every ${hours} h`;
}

const dateTime = new Intl.DateTimeFormat("en-US", { dateStyle: "medium", timeStyle: "medium" });

export function formatDays(value: number) {
  return `${value} ${value === 1 ? "day" : "days"}`;
}

export function formatBackupTime(value?: string) {
  if (!value) return "—";
  const timestamp = Date.parse(value);
  return Number.isNaN(timestamp) ? value : dateTime.format(timestamp);
}

export function backupError(error: unknown, fallback: string) {
  if (!(error instanceof ApiError)) return fallback;
  const reason = error.body?.error?.message;
  return typeof reason === "string" && reason ? reason : `${fallback} (HTTP ${error.status})`;
}

export function cloudStorageLink(project = "", bucket = "") {
  return `https://console.cloud.google.com/storage/browser/${encodeURIComponent(bucket)}?project=${encodeURIComponent(project)}`;
}

export function bigqueryLink(project = "", dataset = "", table?: string) {
  const params = new URLSearchParams({ project, p: project, d: dataset, page: table ? "table" : "dataset" });
  if (table) params.set("t", table);
  return `https://console.cloud.google.com/bigquery?${params}`;
}

export function projectLink(project = "") {
  return `https://console.cloud.google.com/welcome?project=${encodeURIComponent(project)}`;
}
