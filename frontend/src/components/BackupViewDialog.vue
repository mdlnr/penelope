<script setup lang="ts">
import BackupDetails from "@/components/BackupDetails.vue";
import BackupDialog from "@/components/BackupDialog.vue";
import BackupEvaluation from "@/components/BackupEvaluation.vue";
import BackupJobs from "@/components/BackupJobs.vue";
import BackupRecovery from "@/components/BackupRecovery.vue";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import { useBackup } from "@/components/useBackup";
import { backupDraft, createPayload } from "@/helpers/backupForm";
import { backupError, canScheduleCleanup, isDeleted, isReadOnly, sourceName } from "@/helpers/backups";
import { t } from "@/i18n";
import { ApiError, DefaultService, type Job } from "@/models/api";
import { UiButton, UiTabs } from "@company/ui";
import { CircleCheck, Pencil } from "@lucide/vue";
import { computed, ref, watch } from "vue";

const props = defineProps<{ id?: string; updated?: boolean }>();
const emit = defineEmits<{ close: []; edit: [] }>();
const { backup, loading, loadError, reload } = useBackup(() => props.id);
const open = computed({
  get: () => !!props.id,
  set: (value) => {
    if (!value) emit("close");
  },
});
const tab = ref("details");
const recoveryJob = ref<Job>();
function recover(job: Job) {
  recoveryJob.value = job;
  tab.value = "recovery";
}
watch(tab, (value) => {
  if (value !== "recovery") recoveryJob.value = undefined;
});
const confirmCleanup = ref(false);
const cleaning = ref(false);
const cleanupError = ref("");
const cleanupRequested = ref(false);
const editable = computed(() => backup.value && !isReadOnly(backup.value));
const tabs = computed(() => {
  const items = [
    { label: t("dialog.detailsTab"), value: "details" },
    { label: t("dialog.jobsTab"), value: "jobs" },
  ];
  if (backup.value && !isDeleted(backup.value)) {
    items.push(
      { label: t("common.recovery"), value: "recovery" },
      { label: t("dialog.evaluationTab"), value: "evaluation" },
    );
  }
  return items;
});
const preview = computed(
  () =>
    backup.value && {
      ...createPayload(backupDraft(backup.value)),
      status: backup.value.status,
    },
);

watch(
  () => props.id,
  () => {
    tab.value = "details";
    confirmCleanup.value = false;
    cleanupRequested.value = false;
  },
);
watch(confirmCleanup, () => (cleanupError.value = ""));

async function cleanup() {
  const id = props.id;
  if (!id || backup.value?.id !== id || !canScheduleCleanup(backup.value) || cleaning.value) return;
  cleaning.value = true;
  cleanupError.value = "";
  try {
    await DefaultService.postTrashcansCleanUp(id);
    if (props.id === id) {
      confirmCleanup.value = false;
      cleanupRequested.value = true;
      reload();
    }
  } catch (error) {
    if (props.id !== id) return;
    if (error instanceof ApiError && error.status === 409) {
      confirmCleanup.value = false;
      reload();
    } else {
      cleanupError.value = backupError(error, t("cleanup.error"));
    }
  } finally {
    cleaning.value = false;
  }
}
</script>

<template>
  <BackupDialog v-model="open" :backup="backup" :loading="loading" :load-error="loadError" @retry="reload">
    <template #default="{ backup: item }">
      <UiTabs
        v-model="tab"
        class="backup-tabs"
        :label="t('dialog.info')"
        :items="tabs"
        :keep-mounted="['jobs', 'recovery', 'evaluation']"
      >
        <template #details><BackupDetails :backup="item" @cleanup="confirmCleanup = true" /></template>
        <template #jobs><BackupJobs :backup="item" @restore="recover" /></template>
        <template #recovery><BackupRecovery :key="item.id" :backup="item" :initial-job="recoveryJob" /></template>
        <template #evaluation>
          <BackupEvaluation v-if="preview" :key="item.id" :backup="preview" />
        </template>
      </UiTabs>
      <ConfirmDialog
        v-model="confirmCleanup"
        :title="t('cleanup.confirm')"
        :message="t('cleanup.warning', { name: sourceName(item) || item.id })"
        :confirm-label="t('cleanup.submit')"
        :error="cleanupError"
        :loading="cleaning"
        @confirm="cleanup"
      />
    </template>
    <template #footer>
      <span v-if="updated || cleanupRequested" role="status" class="mr-auto flex items-center gap-2">
        <CircleCheck :size="16" class="text-success" aria-hidden="true" />
        {{ cleanupRequested ? t("cleanup.requested") : t("backup.updated") }}
      </span>
      <div class="flex gap-2">
        <UiButton variant="outline" @click="open = false">{{ t("common.close") }}</UiButton>
        <UiButton v-if="editable" :disabled="cleaning" @click="emit('edit')">
          <Pencil aria-hidden="true" /> {{ t("backup.edit") }}
        </UiButton>
      </div>
    </template>
  </BackupDialog>
</template>

<style scoped>
.backup-tabs {
  display: flex;
  flex-direction: column;
  min-height: 0;
  flex: 1;
}
.backup-tabs :deep(> .ui-tab-list) {
  flex-shrink: 0;
  padding-inline: var(--dialog-inset);
  gap: clamp(0.5rem, 3vw, 1.5rem);
}
.backup-tabs :deep(> .ui-tab-list button) {
  padding-block: 0.75rem;
}
.backup-tabs :deep(> .ui-tab-panel:not([hidden])) {
  padding: var(--dialog-inset);
  overflow: auto;
  overscroll-behavior: contain;
  flex: 1;
}
.backup-tabs :deep(> .ui-tab-panel:not([hidden]):has(> .job-list):not(:has(> .command-view))) {
  container: job-panel / size;
  padding: 0;
}
.backup-tabs :deep(> .ui-tab-panel:has(> .command-view)) {
  padding-block: 1rem;
}
@media (max-width: 30rem) {
  .backup-tabs :deep(> .ui-tab-list) {
    justify-content: space-between;
    gap: var(--ui-space-2);
  }
}
@media (max-width: 23rem) {
  .backup-tabs :deep(> .ui-tab-list) {
    font-size: 0.8125rem;
    padding-inline: var(--ui-space-2);
  }
  .backup-tabs :deep(> .ui-tab-list button) {
    padding-inline: 0;
  }
}
</style>
