package importer

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"
	"time"
)

const (
	errBeeUnsupported = "impor Bee belum didukung; ekspor ke format Candy CSV"
)

type QuestionPreview struct {
	Kind    string   `json:"kind"`
	Prompt  string   `json:"prompt"`
	Weight  float64  `json:"weight"`
	Options []Option `json:"options,omitempty"`
	Key     string   `json:"key,omitempty"`
	Error   string   `json:"error,omitempty"`
}

type Option struct {
	Label   string `json:"label"`
	Content string `json:"content"`
	Correct bool   `json:"correct"`
}

// PreviewCandyCSV reads a Candy-like CSV: soal,jenis,pilA,pilB,pilC,pilD,pilE,jawaban
func PreviewCandyCSV(r io.Reader) ([]QuestionPreview, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("CSV tidak valid")
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("CSV kosong")
	}
	start := 0
	header := map[string]int{}
	if looksLikeHeader(rows[0]) {
		for i, h := range rows[0] {
			header[strings.ToLower(strings.TrimSpace(h))] = i
		}
		start = 1
	} else {
		header = map[string]int{"soal": 0, "jenis": 1, "pila": 2, "pilb": 3, "pilc": 4, "pild": 5, "pile": 6, "jawaban": 7}
	}
	out := []QuestionPreview{}
	for i := start; i < len(rows); i++ {
		row := rows[i]
		get := func(keys ...string) string {
			for _, k := range keys {
				if idx, ok := header[k]; ok && idx < len(row) {
					return strings.TrimSpace(row[idx])
				}
			}
			return ""
		}
		preview := QuestionPreview{Prompt: get("soal", "pertanyaan", "question"), Weight: 1}
		jenis := strings.ToLower(get("jenis", "tipe", "type"))
		if jenis == "2" || jenis == "esai" || jenis == "essay" {
			preview.Kind = "essay"
		} else {
			preview.Kind = "multiple-choice"
			key := strings.ToUpper(get("jawaban", "kunci", "key"))
			preview.Key = key
			for _, label := range []string{"A", "B", "C", "D", "E"} {
				content := get("pil"+strings.ToLower(label), "opsi"+strings.ToLower(label))
				if content == "" {
					continue
				}
				preview.Options = append(preview.Options, Option{Label: label, Content: content, Correct: label == key})
			}
			if len(preview.Options) < 3 {
				preview.Error = "pilihan ganda membutuhkan minimal 3 opsi"
			}
			if key == "" {
				preview.Error = "kunci jawaban wajib"
			}
		}
		if preview.Prompt == "" {
			preview.Error = "teks soal kosong"
		}
		out = append(out, preview)
	}
	return out, nil
}

func looksLikeHeader(row []string) bool {
	joined := strings.ToLower(strings.Join(row, ","))
	return strings.Contains(joined, "soal") || strings.Contains(joined, "jawaban")
}

// CommitPreview persists preview rows (Candy/Excel/DOCX) into a bank.
// Alias CommitCandy kept for existing callers/tests.
func CommitCandy(ctx context.Context, db *sql.DB, actor, bankID int64, items []QuestionPreview) (int, error) {
	return CommitPreview(ctx, db, actor, bankID, items)
}

func CommitPreview(ctx context.Context, db *sql.DB, actor, bankID int64, items []QuestionPreview) (int, error) {
	if len(items) > MaxCommitItems {
		return 0, fmt.Errorf("terlalu banyak soal dalam satu impor (maksimum %d)", MaxCommitItems)
	}
	var owner int64
	var role string
	if err := db.QueryRowContext(ctx, "SELECT u.role,b.owner_user_id FROM users u JOIN question_banks b ON b.id=? WHERE u.id=? AND u.active=1 AND b.active=1", bankID, actor).Scan(&role, &owner); err != nil || (role != "admin" && role != "teacher") || (role == "teacher" && owner != actor) {
		return 0, fmt.Errorf("bank soal tidak ditemukan atau bukan milik Anda")
	}
	// The client sends preview rows back, so never trust them: validate every
	// row that would be written before opening the transaction.
	for i := range items {
		if items[i].Error != "" || strings.TrimSpace(items[i].Prompt) == "" {
			continue
		}
		items[i].Prompt = strings.TrimSpace(items[i].Prompt)
		if err := validateCommitItem(items[i]); err != nil {
			return 0, fmt.Errorf("baris %d: %w", i+1, err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var maxPos int
	_ = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(position),0) FROM questions WHERE bank_id=?", bankID).Scan(&maxPos)
	imported := 0
	for _, item := range items {
		if item.Error != "" || strings.TrimSpace(item.Prompt) == "" {
			continue
		}
		maxPos++
		res, err := tx.ExecContext(ctx, "INSERT INTO questions(bank_id,kind,prompt,weight,position,created_at,updated_at) VALUES(?,?,?,?,?,?,?)", bankID, item.Kind, item.Prompt, item.Weight, maxPos, now, now)
		if err != nil {
			return 0, err
		}
		qid, _ := res.LastInsertId()
		if item.Kind == "multiple-choice" {
			for i, opt := range item.Options {
				correct := 0
				if opt.Correct {
					correct = 1
				}
				if _, err = tx.ExecContext(ctx, "INSERT INTO question_options(question_id,label,content,correct,position) VALUES(?,?,?,?,?)", qid, strings.ToUpper(strings.TrimSpace(opt.Label)), strings.TrimSpace(opt.Content), correct, i+1); err != nil {
					return 0, err
				}
			}
		}
		imported++
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return imported, nil
}

// MaxCommitItems bounds a single commit request.
const MaxCommitItems = 2000

func validateCommitItem(item QuestionPreview) error {
	if len([]rune(item.Prompt)) < 3 || len([]rune(item.Prompt)) > 20000 {
		return fmt.Errorf("panjang soal tidak valid")
	}
	if item.Weight <= 0 || item.Weight > 1000 || math.IsNaN(item.Weight) || math.IsInf(item.Weight, 0) {
		return fmt.Errorf("bobot soal tidak valid")
	}
	switch item.Kind {
	case "essay":
		if len(item.Options) > 0 {
			return fmt.Errorf("soal esai tidak memiliki opsi")
		}
	case "multiple-choice":
		if len(item.Options) < 3 || len(item.Options) > 5 {
			return fmt.Errorf("pilihan ganda memerlukan 3–5 opsi")
		}
		correct := 0
		labels := map[string]bool{}
		for _, opt := range item.Options {
			label := strings.ToUpper(strings.TrimSpace(opt.Label))
			if label < "A" || label > "E" || len(label) != 1 || labels[label] {
				return fmt.Errorf("label opsi harus unik dan berada pada A–E")
			}
			labels[label] = true
			if strings.TrimSpace(opt.Content) == "" || len([]rune(opt.Content)) > 5000 {
				return fmt.Errorf("isi opsi tidak valid")
			}
			if opt.Correct {
				correct++
			}
		}
		if correct != 1 {
			return fmt.Errorf("pilihan ganda memerlukan tepat satu kunci")
		}
	default:
		return fmt.Errorf("jenis soal tidak dikenal")
	}
	return nil
}

// DetectImportFormat sniffs filename/extension and a short magic prefix.
// Used so Bee/DOCX uploads are not mis-reported as invalid Candy CSV.
func DetectImportFormat(filename string, head []byte) string {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	switch ext {
	case ".docx", ".doc":
		return "docx"
	case ".xlsx", ".xlsm":
		return "excel"
	case ".bee":
		return "bee"
	case ".csv", ".txt":
		lower := strings.ToLower(string(head))
		if strings.Contains(lower, "bee") && (strings.Contains(lower, "[soal]") || strings.Contains(lower, "beeformat") || strings.HasPrefix(strings.TrimSpace(lower), "bee")) {
			return "bee"
		}
		return "candy"
	}
	if len(head) >= 4 && head[0] == 'P' && head[1] == 'K' && head[2] == 3 && head[3] == 4 {
		// XLSX and DOCX share ZIP magic; prefer extension when present.
		if ext == ".xlsx" || ext == ".xlsm" {
			return "excel"
		}
		return "docx"
	}
	lower := strings.ToLower(string(head))
	if strings.Contains(lower, "beeformat") || strings.HasPrefix(strings.TrimSpace(lower), "bee;") {
		return "bee"
	}
	return "unknown"
}

// PreviewBeeCSV returns an explicit unsupported error (no silent Candy fallback).
func PreviewBeeCSV(r io.Reader) ([]QuestionPreview, error) {
	head, _ := io.ReadAll(io.LimitReader(r, 512))
	_ = head
	return nil, fmt.Errorf("%s", errBeeUnsupported)
}
