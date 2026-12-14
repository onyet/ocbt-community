CREATE TABLE materi (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  title TEXT NOT NULL CHECK(length(trim(title)) BETWEEN 2 AND 160),
  body TEXT NOT NULL DEFAULT '',
  owner_user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  class_id INTEGER REFERENCES master_data(id) ON DELETE SET NULL,
  active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1)),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX materi_owner ON materi(owner_user_id, active);
CREATE INDEX materi_class ON materi(class_id, active);

CREATE TABLE materi_attachments (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  materi_id INTEGER NOT NULL REFERENCES materi(id) ON DELETE CASCADE,
  relative_path TEXT NOT NULL,
  mime TEXT NOT NULL,
  byte_size INTEGER NOT NULL CHECK(byte_size >= 0),
  created_at TEXT NOT NULL
);

CREATE TABLE tugas (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  title TEXT NOT NULL CHECK(length(trim(title)) BETWEEN 2 AND 160),
  body TEXT NOT NULL DEFAULT '',
  owner_user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  class_id INTEGER REFERENCES master_data(id) ON DELETE SET NULL,
  due_at TEXT NOT NULL,
  active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1)),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX tugas_owner ON tugas(owner_user_id, active);
CREATE INDEX tugas_class ON tugas(class_id, active);

CREATE TABLE tugas_submissions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  tugas_id INTEGER NOT NULL REFERENCES tugas(id) ON DELETE CASCADE,
  student_user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  body_text TEXT NOT NULL DEFAULT '',
  relative_path TEXT,
  score REAL,
  feedback TEXT NOT NULL DEFAULT '',
  submitted_at TEXT NOT NULL,
  graded_at TEXT,
  UNIQUE(tugas_id, student_user_id)
);
CREATE INDEX tugas_submissions_student ON tugas_submissions(student_user_id);
