package exam

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"ocbt/internal/academic"
	"ocbt/internal/identity"
	"ocbt/internal/schooltime"
	"ocbt/internal/storage"
)

func TestBankOwnershipAndPublishedSnapshot(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	if err = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA Contoh", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	teacher, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.satu", DisplayName: "Guru Satu", Role: "teacher", Password: "password-guru-123"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.dua", DisplayName: "Guru Dua", Role: "teacher", Password: "password-guru-456"})
	if err != nil {
		t.Fatal(err)
	}
	proctor, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "proktor.satu", DisplayName: "Proktor Satu", Role: "proctor", Password: "password-proktor-123"})
	if err != nil {
		t.Fatal(err)
	}
	masters := academic.New(store.DB)
	class, err := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-A", Name: "Kelas X A"})
	if err != nil {
		t.Fatal(err)
	}
	s := New(store.DB)
	bank, err := s.CreateBank(ctx, 1, BankInput{Code: "MAT-X", Title: "Matematika X", OwnerUserID: teacher.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateBank(ctx, teacher.ID, BankInput{Code: "BANK-OWN", Title: "Bank Milik Guru", OwnerUserID: 1}); err == nil {
		t.Fatal("teacher assigned a new bank to another account")
	}
	if _, err = s.CreateBank(ctx, proctor.ID, BankInput{Code: "BANK-PRO", Title: "Bank Milik Proktor", OwnerUserID: 1}); err == nil {
		t.Fatal("proctor created a question bank through the service")
	}
	if _, err = s.SetGlobalToken(ctx, teacher.ID, "TOKEN-ABCD"); err == nil {
		t.Fatal("teacher changed the global exam token through the service")
	}
	if _, err = s.ListBanks(ctx, other.ID, "admin"); err == nil {
		t.Fatal("teacher forged admin role to list all banks")
	}
	updatedBank, err := s.UpdateBank(ctx, teacher.ID, "teacher", bank.ID, BankInput{Code: "MAT-X-EDIT", Title: "Matematika X Revisi"})
	if err != nil || updatedBank.Title != "Matematika X Revisi" {
		t.Fatalf("updated bank=%+v err=%v", updatedBank, err)
	}
	if _, err = s.UpdateBank(ctx, other.ID, "teacher", bank.ID, BankInput{Code: "NO", Title: "Tidak boleh"}); err == nil {
		t.Fatal("other teacher changed another bank")
	}
	if err = s.SetBankActive(ctx, other.ID, "teacher", bank.ID, false); err == nil {
		t.Fatal("other teacher archived another bank")
	}
	if err = s.SetBankActive(ctx, teacher.ID, "teacher", bank.ID, false); err != nil {
		t.Fatal(err)
	}
	if err = s.SetBankActive(ctx, teacher.ID, "teacher", bank.ID, true); err != nil {
		t.Fatal(err)
	}
	question := QuestionInput{Kind: "multiple-choice", Prompt: "Berapakah 1 + 1?", Weight: 1, Options: []OptionInput{{Label: "A", Content: "2", Correct: true}, {Label: "B", Content: "3"}, {Label: "C", Content: "4"}}}
	if err = s.AddQuestion(ctx, other.ID, "teacher", bank.ID, question); err == nil {
		t.Fatal("other teacher changed bank")
	}
	if err = s.AddQuestion(ctx, other.ID, "admin", bank.ID, question); err == nil {
		t.Fatal("teacher forged admin role to add a question to another bank")
	}
	if err = s.AddQuestion(ctx, teacher.ID, "teacher", bank.ID, question); err != nil {
		t.Fatal(err)
	}
	if err = s.AddQuestion(ctx, teacher.ID, "teacher", bank.ID, QuestionInput{Kind: "essay", Prompt: "Jelaskan hasilnya", Weight: 2}); err != nil {
		t.Fatal(err)
	}
	questions, err := s.ListQuestions(ctx, teacher.ID, "teacher", bank.ID)
	if err != nil || len(questions) != 2 || len(questions[0].Options) != 3 || questions[0].Options[0].Correct != true {
		t.Fatalf("questions=%+v err=%v", questions, err)
	}
	if _, err = s.ListQuestions(ctx, other.ID, "teacher", bank.ID); err == nil {
		t.Fatal("other teacher listed another teacher bank")
	}
	if err = s.UpdateQuestion(ctx, teacher.ID, "teacher", questions[0].ID, QuestionInput{Kind: "multiple-choice", Prompt: "Berapakah 2 + 2?", Weight: 1.5, Options: []OptionInput{{Label: "A", Content: "4", Correct: true}, {Label: "B", Content: "5"}, {Label: "C", Content: "6"}}}); err != nil {
		t.Fatal(err)
	}
	updatedQuestions, err := s.ListQuestions(ctx, teacher.ID, "teacher", bank.ID)
	if err != nil || updatedQuestions[0].Prompt != "Berapakah 2 + 2?" || updatedQuestions[0].Weight != 1.5 || updatedQuestions[0].Options[0].Content != "4" {
		t.Fatalf("updated questions=%+v err=%v", updatedQuestions, err)
	}
	start := time.Now().UTC().Add(time.Hour)
	exam, err := s.CreateExam(ctx, 1, ExamInput{Code: "UTS-X", Title: "UTS Matematika", BankID: bank.ID, DurationMinutes: 60, StartsAt: start, EndsAt: start.Add(2 * time.Hour), AccessToken: "TOKEN-X", ClassIDs: []int64{class.ID}})
	if err != nil {
		t.Fatal(err)
	}
	sharedBankExam, err := s.CreateExam(ctx, teacher.ID, ExamInput{Code: "UTS-GURU", Title: "Ujian Guru", BankID: bank.ID, DurationMinutes: 60, StartsAt: start, EndsAt: start.Add(2 * time.Hour), ClassIDs: []int64{class.ID}})
	if err != nil {
		t.Fatalf("bank owner could not create exam: %v", err)
	}
	if _, err = s.CreateExam(ctx, other.ID, ExamInput{Code: "UTS-LAIN", Title: "Ujian Guru Lain", BankID: bank.ID, DurationMinutes: 60, StartsAt: start, EndsAt: start.Add(2 * time.Hour), ClassIDs: []int64{class.ID}}); err == nil {
		t.Fatal("other teacher created exam from another teacher bank")
	}
	updatedExam, err := s.UpdateExam(ctx, 1, exam.ID, ExamInput{Code: "UTS-X-EDIT", Title: "UTS Revisi", BankID: bank.ID, DurationMinutes: 60, StartsAt: start, EndsAt: start.Add(2 * time.Hour), ClassIDs: []int64{class.ID}})
	if err != nil || updatedExam.Code != "UTS-X-EDIT" {
		t.Fatalf("updated exam=%+v err=%v", updatedExam, err)
	}
	var preservedToken string
	if err = store.DB.QueryRow("SELECT access_token FROM exams WHERE id=?", exam.ID).Scan(&preservedToken); err != nil || preservedToken != "TOKEN-X" {
		t.Fatalf("token unexpectedly changed: %q err=%v", preservedToken, err)
	}
	for _, resource := range []struct {
		table string
		id    int64
	}{{"question_banks", bank.ID}, {"master_data", class.ID}} {
		if _, err = store.DB.Exec("UPDATE "+resource.table+" SET active=0 WHERE id=?", resource.id); err != nil {
			t.Fatal(err)
		}
		if err = s.Publish(ctx, 1, exam.ID); err == nil {
			t.Fatalf("published with archived %s", resource.table)
		}
		if _, err = store.DB.Exec("UPDATE "+resource.table+" SET active=1 WHERE id=?", resource.id); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.Publish(ctx, 1, exam.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ListExams(ctx, other.ID, "admin"); err == nil {
		t.Fatal("teacher forged admin role to list all exams")
	}
	if err = s.SetResultsVisible(ctx, other.ID, "admin", exam.ID, true); err == nil {
		t.Fatal("teacher forged admin role to publish another teacher's results")
	}
	if err = s.SetResultsVisible(ctx, teacher.ID, "admin", exam.ID, true); err == nil {
		t.Fatal("service accepted a claimed role that differs from the account")
	}
	if err = s.SetResultsVisible(ctx, teacher.ID, "teacher", exam.ID, true); err != nil {
		t.Fatalf("bank owner could not publish results: %v", err)
	}
	var before string
	if err = store.DB.QueryRow("SELECT snapshot_json FROM exams WHERE id=?", exam.ID).Scan(&before); err != nil || before == "" {
		t.Fatal("snapshot missing", err)
	}
	var snapshot []snapshotQuestion
	if err = json.Unmarshal([]byte(before), &snapshot); err != nil || len(snapshot) != 2 || len(snapshot[0].Options) != 3 || len(snapshot[1].Options) != 0 {
		t.Fatalf("invalid structured snapshot: %+v err=%v", snapshot, err)
	}
	if err = s.AddQuestion(ctx, teacher.ID, "teacher", bank.ID, QuestionInput{Kind: "essay", Prompt: "Soal tambahan setelah publish", Weight: 2}); err != nil {
		t.Fatal(err)
	}
	var after string
	store.DB.QueryRow("SELECT snapshot_json FROM exams WHERE id=?", exam.ID).Scan(&after)
	if before != after {
		t.Fatal("published snapshot changed after bank edit")
	}
	if err = s.Publish(ctx, teacher.ID, sharedBankExam.ID); err != nil {
		t.Fatalf("second exam using the same bank did not publish: %v", err)
	}
	var secondSnapshot string
	if err = store.DB.QueryRow("SELECT snapshot_json FROM exams WHERE id=?", sharedBankExam.ID).Scan(&secondSnapshot); err != nil {
		t.Fatal(err)
	}
	var secondQuestions []snapshotQuestion
	if err = json.Unmarshal([]byte(secondSnapshot), &secondQuestions); err != nil || len(secondQuestions) != 3 || len(snapshot) != 2 {
		t.Fatalf("exams sharing a bank did not freeze independent snapshots: first=%d second=%d err=%v", len(snapshot), len(secondQuestions), err)
	}
	if err = s.Publish(ctx, 1, exam.ID); err == nil {
		t.Fatal("published exam republished")
	}
	if err = s.Close(ctx, other.ID, exam.ID); err == nil {
		t.Fatal("other teacher closed another teacher exam")
	}
	if err = s.Close(ctx, 1, exam.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteQuestion(ctx, other.ID, "teacher", updatedQuestions[0].ID); err == nil {
		t.Fatal("other teacher deleted another teacher question")
	}
	if err = s.DeleteQuestion(ctx, teacher.ID, "teacher", updatedQuestions[0].ID); err != nil {
		t.Fatal(err)
	}
	remaining, err := s.ListQuestions(ctx, teacher.ID, "teacher", bank.ID)
	if err != nil || len(remaining) != 2 {
		t.Fatalf("remaining=%+v err=%v", remaining, err)
	}
	if err = s.DuplicateQuestion(ctx, teacher.ID, "teacher", remaining[0].ID); err != nil {
		t.Fatal(err)
	}
	duplicated, err := s.ListQuestions(ctx, teacher.ID, "teacher", bank.ID)
	foundCopy := false
	for _, item := range duplicated {
		if item.Prompt == remaining[0].Prompt+" (salinan)" {
			foundCopy = true
		}
	}
	if err != nil || len(duplicated) != 3 || !foundCopy {
		t.Fatalf("duplicated=%+v err=%v", duplicated, err)
	}
}

func TestMultipleChoiceOptionCountMatchesLegacyRange(t *testing.T) {
	for _, count := range []int{2, 3, 4, 5, 6} {
		options := make([]OptionInput, count)
		for i := range options {
			options[i] = OptionInput{Label: string(rune('A' + i)), Content: "Pilihan"}
		}
		options[0].Correct = true
		err := validateQuestion(&QuestionInput{Kind: "multiple-choice", Prompt: "Pertanyaan tes", Weight: 1, Options: options})
		if count >= 3 && count <= 5 && err != nil {
			t.Errorf("legacy-supported %d-option question rejected: %v", count, err)
		}
		if (count < 3 || count > 5) && err == nil {
			t.Errorf("unsupported %d-option question accepted", count)
		}
	}
}

func TestBankRejectsNonSubjectReference(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	_ = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	masters := academic.New(store.DB)
	class, _ := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-C", Name: "Kelas X C"})
	s := New(store.DB)
	if _, err = s.CreateBank(ctx, 1, BankInput{Code: "BAD", Title: "Referensi Salah", SubjectID: &class.ID}); err == nil {
		t.Fatal("class accepted as subject")
	}
}

func TestMultipleChoiceRequiresExactlyOneKey(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	_ = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	s := New(store.DB)
	bank, err := s.CreateBank(ctx, 1, BankInput{Code: "B1", Title: "Bank Satu"})
	if err != nil {
		t.Fatal(err)
	}
	bad := QuestionInput{Kind: "multiple-choice", Prompt: "Pilih jawaban", Weight: 1, Options: []OptionInput{{Label: "A", Content: "Satu"}, {Label: "B", Content: "Dua"}}}
	if err = s.AddQuestion(ctx, 1, "admin", bank.ID, bad); err == nil {
		t.Fatal("question without key accepted")
	}
	valid := QuestionInput{Kind: "multiple-choice", Prompt: "Pilih jawaban valid", Weight: 1, Options: []OptionInput{{Label: "A", Content: "Satu", Correct: true}, {Label: "B", Content: "Dua"}, {Label: "C", Content: "Tiga"}}}
	if err = s.AddQuestion(ctx, 1, "admin", bank.ID, valid); err != nil {
		t.Fatal(err)
	}
	duplicate := valid
	duplicate.Prompt = "Label duplikat"
	duplicate.Options[1].Label = "A"
	if err = s.AddQuestion(ctx, 1, "admin", bank.ID, duplicate); err == nil {
		t.Fatal("duplicate option label accepted")
	}
}

func TestEssayOnlyBankCanBePublished(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	_ = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	masters := academic.New(store.DB)
	class, _ := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-B", Name: "Kelas X B"})
	s := New(store.DB)
	bank, _ := s.CreateBank(ctx, 1, BankInput{Code: "ESSAY", Title: "Bank Esai"})
	if err = s.AddQuestion(ctx, 1, "admin", bank.ID, QuestionInput{Kind: "essay", Prompt: "Jelaskan proses fotosintesis", Weight: 2}); err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().Add(time.Hour)
	exam, err := s.CreateExam(ctx, 1, ExamInput{Code: "ESSAY-1", Title: "Ujian Esai", BankID: bank.ID, DurationMinutes: 30, StartsAt: start, EndsAt: start.Add(time.Hour), ClassIDs: []int64{class.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Publish(ctx, 1, exam.ID); err != nil {
		t.Fatal(err)
	}
}

func TestPublishedSchedulesLimitStudentToOwnClass(t *testing.T) {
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
	academics := academic.New(store.DB)
	classA, _ := academics.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-A", Name: "Kelas X A"})
	classB, _ := academics.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-B", Name: "Kelas X B"})
	student, err := academics.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "001", Username: "siswa001", DisplayName: "Siswa Satu", Password: "password-siswa", ClassID: &classA.ID})
	if err != nil {
		t.Fatal(err)
	}
	service := New(store.DB)
	bank, _ := service.CreateBank(ctx, 1, BankInput{Code: "BANK", Title: "Bank Ujian"})
	if err = service.AddQuestion(ctx, 1, "admin", bank.ID, QuestionInput{Kind: "essay", Prompt: "Jelaskan jawaban Anda", Weight: 1}); err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().Add(time.Hour)
	for i, target := range []int64{classA.ID, classB.ID} {
		exam, createErr := service.CreateExam(ctx, 1, ExamInput{Code: []string{"UJIAN-A", "UJIAN-B"}[i], Title: []string{"Ujian Kelas A", "Ujian Kelas B"}[i], BankID: bank.ID, DurationMinutes: 30, StartsAt: start, EndsAt: start.Add(time.Hour), ClassIDs: []int64{target}})
		if createErr != nil {
			t.Fatal(createErr)
		}
		if err = service.Publish(ctx, 1, exam.ID); err != nil {
			t.Fatal(err)
		}
	}
	studentItems, err := service.ListPublishedSchedules(ctx, student.UserID, "student")
	if err != nil || len(studentItems) != 1 || studentItems[0].Code != "UJIAN-A" || len(studentItems[0].Classes) != 1 {
		t.Fatalf("student schedule scope invalid: %+v err=%v", studentItems, err)
	}
	staffItems, err := service.ListPublishedSchedules(ctx, 1, "admin")
	if err != nil || len(staffItems) != 2 {
		t.Fatalf("staff schedules invalid: %+v err=%v", staffItems, err)
	}
}

func TestSchoolTimezoneExamWindowEligibility(t *testing.T) {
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
	academics := academic.New(store.DB)
	class, err := academics.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-TZ", Name: "Kelas TZ"})
	if err != nil {
		t.Fatal(err)
	}
	student, err := academics.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "TZ-01", Username: "siswa.tz", DisplayName: "Siswa TZ", Password: "password-siswa", ClassID: &class.ID})
	if err != nil {
		t.Fatal(err)
	}
	s := New(store.DB)
	loc, err := s.SchoolLocation(ctx)
	if err != nil || loc.String() != "Asia/Jakarta" {
		t.Fatalf("school location=%v err=%v", loc, err)
	}
	start, err := schooltime.ParseSchoolLocal(loc, "2026-06-01 07:00")
	if err != nil {
		t.Fatal(err)
	}
	end, err := schooltime.ParseSchoolLocal(loc, "2026-06-01 09:00")
	if err != nil {
		t.Fatal(err)
	}
	bank, err := s.CreateBank(ctx, 1, BankInput{Code: "TZ-BANK", Title: "Bank TZ"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AddQuestion(ctx, 1, "admin", bank.ID, QuestionInput{Kind: "essay", Prompt: "Jelaskan", Weight: 1}); err != nil {
		t.Fatal(err)
	}
	exam, err := s.CreateExam(ctx, 1, ExamInput{Code: "TZ-EXAM", Title: "Ujian Pagi", BankID: bank.ID, DurationMinutes: 60, StartsAt: start, EndsAt: end, ClassIDs: []int64{class.ID}})
	if err != nil {
		t.Fatal(err)
	}
	var storedStart, storedEnd string
	if err = store.DB.QueryRow("SELECT starts_at,ends_at FROM exams WHERE id=?", exam.ID).Scan(&storedStart, &storedEnd); err != nil {
		t.Fatal(err)
	}
	parsedStart, err := time.Parse(time.RFC3339Nano, storedStart)
	if err != nil {
		t.Fatal(err)
	}
	parsedEnd, err := time.Parse(time.RFC3339Nano, storedEnd)
	if err != nil {
		t.Fatal(err)
	}
	if parsedStart.UTC().Hour() != 0 || parsedEnd.UTC().Hour() != 2 {
		t.Fatalf("stored UTC window wrong: start=%s end=%s", parsedStart.UTC(), parsedEnd.UTC())
	}
	if err = s.Publish(ctx, 1, exam.ID); err != nil {
		t.Fatal(err)
	}
	inside := time.Date(2026, 6, 1, 0, 30, 0, 0, time.UTC) // 07:30 WIB
	outside := time.Date(2026, 6, 1, 2, 0, 0, 0, time.UTC) // 09:00 WIB exclusive
	if !schooltime.InWindow(inside, parsedStart, parsedEnd) {
		t.Fatal("eligibility should allow 07:30 WIB when stored as UTC")
	}
	if schooltime.InWindow(outside, parsedStart, parsedEnd) {
		t.Fatal("eligibility should reject exact end instant")
	}
	_ = student
}

func TestInvalidReligionFilterRejected(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	_ = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	academics := academic.New(store.DB)
	class, _ := academics.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-RF", Name: "Kelas RF"})
	s := New(store.DB)
	bank, _ := s.CreateBank(ctx, 1, BankInput{Code: "RF", Title: "Bank RF"})
	_ = s.AddQuestion(ctx, 1, "admin", bank.ID, QuestionInput{Kind: "essay", Prompt: "Esai", Weight: 1})
	start := time.Now().UTC().Add(time.Hour)
	if _, err = s.CreateExam(ctx, 1, ExamInput{Code: "RF-1", Title: "Filter Salah", BankID: bank.ID, DurationMinutes: 30, StartsAt: start, EndsAt: start.Add(time.Hour), ClassIDs: []int64{class.ID}, ReligionFilter: "TidakAda"}); err == nil {
		t.Fatal("invalid religion filter accepted")
	}
	if _, err = s.CreateExam(ctx, 1, ExamInput{Code: "RF-2", Title: "Filter Islam", BankID: bank.ID, DurationMinutes: 30, StartsAt: start, EndsAt: start.Add(time.Hour), ClassIDs: []int64{class.ID}, ReligionFilter: "Islam"}); err != nil {
		t.Fatal(err)
	}
}
