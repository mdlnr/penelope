<script setup lang="ts">
import BackupFields from "@/components/BackupFields.vue";
import { backupDraft, updatePayload } from "@/helpers/backupForm";
import { isDeleted, sourceName } from "@/helpers/backups";
import { DefaultService } from "@/models/api";
import Notification from "@/models/notification";
import { useNotificationsStore } from "@/stores";
import { UiButton, UiDialog, UiEmptyState } from "@company/ui";
import { computed, ref, useId, watch } from "vue";

const props = defineProps<{ id?: string }>();
const emit = defineEmits<{ close: []; updated: [] }>();
const notifications = useNotificationsStore();
const open = computed({
  get: () => !!props.id,
  set: (value) => {
    if (!value) emit("close");
  },
});
const formId = useId();
const draft = ref(backupDraft());
const loading = ref(false);
const saving = ref(false);
const failed = ref(false);

watch(
  () => props.id,
  (id, _, onCleanup) => {
    if (!id) return;
    let current = true;
    onCleanup(() => (current = false));
    loading.value = true;
    failed.value = false;
    draft.value = backupDraft();
    DefaultService.getSingleBackup(id)
      .then((response) => {
        if (current) draft.value = backupDraft(response);
      })
      .catch((error) => {
        if (!current) return;
        failed.value = true;
        notifications.handleError(error);
      })
      .finally(() => {
        if (current) loading.value = false;
      });
  },
  { immediate: true },
);

function save() {
  if (!props.id || failed.value || saving.value || loading.value || isDeleted(draft.value)) return;
  saving.value = true;
  DefaultService.patchBackups(updatePayload(props.id, draft.value))
    .then(() => {
      notifications.addNotification(new Notification({ message: "Backup updated", color: "success" }));
      emit("close");
      emit("updated");
    })
    .catch(notifications.handleError)
    .finally(() => (saving.value = false));
}
</script>

<template>
  <UiDialog
    v-model="open"
    title="Update backup"
    :description="sourceName(draft)"
    size="lg"
    :loading="loading || saving"
    :persistent="saving"
  >
    <UiEmptyState v-if="failed" title="Unable to load backup" description="Close this window and try again." />
    <form v-else-if="!loading" :id="formId" @submit.prevent="save">
      <fieldset :disabled="saving || isDeleted(draft)" class="min-w-0">
        <BackupFields v-model="draft" editing />
      </fieldset>
    </form>
    <template #footer>
      <UiButton variant="outline" :disabled="saving" @click="open = false">Cancel</UiButton>
      <UiButton :form="formId" type="submit" :disabled="loading || failed || isDeleted(draft)" :loading="saving"
        >Update</UiButton
      >
    </template>
  </UiDialog>
</template>
