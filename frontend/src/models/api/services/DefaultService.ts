/* generated using openapi-typescript-codegen -- do not edit */
/* istanbul ignore file */
/* tslint:disable */
/* eslint-disable */
import type { Backup } from '../models/Backup';
import type { BackupHealth } from '../models/BackupHealth';
import type { BigQueryOptions } from '../models/BigQueryOptions';
import type { CreateRequest } from '../models/CreateRequest';
import type { GCSOptions } from '../models/GCSOptions';
import type { HealthIndicator } from '../models/HealthIndicator';
import type { MirrorOptions } from '../models/MirrorOptions';
import type { RestoreResponse } from '../models/RestoreResponse';
import type { SnapshotOptions } from '../models/SnapshotOptions';
import type { SourceProject } from '../models/SourceProject';
import type { TargetOptions } from '../models/TargetOptions';
import type { UpdateRequest } from '../models/UpdateRequest';
import type { UpdateResponse } from '../models/UpdateResponse';
import type { UserResponse } from '../models/UserResponse';
import type { CancelablePromise } from '../core/CancelablePromise';
import { OpenAPI } from '../core/OpenAPI';
import { request as __request } from '../core/request';
export class DefaultService {
    /**
     * Get current user
     * @returns UserResponse OK
     * @throws ApiError
     */
    public static getUsersMe(): CancelablePromise<UserResponse> {
        return __request(OpenAPI, {
            method: 'GET',
            url: '/users/me',
            errors: {
                400: `Bad Request`,
            },
        });
    }
    /**
     * Get all backups
     * @param project Project ID
     * @returns any OK
     * @throws ApiError
     */
    public static getBackups(
        project?: string,
    ): CancelablePromise<{
        backups?: Array<Backup>;
    }> {
        return __request(OpenAPI, {
            method: 'GET',
            url: '/backups',
            query: {
                'project': project,
            },
            errors: {
                400: `Bad Request`,
            },
        });
    }
    /**
     * Create a new backup
     * @param requestBody
     * @returns Backup Saved. Backups in Provisioning retry destination setup before scheduling.
     * @throws ApiError
     */
    public static postBackups(
        requestBody: CreateRequest,
    ): CancelablePromise<Backup> {
        return __request(OpenAPI, {
            method: 'POST',
            url: '/backups',
            body: requestBody,
            mediaType: 'application/json',
            errors: {
                400: `Bad Request`,
            },
        });
    }
    /**
     * Update a backup
     * @param requestBody
     * @returns UpdateResponse OK
     * @throws ApiError
     */
    public static patchBackups(
        requestBody: UpdateRequest,
    ): CancelablePromise<UpdateResponse> {
        return __request(OpenAPI, {
            method: 'PATCH',
            url: '/backups',
            body: requestBody,
            mediaType: 'application/json',
            errors: {
                400: `Bad Request`,
                404: `Backup not found`,
                412: `Update could not be completed`,
            },
        });
    }
    /**
     * Read backup health across authorized source projects
     * Job metadata only. Recent failures cover 24 hours. Older unresolved failures remain visible. RPO evidence uses job creation time and does not prove recoverability.
     * @param project Limit the report to this source project.
     * @param indicator Filter source rows without changing the report totals.
     * @param page Zero-based page with a maximum offset of 1000000.
     * @param size
     * @returns BackupHealth Summary for all backups in scope and one page of matching sources.
     * @throws ApiError
     */
    public static getBackupHealth(
        project?: string,
        indicator?: HealthIndicator,
        page?: number,
        size: number = 25,
    ): CancelablePromise<BackupHealth> {
        return __request(OpenAPI, {
            method: 'GET',
            url: '/backups/health',
            query: {
                'project': project,
                'indicator': indicator,
                'page': page,
                'size': size,
            },
            errors: {
                400: `Invalid filter or page`,
                401: `Authentication required`,
                403: `No readable project in scope`,
                500: `Health report unavailable`,
            },
        });
    }
    /**
     * Get a backup
     * @param backupId Backup ID
     * @param size Size of job page
     * @param page Page of job page
     * @param jobStatuses Comma separated list of job statuses to filter jobs
     * @returns Backup OK
     * @throws ApiError
     */
    public static getSingleBackup(
        backupId: string,
        size?: number,
        page?: number,
        jobStatuses?: string,
    ): CancelablePromise<Backup> {
        return __request(OpenAPI, {
            method: 'GET',
            url: '/backups/{backupId}',
            path: {
                'backupId': backupId,
            },
            query: {
                'size': size,
                'page': page,
                'job_statuses': jobStatuses,
            },
            errors: {
                400: `Bad Request`,
            },
        });
    }
    /**
     * Calculate backup costs
     * @param requestBody
     * @returns any OK
     * @throws ApiError
     */
    public static postBackupsCalculate(
        requestBody: {
            type?: string;
            strategy?: string;
            project?: string;
            target?: TargetOptions;
            snapshot_options?: SnapshotOptions;
            mirror_options?: MirrorOptions;
            bigquery_options?: BigQueryOptions;
            gcs_options?: GCSOptions;
        },
    ): CancelablePromise<{
        /**
         * Explains an empty estimate, including native BigQuery snapshots.
         */
        unavailable_reason?: string;
        /**
         * Monthly costs for twelve 30-day periods, or an empty list when unavailable.
         */
        costs?: Array<{
            cost?: number;
            currency?: string;
            name?: string;
            /**
             * One-based forecast month.
             */
            period?: number;
            size_in_bytes?: number;
        }>;
    }> {
        return __request(OpenAPI, {
            method: 'POST',
            url: '/backups/calculate',
            body: requestBody,
            mediaType: 'application/json',
            errors: {
                400: `Bad Request`,
            },
        });
    }
    /**
     * Checks backup compliance level
     * @param requestBody
     * @returns any OK
     * @throws ApiError
     */
    public static postBackupsCompliance(
        requestBody: {
            type?: string;
            strategy?: string;
            project?: string;
            target?: TargetOptions;
            snapshot_options?: SnapshotOptions;
            mirror_options?: MirrorOptions;
            bigquery_options?: BigQueryOptions;
            gcs_options?: GCSOptions;
        },
    ): CancelablePromise<{
        checks?: Array<{
            field?: string;
            passed?: boolean;
            description?: string;
            details?: string;
        }>;
    }> {
        return __request(OpenAPI, {
            method: 'POST',
            url: '/backups/compliance',
            body: requestBody,
            mediaType: 'application/json',
            errors: {
                400: `Bad Request`,
            },
        });
    }
    /**
     * Restore a backup
     * @param backupId Backup ID
     * @param jobIdForTimestamp Successful live job of this backup. Omit to use the latest recoverable exports.
     * @returns RestoreResponse Available commands and an optional warning when recovery is incomplete.
     * @throws ApiError
     */
    public static getRestore(
        backupId: string,
        jobIdForTimestamp?: string,
    ): CancelablePromise<RestoreResponse> {
        return __request(OpenAPI, {
            method: 'GET',
            url: '/restore/{backupId}',
            path: {
                'backupId': backupId,
            },
            query: {
                'jobIDForTimestamp': jobIdForTimestamp,
            },
            errors: {
                400: `Bad Request`,
                404: `Backup or restore point unavailable`,
            },
        });
    }
    /**
     * Get all available backup regions
     * @returns any OK
     * @throws ApiError
     */
    public static getConfigRegions(): CancelablePromise<{
        regions?: Array<string>;
    }> {
        return __request(OpenAPI, {
            method: 'GET',
            url: '/config/regions',
            errors: {
                400: `Bad Request`,
            },
        });
    }
    /**
     * Get all available backup storge classes
     * @returns any OK
     * @throws ApiError
     */
    public static getConfigStorageClasses(): CancelablePromise<{
        storage_classes?: Array<string>;
    }> {
        return __request(OpenAPI, {
            method: 'GET',
            url: '/config/storage_classes',
            errors: {
                400: `Bad Request`,
            },
        });
    }
    /**
     * Get all datasets
     * @param projectId Project ID
     * @returns any OK
     * @throws ApiError
     */
    public static getDatasets(
        projectId: string,
    ): CancelablePromise<{
        datasets?: Array<string>;
    }> {
        return __request(OpenAPI, {
            method: 'GET',
            url: '/datasets/{projectId}',
            path: {
                'projectId': projectId,
            },
            errors: {
                400: `Bad Request`,
            },
        });
    }
    /**
     * Get all buckets
     * @param projectId Project ID
     * @returns any OK
     * @throws ApiError
     */
    public static getBuckets(
        projectId: string,
    ): CancelablePromise<{
        buckets?: Array<string>;
    }> {
        return __request(OpenAPI, {
            method: 'GET',
            url: '/buckets/{projectId}',
            path: {
                'projectId': projectId,
            },
            errors: {
                400: `Bad Request`,
            },
        });
    }
    /**
     * Get source project
     * @param projectId Project ID
     * @returns any OK
     * @throws ApiError
     */
    public static getSourceProject(
        projectId: string,
    ): CancelablePromise<{
        source_project?: SourceProject;
    }> {
        return __request(OpenAPI, {
            method: 'GET',
            url: '/sourceProject/{projectId}',
            path: {
                'projectId': projectId,
            },
            errors: {
                400: `Bad Request`,
            },
        });
    }
    /**
     * Run a task
     * @param task Task name
     * @returns any Created
     * @throws ApiError
     */
    public static getTasks(
        task: string,
    ): CancelablePromise<any> {
        return __request(OpenAPI, {
            method: 'GET',
            url: '/tasks/{task}',
            path: {
                'task': task,
            },
            errors: {
                403: `Forbidden`,
            },
        });
    }
    /**
     * Schedule cleanup of a Cloud Storage mirror trashcan
     * @param backupId Backup ID
     * @returns void
     * @throws ApiError
     */
    public static postTrashcansCleanUp(
        backupId: string,
    ): CancelablePromise<void> {
        return __request(OpenAPI, {
            method: 'POST',
            url: '/trashcans/{backupId}/clean_up',
            path: {
                'backupId': backupId,
            },
            errors: {
                400: `Backup has no available trashcan`,
                403: `Only the project owner may schedule cleanup`,
                404: `Backup not found`,
                409: `Cleanup has already been scheduled or is running`,
            },
        });
    }
}
