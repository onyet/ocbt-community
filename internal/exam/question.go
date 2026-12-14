package exam

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

func validateQuestion(in *QuestionInput) error {
	in.Prompt = clean(in.Prompt)
	if in.Kind != "multiple-choice" && in.Kind != "essay" || len([]rune(in.Prompt)) < 3 || in.Weight <= 0 {
		return fmt.Errorf("soal tidak valid")
	}
	if in.Kind == "multiple-choice" {
		correct := 0
		labels := map[string]bool{}
		for _, o := range in.Options {
			label := strings.ToUpper(clean(o.Label))
			if label < "A" || label > "E" || labels[label] {
				return fmt.Errorf("label opsi harus unik dan berada pada A–E")
			}
			labels[label] = true
			if o.Correct {
				correct++
			}
		}
		if len(in.Options) < 3 || len(in.Options) > 5 || correct != 1 {
			return fmt.Errorf("pilihan ganda memerlukan 3–5 opsi dan tepat satu kunci")
		}
	} else if len(in.Options) > 0 {
		return fmt.Errorf("soal esai tidak memiliki opsi")
	}
	for _, o := range in.Options {
		if clean(o.Content) == "" {
			return fmt.Errorf("isi opsi tidak boleh kosong")
		}
	}
	return nil
}

func (s *Service) AddQuestion(ctx context.Context, actor int64, role string, bankID int64, in QuestionInput) error {
	if err := validateQuestion(&in); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = ensureActorRole(ctx, tx, actor, role, "admin", "teacher"); err != nil {
		return err
	}
	var owner int64
	if err = tx.QueryRowContext(ctx, "SELECT owner_user_id FROM question_banks WHERE id=? AND active=1", bankID).Scan(&owner); err != nil || role == "teacher" && owner != actor {
		return fmt.Errorf("bank soal tidak ditemukan atau bukan milik Anda")
	}
	var pos int
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(position),0)+1 FROM questions WHERE bank_id=?", bankID).Scan(&pos); err != nil {
		return err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	r, err := tx.ExecContext(ctx, "INSERT INTO questions(bank_id,kind,prompt,weight,position,created_at,updated_at) VALUES(?,?,?,?,?,?,?)", bankID, in.Kind, in.Prompt, in.Weight, pos, now, now)
	if err != nil {
		return err
	}
	qid, _ := r.LastInsertId()
	for i, o := range in.Options {
		if _, err = tx.ExecContext(ctx, "INSERT INTO question_options(question_id,label,content,correct,position) VALUES(?,?,?,?,?)", qid, strings.ToUpper(clean(o.Label)), clean(o.Content), o.Correct, i+1); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'question.create','question',?,?)", actor, fmt.Sprint(qid), now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) UpdateQuestion(ctx context.Context, actor int64, role string, questionID int64, in QuestionInput) error {
	if err := validateQuestion(&in); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = ensureActorRole(ctx, tx, actor, role, "admin", "teacher"); err != nil {
		return err
	}
	var owner int64
	var bankID int64
	if err = tx.QueryRowContext(ctx, `SELECT b.owner_user_id,q.bank_id FROM questions q JOIN question_banks b ON b.id=q.bank_id WHERE q.id=? AND b.active=1`, questionID).Scan(&owner, &bankID); err != nil || (role == "teacher" && owner != actor) || (role != "admin" && role != "teacher") {
		return fmt.Errorf("soal tidak ditemukan atau bukan milik Anda")
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	if _, err = tx.ExecContext(ctx, "UPDATE questions SET kind=?,prompt=?,weight=?,updated_at=? WHERE id=?", in.Kind, in.Prompt, in.Weight, now, questionID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM question_options WHERE question_id=?", questionID); err != nil {
		return err
	}
	for i, o := range in.Options {
		if _, err = tx.ExecContext(ctx, "INSERT INTO question_options(question_id,label,content,correct,position) VALUES(?,?,?,?,?)", questionID, strings.ToUpper(clean(o.Label)), clean(o.Content), o.Correct, i+1); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'question.update','question',?,?)", actor, fmt.Sprint(questionID), now); err != nil {
		return err
	}
	_ = bankID
	return tx.Commit()
}

func (s *Service) DeleteQuestion(ctx context.Context, actor int64, role string, questionID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = ensureActorRole(ctx, tx, actor, role, "admin", "teacher"); err != nil {
		return err
	}
	var owner int64
	if err = tx.QueryRowContext(ctx, `SELECT b.owner_user_id FROM questions q JOIN question_banks b ON b.id=q.bank_id WHERE q.id=? AND b.active=1`, questionID).Scan(&owner); err != nil || (role == "teacher" && owner != actor) || (role != "admin" && role != "teacher") {
		return fmt.Errorf("soal tidak ditemukan atau bukan milik Anda")
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM questions WHERE id=?", questionID); err != nil {
		return err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'question.delete','question',?,?)", actor, fmt.Sprint(questionID), now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) DuplicateQuestion(ctx context.Context, actor int64, role string, questionID int64) error {
	var bankID int64
	if err := s.db.QueryRowContext(ctx, "SELECT bank_id FROM questions WHERE id=?", questionID).Scan(&bankID); err != nil {
		return fmt.Errorf("soal tidak ditemukan")
	}
	items, err := s.ListQuestions(ctx, actor, role, bankID)
	if err != nil {
		return err
	}
	var source *QuestionItem
	for i := range items {
		if items[i].ID == questionID {
			source = &items[i]
			break
		}
	}
	if source == nil {
		return fmt.Errorf("soal tidak ditemukan atau bukan milik Anda")
	}
	opts := make([]OptionInput, len(source.Options))
	for i, o := range source.Options {
		opts[i] = OptionInput(o)
	}
	return s.AddQuestion(ctx, actor, role, bankID, QuestionInput{Kind: source.Kind, Prompt: source.Prompt + " (salinan)", Weight: source.Weight, Options: opts})
}

func (s *Service) ListQuestions(ctx context.Context, actor int64, role string, bankID int64) ([]QuestionItem, error) {
	if err := ensureActorRole(ctx, s.db, actor, role, "admin", "teacher"); err != nil {
		return nil, err
	}
	var owner int64
	if err := s.db.QueryRowContext(ctx, "SELECT owner_user_id FROM question_banks WHERE id=? AND active=1", bankID).Scan(&owner); err != nil || (role == "teacher" && owner != actor) || (role != "admin" && role != "teacher") {
		return nil, fmt.Errorf("bank soal tidak ditemukan atau bukan milik Anda")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT q.id,q.kind,q.prompt,q.weight,q.position,o.label,o.content,o.correct
		FROM questions q LEFT JOIN question_options o ON o.question_id=q.id WHERE q.bank_id=? ORDER BY q.position,o.position`, bankID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []QuestionItem{}
	indexes := map[int64]int{}
	for rows.Next() {
		var item QuestionItem
		var label, content sql.NullString
		var correct sql.NullBool
		if err := rows.Scan(&item.ID, &item.Kind, &item.Prompt, &item.Weight, &item.Position, &label, &content, &correct); err != nil {
			return nil, err
		}
		item.BankID = bankID
		index, ok := indexes[item.ID]
		if !ok {
			item.Options = []QuestionOption{}
			items = append(items, item)
			index = len(items) - 1
			indexes[item.ID] = index
		}
		if label.Valid {
			items[index].Options = append(items[index].Options, QuestionOption{Label: label.String, Content: content.String, Correct: correct.Bool})
		}
	}
	return items, rows.Err()
}
