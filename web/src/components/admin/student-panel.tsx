import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { ArrowDownToLine, Users } from "lucide-react";
import { EmptyState } from "@/components/shared/empty-state";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { csrf } from "@/lib/session";

type Master = {
  id: number;
  kind: string;
  code: string;
  name: string;
  active: boolean;
};
type Student = {
  id: number;
  userId?: number;
  studentNumber: string;
  username: string;
  displayName: string;
  active: boolean;
  classId?: number;
  className?: string;
  roomId?: number;
  roomName?: string;
  schoolSessionId?: number;
  religion: string;
  schoolSessionName?: string;
};

type StudentPage = {
  items: Student[];
  page: number;
  pageSize: number;
  total: number;
  pages: number;
};
function parseCSVLine(line: string) {
  const values: string[] = [];
  let value = "",
    quoted = false;
  for (let i = 0; i < line.length; i++) {
    const c = line[i];
    if (c === '"') {
      if (quoted && line[i + 1] === '"') {
        value += '"';
        i++;
      } else quoted = !quoted;
    } else if (c === "," && !quoted) {
      values.push(value.trim());
      value = "";
    } else value += c;
  }
  values.push(value.trim());
  return values;
}
export function StudentPanel() {
  const [showForm, setShowForm] = useState(false);
  const studentDialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (showForm) studentDialog.current?.showModal();
    else studentDialog.current?.close();
  }, [showForm]);
  const [items, setItems] = useState<Student[]>([]);
  const [classes, setClasses] = useState<Master[]>([]);
  const [rooms, setRooms] = useState<Master[]>([]);
  const [sessions, setSessions] = useState<Master[]>([]);
  const [religions, setReligions] = useState<Master[]>([]);
  const [query, setQuery] = useState("");
  const [classFilter, setClassFilter] = useState("");
  const [roomFilter, setRoomFilter] = useState("");
  const [sessionFilter, setSessionFilter] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [page, setPage] = useState(1);
  const [pages, setPages] = useState(0);
  const [total, setTotal] = useState(0);
  const [editing, setEditing] = useState<number | null>(null);
  const empty = {
    studentNumber: "",
    username: "",
    displayName: "",
    password: "",
    classId: "",
    roomId: "",
    schoolSessionId: "",
    religion: "",
  };
  const [form, setForm] = useState(empty);
  const [error, setError] = useState("");
  const [importRows, setImportRows] = useState<
    (typeof empty & { error?: string; imported?: boolean })[]
  >([]);
  const [importing, setImporting] = useState(false);
  const load = useCallback(
    () =>
      api<StudentPage>(
        `/api/admin/students?q=${encodeURIComponent(query)}&classId=${classFilter}&roomId=${roomFilter}&schoolSessionId=${sessionFilter}&active=${statusFilter}&page=${page}&pageSize=25`,
      )
        .then((r) => {
          setItems(r.items);
          setPages(r.pages);
          setTotal(r.total);
        })
        .catch((e) => setError(e.message)),
    [query, classFilter, roomFilter, sessionFilter, statusFilter, page],
  );
  useEffect(() => {
    void load();
  }, [load]);
  useEffect(() => {
    void Promise.all([
      api<Master[]>("/api/admin/masters/class"),
      api<Master[]>("/api/admin/masters/room"),
      api<Master[]>("/api/admin/masters/school-session"),
      api<Master[]>("/api/admin/masters/religion"),
    ]).then(([classItems, roomItems, sessionItems, religionItems]) => {
      setClasses(classItems);
      setRooms(roomItems);
      setSessions(sessionItems);
      setReligions(religionItems.filter((x) => x.active));
    });
  }, []);
  async function save(e: FormEvent) {
    e.preventDefault();
    setError("");
    try {
      if (editing) {
        await api(`/api/admin/students/${editing}`, {
          method: "PUT",
          headers: {
            "Content-Type": "application/json",
            "X-CSRF-Token": csrf(),
          },
          body: JSON.stringify({
            ...form,
            password: undefined,
            classId: form.classId ? Number(form.classId) : null,
            roomId: form.roomId ? Number(form.roomId) : null,
            schoolSessionId: form.schoolSessionId ? Number(form.schoolSessionId) : null,
          }),
        });
      } else {
        await api("/api/admin/students", {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "X-CSRF-Token": csrf(),
          },
          body: JSON.stringify({
            ...form,
            classId: form.classId ? Number(form.classId) : null,
            roomId: form.roomId ? Number(form.roomId) : null,
            schoolSessionId: form.schoolSessionId ? Number(form.schoolSessionId) : null,
          }),
        });
      }
      setForm(empty);
      setEditing(null);
      setShowForm(false);
      await load();
    } catch (e) {
      setError((e as Error).message);
    }
  }
  function edit(x: Student) {
    setShowForm(true);
    setEditing(x.id);
    setForm({
      studentNumber: x.studentNumber,
      username: x.username,
      displayName: x.displayName,
      password: "",
      classId: x.classId ? String(x.classId) : "",
      roomId: x.roomId ? String(x.roomId) : "",
      schoolSessionId: x.schoolSessionId ? String(x.schoolSessionId) : "",
      religion: x.religion || "",
    });
  }
  async function toggle(x: Student) {
    await api(`/api/admin/students/${x.id}/active`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
      body: JSON.stringify({ active: !x.active }),
    });
    await load();
  }
  async function resetStudentPassword(x: Student) {
    const password = window.prompt(`Password baru untuk ${x.displayName} (minimal 10 karakter):`);
    if (!password) return;
    try {
      await api(`/api/admin/accounts/${x.userId}/password`, { method: "PUT", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() }, body: JSON.stringify({ password }) });
      setError("");
    } catch (e) { setError((e as Error).message); }
  }
  async function exportCSV() {
    try {
      const base = `/api/admin/students?q=${encodeURIComponent(query)}&classId=${classFilter}&roomId=${roomFilter}&schoolSessionId=${sessionFilter}&active=${statusFilter}&pageSize=100`;
      const first = await api<StudentPage>(`${base}&page=1`);
      const all = [...first.items];
      for (let pageNumber = 2; pageNumber <= first.pages; pageNumber++) {
        const page = await api<StudentPage>(`${base}&page=${pageNumber}`);
        all.push(...page.items);
      }
      const quote = (value: string) => `"${value.replaceAll('"', '""')}"`;
      const lines = ["nis,nama,username,kelas,ruang,sesi,agama,status", ...all.map((x) => [x.studentNumber, x.displayName, x.username, x.className || "", x.roomName || "", x.schoolSessionName || "", x.religion || "", x.active ? "aktif" : "nonaktif"].map(quote).join(","))];
      const blob = new Blob(["\uFEFF" + lines.join("\n") + "\n"], { type: "text/csv;charset=utf-8" });
      const url = URL.createObjectURL(blob); const link = document.createElement("a"); link.href = url; link.download = `peserta-${new Date().toISOString().slice(0, 10)}.csv`; link.click(); URL.revokeObjectURL(url);
    } catch (e) { setError((e as Error).message); }
  }
  function chooseCSV(file?: File) {
    if (!file) return;
    void file.text().then((text) => {
      const lines = text
        .replace(/^\uFEFF/, "")
        .split(/\r?\n/)
        .filter(Boolean);
      const headers = parseCSVLine(lines.shift() || "").map((x) =>
        x.trim().toLowerCase(),
      );
      const pos = (x: string) => headers.indexOf(x);
      const rows = lines.map((line) => {
        const values = parseCSVLine(line);
        const classText = values[pos("kelas")] || "";
        const roomText = values[pos("ruang")] || "";
        const sessionText = values[pos("sesi")] || "";
        const cls = classes.find(
          (x) =>
            x.code.toLowerCase() === classText.toLowerCase() ||
            x.name.toLowerCase() === classText.toLowerCase(),
        );
        const room = rooms.find((x) => x.code.toLowerCase() === roomText.toLowerCase() || x.name.toLowerCase() === roomText.toLowerCase());
        const schoolSession = sessions.find((x) => x.code.toLowerCase() === sessionText.toLowerCase() || x.name.toLowerCase() === sessionText.toLowerCase());
        const row = {
          studentNumber: values[pos("nis")] || "",
          displayName: values[pos("nama")] || "",
          username: values[pos("username")] || "",
          password: values[pos("password")] || "",
          classId: cls ? String(cls.id) : "",
          roomId: room ? String(room.id) : "",
          schoolSessionId: schoolSession ? String(schoolSession.id) : "",
          religion: values[pos("agama")] || "",
        };
        let error = "";
        if (
          !row.studentNumber ||
          !row.displayName ||
          row.username.length < 3 ||
          row.password.length < 8
        )
          error = "Kolom wajib tidak valid";
        else if (classText && !cls) error = "Kelas tidak ditemukan";
        else if (roomText && !room) error = "Ruang tidak ditemukan";
        else if (sessionText && !schoolSession) error = "Sesi tidak ditemukan";
        return { ...row, error };
      });
      setImportRows(rows);
    });
  }
  async function chooseXLSX(file?: File) {
    if (!file) return;
    setError("");
    try {
      const body = new FormData();
      body.append("file", file);
      const rows = await api<
        {
          studentNumber: string;
          displayName: string;
          username: string;
          password: string;
          classId?: number | null;
          roomId?: number | null;
          schoolSessionId?: number | null;
          religion?: string;
          error?: string;
        }[]
      >("/api/admin/students/import/xlsx/preview", {
        method: "POST",
        headers: { "X-CSRF-Token": csrf() },
        body,
      });
      setImportRows(
        rows.map((row) => ({
          studentNumber: row.studentNumber || "",
          displayName: row.displayName || "",
          username: row.username || "",
          password: row.password || "",
          classId: row.classId ? String(row.classId) : "",
          roomId: row.roomId ? String(row.roomId) : "",
          schoolSessionId: row.schoolSessionId ? String(row.schoolSessionId) : "",
          religion: row.religion || "",
          error: row.error,
        })),
      );
    } catch (e) {
      setError((e as Error).message);
      setImportRows([]);
    }
  }
  async function runImport() {
    setImporting(true);
    const next = [...importRows];
    const valid = next
      .map((row, index) => ({ row, index }))
      .filter((x) => !x.row.error && !x.row.imported);
    setError("");
    for (let offset = 0; offset < valid.length; offset += 10) {
      const batch = valid.slice(offset, offset + 10);
      try {
        const result = await api<{
          imported: number;
          errors: { row: number; error: string }[];
        }>("/api/admin/students/import", {
          method: "POST",
          signal: AbortSignal.timeout(60000),
          headers: {
            "Content-Type": "application/json",
            "X-CSRF-Token": csrf(),
          },
          body: JSON.stringify({
            rows: batch.map((x) => ({
              ...x.row,
              classId: x.row.classId ? Number(x.row.classId) : null,
              roomId: x.row.roomId ? Number(x.row.roomId) : null,
              schoolSessionId: x.row.schoolSessionId ? Number(x.row.schoolSessionId) : null,
              error: undefined,
              imported: undefined,
            })),
          }),
        });
        for (const target of batch)
          next[target.index] = { ...next[target.index], imported: true };
        for (const issue of result.errors) {
          const target = batch[issue.row - 2];
          if (target)
            next[target.index] = {
              ...next[target.index],
              imported: false,
              error: issue.error,
            };
        }
        setImportRows([...next]);
      } catch (e) {
        // A lost response cannot tell us whether a row committed. Never retry it automatically.
        for (const target of batch)
          next[target.index] = {
            ...next[target.index],
            error:
              "Hasil belum terkonfirmasi. Periksa NIS/username di daftar peserta sebelum mengimpor ulang.",
          };
        setError(
          "Impor dihentikan: " +
            (e as Error).message +
            ". Baris yang sudah terkonfirmasi tetap tersimpan.",
        );
        break;
      }
    }
    setImportRows(next);
    setImporting(false);
    await load();
  }
  function downloadTemplate() {
    const blob = new Blob(
      [
        "nis,nama,username,password,kelas,ruang,sesi\n00123,Contoh Siswa,siswa001,ubah-password-ini,X-A,R-01,Sesi 1\n",
      ],
      { type: "text/csv;charset=utf-8" },
    );
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = "template-siswa-ocbt.csv";
    link.click();
    URL.revokeObjectURL(url);
  }
  const hasFilters = Boolean(query || classFilter || roomFilter || sessionFilter || statusFilter);
  function resetFilters() {
    setQuery("");
    setClassFilter("");
    setRoomFilter("");
    setSessionFilter("");
    setStatusFilter("");
    setPage(1);
  }
  return (
    <div className="student-stack">
      <div className="button-row" style={{ justifyContent: "flex-end" }}>
        <Button
          onClick={() => {
            setEditing(null);
            setForm(empty);
            setShowForm(!showForm);
          }}
        >
          {showForm ? "Tutup formulir" : "Tambah peserta"}
        </Button>
      </div>
      {!showForm && error && (
        <p role="alert" className="error-text">
          {error}
        </p>
      )}
      <div className="admin-grid">
        <dialog
          ref={studentDialog}
          className="student-dialog"
          aria-label={editing ? "Edit siswa" : "Tambah siswa"}
          onCancel={() => setShowForm(false)}
        >
          <Card>
            <CardHeader>
              <CardTitle>{editing ? "Edit siswa" : "Tambah siswa"}</CardTitle>
            </CardHeader>
            <CardContent>
              <form className="form-stack" onSubmit={save}>
                {(
                  [
                    ["studentNumber", "Nomor induk"],
                    ["displayName", "Nama lengkap"],
                    ["username", "Username"],
                  ] as const
                ).map(([key, label]) => (
                  <div className="field" key={key}>
                    <Label htmlFor={`student-${key}`}>{label}</Label>
                    <Input
                      id={`student-${key}`}
                      value={form[key]}
                      onChange={(e) =>
                        setForm({ ...form, [key]: e.target.value })
                      }
                      required
                    />
                  </div>
                ))}
                <div className="field">
                  <Label htmlFor="student-religion">Agama</Label>
                  <select
                    id="student-religion"
                    value={form.religion}
                    onChange={(e) =>
                      setForm({ ...form, religion: e.target.value })
                    }
                  >
                    <option value="">Pilih agama</option>
                    {religions.map((x) => (
                      <option key={x.id} value={x.name}>
                        {x.name}
                      </option>
                    ))}
                    {form.religion &&
                      !religions.some((x) => x.name === form.religion) && (
                        <option value={form.religion}>{form.religion}</option>
                      )}
                  </select>
                </div>
                {!editing && (
                  <div className="field">
                    <Label htmlFor="student-password">Password</Label>
                    <Input
                      id="student-password"
                      type="password"
                      value={form.password}
                      onChange={(e) =>
                        setForm({ ...form, password: e.target.value })
                      }
                      required
                    />
                  </div>
                )}
                <Label htmlFor="student-class">Kelas</Label>
                <select
                  id="student-class"
                  value={form.classId}
                  onChange={(e) =>
                    setForm({ ...form, classId: e.target.value })
                  }
                >
                  <option value="">Tanpa kelas</option>
                  {classes.map((x) => (
                    <option key={x.id} value={x.id}>
                      {x.name}
                    </option>
                  ))}
                </select>
                <Label htmlFor="student-room">Ruang</Label>
                <select id="student-room" value={form.roomId} onChange={(e) => setForm({ ...form, roomId: e.target.value })}>
                  <option value="">Tanpa ruang</option>
                  {rooms.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
                </select>
                <Label htmlFor="student-school-session">Sesi</Label>
                <select id="student-school-session" value={form.schoolSessionId} onChange={(e) => setForm({ ...form, schoolSessionId: e.target.value })}>
                  <option value="">Tanpa sesi</option>
                  {sessions.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
                </select>
                {error && (
                  <p role="alert" className="error-text">
                    {error}
                  </p>
                )}
                <div className="button-row">
                  <Button>
                    {editing ? "Simpan perubahan" : "Tambah siswa"}
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => {
                      setShowForm(false);
                      setEditing(null);
                      setForm(empty);
                    }}
                  >
                    Batal
                  </Button>
                </div>
              </form>
            </CardContent>
          </Card>
        </dialog>
        <Card>
          <CardHeader>
          <CardTitle>Daftar siswa · {total}</CardTitle>
            <Button variant="outline" onClick={() => void exportCSV()}>Ekspor CSV</Button>
            <Input
              aria-label="Cari siswa"
              placeholder="Cari nama, NIS, atau username"
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                setPage(1);
              }}
            />
            <div className="filter-row">
              <select
                aria-label="Filter kelas"
                value={classFilter}
                onChange={(e) => {
                  setClassFilter(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">Semua kelas</option>
                {classes.map((x) => (
                  <option key={x.id} value={x.id}>
                    {x.name}
                  </option>
                ))}
              </select>
              <select
                aria-label="Filter ruang"
                value={roomFilter}
                onChange={(e) => {
                  setRoomFilter(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">Semua ruang</option>
                {rooms.map((x) => (
                  <option key={x.id} value={x.id}>
                    {x.name}
                  </option>
                ))}
              </select>
              <select
                aria-label="Filter sesi"
                value={sessionFilter}
                onChange={(e) => {
                  setSessionFilter(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">Semua sesi</option>
                {sessions.map((x) => (
                  <option key={x.id} value={x.id}>
                    {x.name}
                  </option>
                ))}
              </select>
              <select
                aria-label="Filter status"
                value={statusFilter}
                onChange={(e) => {
                  setStatusFilter(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">Semua status</option>
                <option value="true">Aktif</option>
                <option value="false">Nonaktif</option>
              </select>
            </div>
          </CardHeader>
          <CardContent>
            {items.length === 0 ? (
              hasFilters ? (
                <EmptyState icon={Users} variant="filtered" title="Tidak ada peserta yang cocok"
                  action={<Button variant="outline" onClick={resetFilters}>Hapus semua filter</Button>}>
                  Tidak ada peserta untuk pencarian atau filter saat ini. Coba kata kunci lain atau hapus filter.
                </EmptyState>
              ) : (
                <EmptyState icon={Users} title="Belum ada peserta"
                  action={<Button onClick={() => { setEditing(null); setForm(empty); setShowForm(true); window.scrollTo({ top: 0, behavior: "smooth" }); }}>Daftarkan peserta pertama</Button>}>
                  Data peserta masih kosong. Tambahkan satu per satu, atau impor sekaligus dari berkas CSV/Excel pada bagian “Impor CSV / Excel siswa” di bawah. Buat data kelas, ruang, dan sesi lebih dulu di menu Data Master agar bisa dipilih.
                </EmptyState>
              )
            ) : (
            <div className="table-scroll">
              <table className="student-table">
                <thead>
                  <tr>
                    <th>NIS</th>
                    <th>Nama peserta</th>
                    <th>Username</th>
                    <th>Kelas</th>
                    <th>Ruang</th>
                    <th>Sesi</th>
                    <th>Agama</th>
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
                      <td>{x.className || "—"}</td>
                      <td>{x.roomName || "—"}</td>
                      <td>{x.schoolSessionName || "—"}</td>
                      <td>{x.religion || "—"}</td>
                      <td>
                        <Badge variant={x.active ? "default" : "secondary"}>
                          {x.active ? "Aktif" : "Nonaktif"}
                        </Badge>
                      </td>
                      <td>
                        <div className="button-row">
                          <Button variant="outline" onClick={() => edit(x)}>
                            Edit
                          </Button>
                          <Button
                            variant="outline"
                            type="button"
                            onClick={() => {
                              const input = document.createElement("input");
                              input.type = "file";
                              input.accept = "image/jpeg,image/png,image/webp";
                              input.onchange = () => {
                                const file = input.files?.[0];
                                if (!file) return;
                                const fd = new FormData();
                                fd.append("file", file);
                                void api(`/api/admin/students/${x.id}/photo`, {
                                  method: "POST",
                                  headers: { "X-CSRF-Token": csrf() },
                                  body: fd,
                                })
                                  .then(() => load())
                                  .catch((err) => setError((err as Error).message));
                              };
                              input.click();
                            }}
                          >
                            Foto
                          </Button>
                          <Button
                            variant="outline"
                            onClick={() => void toggle(x)}
                          >
                            {x.active ? "Nonaktifkan" : "Aktifkan"}
                          </Button>
                          <Button variant="outline" onClick={() => void resetStudentPassword(x)}>Reset password</Button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            )}
            {items.length > 0 && (
            <div className="pager">
              <Button
                variant="outline"
                disabled={page <= 1}
                onClick={() => setPage(page - 1)}
              >
                Sebelumnya
              </Button>
              <span>
                Halaman {page} dari {Math.max(pages, 1)}
              </span>
              <Button
                variant="outline"
                disabled={page >= pages}
                onClick={() => setPage(page + 1)}
              >
                Berikutnya
              </Button>
            </div>
            )}
          </CardContent>
        </Card>
      </div>
      <Card>
        <CardHeader>
          <CardTitle>Impor CSV / Excel siswa</CardTitle>
          <p className="muted">
            Header: nis,nama,username,password,kelas,ruang,sesi. Kelas, ruang,
            dan sesi dapat berupa kode atau nama. Excel memakai sheet pertama.
          </p>
          <Button
            variant="outline"
            className="self-start"
            onClick={downloadTemplate}
          >
            <ArrowDownToLine /> Unduh template CSV
          </Button>
        </CardHeader>
        <CardContent className="form-stack">
          <Input
            aria-label="Pilih CSV atau Excel siswa"
            type="file"
            accept=".csv,text/csv,.xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
            onChange={(e) => {
              const file = e.target.files?.[0];
              if (!file) return;
              if (file.name.toLowerCase().endsWith(".xlsx")) void chooseXLSX(file);
              else chooseCSV(file);
              e.target.value = "";
            }}
          />
          {importRows.length > 0 && (
            <>
              <p className="muted">
                Preview {importRows.length} baris ·{" "}
                {importRows.filter((x) => x.error).length} bermasalah
              </p>
              <div className="import-preview">
                {importRows.slice(0, 50).map((x, i) => (
                  <div key={i} className={x.error ? "import-error" : ""}>
                    <span>
                      {i + 1}. {x.studentNumber} · {x.displayName}
                    </span>
                    <strong>
                      {x.error ||
                        (x.imported ? "Berhasil diimpor" : "Siap diimpor")}
                    </strong>
                  </div>
                ))}
              </div>
              <Button
                disabled={
                  importing || !importRows.some((x) => !x.error && !x.imported)
                }
                onClick={() => void runImport()}
              >
                {importing ? "Mengimpor…" : "Impor baris valid"}
              </Button>
            </>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
