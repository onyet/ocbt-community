package lms

import (
	"context"
	"strings"
	"testing"
	"time"

	"ocbt/internal/academic"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

type lmsFixture struct {
	ctx      context.Context
	svc      *Service
	admin    int64
	teacher  identity.User
	other    identity.User
	inClass  academic.Student
	outClass academic.Student
	class    academic.Master
}

func newLMSFixture(t *testing.T) *lmsFixture {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.DB.Close() })
	ctx := context.Background()
	ids := identity.New(store.DB)
	if err = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA <Uji>", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	f := &lmsFixture{ctx: ctx, admin: 1}
	f.teacher, _ = ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.satu", DisplayName: "Guru Satu", Role: "teacher", Password: "password-guru-123"})
	f.other, _ = ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.dua", DisplayName: "Guru Dua", Role: "teacher", Password: "password-guru-123"})
	masters := academic.New(store.DB)
	f.class, _ = masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-01", Name: "Kelas X"})
	classB, _ := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-02", Name: "Kelas X2"})
	f.inClass, err = masters.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "0001", Username: "siswa.a", DisplayName: "Siswa A", Password: "password-siswa", ClassID: &f.class.ID})
	if err != nil {
		t.Fatal(err)
	}
	f.outClass, err = masters.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "0002", Username: "siswa.b", DisplayName: "Siswa B", Password: "password-siswa", ClassID: &classB.ID})
	if err != nil {
		t.Fatal(err)
	}
	f.svc = New(store.DB, t.TempDir())
	return f
}

func TestMateriCommentsAccessControl(t *testing.T) {
	f := newLMSFixture(t)
	materi, err := f.svc.CreateMateri(f.ctx, f.teacher.ID, "Bab 1", "Isi", &f.class.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.svc.CreateMateriComment(f.ctx, f.inClass.UserID, materi.ID, "  Pertanyaan saya  "); err != nil {
		t.Fatalf("student in class could not comment: %v", err)
	}
	if _, err = f.svc.CreateMateriComment(f.ctx, f.teacher.ID, materi.ID, "Jawaban guru"); err != nil {
		t.Fatalf("owner teacher could not comment: %v", err)
	}
	if _, err = f.svc.CreateMateriComment(f.ctx, f.outClass.UserID, materi.ID, "Saya bukan kelas ini"); err == nil {
		t.Fatal("student from another class commented")
	}
	if _, err = f.svc.ListMateriComments(f.ctx, f.outClass.UserID, materi.ID); err == nil {
		t.Fatal("student from another class listed comments")
	}
	if _, err = f.svc.CreateMateriComment(f.ctx, f.other.ID, materi.ID, "Guru lain"); err == nil {
		t.Fatal("other teacher commented on materi they do not own")
	}
	if _, err = f.svc.ListMateriComments(f.ctx, f.other.ID, materi.ID); err == nil {
		t.Fatal("other teacher listed comments")
	}
	if _, err = f.svc.CreateMateriComment(f.ctx, f.inClass.UserID, materi.ID, "   "); err == nil {
		t.Fatal("blank comment accepted")
	}
	if _, err = f.svc.CreateMateriComment(f.ctx, f.inClass.UserID, materi.ID, strings.Repeat("x", 4001)); err == nil {
		t.Fatal("oversized comment accepted")
	}
	if _, err = f.svc.CreateMateriComment(f.ctx, f.inClass.UserID, 9999, "materi hilang"); err == nil {
		t.Fatal("comment on a missing materi accepted")
	}
	list, err := f.svc.ListMateriComments(f.ctx, f.admin, materi.ID)
	if err != nil || len(list) != 2 || list[0].Body != "Pertanyaan saya" || list[0].AuthorName != "Siswa A" || list[1].AuthorName != "Guru Satu" {
		t.Fatalf("list=%+v err=%v", list, err)
	}
}

func TestPrintTugasHTMLEscapesAndEnforcesOwnership(t *testing.T) {
	f := newLMSFixture(t)
	due := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339Nano)
	tugas, err := f.svc.CreateTugas(f.ctx, f.teacher.ID, `PR <b>1</b>`, "Kerjakan <script>x</script>", due, &f.class.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.svc.SubmitTugas(f.ctx, f.inClass.UserID, tugas.ID, `<img src=x onerror=alert(1)>`); err != nil {
		t.Fatal(err)
	}
	html, err := f.svc.PrintTugasHTML(f.ctx, f.teacher.ID, tugas.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<script>", "<img", "<b>1</b>"} {
		if strings.Contains(html, bad) {
			t.Fatalf("print output contains unescaped %q", bad)
		}
	}
	for _, want := range []string{"SMA &lt;Uji&gt;", "&lt;img src=x onerror=alert(1)&gt;", "Siswa A", "PR &lt;b&gt;1&lt;/b&gt;"} {
		if !strings.Contains(html, want) {
			t.Fatalf("print output missing %q:\n%s", want, html)
		}
	}
	if _, err = f.svc.PrintTugasHTML(f.ctx, f.other.ID, tugas.ID); err == nil {
		t.Fatal("other teacher printed a tugas they do not own")
	}
	if _, err = f.svc.PrintTugasHTML(f.ctx, f.inClass.UserID, tugas.ID); err == nil {
		t.Fatal("student printed a tugas recap")
	}
	if _, err = f.svc.PrintTugasHTML(f.ctx, f.admin, tugas.ID); err != nil {
		t.Fatalf("admin print: %v", err)
	}
	if _, err = f.svc.PrintTugasHTML(f.ctx, f.admin, 9999); err == nil {
		t.Fatal("print of a missing tugas succeeded")
	}
}
