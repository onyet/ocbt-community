package attempt

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func (s *Service) ListParticipantStatuses(ctx context.Context, actorID int64, role string, filters ...ParticipantFilter) ([]ParticipantStatus, error) {
	if err := requireActorRole(ctx, s.db, actorID, role, "admin", "proctor", "supervisor"); err != nil {
		return nil, err
	}
	if role != "admin" && role != "proctor" && role != "supervisor" {
		return nil, fmt.Errorf("akses status peserta tidak valid")
	}
	filter := ParticipantFilter{}
	if len(filters) > 0 {
		filter = filters[0]
	}
	where := ` AND (?='' OR u.display_name LIKE ? OR u.username LIKE ? OR e.title LIKE ?) AND (?='' OR a.status=?)`
	like := "%" + strings.TrimSpace(filter.Search) + "%"
	args := []any{strings.TrimSpace(filter.Search), like, like, like, filter.Status, filter.Status}
	scope := ""
	if role != "admin" {
		scope = ` AND EXISTS(SELECT 1 FROM students st
			WHERE st.user_id=u.id AND (
				EXISTS(SELECT 1 FROM staff_room_assignments sra WHERE sra.user_id=? AND sra.room_id=st.room_id)
				OR EXISTS(SELECT 1 FROM staff_session_assignments ssa WHERE ssa.user_id=? AND ssa.school_session_id=st.school_session_id))
			AND (NOT EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=a.exam_id) OR EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=a.exam_id AND er.room_id=st.room_id))
			AND (NOT EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=a.exam_id) OR EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=a.exam_id AND es.school_session_id=st.school_session_id)))`
		args = append(args, actorID, actorID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT a.id,a.exam_id,e.title,u.id,u.display_name,u.username,a.status,a.last_activity_at,
		(SELECT COUNT(*) FROM attempt_answers aa WHERE aa.attempt_id=a.id),
		(SELECT COUNT(*) FROM attempt_questions aq WHERE aq.attempt_id=a.id AND aq.is_displayed=1),a.started_at,a.deadline_at
		FROM exam_attempts a JOIN exams e ON e.id=a.exam_id JOIN users u ON u.id=a.user_id
		WHERE u.role='student'`+where+scope+`
		  AND a.id=(SELECT MAX(latest.id) FROM exam_attempts latest WHERE latest.exam_id=a.exam_id AND latest.user_id=a.user_id)
		ORDER BY CASE a.status WHEN 'active' THEN 0 WHEN 'ready' THEN 1 ELSE 2 END,a.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := s.now().UTC()
	onlineCutoff := now.Add(-45 * time.Second)
	items := []ParticipantStatus{}
	for rows.Next() {
		var item ParticipantStatus
		var started, deadline, lastActivity sql.NullString
		if err := rows.Scan(&item.AttemptID, &item.ExamID, &item.ExamTitle, &item.StudentID, &item.StudentName, &item.Username, &item.Status, &lastActivity, &item.Answered, &item.Questions, &started, &deadline); err != nil {
			return nil, err
		}
		if started.Valid {
			value, err := time.Parse(time.RFC3339Nano, started.String)
			if err != nil {
				return nil, fmt.Errorf("waktu mulai attempt tidak valid")
			}
			item.StartedAt = &value
		}
		if deadline.Valid {
			value, err := time.Parse(time.RFC3339Nano, deadline.String)
			if err != nil {
				return nil, fmt.Errorf("deadline attempt tidak valid")
			}
			item.DeadlineAt = &value
		}
		if lastActivity.Valid && strings.TrimSpace(lastActivity.String) != "" {
			if value, err := parseLeaseStamp(lastActivity.String); err == nil {
				item.LastActivityAt = &value
				item.Online = item.Status == "active" && !value.Before(onlineCutoff)
			}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Service) Reset(ctx context.Context, actorID, attemptID int64) error {
	return s.ResetMany(ctx, actorID, []int64{attemptID})
}

// ResetExam expires the current attempt so the student can start a fresh attempt.
func (s *Service) ResetExam(ctx context.Context, actorID, attemptID int64) error {
	if err := s.CanManageAttempt(ctx, actorID, attemptID); err != nil {
		return err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE exam_attempts SET status='expired',active_client_id='',last_activity_at='',submitted_at=COALESCE(submitted_at,?),updated_at=?
		WHERE id=? AND status IN ('active','blocked','ready')`, now, now, attemptID)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return fmt.Errorf("attempt tidak dapat direset ulang; pastikan masih aktif/diblokir")
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO attempt_events(attempt_id,actor_user_id,event_type,created_at) VALUES(?,?,?,?)", attemptID, actorID, "attempt.reset_exam", now); err != nil {
		return err
	}
	return tx.Commit()
}

// ResetShuffle re-randomizes question/option order on an active attempt while keeping answers by question id.
func (s *Service) ResetShuffle(ctx context.Context, actorID, attemptID int64) error {
	if err := s.CanManageAttempt(ctx, actorID, attemptID); err != nil {
		return err
	}
	var snapshot string
	var status string
	var examID int64
	var randomizeQuestions, randomizeOptions bool
	err := s.db.QueryRowContext(ctx, `SELECT a.status,a.snapshot_json,a.exam_id,e.randomize_questions,e.randomize_options
		FROM exam_attempts a JOIN exams e ON e.id=a.exam_id WHERE a.id=?`, attemptID).
		Scan(&status, &snapshot, &examID, &randomizeQuestions, &randomizeOptions)
	if err != nil {
		return fmt.Errorf("attempt tidak ditemukan")
	}
	if status != "active" && status != "blocked" {
		return fmt.Errorf("reset acak hanya untuk attempt aktif/diblokir")
	}
	next, err := randomizeSnapshot(snapshot, randomizeQuestions, randomizeOptions)
	if err != nil {
		return err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE exam_attempts SET snapshot_json=?,active_client_id='',last_activity_at='',updated_at=? WHERE id=?`, next, now, attemptID); err != nil {
		return err
	}
	var questions []json.RawMessage
	if err = json.Unmarshal([]byte(next), &questions); err != nil {
		return fmt.Errorf("snapshot ujian tidak valid")
	}
	for i, raw := range questions {
		var q struct {
			ID int64 `json:"id"`
		}
		if err = json.Unmarshal(raw, &q); err != nil || q.ID <= 0 {
			return fmt.Errorf("soal pada snapshot tidak valid")
		}
		if _, err = tx.ExecContext(ctx, `UPDATE attempt_questions SET position=?,question_json=? WHERE attempt_id=? AND question_id=? AND is_displayed=1`, i+1, string(raw), attemptID, q.ID); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO attempt_events(attempt_id,actor_user_id,event_type,created_at) VALUES(?,?,?,?)", attemptID, actorID, "attempt.reset_shuffle", now); err != nil {
		return err
	}
	_ = examID
	return tx.Commit()
}

func (s *Service) ResetMany(ctx context.Context, actorID int64, attemptIDs []int64) error {
	if len(attemptIDs) == 0 || len(attemptIDs) > 100 {
		return fmt.Errorf("pilih 1–100 attempt untuk reset login")
	}
	unique := make([]int64, 0, len(attemptIDs))
	seen := map[int64]bool{}
	for _, id := range attemptIDs {
		if id < 1 {
			return fmt.Errorf("ID attempt tidak valid")
		}
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	for _, id := range unique {
		if err := s.CanManageAttempt(ctx, actorID, id); err != nil {
			return err
		}
	}
	// Legacy resetlogin clears the online/browser lock. Keep the existing attempt,
	// answers, snapshot, and deadline so the student can continue where they left off.
	// Active attempts are unlocked in place; blocked attempts are returned to active.
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range unique {
		result, updateErr := tx.ExecContext(ctx, `UPDATE exam_attempts SET status='active',active_client_id='',last_activity_at='',updated_at=?
			WHERE id=? AND status IN ('active','blocked') AND deadline_at>?`, now, id, now)
		if updateErr != nil {
			return updateErr
		}
		if affected, _ := result.RowsAffected(); affected != 1 {
			return fmt.Errorf("login attempt %d tidak dapat direset; pastikan attempt aktif/diblokir dan belum kedaluwarsa", id)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO attempt_events(attempt_id,actor_user_id,event_type,created_at) VALUES(?,?,?,?)", id, actorID, "attempt.reset_login", now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) CanManageAttempt(ctx context.Context, actorID, attemptID int64) error {
	var role string
	if err := s.db.QueryRowContext(ctx, "SELECT role FROM users WHERE id=? AND active=1", actorID).Scan(&role); err != nil {
		return fmt.Errorf("petugas tidak aktif atau tidak ditemukan")
	}
	if role == "admin" {
		var exists int
		if err := s.db.QueryRowContext(ctx, "SELECT 1 FROM exam_attempts WHERE id=?", attemptID).Scan(&exists); err != nil {
			return fmt.Errorf("attempt tidak ditemukan")
		}
		return nil
	}
	if role != "proctor" {
		return fmt.Errorf("hanya admin dan proktor yang dapat mengelola attempt")
	}
	var allowed int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM exam_attempts a JOIN students st ON st.user_id=a.user_id
		WHERE a.id=? AND ((st.room_id IS NOT NULL AND EXISTS(SELECT 1 FROM staff_room_assignments sra WHERE sra.user_id=? AND sra.room_id=st.room_id))
		OR (st.school_session_id IS NOT NULL AND EXISTS(SELECT 1 FROM staff_session_assignments ssa WHERE ssa.user_id=? AND ssa.school_session_id=st.school_session_id)))
		AND (NOT EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=a.exam_id) OR EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=a.exam_id AND er.room_id=st.room_id))
		AND (NOT EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=a.exam_id) OR EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=a.exam_id AND es.school_session_id=st.school_session_id))`, attemptID, actorID, actorID).Scan(&allowed)
	if err != nil {
		return err
	}
	if allowed != 1 {
		return fmt.Errorf("attempt di luar ruang tugas")
	}
	return nil
}

func (s *Service) Block(ctx context.Context, actorID, attemptID int64) error {
	if err := s.CanManageAttempt(ctx, actorID, attemptID); err != nil {
		return err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.ExecContext(ctx, "UPDATE exam_attempts SET status='blocked',updated_at=? WHERE id=? AND status='active'", now, attemptID)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return fmt.Errorf("attempt tidak dapat diblokir")
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO attempt_events(attempt_id,actor_user_id,event_type,created_at) VALUES(?,?,?,?)", attemptID, actorID, "attempt.block", now)
	return err
}

func (s *Service) Unblock(ctx context.Context, actorID, attemptID int64) error {
	if err := s.CanManageAttempt(ctx, actorID, attemptID); err != nil {
		return err
	}
	now := s.now().UTC()
	result, err := s.db.ExecContext(ctx, `UPDATE exam_attempts SET status='active',updated_at=?
		WHERE id=? AND status='blocked' AND deadline_at>?`, now.Format(time.RFC3339Nano), attemptID, now.Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return fmt.Errorf("attempt tidak dapat dibuka kembali")
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO attempt_events(attempt_id,actor_user_id,event_type,created_at) VALUES(?,?,?,?)", attemptID, actorID, "attempt.unblock", now.Format(time.RFC3339Nano))
	return err
}

func (s *Service) Extend(ctx context.Context, actorID, attemptID int64, input ExtendInput) error {
	if err := s.CanManageAttempt(ctx, actorID, attemptID); err != nil {
		return err
	}
	if input.Minutes < 1 || input.Minutes > 240 {
		return fmt.Errorf("tambahan waktu harus 1–240 menit")
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status, deadlineText, endsText string
	if err = tx.QueryRowContext(ctx, `SELECT a.status,a.deadline_at,e.ends_at FROM exam_attempts a JOIN exams e ON e.id=a.exam_id WHERE a.id=?`, attemptID).Scan(&status, &deadlineText, &endsText); err != nil {
		return fmt.Errorf("attempt tidak ditemukan")
	}
	if status != "active" && status != "blocked" {
		return fmt.Errorf("attempt tidak dapat ditambah waktunya")
	}
	deadline, err := time.Parse(time.RFC3339Nano, deadlineText)
	if err != nil {
		return fmt.Errorf("deadline attempt tidak valid")
	}
	ends, err := time.Parse(time.RFC3339Nano, endsText)
	if err != nil {
		return fmt.Errorf("jadwal ujian tidak valid")
	}
	deadline = deadline.Add(time.Duration(input.Minutes) * time.Minute)
	if deadline.After(ends) {
		deadline = ends
	}
	if !deadline.After(now) {
		return fmt.Errorf("tambahan waktu melewati akhir jadwal")
	}
	if _, err = tx.ExecContext(ctx, "UPDATE exam_attempts SET deadline_at=?,updated_at=? WHERE id=?", deadline.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), attemptID); err != nil {
		return err
	}
	detail, _ := json.Marshal(map[string]any{"minutes": input.Minutes, "reason": strings.TrimSpace(input.Reason), "deadline": deadline.Format(time.RFC3339Nano)})
	if _, err = tx.ExecContext(ctx, "INSERT INTO attempt_events(attempt_id,actor_user_id,event_type,detail_json,created_at) VALUES(?,?,?,?,?)", attemptID, actorID, "attempt.extend", string(detail), now.Format(time.RFC3339Nano)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) ForceFinish(ctx context.Context, actorID, attemptID int64) error {
	return s.mutate(ctx, actorID, attemptID, "submitted", "attempt.force_finish", false)
}

func (s *Service) mutate(ctx context.Context, actorID, attemptID int64, status, event string, clearAnswers bool) error {
	if err := s.CanManageAttempt(ctx, actorID, attemptID); err != nil {
		return err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "UPDATE exam_attempts SET status=?,started_at=NULL,deadline_at=NULL,submitted_at=?,updated_at=? WHERE id=? AND status IN ('active','ready','blocked')", status, func() any {
		if status == "submitted" {
			return now
		}
		return nil
	}(), now, attemptID)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return fmt.Errorf("attempt tidak dapat diubah")
	}
	if clearAnswers {
		if _, err = tx.ExecContext(ctx, "DELETE FROM attempt_answers WHERE attempt_id=?", attemptID); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO attempt_events(attempt_id,actor_user_id,event_type,created_at) VALUES(?,?,?,?)", attemptID, actorID, event, now); err != nil {
		return err
	}
	return tx.Commit()
}
