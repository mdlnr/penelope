<script setup lang="ts">
import BackupJobs from "@/components/BackupJobs.vue";
import RecoveryCommands from "@/components/RecoveryCommands.vue";
import SourceName from "@/components/SourceName.vue";
import StorageRecovery from "@/components/StorageRecovery.vue";
import { backupError, formatBackupTime, isDeleted } from "@/helpers/backups";
import { canRecover } from "@/helpers/jobs";
import { detectOperatingSystem } from "@/helpers/os-detection";
import { bucketError, bucketName } from "@/helpers/recovery";
import { t } from "@/i18n";
import { type Backup, BackupType, DefaultService, type Job } from "@/models/api";
import { UiButton, UiEmptyState } from "@company/ui";
import { ArrowLeft, Clock3, Database, History, Info, Maximize2, Minimize2, Terminal } from "@lucide/vue";
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, useId, watch } from "vue";

const props = defineProps<{ backup: Backup; initialJob?: Job }>();
const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
const platform = ref(detectOperatingSystem());
const picker = ref<InstanceType<typeof BackupJobs>>();
const toolbar = ref<HTMLElement>();
const output = ref<InstanceType<typeof RecoveryCommands>>();
const outputId = useId();
const expanded = ref(false);
const loading = ref(false);
const error = ref("");
const actions = ref<string[]>([]);
const warning = ref("");
const selected = shallowRef<Job>();
const requested = ref(false);
const listMounted = ref(!props.initialJob);
const isStorage = computed(() => props.backup.type === BackupType.CLOUD_STORAGE);
const source = computed(() => bucketName(props.backup.sink ?? ""));
const dataset = computed(() =>
  [props.backup.project, props.backup.bigquery_options?.dataset].filter(Boolean).join("."),
);
const unavailable = computed(() => {
  if (isDeleted(props.backup)) return "deleted";
  if (isStorage.value) return bucketError(source.value) ? "bucketRequired" : "";
  if (props.backup.type !== BackupType.BIG_QUERY) return "unsupported";
  return props.backup.id ? "" : "missing";
});
const isMock = import.meta.env.MODE === "mock";

let active: ReturnType<typeof DefaultService.getRestore> | undefined;
function cancel() {
  active?.cancel?.();
  active = undefined;
  loading.value = false;
}
onBeforeUnmount(cancel);

async function loadRestore(job?: Job) {
  const id = props.backup.id;
  if (!id || loading.value || isStorage.value || unavailable.value || (job && !canRecover(job, id))) return;
  requested.value = true;
  expanded.value = false;
  selected.value = job;
  loading.value = true;
  error.value = "";
  actions.value = [];
  warning.value = "";
  const request = DefaultService.getRestore(id, job?.id);
  active = request;
  try {
    const response = await request;
    if (active !== request) return;
    if (response.backup_id && response.backup_id !== id) {
      error.value = t("recovery.wrongBackup");
    } else {
      warning.value = response.warning ?? "";
      actions.value = response.actions?.flatMap(({ action }) => (action?.trim() ? [action] : [])) ?? [];
      if (!actions.value.length) error.value = t("recovery.noCommands");
    }
  } catch (reason) {
    if (active !== request) return;
    error.value = backupError(reason, t("recovery.error"));
  } finally {
    if (active === request) {
      loading.value = false;
      active = undefined;
    }
  }
}

// On short screens the picker scrolls with the tab. Start each preview at its summary.
watch(loading, async (busy) => {
  await nextTick();
  if (!requested.value || !toolbar.value || toolbar.value.closest("[hidden]")) return;
  const panel = toolbar.value.closest<HTMLElement>('[role="tabpanel"]');
  if (busy) {
    if (panel) panel.scrollTop = 0;
  } else if (panel && panel.scrollHeight > panel.clientHeight && !error.value) {
    toolbar.value.querySelector("button")?.focus({ preventScroll: true });
  } else {
    output.value?.focusPreview();
  }
});

async function backToJobs() {
  cancel();
  requested.value = false;
  listMounted.value = true;
  actions.value = [];
  warning.value = "";
  error.value = "";
  await nextTick();
  picker.value?.focusSelection();
}

// A job can be opened from history before or after this tab has been visited.
watch(
  () => props.initialJob,
  (job) => {
    if (!job) return;
    cancel();
    requested.value = false;
    selected.value = undefined;
    loadRestore(job);
    if (!requested.value) listMounted.value = true;
  },
  { immediate: true },
);
</script>

<template>
  <UiEmptyState v-if="unavailable" :title="t('recovery.unavailable')" :description="t(`recovery.${unavailable}`)">
    <template #icon><History /></template>
  </UiEmptyState>
  <StorageRecovery v-else-if="isStorage" :backup="backup" :source="source" />
  <template v-else>
    <BackupJobs
      v-if="listMounted"
      v-show="!requested"
      ref="picker"
      :backup="backup"
      recoverable
      :selected-id="selected?.id"
      :restoring="loading"
      @restore="loadRestore"
    >
      <template #intro="{ total, latest, loading: fetching }">
        <div class="recovery-intro">
          <History :size="22" aria-hidden="true" />
          <div>
            <h3>{{ latest ? t("recovery.latestPoint") : t("recovery.points") }}</h3>
            <p v-if="latest?.created">
              <time :datetime="latest.created">{{ formatBackupTime(latest.created) }}</time> · {{ zone }}
            </p>
            <p v-else-if="fetching">{{ t("recovery.finding") }}</p>
            <p v-else>{{ t("recovery.choose") }}</p>
          </div>
          <UiButton :disabled="!total || !latest" @click="loadRestore()">
            <Terminal aria-hidden="true" />{{ t("recovery.latestPreview") }}
          </UiButton>
        </div>
      </template>
    </BackupJobs>
    <div v-if="requested" class="command-view query-recovery wrap-anywhere">
      <div ref="toolbar" class="preview-tools">
        <UiButton variant="ghost" size="sm" @click="backToJobs">
          <ArrowLeft aria-hidden="true" />{{ t("recovery.back") }}
        </UiButton>
        <UiButton
          v-if="actions.length"
          variant="ghost"
          size="sm"
          :aria-label="expanded ? t('recovery.collapse') : t('recovery.expand')"
          :title="expanded ? t('recovery.collapse') : t('recovery.expand')"
          :aria-expanded="expanded"
          :aria-controls="outputId"
          @click="expanded = !expanded"
        >
          <Minimize2 v-if="expanded" aria-hidden="true" /><Maximize2 v-else aria-hidden="true" />
          <span>{{ expanded ? t("recovery.collapse") : t("recovery.expand") }}</span>
        </UiButton>
      </div>
      <p v-if="expanded" class="compact-summary">
        <strong>{{
          selected ? (selected.created ? formatBackupTime(selected.created) : selected.id) : t("recovery.latest")
        }}</strong>
        <template v-if="dataset"> · <SourceName :value="dataset" /></template>
      </p>
      <dl v-else class="recovery-summary">
        <div>
          <dt><Clock3 :size="16" aria-hidden="true" />{{ t("jobs.point") }}</dt>
          <dd>
            <strong v-if="!selected">{{ t("recovery.latest") }}</strong>
            <template v-else>
              <strong v-if="selected.created"
                ><time :datetime="selected.created">{{ formatBackupTime(selected.created) }}</time></strong
              >
              <strong v-else>{{ t("recovery.selected") }}</strong>
              <p v-if="selected.created">{{ zone }}</p>
            </template>
            <p v-if="!selected">{{ t("recovery.atRequest") }}</p>
          </dd>
        </div>
        <div>
          <dt><Database :size="16" aria-hidden="true" />{{ t("recovery.destination") }}</dt>
          <dd>
            <strong><SourceName :value="dataset || t('recovery.dataset')" /></strong>
            <p>
              {{ backup.bigquery_options?.use_native_table_snapshots ? t("dialog.native") : t("recovery.exports") }}
            </p>
          </dd>
        </div>
        <div v-if="selected" class="reference">
          <dt>{{ t("recovery.reference") }}</dt>
          <dd>
            <SourceName :value="selected.source || t('recovery.unknown')" /> · <code>{{ selected.id }}</code>
          </dd>
        </div>
      </dl>
      <div v-if="!expanded" class="guidance">
        <Info :size="17" aria-hidden="true" />
        <p>
          {{ selected ? t("recovery.datasetTime") : t("recovery.review") }}
          {{ isMock ? t("recovery.demo") : t("recovery.access") }}
        </p>
      </div>
      <p v-if="warning" role="alert" class="text-destructive">{{ warning }}</p>
      <RecoveryCommands
        :id="outputId"
        ref="output"
        v-model:platform="platform"
        :actions="actions"
        :loading="loading"
        :error="error"
        :backup-id="backup.id"
        @retry="loadRestore(selected)"
      />
    </div>
  </template>
</template>

<style scoped>
.recovery-intro {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--ui-space-3);
  padding: 0.875rem var(--dialog-inset, 1rem);
  background: var(--ui-subtle);
  border-bottom: 1px solid var(--ui-border);
}
.recovery-intro > svg,
dt svg,
.guidance svg {
  color: var(--ui-primary);
  flex-shrink: 0;
}
.recovery-intro div {
  flex: 1 1 13rem;
  overflow-wrap: anywhere;
}
.recovery-intro p,
.recovery-summary p {
  margin-top: 0.125rem;
  color: var(--ui-muted);
  font-size: 0.8125rem;
  overflow-wrap: anywhere;
}
time {
  font-variant-numeric: tabular-nums;
}
@container jobs (max-width: 29rem) {
  .recovery-intro {
    padding-block: 0.75rem;
    gap: 0.5rem;
  }
  .recovery-intro > svg {
    display: none;
  }
  .recovery-intro button {
    padding-inline: 0.625rem;
  }
}
@container jobs (max-width: 23rem) {
  .recovery-intro button svg {
    display: none;
  }
}
@container job-panel (max-height: 28rem) {
  .recovery-intro {
    padding-block: 0.5rem;
  }
}
.query-recovery {
  container: summary / inline-size;
  display: flex;
  flex-direction: column;
  height: 100%;
  min-width: 0;
  gap: 0.625rem;
}
.preview-tools {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  margin-block: -0.375rem;
}
.preview-tools button {
  color: var(--ui-primary);
  padding-inline: 0.5rem;
  font-size: var(--ui-text-sm);
}
.compact-summary {
  background: var(--ui-subtle);
  border-radius: var(--ui-radius);
  padding: 0.5rem 0.75rem;
}
.recovery-summary {
  display: grid;
  flex-shrink: 0;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  padding: 0.75rem 1rem;
  background: var(--ui-subtle);
  border-radius: var(--ui-radius-lg);
  gap: 0.5rem 1.5rem;
}
dt,
.reference,
.guidance {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}
dt {
  color: var(--ui-muted);
  font-weight: 600;
}
dd strong {
  display: block;
  font-size: var(--ui-text-md);
  margin-top: 0.125rem;
}
.reference {
  grid-column: 1/-1;
  border-top: 1px solid var(--ui-border);
  padding-top: 0.5rem;
}
.reference dt {
  flex: none;
}
.reference code {
  font-size: 0.8125rem;
  display: inline-block;
  max-width: 100%;
  user-select: all;
}
.guidance {
  color: var(--ui-muted);
  align-items: flex-start;
}
.guidance svg {
  margin-top: 0.125rem;
}
@container summary (max-width: 28rem) {
  .recovery-summary {
    grid-template-columns: minmax(0, 1fr);
    padding: 0.75rem;
    gap: 0.5rem;
  }
  .recovery-summary > div {
    display: grid;
    grid-template-columns: 7.25rem minmax(0, 1fr);
    gap: 0.5rem;
    align-items: start;
  }
  .recovery-summary dt,
  .guidance {
    font-size: 0.8125rem;
  }
  dd strong {
    font-size: var(--ui-text-sm);
    margin-top: 0;
  }
  .reference dd {
    font-size: 0.8125rem;
  }
}
@container summary (max-width: 26rem) {
  .preview-tools button span {
    display: none;
  }
}
@container summary (max-width: 21rem) {
  .recovery-summary dt svg {
    display: none;
  }
  .recovery-summary > div {
    grid-template-columns: 5.625rem minmax(0, 1fr);
  }
}
</style>
