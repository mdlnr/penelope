<script setup lang="ts">
import BackupCreateDialog from "@/components/BackupCreateDialog.vue";
import BackupListFilters from "@/components/BackupListFilters.vue";
import BackupSelection from "@/components/BackupSelection.vue";
import BackupTable from "@/components/BackupTable.vue";
import { type BackupListFilters as Filters, backupSearchText } from "@/helpers/backupList";
import { backupError } from "@/helpers/backups";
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
const error = ref("");
const projects = computed(() =>
  [...new Set(backups.value.flatMap((row) => (row.project ? [row.project] : [])))].sort(),
);
const searchText = computed(() => backups.value.map(backupSearchText));
const filterKey = computed(() => JSON.stringify(filters.value));
const filtered = computed(() => Object.values(filters.value).some((value) => value?.trim()));
const rows = computed(() => {
  const { search, status, project, source } = filters.value;
  const terms = search.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean);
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
  error.value = "";
  selected.value = [];
  try {
    const response = await DefaultService.getBackups();
    if (current === request) backups.value = response.backups ?? [];
  } catch (reason) {
    if (current === request) error.value = backupError(reason, "Check your connection and try again.");
  } finally {
    if (current === request) loading.value = false;
  }
}

refresh();
</script>

<template>
  <UiPageHeader title="Backups" class="backups-heading">
    <span v-if="!error && (!loading || backups.length)" role="status" class="result-count">
      {{ rows.length }}<span v-if="filtered" class="max-[23rem]:sr-only"> of {{ backups.length }}</span>
      <span class="sr-only">{{ backups.length === 1 ? "backup" : "backups" }}</span>
    </span>
    <template #actions>
      <UiButton
        variant="outline"
        aria-label="Refresh"
        title="Refresh"
        class="refresh"
        :loading="loading"
        :disabled="updating"
        @click="refresh"
      >
        <RefreshCw v-if="!loading" aria-hidden="true" /> <span>Refresh</span>
      </UiButton>
      <UiButton class="create" :disabled="updating" @click="showCreate = true"
        ><Plus aria-hidden="true" /> Create backup</UiButton
      >
    </template>
  </UiPageHeader>

  <UiCard flush class="backup-list">
    <template #header>
      <BackupListFilters v-model="filters" :projects="projects" :disabled="updating" />
    </template>
    <UiEmptyState v-if="error" role="alert" title="Unable to load backups" :description="error" class="wrap-anywhere">
      <template #icon><TriangleAlert /></template>
      <UiButton variant="outline" @click="refresh">Try again</UiButton>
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
        <UiEmptyState
          v-if="filtered"
          title="No matching backups"
          description="Try another search or clear the filters."
        >
          <template #icon><SearchX /></template>
          <UiButton variant="outline" @click="filters = { search: '' }">Clear filters</UiButton>
        </UiEmptyState>
        <UiEmptyState
          v-else
          title="No backups yet"
          description="Create a backup for a Cloud Storage bucket or BigQuery dataset."
        >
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
