<script setup lang="ts">
import { date, time } from "@/i18n";
import { computed } from "vue";

const props = defineProps<{ value?: string }>();
const timestamp = computed(() => Date.parse(props.value ?? ""));
</script>

<template>
  <time v-if="Number.isFinite(timestamp)" :datetime="value" :title="value">
    {{ date.format(timestamp) }} <span>{{ time.format(timestamp) }}</span>
  </time>
  <span v-else>—</span>
</template>

<style scoped>
time {
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
time span {
  display: block;
  color: var(--ui-muted);
  font-size: var(--ui-text-xs);
}
@container jobs (max-width: 28rem) {
  time span {
    display: inline;
  }
}
</style>
