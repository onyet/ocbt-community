import { UserPlus } from "lucide-react";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { type Registrasi, headers } from "@/components/lms/types";
import { EmptyState } from "@/components/shared/empty-state";

export function RegistrasiPanel() {
  const [items, setItems] = useState<Registrasi[]>([]);
  const [error, setError] = useState("");
  const [open, setOpen] = useState<boolean | null>(null);
  const [saving, setSaving] = useState(false);
  useEffect(() => {
    void api<{ registrationEnabled?: boolean }>("/api/meta")
      .then((meta) => setOpen(meta.registrationEnabled !== false))
      .catch(() => setOpen(null));
  }, []);
  async function toggleOpen(enabled: boolean) {
    setSaving(true);
    setError("");
    try {
      await api("/api/admin/registration", {
        method: "PUT",
        headers: headers(),
        body: JSON.stringify({ enabled }),
      });
      setOpen(enabled);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSaving(false);
    }
  }
  const load = useCallback(() => {
    void api<Registrasi[]>("/api/admin/registrasi")
      .then(setItems)
      .catch((e) => setError((e as Error).message));
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  async function act(id: number, action: "approve" | "reject") {
    setError("");
    try {
      await api(`/api/admin/registrasi/${id}/${action}`, {
        method: "POST",
        headers: headers(),
      });
      await load();
    } catch (e) {
      setError((e as Error).message);
    }
  }

  return (
    <div className="registrasi-stack">
      <Card>
        <CardHeader>
          <CardTitle>Formulir registrasi di halaman login</CardTitle>
          <p className="muted">
            Atur apakah calon siswa melihat formulir pendaftaran di halaman
            login. Pengajuan yang sudah masuk tetap dapat diproses.
          </p>
        </CardHeader>
        <CardContent>
          <label className="switch-row" htmlFor="registration-open">
            <input
              id="registration-open"
              type="checkbox"
              role="switch"
              checked={open === true}
              disabled={open === null || saving}
              onChange={(e) => void toggleOpen(e.target.checked)}
            />
            <span>
              <strong>
                {open ? "Registrasi dibuka" : "Registrasi ditutup"}
              </strong>
              <small>
                {open
                  ? "Formulir tampil di halaman login dan pengajuan baru diterima."
                  : "Formulir disembunyikan dan pengajuan baru ditolak server."}
              </small>
            </span>
          </label>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>Registrasi calon siswa</CardTitle>
        </CardHeader>
        <CardContent>
          {error && (
            <p role="alert" className="error-text">
              {error}
            </p>
          )}
          {items.length === 0 ? (
            <EmptyState icon={UserPlus} compact title="Belum ada pengajuan registrasi">
            {open === false
              ? "Registrasi sedang ditutup, jadi tidak ada pengajuan baru yang masuk. Buka kembali dengan saklar di atas."
              : "Pengajuan dari calon siswa akan muncul di sini setelah mereka mengisi formulir di halaman login. Anda yang menyetujui atau menolaknya."}
          </EmptyState>
          ) : (
            <table className="student-table">
              <thead>
                <tr>
                  <th>NIS</th>
                  <th>Nama</th>
                  <th>Username</th>
                  <th>Status</th>
                  <th>Aksi</th>
                </tr>
              </thead>
              <tbody>
                {items.map((x) => (
                  <tr key={x.id}>
                    <td>{x.studentNumber}</td>
                    <td>{x.displayName}</td>
                    <td>{x.username}</td>
                    <td>{x.status}</td>
                    <td>
                      {x.status === "pending" && (
                        <>
                          <Button
                            variant="outline"
                            onClick={() => void act(x.id, "approve")}
                          >
                            Setujui
                          </Button>{" "}
                          <Button
                            variant="outline"
                            onClick={() => void act(x.id, "reject")}
                          >
                            Tolak
                          </Button>
                        </>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

export function PublicRegisterPanel() {
  const [form, setForm] = useState({
    studentNumber: "",
    displayName: "",
    username: "",
    password: "",
    classCode: "",
  });
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    try {
      await api("/api/register", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(form),
      });
      setDone(true);
    } catch (err) {
      setError((err as Error).message);
    }
  }

  if (done) {
    return (
      <Card>
        <CardContent>
          <p role="status">
            Registrasi terkirim. Menunggu verifikasi admin sekolah.
          </p>
        </CardContent>
      </Card>
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Registrasi calon siswa</CardTitle>
      </CardHeader>
      <CardContent>
        <form className="form-stack" onSubmit={(e) => void submit(e)}>
          <Label htmlFor="reg-nis">NIS</Label>
          <Input
            id="reg-nis"
            value={form.studentNumber}
            onChange={(e) =>
              setForm({ ...form, studentNumber: e.target.value })
            }
            required
          />
          <Label htmlFor="reg-name">Nama</Label>
          <Input
            id="reg-name"
            value={form.displayName}
            onChange={(e) => setForm({ ...form, displayName: e.target.value })}
            required
          />
          <Label htmlFor="reg-user">Username</Label>
          <Input
            id="reg-user"
            value={form.username}
            onChange={(e) => setForm({ ...form, username: e.target.value })}
            required
          />
          <Label htmlFor="reg-pass">Password</Label>
          <Input
            id="reg-pass"
            type="password"
            value={form.password}
            onChange={(e) => setForm({ ...form, password: e.target.value })}
            minLength={8}
            required
          />
          <Label htmlFor="reg-class">Kode kelas</Label>
          <Input
            id="reg-class"
            value={form.classCode}
            onChange={(e) => setForm({ ...form, classCode: e.target.value })}
          />
          {error && (
            <p role="alert" className="error-text">
              {error}
            </p>
          )}
          <Button>Kirim registrasi</Button>
        </form>
      </CardContent>
    </Card>
  );
}
