UPDATE exam_attempts
SET status='expired', updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now')
WHERE status='active'
  AND id NOT IN (
    SELECT MAX(latest.id)
    FROM exam_attempts latest
    WHERE latest.status='active'
    GROUP BY latest.exam_id, latest.user_id
  );

CREATE UNIQUE INDEX exam_attempts_one_active
  ON exam_attempts(exam_id,user_id)
  WHERE status='active';
