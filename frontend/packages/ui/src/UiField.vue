<script setup lang="ts">
import { useId } from "vue";

import UiHelp from "./UiHelp.vue";
import { useUiLocale } from "./i18n/useUiLocale";
import type { FieldProps } from "./types";

const { messages } = useUiLocale();

const props = defineProps<FieldProps>();
const generatedId = useId();
</script>

<template>
  <div class="ui-field">
    <div class="ui-field-label" :class="{ 'ui-sr-only': hideLabel }">
      <label :for="props.id ?? generatedId">
        {{ label }}<span v-if="required" class="ui-required" aria-hidden="true"> *</span>
      </label>
      <UiHelp v-if="help && !hideLabel" :label="messages.field.help(label)">{{ help }}</UiHelp>
    </div>
    <slot :id="props.id ?? generatedId" :describedby="hint || error ? generatedId + '-help' : undefined" />
    <span v-if="error" :id="generatedId + '-help'" class="ui-field-error" role="alert">{{ error }}</span>
    <span v-else-if="hint" :id="generatedId + '-help'" class="ui-hint">{{ hint }}</span>
  </div>
</template>
