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
import { onBeforeUnmount, ref, watch } from "vue";

import UiField from "./UiField.vue";
import { formatTags, parseTagList } from "./tagClipboard";
import type { FieldProps } from "./types";

const props = defineProps<Omit<FieldProps, "required"> & { disabled?: boolean }>();
const model = defineModel<string[]>();
const emit = defineEmits<{ pendingChange: [pending: boolean] }>();

function trackInput(event: Event) {
  emit("pendingChange", !!(event.target as HTMLInputElement).value);
}

function pasteTags(event: ClipboardEvent) {
  if (props.disabled || !event.clipboardData) return;
  const pasted = parseTagList(event.clipboardData.getData("text/plain"));
  if (!pasted) return;
  event.preventDefault();
  const current = model.value ?? [];
  for (const tag of current) pasted.delete(tag);
  if (pasted.size) model.value = [...current, ...pasted];
}

function copyTags(event: ClipboardEvent) {
  const input = event.target as HTMLInputElement;
  if (props.disabled || input.value || !model.value?.length || !event.clipboardData) return;
  event.clipboardData.setData("text/plain", formatTags(model.value));
  event.preventDefault();
}

const copyStatus = ref<"idle" | "copied" | "failed">("idle");
let resetStatus: ReturnType<typeof setTimeout>;
onBeforeUnmount(() => clearTimeout(resetStatus));
watch(model, () => (copyStatus.value = "idle"));

async function copyAll() {
  if (!model.value?.length) return;
  try {
    await navigator.clipboard.writeText(formatTags(model.value));
    copyStatus.value = "copied";
  } catch {
    copyStatus.value = "failed";
  }
  clearTimeout(resetStatus);
  resetStatus = setTimeout(() => (copyStatus.value = "idle"), 4000);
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
        :placeholder="model?.length ? 'Add more…' : 'Type or paste'"
        @input="trackInput"
        @blur="emit('pendingChange', false)"
        @paste="pasteTags"
        @copy="copyTags"
      />
      <div v-if="model?.length" class="ui-tags-actions">
        <button
          type="button"
          :disabled="disabled"
          :aria-label="'Copy all ' + label"
          @mousedown.prevent
          @click="copyAll"
        >
          {{ copyStatus === "copied" ? "Copied" : "Copy all" }}
        </button>
        <TagsInputClear :disabled="disabled" :aria-label="'Clear ' + label">Clear</TagsInputClear>
      </div>
    </TagsInputRoot>
    <span role="status" :class="copyStatus === 'failed' ? 'ui-hint' : 'ui-sr-only'">
      <template v-if="copyStatus === 'copied'">Copied all {{ label }}.</template>
      <template v-else-if="copyStatus === 'failed'">
        Copy unavailable. Focus the empty input and press Ctrl+C or ⌘C.
      </template>
    </span>
  </UiField>
</template>
