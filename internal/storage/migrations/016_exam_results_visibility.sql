ALTER TABLE exams ADD COLUMN results_visible INTEGER NOT NULL DEFAULT 1 CHECK(results_visible IN (0,1));
