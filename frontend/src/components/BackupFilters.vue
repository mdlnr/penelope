<script setup lang="ts">
import { type BackupDraft, backupFilters } from "@/helpers/backupForm";
import { t } from "@/i18n";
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
    :label="tables ? t('filters.includeTables') : t('filters.includePaths')"
    :help="tables ? t('filters.tableHelp') : t('filters.pathHelp')"
    :hint="tables ? t('filters.tablesHint') : t('filters.pathsHint')"
    v-model="included"
    @pending-change="pending = $event"
  />
  <UiTagsInput
    :label="tables ? t('filters.excludeTables') : t('filters.excludePaths')"
    :help="tables ? t('filters.skipTables') : t('filters.skipPaths')"
    :error="conflict ? t('filters.conflict', { name: conflict }) : undefined"
    v-model="excluded"
    @pending-change="pending = $event"
  />
</template>
