package attempt

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

func calculateObjectiveScore(ctx context.Context, tx *sql.Tx, attemptID int64, snapshot string) (Result, error) {
	var questions []scoreQuestion
	if err := json.Unmarshal([]byte(snapshot), &questions); err != nil {
		return Result{}, fmt.Errorf("snapshot nilai tidak valid")
	}
	answers := map[int64]string{}
	rows, err := tx.QueryContext(ctx, "SELECT question_id,answer_json FROM attempt_answers WHERE attempt_id=?", attemptID)
	if err != nil {
		return Result{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var questionID int64
		var answer string
		if err := rows.Scan(&questionID, &answer); err != nil {
			return Result{}, err
		}
		answers[questionID] = answer
	}
	if err := rows.Err(); err != nil {
		return Result{}, err
	}
	if err := rows.Close(); err != nil {
		return Result{}, err
	}
	var scoringMode string
	var objectiveQuestionCount int
	var objectiveWeightPercent, essayWeightPercent float64
	if err := tx.QueryRowContext(ctx, `SELECT e.scoring_mode,e.objective_question_count,e.objective_weight_percent,e.essay_weight_percent
		FROM exams e JOIN exam_attempts a ON a.exam_id=e.id WHERE a.id=?`, attemptID).
		Scan(&scoringMode, &objectiveQuestionCount, &objectiveWeightPercent, &essayWeightPercent); err != nil {
		return Result{}, err
	}
	hiddenQuestions := map[int64]bool{}
	if scoringMode == "legacy" {
		allQuestions := make([]scoreQuestion, 0, len(questions))
		rows, err := tx.QueryContext(ctx, `SELECT question_id,question_json,is_displayed FROM attempt_questions
			WHERE attempt_id=? ORDER BY position`, attemptID)
		if err != nil {
			return Result{}, err
		}
		for rows.Next() {
			var questionID int64
			var encoded string
			var displayed bool
			var question scoreQuestion
			if err = rows.Scan(&questionID, &encoded, &displayed); err != nil {
				rows.Close()
				return Result{}, err
			}
			if err = json.Unmarshal([]byte(encoded), &question); err != nil {
				rows.Close()
				return Result{}, fmt.Errorf("snapshot soal esai tidak valid")
			}
			allQuestions = append(allQuestions, question)
			if !displayed {
				hiddenQuestions[questionID] = true
			}
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return Result{}, err
		}
		if err = rows.Close(); err != nil {
			return Result{}, err
		}
		questions = allQuestions
	}
	result := Result{AttemptID: attemptID}
	var objectiveWeight, totalWeight, objectiveEarned, totalEarned, essayEarned float64
	for _, question := range questions {
		if question.Kind == "essay" {
			totalWeight += question.Weight
			var score float64
			var ok bool
			if err := tx.QueryRowContext(ctx, "SELECT score FROM attempt_essay_grades WHERE attempt_id=? AND question_id=?", attemptID, question.ID).Scan(&score); err == nil {
				ok = true
			} else if !errors.Is(err, sql.ErrNoRows) {
				return Result{}, err
			}
			if ok {
				totalEarned += score
				essayEarned += score
			} else {
				result.EssayPending++
			}
			continue
		}
		if scoringMode == "legacy" {
			answer := answers[question.ID]
			if answer == "" {
				if hiddenQuestions[question.ID] {
					result.Incorrect++
				} else {
					result.Unanswered++
				}
				continue
			}
			if answerIsCorrect(question, answer) {
				result.Correct++
			} else {
				result.Incorrect++
			}
			continue
		}
		if question.Weight <= 0 {
			continue
		}
		totalWeight += question.Weight
		objectiveWeight += question.Weight
		answer := answers[question.ID]
		if answer == "" {
			result.Unanswered++
			continue
		}
		if answerIsCorrect(question, answer) {
			result.Correct++
			objectiveEarned += question.Weight
			totalEarned += question.Weight
		} else {
			result.Incorrect++
		}
	}
	if scoringMode == "legacy" {
		if objectiveQuestionCount < 1 {
			return Result{}, fmt.Errorf("denominator nilai PG legacy tidak valid")
		}
		result.ObjectiveScore = math.Round(float64(result.Correct) * objectiveWeightPercent / float64(objectiveQuestionCount))
		total := result.ObjectiveScore + math.Trunc(essayEarned)*essayWeightPercent/100
		result.TotalScore = &total
		return result, nil
	}
	if objectiveWeight > 0 {
		result.ObjectiveScore = objectiveEarned / objectiveWeight * 100
	}
	if result.EssayPending == 0 && totalWeight > 0 {
		total := totalEarned / totalWeight * 100
		result.TotalScore = &total
	}
	return result, nil
}

func answerIsCorrect(question scoreQuestion, answer string) bool {
	for _, option := range question.Options {
		if option.Label == answer && option.Correct {
			return true
		}
	}
	return false
}

func applyPassingScore(passing float64, total *float64) *bool {
	if passing <= 0 || total == nil {
		return nil
	}
	passed := *total >= passing
	return &passed
}
