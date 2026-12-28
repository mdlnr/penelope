<script setup lang="ts">
import type { BackupOptions } from "@/components/useBackupOptions";
import { type BackupDraft, allowsNativeSnapshots, usesNativeSnapshots } from "@/helpers/backupForm";
import { t } from "@/i18n";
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
  if (target.storage_class?.toUpperCase() === "ARCHIVE") return t("form.alreadyArchived");
  if (!strategy) return "";
  const days = (strategy === BackupStrategy.MIRROR ? mirror_options : snapshot_options).lifetime_in_days;
  if (days && days > 0 && Number.isInteger(days) && delay >= days) return t("form.archiveWarning", days);
  return "";
});

watch(
  () => allowsNativeSnapshots(draft.value),
  (allowed) => {
    if (!allowed) draft.value.bigquery_options.use_native_table_snapshots = false;
  },
);
const secondaryRegions = computed(() => {
  const primary = draft.value.target.region?.toLowerCase();
  if (!primary || primary === "eu") return [];
  return (storage.data?.regions ?? []).filter(
    (region) => region.toLowerCase() !== "eu" && region.toLowerCase() !== primary,
  );
});
watch(secondaryRegions, (choices) => {
  const selected = draft.value.target.dual_region;
  if (selected && !choices.includes(selected)) draft.value.target.dual_region = undefined;
});
</script>

<template>
  <section class="grid content-start gap-3 min-w-0 mt-1">
    <h3><Server aria-hidden="true" /> {{ t("common.destination") }}</h3>
    <UiCheckbox
      v-if="allowsNativeSnapshots(draft)"
      :label="t('form.native')"
      :hint="t('form.nativeHint')"
      v-model="draft.bigquery_options.use_native_table_snapshots"
    />
    <p
      v-if="usesNativeSnapshots(draft)"
      role="status"
      class="rounded-control bg-subtle p-3 text-muted-foreground wrap-anywhere"
    >
      {{
        t("form.nativeNote", { dataset: draft.bigquery_options.dataset ? ` (${draft.bigquery_options.dataset})` : "" })
      }}
    </p>
    <div v-else-if="storage.error || (!storage.loading && options.missingStorage)" class="option-error" role="alert">
      {{ storage.error || t("form.noStorage") }}
      <UiButton variant="outline" size="sm" @click="storage.retry">{{ t("form.retryStorage") }}</UiButton>
    </div>
    <template v-else>
      <div class="grid grid-cols-2 gap-3">
        <UiSelect
          :label="t('details.storageClass')"
          :help="t('form.storageHelp')"
          required
          :options="storage.data?.classes ?? []"
          :loading="storage.loading"
          v-model="draft.target.storage_class"
        />
        <UiSelect
          :label="t('form.region')"
          :help="t('form.regionHelp')"
          required
          :options="storage.data?.regions ?? []"
          :loading="storage.loading"
          v-model="draft.target.region"
        />
      </div>
      <details class="backup-options @container">
        <summary>
          <Settings2 aria-hidden="true" /> {{ t("form.secondary") }}
          <ChevronDown class="ml-auto" aria-hidden="true" />
        </summary>
        <div class="grid gap-3 pt-3 @sm:grid-cols-2 items-start">
          <UiSelect
            :label="t('form.secondRegion')"
            :help="t('form.secondRegionHelp')"
            :options="secondaryRegions"
            :disabled="!secondaryRegions.length"
            :placeholder="t('form.none')"
            v-model="draft.target.dual_region"
          />
          <UiInput
            :label="t('form.archive')"
            type="number"
            min="0"
            placeholder="0"
            :hint="t('form.noArchive')"
            :help="t('form.archiveHelp')"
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
