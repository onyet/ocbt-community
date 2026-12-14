import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { FormDialog } from "@/components/shared/form-dialog";
import { type ExamPanelState } from "@/components/exam/use-exam-panel";

export function BankDialog({ s }: { s: ExamPanelState }) {
  const {
    dialog,
    setDialog,
    editingBank,
    setEditingBank,
    error,
    bank,
    setBank,
    addBank,
  } = s;
  return (
    <>
      <FormDialog
        open={dialog === "bank"}
        title={editingBank ? "Edit bank soal" : "Tambah bank soal"}
        onClose={() => {
          setEditingBank(null);
          setDialog(null);
        }}
      >
        {error && (
          <p role="alert" className="error-text">
            {error}
          </p>
        )}
        <form className="form-stack" onSubmit={addBank}>
          <Label htmlFor="bank-code">Kode bank</Label>
          <Input
            id="bank-code"
            value={bank.code}
            onChange={(e) => setBank({ ...bank, code: e.target.value })}
            required
          />
          <Label htmlFor="bank-title">Judul bank</Label>
          <Input
            id="bank-title"
            value={bank.title}
            onChange={(e) => setBank({ ...bank, title: e.target.value })}
            required
          />
          <Button>{editingBank ? "Simpan perubahan" : "Buat bank"}</Button>
        </form>
      </FormDialog>
    </>
  );
}
