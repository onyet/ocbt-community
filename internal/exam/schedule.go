package exam

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func insertExamScopes(tx *sql.Tx, examID int64, ids []int64, table, column, kind string) error {
	for _, id := range ids {
		query := fmt.Sprintf("INSERT INTO %s(exam_id,%s) SELECT ?,id FROM master_data WHERE id=? AND kind=? AND active=1", table, column)
		result, err := tx.Exec(query, examID, id, kind)
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected != 1 {
			return fmt.Errorf("target %s tidak valid atau sudah diarsipkan", kind)
		}
	}
	return nil
}

func (s *Service) ListExams(ctx context.Context, actor int64, role string) ([]Exam, error) {
	if err := ensureActorRole(ctx, s.db, actor, role, "admin", "teacher", "proctor"); err != nil {
		return nil, err
	}
	query := `SELECT e.id,e.code,e.title,e.status,e.bank_id,e.duration_minutes,e.starts_at,e.ends_at,e.passing_score,e.randomize_questions,e.randomize_options,e.results_visible,e.religion_filter,e.uses_global_token,e.single_session_lock,e.display_objective_count,e.display_essay_count,e.scoring_mode,e.objective_question_count,e.objective_weight_percent,e.essay_weight_percent,COALESCE(e.rules_text,''),b.title FROM exams e JOIN question_banks b ON b.id=e.bank_id`
	args := []any{}
	switch role {
	case "teacher":
		query += " WHERE b.owner_user_id=?"
		args = append(args, actor)
	case "proctor":
		// Filter in SQL (same scope as proctorCanManageExam) to avoid loading all exams.
		query += ` WHERE EXISTS(
			SELECT 1 FROM exam_classes ec
			JOIN students st ON st.class_id=ec.class_id
			WHERE ec.exam_id=e.id
			AND (
				(st.room_id IS NOT NULL AND EXISTS(SELECT 1 FROM staff_room_assignments sra WHERE sra.user_id=? AND sra.room_id=st.room_id))
				OR (st.school_session_id IS NOT NULL AND EXISTS(SELECT 1 FROM staff_session_assignments ssa WHERE ssa.user_id=? AND ssa.school_session_id=st.school_session_id))
			)
			AND (NOT EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=e.id) OR EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=e.id AND er.room_id=st.room_id))
			AND (NOT EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=e.id) OR EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=e.id AND es.school_session_id=st.school_session_id))
		)`
		args = append(args, actor, actor)
	}
	query += " ORDER BY e.starts_at DESC,e.id DESC"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Exam{}
	for rows.Next() {
		var x Exam
		x.ClassIDs, x.ClassNames, x.RoomIDs, x.RoomNames, x.SchoolSessionIDs, x.SchoolSessionNames = []int64{}, []string{}, []int64{}, []string{}, []int64{}, []string{}
		var start, end string
		if err := rows.Scan(&x.ID, &x.Code, &x.Title, &x.Status, &x.BankID, &x.DurationMinutes, &start, &end, &x.PassingScore, &x.RandomizeQuestions, &x.RandomizeOptions, &x.ResultsVisible, &x.ReligionFilter, &x.UsesGlobalToken, &x.SingleSessionLock, &x.DisplayObjectiveCount, &x.DisplayEssayCount, &x.ScoringMode, &x.ObjectiveQuestionCount, &x.ObjectiveWeightPercent, &x.EssayWeightPercent, &x.RulesText, &x.BankTitle); err != nil {
			return nil, err
		}
		x.StartsAt, _ = time.Parse(time.RFC3339Nano, start)
		x.EndsAt, _ = time.Parse(time.RFC3339Nano, end)
		out = append(out, x)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		classRows, queryErr := s.db.QueryContext(ctx, "SELECT m.id,m.name,m.active FROM exam_classes ec JOIN master_data m ON m.id=ec.class_id WHERE ec.exam_id=? ORDER BY m.name COLLATE NOCASE", out[i].ID)
		if queryErr != nil {
			return nil, queryErr
		}
		for classRows.Next() {
			var classID int64
			var name string
			var active bool
			if queryErr = classRows.Scan(&classID, &name, &active); queryErr != nil {
				classRows.Close()
				return nil, queryErr
			}
			out[i].ClassIDs = append(out[i].ClassIDs, classID)
			out[i].ClassNames = append(out[i].ClassNames, archivedTargetName(name, active))
		}
		classRows.Close()
		for _, scope := range []struct {
			table, column string
			ids           *[]int64
			names         *[]string
		}{{"exam_rooms", "room_id", &out[i].RoomIDs, &out[i].RoomNames}, {"exam_school_sessions", "school_session_id", &out[i].SchoolSessionIDs, &out[i].SchoolSessionNames}} {
			scopeRows, queryErr := s.db.QueryContext(ctx, "SELECT m.id,m.name,m.active FROM "+scope.table+" x JOIN master_data m ON m.id=x."+scope.column+" WHERE x.exam_id=? ORDER BY m.name COLLATE NOCASE", out[i].ID)
			if queryErr != nil {
				return nil, queryErr
			}
			for scopeRows.Next() {
				var id int64
				var name string
				var active bool
				if queryErr = scopeRows.Scan(&id, &name, &active); queryErr != nil {
					scopeRows.Close()
					return nil, queryErr
				}
				*scope.ids = append(*scope.ids, id)
				*scope.names = append(*scope.names, archivedTargetName(name, active))
			}
			scopeRows.Close()
		}
		out[i].EligibleParticipants, queryErr = countEligibleParticipants(ctx, s.db, out[i].ID)
		if queryErr != nil {
			return nil, queryErr
		}
	}
	return out, nil
}

// ListPublishedSchedules returns public scheduling details without access tokens
// or question snapshots. Students are limited to schedules assigned to their class.
func (s *Service) ListPublishedSchedules(ctx context.Context, userID int64, role string) ([]PublishedSchedule, error) {
	if err := ensureActorRole(ctx, s.db, userID, role, "admin", "teacher", "proctor", "supervisor", "student"); err != nil {
		return nil, err
	}
	if role != "admin" && role != "teacher" && role != "proctor" && role != "supervisor" && role != "student" {
		return nil, fmt.Errorf("peran jadwal tidak valid")
	}
	query := `SELECT e.id,e.code,e.title,e.duration_minutes,e.starts_at,e.ends_at,e.access_token,e.uses_global_token,e.passing_score,COALESCE(e.rules_text,''),b.title,m.name
		FROM exams e
		JOIN question_banks b ON b.id=e.bank_id
		JOIN exam_classes ec ON ec.exam_id=e.id
		JOIN master_data m ON m.id=ec.class_id
		WHERE e.status='published'`
	args := []any{}
	if role == "student" {
		query += ` AND ec.class_id=(SELECT class_id FROM students WHERE user_id=?)
			AND (e.religion_filter='' OR e.religion_filter=(SELECT religion FROM students WHERE user_id=?))
			AND (NOT EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=e.id) OR EXISTS(SELECT 1 FROM exam_rooms er JOIN students st ON st.room_id=er.room_id WHERE er.exam_id=e.id AND st.user_id=?))
			AND (NOT EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=e.id) OR EXISTS(SELECT 1 FROM exam_school_sessions es JOIN students st ON st.school_session_id=es.school_session_id WHERE es.exam_id=e.id AND st.user_id=?))`
		args = append(args, userID, userID, userID, userID)
	} else if role == "proctor" || role == "supervisor" {
		query += ` AND EXISTS(SELECT 1 FROM students st WHERE st.class_id=ec.class_id
			AND ((st.room_id IS NOT NULL AND EXISTS(SELECT 1 FROM staff_room_assignments sra WHERE sra.user_id=? AND sra.room_id=st.room_id))
			OR (st.school_session_id IS NOT NULL AND EXISTS(SELECT 1 FROM staff_session_assignments ssa WHERE ssa.user_id=? AND ssa.school_session_id=st.school_session_id)))
			AND (NOT EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=e.id) OR EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=e.id AND er.room_id=st.room_id))
			AND (NOT EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=e.id) OR EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=e.id AND es.school_session_id=st.school_session_id)))`
		args = append(args, userID, userID)
	}
	query += " ORDER BY e.starts_at,e.id,m.name COLLATE NOCASE"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []PublishedSchedule{}
	indexes := map[int64]int{}
	for rows.Next() {
		var id int64
		var code, title, start, end, accessToken, rulesText, bankTitle, className string
		var usesGlobalToken bool
		var duration int
		var passingScore float64
		if err := rows.Scan(&id, &code, &title, &duration, &start, &end, &accessToken, &usesGlobalToken, &passingScore, &rulesText, &bankTitle, &className); err != nil {
			return nil, err
		}
		index, ok := indexes[id]
		if !ok {
			startsAt, startErr := time.Parse(time.RFC3339Nano, start)
			endsAt, endErr := time.Parse(time.RFC3339Nano, end)
			if startErr != nil || endErr != nil {
				return nil, fmt.Errorf("waktu jadwal ujian tidak valid")
			}
			items = append(items, PublishedSchedule{ID: id, Code: code, Title: title, DurationMinutes: duration, StartsAt: startsAt, EndsAt: endsAt, BankTitle: bankTitle, Classes: []string{}, RequiresToken: usesGlobalToken || accessToken != "", PassingScore: passingScore, RulesText: rulesText})
			index = len(items) - 1
			indexes[id] = index
		}
		items[index].Classes = append(items[index].Classes, className)
	}
	return items, rows.Err()
}

func (s *Service) CreateExam(ctx context.Context, actor int64, in ExamInput) (Exam, error) {
	in.Code = strings.ToUpper(clean(in.Code))
	in.Title = clean(in.Title)
	in.ReligionFilter = clean(in.ReligionFilter)
	if in.UsesGlobalToken {
		in.AccessToken = ""
	}
	if in.ScoringMode == "" {
		in.ScoringMode = "weighted"
	}
	if in.ObjectiveWeightPercent == 0 && in.ScoringMode == "weighted" {
		in.ObjectiveWeightPercent = 100
	}
	if in.Code == "" || len(in.Title) < 3 || in.DurationMinutes < 1 || in.DurationMinutes > 600 || in.PassingScore < 0 || in.PassingScore > 100 || !in.EndsAt.After(in.StartsAt) || in.EndsAt.Sub(in.StartsAt) < time.Duration(in.DurationMinutes)*time.Minute || len(in.ClassIDs) == 0 {
		return Exam{}, fmt.Errorf("jadwal ujian tidak valid")
	}
	if err := validateScoring(in.ScoringMode, in.ObjectiveQuestionCount, in.ObjectiveWeightPercent, in.EssayWeightPercent); err != nil {
		return Exam{}, err
	}
	if err := validateDisplayLimits(in.DisplayObjectiveCount, in.DisplayEssayCount); err != nil {
		return Exam{}, err
	}
	if len([]rune(in.ReligionFilter)) > 50 {
		return Exam{}, fmt.Errorf("filter agama maksimal 50 karakter")
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Exam{}, err
	}
	defer tx.Rollback()
	if err = validateActiveReligion(ctx, tx, in.ReligionFilter); err != nil {
		return Exam{}, err
	}
	var role string
	var owner int64
	if err = tx.QueryRowContext(ctx, "SELECT u.role,b.owner_user_id FROM users u JOIN question_banks b ON b.id=? WHERE u.id=? AND u.active=1 AND b.active=1", in.BankID, actor).Scan(&role, &owner); err != nil || (role != "admin" && role != "teacher") || role == "teacher" && owner != actor {
		return Exam{}, fmt.Errorf("guru tidak memiliki akses ke bank soal ini")
	}
	r, err := tx.ExecContext(ctx, "INSERT INTO exams(code,title,bank_id,duration_minutes,starts_at,ends_at,access_token,uses_global_token,single_session_lock,display_objective_count,display_essay_count,randomize_questions,randomize_options,results_visible,religion_filter,scoring_mode,objective_question_count,objective_weight_percent,essay_weight_percent,passing_score,rules_text,created_by,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", in.Code, in.Title, in.BankID, in.DurationMinutes, in.StartsAt.UTC().Format(time.RFC3339Nano), in.EndsAt.UTC().Format(time.RFC3339Nano), clean(in.AccessToken), in.UsesGlobalToken, in.SingleSessionLock, in.DisplayObjectiveCount, in.DisplayEssayCount, in.RandomizeQuestions, in.RandomizeOptions, in.ResultsVisible, in.ReligionFilter, in.ScoringMode, in.ObjectiveQuestionCount, in.ObjectiveWeightPercent, in.EssayWeightPercent, in.PassingScore, strings.TrimSpace(in.RulesText), actor, now, now)
	if err != nil {
		return Exam{}, fmt.Errorf("kode ujian sudah digunakan atau data tidak valid")
	}
	id, _ := r.LastInsertId()
	for _, cid := range in.ClassIDs {
		result, insertErr := tx.ExecContext(ctx, "INSERT INTO exam_classes(exam_id,class_id) SELECT ?,id FROM master_data WHERE id=? AND kind='class' AND active=1", id, cid)
		if insertErr != nil {
			return Exam{}, insertErr
		}
		affected, _ := result.RowsAffected()
		if affected != 1 {
			return Exam{}, fmt.Errorf("target kelas tidak valid atau sudah diarsipkan")
		}
	}
	if err = insertExamScopes(tx, id, in.RoomIDs, "exam_rooms", "room_id", "room"); err != nil {
		return Exam{}, err
	}
	if err = insertExamScopes(tx, id, in.SchoolSessionIDs, "exam_school_sessions", "school_session_id", "school-session"); err != nil {
		return Exam{}, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'exam.create','exam',?,?)", actor, fmt.Sprint(id), now); err != nil {
		return Exam{}, err
	}
	if err = tx.Commit(); err != nil {
		return Exam{}, err
	}
	return Exam{ID: id, Code: in.Code, Title: in.Title, Status: "draft", BankID: in.BankID, DurationMinutes: in.DurationMinutes, StartsAt: in.StartsAt, EndsAt: in.EndsAt, PassingScore: in.PassingScore, RandomizeQuestions: in.RandomizeQuestions, RandomizeOptions: in.RandomizeOptions, ResultsVisible: in.ResultsVisible, ReligionFilter: in.ReligionFilter, UsesGlobalToken: in.UsesGlobalToken, SingleSessionLock: in.SingleSessionLock, DisplayObjectiveCount: in.DisplayObjectiveCount, DisplayEssayCount: in.DisplayEssayCount, ScoringMode: in.ScoringMode, ObjectiveQuestionCount: in.ObjectiveQuestionCount, ObjectiveWeightPercent: in.ObjectiveWeightPercent, EssayWeightPercent: in.EssayWeightPercent, RulesText: strings.TrimSpace(in.RulesText), ClassIDs: nonNilIDs(in.ClassIDs), RoomIDs: nonNilIDs(in.RoomIDs), SchoolSessionIDs: nonNilIDs(in.SchoolSessionIDs)}, nil
}

func validateScoring(mode string, objectiveCount int, objectiveWeight, essayWeight float64) error {
	if mode != "weighted" && mode != "legacy" {
		return fmt.Errorf("mode penilaian tidak valid")
	}
	if objectiveCount < 0 || objectiveCount > 10000 || objectiveWeight < 0 || objectiveWeight > 100 || essayWeight < 0 || essayWeight > 100 {
		return fmt.Errorf("pengaturan bobot nilai tidak valid")
	}
	if mode == "legacy" && objectiveCount < 1 {
		return fmt.Errorf("jumlah soal PG untuk rumus legacy harus lebih dari nol")
	}
	return nil
}

func validateDisplayLimits(objectiveCount, essayCount int) error {
	if objectiveCount < 0 || objectiveCount > 10000 || essayCount < 0 || essayCount > 10000 {
		return fmt.Errorf("batas jumlah soal yang ditampilkan tidak valid")
	}
	return nil
}

func (s *Service) UpdateExam(ctx context.Context, actor, examID int64, in ExamInput) (Exam, error) {
	in.Code, in.Title = strings.ToUpper(clean(in.Code)), clean(in.Title)
	in.ReligionFilter = clean(in.ReligionFilter)
	if in.UsesGlobalToken {
		in.AccessToken = ""
	}
	if in.ScoringMode == "" {
		in.ScoringMode = "weighted"
	}
	if in.ObjectiveWeightPercent == 0 && in.ScoringMode == "weighted" {
		in.ObjectiveWeightPercent = 100
	}
	if in.Code == "" || len(in.Title) < 3 || in.DurationMinutes < 1 || in.DurationMinutes > 600 || in.PassingScore < 0 || in.PassingScore > 100 || !in.EndsAt.After(in.StartsAt) || in.EndsAt.Sub(in.StartsAt) < time.Duration(in.DurationMinutes)*time.Minute || len(in.ClassIDs) == 0 {
		return Exam{}, fmt.Errorf("jadwal ujian tidak valid")
	}
	if err := validateScoring(in.ScoringMode, in.ObjectiveQuestionCount, in.ObjectiveWeightPercent, in.EssayWeightPercent); err != nil {
		return Exam{}, err
	}
	if err := validateDisplayLimits(in.DisplayObjectiveCount, in.DisplayEssayCount); err != nil {
		return Exam{}, err
	}
	if len([]rune(in.ReligionFilter)) > 50 {
		return Exam{}, fmt.Errorf("filter agama maksimal 50 karakter")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Exam{}, err
	}
	defer tx.Rollback()
	if err = validateActiveReligion(ctx, tx, in.ReligionFilter); err != nil {
		return Exam{}, err
	}
	var status, role, existingToken string
	var bankID, owner int64
	if err = tx.QueryRowContext(ctx, "SELECT e.status,e.bank_id,e.access_token,b.owner_user_id,u.role FROM exams e JOIN question_banks b ON b.id=e.bank_id JOIN users u ON u.id=? WHERE e.id=? AND b.active=1", actor, examID).Scan(&status, &bankID, &existingToken, &owner, &role); err != nil || status != "draft" || (role != "admin" && role != "teacher") || role == "teacher" && owner != actor {
		return Exam{}, fmt.Errorf("jadwal draft tidak ditemukan atau bukan milik Anda")
	}
	targetBankID := in.BankID
	if targetBankID == 0 {
		targetBankID = bankID
	}
	var targetOwner int64
	if err = tx.QueryRowContext(ctx, "SELECT owner_user_id FROM question_banks WHERE id=? AND active=1", targetBankID).Scan(&targetOwner); err != nil || role == "teacher" && targetOwner != actor {
		return Exam{}, fmt.Errorf("bank soal tidak valid, sudah diarsipkan, atau bukan milik Anda")
	}
	if clean(in.AccessToken) == "" {
		in.AccessToken = existingToken
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	if _, err = tx.ExecContext(ctx, "UPDATE exams SET bank_id=?,code=?,title=?,duration_minutes=?,starts_at=?,ends_at=?,access_token=?,uses_global_token=?,single_session_lock=?,display_objective_count=?,display_essay_count=?,randomize_questions=?,randomize_options=?,results_visible=?,religion_filter=?,scoring_mode=?,objective_question_count=?,objective_weight_percent=?,essay_weight_percent=?,passing_score=?,rules_text=?,updated_at=? WHERE id=?", targetBankID, in.Code, in.Title, in.DurationMinutes, in.StartsAt.UTC().Format(time.RFC3339Nano), in.EndsAt.UTC().Format(time.RFC3339Nano), clean(in.AccessToken), in.UsesGlobalToken, in.SingleSessionLock, in.DisplayObjectiveCount, in.DisplayEssayCount, in.RandomizeQuestions, in.RandomizeOptions, in.ResultsVisible, in.ReligionFilter, in.ScoringMode, in.ObjectiveQuestionCount, in.ObjectiveWeightPercent, in.EssayWeightPercent, in.PassingScore, strings.TrimSpace(in.RulesText), now, examID); err != nil {
		return Exam{}, fmt.Errorf("kode ujian sudah digunakan atau data tidak valid")
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM exam_classes WHERE exam_id=?", examID); err != nil {
		return Exam{}, err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM exam_rooms WHERE exam_id=?", examID); err != nil {
		return Exam{}, err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM exam_school_sessions WHERE exam_id=?", examID); err != nil {
		return Exam{}, err
	}
	for _, cid := range in.ClassIDs {
		result, insertErr := tx.ExecContext(ctx, "INSERT INTO exam_classes(exam_id,class_id) SELECT ?,id FROM master_data WHERE id=? AND kind='class' AND active=1", examID, cid)
		if insertErr != nil {
			return Exam{}, insertErr
		}
		affected, _ := result.RowsAffected()
		if affected != 1 {
			return Exam{}, fmt.Errorf("target kelas tidak valid atau sudah diarsipkan")
		}
	}
	if err = insertExamScopes(tx, examID, in.RoomIDs, "exam_rooms", "room_id", "room"); err != nil {
		return Exam{}, err
	}
	if err = insertExamScopes(tx, examID, in.SchoolSessionIDs, "exam_school_sessions", "school_session_id", "school-session"); err != nil {
		return Exam{}, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'exam.update','exam',?,?)", actor, fmt.Sprint(examID), now); err != nil {
		return Exam{}, err
	}
	if err = tx.Commit(); err != nil {
		return Exam{}, err
	}
	return Exam{ID: examID, Code: in.Code, Title: in.Title, Status: "draft", BankID: targetBankID, DurationMinutes: in.DurationMinutes, StartsAt: in.StartsAt, EndsAt: in.EndsAt, PassingScore: in.PassingScore, RandomizeQuestions: in.RandomizeQuestions, RandomizeOptions: in.RandomizeOptions, ResultsVisible: in.ResultsVisible, ReligionFilter: in.ReligionFilter, UsesGlobalToken: in.UsesGlobalToken, SingleSessionLock: in.SingleSessionLock, DisplayObjectiveCount: in.DisplayObjectiveCount, DisplayEssayCount: in.DisplayEssayCount, ScoringMode: in.ScoringMode, ObjectiveQuestionCount: in.ObjectiveQuestionCount, ObjectiveWeightPercent: in.ObjectiveWeightPercent, EssayWeightPercent: in.EssayWeightPercent, RulesText: strings.TrimSpace(in.RulesText), ClassIDs: nonNilIDs(in.ClassIDs), RoomIDs: nonNilIDs(in.RoomIDs), SchoolSessionIDs: nonNilIDs(in.SchoolSessionIDs)}, nil
}

func nonNilIDs(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

func (s *Service) Publish(ctx context.Context, actor, examID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status string
	var bankID int64
	var scoringMode string
	var objectiveQuestionCount, displayObjectiveCount, displayEssayCount int
	if err = tx.QueryRowContext(ctx, "SELECT status,bank_id,scoring_mode,objective_question_count,display_objective_count,display_essay_count FROM exams WHERE id=?", examID).Scan(&status, &bankID, &scoringMode, &objectiveQuestionCount, &displayObjectiveCount, &displayEssayCount); err != nil || status != "draft" {
		return fmt.Errorf("hanya ujian draft yang dapat diterbitkan")
	}
	var role string
	var owner int64
	if err = tx.QueryRowContext(ctx, "SELECT u.role,b.owner_user_id FROM users u JOIN question_banks b ON b.id=? WHERE u.id=? AND u.active=1", bankID, actor).Scan(&role, &owner); err != nil {
		return fmt.Errorf("akun atau bank soal tidak valid")
	}
	switch role {
	case "admin":
	case "teacher":
		if owner != actor {
			return fmt.Errorf("guru tidak memiliki akses ke bank soal ini")
		}
	case "proctor":
		ok, scopeErr := proctorCanManageExam(ctx, tx, actor, examID)
		if scopeErr != nil {
			return scopeErr
		}
		if !ok {
			return fmt.Errorf("proktor tidak ditugaskan pada ruang/sesi ujian ini")
		}
	default:
		return fmt.Errorf("hanya admin, guru, atau proktor yang dapat menerbitkan ujian")
	}
	var active bool
	if err = tx.QueryRowContext(ctx, "SELECT active FROM question_banks WHERE id=?", bankID).Scan(&active); err != nil || !active {
		return fmt.Errorf("bank soal tidak valid atau sudah diarsipkan")
	}
	var total, valid int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(CASE WHEN m.kind='class' AND m.active=1 THEN 1 ELSE 0 END),0) FROM exam_classes ec LEFT JOIN master_data m ON m.id=ec.class_id WHERE ec.exam_id=?", examID).Scan(&total, &valid); err != nil {
		return err
	}
	if total == 0 || total != valid {
		return fmt.Errorf("target kelas tidak valid atau sudah diarsipkan")
	}
	for _, scope := range []struct{ table, column, kind string }{{"exam_rooms", "room_id", "room"}, {"exam_school_sessions", "school_session_id", "school-session"}} {
		query := fmt.Sprintf("SELECT COUNT(*),COALESCE(SUM(CASE WHEN m.kind=? AND m.active=1 THEN 1 ELSE 0 END),0) FROM %s x LEFT JOIN master_data m ON m.id=x.%s WHERE x.exam_id=?", scope.table, scope.column)
		var scopeTotal, scopeValid int
		if err = tx.QueryRowContext(ctx, query, scope.kind, examID).Scan(&scopeTotal, &scopeValid); err != nil {
			return err
		}
		if scopeTotal != scopeValid {
			return fmt.Errorf("target %s tidak valid atau sudah diarsipkan", scope.kind)
		}
	}
	var hasNarrowScope int
	if err = tx.QueryRowContext(ctx, "SELECT (EXISTS(SELECT 1 FROM exam_rooms WHERE exam_id=?) OR EXISTS(SELECT 1 FROM exam_school_sessions WHERE exam_id=?))", examID, examID).Scan(&hasNarrowScope); err != nil {
		return err
	}
	if hasNarrowScope != 0 {
		eligible, countErr := countEligibleParticipants(ctx, tx, examID)
		if countErr != nil {
			return countErr
		}
		if eligible == 0 {
			return fmt.Errorf("belum ada peserta aktif yang cocok dengan target kelas, ruang, dan sesi")
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT q.id,q.kind,q.prompt,q.weight,q.position,o.id,o.label,o.content,o.correct,o.position FROM questions q LEFT JOIN question_options o ON o.question_id=q.id WHERE q.bank_id=? ORDER BY q.position,o.position`, bankID)
	if err != nil {
		return err
	}
	questions := []snapshotQuestion{}
	indexes := map[int64]int{}
	optionIndexes := map[int64]struct{ qIdx, oIdx int }{}
	for rows.Next() {
		var qid, pos int64
		var oid, opos sql.NullInt64
		var kind, prompt string
		var weight float64
		var label, content sql.NullString
		var correct sql.NullBool
		if err = rows.Scan(&qid, &kind, &prompt, &weight, &pos, &oid, &label, &content, &correct, &opos); err != nil {
			rows.Close()
			return err
		}
		idx, ok := indexes[qid]
		if !ok {
			idx = len(questions)
			indexes[qid] = idx
			questions = append(questions, snapshotQuestion{ID: qid, Kind: kind, Prompt: prompt, Weight: weight, Position: pos, Options: []snapshotOption{}, Media: []snapshotMedia{}})
		}
		if label.Valid {
			oIdx := len(questions[idx].Options)
			questions[idx].Options = append(questions[idx].Options, snapshotOption{Label: label.String, Content: content.String, Correct: correct.Bool, Position: opos.Int64, Media: []snapshotMedia{}})
			if oid.Valid {
				optionIndexes[oid.Int64] = struct{ qIdx, oIdx int }{idx, oIdx}
			}
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(questions) == 0 {
		return fmt.Errorf("bank soal belum memiliki soal")
	}
	mediaRows, err := tx.QueryContext(ctx, `SELECT m.id,m.kind,m.mime,m.question_id,m.option_id FROM question_media m
		LEFT JOIN questions q ON q.id=m.question_id
		LEFT JOIN question_options o ON o.id=m.option_id
		LEFT JOIN questions q2 ON q2.id=o.question_id
		WHERE q.bank_id=? OR q2.bank_id=?
		ORDER BY m.id`, bankID, bankID)
	if err != nil {
		return err
	}
	for mediaRows.Next() {
		var mid int64
		var kind, mimeType string
		var qid, oid sql.NullInt64
		if err = mediaRows.Scan(&mid, &kind, &mimeType, &qid, &oid); err != nil {
			mediaRows.Close()
			return err
		}
		ref := snapshotMedia{ID: mid, Kind: kind, Mime: mimeType}
		if qid.Valid {
			if idx, ok := indexes[qid.Int64]; ok {
				questions[idx].Media = append(questions[idx].Media, ref)
			}
		}
		if oid.Valid {
			if loc, ok := optionIndexes[oid.Int64]; ok {
				questions[loc.qIdx].Options[loc.oIdx].Media = append(questions[loc.qIdx].Options[loc.oIdx].Media, ref)
			}
		}
	}
	if err = mediaRows.Err(); err != nil {
		mediaRows.Close()
		return err
	}
	mediaRows.Close()
	objectiveAvailable, essayAvailable := 0, 0
	for _, question := range questions {
		switch question.Kind {
		case "multiple-choice":
			objectiveAvailable++
		case "essay":
			essayAvailable++
		}
	}
	if displayObjectiveCount > 0 && objectiveAvailable == 0 {
		return fmt.Errorf("jadwal membatasi soal PG, tetapi bank tidak memiliki soal PG")
	}
	if displayEssayCount > 0 && essayAvailable == 0 {
		return fmt.Errorf("jadwal membatasi soal esai, tetapi bank tidak memiliki soal esai")
	}
	selectedObjective := objectiveAvailable
	if displayObjectiveCount > 0 && displayObjectiveCount < selectedObjective {
		selectedObjective = displayObjectiveCount
	}
	if scoringMode == "legacy" && objectiveQuestionCount < selectedObjective {
		return fmt.Errorf("denominator nilai PG (%d) lebih kecil daripada PG yang ditampilkan (%d)", objectiveQuestionCount, selectedObjective)
	}
	snapshot, _ := json.Marshal(questions)
	now := s.now().UTC().Format(time.RFC3339Nano)
	_, err = tx.ExecContext(ctx, "UPDATE exams SET status='published',published_at=?,snapshot_json=?,updated_at=? WHERE id=?", now, string(snapshot), now, examID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'exam.publish','exam',?,?)", actor, fmt.Sprint(examID), now)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func proctorCanManageExam(ctx context.Context, q queryRower, actor, examID int64) (bool, error) {
	var ok int
	err := q.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM exam_classes ec
		JOIN students st ON st.class_id=ec.class_id
		WHERE ec.exam_id=?
		AND (
			(st.room_id IS NOT NULL AND EXISTS(SELECT 1 FROM staff_room_assignments sra WHERE sra.user_id=? AND sra.room_id=st.room_id))
			OR (st.school_session_id IS NOT NULL AND EXISTS(SELECT 1 FROM staff_session_assignments ssa WHERE ssa.user_id=? AND ssa.school_session_id=st.school_session_id))
		)
		AND (NOT EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=?) OR EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=? AND er.room_id=st.room_id))
		AND (NOT EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=?) OR EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=? AND es.school_session_id=st.school_session_id))
	)`, examID, actor, actor, examID, examID, examID, examID).Scan(&ok)
	return ok == 1, err
}

func (s *Service) Close(ctx context.Context, actor, examID int64) error {
	var role string
	var bankOwner int64
	if err := s.db.QueryRowContext(ctx, "SELECT u.role,b.owner_user_id FROM exams e JOIN question_banks b ON b.id=e.bank_id JOIN users u ON u.id=? WHERE e.id=?", actor, examID).Scan(&role, &bankOwner); err != nil {
		return fmt.Errorf("ujian tidak ditemukan atau bukan milik Anda")
	}
	switch role {
	case "admin":
	case "teacher":
		if bankOwner != actor {
			return fmt.Errorf("ujian tidak ditemukan atau bukan milik Anda")
		}
	case "proctor":
		ok, err := proctorCanManageExam(ctx, s.db, actor, examID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("proktor tidak ditugaskan pada ruang/sesi ujian ini")
		}
	default:
		return fmt.Errorf("ujian tidak ditemukan atau bukan milik Anda")
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.ExecContext(ctx, "UPDATE exams SET status='closed',updated_at=? WHERE id=? AND status='published'", now, examID)
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count != 1 {
		return fmt.Errorf("hanya ujian published yang dapat ditutup")
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'exam.close','exam',?,?)", actor, fmt.Sprint(examID), now)
	return err
}

func (s *Service) SetResultsVisible(ctx context.Context, actor int64, role string, examID int64, visible bool) error {
	if err := ensureActorRole(ctx, s.db, actor, role, "admin", "teacher"); err != nil {
		return err
	}
	var owner int64
	if err := s.db.QueryRowContext(ctx, `SELECT b.owner_user_id FROM exams e JOIN question_banks b ON b.id=e.bank_id WHERE e.id=?`, examID).Scan(&owner); err != nil {
		return fmt.Errorf("jadwal ujian tidak ditemukan")
	}
	if role != "admin" && (role != "teacher" || owner != actor) {
		return fmt.Errorf("tidak memiliki akses untuk mengatur publikasi hasil")
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE exams SET results_visible=?,updated_at=? WHERE id=?`, visible, now, examID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,detail_json,created_at) VALUES(?,?,?,?,?,?)`, actor, "exam.results_visibility", "exam", fmt.Sprint(examID), fmt.Sprintf(`{"visible":%t}`, visible), now); err != nil {
		return err
	}
	return tx.Commit()
}
