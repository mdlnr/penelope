import { dateTime, t } from "@/i18n";
import { ApiError, type Backup, BackupStatus, BackupStrategy, BackupType } from "@/models/api";
import type { Tone } from "@company/ui";
import { computed } from "vue";

export const statusLabels = computed<Record<BackupStatus, string>>(() => ({
  [BackupStatus.NOT_STARTED]: t("status.NotStarted"),
  [BackupStatus.PREPARED]: t("status.Prepared"),
  [BackupStatus.RUNNING]: t("status.Running"),
  [BackupStatus.FINISHED]: t("status.Finished"),
  [BackupStatus.PAUSED]: t("status.Paused"),
  [BackupStatus.TO_DELETE]: t("status.ToDelete"),
  [BackupStatus.BACKUP_DELETED]: t("status.BackupDeleted"),
  [BackupStatus.BACKUP_SOURCE_DELETED]: t("status.BackupSourceDeleted"),
}));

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

export function isOneTime(backup: Backup) {
  return (
    backup.strategy === BackupStrategy.ONESHOT ||
    (backup.strategy === BackupStrategy.SNAPSHOT && !backup.snapshot_options?.frequency_in_hours)
  );
}

export function backupSchedule(backup: Backup) {
  if (!backup.strategy) return "—";
  if (backup.strategy === BackupStrategy.MIRROR) return t("backup.hourly");
  const hours = backup.snapshot_options?.frequency_in_hours;
  if (isOneTime(backup)) return t("backup.once");
  return hours === 1 ? t("backup.hourly") : t("backup.everyHours", { hours });
}

export function formatDays(value: number) {
  return t("common.days", value);
}

export function formatBackupTime(value?: string) {
  if (!value) return "—";
  const timestamp = Date.parse(value);
  return Number.isNaN(timestamp) ? value : dateTime.value.format(timestamp);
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
