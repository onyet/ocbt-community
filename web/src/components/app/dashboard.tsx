import { useCallback, useEffect, useState } from "react";
import {
  Activity,
  CheckCheck,
  ChevronRight,
  CircleHelp,
  Database,
  ExternalLink,
  HardDrive,
  LayoutDashboard,
  LoaderCircle,
  Monitor,
  Network,
  Play,
  RefreshCw,
  Server,
  Settings2,
  ShieldCheck,
  Square,
  Terminal,
  Wifi,
  X,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { ThemePicker } from "@/components/theme-picker";
import { SettingsPanel } from "@/components/control/settings-panel";
import { LogsPanel, NetworkPanel } from "@/components/control/network-logs";
import {
  api,
  APIError,
  formatBytes,
  type LogEntry,
  type Status,
} from "@/lib/api";
import { useHashRoute } from "@/lib/route";
import { Brand } from "@/components/app/brand";
import { SetupPanel } from "@/components/app/setup-panel";

export type Page = "overview" | "network" | "settings" | "logs";

const pages = ["overview", "network", "settings", "logs"] as const;

export const navigation = [
  { id: "overview", label: "Ringkasan", icon: LayoutDashboard },
  { id: "network", label: "Jaringan & akses", icon: Network },
  { id: "settings", label: "Pengaturan", icon: Settings2 },
  { id: "logs", label: "Log aktivitas", icon: Terminal },
] as const;

export function Dashboard({ onUnauthorized }: { onUnauthorized: () => void }) {
  const route = useHashRoute<Page>(pages, "overview");
  const page = route.page;
  const setPage = (next: Page) => route.go(next);
  const [status, setStatus] = useState<Status | null>(null);
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [connected, setConnected] = useState(false);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [toast, setToast] = useState("");
  const refresh = useCallback(async () => {
    try {
      const [s, l] = await Promise.all([
        api<Status>("/api/status"),
        api<LogEntry[]>("/api/logs"),
      ]);
      setStatus(s);
      setLogs(l);
      setConnected(true);
    } catch (e) {
      setConnected(false);
      if (e instanceof APIError && e.status === 401) onUnauthorized();
    }
  }, [onUnauthorized]);
  useEffect(() => {
    let disposed = false;
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      await refresh();
      if (!disposed) timer = setTimeout(poll, 2000);
    };
    void poll();
    return () => {
      disposed = true;
      clearTimeout(timer);
    };
  }, [refresh]);
  useEffect(() => {
    if (toast) {
      const t = setTimeout(() => setToast(""), 3500);
      return () => clearTimeout(t);
    }
  }, [toast]);
  async function action(name: string) {
    setBusy(name);
    setError("");
    try {
      await api(`/api/server/${name}`, { method: "POST" });
      await refresh();
    } catch (e) {
      setError((e as Error).message);
      await refresh();
    } finally {
      setBusy("");
    }
  }
  const running = status?.state.status === "running";
  const appURL =
    status?.addresses.find((a) => a.listening && a.kind === "loopback")?.url ||
    status?.addresses.find((a) => a.listening)?.url;
  const current = navigation.find((n) => n.id === page)!;
  return (
    <div className="app-shell">
      <aside className="sidebar">
        <Brand />
        <div className="workspace">
          <span className="workspace-icon">
            <Server size={18} />
          </span>
          <div>
            <strong>Server lokal</strong>
            <span>Ruang kendali Anda</span>
          </div>
          <span
            className={`status-dot ${running && connected ? "" : "is-off"}`}
          />
        </div>
        <p className="nav-label">WORKSPACE</p>
        <nav aria-label="Navigasi utama">
          {navigation.map((n) => (
            <button
              key={n.id}
              className={`nav-item ${page === n.id ? "active" : ""}`}
              aria-current={page === n.id ? "page" : undefined}
              onClick={() => setPage(n.id)}
            >
              <n.icon size={18} />
              {n.label}
              {page === n.id && (
                <ChevronRight size={14} className="nav-chevron" />
              )}
            </button>
          ))}
        </nav>
        <div className="sidebar-bottom">
          <div className="local-note">
            <ShieldCheck size={21} />
            <strong>
              Di server Anda.
              <br />
              Dalam kendali Anda.
            </strong>
            <p>Control Center tersedia secara lokal pada komputer ini.</p>
          </div>
          <div className="sidebar-version">
            <span className="status-dot" /> Community{" "}
            <span>{status?.version || "0.1.0-dev"}</span>
          </div>
          <ThemePicker />
        </div>
      </aside>
      <div className="main-shell">
        <header className="topbar">
          <div className="breadcrumb">
            <span>Workspace</span>
            <ChevronRight size={14} />
            <strong>{current.label}</strong>
          </div>
          <div className="topbar-right">
            <span
              className={`connection-label ${!connected ? "disconnected" : ""}`}
            >
              <span className={`status-dot ${connected ? "" : "is-off"}`} />
              {connected ? "Control Center terhubung" : "Menghubungkan…"}
            </span>
            <div className="operator-avatar" title="Pengelola lokal">
              <Monitor size={18} />
            </div>
          </div>
        </header>
        <main className="main-content">
          <div className="page-heading">
            <div>
              <p className="eyebrow">OCBT CONTROL CENTER</p>
              <h1>
                {page === "overview" ? "Semua siap dari sini." : current.label}
              </h1>
              <p className="muted">
                {page === "overview"
                  ? "Kelola server, bagikan akses, dan pantau aktivitas dalam satu tempat."
                  : page === "network"
                    ? "Temukan alamat server dan pastikan perangkat lain dapat terhubung."
                    : page === "settings"
                      ? "Atur alamat dan port untuk server aplikasi Anda."
                      : "Jejak aktivitas server pada sesi yang sedang berjalan."}
              </p>
            </div>
            <Badge variant="outline" className="foundation-badge">
              Fondasi · v0.1
            </Badge>
          </div>
          {error && (
            <div className="notice error-notice" role="alert">
              <CircleHelp size={19} />
              <span>{error}</span>
              <button aria-label="Tutup pesan" onClick={() => setError("")}>
                <X size={16} />
              </button>
            </div>
          )}
          {!connected && status && (
            <div className="notice error-notice" role="alert">
              <Wifi size={18} />
              Koneksi ke pengelola terputus. Data terakhir ditampilkan; kontrol
              dinonaktifkan.
            </div>
          )}
          {!status ? (
            <div className="loading-panel">
              <LoaderCircle className="spin" />
              <p>Membaca status server…</p>
              <Button variant="outline" onClick={() => void refresh()}>
                Coba lagi
              </Button>
            </div>
          ) : (
            <>
              {page === "overview" && (
                <>
                  <SetupPanel notify={setToast} />
                  <section className="server-banner">
                    <div className="server-banner-main">
                      <div className="server-illustration">
                        <Server size={38} strokeWidth={1.3} />
                        <span
                          className={`status-dot ${running ? "" : "is-off"}`}
                        />
                      </div>
                      <div>
                        <div className="banner-label">
                          SERVER APLIKASI{" "}
                          <span
                            className={`state-pill ${running ? "running" : ""}`}
                          >
                            <span
                              className={`status-dot ${running ? "" : "is-off"}`}
                            />
                            {running
                              ? "Berjalan"
                              : status.state.status === "error"
                                ? "Gagal dimulai"
                                : status.state.status === "stopping"
                                  ? "Menghentikan"
                                  : "Berhenti"}
                          </span>
                        </div>
                        <h2>
                          {running
                            ? "Server Anda sudah aktif."
                            : "Mulai server, buka akses."}
                        </h2>
                        <p>
                          {running
                            ? `Mendengarkan pada ${status.state.config.host}:${status.state.config.port}`
                            : "Aktifkan server agar perangkat di jaringan dapat terhubung."}
                        </p>
                      </div>
                    </div>
                    <div className="server-actions">
                      {running ? (
                        <>
                          <Button
                            className="banner-primary"
                            disabled={!!busy || !connected || !appURL}
                            onClick={() =>
                              window.open(
                                appURL,
                                "_blank",
                                "noopener,noreferrer",
                              )
                            }
                          >
                            Buka aplikasi <ExternalLink size={16} />
                          </Button>
                          <div className="secondary-actions">
                            <Button
                              variant="ghost"
                              disabled={!!busy || !connected}
                              onClick={() => void action("restart")}
                            >
                              <RefreshCw
                                size={14}
                                className={busy === "restart" ? "spin" : ""}
                              />{" "}
                              Restart
                            </Button>
                            <Button
                              variant="ghost"
                              disabled={!!busy || !connected}
                              onClick={() => void action("stop")}
                            >
                              <Square size={12} /> Stop
                            </Button>
                          </div>
                        </>
                      ) : (
                        <Button
                          className="banner-primary"
                          disabled={!!busy || !connected}
                          onClick={() => void action("start")}
                        >
                          {busy ? (
                            <LoaderCircle className="spin" />
                          ) : (
                            <Play size={16} />
                          )}{" "}
                          Start server
                        </Button>
                      )}
                    </div>
                  </section>
                  <div className="metric-grid">
                    <Metric
                      icon={Activity}
                      label="Waktu aktif"
                      value={
                        status.state.startedAt
                          ? uptime(status.state.startedAt, status.now)
                          : "Belum aktif"
                      }
                      note={
                        running
                          ? "Sejak server terakhir dimulai"
                          : "Mulai server untuk menjalankan aplikasi"
                      }
                    />
                    <Metric
                      icon={HardDrive}
                      label="Memori Go"
                      value={formatBytes(status.memoryBytes)}
                      note="Alokasi heap aplikasi saat ini"
                    />
                    <Metric
                      icon={Database}
                      label="Database lokal"
                      value={formatBytes(status.databaseBytes)}
                      note={`SQLite · Skema v${status.schemaVersion}`}
                    />
                  </div>
                  <NetworkPanel status={status} compact notify={setToast} />
                  <LogsPanel
                    logs={logs}
                    compact
                    onExpand={() => setPage("logs")}
                  />
                </>
              )}
              {page === "network" && (
                <NetworkPanel status={status} notify={setToast} />
              )}
              {page === "settings" && (
                <SettingsPanel
                  status={status}
                  connected={connected}
                  onSaved={refresh}
                  notify={setToast}
                />
              )}
              {page === "logs" && <LogsPanel logs={logs} />}
            </>
          )}
          <footer className="page-footer">
            <span>
              <ShieldCheck size={14} /> OCBT Community · Fondasi server lokal
            </span>
            <span>{status?.platform || "—"}</span>
          </footer>
        </main>
      </div>
      {toast && (
        <div className="toast" role="status">
          <CheckCheck size={18} />
          {toast}
        </div>
      )}
    </div>
  );
}

export function uptime(start: string, now: string) {
  const secs = Math.max(
    0,
    Math.floor((Date.parse(now) - Date.parse(start)) / 1000),
  );
  return secs < 60
    ? `${secs} detik`
    : secs < 3600
      ? `${Math.floor(secs / 60)} menit`
      : `${Math.floor(secs / 3600)} jam ${Math.floor((secs % 3600) / 60)} menit`;
}

export function Metric({
  icon: Icon,
  label,
  value,
  note,
}: {
  icon: typeof Activity;
  label: string;
  value: string;
  note: string;
}) {
  return (
    <Card className="metric">
      <CardContent>
        <div className="metric-label">
          {label}
          <Icon size={18} />
        </div>
        <strong>{value}</strong>
        <p>{note}</p>
      </CardContent>
    </Card>
  );
}
