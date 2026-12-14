package academic

import (
	"context"
	"strings"
	"testing"

	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func masterImportService(t *testing.T) (*Service, *identity.Service) {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.DB.Close() })
	ids := identity.New(store.DB)
	if err = ids.Setup(context.Background(), identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	return New(store.DB), ids
}

func TestMasterImportPreviewClassifiesEveryRowAndCommitIsIdempotent(t *testing.T) {
	s, _ := masterImportService(t)
	ctx := context.Background()
	if _, err := s.CreateMaster(ctx, 1, "level", MasterInput{Code: "X", Name: "Kelas 10"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateMaster(ctx, 1, "class", MasterInput{Code: "X-A", Name: "Kelas X A"}); err != nil {
		t.Fatal(err)
	}
	csvData := "kode;nama;tingkat\nX-A;Kelas X A;X\nx-b;Kelas X B;X\nX-C;Kelas X C;TIDAK-ADA\n;Tanpa kode;\nX-B;Dobel;X\n\nX-D;Kelas X D;\n"
	rows, err := s.PreviewMasters(ctx, 1, "class", strings.NewReader(csvData))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		row    int
		code   string
		status string
	}{{2, "X-A", MasterRowExists}, {3, "X-B", MasterRowNew}, {4, "X-C", MasterRowError}, {5, "", MasterRowError}, {6, "X-B", MasterRowError}, {8, "X-D", MasterRowNew}}
	if len(rows) != len(want) {
		t.Fatalf("rows=%+v", rows)
	}
	for i, w := range want {
		if rows[i].Row != w.row || rows[i].Code != w.code || rows[i].Status != w.status {
			t.Fatalf("row %d = %+v, want %+v", i, rows[i], w)
		}
	}
	if rows[1].ParentID == nil {
		t.Fatal("level parent must be resolved for X-B")
	}
	var inputs []MasterInput
	for _, r := range rows {
		if r.Status != MasterRowError {
			inputs = append(inputs, MasterInput{Code: r.Code, Name: r.Name, ParentID: r.ParentID})
		}
	}
	res, err := s.ImportMasters(ctx, 1, "class", inputs)
	if err != nil || res.Imported != 2 || res.Skipped != 1 || len(res.Errors) != 0 {
		t.Fatalf("first commit = %+v err=%v", res, err)
	}
	again, err := s.ImportMasters(ctx, 1, "class", inputs)
	if err != nil || again.Imported != 0 || again.Skipped != 3 {
		t.Fatalf("second commit must change nothing: %+v err=%v", again, err)
	}
	list, err := s.ListMasters(ctx, "class", true)
	if err != nil || len(list) != 3 {
		t.Fatalf("classes=%v err=%v", list, err)
	}
}

func TestMasterImportXLSXReligionAndGuards(t *testing.T) {
	s, ids := masterImportService(t)
	ctx := context.Background()
	rows, err := s.PreviewMasters(ctx, 1, "religion", buildXLSX(t, [][]string{{"Kode", "Nama"}, {"ISL", "Islam"}, {"KRI", "Kristen"}}))
	if err != nil || len(rows) != 2 || rows[0].Status != MasterRowNew {
		t.Fatalf("xlsx rows=%v err=%v", rows, err)
	}
	res, err := s.ImportMasters(ctx, 1, "religion", []MasterInput{{Code: "isl", Name: "Islam"}, {Code: "KRI", Name: "Kristen"}})
	if err != nil || res.Imported != 2 {
		t.Fatalf("religion commit=%+v err=%v", res, err)
	}
	if rows, _ = s.PreviewMasters(ctx, 1, "religion", strings.NewReader("kode,nama\nISL,Islam\n")); rows[0].Status != MasterRowExists {
		t.Fatalf("existing religion must be flagged: %+v", rows)
	}
	// Non-class kinds cannot carry a parent.
	rows, err = s.PreviewMasters(ctx, 1, "room", strings.NewReader("kode,nama,induk\nR1,Ruang 1,X\n"))
	if err != nil || rows[0].Status != MasterRowError {
		t.Fatalf("room with parent: %+v err=%v", rows, err)
	}
	// Bad input and limits.
	for name, in := range map[string]string{"empty": "", "header only": "kode,nama\n", "missing column": "kode,warna\nA,biru\n"} {
		if _, err = s.PreviewMasters(ctx, 1, "room", strings.NewReader(in)); err == nil {
			t.Fatalf("%s must be rejected", name)
		}
	}
	if _, err = s.PreviewMasters(ctx, 1, "bogus", strings.NewReader("A,B")); err == nil {
		t.Fatal("unknown kind must be rejected")
	}
	// Only admins may import.
	teacher, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru", DisplayName: "Guru", Role: "teacher", Password: "password-staf-123"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PreviewMasters(ctx, teacher.ID, "room", strings.NewReader("R1,Ruang 1")); err == nil {
		t.Fatal("teacher must not preview a master import")
	}
	if _, err = s.ImportMasters(ctx, teacher.ID, "room", []MasterInput{{Code: "R1", Name: "Ruang 1"}}); err == nil {
		t.Fatal("teacher must not commit a master import")
	}
	var big strings.Builder
	for i := 0; i <= MaxMasterImportRows; i++ {
		big.WriteString("K,Nama\n")
	}
	if _, err = s.PreviewMasters(ctx, 1, "room", strings.NewReader(big.String())); err == nil {
		t.Fatal("more than the row limit must be rejected")
	}
}
