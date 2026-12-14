import { EmptyState } from "@/components/shared/empty-state";
import { useState, type FormEvent } from "react";
import { CircleHelp, Database, LoaderCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";

type DryRunReport = {
  students: number;
  staff: number;
  masters: number;
  banks: number;
  questions: number;
  mediaFiles: number;
  exams: number;
  attempts: number;
  scores: number;
  warnings?: string[];
  errors?: string[];
};

type ApplyPayload = {
  backup?: { name?: string };
  apply?: {
    imported: number;
    skipped: number;
    errors: number;
    details?: string[];
    warnings?: string[];
  };
};

export function MigrationPanel({
  connected,
  notify,
}: {
  connected: boolean;
  notify: (message: string) => void;
}) {
  const [file, setFile] = useState<File | null>(null);
  const [report, setReport] = useState<DryRunReport | null>(null);
  const [applyResult, setApplyResult] = useState<ApplyPayload | null>(null);
  const [backupReady, setBackupReady] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function dryRun(e: FormEvent) {
    e.preventDefault();
    if (!file) {
      setError("Pilih berkas SQL dump terlebih dahulu");
      return;
    }
    setBusy(true);
    setError("");
    setApplyResult(null);
    try {
      const body = new FormData();
      body.append("file", file);
      const next = await api<DryRunReport>("/api/migrator/dry-run", {
        method: "POST",
        body,
      });
      setReport(next);
      notify("Dry-run migrasi selesai");
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function ensureBackup() {
    setBusy(true);
    setError("");
    try {
      const bak = await api<{ name: string }>("/api/backup", { method: "POST" });
      setBackupReady(true);
      notify(`Cadangan dibuat: ${bak.name}`);
    } catch (err) {
      setError((err as Error).message);
      setBackupReady(false);
    } finally {
      setBusy(false);
    }
  }

  async function apply() {
    if (!file || !backupReady) return;
    setBusy(true);
    setError("");
    try {
      const body = new FormData();
      body.append("file", file);
      const result = await api<ApplyPayload>("/api/migrator/apply", {
        method: "POST",
        body,
      });
      setApplyResult(result);
      notify("Apply migrasi selesai; server aplikasi dihentikan");
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <Database size={18} /> Migrasi dari sistem lama
        </CardTitle>
        <p className="muted">
          Unggah dump SQL → dry-run → cadangan → apply. Apply menghentikan server
          aplikasi; mulai ulang setelah rekonsiliasi.
        </p>
      </CardHeader>
      <CardContent>
        <form className="form-stack" onSubmit={(e) => void dryRun(e)}>
          <Label htmlFor="migrator-sql">Berkas dump SQL</Label>
          <Input
            id="migrator-sql"
            type="file"
            accept=".sql,text/plain"
            disabled={!connected || busy}
            onChange={(e) => {
              setFile(e.target.files?.[0] || null);
              setReport(null);
              setApplyResult(null);
              setBackupReady(false);
            }}
          />
          <div className="button-row">
            <Button type="submit" disabled={!connected || busy || !file}>
              {busy ? <LoaderCircle className="spin" /> : null} Dry-run
            </Button>
            <Button
              type="button"
              variant="outline"
              disabled={!connected || busy || !report}
              onClick={() => void ensureBackup()}
            >
              Buat cadangan (wajib)
            </Button>
            <Button
              type="button"
              disabled={!connected || busy || !report || !backupReady || !file}
              onClick={() => void apply()}
            >
              Apply migrasi
            </Button>
          </div>
        </form>
        {error && (
          <p role="alert" className="error-text">
            {error}
          </p>
        )}
        {!report && !error && (
          <EmptyState icon={CircleHelp} compact title="Belum ada laporan dry-run">
            Pilih berkas dump SQL data lama lalu jalankan dry-run. Dry-run hanya membaca dan menampilkan ringkasan; tidak ada data yang diubah sampai Anda menekan Apply.
          </EmptyState>
        )}
        {report && (
          <div className="info-grid">
            <div className="info-row">
              <span>Siswa</span>
              <strong>{report.students}</strong>
            </div>
            <div className="info-row">
              <span>Staf</span>
              <strong>{report.staff}</strong>
            </div>
            <div className="info-row">
              <span>Master</span>
              <strong>{report.masters}</strong>
            </div>
            <div className="info-row">
              <span>Bank / soal</span>
              <strong>
                {report.banks} / {report.questions}
              </strong>
            </div>
            <div className="info-row">
              <span>Media / jadwal</span>
              <strong>
                {report.mediaFiles} / {report.exams}
              </strong>
            </div>
            <div className="info-row">
              <span>Attempt / skor</span>
              <strong>
                {report.attempts} / {report.scores}
              </strong>
            </div>
            {(report.warnings?.length || 0) > 0 && (
              <p className="muted small">
                Peringatan: {report.warnings?.slice(0, 5).join("; ")}
                {(report.warnings?.length || 0) > 5 ? "…" : ""}
              </p>
            )}
            {(report.errors?.length || 0) > 0 && (
              <p className="error-text">
                Kesalahan: {report.errors?.join("; ")}
              </p>
            )}
            {backupReady ? (
              <p role="status" className="notice">
                Cadangan siap — tombol Apply tersedia.
              </p>
            ) : (
              <p className="muted small">
                Buat cadangan berhasil sebelum Apply muncul aktif.
              </p>
            )}
          </div>
        )}
        {applyResult?.apply && (
          <div className="notice" role="status">
            Apply: impor {applyResult.apply.imported}, lewati{" "}
            {applyResult.apply.skipped}, error {applyResult.apply.errors}
            {applyResult.backup?.name
              ? ` · cadangan ${applyResult.backup.name}`
              : ""}
          </div>
        )}
      </CardContent>
    </Card>
  );
}
