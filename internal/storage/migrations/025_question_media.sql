CREATE TABLE question_media (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  question_id INTEGER REFERENCES questions(id) ON DELETE CASCADE,
  option_id INTEGER REFERENCES question_options(id) ON DELETE CASCADE,
  kind TEXT NOT NULL CHECK(kind IN ('image','audio')),
  mime TEXT NOT NULL,
  byte_size INTEGER NOT NULL CHECK(byte_size > 0),
  sha256 TEXT NOT NULL CHECK(length(sha256) = 64),
  relative_path TEXT NOT NULL,
  created_at TEXT NOT NULL,
  CHECK((question_id IS NOT NULL AND option_id IS NULL) OR (question_id IS NULL AND option_id IS NOT NULL))
);
CREATE INDEX question_media_question ON question_media(question_id);
CREATE INDEX question_media_option ON question_media(option_id);
