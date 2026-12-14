package media

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	MaxImageBytes = 2 << 20
	MaxAudioBytes = 5 << 20
)

var allowedMIME = map[string]string{
	"image/jpeg":  "image",
	"image/png":   "image",
	"image/gif":   "image",
	"image/webp":  "image",
	"audio/mpeg":  "audio",
	"audio/mp3":   "audio",
	"audio/ogg":   "audio",
	"audio/wav":   "audio",
	"audio/wave":  "audio",
	"audio/x-wav": "audio",
}

type Service struct {
	db      *sql.DB
	dataDir string
}

func New(db *sql.DB, dataDir string) *Service {
	return &Service{db: db, dataDir: dataDir}
}

type Ref struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
	Mime string `json:"mime"`
}

type Record struct {
	ID           int64  `json:"id"`
	QuestionID   *int64 `json:"questionId,omitempty"`
	OptionID     *int64 `json:"optionId,omitempty"`
	Kind         string `json:"kind"`
	Mime         string `json:"mime"`
	ByteSize     int64  `json:"byteSize"`
	SHA256       string `json:"sha256"`
	RelativePath string `json:"relativePath"`
	CreatedAt    string `json:"createdAt"`
}

func detectKindAndMIME(filename string, sample []byte) (kind, mimeType string, err error) {
	mimeType = http.DetectContentType(sample)
	if mimeType == "application/octet-stream" || strings.HasPrefix(mimeType, "text/") {
		ext := strings.ToLower(filepath.Ext(filename))
		if mapped := mime.TypeByExtension(ext); mapped != "" {
			mimeType = mapped
		}
	}
	mimeType = strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	if mimeType == "audio/mp3" {
		mimeType = "audio/mpeg"
	}
	kind, ok := allowedMIME[mimeType]
	if !ok {
		return "", "", fmt.Errorf("jenis file tidak diizinkan")
	}
	return kind, mimeType, nil
}

func (s *Service) Upload(ctx context.Context, actor int64, role string, bankID, questionID int64, optionID *int64, filename string, r io.Reader) (Record, error) {
	if err := s.ensureBankAccess(ctx, actor, role, bankID, questionID, optionID); err != nil {
		return Record{}, err
	}
	limited := io.LimitReader(r, MaxAudioBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return Record{}, fmt.Errorf("gagal membaca berkas media")
	}
	kind, mimeType, err := detectKindAndMIME(filename, data)
	if err != nil {
		return Record{}, err
	}
	max := int64(MaxImageBytes)
	if kind == "audio" {
		max = MaxAudioBytes
	}
	if int64(len(data)) > max {
		return Record{}, fmt.Errorf("ukuran berkas melebihi batas %d byte", max)
	}
	if int64(len(data)) == 0 {
		return Record{}, fmt.Errorf("berkas media kosong")
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	now := time.Now().UTC().Format(time.RFC3339Nano)
	rel := filepath.ToSlash(filepath.Join("media", fmt.Sprintf("%s_%d%s", digest[:16], time.Now().UnixNano(), extForMIME(mimeType))))
	abs := filepath.Join(s.dataDir, rel)
	if err = os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
		return Record{}, err
	}
	if err = os.WriteFile(abs, data, 0600); err != nil {
		return Record{}, fmt.Errorf("gagal menyimpan berkas media")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		_ = os.Remove(abs)
		return Record{}, err
	}
	defer tx.Rollback()
	var result sql.Result
	if optionID != nil {
		result, err = tx.ExecContext(ctx, `INSERT INTO question_media(question_id,option_id,kind,mime,byte_size,sha256,relative_path,created_at) VALUES(NULL,?,?,?,?,?,?,?)`, *optionID, kind, mimeType, len(data), digest, rel, now)
	} else {
		result, err = tx.ExecContext(ctx, `INSERT INTO question_media(question_id,option_id,kind,mime,byte_size,sha256,relative_path,created_at) VALUES(?,NULL,?,?,?,?,?,?)`, questionID, kind, mimeType, len(data), digest, rel, now)
	}
	if err != nil {
		_ = os.Remove(abs)
		return Record{}, err
	}
	id, _ := result.LastInsertId()
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,?,?,?,?)`, actor, "media.upload", "question_media", fmt.Sprint(id), now); err != nil {
		_ = os.Remove(abs)
		return Record{}, err
	}
	if err = tx.Commit(); err != nil {
		_ = os.Remove(abs)
		return Record{}, err
	}
	rec := Record{ID: id, Kind: kind, Mime: mimeType, ByteSize: int64(len(data)), SHA256: digest, RelativePath: rel, CreatedAt: now}
	if optionID != nil {
		rec.OptionID = optionID
	} else {
		rec.QuestionID = &questionID
	}
	return rec, nil
}

func extForMIME(m string) string {
	switch m {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "audio/mpeg":
		return ".mp3"
	case "audio/ogg":
		return ".ogg"
	case "audio/wav", "audio/wave", "audio/x-wav":
		return ".wav"
	default:
		return ".bin"
	}
}

func (s *Service) ensureBankAccess(ctx context.Context, actor int64, role string, bankID, questionID int64, optionID *int64) error {
	var owner int64
	var qBank int64
	if err := s.db.QueryRowContext(ctx, `SELECT b.owner_user_id,q.bank_id FROM questions q JOIN question_banks b ON b.id=q.bank_id WHERE q.id=? AND b.active=1`, questionID).Scan(&owner, &qBank); err != nil {
		return fmt.Errorf("soal tidak ditemukan")
	}
	if qBank != bankID {
		return fmt.Errorf("soal tidak termasuk bank ini")
	}
	if role != "admin" && (role != "teacher" || owner != actor) {
		return fmt.Errorf("tidak memiliki akses ke bank soal ini")
	}
	if optionID != nil {
		var optQuestion int64
		if err := s.db.QueryRowContext(ctx, `SELECT question_id FROM question_options WHERE id=?`, *optionID).Scan(&optQuestion); err != nil || optQuestion != questionID {
			return fmt.Errorf("opsi soal tidak valid")
		}
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, actor int64, role string, mediaID int64) error {
	var rel string
	var owner int64
	err := s.db.QueryRowContext(ctx, `SELECT m.relative_path,b.owner_user_id FROM question_media m
		LEFT JOIN questions q ON q.id=m.question_id
		LEFT JOIN question_options o ON o.id=m.option_id
		LEFT JOIN questions q2 ON q2.id=o.question_id
		JOIN question_banks b ON b.id=COALESCE(q.bank_id,q2.bank_id)
		WHERE m.id=?`, mediaID).Scan(&rel, &owner)
	if err != nil {
		return fmt.Errorf("media tidak ditemukan")
	}
	if role != "admin" && (role != "teacher" || owner != actor) {
		return fmt.Errorf("tidak memiliki akses untuk menghapus media ini")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `DELETE FROM question_media WHERE id=?`, mediaID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,?,?,?,?)`, actor, "media.delete", "question_media", fmt.Sprint(mediaID), now); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(s.dataDir, rel))
	return nil
}

func (s *Service) Open(ctx context.Context, actorID int64, role string, mediaID int64) (Record, *os.File, error) {
	var rec Record
	var questionID, optionID sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT id,question_id,option_id,kind,mime,byte_size,sha256,relative_path,created_at FROM question_media WHERE id=?`, mediaID).
		Scan(&rec.ID, &questionID, &optionID, &rec.Kind, &rec.Mime, &rec.ByteSize, &rec.SHA256, &rec.RelativePath, &rec.CreatedAt)
	if err != nil {
		return Record{}, nil, fmt.Errorf("media tidak ditemukan")
	}
	if questionID.Valid {
		rec.QuestionID = &questionID.Int64
	}
	if optionID.Valid {
		rec.OptionID = &optionID.Int64
	}
	allowed, err := s.canAccess(ctx, actorID, role, mediaID)
	if err != nil {
		return Record{}, nil, err
	}
	if !allowed {
		return Record{}, nil, fmt.Errorf("akses media ditolak")
	}
	f, err := os.Open(filepath.Join(s.dataDir, rec.RelativePath))
	if err != nil {
		return Record{}, nil, fmt.Errorf("berkas media tidak tersedia")
	}
	return rec, f, nil
}

func (s *Service) canAccess(ctx context.Context, actorID int64, role string, mediaID int64) (bool, error) {
	if role == "admin" {
		return true, nil
	}
	if role == "teacher" {
		var owner int64
		err := s.db.QueryRowContext(ctx, `SELECT b.owner_user_id FROM question_media m
			LEFT JOIN questions q ON q.id=m.question_id
			LEFT JOIN question_options o ON o.id=m.option_id
			LEFT JOIN questions q2 ON q2.id=o.question_id
			JOIN question_banks b ON b.id=COALESCE(q.bank_id,q2.bank_id)
			WHERE m.id=?`, mediaID).Scan(&owner)
		if err != nil {
			return false, fmt.Errorf("media tidak ditemukan")
		}
		return owner == actorID, nil
	}
	if role == "student" {
		rows, err := s.db.QueryContext(ctx, `SELECT snapshot_json FROM exam_attempts WHERE user_id=?`, actorID)
		if err != nil {
			return false, err
		}
		defer rows.Close()
		for rows.Next() {
			var snapshot string
			if err := rows.Scan(&snapshot); err != nil {
				return false, err
			}
			if snapshotReferencesMedia(snapshot, mediaID) {
				return true, nil
			}
		}
		return false, rows.Err()
	}
	return false, nil
}

func snapshotReferencesMedia(snapshot string, mediaID int64) bool {
	var questions []struct {
		Media   []Ref `json:"media"`
		Options []struct {
			Media []Ref `json:"media"`
		} `json:"options"`
	}
	if err := json.Unmarshal([]byte(snapshot), &questions); err != nil {
		return false
	}
	for _, q := range questions {
		for _, m := range q.Media {
			if m.ID == mediaID {
				return true
			}
		}
		for _, opt := range q.Options {
			for _, m := range opt.Media {
				if m.ID == mediaID {
					return true
				}
			}
		}
	}
	return false
}

func (s *Service) ListForQuestion(ctx context.Context, questionID int64) ([]Ref, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,kind,mime FROM question_media WHERE question_id=? ORDER BY id`, questionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Ref{}
	for rows.Next() {
		var item Ref
		if err := rows.Scan(&item.ID, &item.Kind, &item.Mime); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Service) ListForOption(ctx context.Context, optionID int64) ([]Ref, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,kind,mime FROM question_media WHERE option_id=? ORDER BY id`, optionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Ref{}
	for rows.Next() {
		var item Ref
		if err := rows.Scan(&item.ID, &item.Kind, &item.Mime); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// MapByQuestionIDs returns media refs keyed by question id for snapshot building.
func (s *Service) MapByQuestionIDs(ctx context.Context, questionIDs []int64) (map[int64][]Ref, error) {
	out := map[int64][]Ref{}
	if len(questionIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(questionIDs))
	placeholders := make([]string, len(questionIDs))
	for i, id := range questionIDs {
		args[i] = id
		placeholders[i] = "?"
	}
	query := `SELECT question_id,id,kind,mime FROM question_media WHERE question_id IN (` + strings.Join(placeholders, ",") + `) ORDER BY id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var qid int64
		var item Ref
		if err := rows.Scan(&qid, &item.ID, &item.Kind, &item.Mime); err != nil {
			return nil, err
		}
		out[qid] = append(out[qid], item)
	}
	return out, rows.Err()
}
