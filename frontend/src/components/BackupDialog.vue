<script setup lang="ts">
import SourceName from "@/components/SourceName.vue";
import { backupDraft } from "@/helpers/backupForm";
import { sourceName, statusLabels, statusTones } from "@/helpers/backups";
import { t } from "@/i18n";
import { type Backup, BackupStrategy, BackupType } from "@/models/api";
import { UiBadge, UiButton, UiDialog, UiEmptyState } from "@company/ui";
import { Archive, Database, HardDrive, RefreshCw, TriangleAlert } from "@lucide/vue";
import { computed } from "vue";

const props = defineProps<{
  backup?: Backup;
  mode?: "view" | "edit" | "create" | "review";
  loading?: boolean;
  loadError?: string;
  saving?: boolean;
}>();
const open = defineModel<boolean>({ required: true });
const emit = defineEmits<{ retry: [] }>();
const creating = computed(() => props.mode === "create" || props.mode === "review");
const title = computed(() => {
  if (props.mode === "review") return t("dialog.review");
  if (props.mode === "create") return t("backup.create");
  const name = props.backup && sourceName(props.backup);
  if (props.mode === "edit") return name ? t("dialog.edit", { name }) : t("backup.edit");
  return name || t("dialog.details");
});
const description = computed(() => {
  if (!props.backup) return;
  const { type, project } = props.backup;
  const source = type === BackupType.CLOUD_STORAGE ? "Cloud Storage" : type;
  if (creating.value) {
    const name = sourceName(props.backup);
    return name ? [source, project, name].join(" · ") : t("dialog.start");
  }
  const { strategy, bigquery_options } = backupDraft(props.backup);
  const native = bigquery_options.use_native_table_snapshots;
  const strategyLabels = {
    [BackupStrategy.MIRROR]: t("strategy.mirror"),
    [BackupStrategy.SNAPSHOT]: native ? t("dialog.native") : t("backup.snapshot"),
    [BackupStrategy.ONESHOT]: native ? t("dialog.nativeOnce") : t("strategy.once"),
  };
  return [source, project, strategy && strategyLabels[strategy]].filter(Boolean).join(" · ");
});
</script>

<template>
  <UiDialog
    v-model="open"
    class="backup-dialog"
    :class="creating ? 'backup-create' : `backup-${mode ?? 'view'}`"
    size="lg"
    :title="title"
    :description="description"
    :loading="loading || saving"
    :persistent="saving"
  >
    <template #title><SourceName :value="title" /></template>
    <template v-if="backup?.type || creating" #icon>
      <span
        class="source-icon grid size-11 shrink-0 place-items-center rounded-panel bg-subtle text-primary"
        aria-hidden="true"
      >
        <Database v-if="backup?.type === BackupType.BIG_QUERY" :size="22" />
        <HardDrive v-else-if="backup?.type === BackupType.CLOUD_STORAGE" :size="22" />
        <Archive v-else :size="22" />
      </span>
    </template>
    <template v-if="backup?.status" #title-extra>
      <UiBadge :tone="statusTones[backup.status]" dot>{{ statusLabels[backup.status] }}</UiBadge>
    </template>
    <slot v-if="backup" :backup="backup" />
    <div v-else-if="loading" role="status" class="grid min-h-48 place-items-center text-muted-foreground">
      {{ t("dialog.loading") }}
    </div>
    <UiEmptyState
      v-else-if="loadError"
      role="alert"
      :title="t('dialog.loadError')"
      :description="loadError"
      class="wrap-anywhere"
    >
      <template #icon><TriangleAlert /></template>
      <UiButton variant="outline" @click="emit('retry')"
        ><RefreshCw aria-hidden="true" /> {{ t("common.tryAgain") }}</UiButton
      >
    </UiEmptyState>
    <template #footer><slot name="footer" /></template>
  </UiDialog>
</template>

<style>
/* These dialogs report their own results inline. Keep table notifications behind them. */
body:has(.backup-dialog) .ui-toasts {
  z-index: calc(var(--ui-z-dialog) - 1);
}
.ui-dialog.backup-dialog {
  --dialog-width: 55rem;
  --dialog-inset: clamp(1rem, 3vw, 1.5rem);
}
.ui-dialog.backup-create,
.ui-dialog.backup-view {
  --dialog-width: 58rem;
}
.ui-dialog.backup-view {
  height: min(45rem, 100dvh - 2rem);
}
.backup-dialog > .ui-dialog-header,
.backup-dialog > .ui-dialog-footer {
  padding-inline: var(--dialog-inset);
  flex-shrink: 0;
}
.backup-dialog > .ui-dialog-header {
  gap: var(--ui-space-3);
}
.backup-dialog .ui-dialog-heading {
  max-height: 24dvh;
  overflow: auto;
}
.backup-dialog > .ui-dialog-body {
  padding: var(--dialog-inset);
}
.backup-dialog .ui-dialog-heading h2 {
  font-size: 1.25rem;
  letter-spacing: -0.02em;
  text-wrap: balance;
}
.backup-dialog .ui-dialog-heading p {
  text-wrap: pretty;
  hyphens: none;
}
.backup-view > .ui-dialog-body {
  display: flex;
  flex-direction: column;
  flex: 1;
  padding: 0;
}
.backup-view > .ui-dialog-body > :is(.ui-empty, [role="status"]) {
  margin: auto;
  padding: var(--dialog-inset);
}
@media (max-width: 30rem) {
  .ui-dialog.backup-dialog {
    width: 100%;
    height: 100dvh;
    max-height: 100dvh;
    border: 0;
    border-radius: 0;
  }
  .backup-dialog > .ui-dialog-body {
    flex: 1;
  }
  .backup-dialog > .ui-dialog-header {
    align-items: flex-start;
    padding-block: var(--ui-space-3);
    gap: var(--ui-space-2);
  }
  .backup-dialog .ui-dialog-heading h2 {
    font-size: 1.125rem;
  }
  .backup-dialog .ui-dialog-heading p {
    line-height: 1.35;
  }
  .backup-dialog > .ui-dialog-footer {
    padding-bottom: max(var(--ui-space-4), env(safe-area-inset-bottom));
  }
}
@media (max-width: 24rem) {
  .backup-dialog > .ui-dialog-footer .ui-button {
    padding-inline: var(--ui-space-2);
  }
  :is(.backup-edit, .backup-view) .ui-dialog-header .source-icon {
    display: none;
  }
}
</style>
