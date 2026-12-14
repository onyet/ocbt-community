package print

import (
	"context"
	"strings"
	"testing"
	"time"

	"ocbt/internal/academic"
	examdomain "ocbt/internal/exam"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func TestSoalJawabanHTML(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	_ = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA Print", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	masters := academic.New(store.DB)
	class, _ := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X", Name: "Kelas X"})
	exams := examdomain.New(store.DB)
	bank, _ := exams.CreateBank(ctx, 1, examdomain.BankInput{Code: "B1", Title: "Bank"})
	if err = exams.AddQuestion(ctx, 1, "admin", bank.ID, examdomain.QuestionInput{
		Kind: "multiple-choice", Prompt: "1+1?", Weight: 1,
		Options: []examdomain.OptionInput{
			{Label: "A", Content: "2", Correct: true},
			{Label: "B", Content: "3"},
			{Label: "C", Content: "4"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	exam, err := exams.CreateExam(ctx, 1, examdomain.ExamInput{
		Code: "U1", Title: "Ujian Print", BankID: bank.ID, DurationMinutes: 60,
		StartsAt: now.Add(-time.Minute), EndsAt: now.Add(time.Hour), ClassIDs: []int64{class.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = exams.Publish(ctx, 1, exam.ID); err != nil {
		t.Fatal(err)
	}
	svc := New(store.DB)
	doc, err := svc.SoalJawaban(ctx, 1, "admin", exam.ID, true)
	if err != nil || !strings.Contains(doc.HTML, "1+1?") || !strings.Contains(doc.HTML, "✓") {
		t.Fatalf("soal html: %+v err=%v", doc, err)
	}
}
