package lms

import (
	"context"
	"testing"

	"ocbt/internal/academic"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func TestAbsensiKelasRosterAndBulkSave(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	_ = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	teacher, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.abs", DisplayName: "Guru", Role: "teacher", Password: "password-guru-123"})
	if err != nil {
		t.Fatal(err)
	}
	masters := academic.New(store.DB)
	classA, _ := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "A", Name: "Kelas A"})
	classB, _ := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "B", Name: "Kelas B"})
	mk := func(num, name string, class int64) int64 {
		st, err := masters.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: num, Username: "siswa" + num, DisplayName: name, Password: "password-siswa", ClassID: &class})
		if err != nil {
			t.Fatal(err)
		}
		return st.UserID
	}
	budi, ani, cici := mk("1", "Budi", classA.ID), mk("2", "Ani", classA.ID), mk("3", "Cici", classB.ID)
	svc := New(store.DB, t.TempDir())
	const day = "2026-12-14"

	rekap, err := svc.RekapAbsensi(ctx, teacher.ID, day, &classA.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rekap.Roster) != 2 || rekap.Roster[0].Name != "Ani" || rekap.Roster[0].Status != "" {
		t.Fatalf("empty roster should list class students by name: %+v", rekap.Roster)
	}
	saved, err := svc.SaveAbsensiKelas(ctx, teacher.ID, day, classA.ID, []AbsensiEntry{
		{StudentID: budi, Status: "hadir"}, {StudentID: ani, Status: "sakit", Note: "Demam"},
	})
	if err != nil || saved != 2 {
		t.Fatalf("save: %d %v", saved, err)
	}
	rekap, _ = svc.RekapAbsensi(ctx, teacher.ID, day, &classA.ID)
	if rekap.Total != 2 || rekap.ByStatus["sakit"] != 1 || rekap.Roster[0].Status != "sakit" || rekap.Roster[0].Note != "Demam" {
		t.Fatalf("recap after save: %+v", rekap)
	}
	if rekap.Items[0].StudentName != "Ani" || rekap.Items[0].StudentNumber != "2" {
		t.Fatalf("items should carry names: %+v", rekap.Items)
	}
	// Re-saving updates instead of duplicating.
	if _, err = svc.SaveAbsensiKelas(ctx, teacher.ID, day, classA.ID, []AbsensiEntry{{StudentID: ani, Status: "hadir"}}); err != nil {
		t.Fatal(err)
	}
	rekap, _ = svc.RekapAbsensi(ctx, teacher.ID, day, &classA.ID)
	if rekap.Total != 2 || rekap.ByStatus["hadir"] != 2 {
		t.Fatalf("resave: %+v", rekap)
	}
	// A student of another class makes the whole sheet fail, nothing is written.
	if _, err = svc.SaveAbsensiKelas(ctx, teacher.ID, "2026-12-15", classA.ID, []AbsensiEntry{{StudentID: budi, Status: "hadir"}, {StudentID: cici, Status: "hadir"}}); err == nil {
		t.Fatal("student from another class accepted")
	}
	if other, _ := svc.RekapAbsensi(ctx, teacher.ID, "2026-12-15", nil); other.Total != 0 {
		t.Fatalf("failed sheet must be atomic: %+v", other)
	}
	for _, bad := range []struct {
		day    string
		status string
	}{{"15-12-2026", "hadir"}, {day, "bolos"}} {
		if _, err = svc.SaveAbsensiKelas(ctx, teacher.ID, bad.day, classA.ID, []AbsensiEntry{{StudentID: budi, Status: bad.status}}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	if _, err = svc.UpsertAbsensi(ctx, teacher.ID, 1, day, "hadir", ""); err == nil {
		t.Fatal("attendance for a non-student accepted")
	}
	if _, err = svc.SaveAbsensiKelas(ctx, budi, day, classA.ID, []AbsensiEntry{{StudentID: budi, Status: "hadir"}}); err == nil {
		t.Fatal("student recorded attendance")
	}
}
