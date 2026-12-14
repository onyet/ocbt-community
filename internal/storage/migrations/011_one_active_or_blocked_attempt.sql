-- Older versions could create a new active attempt while a prior attempt was blocked.
-- Keep the newest active/blocked attempt for each student and expire older duplicates
-- before enforcing one in-progress attempt per exam.
UPDATE exam_attempts
SET status='expired', updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now')
WHERE status IN ('active','blocked')
  AND id NOT IN (
    SELECT MAX(id)
    FROM exam_attempts
    WHERE status IN ('active','blocked')
    GROUP BY exam_id,user_id
  );

DROP INDEX exam_attempts_one_active;
CREATE UNIQUE INDEX exam_attempts_one_active_or_blocked
  ON exam_attempts(exam_id,user_id)
  WHERE status IN ('active','blocked');
