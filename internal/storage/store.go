package storage

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

const CurrentSchema = 34

type Config struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

func (c Config) Validate() error {
	if net.ParseIP(c.Host) == nil {
		return fmt.Errorf("alamat bind harus berupa IP yang valid")
	}
	if c.Port < 1024 || c.Port > 65535 {
		return fmt.Errorf("port harus antara 1024 dan 65535")
	}
	return nil
}

type Store struct {
	DB  *sql.DB
	dir string
}

func Open(dir string) (*Store, error) {
	db, err := sql.Open("sqlite", filepath.Join(dir, "ocbt.sqlite"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(connectionPragmas); err != nil {
		db.Close()
		return nil, err
	}
	if err = migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{DB: db, dir: dir}, nil
}

const connectionPragmas = `PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL; PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000;`

// Release checkpoints the WAL and physically closes the pooled connection so the
// database file can be replaced (backup restore). The *sql.DB stays usable: the
// next query opens a fresh connection once Reload has run. Callers must make
// sure the application server is stopped; queries issued in between would bind
// to the file being replaced.
func (s *Store) Release() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := s.DB.Conn(ctx) // MaxOpenConns(1): waits until nobody else is querying
	if err != nil {
		return fmt.Errorf("database sedang sibuk: %w", err)
	}
	_, checkpointErr := conn.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	s.DB.SetMaxIdleConns(0) // returning the connection now closes it
	if err = conn.Close(); err != nil {
		return err
	}
	path := filepath.Join(s.dir, "ocbt.sqlite")
	for _, suffix := range []string{"-wal", "-shm"} {
		_ = os.Remove(path + suffix)
	}
	return checkpointErr
}

// Reload reopens the database file after Release plus a file swap: it restores
// the idle pool, re-applies the per-connection pragmas and runs migrations so
// a backup taken on an older schema is upgraded in place.
func (s *Store) Reload() (err error) {
	s.DB.SetMaxIdleConns(2)
	defer func() {
		if err != nil {
			s.DB.SetMaxIdleConns(0) // drop a connection bound to a file we are about to discard
		}
	}()
	if _, err = s.DB.Exec(connectionPragmas); err != nil {
		return err
	}
	return migrate(s.DB)
}

func migrate(db *sql.DB) error {
	var current int
	if err := db.QueryRow("PRAGMA user_version").Scan(&current); err != nil {
		return err
	}
	if current > CurrentSchema {
		return fmt.Errorf("versi database %d lebih baru dari aplikasi ini", current)
	}
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		prefix := strings.SplitN(entry.Name(), "_", 2)[0]
		version, err := strconv.Atoi(prefix)
		if err != nil {
			return fmt.Errorf("nama migration tidak valid: %s", entry.Name())
		}
		if version <= current {
			continue
		}
		if version != current+1 {
			return fmt.Errorf("migration %d hilang", current+1)
		}
		script, err := migrationFiles.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err = tx.Exec(string(script)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", entry.Name(), err)
		}
		if _, err = tx.Exec(fmt.Sprintf("PRAGMA user_version=%d", version)); err != nil {
			tx.Rollback()
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		current = version
	}
	if current != CurrentSchema {
		return fmt.Errorf("skema berhenti pada versi %d, diharapkan %d", current, CurrentSchema)
	}
	return nil
}

func (s *Store) Config() (Config, error) {
	var c Config
	err := s.DB.QueryRow("SELECT host,port FROM runtime_config WHERE id=1").Scan(&c.Host, &c.Port)
	return c, err
}
func (s *Store) SaveConfig(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	_, err := s.DB.Exec("UPDATE runtime_config SET host=?,port=? WHERE id=1", c.Host, c.Port)
	return err
}
func (s *Store) SchemaVersion() (int, error) {
	var v int
	err := s.DB.QueryRow("PRAGMA user_version").Scan(&v)
	return v, err
}
