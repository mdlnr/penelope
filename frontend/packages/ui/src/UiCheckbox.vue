<script setup lang="ts">
import { useId } from "vue";

defineOptions({ inheritAttrs: false });
defineProps<{ label: string; hideLabel?: boolean; hint?: string; disabled?: boolean }>();
const model = defineModel<boolean>();
const id = useId();
</script>

<template>
  <label class="ui-checkbox">
    <input
      v-bind="$attrs"
      type="checkbox"
      v-model="model"
      :disabled="disabled"
      :aria-describedby="hint ? id : undefined"
    />
    <span :class="{ 'ui-sr-only': hideLabel }"
      >{{ label }}
      <span v-if="hint" :id="id" class="ui-hint">{{ hint }}</span>
    </span>
  </label>
</template>
