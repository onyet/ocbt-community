package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofrs/flock"
)

func TestRunRejectsInvalidInvocations(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"unknown command", []string{"bogus", "--data-dir", dir}, "perintah tidak dikenal"},
		{"unexpected argument", []string{"serve", "--data-dir", dir, "extra"}, "argumen tidak dikenal"},
		{"control port too low", []string{"serve", "--data-dir", dir, "--control-port", "80"}, "control-port"},
		{"control port too high", []string{"serve", "--data-dir", dir, "--control-port", "70000"}, "control-port"},
		{"tls cert without key", []string{"serve", "--data-dir", dir, "--tls-cert", "c.pem"}, "tls-cert dan tls-key"},
		{"tls key without cert", []string{"serve", "--data-dir", dir, "--tls-key", "k.pem"}, "tls-cert dan tls-key"},
		{"restore without file", []string{"restore", "--data-dir", dir}, "--file"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := run(tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("run(%v) error = %v, want substring %q", tc.args, err, tc.want)
			}
		})
	}
}

func TestVersionAndHelpSucceed(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"serve", "-h"}} {
		if err := run(args); err != nil {
			t.Fatalf("run(%v) = %v", args, err)
		}
	}
}

func TestRestoreRefusesWhileInstanceHoldsTheLock(t *testing.T) {
	dir := t.TempDir()
	lock := flock.New(filepath.Join(dir, "instance.lock"))
	locked, err := lock.TryLock()
	if err != nil || !locked {
		t.Fatalf("could not take lock: %v %v", locked, err)
	}
	defer lock.Close()
	err = run([]string{"restore", "--data-dir", dir, "--file", filepath.Join(dir, "none.zip")})
	if err == nil || !strings.Contains(err.Error(), "hentikan instance") {
		t.Fatalf("restore with a running instance must be refused, got %v", err)
	}
}

func TestSecondInstanceOnSameDataDirIsRefused(t *testing.T) {
	dir := t.TempDir()
	lock := flock.New(filepath.Join(dir, "instance.lock"))
	if locked, err := lock.TryLock(); err != nil || !locked {
		t.Fatalf("could not take lock: %v %v", locked, err)
	}
	defer lock.Close()
	err := run([]string{"serve", "--data-dir", dir, "--control-port", "18999", "--no-browser"})
	if err == nil || !strings.Contains(err.Error(), "sedang digunakan") {
		t.Fatalf("second instance must be refused, got %v", err)
	}
}
