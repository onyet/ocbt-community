import { test, expect, request, type Page } from "@playwright/test";
import { spawn, type ChildProcess } from "node:child_process";
import { mkdtemp, rm, readFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import net from "node:net";
import { once } from "node:events";

// Layout guard: neighbouring buttons must either be visibly separated or form an
// intentional joined group. This walks every admin and teacher page.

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

async function api(ctx: Awaited<ReturnType<typeof request.newContext>>, csrf: string, method: string, url: string, data?: unknown) {
  const res = await ctx.fetch(url, {
    method,
    data: data === undefined ? undefined : JSON.stringify(data),
    headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf },
  });
  expect(res.ok(), `${method} ${url} -> ${res.status()} ${await res.text()}`).toBeTruthy();
  const text = await res.text();
  return text ? JSON.parse(text) : undefined;
}

test.beforeAll(async () => {
  test.setTimeout(120_000);
  dataDir = await mkdtemp(path.join(tmpdir(), "ocbt-layout-"));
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
    ["POST", "/api/setup", { schoolName: "SMA Tata Letak", timezone: "Asia/Jakarta", adminName: "Admin", username: "admin", password: "password-kuat-123" }],
    ["PUT", "/api/config", { host: "127.0.0.1", port: appPort }],
    ["POST", "/api/server/start", undefined],
  ] as const) {
    const res = await control.fetch(url, { method, data: data ? JSON.stringify(data) : undefined, headers: data ? { "Content-Type": "application/json" } : {} });
    expect(res.ok(), `${method} ${url} ${await res.text()}`).toBeTruthy();
  }
  appUrl = `http://127.0.0.1:${appPort}`;
  await expect.poll(async () => (await control.get("/api/status")).ok(), { timeout: 15_000 }).toBeTruthy();
  const ctx = await request.newContext({ baseURL: appUrl });
  const login = await (await ctx.post("/api/auth/login", { data: { username: "admin", password: "password-kuat-123" } })).json();
  const mk = async (kind: string, code: string, name: string) => (await api(ctx, login.csrf, "POST", `/api/admin/masters/${kind}`, { code, name })).id as number;
  const classId = await mk("class", "X-A", "Kelas X A");
  const roomId = await mk("room", "R-A", "Ruang A");
  const teacher = await api(ctx, login.csrf, "POST", "/api/admin/staff", { username: "guru1", displayName: "Guru Satu", role: "teacher", password: "password-staf-123" });
  await api(ctx, login.csrf, "POST", "/api/admin/students", { studentNumber: "001", username: "siswa001", displayName: "Siswa 001", password: "password-siswa-1", classId, roomId });
  const bank = await api(ctx, login.csrf, "POST", "/api/exams/banks", { code: "BNK-1", title: "Bank Satu", ownerUserId: teacher.id });
  await api(ctx, login.csrf, "POST", `/api/exams/banks/${bank.id}/questions`, {
    kind: "multiple-choice", prompt: "Berapakah 2 + 2?", weight: 1,
    options: [{ label: "A", content: "4", correct: true }, { label: "B", content: "5" }, { label: "C", content: "6" }],
  });
  const now = Date.now();
  await api(ctx, login.csrf, "POST", "/api/exams", {
    code: "UJ-1", title: "Ujian Satu", bankId: bank.id, durationMinutes: 60,
    startsAt: new Date(now - 5 * 60_000).toISOString(), endsAt: new Date(now + 2 * 3600_000).toISOString(), classIds: [classId], roomIds: [roomId],
  });
  await api(ctx, login.csrf, "POST", "/api/admin/announcements", { title: "Selamat datang", body: "<p>Halo</p>", audience: "external" });
  await ctx.post("/api/register", { data: { studentNumber: "900", displayName: "Calon Siswa", username: "calon900", password: "password-calon", classCode: "" } });
  await ctx.dispose();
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

type Offender = { parent: string; left: string; right: string; gap: number };

/** Adjacent buttons in the same container that are closer than `min` px but not an intentional joined group. */
async function touchingButtons(page: Page, min = 4): Promise<Offender[]> {
  return page.evaluate((minGap) => {
    const visible = (el: Element) => {
      const r = el.getBoundingClientRect();
      const s = getComputedStyle(el);
      return r.width > 0 && r.height > 0 && s.visibility !== "hidden" && s.display !== "none";
    };
    const buttons = Array.from(document.querySelectorAll("button, a[data-slot='button']")).filter(visible);
    const byParent = new Map<Element, Element[]>();
    for (const b of buttons) {
      const p = b.parentElement!;
      byParent.set(p, [...(byParent.get(p) ?? []), b]);
    }
    const found: { parent: string; left: string; right: string; gap: number }[] = [];
    for (const [parent, list] of byParent) {
      if (parent.closest("[data-button-group], .rte-toolbar, .pager-numbers")) continue;
      for (let i = 1; i < list.length; i++) {
        const a = list[i - 1].getBoundingClientRect();
        const b = list[i].getBoundingClientRect();
        const overlap = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
        const gap = b.left - a.right;
        if (overlap > Math.min(a.height, b.height) * 0.5 && gap < minGap && gap > -1) {
          found.push({
            parent: `${parent.tagName.toLowerCase()}.${(parent.className || "").toString().replace(/\s+/g, ".")}`,
            left: (list[i - 1].textContent || list[i - 1].getAttribute("aria-label") || "").trim(),
            right: (list[i].textContent || list[i].getAttribute("aria-label") || "").trim(),
            gap: Math.round(gap * 10) / 10,
          });
        }
      }
    }
    return found;
  }, min);
}

const visited: string[] = [];
const missingIcons: Record<string, string[]> = {};

/** Visible labelled buttons that render no icon. Sidebar entries and the inline file picker link are exempt. */
async function iconlessButtons(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const vis = (el: Element) => {
      const r = el.getBoundingClientRect();
      const st = getComputedStyle(el);
      return r.width > 0 && r.height > 0 && st.visibility !== "hidden" && st.display !== "none";
    };
    return Array.from(document.querySelectorAll("button, a[data-slot='button']"))
      .filter(vis)
      .filter((b) => !b.querySelector("svg") && (b.textContent || "").trim())
      .filter((b) => !b.closest(".rte-toolbar, .pager-numbers, .school-sidebar, [data-icon-optional]"))
      .map((b) => (b.textContent || "").trim())
      .filter((t) => t !== "pilih dari komputer" && !/^\d+$/.test(t));
  });
}

async function visitAll(page: Page, user: string, password: string) {
  await page.goto(appUrl);
  await page.locator("#app-username").fill(user);
  await page.locator("#app-password").fill(password);
  await page.getByRole("button", { name: "Masuk", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Dashboard" })).toBeVisible();
  const offenders: Record<string, Offender[]> = {};
  await page.evaluate(() => document.querySelectorAll(".school-sidebar details").forEach((d) => ((d as HTMLDetailsElement).open = true)));
  const labels = await page.locator(".school-sidebar button").allInnerTexts();
  visited.length = 0;
  for (const raw of labels) {
    const label = raw.trim();
    if (!label) continue;
    const button = page.locator(".school-sidebar button", { hasText: label }).first();
    if (!(await button.isVisible())) continue;
    await button.click();
    await page.waitForTimeout(250);
    visited.push(label);
    const found = await touchingButtons(page);
    if (found.length) offenders[label] = found;
    const bare = await iconlessButtons(page);
    if (bare.length) missingIcons[`${user}: ${label}`] = [...new Set(bare)];
  }
  return offenders;
}

test("admin pages never render touching buttons", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  const offenders = await visitAll(page, "admin", "password-kuat-123");
  console.log("admin pages:", visited.join(" | "));
  expect(offenders, JSON.stringify(offenders, null, 2)).toEqual({});
  expect(missingIcons, "action buttons without an icon").toEqual({});
});

test("teacher pages never render touching buttons", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  const offenders = await visitAll(page, "guru1", "password-staf-123");
  expect(offenders, JSON.stringify(offenders, null, 2)).toEqual({});
  expect(missingIcons, "action buttons without an icon").toEqual({});
});
