package migrator

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
)

type Report struct {
	Students   int      `json:"students"`
	Staff      int      `json:"staff"`
	Masters    int      `json:"masters"`
	Banks      int      `json:"banks"`
	Questions  int      `json:"questions"`
	MediaFiles int      `json:"mediaFiles"`
	Exams      int      `json:"exams"`
	Attempts   int      `json:"attempts"`
	Scores     int      `json:"scores"`
	Warnings   []string `json:"warnings"`
	Errors     []string `json:"errors"`
}

var (
	reCreate = regexp.MustCompile(`(?i)^\s*CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?[` + "`" + `"]?(\w+)[` + "`" + `"]?`)
)

func mapLegacyTable(name string) string {
	switch strings.ToLower(name) {
	case "siswa", "students":
		return "students"
	case "pengawas", "staff":
		return "staff"
	case "kelas", "ruang", "sesi", "level", "jenis", "jurusan", "pk", "agama":
		return "masters"
	case "mapel", "question_banks", "bank_soal":
		return "banks"
	case "soal", "questions":
		return "questions"
	case "file_pendukung":
		return "mediaFiles"
	case "ujian", "exams", "jadwal":
		return "exams"
	case "nilai":
		return "attempts"
	case "setting", "pengaturan":
		return "settings"
	default:
		return ""
	}
}

// DryRun parses a synthetic/legacy SQL dump and counts INSERT rows for mapped entities.
func DryRun(path string) (Report, error) {
	report := Report{Warnings: []string{}, Errors: []string{}}
	tables, err := parseInsertDump(path)
	if err != nil {
		return report, err
	}
	for table, rows := range tables {
		count := len(rows)
		switch mapLegacyTable(table) {
		case "students":
			report.Students += count
		case "staff":
			report.Staff += count
		case "masters":
			report.Masters += count
		case "banks":
			report.Banks += count
		case "questions":
			report.Questions += count
		case "mediaFiles":
			report.MediaFiles += count
		case "exams":
			report.Exams += count
		case "attempts":
			report.Attempts += count
			report.Scores += count
		case "settings":
			report.Warnings = append(report.Warnings, "setting legacy akan dipetakan ke profil sekolah bila ada")
		}
	}
	// Still scan for unknown CREATE markers.
	f, err := os.Open(path)
	if err != nil {
		return report, fmt.Errorf("berkas migrasi tidak dapat dibuka")
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		if m := reCreate.FindStringSubmatch(scanner.Text()); len(m) == 2 {
			if strings.Contains(strings.ToLower(m[1]), "unknown") {
				report.Errors = append(report.Errors, fmt.Sprintf("baris %d: tabel tidak dikenali: %s", lineNo, m[1]))
			}
		}
	}
	if err = scanner.Err(); err != nil {
		report.Errors = append(report.Errors, "gagal membaca berkas: "+err.Error())
	}
	return report, nil
}
