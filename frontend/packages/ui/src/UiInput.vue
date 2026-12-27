<script setup lang="ts">
import UiField from "./UiField.vue";
import type { FieldProps } from "./types";

defineOptions({ inheritAttrs: false });
const props = defineProps<
  FieldProps & {
    type?: "text" | "search" | "number" | "email" | "password" | "url" | "date" | "tel";
  }
>();
const model = defineModel<string | number>();

function onInput(event: Event) {
  const input = event.target as HTMLInputElement;
  model.value =
    props.type === "number" ? (Number.isNaN(input.valueAsNumber) ? undefined : input.valueAsNumber) : input.value;
}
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
      <span v-if="$slots.prefix" aria-hidden="true" class="ui-input-prefix"><slot name="prefix" /></span>
      <input
        v-bind="$attrs"
        :id="fieldId"
        class="ui-control"
        :type="type ?? 'text'"
        :required="required"
        :aria-invalid="error ? true : undefined"
        :aria-describedby="describedby"
        :value="model"
        @input="onInput"
      />
    </div>
  </UiField>
</template>
