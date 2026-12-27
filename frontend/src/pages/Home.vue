<script setup lang="ts">
import BackupCreateDialog from "@/components/BackupCreateDialog.vue";
import BackupListFilters from "@/components/BackupListFilters.vue";
import BackupSelection from "@/components/BackupSelection.vue";
import BackupTable from "@/components/BackupTable.vue";
import { type BackupListFilters as Filters, backupSearchText } from "@/helpers/backupList";
import { backupError } from "@/helpers/backups";
import { locale, t } from "@/i18n";
import { type Backup, DefaultService } from "@/models/api";
import { UiButton, UiCard, UiEmptyState, UiPageHeader } from "@company/ui";
import { Archive, Plus, RefreshCw, SearchX, TriangleAlert } from "@lucide/vue";
import { computed, ref, shallowRef, watch } from "vue";

const backups = shallowRef<Backup[]>([]);
const selected = ref<Backup[]>([]);
const showCreate = ref(false);
const filters = ref<Filters>({ search: "" });
const loading = ref(false);
const updating = ref(false);
const failure = shallowRef<{ reason: unknown }>();
const error = computed(() => failure.value && backupError(failure.value.reason, t("common.connection")));
const projects = computed(() =>
  [...new Set(backups.value.flatMap((row) => (row.project ? [row.project] : [])))].sort(),
);
const searchText = computed(() => backups.value.map(backupSearchText));
const filterKey = computed(() => JSON.stringify(filters.value));
const filtered = computed(() => Object.values(filters.value).some((value) => value?.trim()));
const rows = computed(() => {
  const { search, status, project, source } = filters.value;
  const terms = search.trim().toLocaleLowerCase(locale.value).split(/\s+/).filter(Boolean);
  return backups.value.filter(
    (row, index) =>
      (!status || row.status === status) &&
      (!project || row.project === project) &&
      (!source || row.type === source) &&
      terms.every((term) => searchText.value[index].includes(term)),
  );
});
watch(filterKey, () => (selected.value = []));

let request = 0;
async function refresh() {
  const current = ++request;
  loading.value = true;
  failure.value = undefined;
  selected.value = [];
  try {
    const response = await DefaultService.getBackups();
    if (current === request) backups.value = response.backups ?? [];
  } catch (reason) {
    if (current === request) failure.value = { reason };
  } finally {
    if (current === request) loading.value = false;
  }
}

refresh();
</script>

<template>
  <UiPageHeader :title="t('backup.title')" class="backups-heading">
    <span v-if="!error && (!loading || backups.length)" role="status" class="result-count">
      {{ filtered ? t("backup.found", { shown: rows.length, total: backups.length }) : rows.length }}
      <span class="sr-only">{{ " " + t("backup.unit", backups.length) }}</span>
    </span>
    <template #actions>
      <UiButton
        variant="outline"
        :aria-label="t('common.refresh')"
        :title="t('common.refresh')"
        class="refresh"
        :loading="loading"
        :disabled="updating"
        @click="refresh"
      >
        <RefreshCw v-if="!loading" aria-hidden="true" /> <span>{{ t("common.refresh") }}</span>
      </UiButton>
      <UiButton class="create" :disabled="updating" @click="showCreate = true"
        ><Plus aria-hidden="true" /> {{ t("backup.create") }}</UiButton
      >
    </template>
  </UiPageHeader>

  <UiCard flush class="backup-list">
    <template #header>
      <BackupListFilters v-model="filters" :projects="projects" :disabled="updating" />
    </template>
    <UiEmptyState v-if="error" role="alert" :title="t('backup.noAccess')" :description="error" class="wrap-anywhere">
      <template #icon><TriangleAlert /></template>
      <UiButton variant="outline" @click="refresh">{{ t("common.tryAgain") }}</UiButton>
    </UiEmptyState>
    <BackupTable
      v-else
      v-model="selected"
      :rows="rows"
      :filter-key="filterKey"
      :loading="loading || updating"
      @updated="refresh"
    >
      <template #empty>
        <UiEmptyState v-if="filtered" :title="t('backup.noMatches')" :description="t('backup.noMatchesHelp')">
          <template #icon><SearchX /></template>
          <UiButton variant="outline" @click="filters = { search: '' }">{{ t("backup.clearFilters") }}</UiButton>
        </UiEmptyState>
        <UiEmptyState v-else :title="t('backup.empty')" :description="t('backup.emptyHelp')">
          <template #icon><Archive /></template>
        </UiEmptyState>
      </template>
    </BackupTable>
    <BackupSelection v-if="selected.length" v-model="selected" v-model:updating="updating" @updated="refresh" />
  </UiCard>
  <BackupCreateDialog v-model="showCreate" @created="refresh" />
</template>

<style scoped>
.backup-list {
  container: list / inline-size;
}
.backups-heading :deep(> div:first-child) {
  display: flex;
  align-items: center;
  gap: var(--ui-space-3);
}
.result-count {
  padding: 0.125rem 0.6rem;
  color: var(--ui-primary);
  background: var(--ui-info-bg);
  border-radius: var(--ui-radius);
  font-size: var(--ui-text-sm);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
@media (max-width: 32rem) {
  .backups-heading {
    gap: 0.5rem;
    margin-bottom: var(--ui-space-4);
  }
  .backups-heading :deep(h1) {
    font-size: 1.375rem;
  }
  .backups-heading :deep(> div:first-child) {
    gap: 0.5rem;
  }
  .result-count {
    font-size: var(--ui-text-xs);
    padding-inline: 0.375rem;
  }
  .refresh {
    width: 2.5rem;
    padding: 0;
  }
  .refresh span {
    display: none;
  }
  .create {
    padding-inline: 0.625rem;
  }
}
@media (max-width: 23rem) {
  .backups-heading :deep(h1) {
    font-size: 1.25rem;
  }
  .create svg {
    display: none;
  }
  .create {
    padding-inline: 0.5rem;
  }
}
</style>
