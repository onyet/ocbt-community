import { useCallback, useEffect, useState, type FormEvent } from "react";
import { CircleHelp, Database, HardDrive, LoaderCircle, Settings2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { MigrationPanel } from "@/components/control/migration-panel";
import { api, APIError, formatBytes, type Status } from "@/lib/api";

type BackupHistoryItem = {
  name: string;
  sizeBytes: number;
  modTime: string;
};

export function SettingsPanel({
  status,
  connected,
  onSaved,
  notify,
}: {
  status: Status;
  connected: boolean;
  onSaved: () => Promise<void>;
  notify: (message: string) => void;
}) {
  const [host, setHost] = useState(status.state.config.host);
  const [port, setPort] = useState(String(status.state.config.port));
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [backupBusy, setBackupBusy] = useState(false);
  const [restoreBusy, setRestoreBusy] = useState(false);
  const [backupName, setBackupName] = useState("");
  const [restoreNotice, setRestoreNotice] = useState("");
  const [history, setHistory] = useState<BackupHistoryItem[]>([]);
  const locked =
    status.state.status === "running" || status.state.status === "stopping";
  const loadHistory = useCallback(() => {
    if (!connected) {
      setHistory([]);
      return;
    }
    void api<BackupHistoryItem[]>("/api/backup/history")
      .then(setHistory)
      .catch(() => setHistory([]));
  }, [connected]);
  useEffect(() => {
    loadHistory();
  }, [loadHistory]);
  async function save(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api("/api/config", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ host, port: Number(port) }),
      });
      await onSaved();
      notify("Pengaturan server disimpan");
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function createBackup() {
    setBackupBusy(true);
    setError("");
    setRestoreNotice("");
    try {
      const result = await api<{ name: string; path: string }>(
        "/api/backup",
        { method: "POST", signal: AbortSignal.timeout(120000) },
      );
      setBackupName(result.name);
      notify(`Cadangan dibuat: ${result.name}`);
      loadHistory();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBackupBusy(false);
    }
  }
  async function restoreBackup(file?: File) {
    if (!file) return;
    if (
      !window.confirm(
        "Pulihkan cadangan ini? Server aplikasi akan dihentikan dan data diganti; database dimuat ulang tanpa restart.",
      )
    ) {
      return;
    }
    setRestoreBusy(true);
    setError("");
    setRestoreNotice("");
    try {
      const send = (allowActive: boolean) => {
        const body = new FormData();
        body.append("file", file);
        if (allowActive) body.append("allowActive", "true");
        return api<{ needsRestart?: boolean; reloaded?: boolean; message?: string }>(
          "/api/restore",
          { method: "POST", body, signal: AbortSignal.timeout(180000) },
        );
      };
      let result;
      try {
        result = await send(false);
      } catch (e) {
        // The server refuses while students are mid-exam; let the operator decide.
        if (
          e instanceof APIError &&
          e.status === 409 &&
          /sedang mengerjakan ujian/.test(e.message) &&
          window.confirm(`${e.message}\n\nTetap pulihkan sekarang?`)
        ) {
          result = await send(true);
        } else {
          throw e;
        }
      }
      if (result.needsRestart) {
        setRestoreNotice(
          result.message ||
            "Pemulihan selesai. Restart proses OCBT agar database baru aktif penuh.",
        );
      } else {
        setRestoreNotice(result.message || "Pemulihan cadangan selesai.");
      }
      notify("Cadangan dipulihkan");
      await onSaved();
    } catch (e) {
      const message = (e as Error).message;
      setError(message);
      if (/database cadangan sudah aktif|media gagal|Restart proses/i.test(message)) {
        setRestoreNotice(message);
      }
    } finally {
      setRestoreBusy(false);
    }
  }
  return (
    <div className="settings-grid">
      <Card>
        <CardHeader>
          <CardTitle>
            <Settings2 size={18} /> Konfigurasi server
          </CardTitle>
          <p className="muted small">
            Perubahan digunakan saat server dimulai kembali.
          </p>
        </CardHeader>
        <CardContent>
          <form className="form-stack" onSubmit={save}>
            {locked && (
              <div className="notice">
                <CircleHelp size={18} />
                Hentikan server dari Ringkasan sebelum mengubah pengaturan.
              </div>
            )}
            <div className="field">
              <Label htmlFor="host">Alamat bind</Label>
              <Input
                id="host"
                list="bind-addresses"
                value={host}
                disabled={locked || busy}
                onChange={(e) => setHost(e.target.value)}
                required
              />
              <datalist id="bind-addresses">
                <option value="0.0.0.0" />
                <option value="127.0.0.1" />
                {status.addresses.map((a) => (
                  <option key={`${a.interface}-${a.ip}`} value={a.ip} />
                ))}
              </datalist>
              <p className="muted small">
                0.0.0.0 menerima koneksi di semua interface IPv4. 127.0.0.1
                hanya untuk komputer ini.
              </p>
            </div>
            <div className="field">
              <Label htmlFor="port">Port aplikasi</Label>
              <Input
                id="port"
                type="number"
                min={1024}
                max={65535}
                value={port}
                disabled={locked || busy}
                onChange={(e) => setPort(e.target.value)}
                required
              />
              <p className="muted small">
                Gunakan port 1024–65535 yang belum dipakai aplikasi lain.
              </p>
            </div>
            {error && (
              <p className="error-text" role="alert">
                {error}
              </p>
            )}
            <Button
              className="self-start"
              disabled={locked || busy || !connected}
            >
              {busy && <LoaderCircle className="spin" />}Simpan pengaturan
            </Button>
          </form>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>
            <Database size={18} /> Penyimpanan lokal
          </CardTitle>
        </CardHeader>
        <CardContent className="form-stack">
          <p className="muted">
            Konfigurasi tetap tersimpan setelah aplikasi ditutup. Direktori ini
            juga menyimpan log runtime.
          </p>
          <Label>Direktori data</Label>
          <code className="path-block">{status.dataDir}</code>
          <div className="info-row">
            <span>Database</span>
            <strong>SQLite · WAL</strong>
          </div>
          <div className="info-row">
            <span>Versi skema</span>
            <strong>{status.schemaVersion}</strong>
          </div>
          <div className="info-row">
            <span>Platform</span>
            <strong>{status.platform}</strong>
          </div>
          <div className="backup-actions">
            <Button
              type="button"
              disabled={!connected || backupBusy || restoreBusy}
              onClick={() => void createBackup()}
            >
              {backupBusy ? (
                <LoaderCircle className="spin" />
              ) : (
                <HardDrive size={15} />
              )}{" "}
              Buat cadangan
            </Button>
            {backupName && (
              <a
                className="backup-download"
                href={`/api/backup/download?name=${encodeURIComponent(backupName)}`}
              >
                Unduh {backupName}
              </a>
            )}
            <Label htmlFor="restore-file">Pulihkan cadangan</Label>
            <Input
              id="restore-file"
              type="file"
              accept=".zip,application/zip"
              disabled={!connected || backupBusy || restoreBusy}
              onChange={(e) => {
                void restoreBackup(e.target.files?.[0]);
                e.target.value = "";
              }}
            />
            {restoreBusy && (
              <p className="muted small">Memulihkan cadangan…</p>
            )}
            {restoreNotice && (
              <div className="notice" role="status">
                <CircleHelp size={18} />
                {restoreNotice}
              </div>
            )}
            <div className="backup-history">
              <Label>Histori cadangan</Label>
              {history.length === 0 ? (
                <p className="muted small">Belum ada cadangan. Tekan “Buat cadangan” untuk membuat arsip zip berisi database dan media; arsipnya disimpan di folder backups pada direktori data.</p>
              ) : (
                <ul className="plain-list">
                  {history.map((item) => (
                    <li key={item.name}>
                      <a
                        className="backup-download"
                        href={`/api/backup/download?name=${encodeURIComponent(item.name)}`}
                      >
                        {item.name}
                      </a>
                      <small className="muted">
                        {" "}
                        · {formatBytes(item.sizeBytes)} ·{" "}
                        {new Date(item.modTime).toLocaleString("id-ID")}
                      </small>
                    </li>
                  ))}
                </ul>
              )}
              <p className="muted small">
                Pemulihan tetap membutuhkan restart proses (bukan hot-reload DB).
              </p>
            </div>
          </div>
        </CardContent>
      </Card>
      <MigrationPanel connected={connected} notify={notify} />
    </div>
  );
}

