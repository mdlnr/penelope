<script setup lang="ts">
import SourceName from "@/components/SourceName.vue";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import { backupError, isActive, sourceName, statusLabels } from "@/helpers/backups";
import { t } from "@/i18n";
import { type Backup, BackupStatus, DefaultService } from "@/models/api";
import Notification from "@/models/notification";
import { useNotificationsStore } from "@/stores";
import { UiButton, UiSelect } from "@company/ui";
import { Pause, Play, Trash2, X } from "@lucide/vue";
import { computed, nextTick, ref } from "vue";

const selected = defineModel<Backup[]>({ required: true });
const updating = defineModel<boolean>("updating", { required: true });
const emit = defineEmits<{ updated: [] }>();
const notifications = useNotificationsStore();
const showDelete = ref(false);
const actions = ref<HTMLElement>();
const selectedCount = computed(() => selected.value.length);
const canResume = computed(() => selected.value.every((backup) => backup.status === BackupStatus.PAUSED));
const canPause = computed(() => selected.value.every(isActive));
const canDelete = computed(() =>
  selected.value.every((backup) => isActive(backup) || backup.status === BackupStatus.FINISHED),
);

const mixed = computed(() => !canResume.value && !canPause.value && !canDelete.value);
const groups = computed(() =>
  Object.entries(statusLabels.value).flatMap(([value, name]) => {
    const count = selected.value.filter((row) => row.status === value).length;
    return count ? [{ value, label: `${name} (${count})` }] : [];
  }),
);
async function keepGroup(status?: string) {
  if (!status || updating.value) return;
  selected.value = selected.value.filter((row) => row.status === status);
  await nextTick();
  actions.value?.querySelector<HTMLButtonElement>("button:enabled")?.focus({ preventScroll: true });
}
const deleteMessage = computed(() => {
  const count = selected.value.filter((row) => row.status === BackupStatus.NOT_STARTED).length;
  if (count === selectedCount.value) return t("selection.immediate", count);
  if (count) return t("selection.mixed");
  return t("selection.marked", selectedCount.value);
});
async function changeStatus(next: BackupStatus) {
  if (!selectedCount.value || updating.value) return;
  const items = selected.value;
  updating.value = true;
  // Keep a full page of 100 backups from issuing 100 simultaneous requests.
  const batchSize = 6;
  const failures: { row: Backup; reason: unknown }[] = [];
  for (let offset = 0; offset < items.length; offset += batchSize) {
    const batch = items.slice(offset, offset + batchSize);
    const results = await Promise.allSettled(
      batch.map(({ id }) => DefaultService.patchBackups({ backup_id: id, status: next })),
    );
    results.forEach((result, index) => {
      if (result.status === "rejected") failures.push({ row: batch[index], reason: result.reason });
    });
  }
  const changed = items.length - failures.length;
  if (changed) {
    const subject = items.length === 1 ? sourceName(items[0]) || t("backup.single") : t("backup.count", changed);
    const message = t(
      next === BackupStatus.TO_DELETE
        ? "selection.deletion"
        : next === BackupStatus.PAUSED
          ? "selection.paused"
          : "selection.resumed",
      { subject },
    );
    notifications.addNotification(new Notification({ message, color: "success" }));
  }
  if (failures.length) {
    const message = backupError(failures[0].reason, t("common.pleaseRetry"));
    const names = failures
      .slice(0, 3)
      .map(({ row }) => sourceName(row) || row.id)
      .join(", ");
    notifications.addNotification(
      new Notification({
        message: t("selection.failure", {
          failed: failures.length,
          total: items.length,
          names: names + (failures.length > 3 ? "…" : ""),
          message,
        }),
        color: "error",
        timeout: 10000,
      }),
    );
  }
  showDelete.value = false;
  updating.value = false;
  emit("updated");
}
</script>
<template>
  <div role="group" :aria-label="t('selection.actions')" class="selection">
    <div class="selection-controls">
      <UiButton
        variant="ghost"
        size="sm"
        :disabled="updating"
        :aria-label="t('selection.clear')"
        @click="selected = []"
      >
        <span role="status">{{ t("selection.selected", selectedCount) }}</span
        ><X aria-hidden="true" />
      </UiButton>
      <UiSelect
        v-if="mixed"
        :label="t('selection.keep')"
        hide-label
        :placeholder="t('selection.one')"
        :options="groups"
        @update:model-value="keepGroup"
      />
      <div v-else ref="actions" class="flex gap-2">
        <UiButton
          variant="outline"
          size="sm"
          :disabled="updating || !canResume"
          :loading="updating && canResume"
          @click="changeStatus(BackupStatus.NOT_STARTED)"
        >
          <Play v-if="!updating || !canResume" aria-hidden="true" />{{ t("common.resume") }}
        </UiButton>
        <UiButton
          variant="outline"
          size="sm"
          :disabled="updating || !canPause"
          :loading="updating && canPause && !showDelete"
          @click="changeStatus(BackupStatus.PAUSED)"
        >
          <Pause v-if="!updating || !canPause || showDelete" aria-hidden="true" />{{ t("common.pause") }}
        </UiButton>
        <UiButton variant="danger" size="sm" :disabled="updating || !canDelete" @click="showDelete = true">
          <Trash2 aria-hidden="true" />{{ t("common.delete") }}
        </UiButton>
      </div>
    </div>
    <p v-if="mixed" role="status">{{ t("selection.choose") }}</p>
  </div>
  <ConfirmDialog
    v-model="showDelete"
    :title="t('selection.delete', selectedCount)"
    :message="deleteMessage"
    :confirm-label="t('common.delete')"
    :loading="updating"
    @confirm="changeStatus(BackupStatus.TO_DELETE)"
  >
    <ul class="divide-y divide-border wrap-anywhere">
      <li v-for="row in selected" :key="row.id" class="flex justify-between gap-3 py-2 items-center">
        <div class="min-w-0">
          <strong class="font-semibold"><SourceName :value="sourceName(row) || row.id || '—'" /></strong>
          <div class="text-xs text-muted-foreground">
            {{ row.project }}<span v-if="sourceName(row)"> · {{ row.id }}</span>
          </div>
        </div>
        <span v-if="row.status" class="text-xs shrink-0 text-muted-foreground">{{ statusLabels[row.status] }}</span>
      </li>
    </ul>
  </ConfirmDialog>
</template>
<style scoped>
.selection {
  position: sticky;
  z-index: 2;
  bottom: max(1rem, env(safe-area-inset-bottom));
  width: fit-content;
  max-width: calc(100% - 1rem);
  margin: 0 auto 0.75rem;
  padding: 0.625rem;
  border: 1px solid var(--ui-border);
  border-radius: var(--ui-radius-lg);
  background: var(--ui-surface);
  box-shadow: var(--ui-shadow-overlay);
}
.selection-controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  justify-content: center;
  gap: var(--ui-space-3);
}
.selection p {
  margin-top: var(--ui-space-2);
  color: var(--ui-muted);
  font-size: var(--ui-text-xs);
  text-align: center;
}
@media (max-width: 32rem) {
  .selection-controls {
    gap: 0.375rem;
  }
  .selection-controls .ui-button {
    padding-inline: 0.5rem;
  }
  .selection-controls .ui-button:not([aria-label]) svg {
    display: none;
  }
}
</style>
