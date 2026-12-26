<script setup lang="ts">
import { type Backup, BackupStatus, DefaultService } from "@/models/api";
import { UiProgress, chartStyle } from "@company/ui";
import { computed, defineAsyncComponent } from "vue";

import { useBackupPreview } from "./useBackupPreview";

const VChart = defineAsyncComponent(() => import("./lineChart"));
const props = defineProps<{ backup?: Backup }>();
const excluded = [BackupStatus.FINISHED, BackupStatus.BACKUP_DELETED, BackupStatus.BACKUP_SOURCE_DELETED];
const { result, loading } = useBackupPreview(
  () => (props.backup?.status && excluded.includes(props.backup.status) ? undefined : props.backup),
  DefaultService.postBackupsCalculate,
  "Could not estimate backup costs.",
);
const costs = computed(() => result.value?.costs ?? []);
const size = computed(() => (costs.value[0]?.size_in_bytes ?? 0) / 2 ** 30);
const chartOptions = computed(() => ({
  ...chartStyle("purple"),
  tooltip: { trigger: "axis" },
  grid: { left: 65, right: 24, bottom: 52, top: 20 },
  xAxis: {
    type: "category",
    name: "Months",
    nameLocation: "middle",
    nameGap: 30,
    data: costs.value.map((point) => String(point.period)),
  },
  yAxis: { type: "value", name: "Cost (€)", nameLocation: "middle", nameGap: 46 },
  series: [
    {
      name: `Monthly cost for ${size.value.toFixed(2)} GB (€)`,
      type: "line",
      data: costs.value.map((point) => (point.cost == null ? null : Number(point.cost.toFixed(2)))),
    },
  ],
}));
</script>

<template>
  <section v-if="loading || costs.length">
    <h3 class="font-semibold">Cost prediction</h3>
    <UiProgress v-if="loading" label="Estimating costs" />
    <template v-else>
      <VChart :option="chartOptions" autoresize style="height: 16rem; width: 100%" />
      <details>
        <summary>Monthly estimates for {{ size.toFixed(2) }} GB</summary>
        <ul>
          <li v-for="point in costs" :key="point.period">
            Month {{ point.period }} — {{ point.cost?.toFixed(2) ?? "—" }} €
          </li>
        </ul>
      </details>
      <p class="text-muted-foreground">Estimates use current data volume. Additional writes increase costs.</p>
      <p v-if="size">
        Estimated network transfer for one full backup of {{ size.toFixed(2) }} GB:
        <strong>€{{ (0.02 * size).toFixed(2) }} – €{{ (0.05 * size).toFixed(2) }}</strong>
      </p>
    </template>
  </section>
</template>
