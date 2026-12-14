package print

import (
	"context"
	"strings"
	"testing"

	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func TestAttemptJawabanEscapesAndHonoursKeyFlag(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	if err = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA <Cetak>", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	teacher, _ := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.cetak", DisplayName: "Guru", Role: "teacher", Password: "password-guru-123"})
	proctor, _ := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "proktor.cetak", DisplayName: "Proktor", Role: "proctor", Password: "password-proktor-123"})
	svc := New(store.DB)
	in := AttemptAnswersInput{
		ExamTitle: `UTS <b>Mat</b>`, StudentName: `Budi "Si" <i>`, Username: "budi", SubmittedAt: "2026-01-01T00:00:00Z",
		Items: []AttemptAnswerRow{
			{Position: 1, Kind: "multiple-choice", Prompt: "1 < 2 ?", Answer: "<script>alert(1)</script>", CorrectKey: "A", Displayed: true},
			{Position: 2, Kind: "essay", Prompt: "Jelaskan", Answer: "   ", Displayed: false},
		},
	}
	doc, err := svc.AttemptJawaban(ctx, 1, "admin", in)
	if err != nil || doc.Count != 2 {
		t.Fatalf("doc=%+v err=%v", doc, err)
	}
	if strings.Contains(doc.HTML, "<script>") || strings.Contains(doc.HTML, "<b>Mat") || strings.Contains(doc.HTML, "<i>") {
		t.Fatalf("html contains unescaped input:\n%s", doc.HTML)
	}
	for _, want := range []string{"SMA &lt;Cetak&gt;", "(kosong)", "Tidak ditampilkan pada attempt", "&lt;script&gt;"} {
		if !strings.Contains(doc.HTML, want) {
			t.Fatalf("html missing %q", want)
		}
	}
	if strings.Contains(doc.HTML, "Kunci:") {
		t.Fatal("answer key printed although WithKeys=false")
	}
	in.WithKeys = true
	doc, err = svc.AttemptJawaban(ctx, teacher.ID, "teacher", in)
	if err != nil || !strings.Contains(doc.HTML, "Kunci: A") {
		t.Fatalf("keys missing err=%v", err)
	}
	if _, err = svc.AttemptJawaban(ctx, proctor.ID, "proctor", in); err == nil {
		t.Fatal("proctor printed participant answers")
	}
	if _, err = svc.AttemptJawaban(ctx, proctor.ID, "teacher", in); err == nil {
		t.Fatal("proctor forged teacher role")
	}
	if _, err = svc.AttemptJawaban(ctx, 9999, "admin", in); err == nil {
		t.Fatal("unknown actor printed answers")
	}
}
