package migrator

import (
	"context"
	"path/filepath"
	"testing"

	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func TestDryRunAndApplyFixture(t *testing.T) {
	path := filepath.Join("testdata", "legacy_sample.sql")
	report, err := DryRun(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.Students < 3 || report.Staff < 3 || report.Banks < 2 || report.Questions < 4 || report.Exams < 2 {
		t.Fatalf("dry-run counts: %+v", report)
	}

	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	if err = ids.Setup(ctx, identity.SetupInput{
		SchoolName: "SMA Setup", Timezone: "Asia/Jakarta",
		AdminName: "Admin", Username: "admin", Password: "password-kuat-123",
	}); err != nil {
		t.Fatal(err)
	}

	result, err := Apply(ctx, store.DB, ApplyOptions{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported < 10 {
		t.Fatalf("expected imports, got %+v details=%v", result, result.Details)
	}
	var studentUsers int
	_ = store.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role='student'`).Scan(&studentUsers)
	if studentUsers < 3 {
		t.Fatalf("students not imported: count=%d result=%+v", studentUsers, result)
	}
	again, err := Apply(ctx, store.DB, ApplyOptions{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if again.Skipped < 5 {
		t.Fatalf("second apply should skip: %+v", again)
	}

	session, err := ids.Login(ctx, "siswa000123", "password-siswa")
	if err != nil || session.User.Role != "student" {
		t.Fatalf("migrated student login: %+v err=%v", session, err)
	}
	teacher, err := ids.Login(ctx, "guru1", "password-guru")
	if err != nil || teacher.User.Role != "teacher" {
		t.Fatalf("migrated teacher login: %+v err=%v", teacher, err)
	}
	var banks, questions, exams int
	_ = store.DB.QueryRow("SELECT COUNT(*) FROM question_banks").Scan(&banks)
	_ = store.DB.QueryRow("SELECT COUNT(*) FROM questions").Scan(&questions)
	_ = store.DB.QueryRow("SELECT COUNT(*) FROM exams WHERE status='draft'").Scan(&exams)
	if banks < 2 || questions < 4 || exams < 2 {
		t.Fatalf("banks=%d questions=%d exams=%d", banks, questions, exams)
	}
	if result.Expected["students"] < 3 || result.Reconciled["students"] < 3 {
		t.Fatalf("reconciliation missing: %+v", result)
	}
	var score float64
	err = store.DB.QueryRow(`SELECT a.score FROM exam_attempts a
		JOIN users u ON u.id=a.user_id WHERE u.username='siswa000123' AND a.snapshot_json LIKE '%legacy%' LIMIT 1`).Scan(&score)
	if err != nil || score != 50 {
		t.Fatalf("legacy score sample want 50 got %v err=%v", score, err)
	}
	mediaDir := t.TempDir()
	resultMedia, err := Apply(ctx, store.DB, ApplyOptions{Path: path, DataDir: t.TempDir(), LegacyMediaDir: mediaDir})
	if err != nil {
		t.Fatal(err)
	}
	_ = resultMedia
	// Fixture soal tanpa file field; file_pendukung warns when missing on disk.
	emptyData := t.TempDir()
	withRefs, err := Apply(ctx, store.DB, ApplyOptions{Path: path, DataDir: emptyData})
	if err != nil {
		t.Fatal(err)
	}
	if len(withRefs.Warnings) == 0 && withRefs.Expected["attempts"] == 0 {
		t.Fatalf("expected warnings or expected attempts on apply without media dir")
	}
}
