-- Aggregate the authorized projects before filtering or paging. A successful job for
-- a different table, partition, or backup cannot resolve this source's error.
WITH scope AS (
    SELECT id AS backup_id, project, bigquery_dataset AS dataset, type, status, strategy, last_scheduled_timestamp AS last_scheduled,
           bigquery_table, cloudstorage_bucket, recovery_point_objective AS rpo_hours,
           snapshot_lifetime_in_days AS ttl_days,
           CASE
             WHEN audit_deleted_timestamp IS NOT NULL OR status = 'BackupDeleted' THEN 'deleted'
             WHEN status = 'ToDelete' THEN 'deleting'
             WHEN status = 'Paused' THEN 'paused'
             WHEN status = 'BackupSourceDeleted' THEN 'source_missing'
             WHEN strategy = 'Snapshot' AND coalesce(snapshot_frequency_in_hours, 0) = 0 THEN 'one_time'
             WHEN last_scheduled_timestamp IS NULL THEN
               CASE WHEN audit_created_timestamp < ?2::timestamp - interval '1 hour' THEN 'never_scheduled_overdue'
                    ELSE 'never_scheduled' END
             WHEN last_scheduled_timestamp + interval '1 hour' *
                  (1 + CASE WHEN strategy = 'Mirror' THEN 1 ELSE snapshot_frequency_in_hours END)
                  < ?2::timestamp THEN 'overdue'
             ELSE 'scheduled'
           END AS schedule
    FROM backups WHERE project IN (?0)
), history AS (
    SELECT j.backup_id, coalesce(j.source, '') AS source, j.id, j.status,
           j.audit_created_timestamp AS created, coalesce(j.audit_updated_timestamp, j.audit_created_timestamp) AS activity
    FROM jobs j JOIN scope s ON s.backup_id = j.backup_id AND s.type = j.type
    WHERE s.schedule NOT IN ('deleted','deleting')
      AND j.audit_deleted_timestamp IS NULL AND j.status <> 'JobDeleted'
      AND (j.audit_created_timestamp IS NULL OR j.audit_created_timestamp <= ?2)
), latest AS (
    SELECT backup_id, source, max(created) FILTER (WHERE status = 'FinishedOk') AS success_at,
           count(*) FILTER (WHERE status IN ('FinishedError','FinishedQuotaError','Error')
                              AND activity >= ?1) AS failures_in_window
    FROM history GROUP BY backup_id, source
), failures AS (
    SELECT DISTINCT ON (backup_id, source) backup_id, source, id AS failure_id, created AS failure_at,
           status AS failure_status, activity
    FROM history WHERE status IN ('Error','FinishedError','FinishedQuotaError')
    ORDER BY backup_id, source, created DESC NULLS LAST, id DESC
), stuck AS (
    SELECT DISTINCT ON (backup_id, source) backup_id, source, id AS stuck_id, activity AS stuck_since,
           count(*) OVER (PARTITION BY backup_id, source) AS stuck_count
    FROM history WHERE status IN ('NotScheduled','Scheduled','Pending') AND activity < ?2::timestamp - interval '1 hour'
    ORDER BY backup_id, source, activity, id
), sources AS (
    SELECT backup_id, source FROM latest
    UNION
    SELECT backup_id, cloudstorage_bucket FROM scope WHERE type = 'CloudStorage'
    UNION
    SELECT backup_id, t.name FROM scope s,
        LATERAL jsonb_array_elements_text(nullif(nullif(s.bigquery_table, ''), 'null')::jsonb) t(name)
    WHERE s.type = 'BigQuery' AND NOT EXISTS (
        SELECT 1 FROM latest l WHERE l.backup_id = s.backup_id AND split_part(l.source, '$', 1) = t.name
    )
    UNION
    SELECT m.backup_id, m.source FROM source_metadata m JOIN scope USING (backup_id)
    WHERE m.audit_deleted_timestamp IS NULL AND m.operation <> 'Delete'
), signals AS (
    SELECT s.backup_id, s.project, s.dataset, s.status, s.type, s.strategy, s.schedule, s.last_scheduled, s.rpo_hours, src.source,
           l.success_at, l.failures_in_window, f.failure_id, f.failure_status, f.failure_at,
           st.stuck_id, st.stuck_since, st.stuck_count,
           CASE WHEN f.failure_id IS NULL THEN 'none'
                WHEN l.success_at > f.failure_at THEN 'resolved' ELSE 'unresolved' END AS failure,
           CASE WHEN s.schedule IN ('one_time','deleted','deleting') OR s.rpo_hours <= 0 THEN 'not_applicable'
                WHEN s.strategy = 'Mirror' OR s.type = 'CloudStorage' OR l.success_at IS NULL
                     OR (s.ttl_days > 0 AND l.success_at + s.ttl_days * interval '1 day' <= ?2) THEN 'unknown'
                WHEN l.success_at + s.rpo_hours * interval '1 hour' < ?2 THEN 'at_risk'
                ELSE 'recent_job' END AS rpo
    FROM scope s LEFT JOIN sources src USING (backup_id)
    LEFT JOIN latest l ON l.backup_id = s.backup_id AND l.source = src.source
    LEFT JOIN failures f ON f.backup_id = s.backup_id AND f.source = src.source
        AND (f.activity >= ?1 OR l.success_at IS NULL OR f.failure_at IS NULL OR f.failure_at >= l.success_at)
    LEFT JOIN stuck st ON st.backup_id = s.backup_id AND st.source = src.source
), matching AS (
    SELECT * FROM signals
    WHERE CASE ?5
        WHEN '' THEN true
        WHEN 'unresolved_sources' THEN failure = 'unresolved'
        WHEN 'stuck_jobs' THEN stuck_count > 0
        WHEN 'overdue_backups' THEN schedule IN ('overdue','never_scheduled_overdue')
        WHEN 'failed_jobs_in_window' THEN failures_in_window > 0
        WHEN 'rpo_at_risk_sources' THEN rpo = 'at_risk'
        WHEN 'rpo_unknown_sources' THEN rpo = 'unknown'
    END
), totals AS (
    SELECT (SELECT count(*) FROM scope) AS total_backups,
           (SELECT count(*) FROM scope WHERE schedule IN ('overdue','never_scheduled_overdue')) AS overdue_backups,
           (SELECT count(*) FROM matching) AS matching_rows,
           count(*) AS total_rows,
           sum(failures_in_window) AS failed_jobs,
           count(*) FILTER (WHERE failure = 'unresolved') AS unresolved_sources,
           sum(stuck_count) AS stuck_jobs,
           count(*) FILTER (WHERE rpo = 'at_risk') AS at_risk_sources,
           count(*) FILTER (WHERE rpo = 'unknown') AS unknown_sources
    FROM signals
), page AS (
    SELECT *, CASE WHEN failure = 'unresolved' OR stuck_id IS NOT NULL THEN 0
                   WHEN schedule IN ('overdue','never_scheduled_overdue','source_missing') OR rpo = 'at_risk' THEN 1
                   WHEN failure = 'resolved' THEN 2 ELSE 3 END AS priority
    FROM matching
    ORDER BY priority, backup_id, source
    LIMIT ?4 OFFSET ?3
)
-- Preserve the summary even if the selected indicator or page has no rows.
SELECT totals.*, page.* FROM totals LEFT JOIN page ON true
ORDER BY priority, backup_id, source
