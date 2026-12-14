package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var ErrNotConfigured = errors.New("OCBT belum dikonfigurasi")
var ErrAlreadyConfigured = errors.New("setup awal sudah selesai")
var ErrInvalidCredentials = errors.New("username atau password salah")

type Service struct {
	db      *sql.DB
	dataDir string
	now     func() time.Time
}

func New(db *sql.DB) *Service { return &Service{db: db, now: time.Now} }

func (s *Service) SetDataDir(dir string) { s.dataDir = strings.TrimSpace(dir) }

type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func requireAdmin(ctx context.Context, q queryRower, actorID int64) error {
	var role string
	if err := q.QueryRowContext(ctx, "SELECT role FROM users WHERE id=? AND active=1", actorID).Scan(&role); err != nil || role != "admin" {
		return fmt.Errorf("hanya admin aktif yang dapat mengelola akun atau profil sekolah")
	}
	return nil
}

type SetupInput struct {
	SchoolName string `json:"schoolName"`
	Timezone   string `json:"timezone"`
	AdminName  string `json:"adminName"`
	Username   string `json:"username"`
	Password   string `json:"password"`
}
type SetupStatus struct {
	Configured bool   `json:"configured"`
	SchoolName string `json:"schoolName,omitempty"`
	Timezone   string `json:"timezone,omitempty"`
}
type SchoolProfile struct {
	Name                      string  `json:"name"`
	Timezone                  string  `json:"timezone"`
	Address                   string  `json:"address"`
	Phone                     string  `json:"phone"`
	Email                     string  `json:"email"`
	PrincipalName             string  `json:"principalName"`
	LogoPath                  string  `json:"logoPath,omitempty"`
	DefaultDurationMinutes    int     `json:"defaultDurationMinutes"`
	DefaultPassingScore       float64 `json:"defaultPassingScore"`
	DefaultRandomizeQuestions bool    `json:"defaultRandomizeQuestions"`
	DefaultRandomizeOptions   bool    `json:"defaultRandomizeOptions"`
	ExamRulesText             string  `json:"examRulesText"`
}
type User struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	Active      bool   `json:"active"`
	StaffNumber string `json:"staffNumber"`
	Gender      string `json:"gender"`
	BirthPlace  string `json:"birthPlace"`
	BirthDate   string `json:"birthDate"`
	Phone       string `json:"phone"`
	Email       string `json:"email"`
	Address     string `json:"address"`
}
type AccountInput struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	Password    string `json:"password"`
	StaffNumber string `json:"staffNumber"`
	Gender      string `json:"gender"`
	BirthPlace  string `json:"birthPlace"`
	BirthDate   string `json:"birthDate"`
	Phone       string `json:"phone"`
	Email       string `json:"email"`
	Address     string `json:"address"`
}
type Session struct {
	User      User      `json:"user"`
	Token     string    `json:"-"`
	CSRF      string    `json:"csrf"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func clean(value string) string { return strings.TrimSpace(value) }
func validateSetup(in *SetupInput) error {
	in.SchoolName = clean(in.SchoolName)
	in.Timezone = clean(in.Timezone)
	in.AdminName = clean(in.AdminName)
	in.Username = strings.ToLower(clean(in.Username))
	if len([]rune(in.SchoolName)) < 2 || len([]rune(in.SchoolName)) > 160 {
		return fmt.Errorf("nama sekolah harus 2–160 karakter")
	}
	if _, err := time.LoadLocation(in.Timezone); err != nil {
		return fmt.Errorf("zona waktu tidak valid")
	}
	if len([]rune(in.AdminName)) < 2 || len([]rune(in.AdminName)) > 120 {
		return fmt.Errorf("nama admin harus 2–120 karakter")
	}
	if len(in.Username) < 3 || len(in.Username) > 64 {
		return fmt.Errorf("username harus 3–64 karakter")
	}
	for _, r := range in.Username {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return fmt.Errorf("username hanya boleh berisi huruf kecil, angka, titik, garis bawah, atau tanda minus")
		}
	}
	if len(in.Password) < 10 || len(in.Password) > 72 {
		return fmt.Errorf("password harus 10–72 byte")
	}
	return nil
}

type PublicSchoolInfo struct {
	Configured bool   `json:"configured"`
	SchoolName string `json:"schoolName,omitempty"`
	Timezone   string `json:"timezone,omitempty"`
	LogoPath   string `json:"logoPath,omitempty"`
	// RegistrationEnabled controls whether the public sign-up form is offered.
	RegistrationEnabled bool `json:"registrationEnabled"`
}

func (s *Service) Status(ctx context.Context) (SetupStatus, error) {
	var result SetupStatus
	err := s.db.QueryRowContext(ctx, "SELECT name,timezone FROM organizations WHERE id=1").Scan(&result.SchoolName, &result.Timezone)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	result.Configured = true
	return result, nil
}

func (s *Service) PublicInfo(ctx context.Context) (PublicSchoolInfo, error) {
	var info PublicSchoolInfo
	err := s.db.QueryRowContext(ctx, "SELECT name,timezone,COALESCE(logo_path,''),registration_enabled FROM organizations WHERE id=1").Scan(&info.SchoolName, &info.Timezone, &info.LogoPath, &info.RegistrationEnabled)
	if errors.Is(err, sql.ErrNoRows) {
		return info, nil
	}
	if err != nil {
		return info, err
	}
	info.Configured = true
	return info, nil
}

// SetRegistrationEnabled lets an admin show or hide the public registration form.
func (s *Service) SetRegistrationEnabled(ctx context.Context, actor int64, enabled bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actor); err != nil {
		return err
	}
	flag := 0
	action := "registration.disable"
	if enabled {
		flag, action = 1, "registration.enable"
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	if _, err = tx.ExecContext(ctx, "UPDATE organizations SET registration_enabled=?,updated_at=? WHERE id=1", flag, now); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,?,'organization','1',?)", actor, action, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) SchoolProfile(ctx context.Context) (SchoolProfile, error) {
	var p SchoolProfile
	var randQ, randO int
	err := s.db.QueryRowContext(ctx, `SELECT name,timezone,address,phone,email,principal_name,COALESCE(logo_path,''),
		default_duration_minutes,default_passing_score,default_randomize_questions,default_randomize_options,COALESCE(exam_rules_text,'')
		FROM organizations WHERE id=1`).Scan(&p.Name, &p.Timezone, &p.Address, &p.Phone, &p.Email, &p.PrincipalName, &p.LogoPath,
		&p.DefaultDurationMinutes, &p.DefaultPassingScore, &randQ, &randO, &p.ExamRulesText)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotConfigured
	}
	p.DefaultRandomizeQuestions = randQ == 1
	p.DefaultRandomizeOptions = randO == 1
	return p, err
}

func (s *Service) AbsoluteLogo(rel string) (string, error) {
	rel = filepath.ToSlash(filepath.Clean(strings.TrimSpace(rel)))
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" || strings.Contains(rel, "..") || !strings.HasPrefix(rel, "files/branding/") {
		return "", fmt.Errorf("path logo tidak valid")
	}
	if s.dataDir == "" {
		return "", fmt.Errorf("direktori data belum dikonfigurasi")
	}
	return filepath.Join(s.dataDir, filepath.FromSlash(rel)), nil
}

func (s *Service) UploadSchoolLogo(ctx context.Context, actor int64, filename string, r io.Reader) (string, error) {
	if err := requireAdmin(ctx, s.db, actor); err != nil {
		return "", err
	}
	if s.dataDir == "" {
		return "", fmt.Errorf("direktori data belum dikonfigurasi untuk logo")
	}
	filename = filepath.Base(strings.TrimSpace(filename))
	ext := strings.ToLower(filepath.Ext(filename))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" {
		return "", fmt.Errorf("logo harus jpg/png/webp")
	}
	data, err := io.ReadAll(io.LimitReader(r, (2<<20)+1))
	if err != nil || len(data) == 0 || len(data) > 2<<20 {
		return "", fmt.Errorf("ukuran logo tidak valid (maks 2MB)")
	}
	var oldPath string
	_ = s.db.QueryRowContext(ctx, "SELECT COALESCE(logo_path,'') FROM organizations WHERE id=1").Scan(&oldPath)
	dir := filepath.Join(s.dataDir, "files", "branding")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	rel := filepath.ToSlash(filepath.Join("files", "branding", "logo"+ext))
	abs := filepath.Join(s.dataDir, filepath.FromSlash(rel))
	tmp := abs + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
	if err = os.WriteFile(tmp, data, 0600); err != nil {
		return "", fmt.Errorf("gagal menyimpan logo")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err = s.db.ExecContext(ctx, "UPDATE organizations SET logo_path=?,updated_at=? WHERE id=1", rel, now); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err = os.Rename(tmp, abs); err != nil {
		_ = os.Remove(tmp)
		_, _ = s.db.ExecContext(ctx, "UPDATE organizations SET logo_path=?,updated_at=? WHERE id=1", oldPath, now)
		return "", fmt.Errorf("gagal menempatkan logo")
	}
	if oldPath != "" && oldPath != rel {
		_ = os.Remove(filepath.Join(s.dataDir, filepath.FromSlash(oldPath)))
	}
	return rel, nil
}

func (s *Service) UpdateSchoolProfile(ctx context.Context, actor int64, p SchoolProfile) error {
	p.Name, p.Timezone, p.Address, p.Phone, p.Email, p.PrincipalName = clean(p.Name), clean(p.Timezone), clean(p.Address), clean(p.Phone), strings.ToLower(clean(p.Email)), clean(p.PrincipalName)
	p.ExamRulesText = strings.TrimSpace(p.ExamRulesText)
	if len([]rune(p.Name)) < 2 || len([]rune(p.Name)) > 160 {
		return fmt.Errorf("nama sekolah harus 2–160 karakter")
	}
	if _, err := time.LoadLocation(p.Timezone); err != nil {
		return fmt.Errorf("zona waktu tidak valid")
	}
	if len([]rune(p.Address)) > 500 || len(p.Phone) > 40 || len(p.Email) > 160 || len([]rune(p.PrincipalName)) > 120 {
		return fmt.Errorf("detail sekolah terlalu panjang")
	}
	if len([]rune(p.ExamRulesText)) > 20000 {
		return fmt.Errorf("teks aturan ujian terlalu panjang")
	}
	if p.DefaultDurationMinutes < 1 || p.DefaultDurationMinutes > 600 {
		return fmt.Errorf("durasi default harus 1–600 menit")
	}
	if p.DefaultPassingScore < 0 || p.DefaultPassingScore > 100 {
		return fmt.Errorf("KKM default harus 0–100")
	}
	if p.Email != "" && (!strings.Contains(p.Email, "@") || strings.HasPrefix(p.Email, "@") || strings.HasSuffix(p.Email, "@")) {
		return fmt.Errorf("email sekolah tidak valid")
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actor); err != nil {
		return err
	}
	randQ, randO := 0, 0
	if p.DefaultRandomizeQuestions {
		randQ = 1
	}
	if p.DefaultRandomizeOptions {
		randO = 1
	}
	if _, err = tx.ExecContext(ctx, `UPDATE organizations SET name=?,timezone=?,address=?,phone=?,email=?,principal_name=?,updated_at=?,
		default_duration_minutes=?,default_passing_score=?,default_randomize_questions=?,default_randomize_options=?,exam_rules_text=? WHERE id=1`,
		p.Name, p.Timezone, p.Address, p.Phone, p.Email, p.PrincipalName, now,
		p.DefaultDurationMinutes, p.DefaultPassingScore, randQ, randO, p.ExamRulesText); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'school.update','organization','1',?)", actor, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) Setup(ctx context.Context, in SetupInput) error {
	if err := validateSetup(&in); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM organizations").Scan(&exists); err != nil {
		return err
	}
	if exists != 0 {
		return ErrAlreadyConfigured
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	if _, err = tx.ExecContext(ctx, "INSERT INTO organizations(id,name,timezone,created_at) VALUES(1,?,?,?)", in.SchoolName, in.Timezone, now); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO users(organization_id,username,display_name,password_hash,role,created_at) VALUES(1,?,?,?,'admin',?)", in.Username, in.AdminName, string(hash), now)
	if err != nil {
		return err
	}
	id, _ := result.LastInsertId()
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,detail_json,created_at) VALUES(?, 'system.setup', 'organization', '1', '{}', ?)", id, now); err != nil {
		return err
	}
	return tx.Commit()
}

func randomToken() (string, []byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	raw := hex.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	return raw, sum[:], nil
}

func (s *Service) Login(ctx context.Context, username, password string) (Session, error) {
	var user User
	var hash string
	var active bool
	err := s.db.QueryRowContext(ctx, "SELECT id,username,display_name,role,password_hash,active FROM users WHERE organization_id=1 AND username=?", strings.ToLower(clean(username))).Scan(&user.ID, &user.Username, &user.DisplayName, &user.Role, &hash, &active)
	user.Active = active
	if err != nil || !active || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return Session{}, ErrInvalidCredentials
	}
	token, tokenHash, err := randomToken()
	if err != nil {
		return Session{}, err
	}
	csrf, csrfHash, err := randomToken()
	if err != nil {
		return Session{}, err
	}
	now := s.now().UTC()
	expires := now.Add(12 * time.Hour)
	result, err := s.db.ExecContext(ctx, "INSERT INTO app_sessions(user_id,token_hash,csrf_hash,created_at,expires_at,last_seen_at) SELECT id,?,?,?,?,? FROM users WHERE id=? AND active=1 AND password_hash=?", tokenHash, csrfHash, now.Format(time.RFC3339Nano), expires.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), user.ID, hash)
	if err != nil {
		return Session{}, err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return Session{}, ErrInvalidCredentials
	}
	return Session{User: user, Token: token, CSRF: csrf, ExpiresAt: expires}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	if token == "" {
		return Session{}, ErrInvalidCredentials
	}
	sum := sha256.Sum256([]byte(token))
	now := s.now().UTC()
	var result Session
	var expiry string
	err := s.db.QueryRowContext(ctx, `SELECT u.id,u.username,u.display_name,u.role,s.expires_at FROM app_sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.expires_at>? AND u.active=1`, sum[:], now.Format(time.RFC3339Nano)).Scan(&result.User.ID, &result.User.Username, &result.User.DisplayName, &result.User.Role, &expiry)
	if err != nil {
		return Session{}, ErrInvalidCredentials
	}
	result.User.Active = true
	result.ExpiresAt, err = time.Parse(time.RFC3339Nano, expiry)
	if err != nil {
		return Session{}, ErrInvalidCredentials
	}
	return result, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	sum := sha256.Sum256([]byte(token))
	_, err := s.db.ExecContext(ctx, "DELETE FROM app_sessions WHERE token_hash=?", sum[:])
	return err
}

func (s *Service) ValidateCSRF(ctx context.Context, token, csrf string) bool {
	if token == "" || csrf == "" {
		return false
	}
	tokenSum := sha256.Sum256([]byte(token))
	csrfSum := sha256.Sum256([]byte(csrf))
	var expiry string
	err := s.db.QueryRowContext(ctx, `SELECT s.expires_at FROM app_sessions s JOIN users u ON u.id=s.user_id
		WHERE s.token_hash=? AND s.csrf_hash=? AND u.active=1`, tokenSum[:], csrfSum[:]).Scan(&expiry)
	if err != nil {
		return false
	}
	expiresAt, err := time.Parse(time.RFC3339Nano, expiry)
	return err == nil && expiresAt.After(s.now().UTC())
}

func validateStaffProfile(in *AccountInput) error {
	in.Username, in.DisplayName, in.Role = strings.ToLower(clean(in.Username)), clean(in.DisplayName), strings.ToLower(clean(in.Role))
	if in.Role != "teacher" && in.Role != "proctor" && in.Role != "supervisor" {
		return fmt.Errorf("peran akun tidak valid")
	}
	if len(in.Username) < 3 || len(in.Username) > 64 {
		return fmt.Errorf("username harus 3–64 karakter")
	}
	for _, r := range in.Username {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return fmt.Errorf("username hanya boleh berisi huruf kecil, angka, titik, garis bawah, atau tanda minus")
		}
	}
	if len([]rune(in.DisplayName)) < 2 || len([]rune(in.DisplayName)) > 120 {
		return fmt.Errorf("nama harus 2–120 karakter")
	}
	in.StaffNumber, in.Gender, in.BirthPlace = clean(in.StaffNumber), clean(in.Gender), clean(in.BirthPlace)
	in.BirthDate, in.Phone, in.Email, in.Address = clean(in.BirthDate), clean(in.Phone), clean(in.Email), clean(in.Address)
	if len(in.StaffNumber) > 50 || len(in.Gender) > 20 || len([]rune(in.BirthPlace)) > 100 || len(in.Phone) > 30 || len(in.Email) > 160 || len([]rune(in.Address)) > 500 {
		return fmt.Errorf("data profil petugas terlalu panjang")
	}
	if in.Gender != "" && in.Gender != "Laki-Laki" && in.Gender != "Perempuan" {
		return fmt.Errorf("jenis kelamin tidak valid")
	}
	if in.BirthDate != "" {
		if _, err := time.Parse("2006-01-02", in.BirthDate); err != nil {
			return fmt.Errorf("tanggal lahir harus YYYY-MM-DD")
		}
	}
	if in.Email != "" && (!strings.Contains(in.Email, "@") || strings.ContainsAny(in.Email, " \t\r\n")) {
		return fmt.Errorf("email tidak valid")
	}
	return nil
}

func validateAccount(in *AccountInput) error {
	if err := validateStaffProfile(in); err != nil {
		return err
	}
	if len(in.Password) < 10 || len(in.Password) > 72 {
		return fmt.Errorf("password harus 10–72 byte")
	}
	return nil
}
func (s *Service) ListStaff(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id,username,display_name,role,active,staff_number,gender,birth_place,birth_date,phone,email,address FROM users WHERE organization_id=1 AND role IN ('teacher','proctor','supervisor') ORDER BY display_name COLLATE NOCASE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.Active, &u.StaffNumber, &u.Gender, &u.BirthPlace, &u.BirthDate, &u.Phone, &u.Email, &u.Address); err != nil {
			return nil, err
		}
		items = append(items, u)
	}
	return items, rows.Err()
}
func (s *Service) CreateStaff(ctx context.Context, actor int64, in AccountInput) (User, error) {
	if err := validateAccount(&in); err != nil {
		return User{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actor); err != nil {
		return User{}, err
	}
	r, err := tx.ExecContext(ctx, "INSERT INTO users(organization_id,username,display_name,password_hash,role,created_at,staff_number,gender,birth_place,birth_date,phone,email,address) VALUES(1,?,?,?,?,?,?,?,?,?,?,?,?)", in.Username, in.DisplayName, string(hash), in.Role, now, in.StaffNumber, in.Gender, in.BirthPlace, in.BirthDate, in.Phone, in.Email, in.Address)
	if err != nil {
		return User{}, fmt.Errorf("username sudah digunakan atau data tidak valid")
	}
	id, _ := r.LastInsertId()
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'account.create','user',?,?)", actor, fmt.Sprint(id), now); err != nil {
		return User{}, err
	}
	if err = tx.Commit(); err != nil {
		return User{}, err
	}
	return User{ID: id, Username: in.Username, DisplayName: in.DisplayName, Role: in.Role, Active: true, StaffNumber: in.StaffNumber, Gender: in.Gender, BirthPlace: in.BirthPlace, BirthDate: in.BirthDate, Phone: in.Phone, Email: in.Email, Address: in.Address}, nil
}

func (s *Service) UpdateStaff(ctx context.Context, actor, id int64, in AccountInput) (User, error) {
	if err := validateStaffProfile(&in); err != nil {
		return User{}, err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actor); err != nil {
		return User{}, err
	}
	var oldRole string
	var active bool
	if err = tx.QueryRowContext(ctx, "SELECT role,active FROM users WHERE id=? AND organization_id=1 AND role IN ('teacher','proctor','supervisor')", id).Scan(&oldRole, &active); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, fmt.Errorf("akun petugas tidak ditemukan")
		}
		return User{}, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE users SET username=?,display_name=?,role=?,staff_number=?,gender=?,birth_place=?,birth_date=?,phone=?,email=?,address=? WHERE id=?", in.Username, in.DisplayName, in.Role, in.StaffNumber, in.Gender, in.BirthPlace, in.BirthDate, in.Phone, in.Email, in.Address, id); err != nil {
		return User{}, fmt.Errorf("username sudah digunakan atau data tidak valid")
	}
	if oldRole != in.Role {
		if _, err = tx.ExecContext(ctx, "DELETE FROM app_sessions WHERE user_id=?", id); err != nil {
			return User{}, err
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'account.update','user',?,?)", actor, fmt.Sprint(id), now); err != nil {
		return User{}, err
	}
	if err = tx.Commit(); err != nil {
		return User{}, err
	}
	return User{ID: id, Username: in.Username, DisplayName: in.DisplayName, Role: in.Role, Active: active, StaffNumber: in.StaffNumber, Gender: in.Gender, BirthPlace: in.BirthPlace, BirthDate: in.BirthDate, Phone: in.Phone, Email: in.Email, Address: in.Address}, nil
}

func (s *Service) SetAccountActive(ctx context.Context, actor, id int64, active bool) error {
	if actor == id && !active {
		return fmt.Errorf("admin tidak dapat menonaktifkan akunnya sendiri")
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actor); err != nil {
		return err
	}
	r, err := tx.ExecContext(ctx, "UPDATE users SET active=? WHERE id=? AND organization_id=1 AND role IN ('teacher','proctor','supervisor')", active, id)
	if err != nil {
		return err
	}
	n, _ := r.RowsAffected()
	if n == 0 {
		return fmt.Errorf("akun tidak ditemukan")
	}
	if !active {
		if _, err = tx.ExecContext(ctx, "DELETE FROM app_sessions WHERE user_id=?", id); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'account.active','user',?,?)", actor, fmt.Sprint(id), now); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Service) ResetPassword(ctx context.Context, actor, id int64, password string) error {
	if len(password) < 10 || len(password) > 72 {
		return fmt.Errorf("password harus 10–72 byte")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireAdmin(ctx, tx, actor); err != nil {
		return err
	}
	r, err := tx.ExecContext(ctx, "UPDATE users SET password_hash=? WHERE id=? AND organization_id=1", string(hash), id)
	if err != nil {
		return err
	}
	n, _ := r.RowsAffected()
	if n == 0 {
		return fmt.Errorf("akun tidak ditemukan")
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM app_sessions WHERE user_id=?", id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'account.password_reset','user',?,?)", actor, fmt.Sprint(id), now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) ChangePassword(ctx context.Context, userID int64, current, next string) error {
	if len(next) < 10 || len(next) > 72 {
		return fmt.Errorf("password baru harus 10–72 byte")
	}
	var hash string
	if err := s.db.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=? AND active=1", userID).Scan(&hash); err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)) != nil {
		return ErrInvalidCredentials
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "UPDATE users SET password_hash=? WHERE id=? AND active=1 AND password_hash=?", string(newHash), userID, hash)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return ErrInvalidCredentials
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM app_sessions WHERE user_id=?", userID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,'account.password_change','user',?,?)", userID, fmt.Sprint(userID), now); err != nil {
		return err
	}
	return tx.Commit()
}
