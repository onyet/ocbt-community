// Typed client for announcement images (inline pictures in announcement bodies).
import { api } from "@/lib/api";

export type AnnouncementImage = {
  id: number;
  url: string;
  mime: string;
  bytes: number;
  width: number;
  height: number;
};

// Mirrors the server policy so most mistakes are caught before uploading.
export const imagePolicy = {
  maxBytes: 2 * 1024 * 1024,
  maxDimension: 4096,
  maxPerAnnouncement: 8,
  types: ["image/png", "image/jpeg", "image/gif"],
};

export const announcementApi = {
  uploadImage: (file: File) => {
    const body = new FormData();
    body.append("file", file);
    return api<AnnouncementImage>("/api/admin/announcements/images", {
      method: "POST",
      body,
    });
  },
};
