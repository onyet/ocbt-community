import { EmptyState } from "@/components/shared/empty-state";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import {
  CalendarDays,
  CheckCheck,
  LoaderCircle,
  Play,
  X,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { csrf, examClientId } from "@/lib/session";
import { StudentAttemptPanel } from "./student-attempt-panel";
import type {
  AttemptResult,
  AttemptView,
  PublishedSchedule,
  StudentResultSummary,
} from "./types";

function StudentResultPanel({
  result,
  onClose,
}: {
  result: AttemptResult;
  onClose: () => void;
}) {
  return (
    <Card className="student-result-card">
      <CardHeader>
        <div className="result-icon">
          <CheckCheck size={24} />
        </div>
        <CardTitle>Ujian berhasil dikirim</CardTitle>
        <p className="muted">
          Jawaban Anda sudah tersimpan. Ringkasan nilai objektif ditampilkan di
          bawah.
        </p>
      </CardHeader>
      <CardContent>
        <div className="result-score">
          <strong>{result.objectiveScore.toFixed(2)}</strong>
          <span>Nilai objektif</span>
        </div>
        {result.totalScore != null && (
          <div className="result-score">
            <strong>{result.totalScore.toFixed(2)}</strong>
            <span>
              {result.essayPending > 0 ? "Nilai sementara" : "Nilai akhir"}
            </span>
          </div>
        )}
        <div className="result-grid">
          <div>
            <strong>{result.correct}</strong>
            <span>Benar</span>
          </div>
          <div>
            <strong>{result.incorrect}</strong>
            <span>Salah</span>
          </div>
          <div>
            <strong>{result.unanswered}</strong>
            <span>Kosong</span>
          </div>
          <div>
            <strong>{result.essayPending}</strong>
            <span>Esai menunggu koreksi</span>
          </div>
        </div>
        {result.essayPending > 0 && (
          <p className="muted result-note">
            Nilai akhir akan diperbarui setelah jawaban esai dikoreksi oleh
            guru.
          </p>
        )}
        {result.totalScore != null && result.passingScore > 0 && (
          <p
            className={`result-note ${result.passed ? "result-pass" : "result-fail"}`}
          >
            {result.passed ? "Lulus" : "Belum lulus"} · KKM{" "}
            {result.passingScore.toFixed(2)}
          </p>
        )}
        <Button onClick={onClose}>Kembali ke jadwal</Button>
      </CardContent>
    </Card>
  );
}

export function StudentExamPanel() {
  const [items, setItems] = useState<PublishedSchedule[]>([]);
  const [history, setHistory] = useState<StudentResultSummary[]>([]);
  const [attempt, setAttempt] = useState<AttemptView | null>(null);
  const [result, setResult] = useState<AttemptResult | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState<number | null>(null);
  const [tokenTarget, setTokenTarget] = useState<PublishedSchedule | null>(
    null,
  );
  const [tokenValue, setTokenValue] = useState("");
  const [tokenError, setTokenError] = useState("");
  const [pendingStart, setPendingStart] = useState<PublishedSchedule | null>(
    null,
  );
  const [rulesPage, setRulesPage] = useState<PublishedSchedule | null>(null);
  const storageKey = "ocbt-active-attempt";

  const state = (item: PublishedSchedule) => {
    const now = Date.now();
    if (now < new Date(item.startsAt).getTime()) return "Akan datang";
    if (now <= new Date(item.endsAt).getTime()) return "Berlangsung";
    return "Selesai";
  };

  const loadAttempt = useCallback(async (id: number) => {
    setAttempt(
      await api<AttemptView>(
        `/api/student/attempts/${id}?clientId=${encodeURIComponent(examClientId())}`,
      ),
    );
  }, []);

  useEffect(() => {
    void api<PublishedSchedule[]>("/api/schedules")
      .then(setItems)
      .catch((e) => setError(e.message));
    void api<StudentResultSummary[]>("/api/student/results")
      .then(setHistory)
      .catch((e) => setError(e.message));
    const saved = Number(localStorage.getItem(storageKey));
    if (saved)
      void loadAttempt(saved).catch(() => localStorage.removeItem(storageKey));
  }, [loadAttempt]);

  async function startExam(item: PublishedSchedule, token: string) {
    setBusy(item.id);
    setError("");
    setNotice("");
    setResult(null);
    setTokenError("");
    try {
      const view = await api<AttemptView>(
        `/api/student/exams/${item.id}/start`,
        {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "X-CSRF-Token": csrf(),
          },
          body: JSON.stringify({
            token: token || "",
            clientId: examClientId(),
          }),
        },
      );
      localStorage.setItem(storageKey, String(view.id));
      setAttempt(view);
      setTokenTarget(null);
      setPendingStart(null);
      setTokenValue("");
    } catch (e) {
      const message = (e as Error).message;
      if (tokenTarget || item.requiresToken) setTokenError(message);
      else setError(message);
    } finally {
      setBusy(null);
    }
  }

  function requestStart(item: PublishedSchedule) {
    setError("");
    setNotice("");
    setResult(null);
    setPendingStart(item);
  }

  function confirmRules() {
    if (!pendingStart) return;
    if (pendingStart.requiresToken) {
      setTokenTarget(pendingStart);
      setPendingStart(null);
      setTokenValue("");
      setTokenError("");
      return;
    }
    void startExam(pendingStart, "");
  }

  async function submitToken(e: FormEvent) {
    e.preventDefault();
    if (!tokenTarget) return;
    await startExam(tokenTarget, tokenValue.trim());
  }

  const finished = useCallback(async (attemptId: number) => {
    localStorage.removeItem(storageKey);
    setAttempt(null);
    try {
      setResult(
        await api<AttemptResult>(`/api/student/attempts/${attemptId}/result`),
      );
    } catch (e) {
      const message = (e as Error).message;
      if (message === "hasil ujian belum dipublikasikan") {
        setNotice(
          "Jawaban ujian berhasil dikirim. Hasil akan tampil setelah dipublikasikan.",
        );
      } else setError(message);
    }
  }, []);

  if (attempt) {
    return (
      <StudentAttemptPanel
        attempt={attempt}
        onFinished={finished}
        onRefresh={() => loadAttempt(attempt.id)}
      />
    );
  }
  if (result) {
    return (
      <StudentResultPanel result={result} onClose={() => setResult(null)} />
    );
  }

  return (
    <>
      <Card>
        <CardHeader>
          <CardTitle>Jadwal ujian</CardTitle>
          <p className="muted">
            Pilih ujian yang sedang berlangsung untuk mulai mengerjakan.
          </p>
        </CardHeader>
        <CardContent>
          {error && (
            <p role="alert" className="error-text">
              {error}
            </p>
          )}
          {notice && (
            <p role="status" className="success-text">
              {notice}
            </p>
          )}
          {items.length ? (
            <div className="student-exam-list">
              {items.map((item) => {
                const current = state(item);
                const available = current === "Berlangsung";
                return (
                  <div className="student-exam-item" key={item.id}>
                    <div>
                      <strong>{item.title}</strong>
                      <span>
                        {item.code} · {item.bankTitle}
                      </span>
                      <small>
                        {new Date(item.startsAt).toLocaleString("id-ID")} sampai{" "}
                        {new Date(item.endsAt).toLocaleString("id-ID")} ·{" "}
                        {item.durationMinutes} menit
                        {item.requiresToken ? " · Token diperlukan" : ""}
                      </small>
                    </div>
                    <div className="student-exam-action">
                      <span
                        className={`school-status ${available ? "active" : "archived"}`}
                      >
                        {current}
                      </span>
                      <Button
                        disabled={!available || busy === item.id}
                        onClick={() => requestStart(item)}
                      >
                        {busy === item.id ? (
                          <LoaderCircle className="spin" />
                        ) : (
                          <Play size={15} />
                        )}{" "}
                        Mulai ujian
                      </Button>
                    </div>
                  </div>
                );
              })}
            </div>
          ) : !error ? (
            <EmptyState icon={CalendarDays} title="Belum ada ujian untuk Anda">
              Tidak ada ujian terbit yang cocok dengan kelas, ruang, sesi, dan agama pada akun Anda. Ujian akan tampil di sini setelah dijadwalkan. Hubungi pengawas bila Anda merasa seharusnya sudah ada.
            </EmptyState>
          ) : null}
          {history.length > 0 && (
            <div className="student-result-history">
              <h3>Hasil ujian terakhir</h3>
              <div className="table-wrap">
                <table className="student-table">
                  <thead>
                    <tr>
                      <th>Ujian</th>
                      <th>Dikirim</th>
                      <th>Nilai objektif</th>
                      <th>Nilai akhir</th>
                      <th>Status</th>
                    </tr>
                  </thead>
                  <tbody>
                    {history.map((item) => (
                      <tr key={item.attemptId}>
                        <td>
                          <strong>{item.examTitle}</strong>
                        </td>
                        <td>
                          {new Date(item.submittedAt).toLocaleString("id-ID")}
                        </td>
                        <td>{item.objectiveScore.toFixed(2)}</td>
                        <td>
                          {item.totalScore == null
                            ? "Menunggu koreksi"
                            : item.totalScore.toFixed(2)}
                        </td>
                        <td>
                          {item.essayPending
                            ? `${item.essayPending} esai menunggu`
                            : "Selesai"}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </CardContent>
      </Card>

      {pendingStart && (
        <div className="token-modal-backdrop">
          <section
            className="token-modal"
            role="dialog"
            aria-modal="true"
            aria-labelledby="exam-rules-title"
          >
            <div className="token-modal-heading">
              <h3 id="exam-rules-title">Aturan singkat sebelum mulai</h3>
              <Button
                type="button"
                variant="ghost"
                aria-label="Tutup"
                onClick={() => setPendingStart(null)}
              >
                <X size={16} />
              </Button>
            </div>
            <p className="muted">
              <strong>{pendingStart.title}</strong> ·{" "}
              {pendingStart.durationMinutes} menit
            </p>
            <ul className="exam-rules-list">
              <li>Jawaban tersimpan otomatis saat Anda mengerjakan.</li>
              <li>Jangan menutup browser atau berpindah perangkat tanpa izin proktor.</li>
              <li>Waktu ujian dihitung sejak Anda menekan mulai.</li>
              <li>Setelah dikirim, jawaban tidak dapat diubah.</li>
            </ul>
            {(pendingStart.rulesText || "").trim() ? (
              <p className="muted">
                <button
                  type="button"
                  className="link-button"
                  onClick={() => setRulesPage(pendingStart)}
                >
                  Baca aturan lengkap
                </button>
              </p>
            ) : null}
            <div className="token-modal-actions">
              <Button variant="outline" onClick={() => setPendingStart(null)}>
                Batal
              </Button>
              <Button
                disabled={busy === pendingStart.id}
                onClick={() => void confirmRules()}
              >
                {busy === pendingStart.id ? (
                  <LoaderCircle className="spin" />
                ) : (
                  <Play size={15} />
                )}{" "}
                Lanjutkan
              </Button>
            </div>
          </section>
        </div>
      )}

      {rulesPage && (
        <div className="token-modal-backdrop">
          <section
            className="token-modal token-modal-wide"
            role="dialog"
            aria-modal="true"
            aria-labelledby="exam-rules-full-title"
          >
            <div className="token-modal-heading">
              <h3 id="exam-rules-full-title">Aturan lengkap · {rulesPage.title}</h3>
              <Button
                type="button"
                variant="ghost"
                aria-label="Tutup"
                onClick={() => setRulesPage(null)}
              >
                <X size={16} />
              </Button>
            </div>
            <div className="exam-rules-full">
              {(rulesPage.rulesText || "")
                .split(/\n{2,}/)
                .map((block, idx) => (
                  <p key={idx}>{block}</p>
                ))}
            </div>
            <div className="token-modal-actions">
              <Button onClick={() => setRulesPage(null)}>Kembali</Button>
            </div>
          </section>
        </div>
      )}

      {tokenTarget && (
        <div className="token-modal-backdrop">
          <section
            className="token-modal"
            role="dialog"
            aria-modal="true"
            aria-labelledby="exam-token-title"
          >
            <div className="token-modal-heading">
              <h3 id="exam-token-title">Masukkan token ujian</h3>
              <Button
                type="button"
                variant="ghost"
                aria-label="Tutup"
                onClick={() => {
                  setTokenTarget(null);
                  setTokenValue("");
                  setTokenError("");
                }}
              >
                <X size={16} />
              </Button>
            </div>
            <p className="muted">
              Ujian <strong>{tokenTarget.title}</strong> memerlukan token dari
              proktor atau panitia.
            </p>
            <form className="form-stack" onSubmit={submitToken}>
              <Label htmlFor="exam-start-token">Token ujian</Label>
              <Input
                id="exam-start-token"
                autoFocus
                value={tokenValue}
                onChange={(e) => setTokenValue(e.target.value)}
                required
              />
              {tokenError && (
                <p role="alert" className="error-text">
                  {tokenError}
                </p>
              )}
              <div className="token-modal-actions">
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => {
                    setTokenTarget(null);
                    setTokenValue("");
                    setTokenError("");
                  }}
                >
                  Batal
                </Button>
                <Button
                  type="submit"
                  disabled={busy === tokenTarget.id || !tokenValue.trim()}
                >
                  {busy === tokenTarget.id ? (
                    <LoaderCircle className="spin" />
                  ) : (
                    <Play size={15} />
                  )}{" "}
                  Mulai ujian
                </Button>
              </div>
            </form>
          </section>
        </div>
      )}
    </>
  );
}
