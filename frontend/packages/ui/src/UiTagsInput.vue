<script setup lang="ts">
import { X } from "@lucide/vue";
import {
  TagsInputClear,
  TagsInputInput,
  TagsInputItem,
  TagsInputItemDelete,
  TagsInputItemText,
  TagsInputRoot,
} from "reka-ui";

import UiField from "./UiField.vue";
import type { FieldProps } from "./types";

defineProps<Omit<FieldProps, "required"> & { disabled?: boolean }>();
const model = defineModel<string[]>();
const emit = defineEmits<{ pendingChange: [pending: boolean] }>();

function trackInput(event: Event) {
  emit("pendingChange", !!(event.target as HTMLInputElement).value);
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
    v-slot="{ id: fieldId, describedby }"
  >
    <TagsInputRoot
      :id="fieldId"
      class="ui-control ui-tags"
      :model-value="model ?? []"
      :disabled="disabled"
      @update:model-value="model = $event"
      @add-tag="emit('pendingChange', false)"
      add-on-blur
    >
      <TagsInputItem v-for="tag in model" :key="tag" :value="tag" class="ui-tag">
        <TagsInputItemText />
        <TagsInputItemDelete :aria-labelledby="undefined" :aria-label="`Remove ${tag} from ${label}`">
          <X aria-hidden="true" />
        </TagsInputItemDelete>
      </TagsInputItem>
      <TagsInputInput
        :aria-describedby="describedby"
        :aria-invalid="error ? true : undefined"
        :placeholder="model?.length ? 'Add more…' : 'Type and press Enter'"
        @input="trackInput"
        @blur="emit('pendingChange', false)"
      />
      <TagsInputClear v-if="model?.length" :aria-label="'Clear ' + label">Clear</TagsInputClear>
    </TagsInputRoot>
  </UiField>
</template>
