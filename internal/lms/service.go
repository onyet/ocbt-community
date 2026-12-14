package lms

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const maxLMSFileBytes = 8 << 20

type Attachment struct {
	ID           int64  `json:"id"`
	MateriID     int64  `json:"materiId"`
	RelativePath string `json:"relativePath"`
	Mime         string `json:"mime"`
	ByteSize     int64  `json:"byteSize"`
}

type AbsensiRekap struct {
	ClassID  *int64         `json:"classId,omitempty"`
	Tanggal  string         `json:"tanggal"`
	ByStatus map[string]int `json:"byStatus"`
	Total    int            `json:"total"`
	Items    []Absensi      `json:"items"`
	// Roster lists every active student of the class with the status recorded
	// for the date (empty when none yet). It is only set when a class is chosen.
	Roster []AbsensiSiswa `json:"roster,omitempty"`
}

// AbsensiSiswa is one row of a class attendance sheet.
type AbsensiSiswa struct {
	StudentID     int64  `json:"studentUserId"`
	Name          string `json:"name"`
	StudentNumber string `json:"studentNumber"`
	Status        string `json:"status"`
	Note          string `json:"note"`
}

// AbsensiEntry is one status written by SaveAbsensiKelas.
type AbsensiEntry struct {
	StudentID int64  `json:"studentUserId"`
	Status    string `json:"status"`
	Note      string `json:"note"`
}

type Service struct {
	db      *sql.DB
	dataDir string
}

func New(db *sql.DB, dataDir string) *Service { return &Service{db: db, dataDir: dataDir} }

type Materi struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	OwnerID int64  `json:"ownerUserId"`
	ClassID *int64 `json:"classId,omitempty"`
	Active  bool   `json:"active"`
	Created string `json:"createdAt"`
}

type Tugas struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	OwnerID int64  `json:"ownerUserId"`
	ClassID *int64 `json:"classId,omitempty"`
	DueAt   string `json:"dueAt"`
	Active  bool   `json:"active"`
}

type Submission struct {
	ID           int64    `json:"id"`
	TugasID      int64    `json:"tugasId"`
	StudentID    int64    `json:"studentUserId"`
	StudentName  string   `json:"studentName,omitempty"`
	BodyText     string   `json:"bodyText"`
	RelativePath string   `json:"relativePath,omitempty"`
	Score        *float64 `json:"score,omitempty"`
	Feedback     string   `json:"feedback"`
	Submitted    string   `json:"submittedAt"`
}

type Absensi struct {
	ID            int64  `json:"id"`
	StudentID     int64  `json:"studentUserId"`
	StudentName   string `json:"studentName"`
	StudentNumber string `json:"studentNumber"`
	Tanggal       string `json:"tanggal"`
	Status        string `json:"status"`
	Note          string `json:"note"`
}

type Registrasi struct {
	ID            int64  `json:"id"`
	StudentNumber string `json:"studentNumber"`
	DisplayName   string `json:"displayName"`
	Username      string `json:"username"`
	ClassCode     string `json:"classCode"`
	Status        string `json:"status"`
	CreatedAt     string `json:"createdAt"`
}

type Banner struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	ImagePath string `json:"imagePath"`
	LinkURL   string `json:"linkUrl"`
	SortOrder int    `json:"sortOrder"`
	Active    bool   `json:"active"`
}

func (s *Service) actorRole(ctx context.Context, id int64) (string, error) {
	var role string
	err := s.db.QueryRowContext(ctx, "SELECT role FROM users WHERE id=? AND active=1", id).Scan(&role)
	if err != nil {
		return "", fmt.Errorf("akun tidak valid")
	}
	return role, nil
}

func (s *Service) CreateMateri(ctx context.Context, actor int64, title, body string, classID *int64) (Materi, error) {
	role, err := s.actorRole(ctx, actor)
	if err != nil || (role != "admin" && role != "teacher") {
		return Materi{}, fmt.Errorf("hanya guru/admin yang dapat membuat materi")
	}
	title = strings.TrimSpace(title)
	if len(title) < 2 {
		return Materi{}, fmt.Errorf("judul materi tidak valid")
	}
	if body, err = prepareBody(body); err != nil {
		return Materi{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, "INSERT INTO materi(title,body,owner_user_id,class_id,active,created_at,updated_at) VALUES(?,?,?,?,1,?,?)", title, body, actor, classID, now, now)
	if err != nil {
		return Materi{}, err
	}
	id, _ := res.LastInsertId()
	return Materi{ID: id, Title: title, Body: body, OwnerID: actor, ClassID: classID, Active: true, Created: now}, nil
}

func (s *Service) ListMateri(ctx context.Context, actor int64) ([]Materi, error) {
	role, err := s.actorRole(ctx, actor)
	if err != nil {
		return nil, err
	}
	q := `SELECT id,title,body,owner_user_id,class_id,active,created_at FROM materi WHERE active=1`
	args := []any{}
	if role == "teacher" {
		q += " AND owner_user_id=?"
		args = append(args, actor)
	} else if role == "student" {
		q += " AND (class_id IS NULL OR class_id=(SELECT class_id FROM students WHERE user_id=?))"
		args = append(args, actor)
	} else if role != "admin" {
		return nil, fmt.Errorf("akses materi ditolak")
	}
	q += " ORDER BY id DESC"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Materi{}
	for rows.Next() {
		var m Materi
		var class sql.NullInt64
		var active int
		if err = rows.Scan(&m.ID, &m.Title, &m.Body, &m.OwnerID, &class, &active, &m.Created); err != nil {
			return nil, err
		}
		m.Active = active == 1
		m.Body = RenderBody(m.Body)
		if class.Valid {
			v := class.Int64
			m.ClassID = &v
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func (s *Service) CreateTugas(ctx context.Context, actor int64, title, body, dueAt string, classID *int64) (Tugas, error) {
	role, err := s.actorRole(ctx, actor)
	if err != nil || (role != "admin" && role != "teacher") {
		return Tugas{}, fmt.Errorf("hanya guru/admin yang dapat membuat tugas")
	}
	title = strings.TrimSpace(title)
	if len(title) < 2 || dueAt == "" {
		return Tugas{}, fmt.Errorf("tugas tidak valid")
	}
	if body, err = prepareBody(body); err != nil {
		return Tugas{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, "INSERT INTO tugas(title,body,owner_user_id,class_id,due_at,active,created_at,updated_at) VALUES(?,?,?,?,?,1,?,?)", title, body, actor, classID, dueAt, now, now)
	if err != nil {
		return Tugas{}, err
	}
	id, _ := res.LastInsertId()
	return Tugas{ID: id, Title: title, Body: body, OwnerID: actor, ClassID: classID, DueAt: dueAt, Active: true}, nil
}

func (s *Service) ListTugas(ctx context.Context, actor int64) ([]Tugas, error) {
	role, err := s.actorRole(ctx, actor)
	if err != nil {
		return nil, err
	}
	q := `SELECT id,title,body,owner_user_id,class_id,due_at,active FROM tugas WHERE active=1`
	args := []any{}
	if role == "teacher" {
		q += " AND owner_user_id=?"
		args = append(args, actor)
	} else if role == "student" {
		q += " AND (class_id IS NULL OR class_id=(SELECT class_id FROM students WHERE user_id=?))"
		args = append(args, actor)
	} else if role != "admin" {
		return nil, fmt.Errorf("akses tugas ditolak")
	}
	q += " ORDER BY due_at"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Tugas{}
	for rows.Next() {
		var t Tugas
		var class sql.NullInt64
		var active int
		if err = rows.Scan(&t.ID, &t.Title, &t.Body, &t.OwnerID, &class, &t.DueAt, &active); err != nil {
			return nil, err
		}
		t.Active = active == 1
		t.Body = RenderBody(t.Body)
		if class.Valid {
			v := class.Int64
			t.ClassID = &v
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

func (s *Service) SubmitTugas(ctx context.Context, studentID, tugasID int64, body string) (Submission, error) {
	return s.SubmitTugasFile(ctx, studentID, tugasID, body, "", nil)
}

func (s *Service) SubmitTugasFile(ctx context.Context, studentID, tugasID int64, body, filename string, r io.Reader) (Submission, error) {
	role, err := s.actorRole(ctx, studentID)
	if err != nil || role != "student" {
		return Submission{}, fmt.Errorf("hanya siswa yang dapat mengumpulkan tugas")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var rel any
	if r != nil && strings.TrimSpace(filename) != "" {
		path, _, _, storeErr := s.storeFile(filepath.Join("files", "tugas", fmt.Sprintf("%d", tugasID)), filename, r)
		if storeErr != nil {
			return Submission{}, storeErr
		}
		rel = path
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO tugas_submissions(tugas_id,student_user_id,body_text,relative_path,submitted_at) VALUES(?,?,?,?,?)
		ON CONFLICT(tugas_id,student_user_id) DO UPDATE SET body_text=excluded.body_text,relative_path=COALESCE(excluded.relative_path,tugas_submissions.relative_path),submitted_at=excluded.submitted_at`,
		tugasID, studentID, body, rel, now)
	if err != nil {
		return Submission{}, err
	}
	return s.getSubmission(ctx, tugasID, studentID)
}

func (s *Service) getSubmission(ctx context.Context, tugasID, studentID int64) (Submission, error) {
	var item Submission
	var rel sql.NullString
	var score sql.NullFloat64
	var feedback sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT ts.id,ts.tugas_id,ts.student_user_id,COALESCE(u.display_name,''),ts.body_text,ts.relative_path,ts.score,COALESCE(ts.feedback,''),ts.submitted_at
		FROM tugas_submissions ts LEFT JOIN users u ON u.id=ts.student_user_id
		WHERE ts.tugas_id=? AND ts.student_user_id=?`, tugasID, studentID).
		Scan(&item.ID, &item.TugasID, &item.StudentID, &item.StudentName, &item.BodyText, &rel, &score, &feedback, &item.Submitted)
	if err != nil {
		return Submission{}, err
	}
	if rel.Valid {
		item.RelativePath = rel.String
	}
	if score.Valid {
		v := score.Float64
		item.Score = &v
	}
	item.Feedback = feedback.String
	return item, nil
}

func (s *Service) ListTugasSubmissions(ctx context.Context, actor, tugasID int64) ([]Submission, error) {
	role, err := s.actorRole(ctx, actor)
	if err != nil || (role != "admin" && role != "teacher") {
		return nil, fmt.Errorf("daftar pengumpulan ditolak")
	}
	if role == "teacher" {
		var owner int64
		if err = s.db.QueryRowContext(ctx, "SELECT owner_user_id FROM tugas WHERE id=? AND active=1", tugasID).Scan(&owner); err != nil {
			return nil, fmt.Errorf("tugas tidak ditemukan")
		}
		if owner != actor {
			return nil, fmt.Errorf("tugas bukan milik Anda")
		}
	} else {
		var id int64
		if err = s.db.QueryRowContext(ctx, "SELECT id FROM tugas WHERE id=? AND active=1", tugasID).Scan(&id); err != nil {
			return nil, fmt.Errorf("tugas tidak ditemukan")
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT ts.id,ts.tugas_id,ts.student_user_id,COALESCE(u.display_name,''),ts.body_text,ts.relative_path,ts.score,COALESCE(ts.feedback,''),ts.submitted_at
		FROM tugas_submissions ts LEFT JOIN users u ON u.id=ts.student_user_id
		WHERE ts.tugas_id=? ORDER BY ts.submitted_at DESC`, tugasID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Submission{}
	for rows.Next() {
		var item Submission
		var rel sql.NullString
		var score sql.NullFloat64
		var feedback sql.NullString
		if err = rows.Scan(&item.ID, &item.TugasID, &item.StudentID, &item.StudentName, &item.BodyText, &rel, &score, &feedback, &item.Submitted); err != nil {
			return nil, err
		}
		if rel.Valid {
			item.RelativePath = rel.String
		}
		if score.Valid {
			v := score.Float64
			item.Score = &v
		}
		item.Feedback = feedback.String
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Service) AddMateriAttachment(ctx context.Context, actor, materiID int64, filename string, r io.Reader) (Attachment, error) {
	role, err := s.actorRole(ctx, actor)
	if err != nil || (role != "admin" && role != "teacher") {
		return Attachment{}, fmt.Errorf("unggah lampiran ditolak")
	}
	var owner int64
	if err = s.db.QueryRowContext(ctx, "SELECT owner_user_id FROM materi WHERE id=? AND active=1", materiID).Scan(&owner); err != nil {
		return Attachment{}, fmt.Errorf("materi tidak ditemukan")
	}
	if role == "teacher" && owner != actor {
		return Attachment{}, fmt.Errorf("materi bukan milik Anda")
	}
	path, mime, size, err := s.storeFile(filepath.Join("files", "materi", fmt.Sprintf("%d", materiID)), filename, r)
	if err != nil {
		return Attachment{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, "INSERT INTO materi_attachments(materi_id,relative_path,mime,byte_size,created_at) VALUES(?,?,?,?,?)", materiID, path, mime, size, now)
	if err != nil {
		return Attachment{}, err
	}
	id, _ := res.LastInsertId()
	return Attachment{ID: id, MateriID: materiID, RelativePath: path, Mime: mime, ByteSize: size}, nil
}

func (s *Service) ListMateriAttachments(ctx context.Context, actor, materiID int64) ([]Attachment, error) {
	if _, err := s.actorRole(ctx, actor); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,materi_id,relative_path,mime,byte_size FROM materi_attachments WHERE materi_id=? ORDER BY id", materiID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Attachment{}
	for rows.Next() {
		var a Attachment
		if err = rows.Scan(&a.ID, &a.MateriID, &a.RelativePath, &a.Mime, &a.ByteSize); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

func (s *Service) AbsoluteFile(rel string) (string, error) {
	rel = filepath.ToSlash(filepath.Clean(strings.TrimSpace(rel)))
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" || strings.Contains(rel, "..") || !strings.HasPrefix(rel, "files/") {
		return "", fmt.Errorf("path tidak valid")
	}
	return filepath.Join(s.dataDir, filepath.FromSlash(rel)), nil
}

func (s *Service) storeFile(subdir, filename string, r io.Reader) (rel, mime string, size int64, err error) {
	filename = filepath.Base(strings.TrimSpace(filename))
	if filename == "" || filename == "." || filename == ".." {
		return "", "", 0, fmt.Errorf("nama berkas tidak valid")
	}
	data, err := io.ReadAll(io.LimitReader(r, maxLMSFileBytes+1))
	if err != nil {
		return "", "", 0, fmt.Errorf("gagal membaca berkas")
	}
	if len(data) == 0 || len(data) > maxLMSFileBytes {
		return "", "", 0, fmt.Errorf("ukuran berkas tidak valid (maks %d byte)", maxLMSFileBytes)
	}
	ext := strings.ToLower(filepath.Ext(filename))
	mime = "application/octet-stream"
	switch ext {
	case ".pdf":
		mime = "application/pdf"
	case ".png":
		mime = "image/png"
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".gif":
		mime = "image/gif"
	case ".webp":
		mime = "image/webp"
	case ".txt", ".csv":
		mime = "text/plain"
	case ".doc", ".docx":
		mime = "application/msword"
	}
	dir := filepath.Join(s.dataDir, subdir)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", "", 0, err
	}
	stamp := time.Now().UTC().Format("20060102T150405")
	safe := fmt.Sprintf("%s_%d_%s", stamp, time.Now().UnixNano(), filename)
	abs := filepath.Join(dir, safe)
	if err = os.WriteFile(abs, data, 0600); err != nil {
		return "", "", 0, fmt.Errorf("gagal menyimpan berkas")
	}
	rel = filepath.ToSlash(filepath.Join(subdir, safe))
	return rel, mime, int64(len(data)), nil
}

func (s *Service) GradeSubmission(ctx context.Context, actor, submissionID int64, score float64, feedback string) error {
	role, err := s.actorRole(ctx, actor)
	if err != nil || (role != "admin" && role != "teacher") {
		return fmt.Errorf("koreksi ditolak")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if role == "admin" {
		_, err = s.db.ExecContext(ctx, `UPDATE tugas_submissions SET score=?,feedback=?,graded_at=? WHERE id=?`, score, feedback, now, submissionID)
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tugas_submissions SET score=?,feedback=?,graded_at=? WHERE id=? AND tugas_id IN (SELECT id FROM tugas WHERE owner_user_id=?)`, score, feedback, now, submissionID, actor)
	return err
}

func (s *Service) UpsertAbsensi(ctx context.Context, actor, studentID int64, tanggal, status, note string) (Absensi, error) {
	role, err := s.actorRole(ctx, actor)
	if err != nil || (role != "admin" && role != "teacher" && role != "proctor") {
		return Absensi{}, fmt.Errorf("pencatatan absensi ditolak")
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "hadir" && status != "izin" && status != "sakit" && status != "alpha" {
		return Absensi{}, fmt.Errorf("status absensi tidak valid")
	}
	if _, err = time.Parse("2006-01-02", tanggal); err != nil {
		return Absensi{}, fmt.Errorf("tanggal harus YYYY-MM-DD")
	}
	var isStudent int
	if err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM students WHERE user_id=?", studentID).Scan(&isStudent); err != nil || isStudent == 0 {
		return Absensi{}, fmt.Errorf("siswa tidak ditemukan")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, `INSERT INTO absensi_harian(student_user_id,tanggal,status,note,recorded_by,created_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(student_user_id,tanggal) DO UPDATE SET status=excluded.status,note=excluded.note,recorded_by=excluded.recorded_by`, studentID, tanggal, status, note, actor, now)
	if err != nil {
		return Absensi{}, err
	}
	id, _ := res.LastInsertId()
	return Absensi{ID: id, StudentID: studentID, Tanggal: tanggal, Status: status, Note: note}, nil
}

func (s *Service) ListAbsensi(ctx context.Context, actor int64, tanggal string) ([]Absensi, error) {
	rekap, err := s.RekapAbsensi(ctx, actor, tanggal, nil)
	if err != nil {
		return nil, err
	}
	return rekap.Items, nil
}

func (s *Service) RekapAbsensi(ctx context.Context, actor int64, tanggal string, classID *int64) (AbsensiRekap, error) {
	role, err := s.actorRole(ctx, actor)
	if err != nil || (role != "admin" && role != "teacher" && role != "proctor") {
		return AbsensiRekap{}, fmt.Errorf("akses absensi ditolak")
	}
	if len(tanggal) != 10 {
		return AbsensiRekap{}, fmt.Errorf("tanggal harus YYYY-MM-DD")
	}
	q := `SELECT a.id,a.student_user_id,COALESCE(u.display_name,''),st.student_number,a.tanggal,a.status,a.note FROM absensi_harian a
		JOIN students st ON st.user_id=a.student_user_id
		JOIN users u ON u.id=a.student_user_id WHERE a.tanggal=?`
	args := []any{tanggal}
	if classID != nil {
		q += " AND st.class_id=?"
		args = append(args, *classID)
	}
	q += " ORDER BY u.display_name COLLATE NOCASE, a.id"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return AbsensiRekap{}, err
	}
	defer rows.Close()
	rekap := AbsensiRekap{ClassID: classID, Tanggal: tanggal, ByStatus: map[string]int{}, Items: []Absensi{}}
	for rows.Next() {
		var a Absensi
		if err = rows.Scan(&a.ID, &a.StudentID, &a.StudentName, &a.StudentNumber, &a.Tanggal, &a.Status, &a.Note); err != nil {
			return AbsensiRekap{}, err
		}
		rekap.Items = append(rekap.Items, a)
		rekap.ByStatus[a.Status]++
		rekap.Total++
	}
	if err = rows.Err(); err != nil {
		return AbsensiRekap{}, err
	}
	if classID != nil {
		if rekap.Roster, err = s.rosterAbsensi(ctx, tanggal, *classID); err != nil {
			return AbsensiRekap{}, err
		}
	}
	return rekap, nil
}

func (s *Service) rosterAbsensi(ctx context.Context, tanggal string, classID int64) ([]AbsensiSiswa, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT st.user_id,u.display_name,st.student_number,COALESCE(a.status,''),COALESCE(a.note,'')
		FROM students st JOIN users u ON u.id=st.user_id AND u.active=1
		LEFT JOIN absensi_harian a ON a.student_user_id=st.user_id AND a.tanggal=?
		WHERE st.class_id=? ORDER BY u.display_name COLLATE NOCASE, st.student_number`, tanggal, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AbsensiSiswa{}
	for rows.Next() {
		var r AbsensiSiswa
		if err = rows.Scan(&r.StudentID, &r.Name, &r.StudentNumber, &r.Status, &r.Note); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveAbsensiKelas records a whole class sheet in one transaction. Every
// student must belong to the class.
func (s *Service) SaveAbsensiKelas(ctx context.Context, actor int64, tanggal string, classID int64, entries []AbsensiEntry) (int, error) {
	role, err := s.actorRole(ctx, actor)
	if err != nil || (role != "admin" && role != "teacher" && role != "proctor") {
		return 0, fmt.Errorf("pencatatan absensi ditolak")
	}
	if _, err = time.Parse("2006-01-02", tanggal); err != nil {
		return 0, fmt.Errorf("tanggal harus YYYY-MM-DD")
	}
	if len(entries) == 0 || len(entries) > 1000 {
		return 0, fmt.Errorf("daftar absensi kosong atau terlalu besar")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, e := range entries {
		status := strings.ToLower(strings.TrimSpace(e.Status))
		if status != "hadir" && status != "izin" && status != "sakit" && status != "alpha" {
			return 0, fmt.Errorf("status absensi tidak valid")
		}
		note := strings.TrimSpace(e.Note)
		if len([]rune(note)) > 200 {
			return 0, fmt.Errorf("catatan absensi maksimal 200 karakter")
		}
		var inClass int
		if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM students WHERE user_id=? AND class_id=?", e.StudentID, classID).Scan(&inClass); err != nil {
			return 0, err
		}
		if inClass == 0 {
			return 0, fmt.Errorf("siswa tidak terdaftar pada kelas ini")
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO absensi_harian(student_user_id,tanggal,status,note,recorded_by,created_at) VALUES(?,?,?,?,?,?)
			ON CONFLICT(student_user_id,tanggal) DO UPDATE SET status=excluded.status,note=excluded.note,recorded_by=excluded.recorded_by`,
			e.StudentID, tanggal, status, note, actor, now); err != nil {
			return 0, err
		}
	}
	return len(entries), tx.Commit()
}

func (s *Service) Register(ctx context.Context, studentNumber, displayName, username, password, classCode string) (Registrasi, error) {
	studentNumber, displayName, username, classCode = strings.TrimSpace(studentNumber), strings.TrimSpace(displayName), strings.TrimSpace(username), strings.TrimSpace(classCode)
	if len(studentNumber) < 1 || len(displayName) < 2 || len(username) < 3 || len(password) < 8 {
		return Registrasi{}, fmt.Errorf("data registrasi tidak valid")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		return Registrasi{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, "INSERT INTO registrasi_calon(student_number,display_name,username,password_hash,class_code,status,created_at) VALUES(?,?,?,?,?,'pending',?)", studentNumber, displayName, username, string(hash), classCode, now)
	if err != nil {
		return Registrasi{}, fmt.Errorf("registrasi gagal; username/NIS mungkin sudah diajukan")
	}
	id, _ := res.LastInsertId()
	return Registrasi{ID: id, StudentNumber: studentNumber, DisplayName: displayName, Username: username, ClassCode: classCode, Status: "pending", CreatedAt: now}, nil
}

func (s *Service) ListRegistrasi(ctx context.Context, actor int64) ([]Registrasi, error) {
	role, err := s.actorRole(ctx, actor)
	if err != nil || role != "admin" {
		return nil, fmt.Errorf("hanya admin yang dapat melihat registrasi")
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,student_number,display_name,username,class_code,status,created_at FROM registrasi_calon ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Registrasi{}
	for rows.Next() {
		var r Registrasi
		if err = rows.Scan(&r.ID, &r.StudentNumber, &r.DisplayName, &r.Username, &r.ClassCode, &r.Status, &r.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

func (s *Service) ApproveRegistrasi(ctx context.Context, actor, id int64) error {
	role, err := s.actorRole(ctx, actor)
	if err != nil || role != "admin" {
		return fmt.Errorf("hanya admin yang dapat menyetujui registrasi")
	}
	var reg Registrasi
	var hash string
	if err = s.db.QueryRowContext(ctx, "SELECT id,student_number,display_name,username,password_hash,class_code,status,created_at FROM registrasi_calon WHERE id=?", id).
		Scan(&reg.ID, &reg.StudentNumber, &reg.DisplayName, &reg.Username, &hash, &reg.ClassCode, &reg.Status, &reg.CreatedAt); err != nil {
		return fmt.Errorf("registrasi tidak ditemukan")
	}
	if reg.Status != "pending" {
		return fmt.Errorf("registrasi sudah diproses")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "INSERT INTO users(organization_id,username,display_name,password_hash,role,active,created_at) VALUES(1,?,?,?,'student',1,?)", reg.Username, reg.DisplayName, hash, now)
	if err != nil {
		return fmt.Errorf("gagal membuat akun siswa: %w", err)
	}
	uid, _ := res.LastInsertId()
	var classID *int64
	if reg.ClassCode != "" {
		var cid int64
		if err = tx.QueryRowContext(ctx, "SELECT id FROM master_data WHERE kind='class' AND code=? COLLATE NOCASE AND active=1", reg.ClassCode).Scan(&cid); err == nil {
			classID = &cid
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO students(user_id,student_number,class_id,religion,created_at,updated_at) VALUES(?,?,?,?,?,?)", uid, reg.StudentNumber, classID, "", now, now); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE registrasi_calon SET status='approved',reviewed_at=?,reviewed_by=? WHERE id=?", now, actor, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) RejectRegistrasi(ctx context.Context, actor, id int64) error {
	role, err := s.actorRole(ctx, actor)
	if err != nil || role != "admin" {
		return fmt.Errorf("hanya admin yang dapat menolak registrasi")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.db.ExecContext(ctx, "UPDATE registrasi_calon SET status='rejected',reviewed_at=?,reviewed_by=? WHERE id=? AND status='pending'", now, actor, id)
	return err
}

func (s *Service) CreateBanner(ctx context.Context, actor int64, title, link string, sort int) (Banner, error) {
	return s.CreateBannerImage(ctx, actor, title, link, sort, "", nil)
}

func (s *Service) CreateBannerImage(ctx context.Context, actor int64, title, link string, sort int, filename string, r io.Reader) (Banner, error) {
	role, err := s.actorRole(ctx, actor)
	if err != nil || role != "admin" {
		return Banner{}, fmt.Errorf("hanya admin yang dapat mengelola banner")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return Banner{}, fmt.Errorf("judul banner wajib")
	}
	imagePath := ""
	if r != nil && strings.TrimSpace(filename) != "" {
		path, mime, _, storeErr := s.storeFile(filepath.Join("files", "banners"), filename, r)
		if storeErr != nil {
			return Banner{}, storeErr
		}
		if !strings.HasPrefix(mime, "image/") {
			return Banner{}, fmt.Errorf("banner harus berupa gambar")
		}
		imagePath = path
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_ = os.MkdirAll(filepath.Join(s.dataDir, "files", "banners"), 0700)
	res, err := s.db.ExecContext(ctx, "INSERT INTO banners(title,image_path,link_url,sort_order,active,created_at) VALUES(?,?,?,?,1,?)", title, imagePath, link, sort, now)
	if err != nil {
		return Banner{}, err
	}
	id, _ := res.LastInsertId()
	return Banner{ID: id, Title: title, ImagePath: imagePath, LinkURL: link, SortOrder: sort, Active: true}, nil
}

type MateriComment struct {
	ID         int64  `json:"id"`
	MateriID   int64  `json:"materiId"`
	UserID     int64  `json:"userId"`
	AuthorName string `json:"authorName"`
	Body       string `json:"body"`
	CreatedAt  string `json:"createdAt"`
}

func (s *Service) canAccessMateri(ctx context.Context, actor, materiID int64) error {
	role, err := s.actorRole(ctx, actor)
	if err != nil {
		return err
	}
	var owner int64
	var class sql.NullInt64
	var active int
	if err = s.db.QueryRowContext(ctx, "SELECT owner_user_id,class_id,active FROM materi WHERE id=?", materiID).Scan(&owner, &class, &active); err != nil || active != 1 {
		return fmt.Errorf("materi tidak ditemukan")
	}
	switch role {
	case "admin":
		return nil
	case "teacher":
		if owner != actor {
			return fmt.Errorf("materi bukan milik Anda")
		}
		return nil
	case "student":
		if !class.Valid {
			return nil
		}
		var ok int
		if err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM students WHERE user_id=? AND class_id=?", actor, class.Int64).Scan(&ok); err != nil || ok != 1 {
			return fmt.Errorf("materi di luar kelas Anda")
		}
		return nil
	default:
		return fmt.Errorf("akses materi ditolak")
	}
}

func (s *Service) ListMateriComments(ctx context.Context, actor, materiID int64) ([]MateriComment, error) {
	if err := s.canAccessMateri(ctx, actor, materiID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT c.id,c.materi_id,c.user_id,u.display_name,c.body,c.created_at
		FROM materi_comments c JOIN users u ON u.id=c.user_id
		WHERE c.materi_id=? ORDER BY c.created_at ASC, c.id ASC`, materiID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []MateriComment{}
	for rows.Next() {
		var c MateriComment
		if err = rows.Scan(&c.ID, &c.MateriID, &c.UserID, &c.AuthorName, &c.Body, &c.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (s *Service) CreateMateriComment(ctx context.Context, actor, materiID int64, body string) (MateriComment, error) {
	if err := s.canAccessMateri(ctx, actor, materiID); err != nil {
		return MateriComment{}, err
	}
	body = strings.TrimSpace(body)
	if len([]rune(body)) < 1 || len([]rune(body)) > 4000 {
		return MateriComment{}, fmt.Errorf("komentar harus 1–4000 karakter")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, "INSERT INTO materi_comments(materi_id,user_id,body,created_at) VALUES(?,?,?,?)", materiID, actor, body, now)
	if err != nil {
		return MateriComment{}, err
	}
	id, _ := res.LastInsertId()
	var name string
	_ = s.db.QueryRowContext(ctx, "SELECT display_name FROM users WHERE id=?", actor).Scan(&name)
	return MateriComment{ID: id, MateriID: materiID, UserID: actor, AuthorName: name, Body: body, CreatedAt: now}, nil
}

// PrintTugasHTML returns print-ready HTML rekap pengumpulan untuk satu tugas.
func (s *Service) PrintTugasHTML(ctx context.Context, actor, tugasID int64) (string, error) {
	role, err := s.actorRole(ctx, actor)
	if err != nil || (role != "admin" && role != "teacher") {
		return "", fmt.Errorf("akses cetak tugas ditolak")
	}
	var title, body string
	var owner int64
	if err = s.db.QueryRowContext(ctx, "SELECT title,body,owner_user_id FROM tugas WHERE id=? AND active=1", tugasID).Scan(&title, &body, &owner); err != nil {
		return "", fmt.Errorf("tugas tidak ditemukan")
	}
	if role == "teacher" && owner != actor {
		return "", fmt.Errorf("tugas bukan milik Anda")
	}
	var school string
	_ = s.db.QueryRowContext(ctx, "SELECT name FROM organizations WHERE id=1").Scan(&school)
	rows, err := s.db.QueryContext(ctx, `SELECT u.display_name,COALESCE(ts.body_text,''),ts.score,COALESCE(ts.feedback,''),ts.submitted_at
		FROM tugas_submissions ts JOIN users u ON u.id=ts.student_user_id
		WHERE ts.tugas_id=? ORDER BY u.display_name COLLATE NOCASE`, tugasID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\"><title>Rekap Tugas</title>")
	b.WriteString("<style>body{font-family:sans-serif;margin:24px}table{border-collapse:collapse;width:100%}th,td{border:1px solid #333;padding:6px;text-align:left}</style></head><body>")
	b.WriteString("<h1>" + htmlEscape(school) + "</h1>")
	b.WriteString("<h2>Rekap tugas: " + htmlEscape(title) + "</h2>")
	if strings.TrimSpace(body) != "" {
		b.WriteString(RenderBody(body))
	}
	b.WriteString("<table><thead><tr><th>No</th><th>Siswa</th><th>Jawaban</th><th>Nilai</th><th>Dikirim</th></tr></thead><tbody>")
	n := 0
	for rows.Next() {
		n++
		var name, text, feedback, submitted string
		var score sql.NullFloat64
		if err = rows.Scan(&name, &text, &score, &feedback, &submitted); err != nil {
			return "", err
		}
		scoreText := "—"
		if score.Valid {
			scoreText = fmt.Sprintf("%.2f", score.Float64)
		}
		b.WriteString(fmt.Sprintf("<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>",
			n, htmlEscape(name), htmlEscape(text), htmlEscape(scoreText), htmlEscape(submitted)))
	}
	b.WriteString("</tbody></table></body></html>")
	return b.String(), rows.Err()
}

func htmlEscape(s string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return replacer.Replace(s)
}

func (s *Service) ListBanners(ctx context.Context, activeOnly bool) ([]Banner, error) {
	q := "SELECT id,title,image_path,link_url,sort_order,active FROM banners"
	if activeOnly {
		q += " WHERE active=1"
	}
	q += " ORDER BY sort_order, id"
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Banner{}
	for rows.Next() {
		var b Banner
		var active int
		if err = rows.Scan(&b.ID, &b.Title, &b.ImagePath, &b.LinkURL, &b.SortOrder, &active); err != nil {
			return nil, err
		}
		b.Active = active == 1
		items = append(items, b)
	}
	return items, rows.Err()
}
