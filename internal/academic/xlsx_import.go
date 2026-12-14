package academic

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"

	"ocbt/internal/safezip"
)

type StudentImportPreview struct {
	StudentNumber   string `json:"studentNumber"`
	DisplayName     string `json:"displayName"`
	Username        string `json:"username"`
	Password        string `json:"password"`
	ClassID         *int64 `json:"classId"`
	RoomID          *int64 `json:"roomId"`
	SchoolSessionID *int64 `json:"schoolSessionId"`
	Religion        string `json:"religion"`
	Error           string `json:"error,omitempty"`
}

// PreviewStudentsXLSX parses the first sheet using the same headers as the CSV template.
func (s *Service) PreviewStudentsXLSX(ctx context.Context, actor int64, r io.Reader) ([]StudentImportPreview, error) {
	if err := requireAdmin(ctx, s.db, actor); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(r, 12<<20))
	if err != nil {
		return nil, fmt.Errorf("gagal membaca berkas Excel")
	}
	if _, err = safezip.ValidateBytes(data); err != nil {
		return nil, fmt.Errorf("Excel tidak aman: %w", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: safezip.MaxTotalBytes, UnzipXMLSizeLimit: safezip.MaxXMLReadBytes})
	if err != nil {
		return nil, fmt.Errorf("Excel tidak valid: %w", err)
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("Excel tidak memiliki sheet")
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("sheet Excel kosong atau tidak dapat dibaca")
	}
	header := map[string]int{}
	start := 0
	joined := strings.ToLower(strings.Join(rows[0], ","))
	if strings.Contains(joined, "nis") || strings.Contains(joined, "nama") || strings.Contains(joined, "username") {
		for i, h := range rows[0] {
			header[strings.ToLower(strings.TrimSpace(h))] = i
		}
		start = 1
	} else {
		header = map[string]int{"nis": 0, "nama": 1, "username": 2, "password": 3, "kelas": 4, "ruang": 5, "sesi": 6, "agama": 7}
	}
	get := func(row []string, keys ...string) string {
		for _, k := range keys {
			if idx, ok := header[k]; ok && idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
		}
		return ""
	}
	out := []StudentImportPreview{}
	for i := start; i < len(rows); i++ {
		row := rows[i]
		item := StudentImportPreview{
			StudentNumber: get(row, "nis", "studentnumber"),
			DisplayName:   get(row, "nama", "displayname", "name"),
			Username:      strings.ToLower(get(row, "username")),
			Password:      get(row, "password"),
			Religion:      get(row, "agama", "religion"),
		}
		classText := get(row, "kelas", "class")
		roomText := get(row, "ruang", "room")
		sessionText := get(row, "sesi", "session", "schoolsession")
		if item.StudentNumber == "" || item.DisplayName == "" || len(item.Username) < 3 || len(item.Password) < 8 {
			item.Error = "Kolom wajib tidak valid"
		}
		if item.Error == "" && classText != "" {
			id, lookupErr := s.lookupMasterID(ctx, "class", classText)
			if lookupErr != nil {
				item.Error = "Kelas tidak ditemukan"
			} else {
				item.ClassID = &id
			}
		}
		if item.Error == "" && roomText != "" {
			id, lookupErr := s.lookupMasterID(ctx, "room", roomText)
			if lookupErr != nil {
				item.Error = "Ruang tidak ditemukan"
			} else {
				item.RoomID = &id
			}
		}
		if item.Error == "" && sessionText != "" {
			id, lookupErr := s.lookupMasterID(ctx, "school-session", sessionText)
			if lookupErr != nil {
				item.Error = "Sesi tidak ditemukan"
			} else {
				item.SchoolSessionID = &id
			}
		}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tidak ada baris peserta pada Excel")
	}
	return out, nil
}

func (s *Service) lookupMasterID(ctx context.Context, kind, text string) (int64, error) {
	text = strings.TrimSpace(text)
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM master_data WHERE kind=? AND active=1 AND (LOWER(code)=LOWER(?) OR LOWER(name)=LOWER(?)) LIMIT 1`, kind, text, text).Scan(&id)
	return id, err
}
