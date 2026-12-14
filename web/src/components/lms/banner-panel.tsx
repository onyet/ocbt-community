import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { csrf } from "@/lib/session";
import { type Banner, headers } from "@/components/lms/types";

export function BannerPanel() {
  const [items, setItems] = useState<Banner[]>([]);
  const [title, setTitle] = useState("");
  const [linkUrl, setLinkUrl] = useState("");
  const [error, setError] = useState("");
  const load = useCallback(() => {
    void api<Banner[]>("/api/banners")
      .then(setItems)
      .catch((e) => setError((e as Error).message));
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  async function create(e: FormEvent) {
    e.preventDefault();
    setError("");
    const form = e.currentTarget;
    const fileInput = form.querySelector(
      "#banner-file",
    ) as HTMLInputElement | null;
    const file = fileInput?.files?.[0];
    try {
      if (file) {
        const fd = new FormData();
        fd.append("title", title);
        fd.append("linkUrl", linkUrl);
        fd.append("sortOrder", String(items.length));
        fd.append("file", file);
        await api("/api/admin/banners", {
          method: "POST",
          headers: { "X-CSRF-Token": csrf() },
          body: fd,
        });
      } else {
        await api("/api/admin/banners", {
          method: "POST",
          headers: headers(),
          body: JSON.stringify({ title, linkUrl, sortOrder: items.length }),
        });
      }
      setTitle("");
      setLinkUrl("");
      if (fileInput) fileInput.value = "";
      await load();
    } catch (err) {
      setError((err as Error).message);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Banner / promosi</CardTitle>
      </CardHeader>
      <CardContent>
        {error && (
          <p role="alert" className="error-text">
            {error}
          </p>
        )}
        <form className="form-stack" onSubmit={(e) => void create(e)}>
          <Label htmlFor="banner-title">Judul</Label>
          <Input
            id="banner-title"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            required
          />
          <Label htmlFor="banner-link">Tautan</Label>
          <Input
            id="banner-link"
            value={linkUrl}
            onChange={(e) => setLinkUrl(e.target.value)}
          />
          <Label htmlFor="banner-file">Gambar</Label>
          <Input id="banner-file" type="file" accept="image/*" />
          <Button>Tambah banner</Button>
        </form>
        <ul className="plain-list">
          {items.map((b) => (
            <li key={b.id}>
              <strong>{b.title}</strong> {b.linkUrl}
              {b.imagePath ? (
                <div>
                  <img
                    className="media-thumb"
                    src={`/api/lms/files?path=${encodeURIComponent(b.imagePath)}`}
                    alt={b.title}
                  />
                </div>
              ) : null}
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  );
}
