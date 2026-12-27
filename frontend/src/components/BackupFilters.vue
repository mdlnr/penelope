<script setup lang="ts">
import { type BackupDraft, backupFilters } from "@/helpers/backupForm";
import { BackupType } from "@/models/api";
import { UiTagsInput } from "@company/ui";
import { computed } from "vue";

defineProps<{ conflict?: string }>();
const draft = defineModel<BackupDraft>({ required: true });
const pending = defineModel<boolean>("pending");
const tables = computed(() => draft.value.type === BackupType.BIG_QUERY);
const included = computed({
  get: () => backupFilters(draft.value).include,
  set: (items) => {
    if (tables.value) draft.value.bigquery_options.table = items;
    else draft.value.gcs_options.include_prefixes = items;
  },
});
const excluded = computed({
  get: () => backupFilters(draft.value).exclude,
  set: (items) => {
    if (tables.value) draft.value.bigquery_options.excluded_tables = items;
    else draft.value.gcs_options.exclude_prefixes = items;
  },
});
</script>

<template>
  <UiTagsInput
    :label="tables ? 'Include tables' : 'Include paths'"
    :help="
      tables
        ? 'Enter table names from this dataset, such as orders. Press Enter after each name or paste a list. Only the listed tables will be backed up.'
        : 'Enter or paste paths relative to the bucket, such as reports/. Each path includes files in that folder and its subfolders. Penelope adds a trailing slash if needed.'
    "
    :hint="tables ? 'Leave empty to include all tables.' : 'Leave empty to include all paths.'"
    v-model="included"
    @pending-change="pending = $event"
  />
  <UiTagsInput
    :label="tables ? 'Exclude tables' : 'Exclude paths'"
    :help="
      tables
        ? 'To back up the dataset except for a few tables, leave Include tables empty and enter the names to skip, such as staging_orders.'
        : 'Enter folders to skip. For example, include reports/ and exclude reports/temp/ to skip temporary files in that subfolder.'
    "
    :error="conflict ? `${conflict} is also included. Remove it from one list.` : undefined"
    v-model="excluded"
    @pending-change="pending = $event"
  />
</template>
