<script setup lang="ts">
import BackupDialog from "@/components/BackupDialog.vue";
import BackupJobs from "@/components/BackupJobs.vue";
import JobIdentifier from "@/components/JobIdentifier.vue";
import JobTime from "@/components/JobTime.vue";
import SourceName from "@/components/SourceName.vue";
import { useBackup } from "@/components/useBackup";
import { sourceLabels, strategyName } from "@/helpers/backupList";
import { formatBackupTime, statusLabels } from "@/helpers/backups";
import { jobLabels } from "@/helpers/jobs";
import { t } from "@/i18n";
import { type BackupHealth, type HealthSource } from "@/models/api";
import { type PageRequest, type TableColumn, UiBadge, UiButton, UiDataTable, UiEmptyState } from "@company/ui";
import { Archive, ChevronRight, History, SearchX, TriangleAlert } from "@lucide/vue";
import { computed, ref, shallowRef, useId, watch } from "vue";

const props = defineProps<{ report?: BackupHealth; loading: boolean; filterKey: string; error: string }>();
defineEmits<{ pageChange: [page: PageRequest]; clear: []; retry: [] }>();
const columns = computed<TableColumn<HealthSource>[]>(() => [
  { key: "source", label: t("common.source") },
  { key: "issues", label: t("health.issues") },
  { key: "schedule", label: t("common.schedule") },
  { key: "success", label: t("health.success") },
  { key: "rpo", label: "RPO" },
  { key: "jobs", label: t("dialog.jobsTab"), hideLabel: true, align: "end" },
]);
const total = ref(0);
const expanded = ref("");
const detailsId = useId();
const rowKey = (row: HealthSource) => JSON.stringify([row.backup_id, row.source]);
const isExpanded = (row: HealthSource) => expanded.value === rowKey(row);
function scheduleDetail(row: HealthSource) {
  const state = ["paused", "deleted", "deleting"].includes(row.schedule) ? "" : statusLabels.value[row.state];
  return [state, strategyName(row)].filter(Boolean).join(" · ");
}
function sourceName(row: HealthSource) {
  return [row.dataset, row.source !== row.dataset && row.source].filter(Boolean).join(".") || t("jobs.unknownSource");
}
// Keep the table's page while a replacement page is in flight.
watch(
  () => props.report,
  (report) => {
    expanded.value = "";
    if (report) total.value = report.matching_rows;
  },
  { immediate: true },
);

const selected = shallowRef<HealthSource>();
const { backup, loading: jobsLoading, loadError, reload } = useBackup(() => selected.value?.backup_id);
const open = computed({
  get: () => !!selected.value,
  set: (value) => {
    if (!value) selected.value = undefined;
  },
});
</script>

<template>
  <UiDataTable
    class="sources"
    :label="t('health.sources')"
    :rows="report?.sources ?? []"
    :columns="columns"
    :page-size="10"
    :total="total"
    :reset-key="filterKey"
    :loading="loading"
    :row-key="rowKey"
    :is-expanded="isExpanded"
    @page-change="$emit('pageChange', $event)"
  >
    <template #source="{ row }">
      <button
        type="button"
        class="source"
        :aria-expanded="isExpanded(row)"
        :aria-controls="isExpanded(row) ? detailsId : undefined"
        @click="expanded = isExpanded(row) ? '' : rowKey(row)"
      >
        <ChevronRight :size="16" aria-hidden="true" />
        <span>
          <strong><SourceName :value="sourceName(row)" /></strong>
          <span class="secondary">{{ row.project }} · {{ sourceLabels[row.type] }}</span>
        </span>
      </button>
    </template>
    <template #issues="{ row }">
      <span class="mobile-label">{{ t("health.issues") }}</span>
      <div class="flex flex-wrap gap-1">
        <UiBadge v-if="row.failure === 'unresolved'" tone="danger" dot>{{ t("health.unresolved") }}</UiBadge>
        <UiBadge v-if="row.stuck_count" tone="danger">{{ t("health.stuck", row.stuck_count) }}</UiBadge>
        <UiBadge v-if="row.failure === 'resolved'" tone="success">{{ t("health.resolved") }}</UiBadge>
        <span v-if="!row.stuck_count && row.failure === 'none'" class="text-muted-foreground">—</span>
      </div>
      <span v-if="row.failed_jobs_in_window" class="secondary">{{
        t("health.failedCount", row.failed_jobs_in_window)
      }}</span>
    </template>
    <template #schedule="{ row }">
      <span class="mobile-label">{{ t("common.schedule") }}</span>
      <span
        :class="{
          'text-warning font-semibold': ['overdue', 'never_scheduled_overdue', 'source_missing'].includes(row.schedule),
        }"
        >{{ t(`healthSchedule.${row.schedule}`) }}</span
      >
      <span class="secondary">{{ scheduleDetail(row) }}</span>
    </template>
    <template #success="{ row }">
      <span class="mobile-label">{{ t("health.success") }}</span>
      <JobTime :value="row.last_success_job_created_at" />
    </template>
    <template #rpo="{ row }">
      <span class="mobile-label">RPO</span>
      <UiBadge
        :tone="row.rpo_evidence === 'at_risk' ? 'warning' : row.rpo_evidence === 'recent_job' ? 'info' : 'neutral'"
      >
        {{ t(`healthRpo.${row.rpo_evidence}`) }}
      </UiBadge>
      <span v-if="row.rpo_hours > 0 && row.rpo_evidence !== 'not_applicable'" class="secondary">{{
        t("health.target", { hours: row.rpo_hours })
      }}</span>
    </template>
    <template #jobs="{ row }">
      <UiButton
        variant="outline"
        size="sm"
        :aria-label="t('health.jobsFor', { name: sourceName(row), project: row.project })"
        @click="selected = row"
      >
        <History aria-hidden="true" />{{ t("dialog.jobsTab") }}
      </UiButton>
    </template>
    <template #row-details="{ row }">
      <dl :id="detailsId" class="details">
        <div>
          <dt>{{ t("health.backupId") }}</dt>
          <dd><JobIdentifier :value="row.backup_id" :label="t('health.backupId')" /></dd>
          <dt>{{ t("details.scheduled") }}</dt>
          <dd>{{ formatBackupTime(row.last_scheduled) }}</dd>
        </div>
        <div v-if="row.failure_job_id">
          <dt>{{ t("health.lastFailure") }} · {{ row.failure_status && jobLabels[row.failure_status] }}</dt>
          <dd>{{ formatBackupTime(row.failure_job_created_at) }}</dd>
          <dd><JobIdentifier :value="row.failure_job_id" :label="t('jobs.identifier')" /></dd>
        </div>
        <div v-if="row.oldest_stuck_job_id">
          <dt>{{ t("health.stuckSince") }}</dt>
          <dd>{{ formatBackupTime(row.stuck_since) }}</dd>
          <dd><JobIdentifier :value="row.oldest_stuck_job_id" :label="t('jobs.identifier')" /></dd>
        </div>
      </dl>
    </template>
    <template #empty>
      <UiEmptyState v-if="error" role="alert" :title="t('health.failed')" :description="error">
        <template #icon><TriangleAlert /></template>
        <UiButton variant="outline" @click="$emit('retry')">{{ t("common.tryAgain") }}</UiButton>
      </UiEmptyState>
      <UiEmptyState v-else-if="report?.totals.total_backups" :title="t('health.noMatches')">
        <template #icon><SearchX /></template>
        <UiButton variant="outline" @click="$emit('clear')">{{ t("health.clear") }}</UiButton>
      </UiEmptyState>
      <UiEmptyState v-else :title="t('backup.empty')" :description="t('backup.emptyHelp')">
        <template #icon><Archive /></template>
      </UiEmptyState>
    </template>
  </UiDataTable>
  <BackupDialog v-model="open" :backup="backup" :loading="jobsLoading" :load-error="loadError" @retry="reload">
    <template #default="{ backup: item }"
      ><BackupJobs :backup="item" :initial-search="selected?.dataset ? selected.source : undefined" read-only
    /></template>
    <template #footer
      ><UiButton variant="outline" @click="open = false">{{ t("common.close") }}</UiButton></template
    >
  </BackupDialog>
</template>

<style scoped>
.sources {
  container: sources / inline-size;
}
.sources :deep(table) {
  table-layout: fixed;
}
.sources :deep(.ui-table-scroll:has(tbody:empty)),
.sources:has(.ui-empty) :deep(.ui-pagination),
.mobile-label {
  display: none;
}
.sources :deep([data-column="source"]) {
  width: 28%;
}
.sources :deep([data-column="jobs"]) {
  width: 7rem;
}
.sources :deep(th) {
  background: var(--ui-subtle);
  white-space: normal;
}
.sources :deep(td) {
  overflow-wrap: anywhere;
}
.sources :deep(.ui-row-details) {
  background: var(--ui-subtle);
}
.source {
  display: flex;
  align-items: flex-start;
  gap: var(--ui-space-2);
  width: 100%;
  cursor: pointer;
  text-align: left;
}
.source svg {
  flex-shrink: 0;
  color: var(--ui-primary);
  margin-top: 0.125rem;
}
.source[aria-expanded="true"] svg {
  transform: rotate(90deg);
}
.source strong {
  color: var(--ui-primary);
  font-weight: 600;
}
.source:hover strong {
  text-decoration: underline;
}
.secondary,
.mobile-label,
dt {
  color: var(--ui-muted);
  font-size: var(--ui-text-xs);
}
.secondary {
  display: block;
  margin-top: 0.125rem;
}
.details {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 16rem), 1fr));
  gap: var(--ui-space-4);
  padding: var(--ui-space-2);
}
dt {
  font-weight: 600;
}
dd + dt {
  margin-top: var(--ui-space-2);
}
@container sources (max-width: 63rem) {
  .sources :deep(table),
  .sources :deep(tbody),
  .sources :deep(tr.ui-row-details) {
    display: block;
  }
  .sources :deep(thead) {
    position: absolute;
    clip-path: inset(50%);
    width: 1px;
    overflow: hidden;
  }
  .sources :deep(tbody tr:not(.ui-row-details)) {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: var(--ui-space-3);
    padding: var(--ui-space-4);
  }
  .sources :deep(tbody tr td),
  .sources :deep(tbody tr td[data-column]) {
    display: block;
    min-width: 0;
    padding: 0;
    width: auto;
  }
  .sources :deep([data-column="source"]) {
    grid-column: 1/4;
  }
  .sources :deep([data-column="jobs"]) {
    justify-self: end;
    grid-area: 1/4;
  }
  .mobile-label {
    display: block;
    margin-bottom: 0.25rem;
  }
  .details {
    padding: var(--ui-space-4);
  }
}
@container sources (max-width: 39rem) {
  .sources :deep(tbody tr:not(.ui-row-details)) {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .sources :deep(tbody tr td[data-column="source"]) {
    grid-area: 1/1/2/-1;
    padding-inline-end: 5.5rem;
  }
  .sources :deep([data-column="jobs"]) {
    grid-area: 1/2;
    justify-self: end;
  }
  .sources :deep(.ui-pagination) {
    gap: var(--ui-space-2);
  }
}
</style>
