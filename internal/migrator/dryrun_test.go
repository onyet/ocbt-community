package migrator

import (
	"path/filepath"
	"testing"
)

func TestDryRunCountsFixture(t *testing.T) {
	path := filepath.Join("testdata", "legacy_sample.sql")
	report, err := DryRun(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.Students < 3 || report.Staff < 3 || report.Banks < 2 || report.Questions < 4 || report.Exams < 2 || report.Masters < 2 {
		t.Fatalf("unexpected counts: %+v", report)
	}
}
