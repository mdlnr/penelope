<script setup lang="ts">
import { ChevronDown, LoaderCircle } from "@lucide/vue";

import UiField from "./UiField.vue";
import { useUiLocale } from "./i18n/useUiLocale";
import type { Choice, FieldProps } from "./types";

const { messages } = useUiLocale();

defineOptions({ inheritAttrs: false });
defineProps<
  FieldProps & {
    options: readonly (string | Choice)[];
    placeholder?: string;
    loading?: boolean;
    disabled?: boolean;
  }
>();
const model = defineModel<string>();
</script>

<template>
  <UiField
    :id="id"
    :label="label"
    :hide-label="hideLabel"
    :help="help"
    :hint="hint"
    :error="error"
    :required="required"
    v-slot="{ id: fieldId, describedby }"
  >
    <div class="ui-input-wrap">
      <select
        v-bind="$attrs"
        :id="fieldId"
        class="ui-control"
        :required="required"
        :disabled="disabled || loading"
        :aria-busy="loading || undefined"
        :aria-invalid="error ? true : undefined"
        :aria-describedby="describedby"
        :value="model ?? ''"
        @change="model = ($event.target as HTMLSelectElement).value || undefined"
      >
        <option value="" :disabled="required">
          {{ loading ? messages.select.loading : (placeholder ?? messages.select.placeholder) }}
        </option>
        <option
          v-for="option in options"
          :key="typeof option === 'string' ? option : option.value"
          :value="typeof option === 'string' ? option : option.value"
          :disabled="typeof option !== 'string' && option.disabled"
        >
          {{ typeof option === "string" ? option : option.label }}
        </option>
      </select>
      <LoaderCircle v-if="loading" class="ui-select-icon ui-spin" aria-hidden="true" />
      <ChevronDown v-else class="ui-select-icon" aria-hidden="true" />
    </div>
  </UiField>
</template>
