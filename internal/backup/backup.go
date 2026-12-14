package backup

import (
	"archive/zip"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ocbt/internal/storage"
)

type Manifest struct {
	SchemaVersion int       `json:"schemaVersion"`
	SHA256        string    `json:"sha256"`
	CreatedAt     time.Time `json:"createdAt"`
	DBFile        string    `json:"dbFile"`
}

type Result struct {
	Path     string   `json:"path"`
	Name     string   `json:"name"`
	Manifest Manifest `json:"manifest"`
}

func backupsDir(dataDir string) string {
	return filepath.Join(dataDir, "backups")
}

func Create(dataDir string, db *sql.DB) (Result, error) {
	if err := os.MkdirAll(backupsDir(dataDir), 0700); err != nil {
		return Result{}, err
	}
	stamp := time.Now().UTC().Format("20060102T150405Z")
	name := "ocbt-backup-" + stamp + ".zip"
	zipPath := filepath.Join(backupsDir(dataDir), name)
	stagingDB := filepath.Join(backupsDir(dataDir), "ocbt-"+stamp+".sqlite")
	stagingDB, err := filepath.Abs(stagingDB)
	if err != nil {
		return Result{}, err
	}
	defer os.Remove(stagingDB)

	if _, err := db.Exec(`VACUUM INTO ?`, stagingDB); err != nil {
		return Result{}, fmt.Errorf("gagal menyalin database: %w", err)
	}
	sum, err := fileSHA256(stagingDB)
	if err != nil {
		return Result{}, err
	}
	manifest := Manifest{
		SchemaVersion: storage.CurrentSchema,
		SHA256:        sum,
		CreatedAt:     time.Now().UTC(),
		DBFile:        "ocbt.sqlite",
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return Result{}, err
	}
	f, err := os.OpenFile(zipPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return Result{}, err
	}
	zw := zip.NewWriter(f)
	if err = writeFileToZip(zw, "ocbt.sqlite", stagingDB); err != nil {
		zw.Close()
		f.Close()
		os.Remove(zipPath)
		return Result{}, err
	}
	if err = writeBytesToZip(zw, "manifest.json", manifestBytes); err != nil {
		zw.Close()
		f.Close()
		os.Remove(zipPath)
		return Result{}, err
	}
	mediaRoot := filepath.Join(dataDir, "media")
	if info, statErr := os.Stat(mediaRoot); statErr == nil && info.IsDir() {
		err = filepath.Walk(mediaRoot, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if info.IsDir() {
				return nil
			}
			rel, relErr := filepath.Rel(dataDir, path)
			if relErr != nil {
				return relErr
			}
			return writeFileToZip(zw, filepath.ToSlash(rel), path)
		})
		if err != nil {
			zw.Close()
			f.Close()
			os.Remove(zipPath)
			return Result{}, err
		}
	}
	if err = zw.Close(); err != nil {
		f.Close()
		os.Remove(zipPath)
		return Result{}, err
	}
	if err = f.Close(); err != nil {
		os.Remove(zipPath)
		return Result{}, err
	}
	return Result{Path: zipPath, Name: name, Manifest: manifest}, nil
}

func List(dataDir string) ([]string, error) {
	items, err := History(dataDir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(items))
	for _, item := range items {
		names = append(names, item.Name)
	}
	return names, nil
}

type HistoryItem struct {
	Name      string    `json:"name"`
	SizeBytes int64     `json:"sizeBytes"`
	ModTime   time.Time `json:"modTime"`
}

// History lists backup zip files with size and modification time (newest first).
func History(dataDir string) ([]HistoryItem, error) {
	entries, err := os.ReadDir(backupsDir(dataDir))
	if err != nil {
		if os.IsNotExist(err) {
			return []HistoryItem{}, nil
		}
		return nil, err
	}
	items := []HistoryItem{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".zip") {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		items = append(items, HistoryItem{
			Name:      entry.Name(),
			SizeBytes: info.Size(),
			ModTime:   info.ModTime().UTC(),
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ModTime.After(items[j].ModTime) })
	return items, nil
}

func DownloadPath(dataDir, name string) (string, error) {
	name = filepath.Base(name)
	if name == "." || name == "" || !strings.HasSuffix(name, ".zip") || strings.Contains(name, "..") {
		return "", fmt.Errorf("nama backup tidak valid")
	}
	path := filepath.Join(backupsDir(dataDir), name)
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("backup tidak ditemukan")
	}
	return path, nil
}

type RestoreResult struct {
	NeedsRestart bool `json:"needsRestart"`
	// Reloaded is true when the live database handle was reopened in-process (RestoreLive).
	Reloaded bool   `json:"reloaded,omitempty"`
	Message  string `json:"message"`
	// Partial is true when the database was swapped but media could not be fully replaced.
	Partial bool `json:"partial,omitempty"`
}

// Restore validates checksum, extracts to staging, then swaps sqlite+media after caller stopped the app server.
// The live DB handle cannot be hot-reloaded safely; caller should restart the process.
func Restore(dataDir, zipPath string) (RestoreResult, error) {
	zipPath, err := filepath.Abs(zipPath)
	if err != nil {
		return RestoreResult{}, err
	}
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return RestoreResult{}, fmt.Errorf("arsip backup tidak valid")
	}
	defer r.Close()
	var manifest Manifest
	var dbData []byte
	mediaFiles := map[string][]byte{}
	for _, f := range r.File {
		name := filepath.ToSlash(f.Name)
		rc, openErr := f.Open()
		if openErr != nil {
			return RestoreResult{}, fmt.Errorf("arsip backup rusak")
		}
		data, readErr := io.ReadAll(io.LimitReader(rc, 1<<30))
		rc.Close()
		if readErr != nil {
			return RestoreResult{}, fmt.Errorf("arsip backup rusak")
		}
		switch {
		case name == "manifest.json":
			if err = json.Unmarshal(data, &manifest); err != nil {
				return RestoreResult{}, fmt.Errorf("manifest backup tidak valid")
			}
		case name == "ocbt.sqlite":
			dbData = data
		case strings.HasPrefix(name, "media/"):
			mediaFiles[name] = data
		}
	}
	if len(dbData) == 0 || manifest.SHA256 == "" {
		return RestoreResult{}, fmt.Errorf("backup tidak lengkap")
	}
	if manifest.SchemaVersion > storage.CurrentSchema {
		return RestoreResult{}, fmt.Errorf("backup dibuat oleh versi OCBT yang lebih baru (skema %d > %d); perbarui aplikasi dahulu", manifest.SchemaVersion, storage.CurrentSchema)
	}
	sum := sha256.Sum256(dbData)
	if hex.EncodeToString(sum[:]) != manifest.SHA256 {
		return RestoreResult{}, fmt.Errorf("checksum backup tidak cocok; arsip ditolak")
	}
	staging := filepath.Join(dataDir, "restore-staging")
	_ = os.RemoveAll(staging)
	if err = os.MkdirAll(filepath.Join(staging, "media"), 0700); err != nil {
		return RestoreResult{}, err
	}
	if err = os.WriteFile(filepath.Join(staging, "ocbt.sqlite"), dbData, 0600); err != nil {
		return RestoreResult{}, err
	}
	for name, data := range mediaFiles {
		target := filepath.Join(staging, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return RestoreResult{}, err
		}
		if err = os.WriteFile(target, data, 0600); err != nil {
			return RestoreResult{}, err
		}
	}
	liveDB := filepath.Join(dataDir, "ocbt.sqlite")
	backupLive := liveDB + ".pre-restore"
	_ = os.Remove(backupLive)
	if _, err = os.Stat(liveDB); err == nil {
		if err = os.Rename(liveDB, backupLive); err != nil {
			return RestoreResult{}, fmt.Errorf("gagal mengamankan database aktif: %w", err)
		}
	}
	if err = os.Rename(filepath.Join(staging, "ocbt.sqlite"), liveDB); err != nil {
		_ = os.Rename(backupLive, liveDB)
		return RestoreResult{}, fmt.Errorf("gagal menukar database: %w", err)
	}
	liveMedia := filepath.Join(dataDir, "media")
	preMedia := liveMedia + ".pre-restore"
	_ = os.RemoveAll(preMedia)
	if info, statErr := os.Stat(liveMedia); statErr == nil && info.IsDir() {
		if renErr := os.Rename(liveMedia, preMedia); renErr != nil {
			// Database is already live; keep going and attempt to overlay media.
			_ = os.RemoveAll(liveMedia)
		}
	}
	stagingMedia := filepath.Join(staging, "media")
	if _, err = os.Stat(stagingMedia); err == nil {
		if err = replaceDir(stagingMedia, liveMedia); err != nil {
			// Database restore already committed. Do not treat this as a total failure
			// that hides NeedsRestart/Message from callers.
			if _, preErr := os.Stat(preMedia); preErr == nil {
				_ = replaceDir(preMedia, liveMedia)
			}
			_ = os.RemoveAll(staging)
			return RestoreResult{
				NeedsRestart: true,
				Partial:      true,
				Message:      "Database cadangan sudah aktif, tetapi folder media gagal diganti. Restart proses OCBT, lalu periksa folder media / media.pre-restore. Detail: " + err.Error(),
			}, nil
		}
	}
	_ = os.RemoveAll(preMedia)
	_ = os.RemoveAll(staging)
	return RestoreResult{
		NeedsRestart: true,
		Message:      "Pemulihan selesai. Tutup dan jalankan ulang proses OCBT agar database dibuka ulang.",
	}, nil
}

// replaceDir moves src onto dst (rename, then copy fallback for cross-device).
func replaceDir(src, dst string) error {
	_ = os.RemoveAll(dst)
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyDir(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	_ = os.RemoveAll(src)
	return nil
}

func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		from := filepath.Join(src, entry.Name())
		to := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if err = copyDir(from, to); err != nil {
				return err
			}
			continue
		}
		data, readErr := os.ReadFile(from)
		if readErr != nil {
			return readErr
		}
		if err = os.WriteFile(to, data, 0600); err != nil {
			return err
		}
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeFileToZip(zw *zip.Writer, name, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}

func writeBytesToZip(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}
