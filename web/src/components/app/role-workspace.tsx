import { useState } from "react";
import {
  CheckCheck,
  ChevronRight,
  FileText,
  GraduationCap,
  LayoutDashboard,
  LockKeyhole,
  Printer,
  ShieldCheck,
  Users,
  BookOpen,
  CalendarDays,
  LogOut,
  Menu,
  Megaphone,
  Activity,
  BarChart3,
  CalendarClock,
  ClipboardCheck,
  NotebookPen,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { ThemePicker } from "@/components/theme-picker";
import { StudentExamPanel } from "@/components/exam/student-exam-panel";
import { ExamPanel } from "@/components/exam/exam-panel";
import { PrintPanel } from "@/components/print/print-panel";
import {
  AnnouncementPanel,
  EssayGradingPanel,
  ResultReportPanel,
} from "@/components/admin/grading-reports";
import {
  ParticipantStatusPanel,
  PublishedSchedulePanel,
  SchoolDashboardPanel,
} from "@/components/admin/school-workspace";
import { AbsensiPanel } from "@/components/lms/absensi-panel";
import { MateriTugasPanel } from "@/components/lms/lms-panel";
import { type Status } from "@/lib/api";
import { Brand } from "@/components/app/brand";
import { type AppSession, roleName } from "@/components/app/types";
import { PasswordPanel } from "@/components/app/password-panel";
import { Dashboard } from "@/components/app/dashboard";
import { useHashRoute } from "@/lib/route";

const rolePages = [
  "dashboard",
  "announcements",
  "schedules",
  "participants",
  "grading",
  "reports",
  "print",
  "exams",
  "lms",
  "absensi",
  "security",
] as const;
type RolePage = (typeof rolePages)[number];

export function RoleWorkspace({
  session,
  schoolName,
  onLogout,
}: {
  session: AppSession;
  schoolName?: string;
  onLogout: () => void;
}) {
  const allowedPages = rolePages.filter((p) => {
    const role = session.user.role;
    if (p === "exams") return role === "teacher";
    if (p === "lms") return role === "teacher" || role === "student";
    if (p === "absensi")
      return role === "teacher" || role === "proctor" || role === "supervisor";
    if (p === "print")
      return role === "admin" || role === "proctor" || role === "supervisor";
    if (p === "participants") return role === "proctor" || role === "supervisor";
    if (p === "grading" || p === "reports") return role === "teacher";
    return true;
  });
  const route = useHashRoute<RolePage>(allowedPages, "dashboard");
  const page = route.page;
  const setPage = (next: RolePage) => route.go(next);
  const [menuOpen, setMenuOpen] = useState(false);
  const canUseBanks = session.user.role === "teacher";
  const canLMS =
    session.user.role === "teacher" || session.user.role === "student";
  const canAbsensi =
    session.user.role === "teacher" ||
    session.user.role === "proctor" ||
    session.user.role === "supervisor";
  const canPrint =
    session.user.role === "admin" ||
    session.user.role === "proctor" ||
    session.user.role === "supervisor";
  const titles = {
    dashboard: "Dashboard",
    announcements: "Pengumuman",
    schedules: "Jadwal Ujian",
    participants: "Status Peserta",
    grading: "Koreksi Esai",
    reports: "Laporan Nilai",
    print: "Cetak",
    exams: "Bank Soal",
    lms: "Materi & Tugas",
    absensi: "Absensi Harian",
    security: "Keamanan Akun",
  };
  return (
    <div className="admin-app school-app">
      <header className="admin-header">
        <Brand />
        <div className="school-header-context">
          <span>Ruang {roleName(session.user.role).toLowerCase()}</span>
          <ChevronRight size={14} />
          <strong>{schoolName || "Sekolah"}</strong>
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
            <p className="eyebrow">{schoolName}</p>
            <h1>{titles[page]}</h1>
            <p className="muted">
              {page === "dashboard"
                ? "Ringkasan pekerjaan dan informasi utama untuk akun Anda."
                : page === "schedules"
                  ? "Pantau waktu dan sasaran kelas untuk ujian yang telah diterbitkan."
                  : page === "announcements"
                    ? "Baca informasi terbaru dari sekolah."
                    : page === "exams"
                      ? "Kelola bank soal yang menjadi tanggung jawab guru."
                      : page === "grading"
                        ? "Periksa jawaban esai dan tetapkan nilai akhir peserta."
                        : page === "reports"
                          ? "Lihat rekap nilai peserta dari ujian yang telah dikirim."
                          : page === "print"
                            ? "Siapkan daftar hadir dan berita acara untuk dicetak."
                            : "Kelola password untuk menjaga keamanan akun Anda."}
            </p>
          </div>
          <Badge variant="secondary">
            Community · {roleName(session.user.role)}
          </Badge>
        </div>
        <Button
          className="school-menu-toggle"
          variant="outline"
          aria-expanded={menuOpen}
          aria-controls="role-navigation"
          onClick={() => setMenuOpen(!menuOpen)}
        >
          <Menu size={16} /> Menu sekolah
        </Button>
        <aside
          id="role-navigation"
          className={`school-sidebar ${menuOpen ? "is-open" : ""}`}
          aria-label="Navigasi sekolah"
        >
          <div className="school-operator">
            <span className="school-workspace-icon">
              <GraduationCap size={22} />
            </span>
            <div>
              <strong>{schoolName || "Sekolah"}</strong>
              <span>Workspace {roleName(session.user.role)}</span>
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
            {canUseBanks && (
              <Button
                variant="ghost"
                aria-current={page === "exams" ? "page" : undefined}
                onClick={() => {
                  setPage("exams");
                  setMenuOpen(false);
                }}
              >
                <BookOpen /> Bank Soal
              </Button>
            )}
            {canUseBanks && (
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
            )}
            {canUseBanks && (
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
            )}
            {canLMS && (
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
            )}
            {canAbsensi && (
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
            )}
            {(session.user.role === "proctor" ||
              session.user.role === "supervisor") && (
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
            )}
            <Button
              variant="ghost"
              aria-current={page === "schedules" ? "page" : undefined}
              onClick={() => {
                setPage("schedules");
                setMenuOpen(false);
              }}
            >
              <CalendarClock /> Jadwal Ujian
            </Button>
            {canPrint && (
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
            )}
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
          </nav>
          <div className="school-sidebar-footer">
            <ShieldCheck size={16} />
            <span>
              OCBT Community
              <small>{roleName(session.user.role)} sekolah</small>
            </span>
          </div>
          <ThemePicker />
        </aside>
        {page === "dashboard" ? (
          <SchoolDashboardPanel
            role={session.user.role}
            onNavigate={(next) =>
              setPage(
                next === "exams" || next === "schedules" || next === "security"
                  ? next
                  : "dashboard",
              )
            }
          />
        ) : page === "participants" ? (
          <ParticipantStatusPanel role={session.user.role} />
        ) : page === "grading" ? (
          <EssayGradingPanel />
        ) : page === "reports" ? (
          <ResultReportPanel />
        ) : page === "print" && canPrint ? (
          <PrintPanel role={session.user.role} />
        ) : page === "announcements" ? (
          <AnnouncementPanel role={session.user.role} />
        ) : page === "schedules" ? (
          session.user.role === "student" ? (
            <StudentExamPanel />
          ) : session.user.role === "teacher" ? (
            <ExamPanel key="teacher-schedule" section="schedule" />
          ) : session.user.role === "proctor" ? (
            <ExamPanel
              key="proctor-schedule"
              section="schedule"
              activationOnly
            />
          ) : (
            <PublishedSchedulePanel role={session.user.role} />
          )
        ) : page === "exams" && canUseBanks ? (
          <ExamPanel key="teacher-banks" section="banks" />
        ) : page === "lms" && canLMS ? (
          <MateriTugasPanel role={session.user.role} />
        ) : page === "absensi" && canAbsensi ? (
          <AbsensiPanel />
        ) : (
          <PasswordPanel onChanged={() => window.location.reload()} />
        )}
      </main>
    </div>
  );
}
