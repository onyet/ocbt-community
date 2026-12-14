package print

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"time"
)

type Service struct{ db *sql.DB }

func New(db *sql.DB) *Service { return &Service{db: db} }

type StudentRow struct {
	StudentNumber string `json:"studentNumber"`
	DisplayName   string `json:"displayName"`
	Username      string `json:"username"`
	ClassName     string `json:"className"`
	RoomName      string `json:"roomName"`
	SessionName   string `json:"sessionName"`
}

type Document struct {
	Title       string       `json:"title"`
	SchoolName  string       `json:"schoolName"`
	ExamTitle   string       `json:"examTitle,omitempty"`
	RoomName    string       `json:"roomName,omitempty"`
	SessionName string       `json:"sessionName,omitempty"`
	GeneratedAt time.Time    `json:"generatedAt"`
	Count       int          `json:"count"`
	Students    []StudentRow `json:"students"`
	HTML        string       `json:"html"`
}

func (s *Service) schoolName(ctx context.Context) (string, error) {
	var name string
	err := s.db.QueryRowContext(ctx, "SELECT name FROM organizations WHERE id=1").Scan(&name)
	if err != nil {
		return "", fmt.Errorf("profil sekolah belum dikonfigurasi")
	}
	return name, nil
}

func (s *Service) ensurePrintAccess(ctx context.Context, actorID int64, role string, roomID, sessionID *int64) error {
	var actual string
	if err := s.db.QueryRowContext(ctx, "SELECT role FROM users WHERE id=? AND active=1", actorID).Scan(&actual); err != nil || actual != role {
		return fmt.Errorf("akun atau peran petugas tidak valid")
	}
	if actual == "admin" {
		return nil
	}
	if actual != "proctor" && actual != "supervisor" {
		return fmt.Errorf("akses cetak ditolak")
	}
	if roomID != nil {
		var ok int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM staff_room_assignments WHERE user_id=? AND room_id=?`, actorID, *roomID).Scan(&ok); err != nil {
			return err
		}
		if ok != 1 {
			return fmt.Errorf("ruang di luar penugasan petugas")
		}
	}
	if sessionID != nil {
		var ok int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM staff_session_assignments WHERE user_id=? AND school_session_id=?`, actorID, *sessionID).Scan(&ok); err != nil {
			return err
		}
		if ok != 1 {
			return fmt.Errorf("sesi di luar penugasan petugas")
		}
	}
	if roomID == nil && sessionID == nil {
		return fmt.Errorf("petugas harus memilih ruang atau sesi yang ditugaskan")
	}
	return nil
}

func (s *Service) Kartu(ctx context.Context, actorID int64, role string, classID int64) (Document, error) {
	if classID < 1 {
		return Document{}, fmt.Errorf("kelas tidak valid")
	}
	if role != "admin" {
		return Document{}, fmt.Errorf("kartu peserta hanya dapat dicetak admin")
	}
	var actual string
	if err := s.db.QueryRowContext(ctx, "SELECT role FROM users WHERE id=? AND active=1", actorID).Scan(&actual); err != nil || actual != "admin" {
		return Document{}, fmt.Errorf("akses cetak ditolak")
	}
	school, err := s.schoolName(ctx)
	if err != nil {
		return Document{}, err
	}
	var className string
	if err = s.db.QueryRowContext(ctx, `SELECT name FROM master_data WHERE id=? AND kind='class'`, classID).Scan(&className); err != nil {
		return Document{}, fmt.Errorf("kelas tidak ditemukan")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT s.student_number,u.display_name,u.username,COALESCE(room.name,''),COALESCE(session.name,'')
		FROM students s JOIN users u ON u.id=s.user_id
		LEFT JOIN master_data room ON room.id=s.room_id
		LEFT JOIN master_data session ON session.id=s.school_session_id
		WHERE s.class_id=? AND u.active=1
		ORDER BY u.display_name COLLATE NOCASE`, classID)
	if err != nil {
		return Document{}, err
	}
	defer rows.Close()
	students := []StudentRow{}
	for rows.Next() {
		var item StudentRow
		item.ClassName = className
		if err := rows.Scan(&item.StudentNumber, &item.DisplayName, &item.Username, &item.RoomName, &item.SessionName); err != nil {
			return Document{}, err
		}
		students = append(students, item)
	}
	doc := Document{
		Title: "Kartu Peserta Ujian", SchoolName: school, GeneratedAt: time.Now().UTC(),
		Count: len(students), Students: students,
	}
	doc.HTML = renderHTML(doc, className)
	return doc, rows.Err()
}

func (s *Service) Hadir(ctx context.Context, actorID int64, role string, examID, roomID, sessionID int64) (Document, error) {
	if examID < 1 {
		return Document{}, fmt.Errorf("ujian tidak valid")
	}
	var roomPtr, sessionPtr *int64
	if roomID > 0 {
		roomPtr = &roomID
	}
	if sessionID > 0 {
		sessionPtr = &sessionID
	}
	if err := s.ensurePrintAccess(ctx, actorID, role, roomPtr, sessionPtr); err != nil {
		return Document{}, err
	}
	school, err := s.schoolName(ctx)
	if err != nil {
		return Document{}, err
	}
	var examTitle string
	if err = s.db.QueryRowContext(ctx, `SELECT title FROM exams WHERE id=?`, examID).Scan(&examTitle); err != nil {
		return Document{}, fmt.Errorf("ujian tidak ditemukan")
	}
	query := `SELECT s.student_number,u.display_name,u.username,COALESCE(class.name,''),COALESCE(room.name,''),COALESCE(session.name,'')
		FROM students s JOIN users u ON u.id=s.user_id
		LEFT JOIN master_data class ON class.id=s.class_id
		LEFT JOIN master_data room ON room.id=s.room_id
		LEFT JOIN master_data session ON session.id=s.school_session_id
		WHERE u.active=1
		AND EXISTS(SELECT 1 FROM exam_classes ec WHERE ec.exam_id=? AND ec.class_id=s.class_id)
		AND (NOT EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=?) OR EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=? AND er.room_id=s.room_id))
		AND (NOT EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=?) OR EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=? AND es.school_session_id=s.school_session_id))`
	args := []any{examID, examID, examID, examID, examID}
	if roomID > 0 {
		query += " AND s.room_id=?"
		args = append(args, roomID)
	}
	if sessionID > 0 {
		query += " AND s.school_session_id=?"
		args = append(args, sessionID)
	}
	query += " ORDER BY u.display_name COLLATE NOCASE"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return Document{}, err
	}
	defer rows.Close()
	students := []StudentRow{}
	for rows.Next() {
		var item StudentRow
		if err := rows.Scan(&item.StudentNumber, &item.DisplayName, &item.Username, &item.ClassName, &item.RoomName, &item.SessionName); err != nil {
			return Document{}, err
		}
		students = append(students, item)
	}
	var roomName, sessionName string
	if roomID > 0 {
		_ = s.db.QueryRowContext(ctx, `SELECT name FROM master_data WHERE id=?`, roomID).Scan(&roomName)
	}
	if sessionID > 0 {
		_ = s.db.QueryRowContext(ctx, `SELECT name FROM master_data WHERE id=?`, sessionID).Scan(&sessionName)
	}
	doc := Document{
		Title: "Daftar Hadir Ujian", SchoolName: school, ExamTitle: examTitle,
		RoomName: roomName, SessionName: sessionName, GeneratedAt: time.Now().UTC(),
		Count: len(students), Students: students,
	}
	doc.HTML = renderHTML(doc, examTitle)
	return doc, rows.Err()
}

func (s *Service) BeritaAcara(ctx context.Context, actorID int64, role string, examID, roomID, sessionID int64) (Document, error) {
	doc, err := s.Hadir(ctx, actorID, role, examID, roomID, sessionID)
	if err != nil {
		return Document{}, err
	}
	doc.Title = "Berita Acara Ujian"
	doc.HTML = renderHTML(doc, doc.ExamTitle)
	return doc, nil
}

// SoalJawaban renders exam questions (and optional keys) as printable HTML.
func (s *Service) SoalJawaban(ctx context.Context, actorID int64, role string, examID int64, withKeys bool) (Document, error) {
	if examID < 1 {
		return Document{}, fmt.Errorf("ujian tidak valid")
	}
	var actual string
	if err := s.db.QueryRowContext(ctx, "SELECT role FROM users WHERE id=? AND active=1", actorID).Scan(&actual); err != nil || actual != role {
		return Document{}, fmt.Errorf("akses cetak ditolak")
	}
	if actual != "admin" && actual != "teacher" && actual != "proctor" {
		return Document{}, fmt.Errorf("akses cetak ditolak")
	}
	school, err := s.schoolName(ctx)
	if err != nil {
		return Document{}, err
	}
	var title, snapshot string
	var owner int64
	err = s.db.QueryRowContext(ctx, `SELECT e.title,e.snapshot_json,e.created_by FROM exams e WHERE e.id=?`, examID).Scan(&title, &snapshot, &owner)
	if err != nil {
		return Document{}, fmt.Errorf("ujian tidak ditemukan")
	}
	if actual == "teacher" && owner != actorID {
		return Document{}, fmt.Errorf("ujian bukan milik Anda")
	}
	doc := Document{
		Title: "Naskah Soal", SchoolName: school, ExamTitle: title, GeneratedAt: time.Now().UTC(),
	}
	if withKeys {
		doc.Title = "Naskah Soal & Kunci"
	}
	doc.HTML = renderSoalHTML(doc, snapshot, withKeys)
	return doc, nil
}

func renderSoalHTML(doc Document, snapshot string, withKeys bool) string {
	type opt struct {
		Label   string `json:"label"`
		Content string `json:"content"`
		Correct bool   `json:"correct"`
	}
	type q struct {
		Kind    string  `json:"kind"`
		Prompt  string  `json:"prompt"`
		Options []opt   `json:"options"`
		Weight  float64 `json:"weight"`
	}
	var questions []q
	_ = jsonUnmarshal(snapshot, &questions)
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\"><title>")
	b.WriteString(html.EscapeString(doc.Title))
	b.WriteString("</title><style>body{font-family:sans-serif;margin:24px}ol{padding-left:1.2rem}.opts{margin:4px 0 12px 0}.key{color:#060}</style></head><body>")
	b.WriteString("<h1>" + html.EscapeString(doc.SchoolName) + "</h1>")
	b.WriteString("<h2>" + html.EscapeString(doc.Title) + "</h2>")
	b.WriteString("<p>" + html.EscapeString(doc.ExamTitle) + "</p><ol>")
	for _, item := range questions {
		b.WriteString("<li><div>" + html.EscapeString(item.Prompt) + "</div>")
		if item.Kind == "multiple-choice" {
			b.WriteString("<div class=\"opts\">")
			for _, o := range item.Options {
				line := html.EscapeString(o.Label) + ". " + html.EscapeString(o.Content)
				if withKeys && o.Correct {
					line = "<strong class=\"key\">" + line + " ✓</strong>"
				}
				b.WriteString("<div>" + line + "</div>")
			}
			b.WriteString("</div>")
		} else {
			b.WriteString("<p><em>Esai</em></p>")
		}
		b.WriteString("</li>")
	}
	b.WriteString("</ol></body></html>")
	return b.String()
}

func jsonUnmarshal(raw string, dest any) error {
	return json.Unmarshal([]byte(raw), dest)
}

type AttemptAnswerRow struct {
	Position   int64
	Kind       string
	Prompt     string
	Answer     string
	CorrectKey string
	Displayed  bool
}

type AttemptAnswersInput struct {
	ExamTitle   string
	StudentName string
	Username    string
	SubmittedAt string
	WithKeys    bool
	Items       []AttemptAnswerRow
}

// AttemptJawaban builds print-ready HTML for one participant's answers.
func (s *Service) AttemptJawaban(ctx context.Context, actorID int64, role string, in AttemptAnswersInput) (Document, error) {
	var actual string
	if err := s.db.QueryRowContext(ctx, "SELECT role FROM users WHERE id=? AND active=1", actorID).Scan(&actual); err != nil || actual != role {
		return Document{}, fmt.Errorf("akses cetak ditolak")
	}
	if actual != "admin" && actual != "teacher" {
		return Document{}, fmt.Errorf("akses cetak ditolak")
	}
	school, err := s.schoolName(ctx)
	if err != nil {
		return Document{}, err
	}
	doc := Document{
		Title:       "Jawaban Peserta",
		SchoolName:  school,
		ExamTitle:   in.ExamTitle,
		GeneratedAt: time.Now().UTC(),
		Count:       len(in.Items),
	}
	doc.HTML = renderAttemptAnswersHTML(doc, in)
	return doc, nil
}

func renderAttemptAnswersHTML(doc Document, in AttemptAnswersInput) string {
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\"><title>")
	b.WriteString(html.EscapeString(doc.Title))
	b.WriteString("</title><style>body{font-family:sans-serif;margin:24px}ol{padding-left:1.2rem}.meta{margin:0 0 12px}.ans{margin:4px 0 10px}.key{color:#060}.hidden{color:#666;font-style:italic}</style></head><body>")
	b.WriteString("<h1>" + html.EscapeString(doc.SchoolName) + "</h1>")
	b.WriteString("<h2>" + html.EscapeString(doc.Title) + "</h2>")
	b.WriteString("<p class=\"meta\">Ujian: " + html.EscapeString(in.ExamTitle) + "</p>")
	b.WriteString("<p class=\"meta\">Peserta: " + html.EscapeString(in.StudentName) + " (" + html.EscapeString(in.Username) + ")</p>")
	if in.SubmittedAt != "" {
		b.WriteString("<p class=\"meta\">Dikirim: " + html.EscapeString(in.SubmittedAt) + "</p>")
	}
	b.WriteString("<ol>")
	for _, item := range in.Items {
		b.WriteString("<li>")
		b.WriteString("<div><strong>" + html.EscapeString(item.Kind) + "</strong> · " + html.EscapeString(item.Prompt) + "</div>")
		if !item.Displayed {
			b.WriteString("<div class=\"hidden\">Tidak ditampilkan pada attempt</div>")
		}
		ans := strings.TrimSpace(item.Answer)
		if ans == "" {
			ans = "(kosong)"
		}
		b.WriteString("<div class=\"ans\">Jawaban: " + html.EscapeString(ans) + "</div>")
		if in.WithKeys && strings.TrimSpace(item.CorrectKey) != "" {
			b.WriteString("<div class=\"key\">Kunci: " + html.EscapeString(item.CorrectKey) + "</div>")
		}
		b.WriteString("</li>")
	}
	b.WriteString("</ol></body></html>")
	return b.String()
}

func renderHTML(doc Document, subtitle string) string {
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\"><title>")
	b.WriteString(html.EscapeString(doc.Title))
	b.WriteString("</title><style>body{font-family:sans-serif;margin:24px}table{border-collapse:collapse;width:100%}th,td{border:1px solid #333;padding:6px;text-align:left}h1,h2{margin:0 0 8px}</style></head><body>")
	b.WriteString("<h1>" + html.EscapeString(doc.SchoolName) + "</h1>")
	b.WriteString("<h2>" + html.EscapeString(doc.Title) + "</h2>")
	if subtitle != "" {
		b.WriteString("<p>" + html.EscapeString(subtitle) + "</p>")
	}
	if doc.ExamTitle != "" && doc.ExamTitle != subtitle {
		b.WriteString("<p>Ujian: " + html.EscapeString(doc.ExamTitle) + "</p>")
	}
	if doc.RoomName != "" {
		b.WriteString("<p>Ruang: " + html.EscapeString(doc.RoomName) + "</p>")
	}
	if doc.SessionName != "" {
		b.WriteString("<p>Sesi: " + html.EscapeString(doc.SessionName) + "</p>")
	}
	b.WriteString(fmt.Sprintf("<p>Jumlah peserta: %d</p>", doc.Count))
	b.WriteString("<table><thead><tr><th>No</th><th>NIS</th><th>Nama</th><th>Username</th><th>Kelas</th></tr></thead><tbody>")
	for i, row := range doc.Students {
		b.WriteString(fmt.Sprintf("<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>",
			i+1,
			html.EscapeString(row.StudentNumber),
			html.EscapeString(row.DisplayName),
			html.EscapeString(row.Username),
			html.EscapeString(row.ClassName),
		))
	}
	b.WriteString("</tbody></table></body></html>")
	return b.String()
}
