package exam

import (
	"time"
)

type Bank struct {
	ID            int64  `json:"id"`
	Code          string `json:"code"`
	Title         string `json:"title"`
	SubjectID     *int64 `json:"subjectId,omitempty"`
	OwnerUserID   int64  `json:"ownerUserId"`
	OwnerName     string `json:"ownerName"`
	QuestionCount int    `json:"questionCount"`
	Active        bool   `json:"active"`
}

type BankInput struct {
	Code        string `json:"code"`
	Title       string `json:"title"`
	SubjectID   *int64 `json:"subjectId"`
	OwnerUserID int64  `json:"ownerUserId"`
}

type OptionInput struct {
	Label   string `json:"label"`
	Content string `json:"content"`
	Correct bool   `json:"correct"`
}

type QuestionInput struct {
	Kind    string        `json:"kind"`
	Prompt  string        `json:"prompt"`
	Weight  float64       `json:"weight"`
	Options []OptionInput `json:"options"`
}

type QuestionOption struct {
	Label   string `json:"label"`
	Content string `json:"content"`
	Correct bool   `json:"correct"`
}

type QuestionItem struct {
	ID       int64            `json:"id"`
	BankID   int64            `json:"bankId"`
	Kind     string           `json:"kind"`
	Prompt   string           `json:"prompt"`
	Weight   float64          `json:"weight"`
	Position int64            `json:"position"`
	Options  []QuestionOption `json:"options"`
}

type ExamInput struct {
	Code                   string    `json:"code"`
	Title                  string    `json:"title"`
	BankID                 int64     `json:"bankId"`
	DurationMinutes        int       `json:"durationMinutes"`
	StartsAt               time.Time `json:"startsAt"`
	EndsAt                 time.Time `json:"endsAt"`
	AccessToken            string    `json:"accessToken"`
	UsesGlobalToken        bool      `json:"usesGlobalToken"`
	SingleSessionLock      bool      `json:"singleSessionLock"`
	DisplayObjectiveCount  int       `json:"displayObjectiveCount"`
	DisplayEssayCount      int       `json:"displayEssayCount"`
	RandomizeQuestions     bool      `json:"randomizeQuestions"`
	RandomizeOptions       bool      `json:"randomizeOptions"`
	ResultsVisible         bool      `json:"resultsVisible"`
	ReligionFilter         string    `json:"religionFilter"`
	ScoringMode            string    `json:"scoringMode"`
	ObjectiveQuestionCount int       `json:"objectiveQuestionCount"`
	ObjectiveWeightPercent float64   `json:"objectiveWeightPercent"`
	EssayWeightPercent     float64   `json:"essayWeightPercent"`
	ClassIDs               []int64   `json:"classIds"`
	RoomIDs                []int64   `json:"roomIds"`
	SchoolSessionIDs       []int64   `json:"schoolSessionIds"`
	PassingScore           float64   `json:"passingScore"`
	RulesText              string    `json:"rulesText"`
}

type Exam struct {
	ID                     int64     `json:"id"`
	Code                   string    `json:"code"`
	Title                  string    `json:"title"`
	Status                 string    `json:"status"`
	BankID                 int64     `json:"bankId"`
	DurationMinutes        int       `json:"durationMinutes"`
	StartsAt               time.Time `json:"startsAt"`
	EndsAt                 time.Time `json:"endsAt"`
	UsesGlobalToken        bool      `json:"usesGlobalToken"`
	SingleSessionLock      bool      `json:"singleSessionLock"`
	DisplayObjectiveCount  int       `json:"displayObjectiveCount"`
	DisplayEssayCount      int       `json:"displayEssayCount"`
	BankTitle              string    `json:"bankTitle"`
	PassingScore           float64   `json:"passingScore"`
	RandomizeQuestions     bool      `json:"randomizeQuestions"`
	RandomizeOptions       bool      `json:"randomizeOptions"`
	ResultsVisible         bool      `json:"resultsVisible"`
	ReligionFilter         string    `json:"religionFilter"`
	ScoringMode            string    `json:"scoringMode"`
	ObjectiveQuestionCount int       `json:"objectiveQuestionCount"`
	ObjectiveWeightPercent float64   `json:"objectiveWeightPercent"`
	EssayWeightPercent     float64   `json:"essayWeightPercent"`
	ClassIDs               []int64   `json:"classIds"`
	ClassNames             []string  `json:"classNames"`
	RoomIDs                []int64   `json:"roomIds"`
	RoomNames              []string  `json:"roomNames"`
	SchoolSessionIDs       []int64   `json:"schoolSessionIds"`
	SchoolSessionNames     []string  `json:"schoolSessionNames"`
	EligibleParticipants   int       `json:"eligibleParticipants"`
	RulesText              string    `json:"rulesText"`
}

type PublishedSchedule struct {
	ID              int64     `json:"id"`
	Code            string    `json:"code"`
	Title           string    `json:"title"`
	DurationMinutes int       `json:"durationMinutes"`
	StartsAt        time.Time `json:"startsAt"`
	EndsAt          time.Time `json:"endsAt"`
	BankTitle       string    `json:"bankTitle"`
	Classes         []string  `json:"classes"`
	RequiresToken   bool      `json:"requiresToken"`
	PassingScore    float64   `json:"passingScore"`
	RulesText       string    `json:"rulesText"`
}

type GlobalToken struct {
	Token     string    `json:"token"`
	UpdatedAt time.Time `json:"updatedAt,omitempty"`
}

type snapshotMedia struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
	Mime string `json:"mime"`
}

type snapshotOption struct {
	Label    string          `json:"label"`
	Content  string          `json:"content"`
	Correct  bool            `json:"correct"`
	Position int64           `json:"position"`
	Media    []snapshotMedia `json:"media,omitempty"`
}

type snapshotQuestion struct {
	ID       int64            `json:"id"`
	Kind     string           `json:"kind"`
	Prompt   string           `json:"prompt"`
	Weight   float64          `json:"weight"`
	Position int64            `json:"position"`
	Options  []snapshotOption `json:"options"`
	Media    []snapshotMedia  `json:"media,omitempty"`
}
