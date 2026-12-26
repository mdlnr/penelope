<script setup lang="ts">
import { type Backup, DefaultService, type Job, JobStatus } from "@/models/api";
import { useNotificationsStore } from "@/stores";
import {
  type PageRequest,
  type TableColumn,
  type Tone,
  UiBadge,
  UiButton,
  UiDataTable,
  UiEmptyState,
} from "@company/ui";
import { Terminal } from "@lucide/vue";
import { computed, onBeforeUnmount, ref } from "vue";

const props = defineProps<{ backup: Backup; recoverable?: boolean; restoring?: boolean }>();
const emit = defineEmits<{ restore: [jobId: string] }>();
const notifications = useNotificationsStore();
const jobs = ref<Job[]>([]);
const loading = ref(false);
const failed = ref(false);
const count = computed(() => (props.recoverable ? props.backup.recoverable_jobs_total : props.backup.jobs_total) ?? 0);
const columns: TableColumn<Job>[] = [
  { label: "Source", key: "source" },
  { label: "Updated", key: "updated" },
];
if (props.recoverable) columns.push({ label: "Actions", key: "actions", align: "end" });
else {
  columns.unshift({ label: "Status", key: "status" });
  columns.push({ label: "Foreign job ID", key: "foreign_job_id" });
}
const tones: Partial<Record<JobStatus, Tone>> = {
  [JobStatus.SCHEDULED]: "warning",
  [JobStatus.FINISHED_OK]: "success",
  [JobStatus.ERROR]: "danger",
  [JobStatus.FINISHED_ERROR]: "danger",
  [JobStatus.FINISHED_QUOTA_ERROR]: "danger",
};

let generation = 0;
onBeforeUnmount(() => generation++);

function load({ page, pageSize }: PageRequest) {
  const request = ++generation;
  if (!props.backup.id) return;
  if (
    !props.recoverable &&
    page === 1 &&
    props.backup.jobs &&
    props.backup.jobs.length >= Math.min(count.value, pageSize)
  ) {
    jobs.value = props.backup.jobs.slice(0, pageSize);
    loading.value = false;
    failed.value = false;
    return;
  }
  loading.value = true;
  failed.value = false;
  jobs.value = [];
  // The initial backup response mixes successful and failed jobs. Filter every recovery page on the server.
  DefaultService.getSingleBackup(
    props.backup.id,
    pageSize,
    page - 1,
    props.recoverable ? JobStatus.FINISHED_OK : undefined,
  )
    .then(({ jobs: rows }) => {
      if (generation === request) jobs.value = rows ?? [];
    })
    .catch((error) => {
      if (generation !== request) return;
      failed.value = true;
      notifications.handleError(error);
    })
    .finally(() => {
      if (generation === request) loading.value = false;
    });
}
</script>

<template>
  <UiDataTable
    class="wrap-anywhere"
    :label="recoverable ? 'Recoverable jobs' : 'Backup jobs'"
    :columns="columns"
    :rows="jobs"
    :total="count"
    :page-size="10"
    :loading="loading"
    :row-key="(job) => job.id || job.foreign_job_id || job.source + '/' + job.updated"
    @page-change="load"
  >
    <template #status="{ row }">
      <UiBadge v-if="row.status" dot :tone="tones[row.status]">{{ row.status }}</UiBadge>
      <span v-else>—</span>
    </template>
    <template #actions="{ row }">
      <UiButton
        variant="outline"
        size="sm"
        :disabled="restoring || !row.id || row.status !== JobStatus.FINISHED_OK"
        @click="row.id && emit('restore', row.id)"
        ><Terminal aria-hidden="true" />Recovery until this job</UiButton
      >
    </template>
    <template #empty>
      <UiEmptyState :title="failed ? 'Unable to load jobs' : recoverable ? 'No recoverable jobs' : 'No jobs yet'" />
    </template>
  </UiDataTable>
</template>
