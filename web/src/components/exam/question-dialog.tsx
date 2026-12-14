import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { FormDialog } from "@/components/shared/form-dialog";
import { type ExamPanelState } from "@/components/exam/use-exam-panel";

export function QuestionDialog({ s }: { s: ExamPanelState }) {
  const {
    banks,
    dialog,
    setDialog,
    editingQuestion,
    setEditingQuestion,
    error,
    bank,
    question,
    setQuestion,
    questionMedia,
    setQuestionMedia,
    mediaBusy,
    optionCount,
    setOptionCount,
    addQuestion,
    uploadQuestionMedia,
    deleteQuestionMedia,
  } = s;
  return (
    <>
      <FormDialog
        open={dialog === "question"}
        title={editingQuestion ? "Edit soal" : "Tambah soal"}
        onClose={() => {
          setEditingQuestion(null);
          setQuestionMedia([]);
          setDialog(null);
        }}
      >
        {error && (
          <p role="alert" className="error-text">
            {error}
          </p>
        )}
        <form className="form-stack" onSubmit={addQuestion}>
          <Label htmlFor="question-bank">Bank</Label>
          <select
            id="question-bank"
            value={question.bankId}
            onChange={(e) =>
              setQuestion({ ...question, bankId: e.target.value })
            }
            required
          >
            <option value="">Pilih bank</option>
            {banks.map((x) => (
              <option key={x.id} value={x.id}>
                {x.title}
              </option>
            ))}
          </select>
          <Label htmlFor="question-kind">Jenis</Label>
          <select
            id="question-kind"
            value={question.kind}
            onChange={(e) => setQuestion({ ...question, kind: e.target.value })}
          >
            <option value="multiple-choice">Pilihan ganda</option>
            <option value="essay">Esai</option>
          </select>
          <Label htmlFor="question-prompt">Pertanyaan</Label>
          <textarea
            rows={4}
            id="question-prompt"
            value={question.prompt}
            onChange={(e) =>
              setQuestion({ ...question, prompt: e.target.value })
            }
            required
          />
          <Label htmlFor="question-weight">Bobot</Label>
          <Input
            id="question-weight"
            type="number"
            min="0.1"
            step="0.1"
            value={question.weight}
            onChange={(e) =>
              setQuestion({ ...question, weight: e.target.value })
            }
          />
          {question.kind === "multiple-choice" && (
            <>
              <Label htmlFor="question-option-count">
                Jumlah pilihan jawaban
              </Label>
              <select
                id="question-option-count"
                value={optionCount}
                onChange={(e) => {
                  const count = Number(e.target.value);
                  setOptionCount(count);
                  if (question.correct.charCodeAt(0) - 65 >= count)
                    setQuestion({ ...question, correct: "A" });
                }}
              >
                <option value={3}>3 pilihan (A–C)</option>
                <option value={4}>4 pilihan (A–D)</option>
                <option value={5}>5 pilihan (A–E)</option>
              </select>
              {(["a", "b", "c", "d", "e"] as const)
                .slice(0, optionCount)
                .map((key) => (
                  <div key={key} className="field-stack">
                    <Label htmlFor={`option-${key}`}>
                      Opsi {key.toUpperCase()}
                    </Label>
                    <Input
                      id={`option-${key}`}
                      value={question[key]}
                      onChange={(e) =>
                        setQuestion({ ...question, [key]: e.target.value })
                      }
                      required
                    />
                  </div>
                ))}
              <Label htmlFor="correct">Kunci</Label>
              <select
                id="correct"
                value={question.correct}
                onChange={(e) =>
                  setQuestion({ ...question, correct: e.target.value })
                }
              >
                {(["A", "B", "C", "D", "E"] as const)
                  .slice(0, optionCount)
                  .map((option) => (
                    <option key={option}>{option}</option>
                  ))}
              </select>
            </>
          )}
          {editingQuestion ? (
            <div className="question-media-field">
              <Label htmlFor="question-media">Media soal (gambar/audio)</Label>
              <Input
                id="question-media"
                type="file"
                accept="image/jpeg,image/png,image/gif,image/webp,audio/mpeg,audio/mp3,audio/ogg,audio/wav"
                disabled={mediaBusy}
                onChange={(e) => {
                  void uploadQuestionMedia(e.target.files?.[0]);
                  e.target.value = "";
                }}
              />
              <p className="muted small">
                Unggah setelah soal tersimpan. Format gambar hingga 2 MB atau
                audio hingga 5 MB.
              </p>
              {questionMedia.length > 0 && (
                <div className="media-thumb-list">
                  {questionMedia.map((item) => (
                    <div className="media-thumb-item" key={item.id}>
                      {item.kind === "audio" ||
                      item.mime.startsWith("audio/") ? (
                        <audio controls src={`/api/media/${item.id}`} />
                      ) : (
                        <img
                          className="media-thumb"
                          src={`/api/media/${item.id}`}
                          alt={`Media ${item.id}`}
                        />
                      )}
                      <Button
                        type="button"
                        variant="outline"
                        disabled={mediaBusy}
                        onClick={() => void deleteQuestionMedia(item.id)}
                      >
                        Hapus
                      </Button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          ) : (
            <p className="muted small">
              Simpan soal terlebih dahulu untuk menambahkan media.
            </p>
          )}
          <Button>
            {editingQuestion ? "Simpan perubahan" : "Tambah soal"}
          </Button>
        </form>
      </FormDialog>
    </>
  );
}
