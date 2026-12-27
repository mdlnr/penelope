<script setup lang="ts">
import RecoveryCommands from "@/components/RecoveryCommands.vue";
import { bucketName, transferPreview } from "@/helpers/recovery";
import type { Backup } from "@/models/api";
import { UiButton, UiInput } from "@company/ui";
import { ArrowRight, HardDrive, Info, TriangleAlert, Undo2, X } from "@lucide/vue";
import { computed, ref, useId } from "vue";

const props = defineProps<{ backup: Backup; source: string }>();
const original = computed(() => bucketName(props.backup.gcs_options?.bucket ?? ""));
const destination = ref("");
const destinationId = useId();
const editing = ref(false);
const preview = computed(() => transferPreview(props.source, destination.value));
const destinationError = computed(() => {
  const value = destination.value.trim();
  if (!value) return;
  // Avoid alerting on each keystroke of a URI prefix or a name like "restore-…".
  const name = bucketName(value);
  if (editing.value && ("gs://".startsWith(value.toLowerCase()) || name.length < 3 || /[._-]$/.test(name))) return;
  return preview.value.error;
});
const usingOriginal = computed(() => !!original.value && bucketName(destination.value) === original.value);
function toggleOriginal() {
  destination.value = usingOriginal.value ? "" : original.value;
  document.getElementById(destinationId)?.focus();
}
const guidance =
  import.meta.env.MODE === "mock"
    ? "This demo shows a commented command. No transfer will run."
    : "Check the destination and permissions before running the command. Penelope only checks the bucket name.";
</script>

<template>
  <div class="command-view storage-recovery wrap-anywhere">
    <div class="intro">
      <h3>Recover to a bucket</h3>
      <p>Prepare a transfer to an existing Cloud Storage bucket.</p>
    </div>
    <div class="transfer-route">
      <div class="source">
        <h4><HardDrive :size="16" aria-hidden="true" />Backup bucket</h4>
        <strong>gs://{{ source }}</strong>
        <p v-if="backup.sink_project">{{ backup.sink_project }}</p>
      </div>
      <ArrowRight :size="19" aria-hidden="true" />
      <div class="destination">
        <UiInput
          :id="destinationId"
          v-model="destination"
          label="Destination bucket"
          placeholder="Bucket name or gs:// URI"
          autocomplete="off"
          autocapitalize="off"
          spellcheck="false"
          :error="destinationError"
          @focus="editing = true"
          @blur="editing = false"
        />
        <UiButton
          v-if="original && original !== source"
          size="sm"
          variant="ghost"
          class="original-bucket"
          :title="usingOriginal ? 'Clear destination' : original"
          @click="toggleOriginal"
        >
          <X v-if="usingOriginal" aria-hidden="true" /><Undo2 v-else aria-hidden="true" />
          {{ usingOriginal ? "Use a different bucket" : "Use original bucket" }}
        </UiButton>
      </div>
    </div>
    <div v-if="usingOriginal" class="notice warning" role="status">
      <TriangleAlert :size="17" aria-hidden="true" />
      <span>Transferring to the original bucket may replace objects with the same name.</span>
    </div>
    <div v-else class="notice">
      <Info :size="17" aria-hidden="true" />
      <span>{{ guidance }}</span>
    </div>
    <RecoveryCommands storage :backup-id="backup.id" :actions="preview.command ? [preview.command] : []" />
  </div>
</template>

<style scoped>
.storage-recovery {
  container: storage / inline-size;
  display: grid;
  gap: var(--ui-space-3);
}
h3 {
  font-size: var(--ui-text-md);
}
p,
.notice {
  color: var(--ui-muted);
}
.transfer-route {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1.15fr);
  align-items: center;
  background: var(--ui-subtle);
  border-radius: var(--ui-radius-lg);
  padding: 0.875rem 1rem;
  gap: 1rem;
}
h4,
.notice {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}
h4 {
  font-weight: 600;
}
strong {
  display: block;
  margin-block: 0.375rem 0.125rem;
  font: 0.875rem / 1.5 var(--ui-mono);
  user-select: all;
}
.transfer-route svg,
.notice svg {
  color: var(--ui-primary);
  flex-shrink: 0;
}
.transfer-route .original-bucket {
  color: var(--ui-primary);
  padding-inline: 0.25rem;
  margin: 0.125rem 0 -0.375rem -0.25rem;
}
.notice {
  align-items: flex-start;
}
.notice svg {
  margin-top: 0.125rem;
}
.warning,
.warning svg {
  color: var(--ui-warning);
}
@container storage (max-width: 29rem) {
  .intro h3 {
    display: none;
  }
  .transfer-route {
    grid-template-columns: minmax(0, 1fr);
    padding: 0.75rem;
    gap: 0.5rem;
  }
  .transfer-route > svg {
    display: none;
  }
  .source,
  .destination {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    column-gap: 0.5rem;
  }
  .source p,
  .destination .original-bucket {
    grid-area: 1/2;
    justify-self: end;
    min-width: 0;
  }
  .source p,
  .notice,
  .intro {
    font-size: 0.8125rem;
  }
  .destination {
    border-top: 1px solid var(--ui-border);
    padding-top: 0.25rem;
    row-gap: 0.375rem;
  }
  .destination .original-bucket {
    margin: 0;
    padding: 0;
    gap: 0.25rem;
  }
  .destination :deep(.ui-field) {
    display: contents;
  }
  .destination :deep(.ui-input-wrap),
  .destination :deep(.ui-field-error),
  strong {
    grid-column: 1/-1;
  }
  strong {
    margin-top: 0.25rem;
    font-size: 0.8125rem;
  }
}
@container storage (max-width: 21rem) {
  .destination .original-bucket svg {
    display: none;
  }
}
</style>
