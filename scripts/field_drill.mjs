// Repeatable local field drill (plan item G2/G3 rehearsal) using the real binary:
//   1. port conflict is reported and recoverable
//   2. backup -> mutate -> stop -> `ocbt restore` -> restart with TLS
//   3. restored data matches the backup, HTTPS serves, session cookie is Secure
// It runs on one machine over loopback, so it does NOT prove a second LAN device,
// Windows/Ubuntu behaviour, or disk-full handling. Run: node scripts/field_drill.mjs
import { spawn, spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync, existsSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import net from "node:net";
import http from "node:http";
import https from "node:https";
import { fileURLToPath } from "node:url";
import { once } from "node:events";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const binary = path.join(root, "bin", process.platform === "win32" ? "ocbt.exe" : "ocbt");
if (!existsSync(binary)) {
  console.error("bin/ocbt tidak ada; jalankan `node scripts/build.mjs` dahulu");
  process.exit(2);
}
const results = [];
const check = (name, ok, detail = "") => {
  results.push({ name, ok });
  console.log(`${ok ? "PASS" : "FAIL"}  ${name}${detail ? " — " + detail : ""}`);
};
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function freePort() {
  const s = net.createServer();
  s.listen(0, "127.0.0.1");
  await once(s, "listening");
  const port = s.address().port;
  s.close();
  await once(s, "close");
  return port;
}

const dataDir = mkdtempSync(path.join(tmpdir(), "ocbt-drill-"));
let child;
async function boot(command, controlPort, extra = []) {
  child = spawn(binary, [command, "--no-browser", "--data-dir", dataDir, "--control-port", String(controlPort), ...extra], { stdio: ["ignore", "pipe", "pipe"] });
  let out = "";
  child.stdout.on("data", (b) => (out += b));
  child.stderr.on("data", (b) => (out += b));
  const deadline = Date.now() + 20000;
  while (Date.now() < deadline && !existsSync(path.join(dataDir, "control.json"))) await sleep(100);
  await sleep(300);
  const info = JSON.parse(readFileSync(path.join(dataDir, "control.json"), "utf8"));
  return { info, out: () => out };
}
async function stop() {
  if (child && child.exitCode === null) {
    const exited = once(child, "exit");
    child.kill("SIGTERM");
    await exited;
  }
  child = undefined;
}

async function control(info, method, url, body) {
  return fetch(info.url + url, {
    method,
    headers: { Authorization: `Bearer ${info.token}`, "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
}

class App {
  constructor(base, agent) {
    this.base = base;
    this.agent = agent;
    this.cookie = "";
    this.csrf = "";
    this.setCookie = [];
  }
  raw(method, url, body) {
    return new Promise((resolve, reject) => {
      const u = new URL(this.base + url);
      const headers = { "Content-Type": "application/json", Cookie: this.cookie, "X-CSRF-Token": this.csrf };
      const payload = body ? JSON.stringify(body) : undefined;
      if (payload) headers["Content-Length"] = Buffer.byteLength(payload);
      const lib = u.protocol === "https:" ? https : http;
      const req = lib.request(u, { method, headers, rejectUnauthorized: false }, (res) => {
        let data = "";
        res.on("data", (c) => (data += c));
        res.on("end", () => resolve({ status: res.statusCode, headers: res.headers, body: data }));
      });
      req.on("error", reject);
      if (payload) req.write(payload);
      req.end();
    });
  }
  async login(user, pass) {
    const res = await this.raw("POST", "/api/auth/login", { username: user, password: pass });
    if (res.status !== 200) throw new Error(`login ${res.status} ${res.body}`);
    this.setCookie = res.headers["set-cookie"] || [];
    this.cookie = this.setCookie.map((c) => c.split(";")[0]).join("; ");
    this.csrf = JSON.parse(res.body).csrf;
    return res;
  }
  async json(method, url, body) {
    const res = await this.raw(method, url, body);
    if (res.status >= 300) throw new Error(`${method} ${url} -> ${res.status} ${res.body}`);
    return res.body ? JSON.parse(res.body) : undefined;
  }
}

try {
  // --- 1. Port conflict ---------------------------------------------------
  const controlPort = await freePort();
  const busyPort = await freePort();
  const holder = net.createServer();
  holder.listen(busyPort, "127.0.0.1");
  await once(holder, "listening");
  let { info } = await boot("dashboard", controlPort);
  let res = await control(info, "POST", "/api/setup", { schoolName: "SMA Drill", timezone: "Asia/Jakarta", adminName: "Admin", username: "admin", password: "password-kuat-123" });
  check("setup via Control Center", res.ok);
  res = await control(info, "PUT", "/api/config", { host: "127.0.0.1", port: busyPort });
  check("config accepted for busy port", res.ok);
  res = await control(info, "POST", "/api/server/start");
  const conflictBody = await res.text();
  check("start on busy port is rejected with a clear error", res.status === 409 && /port|digunakan|bentrok|listen/i.test(conflictBody), `${res.status} ${conflictBody.slice(0, 80)}`);
  holder.close();
  await once(holder, "close");
  const appPort = await freePort();
  res = await control(info, "PUT", "/api/config", { host: "127.0.0.1", port: appPort });
  check("reconfigure to a free port", res.ok);
  res = await control(info, "POST", "/api/server/start");
  check("start succeeds after the conflict is cleared", res.ok);

  // --- 2. Seed, backup, mutate -------------------------------------------
  let app = new App(`http://127.0.0.1:${appPort}`);
  await app.login("admin", "password-kuat-123");
  const klass = await app.json("POST", "/api/admin/masters/class", { code: "X-A", name: "Kelas X A" });
  const addStudent = (n) => app.json("POST", "/api/admin/students", { studentNumber: n, username: `siswa${n}`, displayName: `Siswa ${n}`, password: "password-siswa-1", classId: klass.id });
  await addStudent("001");
  await addStudent("002");
  const countStudents = async () => (await app.json("GET", "/api/admin/students?pageSize=100")).total;
  const before = await countStudents();
  res = await control(info, "POST", "/api/backup");
  const backup = await res.json();
  check("backup created", res.status === 201 && backup.name, backup.name);
  await addStudent("003");
  check("data mutated after backup", (await countStudents()) === before + 1);

  // --- 2b. Live restore (no process restart) --------------------------------
  res = await control(info, "POST", "/api/restore", { name: backup.name });
  const live = await res.json();
  check("live restore reloads the database without a restart", res.ok && live.reloaded === true && live.needsRestart === false, JSON.stringify(live).slice(0, 90));
  res = await control(info, "POST", "/api/server/start");
  check("app server starts again after a live restore", res.ok);
  app = new App(`http://127.0.0.1:${appPort}`);
  await app.login("admin", "password-kuat-123");
  check("student count is back to the backup after the live restore", (await countStudents()) === before);
  await addStudent("003");
  check("data mutated again before the CLI restore", (await countStudents()) === before + 1);
  await stop();

  // --- 3. Restore + TLS restart ------------------------------------------
  const cert = path.join(dataDir, "cert.pem");
  const key = path.join(dataDir, "key.pem");
  const ossl = spawnSync("openssl", ["req", "-x509", "-newkey", "rsa:2048", "-sha256", "-days", "2", "-nodes", "-keyout", key, "-out", cert, "-subj", "/CN=ocbt-drill", "-addext", "subjectAltName=IP:127.0.0.1"], { encoding: "utf8" });
  check("self-signed certificate generated", ossl.status === 0, ossl.stderr?.split("\n")[0]);
  const restore = spawnSync(binary, ["restore", "--data-dir", dataDir, "--file", path.join(dataDir, "backups", backup.name)], { encoding: "utf8" });
  check("ocbt restore succeeds with the instance stopped", restore.status === 0, (restore.stdout + restore.stderr).trim().split("\n")[0]);
  ({ info } = await boot("serve", controlPort, ["--tls-cert", cert, "--tls-key", key]));
  await sleep(500);
  app = new App(`https://127.0.0.1:${appPort}`);
  const health = await app.raw("GET", "/healthz");
  check("HTTPS /healthz responds after restore", health.status === 200, `status ${health.status}`);
  const loginRes = await app.login("admin", "password-kuat-123");
  check("session cookie is Secure under TLS", (loginRes.headers["set-cookie"] || []).some((c) => /ocbt_session=/.test(c) && /;\s*Secure/i.test(c)));
  const after = (await app.json("GET", "/api/admin/students?pageSize=100")).total;
  check("restored student count equals the backup", after === before, `before=${before} after=${after}`);
  const session = await new App(`https://127.0.0.1:${appPort}`).login("siswa001", "password-siswa-1").then(() => true, () => false);
  check("a restored student can still log in", session);
  const plain = await fetch(`http://127.0.0.1:${appPort}/healthz`).then((r) => r.status, () => 0);
  check("plain HTTP is not served on the TLS port", plain !== 200, `status ${plain}`);
} catch (e) {
  check("drill aborted", false, String(e?.stack || e));
} finally {
  await stop();
  rmSync(dataDir, { recursive: true, force: true });
}
const failed = results.filter((r) => !r.ok).length;
console.log(`\n${results.length - failed}/${results.length} langkah lulus (loopback satu mesin; bukan bukti LAN/OS lain/disk penuh).`);
process.exit(failed ? 1 : 0);
