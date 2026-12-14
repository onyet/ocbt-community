CREATE TABLE religion_masters (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK(length(trim(code)) BETWEEN 1 AND 40),
  name TEXT NOT NULL CHECK(length(trim(name)) BETWEEN 2 AND 120),
  active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1)),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX religion_masters_active_name ON religion_masters(active, name);

INSERT INTO religion_masters(id, code, name, active, created_at, updated_at) VALUES
  (9001, 'ISLAM', 'Islam', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  (9002, 'KRISTEN', 'Kristen', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  (9003, 'KATOLIK', 'Katolik', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  (9004, 'HINDU', 'Hindu', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  (9005, 'BUDDHA', 'Buddha', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  (9006, 'KONGHUCU', 'Konghucu', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
  (9007, 'LAINNYA', 'Lainnya', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');
