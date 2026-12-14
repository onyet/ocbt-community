package media

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"ocbt/internal/academic"
	examdomain "ocbt/internal/exam"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func TestMediaUploadRejectsBadMimeAndOversize(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	_ = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	exams := examdomain.New(store.DB)
	bank, _ := exams.CreateBank(ctx, 1, examdomain.BankInput{Code: "MED", Title: "Bank Media"})
	_ = exams.AddQuestion(ctx, 1, "admin", bank.ID, examdomain.QuestionInput{Kind: "essay", Prompt: "Soal media", Weight: 1})
	questions, err := exams.ListQuestions(ctx, 1, "admin", bank.ID)
	if err != nil || len(questions) != 1 {
		t.Fatalf("questions=%+v err=%v", questions, err)
	}
	svc := New(store.DB, dir)
	if _, err = svc.Upload(ctx, 1, "admin", bank.ID, questions[0].ID, nil, "note.txt", strings.NewReader("hello")); err == nil {
		t.Fatal("text mime accepted")
	}
	huge := bytes.Repeat([]byte{0xFF, 0xD8, 0xFF, 0xE0}, (MaxImageBytes/4)+8)
	if _, err = svc.Upload(ctx, 1, "admin", bank.ID, questions[0].ID, nil, "big.jpg", bytes.NewReader(huge)); err == nil {
		t.Fatal("oversize image accepted")
	}
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46, 0x00, 0x01}
	jpeg = append(jpeg, bytes.Repeat([]byte{0}, 64)...)
	rec, err := svc.Upload(ctx, 1, "admin", bank.ID, questions[0].ID, nil, "ok.jpg", bytes.NewReader(jpeg))
	if err != nil || rec.ID < 1 || rec.Kind != "image" {
		t.Fatalf("upload=%+v err=%v", rec, err)
	}
	listed, err := svc.ListForQuestion(ctx, questions[0].ID)
	if err != nil || len(listed) != 1 || listed[0].ID != rec.ID {
		t.Fatalf("list=%+v err=%v", listed, err)
	}
}

func TestMediaSurvivesInPublishedSnapshot(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	_ = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	academics := academic.New(store.DB)
	class, _ := academics.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-M", Name: "Kelas M"})
	exams := examdomain.New(store.DB)
	bank, _ := exams.CreateBank(ctx, 1, examdomain.BankInput{Code: "MED2", Title: "Bank Media 2"})
	_ = exams.AddQuestion(ctx, 1, "admin", bank.ID, examdomain.QuestionInput{Kind: "essay", Prompt: "Soal dengan media", Weight: 1})
	questions, _ := exams.ListQuestions(ctx, 1, "admin", bank.ID)
	svc := New(store.DB, dir)
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46, 0x00, 0x01}
	jpeg = append(jpeg, bytes.Repeat([]byte{0}, 32)...)
	rec, err := svc.Upload(ctx, 1, "admin", bank.ID, questions[0].ID, nil, "soal.jpg", bytes.NewReader(jpeg))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().Add(time.Hour)
	exam, err := exams.CreateExam(ctx, 1, examdomain.ExamInput{
		Code: "MED-EX", Title: "Ujian Media", BankID: bank.ID, DurationMinutes: 30,
		StartsAt: start, EndsAt: start.Add(2 * time.Hour), ClassIDs: []int64{class.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = exams.Publish(ctx, 1, exam.ID); err != nil {
		t.Fatal(err)
	}
	var snapshot string
	if err = store.DB.QueryRow("SELECT snapshot_json FROM exams WHERE id=?", exam.ID).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	needle := fmt.Sprintf(`"id":%d`, rec.ID)
	if !strings.Contains(snapshot, needle) || !strings.Contains(snapshot, `"kind":"image"`) {
		t.Fatalf("snapshot missing media refs: %s", snapshot)
	}
}
