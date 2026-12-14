package academic

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func buildXLSX(t *testing.T, rows [][]string) *bytes.Reader {
	t.Helper()
	f := excelize.NewFile()
	for r, row := range rows {
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
			// SetCellStr keeps leading zeros ("00123") as text.
			if err := f.SetCellStr("Sheet1", cell, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

func TestPreviewStudentsXLSXKeepsLeadingZerosAndFlagsBadRows(t *testing.T) {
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
	teacher, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.satu", DisplayName: "Guru", Role: "teacher", Password: "password-guru-123"})
	if err != nil {
		t.Fatal(err)
	}
	s := New(store.DB)
	class, err := s.CreateMaster(ctx, 1, "class", MasterInput{Code: "X-A", Name: "Kelas X A"})
	if err != nil {
		t.Fatal(err)
	}
	room, err := s.CreateMaster(ctx, 1, "room", MasterInput{Code: "R-01", Name: "Ruang 01"})
	if err != nil {
		t.Fatal(err)
	}
	book := [][]string{
		{"NIS", "Nama", "Username", "Password", "Kelas", "Ruang", "Sesi", "Agama"},
		{"00123", "Budi", "BUDI123", "rahasia-123", "x-a", "Ruang 01", "", "Islam"},
		{"00124", "Ani", "ani124", "rahasia-123", "KELAS-TIDAK-ADA", "", "", ""},
		{"00125", "Cici", "ci", "pendek", "", "", "", ""},
		{"00126", "Dedi", "dedi126", "rahasia-123", "", "R-TIDAK-ADA", "", ""},
	}
	if _, err = s.PreviewStudentsXLSX(ctx, teacher.ID, buildXLSX(t, book)); err == nil {
		t.Fatal("teacher previewed an admin-only student import")
	}
	items, err := s.PreviewStudentsXLSX(ctx, 1, buildXLSX(t, book))
	if err != nil || len(items) != 4 {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	if items[0].Error != "" || items[0].StudentNumber != "00123" || items[0].Username != "budi123" || items[0].ClassID == nil || *items[0].ClassID != class.ID || items[0].RoomID == nil || *items[0].RoomID != room.ID {
		t.Fatalf("first row=%+v", items[0])
	}
	for i, want := range []string{"Kelas tidak ditemukan", "Kolom wajib tidak valid", "Ruang tidak ditemukan"} {
		if items[i+1].Error != want {
			t.Fatalf("row %d error=%q want %q", i+1, items[i+1].Error, want)
		}
	}
	// Importing the clean rows twice is idempotent: the second run reports duplicates, not extra students.
	var valid []StudentInput
	for _, it := range items {
		if it.Error == "" {
			valid = append(valid, StudentInput{StudentNumber: it.StudentNumber, Username: it.Username, DisplayName: it.DisplayName, Password: it.Password, ClassID: it.ClassID, RoomID: it.RoomID, Religion: it.Religion})
		}
	}
	first, err := s.ImportStudents(ctx, 1, valid)
	if err != nil || first.Imported != 1 {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	second, err := s.ImportStudents(ctx, 1, valid)
	if err != nil || second.Imported != 0 || len(second.Errors) != 1 {
		t.Fatalf("second=%+v err=%v", second, err)
	}
	stored, err := s.ListStudents(ctx, "00123")
	if err != nil || len(stored) != 1 || stored[0].StudentNumber != "00123" {
		t.Fatalf("stored=%+v err=%v", stored, err)
	}
}

func TestPreviewStudentsXLSXHeaderlessAndInvalidInput(t *testing.T) {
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
	s := New(store.DB)
	items, err := s.PreviewStudentsXLSX(ctx, 1, buildXLSX(t, [][]string{{"0001", "Eka", "eka0001", "rahasia-123"}}))
	if err != nil || len(items) != 1 || items[0].Error != "" || items[0].StudentNumber != "0001" {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	if _, err = s.PreviewStudentsXLSX(ctx, 1, strings.NewReader("bukan excel")); err == nil {
		t.Fatal("garbage input accepted as XLSX")
	}
	if _, err = s.PreviewStudentsXLSX(ctx, 1, buildXLSX(t, [][]string{{"NIS", "Nama", "Username", "Password"}})); err == nil {
		t.Fatal("header-only sheet accepted")
	}
}

func TestPreviewStudentsXLSXRejectsZipBomb(t *testing.T) {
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
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("xl/worksheets/sheet1.xml")
	_, _ = w.Write(make([]byte, 8<<20))
	_ = zw.Close()
	if _, err = New(store.DB).PreviewStudentsXLSX(ctx, 1, bytes.NewReader(buf.Bytes())); err == nil || !strings.Contains(err.Error(), "tidak aman") {
		t.Fatalf("err=%v", err)
	}
}
