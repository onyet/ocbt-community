package backup

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"ocbt/internal/storage"
)

// ActiveAttempts counts exam attempts that are in progress (or paused by a
// proctor) and whose deadline has not passed. Restoring over them would drop
// answers students are typing right now.
func ActiveAttempts(db *sql.DB) (int, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM exam_attempts WHERE status IN ('active','blocked') AND deadline_at>?`,
		time.Now().UTC().Format(time.RFC3339Nano)).Scan(&n)
	return n, err
}

// RestoreLive restores a backup into the running process: it releases the
// database connection, swaps database and media, and reopens the same *sql.DB
// (so every service keeps working) without a process restart. The machine's own
// host/port configuration is kept instead of the backup's. The caller must have
// stopped the application server and checked ActiveAttempts first.
//
// If the restored database cannot be opened (for example it fails migration),
// the previous database file is put back and the error is returned.
func RestoreLive(store *storage.Store, dataDir, zipPath string) (RestoreResult, error) {
	keep, cfgErr := store.Config()
	if err := store.Release(); err != nil {
		return RestoreResult{}, err
	}
	result, err := Restore(dataDir, zipPath)
	live := filepath.Join(dataDir, "ocbt.sqlite")
	if err != nil {
		// Nothing (or only a rolled-back swap) changed on disk; reopen what is there.
		if reloadErr := store.Reload(); reloadErr != nil {
			return result, fmt.Errorf("%w; database aktif juga gagal dibuka ulang: %v", err, reloadErr)
		}
		return result, err
	}
	if err = store.Reload(); err != nil {
		for _, suffix := range []string{"", "-wal", "-shm"} {
			_ = os.Remove(live + suffix)
		}
		if renameErr := os.Rename(live+".pre-restore", live); renameErr != nil {
			return RestoreResult{NeedsRestart: true, Message: "Database hasil pemulihan tidak dapat dibuka dan database lama tidak dapat dikembalikan otomatis: " + renameErr.Error()}, err
		}
		if reloadErr := store.Reload(); reloadErr != nil {
			return RestoreResult{NeedsRestart: true, Message: "Pemulihan dibatalkan tetapi database lama gagal dibuka ulang: " + reloadErr.Error()}, err
		}
		return RestoreResult{}, fmt.Errorf("backup ditolak (database lama dikembalikan): %w", err)
	}
	if cfgErr == nil {
		_ = store.SaveConfig(keep)
	}
	result.Reloaded = true
	if result.Partial {
		result.NeedsRestart = true
		return result, nil
	}
	result.NeedsRestart = false
	result.Message = "Pemulihan selesai dan database dimuat ulang tanpa restart. Mulai server aplikasi untuk melanjutkan; semua sesi login lama mengikuti isi cadangan."
	return result, nil
}
