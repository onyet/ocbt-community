ALTER TABLE exams ADD COLUMN uses_global_token INTEGER NOT NULL DEFAULT 0 CHECK(uses_global_token IN (0,1));
CREATE TABLE exam_global_token (
  singleton_id INTEGER PRIMARY KEY CHECK(singleton_id=1),
  token TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
