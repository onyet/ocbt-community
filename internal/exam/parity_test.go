package exam

import (
	"context"
	"strings"
	"testing"
	"time"

	"ocbt/internal/academic"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

type parityFixture struct {
	t        *testing.T
	ctx      context.Context
	store    *storage.Store
	svc      *Service
	ids      *identity.Service
	acad     *academic.Service
	teacher  identity.User
	other    identity.User
	proctorA identity.User
	proctorB identity.User
	class    academic.Master
	roomA    academic.Master
	roomB    academic.Master
}

func newParityFixture(t *testing.T) *parityFixture {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.DB.Close() })
	ctx := context.Background()
	f := &parityFixture{t: t, ctx: ctx, store: store}
	f.ids = identity.New(store.DB)
	if err = f.ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA Contoh", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	mk := func(username, role string) identity.User {
		a, e := f.ids.CreateStaff(ctx, 1, identity.AccountInput{Username: username, DisplayName: username, Role: role, Password: "password-staf-123"})
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	f.teacher = mk("guru.satu", "teacher")
	f.other = mk("guru.dua", "teacher")
	f.proctorA = mk("proktor.a", "proctor")
	f.proctorB = mk("proktor.b", "proctor")
	f.acad = academic.New(store.DB)
	master := func(kind, code, name string) academic.Master {
		m, e := f.acad.CreateMaster(ctx, 1, kind, academic.MasterInput{Code: code, Name: name})
		if e != nil {
			t.Fatal(e)
		}
		return m
	}
	f.class = master("class", "X-A", "Kelas X A")
	f.roomA = master("room", "R-A", "Ruang A")
	f.roomB = master("room", "R-B", "Ruang B")
	if err = f.acad.SetStaffRooms(ctx, 1, f.proctorA.ID, []int64{f.roomA.ID}); err != nil {
		t.Fatal(err)
	}
	if err = f.acad.SetStaffRooms(ctx, 1, f.proctorB.ID, []int64{f.roomB.ID}); err != nil {
		t.Fatal(err)
	}
	f.svc = New(store.DB)
	return f
}

func (f *parityFixture) student(number string, room *int64) {
	f.t.Helper()
	if _, err := f.acad.CreateStudent(f.ctx, 1, academic.StudentInput{StudentNumber: number, Username: "siswa" + number, DisplayName: "Siswa " + number, Password: "password-siswa", ClassID: &f.class.ID, RoomID: room}); err != nil {
		f.t.Fatal(err)
	}
}

func mcQuestion(prompt string) QuestionInput {
	return QuestionInput{Kind: "multiple-choice", Prompt: prompt, Weight: 1, Options: []OptionInput{{Label: "A", Content: "benar", Correct: true}, {Label: "B", Content: "salah"}, {Label: "C", Content: "salah juga"}}}
}

func (f *parityFixture) bankWithQuestion(owner int64, code string) Bank {
	f.t.Helper()
	b, err := f.svc.CreateBank(f.ctx, 1, BankInput{Code: code, Title: "Bank " + code, OwnerUserID: owner})
	if err != nil {
		f.t.Fatal(err)
	}
	if err = f.svc.AddQuestion(f.ctx, 1, "admin", b.ID, mcQuestion("Soal "+code)); err != nil {
		f.t.Fatal(err)
	}
	return b
}

func (f *parityFixture) draftExam(actor int64, code string, bankID int64, rooms []int64) Exam {
	f.t.Helper()
	start := time.Now().UTC().Add(time.Hour)
	e, err := f.svc.CreateExam(f.ctx, actor, ExamInput{Code: code, Title: "Ujian " + code, BankID: bankID, DurationMinutes: 60, StartsAt: start, EndsAt: start.Add(2 * time.Hour), ClassIDs: []int64{f.class.ID}, RoomIDs: rooms})
	if err != nil {
		f.t.Fatal(err)
	}
	return e
}

func TestCopyBankCopiesQuestionMediaToCorrectQuestion(t *testing.T) {
	f := newParityFixture(t)
	bank, err := f.svc.CreateBank(f.ctx, 1, BankInput{Code: "ASAL", Title: "Bank Asal", OwnerUserID: f.teacher.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"Soal pertama", "Soal kedua", "Soal ketiga"} {
		if err = f.svc.AddQuestion(f.ctx, f.teacher.ID, "teacher", bank.ID, mcQuestion(p)); err != nil {
			t.Fatal(err)
		}
	}
	items, err := f.svc.ListQuestions(f.ctx, f.teacher.ID, "teacher", bank.ID)
	if err != nil || len(items) != 3 {
		t.Fatalf("items=%v err=%v", items, err)
	}
	// Media only on the second question.
	if _, err = f.store.DB.Exec(`INSERT INTO question_media(question_id,kind,mime,byte_size,sha256,relative_path,created_at) VALUES(?,?,?,?,?,?,?)`,
		items[1].ID, "image", "image/png", 10, strings.Repeat("a", 64), "x/gambar.png", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	copyBank, err := f.svc.CopyBank(f.ctx, f.teacher.ID, "teacher", bank.ID, BankInput{})
	if err != nil {
		t.Fatal(err)
	}
	if copyBank.OwnerUserID != f.teacher.ID || copyBank.Code != "ASAL-CP" || !strings.Contains(copyBank.Title, "salinan") {
		t.Fatalf("copy=%+v", copyBank)
	}
	copied, err := f.svc.ListQuestions(f.ctx, f.teacher.ID, "teacher", copyBank.ID)
	if err != nil || len(copied) != 3 {
		t.Fatalf("copied=%v err=%v", copied, err)
	}
	for i, q := range copied {
		if q.Prompt != items[i].Prompt || len(q.Options) != 3 || !q.Options[0].Correct {
			t.Fatalf("question %d mismatch: %+v", i, q)
		}
		var n int
		if err = f.store.DB.QueryRow("SELECT COUNT(*) FROM question_media WHERE question_id=?", q.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		want := 0
		if i == 1 {
			want = 1
		}
		if n != want {
			t.Fatalf("question %d media count=%d want %d", i, n, want)
		}
	}
	var path string
	if err = f.store.DB.QueryRow("SELECT relative_path FROM question_media WHERE question_id=?", copied[1].ID).Scan(&path); err != nil || path != "x/gambar.png" {
		t.Fatalf("path=%q err=%v", path, err)
	}
	// The original keeps its own media row.
	var origin int
	_ = f.store.DB.QueryRow("SELECT COUNT(*) FROM question_media WHERE question_id=?", items[1].ID).Scan(&origin)
	if origin != 1 {
		t.Fatalf("original media rows=%d", origin)
	}
}

func TestCopyBankRejectsOtherTeacherAndProctor(t *testing.T) {
	f := newParityFixture(t)
	bank := f.bankWithQuestion(f.teacher.ID, "PRIV")
	if _, err := f.svc.CopyBank(f.ctx, f.other.ID, "teacher", bank.ID, BankInput{}); err == nil {
		t.Fatal("other teacher copied a bank they do not own")
	}
	if _, err := f.svc.CopyBank(f.ctx, f.proctorA.ID, "proctor", bank.ID, BankInput{}); err == nil {
		t.Fatal("proctor copied a bank")
	}
	if _, err := f.svc.CopyBank(f.ctx, f.other.ID, "admin", bank.ID, BankInput{}); err == nil {
		t.Fatal("teacher forged admin role to copy a bank")
	}
	if _, err := f.svc.CopyBank(f.ctx, f.teacher.ID, "teacher", 9999, BankInput{}); err == nil {
		t.Fatal("copying a missing bank succeeded")
	}
}

func TestProctorPublishCloseAndListScope(t *testing.T) {
	f := newParityFixture(t)
	f.student("001", &f.roomA.ID)
	f.student("002", &f.roomB.ID)
	bank := f.bankWithQuestion(f.teacher.ID, "BNK")
	examA := f.draftExam(1, "UJ-A", bank.ID, []int64{f.roomA.ID})
	examB := f.draftExam(1, "UJ-B", bank.ID, []int64{f.roomB.ID})

	// ListExams returns only the proctor's scoped exams.
	listA, err := f.svc.ListExams(f.ctx, f.proctorA.ID, "proctor")
	if err != nil {
		t.Fatal(err)
	}
	if len(listA) != 1 || listA[0].ID != examA.ID {
		t.Fatalf("proctor A list=%+v", listA)
	}
	listB, err := f.svc.ListExams(f.ctx, f.proctorB.ID, "proctor")
	if err != nil || len(listB) != 1 || listB[0].ID != examB.ID {
		t.Fatalf("proctor B list=%+v err=%v", listB, err)
	}
	if _, err = f.svc.ListExams(f.ctx, f.proctorA.ID, "teacher"); err == nil {
		t.Fatal("proctor forged teacher role to list exams")
	}

	// Out-of-scope publish is rejected and leaves the exam in draft.
	if err = f.svc.Publish(f.ctx, f.proctorA.ID, examB.ID); err == nil {
		t.Fatal("proctor published an exam from another room")
	}
	var status string
	_ = f.store.DB.QueryRow("SELECT status FROM exams WHERE id=?", examB.ID).Scan(&status)
	if status != "draft" {
		t.Fatalf("status=%s after rejected publish", status)
	}
	// In-scope publish works even though the proctor does not own the bank.
	if err = f.svc.Publish(f.ctx, f.proctorA.ID, examA.ID); err != nil {
		t.Fatalf("scoped proctor publish: %v", err)
	}
	if err = f.svc.Close(f.ctx, f.proctorB.ID, examA.ID); err == nil {
		t.Fatal("proctor B closed proctor A exam")
	}
	if err = f.svc.Close(f.ctx, f.proctorA.ID, examA.ID); err != nil {
		t.Fatalf("scoped proctor close: %v", err)
	}
	// Other teachers still cannot publish exams on a bank they do not own.
	if err = f.svc.Publish(f.ctx, f.other.ID, examB.ID); err == nil {
		t.Fatal("non-owner teacher published another teacher bank exam")
	}
}

func TestProctorWithoutAssignmentSeesNothing(t *testing.T) {
	f := newParityFixture(t)
	f.student("001", &f.roomA.ID)
	unassigned, err := f.ids.CreateStaff(f.ctx, 1, identity.AccountInput{Username: "proktor.c", DisplayName: "Proktor C", Role: "proctor", Password: "password-staf-123"})
	if err != nil {
		t.Fatal(err)
	}
	bank := f.bankWithQuestion(f.teacher.ID, "BNK2")
	exam := f.draftExam(1, "UJ-C", bank.ID, nil)
	list, err := f.svc.ListExams(f.ctx, unassigned.ID, "proctor")
	if err != nil || len(list) != 0 {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	if err = f.svc.Publish(f.ctx, unassigned.ID, exam.ID); err == nil {
		t.Fatal("unassigned proctor published an exam")
	}
}

func TestTeacherListExamsOnlyOwnBanks(t *testing.T) {
	f := newParityFixture(t)
	f.student("001", &f.roomA.ID)
	b1 := f.bankWithQuestion(f.teacher.ID, "T1")
	b2 := f.bankWithQuestion(f.other.ID, "T2")
	e1 := f.draftExam(1, "E1", b1.ID, nil)
	f.draftExam(1, "E2", b2.ID, nil)
	list, err := f.svc.ListExams(f.ctx, f.teacher.ID, "teacher")
	if err != nil || len(list) != 1 || list[0].ID != e1.ID {
		t.Fatalf("teacher list=%+v err=%v", list, err)
	}
	all, err := f.svc.ListExams(f.ctx, 1, "admin")
	if err != nil || len(all) != 2 {
		t.Fatalf("admin list=%+v err=%v", all, err)
	}
}

func TestExamRulesTextRoundTrips(t *testing.T) {
	f := newParityFixture(t)
	bank := f.bankWithQuestion(f.teacher.ID, "RUL")
	start := time.Now().UTC().Add(time.Hour)
	e, err := f.svc.CreateExam(f.ctx, 1, ExamInput{Code: "RUL-1", Title: "Aturan", BankID: bank.ID, DurationMinutes: 30, StartsAt: start, EndsAt: start.Add(time.Hour), ClassIDs: []int64{f.class.ID}, RulesText: "  Dilarang membuka tab lain.  "})
	if err != nil || e.RulesText != "Dilarang membuka tab lain." {
		t.Fatalf("exam=%+v err=%v", e, err)
	}
	updated, err := f.svc.UpdateExam(f.ctx, 1, e.ID, ExamInput{Code: "RUL-1", Title: "Aturan", BankID: bank.ID, DurationMinutes: 30, StartsAt: start, EndsAt: start.Add(time.Hour), ClassIDs: []int64{f.class.ID}, RulesText: "Aturan baru"})
	if err != nil || updated.RulesText != "Aturan baru" {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
}
