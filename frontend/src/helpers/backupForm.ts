import { isOneTime } from "@/helpers/backups";
import { t } from "@/i18n";
import { type Backup, BackupStrategy, BackupType, type CreateRequest, type UpdateRequest } from "@/models/api";
import { computed } from "vue";

export function backupDraft(backup: Backup = {}) {
  const draft = {
    ...backup,
    target: { ...backup.target },
    gcs_options: { ...backup.gcs_options },
    bigquery_options: { ...backup.bigquery_options },
    snapshot_options: { ...backup.snapshot_options },
    mirror_options: { ...backup.mirror_options },
  };
  // The API encodes one-shot backups as snapshots with a zero (often omitted) frequency.
  if (isOneTime(backup)) {
    draft.strategy = BackupStrategy.ONESHOT;
  }
  return draft;
}

export type BackupDraft = ReturnType<typeof backupDraft>;

export const strategyLabels = computed(() => ({
  [BackupStrategy.SNAPSHOT]: t("strategy.snapshot"),
  [BackupStrategy.ONESHOT]: t("strategy.once"),
  [BackupStrategy.MIRROR]: t("strategy.mirror"),
}));

export function allowsNativeSnapshots(draft: BackupDraft) {
  return (
    draft.type === BackupType.BIG_QUERY &&
    (draft.strategy === BackupStrategy.SNAPSHOT || draft.strategy === BackupStrategy.ONESHOT)
  );
}

export function usesNativeSnapshots(draft: BackupDraft) {
  return allowsNativeSnapshots(draft) && !!draft.bigquery_options.use_native_table_snapshots;
}

export function backupFilters(draft: BackupDraft) {
  if (draft.type === BackupType.BIG_QUERY) {
    return { include: draft.bigquery_options.table, exclude: draft.bigquery_options.excluded_tables };
  }
  return { include: draft.gcs_options.include_prefixes, exclude: draft.gcs_options.exclude_prefixes };
}

export function filterConflict(draft: BackupDraft) {
  const { include, exclude } = backupFilters(draft);
  if (!include?.length || !exclude?.length) return;
  // The backend adds a trailing slash to Cloud Storage prefixes before comparing them.
  const normalize = (name: string) =>
    draft.type === BackupType.CLOUD_STORAGE && !name.endsWith("/") ? `${name}/` : name;
  const included = new Set(include.map(normalize));
  return exclude.find((name) => included.has(normalize(name)));
}

export function filterSummary(draft: BackupDraft) {
  const { include, exclude } = backupFilters(draft);
  const scope = include?.length
    ? t("common.includedCount", include.length)
    : draft.type === BackupType.BIG_QUERY
      ? t("common.allTables")
      : t("common.allPaths");
  return exclude?.length ? [scope, t("common.excludedCount", exclude.length)].join(" · ") : scope;
}

export function createPayload(draft: BackupDraft): CreateRequest {
  const native = usesNativeSnapshots(draft);
  const oneshot = draft.strategy === BackupStrategy.ONESHOT;
  return {
    project: draft.project,
    type: draft.type,
    strategy: oneshot ? BackupStrategy.SNAPSHOT : draft.strategy,
    description: draft.description,
    recovery_point_objective: draft.recovery_point_objective,
    recovery_time_objective: draft.recovery_time_objective,
    target: native ? undefined : { ...draft.target },
    gcs_options: draft.type === BackupType.CLOUD_STORAGE ? { ...draft.gcs_options } : undefined,
    bigquery_options:
      draft.type === BackupType.BIG_QUERY
        ? { ...draft.bigquery_options, use_native_table_snapshots: native }
        : undefined,
    mirror_options: draft.strategy === BackupStrategy.MIRROR ? { ...draft.mirror_options } : undefined,
    snapshot_options:
      draft.strategy === BackupStrategy.MIRROR
        ? undefined
        : {
            ...draft.snapshot_options,
            frequency_in_hours: oneshot ? 0 : draft.snapshot_options.frequency_in_hours,
          },
  };
}

export function updatePayload(id: string, draft: BackupDraft): UpdateRequest {
  return {
    backup_id: id,
    description: draft.description,
    recovery_point_objective: draft.recovery_point_objective,
    recovery_time_objective: draft.recovery_time_objective,
    archive_ttm: draft.target.archive_ttm,
    mirror_ttl: draft.mirror_options.lifetime_in_days,
    snapshot_ttl: draft.snapshot_options.lifetime_in_days,
    snapshot_frequency_in_hours:
      draft.strategy === BackupStrategy.SNAPSHOT ? draft.snapshot_options.frequency_in_hours : undefined,
    include_path: draft.gcs_options.include_prefixes,
    exclude_path: draft.gcs_options.exclude_prefixes,
    table: draft.bigquery_options.table,
    excluded_tables: draft.bigquery_options.excluded_tables,
  };
}
