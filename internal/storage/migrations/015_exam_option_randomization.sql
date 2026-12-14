ALTER TABLE exams ADD COLUMN randomize_options INTEGER NOT NULL DEFAULT 0 CHECK(randomize_options IN (0,1));
UPDATE exams SET randomize_options=randomize_questions;
