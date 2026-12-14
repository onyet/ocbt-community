import { useEffect, useState, type FormEvent } from "react";
import {
  CheckCheck,
  GraduationCap,
  LoaderCircle,
  ShieldCheck,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";

export function SetupPanel({ notify }: { notify: (message: string) => void }) {
  const [setup, setSetup] = useState<{
    configured: boolean;
    schoolName?: string;
    timezone?: string;
  } | null>(null);
  const [form, setForm] = useState({
    schoolName: "",
    timezone: "Asia/Jakarta",
    adminName: "",
    username: "admin",
    password: "",
  });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    void api<{ configured: boolean; schoolName?: string; timezone?: string }>(
      "/api/setup",
    ).then(setSetup);
  }, []);
  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api("/api/setup", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(form),
      });
      setSetup({
        configured: true,
        schoolName: form.schoolName,
        timezone: form.timezone,
      });
      setForm((v) => ({ ...v, password: "" }));
      notify("Setup sekolah dan admin selesai");
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  if (!setup) return null;
  if (setup.configured)
    return (
      <div className="setup-complete">
        <CheckCheck size={17} />
        <span>
          <strong>{setup.schoolName}</strong> sudah dikonfigurasi ·{" "}
          {setup.timezone}
        </span>
      </div>
    );
  return (
    <Card className="setup-card">
      <CardHeader>
        <Badge variant="secondary" className="self-start">
          LANGKAH PERTAMA
        </Badge>
        <CardTitle>
          <GraduationCap size={20} /> Siapkan sekolah dan admin
        </CardTitle>
        <p className="muted">
          Setup hanya tersedia di Control Center lokal dan hanya dapat
          diselesaikan sekali.
        </p>
      </CardHeader>
      <CardContent>
        <form className="setup-form" onSubmit={submit}>
          <div className="field">
            <Label htmlFor="school-name">Nama sekolah</Label>
            <Input
              id="school-name"
              value={form.schoolName}
              onChange={(e) => setForm({ ...form, schoolName: e.target.value })}
              minLength={2}
              maxLength={160}
              required
            />
          </div>
          <div className="field">
            <Label htmlFor="timezone">Zona waktu</Label>
            <Input
              id="timezone"
              value={form.timezone}
              onChange={(e) => setForm({ ...form, timezone: e.target.value })}
              required
            />
          </div>
          <div className="field">
            <Label htmlFor="admin-name">Nama admin</Label>
            <Input
              id="admin-name"
              value={form.adminName}
              onChange={(e) => setForm({ ...form, adminName: e.target.value })}
              required
            />
          </div>
          <div className="field">
            <Label htmlFor="admin-username">Username admin</Label>
            <Input
              id="admin-username"
              autoComplete="username"
              value={form.username}
              onChange={(e) => setForm({ ...form, username: e.target.value })}
              minLength={3}
              maxLength={64}
              required
            />
          </div>
          <div className="field">
            <Label htmlFor="admin-password">Password admin</Label>
            <Input
              id="admin-password"
              type="password"
              autoComplete="new-password"
              value={form.password}
              onChange={(e) => setForm({ ...form, password: e.target.value })}
              minLength={10}
              maxLength={128}
              required
            />
            <p className="muted small">Minimal 10 karakter.</p>
          </div>
          {error && (
            <p className="error-text" role="alert">
              {error}
            </p>
          )}
          <Button disabled={busy}>
            {busy ? <LoaderCircle className="spin" /> : <ShieldCheck />}
            Selesaikan setup
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}
