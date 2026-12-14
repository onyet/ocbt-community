export function localDateTime(ms: number) {
  const d = new Date(ms);
  return new Date(ms - d.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
}

export type Master = {
  id: number;
  kind: string;
  code: string;
  name: string;
  active: boolean;
};
export type SchoolProfile = {
  name: string;
  timezone: string;
  address: string;
  phone: string;
  email: string;
  principalName: string;
  defaultDurationMinutes?: number;
  defaultPassingScore?: number;
  defaultRandomizeQuestions?: boolean;
  defaultRandomizeOptions?: boolean;
  examRulesText?: string;
};
export type QuestionBank = {
  id: number;
  code: string;
  title: string;
  ownerName: string;
  questionCount: number;
  active: boolean;
};
export type QuestionItem = {
  id: number;
  bankId: number;
  kind: "multiple-choice" | "essay";
  prompt: string;
  weight: number;
  position: number;
  options: { label: string; content: string; correct: boolean }[];
};
export type ExamItem = {
  id: number;
  code: string;
  title: string;
  status: string;
  bankId: number;
  bankTitle: string;
  durationMinutes: number;
  passingScore: number;
  randomizeQuestions: boolean;
  randomizeOptions: boolean;
  resultsVisible: boolean;
  usesGlobalToken: boolean;
  singleSessionLock: boolean;
  displayObjectiveCount: number;
  displayEssayCount: number;
  religionFilter: string;
  scoringMode: "weighted" | "legacy";
  objectiveQuestionCount: number;
  objectiveWeightPercent: number;
  essayWeightPercent: number;
  startsAt: string;
  endsAt: string;
  classIds: number[];
  classNames: string[];
  roomIds: number[];
  roomNames: string[];
  schoolSessionIds: number[];
  schoolSessionNames: string[];
  eligibleParticipants: number;
  rulesText?: string;
};

export function createScheduleForm(
  defaults?: Partial<{
    durationMinutes: string;
    passingScore: string;
    randomizeQuestions: boolean;
    randomizeOptions: boolean;
    rulesText: string;
  }>,
) {
  return {
    code: "",
    title: "",
    bankId: "",
    durationMinutes: defaults?.durationMinutes ?? "90",
    startsAt: localDateTime(Date.now() + 86400000),
    endsAt: localDateTime(Date.now() + 86400000 + 3 * 3600000),
    classIds: [] as string[],
    roomIds: [] as string[],
    schoolSessionIds: [] as string[],
    accessToken: "",
    usesGlobalToken: false,
    singleSessionLock: false,
    displayObjectiveCount: "0",
    displayEssayCount: "0",
    randomizeQuestions: defaults?.randomizeQuestions ?? true,
    randomizeOptions: defaults?.randomizeOptions ?? false,
    resultsVisible: false,
    religionFilter: "",
    passingScore: defaults?.passingScore ?? "0",
    scoringMode: "weighted" as "weighted" | "legacy",
    objectiveQuestionCount: "0",
    objectiveWeightPercent: "100",
    essayWeightPercent: "0",
    rulesText: defaults?.rulesText ?? "",
  };
}
