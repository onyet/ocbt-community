package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistoryNewestFirstIgnoresNonZipAndMissingDir(t *testing.T) {
	dir := t.TempDir()
	items, err := History(dir)
	if err != nil || len(items) != 0 {
		t.Fatalf("missing dir items=%v err=%v", items, err)
	}
	if err = os.MkdirAll(backupsDir(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC().Add(-time.Hour)
	for i, name := range []string{"lama.zip", "tengah.zip", "baru.zip"} {
		p := filepath.Join(backupsDir(dir), name)
		if err = os.WriteFile(p, []byte("zip-"+name), 0o600); err != nil {
			t.Fatal(err)
		}
		if err = os.Chtimes(p, base.Add(time.Duration(i)*time.Minute), base.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.WriteFile(filepath.Join(backupsDir(dir), "catatan.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join(backupsDir(dir), "folder.zip"), 0o755); err != nil {
		t.Fatal(err)
	}
	items, err = History(dir)
	if err != nil || len(items) != 3 {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	for i, want := range []string{"baru.zip", "tengah.zip", "lama.zip"} {
		if items[i].Name != want || items[i].SizeBytes == 0 {
			t.Fatalf("items[%d]=%+v want %s", i, items[i], want)
		}
	}
	names, err := List(dir)
	if err != nil || len(names) != 3 || names[0] != "baru.zip" {
		t.Fatalf("names=%v err=%v", names, err)
	}
}
