CREATE TABLE absensi_harian (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  student_user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  tanggal TEXT NOT NULL CHECK(length(tanggal)=10),
  status TEXT NOT NULL CHECK(status IN ('hadir','izin','sakit','alpha')),
  note TEXT NOT NULL DEFAULT '',
  recorded_by INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  created_at TEXT NOT NULL,
  UNIQUE(student_user_id, tanggal)
);
CREATE INDEX absensi_harian_tanggal ON absensi_harian(tanggal);

CREATE TABLE registrasi_calon (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  student_number TEXT NOT NULL COLLATE NOCASE CHECK(length(trim(student_number)) BETWEEN 1 AND 40),
  display_name TEXT NOT NULL CHECK(length(trim(display_name)) BETWEEN 2 AND 120),
  username TEXT NOT NULL COLLATE NOCASE CHECK(length(trim(username)) BETWEEN 3 AND 64),
  password_hash TEXT NOT NULL,
  class_code TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','rejected')),
  created_at TEXT NOT NULL,
  reviewed_at TEXT,
  reviewed_by INTEGER REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX registrasi_calon_status ON registrasi_calon(status, created_at);

CREATE TABLE banners (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  title TEXT NOT NULL CHECK(length(trim(title)) BETWEEN 1 AND 120),
  image_path TEXT NOT NULL DEFAULT '',
  link_url TEXT NOT NULL DEFAULT '',
  sort_order INTEGER NOT NULL DEFAULT 0,
  active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1)),
  created_at TEXT NOT NULL
);
CREATE INDEX banners_active_sort ON banners(active, sort_order);
