CREATE TABLE exam_attempts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  exam_id INTEGER NOT NULL REFERENCES exams(id) ON DELETE RESTRICT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  attempt_no INTEGER NOT NULL CHECK(attempt_no >= 1),
  status TEXT NOT NULL DEFAULT 'ready' CHECK(status IN ('ready','active','submitted','expired','blocked')),
  snapshot_version INTEGER NOT NULL DEFAULT 1 CHECK(snapshot_version >= 1),
  snapshot_json TEXT NOT NULL,
  started_at TEXT,
  deadline_at TEXT,
  submitted_at TEXT,
  score REAL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE(exam_id,user_id,attempt_no)
);
CREATE INDEX exam_attempts_user ON exam_attempts(user_id,status);
CREATE INDEX exam_attempts_exam ON exam_attempts(exam_id,status);

CREATE TABLE attempt_questions (
  attempt_id INTEGER NOT NULL REFERENCES exam_attempts(id) ON DELETE CASCADE,
  question_id INTEGER NOT NULL,
  position INTEGER NOT NULL CHECK(position >= 1),
  question_json TEXT NOT NULL,
  flagged INTEGER NOT NULL DEFAULT 0 CHECK(flagged IN (0,1)),
  PRIMARY KEY(attempt_id,question_id),
  UNIQUE(attempt_id,position)
);

CREATE TABLE attempt_answers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  attempt_id INTEGER NOT NULL REFERENCES exam_attempts(id) ON DELETE CASCADE,
  question_id INTEGER NOT NULL,
  answer_json TEXT NOT NULL,
  revision INTEGER NOT NULL CHECK(revision >= 1),
  idempotency_key TEXT NOT NULL,
  saved_at TEXT NOT NULL,
  UNIQUE(attempt_id,question_id),
  UNIQUE(attempt_id,idempotency_key)
);
CREATE INDEX attempt_answers_attempt ON attempt_answers(attempt_id,question_id);

CREATE TABLE attempt_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  attempt_id INTEGER NOT NULL REFERENCES exam_attempts(id) ON DELETE CASCADE,
  actor_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
  event_type TEXT NOT NULL,
  detail_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL
);
CREATE INDEX attempt_events_attempt ON attempt_events(attempt_id,created_at);
