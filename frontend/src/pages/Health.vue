<script setup lang="ts">
import HealthSources from "@/components/HealthSources.vue";
import { useBackupRequest } from "@/components/useBackupRequest";
import { backupError, formatBackupTime } from "@/helpers/backups";
import { locale, t } from "@/i18n";
import { DefaultService, HealthIndicator } from "@/models/api";
import { usePrincipalStore } from "@/stores";
import { type PageRequest, UiBadge, UiButton, UiCard, UiPageHeader, UiSelect } from "@company/ui";
import {
  CalendarClock,
  CircleAlert,
  CircleHelp,
  FileWarning,
  Info,
  RefreshCw,
  ShieldAlert,
  TimerOff,
  X,
} from "@lucide/vue";
import { computed, ref, watch } from "vue";

const store = usePrincipalStore();
const projects = computed(() => store.principal.getProjects().sort());
const project = ref<string>();
const indicator = ref<HealthIndicator>();
const metrics = [
  { key: HealthIndicator.UNRESOLVED_SOURCES, icon: CircleAlert, tone: "danger" },
  { key: HealthIndicator.STUCK_JOBS, icon: TimerOff, tone: "danger" },
  { key: HealthIndicator.OVERDUE_BACKUPS, icon: CalendarClock, tone: "warning" },
  { key: HealthIndicator.RPO_AT_RISK_SOURCES, icon: ShieldAlert, tone: "warning" },
  { key: HealthIndicator.RPO_UNKNOWN_SOURCES, icon: CircleHelp, tone: "neutral" },
  { key: HealthIndicator.FAILED_JOBS_IN_WINDOW, icon: FileWarning, tone: "info" },
] as const;
const number = computed(() => new Intl.NumberFormat(locale.value));
const page = ref(1);
const size = ref(10);
const filterKey = computed(() => JSON.stringify([project.value, indicator.value]));
watch(filterKey, () => (page.value = 1));
function changePage(request: PageRequest) {
  page.value = request.page;
  size.value = request.pageSize;
}
const {
  data: report,
  loading,
  error,
  retry,
} = useBackupRequest(
  () => ({ project: project.value, indicator: indicator.value, page: page.value - 1, size: size.value }),
  (query) => DefaultService.getBackupHealth(query.project, query.indicator, query.page, query.size),
  (reason) => backupError(reason, t("health.error")),
);
</script>

<template>
  <UiPageHeader :title="t('health.title')" class="heading">
    <p role="status">
      <template v-if="report">
        {{ t("backup.count", report.totals.total_backups) }} ·
        {{ t("health.updated", { time: formatBackupTime(report.as_of) }) }}
      </template>
      <template v-else-if="loading">{{ t("health.loading") }}</template>
    </p>
    <template #actions>
      <UiSelect
        v-model="project"
        :options="projects"
        :label="t('backup.byProject')"
        hide-label
        :placeholder="t('backup.allProjects')"
      />
      <UiButton variant="outline" :loading="loading" @click="retry">
        <RefreshCw v-if="!loading" aria-hidden="true" />{{ t("common.refresh") }}
      </UiButton>
    </template>
  </UiPageHeader>

  <div class="metrics" role="group" :aria-label="t('health.filter')">
    <button
      v-for="{ key, icon, tone } in metrics"
      :key="key"
      type="button"
      :aria-pressed="indicator === key"
      :data-tone="report?.totals[key] ? tone : 'neutral'"
      @click="indicator = indicator === key ? undefined : key"
    >
      <span class="value">
        <span class="symbol"><component :is="icon" :size="19" aria-hidden="true" /></span>
        {{ report ? number.format(report.totals[key]) : "—" }}
      </span>
      {{ t(`health.${key}`) }}
    </button>
  </div>

  <UiCard flush class="health-card">
    <template #header>
      <div class="flex flex-wrap items-center gap-2">
        <h2 class="text-base">{{ t("health.sources") }}</h2>
        <UiBadge v-if="report" tone="info">{{ number.format(report.matching_rows) }}</UiBadge>
        <UiButton
          v-if="indicator"
          variant="outline"
          size="sm"
          :aria-label="t('health.clear')"
          @click="indicator = undefined"
        >
          {{ t(`health.${indicator}`) }} <X aria-hidden="true" />
        </UiButton>
      </div>
      <details class="guide">
        <summary><Info :size="16" aria-hidden="true" />{{ t("health.help") }}</summary>
        <p>{{ t("health.failuresHelp") }}</p>
        <p>{{ t("health.scheduleHelp") }}</p>
        <p>{{ t("health.rpoHelp") }}</p>
      </details>
      <p class="basis-full text-muted-foreground">{{ t("health.evidence") }}</p>
    </template>
    <HealthSources
      :error="error"
      :report="report"
      :filter-key="filterKey"
      :loading="loading"
      @retry="retry"
      @page-change="changePage"
      @clear="indicator = undefined"
    />
  </UiCard>
</template>

<style scoped>
.heading p {
  margin-top: var(--ui-space-1);
  min-height: 1.5em;
}
.heading :deep(.ui-field) {
  width: clamp(12rem, 22vw, 22rem);
}
.metrics {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: var(--ui-space-3);
  margin-bottom: var(--ui-space-5);
}
.metrics button {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--ui-space-2);
  padding: var(--ui-space-4);
  border-radius: var(--ui-radius-lg);
  border: 1px solid var(--ui-border);
  background: var(--ui-surface);
  color: var(--ui-muted);
  font-weight: 600;
  box-shadow: var(--ui-shadow);
  text-align: left;
  cursor: pointer;
}
.metrics button:hover,
.metrics button[aria-pressed="true"] {
  border-color: var(--ui-primary);
  color: var(--ui-primary);
}
.metrics button[aria-pressed="true"] {
  box-shadow: inset 0 0 0 1px var(--ui-primary);
  background: var(--ui-subtle);
}
.value,
.guide summary {
  display: flex;
  align-items: center;
  gap: var(--ui-space-2);
}
.value {
  font: 600 1.625rem/1.2 var(--ui-font-heading);
  font-variant-numeric: tabular-nums;
  color: var(--ui-ink);
  overflow-wrap: anywhere;
}
.symbol {
  display: grid;
  place-items: center;
  width: 2rem;
  height: 2rem;
  border-radius: var(--ui-radius);
  color: var(--ui-muted);
  background: var(--ui-subtle);
}
[data-tone="danger"] .symbol {
  background: var(--ui-danger-bg);
  color: var(--ui-danger);
}
[data-tone="warning"] .symbol {
  background: var(--ui-warning-bg);
  color: var(--ui-warning);
}
[data-tone="info"] .symbol {
  background: var(--ui-info-bg);
  color: var(--ui-info);
}
.health-card :deep(.ui-card-header) {
  gap: var(--ui-space-2);
}
.guide summary {
  cursor: pointer;
  font-weight: 600;
  color: var(--ui-primary);
}
.guide[open] {
  flex-basis: 100%;
}
.guide p {
  margin-top: var(--ui-space-2);
  max-width: 95ch;
}
@media (max-width: 70rem) {
  .metrics {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}
@media (max-width: 42rem) {
  .metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--ui-space-2);
  }
  .metrics button {
    padding: var(--ui-space-3);
    gap: var(--ui-space-1);
  }
  .heading :deep(.ui-actions) {
    width: 100%;
  }
  .heading :deep(.ui-field) {
    flex: 1;
    min-width: 0;
  }
}
</style>
