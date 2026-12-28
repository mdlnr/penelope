ALTER TABLE jobs
    ADD COLUMN dispatch_token text,
    ADD COLUMN dispatch_until timestamptz,
    ADD COLUMN dispatch_generation integer NOT NULL DEFAULT 0,
    ADD COLUMN cloudstorage_transfer_operation_id text,
    ADD CONSTRAINT dispatch_lease_pair CHECK ((dispatch_token IS NULL) = (dispatch_until IS NULL));

CREATE INDEX jobs_dispatch_queue ON jobs (type, audit_created_timestamp, id)
    WHERE status = 'NotScheduled' AND audit_deleted_timestamp IS NULL;

CREATE INDEX jobs_active_by_backup ON jobs (backup_id, status, audit_created_timestamp, id)
    WHERE audit_deleted_timestamp IS NULL AND status IN ('NotScheduled', 'Scheduled', 'Pending');
