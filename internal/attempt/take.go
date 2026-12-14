package attempt

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (s *Service) View(ctx context.Context, userID, attemptID int64) (View, error) {
	var a Attempt
	var started, deadline string
	err := s.db.QueryRowContext(ctx, `SELECT id,exam_id,attempt_no,status,snapshot_json,started_at,deadline_at
		FROM exam_attempts WHERE id=? AND user_id=?`, attemptID, userID).Scan(&a.ID, &a.ExamID, &a.AttemptNo, &a.Status, &a.Snapshot, &started, &deadline)
	if err != nil {
		return View{}, fmt.Errorf("attempt tidak ditemukan")
	}
	var parseErr error
	a.StartedAt, parseErr = time.Parse(time.RFC3339Nano, started)
	if parseErr != nil {
		return View{}, fmt.Errorf("waktu attempt tidak valid")
	}
	a.DeadlineAt, parseErr = time.Parse(time.RFC3339Nano, deadline)
	if parseErr != nil {
		return View{}, fmt.Errorf("deadline attempt tidak valid")
	}
	view, err := publicView(a)
	if err != nil {
		return View{}, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT question_id,answer_json,revision FROM attempt_answers WHERE attempt_id=? ORDER BY question_id", a.ID)
	if err != nil {
		return View{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var answer SavedAnswer
		if err := rows.Scan(&answer.QuestionID, &answer.Answer, &answer.Revision); err != nil {
			return View{}, err
		}
		view.Answers = append(view.Answers, answer)
	}
	if err := rows.Err(); err != nil {
		return View{}, err
	}
	if err := rows.Close(); err != nil {
		return View{}, err
	}
	flagRows, err := s.db.QueryContext(ctx, "SELECT question_id FROM attempt_questions WHERE attempt_id=? AND is_displayed=1 AND flagged=1", a.ID)
	if err != nil {
		return View{}, err
	}
	defer flagRows.Close()
	flagged := make(map[int64]bool)
	for flagRows.Next() {
		var questionID int64
		if err := flagRows.Scan(&questionID); err != nil {
			return View{}, err
		}
		flagged[questionID] = true
	}
	if err := flagRows.Err(); err != nil {
		return View{}, err
	}
	for i := range view.Questions {
		view.Questions[i].Flagged = flagged[view.Questions[i].ID]
	}
	return view, nil
}

func (s *Service) Start(ctx context.Context, userID, examID int64, providedToken ...string) (Attempt, error) {
	token := ""
	if len(providedToken) > 0 {
		token = providedToken[0]
	}
	return s.StartForClient(ctx, userID, examID, token, "")
}

func (s *Service) StartForClient(ctx context.Context, userID, examID int64, providedToken, clientID string) (Attempt, error) {
	clientID = strings.TrimSpace(clientID)
	if len(clientID) > 128 {
		return Attempt{}, fmt.Errorf("identitas perangkat tidak valid")
	}
	now := s.now().UTC()
	leaseStamp := formatLeaseStamp(now)
	var start, end, snapshot, accessToken, scoringMode string
	var usesGlobalToken bool
	var singleSessionLock bool
	var religionFilter, religion string
	var duration int
	var displayObjectiveCount, displayEssayCount int
	var randomizeQuestions, randomizeOptions bool
	var classID sql.NullInt64
	var roomID, sessionID sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT e.starts_at,e.ends_at,e.duration_minutes,e.snapshot_json,e.randomize_questions,e.randomize_options,
		CASE WHEN e.uses_global_token=1 THEN COALESCE((SELECT token FROM exam_global_token WHERE singleton_id=1),'') ELSE e.access_token END,e.uses_global_token,e.religion_filter,
		e.single_session_lock,e.display_objective_count,e.display_essay_count,e.scoring_mode,
		(SELECT s.religion FROM students s JOIN users u ON u.id=s.user_id WHERE s.user_id=? AND u.active=1),
		(SELECT s.class_id FROM students s JOIN users u ON u.id=s.user_id WHERE s.user_id=? AND u.active=1),
		(SELECT s.room_id FROM students s JOIN users u ON u.id=s.user_id WHERE s.user_id=? AND u.active=1),
		(SELECT s.school_session_id FROM students s JOIN users u ON u.id=s.user_id WHERE s.user_id=? AND u.active=1)
		FROM exams e WHERE e.id=? AND e.status='published'`, userID, userID, userID, userID, examID).
		Scan(&start, &end, &duration, &snapshot, &randomizeQuestions, &randomizeOptions, &accessToken, &usesGlobalToken, &religionFilter, &singleSessionLock, &displayObjectiveCount, &displayEssayCount, &scoringMode, &religion, &classID, &roomID, &sessionID)
	if err != nil || !classID.Valid {
		return Attempt{}, fmt.Errorf("ujian tidak tersedia untuk peserta")
	}
	if religionFilter != "" && religionFilter != religion {
		return Attempt{}, fmt.Errorf("ujian tidak tersedia untuk peserta")
	}
	if singleSessionLock && clientID == "" {
		return Attempt{}, fmt.Errorf("identitas browser diperlukan untuk ujian ini")
	}
	startsAt, startErr := time.Parse(time.RFC3339Nano, start)
	endsAt, endErr := time.Parse(time.RFC3339Nano, end)
	if startErr != nil || endErr != nil || snapshot == "" || now.Before(startsAt) || !now.Before(endsAt) {
		return Attempt{}, fmt.Errorf("ujian tidak sedang terbuka")
	}
	token := ""
	token = strings.TrimSpace(providedToken)
	if usesGlobalToken && accessToken == "" {
		return Attempt{}, fmt.Errorf("token global belum diatur oleh admin")
	}
	if accessToken != "" && token != accessToken {
		return Attempt{}, fmt.Errorf("token ujian tidak valid")
	}
	bankSnapshot := snapshot
	snapshot, err = limitDisplayedQuestions(snapshot, displayObjectiveCount, displayEssayCount, randomizeQuestions)
	if err != nil {
		return Attempt{}, err
	}
	snapshot, err = randomizeSnapshot(snapshot, false, randomizeOptions)
	if err != nil {
		return Attempt{}, err
	}
	var assigned int
	if err = s.db.QueryRowContext(ctx, "SELECT 1 FROM exam_classes WHERE exam_id=? AND class_id=?", examID, classID.Int64).Scan(&assigned); err != nil {
		return Attempt{}, fmt.Errorf("ujian tidak ditujukan untuk kelas peserta")
	}
	var roomTargets, sessionTargets int
	if err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM exam_rooms WHERE exam_id=?", examID).Scan(&roomTargets); err != nil {
		return Attempt{}, err
	}
	if roomTargets > 0 {
		if !roomID.Valid {
			return Attempt{}, fmt.Errorf("ujian tidak ditujukan untuk ruang peserta")
		}
		if err = s.db.QueryRowContext(ctx, "SELECT 1 FROM exam_rooms WHERE exam_id=? AND room_id=?", examID, roomID.Int64).Scan(&assigned); err != nil {
			return Attempt{}, fmt.Errorf("ujian tidak ditujukan untuk ruang peserta")
		}
	}
	if err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM exam_school_sessions WHERE exam_id=?", examID).Scan(&sessionTargets); err != nil {
		return Attempt{}, err
	}
	if sessionTargets > 0 {
		if !sessionID.Valid {
			return Attempt{}, fmt.Errorf("ujian tidak ditujukan untuk sesi peserta")
		}
		if err = s.db.QueryRowContext(ctx, "SELECT 1 FROM exam_school_sessions WHERE exam_id=? AND school_session_id=?", examID, sessionID.Int64).Scan(&assigned); err != nil {
			return Attempt{}, fmt.Errorf("ujian tidak ditujukan untuk sesi peserta")
		}
	}
	var active Attempt
	var activeStarted, activeDeadline string
	var blockedID int64
	err = s.db.QueryRowContext(ctx, `SELECT id FROM exam_attempts
		WHERE exam_id=? AND user_id=? AND status='blocked' ORDER BY id DESC LIMIT 1`, examID, userID).Scan(&blockedID)
	if err == nil {
		return Attempt{}, fmt.Errorf("attempt sedang diblokir; hubungi proktor")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Attempt{}, err
	}
	var activeClient, lastActivity string
	if err = s.db.QueryRowContext(ctx, `SELECT id,attempt_no,snapshot_json,started_at,deadline_at,active_client_id,last_activity_at
		FROM exam_attempts WHERE exam_id=? AND user_id=? AND status='active' ORDER BY id DESC LIMIT 1`, examID, userID).
		Scan(&active.ID, &active.AttemptNo, &active.Snapshot, &activeStarted, &activeDeadline, &activeClient, &lastActivity); err == nil {
		if singleSessionLock {
			stamp := now.Format(time.RFC3339Nano)
			staleBefore := formatLeaseStamp(now.Add(-30 * time.Second))
			result, claimErr := s.db.ExecContext(ctx, `UPDATE exam_attempts SET active_client_id=?,last_activity_at=?,updated_at=?
				WHERE id=? AND status='active' AND (active_client_id=? OR last_activity_at<? OR last_activity_at='')`, clientID, leaseStamp, stamp, active.ID, clientID, staleBefore)
			if claimErr != nil {
				return Attempt{}, claimErr
			}
			if changed, _ := result.RowsAffected(); changed != 1 {
				return Attempt{}, fmt.Errorf("attempt sedang aktif di perangkat lain; hubungi proktor")
			}
		} else {
			_, _ = s.db.ExecContext(ctx, "UPDATE exam_attempts SET active_client_id=?,last_activity_at=?,updated_at=? WHERE id=? AND status='active'", clientID, leaseStamp, now.Format(time.RFC3339Nano), active.ID)
		}
		active.ExamID, active.UserID, active.Status = examID, userID, "active"
		active.StartedAt, _ = time.Parse(time.RFC3339Nano, activeStarted)
		active.DeadlineAt, _ = time.Parse(time.RFC3339Nano, activeDeadline)
		return active, nil
	}
	var questionCount int
	if err = json.Unmarshal([]byte(snapshot), new([]json.RawMessage)); err != nil {
		return Attempt{}, fmt.Errorf("snapshot ujian tidak valid")
	}
	var existing int
	_ = s.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(attempt_no),0) FROM exam_attempts WHERE exam_id=? AND user_id=?", examID, userID).Scan(&existing)
	attemptNo := existing + 1
	deadline := now.Add(time.Duration(duration) * time.Minute)
	if deadline.After(endsAt) {
		deadline = endsAt
	}
	stamp := now.Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Attempt{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO exam_attempts(exam_id,user_id,attempt_no,status,snapshot_json,started_at,deadline_at,created_at,updated_at,active_client_id,last_activity_at)
		VALUES(?,?,?,'active',?,?,?,?,?,?,?)`, examID, userID, attemptNo, snapshot, stamp, deadline.Format(time.RFC3339Nano), stamp, stamp, clientID, stamp)
	if err != nil {
		// A concurrent start may win the partial unique index. Resume that
		// attempt instead of surfacing a duplicate-start error to the student.
		tx.Rollback()
		var resumed Attempt
		var resumedStarted, resumedDeadline string
		var resumedStatus string
		if scanErr := s.db.QueryRowContext(ctx, `SELECT id,attempt_no,snapshot_json,started_at,deadline_at,status
			FROM exam_attempts WHERE exam_id=? AND user_id=? AND status IN ('active','blocked') ORDER BY id DESC LIMIT 1`, examID, userID).
			Scan(&resumed.ID, &resumed.AttemptNo, &resumed.Snapshot, &resumedStarted, &resumedDeadline, &resumedStatus); scanErr == nil {
			if resumedStatus == "blocked" {
				return Attempt{}, fmt.Errorf("attempt sedang diblokir; hubungi proktor")
			}
			if singleSessionLock {
				stamp := now.Format(time.RFC3339Nano)
				staleBefore := formatLeaseStamp(now.Add(-30 * time.Second))
				claim, claimErr := s.db.ExecContext(ctx, `UPDATE exam_attempts SET active_client_id=?,last_activity_at=?,updated_at=?
					WHERE id=? AND status='active' AND (active_client_id=? OR last_activity_at<? OR last_activity_at='')`, clientID, leaseStamp, stamp, resumed.ID, clientID, staleBefore)
				if claimErr != nil {
					return Attempt{}, claimErr
				}
				if changed, _ := claim.RowsAffected(); changed != 1 {
					return Attempt{}, fmt.Errorf("attempt sedang aktif di perangkat lain; hubungi proktor")
				}
			} else {
				_, _ = s.db.ExecContext(ctx, "UPDATE exam_attempts SET active_client_id=?,last_activity_at=? WHERE id=? AND status='active'", clientID, leaseStamp, resumed.ID)
			}
			resumed.ExamID, resumed.UserID, resumed.Status = examID, userID, "active"
			resumed.StartedAt, _ = time.Parse(time.RFC3339Nano, resumedStarted)
			resumed.DeadlineAt, _ = time.Parse(time.RFC3339Nano, resumedDeadline)
			return resumed, nil
		}
		return Attempt{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Attempt{}, err
	}
	var questions []json.RawMessage
	if err = json.Unmarshal([]byte(snapshot), &questions); err != nil {
		return Attempt{}, fmt.Errorf("snapshot ujian tidak valid")
	}
	questionCount = len(questions)
	for i, raw := range questions {
		var question struct {
			ID int64 `json:"id"`
		}
		if err = json.Unmarshal(raw, &question); err != nil || question.ID <= 0 {
			return Attempt{}, fmt.Errorf("soal pada snapshot tidak valid")
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO attempt_questions(attempt_id,question_id,position,question_json) VALUES(?,?,?,?)", id, question.ID, i+1, string(raw)); err != nil {
			return Attempt{}, err
		}
	}
	if scoringMode == "legacy" {
		shown := make(map[int64]bool, len(questions))
		for _, raw := range questions {
			var question attemptSnapshotQuestion
			if err = json.Unmarshal(raw, &question); err != nil {
				return Attempt{}, fmt.Errorf("snapshot ujian tidak valid")
			}
			shown[question.ID] = true
		}
		var bankQuestions []attemptSnapshotQuestion
		if err = json.Unmarshal([]byte(bankSnapshot), &bankQuestions); err != nil {
			return Attempt{}, fmt.Errorf("snapshot ujian tidak valid")
		}
		position := len(questions)
		for _, question := range bankQuestions {
			if shown[question.ID] {
				continue
			}
			position++
			question.Position = int64(position)
			raw, marshalErr := json.Marshal(question)
			if marshalErr != nil {
				return Attempt{}, fmt.Errorf("snapshot soal esai tidak dapat disimpan")
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO attempt_questions(attempt_id,question_id,position,question_json,is_displayed) VALUES(?,?,?,?,0)", id, question.ID, position, string(raw)); err != nil {
				return Attempt{}, err
			}
		}
	}
	if questionCount == 0 {
		return Attempt{}, fmt.Errorf("ujian belum memiliki soal")
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO attempt_events(attempt_id,actor_user_id,event_type,created_at) VALUES(?,?,?,?)", id, userID, "attempt.start", stamp); err != nil {
		return Attempt{}, err
	}
	if err = tx.Commit(); err != nil {
		return Attempt{}, err
	}
	return Attempt{ID: id, ExamID: examID, UserID: userID, AttemptNo: attemptNo, Status: "active", Snapshot: snapshot, StartedAt: now, DeadlineAt: deadline}, nil
}

// Heartbeat refreshes the browser lease for a running attempt. A live lease
// owned by another browser is never overwritten.
func (s *Service) Heartbeat(ctx context.Context, userID, attemptID int64, clientID string) error {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" || len(clientID) > 128 {
		return fmt.Errorf("identitas perangkat tidak valid")
	}
	var status string
	if err := s.db.QueryRowContext(ctx, "SELECT status FROM exam_attempts WHERE id=? AND user_id=?", attemptID, userID).Scan(&status); err != nil {
		return fmt.Errorf("attempt tidak ditemukan")
	}
	if status != "active" {
		return nil
	}
	now := s.now().UTC()
	stamp := now.Format(time.RFC3339Nano)
	leaseStamp := formatLeaseStamp(now)
	staleBefore := formatLeaseStamp(now.Add(-30 * time.Second))
	result, err := s.db.ExecContext(ctx, `UPDATE exam_attempts SET active_client_id=?,last_activity_at=?,updated_at=?
		WHERE id=? AND user_id=? AND status='active' AND EXISTS(SELECT 1 FROM exams e WHERE e.id=exam_attempts.exam_id AND
		(e.single_session_lock=0 OR active_client_id=? OR last_activity_at<? OR last_activity_at=''))`, clientID, leaseStamp, stamp, attemptID, userID, clientID, staleBefore)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return fmt.Errorf("sesi ujian tidak aktif atau sedang digunakan di perangkat lain")
	}
	return nil
}

func requireClientLease(ctx context.Context, tx *sql.Tx, userID, attemptID int64, clientID string) error {
	var lock bool
	var owner string
	err := tx.QueryRowContext(ctx, `SELECT e.single_session_lock,a.active_client_id FROM exam_attempts a
		JOIN exams e ON e.id=a.exam_id WHERE a.id=? AND a.user_id=? AND a.status='active'`, attemptID, userID).Scan(&lock, &owner)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("attempt tidak dapat menerima perubahan")
		}
		return fmt.Errorf("attempt tidak dapat menerima perubahan: %w", err)
	}
	if lock && (clientID == "" || owner != clientID) {
		return ErrClientLeaseConflict
	}
	return nil
}

func (s *Service) SaveAnswer(ctx context.Context, userID, attemptID int64, in AnswerInput) (AnswerAck, error) {
	return s.SaveAnswerForClient(ctx, userID, attemptID, in, "")
}

func (s *Service) SaveAnswerForClient(ctx context.Context, userID, attemptID int64, in AnswerInput, clientID string) (AnswerAck, error) {
	if in.QuestionID <= 0 || in.Revision <= 0 || in.IdempotencyKey == "" {
		return AnswerAck{}, fmt.Errorf("jawaban tidak valid")
	}
	nowTime := s.now().UTC()
	now := nowTime.Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AnswerAck{}, err
	}
	defer tx.Rollback()
	if err := requireClientLease(ctx, tx, userID, attemptID, clientID); err != nil {
		if errors.Is(err, ErrClientLeaseConflict) {
			return AnswerAck{}, fmt.Errorf("%w; jawabannya tidak disimpan", ErrClientLeaseConflict)
		}
		return AnswerAck{}, err
	}
	var deadline string
	var status string
	if err = tx.QueryRowContext(ctx, "SELECT status,deadline_at FROM exam_attempts WHERE id=? AND user_id=?", attemptID, userID).Scan(&status, &deadline); err != nil {
		return AnswerAck{}, fmt.Errorf("attempt tidak ditemukan")
	}
	deadlineAt, parseErr := time.Parse(time.RFC3339Nano, deadline)
	if parseErr != nil || status != "active" || !nowTime.Before(deadlineAt) {
		return AnswerAck{}, fmt.Errorf("waktu ujian telah habis; jawaban tidak dapat disimpan")
	}
	var questionExists int
	if err = tx.QueryRowContext(ctx, "SELECT 1 FROM attempt_questions WHERE attempt_id=? AND question_id=? AND is_displayed=1", attemptID, in.QuestionID).Scan(&questionExists); err != nil {
		return AnswerAck{}, fmt.Errorf("soal tidak termasuk dalam attempt")
	}
	ack := AnswerAck{QuestionID: in.QuestionID, Revision: in.Revision}
	var currentRevision int
	var currentSaved string
	err = tx.QueryRowContext(ctx, "SELECT revision,saved_at FROM attempt_answers WHERE attempt_id=? AND question_id=?", attemptID, in.QuestionID).Scan(&currentRevision, &currentSaved)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.ExecContext(ctx, `INSERT INTO attempt_answers(attempt_id,question_id,answer_json,revision,idempotency_key,saved_at) VALUES(?,?,?,?,?,?)`, attemptID, in.QuestionID, in.Answer, in.Revision, in.IdempotencyKey, now)
	} else if err == nil {
		if in.Revision <= currentRevision {
			savedAt, parseSaved := time.Parse(time.RFC3339Nano, currentSaved)
			if parseSaved != nil {
				return AnswerAck{}, fmt.Errorf("waktu simpan jawaban tidak valid")
			}
			ack.SavedAt = savedAt
			ack.Revision = currentRevision
			if err = tx.Commit(); err != nil {
				return AnswerAck{}, err
			}
			return ack, nil
		}
		_, err = tx.ExecContext(ctx, `UPDATE attempt_answers SET answer_json=?,revision=?,idempotency_key=?,saved_at=? WHERE attempt_id=? AND question_id=? AND revision<?`, in.Answer, in.Revision, in.IdempotencyKey, now, attemptID, in.QuestionID, in.Revision)
	}
	if err != nil {
		return AnswerAck{}, err
	}
	_, err = tx.ExecContext(ctx, "UPDATE exam_attempts SET updated_at=? WHERE id=?", now, attemptID)
	if err != nil {
		return AnswerAck{}, err
	}
	if err = tx.Commit(); err != nil {
		return AnswerAck{}, err
	}
	ack.SavedAt = nowTime
	return ack, nil
}

func (s *Service) FlagQuestionForClient(ctx context.Context, userID, attemptID, questionID int64, flagged bool, clientID string) error {
	if questionID <= 0 {
		return fmt.Errorf("soal tidak valid")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := requireClientLease(ctx, tx, userID, attemptID, clientID); err != nil {
		return err
	}
	var deadline, status, kind string
	if err = tx.QueryRowContext(ctx, `SELECT a.status,a.deadline_at,aq.question_json FROM exam_attempts a
		JOIN attempt_questions aq ON aq.attempt_id=a.id AND aq.question_id=? AND aq.is_displayed=1
		WHERE a.id=? AND a.user_id=?`, questionID, attemptID, userID).Scan(&status, &deadline, &kind); err != nil {
		return fmt.Errorf("soal tidak termasuk dalam attempt")
	}
	var question struct {
		Kind string `json:"kind"`
	}
	if err = json.Unmarshal([]byte(kind), &question); err != nil || question.Kind != "multiple-choice" {
		return fmt.Errorf("tanda ragu hanya tersedia untuk pilihan ganda")
	}
	deadlineAt, parseErr := time.Parse(time.RFC3339Nano, deadline)
	if parseErr != nil || status != "active" || !s.now().UTC().Before(deadlineAt) {
		return fmt.Errorf("attempt tidak dapat diubah")
	}
	value := 0
	if flagged {
		value = 1
	}
	if _, err = tx.ExecContext(ctx, "UPDATE attempt_questions SET flagged=? WHERE attempt_id=? AND question_id=? AND is_displayed=1", value, attemptID, questionID); err != nil {
		return err
	}
	stamp := s.now().UTC().Format(time.RFC3339Nano)
	if _, err = tx.ExecContext(ctx, "UPDATE exam_attempts SET updated_at=? WHERE id=?", stamp, attemptID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO attempt_events(attempt_id,actor_user_id,event_type,detail_json,created_at) VALUES(?,?,?,?,?)", attemptID, userID, "attempt.question_flag", fmt.Sprintf(`{"questionId":%d,"flagged":%t}`, questionID, flagged), stamp); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) Submit(ctx context.Context, userID, attemptID int64) error {
	return s.SubmitForClient(ctx, userID, attemptID, "")
}

func (s *Service) SubmitForClient(ctx context.Context, userID, attemptID int64, clientID string) error {
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var snapshot string
	if err = tx.QueryRowContext(ctx, "SELECT snapshot_json FROM exam_attempts WHERE id=? AND user_id=? AND status='active'", attemptID, userID).Scan(&snapshot); err != nil {
		var status string
		if tx.QueryRowContext(ctx, "SELECT status FROM exam_attempts WHERE id=? AND user_id=?", attemptID, userID).Scan(&status) == nil && status == "submitted" {
			return tx.Commit()
		}
		return fmt.Errorf("attempt tidak dapat diselesaikan")
	}
	if err := requireClientLease(ctx, tx, userID, attemptID, clientID); err != nil {
		return err
	}
	score, err := calculateObjectiveScore(ctx, tx, attemptID, snapshot)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, "UPDATE exam_attempts SET status='submitted',submitted_at=?,updated_at=?,score=? WHERE id=? AND user_id=? AND status='active'", now, now, score.ObjectiveScore, attemptID, userID)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		var status string
		if tx.QueryRowContext(ctx, "SELECT status FROM exam_attempts WHERE id=? AND user_id=?", attemptID, userID).Scan(&status) == nil && status == "submitted" {
			return tx.Commit()
		}
		return fmt.Errorf("attempt tidak dapat diselesaikan")
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO attempt_events(attempt_id,actor_user_id,event_type,created_at) VALUES(?,?,?,?)", attemptID, userID, "attempt.submit", now); err != nil {
		return err
	}
	return tx.Commit()
}
