ALTER TABLE exams ADD COLUMN display_objective_count INTEGER NOT NULL DEFAULT 0 CHECK(display_objective_count BETWEEN 0 AND 10000);
ALTER TABLE exams ADD COLUMN display_essay_count INTEGER NOT NULL DEFAULT 0 CHECK(display_essay_count BETWEEN 0 AND 10000);
