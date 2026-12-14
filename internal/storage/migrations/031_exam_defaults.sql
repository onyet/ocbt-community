ALTER TABLE organizations ADD COLUMN default_duration_minutes INTEGER NOT NULL DEFAULT 90 CHECK(default_duration_minutes BETWEEN 1 AND 600);
ALTER TABLE organizations ADD COLUMN default_passing_score REAL NOT NULL DEFAULT 0 CHECK(default_passing_score >= 0 AND default_passing_score <= 100);
ALTER TABLE organizations ADD COLUMN default_randomize_questions INTEGER NOT NULL DEFAULT 1 CHECK(default_randomize_questions IN (0,1));
ALTER TABLE organizations ADD COLUMN default_randomize_options INTEGER NOT NULL DEFAULT 1 CHECK(default_randomize_options IN (0,1));
ALTER TABLE organizations ADD COLUMN exam_rules_text TEXT NOT NULL DEFAULT '';
ALTER TABLE exams ADD COLUMN rules_text TEXT NOT NULL DEFAULT '';
