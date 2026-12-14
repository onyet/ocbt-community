import {
  CalendarCheck,
  CheckCheck,
  CircleCheck,
  CircleX,
  ClipboardCheck,
  FileText,
  Save,
  Thermometer,
  Users,
  type LucideIcon,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { EmptyState } from "@/components/shared/empty-state";
import { api } from "@/lib/api";
import {
  type AbsensiRekap,
  type Master,
  headers,
} from "@/components/lms/types";

const statuses: { id: string; label: string; icon: LucideIcon }[] = [
  { id: "hadir", label: "Hadir", icon: CircleCheck },
  { id: "izin", label: "Izin", icon: FileText },
  { id: "sakit", label: "Sakit", icon: Thermometer },
  { id: "alpha", label: "Alpha", icon: CircleX },
];

type Draft = Record<number, { status: string; note: string }>;

function today() {
  return new Date().toLocaleDateString("en-CA");
}

function formatDate(value: string) {
  const d = new Date(`${value}T00:00:00`);
  if (Number.isNaN(d.getTime())) return value;
  return d.toLocaleDateString("id-ID", {
    weekday: "long",
    day: "numeric",
    month: "long",
    year: "numeric",
  });
}

export function AbsensiPanel() {
  const [tanggal, setTanggal] = useState(today);
  const [classId, setClassId] = useState("");
  const [classes, setClasses] = useState<Master[]>([]);
  const [rekap, setRekap] = useState<AbsensiRekap | null>(null);
  const [draft, setDraft] = useState<Draft>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    void api<Master[]>("/api/admin/masters/class")
      .then(setClasses)
      .catch(() => setClasses([]));
  }, []);

  const load = useCallback(async () => {
    const qs = new URLSearchParams({ tanggal });
    if (classId) qs.set("classId", classId);
    else qs.set("rekap", "1");
    try {
      const data = await api<AbsensiRekap>(`/api/absensi?${qs.toString()}`);
      setRekap(data);
      const next: Draft = {};
      for (const row of data.roster ?? []) {
        if (row.status) next[row.studentUserId] = { status: row.status, note: row.note };
      }
      setDraft(next);
      setError("");
    } catch (e) {
      setError((e as Error).message);
    }
  }, [tanggal, classId]);

  useEffect(() => {
    setNotice("");
    void load();
  }, [load]);

  const roster = useMemo(() => rekap?.roster ?? [], [rekap]);

  const changed = useMemo(
    () =>
      roster.filter((row) => {
        const d = draft[row.studentUserId];
        if (!d) return false;
        return d.status !== row.status || d.note.trim() !== row.note;
      }),
    [roster, draft],
  );

  const counts = useMemo(() => {
    const out: Record<string, number> = { hadir: 0, izin: 0, sakit: 0, alpha: 0 };
    if (classId) {
      for (const row of roster) {
        const s = draft[row.studentUserId]?.status;
        if (s) out[s] = (out[s] ?? 0) + 1;
      }
    } else {
      for (const [k, v] of Object.entries(rekap?.byStatus ?? {})) out[k] = v;
    }
    return out;
  }, [classId, roster, draft, rekap]);
  const unrecorded = roster.filter((r) => !draft[r.studentUserId]?.status).length;

  function setStatus(id: number, status: string) {
    setNotice("");
    setDraft((prev) => ({ ...prev, [id]: { status, note: prev[id]?.note ?? "" } }));
  }

  function setNote(id: number, note: string) {
    setNotice("");
    setDraft((prev) => ({ ...prev, [id]: { status: prev[id]?.status ?? "hadir", note } }));
  }

  function markAllPresent() {
    setNotice("");
    setDraft((prev) => {
      const next = { ...prev };
      for (const row of roster) {
        next[row.studentUserId] = {
          status: prev[row.studentUserId]?.status || "hadir",
          note: prev[row.studentUserId]?.note ?? "",
        };
      }
      return next;
    });
  }

  async function save() {
    if (!classId || changed.length === 0) return;
    setBusy(true);
    setError("");
    try {
      const result = await api<{ saved: number }>("/api/absensi/kelas", {
        method: "POST",
        headers: headers(),
        body: JSON.stringify({
          tanggal,
          classId: Number(classId),
          entries: changed.map((row) => ({
            studentUserId: row.studentUserId,
            status: draft[row.studentUserId].status,
            note: draft[row.studentUserId].note.trim(),
          })),
        }),
      });
      await load();
      setNotice(`Absensi ${result.saved} siswa tersimpan.`);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }

  const className = classes.find((c) => String(c.id) === classId);
  const items = rekap?.items ?? [];

  return (
    <Card className="absensi-card">
      <CardHeader>
        <CardTitle>Lembar kehadiran</CardTitle>
        <p className="muted">
          Pilih tanggal dan kelas, tandai kehadiran setiap siswa, lalu simpan
          sekali untuk seluruh kelas.
        </p>
      </CardHeader>
      <CardContent>
        <div className="absensi-toolbar">
          <div className="field">
            <Label htmlFor="abs-date">Tanggal</Label>
            <div className="absensi-date">
              <Input
                id="abs-date"
                type="date"
                value={tanggal}
                onChange={(e) => e.target.value && setTanggal(e.target.value)}
              />
              <Button
                type="button"
                variant="outline"
                disabled={tanggal === today()}
                onClick={() => setTanggal(today())}
              >
                <CalendarCheck /> Hari ini
              </Button>
            </div>
          </div>
          <div className="field">
            <Label htmlFor="abs-class">Kelas</Label>
            <select
              id="abs-class"
              value={classId}
              onChange={(e) => setClassId(e.target.value)}
            >
              <option value="">Semua kelas (rekap)</option>
              {classes.map((c) => (
                <option key={c.id} value={String(c.id)}>
                  {c.code} — {c.name}
                </option>
              ))}
            </select>
          </div>
        </div>

        {error && (
          <p role="alert" className="error-text">
            {error}
          </p>
        )}

        <p className="absensi-date-label">
          {formatDate(tanggal)}
          {className ? ` · ${className.name}` : " · semua kelas"}
        </p>
        <ul className="absensi-summary" aria-label="Ringkasan kehadiran">
          {statuses.map((s) => (
            <li key={s.id} data-status={s.id}>
              <s.icon size={16} aria-hidden="true" />
              <span>{s.label}</span>
              <strong>{counts[s.id] ?? 0}</strong>
            </li>
          ))}
          {classId && (
            <li data-status="belum">
              <Users size={16} aria-hidden="true" />
              <span>Belum dicatat</span>
              <strong>{unrecorded}</strong>
            </li>
          )}
        </ul>

        {classId ? (
          roster.length === 0 ? (
            <EmptyState icon={Users} compact title="Belum ada siswa di kelas ini">
              Tambahkan siswa ke kelas ini lewat menu Peserta Ujian, lalu kembali
              ke halaman ini untuk mencatat kehadiran.
            </EmptyState>
          ) : (
            <>
              <div className="table-scroll">
                <table className="student-table absensi-table">
                  <thead>
                    <tr>
                      <th className="absensi-no">No</th>
                      <th>Siswa</th>
                      <th>Kehadiran</th>
                      <th>Catatan</th>
                    </tr>
                  </thead>
                  <tbody>
                    {roster.map((row, index) => {
                      const current = draft[row.studentUserId];
                      return (
                        <tr key={row.studentUserId}>
                          <td className="absensi-no">{index + 1}</td>
                          <td>
                            <strong>{row.name}</strong>
                            <small>NIS {row.studentNumber}</small>
                          </td>
                          <td>
                            <div
                              className="absensi-seg"
                              role="radiogroup"
                              aria-label={`Kehadiran ${row.name}`}
                              data-button-group
                            >
                              {statuses.map((s) => (
                                <button
                                  key={s.id}
                                  type="button"
                                  role="radio"
                                  aria-checked={current?.status === s.id}
                                  data-status={s.id}
                                  onClick={() => setStatus(row.studentUserId, s.id)}
                                >
                                  <s.icon size={14} aria-hidden="true" />
                                  {s.label}
                                </button>
                              ))}
                            </div>
                          </td>
                          <td>
                            <Input
                              aria-label={`Catatan ${row.name}`}
                              value={current?.note ?? ""}
                              maxLength={200}
                              placeholder={
                                current?.status && current.status !== "hadir"
                                  ? "Alasan atau keterangan"
                                  : "Opsional"
                              }
                              onChange={(e) => setNote(row.studentUserId, e.target.value)}
                            />
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
              <div className="absensi-actions">
                <span className="muted small">
                  {notice ? (
                    <span className="success-text">{notice}</span>
                  ) : changed.length > 0 ? (
                    `${changed.length} perubahan belum disimpan`
                  ) : (
                    "Semua perubahan sudah tersimpan"
                  )}
                </span>
                <div className="button-row">
                  <Button type="button" variant="outline" onClick={markAllPresent}>
                    <CheckCheck /> Tandai semua hadir
                  </Button>
                  <Button
                    type="button"
                    disabled={busy || changed.length === 0}
                    onClick={() => void save()}
                  >
                    <Save /> {busy ? "Menyimpan…" : "Simpan absensi"}
                  </Button>
                </div>
              </div>
            </>
          )
        ) : items.length === 0 ? (
          <EmptyState icon={ClipboardCheck} compact title="Belum ada absensi pada tanggal ini">
            Pilih sebuah kelas di atas untuk mulai mencatat kehadiran siswa.
            Rekap seluruh kelas akan tampil di sini setelah ada yang dicatat.
          </EmptyState>
        ) : (
          <div className="table-scroll">
            <table className="student-table absensi-table">
              <thead>
                <tr>
                  <th>Siswa</th>
                  <th>Kehadiran</th>
                  <th>Catatan</th>
                </tr>
              </thead>
              <tbody>
                {items.map((x) => (
                  <tr key={x.id}>
                    <td>
                      <strong>{x.studentName || `Siswa #${x.studentUserId}`}</strong>
                      {x.studentNumber && <small>NIS {x.studentNumber}</small>}
                    </td>
                    <td>
                      <span className="absensi-pill" data-status={x.status}>
                        {x.status}
                      </span>
                    </td>
                    <td>{x.note || "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
