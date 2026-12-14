package dashboard

import (
	"context"
	"testing"
	"time"

	"ocbt/internal/academic"
	"ocbt/internal/exam"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func TestSummaryPerRole(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	if err = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA Contoh", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	teacher, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru", DisplayName: "Guru", Role: "teacher", Password: "password-staf-123"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "proktor", DisplayName: "Proktor", Role: "proctor", Password: "password-staf-123"}); err != nil {
		t.Fatal(err)
	}
	acad := academic.New(store.DB)
	class, err := acad.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-A", Name: "Kelas X A"})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"001", "002"} {
		if _, err = acad.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: n, Username: "siswa" + n, DisplayName: "Siswa " + n, Password: "password-siswa", ClassID: &class.ID}); err != nil {
			t.Fatal(err)
		}
	}
	exams := exam.New(store.DB)
	bank, err := exams.CreateBank(ctx, 1, exam.BankInput{Code: "B1", Title: "Bank 1", OwnerUserID: teacher.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"Soal satu", "Soal dua"} {
		q := exam.QuestionInput{Kind: "multiple-choice", Prompt: p, Weight: 1, Options: []exam.OptionInput{{Label: "A", Content: "benar", Correct: true}, {Label: "B", Content: "salah"}, {Label: "C", Content: "salah juga"}}}
		if err = exams.AddQuestion(ctx, 1, "admin", bank.ID, q); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now().UTC().Add(time.Hour)
	input := exam.ExamInput{Title: "Ujian", BankID: bank.ID, DurationMinutes: 60, StartsAt: start, EndsAt: start.Add(2 * time.Hour), ClassIDs: []int64{class.ID}}
	input.Code = "U1"
	published, err := exams.CreateExam(ctx, 1, input)
	if err != nil {
		t.Fatal(err)
	}
	input.Code = "U2"
	if _, err = exams.CreateExam(ctx, 1, input); err != nil {
		t.Fatal(err)
	}
	if err = exams.Publish(ctx, 1, published.ID); err != nil {
		t.Fatal(err)
	}
	// An open exam: window includes now.
	openStart := time.Now().UTC().Add(-time.Hour)
	input.Code, input.StartsAt, input.EndsAt = "U3", openStart, openStart.Add(3*time.Hour)
	open, err := exams.CreateExam(ctx, 1, input)
	if err != nil {
		t.Fatal(err)
	}
	if err = exams.Publish(ctx, 1, open.ID); err != nil {
		t.Fatal(err)
	}

	svc := New(store.DB)
	got, err := svc.Summary(ctx, 1, "admin")
	if err != nil {
		t.Fatal(err)
	}
	want := Summary{Students: 2, ActiveStudents: 2, Classes: 1, Staff: 2, QuestionBanks: 1, Questions: 2, Exams: 3, DraftExams: 1, PublishedExams: 2, OpenExams: 1}
	if got != want {
		t.Fatalf("admin summary = %+v, want %+v", got, want)
	}

	mine, err := svc.Summary(ctx, teacher.ID, "teacher")
	if err != nil {
		t.Fatal(err)
	}
	if mine.MyBanks != 1 || mine.MyQuestions != 2 || mine.PublishedExams != 2 || mine.OpenExams != 1 || mine.Students != 0 {
		t.Fatalf("teacher summary = %+v", mine)
	}
	other, err := svc.Summary(ctx, teacher.ID+100, "teacher")
	if err != nil || other.MyBanks != 0 || other.MyQuestions != 0 {
		t.Fatalf("other teacher summary = %+v err=%v", other, err)
	}

	proctor, err := svc.Summary(ctx, 99, "proctor")
	if err != nil || proctor.ActiveStudents != 2 || proctor.Staff != 2 || proctor.Students != 0 {
		t.Fatalf("proctor summary = %+v err=%v", proctor, err)
	}

	var studentUserID int64
	if err = store.DB.QueryRow("SELECT user_id FROM students ORDER BY id LIMIT 1").Scan(&studentUserID); err != nil {
		t.Fatal(err)
	}
	student, err := svc.Summary(ctx, studentUserID, "student")
	if err != nil || student.PublishedExams != 2 || student.OpenExams != 1 || student.Students != 0 {
		t.Fatalf("student summary = %+v err=%v", student, err)
	}
	stranger, err := svc.Summary(ctx, studentUserID+1000, "student")
	if err != nil || stranger.PublishedExams != 0 {
		t.Fatalf("a user outside every class must see nothing: %+v err=%v", stranger, err)
	}

	if _, err = svc.Summary(ctx, 1, "hacker"); err == nil {
		t.Fatal("unknown role must be rejected")
	}
}
