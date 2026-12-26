<script setup lang="ts">
import BackupEditDialog from "@/components/BackupEditDialog.vue";
import BackupViewDialog from "@/components/BackupViewDialog.vue";
import {
  bigqueryLink,
  cloudStorageLink,
  isActive,
  isDeleted,
  projectLink,
  sourceName,
  statusLabels,
  statusTones,
} from "@/helpers/backups";
import { type Backup, BackupStatus, BackupType } from "@/models/api";
import { type TableColumn, UiBadge, UiButton, UiCheckbox, UiDataTable } from "@company/ui";
import { Database, Eye, HardDrive, Pencil } from "@lucide/vue";
import { ref } from "vue";

defineProps<{ rows: Backup[]; query: string; loading: boolean }>();
const emit = defineEmits<{ updated: [] }>();
const selected = defineModel<Backup[]>({ required: true });
const viewId = ref<string>();
const editId = ref<string>();

const columns: TableColumn<Backup>[] = [
  { label: "Select", key: "select", hideLabel: true, sortable: false },
  {
    label: "Source",
    key: "source",
    value: (row) => [sourceName(row), row.type, ...(row.bigquery_options?.table ?? [])].join(" "),
  },
  { label: "Project", key: "project" },
  { label: "Status", key: "status", value: (row) => row.status && statusLabels[row.status] + " " + row.status },
  { label: "Strategy", key: "strategy" },
  { label: "Target", key: "targetName", value: (row) => [row.sink, row.sink_project].join(" ") },
  { label: "Class", key: "data_availability_class" },
  { label: "Recovery", key: "recovery_point_objective" },
  { label: "Created", key: "created" },
  { label: "Actions", key: "actions", sortable: false, align: "end" },
];
const date = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric", year: "numeric" });
const time = new Intl.DateTimeFormat("en-US", { timeStyle: "medium" });

function select(row: Backup, checked: boolean) {
  selected.value = checked ? [...selected.value, row] : selected.value.filter((item) => item.id !== row.id);
}
</script>

<template>
  <UiDataTable
    class="backup-table"
    label="Backups"
    :rows="rows"
    :columns="columns"
    :query="query"
    :loading="loading"
    :row-key="(row) => row.id ?? row.project + '/' + sourceName(row)"
  >
    <template #select="{ row }">
      <UiCheckbox
        v-if="isActive(row) || row.status === BackupStatus.PAUSED || row.status === BackupStatus.FINISHED"
        :label="'Select backup ' + (sourceName(row) || row.id)"
        hide-label
        :disabled="loading || !row.id"
        :model-value="selected.some((item) => row.id === item.id)"
        @update:model-value="select(row, !!$event)"
      />
    </template>
    <template #source="{ row }">
      <div class="flex gap-2">
        <Database
          v-if="row.type === BackupType.BIG_QUERY"
          :size="17"
          class="mt-0.5 shrink-0 text-primary"
          aria-hidden="true"
        />
        <HardDrive v-else :size="17" class="mt-0.5 shrink-0 text-muted-foreground" aria-hidden="true" />
        <div class="min-w-28 wrap-anywhere">
          <a
            target="_blank"
            rel="noopener"
            class="font-semibold"
            :href="
              row.type === BackupType.BIG_QUERY
                ? bigqueryLink(row.project, sourceName(row))
                : cloudStorageLink(row.project, sourceName(row))
            "
            >{{ sourceName(row) || "—" }}</a
          >
          <div class="text-xs text-muted-foreground">
            {{ row.type === BackupType.BIG_QUERY ? "BigQuery" : "Cloud Storage" }}
          </div>
          <ul v-if="row.bigquery_options?.table?.length" class="text-xs">
            <li v-for="table in row.bigquery_options.table" :key="table">
              <a :href="bigqueryLink(row.project, sourceName(row), table)" target="_blank" rel="noopener">{{
                table
              }}</a>
            </li>
          </ul>
        </div>
      </div>
    </template>
    <template #project="{ row }">
      <a class="wrap-anywhere" :href="projectLink(row.project)" target="_blank" rel="noopener">{{ row.project }}</a>
    </template>
    <template #status="{ row }">
      <UiBadge v-if="row.status" dot :tone="statusTones[row.status]">{{ statusLabels[row.status] }}</UiBadge>
      <span v-else>—</span>
    </template>
    <template #targetName="{ row }">
      <span v-if="row.bigquery_options?.use_native_table_snapshots">Native table snapshot</span>
      <div v-else class="min-w-28 wrap-anywhere">
        <a :href="cloudStorageLink(row.sink_project, row.sink)" target="_blank" rel="noopener">{{ row.sink || "—" }}</a>
        <a class="block text-xs" :href="projectLink(row.sink_project)" target="_blank" rel="noopener">{{
          row.sink_project
        }}</a>
      </div>
    </template>
    <template #recovery_point_objective="{ row }">
      <div class="text-xs whitespace-nowrap">RPO {{ row.recovery_point_objective ?? "—" }} h</div>
      <div class="text-xs whitespace-nowrap text-muted-foreground">
        RTO {{ row.recovery_time_objective ?? "—" }} min
      </div>
    </template>
    <template #created="{ row }">
      <time
        v-if="row.created && !Number.isNaN(Date.parse(row.created))"
        :datetime="row.created"
        class="whitespace-nowrap"
      >
        {{ date.format(new Date(row.created)) }}
        <span class="block text-xs text-muted-foreground">{{ time.format(new Date(row.created)) }}</span>
      </time>
      <span v-else>—</span>
    </template>
    <template #actions="{ row }">
      <div class="flex justify-end">
        <UiButton
          title="View details"
          :aria-label="'View details for ' + (sourceName(row) || row.id)"
          size="icon"
          variant="ghost"
          :disabled="loading || isDeleted(row) || !row.id"
          @click="viewId = row.id"
          ><Eye aria-hidden="true"
        /></UiButton>
        <UiButton
          title="Edit backup"
          :aria-label="'Edit backup ' + (sourceName(row) || row.id)"
          size="icon"
          variant="ghost"
          :disabled="loading || isDeleted(row) || !row.id"
          @click="editId = row.id"
          ><Pencil aria-hidden="true"
        /></UiButton>
      </div>
    </template>
    <template #empty><slot name="empty" /></template>
  </UiDataTable>
  <BackupViewDialog :id="viewId" @close="viewId = undefined" />
  <BackupEditDialog :id="editId" @close="editId = undefined" @updated="emit('updated')" />
</template>

<style scoped>
.backup-table :deep(:is(th, td):first-child) {
  padding-inline-end: 0;
}
.backup-table :deep(:is(th, td):last-child) {
  position: sticky;
  inset-inline-end: 0;
  background-color: var(--ui-surface);
  border-inline-start: 1px solid var(--ui-border);
}
.backup-table :deep(th:last-child) {
  background-color: var(--ui-canvas);
}
</style>
