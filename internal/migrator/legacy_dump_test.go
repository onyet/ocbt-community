package migrator

import (
	"context"
	"os"
	"testing"

	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

// TestLegacyDumpRehearsal is the repeatable cutover rehearsal (plan item G1).
// It only runs when OCBT_LEGACY_DUMP points to a legacy SQL dump, so personal
// data never needs to live in the repository. Only aggregate counts are logged.
//
//	OCBT_LEGACY_DUMP=/path/to/legacy-dump.sql go test ./internal/migrator -run LegacyDumpRehearsal -v
func TestLegacyDumpRehearsal(t *testing.T) {
	path := os.Getenv("OCBT_LEGACY_DUMP")
	if path == "" {
		t.Skip("set OCBT_LEGACY_DUMP to rehearse a real dump")
	}
	report, err := DryRun(path)
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	t.Logf("dry-run: students=%d staff=%d masters=%d banks=%d questions=%d exams=%d attempts=%d scores=%d media=%d warnings=%d errors=%d",
		report.Students, report.Staff, report.Masters, report.Banks, report.Questions, report.Exams, report.Attempts, report.Scores, report.MediaFiles, len(report.Warnings), len(report.Errors))
	if len(report.Errors) > 0 {
		t.Fatalf("dry-run reported errors: %v", report.Errors)
	}
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	if err = identity.New(store.DB).Setup(ctx, identity.SetupInput{SchoolName: "Rehearsal", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	first, err := Apply(ctx, store.DB, ApplyOptions{Path: path})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	t.Logf("apply #1: imported=%d skipped=%d errors=%d expected=%v reconciled=%v", first.Imported, first.Skipped, first.Errors, first.Expected, first.Reconciled)
	if first.Errors > 0 {
		t.Errorf("apply reported %d errors", first.Errors)
	}
	second, err := Apply(ctx, store.DB, ApplyOptions{Path: path})
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	t.Logf("apply #2 (idempotency): imported=%d skipped=%d errors=%d", second.Imported, second.Skipped, second.Errors)
	if second.Imported != 0 {
		t.Errorf("second apply imported %d new rows; apply must be idempotent", second.Imported)
	}
	for table, want := range first.Expected {
		if got, ok := first.Reconciled[table]; ok && got != want {
			t.Errorf("reconcile %s: expected %d, imported %d", table, want, got)
		}
	}
}
