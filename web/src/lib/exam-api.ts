// Typed client for the exam domain (banks, questions, schedules, global token).
// Components and hooks call these instead of building URLs and headers inline.
import { api, apiJSON } from "@/lib/api";
import type {
  ExamItem,
  Master,
  QuestionBank,
  QuestionItem,
  SchoolProfile,
} from "@/components/exam/exam-types";

export type GlobalToken = { token: string; updatedAt?: string };
export type QuestionMediaRecord = { id: number; kind: string; mime: string };
export type OptionPayload = {
  label: string;
  content: string;
  correct: boolean;
};
export type QuestionPayload = {
  kind: string;
  prompt: string;
  weight: number;
  options: OptionPayload[];
};

export const examApi = {
  listBanks: () => api<QuestionBank[]>("/api/exams/banks"),
  saveBank: (id: number | null, body: { code: string; title: string }) =>
    apiJSON<unknown>(
      id ? "PUT" : "POST",
      id ? `/api/exams/banks/${id}` : "/api/exams/banks",
      {
        ...body,
        subjectId: null,
        ownerUserId: 0,
      },
    ),
  copyBank: (id: number, code: string, title: string) =>
    apiJSON<unknown>("POST", `/api/exams/banks/${id}/copy`, {
      code,
      title,
      subjectId: null,
      ownerUserId: 0,
    }),
  listQuestions: (bankId: number | string) =>
    api<QuestionItem[]>(`/api/exams/banks/${bankId}/questions`),
  saveQuestion: (
    editingId: number | null,
    bankId: string,
    body: QuestionPayload,
  ) =>
    apiJSON<unknown>(
      editingId ? "PUT" : "POST",
      editingId
        ? `/api/exams/questions/${editingId}`
        : `/api/exams/banks/${bankId}/questions`,
      body,
    ),
  deleteQuestion: (id: number) =>
    apiJSON<unknown>("DELETE", `/api/exams/questions/${id}`),
  duplicateQuestion: (id: number) =>
    apiJSON<unknown>("POST", `/api/exams/questions/${id}/duplicate`),
  uploadQuestionMedia: (bankId: string, questionId: number, file: File) => {
    const body = new FormData();
    body.append("file", file);
    return api<QuestionMediaRecord>(
      `/api/banks/${bankId}/questions/${questionId}/media`,
      {
        method: "POST",
        body,
      },
    );
  },
  setBankActive: (id: number, active: boolean) =>
    apiJSON<unknown>("PATCH", `/api/exams/banks/${id}/active`, { active }),
  deleteMedia: (id: number) => apiJSON<unknown>("DELETE", `/api/media/${id}`),

  listExams: () => api<ExamItem[]>("/api/exams"),
  saveExam: (id: number | null, body: unknown) =>
    apiJSON<unknown>(
      id ? "PUT" : "POST",
      id ? `/api/exams/${id}` : "/api/exams",
      body,
    ),
  publishExam: (id: number) =>
    apiJSON<unknown>("POST", `/api/exams/${id}/publish`),
  closeExam: (id: number) => apiJSON<unknown>("POST", `/api/exams/${id}/close`),
  setResultsVisible: (id: number, visible: boolean) =>
    apiJSON<unknown>("PUT", `/api/exams/${id}/results/visibility`, { visible }),

  listMasters: (kind: string, archived = false) =>
    api<Master[]>(`/api/admin/masters/${kind}${archived ? "?archived=1" : ""}`),
  getSchool: () => api<SchoolProfile>("/api/admin/school"),

  getGlobalToken: () => api<GlobalToken>("/api/admin/exam-token"),
  setGlobalToken: (token: string) =>
    apiJSON<GlobalToken>("PUT", "/api/admin/exam-token", { token }),
  rotateGlobalToken: () =>
    apiJSON<GlobalToken>("POST", "/api/admin/exam-token/rotate"),
};
