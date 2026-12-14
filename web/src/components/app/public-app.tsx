import { clearRoute } from "@/lib/route";
import { useEffect, useState, type FormEvent } from "react";
import {
  CircleHelp,
  LoaderCircle,
  LockKeyhole,
  Server,
  ShieldCheck,
  Menu,
  Wifi,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { PublicRegisterPanel } from "@/components/lms/registrasi-panel";
import { api } from "@/lib/api";
import { csrf } from "@/lib/session";
import { Brand } from "@/components/app/brand";
import { type AppMeta, type AppSession } from "@/components/app/types";
import { AdminWorkspace } from "@/components/app/admin-workspace";
import { RoleWorkspace } from "@/components/app/role-workspace";

export function PublicApp({ meta }: { meta: AppMeta }) {
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [session, setSession] = useState<AppSession | null>(null);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  useEffect(() => {
    if (meta.configured)
      void api<AppSession>("/api/auth/me")
        .then(setSession)
        .catch(() => undefined);
  }, [meta.configured]);
  async function probe() {
    setBusy(true);
    setError("");
    try {
      const r = await api<{ message: string }>("/api/connectivity", {
        method: "POST",
        headers: { "X-OCBT-Probe": "1" },
      });
      setMessage(r.message);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function login(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      setSession(
        await api<AppSession>("/api/auth/login", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ username, password }),
        }),
      );
      setPassword("");
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function logout() {
    const csrf =
      document.cookie
        .split("; ")
        .find((v) => v.startsWith("ocbt_csrf="))
        ?.split("=")[1] ||
      session?.csrf ||
      "";
    await api("/api/auth/logout", {
      method: "POST",
      headers: { "X-CSRF-Token": decodeURIComponent(csrf) },
    });
    clearRoute();
    setSession(null);
  }
  if (!meta.configured)
    return (
      <main className="welcome-page">
        <Brand />
        <Card className="welcome-card">
          <CardHeader>
            <Badge variant="secondary" className="self-start">
              Setup diperlukan
            </Badge>
            <CardTitle>OCBT belum dikonfigurasi.</CardTitle>
            <p className="muted">
              Buka Control Center pada komputer server untuk membuat sekolah dan
              admin pertama.
            </p>
          </CardHeader>
          <CardContent>
            <div className="notice">
              <ShieldCheck size={19} />
              <span>Setup tidak tersedia melalui jaringan peserta.</span>
            </div>
          </CardContent>
        </Card>
      </main>
    );
  if (session?.user.role === "admin")
    return (
      <AdminWorkspace
        session={session}
        schoolName={meta.schoolName}
        onLogout={() => void logout()}
      />
    );
  if (session)
    return (
      <RoleWorkspace
        session={session}
        schoolName={meta.schoolName}
        onLogout={() => void logout()}
      />
    );
  return (
    <main className="welcome-page">
      <Brand />
      <Card className="welcome-card">
        <CardHeader>
          <Badge variant="secondary" className="self-start">
            <span className="status-dot" /> Server terhubung
          </Badge>
          {meta.logoPath ? (
            <img
              className="media-thumb"
              src="/api/public/school-logo"
              alt={meta.schoolName || "Logo sekolah"}
            />
          ) : null}
          <CardTitle className="welcome-title">
            Masuk ke {meta.schoolName}
          </CardTitle>
          <p className="muted">Gunakan akun yang dibuat pengelola OCBT.</p>
        </CardHeader>
        <CardContent className="form-stack">
          <form className="form-stack" onSubmit={login}>
            <div className="field">
              <Label htmlFor="app-username">Username</Label>
              <Input
                id="app-username"
                autoComplete="username"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                required
              />
            </div>
            <div className="field">
              <Label htmlFor="app-password">Password</Label>
              <Input
                id="app-password"
                type="password"
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
              />
            </div>
            <Button disabled={busy}>
              {busy ? <LoaderCircle className="spin" /> : <LockKeyhole />} Masuk
            </Button>
          </form>
          <div className="notice">
            <CircleHelp size={19} />
            <span>
              Menu dan fitur yang tersedia menyesuaikan peran akun Anda.
            </span>
          </div>
          <Button onClick={probe} disabled={busy}>
            {busy ? <LoaderCircle className="spin" /> : <Wifi />} Uji koneksi
            perangkat ini
          </Button>
          {message && (
            <p role="status" className="success-text">
              {message}
            </p>
          )}
          {error && (
            <p role="alert" className="error-text">
              {error}
            </p>
          )}
        </CardContent>
      </Card>
      {meta.registrationEnabled !== false && <PublicRegisterPanel />}
      <p className="muted small">
        OCBT Community · Dijalankan di jaringan lokal
      </p>
    </main>
  );
}
