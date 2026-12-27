import { strategyLabels } from "@/helpers/backupForm";
import { backupSchedule, formatBackupTime, isActive, isOneTime, sourceName, statusLabels } from "@/helpers/backups";
import { locale, t } from "@/i18n";
import { type Backup, BackupStatus, BackupStrategy, BackupType } from "@/models/api";

export const sourceLabels = {
  [BackupType.BIG_QUERY]: "BigQuery",
  [BackupType.CLOUD_STORAGE]: "Cloud Storage",
};

export function selectable(row: Backup) {
  return !!row.id && (isActive(row) || row.status === BackupStatus.PAUSED || row.status === BackupStatus.FINISHED);
}

export function strategyName(row: Backup) {
  if (row.strategy === BackupStrategy.MIRROR) return t("backup.mirror");
  return row.strategy === BackupStrategy.SNAPSHOT || row.strategy === BackupStrategy.ONESHOT
    ? t("backup.snapshot")
    : row.strategy || "—";
}

export function destinationName(row: Backup) {
  return row.bigquery_options?.use_native_table_snapshots ? t("backup.native") : row.sink;
}

// Include identifiers and fields available in Details, regardless of which columns fit on screen.
export function backupSearchText(row: Backup) {
  const { bigquery_options: query, gcs_options: storage, target, type, status } = row;
  const strategy = isOneTime(row) ? BackupStrategy.ONESHOT : row.strategy;
  return [
    row.id,
    row.description,
    row.project,
    row.data_owner,
    row.data_availability_class,
    type,
    type && sourceLabels[type],
    sourceName(row),
    query?.table?.join(" "),
    query?.excluded_tables?.join(" "),
    storage?.include_prefixes?.join(" "),
    storage?.exclude_prefixes?.join(" "),
    status,
    status && statusLabels.value[status],
    strategy,
    strategy && strategyLabels.value[strategy],
    strategyName(row),
    backupSchedule(row),
    destinationName(row),
    row.sink,
    row.sink_project,
    target?.storage_class,
    target?.region,
    target?.dual_region,
    row.recovery_point_objective && "RPO " + row.recovery_point_objective + " h",
    row.recovery_time_objective && "RTO " + row.recovery_time_objective + " min",
    row.created,
    row.created && formatBackupTime(row.created),
  ]
    .filter(Boolean)
    .join(" ")
    .toLocaleLowerCase(locale.value);
}

export type BackupListFilters = {
  search: string;
  project?: string;
  status?: string;
  source?: string;
};
