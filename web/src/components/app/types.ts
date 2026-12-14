import { csrf } from "@/lib/session";

export type AppMeta = {
  mode: string;
  configured: boolean;
  schoolName?: string;
  logoPath?: string;
  registrationEnabled?: boolean;
};

export type AppSession = {
  user: { displayName: string; username: string; role: string };
  csrf: string;
  expiresAt: string;
};

export type DashboardSummary = {
  students: number;
  activeStudents: number;
  classes: number;
  staff: number;
  questionBanks: number;
  questions: number;
  exams: number;
  draftExams: number;
  publishedExams: number;
  openExams: number;
  myBanks: number;
  myQuestions: number;
};

export type Master = {
  id: number;
  kind: string;
  code: string;
  name: string;
  active: boolean;
  parentId?: number;
};

export type Student = {
  id: number;
  userId: number;
  studentNumber: string;
  username: string;
  displayName: string;
  active: boolean;
  classId?: number;
  className?: string;
  roomId?: number;
  roomName?: string;
  schoolSessionId?: number;
  religion: string;
  schoolSessionName?: string;
};

export const masterKinds = [
  ["class", "Kelas"],
  ["level", "Tingkat"],
  ["subject", "Mata pelajaran"],
  ["major", "Jurusan"],
  ["room", "Ruang"],
  ["school-session", "Sesi ujian"],
  ["exam-type", "Jenis ujian"],
  ["religion", "Agama"],
] as const;

export type SchoolProfile = {
  name: string;
  timezone: string;
  address: string;
  phone: string;
  email: string;
  principalName: string;
};

export type Staff = {
  id: number;
  username: string;
  displayName: string;
  role: string;
  active: boolean;
  staffNumber: string;
  gender: string;
  birthPlace: string;
  birthDate: string;
  phone: string;
  email: string;
  address: string;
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
};

export type ParticipantStatus = {
  attemptId: number;
  examId: number;
  examTitle: string;
  studentId: number;
  studentName: string;
  username: string;
  status: string;
  online?: boolean;
  lastActivityAt?: string;
  answered: number;
  questions: number;
  startedAt?: string;
  deadlineAt?: string;
};

export type EssayAnswer = {
  displayed: boolean;
  attemptId: number;
  examId: number;
  examTitle: string;
  studentId: number;
  studentName: string;
  questionId: number;
  prompt: string;
  answer: string;
  weight: number;
  score?: number;
  feedback?: string;
};

export type ResultReportRow = {
  attemptId: number;
  examId: number;
  examTitle: string;
  studentName: string;
  username: string;
  submittedAt: string;
  correct: number;
  incorrect: number;
  unanswered: number;
  essayPending: number;
  objectiveScore: number;
  totalScore?: number;
  passingScore: number;
  passed?: boolean;
};

export function roleName(role: string) {
  return (
    {
      admin: "Administrator",
      teacher: "Guru",
      proctor: "Proktor",
      supervisor: "Pengawas",
      student: "Siswa",
    }[role] || role
  );
}
