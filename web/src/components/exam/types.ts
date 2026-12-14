export type AttemptMedia = {
  id: number;
  kind: string;
  mime: string;
};

export type AttemptQuestion = {
  id: number;
  kind: "multiple-choice" | "essay";
  prompt: string;
  weight: number;
  position: number;
  flagged: boolean;
  options: {
    label: string;
    content: string;
    position: number;
    media?: AttemptMedia[];
  }[];
  media?: AttemptMedia[];
};

export type AttemptView = {
  id: number;
  examId: number;
  attemptNo: number;
  status: string;
  startedAt: string;
  deadlineAt: string;
  questions: AttemptQuestion[];
  answers: { questionId: number; answer: string; revision: number }[];
};

export type AnswerAck = {
  revision: number;
  savedAt: string;
  questionId: number;
};

export type AttemptResult = {
  attemptId: number;
  status: string;
  correct: number;
  incorrect: number;
  unanswered: number;
  essayPending: number;
  objectiveScore: number;
  totalScore?: number;
  passingScore: number;
  passed?: boolean;
};

export type StudentResultSummary = AttemptResult & {
  examId: number;
  examTitle: string;
  submittedAt: string;
};

export type PublishedSchedule = {
  id: number;
  code: string;
  title: string;
  durationMinutes: number;
  startsAt: string;
  endsAt: string;
  bankTitle: string;
  classes: string[];
  requiresToken: boolean;
  passingScore: number;
  rulesText?: string;
};
