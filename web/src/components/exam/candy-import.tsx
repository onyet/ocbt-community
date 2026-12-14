import { useState } from "react";
import { LoaderCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { FormDialog } from "@/components/shared/form-dialog";
import { api } from "@/lib/api";
import { csrf } from "@/lib/session";

type PreviewRow = {
  kind: string;
  prompt: string;
  weight: number;
  key?: string;
  error?: string;
  options?: { label: string; content: string; correct: boolean }[];
};

type ImportFormat = "candy" | "excel" | "bee" | "docx";

export function CandyImportDialog({
  open,
  bankId,
  bankTitle,
  onClose,
  onImported,
}: {
  open: boolean;
  bankId: number | null;
  bankTitle: string;
  onClose: () => void;
  onImported: () => void;
}) {
  const [format, setFormat] = useState<ImportFormat>("candy");
  const [rows, setRows] = useState<PreviewRow[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const supportsCommit = format === "candy" || format === "excel" || format === "docx";

  async function preview(file: File | undefined) {
    if (!file || !bankId) return;
    setBusy(true);
    setError("");
    setRows([]);
    try {
      const body = new FormData();
      body.append("file", file);
      const path =
        format === "bee"
          ? `/api/banks/${bankId}/import/bee/preview`
          : format === "docx"
            ? `/api/banks/${bankId}/import/docx/preview`
            : format === "excel"
              ? `/api/banks/${bankId}/import/excel/preview`
              : `/api/banks/${bankId}/import/candy/preview`;
      const items = await api<PreviewRow[]>(path, { method: "POST", body });
      if (!supportsCommit) {
        setRows([]);
        return;
      }
      setRows(items);
    } catch (e) {
      setError((e as Error).message);
      setRows([]);
    } finally {
      setBusy(false);
    }
  }

  async function commit() {
    if (!bankId || !rows.length || !supportsCommit) return;
    setBusy(true);
    setError("");
    try {
      // Preview rows from Candy/Excel/DOCX share one commit shape (QuestionPreview JSON).
      const commitPath =
        format === "excel"
          ? `/api/banks/${bankId}/import/excel/commit`
          : format === "docx"
            ? `/api/banks/${bankId}/import/docx/commit`
            : `/api/banks/${bankId}/import/candy/commit`;
      const result = await api<{ imported: number }>(commitPath, {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "X-CSRF-Token": csrf(),
          },
          body: JSON.stringify(rows),
        },
      );
      onImported();
      onClose();
      setRows([]);
      if (result.imported === 0) {
        setError("Tidak ada baris valid yang diimpor");
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  const valid = rows.filter((r) => !r.error).length;
  const accept =
    format === "docx"
      ? ".docx,application/vnd.openxmlformats-officedocument.wordprocessingml.document"
      : format === "excel"
        ? ".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
        : format === "bee"
          ? ".csv,.bee,text/csv,text/plain"
          : ".csv,text/csv";

  return (
    <FormDialog
      open={open}
      title={`Impor soal — ${bankTitle || "Bank"}`}
      onClose={() => {
        setRows([]);
        setError("");
        setFormat("candy");
        onClose();
      }}
      wide
    >
      <div className="form-stack">
        <p className="muted">
          Candy CSV, Excel, dan DOCX mendukung preview + commit. Bee tetap belum
          didukung — ekspor ke Candy terlebih dahulu.
        </p>
        <Label htmlFor="import-format">Format</Label>
        <select
          id="import-format"
          value={format}
          disabled={busy}
          onChange={(e) => {
            setFormat(e.target.value as ImportFormat);
            setRows([]);
            setError("");
          }}
        >
          <option value="candy">Candy CSV</option>
          <option value="excel">Excel XLSX</option>
          <option value="docx">DOCX</option>
          <option value="bee">Bee (belum didukung)</option>
        </select>
        <Label htmlFor="candy-file">Berkas</Label>
        <Input
          id="candy-file"
          type="file"
          accept={accept}
          disabled={busy || !bankId}
          onChange={(e) => {
            void preview(e.target.files?.[0]);
            e.target.value = "";
          }}
        />
        {busy && (
          <p className="muted">
            <LoaderCircle className="spin" /> Memproses…
          </p>
        )}
        {error && (
          <p role="alert" className="error-text">
            {error}
          </p>
        )}
        {supportsCommit && rows.length > 0 && (
          <>
            <p className="muted">
              {valid} siap impor · {rows.length - valid} error
            </p>
            <div className="table-scroll" role="region" tabIndex={0}>
              <table className="student-table">
                <thead>
                  <tr>
                    <th>#</th>
                    <th>Jenis</th>
                    <th>Soal</th>
                    <th>Status</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row, i) => (
                    <tr key={i}>
                      <td>{i + 1}</td>
                      <td>{row.kind}</td>
                      <td>{row.prompt.slice(0, 80)}</td>
                      <td>{row.error || "OK"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <Button disabled={busy || valid === 0} onClick={() => void commit()}>
              Terapkan ke bank draf
            </Button>
          </>
        )}
      </div>
    </FormDialog>
  );
}
