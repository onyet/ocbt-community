import { ChevronDown, FileText, LockKeyhole } from "lucide-react";
import { EmptyState } from "@/components/shared/empty-state";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { CandyImportDialog } from "@/components/exam/candy-import";
import { examApi } from "@/lib/exam-api";
import {
  localDateTime,
  createScheduleForm,
} from "@/components/exam/exam-types";
import { useExamPanel } from "@/components/exam/use-exam-panel";
import { BankDialog } from "@/components/exam/bank-dialog";
import { QuestionDialog } from "@/components/exam/question-dialog";
import { ScheduleDialog } from "@/components/exam/schedule-dialog";
import { QuestionListCard } from "@/components/exam/question-list-card";

export function ExamPanel({
  section = "banks",
  canManageGlobalToken = false,
  activationOnly = false,
}: {
  section?: "banks" | "schedule";
  canManageGlobalToken?: boolean;
  activationOnly?: boolean;
}) {
  const s = useExamPanel({ section, canManageGlobalToken, activationOnly });
  const {
    banks,
    exams,
    dialog,
    setDialog,
    setEditingQuestion,
    setEditingBank,
    setEditingExam,
    error,
    setError,
    globalToken,
    setGlobalToken,
    globalTokenUpdatedAt,
    bank,
    setBank,
    setQuestion,
    setQuestionMedia,
    scheduleDefaults,
    setSchedule,
    copyingBank,
    notice,
    setNotice,
    setOptionCount,
    search,
    setSearch,
    statusFilter,
    setStatusFilter,
    candyBank,
    setCandyBank,
    copyBank,
    saveGlobalToken,
    showQuestions,
    publish,
    visibleExams,
    visibleBanks,
    load,
    schedule,
  } = s;
  function openCreate() {
    setError("");
    setEditingBank(null);
    setEditingExam(null);
    setBank({ code: "", title: "" });
    setSchedule(createScheduleForm(scheduleDefaults));
    setNotice("");
    setDialog(section === "banks" ? "bank" : "schedule");
  }
  return (
    <div className="exam-stack">
      {!activationOnly && (
        <div className="page-actions">
          <Button onClick={openCreate}>
            {section === "banks" ? "Tambah bank soal" : "Tambah jadwal"}
          </Button>
        </div>
      )}
      {notice && (
        <p role="status" className="notice">
          {notice}
        </p>
      )}
      {section === "schedule" && (
        <p className="muted">
          {activationOnly
            ? "Aktifkan atau tutup ujian pada ruang/sesi yang ditugaskan kepada Anda."
            : "Pilih bank soal, tentukan peserta dan waktu, lalu simpan draf. Aktifkan ujian setelah pengaturan diperiksa."}
        </p>
      )}
      {error && !dialog && (
        <p role="alert" className="error-text">
          {error}
        </p>
      )}
      {section === "schedule" && canManageGlobalToken && (
        <details className="exam-token-panel">
          <summary>
            <LockKeyhole size={17} /> Token ujian bersama{" "}
            <span className={globalToken ? "token-value" : "token-empty"}>{globalToken || "Belum diatur"}</span>
            <ChevronDown size={16} />
          </summary>
          <Card>
            <CardHeader>
              <CardTitle>Token global ujian</CardTitle>
              <p className="muted">
                Token ini dipakai oleh semua jadwal yang memilih mode token
                global. Menggantinya langsung mengubah token yang berlaku.
              </p>
            </CardHeader>
            <CardContent>
              <div className="form-grid">
                <div className="field field-wide">
                  <Label htmlFor="global-exam-token">Token saat ini</Label>
                  <Input
                    id="global-exam-token"
                    value={globalToken}
                    maxLength={32}
                    onChange={(e) =>
                      setGlobalToken(e.target.value.toUpperCase())
                    }
                    placeholder="Atur atau masukkan token lama"
                  />
                </div>
                <div className="button-row field-wide">
                  <Button
                    disabled={!globalToken.trim()}
                    onClick={() => void saveGlobalToken()}
                  >
                    Simpan token
                  </Button>
                  <Button
                    variant="outline"
                    onClick={() => void saveGlobalToken(true)}
                  >
                    Buat token 6 huruf
                  </Button>
                  {globalTokenUpdatedAt && (
                    <span className="muted">
                      Diperbarui{" "}
                      {new Date(globalTokenUpdatedAt).toLocaleString("id-ID")}
                    </span>
                  )}
                </div>
              </div>
            </CardContent>
          </Card>
        </details>
      )}
      <Card>
        <CardHeader>
          <CardTitle>
            {section === "banks" ? "Daftar bank soal" : "Daftar jadwal ujian"}
          </CardTitle>
        </CardHeader>
        <CardContent>
          <div className="exam-list-toolbar">
            <div className="field">
              <Label htmlFor={`exam-search-${section}`}>
                {section === "banks" ? "Cari bank soal" : "Cari jadwal ujian"}
              </Label>
              <Input
                id={`exam-search-${section}`}
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Cari nama atau kode…"
              />
            </div>
            {section === "schedule" && (
              <div className="field">
                <Label htmlFor="exam-status-filter">Status jadwal</Label>
                <select
                  id="exam-status-filter"
                  value={statusFilter}
                  onChange={(e) => setStatusFilter(e.target.value)}
                >
                  <option value="">Semua status</option>
                  <option value="draft">Draf</option>
                  <option value="published">Aktif</option>
                  <option value="closed">Ditutup</option>
                </select>
              </div>
            )}
          </div>
          {(section === "banks" ? visibleBanks.length : visibleExams.length) ===
            0 && (
            search || statusFilter ? (
              <EmptyState
                icon={FileText}
                variant="filtered"
                title={section === "banks" ? "Tidak ada bank soal yang cocok" : "Tidak ada jadwal yang cocok"}
                action={
                  <Button
                    variant="outline"
                    onClick={() => {
                      setSearch("");
                      setStatusFilter("");
                    }}
                  >
                    Hapus pencarian dan filter
                  </Button>
                }
              >
                Tidak ada data untuk pencarian atau filter saat ini. Periksa ejaan kode/nama, atau pilih “Semua status”.
              </EmptyState>
            ) : section === "banks" ? (
              <EmptyState
                icon={FileText}
                title="Belum ada bank soal"
                action={activationOnly ? undefined : <Button onClick={openCreate}>Siapkan bank soal pertama</Button>}
              >
                Bank soal menyimpan kumpulan pertanyaan beserta kunci jawabannya. Buat bank, lalu tambahkan soal satu per satu atau impor dari Excel, Word, atau Candy.
              </EmptyState>
            ) : activationOnly ? (
              <EmptyState icon={FileText} title="Belum ada jadwal untuk Anda">
                Belum ada ujian pada ruang atau sesi yang ditugaskan kepada Anda. Hubungi admin bila seharusnya sudah ada.
              </EmptyState>
            ) : (
              <EmptyState
                icon={FileText}
                title="Belum ada jadwal ujian"
                action={<Button onClick={openCreate}>Siapkan jadwal pertama</Button>}
              >
                Jadwal menentukan siapa mengerjakan bank soal mana dan kapan. Pastikan sudah ada bank soal berisi pertanyaan serta data kelas, lalu pilih bank, peserta, dan waktunya.
              </EmptyState>
            )
          )}
          <div
            className="table-scroll"
            role="region"
            tabIndex={0}
            aria-label={
              section === "banks"
                ? "Daftar bank soal, geser tabel ke samping untuk melihat semua kolom"
                : "Daftar jadwal ujian, geser tabel ke samping untuk melihat semua kolom"
            }
            hidden={
              (section === "banks"
                ? visibleBanks.length
                : visibleExams.length) === 0
            }
          >
            <p className="table-scroll-hint">
              Jika kolom belum terlihat, geser tabel ke samping.
            </p>
            <table className="student-table">
              {section === "banks" ? (
                <>
                  <thead>
                    <tr>
                      <th>Kode</th>
                      <th>Bank soal</th>
                      <th>Pemilik</th>
                      <th>Jumlah soal</th>
                      <th>Aksi</th>
                    </tr>
                  </thead>
                  <tbody>
                    {visibleBanks.map((x) => (
                      <tr key={x.id}>
                        <td>{x.code}</td>
                        <td>{x.title}</td>
                        <td>{x.ownerName}</td>
                        <td>{x.questionCount} soal</td>
                        <td>
                          <Badge variant={x.active ? "default" : "secondary"}>
                            {x.active ? "Aktif" : "Arsip"}
                          </Badge>{" "}
                          <Button
                            variant="outline"
                            onClick={() => {
                              setBank({ code: x.code, title: x.title });
                              setEditingBank(x.id);
                              setDialog("bank");
                            }}
                          >
                            Edit bank
                          </Button>{" "}
                          <Button
                            variant="outline"
                            onClick={() => void showQuestions(x)}
                          >
                            Lihat soal
                          </Button>{" "}
                          <Button
                            variant="outline"
                            onClick={() => {
                              setError("");
                              setEditingQuestion(null);
                              setQuestionMedia([]);
                              setOptionCount(5);
                              setQuestion({
                                bankId: String(x.id),
                                kind: "multiple-choice",
                                prompt: "",
                                weight: "1",
                                a: "",
                                b: "",
                                c: "",
                                d: "",
                                e: "",
                                correct: "A",
                              });
                              setDialog("question");
                            }}
                          >
                            Tambah soal
                          </Button>
                          <Button
                            variant="outline"
                            onClick={() =>
                              setCandyBank({ id: x.id, title: x.title })
                            }
                          >
                            Impor soal
                          </Button>
                          <Button
                            variant="outline"
                            disabled={copyingBank === x.id}
                            onClick={() => void copyBank(x)}
                          >
                            {copyingBank === x.id ? "Menyalin…" : "Salin bank"}
                          </Button>
                          <Button
                            variant="outline"
                            onClick={() =>
                              void examApi
                                .setBankActive(x.id, !x.active)
                                .then(load)
                                .catch((e) => setError(e.message))
                            }
                          >
                            {x.active ? "Arsipkan" : "Pulihkan"}
                          </Button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </>
              ) : (
                <>
                  <thead>
                    <tr>
                      <th>Kode</th>
                      <th>Ujian</th>
                      <th>Bank soal</th>
                      <th>Sasaran</th>
                      <th>Mulai (waktu perangkat)</th>
                      <th>Durasi</th>
                      <th>Status</th>
                      <th>Aksi</th>
                    </tr>
                  </thead>
                  <tbody>
                    {visibleExams.map((x) => (
                      <tr key={x.id}>
                        <td>{x.code}</td>
                        <td>{x.title}</td>
                        <td>{x.bankTitle}</td>
                        <td>
                          {x.classNames.join(", ")}
                          {x.roomNames.length > 0
                            ? ` · Ruang: ${x.roomNames.join(", ")}`
                            : ""}
                          {x.schoolSessionNames.length > 0
                            ? ` · Sesi: ${x.schoolSessionNames.join(", ")}`
                            : ""}
                          <small>{x.eligibleParticipants} peserta cocok</small>
                        </td>
                        <td>{new Date(x.startsAt).toLocaleString("id-ID")}</td>
                        <td>{x.durationMinutes} menit</td>
                        <td>
                          <Badge variant="secondary">
                            {{
                              draft: "Draf",
                              published: "Aktif",
                              closed: "Ditutup",
                            }[x.status] || x.status}
                          </Badge>
                        </td>
                        <td>
                          {!activationOnly && x.status === "draft" && (
                            <Button
                              variant="outline"
                              onClick={() => {
                                setEditingExam(x.id);
                                setSchedule({
                                  ...schedule,
                                  code: x.code,
                                  title: x.title,
                                  bankId: String(x.bankId),
                                  durationMinutes: String(x.durationMinutes),
                                  startsAt: localDateTime(
                                    new Date(x.startsAt).getTime(),
                                  ),
                                  endsAt: localDateTime(
                                    new Date(x.endsAt).getTime(),
                                  ),
                                  classIds: x.classIds.map(String),
                                  roomIds: x.roomIds.map(String),
                                  schoolSessionIds:
                                    x.schoolSessionIds.map(String),
                                  passingScore: String(x.passingScore),
                                  randomizeQuestions: x.randomizeQuestions,
                                  randomizeOptions: x.randomizeOptions,
                                  resultsVisible: x.resultsVisible,
                                  usesGlobalToken: x.usesGlobalToken,
                                  singleSessionLock: x.singleSessionLock,
                                  displayObjectiveCount: String(
                                    x.displayObjectiveCount,
                                  ),
                                  displayEssayCount: String(
                                    x.displayEssayCount,
                                  ),
                                  religionFilter: x.religionFilter,
                                  scoringMode: x.scoringMode,
                                  objectiveQuestionCount: String(
                                    x.objectiveQuestionCount,
                                  ),
                                  objectiveWeightPercent: String(
                                    x.objectiveWeightPercent,
                                  ),
                                  essayWeightPercent: String(
                                    x.essayWeightPercent,
                                  ),
                                  accessToken: "",
                                  rulesText: x.rulesText || "",
                                });
                                setDialog("schedule");
                              }}
                            >
                              Edit draf
                            </Button>
                          )}{" "}
                          {x.status === "draft" ? (
                            <Button onClick={() => void publish(x.id)}>
                              Aktifkan ujian
                            </Button>
                          ) : x.status === "published" ? (
                            <Button
                              variant="outline"
                              onClick={() =>
                                void examApi
                                  .closeExam(x.id)
                                  .then(load)
                                  .catch((e) => setError(e.message))
                              }
                            >
                              Tutup ujian
                            </Button>
                          ) : (
                            "—"
                          )}
                          {!activationOnly && x.status !== "draft" && (
                            <Button
                              variant="outline"
                              onClick={() =>
                                void examApi
                                  .setResultsVisible(x.id, !x.resultsVisible)
                                  .then(load)
                                  .catch((e) => setError(e.message))
                              }
                            >
                              {x.resultsVisible
                                ? "Sembunyikan hasil"
                                : "Publikasikan hasil"}
                            </Button>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </>
              )}
            </table>
          </div>
        </CardContent>
      </Card>
      <BankDialog s={s} />
      <QuestionDialog s={s} />
      <ScheduleDialog s={s} />
      <QuestionListCard s={s} />
      <CandyImportDialog
        open={!!candyBank}
        bankId={candyBank?.id ?? null}
        bankTitle={candyBank?.title ?? ""}
        onClose={() => setCandyBank(null)}
        onImported={() => void load()}
      />
    </div>
  );
}
