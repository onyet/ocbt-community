ALTER TABLE exams ADD COLUMN single_session_lock INTEGER NOT NULL DEFAULT 0 CHECK(single_session_lock IN (0,1));
ALTER TABLE exam_attempts ADD COLUMN active_client_id TEXT NOT NULL DEFAULT '';
ALTER TABLE exam_attempts ADD COLUMN last_activity_at TEXT NOT NULL DEFAULT '';
