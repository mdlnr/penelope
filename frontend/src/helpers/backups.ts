import { dateTime, t } from "@/i18n";
import { ApiError, type Backup, BackupStatus, BackupStrategy, BackupType, TrashcanCleanupStatus } from "@/models/api";
import type { Tone } from "@company/ui";
import { computed } from "vue";

export const statusLabels = computed<Record<BackupStatus, string>>(() => ({
  [BackupStatus.PROVISIONING]: t("status.Provisioning"),
  [BackupStatus.FAILED]: t("status.Failed"),
  [BackupStatus.INCOMPLETE]: t("status.Incomplete"),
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
  [BackupStatus.FAILED]: "danger",
  [BackupStatus.INCOMPLETE]: "warning",
  [BackupStatus.RUNNING]: "success",
  [BackupStatus.FINISHED]: "info",
  [BackupStatus.PAUSED]: "warning",
  [BackupStatus.TO_DELETE]: "danger",
  [BackupStatus.BACKUP_SOURCE_DELETED]: "danger",
};

export function isDeleted(backup: Backup) {
  return backup.status === BackupStatus.BACKUP_DELETED;
}

export function isReadOnly(backup: Backup) {
  return isDeleted(backup) || backup.status === BackupStatus.TO_DELETE;
}

export function isActive(backup: Backup) {
  return (
    backup.status === BackupStatus.PREPARED ||
    backup.status === BackupStatus.RUNNING ||
    backup.status === BackupStatus.NOT_STARTED
  );
}

export function canResumeBackup(backup: Backup) {
  return backup.status === BackupStatus.PAUSED || backup.status === BackupStatus.BACKUP_SOURCE_DELETED;
}

export function canDeleteBackup(backup: Backup) {
  return (
    isActive(backup) ||
    canResumeBackup(backup) ||
    backup.status === BackupStatus.FINISHED ||
    backup.status === BackupStatus.FAILED ||
    backup.status === BackupStatus.INCOMPLETE ||
    backup.status === BackupStatus.PROVISIONING
  );
}

export function supportsTrashcan(backup: Backup) {
  return (
    backup.type === BackupType.CLOUD_STORAGE &&
    backup.strategy === BackupStrategy.MIRROR &&
    !backup.bigquery_options?.use_native_table_snapshots &&
    !!backup.id &&
    !!backup.sink?.trim() &&
    !!backup.sink_project?.trim() &&
    !backup.deleted &&
    backup.status !== BackupStatus.PROVISIONING &&
    backup.status !== BackupStatus.TO_DELETE &&
    !isDeleted(backup)
  );
}

export function canScheduleCleanup(backup: Backup) {
  return (
    supportsTrashcan(backup) &&
    (backup.trashcan_cleanup_status === TrashcanCleanupStatus.NOOP ||
      backup.trashcan_cleanup_status === TrashcanCleanupStatus.ERROR)
  );
}

export function nativeDatasetName(backup: Backup) {
  const name = backup.bigquery_options?.dataset;
  return name && backup.id ? `bkp_${name}_${backup.id.replaceAll("-", "_")}` : undefined;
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
