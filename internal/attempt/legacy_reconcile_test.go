package attempt

import (
	"fmt"
	"math"
	"testing"

	examdomain "ocbt/internal/exam"
)

// phpOracle reproduces the legacy PHP grading scripts literally:
//
//	skor  = round((benar / (jml_soal/100)) * (bobot_pg/100))   // PHP round: half away from zero
//	esai  = intval(sum(nilai_esai)) * bobot_esai / 100
//	total = skor + esai
//
// The numbers below are what the PHP code computes for the same inputs, so any
// drift in the Go implementation shows up as a failing row.
func phpOracle(benar, jmlSoal int, bobotPG, bobotEsai float64, essayScores []float64) (skor, total float64) {
	skor = math.Round(float64(benar) / (float64(jmlSoal) / 100) * (bobotPG / 100))
	var sum float64
	for _, v := range essayScores {
		sum += v
	}
	total = skor + math.Trunc(sum)*bobotEsai/100
	return skor, total
}

func TestLegacyGradeReconciliationAgainstPHPFormulas(t *testing.T) {
	cases := []struct {
		name         string
		pgTotal      int // jml_soal == number of PG in the bank
		correct      int
		wrong        int // answered but incorrect; the rest stay blank
		bobotPG      float64
		bobotEsai    float64
		essays       []float64
		kkm          float64
		wantSkor     float64 // hand-computed from the PHP formula
		wantTotal    float64
		wantPassed   bool
		wantNoPassed bool // kkm = 0 means "no KKM": Passed must stay nil
	}{
		{name: "all correct, PG only", pgTotal: 10, correct: 10, bobotPG: 100, kkm: 75, wantSkor: 100, wantTotal: 100, wantPassed: true},
		{name: "none answered", pgTotal: 10, correct: 0, bobotPG: 100, kkm: 75, wantSkor: 0, wantTotal: 0, wantPassed: false},
		{name: "wrong counts like blank", pgTotal: 10, correct: 5, wrong: 5, bobotPG: 100, kkm: 75, wantSkor: 50, wantTotal: 50, wantPassed: false},
		{name: "half rounds up 12.5 -> 13", pgTotal: 8, correct: 1, bobotPG: 100, kkm: 0, wantSkor: 13, wantTotal: 13, wantNoPassed: true},
		{name: "37.5 -> 38", pgTotal: 8, correct: 3, bobotPG: 100, kkm: 38, wantSkor: 38, wantTotal: 38, wantPassed: true},
		{name: "weighted 60% of 7/25 = 16.8 -> 17", pgTotal: 25, correct: 7, bobotPG: 60, bobotEsai: 40, essays: []float64{}, kkm: 0, wantSkor: 17, wantTotal: 17, wantNoPassed: true},
		{name: "essay sum 16.4 is truncated to 16 then 40%", pgTotal: 5, correct: 4, bobotPG: 60, bobotEsai: 40, essays: []float64{7.5, 8.9}, kkm: 55, wantSkor: 48, wantTotal: 54.4, wantPassed: false},
		{name: "essay sum 29.97 truncates to 29", pgTotal: 4, correct: 4, bobotPG: 70, bobotEsai: 30, essays: []float64{9.99, 9.99, 9.99}, kkm: 90, wantSkor: 70, wantTotal: 78.7, wantPassed: false},
		{name: "KKM boundary is inclusive", pgTotal: 4, correct: 3, bobotPG: 100, kkm: 75, wantSkor: 75, wantTotal: 75, wantPassed: true},
	}
	for index, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, service, student, examID := attemptFixture(t)
			defer store.DB.Close()
			ctx := t.Context()
			var bankID int64
			if err := store.DB.QueryRow("SELECT bank_id FROM exams WHERE id=?", examID).Scan(&bankID); err != nil {
				t.Fatal(err)
			}
			exams := examdomain.New(store.DB)
			// The fixture bank already holds one PG.
			for i := 1; i < tc.pgTotal; i++ {
				if err := exams.AddQuestion(ctx, 1, "admin", bankID, examdomain.QuestionInput{Kind: "multiple-choice", Prompt: fmt.Sprintf("Soal rekonsiliasi %d-%d", index, i), Weight: 1, Options: []examdomain.OptionInput{{Label: "A", Content: "Benar", Correct: true}, {Label: "B", Content: "Salah"}, {Label: "C", Content: "Lain"}}}); err != nil {
					t.Fatal(err)
				}
			}
			for i := range tc.essays {
				if err := exams.AddQuestion(ctx, 1, "admin", bankID, examdomain.QuestionInput{Kind: "essay", Prompt: fmt.Sprintf("Esai rekonsiliasi %d", i), Weight: 1}); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := store.DB.Exec(`UPDATE exams SET status='draft',scoring_mode='legacy',objective_question_count=?,
				display_objective_count=?,display_essay_count=?,objective_weight_percent=?,essay_weight_percent=?,passing_score=?,results_visible=1 WHERE id=?`,
				tc.pgTotal, tc.pgTotal, len(tc.essays), tc.bobotPG, tc.bobotEsai, tc.kkm, examID); err != nil {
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
			if err != nil {
				t.Fatal(err)
			}
			answered := 0
			for _, question := range view.Questions {
				if question.Kind == "essay" {
					continue
				}
				var answer string
				switch {
				case answered < tc.correct:
					answer = "A"
				case answered < tc.correct+tc.wrong:
					answer = "B"
				default:
					answered++
					continue
				}
				answered++
				if _, err = service.SaveAnswer(ctx, student, started.ID, AnswerInput{QuestionID: question.ID, Answer: answer, Revision: 1, IdempotencyKey: fmt.Sprintf("rec-%d-%d", index, question.ID)}); err != nil {
					t.Fatal(err)
				}
			}
			if err = service.Submit(ctx, student, started.ID); err != nil {
				t.Fatal(err)
			}
			if len(tc.essays) > 0 {
				essays, listErr := service.ListEssayAnswers(ctx, 1, "admin")
				if listErr != nil || len(essays) != len(tc.essays) {
					t.Fatalf("essay list: %+v %v", essays, listErr)
				}
				for i, essay := range essays {
					if err = service.GradeEssay(ctx, 1, started.ID, EssayGradeInput{QuestionID: essay.QuestionID, Score: tc.essays[i]}); err != nil {
						t.Fatal(err)
					}
				}
			}
			result, err := service.Result(ctx, student, started.ID)
			if err != nil {
				t.Fatal(err)
			}
			oracleSkor, oracleTotal := phpOracle(tc.correct, tc.pgTotal, tc.bobotPG, tc.bobotEsai, tc.essays)
			if oracleSkor != tc.wantSkor || math.Abs(oracleTotal-tc.wantTotal) > 1e-9 {
				t.Fatalf("test table disagrees with the PHP oracle: skor %v/%v total %v/%v", oracleSkor, tc.wantSkor, oracleTotal, tc.wantTotal)
			}
			if result.ObjectiveScore != tc.wantSkor {
				t.Fatalf("objective score %v, PHP %v", result.ObjectiveScore, tc.wantSkor)
			}
			if result.TotalScore == nil || math.Abs(*result.TotalScore-tc.wantTotal) > 1e-9 {
				t.Fatalf("total %v, PHP %v", result.TotalScore, tc.wantTotal)
			}
			if tc.wantNoPassed {
				if result.Passed != nil {
					t.Fatalf("without KKM Passed must be nil: %v", *result.Passed)
				}
			} else if result.Passed == nil || *result.Passed != tc.wantPassed {
				t.Fatalf("KKM %v: passed %v, want %v", tc.kkm, result.Passed, tc.wantPassed)
			}
			if result.Correct != tc.correct {
				t.Fatalf("correct %d, want %d", result.Correct, tc.correct)
			}
			if result.Incorrect+result.Unanswered != tc.pgTotal-tc.correct {
				t.Fatalf("incorrect+blank %d+%d, want %d", result.Incorrect, result.Unanswered, tc.pgTotal-tc.correct)
			}
		})
	}
}
