import { useEffect, useRef, useState } from "react";
import { LoaderCircle, Printer } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";

type Master = { id: number; kind: string; code: string; name: string; active: boolean };
type ExamOption = { id: number; code: string; title: string; status: string };
type PrintDoc = {
  html: string;
  title: string;
  schoolName?: string;
  examTitle?: string;
  count?: number;
};

export function PrintPanel({ role }: { role: string }) {
  const isAdmin = role === "admin";
  const [kind, setKind] = useState<"kartu" | "hadir" | "berita-acara" | "soal" | "soal-kunci">(
    isAdmin ? "kartu" : "hadir",
  );
  const [classes, setClasses] = useState<Master[]>([]);
  const [rooms, setRooms] = useState<Master[]>([]);
  const [sessions, setSessions] = useState<Master[]>([]);
  const [exams, setExams] = useState<ExamOption[]>([]);
  const [classId, setClassId] = useState("");
  const [examId, setExamId] = useState("");
  const [roomId, setRoomId] = useState("");
  const [sessionId, setSessionId] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [preview, setPreview] = useState<PrintDoc | null>(null);
  const frameRef = useRef<HTMLIFrameElement>(null);

  useEffect(() => {
    void Promise.all([
      api<Master[]>("/api/admin/masters/class").catch(() => [] as Master[]),
      api<Master[]>("/api/admin/masters/room").catch(() => [] as Master[]),
      api<Master[]>("/api/admin/masters/school-session").catch(() => [] as Master[]),
      api<ExamOption[]>("/api/exams").catch(() => [] as ExamOption[]),
      api<{ id: number; code: string; title: string }[]>("/api/schedules").catch(
        () => [] as { id: number; code: string; title: string }[],
      ),
    ]).then(([classItems, roomItems, sessionItems, examItems, schedules]) => {
      setClasses(classItems.filter((x) => x.active));
      setRooms(roomItems.filter((x) => x.active));
      setSessions(sessionItems.filter((x) => x.active));
      setExams(
        examItems.length
          ? examItems
          : schedules.map((x) => ({
              id: x.id,
              code: x.code,
              title: x.title,
              status: "published",
            })),
      );
    });
  }, []);

  async function generate() {
    setBusy(true);
    setError("");
    setPreview(null);
    try {
      let path = "";
      if (kind === "kartu") {
        if (!classId) throw new Error("Pilih kelas terlebih dahulu.");
        path = `/api/print/kartu?classId=${encodeURIComponent(classId)}`;
      } else if (kind === "soal" || kind === "soal-kunci") {
        if (!examId) throw new Error("Pilih ujian terlebih dahulu.");
        const params = new URLSearchParams({ examId });
        if (kind === "soal-kunci") params.set("keys", "1");
        path = `/api/print/soal?${params.toString()}`;
      } else {
        if (!examId) throw new Error("Pilih ujian terlebih dahulu.");
        const params = new URLSearchParams({ examId });
        if (roomId) params.set("roomId", roomId);
        if (sessionId) params.set("sessionId", sessionId);
        path = `/api/print/${kind}?${params.toString()}`;
      }
      const doc = await api<PrintDoc>(path);
      setPreview(doc);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  function openPrint() {
    if (!preview) return;
    const win = window.open("", "_blank");
    if (win) {
      win.document.write(preview.html);
      win.document.close();
      win.focus();
      win.print();
      return;
    }
    const frame = frameRef.current;
    if (!frame) return;
    const doc = frame.contentDocument;
    if (!doc) return;
    doc.open();
    doc.write(preview.html);
    doc.close();
    frame.contentWindow?.focus();
    frame.contentWindow?.print();
  }

  return (
    <div className="print-panel exam-stack">
      <Card>
        <CardHeader>
          <CardTitle>
            <Printer size={18} /> Cetak dokumen ujian
          </CardTitle>
          <p className="muted">
            Siapkan kartu peserta, daftar hadir, atau berita acara lalu cetak dari
            browser.
          </p>
        </CardHeader>
        <CardContent className="form-stack">
          <div className="field">
            <Label htmlFor="print-kind">Jenis dokumen</Label>
            <select
              id="print-kind"
              value={kind}
              onChange={(e) =>
                setKind(
                  e.target.value as
                    | "kartu"
                    | "hadir"
                    | "berita-acara"
                    | "soal"
                    | "soal-kunci",
                )
              }
            >
              {isAdmin && <option value="kartu">Kartu peserta</option>}
              <option value="hadir">Daftar hadir</option>
              <option value="berita-acara">Berita acara</option>
              <option value="soal">Naskah soal</option>
              <option value="soal-kunci">Naskah soal + kunci</option>
            </select>
          </div>
          {kind === "kartu" ? (
            <div className="field">
              <Label htmlFor="print-class">Kelas</Label>
              <select
                id="print-class"
                value={classId}
                onChange={(e) => setClassId(e.target.value)}
              >
                <option value="">Pilih kelas</option>
                {classes.map((x) => (
                  <option key={x.id} value={x.id}>
                    {x.name}
                  </option>
                ))}
              </select>
            </div>
          ) : (
            <>
              <div className="field">
                <Label htmlFor="print-exam">Ujian</Label>
                <select
                  id="print-exam"
                  value={examId}
                  onChange={(e) => setExamId(e.target.value)}
                >
                  <option value="">Pilih ujian</option>
                  {exams.map((x) => (
                    <option key={x.id} value={x.id}>
                      {x.title} ({x.code})
                    </option>
                  ))}
                </select>
              </div>
              {kind !== "soal" && kind !== "soal-kunci" && <div className="field">
                <Label htmlFor="print-room">Ruang</Label>
                {rooms.length ? (
                  <select
                    id="print-room"
                    value={roomId}
                    onChange={(e) => setRoomId(e.target.value)}
                  >
                    <option value="">Pilih ruang</option>
                    {rooms.map((x) => (
                      <option key={x.id} value={x.id}>
                        {x.name}
                      </option>
                    ))}
                  </select>
                ) : (
                  <input
                    id="print-room"
                    className="print-id-input"
                    type="number"
                    min={1}
                    value={roomId}
                    onChange={(e) => setRoomId(e.target.value)}
                    placeholder="ID ruang penugasan"
                  />
                )}
              </div>}
              {kind !== "soal" && kind !== "soal-kunci" && (
              <div className="field">
                <Label htmlFor="print-session">Sesi</Label>
                {sessions.length ? (
                  <select
                    id="print-session"
                    value={sessionId}
                    onChange={(e) => setSessionId(e.target.value)}
                  >
                    <option value="">Pilih sesi</option>
                    {sessions.map((x) => (
                      <option key={x.id} value={x.id}>
                        {x.name}
                      </option>
                    ))}
                  </select>
                ) : (
                  <input
                    id="print-session"
                    className="print-id-input"
                    type="number"
                    min={1}
                    value={sessionId}
                    onChange={(e) => setSessionId(e.target.value)}
                    placeholder="ID sesi penugasan"
                  />
                )}
              </div>
              )}
              {kind !== "soal" && kind !== "soal-kunci" && !isAdmin && (
                <p className="muted small">
                  Petugas wajib memilih ruang atau sesi sesuai penugasan.
                </p>
              )}
            </>
          )}
          {error && (
            <p role="alert" className="error-text">
              {error}
            </p>
          )}
          <div className="button-row">
            <Button disabled={busy} onClick={() => void generate()}>
              {busy ? <LoaderCircle className="spin" /> : <Printer size={15} />}{" "}
              Siapkan dokumen
            </Button>
            <Button
              variant="outline"
              disabled={!preview}
              onClick={() => openPrint()}
            >
              Cetak
            </Button>
          </div>
        </CardContent>
      </Card>
      {preview && (
        <Card>
          <CardHeader>
            <CardTitle>{preview.title}</CardTitle>
            <p className="muted">
              {preview.schoolName || "Sekolah"}
              {preview.examTitle ? ` · ${preview.examTitle}` : ""}
              {preview.count != null ? ` · ${preview.count} baris` : ""}
            </p>
          </CardHeader>
          <CardContent>
            <iframe
              ref={frameRef}
              className="print-preview-frame"
              title={preview.title}
              srcDoc={preview.html}
            />
          </CardContent>
        </Card>
      )}
    </div>
  );
}
