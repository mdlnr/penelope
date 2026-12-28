<script setup lang="ts">
import BackupDestinationFields from "@/components/BackupDestinationFields.vue";
import BackupDialog from "@/components/BackupDialog.vue";
import BackupEvaluation from "@/components/BackupEvaluation.vue";
import BackupFields from "@/components/BackupFields.vue";
import BackupSourceFields from "@/components/BackupSourceFields.vue";
import BackupSummary from "@/components/BackupSummary.vue";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import { useBackupOptions } from "@/components/useBackupOptions";
import {
  backupDraft,
  createPayload,
  filterConflict,
  filterSummary,
  strategyLabels,
  usesNativeSnapshots,
} from "@/helpers/backupForm";
import { backupError, sourceName } from "@/helpers/backups";
import { capitalize } from "@/helpers/filters";
import { t } from "@/i18n";
import { BackupStatus, type CreateRequest, DefaultService } from "@/models/api";
import Notification from "@/models/notification";
import { useNotificationsStore } from "@/stores";
import { UiButton, UiEmptyState } from "@company/ui";
import { ArrowLeft, ChartNoAxesCombined, Plus } from "@lucide/vue";
import { computed, nextTick, ref, useId, watch } from "vue";

const open = defineModel<boolean>({ required: true });
const emit = defineEmits<{ created: [] }>();
const notifications = useNotificationsStore();
const formId = useId();
const form = ref<HTMLFormElement>();
const results = ref<HTMLElement>();
const draft = ref(backupDraft());
const preview = ref<CreateRequest>();
const pendingFilter = ref(false);
const confirmDiscard = ref(false);
const saving = ref(false);
const saveError = ref("");
const native = computed(() => usesNativeSnapshots(draft.value));
const conflict = computed(() => filterConflict(draft.value));
const changed = computed(() => {
  const d = draft.value;
  return !!(
    pendingFilter.value ||
    d.project ||
    d.type ||
    d.description ||
    d.strategy ||
    d.recovery_point_objective != null ||
    d.recovery_time_objective != null ||
    d.target.storage_class ||
    d.target.region ||
    d.target.dual_region ||
    d.target.archive_ttm != null
  );
});

watch(open, () => {
  draft.value = backupDraft();
  preview.value = undefined;
  pendingFilter.value = false;
  confirmDiscard.value = false;
  saveError.value = "";
});
const options = useBackupOptions(open, draft);
// Ordinary missing fields are handled by the browser's required-field validation.
const blocked = computed(() => saving.value || !!conflict.value || options.unavailable);
const storageSummary = computed(() => {
  const { dual_region, archive_ttm } = draft.value.target;
  if (archive_ttm && (archive_ttm < 0 || !Number.isInteger(archive_ttm))) return t("form.checkArchive");
  return [dual_region, archive_ttm ? t("form.archiveAfter", archive_ttm) : undefined].filter(Boolean).join(" · ");
});
const destination = computed(() => {
  if (native.value) return t("details.native");
  const { storage_class, region } = draft.value.target;
  return [storage_class && capitalize(storage_class.toLowerCase()), region, storageSummary.value]
    .filter(Boolean)
    .join(" · ");
});

watch(
  () => sourceName(draft.value),
  (_, previous) => {
    if (!previous) return;
    // A filter belongs to its original bucket or dataset.
    draft.value.gcs_options.include_prefixes = undefined;
    draft.value.gcs_options.exclude_prefixes = undefined;
    draft.value.bigquery_options.table = undefined;
    draft.value.bigquery_options.excluded_tables = undefined;
    pendingFilter.value = false;
  },
);
watch(
  draft,
  () => {
    preview.value = undefined;
    saveError.value = "";
  },
  { deep: true },
);

function dismiss() {
  if (saving.value) return;
  if (changed.value) confirmDiscard.value = true;
  else open.value = false;
}

function showInvalidField(event: Event) {
  const section = event.target instanceof Element && event.target.closest("details");
  if (section) section.open = true;
}

async function backToSettings() {
  preview.value = undefined;
  await nextTick();
  form.value?.querySelector<HTMLInputElement>("input:checked")?.focus();
}

async function submit(event: SubmitEvent) {
  if (pendingFilter.value && document.activeElement instanceof HTMLInputElement) {
    document.activeElement.blur();
    await nextTick();
  }
  if (blocked.value || !sourceName(draft.value)) return;
  const payload = createPayload(draft.value);
  saveError.value = "";
  // Pressing Enter in a field can evaluate, but creation needs the explicit Create action.
  if (event.submitter?.getAttribute("value") !== "create") {
    preview.value = payload;
    await nextTick();
    results.value?.focus();
    return;
  }
  saving.value = true;
  try {
    const saved = await DefaultService.postBackups(payload);
    const pending = saved?.status === BackupStatus.PROVISIONING;
    notifications.addNotification(
      new Notification({
        message: pending ? t("dialog.provisioning") : t("dialog.created"),
        color: pending ? "warning" : "success",
      }),
    );
    open.value = false;
    emit("created");
  } catch (reason) {
    saveError.value = backupError(reason, t("common.pleaseRetry"));
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <BackupDialog
    :model-value="open"
    :backup="draft"
    :mode="preview ? 'review' : 'create'"
    :saving="saving"
    @update:model-value="!$event && dismiss()"
  >
    <UiEmptyState
      v-if="!options.projects.length"
      :title="t('dialog.noProjects')"
      :description="t('dialog.needAccess')"
    />
    <template v-else>
      <form ref="form" :id="formId" v-show="!preview" @invalid.capture="showInvalidField" @submit.prevent="submit">
        <fieldset :disabled="saving" class="min-w-0">
          <BackupFields v-model="draft" v-model:pending-filter="pendingFilter" :conflict="conflict">
            <template #source>
              <BackupSourceFields v-model="draft" :options="options" />
            </template>
            <template #destination>
              <BackupDestinationFields v-model="draft" :options="options" :summary="storageSummary" />
            </template>
          </BackupFields>
        </fieldset>
      </form>
      <section
        v-if="preview"
        ref="results"
        tabindex="-1"
        :aria-label="t('dialog.evaluation')"
        class="evaluation grid gap-4"
      >
        <BackupSummary :backup="preview" />
        <dl class="review-settings flex flex-wrap gap-y-1 gap-x-6 text-muted-foreground wrap-anywhere">
          <div v-if="draft.strategy">
            <dt>{{ t("common.strategy") }}</dt>
            <dd>{{ strategyLabels[draft.strategy] }}</dd>
          </div>
          <div>
            <dt>{{ t("common.scope") }}</dt>
            <dd>{{ filterSummary(draft) }}</dd>
          </div>
          <div>
            <dt>{{ t("common.destination") }}</dt>
            <dd>{{ destination }}</dd>
          </div>
        </dl>
        <BackupEvaluation :backup="preview" review />
      </section>
      <ConfirmDialog
        v-model="confirmDiscard"
        :title="t('dialog.discardSettings')"
        :message="t('dialog.discardNew')"
        :cancel-label="t('dialog.keep')"
        :confirm-label="t('dialog.discard')"
        @confirm="open = false"
      />
    </template>
    <template #footer>
      <p v-if="saveError" role="alert" class="w-full max-h-20 overflow-auto wrap-anywhere text-destructive">
        {{ t("dialog.createError", { reason: saveError }) }}
      </p>
      <UiButton v-if="preview" variant="outline" class="mr-auto" :disabled="saving" @click="backToSettings">
        <ArrowLeft aria-hidden="true" /> {{ t("dialog.back") }}
      </UiButton>
      <UiButton v-else variant="ghost" class="mr-auto" :disabled="saving" @click="dismiss">{{
        t("common.cancel")
      }}</UiButton>
      <UiButton
        v-if="!preview && options.projects.length"
        :form="formId"
        type="submit"
        value="evaluate"
        variant="outline"
        :disabled="blocked"
      >
        <ChartNoAxesCombined class="max-sm:hidden" aria-hidden="true" /> {{ t("dialog.evaluate") }}
      </UiButton>
      <UiButton
        v-if="options.projects.length"
        :form="formId"
        type="submit"
        value="create"
        :disabled="blocked"
        :loading="saving"
      >
        <Plus v-if="!saving && !saveError" class="max-sm:hidden" aria-hidden="true" />
        {{ saving ? t("dialog.creating") : saveError ? t("common.retry") : t("dialog.create") }}
      </UiButton>
    </template>
  </BackupDialog>
</template>

<style scoped>
.review-settings > div {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--ui-space-1) var(--ui-space-2);
}
.review-settings dt {
  font-weight: 600;
  color: var(--ui-ink);
}
.evaluation:focus {
  outline: none;
}
</style>
