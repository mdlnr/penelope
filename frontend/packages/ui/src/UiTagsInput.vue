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
</script>

<template>
  <UiField
    :id="id"
    :label="label"
    :hide-label="hideLabel"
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
      add-on-blur
    >
      <TagsInputItem v-for="tag in model" :key="tag" :value="tag" class="ui-tag">
        <TagsInputItemText />
        <TagsInputItemDelete :aria-label="'Remove ' + tag"><X aria-hidden="true" /></TagsInputItemDelete>
      </TagsInputItem>
      <TagsInputInput
        :aria-describedby="describedby"
        :aria-invalid="error ? true : undefined"
        placeholder="Type and press Enter"
      />
      <TagsInputClear v-if="model?.length" :aria-label="'Clear ' + label">Clear</TagsInputClear>
    </TagsInputRoot>
  </UiField>
</template>
