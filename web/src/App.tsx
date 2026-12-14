import { useEffect, useState } from "react";
import { LoaderCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { api, APIError } from "@/lib/api";
import { Brand } from "@/components/app/brand";
import { Login } from "@/components/app/login";
import { type AppMeta } from "@/components/app/types";
import { PublicApp } from "@/components/app/public-app";
import { Dashboard } from "@/components/app/dashboard";

export default function App() {
  const [mode, setMode] = useState<
    "loading" | "application" | "login" | "control" | "error"
  >("loading");
  const [error, setError] = useState("");
  const [appMeta, setAppMeta] = useState<AppMeta | null>(null);
  useEffect(() => {
    let generation = 0;
    async function init() {
      const current = ++generation;
      setMode("loading");
      try {
        const meta = await api<AppMeta>("/api/meta");
        if (current !== generation) return;
        if (meta.mode === "application") {
          setAppMeta(meta);
          setMode("application");
          return;
        }
        const token = new URLSearchParams(location.hash.slice(1)).get("token");
        if (token) {
          history.replaceState(null, "", location.pathname);
          await api("/api/session", {
            method: "POST",
            headers: { "X-Control-Token": token },
          });
        }
        await api("/api/status");
        if (current === generation) setMode("control");
      } catch (e) {
        if (current !== generation) return;
        setError((e as Error).message);
        setMode(e instanceof APIError && e.status === 401 ? "login" : "error");
      }
    }
    void init();
    // An OS browser opener may reuse this tab and only change the URL fragment.
    const onHashChange = () => {
      if (new URLSearchParams(location.hash.slice(1)).has("token")) void init();
    };
    window.addEventListener("hashchange", onHashChange);
    return () => {
      generation++;
      window.removeEventListener("hashchange", onHashChange);
    };
  }, []);
  if (mode === "loading")
    return (
      <main className="welcome-page">
        <Brand />
        <LoaderCircle className="spin" aria-label="Menghubungkan ke server" />
      </main>
    );
  if (mode === "application" && appMeta) return <PublicApp meta={appMeta} />;
  if (mode === "login")
    return <Login onLogin={() => setMode("control")} initialError={error} />;
  if (mode === "error")
    return (
      <main className="welcome-page">
        <Brand />
        <p role="alert">Tidak dapat terhubung: {error}</p>
        <Button onClick={() => location.reload()}>Coba lagi</Button>
      </main>
    );
  return (
    <Dashboard
      onUnauthorized={() =>
        setMode((current) => (current === "control" ? "login" : current))
      }
    />
  );
}
