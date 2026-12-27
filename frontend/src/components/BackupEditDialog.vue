<script setup lang="ts">
import BackupDialog from "@/components/BackupDialog.vue";
import BackupFields from "@/components/BackupFields.vue";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import { useBackup } from "@/components/useBackup";
import { backupDraft, filterConflict, updatePayload } from "@/helpers/backupForm";
import { backupError, isDeleted, sourceName } from "@/helpers/backups";
import { DefaultService, type UpdateRequest } from "@/models/api";
import { UiButton } from "@company/ui";
import { computed, nextTick, ref, useId, watch } from "vue";

const props = defineProps<{ id?: string }>();
const emit = defineEmits<{ close: []; updated: [] }>();
const { backup, loading, loadError, reload } = useBackup(() => props.id);
const formId = useId();
const draft = ref(backupDraft());
const saving = ref(false);
const saveError = ref("");
const confirmDiscard = ref(false);
const pendingFilter = ref(false);
const original = ref("");
const payload = computed(() => updatePayload(props.id ?? "", draft.value));
// The API omits empty lists, empty strings and zero-valued options. Treat reverting
// a field to its default as an undo without dropping explicit clears from PATCH.
function comparable(update: UpdateRequest) {
  return JSON.stringify(update, (_, value) =>
    value === "" || value === 0 || (Array.isArray(value) && !value.length) ? undefined : value,
  );
}
const changed = computed(() => !!backup.value && (pendingFilter.value || original.value !== comparable(payload.value)));
const readOnly = computed(() => !backup.value || isDeleted(backup.value));
const conflict = computed(() => filterConflict(draft.value));
const canSave = computed(() => changed.value && !conflict.value && !readOnly.value && !saving.value);
const open = computed({
  get: () => !!props.id,
  set: (value) => {
    if (value || saving.value) return;
    if (changed.value) confirmDiscard.value = true;
    else emit("close");
  },
});

watch(backup, (item) => {
  draft.value = backupDraft(item);
  original.value = comparable(payload.value);
  confirmDiscard.value = false;
  pendingFilter.value = false;
  saveError.value = "";
});

watch(payload, () => (saveError.value = ""));

async function save() {
  // Some browsers submit without moving focus to the button. Commit the last tag on blur.
  if (pendingFilter.value && document.activeElement instanceof HTMLInputElement) {
    document.activeElement.blur();
    await nextTick();
  }
  if (!canSave.value) return;
  const id = props.id;
  saving.value = true;
  saveError.value = "";
  try {
    await DefaultService.patchBackups(payload.value);
    if (props.id === id) emit("close");
    emit("updated");
  } catch (error) {
    if (props.id === id) saveError.value = backupError(error, "Please try again.");
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <BackupDialog
    v-model="open"
    :backup="backup"
    mode="edit"
    :loading="loading"
    :load-error="loadError"
    :saving="saving"
    @retry="reload"
  >
    <template #default>
      <form :id="formId" @submit.prevent="save">
        <p v-if="readOnly" role="status" class="mb-4 text-muted-foreground">This backup can no longer be edited.</p>
        <fieldset :disabled="saving || readOnly" class="min-w-0">
          <BackupFields
            v-model="draft"
            v-model:pending-filter="pendingFilter"
            :original="backup"
            :conflict="conflict"
          />
        </fieldset>
      </form>
      <ConfirmDialog
        v-model="confirmDiscard"
        title="Discard changes?"
        :message="`Your edits to ${sourceName(draft) || id} will be lost.`"
        cancel-label="Keep editing"
        confirm-label="Discard changes"
        @confirm="emit('close')"
      />
    </template>
    <template #footer>
      <p v-if="saveError" role="alert" class="mr-auto max-h-20 overflow-auto wrap-anywhere text-destructive">
        Could not save. {{ saveError }}
      </p>
      <span v-else-if="changed && !saving" role="status" class="mr-auto text-muted-foreground">Unsaved changes</span>
      <div class="flex gap-2">
        <UiButton variant="outline" :disabled="saving" @click="open = false">Cancel</UiButton>
        <UiButton :form="formId" type="submit" :disabled="!canSave" :loading="saving">
          {{ saving ? "Saving…" : saveError ? "Retry save" : "Save changes" }}
        </UiButton>
      </div>
    </template>
  </BackupDialog>
</template>
