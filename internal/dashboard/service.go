package dashboard

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type Service struct{ db *sql.DB }

func New(db *sql.DB) *Service { return &Service{db: db} }

type Summary struct {
	Students       int `json:"students"`
	ActiveStudents int `json:"activeStudents"`
	Classes        int `json:"classes"`
	Staff          int `json:"staff"`
	QuestionBanks  int `json:"questionBanks"`
	Questions      int `json:"questions"`
	Exams          int `json:"exams"`
	DraftExams     int `json:"draftExams"`
	PublishedExams int `json:"publishedExams"`
	OpenExams      int `json:"openExams"`
	MyBanks        int `json:"myBanks"`
	MyQuestions    int `json:"myQuestions"`
}

func (s *Service) Summary(ctx context.Context, userID int64, role string) (Summary, error) {
	var out Summary
	currentTime := time.Now().UTC().Format(time.RFC3339Nano)
	count := func(target *int, query string, args ...any) error {
		return s.db.QueryRowContext(ctx, query, args...).Scan(target)
	}
	if role == "student" {
		published := "SELECT COUNT(*) FROM exams e WHERE e.status='published' AND EXISTS (SELECT 1 FROM exam_classes ec JOIN students s ON s.class_id=ec.class_id WHERE ec.exam_id=e.id AND s.user_id=?)"
		open := published + " AND e.starts_at<=? AND e.ends_at>=?"
		if err := count(&out.PublishedExams, published, userID); err != nil {
			return Summary{}, err
		}
		if err := count(&out.OpenExams, open, userID, currentTime, currentTime); err != nil {
			return Summary{}, err
		}
		return out, nil
	}
	if role != "admin" && role != "teacher" && role != "proctor" && role != "supervisor" {
		return Summary{}, fmt.Errorf("peran dashboard tidak valid")
	}
	for _, query := range []struct {
		target *int
		sql    string
		args   []any
	}{
		{&out.PublishedExams, "SELECT COUNT(*) FROM exams WHERE status='published'", nil},
		{&out.OpenExams, "SELECT COUNT(*) FROM exams WHERE status='published' AND starts_at<=? AND ends_at>=?", []any{currentTime, currentTime}},
	} {
		if err := count(query.target, query.sql, query.args...); err != nil {
			return Summary{}, err
		}
	}
	if role == "teacher" {
		if err := count(&out.MyBanks, "SELECT COUNT(*) FROM question_banks WHERE active=1 AND owner_user_id=?", userID); err != nil {
			return Summary{}, err
		}
		if err := count(&out.MyQuestions, "SELECT COUNT(*) FROM questions q JOIN question_banks b ON b.id=q.bank_id WHERE b.active=1 AND b.owner_user_id=?", userID); err != nil {
			return Summary{}, err
		}
		return out, nil
	}
	if role == "proctor" || role == "supervisor" {
		if err := count(&out.ActiveStudents, "SELECT COUNT(*) FROM students s JOIN users u ON u.id=s.user_id WHERE u.active=1"); err != nil {
			return Summary{}, err
		}
		if err := count(&out.Staff, "SELECT COUNT(*) FROM users WHERE role IN ('teacher','proctor','supervisor') AND active=1"); err != nil {
			return Summary{}, err
		}
		return out, nil
	}
	for _, query := range []struct {
		target *int
		sql    string
	}{
		{&out.Students, "SELECT COUNT(*) FROM students"},
		{&out.ActiveStudents, "SELECT COUNT(*) FROM students s JOIN users u ON u.id=s.user_id WHERE u.active=1"},
		{&out.Classes, "SELECT COUNT(*) FROM master_data WHERE kind='class' AND active=1"},
		{&out.Staff, "SELECT COUNT(*) FROM users WHERE role IN ('teacher','proctor','supervisor') AND active=1"},
		{&out.QuestionBanks, "SELECT COUNT(*) FROM question_banks WHERE active=1"},
		{&out.Questions, "SELECT COUNT(*) FROM questions q JOIN question_banks b ON b.id=q.bank_id WHERE b.active=1"},
		{&out.Exams, "SELECT COUNT(*) FROM exams"},
		{&out.DraftExams, "SELECT COUNT(*) FROM exams WHERE status='draft'"},
	} {
		if err := count(query.target, query.sql); err != nil {
			return Summary{}, err
		}
	}
	return out, nil
}
