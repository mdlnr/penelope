<script setup lang="ts">
import { type BackupListFilters, sourceLabels } from "@/helpers/backupList";
import { statusLabels } from "@/helpers/backups";
import { t } from "@/i18n";
import { UiButton, UiInput, UiSelect } from "@company/ui";
import { Search, SlidersHorizontal, X } from "@lucide/vue";
import { computed, ref } from "vue";

defineProps<{ projects: string[]; disabled: boolean }>();
const filters = defineModel<BackupListFilters>({ required: true });
const expanded = ref(false);
const statuses = computed(() => Object.entries(statusLabels.value).map(([value, label]) => ({ value, label })));
const sources = Object.entries(sourceLabels).map(([value, label]) => ({ value, label }));
const count = computed(
  () => [filters.value.project, filters.value.status, filters.value.source].filter(Boolean).length,
);
</script>

<template>
  <div class="filter-bar" :class="{ expanded }">
    <UiInput
      v-model="filters.search"
      type="search"
      :label="t('backup.search')"
      hide-label
      :placeholder="t('backup.search')"
      :disabled="disabled"
    >
      <template #prefix><Search aria-hidden="true" /></template>
    </UiInput>
    <UiButton class="filter-toggle" variant="outline" :aria-expanded="expanded" @click="expanded = !expanded">
      <SlidersHorizontal aria-hidden="true" /><span class="filter-label">{{ t("backup.filters") }}</span
      ><span v-if="count">{{ count }}</span>
    </UiButton>
    <div class="status">
      <UiSelect
        v-model="filters.status"
        :label="t('backup.byStatus')"
        hide-label
        :options="statuses"
        :placeholder="t('backup.allStatuses')"
        :disabled="disabled"
      />
    </div>
    <div class="project">
      <UiSelect
        v-model="filters.project"
        :label="t('backup.byProject')"
        hide-label
        :options="projects"
        :placeholder="t('backup.allProjects')"
        :disabled="disabled"
      />
    </div>
    <div class="type">
      <UiSelect
        v-model="filters.source"
        :label="t('backup.bySource')"
        hide-label
        :options="sources"
        :placeholder="t('backup.allSources')"
        :disabled="disabled"
      />
    </div>
    <UiButton
      v-if="count"
      class="clear"
      variant="ghost"
      :aria-label="t('backup.resetFilters')"
      :title="t('backup.resetFilters')"
      :disabled="disabled"
      @click="filters = { search: '' }"
    >
      <X aria-hidden="true" /><span>{{ t("common.clear") }}</span>
    </UiButton>
  </div>
</template>

<style scoped>
.filter-bar {
  display: grid;
  align-items: center;
  gap: var(--ui-space-3);
  width: 100%;
  grid-template-columns: minmax(0, 1fr) 10rem minmax(10rem, 18%) 9.5rem;
}
.filter-bar:has(.clear) {
  grid-template-columns: minmax(0, 1fr) 10rem minmax(10rem, 18%) 9.5rem auto;
}
.filter-toggle {
  display: none;
}
.filter-toggle[aria-expanded="true"] {
  border-color: var(--ui-primary);
  background: var(--ui-subtle);
  color: var(--ui-primary);
}
.clear {
  padding-inline: 0.5rem;
}
@container list (max-width:56rem) {
  .filter-bar,
  .filter-bar:has(.clear) {
    grid-template-columns: minmax(0, 1fr) 10.25rem auto auto;
    gap: 0.5rem;
  }
  .filter-bar:not(:has(.clear)) {
    grid-template-columns: minmax(0, 1fr) 10.25rem auto;
  }
  .filter-toggle {
    display: inline-flex;
    grid-area: 1/3;
    padding-inline: 0.75rem;
  }
  .clear {
    grid-area: 1/4;
    width: 2.25rem;
    padding: 0;
  }
  .clear span {
    display: none;
  }
  .filter-bar:not(.expanded) :is(.project, .type) {
    display: none;
  }
  .project {
    grid-area: 2/1;
  }
  .type {
    grid-area: 2/2/3/-1;
  }
}
@container list (max-width:36rem) {
  .filter-bar :deep(.ui-input-prefix) {
    inset-inline-start: 0.5rem;
  }
  .filter-bar :deep(input[type="search"]) {
    padding-inline: 2rem 0.5rem;
  }
  .filter-bar :deep(input[type="search"]::placeholder) {
    font-size: var(--ui-text-sm);
  }
}
@container list (max-width:32rem) {
  .filter-bar,
  .filter-bar:has(.clear) {
    grid-template-columns: minmax(0, 1fr) auto auto;
  }
  .filter-bar:not(:has(.clear)) {
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .filter-toggle {
    grid-area: 1/2;
  }
  .clear {
    grid-area: 1/3;
    width: 2rem;
  }
  .filter-bar:not(.expanded) .status {
    display: none;
  }
  .status,
  .type,
  .project {
    grid-area: auto/1/auto/-1;
  }
}
@container list (max-width:22rem) {
  .filter-bar:has(.clear) .filter-label {
    position: absolute;
    clip-path: inset(50%);
    width: 1px;
    height: 1px;
    overflow: hidden;
  }
}
</style>
