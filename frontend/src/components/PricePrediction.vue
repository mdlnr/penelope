<script setup lang="ts">
import { backupSchedule, formatDays } from "@/helpers/backups";
import { type StorageEstimate, formatCost } from "@/helpers/evaluation";
import { capitalize } from "@/helpers/filters";
import { locale, t } from "@/i18n";
import { type Backup, BackupType } from "@/models/api";
import { chartStyle } from "@company/ui";
import { ChevronDown, Info } from "@lucide/vue";
import { computed, defineAsyncComponent } from "vue";

const VChart = defineAsyncComponent(() => import("./lineChart"));
const props = defineProps<{ backup: Backup; estimate: StorageEstimate; showTable: boolean; review?: boolean }>();
const months = computed(() => props.estimate.points.length > 1);
const retention = computed(
  () => props.backup.snapshot_options?.lifetime_in_days ?? props.backup.mirror_options?.lifetime_in_days,
);
const destination = computed(() => {
  const { storage_class, region, dual_region } = props.backup.target ?? {};
  return [storage_class && capitalize(storage_class.toLowerCase()), region, dual_region].filter(Boolean).join(" · ");
});
const scope = computed(() => {
  if (props.backup.type === BackupType.CLOUD_STORAGE) return t("cost.wholeBucket");
  const included = props.backup.bigquery_options?.table?.length;
  return included ? t("cost.selectedTables") : t("cost.wholeDataset");
});
const options = computed(() => {
  const style = chartStyle("purple");
  const { currency, points } = props.estimate;
  const tick = new Intl.NumberFormat(locale.value, {
    style: "currency",
    currency,
    notation: "compact",
    maximumSignificantDigits: 3,
  });
  return {
    ...style,
    animation: false,
    tooltip: {
      trigger: "axis",
      confine: true,
      valueFormatter: (value: number) => formatCost(value, currency),
    },
    grid: { left: 3, right: 12, bottom: 30, top: 14, containLabel: true },
    xAxis: {
      type: "category",
      name: t("cost.month"),
      nameLocation: "middle",
      nameGap: 25,
      data: points.map((point) => point.label),
      axisLabel: { formatter: (_: string, index: number) => String(points[index].period), showMaxLabel: true },
      axisLine: { lineStyle: { color: style.color[2] } },
      axisTick: { show: false },
      nameTextStyle: { color: style.textStyle.color },
    },
    yAxis: {
      type: "value",
      splitNumber: 4,
      axisLabel: { formatter: (value: number) => tick.format(value) },
      splitLine: { lineStyle: { color: style.color[2], type: "dashed" } },
    },
    series: [
      {
        name: t("details.storage"),
        type: "line",
        symbol: "circle",
        symbolSize: 6,
        lineStyle: { width: 2.5 },
        areaStyle: { opacity: 0.08 },
        data: points.map((point) => point.cost),
      },
    ],
  };
});
</script>

<template>
  <div v-if="months" class="forecast">
    <VChart v-if="estimate.canChart && !showTable" aria-hidden="true" :option="options" autoresize class="chart" />
    <table v-else :aria-label="t('cost.monthlyStorage')">
      <tbody :style="{ '--rows': Math.ceil(estimate.points.length / 2) }">
        <tr v-for="(point, index) in estimate.points" :key="index">
          <th scope="row">{{ point.label }}</th>
          <td>{{ point.amount }}</td>
        </tr>
      </tbody>
    </table>
  </div>
  <dl class="facts">
    <div v-if="estimate.size" class="volume">
      <dt>{{ t("cost.size") }}</dt>
      <dd>{{ estimate.size }}</dd>
    </div>
    <template v-if="!months && !review">
      <div>
        <dt>{{ t("common.retention") }}</dt>
        <dd>{{ retention ? formatDays(retention) : t("common.indefinite") }}</dd>
      </div>
      <div>
        <dt>{{ t("common.schedule") }}</dt>
        <dd>{{ backupSchedule(backup) }}</dd>
      </div>
      <div v-if="destination">
        <dt>{{ t("details.storage") }}</dt>
        <dd>{{ destination }}</dd>
      </div>
    </template>
    <div v-if="estimate.transfer">
      <dt>{{ t("cost.transfer") }}</dt>
      <dd>{{ estimate.transfer }}</dd>
    </div>
  </dl>
  <p v-if="estimate.points.some((point) => !point.currency)" class="currency-note">
    {{ t("cost.missingCurrency") }}
  </p>
  <details class="basis" :open="review && !months">
    <summary>
      <Info :size="16" aria-hidden="true" />{{ t("cost.how") }}<ChevronDown :size="15" aria-hidden="true" />
    </summary>
    <p>{{ scope }} {{ t("cost.writes") }}</p>
    <p v-if="estimate.transfer">
      {{ t("cost.range", { low: formatCost(0.02, "EUR"), high: formatCost(0.05, "EUR") }) }}
    </p>
  </details>
</template>

<style scoped>
.forecast {
  container: forecast / inline-size;
}
.chart {
  display: block;
  height: 12rem;
  width: 100%;
}
table {
  width: 100%;
  display: block;
  font-size: 0.8125rem;
}
tbody {
  display: grid;
  column-gap: 1.25rem;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  grid-template-rows: repeat(var(--rows), auto);
  grid-auto-flow: column;
}
tr,
.facts > div {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 0.25rem 0.625rem;
  border-top: 1px solid var(--ui-border);
  padding-block: 0.375rem;
}
th,
dt {
  color: var(--ui-muted);
  font-weight: 400;
  text-align: left;
}
td,
dd {
  text-align: right;
  font-weight: 600;
  margin-left: auto;
}
.facts > div {
  padding-block: 0.6875rem;
}
.facts .volume {
  display: none;
}
.basis {
  border-top: 1px solid var(--ui-border);
  font-size: 0.8125rem;
  color: var(--ui-muted);
}
summary {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding-block: 0.625rem;
  cursor: pointer;
  font-weight: 600;
  color: var(--ui-primary);
  list-style: none;
}
summary::-webkit-details-marker {
  display: none;
}
summary svg:last-child {
  margin-left: auto;
}
details[open] summary svg:last-child {
  transform: rotate(180deg);
}
.basis p + p {
  margin-top: 0.5rem;
}
.currency-note {
  color: var(--ui-warning);
  margin-bottom: var(--ui-space-2);
}
@container evaluation (max-width: 26rem) {
  .facts .volume {
    display: flex;
  }
}
@container forecast (max-width: 20rem) {
  tbody {
    column-gap: 0.75rem;
  }
  tr {
    gap: 0.125rem;
  }
}
</style>
