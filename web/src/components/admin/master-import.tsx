import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { FormDialog } from "@/components/shared/form-dialog";
import {
  masterApi,
  type MasterImportResult,
  type MasterImportRow,
} from "@/lib/master-api";

const statusLabel: Record<MasterImportRow["status"], string> = {
  new: "Baru",
  exists: "Sudah ada (dilewati)",
  error: "Galat",
};

export function MasterImportDialog({
  open,
  kind,
  kindLabel,
  onClose,
  onImported,
}: {
  open: boolean;
  kind: string;
  kindLabel: string;
  onClose: () => void;
  onImported: () => void;
}) {
  const [rows, setRows] = useState<MasterImportRow[]>([]);
  const [result, setResult] = useState<MasterImportResult | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const importable = rows.filter((r) => r.status === "new");

  function close() {
    setRows([]);
    setResult(null);
    setError("");
    onClose();
  }
  async function preview(file?: File) {
    if (!file) return;
    setError("");
    setResult(null);
    setBusy(true);
    try {
      setRows(await masterApi.previewImport(kind, file));
    } catch (e) {
      setRows([]);
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function commit() {
    setBusy(true);
    setError("");
    try {
      const done = await masterApi.commitImport(
        kind,
        importable.map(({ code, name, parentId }) => ({
          code,
          name,
          parentId,
        })),
      );
      setResult(done);
      setRows([]);
      onImported();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <FormDialog open={open} wide title={`Impor ${kindLabel}`} onClose={close}>
      <div className="exam-stack">
        <p className="muted">
          Unggah CSV (koma/titik koma) atau Excel dengan kolom <code>kode</code>
          , <code>nama</code>
          {kind === "class" ? (
            <>
              {" "}
              dan opsional <code>tingkat</code>
            </>
          ) : null}
          . Data yang kodenya sudah ada dilewati; tidak ada yang berubah sebelum
          Anda menekan Terapkan.
        </p>
        <div className="field">
          <Label htmlFor="master-import-file">Berkas CSV atau Excel</Label>
          <input
            id="master-import-file"
            type="file"
            accept=".csv,.xlsx,text/csv"
            disabled={busy}
            onChange={(e) => void preview(e.target.files?.[0])}
          />
        </div>
        {error ? (
          <p className="error" role="alert">
            {error}
          </p>
        ) : null}
        {result ? (
          <p role="status">
            Selesai: {result.imported} ditambahkan, {result.skipped} dilewati
            {result.errors.length ? `, ${result.errors.length} galat` : ""}.
          </p>
        ) : null}
        {rows.length > 0 ? (
          <>
            <div className="table-scroll">
              <table className="student-table">
                <thead>
                  <tr>
                    <th>Baris</th>
                    <th>Kode</th>
                    <th>Nama</th>
                    <th>Status</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((r) => (
                    <tr key={r.row}>
                      <td>{r.row}</td>
                      <td>{r.code}</td>
                      <td>{r.name}</td>
                      <td>
                        {statusLabel[r.status]}
                        {r.error ? `: ${r.error}` : ""}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="button-row">
              <Button
                type="button"
                disabled={busy || importable.length === 0}
                onClick={() => void commit()}
              >
                Terapkan {importable.length} data baru
              </Button>
              <Button type="button" variant="outline" onClick={close}>
                Batal
              </Button>
            </div>
          </>
        ) : null}
      </div>
    </FormDialog>
  );
}
