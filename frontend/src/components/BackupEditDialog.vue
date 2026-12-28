<script setup lang="ts">
import BackupDialog from "@/components/BackupDialog.vue";
import BackupFields from "@/components/BackupFields.vue";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import { useBackup } from "@/components/useBackup";
import { backupDraft, filterConflict, updatePayload } from "@/helpers/backupForm";
import { backupError, isReadOnly, sourceName } from "@/helpers/backups";
import { t } from "@/i18n";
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
const readOnly = computed(() => !backup.value || isReadOnly(backup.value));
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
    if (props.id === id) saveError.value = backupError(error, t("common.pleaseRetry"));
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
        <p v-if="readOnly" role="status" class="mb-4 text-muted-foreground">{{ t("dialog.locked") }}</p>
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
        :title="t('dialog.discardEdit')"
        :message="t('dialog.discardWarning', { name: sourceName(draft) || id })"
        :cancel-label="t('dialog.keep')"
        :confirm-label="t('dialog.discard')"
        @confirm="emit('close')"
      />
    </template>
    <template #footer>
      <p v-if="saveError" role="alert" class="mr-auto max-h-20 overflow-auto wrap-anywhere text-destructive">
        {{ t("dialog.saveError", { reason: saveError }) }}
      </p>
      <span v-else-if="changed && !saving" role="status" class="mr-auto text-muted-foreground">{{
        t("dialog.unsaved")
      }}</span>
      <div class="flex gap-2">
        <UiButton variant="outline" :disabled="saving" @click="open = false">{{ t("common.cancel") }}</UiButton>
        <UiButton :form="formId" type="submit" :disabled="!canSave" :loading="saving">
          {{ saving ? t("dialog.saving") : saveError ? t("dialog.retrySave") : t("dialog.save") }}
        </UiButton>
      </div>
    </template>
  </BackupDialog>
</template>
