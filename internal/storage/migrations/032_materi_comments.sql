CREATE TABLE materi_comments (
  id INTEGER PRIMARY KEY,
  materi_id INTEGER NOT NULL REFERENCES materi(id) ON DELETE CASCADE,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  body TEXT NOT NULL CHECK(length(trim(body)) BETWEEN 1 AND 4000),
  created_at TEXT NOT NULL
);
CREATE INDEX materi_comments_materi ON materi_comments(materi_id, created_at);
