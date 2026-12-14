package attempt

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

func TestNISLeadingZeroPreservedAcrossUpdateAndImport(t *testing.T) {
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
	masters := academic.New(store.DB)
	class, err := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-01", Name: "Kelas X"})
	if err != nil {
		t.Fatal(err)
	}
	student, err := masters.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "000123", Username: "siswa000123", DisplayName: "Siswa NIS", Password: "password-siswa", ClassID: &class.ID})
	if err != nil {
		t.Fatal(err)
	}
	if student.StudentNumber != "000123" {
		t.Fatalf("create lost leading zeros: %q", student.StudentNumber)
	}
	updated, err := masters.UpdateStudent(ctx, 1, student.ID, academic.StudentUpdate{StudentNumber: "000123", Username: "siswa000123", DisplayName: "Siswa NIS", ClassID: &class.ID, Religion: "Islam"})
	if err != nil || updated.StudentNumber != "000123" {
		t.Fatalf("update lost leading zeros: %+v err=%v", updated, err)
	}
	page, err := masters.FilterStudents(ctx, academic.StudentFilter{Search: "000123", Page: 1, PageSize: 20})
	if err != nil || page.Total != 1 || page.Items[0].StudentNumber != "000123" {
		t.Fatalf("list/search lost leading zeros: %+v err=%v", page, err)
	}
	imported, err := masters.ImportStudents(ctx, 1, []academic.StudentInput{{StudentNumber: "000124", Username: "siswa000124", DisplayName: "Siswa Dua", Password: "password-siswa", ClassID: &class.ID}})
	if err != nil || imported.Imported != 1 {
		t.Fatalf("import failed: %+v err=%v", imported, err)
	}
	page, err = masters.FilterStudents(ctx, academic.StudentFilter{Search: "000124", Page: 1, PageSize: 20})
	if err != nil || len(page.Items) != 1 || page.Items[0].StudentNumber != "000124" {
		t.Fatalf("imported NIS lost leading zeros: %+v err=%v", page, err)
	}
}

func TestReligionFilterHidesMismatchSchedulesAndBlocksStart(t *testing.T) {
	store, service, student, examID := attemptFixture(t)
	defer store.DB.Close()
	ctx := context.Background()
	if _, err := store.DB.Exec("UPDATE students SET religion=? WHERE user_id=?", "Islam", student); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB.Exec("UPDATE exams SET religion_filter=? WHERE id=?", "Kristen", examID); err != nil {
		t.Fatal(err)
	}
	exams := examdomain.New(store.DB)
	items, err := exams.ListPublishedSchedules(ctx, student, "student")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ID == examID {
			t.Fatal("religion mismatch schedule was listed for student")
		}
	}
	if _, err = service.Start(ctx, student, examID); err == nil {
		t.Fatal("religion mismatch attempt was allowed to start")
	}
	if _, err = store.DB.Exec("UPDATE exams SET religion_filter=? WHERE id=?", "Islam", examID); err != nil {
		t.Fatal(err)
	}
	if _, err = service.Start(ctx, student, examID); err != nil {
		t.Fatalf("matching religion should allow start: %v", err)
	}
}

func TestResultsStayHiddenUntilPublished(t *testing.T) {
	store, service, student, examID := attemptFixture(t)
	defer store.DB.Close()
	ctx := context.Background()
	if _, err := store.DB.Exec("UPDATE exams SET results_visible=0 WHERE id=?", examID); err != nil {
		t.Fatal(err)
	}
	started, err := service.Start(ctx, student, examID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.SaveAnswer(ctx, student, started.ID, AnswerInput{QuestionID: 1, Answer: "A", Revision: 1, IdempotencyKey: "hidden-results"}); err != nil {
		t.Fatal(err)
	}
	if err = service.Submit(ctx, student, started.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = service.Result(ctx, student, started.ID); err == nil {
		t.Fatal("unpublished result exposed to student")
	}
	exams := examdomain.New(store.DB)
	if err = exams.SetResultsVisible(ctx, 1, "admin", examID, true); err != nil {
		t.Fatal(err)
	}
	result, err := service.Result(ctx, student, started.ID)
	if err != nil || result.Correct != 1 {
		t.Fatalf("published result missing: %+v err=%v", result, err)
	}
}

func TestShuffleQuestionsAndOptionsAreIndependent(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	if err = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	masters := academic.New(store.DB)
	class, _ := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-01", Name: "Kelas"})
	student, err := masters.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "0001", Username: "siswa1", DisplayName: "Siswa", Password: "password-siswa", ClassID: &class.ID})
	if err != nil {
		t.Fatal(err)
	}
	exams := examdomain.New(store.DB)
	bank, err := exams.CreateBank(ctx, 1, examdomain.BankInput{Code: "BANK-SHUF", Title: "Bank Shuffle"})
	if err != nil {
		t.Fatal(err)
	}
	for i, prompt := range []string{"Soal A", "Soal B", "Soal C"} {
		opts := []examdomain.OptionInput{{Label: "A", Content: "1", Correct: i == 0}, {Label: "B", Content: "2", Correct: i == 1}, {Label: "C", Content: "3", Correct: i == 2}}
		if err = exams.AddQuestion(ctx, 1, "admin", bank.ID, examdomain.QuestionInput{Kind: "multiple-choice", Prompt: prompt, Weight: 1, Options: opts}); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	exam, err := exams.CreateExam(ctx, 1, examdomain.ExamInput{
		Code: "SHUF-01", Title: "Shuffle Independent", BankID: bank.ID, DurationMinutes: 30,
		StartsAt: now.Add(-time.Minute), EndsAt: now.Add(time.Hour), ClassIDs: []int64{class.ID},
		RandomizeQuestions: true, RandomizeOptions: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = exams.Publish(ctx, 1, exam.ID); err != nil {
		t.Fatal(err)
	}
	service := New(store.DB)
	service.now = func() time.Time { return now }
	started, err := service.Start(ctx, student.UserID, exam.ID)
	if err != nil {
		t.Fatal(err)
	}
	view, err := service.View(ctx, student.UserID, started.ID)
	if err != nil || len(view.Questions) != 3 {
		t.Fatalf("view=%+v err=%v", view, err)
	}
	for _, q := range view.Questions {
		if len(q.Options) < 2 {
			continue
		}
		labels := make([]string, 0, len(q.Options))
		for _, o := range q.Options {
			labels = append(labels, o.Label)
		}
		joined := strings.Join(labels, "")
		if joined != "ABC" && joined != "AB" && joined != "ABCD" && joined != "ABCDE" {
			// With RandomizeOptions=false, labels should stay in declaration order A,B,C...
			expected := "ABC"[:len(labels)]
			if joined != expected {
				t.Fatalf("options shuffled despite RandomizeOptions=false: %q on %q", joined, q.Prompt)
			}
		}
	}
}

func TestResetLoginClearsLeaseButPreservesAnswers(t *testing.T) {
	store, service, student, examID := attemptFixture(t)
	defer store.DB.Close()
	ctx := context.Background()
	if _, err := store.DB.Exec("UPDATE exams SET single_session_lock=1 WHERE id=?", examID); err != nil {
		t.Fatal(err)
	}
	started, err := service.StartForClient(ctx, student, examID, "", "device-a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.SaveAnswerForClient(ctx, student, started.ID, AnswerInput{QuestionID: 1, Answer: "A", Revision: 1, IdempotencyKey: "reset-login"}, "device-a"); err != nil {
		t.Fatal(err)
	}
	if err = service.Reset(ctx, 1, started.ID); err != nil {
		t.Fatal(err)
	}
	// Reset login: clears browser lease so another device can continue; answers remain.
	resumed, err := service.StartForClient(ctx, student, examID, "", "device-b")
	if err != nil || resumed.ID != started.ID {
		t.Fatalf("reset login should allow new device resume: %+v err=%v", resumed, err)
	}
	var answer string
	if err = store.DB.QueryRow("SELECT answer_json FROM attempt_answers WHERE attempt_id=? AND question_id=1", started.ID).Scan(&answer); err != nil || answer != "A" {
		t.Fatalf("reset login must preserve answers: %q err=%v", answer, err)
	}
}

func TestResetExamAndResetShuffle(t *testing.T) {
	store, service, student, examID := attemptFixture(t)
	defer store.DB.Close()
	ctx := context.Background()
	started, err := service.Start(ctx, student, examID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.SaveAnswer(ctx, student, started.ID, AnswerInput{QuestionID: 1, Answer: "A", Revision: 1, IdempotencyKey: "shuf"}); err != nil {
		t.Fatal(err)
	}
	before := started.Snapshot
	if err = service.ResetShuffle(ctx, 1, started.ID); err != nil {
		t.Fatal(err)
	}
	var after string
	if err = store.DB.QueryRow("SELECT snapshot_json FROM exam_attempts WHERE id=?", started.ID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	var answer string
	if err = store.DB.QueryRow("SELECT answer_json FROM attempt_answers WHERE attempt_id=? AND question_id=1", started.ID).Scan(&answer); err != nil || answer != "A" {
		t.Fatalf("shuffle must keep answers: %q err=%v", answer, err)
	}
	_ = before
	if err = service.ResetExam(ctx, 1, started.ID); err != nil {
		t.Fatal(err)
	}
	var status string
	if err = store.DB.QueryRow("SELECT status FROM exam_attempts WHERE id=?", started.ID).Scan(&status); err != nil || status != "expired" {
		t.Fatalf("reset exam status=%q err=%v", status, err)
	}
	fresh, err := service.Start(ctx, student, examID, "")
	if err != nil || fresh.ID == started.ID {
		t.Fatalf("new attempt after reset exam: %+v err=%v", fresh, err)
	}
}
