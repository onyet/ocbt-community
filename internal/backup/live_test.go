package backup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func liveFixture(t *testing.T) (dir string, store *storage.Store, ids *identity.Service) {
	t.Helper()
	dir = t.TempDir()
	var err error
	if store, err = storage.Open(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.DB.Close() })
	ids = identity.New(store.DB)
	if err = ids.Setup(context.Background(), identity.SetupInput{SchoolName: "SMA Awal", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	return dir, store, ids
}

func schoolName(t *testing.T, store *storage.Store) string {
	t.Helper()
	var name string
	if err := store.DB.QueryRow("SELECT name FROM organizations WHERE id=1").Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestRestoreLiveSwapsDatabaseAndMediaWithoutRestart(t *testing.T) {
	dir, store, _ := liveFixture(t)
	if err := os.MkdirAll(filepath.Join(dir, "media"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "media", "a.bin"), []byte("lama"), 0600); err != nil {
		t.Fatal(err)
	}
	created, err := Create(dir, store.DB)
	if err != nil {
		t.Fatal(err)
	}
	// Mutate after the backup: rename the school, change media, change machine config.
	if _, err = store.DB.Exec("UPDATE organizations SET name='SMA Diubah' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "media", "a.bin"), []byte("baru"), 0600); err != nil {
		t.Fatal(err)
	}
	machine := storage.Config{Host: "127.0.0.1", Port: 18444}
	if err = store.SaveConfig(machine); err != nil {
		t.Fatal(err)
	}

	result, err := RestoreLive(store, dir, created.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Reloaded || result.NeedsRestart {
		t.Fatalf("result=%+v, want reloaded without restart", result)
	}
	// The very same *sql.DB handle now serves the restored data.
	if got := schoolName(t, store); got != "SMA Awal" {
		t.Fatalf("school after restore = %q", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, "media", "a.bin"))
	if err != nil || string(data) != "lama" {
		t.Fatalf("media = %q err=%v", data, err)
	}
	cfg, err := store.Config()
	if err != nil || cfg != machine {
		t.Fatalf("machine config must survive a restore: %+v err=%v", cfg, err)
	}
	var fk int
	if err = store.DB.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys=%d err=%v; pragmas must be re-applied on the new connection", fk, err)
	}
	// And it keeps working for writes afterwards.
	if _, err = store.DB.Exec("UPDATE organizations SET name='SMA Lagi' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreLiveRejectsNewerSchemaAndKeepsRunning(t *testing.T) {
	dir, store, _ := liveFixture(t)
	created, err := Create(dir, store.DB)
	if err != nil {
		t.Fatal(err)
	}
	// Re-pack the archive with a manifest from a hypothetical newer release.
	newer := filepath.Join(dir, "backups", "newer.zip")
	files := readZip(t, created.Path)
	var manifest Manifest
	if err = json.Unmarshal(files["manifest.json"], &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.SchemaVersion = storage.CurrentSchema + 967
	if files["manifest.json"], err = json.Marshal(manifest); err != nil {
		t.Fatal(err)
	}
	if err = writeTestZip(newer, files); err != nil {
		t.Fatal(err)
	}
	if _, err = store.DB.Exec("UPDATE organizations SET name='Tetap Hidup' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err = RestoreLive(store, dir, newer); err == nil || !strings.Contains(err.Error(), "lebih baru") {
		t.Fatalf("newer backup must be refused, got %v", err)
	}
	if got := schoolName(t, store); got != "Tetap Hidup" {
		t.Fatalf("a refused restore must leave live data untouched, got %q", got)
	}
}

func TestRestoreLiveRejectsCorruptArchiveAndKeepsRunning(t *testing.T) {
	dir, store, _ := liveFixture(t)
	bad := filepath.Join(dir, "backups", "bad.zip")
	if err := os.MkdirAll(filepath.Dir(bad), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("bukan zip"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreLive(store, dir, bad); err == nil {
		t.Fatal("corrupt archive accepted")
	}
	if got := schoolName(t, store); got != "SMA Awal" {
		t.Fatalf("school=%q", got)
	}
}

func TestActiveAttemptsGuardCountsOnlyLiveAttempts(t *testing.T) {
	_, store, _ := liveFixture(t)
	n, err := ActiveAttempts(store.DB)
	if err != nil || n != 0 {
		t.Fatalf("empty db: n=%d err=%v", n, err)
	}
	insertAttempt(t, store, "active", time.Now().Add(time.Hour))
	insertAttempt(t, store, "blocked", time.Now().Add(time.Hour))
	insertAttempt(t, store, "active", time.Now().Add(-time.Hour)) // already past its deadline
	insertAttempt(t, store, "submitted", time.Now().Add(time.Hour))
	if n, err = ActiveAttempts(store.DB); err != nil || n != 2 {
		t.Fatalf("n=%d err=%v, want 2 live attempts", n, err)
	}
}

var attemptSeq int

func insertAttempt(t *testing.T, store *storage.Store, status string, deadline time.Time) {
	t.Helper()
	attemptSeq++
	// The guard only reads status and deadline, so skip the unrelated foreign keys.
	if _, err := store.DB.Exec("PRAGMA foreign_keys=OFF"); err != nil {
		t.Fatal(err)
	}
	defer store.DB.Exec("PRAGMA foreign_keys=ON")
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := store.DB.Exec(`INSERT INTO exam_attempts(exam_id,user_id,attempt_no,status,snapshot_json,started_at,deadline_at,created_at,updated_at) VALUES(1,?,1,?,'{}',?,?,?,?)`,
		attemptSeq, status, now, deadline.UTC().Format(time.RFC3339Nano), now, now); err != nil {
		t.Fatal(err)
	}
}

func readZip(t *testing.T, path string) map[string][]byte {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	out := map[string][]byte{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = data
	}
	return out
}

func TestRestoreLiveRollsBackWhenRestoredDatabaseCannotOpen(t *testing.T) {
	dir, store, _ := liveFixture(t)
	garbage := []byte("ini bukan database sqlite, tetapi checksum-nya valid")
	sum := sha256.Sum256(garbage)
	manifest, err := json.Marshal(Manifest{SchemaVersion: storage.CurrentSchema, SHA256: hex.EncodeToString(sum[:]), CreatedAt: time.Now().UTC(), DBFile: "ocbt.sqlite"})
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dir, "backups", "garbage.zip")
	if err = os.MkdirAll(filepath.Dir(archive), 0700); err != nil {
		t.Fatal(err)
	}
	if err = writeTestZip(archive, map[string][]byte{"ocbt.sqlite": garbage, "manifest.json": manifest}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.DB.Exec("UPDATE organizations SET name='Sebelum Rollback' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err = RestoreLive(store, dir, archive); err == nil || !strings.Contains(err.Error(), "database lama dikembalikan") {
		t.Fatalf("unopenable restore must be rolled back, got %v", err)
	}
	if got := schoolName(t, store); got != "Sebelum Rollback" {
		t.Fatalf("live data after rollback = %q", got)
	}
}
