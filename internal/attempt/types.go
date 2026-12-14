package attempt

import (
	"time"
)

type Attempt struct {
	ID         int64     `json:"id"`
	ExamID     int64     `json:"examId"`
	UserID     int64     `json:"userId"`
	AttemptNo  int       `json:"attemptNo"`
	Status     string    `json:"status"`
	Snapshot   string    `json:"-"`
	StartedAt  time.Time `json:"startedAt"`
	DeadlineAt time.Time `json:"deadlineAt"`
}

type PublicMedia struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
	Mime string `json:"mime"`
}

type PublicOption struct {
	Label    string        `json:"label"`
	Content  string        `json:"content"`
	Position int64         `json:"position"`
	Media    []PublicMedia `json:"media,omitempty"`
}

type PublicQuestion struct {
	ID       int64          `json:"id"`
	Kind     string         `json:"kind"`
	Prompt   string         `json:"prompt"`
	Weight   float64        `json:"weight"`
	Position int64          `json:"position"`
	Flagged  bool           `json:"flagged"`
	Options  []PublicOption `json:"options"`
	Media    []PublicMedia  `json:"media,omitempty"`
}

type View struct {
	ID         int64            `json:"id"`
	ExamID     int64            `json:"examId"`
	AttemptNo  int              `json:"attemptNo"`
	Status     string           `json:"status"`
	StartedAt  time.Time        `json:"startedAt"`
	DeadlineAt time.Time        `json:"deadlineAt"`
	Questions  []PublicQuestion `json:"questions"`
	Answers    []SavedAnswer    `json:"answers"`
}

type SavedAnswer struct {
	QuestionID int64  `json:"questionId"`
	Answer     string `json:"answer"`
	Revision   int    `json:"revision"`
}

type AnswerAck struct {
	Revision   int       `json:"revision"`
	SavedAt    time.Time `json:"savedAt"`
	QuestionID int64     `json:"questionId"`
}

type ParticipantStatus struct {
	AttemptID      int64      `json:"attemptId"`
	ExamID         int64      `json:"examId"`
	ExamTitle      string     `json:"examTitle"`
	StudentID      int64      `json:"studentId"`
	StudentName    string     `json:"studentName"`
	Username       string     `json:"username"`
	Status         string     `json:"status"`
	Online         bool       `json:"online"`
	LastActivityAt *time.Time `json:"lastActivityAt,omitempty"`
	Answered       int        `json:"answered"`
	Questions      int        `json:"questions"`
	StartedAt      *time.Time `json:"startedAt,omitempty"`
	DeadlineAt     *time.Time `json:"deadlineAt,omitempty"`
}

type Result struct {
	AttemptID      int64    `json:"attemptId"`
	Status         string   `json:"status"`
	Correct        int      `json:"correct"`
	Incorrect      int      `json:"incorrect"`
	Unanswered     int      `json:"unanswered"`
	EssayPending   int      `json:"essayPending"`
	ObjectiveScore float64  `json:"objectiveScore"`
	TotalScore     *float64 `json:"totalScore,omitempty"`
	PassingScore   float64  `json:"passingScore"`
	Passed         *bool    `json:"passed,omitempty"`
}

type StudentResultSummary struct {
	AttemptID      int64     `json:"attemptId"`
	ExamID         int64     `json:"examId"`
	ExamTitle      string    `json:"examTitle"`
	SubmittedAt    time.Time `json:"submittedAt"`
	Correct        int       `json:"correct"`
	Incorrect      int       `json:"incorrect"`
	Unanswered     int       `json:"unanswered"`
	EssayPending   int       `json:"essayPending"`
	ObjectiveScore float64   `json:"objectiveScore"`
	TotalScore     *float64  `json:"totalScore,omitempty"`
	PassingScore   float64   `json:"passingScore"`
	Passed         *bool     `json:"passed,omitempty"`
}

type ResultReportRow struct {
	AttemptID      int64     `json:"attemptId"`
	ExamID         int64     `json:"examId"`
	ExamTitle      string    `json:"examTitle"`
	StudentName    string    `json:"studentName"`
	Username       string    `json:"username"`
	SubmittedAt    time.Time `json:"submittedAt"`
	Correct        int       `json:"correct"`
	Incorrect      int       `json:"incorrect"`
	Unanswered     int       `json:"unanswered"`
	EssayPending   int       `json:"essayPending"`
	ObjectiveScore float64   `json:"objectiveScore"`
	TotalScore     *float64  `json:"totalScore,omitempty"`
	PassingScore   float64   `json:"passingScore"`
	Passed         *bool     `json:"passed,omitempty"`
}

type AttemptAnswerItem struct {
	QuestionID int64   `json:"questionId"`
	Position   int64   `json:"position"`
	Kind       string  `json:"kind"`
	Prompt     string  `json:"prompt"`
	Weight     float64 `json:"weight"`
	Answer     string  `json:"answer"`
	CorrectKey string  `json:"correctKey,omitempty"`
	Displayed  bool    `json:"displayed"`
}

type AttemptAnswersDetail struct {
	AttemptID   int64               `json:"attemptId"`
	ExamID      int64               `json:"examId"`
	ExamTitle   string              `json:"examTitle"`
	StudentName string              `json:"studentName"`
	Username    string              `json:"username"`
	SubmittedAt string              `json:"submittedAt"`
	Items       []AttemptAnswerItem `json:"items"`
}

type EssayAnswer struct {
	AttemptID   int64    `json:"attemptId"`
	ExamID      int64    `json:"examId"`
	ExamTitle   string   `json:"examTitle"`
	StudentID   int64    `json:"studentId"`
	StudentName string   `json:"studentName"`
	QuestionID  int64    `json:"questionId"`
	ScoringMode string   `json:"scoringMode"`
	Prompt      string   `json:"prompt"`
	Answer      string   `json:"answer"`
	Weight      float64  `json:"weight"`
	Score       *float64 `json:"score,omitempty"`
	Feedback    string   `json:"feedback,omitempty"`
	Displayed   bool     `json:"displayed"`
}

type EssayGradeInput struct {
	QuestionID int64   `json:"questionId"`
	Score      float64 `json:"score"`
	Feedback   string  `json:"feedback"`
}

type ExtendInput struct {
	Minutes int    `json:"minutes"`
	Reason  string `json:"reason"`
}

type scoreQuestion struct {
	ID      int64   `json:"id"`
	Kind    string  `json:"kind"`
	Weight  float64 `json:"weight"`
	Options []struct {
		Label   string `json:"label"`
		Correct bool   `json:"correct"`
	} `json:"options"`
}

type attemptSnapshotMedia struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
	Mime string `json:"mime"`
}

type attemptSnapshotOption struct {
	Label    string                 `json:"label"`
	Content  string                 `json:"content"`
	Correct  bool                   `json:"correct"`
	Position int64                  `json:"position"`
	Media    []attemptSnapshotMedia `json:"media,omitempty"`
}

type attemptSnapshotQuestion struct {
	ID       int64                   `json:"id"`
	Kind     string                  `json:"kind"`
	Prompt   string                  `json:"prompt"`
	Weight   float64                 `json:"weight"`
	Position int64                   `json:"position"`
	Options  []attemptSnapshotOption `json:"options"`
	Media    []attemptSnapshotMedia  `json:"media,omitempty"`
}

type AnswerInput struct {
	QuestionID     int64  `json:"questionId"`
	Answer         string `json:"answer"`
	Revision       int    `json:"revision"`
	IdempotencyKey string `json:"idempotencyKey"`
	ClientID       string `json:"clientId,omitempty"`
}

type ParticipantFilter struct {
	Search string
	Status string
}
