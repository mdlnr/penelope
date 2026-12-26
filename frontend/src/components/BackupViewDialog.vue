<script setup lang="ts">
import BackupDetails from "@/components/BackupDetails.vue";
import BackupJobs from "@/components/BackupJobs.vue";
import BackupRecovery from "@/components/BackupRecovery.vue";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import { isDeleted, sourceName } from "@/helpers/backups";
import { type Backup, DefaultService } from "@/models/api";
import Notification from "@/models/notification";
import { useNotificationsStore } from "@/stores";
import { UiButton, UiDialog, UiEmptyState, UiTabs } from "@company/ui";
import { computed, ref, watch } from "vue";

const props = defineProps<{ id?: string }>();
const emit = defineEmits<{ close: [] }>();
const notifications = useNotificationsStore();
const open = computed({
  get: () => !!props.id,
  set: (value) => {
    if (!value) emit("close");
  },
});
const backup = ref<Backup>();
const loading = ref(false);
const tab = ref("details");
const confirmCleanup = ref(false);
const cleaning = ref(false);
const refreshKey = ref(0);
const tabs = computed(() => {
  const items = [
    { label: "Details", value: "details" },
    { label: "Jobs", value: "jobs" },
  ];
  if (backup.value && !isDeleted(backup.value)) items.push({ label: "Recovery", value: "recovery" });
  return items;
});

watch(
  [() => props.id, refreshKey],
  ([id], _, onCleanup) => {
    tab.value = "details";
    backup.value = undefined;
    confirmCleanup.value = false;
    if (!id) return;
    let current = true;
    onCleanup(() => (current = false));
    loading.value = true;
    DefaultService.getSingleBackup(id)
      .then((response) => {
        if (current) backup.value = { ...response, id };
      })
      .catch((error) => {
        if (current) notifications.handleError(error);
      })
      .finally(() => {
        if (current) loading.value = false;
      });
  },
  { immediate: true },
);

function cleanup() {
  if (!props.id || cleaning.value) return;
  cleaning.value = true;
  DefaultService.postTrashcansCleanUp(props.id)
    .then(() => {
      notifications.addNotification(new Notification({ message: "Trashcan cleanup requested", color: "success" }));
      confirmCleanup.value = false;
      refreshKey.value++;
    })
    .catch(notifications.handleError)
    .finally(() => (cleaning.value = false));
}
</script>

<template>
  <UiDialog v-model="open" title="Backup" :description="backup && sourceName(backup)" size="lg" :loading="loading">
    <UiTabs v-if="backup" v-model="tab" label="Backup information" :items="tabs">
      <template #details><BackupDetails :backup="backup" @cleanup="confirmCleanup = true" /></template>
      <template #jobs><BackupJobs :backup="backup" /></template>
      <template #recovery><BackupRecovery :backup="backup" /></template>
    </UiTabs>
    <UiEmptyState v-else-if="!loading" title="Unable to load backup">
      <UiButton variant="outline" @click="refreshKey++">Try again</UiButton>
    </UiEmptyState>
    <template #footer><UiButton variant="outline" @click="open = false">Close</UiButton></template>
    <ConfirmDialog
      v-model="confirmCleanup"
      title="Clean up the trashcan?"
      message="This will request cleanup of the trashcan for this backup."
      confirm-label="Clean up"
      :loading="cleaning"
      @confirm="cleanup"
    />
  </UiDialog>
</template>
