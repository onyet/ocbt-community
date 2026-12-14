CREATE TABLE announcements (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  title TEXT NOT NULL CHECK(length(trim(title)) BETWEEN 2 AND 120),
  body TEXT NOT NULL CHECK(length(trim(body)) BETWEEN 1 AND 20000),
  audience TEXT NOT NULL CHECK(audience IN ('internal','external')),
  created_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX announcements_audience_date ON announcements(audience, created_at DESC, id DESC);
