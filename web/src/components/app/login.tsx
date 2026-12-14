import { useState, type FormEvent } from "react";
import { ArrowRight, LoaderCircle, LockKeyhole } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { Brand } from "@/components/app/brand";

export function Login({
  onLogin,
  initialError,
}: {
  onLogin: () => void;
  initialError: string;
}) {
  const [token, setToken] = useState("");
  const [error, setError] = useState(initialError);
  const [busy, setBusy] = useState(false);
  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api("/api/session", {
        method: "POST",
        headers: { "X-Control-Token": token.trim() },
      });
      onLogin();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="welcome-page">
      <Brand />
      <Card className="welcome-card">
        <CardHeader>
          <div className="icon-tile">
            <LockKeyhole />
          </div>
          <CardTitle>Masuk ke Control Center</CardTitle>
          <p className="muted">
            Buka tautan yang ditampilkan saat menjalankan OCBT, atau masukkan
            token lokal dari terminal.
          </p>
        </CardHeader>
        <CardContent>
          <form onSubmit={submit} className="form-stack">
            <Label htmlFor="token">Token lokal</Label>
            <Input
              id="token"
              type="password"
              autoComplete="off"
              value={token}
              onChange={(e) => setToken(e.target.value)}
              required
            />
            {error && (
              <p role="alert" className="error-text">
                {error}
              </p>
            )}
            <Button disabled={busy || !token.trim()}>
              {busy ? <LoaderCircle className="spin" /> : <ArrowRight />} Buka
              dashboard
            </Button>
          </form>
        </CardContent>
      </Card>
      <p className="muted small">Hanya untuk pengelola komputer server.</p>
    </main>
  );
}
