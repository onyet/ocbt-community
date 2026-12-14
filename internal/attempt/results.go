package attempt

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

func (s *Service) Result(ctx context.Context, userID, attemptID int64) (Result, error) {
	var result Result
	var snapshot string
	var visible bool
	if err := s.db.QueryRowContext(ctx, "SELECT a.status,a.snapshot_json,e.passing_score,e.results_visible FROM exam_attempts a JOIN exams e ON e.id=a.exam_id WHERE a.id=? AND a.user_id=?", attemptID, userID).Scan(&result.Status, &snapshot, &result.PassingScore, &visible); err != nil {
		return Result{}, fmt.Errorf("attempt tidak ditemukan")
	}
	if !visible {
		return Result{}, fmt.Errorf("hasil ujian belum dipublikasikan")
	}
	if result.Status != "submitted" {
		return Result{}, fmt.Errorf("hasil belum tersedia")
	}
	result.AttemptID = attemptID
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback()
	computed, err := calculateObjectiveScore(ctx, tx, attemptID, snapshot)
	if err != nil {
		return Result{}, err
	}
	result.Correct, result.Incorrect, result.Unanswered, result.EssayPending, result.ObjectiveScore = computed.Correct, computed.Incorrect, computed.Unanswered, computed.EssayPending, computed.ObjectiveScore
	result.TotalScore = computed.TotalScore
	result.Passed = applyPassingScore(result.PassingScore, result.TotalScore)
	return result, nil
}

func (s *Service) ListStudentResults(ctx context.Context, userID int64) ([]StudentResultSummary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id,a.exam_id,e.title,e.passing_score,a.submitted_at,a.snapshot_json
		FROM exam_attempts a JOIN exams e ON e.id=a.exam_id
		WHERE a.user_id=? AND a.status='submitted' AND e.results_visible=1 ORDER BY a.submitted_at DESC,a.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	type storedResult struct {
		item     StudentResultSummary
		snapshot string
	}
	collected := []storedResult{}
	for rows.Next() {
		var item StudentResultSummary
		var submitted, snapshot string
		if err := rows.Scan(&item.AttemptID, &item.ExamID, &item.ExamTitle, &item.PassingScore, &submitted, &snapshot); err != nil {
			rows.Close()
			return nil, err
		}
		item.SubmittedAt, err = time.Parse(time.RFC3339Nano, submitted)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("waktu hasil ujian tidak valid")
		}
		collected = append(collected, storedResult{item: item, snapshot: snapshot})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	results := make([]StudentResultSummary, 0, len(collected))
	for _, current := range collected {
		computed, err := calculateObjectiveScore(ctx, tx, current.item.AttemptID, current.snapshot)
		if err != nil {
			return nil, err
		}
		current.item.Correct = computed.Correct
		current.item.Incorrect = computed.Incorrect
		current.item.Unanswered = computed.Unanswered
		current.item.EssayPending = computed.EssayPending
		current.item.ObjectiveScore = computed.ObjectiveScore
		current.item.TotalScore = computed.TotalScore
		current.item.Passed = applyPassingScore(current.item.PassingScore, current.item.TotalScore)
		results = append(results, current.item)
	}
	return results, nil
}

func (s *Service) ListResultReport(ctx context.Context, actorID int64, role string) ([]ResultReportRow, error) {
	if err := requireActorRole(ctx, s.db, actorID, role, "admin", "teacher"); err != nil {
		return nil, err
	}
	if role != "admin" && role != "teacher" {
		return nil, fmt.Errorf("akses laporan nilai tidak valid")
	}
	query := `SELECT a.id,a.exam_id,e.title,e.passing_score,u.display_name,u.username,a.submitted_at,a.snapshot_json
		FROM exam_attempts a JOIN exams e ON e.id=a.exam_id JOIN users u ON u.id=a.user_id
		JOIN question_banks b ON b.id=e.bank_id
		WHERE a.status='submitted'`
	args := []any{}
	if role == "teacher" {
		query += " AND b.owner_user_id=?"
		args = append(args, actorID)
	}
	query += " ORDER BY a.submitted_at DESC,a.id DESC"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	type storedReport struct {
		item     ResultReportRow
		snapshot string
	}
	collected := []storedReport{}
	for rows.Next() {
		var item ResultReportRow
		var submitted, snapshot string
		if err := rows.Scan(&item.AttemptID, &item.ExamID, &item.ExamTitle, &item.PassingScore, &item.StudentName, &item.Username, &submitted, &snapshot); err != nil {
			rows.Close()
			return nil, err
		}
		item.SubmittedAt, err = time.Parse(time.RFC3339Nano, submitted)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("waktu laporan tidak valid")
		}
		collected = append(collected, storedReport{item: item, snapshot: snapshot})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	result := make([]ResultReportRow, 0, len(collected))
	for _, current := range collected {
		computed, err := calculateObjectiveScore(ctx, tx, current.item.AttemptID, current.snapshot)
		if err != nil {
			return nil, err
		}
		current.item.Correct, current.item.Incorrect, current.item.Unanswered = computed.Correct, computed.Incorrect, computed.Unanswered
		current.item.EssayPending, current.item.ObjectiveScore, current.item.TotalScore = computed.EssayPending, computed.ObjectiveScore, computed.TotalScore
		current.item.Passed = applyPassingScore(current.item.PassingScore, current.item.TotalScore)
		result = append(result, current.item)
	}
	return result, nil
}

func (s *Service) GetAttemptAnswers(ctx context.Context, actorID int64, role string, attemptID int64) (AttemptAnswersDetail, error) {
	if err := requireActorRole(ctx, s.db, actorID, role, "admin", "teacher"); err != nil {
		return AttemptAnswersDetail{}, err
	}
	query := `SELECT a.id,a.exam_id,e.title,u.display_name,u.username,COALESCE(a.submitted_at,''),a.snapshot_json
		FROM exam_attempts a
		JOIN exams e ON e.id=a.exam_id
		JOIN users u ON u.id=a.user_id
		JOIN question_banks b ON b.id=e.bank_id
		WHERE a.id=? AND a.status='submitted'`
	args := []any{attemptID}
	if role == "teacher" {
		query += " AND b.owner_user_id=?"
		args = append(args, actorID)
	}
	var detail AttemptAnswersDetail
	var snapshot string
	if err := s.db.QueryRowContext(ctx, query, args...).Scan(&detail.AttemptID, &detail.ExamID, &detail.ExamTitle, &detail.StudentName, &detail.Username, &detail.SubmittedAt, &snapshot); err != nil {
		return AttemptAnswersDetail{}, fmt.Errorf("attempt tidak ditemukan atau akses ditolak")
	}
	answers := map[int64]string{}
	arows, err := s.db.QueryContext(ctx, "SELECT question_id,answer_json FROM attempt_answers WHERE attempt_id=?", attemptID)
	if err != nil {
		return AttemptAnswersDetail{}, err
	}
	for arows.Next() {
		var qid int64
		var ans string
		if err = arows.Scan(&qid, &ans); err != nil {
			arows.Close()
			return AttemptAnswersDetail{}, err
		}
		answers[qid] = ans
	}
	if err = arows.Err(); err != nil {
		arows.Close()
		return AttemptAnswersDetail{}, err
	}
	arows.Close()

	// Primary source: attempt_questions (includes legacy hidden rows with is_displayed=0).
	// Start always inserts every snapshot question here; legacy mode adds bank leftovers too.
	seen := map[int64]bool{}
	qrows, err := s.db.QueryContext(ctx, `SELECT question_id,position,question_json,is_displayed
		FROM attempt_questions WHERE attempt_id=? ORDER BY position,question_id`, attemptID)
	if err != nil {
		return AttemptAnswersDetail{}, err
	}
	detail.Items = []AttemptAnswerItem{}
	for qrows.Next() {
		var qid, position int64
		var raw string
		var disp int
		if err = qrows.Scan(&qid, &position, &raw, &disp); err != nil {
			qrows.Close()
			return AttemptAnswersDetail{}, err
		}
		var q attemptSnapshotQuestion
		if err = json.Unmarshal([]byte(raw), &q); err != nil {
			qrows.Close()
			return AttemptAnswersDetail{}, fmt.Errorf("snapshot soal tidak valid")
		}
		item := attemptAnswerItemFromQuestion(qid, position, q, answers[qid], disp == 1)
		detail.Items = append(detail.Items, item)
		seen[qid] = true
	}
	if err = qrows.Err(); err != nil {
		qrows.Close()
		return AttemptAnswersDetail{}, err
	}
	qrows.Close()

	// Defensive merge: append snapshot-only questions missing from attempt_questions
	// (e.g. partial/imported rows). Snapshot stores only student-visible questions,
	// so Displayed defaults to true — never override known is_displayed=0 rows above.
	snapQuestions, err := parseAttemptSnapshotQuestions(snapshot)
	if err != nil {
		return AttemptAnswersDetail{}, err
	}
	for _, q := range snapQuestions {
		if q.ID == 0 || seen[q.ID] {
			continue
		}
		detail.Items = append(detail.Items, attemptAnswerItemFromQuestion(q.ID, q.Position, q, answers[q.ID], true))
		seen[q.ID] = true
	}
	return detail, nil
}

func (s *Service) ListEssayAnswers(ctx context.Context, actorID int64, role string) ([]EssayAnswer, error) {
	if err := requireActorRole(ctx, s.db, actorID, role, "admin", "teacher"); err != nil {
		return nil, err
	}
	if role != "admin" && role != "teacher" {
		return nil, fmt.Errorf("akses koreksi esai tidak valid")
	}
	query := `SELECT a.id,a.exam_id,e.title,u.id,u.display_name,aq.question_id,e.scoring_mode,aq.question_json,aq.is_displayed,
		COALESCE((SELECT answer_json FROM attempt_answers aa WHERE aa.attempt_id=a.id AND aa.question_id=aq.question_id),''),
		COALESCE((SELECT score FROM attempt_essay_grades eg WHERE eg.attempt_id=a.id AND eg.question_id=aq.question_id),-1),
		COALESCE((SELECT feedback FROM attempt_essay_grades eg WHERE eg.attempt_id=a.id AND eg.question_id=aq.question_id),'')
		FROM exam_attempts a JOIN exams e ON e.id=a.exam_id JOIN users u ON u.id=a.user_id
		JOIN question_banks b ON b.id=e.bank_id
		JOIN attempt_questions aq ON aq.attempt_id=a.id
		WHERE a.status='submitted' AND json_extract(aq.question_json,'$.kind')='essay'
		AND (e.scoring_mode='legacy' OR aq.is_displayed=1)`
	args := []any{}
	if role == "teacher" {
		query += " AND b.owner_user_id=?"
		args = append(args, actorID)
	}
	query += " ORDER BY a.submitted_at DESC,a.id DESC,aq.position"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []EssayAnswer{}
	for rows.Next() {
		var item EssayAnswer
		var questionJSON string
		var score float64
		if err := rows.Scan(&item.AttemptID, &item.ExamID, &item.ExamTitle, &item.StudentID, &item.StudentName, &item.QuestionID, &item.ScoringMode, &questionJSON, &item.Displayed, &item.Answer, &score, &item.Feedback); err != nil {
			return nil, err
		}
		var question struct {
			Prompt string  `json:"prompt"`
			Weight float64 `json:"weight"`
		}
		if err := json.Unmarshal([]byte(questionJSON), &question); err != nil {
			return nil, fmt.Errorf("snapshot esai tidak valid")
		}
		item.Prompt, item.Weight = question.Prompt, question.Weight
		if item.ScoringMode == "legacy" {
			item.Weight = 100
		}
		if score >= 0 {
			item.Score = &score
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Service) GradeEssay(ctx context.Context, actorID, attemptID int64, input EssayGradeInput) error {
	if input.QuestionID <= 0 || input.Score < 0 {
		return fmt.Errorf("nilai esai tidak valid")
	}
	var weight float64
	var status string
	var questionJSON string
	var actorRole, scoringMode string
	var ownerID int64
	if err := s.db.QueryRowContext(ctx, `SELECT a.status,aq.question_json,u.role,b.owner_user_id,e.scoring_mode
		FROM exam_attempts a JOIN exams e ON e.id=a.exam_id JOIN question_banks b ON b.id=e.bank_id
		JOIN users u ON u.id=? AND u.active=1 JOIN attempt_questions aq ON aq.attempt_id=a.id
		WHERE a.id=? AND aq.question_id=?`, actorID, attemptID, input.QuestionID).Scan(&status, &questionJSON, &actorRole, &ownerID, &scoringMode); err != nil {
		return fmt.Errorf("jawaban esai tidak ditemukan")
	}
	if actorRole != "admin" && (actorRole != "teacher" || ownerID != actorID) {
		return fmt.Errorf("guru tidak memiliki akses ke bank soal ini")
	}
	if status != "submitted" {
		return fmt.Errorf("ujian belum dikirim")
	}
	var question struct {
		Kind   string  `json:"kind"`
		Weight float64 `json:"weight"`
	}
	if err := json.Unmarshal([]byte(questionJSON), &question); err != nil || question.Kind != "essay" {
		return fmt.Errorf("soal bukan esai")
	}
	weight = question.Weight
	maximum := weight
	if scoringMode == "legacy" {
		maximum = 100
	}
	if input.Score > maximum {
		return fmt.Errorf("nilai esai melebihi batas maksimum %.2f", maximum)
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `INSERT INTO attempt_essay_grades(attempt_id,question_id,score,feedback,graded_by,graded_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(attempt_id,question_id) DO UPDATE SET score=excluded.score,feedback=excluded.feedback,graded_by=excluded.graded_by,graded_at=excluded.graded_at`, attemptID, input.QuestionID, input.Score, input.Feedback, actorID, now)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO attempt_events(attempt_id,actor_user_id,event_type,detail_json,created_at) VALUES(?,?,?,?,?)`, attemptID, actorID, "attempt.essay_graded", fmt.Sprintf(`{"questionId":%d,"score":%g}`, input.QuestionID, input.Score), now)
	return err
}
