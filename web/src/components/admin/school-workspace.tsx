import { EmptyState } from "@/components/shared/empty-state";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import {
  Activity,
  BookOpen,
  CalendarDays,
  FileText,
  Layers3,
  RefreshCw,
  Users,
  type LucideIcon,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { csrf } from "@/lib/session";
import type { PublishedSchedule } from "@/components/exam/types";

type Master = { id: number; kind: string; code: string; name: string; active: boolean };
type SchoolProfile = {
  name: string;
  timezone: string;
  address: string;
  phone: string;
  email: string;
  principalName: string;
  logoPath?: string;
  defaultDurationMinutes?: number;
  defaultPassingScore?: number;
  defaultRandomizeQuestions?: boolean;
  defaultRandomizeOptions?: boolean;
  examRulesText?: string;
};
type DashboardSummary = {
  publishedExams: number;
  draftExams?: number;
  openExams?: number;
  activeAttempts: number;
  students: number;
  activeStudents?: number;
  banks: number;
  questionBanks?: number;
  myBanks?: number;
  myQuestions?: number;
  classes?: number;
  staff?: number;
  announcements?: number;
};
type ParticipantStatus = {
  attemptId: number; examId: number; examTitle: string; studentId: number; studentName: string;
  username: string; status: string; online?: boolean; answered: number; questions: number;
  startedAt?: string; deadlineAt?: string;
};

export function SchoolProfilePanel({ onSaved }: { onSaved: (name: string) => void }) {
  const [form, setForm] = useState<SchoolProfile>({
    name: "",
    timezone: "Asia/Jakarta",
    address: "",
    phone: "",
    email: "",
    principalName: "",
    defaultDurationMinutes: 90,
    defaultPassingScore: 0,
    defaultRandomizeQuestions: true,
    defaultRandomizeOptions: false,
    examRulesText: "",
  });
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  useEffect(() => {
    void api<SchoolProfile>("/api/admin/school")
      .then((profile) =>
        setForm({
          ...profile,
          defaultDurationMinutes: profile.defaultDurationMinutes ?? 90,
          defaultPassingScore: profile.defaultPassingScore ?? 0,
          defaultRandomizeQuestions: profile.defaultRandomizeQuestions ?? true,
          defaultRandomizeOptions: profile.defaultRandomizeOptions ?? false,
          examRulesText: profile.examRulesText ?? "",
        }),
      )
      .catch((e) => setError(e.message));
  }, []);
  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    setSaved(false);
    try {
      const result = await api<SchoolProfile>("/api/admin/school", {
        method: "PUT",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
        body: JSON.stringify({
          ...form,
          defaultDurationMinutes: Number(form.defaultDurationMinutes) || 90,
          defaultPassingScore: Number(form.defaultPassingScore) || 0,
        }),
      });
      setForm({
        ...result,
        defaultDurationMinutes: result.defaultDurationMinutes ?? 90,
        defaultPassingScore: result.defaultPassingScore ?? 0,
        defaultRandomizeQuestions: result.defaultRandomizeQuestions ?? true,
        defaultRandomizeOptions: result.defaultRandomizeOptions ?? false,
        examRulesText: result.examRulesText ?? "",
      });
      setSaved(true);
      onSaved(result.name);
    } catch (e) {
      setError((e as Error).message);
    }
  }
  const fields = [
    ["name", "Nama sekolah"],
    ["principalName", "Nama kepala sekolah"],
    ["address", "Alamat"],
    ["phone", "Nomor telepon"],
    ["email", "Email"],
  ] as const;
  async function uploadLogo(file: File | undefined) {
    if (!file) return;
    setError("");
    const fd = new FormData();
    fd.append("file", file);
    try {
      const result = await api<{ logoPath: string }>("/api/admin/school/logo", {
        method: "POST",
        headers: { "X-CSRF-Token": csrf() },
        body: fd,
      });
      setForm((current) => ({ ...current, logoPath: result.logoPath }));
      setSaved(true);
    } catch (e) {
      setError((e as Error).message);
    }
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle>Profil sekolah</CardTitle>
        <p className="muted">
          Informasi ini digunakan pada identitas aplikasi dan dokumen ujian.
        </p>
      </CardHeader>
      <CardContent>
        <form className="school-form" onSubmit={submit}>
          <div className="field field-wide">
            <Label htmlFor="school-logo">Logo sekolah</Label>
            {form.logoPath ? (
              <img
                className="media-thumb"
                src="/api/public/school-logo"
                alt="Logo sekolah"
              />
            ) : null}
            <Input
              id="school-logo"
              type="file"
              accept="image/png,image/jpeg,image/webp,.png,.jpg,.jpeg,.webp"
              onChange={(e) => {
                void uploadLogo(e.target.files?.[0]);
                e.target.value = "";
              }}
            />
          </div>
          {fields.map(([key, label]) => (
            <div
              className={key === "address" ? "field field-wide" : "field"}
              key={key}
            >
              <Label htmlFor={`school-${key}`}>{label}</Label>
              <Input
                id={`school-${key}`}
                type={key === "email" ? "email" : "text"}
                value={form[key]}
                onChange={(e) => setForm({ ...form, [key]: e.target.value })}
                required={key === "name"}
              />
            </div>
          ))}
          <div className="field">
            <Label htmlFor="school-timezone">Zona waktu</Label>
            <select
              id="school-timezone"
              value={form.timezone}
              onChange={(e) => setForm({ ...form, timezone: e.target.value })}
            >
              <option value="Asia/Jakarta">WIB · Asia/Jakarta</option>
              <option value="Asia/Makassar">WITA · Asia/Makassar</option>
              <option value="Asia/Jayapura">WIT · Asia/Jayapura</option>
            </select>
          </div>
          <div className="field field-wide">
            <h3>Default pengaturan ujian</h3>
            <p className="muted">Nilai awal saat membuat jadwal baru. Token global tetap dikelola terpisah.</p>
          </div>
          <div className="field">
            <Label htmlFor="school-default-duration">Durasi default (menit)</Label>
            <Input
              id="school-default-duration"
              type="number"
              min={1}
              max={600}
              value={form.defaultDurationMinutes ?? 90}
              onChange={(e) => setForm({ ...form, defaultDurationMinutes: Number(e.target.value) })}
            />
          </div>
          <div className="field">
            <Label htmlFor="school-default-kkm">KKM default</Label>
            <Input
              id="school-default-kkm"
              type="number"
              min={0}
              max={100}
              step="0.01"
              value={form.defaultPassingScore ?? 0}
              onChange={(e) => setForm({ ...form, defaultPassingScore: Number(e.target.value) })}
            />
          </div>
          <label className="field field-wide">
            <input
              type="checkbox"
              checked={Boolean(form.defaultRandomizeQuestions)}
              onChange={(e) => setForm({ ...form, defaultRandomizeQuestions: e.target.checked })}
            />{" "}
            Acak soal secara default
          </label>
          <label className="field field-wide">
            <input
              type="checkbox"
              checked={Boolean(form.defaultRandomizeOptions)}
              onChange={(e) => setForm({ ...form, defaultRandomizeOptions: e.target.checked })}
            />{" "}
            Acak opsi secara default
          </label>
          <div className="field field-wide">
            <Label htmlFor="school-exam-rules">Teks aturan ujian penuh</Label>
            <textarea
              id="school-exam-rules"
              rows={6}
              value={form.examRulesText ?? ""}
              onChange={(e) => setForm({ ...form, examRulesText: e.target.value })}
              placeholder="Aturan lengkap yang ditampilkan kepada peserta sebelum mulai ujian."
            />
          </div>
          <p className="muted field-wide">Token ujian bersama tetap diatur di halaman Jadwal, terpisah dari default di atas.</p>
          {error && (
            <p role="alert" className="error-text field-wide">
              {error}
            </p>
          )}
          {saved && (
            <p role="status" className="success-text field-wide">
              Profil sekolah berhasil disimpan.
            </p>
          )}
          <Button className="field-wide">Simpan profil sekolah</Button>
        </form>
      </CardContent>
    </Card>
  );
}

function roleName(role: string) {
  return (
    {
      admin: "Admin",
      teacher: "Guru",
      proctor: "Proktor",
      supervisor: "Pengawas",
      student: "Siswa",
    }[role] || role
  );
}

export function SchoolDashboardPanel({
  role,
  onNavigate,
}: {
  role: string;
  onNavigate: (page: string) => void;
}) {
  const [summary, setSummary] = useState<DashboardSummary | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    void api<DashboardSummary>("/api/dashboard")
      .then(setSummary)
      .catch((e) => setError(e.message));
  }, []);
  const cards: [string, number, string, string, LucideIcon][] =
    role === "teacher"
      ? [
          ["Bank soal saya", summary?.myBanks ?? 0, "Buka bank soal", "exams", BookOpen],
          ["Soal saya", summary?.myQuestions ?? 0, "Kelola soal", "exams", FileText],
          ["Jadwal terbit", summary?.publishedExams ?? 0, "Lihat jadwal", "schedules", CalendarDays],
        ]
      : role === "student"
        ? [
            ["Ujian tersedia", summary?.openExams ?? 0, "Lihat jadwal", "schedules", CalendarDays],
            ["Jadwal terbit", summary?.publishedExams ?? 0, "Buka jadwal", "schedules", FileText],
            ["Sesi aktif", 0, "Menunggu mesin ujian", "dashboard", Activity],
          ]
        : role === "proctor" || role === "supervisor"
          ? [
              ["Peserta aktif", summary?.activeStudents ?? 0, "Pantau peserta", "dashboard", Users],
              ["Ujian berjalan", summary?.openExams ?? 0, "Lihat jadwal", "schedules", Activity],
              ["Jadwal terbit", summary?.publishedExams ?? 0, "Lihat jadwal", "schedules", CalendarDays],
            ]
          : [
              ["Peserta", summary?.students ?? 0, "Kelola peserta", "students", Users],
              ["Kelas aktif", summary?.classes ?? 0, "Kelola kelas", "master", Layers3],
              ["Bank soal", summary?.questionBanks ?? 0, "Kelola soal", "exams", BookOpen],
              ["Jadwal published", summary?.publishedExams ?? 0, "Kelola jadwal", "schedule", CalendarDays],
            ];
  return (
    <div className="exam-stack">
      {error && (
        <p role="alert" className="error-text">
          {error}
        </p>
      )}
      <div className="dashboard-stat-grid">
        {cards.map(([label, value, action, page, Icon]) => (
          <button
            key={label}
            type="button"
            className="dashboard-stat"
            onClick={() => onNavigate(page)}
          >
            <span className="master-overview-icon">
              <Icon size={22} />
            </span>
            <span>
              <small>{label}</small>
              <strong>{value}</strong>
              <em>{action}</em>
            </span>
          </button>
        ))}
      </div>
      <Card>
        <CardHeader>
          <CardTitle>Aktivitas hari ini</CardTitle>
          <p className="muted">
            Ringkasan kegiatan sekolah disesuaikan dengan tugas dan akses akun
            Anda.
          </p>
        </CardHeader>
        <CardContent>
          <div className="dashboard-worklist">
            <div>
              <strong>Jadwal draft</strong>
              <span>{summary?.draftExams ?? 0}</span>
            </div>
            <div>
              <strong>Jadwal published</strong>
              <span>{summary?.publishedExams ?? 0}</span>
            </div>
            <div>
              <strong>Ujian dalam rentang waktu</strong>
              <span>{summary?.openExams ?? 0}</span>
            </div>
            <div>
              <strong>Petugas aktif</strong>
              <span>{summary?.staff ?? 0}</span>
            </div>
          </div>
        </CardContent>
      </Card>
    </div>
  );
}

export function PublishedSchedulePanel({ role }: { role: string }) {
  const [items, setItems] = useState<PublishedSchedule[]>([]);
  const [error, setError] = useState("");
  useEffect(() => {
    void api<PublishedSchedule[]>("/api/schedules")
      .then(setItems)
      .catch((e) => setError(e.message));
  }, []);
  const state = (item: PublishedSchedule) => {
    const now = Date.now();
    if (now < new Date(item.startsAt).getTime()) return "Akan datang";
    if (now <= new Date(item.endsAt).getTime()) return "Berlangsung";
    return "Selesai";
  };
  return (
    <Card>
      <CardHeader>
        <CardTitle>Jadwal ujian</CardTitle>
        <p className="muted">
          {role === "student"
            ? "Daftar ujian yang telah diterbitkan untuk kelas Anda."
            : "Daftar ujian terbit yang dapat dipantau oleh petugas sekolah."}
        </p>
      </CardHeader>
      <CardContent>
        {error && <p role="alert" className="error-text">{error}</p>}
        {items.length ? (
          <div className="table-wrap">
            <table className="student-table schedule-table">
              <thead>
                <tr>
                  <th>Ujian</th>
                  <th>Waktu</th>
                  <th>Durasi</th>
                  <th>Kelas</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr key={item.id}>
                    <td><strong>{item.title}</strong><small>{item.code} · {item.bankTitle}</small></td>
                    <td>{new Date(item.startsAt).toLocaleString("id-ID")}<small>s.d. {new Date(item.endsAt).toLocaleString("id-ID")}</small></td>
                    <td>{item.durationMinutes} menit</td>
                    <td>{item.classes.join(", ")}</td>
                    <td><span className={`school-status ${state(item) === "Berlangsung" ? "active" : "archived"}`}>{state(item)}</span></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : !error ? (
          <EmptyState icon={CalendarDays} title="Belum ada jadwal ujian terbit">
            {role === "student"
              ? "Belum ada ujian yang diterbitkan untuk kelas Anda. Jadwal akan tampil di sini setelah admin atau guru menerbitkannya."
              : "Belum ada ujian yang diterbitkan. Ujian berstatus draf tidak ditampilkan; terbitkan dari menu Jadwal Ujian."}
          </EmptyState>
        ) : null}
      </CardContent>
    </Card>
  );
}

export function ParticipantStatusPanel({ role }: { role: string }) {
  const [items, setItems] = useState<ParticipantStatus[]>([]);
  const [selectedIDs, setSelectedIDs] = useState<number[]>([]);
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState<number | null>(null);
  const load = useCallback(() => api<ParticipantStatus[]>(`/api/proctor/participants?q=${encodeURIComponent(search)}&status=${statusFilter}`).then((rows) => {
    setItems(rows);
    const blocked = new Set(rows.filter((item) => item.status === "blocked").map((item) => item.attemptId));
    setSelectedIDs((current) => current.filter((id) => blocked.has(id)));
  }).catch((e) => setError(e.message)), [search, statusFilter]);
  useEffect(() => {
    void load();
    const timer = window.setInterval(() => void load(), 4000);
    return () => window.clearInterval(timer);
  }, [load]);
  async function action(id: number, actionName: "reset" | "reset-exam" | "reset-shuffle" | "finish" | "block" | "unblock" | "extend") {
    const message =
      actionName === "reset"
        ? "Reset login peserta agar dapat melanjutkan attempt yang sama? Jawaban dan sisa waktu tetap dipertahankan."
        : actionName === "reset-exam"
          ? "Reset ujian: attempt saat ini diakhiri agar siswa dapat mulai attempt baru. Lanjutkan?"
          : actionName === "reset-shuffle"
            ? "Reset acak: urutan soal/opsi diacak ulang; jawaban per soal tetap. Lanjutkan?"
            : actionName === "finish"
              ? "Paksa selesaikan ujian peserta ini?"
              : actionName === "block"
                ? "Blokir peserta ini sementara?"
                : actionName === "unblock"
                  ? "Buka blokir peserta ini?"
                  : "Tambah waktu 10 menit untuk peserta ini?";
    if (!window.confirm(message)) return;
    setBusy(id);
    try {
      await api(`/api/proctor/attempts/${id}/${actionName}`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() }, ...(actionName === "extend" ? { body: JSON.stringify({ minutes: 10, reason: "Penyesuaian waktu oleh proktor" }) } : {}) });
      await load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(null);
    }
  }
  async function resetSelected() {
    if (!selectedIDs.length || !window.confirm(`Reset login untuk ${selectedIDs.length} peserta terpilih? Jawaban dan sisa waktu tetap dipertahankan.`)) return;
    setBusy(-1);
    try {
      await api("/api/proctor/attempts/reset", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
        body: JSON.stringify({ attemptIds: selectedIDs }),
      });
      setSelectedIDs([]);
      await load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(null);
    }
  }
  const blockedIDs = items.filter((item) => item.status === "blocked").map((item) => item.attemptId);
  const label = (status: string) => ({ active: "Sedang ujian", submitted: "Selesai", ready: "Siap", expired: "Kedaluwarsa", blocked: "Diblokir" }[status] || status);
  return <Card><CardHeader><div className="status-panel-heading"><div><CardTitle>Status peserta</CardTitle><p className="muted">Pantau peserta dan lakukan tindakan ujian sesuai kewenangan.</p></div><Button variant="outline" onClick={() => void load()}><RefreshCw size={15} /> Segarkan</Button></div><div className="filter-row"><Input aria-label="Cari peserta" placeholder="Cari peserta atau ujian" value={search} onChange={(e) => setSearch(e.target.value)} /><select aria-label="Filter status peserta" value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}><option value="">Semua status</option><option value="active">Sedang ujian</option><option value="blocked">Diblokir</option><option value="submitted">Selesai</option><option value="ready">Siap</option><option value="expired">Kedaluwarsa</option></select></div>{role !== "supervisor" && <div className="button-row"><Button variant="outline" disabled={!blockedIDs.length || busy === -1} onClick={() => setSelectedIDs(selectedIDs.length === blockedIDs.length ? [] : blockedIDs)}>{selectedIDs.length === blockedIDs.length && blockedIDs.length ? "Batalkan pilihan" : "Pilih attempt diblokir"}</Button><Button disabled={!selectedIDs.length || busy === -1} onClick={() => void resetSelected()}>Reset login terpilih ({selectedIDs.length})</Button></div>}</CardHeader><CardContent>
    {error && <p role="alert" className="error-text">{error}</p>}
    {items.length ? <div className="table-scroll"><table className="student-table participant-table"><thead><tr>{role !== "supervisor" && <th>Pilih</th>}<th>Peserta</th><th>Ujian</th><th>Status</th><th>Online</th><th>Progres</th><th>Waktu</th><th>Aksi</th></tr></thead><tbody>{items.map((item) => <tr key={item.attemptId}>{role !== "supervisor" && <td>{item.status === "blocked" && <input type="checkbox" aria-label={`Pilih ${item.studentName} untuk reset login`} checked={selectedIDs.includes(item.attemptId)} disabled={busy === -1} onChange={(e) => setSelectedIDs(e.target.checked ? [...selectedIDs, item.attemptId] : selectedIDs.filter((id) => id !== item.attemptId))} />}</td>}<td><strong>{item.studentName}</strong><small>{item.username}</small></td><td>{item.examTitle}</td><td><span className={`school-status ${item.status === "active" ? "active" : "archived"}`}>{label(item.status)}</span></td><td>{item.online ? "Online" : "—"}</td><td>{item.answered}/{item.questions}</td><td>{item.deadlineAt ? new Date(item.deadlineAt).toLocaleTimeString("id-ID", { hour: "2-digit", minute: "2-digit" }) : "—"}</td><td>{role !== "supervisor" && (item.status === "active" || item.status === "blocked") ? <div className="participant-actions">{item.status === "active" ? <><Button variant="outline" disabled={busy === item.attemptId || busy === -1} onClick={() => void action(item.attemptId, "extend")}>+10 mnt</Button><Button variant="outline" disabled={busy === item.attemptId || busy === -1} onClick={() => void action(item.attemptId, "block")}>Blokir</Button><Button variant="outline" disabled={busy === item.attemptId || busy === -1} onClick={() => void action(item.attemptId, "reset-shuffle")}>Reset acak</Button><Button variant="outline" disabled={busy === item.attemptId || busy === -1} onClick={() => void action(item.attemptId, "reset-exam")}>Reset ujian</Button></> : <Button variant="outline" disabled={busy === item.attemptId || busy === -1} onClick={() => void action(item.attemptId, "reset")}>Reset login</Button>}<Button variant="destructive" disabled={busy === item.attemptId || busy === -1} onClick={() => void action(item.attemptId, "finish")}>Selesaikan</Button></div> : "—"}</td></tr>)}</tbody></table></div> : !error ? (search || statusFilter ? <EmptyState icon={Users} variant="filtered" title="Tidak ada peserta yang cocok" action={<Button variant="outline" onClick={() => { setSearch(""); setStatusFilter(""); }}>Hapus pencarian dan filter</Button>}>Tidak ada peserta untuk kata kunci atau status saat ini.</EmptyState> : <EmptyState icon={Users} title="Belum ada peserta yang mulai ujian">Daftar terisi setelah siswa menekan Mulai pada ujian yang sudah terbit dan sedang dalam rentang waktunya. Pastikan jadwal sudah diterbitkan dan token (bila dipakai) sudah dibagikan.</EmptyState>) : null}
  </CardContent></Card>;
}

