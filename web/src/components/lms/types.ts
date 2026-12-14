import { csrf } from "@/lib/session";

export type Materi = {
  id: number;
  title: string;
  body: string;
  createdAt: string;
};

export type Tugas = { id: number; title: string; body: string; dueAt: string };

export type Attachment = {
  id: number;
  materiId: number;
  relativePath: string;
  mime: string;
  byteSize: number;
};

export type MateriComment = {
  id: number;
  materiId: number;
  userId: number;
  authorName: string;
  body: string;
  createdAt: string;
};

export type Submission = {
  id: number;
  tugasId: number;
  studentUserId: number;
  studentName?: string;
  bodyText: string;
  relativePath?: string;
  score?: number;
  feedback: string;
  submittedAt: string;
};

export type Absensi = {
  id: number;
  studentUserId: number;
  studentName: string;
  studentNumber: string;
  tanggal: string;
  status: string;
  note: string;
};

export type AbsensiRekap = {
  classId?: number;
  tanggal: string;
  byStatus: Record<string, number>;
  total: number;
  items: Absensi[];
  roster?: AbsensiSiswa[];
};

export type AbsensiSiswa = {
  studentUserId: number;
  name: string;
  studentNumber: string;
  status: string;
  note: string;
};

export type Master = { id: number; code: string; name: string };

export type Registrasi = {
  id: number;
  studentNumber: string;
  displayName: string;
  username: string;
  classCode: string;
  status: string;
};

export type Banner = {
  id: number;
  title: string;
  imagePath?: string;
  linkUrl: string;
  sortOrder: number;
  active: boolean;
};

export const headers = () => ({
  "Content-Type": "application/json",
  "X-CSRF-Token": csrf(),
});
