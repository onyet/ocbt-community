ALTER TABLE attempt_questions ADD COLUMN is_displayed INTEGER NOT NULL DEFAULT 1 CHECK(is_displayed IN (0,1));
