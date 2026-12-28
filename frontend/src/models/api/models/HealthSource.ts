/* generated using openapi-typescript-codegen -- do not edit */
/* istanbul ignore file */
/* tslint:disable */
/* eslint-disable */
import type { BackupStatus } from './BackupStatus';
import type { BackupStrategy } from './BackupStrategy';
import type { BackupType } from './BackupType';
import type { JobStatus } from './JobStatus';
export type HealthSource = {
    project: string;
    dataset?: string;
    backup_id: string;
    state: BackupStatus;
    type: BackupType;
    strategy: BackupStrategy;
    /**
     * Table, partition or bucket. Empty when there is no recorded source inventory.
     */
    source: string;
    schedule: HealthSource.schedule;
    last_scheduled?: string;
    last_success_job_created_at?: string;
    rpo_hours: number;
    rpo_evidence: HealthSource.rpo_evidence;
    failure: HealthSource.failure;
    failed_jobs_in_window: number;
    failure_job_id?: string;
    failure_job_created_at?: string;
    failure_status?: JobStatus;
    stuck_count: number;
    oldest_stuck_job_id?: string;
    stuck_since?: string;
};
export namespace HealthSource {
    export enum schedule {
        DELETED = 'deleted',
        DELETING = 'deleting',
        PAUSED = 'paused',
        SOURCE_MISSING = 'source_missing',
        ONE_TIME = 'one_time',
        NEVER_SCHEDULED_OVERDUE = 'never_scheduled_overdue',
        NEVER_SCHEDULED = 'never_scheduled',
        OVERDUE = 'overdue',
        SCHEDULED = 'scheduled',
    }
    export enum rpo_evidence {
        NOT_APPLICABLE = 'not_applicable',
        UNKNOWN = 'unknown',
        AT_RISK = 'at_risk',
        RECENT_JOB = 'recent_job',
    }
    export enum failure {
        NONE = 'none',
        RESOLVED = 'resolved',
        UNRESOLVED = 'unresolved',
    }
}

