<script setup lang="ts">
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from "reka-ui";

import type { Choice } from "./types";

defineProps<{ label: string; items: readonly Choice[] }>();
const model = defineModel<string>({ required: true });
</script>

<template>
  <TabsRoot v-model="model" class="ui-tabs">
    <TabsList :aria-label="label" class="ui-tab-list">
      <TabsTrigger v-for="item in items" :key="item.value" :value="item.value" :disabled="item.disabled">
        {{ item.label }}
      </TabsTrigger>
    </TabsList>
    <TabsContent v-for="item in items" :key="item.value" :value="item.value" class="ui-tab-panel">
      <slot :name="item.value"><slot :item="item" /></slot>
    </TabsContent>
  </TabsRoot>
</template>
