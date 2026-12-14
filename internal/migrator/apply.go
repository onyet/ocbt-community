package migrator

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type ApplyOptions struct {
	Path           string
	DataDir        string
	LegacyMediaDir string
}

type ApplyResult struct {
	Imported    int            `json:"imported"`
	Skipped     int            `json:"skipped"`
	Errors      int            `json:"errors"`
	Details     []string       `json:"details"`
	Warnings    []string       `json:"warnings"`
	MediaFailed []string       `json:"mediaFailed,omitempty"`
	Expected    map[string]int `json:"expected,omitempty"`
	Reconciled  map[string]int `json:"reconciled,omitempty"`
}

type tableRow map[string]string

// Apply imports a legacy SQL dump into an existing Community database (idempotent).
func Apply(ctx context.Context, db *sql.DB, opts ApplyOptions) (ApplyResult, error) {
	result := ApplyResult{
		Details:     []string{},
		Warnings:    []string{},
		MediaFailed: []string{},
		Expected:    map[string]int{},
		Reconciled:  map[string]int{},
	}
	if strings.TrimSpace(opts.Path) == "" {
		return result, fmt.Errorf("path berkas migrasi wajib diisi")
	}
	tables, err := parseInsertDump(opts.Path)
	if err != nil {
		return result, err
	}
	result.Expected["students"] = len(tables["siswa"])
	result.Expected["staff"] = len(tables["pengawas"])
	result.Expected["banks"] = len(tables["mapel"])
	result.Expected["questions"] = len(tables["soal"])
	result.Expected["exams"] = len(tables["ujian"])
	result.Expected["attempts"] = 0
	for _, row := range tables["nilai"] {
		if clean(row["ujian_selesai"]) != "" {
			result.Expected["attempts"]++
		}
	}
	hasMediaRefs := false
	for _, row := range tables["soal"] {
		for _, field := range []string{"file", "file1", "fileA", "fileB", "fileC", "fileD", "fileE"} {
			if clean(row[field]) != "" {
				hasMediaRefs = true
				break
			}
		}
	}
	if len(tables["file_pendukung"]) > 0 {
		hasMediaRefs = true
	}
	if hasMediaRefs && strings.TrimSpace(opts.LegacyMediaDir) == "" {
		result.Warnings = append(result.Warnings, "KERAS: dump merujuk file media tetapi LegacyMediaDir kosong; set folder foto/files legacy sebelum apply ulang")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()

	legacyUser := map[int64]int64{}   // legacy siswa/pengawas id → users.id
	legacyBank := map[int64]int64{}   // legacy mapel id → bank id
	legacyExam := map[int64]int64{}   // legacy ujian id → exams.id
	legacyClass := map[string]int64{} // kelas code → master id
	adminID := int64(1)
	_ = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE role='admin' AND active=1 ORDER BY id LIMIT 1").Scan(&adminID)
	mediaRoot := filepath.Join(opts.DataDir, "media")
	if opts.DataDir != "" {
		_ = os.MkdirAll(mediaRoot, 0700)
	}
	if rows := tables["setting"]; len(rows) > 0 {
		school := firstNonEmpty(rows[0]["sekolah"], rows[0]["aplikasi"], "Sekolah Migrasi")
		tz := firstNonEmpty(rows[0]["waktu"], "Asia/Jakarta")
		if _, err = tx.ExecContext(ctx, "UPDATE organizations SET name=?,timezone=?,updated_at=? WHERE id=1", school, tz, now); err != nil {
			return result, err
		}
		result.Details = append(result.Details, "profil sekolah diperbarui dari setting")
	}

	for _, row := range tables["agama"] {
		name := clean(firstNonEmpty(row["nama"], row["name"]))
		if name == "" {
			continue
		}
		code := strings.ToUpper(truncate(name, 40))
		if err = upsertMaster(tx, ctx, "religion", code, name, now, &result); err != nil {
			return result, err
		}
	}

	for _, row := range tables["kelas"] {
		code := clean(firstNonEmpty(row["id_kelas"], row["kode"], row["code"]))
		name := clean(firstNonEmpty(row["nama"], row["name"], code))
		if code == "" {
			continue
		}
		id, err := upsertMasterID(tx, ctx, "class", strings.ToUpper(code), name, now, &result)
		if err != nil {
			return result, err
		}
		legacyClass[code] = id
		legacyClass[strings.ToUpper(code)] = id
	}
	for _, row := range tables["ruang"] {
		code := clean(firstNonEmpty(row["kode"], row["id_ruang"], row["code"]))
		name := clean(firstNonEmpty(row["nama"], code))
		if code == "" {
			continue
		}
		if _, err = upsertMasterID(tx, ctx, "room", strings.ToUpper(code), name, now, &result); err != nil {
			return result, err
		}
	}
	for _, row := range tables["sesi"] {
		code := clean(firstNonEmpty(row["kode"], row["id_sesi"], row["code"]))
		name := clean(firstNonEmpty(row["nama"], code))
		if code == "" {
			continue
		}
		if _, err = upsertMasterID(tx, ctx, "school-session", strings.ToUpper(code), name, now, &result); err != nil {
			return result, err
		}
	}

	for _, row := range tables["pengawas"] {
		username := clean(row["username"])
		if username == "" {
			continue
		}
		var existing int64
		err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE username=? COLLATE NOCASE", username).Scan(&existing)
		if err == nil {
			result.Skipped++
			if lid, _ := strconv.ParseInt(row["id_pengawas"], 10, 64); lid > 0 {
				legacyUser[lid] = existing
			}
			continue
		}
		role := mapStaffRole(row["level"])
		hash, warn, err := hashLegacyPassword(row["password"])
		if err != nil {
			result.Errors++
			result.Details = append(result.Details, "staf "+username+": "+err.Error())
			continue
		}
		if warn != "" {
			result.Warnings = append(result.Warnings, warn+": "+username)
		}
		display := clean(firstNonEmpty(row["nama"], username))
		res, err := tx.ExecContext(ctx, "INSERT INTO users(organization_id,username,display_name,role,password_hash,active,created_at) VALUES(1,?,?,?,?,1,?)", username, display, role, hash, now)
		if err != nil {
			result.Errors++
			result.Details = append(result.Details, "staf "+username+": "+err.Error())
			continue
		}
		uid, _ := res.LastInsertId()
		if lid, _ := strconv.ParseInt(row["id_pengawas"], 10, 64); lid > 0 {
			legacyUser[lid] = uid
		}
		if nip := clean(row["nip"]); nip != "" && nip != "-" {
			_, _ = tx.ExecContext(ctx, "UPDATE users SET staff_number=? WHERE id=?", nip, uid)
		}
		// Best-effort staff profile mapping from legacy columns (never blocks apply).
		gender := clean(firstNonEmpty(row["jk"], row["jenis_kelamin"], row["gender"]))
		birthPlace := clean(firstNonEmpty(row["tempat_lahir"], row["birth_place"]))
		birthDate := clean(firstNonEmpty(row["tanggal_lahir"], row["tgl_lahir"], row["birth_date"]))
		phone := clean(firstNonEmpty(row["hp"], row["no_hp"], row["telepon"], row["phone"]))
		email := clean(firstNonEmpty(row["email"], row["mail"]))
		address := clean(firstNonEmpty(row["alamat"], row["address"]))
		if gender != "" || birthPlace != "" || birthDate != "" || phone != "" || email != "" || address != "" {
			_, _ = tx.ExecContext(ctx, `UPDATE users SET gender=CASE WHEN ?!='' THEN ? ELSE gender END,
				birth_place=CASE WHEN ?!='' THEN ? ELSE birth_place END,
				birth_date=CASE WHEN ?!='' THEN ? ELSE birth_date END,
				phone=CASE WHEN ?!='' THEN ? ELSE phone END,
				email=CASE WHEN ?!='' THEN ? ELSE email END,
				address=CASE WHEN ?!='' THEN ? ELSE address END WHERE id=?`,
				gender, gender, birthPlace, birthPlace, birthDate, birthDate, phone, phone, email, email, address, address, uid)
		}
		result.Imported++
	}

	for _, row := range tables["siswa"] {
		username := clean(row["username"])
		nis := clean(row["nis"])
		if username == "" || nis == "" {
			result.Warnings = append(result.Warnings, "siswa tanpa username/NIS dilewati")
			continue
		}
		var existing int64
		err = tx.QueryRowContext(ctx, "SELECT u.id FROM users u JOIN students s ON s.user_id=u.id WHERE u.username=? COLLATE NOCASE OR s.student_number=? COLLATE NOCASE", username, nis).Scan(&existing)
		if err == nil {
			result.Skipped++
			if lid, _ := strconv.ParseInt(row["id_siswa"], 10, 64); lid > 0 {
				legacyUser[lid+100000] = existing // namespace siswa ids
			}
			continue
		}
		hash, warn, err := hashLegacyPassword(row["password"])
		if err != nil {
			result.Errors++
			continue
		}
		if warn != "" {
			result.Warnings = append(result.Warnings, warn+": "+username)
		}
		display := clean(firstNonEmpty(row["nama"], username))
		res, err := tx.ExecContext(ctx, "INSERT INTO users(organization_id,username,display_name,role,password_hash,active,created_at) VALUES(1,?,?,?,?,1,?)", username, display, "student", hash, now)
		if err != nil {
			result.Errors++
			result.Details = append(result.Details, "siswa "+username+": "+err.Error())
			continue
		}
		uid, _ := res.LastInsertId()
		var classID *int64
		if cid, ok := legacyClass[row["id_kelas"]]; ok {
			classID = &cid
		} else if cid, ok := legacyClass[strings.ToUpper(row["id_kelas"])]; ok {
			classID = &cid
		}
		religion := clean(row["agama"])
		_, err = tx.ExecContext(ctx, "INSERT INTO students(user_id,student_number,class_id,religion,created_at,updated_at) VALUES(?,?,?,?,?,?)", uid, nis, classID, religion, now, now)
		if err != nil {
			result.Errors++
			result.Details = append(result.Details, "siswa profil "+username+": "+err.Error())
			continue
		}
		if lid, _ := strconv.ParseInt(row["id_siswa"], 10, 64); lid > 0 {
			legacyUser[lid+100000] = uid
		}
		result.Imported++
	}

	for _, row := range tables["mapel"] {
		code := strings.ToUpper(clean(firstNonEmpty(row["kode"], fmt.Sprintf("BANK-%s", row["id_mapel"]))))
		title := clean(firstNonEmpty(row["nama"], code))
		var existing int64
		err = tx.QueryRowContext(ctx, "SELECT id FROM question_banks WHERE code=? COLLATE NOCASE", code).Scan(&existing)
		if err == nil {
			result.Skipped++
			if lid, _ := strconv.ParseInt(row["id_mapel"], 10, 64); lid > 0 {
				legacyBank[lid] = existing
			}
			continue
		}
		owner := adminID
		if gid, _ := strconv.ParseInt(row["idguru"], 10, 64); gid > 0 {
			if mapped, ok := legacyUser[gid]; ok {
				owner = mapped
			}
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO question_banks(code,title,owner_user_id,active,created_at,updated_at) VALUES(?,?,?,1,?,?)", code, title, owner, now, now)
		if err != nil {
			result.Errors++
			result.Details = append(result.Details, "bank "+code+": "+err.Error())
			continue
		}
		bid, _ := res.LastInsertId()
		if lid, _ := strconv.ParseInt(row["id_mapel"], 10, 64); lid > 0 {
			legacyBank[lid] = bid
		}
		result.Imported++
	}

	for _, row := range tables["soal"] {
		mapelID, _ := strconv.ParseInt(row["id_mapel"], 10, 64)
		bankID, ok := legacyBank[mapelID]
		if !ok {
			result.Warnings = append(result.Warnings, "soal tanpa bank dilewati")
			continue
		}
		prompt := clean(stripTags(row["soal"]))
		if prompt == "" {
			continue
		}
		jenis, _ := strconv.Atoi(row["jenis"])
		pos, _ := strconv.Atoi(row["nomor"])
		if pos <= 0 {
			pos = 1
		}
		kind := "multiple-choice"
		if jenis == 2 {
			kind = "essay"
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO questions(bank_id,kind,prompt,weight,position,created_at,updated_at) VALUES(?,?,?,?,?,?,?)", bankID, kind, prompt, 1.0, pos, now, now)
		if err != nil {
			result.Errors++
			continue
		}
		qid, _ := res.LastInsertId()
		if kind == "multiple-choice" {
			key := strings.ToUpper(clean(row["jawaban"]))
			for i, label := range []string{"A", "B", "C", "D", "E"} {
				content := clean(stripTags(firstNonEmpty(row["pil"+label], row["pil"+strings.ToLower(label)])))
				if content == "" {
					continue
				}
				correct := 0
				if label == key {
					correct = 1
				}
				_, _ = tx.ExecContext(ctx, "INSERT INTO question_options(question_id,label,content,correct,position) VALUES(?,?,?,?,?)", qid, label, content, correct, i+1)
			}
		}
		if opts.DataDir != "" {
			for _, field := range []string{"file", "file1", "fileA", "fileB", "fileC", "fileD", "fileE"} {
				name := clean(row[field])
				if name == "" {
					continue
				}
				if opts.LegacyMediaDir == "" {
					result.MediaFailed = append(result.MediaFailed, name+": LegacyMediaDir kosong")
					continue
				}
				if err = copyLegacyMedia(tx, ctx, opts.LegacyMediaDir, mediaRoot, qid, name, now, &result); err != nil {
					result.MediaFailed = append(result.MediaFailed, name+": "+err.Error())
					result.Warnings = append(result.Warnings, "media gagal: "+name)
				}
			}
		}
		result.Imported++
	}

	for _, row := range tables["ujian"] {
		code := strings.ToUpper(clean(firstNonEmpty(row["kode_ujian"], fmt.Sprintf("UJIAN-%s", row["id_ujian"]))))
		var existing int64
		if err = tx.QueryRowContext(ctx, "SELECT id FROM exams WHERE code=? COLLATE NOCASE", code).Scan(&existing); err == nil {
			result.Skipped++
			continue
		}
		mapelID, _ := strconv.ParseInt(row["id_mapel"], 10, 64)
		bankID, ok := legacyBank[mapelID]
		if !ok {
			result.Warnings = append(result.Warnings, "ujian tanpa bank: "+code)
			continue
		}
		title := clean(firstNonEmpty(row["nama"], code))
		duration, _ := strconv.Atoi(row["lama_ujian"])
		if duration < 1 {
			duration = 60
		}
		start := parseLegacyLocal(row["tgl_ujian"])
		end := parseLegacyLocal(row["tgl_selesai"])
		if !end.After(start) {
			end = start.Add(time.Duration(duration) * time.Minute)
		}
		tampilPG, _ := strconv.Atoi(row["tampil_pg"])
		tampilEsai, _ := strconv.Atoi(row["tampil_esai"])
		bobotPG, _ := strconv.Atoi(row["bobot_pg"])
		bobotEsai, _ := strconv.Atoi(row["bobot_esai"])
		kkm, _ := strconv.ParseFloat(row["kkm"], 64)
		acak, _ := strconv.Atoi(row["acak"])
		token, _ := strconv.Atoi(row["token"])
		hasil, _ := strconv.Atoi(row["hasil"])
		createdBy := adminID
		if gid, _ := strconv.ParseInt(row["id_guru"], 10, 64); gid > 0 {
			if mapped, ok := legacyUser[gid]; ok {
				createdBy = mapped
			}
		}
		access := ""
		if token == 1 {
			access = "MIGRATE"
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO exams(code,title,bank_id,duration_minutes,starts_at,ends_at,access_token,uses_global_token,single_session_lock,
			display_objective_count,display_essay_count,randomize_questions,randomize_options,results_visible,religion_filter,scoring_mode,
			objective_question_count,objective_weight_percent,essay_weight_percent,passing_score,status,created_by,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?,0,?,?,?,?,?,?, 'legacy',?,?,?,?, 'draft',?,?,?)`,
			code, title, bankID, duration, start.UTC().Format(time.RFC3339Nano), end.UTC().Format(time.RFC3339Nano),
			access, 0, tampilPG, tampilEsai, acak == 1, 0, hasil == 1, clean(row["soal_agama"]),
			tampilPG, bobotPG, bobotEsai, kkm, createdBy, now, now)
		if err != nil {
			result.Errors++
			result.Details = append(result.Details, "ujian "+code+": "+err.Error())
			continue
		}
		examID, _ := res.LastInsertId()
		if lid, _ := strconv.ParseInt(row["id_ujian"], 10, 64); lid > 0 {
			legacyExam[lid] = examID
		}
		classCode := clean(row["kelas"])
		if classCode != "" {
			if cid, ok := legacyClass[classCode]; ok {
				_, _ = tx.ExecContext(ctx, "INSERT OR IGNORE INTO exam_classes(exam_id,class_id) VALUES(?,?)", examID, cid)
			} else if cid, ok := legacyClass[strings.ToUpper(classCode)]; ok {
				_, _ = tx.ExecContext(ctx, "INSERT OR IGNORE INTO exam_classes(exam_id,class_id) VALUES(?,?)", examID, cid)
			}
		}
		result.Imported++
		result.Details = append(result.Details, "ujian draft dibuat: "+code)
	}

	for _, row := range tables["nilai"] {
		if clean(row["ujian_selesai"]) == "" {
			result.Warnings = append(result.Warnings, "attempt berjalan dilewati (nilai tanpa ujian_selesai)")
			continue
		}
		lidUjian, _ := strconv.ParseInt(row["id_ujian"], 10, 64)
		lidSiswa, _ := strconv.ParseInt(row["id_siswa"], 10, 64)
		examID, okExam := legacyExam[lidUjian]
		userID, okUser := legacyUser[lidSiswa+100000]
		if !okExam || !okUser {
			result.Warnings = append(result.Warnings, fmt.Sprintf("nilai id=%s dilewati: ujian/siswa tidak terpetakan", row["id_nilai"]))
			continue
		}
		var existing int64
		if err = tx.QueryRowContext(ctx, "SELECT id FROM exam_attempts WHERE exam_id=? AND user_id=? AND attempt_no=1", examID, userID).Scan(&existing); err == nil {
			result.Skipped++
			continue
		}
		score, _ := strconv.ParseFloat(firstNonEmpty(row["total"], row["skor"]), 64)
		started := parseLegacyLocal(row["ujian_mulai"]).UTC().Format(time.RFC3339Nano)
		submitted := parseLegacyLocal(row["ujian_selesai"]).UTC().Format(time.RFC3339Nano)
		_, err = tx.ExecContext(ctx, `INSERT INTO exam_attempts(exam_id,user_id,attempt_no,status,snapshot_version,snapshot_json,started_at,deadline_at,submitted_at,score,created_at,updated_at)
			VALUES(?,?,1,'submitted',1,'{"legacy":true}',?,?,?,?,?,?)`, examID, userID, started, submitted, submitted, score, now, now)
		if err != nil {
			result.Errors++
			result.Details = append(result.Details, "nilai "+row["id_nilai"]+": "+err.Error())
			continue
		}
		result.Imported++
	}

	for _, row := range tables["file_pendukung"] {
		name := clean(firstNonEmpty(row["nama"], row["name"], row["file"]))
		if name == "" || opts.LegacyMediaDir == "" || opts.DataDir == "" {
			result.Warnings = append(result.Warnings, "file_pendukung: salin manual ke media bila diperlukan")
			continue
		}
		src := filepath.Join(opts.LegacyMediaDir, name)
		if _, err = os.Stat(src); err != nil {
			result.Warnings = append(result.Warnings, "file_pendukung hilang: "+name)
			continue
		}
		dstDir := filepath.Join(mediaRoot, "legacy-support")
		_ = os.MkdirAll(dstDir, 0700)
		dst := filepath.Join(dstDir, filepath.Base(name))
		if copyErr := copyFile(src, dst); copyErr != nil {
			result.Warnings = append(result.Warnings, "file_pendukung gagal salin: "+name)
			continue
		}
		result.Imported++
		result.Details = append(result.Details, "file pendukung disalin: "+name)
	}

	if err = tx.Commit(); err != nil {
		return result, err
	}
	var students, banks, questions, exams, attempts int
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE role='student'").Scan(&students)
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM question_banks").Scan(&banks)
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM questions").Scan(&questions)
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM exams").Scan(&exams)
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM exam_attempts WHERE snapshot_json LIKE '%\"legacy\":true%' OR snapshot_json LIKE '%legacy%'").Scan(&attempts)
	result.Reconciled["students"] = students
	result.Reconciled["banks"] = banks
	result.Reconciled["questions"] = questions
	result.Reconciled["exams"] = exams
	result.Reconciled["attempts"] = attempts
	result.Details = append(result.Details, fmt.Sprintf("rekonsiliasi expected siswa=%d bank=%d soal=%d ujian=%d attempt=%d | db siswa=%d bank=%d soal=%d ujian=%d attempt_legacy=%d",
		result.Expected["students"], result.Expected["banks"], result.Expected["questions"], result.Expected["exams"], result.Expected["attempts"],
		students, banks, questions, exams, attempts))
	if len(result.MediaFailed) > 0 {
		result.Details = append(result.Details, fmt.Sprintf("media gagal %d berkas", len(result.MediaFailed)))
	}
	return result, nil
}

func mapStaffRole(level string) string {
	switch strings.ToLower(clean(level)) {
	case "admin":
		return "admin"
	case "guru":
		return "teacher"
	case "proktor", "proctor":
		return "proctor"
	case "pengawas":
		return "supervisor"
	default:
		return "teacher"
	}
}

func hashLegacyPassword(raw string) (string, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", fmt.Errorf("password kosong")
	}
	if strings.HasPrefix(raw, "$2y$") {
		raw = "$2a$" + raw[4:]
	}
	if strings.HasPrefix(raw, "$2a$") || strings.HasPrefix(raw, "$2b$") {
		return raw, "", nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(raw), 10)
	if err != nil {
		return "", "", err
	}
	return string(hash), "password plaintext di-hash ulang", nil
}

func upsertMaster(tx *sql.Tx, ctx context.Context, kind, code, name, now string, result *ApplyResult) error {
	_, err := upsertMasterID(tx, ctx, kind, code, name, now, result)
	return err
}

func upsertMasterID(tx *sql.Tx, ctx context.Context, kind, code, name, now string, result *ApplyResult) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM master_data WHERE kind=? AND code=? COLLATE NOCASE", kind, code).Scan(&id)
	if err == nil {
		result.Skipped++
		return id, nil
	}
	// religion uses religion_masters when kind=religion
	if kind == "religion" {
		err = tx.QueryRowContext(ctx, "SELECT id FROM religion_masters WHERE code=? COLLATE NOCASE", code).Scan(&id)
		if err == nil {
			result.Skipped++
			return id, nil
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO religion_masters(code,name,active,created_at,updated_at) VALUES(?,?,1,?,?)", code, name, now, now)
		if err != nil {
			// unique race / constraint — try select again
			if selErr := tx.QueryRowContext(ctx, "SELECT id FROM religion_masters WHERE name=? COLLATE NOCASE", name).Scan(&id); selErr == nil {
				result.Skipped++
				return id, nil
			}
			return 0, err
		}
		id, _ = res.LastInsertId()
		result.Imported++
		return id, nil
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO master_data(kind,code,name,active,created_at,updated_at) VALUES(?,?,?,1,?,?)", kind, code, name, now, now)
	if err != nil {
		return 0, err
	}
	id, _ = res.LastInsertId()
	result.Imported++
	return id, nil
}

func parseLegacyLocal(v string) time.Time {
	v = strings.TrimSpace(v)
	layouts := []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", time.RFC3339}
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, v, loc); err == nil {
			return t
		}
	}
	return time.Now().In(loc)
}

func clean(v string) string { return strings.TrimSpace(v) }

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func truncate(v string, n int) string {
	r := []rune(v)
	if len(r) <= n {
		return v
	}
	return string(r[:n])
}

func stripTags(s string) string {
	out := strings.Builder{}
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			out.WriteRune(r)
		}
	}
	return strings.TrimSpace(out.String())
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func copyLegacyMedia(tx *sql.Tx, ctx context.Context, legacyDir, mediaRoot string, questionID int64, name, now string, result *ApplyResult) error {
	src := filepath.Join(legacyDir, name)
	info, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("hilang")
	}
	ext := strings.ToLower(filepath.Ext(name))
	kind, mime := "image", "application/octet-stream"
	switch ext {
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".png":
		mime = "image/png"
	case ".gif":
		mime = "image/gif"
	case ".webp":
		mime = "image/webp"
	case ".mp3":
		kind, mime = "audio", "audio/mpeg"
	case ".ogg":
		kind, mime = "audio", "audio/ogg"
	case ".wav":
		kind, mime = "audio", "audio/wav"
	default:
		return fmt.Errorf("jenis tidak didukung (%s); gunakan jpg/png/gif/webp/mp3/ogg/wav", ext)
	}
	dir := filepath.Join(mediaRoot, fmt.Sprintf("q%d", questionID))
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	base := filepath.Base(name)
	dst := filepath.Join(dir, base)
	if err = copyFile(src, dst); err != nil {
		return err
	}
	f, err := os.Open(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	rel := filepath.ToSlash(filepath.Join(fmt.Sprintf("q%d", questionID), base))
	_, err = tx.ExecContext(ctx, `INSERT INTO question_media(question_id,kind,mime,byte_size,sha256,relative_path,created_at) VALUES(?,?,?,?,?,?,?)`,
		questionID, kind, mime, info.Size(), sum, rel, now)
	if err != nil {
		return err
	}
	result.Imported++
	return nil
}
