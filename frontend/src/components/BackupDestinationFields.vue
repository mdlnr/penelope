<script setup lang="ts">
import type { BackupOptions } from "@/components/useBackupOptions";
import { type BackupDraft, allowsNativeSnapshots, usesNativeSnapshots } from "@/helpers/backupForm";
import { formatDays } from "@/helpers/backups";
import { BackupStrategy } from "@/models/api";
import { UiButton, UiCheckbox, UiInput, UiSelect } from "@company/ui";
import { ChevronDown, Server, Settings2 } from "@lucide/vue";
import { computed, watch } from "vue";

const props = defineProps<{ options: BackupOptions; summary: string }>();
const draft = defineModel<BackupDraft>({ required: true });
const { storage } = props.options;
const archiveNote = computed(() => {
  const { strategy, target, mirror_options, snapshot_options } = draft.value;
  const delay = target.archive_ttm;
  if (!delay || delay < 1 || !Number.isInteger(delay)) return "";
  if (target.storage_class?.toUpperCase() === "ARCHIVE") return "New files already use Archive storage.";
  if (!strategy) return "";
  const days = (strategy === BackupStrategy.MIRROR ? mirror_options : snapshot_options).lifetime_in_days;
  if (days && days > 0 && Number.isInteger(days) && delay >= days)
    return `Files expire after ${formatDays(days)}. To archive them first, use a delay shorter than the retention period.`;
  return "";
});

watch(
  () => allowsNativeSnapshots(draft.value),
  (allowed) => {
    if (!allowed) draft.value.bigquery_options.use_native_table_snapshots = false;
  },
);
watch(
  () => draft.value.target.region,
  (region) => {
    if (region === draft.value.target.dual_region) draft.value.target.dual_region = undefined;
  },
);
</script>

<template>
  <section class="grid content-start gap-3 min-w-0 mt-1">
    <h3><Server aria-hidden="true" /> Destination</h3>
    <UiCheckbox
      v-if="allowsNativeSnapshots(draft)"
      label="Use native BigQuery table snapshots"
      hint="Keep snapshots in BigQuery instead of exporting tables to Cloud Storage. You can’t change this choice later."
      v-model="draft.bigquery_options.use_native_table_snapshots"
    />
    <p
      v-if="usesNativeSnapshots(draft)"
      role="status"
      class="rounded-control bg-subtle p-3 text-muted-foreground wrap-anywhere"
    >
      In the backup project, snapshots use the same dataset name
      <strong v-if="draft.bigquery_options.dataset">({{ draft.bigquery_options.dataset }})</strong>
      and location as the source.
    </p>
    <div v-else-if="storage.error || (!storage.loading && options.missingStorage)" class="option-error" role="alert">
      {{ storage.error || "No storage classes or regions are available." }}
      <UiButton variant="outline" size="sm" @click="storage.retry">Retry storage options</UiButton>
    </div>
    <template v-else>
      <div class="grid grid-cols-2 gap-3">
        <UiSelect
          label="Storage class"
          help="Choose the initial storage class based on how often you expect to read the backup. Nearline, Coldline and Archive suit increasingly rare access and can incur early deletion charges."
          required
          :options="storage.data?.classes ?? []"
          :loading="storage.loading"
          v-model="draft.target.storage_class"
        />
        <UiSelect
          label="Storage region"
          help="Choose where the backup bucket stores data. Check your location requirements and how far the backup should be from the source."
          required
          :options="storage.data?.regions ?? []"
          :loading="storage.loading"
          v-model="draft.target.region"
        />
      </div>
      <details class="backup-options @container">
        <summary>
          <Settings2 aria-hidden="true" /> Secondary region &amp; archiving
          <ChevronDown class="ml-auto" aria-hidden="true" />
        </summary>
        <div class="grid gap-3 pt-3 @sm:grid-cols-2 items-start">
          <UiSelect
            label="Secondary storage region"
            help="Choose a second, compatible EU region to store the same bucket in two locations. Leave this empty to use only the selected storage location."
            :options="storage.data?.regions.filter((region) => region !== draft.target.region) ?? []"
            placeholder="None"
            v-model="draft.target.dual_region"
          />
          <UiInput
            label="Archive after (days)"
            type="number"
            min="0"
            placeholder="0"
            hint="0 disables archiving."
            help="Set the age at which each backup file moves to the Archive storage class. Archiving keeps the file and leaves its expiry date unchanged."
            v-model="draft.target.archive_ttm"
          />
        </div>
      </details>
      <p v-if="summary" class="storage-summary text-xs text-muted-foreground">
        {{ summary }}
      </p>
      <p v-if="archiveNote" role="status" class="text-warning">{{ archiveNote }}</p>
    </template>
  </section>
</template>

<style scoped>
.backup-options[open] + .storage-summary {
  display: none;
}
</style>
