package backup

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func writeTestZip(path string, files map[string][]byte) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		if _, err = w.Write(data); err != nil {
			return err
		}
	}
	return zw.Close()
}

func TestBackupRoundtripChecksum(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ids := identity.New(store.DB)
	if err = ids.Setup(t.Context(), identity.SetupInput{
		SchoolName: "SMA Backup", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123",
	}); err != nil {
		t.Fatal(err)
	}
	mediaDir := filepath.Join(dir, "media")
	if err = os.MkdirAll(mediaDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(mediaDir, "sample.bin"), []byte("media-bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	created, err := Create(dir, store.DB)
	if err != nil {
		t.Fatal(err)
	}
	if created.Manifest.SchemaVersion != storage.CurrentSchema || created.Manifest.SHA256 == "" {
		t.Fatalf("manifest=%+v", created.Manifest)
	}
	names, err := List(dir)
	if err != nil || len(names) != 1 || names[0] != created.Name {
		t.Fatalf("list=%v err=%v", names, err)
	}
	// Manifest with wrong checksum must be rejected.
	badDir := filepath.Join(dir, "bad-backup")
	if err = os.MkdirAll(badDir, 0700); err != nil {
		t.Fatal(err)
	}
	dbCopy := filepath.Join(badDir, "ocbt.sqlite")
	src, err := os.ReadFile(filepath.Join(dir, "ocbt.sqlite"))
	if err != nil {
		// Prefer the vacuumed copy from the zip by restoring via Create contents.
		t.Fatal(err)
	}
	if err = os.WriteFile(dbCopy, src, 0600); err != nil {
		t.Fatal(err)
	}
	badManifest := []byte(`{"schemaVersion":1,"sha256":"0000000000000000000000000000000000000000000000000000000000000000","createdAt":"2026-01-01T00:00:00Z","dbFile":"ocbt.sqlite"}`)
	badZip := filepath.Join(dir, "backups", "bad-checksum.zip")
	if err = writeTestZip(badZip, map[string][]byte{"ocbt.sqlite": src, "manifest.json": badManifest}); err != nil {
		t.Fatal(err)
	}
	if _, err = Restore(dir, badZip); err == nil {
		t.Fatal("corrupt backup accepted")
	}
	// Valid restore after closing DB is preferred; with open DB rename may still work on some OS.
	store.DB.Close()
	restored, err := Restore(dir, created.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !restored.NeedsRestart {
		t.Fatal("expected needsRestart")
	}
	reopened, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.DB.Close()
	var name string
	if err = reopened.DB.QueryRow("SELECT name FROM organizations WHERE id=1").Scan(&name); err != nil || name != "SMA Backup" {
		t.Fatalf("restored school=%q err=%v", name, err)
	}
	if _, err = os.Stat(filepath.Join(dir, "media", "sample.bin")); err != nil {
		t.Fatalf("media missing after restore: %v", err)
	}
}

func TestReplaceDirMovesContents(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "dst")
	if err := os.MkdirAll(filepath.Join(src, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "nested", "a.bin"), []byte("ok"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := replaceDir(src, dst); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dst, "nested", "a.bin"))
	if err != nil || string(data) != "ok" {
		t.Fatalf("dst contents=%q err=%v", data, err)
	}
	if _, err = os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("src should be removed after replace: %v", err)
	}
}
