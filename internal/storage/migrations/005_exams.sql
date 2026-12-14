CREATE TABLE question_banks (
 id INTEGER PRIMARY KEY AUTOINCREMENT, code TEXT NOT NULL COLLATE NOCASE UNIQUE,
 title TEXT NOT NULL, subject_id INTEGER REFERENCES master_data(id), owner_user_id INTEGER NOT NULL REFERENCES users(id),
 active INTEGER NOT NULL DEFAULT 1 CHECK(active IN(0,1)), created_at TEXT NOT NULL, updated_at TEXT NOT NULL
);
CREATE TABLE questions (
 id INTEGER PRIMARY KEY AUTOINCREMENT, bank_id INTEGER NOT NULL REFERENCES question_banks(id) ON DELETE RESTRICT,
 kind TEXT NOT NULL CHECK(kind IN('multiple-choice','essay')), prompt TEXT NOT NULL, weight REAL NOT NULL CHECK(weight>0), position INTEGER NOT NULL,
 created_at TEXT NOT NULL, updated_at TEXT NOT NULL, UNIQUE(bank_id,position)
);
CREATE TABLE question_options (
 id INTEGER PRIMARY KEY AUTOINCREMENT, question_id INTEGER NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
 label TEXT NOT NULL, content TEXT NOT NULL, correct INTEGER NOT NULL DEFAULT 0 CHECK(correct IN(0,1)), position INTEGER NOT NULL,
 UNIQUE(question_id,position)
);
CREATE TABLE exams (
 id INTEGER PRIMARY KEY AUTOINCREMENT, code TEXT NOT NULL COLLATE NOCASE UNIQUE, title TEXT NOT NULL,
 bank_id INTEGER NOT NULL REFERENCES question_banks(id), duration_minutes INTEGER NOT NULL CHECK(duration_minutes BETWEEN 1 AND 600),
 starts_at TEXT NOT NULL, ends_at TEXT NOT NULL, access_token TEXT NOT NULL DEFAULT '', randomize_questions INTEGER NOT NULL DEFAULT 0 CHECK(randomize_questions IN(0,1)),
 status TEXT NOT NULL DEFAULT 'draft' CHECK(status IN('draft','published','closed')), published_at TEXT, snapshot_json TEXT,
 created_by INTEGER NOT NULL REFERENCES users(id), created_at TEXT NOT NULL, updated_at TEXT NOT NULL
);
CREATE TABLE exam_classes (exam_id INTEGER NOT NULL REFERENCES exams(id) ON DELETE CASCADE,class_id INTEGER NOT NULL REFERENCES master_data(id),PRIMARY KEY(exam_id,class_id));
CREATE INDEX questions_bank ON questions(bank_id,position);
CREATE INDEX exams_schedule ON exams(status,starts_at,ends_at);
