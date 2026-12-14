package attempt

import (
	cryptorand "crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
)

func secureShuffle[T any](items []T) error {
	for i := len(items) - 1; i > 0; i-- {
		n, err := cryptorand.Int(cryptorand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return err
		}
		j := int(n.Int64())
		items[i], items[j] = items[j], items[i]
	}
	return nil
}

func randomizeSnapshot(snapshot string, randomize ...bool) (string, error) {
	// Keep the original one-argument helper behavior for older callers while
	// allowing exam settings to control each permutation independently.
	randomizeQuestions, randomizeOptions := true, true
	if len(randomize) > 0 {
		randomizeQuestions = randomize[0]
	}
	if len(randomize) > 1 {
		randomizeOptions = randomize[1]
	}
	var questions []attemptSnapshotQuestion
	if err := json.Unmarshal([]byte(snapshot), &questions); err != nil {
		return "", fmt.Errorf("snapshot ujian tidak valid")
	}
	if randomizeQuestions {
		if err := secureShuffle(questions); err != nil {
			return "", fmt.Errorf("acak soal gagal: %w", err)
		}
	}
	for i := range questions {
		questions[i].Position = int64(i + 1)
		if randomizeOptions && questions[i].Kind == "multiple-choice" {
			if err := secureShuffle(questions[i].Options); err != nil {
				return "", fmt.Errorf("acak opsi gagal: %w", err)
			}
			for j := range questions[i].Options {
				questions[i].Options[j].Position = int64(j + 1)
				if j < 26 {
					questions[i].Options[j].Label = string(rune('A' + j))
				}
			}
		}
	}
	encoded, err := json.Marshal(questions)
	if err != nil {
		return "", fmt.Errorf("snapshot ujian tidak dapat disimpan")
	}
	return string(encoded), nil
}

func publicView(a Attempt) (View, error) {
	var questions []struct {
		ID       int64         `json:"id"`
		Kind     string        `json:"kind"`
		Prompt   string        `json:"prompt"`
		Weight   float64       `json:"weight"`
		Position int64         `json:"position"`
		Media    []PublicMedia `json:"media"`
		Options  []struct {
			Label    string        `json:"label"`
			Content  string        `json:"content"`
			Position int64         `json:"position"`
			Media    []PublicMedia `json:"media"`
		} `json:"options"`
	}
	if err := json.Unmarshal([]byte(a.Snapshot), &questions); err != nil {
		return View{}, fmt.Errorf("snapshot ujian tidak valid")
	}
	view := View{ID: a.ID, ExamID: a.ExamID, AttemptNo: a.AttemptNo, Status: a.Status, StartedAt: a.StartedAt, DeadlineAt: a.DeadlineAt, Questions: []PublicQuestion{}, Answers: []SavedAnswer{}}
	for _, question := range questions {
		item := PublicQuestion{ID: question.ID, Kind: question.Kind, Prompt: question.Prompt, Weight: question.Weight, Position: question.Position, Options: []PublicOption{}, Media: question.Media}
		if item.Media == nil {
			item.Media = []PublicMedia{}
		}
		for _, option := range question.Options {
			opt := PublicOption{Label: option.Label, Content: option.Content, Position: option.Position, Media: option.Media}
			if opt.Media == nil {
				opt.Media = []PublicMedia{}
			}
			item.Options = append(item.Options, opt)
		}
		view.Questions = append(view.Questions, item)
	}
	return view, nil
}

func limitDisplayedQuestions(snapshot string, objectiveLimit, essayLimit int, randomizeQuestions bool) (string, error) {
	var questions []attemptSnapshotQuestion
	if err := json.Unmarshal([]byte(snapshot), &questions); err != nil {
		return "", fmt.Errorf("snapshot ujian tidak valid")
	}
	if randomizeQuestions {
		if err := secureShuffle(questions); err != nil {
			return "", fmt.Errorf("acak soal gagal: %w", err)
		}
	}
	objectiveSeen, essaySeen := 0, 0
	selected := make([]attemptSnapshotQuestion, 0, len(questions))
	for _, question := range questions {
		keep := true
		switch question.Kind {
		case "multiple-choice":
			objectiveSeen++
			keep = objectiveLimit == 0 || objectiveSeen <= objectiveLimit
		case "essay":
			essaySeen++
			keep = essayLimit == 0 || essaySeen <= essayLimit
		default:
			return "", fmt.Errorf("jenis soal pada snapshot tidak valid")
		}
		if keep {
			selected = append(selected, question)
		}
	}
	if len(selected) == 0 {
		return "", fmt.Errorf("batas jumlah soal tidak menghasilkan soal untuk ujian")
	}
	for i := range selected {
		selected[i].Position = int64(i + 1)
	}
	encoded, err := json.Marshal(selected)
	if err != nil {
		return "", fmt.Errorf("snapshot ujian tidak dapat disimpan")
	}
	return string(encoded), nil
}

// parseAttemptSnapshotQuestions decodes attempt.snapshot_json as a question list.
// Empty snapshots and migrator placeholders ({"legacy":true}) yield an empty list
// without error; any other corrupt JSON fails explicitly.
func parseAttemptSnapshotQuestions(snapshot string) ([]attemptSnapshotQuestion, error) {
	raw := strings.TrimSpace(snapshot)
	if raw == "" || raw == "null" {
		return nil, nil
	}
	var questions []attemptSnapshotQuestion
	if err := json.Unmarshal([]byte(raw), &questions); err == nil {
		return questions, nil
	}
	var marker struct {
		Legacy bool `json:"legacy"`
	}
	if err := json.Unmarshal([]byte(raw), &marker); err == nil && marker.Legacy {
		return nil, nil
	}
	return nil, fmt.Errorf("snapshot ujian tidak valid")
}

func attemptAnswerItemFromQuestion(qid, position int64, q attemptSnapshotQuestion, answer string, displayed bool) AttemptAnswerItem {
	item := AttemptAnswerItem{
		QuestionID: qid,
		Position:   position,
		Kind:       q.Kind,
		Prompt:     q.Prompt,
		Weight:     q.Weight,
		Answer:     answer,
		Displayed:  displayed,
	}
	if q.Kind == "multiple-choice" {
		for _, opt := range q.Options {
			if opt.Correct {
				item.CorrectKey = opt.Label
				break
			}
		}
	}
	return item
}
