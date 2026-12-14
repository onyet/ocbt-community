package announcement

import (
	"context"
	"strings"
	"testing"

	"ocbt/internal/academic"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func TestAnnouncementsAreScopedByAudienceAndAdminOnlyMutation(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	if err = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-admin-123"}); err != nil {
		t.Fatal(err)
	}
	teacher, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.ann", DisplayName: "Guru Ann", Role: "teacher", Password: "password-guru-123"})
	if err != nil {
		t.Fatal(err)
	}
	student, err := academic.New(store.DB).CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "001", Username: "siswa.ann", DisplayName: "Siswa Ann", Password: "password-siswa-123"})
	if err != nil {
		t.Fatal(err)
	}
	s := New(store.DB)
	internal, err := s.Create(ctx, 1, Input{Title: "Info guru", Body: "Rapat hari Senin", Audience: "internal"})
	if err != nil {
		t.Fatal(err)
	}
	external, err := s.Create(ctx, 1, Input{Title: "Jadwal ujian", Body: "Periksa jadwal masing-masing", Audience: "external"})
	if err != nil {
		t.Fatal(err)
	}
	adminItems, err := s.List(ctx, 1, "admin")
	if err != nil || len(adminItems) != 2 {
		t.Fatalf("admin announcements: %+v %v", adminItems, err)
	}
	staffItems, err := s.List(ctx, teacher.ID, "teacher")
	if err != nil || len(staffItems) != 1 || staffItems[0].ID != internal.ID {
		t.Fatalf("staff audience leaked: %+v %v", staffItems, err)
	}
	studentItems, err := s.List(ctx, student.UserID, "student")
	if err != nil || len(studentItems) != 1 || studentItems[0].ID != external.ID {
		t.Fatalf("student audience leaked: %+v %v", studentItems, err)
	}
	if _, err = s.List(ctx, teacher.ID, "admin"); err == nil {
		t.Fatal("teacher forged admin role")
	}
	if _, err = s.Create(ctx, teacher.ID, Input{Title: "Tidak sah", Body: "Body", Audience: "external"}); err == nil {
		t.Fatal("teacher created announcement")
	}
	if err = s.Delete(ctx, teacher.ID, internal.ID); err == nil {
		t.Fatal("teacher deleted announcement")
	}
	if err = s.Delete(ctx, 1, internal.ID); err != nil {
		t.Fatal(err)
	}
	var auditCount int
	if err = store.DB.QueryRow("SELECT COUNT(*) FROM audit_events WHERE action IN ('announcement.create','announcement.delete')").Scan(&auditCount); err != nil || auditCount != 3 {
		t.Fatalf("audit count=%d err=%v", auditCount, err)
	}
}

func TestPrepareBodyPreservesPlainTextNewlines(t *testing.T) {
	got := prepareBody("Baris satu\nBaris dua")
	if got != "Baris satu<br>Baris dua" {
		t.Fatalf("plain text newlines: %q", got)
	}
	got = prepareBody("<p>Aman</p><script>alert(1)</script>")
	if strings.Contains(got, "script") || !strings.Contains(got, "<p>") {
		t.Fatalf("html sanitize: %q", got)
	}
}
