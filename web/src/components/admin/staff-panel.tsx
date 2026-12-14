import { UserCog } from "lucide-react";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { csrf } from "@/lib/session";
import { EmptyState } from "@/components/shared/empty-state";

type Master = { id: number; kind: string; code: string; name: string; active: boolean };

type Staff = {
  id: number;
  username: string;
  displayName: string;
  role: string;
  active: boolean;
  staffNumber: string; gender: string; birthPlace: string; birthDate: string; phone: string; email: string; address: string;
};

export function StaffPanel() {
  const [items, setItems] = useState<Staff[]>([]);
  const [rooms, setRooms] = useState<Master[]>([]);
  const [sessions, setSessions] = useState<Master[]>([]);
  const [roomIDs, setRoomIDs] = useState<number[]>([]);
  const [sessionIDs, setSessionIDs] = useState<number[]>([]);
  const [editingID, setEditingID] = useState<number | null>(null);
  const [form, setForm] = useState({
    username: "",
    displayName: "",
    role: "teacher",
    password: "",
    staffNumber: "", gender: "", birthPlace: "", birthDate: "", phone: "", email: "", address: "",
  });
  const [reset, setReset] = useState<Record<number, string>>({});
  const [error, setError] = useState("");
  const load = useCallback(
    () =>
      api<Staff[]>("/api/admin/staff")
        .then(setItems)
        .catch((e) => setError(e.message)),
    [],
  );
  useEffect(() => {
    void load();
  }, [load]);
  useEffect(() => { void api<Master[]>("/api/admin/masters/room").then(setRooms).catch((e) => setError(e.message)); }, []);
  useEffect(() => { void api<Master[]>("/api/admin/masters/school-session").then(setSessions).catch((e) => setError(e.message)); }, []);
  async function save(e: FormEvent) {
    e.preventDefault();
    setError("");
    try {
      await api(editingID ? `/api/admin/staff/${editingID}` : "/api/admin/staff", {
        method: editingID ? "PUT" : "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
        body: JSON.stringify(form),
      });
      if (editingID && (form.role === "proctor" || form.role === "supervisor")) {
        await api(`/api/admin/staff/${editingID}/rooms`, { method: "PUT", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() }, body: JSON.stringify({ roomIds: roomIDs }) });
        await api(`/api/admin/staff/${editingID}/sessions`, { method: "PUT", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() }, body: JSON.stringify({ sessionIds: sessionIDs }) });
      }
      setEditingID(null);
      setRoomIDs([]); setSessionIDs([]);
      setForm({ username: "", displayName: "", role: "teacher", password: "", staffNumber: "", gender: "", birthPlace: "", birthDate: "", phone: "", email: "", address: "" });
      await load();
    } catch (e) {
      setError((e as Error).message);
    }
  }
  async function active(x: Staff) {
    try {
      await api(`/api/admin/accounts/${x.id}/active`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
        body: JSON.stringify({ active: !x.active }),
      });
      await load();
    } catch (e) {
      setError((e as Error).message);
    }
  }
  async function resetPassword(x: Staff) {
    try {
      await api(`/api/admin/accounts/${x.id}/password`, {
        method: "PUT",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
        body: JSON.stringify({ password: reset[x.id] || "" }),
      });
      setReset({ ...reset, [x.id]: "" });
      setError("");
    } catch (e) {
      setError((e as Error).message);
    }
  }
  const roleName = (r: string) =>
    ({ teacher: "Guru", proctor: "Proktor", supervisor: "Pengawas" })[r] || r;
  return (
    <div className="admin-grid">
      <Card>
        <CardHeader>
          <CardTitle>{editingID ? "Edit akun petugas" : "Tambah akun petugas"}</CardTitle>
        </CardHeader>
        <CardContent>
          <form className="form-stack" onSubmit={save}>
            <Label htmlFor="staff-role">Peran</Label>
            <select
              id="staff-role"
              value={form.role}
              onChange={(e) => setForm({ ...form, role: e.target.value })}
            >
              <option value="teacher">Guru</option>
              <option value="proctor">Proktor</option>
              <option value="supervisor">Pengawas</option>
            </select>
            {(
              [
                ["displayName", "Nama lengkap"],
                ["username", "Username"],
                ...(!editingID ? [["password", "Password awal"] as const] : []),
              ] as const
            ).map(([key, label]) => (
              <div className="field" key={key}>
                <Label htmlFor={`staff-${key}`}>{label}</Label>
                <Input
                  id={`staff-${key}`}
                  type={key === "password" ? "password" : "text"}
                  value={form[key]}
                  onChange={(e) => setForm({ ...form, [key]: e.target.value })}
                  required={key !== "password" || !editingID}
                />
              </div>
            ))}
            {([["staffNumber","NIP"],["birthPlace","Tempat lahir"],["birthDate","Tanggal lahir"],["phone","Telepon"],["email","Email"],["address","Alamat"]] as const).map(([key,label]) => <div className="field" key={key}><Label htmlFor={`staff-${key}`}>{label}</Label><Input id={`staff-${key}`} type={key === "birthDate" ? "date" : key === "email" ? "email" : "text"} value={form[key]} onChange={(e) => setForm({...form,[key]:e.target.value})} /></div>)}
            <div className="field"><Label htmlFor="staff-gender">Jenis kelamin</Label><select id="staff-gender" value={form.gender} onChange={(e) => setForm({...form,gender:e.target.value})}><option value="">Belum diisi</option><option value="Laki-Laki">Laki-laki</option><option value="Perempuan">Perempuan</option></select></div>
            {editingID && (form.role === "proctor" || form.role === "supervisor") && <fieldset className="field"><legend>Ruang tugas</legend>{rooms.map((room) => <label key={room.id} className="check-row"><input type="checkbox" checked={roomIDs.includes(room.id)} onChange={(e) => setRoomIDs(e.target.checked ? [...roomIDs, room.id] : roomIDs.filter((id) => id !== room.id))} />{room.name}</label>)}{!rooms.length && <span className="muted">Belum ada ruang aktif.</span>}</fieldset>}
            {editingID && (form.role === "proctor" || form.role === "supervisor") && <fieldset className="field"><legend>Sesi tugas</legend>{sessions.map((item) => <label key={item.id} className="check-row"><input type="checkbox" checked={sessionIDs.includes(item.id)} onChange={(e) => setSessionIDs(e.target.checked ? [...sessionIDs, item.id] : sessionIDs.filter((id) => id !== item.id))} />{item.name}</label>)}{!sessions.length && <span className="muted">Belum ada sesi aktif.</span>}</fieldset>}
            {error && (
              <p role="alert" className="error-text">
                {error}
              </p>
            )}
            <div className="button-row"><Button>{editingID ? "Simpan perubahan" : "Tambah akun"}</Button>{editingID && <Button type="button" variant="outline" onClick={() => { setEditingID(null); setRoomIDs([]); setSessionIDs([]); setForm({ username: "", displayName: "", role: "teacher", password: "", staffNumber: "", gender: "", birthPlace: "", birthDate: "", phone: "", email: "", address: "" }); }}>Batal</Button>}</div>
          </form>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>Akun guru dan petugas</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="data-list">
            {items.map((x) => (
              <div className="staff-row" key={x.id}>
                <div className="data-row">
                  <div>
                    <strong>{x.displayName}</strong>
                    <span>
                      {roleName(x.role)} · {x.username}
                    </span>
                  </div>
                  <Button variant="outline" onClick={() => { setEditingID(x.id); setForm({ username: x.username, displayName: x.displayName, role: x.role, password: "", staffNumber:x.staffNumber, gender:x.gender, birthPlace:x.birthPlace, birthDate:x.birthDate, phone:x.phone, email:x.email, address:x.address }); setError(""); setRoomIDs([]); setSessionIDs([]); if (x.role === "proctor" || x.role === "supervisor") { void api<{roomIds:number[]}>(`/api/admin/staff/${x.id}/rooms`).then((r) => setRoomIDs(r.roomIds)).catch((e) => setError(e.message)); void api<{sessionIds:number[]}>(`/api/admin/staff/${x.id}/sessions`).then((r) => setSessionIDs(r.sessionIds)).catch((e) => setError(e.message)); } }}>Edit</Button>
                  <Button variant="outline" onClick={() => void active(x)}>
                    {x.active ? "Nonaktifkan" : "Aktifkan"}
                  </Button>
                </div>
                <div className="reset-row">
                  <Input
                    aria-label={`Password baru ${x.displayName}`}
                    type="password"
                    placeholder="Password baru"
                    value={reset[x.id] || ""}
                    onChange={(e) =>
                      setReset({ ...reset, [x.id]: e.target.value })
                    }
                  />
                  <Button
                    variant="outline"
                    disabled={(reset[x.id] || "").length < 10}
                    onClick={() => void resetPassword(x)}
                  >
                    Reset password
                  </Button>
                </div>
              </div>
            ))}
            {!items.length && <EmptyState icon={UserCog} compact title="Belum ada akun petugas">Tambahkan guru, proktor, atau pengawas lewat formulir di atas. Admin hanya dibuat saat setup awal.</EmptyState>}
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
