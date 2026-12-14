CREATE TABLE attempt_essay_grades (
  attempt_id INTEGER NOT NULL REFERENCES exam_attempts(id) ON DELETE CASCADE,
  question_id INTEGER NOT NULL,
  score REAL NOT NULL CHECK(score >= 0),
  feedback TEXT NOT NULL DEFAULT '',
  graded_by INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  graded_at TEXT NOT NULL,
  PRIMARY KEY(attempt_id, question_id)
);
CREATE INDEX attempt_essay_grades_grader ON attempt_essay_grades(graded_by, graded_at);
