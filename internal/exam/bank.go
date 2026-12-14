package exam

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

func (s *Service) CreateBank(ctx context.Context, actor int64, in BankInput) (Bank, error) {
	var actorRole string
	if err := s.db.QueryRowContext(ctx, "SELECT role FROM users WHERE id=? AND active=1", actor).Scan(&actorRole); err != nil || (actorRole != "admin" && actorRole != "teacher") {
		return Bank{}, fmt.Errorf("hanya admin atau guru aktif yang dapat membuat bank soal")
	}
	in.Code = strings.ToUpper(clean(in.Code))
	in.Title = clean(in.Title)
	if len(in.Code) < 1 || len(in.Code) > 40 || len([]rune(in.Title)) < 3 {
		return Bank{}, fmt.Errorf("kode atau judul bank tidak valid")
	}
	owner := in.OwnerUserID
	if owner == 0 {
		owner = actor
	}
	if actorRole == "teacher" && owner != actor {
		return Bank{}, fmt.Errorf("guru hanya dapat membuat bank soal miliknya sendiri")
	}
	var role, name string
	if err := s.db.QueryRowContext(ctx, "SELECT role,display_name FROM users WHERE id=? AND active=1", owner).Scan(&role, &name); err != nil || (role != "teacher" && role != "admin") {
		return Bank{}, fmt.Errorf("pemilik bank harus admin atau guru aktif")
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Bank{}, err
	}
	defer tx.Rollback()
	if in.SubjectID != nil {
		var kind string
		var active bool
		if err = tx.QueryRowContext(ctx, "SELECT kind,active FROM master_data WHERE id=?", *in.SubjectID).Scan(&kind, &active); err != nil || kind != "subject" || !active {
			return Bank{}, fmt.Errorf("mata pelajaran tidak valid atau sudah diarsipkan")
		}
	}
	r, err := tx.ExecContext(ctx, "INSERT INTO question_banks(code,title,subject_id,owner_user_id,created_at,updated_at) VALUES(?,?,?,?,?,?)", in.Code, in.Title, in.SubjectID, owner, now, now)
	if err != nil {
		return Bank{}, fmt.Errorf("kode bank sudah digunakan atau data tidak valid")
	}
	id, _ := r.LastInsertId()
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'bank.create','question_bank',?,?)", actor, fmt.Sprint(id), now); err != nil {
		return Bank{}, err
	}
	if err = tx.Commit(); err != nil {
		return Bank{}, err
	}
	return Bank{ID: id, Code: in.Code, Title: in.Title, SubjectID: in.SubjectID, OwnerUserID: owner, OwnerName: name}, nil
}

func (s *Service) UpdateBank(ctx context.Context, actor int64, role string, bankID int64, in BankInput) (Bank, error) {
	in.Code = strings.ToUpper(clean(in.Code))
	in.Title = clean(in.Title)
	if len(in.Code) < 1 || len(in.Code) > 40 || len([]rune(in.Title)) < 3 {
		return Bank{}, fmt.Errorf("kode atau judul bank tidak valid")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Bank{}, err
	}
	defer tx.Rollback()
	if err = ensureActorRole(ctx, tx, actor, role, "admin", "teacher"); err != nil {
		return Bank{}, err
	}
	var owner int64
	var ownerName string
	if err = tx.QueryRowContext(ctx, "SELECT b.owner_user_id,u.display_name FROM question_banks b JOIN users u ON u.id=b.owner_user_id WHERE b.id=? AND b.active=1", bankID).Scan(&owner, &ownerName); err != nil || (role == "teacher" && owner != actor) || (role != "admin" && role != "teacher") {
		return Bank{}, fmt.Errorf("bank soal tidak ditemukan atau bukan milik Anda")
	}
	if _, err = tx.ExecContext(ctx, "UPDATE question_banks SET code=?,title=?,updated_at=? WHERE id=?", in.Code, in.Title, s.now().UTC().Format(time.RFC3339Nano), bankID); err != nil {
		return Bank{}, fmt.Errorf("kode bank sudah digunakan atau data tidak valid")
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'bank.update','question_bank',?,?)", actor, fmt.Sprint(bankID), now); err != nil {
		return Bank{}, err
	}
	if err = tx.Commit(); err != nil {
		return Bank{}, err
	}
	return Bank{ID: bankID, Code: in.Code, Title: in.Title, OwnerUserID: owner, OwnerName: ownerName}, nil
}

func (s *Service) ListBanks(ctx context.Context, actor int64, role string) ([]Bank, error) {
	if err := ensureActorRole(ctx, s.db, actor, role, "admin", "teacher"); err != nil {
		return nil, err
	}
	where := ""
	args := []any{}
	if role == "teacher" {
		where = " WHERE b.owner_user_id=?"
		args = append(args, actor)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT b.id,b.code,b.title,b.subject_id,b.owner_user_id,u.display_name,COUNT(q.id),b.active FROM question_banks b JOIN users u ON u.id=b.owner_user_id LEFT JOIN questions q ON q.bank_id=b.id`+where+` GROUP BY b.id ORDER BY b.active DESC,b.title`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bank{}
	for rows.Next() {
		var x Bank
		var subject sql.NullInt64
		if err := rows.Scan(&x.ID, &x.Code, &x.Title, &subject, &x.OwnerUserID, &x.OwnerName, &x.QuestionCount, &x.Active); err != nil {
			return nil, err
		}
		if subject.Valid {
			x.SubjectID = &subject.Int64
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Service) CopyBank(ctx context.Context, actor int64, role string, bankID int64, in BankInput) (Bank, error) {
	if err := ensureActorRole(ctx, s.db, actor, role, "admin", "teacher"); err != nil {
		return Bank{}, err
	}
	items, err := s.ListQuestions(ctx, actor, role, bankID)
	if err != nil {
		return Bank{}, err
	}
	var code, title string
	var sid sql.NullInt64
	if err = s.db.QueryRowContext(ctx, "SELECT code,title,subject_id FROM question_banks WHERE id=? AND active=1", bankID).Scan(&code, &title, &sid); err != nil {
		return Bank{}, fmt.Errorf("bank soal tidak ditemukan atau bukan milik Anda")
	}
	in.OwnerUserID = actor
	if in.SubjectID == nil && sid.Valid {
		v := sid.Int64
		in.SubjectID = &v
	}
	if strings.TrimSpace(in.Code) == "" {
		in.Code = code + "-CP"
	}
	if strings.TrimSpace(in.Title) == "" {
		in.Title = title + " (salinan)"
	}
	created, err := s.CreateBank(ctx, actor, in)
	if err != nil {
		return Bank{}, err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	for _, q := range items {
		opts := make([]OptionInput, len(q.Options))
		for i, o := range q.Options {
			opts[i] = OptionInput(o)
		}
		if err = s.AddQuestion(ctx, actor, role, created.ID, QuestionInput{Kind: q.Kind, Prompt: q.Prompt, Weight: q.Weight, Options: opts}); err != nil {
			return Bank{}, err
		}
		// Resolve the newly inserted question by bank+position — do not pair by list index.
		var newID int64
		if err = s.db.QueryRowContext(ctx, `SELECT id FROM questions WHERE bank_id=? ORDER BY position DESC, id DESC LIMIT 1`, created.ID).Scan(&newID); err != nil {
			return Bank{}, err
		}
		// SQLite runs with a single connection: read every media row first, close the cursor, then insert.
		type mediaCopy struct {
			kind, mime, sha, path string
			size                  int64
		}
		var media []mediaCopy
		mediaRows, qerr := s.db.QueryContext(ctx, `SELECT kind,mime,byte_size,sha256,relative_path FROM question_media WHERE question_id=? AND option_id IS NULL ORDER BY id`, q.ID)
		if qerr != nil {
			return Bank{}, qerr
		}
		for mediaRows.Next() {
			var m mediaCopy
			if err = mediaRows.Scan(&m.kind, &m.mime, &m.size, &m.sha, &m.path); err != nil {
				mediaRows.Close()
				return Bank{}, err
			}
			media = append(media, m)
		}
		if err = mediaRows.Err(); err != nil {
			mediaRows.Close()
			return Bank{}, err
		}
		mediaRows.Close()
		for _, m := range media {
			if _, err = s.db.ExecContext(ctx, `INSERT INTO question_media(question_id,kind,mime,byte_size,sha256,relative_path,created_at) VALUES(?,?,?,?,?,?,?)`,
				newID, m.kind, m.mime, m.size, m.sha, m.path, now); err != nil {
				return Bank{}, err
			}
		}
	}
	_, _ = s.db.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'bank.copy','question_bank',?,?)", actor, fmt.Sprint(created.ID), now)
	return created, nil
}

func (s *Service) SetBankActive(ctx context.Context, actor int64, role string, bankID int64, active bool) error {
	if err := ensureActorRole(ctx, s.db, actor, role, "admin", "teacher"); err != nil {
		return err
	}
	var owner int64
	if err := s.db.QueryRowContext(ctx, "SELECT owner_user_id FROM question_banks WHERE id=?", bankID).Scan(&owner); err != nil || (role == "teacher" && owner != actor) || (role != "admin" && role != "teacher") {
		return fmt.Errorf("bank soal tidak ditemukan atau bukan milik Anda")
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.ExecContext(ctx, "UPDATE question_banks SET active=?,updated_at=? WHERE id=?", active, now, bankID)
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count != 1 {
		return fmt.Errorf("bank soal tidak ditemukan")
	}
	action := "bank.archive"
	if active {
		action = "bank.restore"
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,?,?,?,?)", actor, action, "question_bank", fmt.Sprint(bankID), now)
	return err
}
