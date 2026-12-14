package lms

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"ocbt/internal/academic"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func TestMateriTugasAbsensiRegistrasiBanner(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	_ = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA LMS", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	teacher, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.lms", DisplayName: "Guru LMS", Role: "teacher", Password: "password-guru-123"})
	if err != nil {
		t.Fatal(err)
	}
	masters := academic.New(store.DB)
	class, _ := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-01", Name: "Kelas X"})
	student, err := masters.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "0001", Username: "siswa.lms", DisplayName: "Siswa LMS", Password: "password-siswa", ClassID: &class.ID})
	if err != nil {
		t.Fatal(err)
	}
	svc := New(store.DB, t.TempDir())
	materi, err := svc.CreateMateri(ctx, teacher.ID, "Bab 1", "Isi materi", &class.ID)
	if err != nil || materi.ID == 0 {
		t.Fatalf("materi: %+v err=%v", materi, err)
	}
	studentMateri, err := svc.ListMateri(ctx, student.UserID)
	if err != nil || len(studentMateri) != 1 {
		t.Fatalf("student materi: %+v err=%v", studentMateri, err)
	}
	due := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339Nano)
	tugas, err := svc.CreateTugas(ctx, teacher.ID, "PR 1", "Kerjakan", due, &class.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SubmitTugas(ctx, student.UserID, tugas.ID, "Jawaban saya"); err != nil {
		t.Fatal(err)
	}
	tanggal := time.Now().UTC().Format("2006-01-02")
	if _, err = svc.UpsertAbsensi(ctx, 1, student.UserID, tanggal, "hadir", ""); err != nil {
		t.Fatal(err)
	}
	abs, err := svc.ListAbsensi(ctx, 1, tanggal)
	if err != nil || len(abs) != 1 {
		t.Fatalf("absensi: %+v err=%v", abs, err)
	}
	reg, err := svc.Register(ctx, "0009", "Calon Siswa", "calon9", "password-calon", "X-01")
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.ApproveRegistrasi(ctx, 1, reg.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = ids.Login(ctx, "calon9", "password-calon"); err != nil {
		t.Fatalf("approved registration login: %v", err)
	}
	att, err := svc.AddMateriAttachment(ctx, teacher.ID, materi.ID, "ringkas.txt", strings.NewReader("isi lampiran"))
	if err != nil || att.ID == 0 {
		t.Fatalf("attachment: %+v err=%v", att, err)
	}
	atts, err := svc.ListMateriAttachments(ctx, student.UserID, materi.ID)
	if err != nil || len(atts) != 1 {
		t.Fatalf("list attachments: %+v err=%v", atts, err)
	}
	subFile, err := svc.SubmitTugasFile(ctx, student.UserID, tugas.ID, "Jawaban file", "jawab.txt", strings.NewReader("ok"))
	if err != nil {
		t.Fatal(err)
	}
	if subFile.RelativePath == "" || !strings.Contains(subFile.RelativePath, "files/tugas/") {
		t.Fatalf("submit file path: %+v", subFile)
	}
	listed, err := svc.ListTugasSubmissions(ctx, teacher.ID, tugas.ID)
	if err != nil || len(listed) != 1 || listed[0].RelativePath == "" || listed[0].StudentName == "" {
		t.Fatalf("list submissions: %+v err=%v", listed, err)
	}
	if _, err = svc.ListTugasSubmissions(ctx, student.UserID, tugas.ID); err == nil {
		t.Fatal("student must not list submissions")
	}
	if err = svc.GradeSubmission(ctx, student.UserID, listed[0].ID, 80, "ok"); err == nil {
		t.Fatal("student must not grade")
	}
	if err = svc.GradeSubmission(ctx, teacher.ID, listed[0].ID, 90, "bagus"); err != nil {
		t.Fatal(err)
	}
	rekap, err := svc.RekapAbsensi(ctx, 1, tanggal, &class.ID)
	if err != nil || rekap.Total != 1 || rekap.ByStatus["hadir"] != 1 {
		t.Fatalf("rekap: %+v err=%v", rekap, err)
	}
	otherClass, _ := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-02", Name: "Kelas Y"})
	rekapEmpty, err := svc.RekapAbsensi(ctx, 1, tanggal, &otherClass.ID)
	if err != nil || rekapEmpty.Total != 0 {
		t.Fatalf("rekap class filter: %+v err=%v", rekapEmpty, err)
	}
	banner, err := svc.CreateBannerImage(ctx, 1, "Pengumuman", "https://example.invalid", 1, "banner.png", bytes.NewReader(png1x1()))
	if err != nil || banner.ImagePath == "" {
		t.Fatalf("banner image: %+v err=%v", banner, err)
	}
	banners, err := svc.ListBanners(ctx, true)
	if err != nil || len(banners) != 1 {
		t.Fatalf("banners: %+v err=%v", banners, err)
	}
}

func png1x1() []byte {
	// minimal 1x1 PNG
	return []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
		0xde, 0x00, 0x00, 0x00, 0x0c, 0x49, 0x44, 0x41, 0x54, 0x08, 0xd7, 0x63, 0xf8, 0xcf, 0xc0, 0x00,
		0x00, 0x00, 0x03, 0x00, 0x01, 0x00, 0x05, 0xfe, 0xd4, 0xef, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45,
		0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
}
