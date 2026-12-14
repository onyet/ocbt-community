import { FileQuestion } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { type ExamPanelState } from "@/components/exam/use-exam-panel";
import { EmptyState } from "@/components/shared/empty-state";

export function QuestionListCard({ s }: { s: ExamPanelState }) {
  const {
    questionList,
    questionBankTitle,
    editQuestion,
    deleteQuestion,
    duplicateQuestion,
  } = s;
  return (
    <>
      {questionBankTitle && (
        <Card>
          <CardHeader>
            <CardTitle>Soal: {questionBankTitle}</CardTitle>
          </CardHeader>
          <CardContent>
            {questionList.length === 0 ? (
              <EmptyState icon={FileQuestion} compact title="Bank ini belum memiliki soal">
                Tambahkan soal dengan tombol “Tambah soal” pada baris bank, atau impor dari Excel, Word, atau Candy. Bank tanpa soal tidak dapat dipakai untuk jadwal ujian.
              </EmptyState>
            ) : (
              <div className="question-list">
                {questionList.map((x) => (
                  <div className="question-list-item" key={x.id}>
                    <strong>
                      {x.position}.{" "}
                      {x.kind === "essay" ? "Esai" : "Pilihan ganda"} · bobot{" "}
                      {x.weight}
                    </strong>
                    <p>{x.prompt}</p>
                    {x.options.length > 0 && (
                      <small>
                        {x.options
                          .map(
                            (o) =>
                              `${o.label}. ${o.content}${o.correct ? " ✓" : ""}`,
                          )
                          .join(" · ")}
                      </small>
                    )}
                    <div className="button-row">
                      <Button variant="outline" onClick={() => editQuestion(x)}>
                        Edit soal
                      </Button>
                      <Button
                        variant="outline"
                        onClick={() => void duplicateQuestion(x)}
                      >
                        Duplikat
                      </Button>
                      <Button
                        variant="destructive"
                        onClick={() => void deleteQuestion(x)}
                      >
                        Hapus soal
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </CardContent>
        </Card>
      )}
    </>
  );
}
