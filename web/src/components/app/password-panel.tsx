import { useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { csrf } from "@/lib/session";

export function PasswordPanel({ onChanged }: { onChanged: () => void }) {
  const [currentPassword, setCurrent] = useState("");
  const [newPassword, setNext] = useState("");
  const [error, setError] = useState("");
  async function save(e: FormEvent) {
    e.preventDefault();
    setError("");
    try {
      await api("/api/auth/password", {
        method: "PUT",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
        body: JSON.stringify({ currentPassword, newPassword }),
      });
      onChanged();
    } catch (e) {
      setError((e as Error).message);
    }
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle>Ubah password</CardTitle>
        <p className="muted">
          Setelah password berubah, seluruh sesi akun akan dikeluarkan.
        </p>
      </CardHeader>
      <CardContent>
        <form className="form-stack" onSubmit={save}>
          <Label htmlFor="current-password">Password saat ini</Label>
          <Input
            id="current-password"
            type="password"
            value={currentPassword}
            onChange={(e) => setCurrent(e.target.value)}
            required
          />
          <Label htmlFor="new-password">Password baru</Label>
          <Input
            id="new-password"
            type="password"
            value={newPassword}
            onChange={(e) => setNext(e.target.value)}
            minLength={10}
            required
          />
          {error && (
            <p role="alert" className="error-text">
              {error}
            </p>
          )}
          <Button>Simpan password</Button>
        </form>
      </CardContent>
    </Card>
  );
}
