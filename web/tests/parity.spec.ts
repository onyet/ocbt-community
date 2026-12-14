import { test, expect, request, type APIRequestContext, type Page } from "@playwright/test";
import { spawn, type ChildProcess } from "node:child_process";
import { mkdtemp, rm, readFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import net from "node:net";
import { once } from "node:events";

// Product-Parity flows (Excel/DOCX import, copy bank, proctor activation,
// sanitised announcements, materi comments, answer printing). The server is
// seeded through the public HTTP API so each spec only drives the UI it covers.

const binary = path.resolve(
  import.meta.dirname,
  "../../bin",
  process.platform === "win32" ? "ocbt.exe" : "ocbt",
);
const fixtures = path.resolve(import.meta.dirname, "fixtures");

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
const ids: Record<string, number> = {};

type Client = { ctx: APIRequestContext; csrf: string };

async function login(username: string, password: string): Promise<Client> {
  const ctx = await request.newContext({ baseURL: appUrl });
  const res = await ctx.post("/api/auth/login", { data: { username, password } });
  expect(res.ok(), `login ${username}`).toBeTruthy();
  const body = await res.json();
  return { ctx, csrf: body.csrf as string };
}

async function call(c: Client, method: string, url: string, data?: unknown) {
  const res = await c.ctx.fetch(url, {
    method,
    data: data === undefined ? undefined : JSON.stringify(data),
    headers: { "Content-Type": "application/json", "X-CSRF-Token": c.csrf },
  });
  return res;
}

async function ok<T = any>(c: Client, method: string, url: string, data?: unknown): Promise<T> {
  const res = await call(c, method, url, data);
  expect(res.ok(), `${method} ${url} -> ${res.status()} ${await res.text()}`).toBeTruthy();
  const text = await res.text();
  return (text ? JSON.parse(text) : undefined) as T;
}

async function uiLogin(page: Page, username: string, password: string) {
  await page.goto(appUrl);
  await expect(page.getByText(/Masuk ke/)).toBeVisible({ timeout: 15_000 });
  await page.locator("#app-username").fill(username);
  await page.locator("#app-password").fill(password);
  await page.getByRole("button", { name: "Masuk", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Dashboard" })).toBeVisible();
}

test.describe.configure({ mode: "serial" });

test.beforeAll(async () => {
  test.setTimeout(120_000);
  dataDir = await mkdtemp(path.join(tmpdir(), "ocbt-parity-"));
  const controlPort = await freePort();
  const appPort = await freePort();
  child = spawn(binary, ["dashboard", "--no-browser", "--data-dir", dataDir, "--control-port", String(controlPort)], {
    stdio: ["ignore", "pipe", "pipe"],
  });
  let output = "";
  child.stdout!.on("data", (b) => (output += b.toString()));
  child.stderr!.on("data", () => {});
  await expect.poll(() => output, { timeout: 15_000 }).toContain("#token=");
  const info = JSON.parse(await readFile(path.join(dataDir, "control.json"), "utf8"));
  const control = await request.newContext({ baseURL: info.url, extraHTTPHeaders: { Authorization: `Bearer ${info.token}` } });
  for (const [method, url, data] of [
    ["POST", "/api/setup", { schoolName: "SMA Paritas", timezone: "Asia/Jakarta", adminName: "Admin", username: "admin", password: "password-kuat-123" }],
    ["PUT", "/api/config", { host: "127.0.0.1", port: appPort }],
    ["POST", "/api/server/start", undefined],
  ] as const) {
    const res = await control.fetch(url, { method, data: data ? JSON.stringify(data) : undefined, headers: data ? { "Content-Type": "application/json" } : {} });
    expect(res.ok(), `${method} ${url} ${await res.text()}`).toBeTruthy();
  }
  appUrl = `http://127.0.0.1:${appPort}`;
  await expect.poll(async () => (await control.get("/api/status")).ok(), { timeout: 15_000 }).toBeTruthy();

  const admin = await login("admin", "password-kuat-123");
  const mk = async (kind: string, code: string, name: string) =>
    (await ok(admin, "POST", `/api/admin/masters/${kind}`, { code, name })).id as number;
  ids.class = await mk("class", "X-A", "Kelas X A");
  ids.roomA = await mk("room", "R-A", "Ruang A");
  ids.roomB = await mk("room", "R-B", "Ruang B");
  const staff = async (username: string, role: string) =>
    (await ok(admin, "POST", "/api/admin/staff", { username, displayName: username, role, password: "password-staf-123" })).id as number;
  ids.teacher = await staff("guru1", "teacher");
  ids.proctorA = await staff("prokA", "proctor");
  ids.proctorB = await staff("prokB", "proctor");
  await ok(admin, "PUT", `/api/admin/staff/${ids.proctorA}/rooms`, { roomIds: [ids.roomA] });
  await ok(admin, "PUT", `/api/admin/staff/${ids.proctorB}/rooms`, { roomIds: [ids.roomB] });
  for (const [n, room] of [["001", ids.roomA], ["002", ids.roomB]] as const) {
    await ok(admin, "POST", "/api/admin/students", {
      studentNumber: n, username: `siswa${n}`, displayName: `Siswa ${n}`, password: "password-siswa-1", classId: ids.class, roomId: room,
    });
  }
  const bank = await ok(admin, "POST", "/api/exams/banks", { code: "BNK-SEED", title: "Bank Seed", ownerUserId: ids.teacher });
  ids.seedBank = bank.id;
  await ok(admin, "POST", `/api/exams/banks/${bank.id}/questions`, {
    kind: "multiple-choice", prompt: "Berapakah 2 + 2?", weight: 1,
    options: [{ label: "A", content: "4", correct: true }, { label: "B", content: "5" }, { label: "C", content: "6" }],
  });
  const now = Date.now();
  for (const [code, room] of [["UJ-A", ids.roomA], ["UJ-B", ids.roomB]] as const) {
    const exam = await ok(admin, "POST", "/api/exams", {
      code, title: `Ujian ${code}`, bankId: bank.id, durationMinutes: 60,
      startsAt: new Date(now - 5 * 60_000).toISOString(), endsAt: new Date(now + 2 * 3600_000).toISOString(),
      classIds: [ids.class], roomIds: [room],
    });
    ids[code] = exam.id;
  }
  await admin.ctx.dispose();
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

async function importThroughUI(page: Page, bankCode: string, format: string, file: string, expectedRows: string) {
  await page.getByRole("button", { name: "Daftar Bank Soal" }).click();
  const row = page.getByRole("row", { name: new RegExp(bankCode) });
  await row.getByRole("button", { name: "Impor soal" }).click();
  await page.locator("#import-format").selectOption(format);
  await page.locator("#candy-file").setInputFiles(path.join(fixtures, file));
  await expect(page.getByText(expectedRows)).toBeVisible({ timeout: 10_000 });
  await page.getByRole("button", { name: "Terapkan ke bank draf" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

test("admin imports questions from Excel with preview and commit", async ({ page }) => {
  const admin = await login("admin", "password-kuat-123");
  const bank = await ok(admin, "POST", "/api/exams/banks", { code: "IMP-XLSX", title: "Impor Excel", ownerUserId: ids.teacher });
  await uiLogin(page, "admin", "password-kuat-123");
  await importThroughUI(page, "IMP-XLSX", "excel", "soal.xlsx", "3 siap impor · 0 error");
  const questions = await ok<any[]>(admin, "GET", `/api/exams/banks/${bank.id}/questions`);
  expect(questions).toHaveLength(3);
  expect(questions.map((q) => q.kind)).toEqual(["multiple-choice", "multiple-choice", "essay"]);
  expect(questions[0].options.filter((o: any) => o.correct)).toHaveLength(1);
  await admin.ctx.dispose();
});

test("admin imports questions from DOCX with preview and commit", async ({ page }) => {
  const admin = await login("admin", "password-kuat-123");
  const bank = await ok(admin, "POST", "/api/exams/banks", { code: "IMP-DOCX", title: "Impor Word", ownerUserId: ids.teacher });
  await uiLogin(page, "admin", "password-kuat-123");
  await importThroughUI(page, "IMP-DOCX", "docx", "soal.docx", "2 siap impor · 0 error");
  const questions = await ok<any[]>(admin, "GET", `/api/exams/banks/${bank.id}/questions`);
  expect(questions).toHaveLength(2);
  expect(questions[1].options.find((o: any) => o.correct).label).toBe("B");
  await admin.ctx.dispose();
});

test("teacher copies a bank and the copy keeps its questions", async ({ page }) => {
  await uiLogin(page, "guru1", "password-staf-123");
  await page.getByRole("button", { name: "Bank Soal", exact: true }).click();
  const prompts: string[] = [];
  page.on("dialog", async (dialog) => {
    prompts.push(dialog.message());
    await dialog.accept(dialog.defaultValue()); // accept the suggested defaults
  });
  await page.getByRole("row", { name: /BNK-SEED/ }).getByRole("button", { name: "Salin bank" }).click();
  await expect(page.getByRole("row", { name: /BNK-SEED-SALIN/ })).toBeVisible({ timeout: 10_000 });
  expect(prompts).toEqual(["Kode bank salinan", "Judul bank salinan"]);
  const teacher = await login("guru1", "password-staf-123");
  const banks = await ok<any[]>(teacher, "GET", "/api/exams/banks");
  const copy = banks.find((b) => b.code === "BNK-SEED-SALIN");
  expect(copy).toBeTruthy();
  const questions = await ok<any[]>(teacher, "GET", `/api/exams/banks/${copy.id}/questions`);
  expect(questions).toHaveLength(1);
  expect(questions[0].prompt).toBe("Berapakah 2 + 2?");
  // Another teacher must not be able to copy this bank.
  const admin = await login("admin", "password-kuat-123");
  await ok(admin, "POST", "/api/admin/staff", { username: "guru2", displayName: "Guru 2", role: "teacher", password: "password-staf-123" });
  const other = await login("guru2", "password-staf-123");
  const denied = await call(other, "POST", `/api/exams/banks/${ids.seedBank}/copy`, { code: "X", title: "Curian", subjectId: null, ownerUserId: 0 });
  expect(denied.ok()).toBeFalsy();
  for (const c of [teacher, admin, other]) await c.ctx.dispose();
});

test("proctor only sees and activates schedules in the assigned room", async ({ page }) => {
  await uiLogin(page, "prokA", "password-staf-123");
  await page.getByRole("button", { name: "Jadwal Ujian", exact: true }).click();
  await expect(page.getByText("Ujian UJ-A", { exact: true })).toBeVisible();
  await expect(page.getByText("Ujian UJ-B", { exact: true })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Tambah jadwal" })).toHaveCount(0);
  page.once("dialog", (dialog) => dialog.accept());
  await page.getByRole("button", { name: "Aktifkan ujian" }).click();
  await expect(page.getByRole("table").getByText("Aktif", { exact: true })).toBeVisible({ timeout: 10_000 });
  // API level: the other room's exam stays out of reach.
  const proctor = await login("prokA", "password-staf-123");
  const res = await call(proctor, "POST", `/api/exams/${ids["UJ-B"]}/publish`);
  expect(res.ok()).toBeFalsy();
  const list = await ok<any[]>(proctor, "GET", "/api/exams");
  expect(list.map((e) => e.code)).toEqual(["UJ-A"]);
  await proctor.ctx.dispose();
});

test("announcement HTML is sanitised before students see it", async ({ page }) => {
  const admin = await login("admin", "password-kuat-123");
  await ok(admin, "POST", "/api/admin/announcements", {
    title: "Info penting",
    body: '<p><strong>Penting:</strong> ujian dimulai.</p><script>window.__xss=1</script><img src=x onerror="window.__xss=2"><a href="javascript:window.__xss=3">klik</a>',
    audience: "external",
  });
  const dialogs: string[] = [];
  page.on("dialog", (d) => {
    dialogs.push(d.message());
    void d.dismiss();
  });
  await uiLogin(page, "siswa001", "password-siswa-1");
  await page.getByRole("button", { name: "Pengumuman", exact: true }).click();
  const body = page.locator(".announcement-body").first();
  await expect(body.locator("strong")).toHaveText("Penting:");
  const html = await body.innerHTML();
  expect(html).not.toMatch(/<script/i);
  expect(html).not.toMatch(/onerror/i);
  expect(html).not.toMatch(/javascript:/i);
  expect(await page.evaluate(() => (window as any).__xss)).toBeUndefined();
  expect(dialogs).toEqual([]);
  await admin.ctx.dispose();
});

test("students comment on materi in their class and others cannot", async ({ page }) => {
  const admin = await login("admin", "password-kuat-123");
  const materi = await ok(admin, "POST", "/api/materi", { title: "Materi Komentar", body: "Isi materi", classId: ids.class });
  await uiLogin(page, "siswa001", "password-siswa-1");
  await page.getByRole("button", { name: "Materi & Tugas", exact: true }).click();
  await expect(page.getByText("Materi Komentar", { exact: true })).toBeVisible();
  await page.getByLabel("Komentar untuk Materi Komentar").fill("Apakah ada contoh soal?");
  await page.getByRole("button", { name: "Kirim", exact: true }).click();
  await expect(page.getByText("Apakah ada contoh soal?")).toBeVisible({ timeout: 10_000 });
  const comments = await ok<any[]>(admin, "GET", `/api/materi/${materi.id}/comments`);
  expect(comments).toHaveLength(1);
  expect(comments[0].authorName).toBe("Siswa 001");
  // A teacher who does not own the materi is rejected.
  const other = await login("guru1", "password-staf-123");
  expect((await call(other, "GET", `/api/materi/${materi.id}/comments`)).ok()).toBeFalsy();
  await other.ctx.dispose();
  await admin.ctx.dispose();
});

test("printing a participant's answers is limited to admin and the bank owner", async () => {
  const admin = await login("admin", "password-kuat-123");
  const student = await login("siswa001", "password-siswa-1");
  const clientId = "e2e-client-1";
  const attempt = await ok(student, "POST", `/api/student/exams/${ids["UJ-A"]}/start`, { clientId });
  const detail = await ok(student, "GET", `/api/student/attempts/${attempt.id}?clientId=${clientId}`);
  const question = detail.questions[0];
  await ok(student, "PUT", `/api/student/attempts/${attempt.id}/answers`, {
    questionId: question.id, answer: question.options[0].label, revision: 1, idempotencyKey: "k-1", clientId,
  });
  await ok(student, "POST", `/api/student/attempts/${attempt.id}/submit`, { clientId });

  const printed = await ok(admin, "GET", `/api/print/jawaban?attemptId=${attempt.id}&keys=1`);
  expect(printed.html).toContain("Siswa 001");
  expect(printed.html).toContain("Kunci:");
  // Proctors may see status but never participant answers or keys, in or out of their room.
  const inRoom = await login("prokA", "password-staf-123");
  expect((await call(inRoom, "GET", `/api/print/jawaban?attemptId=${attempt.id}&keys=1`)).status()).toBe(403);
  const outRoom = await login("prokB", "password-staf-123");
  expect((await call(outRoom, "GET", `/api/print/jawaban?attemptId=${attempt.id}`)).status()).toBe(403);
  const otherTeacher = await login("guru2", "password-staf-123");
  expect((await call(otherTeacher, "GET", `/api/print/jawaban?attemptId=${attempt.id}`)).ok()).toBeFalsy();
  const owner = await login("guru1", "password-staf-123");
  const ownerDoc = await ok(owner, "GET", `/api/print/jawaban?attemptId=${attempt.id}&keys=1`);
  expect(ownerDoc.html).toContain("Kunci:");
  expect((await call(student, "GET", `/api/print/jawaban?attemptId=${attempt.id}`)).ok()).toBeFalsy();
  for (const c of [admin, student, inRoom, outRoom, otherTeacher, owner]) await c.ctx.dispose();
});

test("admin builds a bank, a question and a schedule through the dialogs", async ({ page }) => {
  await uiLogin(page, "admin", "password-kuat-123");
  await page.getByRole("button", { name: "Daftar Bank Soal" }).click();
  await page.getByRole("button", { name: "Tambah bank soal" }).click();
  await page.locator("#bank-code").fill("BNK-UI");
  await page.locator("#bank-title").fill("Bank dari UI");
  await page.getByRole("button", { name: "Buat bank" }).click();
  const row = page.getByRole("row", { name: /BNK-UI/ });
  await expect(row).toBeVisible({ timeout: 10_000 });

  await row.getByRole("button", { name: "Tambah soal" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.locator("#question-prompt").fill("Ibu kota Indonesia adalah?");
  await dialog.locator("#option-a").fill("Jakarta");
  await dialog.locator("#option-b").fill("Bandung");
  await dialog.locator("#option-c").fill("Surabaya");
  await dialog.locator("#option-d").fill("Medan");
  await dialog.locator("#option-e").fill("Makassar");
  await dialog.getByRole("button", { name: "Tambah soal" }).click();
  await expect(page.getByRole("dialog")).toBeHidden({ timeout: 10_000 });
  await row.getByRole("button", { name: "Lihat soal" }).click();
  await expect(page.getByText("Ibu kota Indonesia adalah?")).toBeVisible();

  await page.getByRole("button", { name: "Jadwal Ujian", exact: true }).click();
  await page.getByRole("button", { name: "Tambah jadwal" }).click();
  await page.locator("#exam-code").fill("UJ-UI");
  await page.locator("#exam-title").fill("Ujian dari UI");
  await page.locator("#exam-bank").selectOption({ label: "Bank dari UI" });
  await page.getByLabel("Kelas X A").check();
  await page.getByRole("button", { name: "Simpan draf" }).click();
  await expect(page.getByRole("dialog")).toBeHidden({ timeout: 10_000 });
  await expect(page.getByRole("row", { name: /UJ-UI/ })).toBeVisible();

  const admin = await login("admin", "password-kuat-123");
  const exams = await ok<any[]>(admin, "GET", "/api/exams");
  const created = exams.find((e) => e.code === "UJ-UI");
  expect(created?.status).toBe("draft");
  const banks = await ok<any[]>(admin, "GET", "/api/exams/banks");
  const bank = banks.find((b) => b.code === "BNK-UI");
  const questions = await ok<any[]>(admin, "GET", `/api/exams/banks/${bank.id}/questions`);
  expect(questions).toHaveLength(1);
  expect(questions[0].options.find((o: any) => o.correct)?.content).toBe("Jakarta");
  await admin.ctx.dispose();
});

test("admin bulk-imports master data with a per-row preview", async ({ page }) => {
  await uiLogin(page, "admin", "password-kuat-123");
  await page.getByRole("button", { name: "Ruang", exact: true }).click();
  await page.getByRole("button", { name: "Impor CSV/Excel" }).click();
  const csv = "kode;nama\nR-A;Ruang A (sudah ada)\nR-IMP1;Ruang Impor 1\nR-IMP2;Ruang Impor 2\n;Tanpa kode\nR-IMP1;Dobel\n";
  await page.locator("#master-import-file").setInputFiles({ name: "ruang.csv", mimeType: "text/csv", buffer: Buffer.from(csv) });
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("row", { name: /R-A.*Sudah ada/ })).toBeVisible({ timeout: 10_000 });
  await expect(dialog.getByRole("row", { name: /R-IMP1.*Baru/ })).toBeVisible();
  await expect(dialog.getByRole("row", { name: /Tanpa kode.*Galat/ })).toBeVisible();
  await expect(dialog.getByRole("row", { name: /Dobel.*kode dobel/ })).toBeVisible();
  await dialog.getByRole("button", { name: "Terapkan 2 data baru" }).click();
  await expect(dialog.getByText("Selesai: 2 ditambahkan, 0 dilewati")).toBeVisible({ timeout: 10_000 });

  const admin = await login("admin", "password-kuat-123");
  const rooms = await ok<any[]>(admin, "GET", "/api/admin/masters/room");
  expect(rooms.map((r) => r.code).sort()).toEqual(["R-A", "R-B", "R-IMP1", "R-IMP2"]);
  await admin.ctx.dispose();
});

test("materi and tugas use the rich text editor and the server strips hostile markup", async ({ page }) => {
  await uiLogin(page, "admin", "password-kuat-123");
  await page.getByRole("button", { name: "Materi & Tugas", exact: true }).click();
  await page.locator("#lms-title").fill("Materi Terformat");
  await page.locator("#lms-body").click();
  await page.getByRole("button", { name: "Daftar poin" }).click();
  await page.keyboard.type("Butir satu ");
  await page.getByRole("button", { name: "Tebal" }).click();
  await page.keyboard.type("penting");
  await expect(page.locator("#lms-body li :is(b, strong)")).toHaveText("penting");
  await page.getByRole("button", { name: "Simpan materi" }).click();
  const card = page.locator("li", { hasText: "Materi Terformat" });
  await expect(card.locator(".lms-body li :is(b, strong)")).toHaveText("penting", { timeout: 10_000 });
  await expect(card.locator(".lms-body li")).toContainText("Butir satu");
  // The tugas form relabels the editor.
  await page.getByRole("button", { name: "Tugas", exact: true }).click();
  await expect(page.getByRole("textbox", { name: "Petunjuk tugas" })).toBeVisible();

  const admin = await login("admin", "password-kuat-123");
  await ok(admin, "POST", "/api/materi", {
    title: "Materi Berbahaya",
    body: '<p onclick="x()">Halo</p><script>window.__xss=1</script><img src="http://evil/p.png" onerror="y()"><a href="javascript:alert(1)">klik</a>',
  });
  await ok(admin, "POST", "/api/tugas", { title: "Tugas Teks Lama", body: "Baris satu\nBaris dua", dueAt: "2030-01-01T00:00:00+07:00" });
  const student = await login("siswa001", "password-siswa-1");
  const list = await ok<any[]>(student, "GET", "/api/materi");
  const hostile = list.find((m) => m.title === "Materi Berbahaya").body as string;
  expect(hostile).toContain("Halo");
  expect(hostile).not.toMatch(/script|onclick|onerror|<img|javascript:/i);
  const tugas = await ok<any[]>(student, "GET", "/api/tugas");
  expect(tugas.find((t) => t.title === "Tugas Teks Lama").body).toBe("<p>Baris satu<br>Baris dua</p>");
  await student.ctx.dispose();
  await admin.ctx.dispose();
});

test("teacher records a whole class sheet and the recap shows names", async ({ page }) => {
  await uiLogin(page, "guru1", "password-staf-123");
  await page.getByRole("button", { name: "Absensi", exact: true }).click();
  // Without a class the page asks for one instead of showing raw IDs.
  await expect(page.getByText("Belum ada absensi pada tanggal ini")).toBeVisible();
  await page.locator("#abs-class").selectOption({ index: 1 });
  const row = page.locator("tbody tr", { hasText: "Siswa 001" });
  await expect(row).toBeVisible();
  await expect(page.getByRole("button", { name: "Simpan absensi" })).toBeDisabled();
  await row.getByRole("radio", { name: "Sakit" }).click();
  await row.getByLabel("Catatan Siswa 001").fill("Demam");
  await expect(page.getByText("1 perubahan belum disimpan")).toBeVisible();
  await page.getByRole("button", { name: "Simpan absensi" }).click();
  await expect(page.getByText("Absensi 1 siswa tersimpan.")).toBeVisible({ timeout: 10_000 });
  await expect(page.getByRole("list", { name: "Ringkasan kehadiran" }).locator('li[data-status="sakit"] strong')).toHaveText("1");
  // Persisted: reload and the radio is still set.
  await page.reload();
  await page.getByRole("button", { name: "Absensi", exact: true }).click();
  await page.locator("#abs-class").selectOption({ index: 1 });
  await expect(page.locator("tbody tr", { hasText: "Siswa 001" }).getByRole("radio", { name: "Sakit" })).toHaveAttribute("aria-checked", "true");
  await expect(page.locator("tbody tr", { hasText: "Siswa 001" }).getByLabel("Catatan Siswa 001")).toHaveValue("Demam");
  // School-wide recap lists the student by name.
  await page.locator("#abs-class").selectOption("");
  await expect(page.locator("tbody tr", { hasText: "Siswa 001" })).toContainText("sakit");
  // Bulk "all present" only fills students that have no status yet.
  await page.locator("#abs-class").selectOption({ index: 1 });
  await page.getByRole("button", { name: "Tandai semua hadir" }).click();
  await expect(page.locator("tbody tr", { hasText: "Siswa 001" }).getByRole("radio", { name: "Sakit" })).toHaveAttribute("aria-checked", "true");
});

test("the open page survives a reload and the back button", async ({ page }) => {
  await uiLogin(page, "admin", "password-kuat-123");
  await page.getByRole("button", { name: "Absensi", exact: true }).click();
  await expect(page).toHaveURL(/#\/absensi$/);
  await page.reload();
  await expect(page.getByRole("heading", { name: "Absensi Harian" })).toBeVisible();
  // Master data remembers which kind is open.
  await page.locator(".school-sidebar button", { hasText: "Ruang" }).first().click();
  await expect(page).toHaveURL(/#\/master\/room$/);
  await page.reload();
  await expect(page.getByRole("heading", { name: "Ruang", exact: true })).toBeVisible();
  await expect(page.locator(".school-sidebar button[aria-current='page']")).toHaveText(/Ruang/);
  // Back goes to the previous page, forward returns.
  await page.goBack();
  await expect(page.getByRole("heading", { name: "Absensi Harian" })).toBeVisible();
  await page.goForward();
  await expect(page.getByRole("heading", { name: "Ruang", exact: true })).toBeVisible();
  // An unknown page falls back to the dashboard instead of a blank screen.
  await page.evaluate(() => (location.hash = "#/tidak-ada"));
  await expect(page.getByRole("heading", { name: "Dashboard" })).toBeVisible();
  // Logging out forgets the page.
  await page.getByRole("button", { name: "Keluar" }).click();
  await expect(page.locator("#app-username")).toBeVisible();
  expect(await page.evaluate(() => location.hash)).toBe("");
});

test("a student cannot open a staff page by editing the URL", async ({ page }) => {
  await uiLogin(page, "siswa001", "password-siswa-1");
  await page.evaluate(() => (location.hash = "#/absensi"));
  await expect(page.getByRole("heading", { name: "Dashboard" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Absensi Harian" })).toHaveCount(0);
});

test("admin inserts an inline image into an announcement and only the audience can load it", async ({ page }) => {
  // 1x1 transparent PNG
  const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==", "base64");
  await uiLogin(page, "admin", "password-kuat-123");
  await page.getByRole("button", { name: "Pengumuman", exact: true }).click();
  await page.locator("#announcement-title").fill("Denah ruang ujian");
  await page.locator("#announcement-audience").selectOption("external");
  await page.locator("#announcement-body-file").setInputFiles({ name: "denah.png", mimeType: "image/png", buffer: png });
  await expect(page.locator("#announcement-body img")).toHaveAttribute("src", /\/api\/announcements\/images\/\d+/, { timeout: 10_000 });
  await expect(page.getByRole("region", { name: "Gambar pada pengumuman" }).getByText("denah", { exact: true })).toBeVisible();
  await page.locator("#announcement-body").click();
  await page.keyboard.press("Control+End");
  await page.getByRole("button", { name: "Tebal" }).click();
  await page.keyboard.type("Lihat denah di atas.");
  await expect(page.locator("#announcement-body :is(b, strong)")).toHaveText("Lihat denah di atas.");
  await page.getByRole("button", { name: "Terbitkan" }).click();
  await expect(page.getByText("Pengumuman berhasil diterbitkan.")).toBeVisible({ timeout: 10_000 });
  const rendered = page.locator(".announcement-body img").first();
  await expect(rendered).toBeVisible();
  expect(await rendered.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth)).toBe(1);

  const student = await login("siswa001", "password-siswa-1");
  const list = await ok<any[]>(student, "GET", "/api/announcements");
  const src = /src="(\/api\/announcements\/images\/\d+)"/.exec(list.find((a) => a.title === "Denah ruang ujian")?.body ?? "")?.[1];
  expect(src).toBeTruthy();
  const seen = await student.ctx.get(src!);
  expect(seen.status()).toBe(200);
  expect(seen.headers()["content-type"]).toBe("image/png");
  const teacher = await login("guru1", "password-staf-123");
  expect((await teacher.ctx.get(src!)).status()).toBe(404);
  const anonymous = await request.newContext({ baseURL: appUrl });
  expect((await anonymous.get(src!)).status()).toBe(401);
  // Hostile upload: SVG is refused by content, whatever the name says.
  const admin = await login("admin", "password-kuat-123");
  const svg = await admin.ctx.post("/api/admin/announcements/images", {
    headers: { "X-CSRF-Token": admin.csrf },
    multipart: { file: { name: "x.png", mimeType: "image/png", buffer: Buffer.from('<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>') } },
  });
  expect(svg.status()).toBe(400);
  for (const c of [student, teacher, admin]) await c.ctx.dispose();
  await anonymous.dispose();
});

test("admin hides and reopens the public registration form", async ({ page }) => {
  const student = await request.newContext({ baseURL: appUrl });
  const form = { studentNumber: "777", displayName: "Calon Tujuh", username: "calon777", password: "password-calon", classCode: "" };
  await page.goto(appUrl);
  await expect(page.getByText("Registrasi calon siswa")).toBeVisible();

  await uiLogin(page, "admin", "password-kuat-123");
  await page.getByRole("button", { name: "Registrasi", exact: true }).click();
  const toggle = page.getByRole("switch");
  await expect(toggle).toBeChecked();
  await toggle.click();
  await expect(page.getByText("Registrasi ditutup")).toBeVisible();

  // The form disappears from the login page and the server refuses new requests.
  const anonymous = await page.context().browser()!.newPage();
  await anonymous.goto(appUrl);
  await expect(anonymous.getByText(/Masuk ke/)).toBeVisible();
  await expect(anonymous.getByText("Registrasi calon siswa")).toHaveCount(0);
  await anonymous.close();
  const refused = await student.post("/api/register", { data: form });
  expect(refused.status()).toBe(403);

  await toggle.click();
  await expect(page.getByText("Registrasi dibuka")).toBeVisible();
  expect((await student.post("/api/register", { data: form })).status()).toBe(201);
  await student.dispose();
});
