import { useState } from "react";
import { ArrowDownToLine, ArrowRight, Check, CircleHelp, Copy, ExternalLink, Monitor, Network, RefreshCw, Terminal, Wifi } from "lucide-react";
import { QRCodeSVG } from "qrcode.react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import type { Address, LogEntry, Status } from "@/lib/api";

export function NetworkPanel({
  status,
  compact = false,
  notify,
}: {
  status: Status;
  compact?: boolean;
  notify: (message: string) => void;
}) {
  const [selected, setSelected] = useState("");
  const addresses = status.addresses.filter((a) => a.kind !== "link-local");
  const preferred =
    addresses.find((a) => a.listening && a.kind === "lan") ||
    addresses.find((a) => a.listening) ||
    addresses.find((a) => a.kind === "lan") ||
    addresses[0];
  const choice = addresses.find((a) => a.ip === selected) || preferred;
  const shown = compact
    ? addresses
        .filter((a) => a.kind === "lan" || a.kind === "loopback")
        .slice(0, 3)
    : addresses;
  const proof = status.state.proof;
  async function copy(a: Address) {
    try {
      await navigator.clipboard.writeText(a.url);
      notify("Alamat server disalin");
    } catch {
      notify(
        "Clipboard tidak tersedia. Pilih lalu salin alamat yang ditampilkan.",
      );
    }
  }
  return (
    <Card className="network-card">
      <CardHeader className="section-header">
        <div>
          <CardTitle>
            <Network size={18} /> Jaringan & akses
          </CardTitle>
          <p className="muted small">
            Bagikan alamat LAN ke perangkat dalam jaringan yang sama.
          </p>
        </div>
        <Badge variant="outline">
          {status.state.status === "running"
            ? "Listener aktif"
            : "Server berhenti"}
        </Badge>
      </CardHeader>
      <CardContent>
        <div className="network-content">
          <div className="address-list">
            {shown.length === 0 && (
              <p className="muted">Tidak ada alamat jaringan yang ditemukan. Pastikan komputer ini tersambung ke Wi-Fi atau kabel LAN, lalu muat ulang halaman. Tanpa jaringan, aplikasi hanya dapat dibuka dari komputer ini lewat 127.0.0.1.</p>
            )}
            {shown.map((a) => (
              <div
                key={`${a.interface}-${a.ip}`}
                className={`address-row ${choice?.ip === a.ip ? "selected" : ""}`}
              >
                <button
                  className="address-select"
                  onClick={() => setSelected(a.ip)}
                  aria-label={`Pilih alamat ${a.ip}`}
                >
                  <span className="address-icon">
                    {a.kind === "loopback" ? (
                      <Monitor size={20} />
                    ) : (
                      <Wifi size={20} />
                    )}
                  </span>
                  <span>
                    <span className="address-title">
                      {a.kind === "loopback"
                        ? "Komputer ini"
                        : a.kind === "lan"
                          ? "Jaringan lokal"
                          : a.kind === "virtual"
                            ? "Interface virtual / VPN"
                            : "Interface lainnya"}
                      <span className="interface-tag">{a.interface}</span>
                    </span>
                    <span className="address-url">{a.url}</span>
                  </span>
                </button>
                <span
                  className={`listener-dot ${a.listening ? "on" : ""}`}
                  title={
                    a.listening ? "Server mendengarkan" : "Tidak mendengarkan"
                  }
                />
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={`Salin alamat ${a.ip}`}
                  onClick={() => void copy(a)}
                >
                  <Copy size={15} />
                </Button>
              </div>
            ))}
            <div className="network-proof">
              <span className={`proof-icon ${proof?.remote ? "verified" : ""}`}>
                {proof?.remote ? <Check size={16} /> : <CircleHelp size={16} />}
              </span>
              <div>
                <strong>
                  {proof?.remote
                    ? "Akses perangkat lain terkonfirmasi"
                    : "Akses perangkat lain belum diuji"}
                </strong>
                <p>
                  {proof?.remote
                    ? `${proof.ip} · ${new Date(proof.time).toLocaleTimeString("id-ID")}`
                    : "Buka alamat LAN dari perangkat lain, lalu pilih “Uji koneksi”."}
                </p>
              </div>
            </div>
            {status.networkError && (
              <p role="alert" className="error-text">
                {status.networkError}
              </p>
            )}
          </div>
          <div className="qr-panel">
            {choice?.listening ? (
              <>
                <div className="qr-frame">
                  <QRCodeSVG
                    value={choice.url}
                    size={116}
                    fgColor="#183b39"
                    marginSize={0}
                  />
                </div>
                <strong>
                  {choice.kind === "loopback"
                    ? "Alamat komputer ini"
                    : "Pindai untuk membuka"}
                </strong>
                <p>
                  {choice.kind === "loopback"
                    ? "Pilih IP LAN untuk akses dari perangkat lain."
                    : "Gunakan kamera perangkat di jaringan yang sama."}
                </p>
                <span className="qr-ip">{choice.ip}</span>
              </>
            ) : (
              <>
                <div className="qr-placeholder">
                  <Network size={36} strokeWidth={1.2} />
                </div>
                <strong>Alamat belum aktif</strong>
                <p>Mulai server pada interface ini untuk membagikan kode QR.</p>
              </>
            )}
          </div>
        </div>
      </CardContent>
    </Card>
  );
}

/* SettingsPanel extracted to components/control/settings-panel.tsx */
export function LogsPanel({
  logs,
  compact = false,
  onExpand,
}: {
  logs: LogEntry[];
  compact?: boolean;
  onExpand?: () => void;
}) {
  const [filter, setFilter] = useState("all");
  const [query, setQuery] = useState("");
  const filtered = logs
    .filter(
      (l) =>
        (filter === "all" || l.level === filter) &&
        l.message.toLowerCase().includes(query.toLowerCase()),
    )
    .slice()
    .reverse();
  function download() {
    const blob = new Blob([filtered.map((l) => JSON.stringify(l)).join("\n")], {
      type: "text/plain",
    });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = "ocbt-runtime.log";
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  return (
    <Card className="log-card">
      <CardHeader className="section-header">
        <div>
          <CardTitle>
            <Terminal size={18} /> Log aktivitas
          </CardTitle>
          <p className="muted small">
            {compact
              ? "Aktivitas terbaru dari server Anda."
              : "Maksimal 200 aktivitas sesi ini. Arsip log tersimpan di direktori data."}
          </p>
        </div>
        {compact ? (
          <Button variant="ghost" onClick={onExpand}>
            Lihat semua <ArrowRight size={15} />
          </Button>
        ) : (
          <Button
            variant="outline"
            onClick={download}
            disabled={!filtered.length}
          >
            <ArrowDownToLine size={15} /> Unduh log
          </Button>
        )}
      </CardHeader>
      <CardContent>
        {!compact && (
          <div className="log-filters">
            <Input
              aria-label="Cari log"
              placeholder="Cari aktivitas…"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
            <select
              aria-label="Level log"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            >
              <option value="all">Semua level</option>
              <option>INFO</option>
              <option>WARN</option>
              <option>ERROR</option>
            </select>
          </div>
        )}
        <div className="log-table" role="log" aria-label="Aktivitas server">
          <div className="log-row log-heading">
            <span>WAKTU</span>
            <span>LEVEL</span>
            <span>AKTIVITAS</span>
          </div>
          {(compact ? filtered.slice(0, 4) : filtered).map((l) => (
            <div className="log-row" key={l.id}>
              <time dateTime={l.time}>
                {new Date(l.time).toLocaleTimeString("id-ID")}
              </time>
              <span>
                <span className={`log-level ${l.level.toLowerCase()}`}>
                  {l.level}
                </span>
              </span>
              <span>{l.message}</span>
            </div>
          ))}
          {!filtered.length && (
            <p className="empty-logs">
              {logs.length === 0
                ? "Belum ada aktivitas tercatat pada sesi ini. Log akan terisi saat server dijalankan, login terjadi, atau pengaturan diubah."
                : "Tidak ada log yang cocok dengan pencarian atau filter. Hapus kata kunci atau pilih semua level untuk melihat seluruh aktivitas sesi ini."}
            </p>
          )}
        </div>
      </CardContent>
    </Card>
  );
}
