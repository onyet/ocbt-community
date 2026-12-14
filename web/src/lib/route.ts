import { useCallback, useSyncExternalStore } from "react";

/**
 * Hash routing for the single page app. The current page lives in the URL
 * fragment (`#/absensi`, `#/master/class`), so a reload, a bookmark or the
 * browser back button lands on the same page. The fragment is used because the
 * server serves one HTML file and the Control Center already passes its token
 * the same way (`#token=...`, which never starts with a slash).
 */

function subscribe(onChange: () => void) {
  window.addEventListener("hashchange", onChange);
  return () => window.removeEventListener("hashchange", onChange);
}

function snapshot() {
  return window.location.hash;
}

export function parseRoute(hash: string): { page: string; sub: string } {
  if (!hash.startsWith("#/")) return { page: "", sub: "" };
  const [page = "", ...rest] = hash.slice(2).split("/");
  return { page: decodeURIComponent(page), sub: decodeURIComponent(rest.join("/")) };
}

export function routeHash(page: string, sub?: string) {
  return `#/${encodeURIComponent(page)}${sub ? `/${encodeURIComponent(sub)}` : ""}`;
}

/** Forget the stored page, for example after logging out. */
export function clearRoute() {
  if (window.location.hash) {
    window.history.replaceState(null, "", window.location.pathname + window.location.search);
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  }
}

/**
 * Page state backed by the URL fragment. Unknown or disallowed pages fall back
 * to `fallback` so a stale link can never open a page the role cannot see.
 */
export function useHashRoute<T extends string>(
  allowed: readonly T[],
  fallback: T,
): { page: T; sub: string; go: (page: T, sub?: string) => void } {
  const hash = useSyncExternalStore(subscribe, snapshot, () => "");
  const parsed = parseRoute(hash);
  const page = (allowed as readonly string[]).includes(parsed.page)
    ? (parsed.page as T)
    : fallback;
  const go = useCallback((next: T, sub?: string) => {
    const target = routeHash(next, sub);
    if (window.location.hash !== target) window.location.hash = target;
  }, []);
  return { page, sub: page === parsed.page ? parsed.sub : "", go };
}
