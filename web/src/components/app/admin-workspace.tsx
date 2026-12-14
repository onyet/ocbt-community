import { EmptyState } from "@/components/shared/empty-state";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import {
  Activity,
  CheckCheck,
  ChevronRight,
  Database,
  FileText,
  GraduationCap,
  LayoutDashboard,
  LockKeyhole,
  Printer,
  Settings2,
  ShieldCheck,
  Users,
  BookOpen,
  CalendarDays,
  ChevronDown,
  Layers3,
  LogOut,
  Menu,
  Megaphone,
  Plus,
  CalendarClock,
  ClipboardCheck,
  ImageIcon,
  Library,
  NotebookPen,
  UserPlus,
  BarChart3,
} from "lucide-react";
import { useHashRoute } from "@/lib/route";
import { masterKindIcons } from "@/components/app/master-icons";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ThemePicker } from "@/components/theme-picker";
import { ExamPanel } from "@/components/exam/exam-panel";
import { PrintPanel } from "@/components/print/print-panel";
import { StudentPanel } from "@/components/admin/student-panel";
import { StaffPanel } from "@/components/admin/staff-panel";
import {
  AnnouncementPanel,
  EssayGradingPanel,
  ResultReportPanel,
} from "@/components/admin/grading-reports";
import {
  ParticipantStatusPanel,
  SchoolDashboardPanel,
  SchoolProfilePanel,
} from "@/components/admin/school-workspace";
import { AbsensiPanel } from "@/components/lms/absensi-panel";
import { BannerPanel } from "@/components/lms/banner-panel";
import { MateriTugasPanel } from "@/components/lms/lms-panel";
import { RegistrasiPanel } from "@/components/lms/registrasi-panel";
import { FormDialog } from "@/components/shared/form-dialog";
import { api, type Status } from "@/lib/api";
import { csrf } from "@/lib/session";
import { MasterImportDialog } from "@/components/admin/master-import";
import { Brand } from "@/components/app/brand";
import {
  type AppSession,
  type Master,
  masterKinds,
} from "@/components/app/types";
import { PasswordPanel } from "@/components/app/password-panel";
import { Dashboard } from "@/components/app/dashboard";

const adminPages = [
  "dashboard",
  "announcements",
  "master",
  "students",
  "staff",
  "exams",
  "schedule",
  "participants",
  "grading",
  "reports",
  "print",
  "lms",
  "absensi",
  "registrasi",
  "banners",
  "school",
  "security",
] as const;
type AdminPage = (typeof adminPages)[number];

export function AdminWorkspace({
  session,
  schoolName,
  onLogout,
}: {
  session: AppSession;
  schoolName?: string;
  onLogout: () => void;
}) {
  const route = useHashRoute<AdminPage>(adminPages, "dashboard");
  const page = route.page;
  const kind = masterKinds.some((k) => k[0] === route.sub) ? route.sub : "class";
  const setPage = (next: AdminPage) =>
    route.go(next, next === "master" ? kind : undefined);
  const setKind = (next: string) => route.go("master", next);
  const [masterOpen, setMasterOpen] = useState(false);
  const [masterImportOpen, setMasterImportOpen] = useState(false);
  const [editingMaster, setEditingMaster] = useState<Master | null>(null);
  const [menuOpen, setMenuOpen] = useState(false);
  const [currentSchool, setCurrentSchool] = useState(schoolName);
  const [masters, setMasters] = useState<Master[]>([]);
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [parentId, setParentId] = useState("");
  const [levels, setLevels] = useState<Master[]>([]);
  const [error, setError] = useState("");
  const loadMasters = useCallback(
    () =>
      api<Master[]>(`/api/admin/masters/${kind}?archived=1`)
        .then(setMasters)
        .catch((e) => setError(e.message)),
    [kind],
  );
  useEffect(() => {
    void loadMasters();
  }, [loadMasters]);
  useEffect(() => {
    if (kind !== "class") {
      setLevels([]);
      return;
    }
    void api<Master[]>("/api/admin/masters/level?archived=1")
      .then(setLevels)
      .catch(() => setLevels([]));
  }, [kind]);
  async function saveMaster(e: FormEvent) {
    e.preventDefault();
    setError("");
    try {
      await api(
        editingMaster
          ? `/api/admin/masters/${editingMaster.id}`
          : `/api/admin/masters/${kind}`,
        {
          method: editingMaster ? "PUT" : "POST",
          headers: {
            "Content-Type": "application/json",
            "X-CSRF-Token": csrf(),
          },
          body: JSON.stringify({
            code,
            name,
            parentId: kind === "class" && parentId ? Number(parentId) : null,
          }),
        },
      );
      setCode("");
      setName("");
      setParentId("");
      setEditingMaster(null);
      setMasterOpen(false);
      await loadMasters();
    } catch (e) {
      setError((e as Error).message);
    }
  }
  async function toggleMaster(x: Master) {
    setError("");
    try {
      await api(`/api/admin/masters/${x.id}/active`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
        body: JSON.stringify({ active: !x.active }),
      });
      await loadMasters();
    } catch (e) {
      setError((e as Error).message);
    }
  }
  return (
    <div className="admin-app school-app">
      <header className="admin-header">
        <Brand />
        <div className="school-header-context">
          <span>Ruang administrasi</span>
          <ChevronRight size={14} />
          <strong>{currentSchool || "Sekolah"}</strong>
        </div>
        <div>
          <span className="school-avatar" aria-hidden="true">
            {session.user.displayName.slice(0, 1).toUpperCase()}
          </span>
          <span>{session.user.displayName}</span>
          <Button variant="outline" onClick={onLogout}>
            <LogOut size={16} /> Keluar
          </Button>
        </div>
      </header>
      <main className="admin-main">
        <div className="admin-title">
          <div>
            <p className="eyebrow">{currentSchool}</p>
            <h1>
              {
                {
                  dashboard: "Dashboard",
                  announcements: "Pengumuman",
                  master: "Data Master",
                  students: "Peserta Ujian",
                  staff: "Petugas",
                  exams: "Bank Soal",
                  schedule: "Jadwal Ujian",
                  participants: "Status Peserta",
                  grading: "Koreksi Esai",
                  reports: "Laporan Nilai",
                  print: "Cetak",
                  lms: "Materi & Tugas",
                  absensi: "Absensi Harian",
                  registrasi: "Registrasi Calon",
                  banners: "Banner",
                  school: "Pengaturan Sekolah",
                  security: "Keamanan Akun",
                }[page]
              }
            </h1>
            <p className="muted">
              {
                {
                  dashboard:
                    "Pantau persiapan, pelaksanaan, dan hasil ujian sekolah.",
                  announcements:
                    "Bagikan informasi kepada guru, petugas, dan siswa.",
                  master:
                    "Kelola data akademik sebagai dasar penyelenggaraan ujian.",
                  students: "Atur identitas, kelas, dan akses peserta ujian.",
                  staff: "Kelola akun dan akses tim sekolah.",
                  exams:
                    "Susun dan kelola bank soal untuk setiap mata pelajaran.",
                  schedule: "Siapkan jadwal dan publikasi ujian untuk peserta.",
                  participants:
                    "Pantau pengerjaan peserta dan tangani kendala selama ujian.",
                  grading: "Periksa jawaban esai dan simpan nilai peserta.",
                  reports: "Lihat hasil ujian dan unduh rekap nilai.",
                  print:
                    "Siapkan kartu peserta, daftar hadir, dan berita acara.",
                  lms: "Materi pembelajaran dan tugas kelas.",
                  absensi: "Catat kehadiran harian siswa.",
                  registrasi: "Verifikasi calon siswa menjadi akun peserta.",
                  banners: "Kelola banner promosi beranda.",
                  school: "Lengkapi identitas dan informasi sekolah Anda.",
                  security: "Kelola password untuk menjaga keamanan akun Anda.",
                }[page]
              }
            </p>
          </div>
          <Badge variant="secondary">Community · Admin</Badge>
        </div>
        <Button
          className="school-menu-toggle"
          variant="outline"
          aria-expanded={menuOpen}
          aria-controls="school-navigation"
          onClick={() => setMenuOpen(!menuOpen)}
        >
          <Menu size={16} /> Menu sekolah
        </Button>
        <aside
          id="school-navigation"
          className={`school-sidebar ${menuOpen ? "is-open" : ""}`}
          aria-label="Navigasi sekolah"
        >
          <div className="school-operator">
            <span className="school-workspace-icon">
              <GraduationCap size={22} />
            </span>
            <div>
              <strong>{currentSchool || "Sekolah"}</strong>
              <span>Workspace sekolah</span>
            </div>
          </div>
          <p className="nav-label">MENU UTAMA</p>
          <nav>
            <Button
              variant="ghost"
              aria-current={page === "dashboard" ? "page" : undefined}
              onClick={() => {
                setPage("dashboard");
                setMenuOpen(false);
              }}
            >
              <LayoutDashboard /> Dashboard
            </Button>
            <Button
              variant="ghost"
              aria-current={page === "announcements" ? "page" : undefined}
              onClick={() => {
                setPage("announcements");
                setMenuOpen(false);
              }}
            >
              <Megaphone /> Pengumuman
            </Button>
            <details open>
              <summary>
                <Database size={17} />
                Data Master
                <ChevronDown size={14} />
              </summary>
              {masterKinds.map(([id, label]) => {
                const KindIcon = masterKindIcons[id];
                return (
                <Button
                  key={id}
                  variant="ghost"
                  aria-current={
                    page === "master" && kind === id ? "page" : undefined
                  }
                  onClick={() => {
                    setKind(id);
                    setMenuOpen(false);
                  }}
                >
                  {KindIcon && <KindIcon />} {label}
                </Button>
                );
              })}
            </details>
            <Button
              variant="ghost"
              aria-current={page === "students" ? "page" : undefined}
              onClick={() => {
                setPage("students");
                setMenuOpen(false);
              }}
            >
              <Users /> Peserta Ujian
            </Button>
            <details open>
              <summary>
                <BookOpen size={17} />
                Bank Soal
                <ChevronDown size={14} />
              </summary>
              <Button
                variant="ghost"
                aria-current={page === "exams" ? "page" : undefined}
                onClick={() => {
                  setPage("exams");
                  setMenuOpen(false);
                }}
              >
                <FileText /> Daftar Bank Soal
              </Button>
            </details>
            <details open>
              <summary>
                <CalendarDays size={17} />
                Menu Ujian
                <ChevronDown size={14} />
              </summary>
              <Button
                variant="ghost"
                aria-current={page === "schedule" ? "page" : undefined}
                onClick={() => {
                  setPage("schedule");
                  setMenuOpen(false);
                }}
              >
                <CalendarClock /> Jadwal Ujian
              </Button>
              <Button
                variant="ghost"
                aria-current={page === "participants" ? "page" : undefined}
                onClick={() => {
                  setPage("participants");
                  setMenuOpen(false);
                }}
              >
                <Activity /> Status Peserta
              </Button>
              <Button
                variant="ghost"
                aria-current={page === "grading" ? "page" : undefined}
                onClick={() => {
                  setPage("grading");
                  setMenuOpen(false);
                }}
              >
                <CheckCheck /> Koreksi Esai
              </Button>
              <Button
                variant="ghost"
                aria-current={page === "reports" ? "page" : undefined}
                onClick={() => {
                  setPage("reports");
                  setMenuOpen(false);
                }}
              >
                <BarChart3 /> Laporan Nilai
              </Button>
              <Button
                variant="ghost"
                aria-current={page === "print" ? "page" : undefined}
                onClick={() => {
                  setPage("print");
                  setMenuOpen(false);
                }}
              >
                <Printer /> Cetak
              </Button>
            </details>
            <details open>
              <summary>
                <Library size={17} />
                LMS
                <ChevronDown size={14} />
              </summary>
              <Button
                variant="ghost"
                aria-current={page === "lms" ? "page" : undefined}
                onClick={() => {
                  setPage("lms");
                  setMenuOpen(false);
                }}
              >
                <NotebookPen /> Materi &amp; Tugas
              </Button>
              <Button
                variant="ghost"
                aria-current={page === "absensi" ? "page" : undefined}
                onClick={() => {
                  setPage("absensi");
                  setMenuOpen(false);
                }}
              >
                <ClipboardCheck /> Absensi
              </Button>
              <Button
                variant="ghost"
                aria-current={page === "registrasi" ? "page" : undefined}
                onClick={() => {
                  setPage("registrasi");
                  setMenuOpen(false);
                }}
              >
                <UserPlus /> Registrasi
              </Button>
              <Button
                variant="ghost"
                aria-current={page === "banners" ? "page" : undefined}
                onClick={() => {
                  setPage("banners");
                  setMenuOpen(false);
                }}
              >
                <ImageIcon /> Banner
              </Button>
            </details>
            <Button
              variant="ghost"
              aria-current={page === "staff" ? "page" : undefined}
              onClick={() => {
                setPage("staff");
                setMenuOpen(false);
              }}
            >
              <ShieldCheck /> Petugas
            </Button>
            <details open>
              <summary>
                <Settings2 size={17} />
                Pengaturan
                <ChevronDown size={14} />
              </summary>
              <Button
                variant="ghost"
                aria-current={page === "school" ? "page" : undefined}
                onClick={() => {
                  setPage("school");
                  setMenuOpen(false);
                }}
              >
                <Settings2 /> Profil sekolah
              </Button>
              <Button
                variant="ghost"
                aria-current={page === "security" ? "page" : undefined}
                onClick={() => {
                  setPage("security");
                  setMenuOpen(false);
                }}
              >
                <LockKeyhole /> Keamanan
              </Button>
            </details>
          </nav>
          <div className="school-sidebar-footer">
            <ShieldCheck size={16} />
            <span>
              OCBT Community<small>Administrasi ujian sekolah</small>
            </span>
          </div>
          <ThemePicker />
        </aside>
        {error && (
          <p role="alert" className="error-text">
            {error}
          </p>
        )}
        {page === "dashboard" ? (
          <SchoolDashboardPanel
            role={session.user.role}
            onNavigate={(next) => setPage(next as typeof page)}
          />
        ) : page === "master" ? (
          <div className="exam-stack">
            <div className="master-overview">
              <div className="master-overview-icon">
                <Layers3 size={24} />
              </div>
              <div>
                <span>DATA AKADEMIK</span>
                <h2>{masterKinds.find((x) => x[0] === kind)?.[1]}</h2>
              </div>
              <div className="master-count">
                <strong>{masters.length}</strong>
                <span>Total data</span>
              </div>
              <div className="master-count">
                <strong>{masters.filter((x) => x.active).length}</strong>
                <span>Data aktif</span>
              </div>
            </div>
            <div className="page-actions">
              <Button
                onClick={() => {
                  setError("");
                  setMasterOpen(true);
                }}
              >
                <Plus size={16} /> Tambah data
              </Button>
              <Button variant="outline" onClick={() => setMasterImportOpen(true)}>
                Impor CSV/Excel
              </Button>
              <MasterImportDialog
                open={masterImportOpen}
                kind={kind}
                kindLabel={masterKinds.find((x) => x[0] === kind)?.[1] ?? kind}
                onClose={() => setMasterImportOpen(false)}
                onImported={() => void loadMasters()}
              />
            </div>
            <Card>
              <CardHeader>
                <CardTitle>
                  Daftar {masterKinds.find((x) => x[0] === kind)?.[1]}
                </CardTitle>
              </CardHeader>
              <CardContent>
                <div className="table-scroll">
                  <table className="student-table">
                    <thead>
                      <tr>
                        <th>Kode</th>
                        <th>Nama</th>
                        {kind === "class" ? <th>Tingkat</th> : null}
                        <th>Status</th>
                        <th>Aksi</th>
                      </tr>
                    </thead>
                    <tbody>
                      {masters.map((x) => (
                        <tr key={x.id}>
                          <td>{x.code}</td>
                          <td>{x.name}</td>
                          {kind === "class" ? (
                            <td>
                              {levels.find((l) => l.id === x.parentId)?.name ||
                                "—"}
                            </td>
                          ) : null}
                          <td>
                            <span
                              className={`school-status ${x.active ? "active" : "archived"}`}
                            >
                              {x.active ? "Aktif" : "Diarsipkan"}
                            </span>
                          </td>
                          <td>
                            <Button
                              variant="outline"
                              onClick={() => {
                                setEditingMaster(x);
                                setCode(x.code);
                                setName(x.name);
                                setParentId(
                                  x.parentId ? String(x.parentId) : "",
                                );
                                setError("");
                                setMasterOpen(true);
                              }}
                            >
                              Edit
                            </Button>
                            <Button
                              variant="outline"
                              onClick={() => void toggleMaster(x)}
                            >
                              {x.active ? "Arsipkan" : "Aktifkan"}
                            </Button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
                {!masters.length && (
                  <EmptyState
                    icon={Database}
                    title={`Belum ada data ${masterKinds.find((x) => x[0] === kind)?.[1].toLowerCase()}`}
                    action={
                      <Button
                        variant="outline"
                        onClick={() => {
                          setError("");
                          setMasterOpen(true);
                        }}
                      >
                        <Plus size={16} /> Tambah data pertama
                      </Button>
                    }
                  >
                    Data ini menjadi pilihan pada formulir peserta dan jadwal ujian. Tambahkan satu per satu, atau gunakan “Impor CSV/Excel” di atas untuk memasukkan banyak sekaligus.
                  </EmptyState>
                )}
              </CardContent>
            </Card>
            <FormDialog
              open={masterOpen}
              title={editingMaster ? "Edit master data" : "Tambah master data"}
              onClose={() => {
                setMasterOpen(false);
                setEditingMaster(null);
                setParentId("");
              }}
            >
              {error && (
                <p role="alert" className="error-text">
                  {error}
                </p>
              )}
              <form className="form-stack" onSubmit={saveMaster}>
                <Label htmlFor="master-kind">Jenis data</Label>
                <select
                  id="master-kind"
                  value={kind}
                  disabled={Boolean(editingMaster)}
                  onChange={(e) => {
                    setKind(e.target.value);
                    setParentId("");
                  }}
                >
                  {masterKinds.map((x) => (
                    <option key={x[0]} value={x[0]}>
                      {x[1]}
                    </option>
                  ))}
                </select>
                <Label htmlFor="master-code">Kode</Label>
                <Input
                  id="master-code"
                  value={code}
                  onChange={(e) => setCode(e.target.value)}
                  required
                />
                <Label htmlFor="master-name">Nama</Label>
                <Input
                  id="master-name"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  required
                />
                {kind === "class" ? (
                  <>
                    <Label htmlFor="master-level">Tingkat</Label>
                    <select
                      id="master-level"
                      value={parentId}
                      onChange={(e) => setParentId(e.target.value)}
                    >
                      <option value="">Tanpa tingkat</option>
                      {levels
                        .filter((l) => l.active || String(l.id) === parentId)
                        .map((l) => (
                          <option key={l.id} value={l.id}>
                            {l.name}
                            {l.active ? "" : " (diarsipkan)"}
                          </option>
                        ))}
                    </select>
                  </>
                ) : null}
                <Button>{editingMaster ? "Simpan perubahan" : "Tambah"}</Button>
              </form>
            </FormDialog>
          </div>
        ) : page === "students" ? (
          <StudentPanel />
        ) : page === "staff" ? (
          <StaffPanel />
        ) : page === "exams" ? (
          <ExamPanel key="banks" section="banks" />
        ) : page === "schedule" ? (
          <ExamPanel key="schedule" section="schedule" canManageGlobalToken />
        ) : page === "participants" ? (
          <ParticipantStatusPanel role="admin" />
        ) : page === "grading" ? (
          <EssayGradingPanel />
        ) : page === "reports" ? (
          <ResultReportPanel />
        ) : page === "print" ? (
          <PrintPanel role="admin" />
        ) : page === "lms" ? (
          <MateriTugasPanel role="admin" />
        ) : page === "absensi" ? (
          <AbsensiPanel />
        ) : page === "registrasi" ? (
          <RegistrasiPanel />
        ) : page === "banners" ? (
          <BannerPanel />
        ) : page === "announcements" ? (
          <AnnouncementPanel role="admin" canManage />
        ) : page === "school" ? (
          <SchoolProfilePanel onSaved={setCurrentSchool} />
        ) : (
          <PasswordPanel onChanged={() => window.location.reload()} />
        )}
      </main>
    </div>
  );
}
