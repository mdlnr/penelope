/* generated using openapi-typescript-codegen -- do not edit */
/* istanbul ignore file */
/* tslint:disable */
/* eslint-disable */
import type { HealthSource } from './HealthSource';
export type BackupHealth = {
    as_of: string;
    since: string;
    totals: {
        total_backups: number;
        total_rows: number;
        unresolved_sources: number;
        stuck_jobs: number;
        overdue_backups: number;
        failed_jobs_in_window: number;
        rpo_at_risk_sources: number;
        rpo_unknown_sources: number;
    };
    matching_rows: number;
    sources: Array<HealthSource>;
};

