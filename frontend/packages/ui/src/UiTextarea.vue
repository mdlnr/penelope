<script setup lang="ts">
import UiField from "./UiField.vue";
import type { FieldProps } from "./types";

defineOptions({ inheritAttrs: false });
defineProps<FieldProps>();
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
    <textarea
      v-bind="$attrs"
      :id="fieldId"
      class="ui-control"
      :required="required"
      :aria-invalid="error ? true : undefined"
      :aria-describedby="describedby"
      v-model="model"
    />
  </UiField>
</template>
