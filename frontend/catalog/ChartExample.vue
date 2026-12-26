<script setup lang="ts">
import { chartStyle } from "@company/ui";
import { BarChart } from "echarts/charts";
import { GridComponent, LegendComponent, TooltipComponent } from "echarts/components";
import { use } from "echarts/core";
import { SVGRenderer } from "echarts/renderers";
import VChart from "vue-echarts";

use([BarChart, GridComponent, LegendComponent, TooltipComponent, SVGRenderer]);
const { palette } = defineProps<{ palette: "purple" | "teal" }>();
defineEmits<{ copy: [value: string] }>();
const data = [
  [4.3, 2.5, 3.5, 4.5],
  [2.4, 4.4, 1.8, 2.8],
  [2, 2, 3, 5],
];
const style = chartStyle(palette);
const option = {
  ...style,
  textStyle: { ...style.textStyle, color: "#030303" },
  tooltip: { trigger: "axis" },
  grid: { left: 32, right: 12, top: 25, bottom: 46 },
  xAxis: { type: "category", data: ["Q1", "Q2", "Q3", "Q4"], show: false },
  yAxis: {
    type: "value",
    max: 6,
    interval: 1,
    axisLabel: { color: "#030303" },
    splitLine: { lineStyle: { color: "#818181", width: 0.6 } },
  },
  legend: { bottom: 0, icon: "rect", itemHeight: 9, itemWidth: 9, textStyle: { color: "#030303", fontSize: 12 } },
  series: data.map((values, index) => ({
    type: "bar",
    name: "Data series " + (index + 1),
    data: values,
    barGap: "0%",
    barCategoryGap: "42%",
    label: {
      show: true,
      position: "top",
      color: "#030303",
      formatter: ({ value }: { value: number }) => value.toLocaleString("de-DE"),
    },
  })),
};
</script>
<template>
  <article data-theme="light">
    <h3 :style="{ color: style.color[0] }">{{ palette === "purple" ? "Purple" : "Green teal" }}</h3>
    <VChart :option="option" :init-options="{ renderer: 'svg' }" autoresize class="chart" />
    <div class="series">
      <button
        v-for="(hex, i) in style.color"
        :key="hex"
        :aria-label="'Copy ' + palette + ' series ' + (i + 1) + ' token'"
        @click="$emit('copy', 'var(--ui-chart-' + palette + '-' + (i + 1) + ')')"
      >
        {{ hex.toUpperCase() }}
      </button>
    </div>
  </article>
</template>
<style scoped>
article {
  min-width: 0;
  background: var(--ui-white);
  padding: 20px 8px;
  border-radius: var(--ui-radius-lg);
}
h3 {
  font: 600 1.5rem/1.3 var(--ui-font-heading);
  text-align: center;
  margin: 0;
}
.chart {
  height: auto;
  aspect-ratio: 1.8;
  min-height: 245px;
}
.series {
  display: flex;
  justify-content: space-evenly;
  margin-top: 14px;
}
button {
  font: var(--ui-text-xs) var(--ui-mono);
  color: var(--ui-purple);
  background: var(--ui-subtle);
  border: none;
  border-radius: var(--ui-radius);
  padding: 6px;
  cursor: pointer;
}
button:hover {
  text-decoration: underline;
}
</style>
