package importer

import (
	"context"
	"strings"
	"testing"

	examdomain "ocbt/internal/exam"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func validMC() QuestionPreview {
	return QuestionPreview{Kind: "multiple-choice", Prompt: "Satu tambah satu?", Weight: 1, Options: []Option{{Label: "a", Content: "2", Correct: true}, {Label: "B", Content: "3"}, {Label: "C", Content: "4"}}}
}

func TestCommitPreviewValidatesClientRowsAndOwnership(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	if err = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	owner, _ := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.a", DisplayName: "Guru A", Role: "teacher", Password: "password-guru-123"})
	other, _ := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.b", DisplayName: "Guru B", Role: "teacher", Password: "password-guru-123"})
	proctor, _ := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "proktor", DisplayName: "Proktor", Role: "proctor", Password: "password-proktor-123"})
	svc := examdomain.New(store.DB)
	bank, err := svc.CreateBank(ctx, 1, examdomain.BankInput{Code: "IMP", Title: "Import", OwnerUserID: owner.ID})
	if err != nil {
		t.Fatal(err)
	}
	count := func() int {
		var n int
		_ = store.DB.QueryRow("SELECT COUNT(*) FROM questions WHERE bank_id=?", bank.ID).Scan(&n)
		return n
	}

	// Ownership: only the owner teacher or an admin may commit.
	if _, err = CommitPreview(ctx, store.DB, other.ID, bank.ID, []QuestionPreview{validMC()}); err == nil {
		t.Fatal("other teacher committed into a bank they do not own")
	}
	if _, err = CommitPreview(ctx, store.DB, proctor.ID, bank.ID, []QuestionPreview{validMC()}); err == nil {
		t.Fatal("proctor committed questions")
	}
	if _, err = CommitPreview(ctx, store.DB, owner.ID, 9999, []QuestionPreview{validMC()}); err == nil {
		t.Fatal("commit into a missing bank succeeded")
	}
	if count() != 0 {
		t.Fatalf("rejected commits left %d questions", count())
	}

	// Tampered rows are rejected as a whole, nothing is written.
	bad := map[string]QuestionPreview{}
	k := validMC()
	k.Kind = "drop-table"
	bad["kind"] = k
	k = validMC()
	k.Weight = -3
	bad["weight negatif"] = k
	k = validMC()
	k.Weight = 1e9
	bad["weight besar"] = k
	k = validMC()
	k.Options[1].Correct = true
	bad["dua kunci"] = k
	k = validMC()
	k.Options = k.Options[:2]
	bad["dua opsi"] = k
	k = validMC()
	k.Options[2].Label = "A"
	bad["label ganda"] = k
	k = validMC()
	k.Options[2].Label = "Z"
	bad["label luar"] = k
	k = validMC()
	k.Options[2].Content = "  "
	bad["opsi kosong"] = k
	k = QuestionPreview{Kind: "essay", Prompt: "Jelaskan", Weight: 1, Options: []Option{{Label: "A", Content: "x"}}}
	bad["esai berisi opsi"] = k
	k = validMC()
	k.Prompt = "ab"
	bad["prompt pendek"] = k
	for name, row := range bad {
		if _, err = CommitPreview(ctx, store.DB, owner.ID, bank.ID, []QuestionPreview{validMC(), row}); err == nil {
			t.Errorf("%s: tampered row accepted", name)
		}
	}
	if count() != 0 {
		t.Fatalf("tampered commits left %d questions (must be atomic)", count())
	}
	tooMany := make([]QuestionPreview, MaxCommitItems+1)
	if _, err = CommitPreview(ctx, store.DB, owner.ID, bank.ID, tooMany); err == nil {
		t.Fatal("oversized commit accepted")
	}

	// Rows already flagged with an error (or blank) are skipped, valid rows are normalised.
	skipped := QuestionPreview{Kind: "essay", Prompt: "Baris salah", Weight: 1, Error: "kolom hilang"}
	blank := QuestionPreview{Kind: "essay", Prompt: "   ", Weight: 1}
	essay := QuestionPreview{Kind: "essay", Prompt: "  Jelaskan fotosintesis  ", Weight: 2}
	n, err := CommitPreview(ctx, store.DB, owner.ID, bank.ID, []QuestionPreview{validMC(), skipped, blank, essay})
	if err != nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	var prompt, label string
	if err = store.DB.QueryRow("SELECT prompt FROM questions WHERE bank_id=? AND kind='essay'", bank.ID).Scan(&prompt); err != nil || prompt != "Jelaskan fotosintesis" {
		t.Fatalf("prompt=%q err=%v", prompt, err)
	}
	if err = store.DB.QueryRow("SELECT label FROM question_options o JOIN questions q ON q.id=o.question_id WHERE q.bank_id=? ORDER BY o.position LIMIT 1", bank.ID).Scan(&label); err != nil || label != "A" {
		t.Fatalf("label=%q err=%v", label, err)
	}
	// Admin may commit into any bank.
	if n, err = CommitPreview(ctx, store.DB, 1, bank.ID, []QuestionPreview{validMC()}); err != nil || n != 1 {
		t.Fatalf("admin n=%d err=%v", n, err)
	}
	// Subsequent commits append after existing positions.
	var maxPos, total int
	_ = store.DB.QueryRow("SELECT MAX(position),COUNT(*) FROM questions WHERE bank_id=?", bank.ID).Scan(&maxPos, &total)
	if total != 3 || maxPos != 3 {
		t.Fatalf("total=%d maxPos=%d", total, maxPos)
	}
	if !strings.Contains(DetectImportFormat("a.xlsx", nil), "excel") {
		t.Fatal("format detection regressed")
	}
}
