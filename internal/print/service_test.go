package print

import (
	"context"
	"testing"
	"time"

	"ocbt/internal/academic"
	examdomain "ocbt/internal/exam"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func TestPrintAdminAccessAndProctorScopeDenial(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	_ = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA Cetak", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	proctor, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "proktor.cetak", DisplayName: "Proktor Cetak", Role: "proctor", Password: "password-proktor-123"})
	if err != nil {
		t.Fatal(err)
	}
	academics := academic.New(store.DB)
	class, _ := academics.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-P", Name: "Kelas Cetak"})
	room, _ := academics.CreateMaster(ctx, 1, "room", academic.MasterInput{Code: "R-P", Name: "Ruang Cetak"})
	otherRoom, _ := academics.CreateMaster(ctx, 1, "room", academic.MasterInput{Code: "R-X", Name: "Ruang Lain"})
	session, _ := academics.CreateMaster(ctx, 1, "school-session", academic.MasterInput{Code: "S-P", Name: "Sesi Cetak"})
	_, _ = academics.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "C-01", Username: "siswa.cetak", DisplayName: "Siswa Cetak", Password: "password-siswa", ClassID: &class.ID, RoomID: &room.ID, SchoolSessionID: &session.ID})
	_ = academics.SetStaffRooms(ctx, 1, proctor.ID, []int64{room.ID})
	_ = academics.SetStaffSessions(ctx, 1, proctor.ID, []int64{session.ID})
	exams := examdomain.New(store.DB)
	bank, _ := exams.CreateBank(ctx, 1, examdomain.BankInput{Code: "PRINT", Title: "Bank Cetak"})
	_ = exams.AddQuestion(ctx, 1, "admin", bank.ID, examdomain.QuestionInput{Kind: "essay", Prompt: "Esai", Weight: 1})
	start := time.Now().UTC().Add(time.Hour)
	exam, err := exams.CreateExam(ctx, 1, examdomain.ExamInput{
		Code: "PR-1", Title: "Ujian Cetak", BankID: bank.ID, DurationMinutes: 30,
		StartsAt: start, EndsAt: start.Add(time.Hour), ClassIDs: []int64{class.ID}, RoomIDs: []int64{room.ID}, SchoolSessionIDs: []int64{session.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	svc := New(store.DB)
	kartu, err := svc.Kartu(ctx, 1, "admin", class.ID)
	if err != nil || kartu.Count != 1 || kartu.SchoolName != "SMA Cetak" || kartu.Students[0].StudentNumber != "C-01" {
		t.Fatalf("kartu=%+v err=%v", kartu, err)
	}
	if _, err = svc.Kartu(ctx, proctor.ID, "proctor", class.ID); err == nil {
		t.Fatal("proctor printed kartu")
	}
	hadir, err := svc.Hadir(ctx, 1, "admin", exam.ID, room.ID, session.ID)
	if err != nil || hadir.Count != 1 || hadir.ExamTitle != "Ujian Cetak" {
		t.Fatalf("hadir admin=%+v err=%v", hadir, err)
	}
	if _, err = svc.Hadir(ctx, proctor.ID, "proctor", exam.ID, room.ID, session.ID); err != nil {
		t.Fatalf("assigned proctor should print hadir: %v", err)
	}
	if _, err = svc.Hadir(ctx, proctor.ID, "proctor", exam.ID, otherRoom.ID, session.ID); err == nil {
		t.Fatal("proctor printed outside room assignment")
	}
	ba, err := svc.BeritaAcara(ctx, 1, "admin", exam.ID, room.ID, session.ID)
	if err != nil || ba.Title != "Berita Acara Ujian" || ba.Count != 1 {
		t.Fatalf("berita acara=%+v err=%v", ba, err)
	}
}
