<script setup lang="ts">
import BackupEditDialog from "@/components/BackupEditDialog.vue";
import BackupSourceCell from "@/components/BackupSourceCell.vue";
import BackupViewDialog from "@/components/BackupViewDialog.vue";
import { destinationName, selectable, strategyName } from "@/helpers/backupList";
import {
  backupSchedule,
  bigqueryLink,
  cloudStorageLink,
  isReadOnly,
  projectLink,
  sourceName,
  statusLabels,
  statusTones,
} from "@/helpers/backups";
import { date, t, time } from "@/i18n";
import type { Backup } from "@/models/api";
import Notification from "@/models/notification";
import { useNotificationsStore } from "@/stores";
import { type TableColumn, UiBadge, UiButton, UiCheckbox, UiDataTable } from "@company/ui";
import { ArrowDown, ArrowUp, ChevronDown, Eye, Pencil } from "@lucide/vue";
import { computed, ref, shallowRef } from "vue";

defineProps<{ rows: Backup[]; filterKey?: string; loading: boolean }>();
const emit = defineEmits<{ updated: [] }>();
const selected = defineModel<Backup[]>({ required: true });
const notifications = useNotificationsStore();
const view = ref<{ id?: string; updated?: boolean }>();
const editId = ref<string>();

const columns = computed<TableColumn<Backup>[]>(() => [
  { label: t("common.select"), key: "select", sortable: false },
  { label: t("common.source"), key: "source", value: sourceName },
  { label: t("common.project"), key: "project" },
  { label: t("common.status"), key: "status", value: (row) => row.status && statusLabels.value[row.status] },
  { label: t("common.schedule"), key: "schedule", value: (row) => [strategyName(row), backupSchedule(row)].join(" ") },
  { label: t("common.destination"), key: "destination", value: destinationName },
  { label: t("common.class"), key: "data_availability_class" },
  { label: t("backup.objectives"), key: "recovery_point_objective" },
  { label: t("common.created"), key: "created", value: (row) => (row.created ? Date.parse(row.created) || 0 : 0) },
  { label: t("common.actions"), key: "actions", sortable: false, align: "end" },
]);
const sortColumns = computed(() => columns.value.filter((column) => column.sortable !== false));
const eligible = shallowRef<Backup[]>([]);
const selectedIds = computed(() => new Set(selected.value.map((row) => row.id)));
const allChecked = computed(
  () => !!eligible.value.length && eligible.value.every((row) => selectedIds.value.has(row.id)),
);

function pageChanged(rows: readonly Backup[]) {
  eligible.value = rows.filter(selectable);
  if (!selected.value.length) return;
  const kept = eligible.value.filter((row) => selectedIds.value.has(row.id));
  if (kept.length !== selected.value.length) selected.value = kept;
}

function select(row: Backup, checked: boolean) {
  selected.value = checked ? [...selected.value, row] : selected.value.filter((item) => item.id !== row.id);
}

function destinationUrl(row: Backup) {
  if (row.bigquery_options?.use_native_table_snapshots) {
    return row.sink_project && sourceName(row) ? bigqueryLink(row.sink_project, sourceName(row)) : undefined;
  }
  return row.sink ? cloudStorageLink(row.sink_project, row.sink) : undefined;
}

function editFromView() {
  if (!view.value) return;
  view.value.updated = false;
  editId.value = view.value.id;
}

function updated() {
  if (view.value) view.value.updated = true;
  else notifications.addNotification(new Notification({ message: t("backup.updated"), color: "success" }));
  emit("updated");
}
</script>

<template>
  <UiDataTable
    class="backup-table"
    :label="t('backup.title')"
    :rows="rows"
    :columns="columns"
    :reset-key="filterKey"
    :loading="loading"
    :row-key="(row) => row.id ?? row.project + '/' + sourceName(row)"
    @visible-rows="pageChanged"
  >
    <template #header-select>
      <label class="page-select" :title="t('backup.selectEligible')">
        <input
          type="checkbox"
          :aria-label="t('backup.selectPage')"
          :checked="allChecked"
          :indeterminate="!!selected.length && !allChecked"
          :disabled="loading || !eligible.length"
          @change="selected = allChecked ? [] : [...eligible]"
        />
        <span aria-hidden="true">{{ t("backup.selectPageShort") }}</span>
      </label>
    </template>
    <template #select="{ row }">
      <UiCheckbox
        v-if="selectable(row)"
        :label="t('backup.select', { name: sourceName(row) || row.id })"
        hide-label
        :disabled="loading"
        :model-value="selectedIds.has(row.id)"
        @update:model-value="select(row, !!$event)"
      />
      <span v-else aria-hidden="true"></span>
    </template>
    <template #source="{ row }">
      <BackupSourceCell :row="row" />
    </template>
    <template #project="{ row }">
      <a
        v-if="row.project"
        class="block truncate"
        :title="row.project"
        :href="projectLink(row.project)"
        target="_blank"
        rel="noopener"
        >{{ row.project }}</a
      >
      <span v-else>—</span>
      <div class="secondary truncate" :title="row.data_owner">
        <span v-if="row.data_availability_class" class="compact-class"
          >{{ t("backup.classValue", { value: row.data_availability_class })
          }}<template v-if="row.data_owner"> · </template></span
        >{{ row.data_owner }}
      </div>
    </template>
    <template #status="{ row }">
      <UiBadge v-if="row.status" dot :tone="statusTones[row.status]">{{
        statusLabels[row.status] ?? row.status
      }}</UiBadge>
      <span v-else>—</span>
    </template>
    <template #schedule="{ row }">
      <span>{{ strategyName(row) }}</span>
      <span class="secondary">{{ backupSchedule(row) }}</span>
    </template>
    <template #destination="{ row, value }">
      <a
        v-if="destinationUrl(row)"
        :title="destinationName(row)"
        class="block truncate"
        :href="destinationUrl(row)"
        target="_blank"
        rel="noopener"
        >{{ value }}</a
      >
      <span v-else>{{ value || "—" }}</span>
      <a
        v-if="row.sink_project"
        :title="row.sink_project"
        class="secondary truncate"
        :href="projectLink(row.sink_project)"
        target="_blank"
        rel="noopener"
        >{{ row.sink_project }}</a
      >
    </template>
    <template #data_availability_class="{ row }">
      <span
        v-if="row.data_availability_class"
        :title="t('backup.availabilityValue', { value: row.data_availability_class })"
        >{{ row.data_availability_class }}</span
      >
      <span v-else>—</span>
    </template>
    <template #recovery_point_objective="{ row }">
      <div class="objectives">
        <div :title="t('common.rpo')">
          RPO <strong>{{ row.recovery_point_objective ? row.recovery_point_objective + " h" : "—" }}</strong>
        </div>
        <div :title="t('common.rto')">
          RTO <strong>{{ row.recovery_time_objective ? row.recovery_time_objective + " min" : "—" }}</strong>
        </div>
      </div>
    </template>
    <template #created="{ row }">
      <time v-if="row.created && !Number.isNaN(Date.parse(row.created))" :datetime="row.created" :title="row.created">
        {{ date.format(new Date(row.created)) }}
        <span class="secondary">{{ time.format(new Date(row.created)) }}</span>
      </time>
      <span v-else>—</span>
    </template>
    <template #header-actions="{ sortKey, ascending, setSort }">
      <span class="actions-heading">{{ t("common.actions") }}</span>
      <div class="compact-sort" :data-key="sortKey">
        <select
          :aria-label="t('backup.sort')"
          :title="t('backup.sort')"
          :disabled="loading"
          :value="sortKey"
          @change="setSort(($event.target as HTMLSelectElement).value)"
        >
          <option value="">{{ t("backup.sortBy") }}</option>
          <option v-for="column in sortColumns" :key="column.key" :value="column.key">{{ column.label }}</option>
        </select>
        <span v-if="sortKey" aria-hidden="true">{{ t("backup.sortBy") }} <ChevronDown :size="14" /></span>
        <UiButton
          v-if="sortKey"
          variant="ghost"
          size="icon"
          :disabled="loading"
          :title="ascending ? t('backup.desc') : t('backup.asc')"
          :aria-label="ascending ? t('backup.desc') : t('backup.asc')"
          @click="setSort(sortKey, !ascending)"
        >
          <ArrowUp v-if="ascending" aria-hidden="true" /><ArrowDown v-else aria-hidden="true" />
        </UiButton>
      </div>
    </template>
    <template #actions="{ row }">
      <div class="actions">
        <UiButton
          :title="t('backup.view')"
          :aria-label="t('backup.viewFor', { name: sourceName(row) || row.id })"
          size="icon"
          variant="ghost"
          :disabled="loading || !row.id"
          @click="view = { id: row.id }"
          ><Eye aria-hidden="true"
        /></UiButton>
        <UiButton
          :title="isReadOnly(row) ? t('backup.readOnly') : t('backup.edit')"
          :aria-label="t('backup.editFor', { name: sourceName(row) || row.id })"
          size="icon"
          variant="ghost"
          :disabled="loading || isReadOnly(row) || !row.id"
          @click="editId = row.id"
          ><Pencil aria-hidden="true"
        /></UiButton>
      </div>
    </template>
    <template #empty><slot name="empty" /></template>
  </UiDataTable>
  <BackupViewDialog
    :id="editId ? undefined : view?.id"
    :updated="view?.updated"
    @close="view = undefined"
    @edit="editFromView"
  />
  <BackupEditDialog :id="editId" @close="editId = undefined" @updated="updated" />
</template>

<style scoped>
.backup-table {
  container: backups / inline-size;
}
.backup-table :deep(.ui-table-scroll) {
  overflow: visible;
  scroll-margin-block-start: 4.75rem;
}
.backup-table :deep(.ui-table-scroll:has(tbody:empty)) {
  display: none;
}
.backup-table :deep(table) {
  table-layout: fixed;
}
.backup-table :deep(th) {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--ui-subtle);
  font-size: 0.8125rem;
  box-shadow: inset 0 -1px var(--ui-border);
}
.backup-table :deep(.ui-sort) {
  font: inherit;
  color: inherit;
  cursor: pointer;
}
.backup-table :deep(.ui-sort:hover),
.backup-table :deep(th[aria-sort] .ui-sort) {
  color: var(--ui-primary);
}
.backup-table :deep(.ui-sort svg) {
  width: 0.875rem;
  height: 0.875rem;
}
.backup-table :deep(:is(th, td)) {
  padding-inline: 0.5rem;
}
.backup-table :deep(td) {
  padding-block: 0.75rem;
  overflow-wrap: anywhere;
}
.backup-table :deep(tbody tr) {
  scroll-margin-block: 3rem 5rem;
}
.backup-table :deep(tbody tr:is(:hover, :focus-within)) {
  background: color-mix(in srgb, var(--ui-subtle) 55%, var(--ui-surface));
}
.backup-table :deep(tbody tr:has(input:checked)) {
  background: var(--ui-subtle);
  box-shadow: inset 3px 0 var(--ui-primary);
}
.backup-table :deep([data-column="select"]) {
  width: 2.75rem;
  padding-inline: 0.5rem 0;
  text-align: center;
}
.backup-table :deep(.ui-checkbox),
.page-select {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 2.25rem;
  cursor: pointer;
}
.backup-table :deep(.ui-checkbox input),
.page-select input {
  accent-color: var(--ui-primary);
  width: 1rem;
  height: 1rem;
  margin: 0;
  cursor: inherit;
}
.page-select span,
.compact-sort,
.compact-class {
  display: none;
}
.backup-table :deep([data-column="project"]) {
  width: 12%;
}
.backup-table :deep([data-column="status"]) {
  width: 8.375rem;
}
.backup-table :deep([data-column="schedule"]) {
  width: 6.25rem;
}
.backup-table :deep([data-column="destination"]) {
  width: 18%;
}
.backup-table :deep([data-column="data_availability_class"]) {
  width: 4.5rem;
}
.backup-table :deep([data-column="recovery_point_objective"]) {
  width: 6rem;
}
.backup-table :deep([data-column="created"]) {
  width: 6.75rem;
}
.backup-table :deep([data-column="actions"]) {
  width: 5.5rem;
  padding-inline: 0 0.75rem;
}
.backup-table :deep(th[data-column="actions"]) {
  padding-inline-end: 1.375rem;
}
.actions {
  display: flex;
  gap: 0.25rem;
  justify-content: flex-end;
}
.actions .ui-button:hover:enabled {
  background: var(--ui-info-bg);
  color: var(--ui-primary);
}
.secondary {
  display: block;
  color: var(--ui-muted);
  font-size: var(--ui-text-xs);
}
.objectives {
  color: var(--ui-muted);
  font-size: var(--ui-text-xs);
  font-variant-numeric: tabular-nums;
}
.objectives strong {
  color: var(--ui-ink);
  font-weight: 550;
}

@container backups (max-width:74rem) {
  .backup-table :deep([data-column="data_availability_class"]) {
    display: none;
  }
  .compact-class {
    display: inline;
  }
  .backup-table :deep([data-column="project"]) {
    width: 13.5%;
  }
  .actions-heading {
    display: none;
  }
  .backup-table :deep(th[data-column="actions"]) {
    padding-inline: 0 0.375rem;
  }
  .compact-sort {
    position: relative;
    display: flex;
    justify-content: flex-end;
    align-items: center;
  }
  /* Use the column's own sort indicator when its heading is still visible. */
  .compact-sort span {
    display: var(--sort-prompt, flex);
    position: absolute;
    inset: 0;
    justify-content: flex-end;
    align-items: center;
    gap: 0.125rem;
    pointer-events: none;
    background: var(--ui-subtle);
  }
  .compact-sort[data-key="data_availability_class"] {
    --sort-prompt: none;
    --sort-direction: inline-flex;
  }
  .compact-sort select {
    cursor: pointer;
    background: transparent;
    height: 2.125rem;
    font: inherit;
    min-width: 0;
    width: 100%;
    text-align: end;
  }
  .compact-sort:has(button) select {
    color: var(--ui-primary);
    appearance: none;
    font-size: var(--ui-text-xs);
  }
  .compact-sort .ui-button {
    display: var(--sort-direction, none);
    width: 1.5rem;
    flex-shrink: 0;
    color: var(--ui-primary);
  }
}
@container backups (max-width:69rem) {
  .compact-sort[data-key="recovery_point_objective"] {
    --sort-prompt: none;
    --sort-direction: inline-flex;
  }
  .backup-table :deep([data-column="recovery_point_objective"]) {
    display: none;
  }
  .backup-table :deep([data-column="project"]) {
    width: 9rem;
  }
  .backup-table :deep([data-column="destination"]) {
    width: 20%;
  }
}
@container backups (max-width:63rem) {
  .compact-sort[data-key="destination"] {
    --sort-prompt: none;
    --sort-direction: inline-flex;
  }
  .backup-table :deep([data-column="destination"]) {
    display: none;
  }
  .backup-table :deep([data-column="project"]) {
    width: 18%;
  }
}
@container backups (max-width:51rem) {
  .compact-sort[data-key="created"] {
    --sort-prompt: none;
    --sort-direction: inline-flex;
  }
  .backup-table :deep([data-column="created"]) {
    display: none;
  }
  .backup-table :deep([data-column="project"]) {
    width: 9rem;
  }
}
@container backups (max-width:43rem) {
  .compact-sort[data-key="project"] {
    --sort-prompt: none;
    --sort-direction: inline-flex;
  }
  .backup-table :deep([data-column="project"]) {
    display: none;
  }
  .backup-table :deep(:is(th, td)) {
    padding-inline: 0.375rem;
  }
  .backup-table :deep([data-column="select"]) {
    width: 2.5rem;
    padding-inline: 0.25rem 0;
  }
  .backup-table :deep([data-column="status"]) {
    width: 8rem;
  }
  .backup-table :deep([data-column="schedule"]) {
    width: 5.75rem;
  }
  .backup-table :deep(td[data-column="actions"]) {
    padding-inline: 0 0.75rem;
  }
}
@container backups (max-width:32rem) {
  .backup-table :deep(table),
  .backup-table :deep(thead),
  .backup-table :deep(tbody) {
    display: block;
  }
  .backup-table :deep(thead) {
    position: sticky;
    top: 0;
    z-index: 1;
  }
  .backup-table :deep(thead tr) {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding-inline: 0.875rem 0.5rem;
    background: var(--ui-subtle);
    border-block-end: 1px solid var(--ui-border);
  }
  .backup-table :deep(thead th) {
    display: none;
    position: static;
    border: 0;
    background: transparent;
    box-shadow: none;
  }
  .backup-table :deep(thead th:is([data-column="select"], [data-column="actions"])) {
    display: flex;
    align-items: center;
    width: auto;
    padding: 0;
  }
  .page-select {
    gap: 0.625rem;
    font-weight: 550;
  }
  .page-select span {
    display: inline;
  }
  .compact-sort {
    margin-right: 0.5rem;
    --sort-prompt: none;
    --sort-direction: inline-flex;
  }
  .compact-sort select {
    width: auto;
  }
  .compact-sort:has(button) select {
    font-size: inherit;
    appearance: auto;
  }
  .backup-table :deep(tbody tr) {
    display: grid;
    grid-template-columns: 1.125rem minmax(0, 1fr) auto;
    grid-template-areas: "select source status" "select schedule actions";
    align-items: start;
    gap: 0.125rem 0.625rem;
    padding: 0.75rem 0.875rem;
  }
  .backup-table :deep(tbody tr td[data-column]) {
    width: auto;
    min-width: 0;
    padding: 0;
  }
  .backup-table :deep(td[data-column="select"]) {
    grid-area: select;
  }
  .backup-table :deep(.ui-checkbox) {
    min-height: 1.5rem;
  }
  .backup-table :deep(td[data-column="source"]) {
    grid-area: source;
  }
  .backup-table :deep(td[data-column="status"]) {
    grid-area: status;
    justify-self: end;
  }
  .backup-table :deep(tbody tr td[data-column="schedule"]) {
    grid-area: schedule;
    padding-inline-start: 2.5rem;
    align-self: center;
    font-size: var(--ui-text-xs);
  }
  .backup-table :deep(td[data-column="actions"]) {
    grid-area: actions;
    place-self: end;
  }
  .secondary {
    display: inline;
    white-space: nowrap;
  }
  .secondary::before {
    content: " · ";
  }
}
@container backups (max-width:20rem) {
  .backup-table :deep(tbody tr td[data-column="schedule"]) {
    padding-inline-start: 0;
  }
}
@container backups (max-width:22rem) {
  .backup-table :deep(.ui-pagination) {
    gap: 0.25rem;
    padding-inline: 0.5rem;
  }
  .backup-table :deep(.ui-pagination label) {
    gap: 0.25rem;
  }
}
</style>
