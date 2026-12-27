-- The cutoff is exclusive and uses job creation time, not capture time.
-- Reapply the same eligibility rules for a pinned preview as for discovery.
WITH history AS (
    SELECT j.id AS job_id, j.status, j.audit_created_timestamp AS created_at,
           j.audit_updated_timestamp AS updated_at,
           max(j.audit_created_timestamp) FILTER (WHERE j.status IN ('Error','FinishedError','FinishedQuotaError'))
               OVER () AS last_failure,
           b.type, b.strategy, b.snapshot_lifetime_in_days, b.snapshot_frequency_in_hours,
           b.audit_created_timestamp AS backup_created, b.mirror_lifetime_in_days
    FROM jobs j JOIN backups b ON j.backup_id = b.id AND j.type = b.type
    WHERE b.id = ?0 AND j.source = ?1 AND j.audit_created_timestamp < ?2
      AND j.audit_created_timestamp <= ?3 AND j.audit_deleted_timestamp IS NULL
      AND b.audit_deleted_timestamp IS NULL AND b.status NOT IN ('BackupDeleted','ToDelete')
), candidates AS (
    SELECT h.job_id, h.created_at, h.updated_at, h.last_failure,
           count(*) OVER (PARTITION BY h.created_at) > 1 AS ambiguous
    FROM history h
    LEFT JOIN source_metadata_jobs link ON link.job_id = h.job_id
    LEFT JOIN source_metadata m ON m.id = link.source_metadata_id AND m.backup_id = ?0 AND m.source = ?1
    WHERE h.status = 'FinishedOk'
      AND CASE h.strategy
        WHEN 'Snapshot' THEN coalesce(h.snapshot_lifetime_in_days, 0) = 0 OR
          (h.created_at + h.snapshot_lifetime_in_days * interval '1 day' > ?3 AND
           (h.snapshot_frequency_in_hours > 0 OR h.backup_created + h.snapshot_lifetime_in_days * interval '1 day' > ?3))
        WHEN 'Mirror' THEN
          (coalesce(h.mirror_lifetime_in_days, 0) = 0 OR
           h.created_at + h.mirror_lifetime_in_days * interval '1 day' > ?3)
          AND (h.type = 'CloudStorage' OR (
            m.operation IN ('Add','Update') AND m.audit_deleted_timestamp IS NULL
            AND m.audit_created_timestamp < ?2
            AND (coalesce(h.mirror_lifetime_in_days, 0) = 0 OR
                 m.audit_created_timestamp + h.mirror_lifetime_in_days * interval '1 day' > ?3)
            -- A deletion is a boundary. Do not silently substitute a job from a
            -- previous incarnation of the table, or a revision due for cleanup.
            AND NOT EXISTS (
              SELECT 1 FROM source_metadata newer
              WHERE newer.backup_id = ?0 AND newer.source = ?1 AND newer.id <> m.id
                AND newer.audit_created_timestamp >= m.audit_created_timestamp
                AND ((newer.operation = 'Delete' AND newer.audit_created_timestamp < ?2)
                  OR (m.audit_created_timestamp + interval '4 weeks' <= ?3
                      AND (newer.operation <> 'Delete' OR newer.audit_created_timestamp + interval '4 weeks' <= ?3)))
            )
          ))
        ELSE false
      END
)
SELECT job_id, created_at, updated_at, last_failure, ambiguous
FROM candidates WHERE (?4 = '' OR job_id = ?4)
  AND (?5 = '' OR (created_at, job_id) < (?6::timestamp, ?5))
ORDER BY created_at DESC, job_id DESC
LIMIT ?7
