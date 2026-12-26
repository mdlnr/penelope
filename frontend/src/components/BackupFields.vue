<script setup lang="ts">
import { type BackupDraft, allowsNativeSnapshots, usesNativeSnapshots } from "@/helpers/backupForm";
import { BackupStrategy, BackupType } from "@/models/api";
import { type Choice, UiCheckbox, UiInput, UiSelect, UiTagsInput } from "@company/ui";

defineProps<{ editing?: boolean; regions?: string[]; storageClasses?: Choice[] }>();
const draft = defineModel<BackupDraft>({ required: true });
const lifetimeHint = "Days until data expires. Enter 0 to keep it indefinitely.";
</script>

<template>
  <div class="grid gap-6 md:grid-cols-2 lg:grid-cols-[repeat(auto-fit,minmax(16rem,1fr))]">
    <section class="grid gap-4 content-start min-w-0">
      <h3 class="font-semibold text-base">Source</h3>
      <slot name="source" />
      <div class="grid grid-cols-2 gap-3">
        <UiInput
          label="RPO (hours)"
          type="number"
          min="1"
          required
          hint="Maximum time between backups."
          v-model="draft.recovery_point_objective"
        />
        <UiInput
          label="RTO (minutes)"
          type="number"
          min="1"
          required
          hint="Maximum time to restore data."
          v-model="draft.recovery_time_objective"
        />
      </div>
      <template v-if="draft.type === BackupType.CLOUD_STORAGE">
        <UiTagsInput label="Include paths" v-model="draft.gcs_options.include_prefixes" />
        <UiTagsInput label="Exclude paths" v-model="draft.gcs_options.exclude_prefixes" />
      </template>
      <template v-else-if="draft.type === BackupType.BIG_QUERY">
        <UiTagsInput
          label="BigQuery tables"
          hint="Leave empty to include all tables."
          v-model="draft.bigquery_options.table"
        />
        <UiTagsInput label="BigQuery excluded tables" v-model="draft.bigquery_options.excluded_tables" />
      </template>
    </section>
    <section class="grid gap-4 content-start min-w-0">
      <h3 class="font-semibold text-base">Details</h3>
      <UiInput label="Description" v-model="draft.description" />
      <UiSelect
        v-if="!editing"
        label="Strategy"
        required
        :options="Object.values(BackupStrategy)"
        v-model="draft.strategy"
        hint="Choose a recurring snapshot, a one-time snapshot or an hourly mirror."
      />
      <UiInput v-else label="Strategy" readonly :model-value="draft.strategy" />
      <UiCheckbox
        v-if="allowsNativeSnapshots(draft)"
        label="Use native BigQuery table snapshots"
        :hint="
          editing
            ? 'This option cannot change after creation.'
            : 'Keep point-in-time copies in BigQuery without a Cloud Storage target.'
        "
        :disabled="editing"
        v-model="draft.bigquery_options.use_native_table_snapshots"
      />
      <UiInput
        v-if="draft.strategy === BackupStrategy.SNAPSHOT"
        label="Snapshot schedule (hours)"
        type="number"
        min="1"
        required
        hint="Create a snapshot every specified number of hours, on the hour."
        v-model="draft.snapshot_options.frequency_in_hours"
      />
      <UiInput
        v-if="draft.strategy === BackupStrategy.MIRROR"
        label="Mirror TTL"
        type="number"
        min="0"
        :hint="lifetimeHint"
        v-model="draft.mirror_options.lifetime_in_days"
      />
      <UiInput
        v-else-if="draft.strategy"
        :label="
          draft.strategy === BackupStrategy.ONESHOT
            ? 'Oneshot TTL'
            : draft.type === BackupType.BIG_QUERY
              ? 'Table TTL'
              : 'Snapshot TTL'
        "
        type="number"
        min="0"
        :hint="lifetimeHint"
        v-model="draft.snapshot_options.lifetime_in_days"
      />
    </section>
    <section v-if="!usesNativeSnapshots(draft)" class="grid gap-4 content-start min-w-0">
      <h3 class="font-semibold text-base">Target</h3>
      <template v-if="!editing">
        <UiSelect label="Storage class" required :options="storageClasses ?? []" v-model="draft.target.storage_class" />
        <UiSelect label="Storage region" required :options="regions ?? []" v-model="draft.target.region" />
        <UiSelect
          label="Secondary storage region"
          :options="regions ?? []"
          placeholder="None"
          v-model="draft.target.dual_region"
        />
      </template>
      <UiInput
        label="Archive transition (days)"
        type="number"
        min="0"
        hint="Move objects to archive storage after this many days. Enter 0 to disable."
        v-model="draft.target.archive_ttm"
      />
    </section>
  </div>
</template>
