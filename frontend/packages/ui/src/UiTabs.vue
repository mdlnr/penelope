<script setup lang="ts">
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from "reka-ui";
import { reactive, watch } from "vue";

import type { Choice } from "./types";

const props = defineProps<{ label: string; items: readonly Choice[]; keepMounted?: readonly string[] }>();
const model = defineModel<string>({ required: true });
const retained = reactive(new Set<string>());
watch(
  model,
  (value) => {
    if (props.keepMounted?.includes(value)) retained.add(value);
  },
  { immediate: true },
);
</script>

<template>
  <TabsRoot v-model="model" class="ui-tabs" :unmount-on-hide="!keepMounted?.length">
    <TabsList :aria-label="label" class="ui-tab-list">
      <TabsTrigger v-for="item in items" :key="item.value" :value="item.value" :disabled="item.disabled">
        {{ item.label }}
      </TabsTrigger>
    </TabsList>
    <TabsContent v-for="item in items" :key="item.value" :value="item.value" class="ui-tab-panel">
      <slot v-if="!keepMounted?.length || item.value === model || retained.has(item.value)" :name="item.value"
        ><slot :item="item"
      /></slot>
    </TabsContent>
  </TabsRoot>
</template>
