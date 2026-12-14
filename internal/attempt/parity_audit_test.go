package attempt

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"ocbt/internal/academic"
	examdomain "ocbt/internal/exam"
	"ocbt/internal/identity"
)

func TestBrowserLeaseFencesAnswersAndAllowsRecovery(t *testing.T) {
	store, service, student, examID := attemptFixture(t)
	defer store.DB.Close()
	ctx := t.Context()
	if _, err := store.DB.Exec("UPDATE exams SET single_session_lock=1 WHERE id=?", examID); err != nil {
		t.Fatal(err)
	}
	first, err := service.StartForClient(ctx, student, examID, "", "browser-a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.StartForClient(ctx, student, examID, "", "browser-b"); err == nil {
		t.Fatal("live browser lease was stolen")
	}
	if err = service.Heartbeat(ctx, student, first.ID, "browser-b"); err == nil {
		t.Fatal("foreign heartbeat replaced live lease")
	}
	if err = service.FlagQuestionForClient(ctx, student, first.ID, 1, true, "browser-b"); err == nil {
		t.Fatal("foreign browser changed the unsure marker")
	}
	if err = service.FlagQuestionForClient(ctx, student, first.ID, 1, true, "browser-a"); err != nil {
		t.Fatalf("active browser could not mark a question unsure: %v", err)
	}
	input := AnswerInput{QuestionID: 1, Answer: "A", Revision: 1, IdempotencyKey: "lease-answer"}
	if _, err = service.SaveAnswerForClient(ctx, student, first.ID, input, "browser-b"); err == nil {
		t.Fatal("foreign browser saved an answer")
	} else if !errors.Is(err, ErrClientLeaseConflict) {
		t.Fatalf("expected ErrClientLeaseConflict, got %v", err)
	} else if !strings.Contains(err.Error(), "jawabannya tidak disimpan") {
		t.Fatalf("lease conflict should keep save-denied copy: %v", err)
	}
	if err = service.SubmitForClient(ctx, student, first.ID, "browser-b"); err == nil {
		t.Fatal("foreign browser submitted attempt")
	}
	now := service.now()
	service.now = func() time.Time { return now.Add(31 * time.Second) }
	resumed, err := service.StartForClient(ctx, student, examID, "", "browser-b")
	if err != nil || resumed.ID != first.ID {
		t.Fatalf("expired lease recovery: %+v %v", resumed, err)
	}
	if _, err = service.SaveAnswerForClient(ctx, student, first.ID, input, "browser-a"); err == nil {
		t.Fatal("old browser wrote after takeover")
	}
	if err = service.FlagQuestionForClient(ctx, student, first.ID, 1, false, "browser-a"); err == nil {
		t.Fatal("old browser changed the unsure marker after lease takeover")
	}
	if _, err = service.SaveAnswerForClient(ctx, student, first.ID, input, "browser-b"); err != nil {
		t.Fatal(err)
	}
	if err = service.Block(ctx, 1, first.ID); err != nil {
		t.Fatal(err)
	}
	if err = service.Reset(ctx, 1, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = service.StartForClient(ctx, student, examID, "", "browser-c"); err != nil {
		t.Fatal(err)
	}
	view, err := service.View(ctx, student, first.ID)
	if err != nil || len(view.Questions) != 1 || !view.Questions[0].Flagged {
		t.Fatalf("reset should preserve unsure marker: %+v err=%v", view.Questions, err)
	}
	var answer string
	if err = store.DB.QueryRow("SELECT answer_json FROM attempt_answers WHERE attempt_id=?", first.ID).Scan(&answer); err != nil || answer != "A" {
		t.Fatalf("reset lost saved answer: %q %v", answer, err)
	}
}

func TestLegacyHiddenQuestionsStayPrivateAndCanBeGraded(t *testing.T) {
	store, service, student, examID := attemptFixture(t)
	defer store.DB.Close()
	ctx := t.Context()
	var bankID int64
	if err := store.DB.QueryRow("SELECT bank_id FROM exams WHERE id=?", examID).Scan(&bankID); err != nil {
		t.Fatal(err)
	}
	exams := examdomain.New(store.DB)
	for _, prompt := range []string{"Esai satu", "Esai dua"} {
		if err := exams.AddQuestion(ctx, 1, "admin", bankID, examdomain.QuestionInput{Kind: "essay", Prompt: prompt, Weight: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.DB.Exec("UPDATE exams SET status='draft',scoring_mode='legacy',objective_question_count=1,display_essay_count=1,objective_weight_percent=80,essay_weight_percent=20,results_visible=1 WHERE id=?", examID); err != nil {
		t.Fatal(err)
	}
	if err := exams.Publish(ctx, 1, examID); err != nil {
		t.Fatal(err)
	}
	started, err := service.Start(ctx, student, examID)
	if err != nil {
		t.Fatal(err)
	}
	view, err := service.View(ctx, student, started.ID)
	if err != nil || len(view.Questions) != 2 {
		t.Fatalf("student view: %+v %v", view, err)
	}
	var hiddenID int64
	if err = store.DB.QueryRow("SELECT question_id FROM attempt_questions WHERE attempt_id=? AND is_displayed=0", started.ID).Scan(&hiddenID); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(view)
	if strings.Contains(string(payload), "correct") {
		t.Fatal("answer key leaked")
	}
	for _, question := range view.Questions {
		if question.ID == hiddenID {
			t.Fatal("hidden question leaked to student")
		}
	}
	if _, err = service.SaveAnswer(ctx, student, started.ID, AnswerInput{QuestionID: hiddenID, Answer: "forged", Revision: 1, IdempotencyKey: "hidden"}); err == nil {
		t.Fatal("student answered hidden question")
	}
	if err = service.Submit(ctx, student, started.ID); err != nil {
		t.Fatal(err)
	}
	essays, err := service.ListEssayAnswers(ctx, 1, "admin")
	if err != nil || len(essays) != 2 {
		t.Fatalf("grading list: %+v %v", essays, err)
	}
	for _, essay := range essays {
		if essay.QuestionID == hiddenID && essay.Displayed {
			t.Fatal("hidden essay was marked displayed")
		}
		if err = service.GradeEssay(ctx, 1, started.ID, EssayGradeInput{QuestionID: essay.QuestionID, Score: 10.9}); err != nil {
			t.Fatal(err)
		}
	}
	detail, err := service.GetAttemptAnswers(ctx, 1, "admin", started.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Hidden legacy rows live in attempt_questions (not attempt snapshot_json).
	foundHidden := false
	foundDisplayed := 0
	for _, item := range detail.Items {
		if item.Displayed {
			foundDisplayed++
		}
		if item.QuestionID == hiddenID {
			foundHidden = true
			if item.Displayed {
				t.Fatal("GetAttemptAnswers marked hidden question as displayed")
			}
		}
	}
	if !foundHidden {
		t.Fatal("GetAttemptAnswers omitted hidden attempt_questions row")
	}
	if foundDisplayed == 0 {
		t.Fatal("GetAttemptAnswers omitted displayed questions")
	}
	result, err := service.Result(ctx, student, started.ID)
	if err != nil || result.TotalScore == nil || *result.TotalScore != 4.2 || result.EssayPending != 0 {
		t.Fatalf("legacy essay total: %+v %v", result, err)
	}
	roster, err := service.ListParticipantStatuses(ctx, 1, "admin")
	if err != nil || len(roster) != 1 || roster[0].Questions != 2 {
		t.Fatalf("hidden questions affected progress: %+v %v", roster, err)
	}
}

func TestLegacyObjectiveScoreUsesPHPHalfUpRounding(t *testing.T) {
	store, service, student, examID := attemptFixture(t)
	defer store.DB.Close()
	ctx := t.Context()
	var bankID int64
	if err := store.DB.QueryRow("SELECT bank_id FROM exams WHERE id=?", examID).Scan(&bankID); err != nil {
		t.Fatal(err)
	}
	exams := examdomain.New(store.DB)
	for i := 0; i < 7; i++ {
		if err := exams.AddQuestion(ctx, 1, "admin", bankID, examdomain.QuestionInput{Kind: "multiple-choice", Prompt: "Soal pembulatan", Weight: 1, Options: []examdomain.OptionInput{{Label: "A", Content: "Benar", Correct: true}, {Label: "B", Content: "Salah"}, {Label: "C", Content: "Pilihan lain"}}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.DB.Exec(`UPDATE exams SET status='draft',scoring_mode='legacy',objective_question_count=8,
		display_objective_count=8,objective_weight_percent=100,essay_weight_percent=0,results_visible=1 WHERE id=?`, examID); err != nil {
		t.Fatal(err)
	}
	if err := exams.Publish(ctx, 1, examID); err != nil {
		t.Fatal(err)
	}
	started, err := service.Start(ctx, student, examID)
	if err != nil {
		t.Fatal(err)
	}
	view, err := service.View(ctx, student, started.ID)
	if err != nil || len(view.Questions) != 8 {
		t.Fatalf("expected eight displayed PG questions: %d %v", len(view.Questions), err)
	}
	if _, err = service.SaveAnswer(ctx, student, started.ID, AnswerInput{QuestionID: view.Questions[0].ID, Answer: "A", Revision: 1, IdempotencyKey: "round-half-up"}); err != nil {
		t.Fatal(err)
	}
	if err = service.Submit(ctx, student, started.ID); err != nil {
		t.Fatal(err)
	}
	result, err := service.Result(ctx, student, started.ID)
	if err != nil || result.Correct != 1 || result.Unanswered != 7 || result.ObjectiveScore != 13 {
		t.Fatalf("legacy half-up rounding mismatch (PHP round(12.5)): %+v %v", result, err)
	}
}

func TestLegacyRandomSubsetKeepsBankDenominator(t *testing.T) {
	store, service, student, examID := attemptFixture(t)
	defer store.DB.Close()
	ctx := t.Context()
	var bankID int64
	if err := store.DB.QueryRow("SELECT bank_id FROM exams WHERE id=?", examID).Scan(&bankID); err != nil {
		t.Fatal(err)
	}
	exams := examdomain.New(store.DB)
	for _, prompt := range []string{"Soal tambahan satu", "Soal tambahan dua"} {
		if err := exams.AddQuestion(ctx, 1, "admin", bankID, examdomain.QuestionInput{Kind: "multiple-choice", Prompt: prompt, Weight: 1, Options: []examdomain.OptionInput{{Label: "A", Content: "Benar", Correct: true}, {Label: "B", Content: "Salah"}, {Label: "C", Content: "Salah sekali"}}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.DB.Exec(`UPDATE exams SET status='draft',scoring_mode='legacy',objective_question_count=3,
		display_objective_count=1,objective_weight_percent=70,essay_weight_percent=30,randomize_questions=1,results_visible=1 WHERE id=?`, examID); err != nil {
		t.Fatal(err)
	}
	if err := exams.Publish(ctx, 1, examID); err != nil {
		t.Fatal(err)
	}
	started, err := service.Start(ctx, student, examID)
	if err != nil {
		t.Fatal(err)
	}
	view, err := service.View(ctx, student, started.ID)
	if err != nil || len(view.Questions) != 1 {
		t.Fatalf("random subset should display one PG: visible=%d err=%v", len(view.Questions), err)
	}
	var total, displayed int
	if err = store.DB.QueryRow("SELECT COUNT(*),SUM(is_displayed) FROM attempt_questions WHERE attempt_id=?", started.ID).Scan(&total, &displayed); err != nil || total != 3 || displayed != 1 {
		t.Fatalf("legacy snapshot should retain all bank PG internally: total=%d displayed=%d err=%v", total, displayed, err)
	}
	if _, err = service.SaveAnswer(ctx, student, started.ID, AnswerInput{QuestionID: view.Questions[0].ID, Answer: "A", Revision: 1, IdempotencyKey: "legacy-subset-answer"}); err != nil {
		t.Fatal(err)
	}
	if err = service.Submit(ctx, student, started.ID); err != nil {
		t.Fatal(err)
	}
	result, err := service.Result(ctx, student, started.ID)
	if err != nil || result.Correct != 1 || result.Incorrect != 2 || result.Unanswered != 0 || result.ObjectiveScore != 23 {
		t.Fatalf("legacy bank denominator/hidden PG behavior mismatch: %+v err=%v", result, err)
	}
}

func TestAttemptInterventionRequiresAdminOrAssignedProctor(t *testing.T) {
	store, service, student, examID := attemptFixture(t)
	defer store.DB.Close()
	ctx := t.Context()
	started, err := service.Start(ctx, student, examID)
	if err != nil {
		t.Fatal(err)
	}
	ids := identity.New(store.DB)
	proctor, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "proktor.audit", DisplayName: "Proktor Audit", Role: "proctor", Password: "password-proktor"})
	if err != nil {
		t.Fatal(err)
	}
	unassignedProctor, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "proktor.luar", DisplayName: "Proktor Luar", Role: "proctor", Password: "password-proktor-luar"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.audit", DisplayName: "Guru Audit", Role: "teacher", Password: "password-guru"})
	if err != nil {
		t.Fatal(err)
	}
	masters := academic.New(store.DB)
	room, err := masters.CreateMaster(ctx, 1, "room", academic.MasterInput{Code: "R-AUDIT", Name: "Ruang Audit"})
	if err != nil {
		t.Fatal(err)
	}
	if err = masters.SetStaffRooms(ctx, 1, proctor.ID, []int64{room.ID}); err != nil {
		t.Fatal(err)
	}
	sessionProctor, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "proktor.sesi", DisplayName: "Proktor Sesi", Role: "proctor", Password: "password-proktor-sesi"})
	if err != nil {
		t.Fatal(err)
	}
	session, err := masters.CreateMaster(ctx, 1, "school-session", academic.MasterInput{Code: "S-AUDIT", Name: "Sesi Audit"})
	if err != nil {
		t.Fatal(err)
	}
	if err = masters.SetStaffSessions(ctx, 1, sessionProctor.ID, []int64{session.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.DB.Exec("UPDATE students SET room_id=? WHERE user_id=?", room.ID, student); err != nil {
		t.Fatal(err)
	}
	if _, err = store.DB.Exec("UPDATE students SET school_session_id=? WHERE user_id=?", session.ID, student); err != nil {
		t.Fatal(err)
	}
	if _, err = store.DB.Exec("INSERT INTO exam_rooms(exam_id,room_id) VALUES(?,?)", examID, room.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = store.DB.Exec("INSERT INTO exam_school_sessions(exam_id,school_session_id) VALUES(?,?)", examID, session.ID); err != nil {
		t.Fatal(err)
	}
	if err = service.CanManageAttempt(ctx, 1, started.ID); err != nil {
		t.Fatalf("admin should manage any school attempt: %v", err)
	}
	if err = service.CanManageAttempt(ctx, proctor.ID, started.ID); err != nil {
		t.Fatalf("assigned proctor should manage attempt in assigned room: %v", err)
	}
	if err = service.CanManageAttempt(ctx, sessionProctor.ID, started.ID); err != nil {
		t.Fatalf("assigned proctor should manage attempt in assigned session: %v", err)
	}
	if err = service.CanManageAttempt(ctx, unassignedProctor.ID, started.ID); err == nil {
		t.Fatal("proctor without matching room/session assignment managed attempt")
	}
	if err = service.CanManageAttempt(ctx, other.ID, started.ID); err == nil {
		t.Fatal("teacher must not manage attempts")
	}
	if err = service.CanManageAttempt(ctx, proctor.ID, started.ID+1000); err == nil {
		t.Fatal("proctor must not manage a nonexistent attempt")
	}
	visible, err := service.ListParticipantStatuses(ctx, proctor.ID, "proctor")
	if err != nil || len(visible) != 1 || visible[0].AttemptID != started.ID {
		t.Fatalf("assigned proctor participant scope: %+v err=%v", visible, err)
	}
	if _, err = service.ListParticipantStatuses(ctx, unassignedProctor.ID, "admin"); err == nil {
		t.Fatal("proctor forged admin role to list all participants")
	}
	visible, err = service.ListParticipantStatuses(ctx, unassignedProctor.ID, "proctor")
	if err != nil || len(visible) != 0 {
		t.Fatalf("unassigned proctor saw participants: %+v err=%v", visible, err)
	}
	if err = service.Block(ctx, unassignedProctor.ID, started.ID); err == nil {
		t.Fatal("unassigned proctor blocked attempt")
	}
	if err = service.Block(ctx, proctor.ID, started.ID); err != nil {
		t.Fatal(err)
	}
	if err = service.Extend(ctx, proctor.ID, started.ID, ExtendInput{Minutes: 10, Reason: "akomodasi"}); err != nil {
		t.Fatal(err)
	}
	if err = service.Reset(ctx, proctor.ID, started.ID); err != nil {
		t.Fatalf("assigned proctor could not reset login: %v", err)
	}
	if err = service.Block(ctx, proctor.ID, started.ID); err != nil {
		t.Fatal(err)
	}
	if err = service.Unblock(ctx, proctor.ID, started.ID); err != nil {
		t.Fatal(err)
	}
	if err = service.ForceFinish(ctx, proctor.ID, started.ID); err != nil {
		t.Fatal(err)
	}
}
