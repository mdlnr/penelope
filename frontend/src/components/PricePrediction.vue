<script setup lang="ts">
import { backupSchedule, formatDays } from "@/helpers/backups";
import { type StorageEstimate, formatCost } from "@/helpers/evaluation";
import { capitalize } from "@/helpers/filters";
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
  if (props.backup.type === BackupType.CLOUD_STORAGE)
    return "The estimate uses the size of the whole bucket. Path filters do not affect it.";
  const included = props.backup.bigquery_options?.table?.length;
  return included
    ? "The estimate uses the current size of the selected tables."
    : "The estimate uses the size of the whole dataset, including any excluded tables.";
});
const options = computed(() => {
  const style = chartStyle("purple");
  const { currency, points } = props.estimate;
  const tick = new Intl.NumberFormat("en-US", {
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
      name: "Month",
      nameLocation: "middle",
      nameGap: 25,
      data: points.map((point) => point.label),
      axisLabel: { formatter: (label: string) => label.replace("Month ", ""), showMaxLabel: true },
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
        name: "Storage",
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
    <table v-else aria-label="Monthly storage estimates">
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
      <dt>Source size</dt>
      <dd>{{ estimate.size }}</dd>
    </div>
    <template v-if="!months && !review">
      <div>
        <dt>Retention</dt>
        <dd>{{ retention ? formatDays(retention) : "Indefinite" }}</dd>
      </div>
      <div>
        <dt>Schedule</dt>
        <dd>{{ backupSchedule(backup) }}</dd>
      </div>
      <div v-if="destination">
        <dt>Storage</dt>
        <dd>{{ destination }}</dd>
      </div>
    </template>
    <div v-if="estimate.transfer">
      <dt>Transfer per full backup</dt>
      <dd>{{ estimate.transfer }}</dd>
    </div>
  </dl>
  <p v-if="estimate.points.some((point) => !point.currency)" class="currency-note">
    Some estimates have no currency code.
  </p>
  <details class="basis" :open="review && !months">
    <summary>
      <Info :size="16" aria-hidden="true" />How costs are estimated<ChevronDown :size="15" aria-hidden="true" />
    </summary>
    <p>{{ scope }} Additional writes can increase costs.</p>
    <p v-if="estimate.transfer">
      The transfer range uses €0.02 to €0.05 per GiB. It is separate from the storage estimate.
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
