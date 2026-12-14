import { test, expect, request } from "@playwright/test";
import { spawn, type ChildProcess } from "node:child_process";
import { mkdtemp, rm, readFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import net from "node:net";
import { once } from "node:events";

// A freshly installed school has no data. Every list must say so, explain why, and
// point to the next step instead of showing a blank table or a bare "0".

const binary = path.resolve(import.meta.dirname, "../../bin", process.platform === "win32" ? "ocbt.exe" : "ocbt");

async function freePort() {
  const socket = net.createServer();
  socket.listen(0, "127.0.0.1");
  await once(socket, "listening");
  const port = (socket.address() as net.AddressInfo).port;
  socket.close();
  await once(socket, "close");
  return port;
}

let child: ChildProcess | undefined;
let dataDir: string;
let appUrl: string;

test.beforeAll(async () => {
  test.setTimeout(60_000);
  dataDir = await mkdtemp(path.join(tmpdir(), "ocbt-empty-"));
  const controlPort = await freePort();
  const appPort = await freePort();
  child = spawn(binary, ["dashboard", "--no-browser", "--data-dir", dataDir, "--control-port", String(controlPort)], { stdio: ["ignore", "pipe", "pipe"] });
  let output = "";
  child.stdout!.on("data", (b) => (output += b.toString()));
  child.stderr!.on("data", () => {});
  await expect.poll(() => output, { timeout: 15_000 }).toContain("#token=");
  const info = JSON.parse(await readFile(path.join(dataDir, "control.json"), "utf8"));
  const control = await request.newContext({ baseURL: info.url, extraHTTPHeaders: { Authorization: `Bearer ${info.token}` } });
  for (const [method, url, data] of [
    ["POST", "/api/setup", { schoolName: "SMA Kosong", timezone: "Asia/Jakarta", adminName: "Admin", username: "admin", password: "password-kuat-123" }],
    ["PUT", "/api/config", { host: "127.0.0.1", port: appPort }],
    ["POST", "/api/server/start", undefined],
  ] as const) {
    const res = await control.fetch(url, { method, data: data ? JSON.stringify(data) : undefined, headers: data ? { "Content-Type": "application/json" } : {} });
    expect(res.ok(), `${method} ${url} ${await res.text()}`).toBeTruthy();
  }
  appUrl = `http://127.0.0.1:${appPort}`;
  await expect.poll(async () => (await control.get("/api/status")).ok(), { timeout: 15_000 }).toBeTruthy();
  await control.dispose();
});

test.afterAll(async () => {
  if (child && child.exitCode === null) {
    const exited = once(child, "exit");
    child.kill("SIGTERM");
    await exited;
  }
  if (dataDir) await rm(dataDir, { recursive: true, force: true });
});

test("every empty list explains itself and the next step", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(appUrl);
  await page.locator("#app-username").fill("admin");
  await page.locator("#app-password").fill("password-kuat-123");
  await page.getByRole("button", { name: "Masuk", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Dashboard" })).toBeVisible();
  await page.evaluate(() => document.querySelectorAll(".school-sidebar details").forEach((d) => ((d as HTMLDetailsElement).open = true)));

  const cases: [string, RegExp, RegExp][] = [
    ["Kelas", /Belum ada data kelas/, /Impor CSV\/Excel/],
    ["Peserta Ujian", /Belum ada peserta/, /impor sekaligus dari berkas CSV\/Excel/],
    ["Daftar Bank Soal", /Belum ada bank soal/, /Bank soal menyimpan kumpulan pertanyaan/],
    ["Jadwal Ujian", /Belum ada jadwal ujian/, /Jadwal menentukan siapa mengerjakan/],
    ["Status Peserta", /Belum ada peserta yang mulai ujian/, /menekan Mulai/],
    ["Koreksi Esai", /Belum ada jawaban esai untuk dinilai/, /memuat soal esai/],
    ["Laporan Nilai", /Belum ada hasil ujian/, /setelah peserta mengirim ujian/],
    ["Registrasi", /Belum ada pengajuan registrasi/, /halaman login/],
    ["Petugas", /Belum ada akun petugas/, /guru, proktor, atau pengawas/],
    ["Pengumuman", /Belum ada pengumuman/, /Terbitkan pengumuman/],
  ];
  for (const [label, title, hint] of cases) {
    await page.locator(".school-sidebar button", { hasText: label }).first().click();
    const empty = page.locator("[data-empty-state]").filter({ hasText: title });
    await expect(empty, `${label}: judul`).toBeVisible();
    await expect(empty, `${label}: petunjuk`).toContainText(hint);
  }

  // A search with no match is a different situation from "no data yet".
  await page.locator(".school-sidebar button", { hasText: "Peserta Ujian" }).first().click();
  await page.getByPlaceholder("Cari nama, NIS, atau username").fill("zzz");
  const filtered = page.locator("[data-empty-state]").filter({ hasText: "Tidak ada peserta yang cocok" });
  await expect(filtered).toBeVisible();
  await filtered.getByRole("button", { name: "Hapus semua filter" }).click();
  await expect(page.locator("[data-empty-state]").filter({ hasText: "Belum ada peserta" })).toBeVisible();
});
