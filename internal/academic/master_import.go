package academic

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"

	"ocbt/internal/safezip"
)

// MaxMasterImportRows bounds one import so a preview/commit stays a single small request.
const MaxMasterImportRows = 2000

// Status values of a master import preview row.
const (
	MasterRowNew    = "new"
	MasterRowExists = "exists"
	MasterRowError  = "error"
)

type MasterImportRow struct {
	Row      int    `json:"row"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	ParentID *int64 `json:"parentId,omitempty"`
	Status   string `json:"status"`
	Error    string `json:"error,omitempty"`
}

type MasterImportResult struct {
	Imported int           `json:"imported"`
	Skipped  int           `json:"skipped"`
	Errors   []ImportError `json:"errors"`
}

// PreviewMasters reads a CSV (comma or semicolon) or XLSX file with the columns
// kode, nama and, for classes, an optional tingkat/induk (level code or name).
// Nothing is written; every row is classified new, exists (already in the
// database or repeated earlier in the file) or error.
func (s *Service) PreviewMasters(ctx context.Context, actor int64, kind string, r io.Reader) ([]MasterImportRow, error) {
	if err := validKind(kind); err != nil {
		return nil, err
	}
	if err := requireAdmin(ctx, s.db, actor); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(r, 6<<20))
	if err != nil {
		return nil, fmt.Errorf("gagal membaca berkas impor")
	}
	records, lines, err := readMasterRecords(data)
	if err != nil {
		return nil, err
	}
	start := 0
	col := map[string]int{"kode": 0, "nama": 1, "induk": 2}
	if len(records) > 0 && looksLikeMasterHeader(records[0]) {
		col = map[string]int{"kode": -1, "nama": -1, "induk": -1}
		for i, h := range records[0] {
			switch strings.ToLower(strings.TrimSpace(h)) {
			case "kode", "code":
				col["kode"] = i
			case "nama", "name":
				col["nama"] = i
			case "induk", "parent", "tingkat", "level":
				col["induk"] = i
			}
		}
		if col["kode"] < 0 || col["nama"] < 0 {
			return nil, fmt.Errorf("header wajib memuat kolom kode dan nama")
		}
		start = 1
	}
	cell := func(row []string, name string) string {
		if idx := col[name]; idx >= 0 && idx < len(row) {
			return strings.TrimSpace(row[idx])
		}
		return ""
	}
	if len(records)-start > MaxMasterImportRows {
		return nil, fmt.Errorf("maksimal %d baris per impor", MaxMasterImportRows)
	}
	out := []MasterImportRow{}
	seen := map[string]bool{}
	for i := start; i < len(records); i++ {
		row := records[i]
		if blankRecord(row) {
			continue
		}
		item := MasterImportRow{Row: lines[i], Code: cell(row, "kode"), Name: cell(row, "nama")}
		in := MasterInput{Code: item.Code, Name: item.Name}
		if err := validateMaster(&in); err != nil {
			item.Status, item.Error = MasterRowError, err.Error()
			out = append(out, item)
			continue
		}
		item.Code, item.Name = in.Code, in.Name
		if parent := cell(row, "induk"); parent != "" {
			if kind != "class" {
				item.Status, item.Error = MasterRowError, "induk hanya didukung untuk kelas"
				out = append(out, item)
				continue
			}
			id, lookupErr := s.lookupMasterID(ctx, "level", parent)
			if lookupErr != nil {
				item.Status, item.Error = MasterRowError, "tingkat tidak ditemukan"
				out = append(out, item)
				continue
			}
			item.ParentID = &id
		}
		exists, err := s.masterCodeExists(ctx, kind, item.Code)
		if err != nil {
			return nil, err
		}
		switch {
		case seen[item.Code]:
			item.Status, item.Error = MasterRowError, "kode dobel di berkas"
		case exists:
			item.Status = MasterRowExists
		default:
			item.Status = MasterRowNew
		}
		seen[item.Code] = true
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tidak ada baris data pada berkas")
	}
	return out, nil
}

// ImportMasters creates the rows that do not exist yet. Existing codes are
// skipped (re-running the same import is harmless); invalid rows are reported
// per row and never abort the rest.
func (s *Service) ImportMasters(ctx context.Context, actor int64, kind string, rows []MasterInput) (MasterImportResult, error) {
	result := MasterImportResult{Errors: []ImportError{}}
	if err := validKind(kind); err != nil {
		return result, err
	}
	if err := requireAdmin(ctx, s.db, actor); err != nil {
		return result, err
	}
	if len(rows) == 0 || len(rows) > MaxMasterImportRows {
		return result, fmt.Errorf("impor harus berisi 1–%d baris", MaxMasterImportRows)
	}
	for i, in := range rows {
		if err := validateMaster(&in); err != nil {
			result.Errors = append(result.Errors, ImportError{Row: i + 1, Error: err.Error()})
			continue
		}
		exists, err := s.masterCodeExists(ctx, kind, in.Code)
		if err != nil {
			return result, err
		}
		if exists {
			result.Skipped++
			continue
		}
		if _, err = s.CreateMaster(ctx, actor, kind, in); err != nil {
			result.Errors = append(result.Errors, ImportError{Row: i + 1, Error: err.Error()})
			continue
		}
		result.Imported++
	}
	return result, nil
}

func (s *Service) masterCodeExists(ctx context.Context, kind, code string) (bool, error) {
	query, args := "SELECT 1 FROM master_data WHERE kind=? AND code=?", []any{kind, code}
	if kind == "religion" {
		query, args = "SELECT 1 FROM religion_masters WHERE code=?", []any{code}
	}
	var one int
	err := s.db.QueryRowContext(ctx, query, args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func looksLikeMasterHeader(row []string) bool {
	for _, h := range row {
		switch strings.ToLower(strings.TrimSpace(h)) {
		case "kode", "code", "nama", "name":
			return true
		}
	}
	return false
}

func blankRecord(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// readMasterRecords returns the records and the 1-based source line of each one.
func readMasterRecords(data []byte) ([][]string, []int, error) {
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		if _, err := safezip.ValidateBytes(data); err != nil {
			return nil, nil, fmt.Errorf("Excel tidak aman: %w", err)
		}
		f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: safezip.MaxTotalBytes, UnzipXMLSizeLimit: safezip.MaxXMLReadBytes})
		if err != nil {
			return nil, nil, fmt.Errorf("Excel tidak valid: %w", err)
		}
		defer f.Close()
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return nil, nil, fmt.Errorf("Excel tidak memiliki sheet")
		}
		rows, err := f.GetRows(sheets[0])
		if err != nil || len(rows) == 0 {
			return nil, nil, fmt.Errorf("sheet Excel kosong atau tidak dapat dibaca")
		}
		lines := make([]int, len(rows))
		for i := range rows {
			lines[i] = i + 1
		}
		return rows, lines, nil
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	if first, _, _ := strings.Cut(text, "\n"); strings.Count(first, ";") > strings.Count(first, ",") {
		r.Comma = ';'
	}
	var rows [][]string
	var lines []int
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("CSV tidak valid: %w", err)
		}
		line, _ := r.FieldPos(0)
		rows, lines = append(rows, record), append(lines, line)
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("berkas kosong")
	}
	return rows, lines, nil
}
