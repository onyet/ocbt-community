package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestConfigPersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{Host: "127.0.0.1", Port: 18432}
	if err := s.SaveConfig(want); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.DB.Close()
	got, err := s.Config()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for _, c := range []Config{{"evil.example", 8080}, {"127.0.0.1", 80}, {"127.0.0.1", 65536}} {
		if err := s.SaveConfig(c); err == nil {
			t.Errorf("accepted invalid config: %+v", c)
		}
	}
	got, _ = s.Config()
	if got != want {
		t.Fatal("invalid update changed saved config")
	}
}

func TestRejectFutureSchema(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("PRAGMA user_version=99"); err != nil {
		t.Fatal(err)
	}
	s.DB.Close()
	if s, err := Open(dir); err == nil {
		s.DB.Close()
		t.Fatal("accepted future schema")
	}
}

func TestUpgradeRuntimeSchemaOnePreservesConfig(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "ocbt.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE runtime_config(id INTEGER PRIMARY KEY CHECK(id=1),host TEXT NOT NULL,port INTEGER NOT NULL CHECK(port BETWEEN 1024 AND 65535)); INSERT INTO runtime_config VALUES(1,'127.0.0.1',19090); PRAGMA user_version=1;`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.DB.Close()
	config, err := s.Config()
	if err != nil || config.Host != "127.0.0.1" || config.Port != 19090 {
		t.Fatal(config, err)
	}
	version, err := s.SchemaVersion()
	if err != nil || version != CurrentSchema {
		t.Fatal(version, err)
	}
	var count int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='users'").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
