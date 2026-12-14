CREATE TABLE announcement_images (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  announcement_id INTEGER REFERENCES announcements(id) ON DELETE CASCADE,
  mime TEXT NOT NULL CHECK(mime IN ('image/png','image/jpeg','image/gif')),
  byte_size INTEGER NOT NULL CHECK(byte_size BETWEEN 1 AND 2097152),
  width INTEGER NOT NULL CHECK(width BETWEEN 1 AND 4096),
  height INTEGER NOT NULL CHECK(height BETWEEN 1 AND 4096),
  sha256 TEXT NOT NULL,
  relative_path TEXT NOT NULL,
  created_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX announcement_images_announcement ON announcement_images(announcement_id);
