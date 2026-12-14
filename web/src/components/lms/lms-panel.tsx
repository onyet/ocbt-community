import { BookOpen, ClipboardList } from "lucide-react";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { csrf } from "@/lib/session";
import {
  type Materi,
  type Tugas,
  type Attachment,
  type MateriComment,
  type Submission,
  headers,
} from "@/components/lms/types";
import { EmptyState } from "@/components/shared/empty-state";
import { RichTextEditor } from "@/components/shared/rich-text-editor";

export function MateriTugasPanel({
  role,
}: {
  role: "admin" | "teacher" | "student" | string;
}) {
  const canManage = role === "admin" || role === "teacher";
  const [materi, setMateri] = useState<Materi[]>([]);
  const [tugas, setTugas] = useState<Tugas[]>([]);
  const [attachments, setAttachments] = useState<Record<number, Attachment[]>>(
    {},
  );
  const [comments, setComments] = useState<Record<number, MateriComment[]>>({});
  const [commentDraft, setCommentDraft] = useState<Record<number, string>>({});
  const [submissions, setSubmissions] = useState<Record<number, Submission[]>>(
    {},
  );
  const [gradeDraft, setGradeDraft] = useState<
    Record<number, { score: string; feedback: string }>
  >({});
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [dueAt, setDueAt] = useState("");
  const [mode, setMode] = useState<"materi" | "tugas">("materi");
  const [submitBody, setSubmitBody] = useState("");
  const [selectedTugas, setSelectedTugas] = useState<number | null>(null);
  const [error, setError] = useState("");

  const loadAttachments = useCallback(async (materiId: number) => {
    const items = await api<Attachment[]>(
      `/api/materi/${materiId}/attachments`,
    );
    setAttachments((prev) => ({ ...prev, [materiId]: items }));
  }, []);
  const loadComments = useCallback(async (materiId: number) => {
    const items = await api<MateriComment[]>(
      `/api/materi/${materiId}/comments`,
    );
    setComments((prev) => ({ ...prev, [materiId]: items }));
  }, []);
  async function postComment(materiId: number) {
    const text = (commentDraft[materiId] || "").trim();
    if (!text) return;
    setError("");
    try {
      await api(`/api/materi/${materiId}/comments`, {
        method: "POST",
        headers: headers(),
        body: JSON.stringify({ body: text }),
      });
      setCommentDraft((prev) => ({ ...prev, [materiId]: "" }));
      await loadComments(materiId);
    } catch (e) {
      setError((e as Error).message);
    }
  }
  async function printTugas(tugasId: number) {
    setError("");
    try {
      const doc = await api<{ html: string }>(`/api/tugas/${tugasId}/print`);
      const win = window.open("", "_blank");
      if (!win) throw new Error("Izinkan pop-up untuk mencetak rekap tugas.");
      win.document.write(doc.html);
      win.document.close();
      win.focus();
      win.print();
    } catch (e) {
      setError((e as Error).message);
    }
  }

  const loadSubmissions = useCallback(async (tugasId: number) => {
    const items = await api<Submission[]>(`/api/tugas/${tugasId}/submissions`);
    setSubmissions((prev) => ({ ...prev, [tugasId]: items }));
  }, []);

  const load = useCallback(() => {
    void Promise.all([
      api<Materi[]>("/api/materi").then(async (items) => {
        for (const item of items) {
          void loadComments(item.id).catch(() => undefined);
        }
        setMateri(items);
        await Promise.all(
          items.map((m) => loadAttachments(m.id).catch(() => undefined)),
        );
      }),
      api<Tugas[]>("/api/tugas").then(async (items) => {
        setTugas(items);
        if (canManage) {
          await Promise.all(
            items.map((t) => loadSubmissions(t.id).catch(() => undefined)),
          );
        }
      }),
    ]).catch((e) => setError((e as Error).message));
  }, [canManage, loadAttachments, loadComments, loadSubmissions]);

  useEffect(() => {
    void load();
  }, [load]);

  async function create(e: FormEvent) {
    e.preventDefault();
    if (!canManage) return;
    setError("");
    try {
      if (mode === "materi") {
        await api("/api/materi", {
          method: "POST",
          headers: headers(),
          body: JSON.stringify({ title, body }),
        });
      } else {
        await api("/api/tugas", {
          method: "POST",
          headers: headers(),
          body: JSON.stringify({ title, body, dueAt }),
        });
      }
      setTitle("");
      setBody("");
      setDueAt("");
      await load();
    } catch (err) {
      setError((err as Error).message);
    }
  }

  async function submitTugas(e: FormEvent) {
    e.preventDefault();
    if (role !== "student" || !selectedTugas) return;
    setError("");
    try {
      await api(`/api/tugas/${selectedTugas}/submit`, {
        method: "POST",
        headers: headers(),
        body: JSON.stringify({ body: submitBody }),
      });
      setSubmitBody("");
      setSelectedTugas(null);
    } catch (err) {
      setError((err as Error).message);
    }
  }

  return (
    <div className="stack-gap">
      <Card>
        <CardHeader>
          <CardTitle>Materi & tugas</CardTitle>
          <p className="muted">Konten kelas untuk guru dan siswa.</p>
        </CardHeader>
        <CardContent>
          {error && (
            <p role="alert" className="error-text">
              {error}
            </p>
          )}
          {canManage && (
            <form className="form-stack" onSubmit={(e) => void create(e)}>
              <div className="button-row">
                <Button
                  type="button"
                  variant={mode === "materi" ? "default" : "outline"}
                  onClick={() => setMode("materi")}
                >
                  Materi
                </Button>
                <Button
                  type="button"
                  variant={mode === "tugas" ? "default" : "outline"}
                  onClick={() => setMode("tugas")}
                >
                  Tugas
                </Button>
              </div>
              <Label htmlFor="lms-title">Judul</Label>
              <Input
                id="lms-title"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                required
              />
              <RichTextEditor
                id="lms-body"
                label={mode === "materi" ? "Isi materi" : "Petunjuk tugas"}
                value={body}
                onChange={setBody}
                onError={setError}
                placeholder={
                  mode === "materi"
                    ? "Tulis materi. Gunakan toolbar untuk huruf tebal, subjudul, daftar, atau tautan."
                    : "Tulis petunjuk pengerjaan tugas. Gunakan toolbar untuk daftar langkah atau tautan."
                }
              />
              <p className="muted small">
                Lampiran berkas ditambahkan pada materi setelah disimpan. Server membersihkan isi sebelum disimpan, dan gambar tidak dipertahankan.
              </p>
              {mode === "tugas" && (
                <>
                  <Label htmlFor="lms-due">Batas waktu (RFC3339 / ISO)</Label>
                  <Input
                    id="lms-due"
                    value={dueAt}
                    onChange={(e) => setDueAt(e.target.value)}
                    placeholder="2026-12-31T23:59:00+07:00"
                    required
                  />
                </>
              )}
              <Button>Simpan {mode}</Button>
            </form>
          )}
          <h3>Materi</h3>
          {materi.length === 0 ? (
            <EmptyState icon={BookOpen} compact title="Belum ada materi">
              {canManage
                ? "Tambahkan materi lewat formulir di atas. Siswa pada kelas yang dituju akan melihatnya di sini."
                : "Guru belum membagikan materi untuk kelas Anda. Cek kembali nanti."}
            </EmptyState>
          ) : (
            <ul className="plain-list">
              {materi.map((m) => (
                <li key={m.id}>
                  <strong>{m.title}</strong>
                  <div className="announcement-body lms-body" dangerouslySetInnerHTML={{ __html: m.body }} />
                  {canManage && (
                    <Input
                      type="file"
                      aria-label={`Lampiran materi ${m.title}`}
                      onChange={(e) => {
                        const file = e.target.files?.[0];
                        if (!file) return;
                        const fd = new FormData();
                        fd.append("file", file);
                        void api(`/api/materi/${m.id}/attachments`, {
                          method: "POST",
                          headers: { "X-CSRF-Token": csrf() },
                          body: fd,
                        })
                          .then(() => loadAttachments(m.id))
                          .catch((err) => setError((err as Error).message));
                        e.target.value = "";
                      }}
                    />
                  )}
                  {(attachments[m.id] ?? []).length > 0 && (
                    <ul className="plain-list">
                      {(attachments[m.id] ?? []).map((a) => (
                        <li key={a.id}>
                          <a
                            href={`/api/lms/files?path=${encodeURIComponent(a.relativePath)}`}
                          >
                            Unduh lampiran ({a.byteSize} B)
                          </a>
                        </li>
                      ))}
                    </ul>
                  )}
                  <div className="materi-comments">
                    <strong>Komentar</strong>
                    <ul className="plain-list">
                      {(comments[m.id] ?? []).map((c) => (
                        <li key={c.id}>
                          <strong>{c.authorName}</strong>
                          <span className="muted">
                            {" "}
                            · {new Date(c.createdAt).toLocaleString("id-ID")}
                          </span>
                          <p>{c.body}</p>
                        </li>
                      ))}
                    </ul>
                    <div className="button-row">
                      <Input
                        aria-label={`Komentar untuk ${m.title}`}
                        value={commentDraft[m.id] || ""}
                        onChange={(e) =>
                          setCommentDraft((prev) => ({
                            ...prev,
                            [m.id]: e.target.value,
                          }))
                        }
                        placeholder="Tulis komentar…"
                      />
                      <Button
                        variant="outline"
                        onClick={() => void postComment(m.id)}
                      >
                        Kirim
                      </Button>
                    </div>
                  </div>
                </li>
              ))}
            </ul>
          )}
          <h3>Tugas</h3>
          {tugas.length === 0 ? (
            <EmptyState icon={ClipboardList} compact title="Belum ada tugas">
              {canManage
                ? "Buat tugas lewat formulir di atas. Pengumpulan siswa akan muncul di bawah tiap tugas."
                : "Belum ada tugas untuk kelas Anda saat ini."}
            </EmptyState>
          ) : (
            <ul className="plain-list">
              {tugas.map((t) => (
                <li key={t.id}>
                  <strong>{t.title}</strong>
                  <div className="announcement-body lms-body" dangerouslySetInnerHTML={{ __html: t.body }} />
                  <p className="muted small">
                    Jatuh tempo {new Date(t.dueAt).toLocaleString("id-ID")}
                  </p>
                  {canManage && (
                    <Button
                      variant="outline"
                      onClick={() => void printTugas(t.id)}
                    >
                      Cetak rekap
                    </Button>
                  )}
                  {role === "student" && (
                    <Button
                      variant="outline"
                      onClick={() => setSelectedTugas(t.id)}
                    >
                      Kumpulkan
                    </Button>
                  )}
                  {canManage && (
                    <div className="stack-gap">
                      <Button
                        type="button"
                        variant="outline"
                        onClick={() =>
                          void loadSubmissions(t.id).catch((err) =>
                            setError((err as Error).message),
                          )
                        }
                      >
                        Muat pengumpulan
                      </Button>
                      {(submissions[t.id] ?? []).length === 0 ? (
                        <p className="muted small">Belum ada siswa yang mengumpulkan tugas ini.</p>
                      ) : (
                        <ul className="plain-list">
                          {(submissions[t.id] ?? []).map((s) => (
                            <li key={s.id}>
                              <strong>
                                {s.studentName || `Siswa #${s.studentUserId}`}
                              </strong>
                              <p className="muted small">{s.bodyText}</p>
                              {s.relativePath ? (
                                <a
                                  href={`/api/lms/files?path=${encodeURIComponent(s.relativePath)}`}
                                >
                                  Unduh berkas
                                </a>
                              ) : null}
                              {s.score != null && (
                                <p className="muted small">
                                  Nilai: {s.score}
                                  {s.feedback ? ` · ${s.feedback}` : ""}
                                </p>
                              )}
                              <div className="button-row">
                                <Input
                                  type="number"
                                  aria-label={`Nilai ${s.id}`}
                                  placeholder="Nilai"
                                  value={gradeDraft[s.id]?.score ?? ""}
                                  onChange={(e) =>
                                    setGradeDraft((prev) => ({
                                      ...prev,
                                      [s.id]: {
                                        score: e.target.value,
                                        feedback: prev[s.id]?.feedback ?? "",
                                      },
                                    }))
                                  }
                                />
                                <Input
                                  aria-label={`Umpan balik ${s.id}`}
                                  placeholder="Umpan balik"
                                  value={gradeDraft[s.id]?.feedback ?? ""}
                                  onChange={(e) =>
                                    setGradeDraft((prev) => ({
                                      ...prev,
                                      [s.id]: {
                                        score: prev[s.id]?.score ?? "",
                                        feedback: e.target.value,
                                      },
                                    }))
                                  }
                                />
                                <Button
                                  type="button"
                                  variant="outline"
                                  onClick={() => {
                                    const draft = gradeDraft[s.id];
                                    const score = Number(draft?.score);
                                    if (!Number.isFinite(score)) {
                                      setError("Nilai tidak valid");
                                      return;
                                    }
                                    void api(
                                      `/api/tugas/submissions/${s.id}/grade`,
                                      {
                                        method: "POST",
                                        headers: headers(),
                                        body: JSON.stringify({
                                          score,
                                          feedback: draft?.feedback ?? "",
                                        }),
                                      },
                                    )
                                      .then(() => loadSubmissions(t.id))
                                      .catch((err) =>
                                        setError((err as Error).message),
                                      );
                                  }}
                                >
                                  Simpan nilai
                                </Button>
                              </div>
                            </li>
                          ))}
                        </ul>
                      )}
                    </div>
                  )}
                </li>
              ))}
            </ul>
          )}
          {role === "student" && selectedTugas && (
            <form
              className="form-stack"
              onSubmit={(e) => {
                e.preventDefault();
                const form = e.currentTarget;
                const fileInput = form.querySelector(
                  "#tugas-file",
                ) as HTMLInputElement | null;
                const file = fileInput?.files?.[0];
                setError("");
                void (async () => {
                  try {
                    if (file) {
                      const fd = new FormData();
                      fd.append("body", submitBody);
                      fd.append("file", file);
                      await api(`/api/tugas/${selectedTugas}/submit`, {
                        method: "POST",
                        headers: { "X-CSRF-Token": csrf() },
                        body: fd,
                      });
                    } else {
                      await submitTugas(e);
                      return;
                    }
                    setSubmitBody("");
                    setSelectedTugas(null);
                  } catch (err) {
                    setError((err as Error).message);
                  }
                })();
              }}
            >
              <Label htmlFor="tugas-submit">Jawaban teks</Label>
              <textarea
                id="tugas-submit"
                className="textarea"
                value={submitBody}
                onChange={(e) => setSubmitBody(e.target.value)}
                rows={3}
                required
              />
              <Label htmlFor="tugas-file">Berkas (opsional)</Label>
              <Input id="tugas-file" type="file" />
              <Button>Kirim pengumpulan</Button>
            </form>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
