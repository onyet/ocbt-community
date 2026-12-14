CREATE TABLE master_data (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL CHECK(kind IN ('level','class','subject','major','room','school-session','exam-type')),
  code TEXT NOT NULL COLLATE NOCASE CHECK(length(trim(code)) BETWEEN 1 AND 40),
  name TEXT NOT NULL CHECK(length(trim(name)) BETWEEN 2 AND 120),
  active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1)),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE(kind, code)
);
CREATE INDEX master_data_kind_active ON master_data(kind, active, name);

CREATE TABLE students (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL UNIQUE REFERENCES users(id) ON DELETE RESTRICT,
  student_number TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK(length(trim(student_number)) BETWEEN 1 AND 40),
  class_id INTEGER REFERENCES master_data(id) ON DELETE SET NULL,
  room_id INTEGER REFERENCES master_data(id) ON DELETE SET NULL,
  school_session_id INTEGER REFERENCES master_data(id) ON DELETE SET NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX students_class ON students(class_id);
