import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { FormDialog } from "@/components/shared/form-dialog";
import { type ExamPanelState } from "@/components/exam/use-exam-panel";

export function ScheduleDialog({ s }: { s: ExamPanelState }) {
  const {
    banks,
    classes,
    examRooms,
    examSessions,
    religions,
    dialog,
    setDialog,
    editingExam,
    setEditingExam,
    error,
    bank,
    schedule,
    setSchedule,
    schoolTimezone,
    saving,
    bankPreview,
    addExam,
  } = s;
  return (
    <>
      <FormDialog
        open={dialog === "schedule"}
        wide
        title={editingExam ? "Edit jadwal draft" : "Tambah jadwal"}
        onClose={() => {
          setEditingExam(null);
          setDialog(null);
        }}
      >
        {error && (
          <p role="alert" className="error-text">
            {error}
          </p>
        )}
        <form className="schedule-form" onSubmit={addExam}>
          <fieldset className="schedule-section">
            <legend>1. Identitas ujian</legend>
            <p className="muted field-wide">
              Pilih bank soal yang akan digunakan peserta.
            </p>
            {(
              [
                ["code", "Kode ujian"],
                ["title", "Judul ujian"],
              ] as const
            ).map(([k, l]) => (
              <div className="field" key={k}>
                <Label htmlFor={`exam-${k}`}>{l}</Label>
                <Input
                  id={`exam-${k}`}
                  value={schedule[k]}
                  onChange={(e) =>
                    setSchedule({ ...schedule, [k]: e.target.value })
                  }
                  required
                />
              </div>
            ))}
            <div className="field">
              <Label htmlFor="exam-bank">Bank soal</Label>
              <select
                id="exam-bank"
                value={schedule.bankId}
                onChange={(e) =>
                  setSchedule({
                    ...schedule,
                    bankId: e.target.value,
                    objectiveQuestionCount: "0",
                  })
                }
                required
              >
                <option value="">Pilih bank</option>
                {banks
                  .filter((x) => x.active)
                  .map((x) => (
                    <option key={x.id} value={x.id}>
                      {x.title}
                    </option>
                  ))}
              </select>
            </div>
            {bankPreview && (
              <p className="bank-preview field-wide">
                Isi bank:{" "}
                <strong>
                  {
                    bankPreview.questions.filter(
                      (q) => q.kind === "multiple-choice",
                    ).length
                  }{" "}
                  pilihan ganda
                </strong>{" "}
                dan{" "}
                <strong>
                  {
                    bankPreview.questions.filter((q) => q.kind === "essay")
                      .length
                  }{" "}
                  esai
                </strong>
                . Jumlah yang dikerjakan dapat diatur pada bagian Soal dan
                penilaian.
              </p>
            )}
          </fieldset>
          <fieldset className="schedule-section">
            <legend>2. Peserta ujian</legend>
            <fieldset className="field field-wide class-picker">
              <legend>Kelas sasaran</legend>
              <p className="muted small">Pilih satu atau beberapa kelas.</p>
              <div className="class-picker-grid">
                {classes.map((x) => (
                  <label key={x.id}>
                    <input
                      type="checkbox"
                      checked={schedule.classIds.includes(String(x.id))}
                      disabled={
                        !x.active && !schedule.classIds.includes(String(x.id))
                      }
                      onChange={(e) =>
                        setSchedule({
                          ...schedule,
                          classIds: e.target.checked
                            ? [...schedule.classIds, String(x.id)]
                            : schedule.classIds.filter(
                                (id) => id !== String(x.id),
                              ),
                        })
                      }
                    />{" "}
                    {x.name}
                    {x.active ? "" : " (diarsipkan)"}
                  </label>
                ))}
              </div>
            </fieldset>
            <fieldset className="field field-wide class-picker">
              <legend>Ruang (opsional)</legend>
              <p className="muted small">
                Kosongkan jika semua ruang boleh mengikuti ujian.
              </p>
              <div className="class-picker-grid">
                {examRooms.map((x) => (
                  <label key={x.id}>
                    <input
                      type="checkbox"
                      checked={schedule.roomIds.includes(String(x.id))}
                      disabled={
                        !x.active && !schedule.roomIds.includes(String(x.id))
                      }
                      onChange={(e) =>
                        setSchedule({
                          ...schedule,
                          roomIds: e.target.checked
                            ? [...schedule.roomIds, String(x.id)]
                            : schedule.roomIds.filter(
                                (id) => id !== String(x.id),
                              ),
                        })
                      }
                    />{" "}
                    {x.name}
                    {x.active ? "" : " (diarsipkan)"}
                  </label>
                ))}
              </div>
            </fieldset>
            <fieldset className="field field-wide class-picker">
              <legend>Sesi (opsional)</legend>
              <p className="muted small">
                Kosongkan jika semua sesi boleh mengikuti ujian.
              </p>
              <div className="class-picker-grid">
                {examSessions.map((x) => (
                  <label key={x.id}>
                    <input
                      type="checkbox"
                      checked={schedule.schoolSessionIds.includes(String(x.id))}
                      disabled={
                        !x.active &&
                        !schedule.schoolSessionIds.includes(String(x.id))
                      }
                      onChange={(e) =>
                        setSchedule({
                          ...schedule,
                          schoolSessionIds: e.target.checked
                            ? [...schedule.schoolSessionIds, String(x.id)]
                            : schedule.schoolSessionIds.filter(
                                (id) => id !== String(x.id),
                              ),
                        })
                      }
                    />{" "}
                    {x.name}
                    {x.active ? "" : " (diarsipkan)"}
                  </label>
                ))}
              </div>
            </fieldset>
          </fieldset>
          <fieldset className="schedule-section">
            <legend>3. Waktu pelaksanaan</legend>
            {schoolTimezone && (
              <p className="muted field-wide">
                Waktu sekolah ({schoolTimezone})
              </p>
            )}
            <div className="field">
              <Label htmlFor="exam-start">
                Mulai
                {schoolTimezone ? ` · ${schoolTimezone}` : " (waktu perangkat)"}
              </Label>
              <Input
                id="exam-start"
                required
                type="datetime-local"
                value={schedule.startsAt}
                onChange={(e) =>
                  setSchedule({ ...schedule, startsAt: e.target.value })
                }
              />
            </div>
            <div className="field">
              <Label htmlFor="exam-end">
                Selesai
                {schoolTimezone ? ` · ${schoolTimezone}` : " (waktu perangkat)"}
              </Label>
              <Input
                id="exam-end"
                required
                type="datetime-local"
                value={schedule.endsAt}
                onChange={(e) =>
                  setSchedule({ ...schedule, endsAt: e.target.value })
                }
              />
            </div>
            <div className="field">
              <Label htmlFor="exam-duration">Durasi menit</Label>
              <Input
                id="exam-duration"
                min="1"
                max="600"
                required
                type="number"
                value={schedule.durationMinutes}
                onChange={(e) =>
                  setSchedule({ ...schedule, durationMinutes: e.target.value })
                }
              />
            </div>
            <div className="field">
              <Label htmlFor="exam-passing-score">
                KKM (0 jika tidak digunakan)
              </Label>
              <Input
                id="exam-passing-score"
                type="number"
                min="0"
                max="100"
                step="0.01"
                value={schedule.passingScore}
                onChange={(e) =>
                  setSchedule({ ...schedule, passingScore: e.target.value })
                }
              />
            </div>
          </fieldset>
          <fieldset className="schedule-section">
            <legend>4. Soal dan penilaian</legend>
            <div className="field field-wide">
              <Label htmlFor="exam-scoring-mode">Rumus penilaian</Label>
              <select
                id="exam-scoring-mode"
                value={schedule.scoringMode}
                onChange={(e) =>
                  setSchedule({
                    ...schedule,
                    scoringMode: e.target.value as "weighted" | "legacy",
                  })
                }
              >
                <option value="weighted">
                  Nilai berdasarkan bobot setiap soal (0–100)
                </option>
                <option value="legacy">
                  Persentase PG dan esai (sesuai aplikasi lama)
                </option>
              </select>
            </div>
            <div className="field">
              <Label htmlFor="exam-display-objective-count">
                Jumlah soal PG ditampilkan
              </Label>
              <Input
                id="exam-display-objective-count"
                type="number"
                min="0"
                max="10000"
                value={schedule.displayObjectiveCount}
                onChange={(e) =>
                  setSchedule({
                    ...schedule,
                    displayObjectiveCount: e.target.value,
                  })
                }
              />
            </div>
            <div className="field">
              <Label htmlFor="exam-display-essay-count">
                Jumlah soal esai ditampilkan
              </Label>
              <Input
                id="exam-display-essay-count"
                type="number"
                min="0"
                max="10000"
                value={schedule.displayEssayCount}
                onChange={(e) =>
                  setSchedule({
                    ...schedule,
                    displayEssayCount: e.target.value,
                  })
                }
              />
            </div>
            <p className="muted field-wide">
              Nilai 0 berarti tampilkan semua soal pada jenis tersebut. Dengan
              acak soal aktif, urutan bank diacak sebelum batas diterapkan
              sehingga subset dapat berbeda; tanpa acak, soal mengikuti urutan
              bank.
            </p>
            {schedule.scoringMode === "legacy" && (
              <>
                <div className="field">
                  <Label htmlFor="exam-objective-count">
                    Jumlah PG acuan penilaian
                  </Label>
                  <Input
                    id="exam-objective-count"
                    type="number"
                    min="1"
                    max="10000"
                    required
                    value={schedule.objectiveQuestionCount}
                    onChange={(e) =>
                      setSchedule({
                        ...schedule,
                        objectiveQuestionCount: e.target.value,
                      })
                    }
                  />
                </div>
                <div className="field">
                  <Label htmlFor="exam-objective-weight">Bobot PG (%)</Label>
                  <Input
                    id="exam-objective-weight"
                    type="number"
                    min="0"
                    max="100"
                    step="0.01"
                    required
                    value={schedule.objectiveWeightPercent}
                    onChange={(e) =>
                      setSchedule({
                        ...schedule,
                        objectiveWeightPercent: e.target.value,
                      })
                    }
                  />
                </div>
                <div className="field">
                  <Label htmlFor="exam-essay-weight">Bobot esai (%)</Label>
                  <Input
                    id="exam-essay-weight"
                    type="number"
                    min="0"
                    max="100"
                    step="0.01"
                    required
                    value={schedule.essayWeightPercent}
                    onChange={(e) =>
                      setSchedule({
                        ...schedule,
                        essayWeightPercent: e.target.value,
                      })
                    }
                  />
                </div>
                <p className="muted field-wide">
                  Nilai PG = pembulatan (benar × bobot PG ÷ jumlah PG bank).
                  Nilai akhir menambahkan jumlah nilai esai × bobot esai ÷ 100.
                </p>
              </>
            )}
          </fieldset>
          <fieldset className="schedule-section">
            <legend>5. Pengaturan pelaksanaan</legend>
            <label className="field-wide">
              <input
                type="checkbox"
                checked={schedule.usesGlobalToken}
                onChange={(e) =>
                  setSchedule({
                    ...schedule,
                    usesGlobalToken: e.target.checked,
                    accessToken: e.target.checked ? "" : schedule.accessToken,
                  })
                }
              />{" "}
              Gunakan token ujian bersama
            </label>
            <label className="field-wide">
              <input
                type="checkbox"
                checked={schedule.singleSessionLock}
                onChange={(e) =>
                  setSchedule({
                    ...schedule,
                    singleSessionLock: e.target.checked,
                  })
                }
              />{" "}
              Batasi satu browser aktif untuk setiap peserta
            </label>
            {!schedule.usesGlobalToken && (
              <div className="field">
                <Label htmlFor="exam-token">
                  Token khusus jadwal (opsional)
                </Label>
                <Input
                  id="exam-token"
                  value={schedule.accessToken}
                  onChange={(e) =>
                    setSchedule({ ...schedule, accessToken: e.target.value })
                  }
                />
              </div>
            )}
            <label className="field-wide">
              <input
                type="checkbox"
                checked={schedule.randomizeQuestions}
                onChange={(e) =>
                  setSchedule({
                    ...schedule,
                    randomizeQuestions: e.target.checked,
                  })
                }
              />{" "}
              Acak urutan soal
            </label>
            <label className="field-wide">
              <input
                type="checkbox"
                checked={schedule.randomizeOptions}
                onChange={(e) =>
                  setSchedule({
                    ...schedule,
                    randomizeOptions: e.target.checked,
                  })
                }
              />{" "}
              Acak urutan opsi jawaban
            </label>
            <label className="field-wide">
              <input
                type="checkbox"
                checked={schedule.resultsVisible}
                onChange={(e) =>
                  setSchedule({ ...schedule, resultsVisible: e.target.checked })
                }
              />{" "}
              Tampilkan hasil kepada peserta
            </label>
            <div className="field field-wide">
              <Label htmlFor="exam-rules-text">Aturan ujian lengkap</Label>
              <textarea
                id="exam-rules-text"
                rows={5}
                value={schedule.rulesText}
                onChange={(e) =>
                  setSchedule({ ...schedule, rulesText: e.target.value })
                }
                placeholder="Ditampilkan kepada peserta lewat tautan aturan lengkap sebelum mulai."
              />
            </div>
            <div className="field field-wide">
              <Label htmlFor="exam-religion">Filter agama (opsional)</Label>
              <select
                id="exam-religion"
                value={schedule.religionFilter}
                onChange={(e) =>
                  setSchedule({ ...schedule, religionFilter: e.target.value })
                }
              >
                <option value="">Semua agama</option>
                {religions.map((x) => (
                  <option key={x.id} value={x.name}>
                    {x.name}
                  </option>
                ))}
                {schedule.religionFilter &&
                  !religions.some(
                    (x) => x.name === schedule.religionFilter,
                  ) && (
                    <option value={schedule.religionFilter}>
                      {schedule.religionFilter}
                    </option>
                  )}
              </select>
            </div>
          </fieldset>
          <div className="schedule-form-actions">
            <p className="muted">
              Jadwal disimpan sebagai draf sebelum diaktifkan.
            </p>
            <Button
              type="button"
              variant="outline"
              disabled={saving}
              onClick={() => setDialog(null)}
            >
              Batal
            </Button>
            <Button disabled={saving}>
              {saving
                ? "Menyimpan…"
                : editingExam
                  ? "Simpan perubahan"
                  : "Simpan draf"}
            </Button>
          </div>
        </form>
      </FormDialog>
    </>
  );
}
