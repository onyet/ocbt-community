import { csrf } from "@/lib/session";

export type Config = { host: string; port: number };
export type Address = {
  interface: string;
  ip: string;
  kind: string;
  url: string;
  listening: boolean;
};
export type LogEntry = {
  id: number;
  time: string;
  level: string;
  message: string;
};
export type Status = {
  state: {
    status: string;
    config: Config;
    startedAt: string | null;
    error: string;
    proof: { ip: string; time: string; remote: boolean } | null;
  };
  addresses: Address[];
  networkError: string;
  version: string;
  platform: string;
  dataDir: string;
  memoryBytes: number;
  databaseBytes: number;
  schemaVersion: number;
  now: string;
};

export class APIError extends Error {
  status: number;
  constructor(message: string, status: number) {
    super(message);
    this.status = status;
  }
}

export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  // Every state-changing request to the school API must carry the CSRF token.
  // Adding it here means a new call site cannot forget it (preview uploads once did).
  const method = (init?.method || "GET").toUpperCase();
  let headers = init?.headers;
  if (method !== "GET" && method !== "HEAD") {
    const merged = new Headers(init?.headers);
    const token = csrf();
    if (token && !merged.has("X-CSRF-Token")) merged.set("X-CSRF-Token", token);
    headers = merged;
  }
  const response = await fetch(path, {
    ...init,
    headers,
    signal: init?.signal ?? AbortSignal.timeout(12000),
    credentials: "same-origin",
  });
  const body = await response.json();
  if (!response.ok)
    throw new APIError(body.error || "Permintaan gagal", response.status);
  return body;
}

export function formatBytes(bytes: number) {
  return bytes < 1024 * 1024
    ? `${(bytes / 1024).toFixed(0)} KB`
    : `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}

/** JSON request helper: sets Content-Type and serialises the body. CSRF is added by api(). */
export function apiJSON<T>(
  method: "POST" | "PUT" | "PATCH" | "DELETE",
  path: string,
  body?: unknown,
): Promise<T> {
  return api<T>(path, {
    method,
    headers:
      body === undefined ? undefined : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
}
