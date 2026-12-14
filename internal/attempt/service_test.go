package attempt

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"ocbt/internal/academic"
	examdomain "ocbt/internal/exam"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func TestAttemptSnapshotAnswerRevisionAndSubmit(t *testing.T) {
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
	teacher, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.satu", DisplayName: "Guru Satu", Role: "teacher", Password: "password-guru-123"})
	if err != nil {
		t.Fatal(err)
	}
	otherTeacher, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.dua", DisplayName: "Guru Dua", Role: "teacher", Password: "password-guru-456"})
	if err != nil {
		t.Fatal(err)
	}
	masters := academic.New(store.DB)
	class, err := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-01", Name: "Kelas X Satu"})
	if err != nil {
		t.Fatal(err)
	}
	student, err := masters.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "000123", Username: "siswa123", DisplayName: "Siswa Satu", Password: "password-siswa", ClassID: &class.ID})
	if err != nil {
		t.Fatal(err)
	}
	exams := examdomain.New(store.DB)
	bank, err := exams.CreateBank(ctx, 1, examdomain.BankInput{Code: "BANK-X", Title: "Bank X", OwnerUserID: teacher.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err = exams.AddQuestion(ctx, 1, "admin", bank.ID, examdomain.QuestionInput{Kind: "multiple-choice", Prompt: "Dua tambah dua?", Weight: 1, Options: []examdomain.OptionInput{{Label: "A", Content: "4", Correct: true}, {Label: "B", Content: "5"}, {Label: "C", Content: "6"}}}); err != nil {
		t.Fatal(err)
	}
	if err = exams.AddQuestion(ctx, 1, "admin", bank.ID, examdomain.QuestionInput{Kind: "essay", Prompt: "Jelaskan langkahnya.", Weight: 1}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	exam, err := exams.CreateExam(ctx, 1, examdomain.ExamInput{Code: "UJIAN-X", Title: "Ujian X", BankID: bank.ID, DurationMinutes: 30, StartsAt: now.Add(-time.Minute), EndsAt: now.Add(time.Hour), ClassIDs: []int64{class.ID}, RandomizeQuestions: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = exams.Publish(ctx, 1, exam.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = store.DB.Exec("UPDATE exams SET access_token=?,passing_score=? WHERE id=?", "TOKEN-123", 60, exam.ID); err != nil {
		t.Fatal(err)
	}

	service := New(store.DB)
	service.now = func() time.Time { return now }
	if _, err = service.Start(ctx, student.UserID, exam.ID); err == nil {
		t.Fatal("exam token was not enforced")
	}
	started, err := service.Start(ctx, student.UserID, exam.ID, "TOKEN-123")
	if err != nil {
		t.Fatal(err)
	}
	if started.Status != "active" || started.DeadlineAt.After(exam.EndsAt) {
		t.Fatalf("invalid attempt: %+v", started)
	}
	resumed, err := service.Start(ctx, student.UserID, exam.ID, "TOKEN-123")
	if err != nil || resumed.ID != started.ID {
		t.Fatalf("starting an active attempt did not resume it: %+v err=%v", resumed, err)
	}
	view, err := service.View(ctx, student.UserID, started.ID)
	if err != nil || len(view.Questions) != 2 {
		t.Fatalf("invalid public attempt view: %+v err=%v", view, err)
	}
	var multipleChoiceID, essayQuestionID int64
	for _, question := range view.Questions {
		switch question.Kind {
		case "multiple-choice":
			multipleChoiceID = question.ID
		case "essay":
			essayQuestionID = question.ID
		}
	}
	if multipleChoiceID == 0 || essayQuestionID == 0 {
		t.Fatalf("fixture question types missing: %+v", view.Questions)
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "correct") {
		t.Fatal("public attempt view leaked answer key")
	}
	if err = service.FlagQuestionForClient(ctx, student.UserID, started.ID, multipleChoiceID, true, ""); err != nil {
		t.Fatalf("flagging a multiple-choice question failed: %v", err)
	}
	if err = service.FlagQuestionForClient(ctx, student.UserID, started.ID, essayQuestionID, true, ""); err == nil {
		t.Fatal("essay question accepted the legacy multiple-choice unsure marker")
	}
	if err = service.FlagQuestionForClient(ctx, 1, started.ID, multipleChoiceID, false, ""); err == nil {
		t.Fatal("another account changed the student's unsure marker")
	}
	view, err = service.View(ctx, student.UserID, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, question := range view.Questions {
		if question.ID == multipleChoiceID && !question.Flagged {
			t.Fatal("unsure marker was not restored when the attempt was loaded again")
		}
	}
	if err = service.FlagQuestionForClient(ctx, student.UserID, started.ID, multipleChoiceID, false, ""); err != nil {
		t.Fatalf("clearing the unsure marker failed: %v", err)
	}
	view, err = service.View(ctx, student.UserID, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, question := range view.Questions {
		if question.ID == multipleChoiceID && question.Flagged {
			t.Fatal("cleared unsure marker appeared again in the attempt view")
		}
	}
	if _, err = service.SaveAnswer(ctx, student.UserID, started.ID, AnswerInput{QuestionID: 1, Answer: "A", Revision: 1, IdempotencyKey: "answer-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err = service.SaveAnswer(ctx, student.UserID, started.ID, AnswerInput{QuestionID: 1, Answer: "B", Revision: 1, IdempotencyKey: "retry-old"}); err != nil {
		t.Fatal(err)
	}
	if _, err = service.SaveAnswer(ctx, student.UserID, started.ID, AnswerInput{QuestionID: 1, Answer: "B", Revision: 2, IdempotencyKey: "answer-2"}); err != nil {
		t.Fatal(err)
	}
	var answer string
	var revision int
	if err = store.DB.QueryRow("SELECT answer_json,revision FROM attempt_answers WHERE attempt_id=? AND question_id=1", started.ID).Scan(&answer, &revision); err != nil {
		t.Fatal(err)
	}
	if answer != "B" || revision != 2 {
		t.Fatalf("stale answer overwrote current answer: %s rev %d", answer, revision)
	}
	if _, err = service.SaveAnswer(ctx, student.UserID, started.ID, AnswerInput{QuestionID: 2, Answer: "Karena 2 + 2 = 4", Revision: 1, IdempotencyKey: "answer-essay"}); err != nil {
		t.Fatal(err)
	}
	if err = service.Submit(ctx, student.UserID, started.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = service.ListResultReport(ctx, otherTeacher.ID, "admin"); err == nil {
		t.Fatal("teacher forged admin role to read all result reports")
	}
	if _, err = service.ListEssayAnswers(ctx, otherTeacher.ID, "admin"); err == nil {
		t.Fatal("teacher forged admin role to read all essay answers")
	}
	answers, err := service.GetAttemptAnswers(ctx, 1, "admin", started.ID)
	if err != nil || len(answers.Items) < 2 || answers.Items[0].Answer == "" && answers.Items[1].Answer == "" {
		t.Fatalf("attempt answers: %+v err=%v", answers, err)
	}
	if _, err = service.GetAttemptAnswers(ctx, otherTeacher.ID, "teacher", started.ID); err == nil {
		t.Fatal("other teacher must not read attempt answers")
	}
	if err = service.Submit(ctx, student.UserID, started.ID); err != nil {
		t.Fatal(err)
	}
	var status string
	if err = store.DB.QueryRow("SELECT status FROM exam_attempts WHERE id=?", started.ID).Scan(&status); err != nil || status != "submitted" {
		t.Fatalf("status=%q err=%v", status, err)
	}
	if _, err = service.Result(ctx, student.UserID, started.ID); err == nil {
		t.Fatal("unpublished results were exposed to student")
	}
	if err = exams.SetResultsVisible(ctx, 1, "admin", exam.ID, true); err != nil {
		t.Fatal(err)
	}
	result, err := service.Result(ctx, student.UserID, started.ID)
	if err != nil || result.Correct != 0 || result.Incorrect != 1 || result.EssayPending != 1 || result.ObjectiveScore != 0 || result.TotalScore != nil {
		t.Fatalf("unexpected objective result: %+v err=%v", result, err)
	}
	if err = service.GradeEssay(ctx, 1, started.ID, EssayGradeInput{QuestionID: 2, Score: 1, Feedback: "Baik."}); err != nil {
		t.Fatal(err)
	}
	result, err = service.Result(ctx, student.UserID, started.ID)
	if err != nil || result.EssayPending != 0 || result.ObjectiveScore != 0 || result.TotalScore == nil || *result.TotalScore != 50 || result.Passed == nil || *result.Passed {
		t.Fatalf("unexpected graded result: %+v err=%v", result, err)
	}
	history, err := service.ListStudentResults(ctx, student.UserID)
	if err != nil || len(history) != 1 || history[0].TotalScore == nil || *history[0].TotalScore != 50 {
		t.Fatalf("unexpected student result history: %+v err=%v", history, err)
	}
	items, err := service.ListEssayAnswers(ctx, 1, "admin")
	if err != nil || len(items) != 1 || items[0].Score == nil || *items[0].Score != 1 {
		t.Fatalf("unexpected essay grading list: %+v err=%v", items, err)
	}
	otherItems, err := service.ListEssayAnswers(ctx, otherTeacher.ID, "teacher")
	if err != nil || len(otherItems) != 0 {
		t.Fatalf("other teacher saw essay milik guru lain: %+v err=%v", otherItems, err)
	}
	if err = service.GradeEssay(ctx, otherTeacher.ID, started.ID, EssayGradeInput{QuestionID: 2, Score: 0}); err == nil {
		t.Fatal("other teacher graded an essay outside their bank")
	}
}

func TestConcurrentStartKeepsOneActiveAttempt(t *testing.T) {
	store, service, student, exam := attemptFixture(t)
	defer store.DB.Close()
	ctx := context.Background()
	var wg sync.WaitGroup
	results := make(chan Attempt, 2)
	errors := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			started, err := service.Start(ctx, student, exam)
			results <- started
			errors <- err
		}()
	}
	wg.Wait()
	close(results)
	close(errors)
	var firstID int64
	for started := range results {
		if started.ID == 0 {
			t.Fatal("concurrent start returned an empty attempt")
		}
		if firstID == 0 {
			firstID = started.ID
		} else if firstID != started.ID {
			t.Fatalf("created multiple active attempts: %d and %d", firstID, started.ID)
		}
	}
	for err := range errors {
		if err != nil {
			t.Fatalf("concurrent start failed: %v", err)
		}
	}
	var active int
	if err := store.DB.QueryRow("SELECT COUNT(*) FROM exam_attempts WHERE exam_id=? AND user_id=? AND status='active'", exam, student).Scan(&active); err != nil || active != 1 {
		t.Fatalf("active attempt count=%d err=%v", active, err)
	}
}

func TestAttemptDeadlineClampsToExamEndAndRejectsLateAnswers(t *testing.T) {
	store, service, student, examID := attemptFixture(t)
	defer store.DB.Close()
	ctx := context.Background()
	current := service.now().UTC()
	examEnd := current.Add(10 * time.Minute)
	if _, err := store.DB.Exec("UPDATE exams SET ends_at=? WHERE id=?", examEnd.Format(time.RFC3339Nano), examID); err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return current }
	started, err := service.Start(ctx, student, examID)
	if err != nil {
		t.Fatal(err)
	}
	if !started.DeadlineAt.Equal(examEnd) {
		t.Fatalf("attempt deadline %s must be clamped to exam end %s", started.DeadlineAt, examEnd)
	}
	questionID := int64(1)
	current = examEnd.Add(-time.Nanosecond)
	if err = service.FlagQuestionForClient(ctx, student, started.ID, questionID, true, ""); err != nil {
		t.Fatalf("flag just before deadline rejected: %v", err)
	}
	input := AnswerInput{QuestionID: questionID, Answer: "A", Revision: 1, IdempotencyKey: "before-deadline"}
	if _, err = service.SaveAnswer(ctx, student, started.ID, input); err != nil {
		t.Fatalf("answer just before deadline rejected: %v", err)
	}
	current = examEnd
	if err = service.FlagQuestionForClient(ctx, student, started.ID, questionID, false, ""); err == nil {
		t.Fatal("flag changed at the exclusive deadline")
	}
	input.Answer, input.Revision, input.IdempotencyKey = "B", 2, "at-deadline"
	if _, err = service.SaveAnswer(ctx, student, started.ID, input); err == nil {
		t.Fatal("answer at the exclusive deadline was accepted")
	}
	var answer string
	var revision int
	if err = store.DB.QueryRow("SELECT answer_json,revision FROM attempt_answers WHERE attempt_id=? AND question_id=?", started.ID, questionID).Scan(&answer, &revision); err != nil || answer != "A" || revision != 1 {
		t.Fatalf("late answer changed persisted response: answer=%q revision=%d err=%v", answer, revision, err)
	}
}

func attemptFixture(t *testing.T) (*storage.Store, *Service, int64, int64) {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	ids := identity.New(store.DB)
	if err = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA Concurrency", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	masters := academic.New(store.DB)
	class, err := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-01", Name: "Kelas X"})
	if err != nil {
		t.Fatal(err)
	}
	student, err := masters.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "000999", Username: "siswa999", DisplayName: "Siswa", Password: "password-siswa", ClassID: &class.ID})
	if err != nil {
		t.Fatal(err)
	}
	exams := examdomain.New(store.DB)
	bank, err := exams.CreateBank(ctx, 1, examdomain.BankInput{Code: "BANK-CON", Title: "Bank Concurrency"})
	if err != nil {
		t.Fatal(err)
	}
	if err = exams.AddQuestion(ctx, 1, "admin", bank.ID, examdomain.QuestionInput{Kind: "multiple-choice", Prompt: "Satu tambah satu?", Weight: 1, Options: []examdomain.OptionInput{{Label: "A", Content: "2", Correct: true}, {Label: "B", Content: "3"}, {Label: "C", Content: "4"}}}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	exam, err := exams.CreateExam(ctx, 1, examdomain.ExamInput{Code: "CON-01", Title: "Concurrency", BankID: bank.ID, DurationMinutes: 30, StartsAt: now.Add(-time.Minute), EndsAt: now.Add(time.Hour), ClassIDs: []int64{class.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if err = exams.Publish(ctx, 1, exam.ID); err != nil {
		t.Fatal(err)
	}
	service := New(store.DB)
	service.now = func() time.Time { return now }
	return store, service, student.UserID, exam.ID
}

func TestProctorInterventionsAreAudited(t *testing.T) {
	store, service, student, exam := attemptFixture(t)
	defer store.DB.Close()
	ctx := context.Background()
	started, err := service.Start(ctx, student, exam)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.Block(ctx, 1, started.ID); err != nil {
		t.Fatal(err)
	}
	var status string
	if err = store.DB.QueryRow("SELECT status FROM exam_attempts WHERE id=?", started.ID).Scan(&status); err != nil || status != "blocked" {
		t.Fatalf("status after block=%q err=%v", status, err)
	}
	if err = service.Extend(ctx, 1, started.ID, ExtendInput{Minutes: 10, Reason: "akomodasi"}); err != nil {
		t.Fatal(err)
	}
	if err = service.Unblock(ctx, 1, started.ID); err != nil {
		t.Fatal(err)
	}
	if err = store.DB.QueryRow("SELECT status FROM exam_attempts WHERE id=?", started.ID).Scan(&status); err != nil || status != "active" {
		t.Fatalf("status after unblock=%q err=%v", status, err)
	}
	var events int
	if err = store.DB.QueryRow("SELECT COUNT(*) FROM attempt_events WHERE attempt_id=? AND event_type IN ('attempt.block','attempt.extend','attempt.unblock')", started.ID).Scan(&events); err != nil || events != 3 {
		t.Fatalf("intervention events=%d err=%v", events, err)
	}
}

func TestRandomizeSnapshotPreservesQuestionsAndOptions(t *testing.T) {
	snapshot, err := randomizeSnapshot(`[{"id":1,"kind":"multiple-choice","prompt":"A","weight":1,"position":1,"options":[{"label":"A","content":"1","correct":true},{"label":"B","content":"2","correct":false}]},{"id":2,"kind":"essay","prompt":"B","weight":2,"position":2,"options":[]}]`)
	if err != nil {
		t.Fatal(err)
	}
	var questions []attemptSnapshotQuestion
	if err = json.Unmarshal([]byte(snapshot), &questions); err != nil || len(questions) != 2 {
		t.Fatalf("invalid randomized snapshot: %s err=%v", snapshot, err)
	}
	seen := map[int64]bool{}
	for i, question := range questions {
		if question.Position != int64(i+1) || seen[question.ID] {
			t.Fatalf("invalid question order: %+v", questions)
		}
		seen[question.ID] = true
	}
	if len(questions[0].Options) == 2 && (questions[0].Options[0].Position != 1 || questions[0].Options[1].Position != 2) {
		t.Fatalf("invalid option order: %+v", questions[0].Options)
	}
}

func TestSaveAnswerAckRevision(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	_ = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	academics := academic.New(store.DB)
	class, _ := academics.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-ACK", Name: "Kelas ACK"})
	student, err := academics.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "ACK-01", Username: "siswa.ack", DisplayName: "Siswa ACK", Password: "password-siswa", ClassID: &class.ID})
	if err != nil {
		t.Fatal(err)
	}
	exams := examdomain.New(store.DB)
	bank, _ := exams.CreateBank(ctx, 1, examdomain.BankInput{Code: "ACK", Title: "Bank ACK"})
	_ = exams.AddQuestion(ctx, 1, "admin", bank.ID, examdomain.QuestionInput{Kind: "multiple-choice", Prompt: "1+1?", Weight: 1, Options: []examdomain.OptionInput{{Label: "A", Content: "2", Correct: true}, {Label: "B", Content: "3"}, {Label: "C", Content: "4"}}})
	start := time.Now().UTC().Add(-time.Minute)
	exam, err := exams.CreateExam(ctx, 1, examdomain.ExamInput{Code: "ACK-EX", Title: "Ujian ACK", BankID: bank.ID, DurationMinutes: 30, StartsAt: start, EndsAt: start.Add(2 * time.Hour), ClassIDs: []int64{class.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if err = exams.Publish(ctx, 1, exam.ID); err != nil {
		t.Fatal(err)
	}
	service := New(store.DB)
	started, err := service.Start(ctx, student.UserID, exam.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	ack, err := service.SaveAnswer(ctx, student.UserID, started.ID, AnswerInput{QuestionID: 1, Answer: "A", Revision: 1, IdempotencyKey: "ack-1"})
	if err != nil || ack.Revision != 1 || ack.QuestionID != 1 || ack.SavedAt.IsZero() {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	stale, err := service.SaveAnswer(ctx, student.UserID, started.ID, AnswerInput{QuestionID: 1, Answer: "B", Revision: 1, IdempotencyKey: "ack-stale"})
	if err != nil || stale.Revision != 1 {
		t.Fatalf("stale ack should succeed with existing revision: %+v err=%v", stale, err)
	}
	if !stale.SavedAt.Equal(ack.SavedAt) {
		t.Fatalf("stale ack SavedAt must match prior save: got %v want %v", stale.SavedAt, ack.SavedAt)
	}
	newer, err := service.SaveAnswer(ctx, student.UserID, started.ID, AnswerInput{QuestionID: 1, Answer: "B", Revision: 2, IdempotencyKey: "ack-2"})
	if err != nil || newer.Revision != 2 {
		t.Fatalf("newer ack=%+v err=%v", newer, err)
	}
}
