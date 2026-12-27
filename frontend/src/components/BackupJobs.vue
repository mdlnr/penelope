<script setup lang="ts">
import JobIdentifier from "@/components/JobIdentifier.vue";
import JobTime from "@/components/JobTime.vue";
import SourceName from "@/components/SourceName.vue";
import { useJobs } from "@/components/useJobs";
import { formatBackupTime, isDeleted } from "@/helpers/backups";
import { canRecover, jobFilters, jobKey, jobLabels, jobTones } from "@/helpers/jobs";
import { type Backup, BackupType, type Job } from "@/models/api";
import { type TableColumn, UiBadge, UiButton, UiDataTable, UiEmptyState, UiInput, UiSelect } from "@company/ui";
import {
  CalendarDays,
  ChevronRight,
  History,
  RefreshCw,
  Search,
  SearchX,
  SlidersHorizontal,
  Terminal,
  TriangleAlert,
  X,
} from "@lucide/vue";
import { computed, nextTick, ref, useId, watch } from "vue";

const props = defineProps<{ backup: Backup; recoverable?: boolean; restoring?: boolean; selectedId?: string }>();
const emit = defineEmits<{ restore: [job: Job] }>();
const panel = ref<HTMLElement>();
function focusSelection() {
  const root = panel.value;
  const selected = root?.querySelector<HTMLButtonElement>('button[aria-current="true"]');
  const latest = root?.querySelector<HTMLButtonElement>(".recovery-intro button:enabled");
  (selected ?? latest ?? root?.querySelector<HTMLInputElement>("input[type=search]"))?.focus();
}
defineExpose({ focusSelection });
const {
  search,
  status,
  recoveryDate,
  latest,
  filtering,
  filterKey,
  rows,
  total,
  loading,
  error,
  more,
  checked,
  changePage,
  reset,
  refresh,
  loadOlder,
  retry,
} = useJobs(props);
const columns: TableColumn<Job>[] = props.recoverable
  ? [
      { label: "Recovery point", key: "created", sortable: false },
      { label: "Table & job ID", key: "source", sortable: false },
      { label: "Commands", key: "outcome", align: "end", sortable: false },
    ]
  : [
      { label: "Source & job ID", key: "source", sortable: false },
      { label: "Created", key: "created", sortable: false },
      { label: "Updated", key: "updated", sortable: false },
      { label: "Status", key: "outcome", align: "end", sortable: false },
    ];

const expanded = ref("");
const dateOpen = ref(false);
const dateId = useId();
async function toggleDate() {
  dateOpen.value = !dateOpen.value;
  await nextTick();
  if (dateOpen.value) document.getElementById(dateId)?.focus();
}
function clearFilters() {
  reset();
  dateOpen.value = false;
  panel.value?.querySelector<HTMLInputElement>("input[type=search]")?.focus();
}
const detailsId = useId();
const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
const canRequestCommands = computed(
  () => !!props.backup.id && props.backup.type === BackupType.BIG_QUERY && !isDeleted(props.backup),
);
const isExpanded = (row: Job) => expanded.value === jobKey(row);
const statusName = computed(() => jobFilters.find((item) => item.value === status.value)?.label);
const hasMoreError = computed(() => !!error.value && more.value);
const noJobs = computed(() => (props.recoverable ? "No recoverable jobs" : "No jobs yet"));
const noMatches = computed(() => (props.recoverable ? "No matching recovery points" : "No matching jobs"));
const emptyTitle = computed(() =>
  error.value && !more.value ? "Unable to load jobs" : filtering.value ? noMatches.value : noJobs.value,
);
const emptyHint = computed(() => {
  if (error.value && !more.value) return error.value;
  if (filtering.value)
    return more.value ? "Try searching older jobs or clear the filters." : "Try another search or clear the filters.";
  return props.recoverable
    ? "Recovery points appear here when a backup job succeeds."
    : "Jobs will appear here after this backup starts.";
});

watch(filterKey, () => (expanded.value = ""));
function visibleRowsChanged(visible: readonly Job[]) {
  if (!visible.some(isExpanded)) expanded.value = "";
}
async function toggle(row: Job) {
  expanded.value = isExpanded(row) ? "" : jobKey(row);
  if (!expanded.value) return;
  await nextTick();
  document.getElementById(detailsId)?.scrollIntoView?.({ block: "nearest", inline: "nearest" });
}

function restore(row: Job) {
  if (!props.restoring && canRequestCommands.value && canRecover(row, props.backup.id)) emit("restore", row);
}
</script>

<template>
  <div ref="panel" class="job-list" :class="{ 'recovery-list': recoverable }">
    <slot name="intro" :total="total" :latest="latest" :loading="loading" />
    <div class="job-tools">
      <UiInput
        v-model="search"
        type="search"
        :label="recoverable ? 'Search recovery points' : 'Search jobs'"
        hide-label
        :placeholder="recoverable ? 'Table or job ID' : 'Search jobs'"
        :title="recoverable ? 'Search by table or job ID' : 'Search by source, job ID or Google Cloud job ID'"
      >
        <template #prefix><Search aria-hidden="true" /></template>
      </UiInput>
      <div
        v-if="!recoverable"
        class="status-picker"
        :class="{ active: status }"
        :title="statusName || 'Filter jobs by status'"
      >
        <UiSelect
          v-model="status"
          label="Filter jobs by status"
          hide-label
          placeholder="All statuses"
          :options="jobFilters"
        />
        <SlidersHorizontal :size="17" aria-hidden="true" />
      </div>
      <template v-else>
        <UiButton
          variant="outline"
          class="date-toggle"
          :class="{ active: recoveryDate }"
          aria-label="Filter by recovery date"
          :aria-expanded="dateOpen"
          :aria-controls="dateId"
          @click="toggleDate"
          ><CalendarDays aria-hidden="true"
        /></UiButton>
        <div class="date-picker" :class="{ 'date-open': dateOpen }">
          <UiInput
            :id="dateId"
            v-model="recoveryDate"
            type="date"
            label="Recovery date"
            hide-label
            :title="'Recovery date · ' + zone"
          />
          <span v-if="!recoveryDate" aria-hidden="true">All dates</span>
        </div>
      </template>
      <UiButton
        variant="outline"
        aria-label="Refresh jobs"
        title="Refresh jobs"
        :loading="loading"
        :disabled="restoring"
        @click="refresh"
      >
        <RefreshCw v-if="!loading" aria-hidden="true" /><span>Refresh</span>
      </UiButton>
    </div>
    <div v-if="filtering && !error && (checked || !loading)" class="job-results">
      <span role="status">
        <span v-if="statusName" class="active-filter">{{ statusName }} · </span>
        <span v-if="recoveryDate && !dateOpen" class="selected-date">{{ recoveryDate }} · </span>
        {{ rows.length }} {{ rows.length === 1 ? "match" : "matches" }}
        <template v-if="more"> · {{ checked }} jobs checked</template>
      </span>
      <UiButton v-if="more" size="sm" variant="outline" :disabled="loading" @click="loadOlder">
        Search older jobs
      </UiButton>
      <UiButton v-if="rows.length" variant="ghost" size="sm" title="Clear filters" @click="clearFilters">
        <X aria-hidden="true" /><span>Clear</span>
      </UiButton>
    </div>
    <div v-if="hasMoreError" role="alert" class="job-results">
      <span>Could not load older jobs. {{ error }}</span>
      <UiButton size="sm" variant="outline" @click="retry">Try again</UiButton>
    </div>
    <UiDataTable
      class="backup-jobs"
      :label="recoverable ? 'Recoverable jobs' : 'Backup jobs'"
      :columns="columns"
      :rows="rows"
      :total="filtering ? undefined : total"
      :reset-key="filterKey"
      :page-size="10"
      :loading="loading"
      :row-key="jobKey"
      :is-expanded="isExpanded"
      @page-change="changePage"
      @visible-rows="visibleRowsChanged"
    >
      <template #source="{ row }">
        <div class="job-source">
          <button
            v-if="!recoverable"
            type="button"
            class="source-toggle"
            :aria-label="
              ['Job details for ' + (row.source || 'unknown source'), row.id || row.foreign_job_id]
                .filter(Boolean)
                .join(' · ')
            "
            :title="isExpanded(row) ? 'Hide job details' : 'Show job details'"
            :aria-controls="isExpanded(row) ? detailsId : undefined"
            :aria-expanded="isExpanded(row)"
            @click="toggle(row)"
          >
            <ChevronRight :size="16" aria-hidden="true" />
            <strong :title="row.source">{{ row.source || "Unknown source" }}</strong>
          </button>
          <strong v-else :title="row.source">{{ row.source || "Unknown source" }}</strong>
          <JobIdentifier
            v-if="!recoverable && (row.foreign_job_id || row.id)"
            compact
            :value="row.foreign_job_id || row.id || ''"
            :label="row.foreign_job_id ? 'Google Cloud job ID' : 'job ID'"
          />
          <code v-else-if="recoverable" class="job-reference" :title="row.id">{{ row.id }}</code>
        </div>
      </template>
      <template #created="{ row }">
        <span class="time-label">{{ recoverable ? "Recovery point" : "Created" }}&nbsp;</span>
        <JobTime :value="row.created" />
      </template>
      <template #updated="{ row }"><JobTime :value="row.updated" /></template>
      <template #outcome="{ row }">
        <UiButton
          v-if="recoverable"
          variant="outline"
          size="sm"
          :disabled="restoring || !canRecover(row, backup.id)"
          :aria-label="'Preview commands for job ' + (row.id || row.source)"
          :aria-current="selectedId === row.id ? 'true' : undefined"
          @click="restore(row)"
        >
          Preview <ChevronRight aria-hidden="true" />
        </UiButton>
        <UiBadge v-else-if="row.status" dot :tone="jobTones[row.status]" :title="row.status">{{
          jobLabels[row.status] ?? row.status
        }}</UiBadge>
        <span v-else>—</span>
      </template>
      <template #row-details="{ row }">
        <div :id="detailsId" class="job-details">
          <dl>
            <div>
              <dt>Source</dt>
              <dd><SourceName :value="row.source || '—'" /></dd>
            </div>
            <div v-if="row.id">
              <dt>Job ID</dt>
              <dd><JobIdentifier :value="row.id" label="job ID" /></dd>
            </div>
            <div v-if="row.foreign_job_id">
              <dt>Google Cloud job ID</dt>
              <dd><JobIdentifier :value="row.foreign_job_id" label="Google Cloud job ID" /></dd>
            </div>
          </dl>
          <dl>
            <div>
              <dt>Created</dt>
              <dd>{{ formatBackupTime(row.created) }}</dd>
            </div>
            <div>
              <dt>Updated</dt>
              <dd>{{ formatBackupTime(row.updated) }}</dd>
            </div>
            <div v-if="row.deleted">
              <dt>Deleted</dt>
              <dd>{{ formatBackupTime(row.deleted) }}</dd>
            </div>
            <div>
              <dt>Time zone</dt>
              <dd>{{ zone }}</dd>
            </div>
          </dl>
          <UiButton
            v-if="canRequestCommands && canRecover(row, backup.id)"
            size="sm"
            variant="outline"
            @click="restore(row)"
          >
            <Terminal aria-hidden="true" />Get recovery commands
          </UiButton>
        </div>
      </template>
      <template #empty>
        <UiEmptyState :title="emptyTitle" :description="emptyHint" class="job-empty">
          <template #icon
            ><TriangleAlert v-if="error && !more" /><SearchX v-else-if="filtering" /><History v-else
          /></template>
          <UiButton v-if="error && !hasMoreError" variant="outline" @click="retry"
            ><RefreshCw aria-hidden="true" />Try again</UiButton
          >
          <UiButton v-else-if="filtering" variant="outline" @click="clearFilters">Clear filters</UiButton>
        </UiEmptyState>
      </template>
    </UiDataTable>
  </div>
</template>

<style scoped>
.job-list {
  --inset: var(--dialog-inset, 1rem);
  container: jobs / inline-size;
  height: 100%;
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.job-tools,
.job-results {
  display: flex;
  align-items: center;
  gap: var(--ui-space-3);
  padding: 0.875rem var(--inset);
}
.job-tools > :first-child {
  min-width: 0;
  flex: 1;
}
.date-picker {
  position: relative;
  width: 10.25rem;
}
.date-picker:not(:focus-within) > span {
  position: absolute;
  display: flex;
  align-items: center;
  inset: 2px 2.25rem 2px 0.75rem;
  pointer-events: none;
  background: var(--ui-surface);
  color: var(--ui-muted);
}
.date-picker:focus-within > span,
.job-tools .date-toggle,
.selected-date {
  display: none;
}
.status-picker {
  position: relative;
  width: 10.5rem;
}
.status-picker > svg,
.active-filter {
  display: none;
}
.job-results {
  flex-wrap: wrap;
  gap: var(--ui-space-1);
  padding-block: 0 0.625rem;
  color: var(--ui-muted);
  font-size: var(--ui-text-sm);
}
.job-results > span {
  flex: 1;
  min-width: 9rem;
  overflow-wrap: anywhere;
}
.job-results[role="alert"] {
  color: var(--ui-danger);
}
.job-results .ui-button {
  padding-inline: var(--ui-space-2);
}
.backup-jobs {
  display: flex;
  flex-direction: column;
  min-height: 0;
  flex: 1;
  border-top: 1px solid var(--ui-border);
}
.backup-jobs :deep(.ui-table-scroll) {
  flex: 1;
  overflow: auto;
  overscroll-behavior: contain;
  scroll-padding-block-start: 2.5rem;
}
.backup-jobs :deep(.ui-table-scroll:has(tbody:empty)) {
  display: none;
}
.backup-jobs :deep(.ui-empty) {
  margin-block: auto;
  overflow: auto;
  overflow-wrap: anywhere;
}
.backup-jobs :deep(.ui-pagination) {
  flex: none;
  padding: 0.625rem var(--inset);
  background: var(--ui-surface);
}
.backup-jobs :deep(table) {
  table-layout: fixed;
}
.backup-jobs :deep(th) {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--ui-subtle);
  height: 2.5rem;
  box-shadow: inset 0 -1px var(--ui-border);
  font-size: 0.8125rem;
}
.backup-jobs :deep(:is(th, td)) {
  padding-inline: 0.625rem;
}
.backup-jobs :deep(td) {
  padding-block: 0.5rem;
}
.backup-jobs :deep([data-column="source"]) {
  padding-inline-start: var(--inset);
}
.backup-jobs :deep(:is([data-column="created"], [data-column="updated"])) {
  width: 20%;
}
.backup-jobs :deep([data-column="outcome"]) {
  padding-inline-end: var(--inset);
  width: 10rem;
}
.backup-jobs :deep(tbody tr:hover) {
  background: color-mix(in srgb, var(--ui-subtle) 55%, var(--ui-surface));
}
.backup-jobs :deep(tbody tr:is([data-expanded], .ui-row-details, :has([aria-current="true"]))) {
  background: var(--ui-subtle);
  box-shadow: inset 3px 0 var(--ui-primary);
}
.backup-jobs :deep(.ui-row-details) {
  border-top: 0;
}
.backup-jobs :deep(.ui-row-details td) {
  padding: 0 var(--inset) 0.875rem;
}
.job-source {
  min-width: 0;
  padding-inline-start: 1.5rem;
}
.source-toggle {
  display: flex;
  align-items: center;
  width: calc(100% + 1.5rem);
  margin-inline-start: -1.5rem;
  gap: 0.5rem;
  cursor: pointer;
  min-height: 1.5rem;
  text-align: left;
}
.source-toggle svg {
  color: var(--ui-muted);
  flex-shrink: 0;
}
.source-toggle[aria-expanded="true"] svg {
  transform: rotate(90deg);
}
.job-source strong,
.job-reference {
  display: block;
  white-space: nowrap;
  text-overflow: ellipsis;
  overflow: hidden;
}
.job-source strong {
  font-size: 0.9375rem;
  font-weight: 650;
}
.source-toggle:is(:hover, [aria-expanded="true"]),
.source-toggle[aria-expanded="true"] svg {
  color: var(--ui-primary);
}
.recovery-list .job-source {
  padding: 0.125rem 0;
}
.recovery-list .backup-jobs :deep([data-column="source"]) {
  padding-inline-start: 0.625rem;
}
.recovery-list .backup-jobs :deep([data-column="created"]) {
  padding-inline-start: var(--inset);
  width: 30%;
}
.recovery-list .backup-jobs :deep([data-column="outcome"]) {
  width: 8.75rem;
}
.recovery-list .backup-jobs :deep(td[data-column="created"] time) {
  font-weight: 600;
}
.recovery-list .backup-jobs :deep(td[data-column="created"] time span) {
  font-weight: 400;
}
.recovery-list .backup-jobs :deep(td[data-column="outcome"] button) {
  color: var(--ui-primary);
  border-color: var(--ui-border);
  gap: 0.25rem;
  padding-inline: 0.625rem;
}
.job-reference,
.time-label {
  color: var(--ui-muted);
  font-size: var(--ui-text-xs);
}
.time-label {
  display: none;
}
.job-details {
  border-top: 1px solid var(--ui-border);
  scroll-margin-block-end: 0.875rem;
  padding-top: 0.75rem;
  display: grid;
  grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr);
  gap: 0.75rem 1.5rem;
  overflow-wrap: anywhere;
}
.job-details dl {
  display: grid;
  align-content: start;
  gap: 0.375rem;
  min-width: 0;
}
.job-details dt {
  color: var(--ui-muted);
  font-size: var(--ui-text-xs);
  font-weight: 600;
}
.job-details > button {
  justify-self: start;
  grid-column: 1 / -1;
}
@container jobs (max-width: 40rem) {
  .job-tools {
    gap: 0.5rem;
    padding-block: 0.75rem;
  }
  .job-tools > button {
    width: 2.5rem;
    padding: 0;
  }
  .job-tools > button span {
    display: none;
  }
  .backup-jobs :deep([data-column="updated"]) {
    display: none;
  }
  /* Keep the detail row full-width even when the Updated column is hidden. */
  .backup-jobs :deep(:is(table, thead, tbody, .ui-row-details, .ui-row-details td)) {
    display: block;
  }
  .backup-jobs :deep(thead) {
    position: sticky;
    top: 0;
    z-index: 1;
  }
  .backup-jobs :deep(tr:not(.ui-row-details)) {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 8rem 9.25rem;
    align-items: center;
  }
  .recovery-list .backup-jobs :deep(tr:not(.ui-row-details)) {
    grid-template-columns: 8.75rem minmax(0, 1fr) 7.5rem;
  }
  .recovery-list .backup-jobs :deep(:is(td, th)[data-column]),
  .backup-jobs :deep(:is(td, th)[data-column]) {
    width: auto;
    min-width: 0;
  }
  .backup-jobs :deep(th:not([data-column="updated"])) {
    position: static;
    display: flex;
    align-items: center;
  }
  .backup-jobs :deep(th[data-column="outcome"]) {
    justify-content: flex-end;
  }
  .job-details {
    grid-template-columns: minmax(0, 1fr) 12rem;
    gap: var(--ui-space-3);
  }
}
@container jobs (max-width: 28rem) {
  .status-picker {
    width: 8.5rem;
  }
  .job-tools :deep(.ui-control) {
    font-size: var(--ui-text-sm);
  }
  .job-tools :deep(select) {
    padding-inline: 0.5rem 1.625rem;
  }
  .job-tools :deep(.ui-select-icon) {
    inset-inline-end: 0.375rem;
  }
  .job-tools :deep(.ui-input-prefix) {
    inset-inline-start: 0.5rem;
  }
  .job-tools :deep(.ui-input-prefix + input) {
    padding-inline: 2rem 0.375rem;
  }
  .backup-jobs :deep(.ui-table-scroll) {
    scroll-padding-block-start: 0;
  }
  .backup-jobs :deep(thead) {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
  .recovery-list .backup-jobs :deep(tbody tr:not(.ui-row-details)),
  .backup-jobs :deep(tbody tr:not(.ui-row-details)) {
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas: "source outcome" "created created";
    column-gap: var(--ui-space-2);
    padding: 0.625rem var(--inset);
  }
  .recovery-list .backup-jobs :deep(tbody td[data-column]),
  .backup-jobs :deep(tbody td[data-column]) {
    padding: 0;
    width: auto;
    min-width: 0;
  }
  .backup-jobs :deep(td[data-column="source"]) {
    grid-area: source;
  }
  .backup-jobs :deep(td[data-column="outcome"]) {
    grid-area: outcome;
    align-self: start;
  }
  .backup-jobs :deep(tbody td[data-column="created"]) {
    grid-area: created;
    font-size: var(--ui-text-xs);
    color: var(--ui-muted);
  }
  .job-list:not(.recovery-list) .backup-jobs :deep(tbody td[data-column="created"]) {
    padding-inline-start: 1.5rem;
  }
  .time-label {
    display: inline;
  }
  .job-details {
    grid-template-columns: minmax(0, 1fr);
    gap: 0.375rem;
  }
  .job-details dl + dl > div {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 0.5rem;
  }
  .job-details dd {
    font-size: 0.8125rem;
  }
  .job-details button {
    margin-top: 0.5rem;
  }
}
@container jobs (max-width: 25rem) {
  .recovery-list .job-tools {
    flex-wrap: wrap;
  }
  .job-tools .date-toggle {
    display: inline-flex;
  }
  .date-toggle.active {
    color: var(--ui-primary);
    border-color: var(--ui-primary);
    background: var(--ui-subtle);
  }
  .date-picker {
    order: 1;
    width: 100%;
  }
  .date-picker:not(.date-open) {
    display: none;
  }
  .selected-date {
    display: inline;
  }
  .status-picker {
    width: 2.5rem;
  }
  .status-picker :deep(select) {
    padding: 0;
    color: transparent;
    cursor: pointer;
  }
  .status-picker :deep(option) {
    color: var(--ui-ink);
    background: var(--ui-surface);
  }
  .status-picker :deep(.ui-select-icon) {
    display: none;
  }
  .status-picker > svg {
    display: block;
    position: absolute;
    inset: 0;
    margin: auto;
    pointer-events: none;
  }
  .status-picker.active :deep(select) {
    border-color: var(--ui-primary);
    background: var(--ui-subtle);
  }
  .status-picker.active > svg,
  .active-filter {
    display: inline;
    color: var(--ui-primary);
  }
}
@container jobs (max-width: 22rem) {
  .job-results > span {
    min-width: 7rem;
  }
  .job-results button + button span {
    position: absolute;
    clip-path: inset(50%);
  }
  .backup-jobs :deep(.ui-pagination) {
    padding-inline: 0.5rem;
    gap: 0.25rem;
  }
  .backup-jobs :deep(.ui-pagination label) {
    gap: 0.25rem;
  }
}
@container job-panel (max-height: 28rem) {
  .job-tools {
    padding-block: 0.5rem;
  }
  .job-results {
    padding-bottom: 0.375rem;
  }
  .backup-jobs :deep(.ui-empty) {
    padding-block: 0.5rem;
    gap: 0.25rem;
  }
  .backup-jobs :deep(.ui-empty-icon) {
    display: none;
  }
  .backup-jobs :deep(.ui-empty p) {
    margin-bottom: 0;
  }
}
/* Use one scrolling panel if the dialog has too little room for a pinned pager. */
@container job-panel (max-height: 25rem) {
  .job-list {
    height: auto;
    min-height: 100%;
  }
  .backup-jobs :deep(.ui-table-scroll) {
    overflow: visible;
  }
  .job-details {
    scroll-margin-block-start: 2.5rem;
  }
}
</style>
