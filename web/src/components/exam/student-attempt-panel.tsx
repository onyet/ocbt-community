import { useCallback, useEffect, useRef, useState } from "react";
import { ArrowRight, Flag } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { api } from "@/lib/api";
import { csrf, examClientId } from "@/lib/session";
import type {
  AnswerAck,
  AttemptMedia,
  AttemptQuestion,
  AttemptView,
} from "./types";

function isSessionConflict(message: string) {
  const lower = message.toLowerCase();
  return (
    lower.includes("perangkat lain") ||
    lower.includes("sesi ujian sedang aktif")
  );
}

function MediaBlock({ items }: { items?: AttemptMedia[] }) {
  if (!items?.length) return null;
  return (
    <div className="attempt-media">
      {items.map((item) =>
        item.kind === "audio" || item.mime.startsWith("audio/") ? (
          <audio
            key={item.id}
            className="attempt-media-audio"
            controls
            src={`/api/media/${item.id}`}
          />
        ) : (
          <img
            key={item.id}
            className="media-thumb"
            src={`/api/media/${item.id}`}
            alt="Media soal"
          />
        ),
      )}
    </div>
  );
}

export function StudentAttemptPanel({
  attempt,
  onFinished,
  onRefresh,
}: {
  attempt: AttemptView;
  onFinished: (attemptId: number) => void;
  onRefresh: () => void;
}) {
  const [index, setIndex] = useState(0);
  const [answers, setAnswers] = useState<Record<number, string>>(() =>
    Object.fromEntries(attempt.answers.map((x) => [x.questionId, x.answer])),
  );
  const [flags, setFlags] = useState<Record<number, boolean>>(() =>
    Object.fromEntries(attempt.questions.map((x) => [x.id, x.flagged])),
  );
  const [revisions, setRevisions] = useState<Record<number, number>>(() =>
    Object.fromEntries(attempt.answers.map((x) => [x.questionId, x.revision])),
  );
  const [saveState, setSaveState] = useState("Tersimpan");
  const [remaining, setRemaining] = useState(() =>
    Math.max(0, new Date(attempt.deadlineAt).getTime() - Date.now()),
  );
  const [error, setError] = useState("");
  const [sessionBanner, setSessionBanner] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [confirmSubmit, setConfirmSubmit] = useState(false);
  const timers = useRef<Record<number, ReturnType<typeof setTimeout>>>({});
  const pendingAnswers = useRef(new Map<number, string>());
  const saves = useRef(new Map<number, Promise<void>>());
  const flagWrites = useRef(new Map<number, Promise<void>>());
  const flagMutation = useRef(false);
  const revisionRef = useRef(revisions);
  const submittingRef = useRef(false);
  const question = attempt.questions[index];
  const answered = Object.values(answers).filter(Boolean).length;
  const unanswered = Math.max(0, attempt.questions.length - answered);
  const flaggedCount = Object.values(flags).filter(Boolean).length;

  useEffect(() => {
    const timer = window.setInterval(
      () =>
        setRemaining(
          Math.max(0, new Date(attempt.deadlineAt).getTime() - Date.now()),
        ),
      1000,
    );
    return () => window.clearInterval(timer);
  }, [attempt.deadlineAt]);

  useEffect(() => {
    if (attempt.status !== "active") return;
    const clientId = examClientId();
    const beat = () =>
      api(`/api/student/attempts/${attempt.id}/heartbeat`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-CSRF-Token": csrf(),
        },
        body: JSON.stringify({ clientId }),
      }).catch((e) => {
        const message = (e as Error).message;
        setError(message);
        if (isSessionConflict(message)) setSessionBanner(message);
      });
    void beat();
    const timer = window.setInterval(() => void beat(), 10000);
    return () => window.clearInterval(timer);
  }, [attempt.id, attempt.status]);

  const persist = useCallback(
    (questionId: number, answer: string) => {
      const previous = saves.current.get(questionId);
      const task = (previous ? previous.catch(() => {}) : Promise.resolve()).then(
        async () => {
          if (pendingAnswers.current.get(questionId) !== answer) return;
          const maxAttempts = 5;
          let lastError: Error | null = null;
          for (let attemptNo = 1; attemptNo <= maxAttempts; attemptNo++) {
            if (pendingAnswers.current.get(questionId) !== answer) return;
            const revision = (revisionRef.current[questionId] || 0) + 1;
            if (attemptNo > 1) {
              setSaveState("Mencoba lagi…");
              await new Promise((resolve) =>
                setTimeout(resolve, Math.min(8000, 400 * 2 ** (attemptNo - 2))),
              );
            }
            try {
              const ack = await api<AnswerAck>(
                `/api/student/attempts/${attempt.id}/answers`,
                {
                  method: "PUT",
                  headers: {
                    "Content-Type": "application/json",
                    "X-CSRF-Token": csrf(),
                  },
                  body: JSON.stringify({
                    questionId,
                    answer,
                    revision,
                    idempotencyKey: `${attempt.id}-${questionId}-${revision}`,
                    clientId: examClientId(),
                  }),
                },
              );
              revisionRef.current = {
                ...revisionRef.current,
                [questionId]: ack.revision,
              };
              setRevisions(revisionRef.current);
              if (pendingAnswers.current.get(questionId) === answer) {
                pendingAnswers.current.delete(questionId);
              }
              setSessionBanner("");
              setSaveState("Tersimpan");
              return;
            } catch (e) {
              lastError = e as Error;
              const message = lastError.message;
              if (isSessionConflict(message)) {
                setSessionBanner(message);
                setSaveState("Sesi digeser");
                throw lastError;
              }
              if (
                message.toLowerCase().includes("revisi") ||
                message.toLowerCase().includes("revision")
              ) {
                throw lastError;
              }
            }
          }
          throw lastError || new Error("Gagal menyimpan jawaban");
        },
      );
      saves.current.set(questionId, task);
      void task
        .finally(() => {
          if (saves.current.get(questionId) === task) {
            saves.current.delete(questionId);
          }
        })
        .catch(() => {});
      return task;
    },
    [attempt.id],
  );

  const flushPending = useCallback(async () => {
    Object.values(timers.current).forEach(clearTimeout);
    timers.current = {};
    await Promise.allSettled(Array.from(saves.current.values()));
    const pending = Array.from(pendingAnswers.current.entries());
    await Promise.all(
      pending.map(([questionId, answer]) => persist(questionId, answer)),
    );
    if (pendingAnswers.current.size > 0) {
      throw new Error(
        "Ada jawaban yang belum tersimpan. Periksa koneksi lalu coba lagi.",
      );
    }
  }, [persist]);

  useEffect(() => {
    if (
      remaining === 0 &&
      attempt.status === "active" &&
      !submittingRef.current
    ) {
      submittingRef.current = true;
      setSubmitting(true);
      void (async () => {
        try {
          await flushPending();
          await api(`/api/student/attempts/${attempt.id}/submit`, {
            method: "POST",
            headers: {
              "Content-Type": "application/json",
              "X-CSRF-Token": csrf(),
            },
            body: JSON.stringify({ clientId: examClientId() }),
          });
          onFinished(attempt.id);
        } catch (e) {
          submittingRef.current = false;
          setSubmitting(false);
          setError((e as Error).message);
        }
      })();
    }
  }, [remaining, attempt.id, attempt.status, onFinished, flushPending]);

  const save = useCallback(
    (questionId: number, answer: string) => {
      pendingAnswers.current.set(questionId, answer);
      if (timers.current[questionId]) clearTimeout(timers.current[questionId]);
      setSaveState("Menyimpan…");
      timers.current[questionId] = setTimeout(async () => {
        try {
          await persist(questionId, answer);
        } catch (e) {
          const message = (e as Error).message;
          setSaveState(
            isSessionConflict(message) ? "Sesi digeser" : "Gagal menyimpan",
          );
          setError(message);
          if (isSessionConflict(message)) setSessionBanner(message);
        }
      }, 450);
    },
    [persist],
  );

  function choose(answer: string) {
    setAnswers((current) => ({ ...current, [question.id]: answer }));
    save(question.id, answer);
  }

  async function toggleFlag(target: AttemptQuestion) {
    if (flagMutation.current || submittingRef.current) return;
    flagMutation.current = true;
    const next = !flags[target.id];
    setFlags((current) => ({ ...current, [target.id]: next }));
    const write = (async () => {
      try {
        await api(
          `/api/student/attempts/${attempt.id}/questions/${target.id}/flag`,
          {
            method: "PUT",
            headers: {
              "Content-Type": "application/json",
              "X-CSRF-Token": csrf(),
            },
            body: JSON.stringify({
              flagged: next,
              clientId: examClientId(),
            }),
          },
        );
      } catch (e) {
        setFlags((current) => ({ ...current, [target.id]: !next }));
        setError((e as Error).message);
      } finally {
        flagMutation.current = false;
        flagWrites.current.delete(target.id);
      }
    })();
    flagWrites.current.set(target.id, write);
    await write;
  }

  async function submit() {
    if (submittingRef.current) return;
    setConfirmSubmit(false);
    submittingRef.current = true;
    setSubmitting(true);
    try {
      await Promise.all(flagWrites.current.values());
      await flushPending();
      await api(`/api/student/attempts/${attempt.id}/submit`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-CSRF-Token": csrf(),
        },
        body: JSON.stringify({ clientId: examClientId() }),
      });
      onFinished(attempt.id);
    } catch (e) {
      submittingRef.current = false;
      setSubmitting(false);
      setError((e as Error).message);
    }
  }

  if (attempt.status === "blocked") {
    return (
      <Card>
        <CardHeader>
          <CardTitle>Ujian diblokir sementara</CardTitle>
          <p className="muted">
            Jawaban tidak dapat diubah saat ini. Hubungi proktor untuk meminta
            pemeriksaan.
          </p>
          <Button variant="outline" onClick={() => void onRefresh()}>
            Periksa status lagi
          </Button>
        </CardHeader>
      </Card>
    );
  }
  if (!question) {
    return (
      <p role="alert" className="error-text">
        Soal ujian tidak tersedia.
      </p>
    );
  }

  const minutes = Math.floor(remaining / 60000);
  const seconds = Math.floor((remaining % 60000) / 1000)
    .toString()
    .padStart(2, "0");
  const saveTone =
    saveState === "Gagal menyimpan" || saveState === "Sesi digeser"
      ? "error"
      : saveState === "Mencoba lagi…"
        ? "warn"
        : saveState === "Menyimpan…"
          ? "warn"
          : "success";

  return (
    <div className="student-attempt">
      <div className="attempt-toolbar">
        <div>
          <p className="eyebrow">UJIAN BERLANGSUNG</p>
          <h2>
            Soal {index + 1} dari {attempt.questions.length}
          </h2>
          <span className="muted">Terjawab {answered} soal</span>
        </div>
        <div className="attempt-clock">
          <small>Sisa waktu</small>
          <strong>
            {minutes}:{seconds}
          </strong>
          <span className={`attempt-save-banner ${saveTone}`}>{saveState}</span>
        </div>
      </div>
      {sessionBanner && (
        <div className="attempt-save-banner error" role="alert">
          Sesi aktif di perangkat lain. Minta proktor melakukan reset login agar
          Anda dapat melanjutkan di perangkat ini.
          <small>{sessionBanner}</small>
        </div>
      )}
      {error && !sessionBanner && (
        <p role="alert" className="error-text">
          {error}
        </p>
      )}
      {confirmSubmit && (
        <div className="attempt-confirm-backdrop">
          <section
            className="attempt-confirm"
            role="alertdialog"
            aria-modal="true"
            aria-labelledby="attempt-confirm-title"
            aria-describedby="attempt-confirm-description"
          >
            <h3 id="attempt-confirm-title">Periksa sebelum menyelesaikan</h3>
            <p id="attempt-confirm-description">
              {unanswered || flaggedCount
                ? `Masih ada ${unanswered} soal belum dijawab dan ${flaggedCount} soal ditandai ragu.`
                : "Semua soal sudah dijawab dan tidak ada yang ditandai ragu."}{" "}
              Setelah dikirim, jawaban tidak dapat diubah.
            </p>
            <div className="attempt-confirm-counts">
              <span>
                <strong>{unanswered}</strong> belum dijawab
              </span>
              <span>
                <strong>{flaggedCount}</strong> ditandai ragu
              </span>
            </div>
            <div className="attempt-confirm-actions">
              <Button
                variant="outline"
                disabled={submitting}
                onClick={() => setConfirmSubmit(false)}
              >
                Kembali periksa
              </Button>
              <Button
                variant="destructive"
                disabled={submitting}
                onClick={() => void submit()}
              >
                {submitting ? "Mengirim…" : "Ya, selesaikan ujian"}
              </Button>
            </div>
          </section>
        </div>
      )}
      <div className="attempt-layout">
        <aside className="attempt-navigator" aria-label="Navigasi soal">
          <strong>Daftar soal</strong>
          <div>
            {attempt.questions.map((item, i) => (
              <button
                type="button"
                key={item.id}
                disabled={submitting}
                className={`${i === index ? "current" : ""} ${answers[item.id] ? "answered" : ""} ${flags[item.id] ? "flagged" : ""}`}
                onClick={() => setIndex(i)}
              >
                {i + 1}
              </button>
            ))}
          </div>
          <small>
            <span className="legend-dot answered" /> Terjawab
          </small>
          <small>
            <span className="legend-dot" /> Belum dijawab
          </small>
          <small>
            <Flag size={12} /> Ditandai ragu: {flaggedCount}
          </small>
          <small>Belum dijawab: {unanswered}</small>
        </aside>
        <Card className="attempt-question-card">
          <CardHeader>
            <CardTitle>
              {question.kind === "essay" ? "Esai" : "Pilihan ganda"}
            </CardTitle>
            <p className="muted">
              Pilih jawaban yang paling tepat. Jawaban tersimpan otomatis.
            </p>
          </CardHeader>
          <CardContent>
            <div className="attempt-prompt">
              <strong>{question.position}. </strong>
              {question.prompt}
            </div>
            <MediaBlock items={question.media} />
            {question.kind === "multiple-choice" && (
              <Button
                className="question-flag-button"
                variant="outline"
                disabled={submitting}
                aria-pressed={Boolean(flags[question.id])}
                onClick={() => void toggleFlag(question)}
              >
                <Flag size={15} />
                {flags[question.id] ? "Hapus tanda ragu" : "Tandai ragu"}
              </Button>
            )}
            {question.kind === "multiple-choice" ? (
              <div className="attempt-options">
                {question.options.map((option) => (
                  <button
                    type="button"
                    key={option.position}
                    disabled={submitting}
                    className={
                      answers[question.id] === option.label ? "selected" : ""
                    }
                    onClick={() => choose(option.label)}
                  >
                    <b>{option.label}</b>
                    <span>
                      {option.content}
                      <MediaBlock items={option.media} />
                    </span>
                  </button>
                ))}
              </div>
            ) : (
              <textarea
                aria-label="Jawaban esai"
                disabled={submitting}
                value={answers[question.id] || ""}
                onChange={(e) => choose(e.target.value)}
                rows={8}
                placeholder="Tulis jawaban Anda di sini…"
              />
            )}
            <div className="attempt-actions">
              <Button
                variant="outline"
                disabled={submitting || index === 0}
                onClick={() => setIndex((value) => value - 1)}
              >
                Sebelumnya
              </Button>
              {index < attempt.questions.length - 1 ? (
                <Button
                  disabled={submitting}
                  onClick={() => setIndex((value) => value + 1)}
                >
                  Berikutnya <ArrowRight size={16} />
                </Button>
              ) : (
                <Button
                  variant="destructive"
                  disabled={submitting}
                  onClick={() => setConfirmSubmit(true)}
                >
                  Selesaikan ujian
                </Button>
              )}
            </div>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
