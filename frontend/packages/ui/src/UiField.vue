<script setup lang="ts">
import { useId } from "vue";

import type { FieldProps } from "./types";

const props = defineProps<FieldProps>();
const generatedId = useId();
</script>

<template>
  <div class="ui-field">
    <label :for="props.id ?? generatedId" :class="{ 'ui-sr-only': hideLabel }">
      {{ label }}<span v-if="required" class="ui-required" aria-hidden="true"> *</span>
    </label>
    <slot :id="props.id ?? generatedId" :describedby="hint || error ? generatedId + '-help' : undefined" />
    <span v-if="error" :id="generatedId + '-help'" class="ui-field-error" role="alert">{{ error }}</span>
    <span v-else-if="hint" :id="generatedId + '-help'" class="ui-hint">{{ hint }}</span>
  </div>
</template>
