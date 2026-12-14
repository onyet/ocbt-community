// Typed client for bulk master-data import (preview first, then commit).
import { api, apiJSON } from "@/lib/api";

export type MasterImportRow = {
  row: number;
  code: string;
  name: string;
  parentId?: number;
  status: "new" | "exists" | "error";
  error?: string;
};
export type MasterImportResult = {
  imported: number;
  skipped: number;
  errors: { row: number; error: string }[];
};

export const masterApi = {
  previewImport: (kind: string, file: File) => {
    const body = new FormData();
    body.append("file", file);
    return api<MasterImportRow[]>(`/api/admin/masters/${kind}/import/preview`, {
      method: "POST",
      body,
    });
  },
  commitImport: (
    kind: string,
    rows: Pick<MasterImportRow, "code" | "name" | "parentId">[],
  ) =>
    apiJSON<MasterImportResult>("POST", `/api/admin/masters/${kind}/import`, {
      rows,
    }),
};
