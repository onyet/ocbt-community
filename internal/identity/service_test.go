package identity

import (
	"bytes"
	"context"
	"crypto/sha256"
	"strings"
	"sync"
	"testing"

	"ocbt/internal/storage"
)

func service(t *testing.T) *Service {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.DB.Close() })
	return New(store.DB)
}
func validSetup() SetupInput {
	return SetupInput{SchoolName: "SMA Contoh", Timezone: "Asia/Jakarta", AdminName: "Admin Sekolah", Username: "admin", Password: "password-kuat-123"}
}

func TestSetupIsAtomicAndSingleUse(t *testing.T) {
	s := service(t)
	ctx := context.Background()
	status, err := s.Status(ctx)
	if err != nil || status.Configured {
		t.Fatal(status, err)
	}
	var wg sync.WaitGroup
	success := 0
	var mu sync.Mutex
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.Setup(ctx, validSetup()) == nil {
				mu.Lock()
				success++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if success != 1 {
		t.Fatalf("setup success=%d want 1", success)
	}
	status, err = s.Status(ctx)
	if err != nil || !status.Configured || status.SchoolName != "SMA Contoh" {
		t.Fatal(status, err)
	}
	var users, audits int
	s.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&users)
	s.db.QueryRow("SELECT COUNT(*) FROM audit_events").Scan(&audits)
	if users != 1 || audits != 1 {
		t.Fatalf("users=%d audits=%d", users, audits)
	}
}

func TestSetupValidationDoesNotLeavePartialData(t *testing.T) {
	s := service(t)
	bad := validSetup()
	bad.Timezone = "Mars/Olympus"
	if err := s.Setup(context.Background(), bad); err == nil {
		t.Fatal("invalid timezone accepted")
	}
	var count int
	s.db.QueryRow("SELECT COUNT(*) FROM organizations").Scan(&count)
	if count != 0 {
		t.Fatal("partial organization")
	}
}

func TestLoginSessionAndLogout(t *testing.T) {
	s := service(t)
	ctx := context.Background()
	if err := s.Setup(ctx, validSetup()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Login(ctx, "admin", "wrong"); err != ErrInvalidCredentials {
		t.Fatal(err)
	}
	session, err := s.Login(ctx, "ADMIN", "password-kuat-123")
	if err != nil {
		t.Fatal(err)
	}
	if session.Token == "" || session.CSRF == "" || session.User.Role != "admin" {
		t.Fatal(session)
	}
	if _, err := s.Authenticate(ctx, session.Token); err != nil {
		t.Fatal(err)
	}
	if !s.ValidateCSRF(ctx, session.Token, session.CSRF) || s.ValidateCSRF(ctx, session.Token, "wrong") {
		t.Fatal("csrf validation")
	}
	if err := s.Logout(ctx, session.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, session.Token); err != ErrInvalidCredentials {
		t.Fatal("session still active")
	}
}

func TestSchoolProfileUpdate(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.DB.Close() })
	s := New(store.DB)
	s.SetDataDir(dir)
	ctx := context.Background()
	if err := s.Setup(ctx, validSetup()); err != nil {
		t.Fatal(err)
	}
	p := SchoolProfile{Name: "SMA Baru", Timezone: "Asia/Makassar", Address: "Jl. Pendidikan 1", Phone: "021-123", Email: "admin@sekolah.id", PrincipalName: "Ibu Kepala", DefaultDurationMinutes: 90, DefaultPassingScore: 0}
	if err := s.UpdateSchoolProfile(ctx, 1, p); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSchoolProfile(ctx, 1, SchoolProfile{Name: "SMA Baru", Timezone: "Asia/Makassar", DefaultDurationMinutes: 0}); err == nil {
		t.Fatal("expected invalid default duration error")
	}
	got, err := s.SchoolProfile(ctx)
	if err != nil || got.Name != p.Name || got.Timezone != p.Timezone || got.Address != p.Address {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	png := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
		0xde, 0x00, 0x00, 0x00, 0x0c, 0x49, 0x44, 0x41, 0x54, 0x08, 0xd7, 0x63, 0xf8, 0xcf, 0xc0, 0x00,
		0x00, 0x00, 0x03, 0x00, 0x01, 0x00, 0x05, 0xfe, 0xd4, 0xef, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45,
		0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
	path, err := s.UploadSchoolLogo(ctx, 1, "logo.png", bytes.NewReader(png))
	if err != nil || path == "" {
		t.Fatalf("logo upload: %q err=%v", path, err)
	}
	info, err := s.PublicInfo(ctx)
	if err != nil || info.LogoPath != path {
		t.Fatalf("public info logo: %+v err=%v", info, err)
	}
	var audits int
	s.db.QueryRow("SELECT COUNT(*) FROM audit_events WHERE action='school.update'").Scan(&audits)
	if audits != 1 {
		t.Fatalf("audits=%d", audits)
	}
	p.Timezone = "WIB"
	if err := s.UpdateSchoolProfile(ctx, 1, p); err == nil {
		t.Fatal("invalid timezone accepted")
	}
}

func TestStaffAccountLifecycleAndPasswordReset(t *testing.T) {
	s := service(t)
	ctx := context.Background()
	if err := s.Setup(ctx, validSetup()); err != nil {
		t.Fatal(err)
	}
	u, err := s.CreateStaff(ctx, 1, AccountInput{Username: "guru.satu", DisplayName: "Guru Satu", Role: "teacher", Password: "password-awal-123"})
	if err != nil {
		t.Fatal(err)
	}
	items, err := s.ListStaff(ctx)
	if err != nil || len(items) != 1 || items[0].Role != "teacher" {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	session, err := s.Login(ctx, u.Username, "password-awal-123")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ResetPassword(ctx, 1, u.ID, "password-baru-456"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Authenticate(ctx, session.Token); err != ErrInvalidCredentials {
		t.Fatal("old session remains active")
	}
	if _, err = s.Login(ctx, u.Username, "password-awal-123"); err != ErrInvalidCredentials {
		t.Fatal("old password accepted")
	}
	if _, err = s.Login(ctx, u.Username, "password-baru-456"); err != nil {
		t.Fatal(err)
	}
	activeSession, err := s.Login(ctx, u.Username, "password-baru-456")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetAccountActive(ctx, 1, u.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Login(ctx, u.Username, "password-baru-456"); err != ErrInvalidCredentials {
		t.Fatal("inactive account logged in")
	}
	if _, err = s.Authenticate(ctx, activeSession.Token); err != ErrInvalidCredentials || s.ValidateCSRF(ctx, activeSession.Token, activeSession.CSRF) {
		t.Fatal("inactive account session remained valid", err)
	}
	if _, err = s.CreateStaff(ctx, 1, AccountInput{Username: "admin2", DisplayName: "Admin Dua", Role: "admin", Password: "password-kuat-123"}); err == nil {
		t.Fatal("admin role creation accepted")
	}
}

func TestAuthenticateRejectsCorruptSessionExpiry(t *testing.T) {
	s := service(t)
	ctx := context.Background()
	if err := s.Setup(ctx, validSetup()); err != nil {
		t.Fatal(err)
	}
	session, err := s.Login(ctx, "admin", "password-kuat-123")
	if err != nil {
		t.Fatal(err)
	}
	tokenHash := sha256.Sum256([]byte(session.Token))
	if _, err = s.db.ExecContext(ctx, "UPDATE app_sessions SET expires_at='invalid' WHERE token_hash=?", tokenHash[:]); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Authenticate(ctx, session.Token); err != ErrInvalidCredentials || s.ValidateCSRF(ctx, session.Token, session.CSRF) {
		t.Fatalf("corrupt expiry accepted: %v", err)
	}
}

func TestChangeOwnPasswordRevokesSessions(t *testing.T) {
	s := service(t)
	ctx := context.Background()
	if err := s.Setup(ctx, validSetup()); err != nil {
		t.Fatal(err)
	}
	one, _ := s.Login(ctx, "admin", "password-kuat-123")
	two, _ := s.Login(ctx, "admin", "password-kuat-123")
	if err := s.ChangePassword(ctx, one.User.ID, "password-kuat-123", "password-baru-789"); err != nil {
		t.Fatal(err)
	}
	for _, session := range []Session{one, two} {
		if _, err := s.Authenticate(ctx, session.Token); err != ErrInvalidCredentials {
			t.Fatal("session remains active")
		}
	}
	if _, err := s.Login(ctx, "admin", "password-baru-789"); err != nil {
		t.Fatal(err)
	}
}

func TestPasswordByteLimit(t *testing.T) {
	for _, password := range []string{strings.Repeat("a", 72), strings.Repeat("é", 36)} {
		input := validSetup()
		input.Password = password
		if err := validateSetup(&input); err != nil {
			t.Fatalf("72 bytes rejected: %v", err)
		}
	}
	s := service(t)
	input := validSetup()
	input.Password = strings.Repeat("é", 37)
	if err := s.Setup(context.Background(), input); err == nil {
		t.Fatal("setup accepted more than 72 bytes")
	}
	if err := s.Setup(context.Background(), validSetup()); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetPassword(context.Background(), 1, 1, input.Password); err == nil {
		t.Fatal("reset accepted more than 72 bytes")
	}
	if err := s.ChangePassword(context.Background(), 1, validSetup().Password, input.Password); err == nil {
		t.Fatal("change accepted more than 72 bytes")
	}
	if _, err := s.Login(context.Background(), "admin", validSetup().Password); err != nil {
		t.Fatal("rejected password change modified credentials", err)
	}
}

func TestAccountAndSchoolMutationsRequireActiveAdmin(t *testing.T) {
	s := service(t)
	ctx := context.Background()
	if err := s.Setup(ctx, validSetup()); err != nil {
		t.Fatal(err)
	}
	teacher, err := s.CreateStaff(ctx, 1, AccountInput{Username: "guru.guard", DisplayName: "Guru Guard", Role: "teacher", Password: "password-guru-123"})
	if err != nil {
		t.Fatal(err)
	}
	profile := SchoolProfile{Name: "SMA Diubah", Timezone: "Asia/Jakarta"}
	if err = s.UpdateSchoolProfile(ctx, teacher.ID, profile); err == nil {
		t.Fatal("teacher updated the school profile")
	}
	if _, err = s.CreateStaff(ctx, teacher.ID, AccountInput{Username: "guru.lain", DisplayName: "Guru Lain", Role: "teacher", Password: "password-lain-123"}); err == nil {
		t.Fatal("teacher created another staff account")
	}
	if _, err = s.UpdateStaff(ctx, teacher.ID, teacher.ID, AccountInput{Username: "guru.guard", DisplayName: "Nama Diubah", Role: "teacher"}); err == nil {
		t.Fatal("teacher changed staff profile through the admin service")
	}
	if err = s.SetAccountActive(ctx, teacher.ID, teacher.ID, false); err == nil {
		t.Fatal("teacher deactivated a staff account")
	}
	if err = s.ResetPassword(ctx, teacher.ID, teacher.ID, "password-reset-123"); err == nil {
		t.Fatal("teacher reset a staff password")
	}
	current, err := s.SchoolProfile(ctx)
	if err != nil || current.Name != "SMA Contoh" {
		t.Fatalf("school profile changed after denied request: %+v err=%v", current, err)
	}
	if _, err = s.Login(ctx, teacher.Username, "password-guru-123"); err != nil {
		t.Fatalf("staff account changed after denied requests: %v", err)
	}
}
