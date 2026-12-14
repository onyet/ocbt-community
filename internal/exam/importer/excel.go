package importer

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"

	"ocbt/internal/safezip"
)

// PreviewExcel reads the first sheet of an XLSX with Candy-equivalent columns.
func PreviewExcel(r io.Reader) ([]QuestionPreview, error) {
	data, err := io.ReadAll(io.LimitReader(r, 12<<20))
	if err != nil {
		return nil, fmt.Errorf("gagal membaca berkas Excel")
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("berkas Excel kosong")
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
	if err != nil {
		return nil, fmt.Errorf("gagal membaca sheet Excel")
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("sheet Excel kosong")
	}
	return previewFromTable(rows)
}

func previewFromTable(rows [][]string) ([]QuestionPreview, error) {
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
	if len(out) == 0 {
		return nil, fmt.Errorf("tidak ada baris soal pada Excel")
	}
	return out, nil
}
