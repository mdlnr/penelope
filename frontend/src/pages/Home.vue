<script setup lang="ts">
import BackupCreateDialog from "@/components/BackupCreateDialog.vue";
import BackupTable from "@/components/BackupTable.vue";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import { isActive, statusLabels } from "@/helpers/backups";
import { type Backup, BackupStatus, DefaultService } from "@/models/api";
import Notification from "@/models/notification";
import { useNotificationsStore } from "@/stores";
import { UiButton, UiCard, UiEmptyState, UiInput, UiPageHeader, UiSelect } from "@company/ui";
import { Archive, Pause, Play, Plus, RefreshCw, Search, SearchX, Trash2, TriangleAlert, X } from "@lucide/vue";
import { computed, ref, watch } from "vue";

const notifications = useNotificationsStore();
const backups = ref<Backup[]>([]);
const selected = ref<Backup[]>([]);
const showCreate = ref(false);
const showDelete = ref(false);
const search = ref("");
const status = ref<string>();
const loading = ref(false);
const updating = ref(false);
const failed = ref(false);
const statusOptions = Object.entries(statusLabels).map(([value, label]) => ({ value, label }));
const rows = computed(() =>
  status.value ? backups.value.filter((backup) => backup.status === status.value) : backups.value,
);
const selectedCount = computed(() => selected.value.length);
const canResume = computed(() => selected.value.every((backup) => backup.status === BackupStatus.PAUSED));
const canPause = computed(() => selected.value.every(isActive));
const canDelete = computed(() =>
  selected.value.every((backup) => isActive(backup) || backup.status === BackupStatus.FINISHED),
);
const selectionLabel = computed(() => `${selectedCount.value} backup${selectedCount.value === 1 ? "" : "s"}`);

// Never apply an action to rows hidden by a changed filter.
watch([search, status], () => (selected.value = []));

async function refresh() {
  loading.value = true;
  failed.value = false;
  selected.value = [];
  await DefaultService.getBackups()
    .then(({ backups: items }) => (backups.value = items ?? []))
    .catch((error) => {
      failed.value = true;
      notifications.handleError(error);
    })
    .finally(() => (loading.value = false));
}

async function changeStatus(next: BackupStatus, verb: string) {
  if (!selectedCount.value || updating.value) return;
  updating.value = true;
  await Promise.all(
    selected.value.map(({ id }) =>
      DefaultService.patchBackups({ backup_id: id, status: next })
        .then(() =>
          notifications.addNotification(new Notification({ message: `Backup ${id} ${verb}`, color: "success" })),
        )
        .catch(notifications.handleError),
    ),
  );
  showDelete.value = false;
  updating.value = false;
  await refresh();
}

refresh();
</script>

<template>
  <UiPageHeader title="Backups">
    <template #actions>
      <UiButton variant="outline" :loading="loading" :disabled="updating" @click="refresh">
        <RefreshCw v-if="!loading" aria-hidden="true" /> Refresh
      </UiButton>
      <UiButton :disabled="updating" @click="showCreate = true"><Plus aria-hidden="true" /> Create backup</UiButton>
    </template>
  </UiPageHeader>

  <UiCard flush>
    <template #header>
      <div class="flex flex-wrap gap-3 grow">
        <div class="w-full sm:max-w-sm">
          <UiInput
            v-model="search"
            type="search"
            label="Search backups"
            hide-label
            placeholder="Search backups"
            :disabled="updating"
          >
            <template #prefix><Search /></template>
          </UiInput>
        </div>
        <UiSelect
          v-model="status"
          label="Filter by status"
          hide-label
          :options="statusOptions"
          placeholder="All statuses"
          :disabled="updating"
        />
      </div>
      <div v-if="selectedCount" class="flex flex-wrap gap-2 items-center">
        <UiButton variant="ghost" size="sm" :disabled="updating" @click="selected = []">
          {{ selectedCount }} selected <X aria-label="Clear selection" />
        </UiButton>
        <UiButton
          variant="outline"
          size="sm"
          :disabled="updating || !canResume"
          @click="changeStatus(BackupStatus.NOT_STARTED, 'resumed')"
          ><Play aria-hidden="true" />Resume</UiButton
        >
        <UiButton
          variant="outline"
          size="sm"
          :disabled="updating || !canPause"
          @click="changeStatus(BackupStatus.PAUSED, 'paused')"
          ><Pause aria-hidden="true" />Pause</UiButton
        >
        <UiButton variant="danger" size="sm" :disabled="updating || !canDelete" @click="showDelete = true"
          ><Trash2 aria-hidden="true" />Delete</UiButton
        >
      </div>
      <span v-else-if="!loading && !failed" class="text-sm text-muted-foreground"
        >{{ backups.length }} {{ backups.length === 1 ? "backup" : "backups" }}</span
      >
    </template>
    <UiEmptyState v-if="failed" title="Unable to load backups" description="Refresh to try again.">
      <template #icon><TriangleAlert /></template>
      <UiButton variant="outline" @click="refresh">Try again</UiButton>
    </UiEmptyState>
    <BackupTable
      v-else
      v-model="selected"
      :rows="rows"
      :query="search"
      :loading="loading || updating"
      @updated="refresh"
    >
      <template #empty>
        <UiEmptyState
          v-if="search || status"
          title="No matching backups"
          description="Try another search or clear the filters."
        >
          <template #icon><SearchX /></template>
          <UiButton
            variant="outline"
            @click="
              search = '';
              status = undefined;
            "
            >Clear filters</UiButton
          >
        </UiEmptyState>
        <UiEmptyState
          v-else
          title="No backups yet"
          description="Create a backup for a Cloud Storage bucket or BigQuery dataset."
        >
          <template #icon><Archive /></template>
        </UiEmptyState>
      </template>
    </BackupTable>
  </UiCard>
  <BackupCreateDialog v-model="showCreate" @created="refresh" />
  <ConfirmDialog
    v-model="showDelete"
    :title="'Delete ' + selectionLabel + '?'"
    message="The selected backups will be marked for deletion."
    confirm-label="Delete"
    :loading="updating"
    @confirm="changeStatus(BackupStatus.TO_DELETE, 'marked for deletion')"
  />
</template>
