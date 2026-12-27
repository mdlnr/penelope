import { formatBackupTime } from "@/helpers/backups";
import { type Job, JobStatus } from "@/models/api";
import type { Tone } from "@company/ui";

export const jobLabels: Record<JobStatus, string> = {
  [JobStatus.FINISHED_OK]: "Succeeded",
  [JobStatus.FINISHED_ERROR]: "Failed",
  [JobStatus.FINISHED_QUOTA_ERROR]: "Quota exceeded",
  [JobStatus.ERROR]: "Error",
  [JobStatus.PENDING]: "Pending",
  [JobStatus.SCHEDULED]: "Scheduled",
  [JobStatus.NOT_SCHEDULED]: "Not scheduled",
  [JobStatus.JOB_DELETED]: "Deleted",
};

export const jobTones: Partial<Record<JobStatus, Tone>> = {
  [JobStatus.SCHEDULED]: "info",
  [JobStatus.PENDING]: "warning",
  [JobStatus.FINISHED_OK]: "success",
  [JobStatus.ERROR]: "danger",
  [JobStatus.FINISHED_ERROR]: "danger",
  [JobStatus.FINISHED_QUOTA_ERROR]: "danger",
};

export const jobFilters = [
  {
    value: [JobStatus.ERROR, JobStatus.FINISHED_ERROR, JobStatus.FINISHED_QUOTA_ERROR].join(","),
    label: "All failures",
  },
  ...Object.entries(jobLabels).map(([value, label]) => ({ value, label })),
];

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
  if (recovery) return [job.source, job.id, job.foreign_job_id].filter(Boolean).join(" ").toLocaleLowerCase();
  return [
    job.source,
    job.id,
    job.foreign_job_id,
    job.status,
    job.status && jobLabels[job.status],
    job.created,
    job.updated,
    job.created && formatBackupTime(job.created),
    job.updated && formatBackupTime(job.updated),
  ]
    .filter(Boolean)
    .join(" ")
    .toLocaleLowerCase();
}
