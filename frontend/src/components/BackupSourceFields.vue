<script setup lang="ts">
import type { BackupOptions } from "@/components/useBackupOptions";
import type { BackupDraft } from "@/helpers/backupForm";
import { sourceName } from "@/helpers/backups";
import { BackupType } from "@/models/api";
import { UiButton, UiSelect } from "@company/ui";
import { Database, HardDrive } from "@lucide/vue";
import { computed, watch } from "vue";

const props = defineProps<{ options: BackupOptions }>();
const draft = defineModel<BackupDraft>({ required: true });
const { sources, projectInfo } = props.options;
const types = [
  { label: "BigQuery", value: BackupType.BIG_QUERY, icon: Database },
  { label: "Cloud Storage", value: BackupType.CLOUD_STORAGE, icon: HardDrive },
];
const isQuery = computed(() => draft.value.type === BackupType.BIG_QUERY);

const selectedSource = computed({
  get: () => sourceName(draft.value),
  set: (value) => {
    if (isQuery.value) draft.value.bigquery_options.dataset = value;
    else draft.value.gcs_options.bucket = value;
  },
});
const sourcePlaceholder = computed(() => {
  if (!draft.value.type) return "Choose a type first";
  if (!draft.value.project) return "Choose a project first";
  if (sources.error) return "Unavailable";
  if (!sources.data?.length) return isQuery.value ? "No datasets" : "No buckets";
  return isQuery.value ? "Choose a dataset" : "Choose a bucket";
});

watch([() => draft.value.project, () => draft.value.type], () => {
  draft.value.gcs_options.bucket = undefined;
  draft.value.bigquery_options.dataset = undefined;
});
</script>

<template>
  <fieldset class="grid grid-cols-2 gap-3 min-w-0">
    <legend class="sr-only">Backup type</legend>
    <label v-for="type in types" :key="type.value" class="source-type">
      <component :is="type.icon" :size="18" aria-hidden="true" />
      {{ type.label }}
      <input type="radio" name="type" :value="type.value" v-model="draft.type" required />
    </label>
  </fieldset>
  <div class="grid gap-3 min-[27rem]:grid-cols-2">
    <UiSelect
      label="Project"
      help="Select the project that owns the source data. Penelope chooses the destination project for you."
      required
      placeholder="Choose a project"
      :options="options.projects"
      v-model="draft.project"
    />
    <UiSelect
      :label="isQuery ? 'Dataset' : draft.type ? 'Bucket name' : 'Dataset or bucket'"
      :help="
        isQuery
          ? 'Choose a dataset in the source project. Use Table filters below to narrow the backup to specific tables.'
          : draft.type
            ? 'Choose a bucket in the source project. Use Path filters below to limit which folders are copied.'
            : 'Choose BigQuery for tables in a dataset or Cloud Storage for files in a bucket.'
      "
      required
      :options="sources.data ?? []"
      :placeholder="sourcePlaceholder"
      :loading="sources.loading"
      :disabled="!sources.data?.length"
      v-model="selectedSource"
    />
  </div>
  <div v-if="sources.error || (sources.data && !sources.data.length)" class="option-error" role="alert">
    {{ sources.error || `No ${isQuery ? "datasets" : "buckets"} are available in this project.` }}
    <UiButton variant="outline" size="sm" @click="sources.retry">Retry sources</UiButton>
  </div>
  <div v-if="projectInfo.error" class="option-error" role="alert">
    {{ projectInfo.error }}
    <UiButton variant="outline" size="sm" @click="projectInfo.retry">Retry details</UiButton>
  </div>
  <dl v-else-if="projectInfo.data" class="project-info">
    <div v-if="projectInfo.data.data_owner">
      <dt>Data owner</dt>
      <dd>{{ projectInfo.data.data_owner }}</dd>
    </div>
    <div v-if="projectInfo.data.availability_class">
      <dt>Availability class</dt>
      <dd>{{ projectInfo.data.availability_class }}</dd>
    </div>
  </dl>
</template>

<style scoped>
.source-type {
  display: flex;
  align-items: center;
  gap: var(--ui-space-2);
  min-height: 3rem;
  padding-inline: var(--ui-space-3);
  border: 1px solid var(--ui-input-border);
  border-radius: var(--ui-radius);
  font-weight: 600;
  cursor: pointer;
}
.source-type svg {
  color: var(--ui-primary);
  flex-shrink: 0;
}
.source-type input {
  margin-left: auto;
  accent-color: var(--ui-primary);
  width: 1rem;
  height: 1rem;
  flex-shrink: 0;
}
.source-type:has(:checked) {
  color: var(--ui-primary);
  border-color: var(--ui-primary);
  background: var(--ui-subtle);
  box-shadow: inset 0 0 0 1px var(--ui-primary);
}
.source-type:hover {
  border-color: var(--ui-primary);
}

.project-info,
.project-info > div {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--ui-space-1) var(--ui-space-2);
  overflow-wrap: anywhere;
}
.project-info {
  font-size: var(--ui-text-xs);
  color: var(--ui-muted);
  column-gap: var(--ui-space-4);
}

.project-info dd {
  font-weight: 600;
  color: var(--ui-ink);
}
@media (max-width: 24rem) {
  .source-type {
    gap: var(--ui-space-1);
    padding-inline: var(--ui-space-2);
  }
}
@media (max-width: 22rem) {
  .source-type svg {
    display: none;
  }
}
</style>
