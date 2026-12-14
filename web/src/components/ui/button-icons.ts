import {
  Archive,
  BookOpen,
  Camera,
  Check,
  ChevronLeft,
  ChevronRight,
  ClipboardList,
  Copy,
  Download,
  Eye,
  FileText,
  KeyRound,
  ListChecks,
  LogIn,
  type LucideIcon,
  Pencil,
  Play,
  Plus,
  Power,
  Printer,
  RefreshCw,
  RotateCcw,
  Save,
  Search,
  Send,
  Trash2,
  Upload,
  X,
} from "lucide-react";

/**
 * Icon for a text-only action button, chosen from its label. Rules are tried in
 * order, so the specific ones (token, password) come before the general verbs.
 * A button that already renders its own icon is never touched.
 */
const rules: [RegExp, LucideIcon][] = [
  [/token|password|kata sandi/i, KeyRound],
  [/^(tambah|buat|baru)\b/i, Plus],
  [/^(simpan|perbarui|terapkan)\b/i, Save],
  [/^(hapus|buang)\b/i, Trash2],
  [/^(arsipkan|arsip)\b/i, Archive],
  [/^(nonaktifkan|matikan)\b/i, Power],
  [/^(aktifkan|mulai|lanjutkan)\b/i, Play],
  [/^edit\b/i, Pencil],
  [/^impor\b/i, Upload],
  [/^(ekspor|unduh|download)\b/i, Download],
  [/^cetak\b/i, Printer],
  [/^salin\b/i, Copy],
  [/^(lihat|detail|pratinjau)\b/i, Eye],
  [/^(reset|ulangi|pulihkan)\b/i, RotateCcw],
  [/^(batal|tutup)\b/i, X],
  [/^(setujui|terima)\b/i, Check],
  [/^tolak\b/i, X],
  [/^foto\b/i, Camera],
  [/^sebelumnya\b/i, ChevronLeft],
  [/^(berikutnya|selanjutnya)\b/i, ChevronRight],
  [/^(kirim|kumpulkan)\b/i, Send],
  [/^(muat|segarkan|refresh)\b/i, RefreshCw],
  [/^cari\b/i, Search],
  [/^masuk\b/i, LogIn],
  [/^pilih attempt/i, ListChecks],
  [/^materi$/i, BookOpen],
  [/^tugas$/i, ClipboardList],
  [/^(laporan|rekap)\b/i, FileText],
];

export function autoButtonIcon(label: string): LucideIcon | null {
  const text = label.trim();
  if (!text) return null;
  for (const [pattern, icon] of rules) if (pattern.test(text)) return icon;
  return null;
}
