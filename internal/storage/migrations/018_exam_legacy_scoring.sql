ALTER TABLE exams ADD COLUMN scoring_mode TEXT NOT NULL DEFAULT 'weighted' CHECK(scoring_mode IN ('weighted','legacy'));
ALTER TABLE exams ADD COLUMN objective_question_count INTEGER NOT NULL DEFAULT 0 CHECK(objective_question_count >= 0);
ALTER TABLE exams ADD COLUMN objective_weight_percent REAL NOT NULL DEFAULT 100 CHECK(objective_weight_percent >= 0 AND objective_weight_percent <= 100);
ALTER TABLE exams ADD COLUMN essay_weight_percent REAL NOT NULL DEFAULT 0 CHECK(essay_weight_percent >= 0 AND essay_weight_percent <= 100);
