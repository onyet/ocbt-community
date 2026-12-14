import { EmptyState } from "@/components/shared/empty-state";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { ArrowDownToLine, Check, CheckCheck, FileText, Megaphone, Printer, RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import { announcementApi, imagePolicy } from "@/lib/announcement-api";
import { RichTextEditor, isRichTextEmpty, type EditorImage } from "@/components/shared/rich-text-editor";
import { api } from "@/lib/api";
import { csrf } from "@/lib/session";

type EssayAnswer = {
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
type ResultReportRow = {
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
type AnnouncementItem = {
  id: number;
  title: string;
  body: string;
  audience: string;
  createdAt: string;
};

export function EssayGradingPanel() {
  const [items, setItems] = useState<EssayAnswer[]>([]);
  const [scores, setScores] = useState<Record<string, string>>({});
  const [feedback, setFeedback] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [saved, setSaved] = useState("");
  const load = useCallback(() => api<EssayAnswer[]>("/api/teacher/grading").then((rows) => {
    setItems(rows);
    setScores(Object.fromEntries(rows.map((item) => [`${item.attemptId}-${item.questionId}`, item.score == null ? "" : String(item.score)])));
    setFeedback(Object.fromEntries(rows.map((item) => [`${item.attemptId}-${item.questionId}`, item.feedback || ""])));
  }).catch((e) => setError(e.message)), []);
  useEffect(() => { void load(); }, [load]);
  async function grade(item: EssayAnswer) {
    const key = `${item.attemptId}-${item.questionId}`;
    const score = Number(scores[key]);
    if (!scores[key]?.trim() || !Number.isFinite(score) || score < 0 || score > item.weight) { setError(`Nilai harus antara 0 dan ${item.weight}.`); return; }
    setError("");
    try {
      await api(`/api/teacher/attempts/${item.attemptId}/essay`, {
        method: "PUT",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
        body: JSON.stringify({ questionId: item.questionId, score, feedback: feedback[key] || "" }),
      });
      setSaved(key);
      await load();
    } catch (e) { setError((e as Error).message); }
  }
  return <Card><CardHeader><div className="status-panel-heading"><div><CardTitle>Koreksi esai</CardTitle><p className="muted">Periksa jawaban esai yang sudah dikirim dan isi nilai sesuai bobot soal.</p></div><Button variant="outline" onClick={() => void load()}><RefreshCw size={15} /> Segarkan</Button></div></CardHeader><CardContent>
    {error && <p role="alert" className="error-text">{error}</p>}
    {items.length ? <div className="essay-grading-list">{items.map((item) => { const key = `${item.attemptId}-${item.questionId}`; return <div className="essay-grading-item" key={key}>
      <div className="essay-grading-meta"><strong>{item.studentName}</strong><span>{item.examTitle} · Bobot {item.weight}</span></div>
      <div className="essay-grading-prompt">{!item.displayed && <p className="notice">Soal ini tidak ditampilkan kepada peserta. Soal tercantum untuk mengikuti aturan koreksi aplikasi lama.</p>}<strong>Pertanyaan</strong><p>{item.prompt}</p></div>
      <div className="essay-grading-answer"><strong>Jawaban peserta</strong><p>{item.answer || <em>Tidak dijawab</em>}</p></div>
      <div className="essay-grading-form"><label>Nilai (maks. {item.weight})<Input type="number" min="0" max={item.weight} step="0.01" value={scores[key] || ""} onChange={(e) => setScores((current) => ({ ...current, [key]: e.target.value }))} /></label><label>Catatan guru<textarea value={feedback[key] || ""} onChange={(e) => setFeedback((current) => ({ ...current, [key]: e.target.value }))} rows={2} placeholder="Opsional" /></label><Button onClick={() => void grade(item)}>{saved === key ? <Check size={15} /> : null}{saved === key ? "Tersimpan" : "Simpan nilai"}</Button></div>
    </div>; })}</div> : !error ? <EmptyState icon={CheckCheck} title="Belum ada jawaban esai untuk dinilai">Daftar ini terisi setelah peserta mengirim ujian yang memuat soal esai pada bank milik Anda. Jika ujian belum dikerjakan atau hanya berisi pilihan ganda, memang belum ada yang perlu dikoreksi.</EmptyState> : null}
  </CardContent></Card>;
}

type AttemptAnswersDetail = {
  attemptId: number;
  examId: number;
  examTitle: string;
  studentName: string;
  username: string;
  submittedAt: string;
  items: {
    questionId: number;
    position: number;
    kind: string;
    prompt: string;
    weight: number;
    answer: string;
    correctKey?: string;
    displayed: boolean;
  }[];
};

export function ResultReportPanel() {
  const [items, setItems] = useState<ResultReportRow[]>([]);
  const [error, setError] = useState("");
  const load = useCallback(() => api<ResultReportRow[]>("/api/teacher/reports").then(setItems).catch((e) => setError(e.message)), []);
  useEffect(() => { void load(); }, [load]);
  function exportCSV() {
    const escape = (value: string | number) => `"${String(value).replaceAll('"', '""')}"`;
    const rows = [
      ["Peserta", "Username", "Ujian", "Waktu submit", "Benar", "Salah", "Kosong", "Nilai objektif", "Nilai akhir", "KKM", "Status"],
      ...items.map((item) => [item.studentName, item.username, item.examTitle, new Date(item.submittedAt).toLocaleString("id-ID"), item.correct, item.incorrect, item.unanswered, item.objectiveScore.toFixed(2), item.totalScore == null ? "" : item.totalScore.toFixed(2), item.passingScore || "", item.totalScore == null ? "Menunggu koreksi" : item.passingScore <= 0 ? "Selesai" : item.passed ? "Lulus" : "Belum lulus"]),
    ];
    const blob = new Blob(["\uFEFF" + rows.map((row) => row.map(escape).join(",")).join("\n")], { type: "text/csv;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = `laporan-nilai-${new Date().toISOString().slice(0, 10)}.csv`;
    link.click();
    URL.revokeObjectURL(url);
  }
  async function exportAnswersCSV(attemptId: number) {
    setError("");
    try {
      const detail = await api<AttemptAnswersDetail>(`/api/teacher/attempts/${attemptId}/answers`);
      const escape = (value: string | number | boolean) => `"${String(value).replaceAll('"', '""')}"`;
      const rows = [
        ["No", "Jenis", "Soal", "Jawaban", "Kunci", "Ditampilkan"],
        ...detail.items.map((item) => [
          item.position,
          item.kind,
          item.prompt,
          item.answer,
          item.correctKey || "",
          item.displayed ? "ya" : "tidak",
        ]),
      ];
      const blob = new Blob(
        ["\uFEFF" + rows.map((row) => row.map(escape).join(",")).join("\n")],
        { type: "text/csv;charset=utf-8" },
      );
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = `jawaban-${detail.username || attemptId}-${detail.attemptId}.csv`;
      link.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      setError((e as Error).message);
    }
  }
  async function printAnswers(attemptId: number) {
    setError("");
    try {
      const doc = await api<{ html: string }>(`/api/print/jawaban?attemptId=${attemptId}&keys=1`);
      const win = window.open("", "_blank");
      if (!win) throw new Error("Izinkan pop-up untuk mencetak jawaban.");
      win.document.write(doc.html);
      win.document.close();
      win.focus();
      win.print();
    } catch (e) {
      setError((e as Error).message);
    }
  }
  return <Card className="report-printable"><CardHeader><div className="status-panel-heading"><div><CardTitle>Laporan nilai</CardTitle><p className="muted">Rekap hasil peserta dari ujian yang menjadi tanggung jawab Anda.</p></div><div className="report-actions"><Button variant="outline" disabled={!items.length} onClick={exportCSV}><ArrowDownToLine size={15} /> Ekspor CSV</Button><Button variant="outline" disabled={!items.length} onClick={() => window.print()}><Printer size={15} /> Cetak</Button><Button variant="outline" onClick={() => void load()}><RefreshCw size={15} /> Segarkan</Button></div></div></CardHeader><CardContent>
    {error && <p role="alert" className="error-text">{error}</p>}
    {items.length ? <div className="table-scroll"><table className="student-table participant-table"><thead><tr><th>Peserta</th><th>Ujian</th><th>Dikirim</th><th>Benar</th><th>Objektif</th><th>Nilai akhir</th><th>Status</th><th>Jawaban</th></tr></thead><tbody>{items.map((item) => <tr key={item.attemptId}><td><strong>{item.studentName}</strong><small>{item.username}</small></td><td>{item.examTitle}</td><td>{new Date(item.submittedAt).toLocaleString("id-ID")}</td><td>{item.correct} / {item.correct + item.incorrect + item.unanswered}</td><td>{item.objectiveScore.toFixed(2)}</td><td>{item.totalScore == null ? <span className="school-status">Menunggu esai</span> : <strong>{item.totalScore.toFixed(2)}</strong>}</td><td>{item.totalScore == null || item.passingScore <= 0 ? "—" : item.passed ? "Lulus" : "Belum lulus"}</td><td><div className="button-row"><Button variant="outline" onClick={() => void exportAnswersCSV(item.attemptId)}>CSV</Button><Button variant="outline" onClick={() => void printAnswers(item.attemptId)}>Cetak</Button></div></td></tr>)}</tbody></table></div> : !error ? <EmptyState icon={FileText} title="Belum ada hasil ujian">Laporan terisi setelah peserta mengirim ujian dari jadwal Anda. Ujian yang belum diaktifkan, belum dikerjakan, atau masih berlangsung belum tampil di sini.</EmptyState> : null}
  </CardContent></Card>;
}



export function AnnouncementPanel({ role, canManage = false }: { role: string; canManage?: boolean }) {
  const [items, setItems] = useState<AnnouncementItem[]>([]);
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [audience, setAudience] = useState<"internal" | "external">("internal");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const load = useCallback(async () => {
    setError("");
    try {
      setItems(await api<AnnouncementItem[]>("/api/announcements"));
    } catch (e) {
      setError((e as Error).message);
    }
  }, []);
  useEffect(() => { void load(); }, [load]);
  async function create(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await api<AnnouncementItem>("/api/admin/announcements", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
        body: JSON.stringify({ title, body, audience }),
      });
      setTitle("");
      setBody("");
      setNotice("Pengumuman berhasil diterbitkan.");
      await load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function uploadImage(file: File): Promise<EditorImage> {
    const image = await announcementApi.uploadImage(file);
    return { url: image.url, alt: file.name.replace(/\.[^.]+$/, "").replace(/[<>"&]/g, "") };
  }
  async function remove(item: AnnouncementItem) {
    if (!window.confirm(`Hapus pengumuman “${item.title}”?`)) return;
    setError("");
    try {
      await api(`/api/admin/announcements/${item.id}`, { method: "DELETE", headers: { "X-CSRF-Token": csrf() } });
      setNotice("Pengumuman dihapus.");
      await load();
    } catch (e) {
      setError((e as Error).message);
    }
  }
  return <div className="announcement-layout">
    {canManage && <Card><CardHeader><CardTitle>Tulis pengumuman</CardTitle><p className="muted">Pilih apakah informasi ditujukan kepada tim sekolah atau siswa.</p></CardHeader><CardContent>
      <form className="announcement-form" onSubmit={(e) => void create(e)}>
        <Label htmlFor="announcement-title">Judul</Label>
        <Input id="announcement-title" required maxLength={120} value={title} onChange={(e) => setTitle(e.target.value)} />
        <Label htmlFor="announcement-audience">Ditujukan kepada</Label>
        <select id="announcement-audience" value={audience} onChange={(e) => setAudience(e.target.value as "internal" | "external")}><option value="internal">Guru dan petugas</option><option value="external">Siswa</option></select>
        <Label htmlFor="announcement-body">Isi pengumuman</Label>
        <RichTextEditor
          id="announcement-body"
          label="Isi pengumuman"
          value={body}
          onChange={setBody}
          onUploadImage={uploadImage}
          onError={setError}
          maxImages={imagePolicy.maxPerAnnouncement}
          maxImageBytes={imagePolicy.maxBytes}
          imageHint="PNG, JPEG, atau GIF · maks. 2 MB dan 4096 piksel per sisi · hingga 8 gambar · disimpan di server ini dan ikut dalam cadangan"
          placeholder="Tulis pengumuman. Gunakan toolbar untuk huruf tebal, daftar, tautan, atau gambar."
        />
        <p className="muted small">Server membersihkan isi sebelum disimpan: skrip dan atribut berbahaya dibuang, dan hanya gambar yang diunggah ke server ini yang dipertahankan.</p>
        <Button type="submit" disabled={busy || !title.trim() || isRichTextEmpty(body)}><Megaphone size={16} />{busy ? "Menerbitkan…" : "Terbitkan"}</Button>
      </form>
    </CardContent></Card>}
    <Card><CardHeader><div className="status-panel-heading"><div><CardTitle>Pengumuman</CardTitle><p className="muted">Informasi terbaru untuk {role === "student" ? "siswa" : role === "admin" ? "seluruh warga sekolah" : "guru dan petugas"}.</p></div><Button variant="outline" onClick={() => void load()}><RefreshCw size={15} /> Segarkan</Button></div></CardHeader><CardContent>
      {error && <p role="alert" className="error-text">{error}</p>}{notice && <p role="status" className="success-text">{notice}</p>}
      {items.length ? <div className="announcement-list">{items.map((item) => <article className="announcement-item" key={item.id}><div className="announcement-item-heading"><div><Badge variant="secondary">{item.audience === "external" ? "Siswa" : "Guru & petugas"}</Badge><h3>{item.title}</h3></div>{canManage && <Button variant="outline" onClick={() => void remove(item)}>Hapus</Button>}</div><div className="announcement-body" dangerouslySetInnerHTML={{ __html: item.body }} /><small>{new Date(item.createdAt).toLocaleString("id-ID")}</small></article>)}</div> : !error ? <EmptyState icon={Megaphone} title="Belum ada pengumuman">{canManage ? "Terbitkan pengumuman lewat formulir di sebelah kiri. Pilih sasarannya: guru dan petugas, atau siswa." : "Belum ada informasi dari sekolah untuk Anda. Pengumuman baru akan tampil di sini."}</EmptyState> : null}
    </CardContent></Card>
  </div>;
}

