import { formatBackupTime } from "@/helpers/backups";
import { locale, t } from "@/i18n";
import { type Job, JobStatus } from "@/models/api";
import type { Tone } from "@company/ui";
import { computed } from "vue";

export const jobLabels = computed<Record<JobStatus, string>>(() => ({
  [JobStatus.FINISHED_OK]: t("jobStatus.success"),
  [JobStatus.FINISHED_ERROR]: t("jobStatus.failure"),
  [JobStatus.FINISHED_QUOTA_ERROR]: t("jobStatus.quota"),
  [JobStatus.ERROR]: t("jobStatus.error"),
  [JobStatus.PENDING]: t("jobStatus.pending"),
  [JobStatus.SCHEDULED]: t("jobStatus.scheduled"),
  [JobStatus.NOT_SCHEDULED]: t("jobStatus.unscheduled"),
  [JobStatus.JOB_DELETED]: t("jobStatus.deleted"),
}));

export const jobTones: Partial<Record<JobStatus, Tone>> = {
  [JobStatus.SCHEDULED]: "info",
  [JobStatus.PENDING]: "warning",
  [JobStatus.FINISHED_OK]: "success",
  [JobStatus.ERROR]: "danger",
  [JobStatus.FINISHED_ERROR]: "danger",
  [JobStatus.FINISHED_QUOTA_ERROR]: "danger",
};

export const jobFilters = computed(() => [
  {
    value: [JobStatus.ERROR, JobStatus.FINISHED_ERROR, JobStatus.FINISHED_QUOTA_ERROR].join(","),
    label: t("jobStatus.failures"),
  },
  ...Object.entries(jobLabels.value).map(([value, label]) => ({ value, label })),
]);

export function jobKey(job: Job) {
  return job.id || [job.foreign_job_id, job.source, job.created, job.updated].join("/");
}

export function canRecover(job: Job, backupId?: string) {
  return (
    !!job.id && !job.deleted && job.status === JobStatus.FINISHED_OK && (!job.backup_id || job.backup_id === backupId)
  );
}

// Match the calendar date shown in JobTime, including jobs near local midnight.
export function localJobDate(created?: string) {
  const date = new Date(created ?? "");
  if (!Number.isFinite(date.getTime())) return "";
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${date.getFullYear()}-${month}-${day}`;
}

export function jobSearchText(job: Job, recovery = false) {
  if (recovery)
    return [job.source, job.id, job.foreign_job_id].filter(Boolean).join(" ").toLocaleLowerCase(locale.value);
  return [
    job.source,
    job.id,
    job.foreign_job_id,
    job.status,
    job.status && jobLabels.value[job.status],
    job.created,
    job.updated,
    job.created && formatBackupTime(job.created),
    job.updated && formatBackupTime(job.updated),
  ]
    .filter(Boolean)
    .join(" ")
    .toLocaleLowerCase(locale.value);
}
