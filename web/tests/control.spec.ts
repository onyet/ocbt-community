import { test, expect } from "@playwright/test";
import { spawn, type ChildProcess } from "node:child_process";
import { mkdtemp, rm, readFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import net from "node:net";
import { once } from "node:events";

const binary = path.resolve(
  import.meta.dirname,
  "../../bin",
  process.platform === "win32" ? "ocbt.exe" : "ocbt",
);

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
let controlPort: number;
let appPort: number;
let url: string;
let token: string;

async function boot(command = "dashboard") {
  child = spawn(
    binary,
    [
      command,
      "--no-browser",
      "--data-dir",
      dataDir,
      "--control-port",
      String(controlPort),
    ],
    { stdio: ["ignore", "pipe", "pipe"] },
  );
  let output = "";
  child.stdout!.on("data", (b) => {
    output += b.toString();
  });
  child.stderr!.on("data", () => {});
  await expect.poll(() => output, { timeout: 15_000 }).toContain("#token=");
  const info = JSON.parse(
    await readFile(path.join(dataDir, "control.json"), "utf8"),
  );
  url = info.url;
  token = info.token;
}

async function shutdown() {
  if (child && child.exitCode === null) {
    const exited = once(child, "exit");
    child.kill("SIGTERM");
    await exited;
  }
  child = undefined;
}

test.beforeAll(async () => {
  dataDir = await mkdtemp(path.join(tmpdir(), "ocbt-e2e-"));
  controlPort = await freePort();
  appPort = await freePort();
  await boot();
});
test.afterAll(async () => {
  await shutdown();
  if (dataDir) await rm(dataDir, { recursive: true, force: true });
});

test("operator lifecycle, network probe, settings persistence and mobile layout", async ({
  page,
  context,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(`${url}/#token=${token}`);
  await expect(
    page.getByRole("heading", { name: "Semua siap dari sini." }),
  ).toBeVisible();
  await expect(page).toHaveURL(`${url}/`);
  await page.getByLabel("Nama sekolah").fill("SMA Contoh");
  await page.getByLabel("Nama admin").fill("Admin Sekolah");
  await page.getByLabel("Password admin").fill("password-kuat-123");
  await page.getByRole("button", { name: "Selesaikan setup" }).click();
  await expect(page.getByText("SMA Contoh sudah dikonfigurasi")).toBeVisible();
  await page.getByRole("button", { name: "Pengaturan", exact: true }).click();
  await page.getByLabel("Alamat bind").fill("127.0.0.1");
  await page.getByLabel("Port aplikasi").fill(String(appPort));
  await page.getByRole("button", { name: "Simpan pengaturan" }).click();
  await expect(page.getByRole("status")).toContainText(
    "Pengaturan server disimpan",
  );
  await page.getByRole("button", { name: "Ringkasan", exact: true }).click();
  await page.getByRole("button", { name: "Start server", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Server Anda sudah aktif." }),
  ).toBeVisible();
  await page.screenshot({
    path: "../test-results/control-desktop.png",
    fullPage: true,
  });

  const appPage = await context.newPage();
  await appPage.goto(`http://127.0.0.1:${appPort}`);
  await expect(appPage.getByText("Masuk ke SMA Contoh")).toBeVisible();
  await appPage
    .getByRole("button", { name: "Uji koneksi perangkat ini" })
    .click();
  await expect(appPage.getByRole("status")).toContainText(
    "Koneksi ke server berhasil",
  );
  await appPage.locator("#app-username").fill("admin");
  await appPage.locator("#app-password").fill("password-kuat-123");
  await appPage.getByRole("button", { name: "Masuk", exact: true }).click();
  await expect(
    appPage.getByRole("heading", { name: "Dashboard" }),
  ).toBeVisible();
  await appPage.getByRole("button", { name: "Pengumuman", exact: true }).click();
  await appPage.getByLabel("Judul", { exact: true }).fill("Perubahan jadwal ujian");
  await appPage.getByLabel("Ditujukan kepada").selectOption("external");
  await appPage.getByLabel("Isi pengumuman").fill("Ujian dimulai hari Senin.");
  await appPage.getByRole("button", { name: "Terbitkan" }).click();
  await expect(appPage.getByText("Perubahan jadwal ujian", { exact: true })).toBeVisible();
  await expect(appPage.getByText("Ujian dimulai hari Senin.", { exact: true })).toBeVisible();
  await appPage.getByRole("button", { name: "Dashboard", exact: true }).click();
  const themePicker = appPage.getByRole("complementary", {
    name: "Navigasi sekolah",
  }).getByLabel("Tema tampilan");
  await expect(themePicker).toBeVisible();
  await themePicker.selectOption("dark");
  await expect(appPage.locator("html")).toHaveAttribute("data-theme", "dark");
  await appPage.reload();
  await expect(appPage.getByRole("complementary", {
    name: "Navigasi sekolah",
  }).getByLabel("Tema tampilan")).toHaveValue("dark");
  await expect(appPage.locator("html")).toHaveAttribute("data-theme", "dark");
  await appPage.getByLabel("Tema tampilan").selectOption("system");
  await appPage.emulateMedia({ colorScheme: "dark" });
  await expect(appPage.locator("html")).toHaveAttribute("data-theme", "dark");
  await appPage.emulateMedia({ colorScheme: "light" });
  await expect(appPage.locator("html")).toHaveAttribute("data-theme", "light");
  await appPage.getByRole("button", { name: "Kelas", exact: true }).click();
  await expect(
    appPage.getByRole("heading", { name: "Data Master" }),
  ).toBeVisible();
  await appPage
    .getByRole("button", { name: "Tambah data", exact: true })
    .click();
  await appPage.getByLabel("Kode").fill("X-A");
  await appPage.getByLabel("Nama").fill("Kelas X A");
  await appPage.getByRole("button", { name: "Tambah", exact: true }).click();
  await expect(appPage.getByText("Kelas X A", { exact: true })).toBeVisible();
  await expect(appPage.getByRole("dialog")).toBeHidden();
  await expect(appPage.getByRole("table")).toBeVisible();
  await appPage.screenshot({
    path: "../test-results/masters-desktop.png",
    fullPage: true,
  });
  await appPage.getByLabel("Tema tampilan").selectOption("dark");
  await appPage.screenshot({ path: "../test-results/masters-dark.png", fullPage: true });
  await appPage.getByLabel("Tema tampilan").selectOption("light");
  await appPage.setViewportSize({ width: 390, height: 844 });
  expect(
    await appPage.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  await appPage.setViewportSize({ width: 1440, height: 1050 });

  await appPage
    .getByRole("button", { name: "Peserta Ujian", exact: true })
    .click();
  await appPage.getByRole("button", { name: "Tambah peserta" }).click();
  await appPage.getByLabel("Nomor induk").fill("00127");
  await appPage.getByLabel("Nama lengkap").fill("Budi Siswa");
  await appPage.getByLabel("Username").fill("budi127");
  await appPage.getByLabel("Password").fill("rahasia-123");
  await appPage.getByLabel("Kelas", { exact: true }).selectOption({ label: "Kelas X A" });
  await appPage.getByRole("button", { name: "Tambah siswa" }).click();
  await expect(appPage.getByText("Budi Siswa", { exact: true })).toBeVisible();
  await appPage.getByRole("button", { name: "Edit", exact: true }).click();
  await appPage.getByLabel("Nama lengkap").fill("Budi Diperbarui");
  await appPage.getByRole("button", { name: "Simpan perubahan" }).click();
  await expect(
    appPage.getByText("Budi Diperbarui", { exact: true }),
  ).toBeVisible();
  await appPage.getByLabel("Cari siswa").fill("00127");
  await expect(
    appPage.getByText("Budi Diperbarui", { exact: true }),
  ).toBeVisible();
  const sidebar = appPage.getByRole("complementary", {
    name: "Navigasi sekolah",
  });
  await expect(sidebar).toBeVisible();
  await expect(
    appPage.getByRole("columnheader", { name: "Nama peserta" }),
  ).toBeVisible();
  const sidebarBox = await sidebar.boundingBox();
  const tableBox = await appPage.getByRole("table").boundingBox();
  expect(sidebarBox!.x + sidebarBox!.width).toBeLessThanOrEqual(tableBox!.x);
  await appPage.screenshot({
    path: "../test-results/school-desktop.png",
    fullPage: true,
  });
  await appPage.setViewportSize({ width: 390, height: 844 });
  await expect(sidebar).toBeHidden();
  await appPage.getByRole("button", { name: "Menu sekolah" }).click();
  await expect(sidebar).toBeVisible();
  await appPage.getByRole("button", { name: "Menu sekolah" }).click();
  await appPage.getByRole("button", { name: "Tambah peserta" }).click();
  await expect(appPage.getByRole("dialog")).toBeVisible();
  await appPage.keyboard.press("Escape");
  await expect(appPage.getByRole("dialog")).toBeHidden();

  expect(
    await appPage.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  await appPage.screenshot({
    path: "../test-results/school-mobile.png",
    fullPage: true,
  });
  await appPage.setViewportSize({ width: 1440, height: 1050 });
  await appPage.getByLabel("Cari siswa").fill("");
  await appPage.getByLabel("Pilih CSV atau Excel siswa").setInputFiles({
    name: "siswa.csv",
    mimeType: "text/csv",
    buffer: Buffer.from(
      "nis,nama,username,password,kelas\n00128,Siti Siswa,siti128,rahasia-128,X-A\n,Salah,salah,pendek,X-A",
    ),
  });
  await expect(
    appPage.getByText("Preview 2 baris · 1 bermasalah"),
  ).toBeVisible();
  await appPage.getByRole("button", { name: "Impor baris valid" }).click();
  await expect(appPage.getByText("Siti Siswa", { exact: true })).toBeVisible();
  await appPage.getByRole("button", { name: "Petugas" }).click();
  await appPage.getByLabel("Nama lengkap").fill("Guru Satu");
  await appPage.getByLabel("Username").fill("guru.satu");
  await appPage.getByLabel("Password awal").fill("password-guru-123");
  await appPage.getByRole("button", { name: "Tambah akun" }).click();
  await expect(appPage.getByText("Guru Satu", { exact: true })).toBeVisible();
  await appPage.getByLabel("Password baru Guru Satu").fill("password-baru-456");
  await appPage.getByRole("button", { name: "Reset password" }).click();
  await appPage.getByRole("button", { name: "Daftar Bank Soal" }).click();
  await appPage
    .getByRole("button", { name: "Tambah bank soal", exact: true })
    .click();
  await appPage.getByLabel("Kode bank").fill("MAT-X");
  await appPage.getByLabel("Judul bank").fill("Matematika Kelas X");
  await appPage.getByRole("button", { name: "Buat bank" }).click();
  await appPage
    .getByRole("button", { name: "Tambah soal", exact: true })
    .click();
  await appPage
    .getByLabel("Bank", { exact: true })
    .first()
    .selectOption({ label: "Matematika Kelas X" });
  await appPage.getByLabel("Pertanyaan").fill("Berapakah 1 + 1?");
  await appPage.getByLabel("Opsi A").fill("2");
  await appPage.getByLabel("Opsi B").fill("3");
  await appPage.getByLabel("Opsi C").fill("4");
  await appPage.getByLabel("Opsi D").fill("5");
  await appPage.getByLabel("Opsi E").fill("6");
  await appPage
    .getByRole("dialog", { name: "Tambah soal", exact: true })
    .getByRole("button", { name: "Tambah soal", exact: true })
    .click();
  await expect(appPage.getByText("1 soal")).toBeVisible();
  await expect(appPage.getByRole("dialog")).toBeHidden();
  await expect(appPage.getByRole("table")).toBeVisible();
  await appPage.screenshot({
    path: "../test-results/banks-desktop.png",
    fullPage: true,
  });
  await appPage.setViewportSize({ width: 390, height: 844 });
  expect(
    await appPage.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  await appPage.setViewportSize({ width: 1440, height: 1050 });

  await appPage
    .getByRole("button", { name: "Jadwal Ujian", exact: true })
    .click();
  await appPage
    .getByRole("button", { name: "Tambah jadwal", exact: true })
    .click();
  await expect(appPage.getByRole("group", { name: "1. Identitas ujian" })).toBeVisible();
  await appPage.setViewportSize({ width: 390, height: 844 });
  await appPage.screenshot({ path: "../test-results/schedule-form-mobile.png", fullPage: true });
  expect(await appPage.getByRole("dialog").evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
  await appPage.setViewportSize({ width: 1440, height: 1050 });
  await appPage.getByLabel("Kode ujian").fill("UTS-X");
  await appPage.getByLabel("Judul ujian").fill("UTS Matematika X");
  await appPage
    .getByLabel("Bank soal", { exact: true })
    .last()
    .selectOption({ label: "Matematika Kelas X" });
  await appPage.getByLabel("Kelas X A", { exact: true }).check();
  const startLocal = new Date(Date.now() - 5 * 60_000);
  const endLocal = new Date(Date.now() + 2 * 60 * 60_000);
  const pad = (n: number) => String(n).padStart(2, "0");
  const toLocalInput = (d: Date) =>
    `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
  await appPage.locator("#exam-start").fill(toLocalInput(startLocal));
  await appPage.locator("#exam-end").fill(toLocalInput(endLocal));
  await appPage.getByRole("button", { name: "Simpan draf" }).click();
  await expect(
    appPage.getByText("UTS Matematika X", { exact: true }),
  ).toBeVisible();
  appPage.once("dialog", (dialog) => dialog.accept());
  await appPage.getByRole("button", { name: "Aktifkan ujian" }).click();
  await expect(appPage.getByRole("table").getByText("Aktif", { exact: true })).toBeVisible();
  await expect(appPage.getByRole("dialog")).toBeHidden();
  await expect(appPage.getByRole("table")).toBeVisible();
  await appPage.screenshot({
    path: "../test-results/schedule-desktop.png",
    fullPage: true,
  });
  await appPage.setViewportSize({ width: 390, height: 844 });
  expect(
    await appPage.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  await appPage.setViewportSize({ width: 1440, height: 1050 });

  await appPage.getByRole("button", { name: "Tambah jadwal", exact: true }).click();
  await expect(appPage.getByLabel("Kode ujian")).toHaveValue("");
  await appPage.getByRole("button", { name: "Batal", exact: true }).click();
  for (const name of ["Status Peserta", "Koreksi Esai", "Laporan Nilai"]) {
    await appPage.getByRole("button", { name, exact: true }).click();
    await expect(appPage.getByRole("heading", { name, exact: true }).first()).toBeVisible();
    await expect(appPage.getByRole("alert")).toHaveCount(0);
  }
  await appPage.getByRole("button", { name: "Profil sekolah" }).click();
  await appPage.getByLabel("Nama kepala sekolah").fill("Ibu Kepala Sekolah");
  await appPage.getByLabel("Alamat").fill("Jl. Pendidikan No. 1");
  await appPage.getByLabel("Email").fill("admin@smacontoh.sch.id");
  await appPage.getByRole("button", { name: "Simpan profil sekolah" }).click();
  await expect(appPage.getByRole("status")).toContainText("berhasil disimpan");
  // A probe from the same machine must not claim that a second LAN device was verified.
  await expect(
    page.getByText("Akses perangkat lain belum diuji"),
  ).toBeVisible();

  await page.getByRole("button", { name: "Pengaturan", exact: true }).click();
  await expect(page.getByLabel("Port aplikasi")).toBeDisabled();
  await expect(page.getByText(/Migrasi dari sistem lama/)).toBeVisible();
  await page.getByRole("button", { name: "Ringkasan", exact: true }).click();
  await page.getByRole("button", { name: "Restart", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Stop", exact: true }),
  ).toBeEnabled();
  await page.getByRole("button", { name: "Stop", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Start server", exact: true }),
  ).toBeEnabled();
  await page
    .getByRole("button", { name: "Log aktivitas", exact: true })
    .click();
  await expect(page.getByRole("log")).toContainText(
    "Control Center tetap aktif",
  );
  await page.getByRole("textbox", { name: "Cari log" }).fill("Konfigurasi");
  await expect(page.getByRole("log")).toContainText("Konfigurasi disimpan");

  // Restart the actual process: configuration must survive on disk.
  await shutdown();
  await boot("serve");
  await page.goto(`${url}/#token=${token}`);
  await expect(
    page.getByRole("heading", { name: "Server Anda sudah aktif." }),
  ).toBeVisible();
  await expect(
    page.getByText(`Mendengarkan pada 127.0.0.1:${appPort}`),
  ).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({
    path: "../test-results/control-mobile.png",
    fullPage: true,
  });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  await page
    .getByRole("button", { name: "Jaringan & akses", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Jaringan & akses", exact: true }),
  ).toBeVisible();
  expect(errors).toEqual([]);
});

test("unauthenticated browser cannot read control status", async ({
  browser,
}) => {
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.goto(url);
  await expect(page.getByText("Masuk ke Control Center")).toBeVisible();
  const response = await context.request.get(`${url}/api/status`);
  expect(response.status()).toBe(401);
  await context.close();
});

test("student attempt save submit and proctor status plus candy nav", async ({
  context,
}) => {
  test.setTimeout(90_000);
  const appPage = await context.newPage();
  await appPage.goto(`http://127.0.0.1:${appPort}`);
  await expect(appPage.getByText(/Masuk ke/)).toBeVisible({ timeout: 15_000 });
  await appPage.locator("#app-username").fill("budi127");
  await appPage.locator("#app-password").fill("rahasia-123");
  await appPage.getByRole("button", { name: "Masuk", exact: true }).click();
  await expect(appPage.getByRole("heading", { name: "Dashboard" })).toBeVisible();
  await appPage.getByRole("button", { name: "Jadwal Ujian", exact: true }).click();
  await expect(appPage.getByText("UTS Matematika X")).toBeVisible();
  await expect(appPage.getByText("Berlangsung", { exact: true })).toBeVisible({
    timeout: 10_000,
  });
  await appPage.getByRole("button", { name: "Mulai ujian", exact: true }).click();
  await appPage.getByRole("dialog").getByRole("button", { name: "Lanjutkan" }).click();
  if (await appPage.locator("#exam-start-token").isVisible().catch(() => false)) {
    await appPage.locator("#exam-start-token").fill("TOKEN");
    await appPage.getByRole("dialog").getByRole("button", { name: "Mulai ujian" }).click();
  }
  await expect(appPage.getByText(/UJIAN BERLANGSUNG/i)).toBeVisible({ timeout: 15_000 });
  const radio = appPage.locator("input[type=radio]").first();
  if (await radio.count()) {
    await radio.check();
  } else {
    await appPage.getByRole("button", { name: /^A\b/ }).first().click();
  }
  await expect(appPage.getByText(/Tersimpan|Menyimpan/)).toBeVisible({ timeout: 10_000 });
  await appPage.getByRole("button", { name: "Selesaikan ujian", exact: true }).click();
  await appPage
    .getByRole("alertdialog")
    .getByRole("button", { name: "Ya, selesaikan ujian" })
    .click();
  await appPage.getByRole("button", { name: "Keluar" }).click();
  await appPage.locator("#app-username").fill("admin");
  await appPage.locator("#app-password").fill("password-kuat-123");
  await appPage.getByRole("button", { name: "Masuk", exact: true }).click();
  await appPage.getByRole("button", { name: "Status Peserta", exact: true }).click();
  await expect(
    appPage.getByRole("heading", { name: /Status peserta/i }),
  ).toBeVisible();
  await appPage.getByRole("button", { name: "Daftar Bank Soal" }).click();
  await expect(appPage.getByRole("button", { name: "Impor soal" }).first()).toBeVisible();
});

test("admin reset login after blocked attempt", async ({ browser }) => {
  test.setTimeout(90_000);
  const studentCtx = await browser.newContext();
  const studentPage = await studentCtx.newPage();
  await studentPage.goto(`http://127.0.0.1:${appPort}`);
  await expect(studentPage.getByText(/Masuk ke/)).toBeVisible({ timeout: 15_000 });
  await studentPage.locator("#app-username").fill("siti128");
  await studentPage.locator("#app-password").fill("rahasia-128");
  await studentPage.getByRole("button", { name: "Masuk", exact: true }).click();
  await expect(studentPage.getByRole("heading", { name: "Dashboard" })).toBeVisible();
  await studentPage.getByRole("button", { name: "Jadwal Ujian", exact: true }).click();
  await expect(studentPage.getByText("UTS Matematika X")).toBeVisible();
  await studentPage.getByRole("button", { name: "Mulai ujian", exact: true }).click();
  await studentPage.getByRole("dialog").getByRole("button", { name: "Lanjutkan" }).click();
  if (await studentPage.locator("#exam-start-token").isVisible().catch(() => false)) {
    await studentPage.locator("#exam-start-token").fill("TOKEN");
    await studentPage.getByRole("dialog").getByRole("button", { name: "Mulai ujian" }).click();
  }
  await expect(studentPage.getByText(/UJIAN BERLANGSUNG/i)).toBeVisible({ timeout: 15_000 });

  const adminCtx = await browser.newContext();
  const adminPage = await adminCtx.newPage();
  await adminPage.goto(`http://127.0.0.1:${appPort}`);
  await expect(adminPage.getByText(/Masuk ke/)).toBeVisible({ timeout: 15_000 });
  await adminPage.locator("#app-username").fill("admin");
  await adminPage.locator("#app-password").fill("password-kuat-123");
  await adminPage.getByRole("button", { name: "Masuk", exact: true }).click();
  await adminPage.getByRole("button", { name: "Status Peserta", exact: true }).click();
  await expect(adminPage.getByText("Siti Siswa")).toBeVisible({ timeout: 15_000 });
  adminPage.once("dialog", (dialog) => dialog.accept());
  await adminPage.getByRole("row", { name: /Siti Siswa/ }).getByRole("button", { name: "Blokir", exact: true }).click();
  await expect(adminPage.getByRole("table").getByText("Diblokir", { exact: true })).toBeVisible({
    timeout: 10_000,
  });
  adminPage.once("dialog", (dialog) => dialog.accept());
  await adminPage.getByRole("row", { name: /Siti Siswa/ }).getByRole("button", { name: "Reset login", exact: true }).click();
  await expect(
    adminPage.getByRole("row", { name: /Siti Siswa/ }).getByRole("button", { name: "Reset login", exact: true }),
  ).toHaveCount(0, { timeout: 10_000 });

  await studentCtx.close();
  await adminCtx.close();
});

test("lms materi panel smoke upload attachment", async ({ browser }) => {
  test.setTimeout(60_000);
  const ctx = await browser.newContext();
  const appPage = await ctx.newPage();
  await appPage.goto(`http://127.0.0.1:${appPort}`);
  await expect(appPage.getByText(/Masuk ke/)).toBeVisible({ timeout: 15_000 });
  await appPage.locator("#app-username").fill("admin");
  await appPage.locator("#app-password").fill("password-kuat-123");
  await appPage.getByRole("button", { name: "Masuk", exact: true }).click();
  await expect(appPage.getByRole("heading", { name: "Dashboard" })).toBeVisible();
  await appPage.getByRole("button", { name: "Materi & Tugas", exact: true }).click();
  await expect(appPage.getByRole("heading", { name: "Materi & tugas" })).toBeVisible();
  await appPage.getByRole("button", { name: "Materi", exact: true }).click();
  await appPage.locator("#lms-title").fill("Materi E2E");
  await appPage.locator("#lms-body").fill("Isi materi uji browser");
  await appPage.getByRole("button", { name: "Simpan materi" }).click();
  await expect(appPage.getByText("Materi E2E", { exact: true })).toBeVisible();
  await appPage
    .getByLabel("Lampiran materi Materi E2E")
    .setInputFiles({
      name: "ringkas.txt",
      mimeType: "text/plain",
      buffer: Buffer.from("lampiran e2e"),
    });
  await expect(appPage.getByText(/Unduh lampiran/)).toBeVisible({ timeout: 10_000 });
  await ctx.close();
});
