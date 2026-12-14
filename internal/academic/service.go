package academic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var ErrNotFound = errors.New("data tidak ditemukan")
var kinds = map[string]bool{"level": true, "class": true, "subject": true, "major": true, "room": true, "school-session": true, "exam-type": true, "religion": true}

type Service struct {
	db      *sql.DB
	dataDir string
}

func New(db *sql.DB, dataDir ...string) *Service {
	s := &Service{db: db}
	if len(dataDir) > 0 {
		s.dataDir = dataDir[0]
	}
	return s
}

type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func requireAdmin(ctx context.Context, q queryRower, actorID int64) error {
	var role string
	if err := q.QueryRowContext(ctx, "SELECT role FROM users WHERE id=? AND active=1", actorID).Scan(&role); err != nil || role != "admin" {
		return fmt.Errorf("hanya admin aktif yang dapat mengubah data akademik")
	}
	return nil
}

type Master struct {
	ID       int64  `json:"id"`
	Kind     string `json:"kind"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Active   bool   `json:"active"`
	ParentID *int64 `json:"parentId,omitempty"`
}
type MasterInput struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	ParentID *int64 `json:"parentId"`
}
type Student struct {
	ID                int64  `json:"id"`
	UserID            int64  `json:"userId"`
	StudentNumber     string `json:"studentNumber"`
	Username          string `json:"username"`
	DisplayName       string `json:"displayName"`
	Active            bool   `json:"active"`
	ClassID           *int64 `json:"classId,omitempty"`
	ClassName         string `json:"className,omitempty"`
	RoomID            *int64 `json:"roomId,omitempty"`
	RoomName          string `json:"roomName,omitempty"`
	SchoolSessionID   *int64 `json:"schoolSessionId,omitempty"`
	SchoolSessionName string `json:"schoolSessionName,omitempty"`
	Religion          string `json:"religion"`
	PhotoPath         string `json:"photoPath,omitempty"`
}
type StudentInput struct {
	StudentNumber   string `json:"studentNumber"`
	Username        string `json:"username"`
	DisplayName     string `json:"displayName"`
	Password        string `json:"password"`
	ClassID         *int64 `json:"classId"`
	RoomID          *int64 `json:"roomId"`
	SchoolSessionID *int64 `json:"schoolSessionId"`
	Religion        string `json:"religion"`
}
type StudentUpdate struct {
	StudentNumber   string `json:"studentNumber"`
	Username        string `json:"username"`
	DisplayName     string `json:"displayName"`
	ClassID         *int64 `json:"classId"`
	RoomID          *int64 `json:"roomId"`
	SchoolSessionID *int64 `json:"schoolSessionId"`
	Religion        string `json:"religion"`
}
type StudentPage struct {
	Items    []Student `json:"items"`
	Page     int       `json:"page"`
	PageSize int       `json:"pageSize"`
	Total    int       `json:"total"`
	Pages    int       `json:"pages"`
}
type StudentFilter struct {
	Search          string
	ClassID         *int64
	RoomID          *int64
	SchoolSessionID *int64
	Active          *bool
	Page            int
	PageSize        int
}
type ImportError struct {
	Row   int    `json:"row"`
	Error string `json:"error"`
}
type ImportResult struct {
	Imported int           `json:"imported"`
	Errors   []ImportError `json:"errors"`
}

func clean(v string) string { return strings.TrimSpace(v) }
func validKind(kind string) error {
	if !kinds[kind] {
		return fmt.Errorf("jenis master data tidak valid")
	}
	return nil
}
func validateMaster(in *MasterInput) error {
	in.Code, in.Name = strings.ToUpper(clean(in.Code)), clean(in.Name)
	if len(in.Code) < 1 || len(in.Code) > 40 {
		return fmt.Errorf("kode harus 1–40 karakter")
	}
	if len([]rune(in.Name)) < 2 || len([]rune(in.Name)) > 120 {
		return fmt.Errorf("nama harus 2–120 karakter")
	}
	return nil
}

func (s *Service) ListMasters(ctx context.Context, kind string, includeArchived bool) ([]Master, error) {
	if err := validKind(kind); err != nil {
		return nil, err
	}
	if kind == "religion" {
		return s.listReligionMasters(ctx, includeArchived)
	}
	query := "SELECT id,kind,code,name,active,parent_id FROM master_data WHERE kind=?"
	if !includeArchived {
		query += " AND active=1"
	}
	query += " ORDER BY name COLLATE NOCASE,id"
	rows, err := s.db.QueryContext(ctx, query, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Master{}
	for rows.Next() {
		var x Master
		var parent sql.NullInt64
		if err := rows.Scan(&x.ID, &x.Kind, &x.Code, &x.Name, &x.Active, &parent); err != nil {
			return nil, err
		}
		if parent.Valid {
			v := parent.Int64
			x.ParentID = &v
		}
		items = append(items, x)
	}
	return items, rows.Err()
}

func validateMasterParent(ctx context.Context, q queryRower, kind string, parentID *int64) error {
	if parentID == nil || *parentID == 0 {
		return nil
	}
	if kind != "class" {
		return fmt.Errorf("parent hanya didukung untuk master kelas")
	}
	var parentKind string
	var active int
	if err := q.QueryRowContext(ctx, "SELECT kind,active FROM master_data WHERE id=?", *parentID).Scan(&parentKind, &active); err != nil || parentKind != "level" || active != 1 {
		return fmt.Errorf("level induk tidak valid atau sudah diarsipkan")
	}
	return nil
}

func (s *Service) listReligionMasters(ctx context.Context, includeArchived bool) ([]Master, error) {
	query := "SELECT id,code,name,active FROM religion_masters"
	if !includeArchived {
		query += " WHERE active=1"
	}
	query += " ORDER BY name COLLATE NOCASE,id"
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Master{}
	for rows.Next() {
		var x Master
		if err := rows.Scan(&x.ID, &x.Code, &x.Name, &x.Active); err != nil {
			return nil, err
		}
		x.Kind = "religion"
		items = append(items, x)
	}
	return items, rows.Err()
}

// ValidateActiveReligion accepts empty religion; otherwise requires an exact active name match.
func (s *Service) ValidateActiveReligion(ctx context.Context, name string) error {
	return validateActiveReligion(ctx, s.db, name)
}

func validateActiveReligion(ctx context.Context, q queryRower, name string) error {
	name = clean(name)
	if name == "" {
		return nil
	}
	var count int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM religion_masters WHERE name=? AND active=1", name).Scan(&count); err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("agama tidak valid atau sudah diarsipkan")
	}
	return nil
}

func (s *Service) ListStaffRooms(ctx context.Context, userID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT room_id FROM staff_room_assignments WHERE user_id=? ORDER BY room_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Service) SetStaffRooms(ctx context.Context, actorID, userID int64, ids []int64) error {
	var role string
	if err := s.db.QueryRowContext(ctx, `SELECT role FROM users WHERE id=? AND role IN ('proctor','supervisor')`, userID).Scan(&role); err != nil {
		return fmt.Errorf("akun proktor/pengawas tidak ditemukan")
	}
	clean := map[int64]bool{}
	for _, id := range ids {
		if id < 1 {
			return fmt.Errorf("ruang tidak valid")
		}
		clean[id] = true
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actorID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM staff_room_assignments WHERE user_id=?`, userID); err != nil {
		return err
	}
	for id := range clean {
		var valid int
		if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM master_data WHERE id=? AND kind='room' AND active=1`, id).Scan(&valid); err != nil {
			return err
		}
		if valid != 1 {
			return fmt.Errorf("ruang aktif tidak ditemukan")
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO staff_room_assignments(user_id,room_id) VALUES(?,?)`, userID, id); err != nil {
			return err
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,?,?,?,?)`, actorID, "staff.rooms.update", "user", userID, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) ListStaffSessions(ctx context.Context, userID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT school_session_id FROM staff_session_assignments WHERE user_id=? ORDER BY school_session_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Service) SetStaffSessions(ctx context.Context, actorID, userID int64, ids []int64) error {
	var role string
	if err := s.db.QueryRowContext(ctx, `SELECT role FROM users WHERE id=? AND role IN ('proctor','supervisor')`, userID).Scan(&role); err != nil {
		return fmt.Errorf("akun proktor/pengawas tidak ditemukan")
	}
	clean := map[int64]bool{}
	for _, id := range ids {
		if id < 1 {
			return fmt.Errorf("sesi tidak valid")
		}
		clean[id] = true
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actorID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM staff_session_assignments WHERE user_id=?`, userID); err != nil {
		return err
	}
	for id := range clean {
		var valid int
		if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM master_data WHERE id=? AND kind='school-session' AND active=1`, id).Scan(&valid); err != nil {
			return err
		}
		if valid != 1 {
			return fmt.Errorf("sesi aktif tidak ditemukan")
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO staff_session_assignments(user_id,school_session_id) VALUES(?,?)`, userID, id); err != nil {
			return err
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,?,?,?,?)`, actorID, "staff.sessions.update", "user", userID, now); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Service) CreateMaster(ctx context.Context, actor int64, kind string, in MasterInput) (Master, error) {
	if err := validKind(kind); err != nil {
		return Master{}, err
	}
	if err := validateMaster(&in); err != nil {
		return Master{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Master{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actor); err != nil {
		return Master{}, err
	}
	if err = validateMasterParent(ctx, tx, kind, in.ParentID); err != nil {
		return Master{}, err
	}
	var r sql.Result
	if kind == "religion" {
		r, err = tx.ExecContext(ctx, "INSERT INTO religion_masters(code,name,created_at,updated_at) VALUES(?,?,?,?)", in.Code, in.Name, now, now)
	} else {
		r, err = tx.ExecContext(ctx, "INSERT INTO master_data(kind,code,name,parent_id,created_at,updated_at) VALUES(?,?,?,?,?,?)", kind, in.Code, in.Name, in.ParentID, now, now)
	}
	if err != nil {
		return Master{}, fmt.Errorf("kode sudah digunakan atau data tidak valid")
	}
	id, _ := r.LastInsertId()
	_, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'master.create',?,?,?)", actor, "master."+kind, fmt.Sprint(id), now)
	if err != nil {
		return Master{}, err
	}
	if err = tx.Commit(); err != nil {
		return Master{}, err
	}
	return Master{ID: id, Kind: kind, Code: in.Code, Name: in.Name, Active: true, ParentID: in.ParentID}, nil
}

func (s *Service) UpdateMaster(ctx context.Context, actor, id int64, in MasterInput) (Master, error) {
	if err := validateMaster(&in); err != nil {
		return Master{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Master{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actor); err != nil {
		return Master{}, err
	}
	var kind string
	var active bool
	err = tx.QueryRowContext(ctx, "SELECT kind,active FROM master_data WHERE id=?", id).Scan(&kind, &active)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		err = tx.QueryRowContext(ctx, "SELECT active FROM religion_masters WHERE id=?", id).Scan(&active)
		if errors.Is(err, sql.ErrNoRows) {
			return Master{}, ErrNotFound
		}
		if err != nil {
			return Master{}, err
		}
		kind = "religion"
		if _, err = tx.ExecContext(ctx, "UPDATE religion_masters SET code=?,name=?,updated_at=? WHERE id=?", in.Code, in.Name, now, id); err != nil {
			return Master{}, fmt.Errorf("kode sudah digunakan atau data tidak valid")
		}
	case err != nil:
		return Master{}, err
	default:
		if err = validateMasterParent(ctx, tx, kind, in.ParentID); err != nil {
			return Master{}, err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE master_data SET code=?,name=?,parent_id=?,updated_at=? WHERE id=?", in.Code, in.Name, in.ParentID, now, id); err != nil {
			return Master{}, fmt.Errorf("kode sudah digunakan atau data tidak valid")
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'master.update','master',?,?)", actor, fmt.Sprint(id), now); err != nil {
		return Master{}, err
	}
	if err = tx.Commit(); err != nil {
		return Master{}, err
	}
	return Master{ID: id, Kind: kind, Code: in.Code, Name: in.Name, Active: active, ParentID: in.ParentID}, nil
}

func (s *Service) SetMasterActive(ctx context.Context, actor, id int64, active bool) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actor); err != nil {
		return err
	}
	r, err := tx.ExecContext(ctx, "UPDATE master_data SET active=?,updated_at=? WHERE id=?", active, now, id)
	if err != nil {
		return err
	}
	n, _ := r.RowsAffected()
	if n == 0 {
		r, err = tx.ExecContext(ctx, "UPDATE religion_masters SET active=?,updated_at=? WHERE id=?", active, now, id)
		if err != nil {
			return err
		}
		n, _ = r.RowsAffected()
		if n == 0 {
			return ErrNotFound
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'master.active','master',?,?)", actor, fmt.Sprint(id), now)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Service) ListStudents(ctx context.Context, search string) ([]Student, error) {
	result, err := s.ListStudentsPage(ctx, search, 1, 500)
	return result.Items, err
}
func (s *Service) ListStudentsPage(ctx context.Context, search string, page, pageSize int) (StudentPage, error) {
	return s.FilterStudents(ctx, StudentFilter{Search: search, Page: page, PageSize: pageSize})
}
func (s *Service) FilterStudents(ctx context.Context, filter StudentFilter) (StudentPage, error) {
	page, pageSize := filter.Page, filter.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 25
	}
	result := StudentPage{Items: []Student{}, Page: page, PageSize: pageSize}
	search := clean(filter.Search)
	like := "%" + search + "%"
	classID := int64(0)
	if filter.ClassID != nil {
		classID = *filter.ClassID
	}
	roomID := int64(0)
	if filter.RoomID != nil {
		roomID = *filter.RoomID
	}
	schoolSessionID := int64(0)
	if filter.SchoolSessionID != nil {
		schoolSessionID = *filter.SchoolSessionID
	}
	active := -1
	if filter.Active != nil {
		if *filter.Active {
			active = 1
		} else {
			active = 0
		}
	}
	where := ` WHERE (?='' OR s.student_number LIKE ? OR u.display_name LIKE ? OR u.username LIKE ?) AND (?=0 OR s.class_id=?) AND (?=0 OR s.room_id=?) AND (?=0 OR s.school_session_id=?) AND (?=-1 OR u.active=?)`
	args := []any{search, like, like, like, classID, classID, roomID, roomID, schoolSessionID, schoolSessionID, active, active}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM students s JOIN users u ON u.id=s.user_id`+where, args...).Scan(&result.Total); err != nil {
		return result, err
	}
	result.Pages = (result.Total + pageSize - 1) / pageSize
	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := s.db.QueryContext(ctx, `SELECT s.id,u.id,s.student_number,u.username,u.display_name,u.active,s.class_id,COALESCE(class.name,''),s.room_id,COALESCE(room.name,''),s.school_session_id,COALESCE(session.name,''),s.religion,COALESCE(s.photo_path,'') FROM students s JOIN users u ON u.id=s.user_id LEFT JOIN master_data class ON class.id=s.class_id LEFT JOIN master_data room ON room.id=s.room_id LEFT JOIN master_data session ON session.id=s.school_session_id`+where+` ORDER BY u.display_name COLLATE NOCASE LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var x Student
		var class, room, schoolSession sql.NullInt64
		if err := rows.Scan(&x.ID, &x.UserID, &x.StudentNumber, &x.Username, &x.DisplayName, &x.Active, &class, &x.ClassName, &room, &x.RoomName, &schoolSession, &x.SchoolSessionName, &x.Religion, &x.PhotoPath); err != nil {
			return result, err
		}
		if class.Valid {
			x.ClassID = &class.Int64
		}
		if room.Valid {
			x.RoomID = &room.Int64
		}
		if schoolSession.Valid {
			x.SchoolSessionID = &schoolSession.Int64
		}
		result.Items = append(result.Items, x)
	}
	return result, rows.Err()
}
func (s *Service) ImportStudents(ctx context.Context, actor int64, rows []StudentInput) (ImportResult, error) {
	result := ImportResult{Errors: []ImportError{}}
	if err := requireAdmin(ctx, s.db, actor); err != nil {
		return result, err
	}
	if len(rows) == 0 || len(rows) > 500 {
		return result, fmt.Errorf("impor harus berisi 1–500 baris")
	}
	for i, row := range rows {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if _, err := s.CreateStudent(ctx, actor, row); err != nil {
			result.Errors = append(result.Errors, ImportError{Row: i + 2, Error: err.Error()})
		} else {
			result.Imported++
		}
	}
	return result, nil
}
func normalizeStudent(in *StudentUpdate) error {
	in.StudentNumber = clean(in.StudentNumber)
	in.Username = strings.ToLower(clean(in.Username))
	in.DisplayName = clean(in.DisplayName)
	in.Religion = clean(in.Religion)
	if len(in.StudentNumber) < 1 || len(in.StudentNumber) > 40 {
		return fmt.Errorf("nomor induk harus 1–40 karakter")
	}
	if len(in.Username) < 3 || len(in.Username) > 64 {
		return fmt.Errorf("username harus 3–64 karakter")
	}
	if len([]rune(in.DisplayName)) < 2 || len([]rune(in.DisplayName)) > 120 {
		return fmt.Errorf("nama harus 2–120 karakter")
	}
	if len([]rune(in.Religion)) > 50 {
		return fmt.Errorf("agama maksimal 50 karakter")
	}
	return nil
}

func validatePlacement(tx *sql.Tx, id *int64, kind string) error {
	if id == nil {
		return nil
	}
	var actualKind string
	var active bool
	if err := tx.QueryRow("SELECT kind,active FROM master_data WHERE id=?", *id).Scan(&actualKind, &active); err != nil || actualKind != kind || !active {
		return fmt.Errorf("%s siswa tidak valid atau sudah diarsipkan", kind)
	}
	return nil
}
func (s *Service) UpdateStudent(ctx context.Context, actor, id int64, in StudentUpdate) (Student, error) {
	if err := normalizeStudent(&in); err != nil {
		return Student{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Student{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actor); err != nil {
		return Student{}, err
	}
	if err = validatePlacement(tx, in.ClassID, "class"); err != nil {
		return Student{}, err
	}
	if err = validatePlacement(tx, in.RoomID, "room"); err != nil {
		return Student{}, err
	}
	if err = validatePlacement(tx, in.SchoolSessionID, "school-session"); err != nil {
		return Student{}, err
	}
	if err = validateActiveReligion(ctx, tx, in.Religion); err != nil {
		return Student{}, err
	}
	var uid int64
	var active bool
	if err = tx.QueryRowContext(ctx, "SELECT s.user_id,u.active FROM students s JOIN users u ON u.id=s.user_id WHERE s.id=?", id).Scan(&uid, &active); err != nil {
		return Student{}, ErrNotFound
	}
	if _, err = tx.ExecContext(ctx, "UPDATE users SET username=?,display_name=? WHERE id=?", in.Username, in.DisplayName, uid); err != nil {
		return Student{}, fmt.Errorf("username sudah digunakan atau data tidak valid")
	}
	if _, err = tx.ExecContext(ctx, "UPDATE students SET student_number=?,class_id=?,room_id=?,school_session_id=?,religion=?,updated_at=? WHERE id=?", in.StudentNumber, in.ClassID, in.RoomID, in.SchoolSessionID, in.Religion, now, id); err != nil {
		return Student{}, fmt.Errorf("nomor induk sudah digunakan atau data tidak valid")
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'student.update','student',?,?)", actor, fmt.Sprint(id), now); err != nil {
		return Student{}, err
	}
	if err = tx.Commit(); err != nil {
		return Student{}, err
	}
	return Student{ID: id, UserID: uid, StudentNumber: in.StudentNumber, Username: in.Username, DisplayName: in.DisplayName, Active: active, ClassID: in.ClassID, RoomID: in.RoomID, SchoolSessionID: in.SchoolSessionID, Religion: in.Religion}, nil
}
func (s *Service) CreateStudent(ctx context.Context, actor int64, in StudentInput) (Student, error) {
	in.StudentNumber = clean(in.StudentNumber)
	in.Username = strings.ToLower(clean(in.Username))
	in.DisplayName = clean(in.DisplayName)
	in.Religion = clean(in.Religion)
	if len(in.StudentNumber) < 1 || len(in.StudentNumber) > 40 {
		return Student{}, fmt.Errorf("nomor induk harus 1–40 karakter")
	}
	if len(in.Username) < 3 || len(in.Username) > 64 {
		return Student{}, fmt.Errorf("username harus 3–64 karakter")
	}
	if len([]rune(in.DisplayName)) < 2 || len([]rune(in.DisplayName)) > 120 || len(in.Password) < 8 || len(in.Password) > 72 {
		return Student{}, fmt.Errorf("nama harus 2–120 karakter dan password 8–72 byte")
	}
	if len([]rune(in.Religion)) > 50 {
		return Student{}, fmt.Errorf("agama maksimal 50 karakter")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return Student{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Student{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actor); err != nil {
		return Student{}, err
	}
	if err = validatePlacement(tx, in.ClassID, "class"); err != nil {
		return Student{}, err
	}
	if err = validatePlacement(tx, in.RoomID, "room"); err != nil {
		return Student{}, err
	}
	if err = validatePlacement(tx, in.SchoolSessionID, "school-session"); err != nil {
		return Student{}, err
	}
	if err = validateActiveReligion(ctx, tx, in.Religion); err != nil {
		return Student{}, err
	}
	r, err := tx.ExecContext(ctx, "INSERT INTO users(organization_id,username,display_name,password_hash,role,created_at) VALUES(1,?,?,?,'student',?)", in.Username, in.DisplayName, string(hash), now)
	if err != nil {
		return Student{}, fmt.Errorf("username sudah digunakan atau data tidak valid")
	}
	uid, _ := r.LastInsertId()
	r, err = tx.ExecContext(ctx, "INSERT INTO students(user_id,student_number,class_id,room_id,school_session_id,religion,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)", uid, in.StudentNumber, in.ClassID, in.RoomID, in.SchoolSessionID, in.Religion, now, now)
	if err != nil {
		return Student{}, fmt.Errorf("nomor induk sudah digunakan atau data tidak valid")
	}
	id, _ := r.LastInsertId()
	_, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'student.create','student',?,?)", actor, fmt.Sprint(id), now)
	if err != nil {
		return Student{}, err
	}
	if err = tx.Commit(); err != nil {
		return Student{}, err
	}
	return Student{ID: id, UserID: uid, StudentNumber: in.StudentNumber, Username: in.Username, DisplayName: in.DisplayName, Active: true, ClassID: in.ClassID, RoomID: in.RoomID, SchoolSessionID: in.SchoolSessionID, Religion: in.Religion}, nil
}
func (s *Service) SetStudentActive(ctx context.Context, actor, id int64, active bool) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actor); err != nil {
		return err
	}
	var uid int64
	if err = tx.QueryRowContext(ctx, "SELECT user_id FROM students WHERE id=?", id).Scan(&uid); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE users SET active=? WHERE id=?", active, uid); err != nil {
		return err
	}
	if !active {
		if _, err = tx.ExecContext(ctx, "DELETE FROM app_sessions WHERE user_id=?", uid); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'student.active','student',?,?)", actor, fmt.Sprint(id), now)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) UploadStudentPhoto(ctx context.Context, actor, studentID int64, filename string, r io.Reader) (string, error) {
	if err := requireAdmin(ctx, s.db, actor); err != nil {
		return "", err
	}
	if strings.TrimSpace(s.dataDir) == "" {
		return "", fmt.Errorf("direktori data belum dikonfigurasi untuk foto")
	}
	filename = filepath.Base(strings.TrimSpace(filename))
	ext := strings.ToLower(filepath.Ext(filename))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" {
		return "", fmt.Errorf("foto harus jpg/png/webp")
	}
	data, err := io.ReadAll(io.LimitReader(r, (2<<20)+1))
	if err != nil || len(data) == 0 || len(data) > 2<<20 {
		return "", fmt.Errorf("ukuran foto tidak valid (maks 2MB)")
	}
	var oldPath string
	if err = s.db.QueryRowContext(ctx, "SELECT COALESCE(photo_path,'') FROM students WHERE id=?", studentID).Scan(&oldPath); err != nil {
		return "", ErrNotFound
	}
	dir := filepath.Join(s.dataDir, "files", "photos")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	rel := filepath.ToSlash(filepath.Join("files", "photos", fmt.Sprintf("%d%s", studentID, ext)))
	abs := filepath.Join(s.dataDir, filepath.FromSlash(rel))
	tmp := abs + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
	if err = os.WriteFile(tmp, data, 0600); err != nil {
		return "", fmt.Errorf("gagal menyimpan foto")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err = s.db.ExecContext(ctx, "UPDATE students SET photo_path=?,updated_at=? WHERE id=?", rel, now, studentID); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err = os.Rename(tmp, abs); err != nil {
		_ = os.Remove(tmp)
		// Best-effort rollback of path if final place failed.
		_, _ = s.db.ExecContext(ctx, "UPDATE students SET photo_path=?,updated_at=? WHERE id=?", oldPath, now, studentID)
		return "", fmt.Errorf("gagal menempatkan foto")
	}
	if oldPath != "" && oldPath != rel {
		_ = os.Remove(filepath.Join(s.dataDir, filepath.FromSlash(oldPath)))
	}
	return rel, nil
}
