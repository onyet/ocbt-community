package importer

import (
	"context"
	"strings"
	"testing"

	"ocbt/internal/academic"
	examdomain "ocbt/internal/exam"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func TestDetectImportFormatAndUnsupportedBeeDOCX(t *testing.T) {
	if got := DetectImportFormat("soal.docx", []byte{'P', 'K', 3, 4}); got != "docx" {
		t.Fatalf("docx ext: %s", got)
	}
	if got := DetectImportFormat("soal.xlsx", []byte{'P', 'K', 3, 4}); got != "excel" {
		t.Fatalf("excel ext: %s", got)
	}
	if got := DetectImportFormat("pack.bin", []byte{'P', 'K', 3, 4}); got != "docx" {
		t.Fatalf("docx magic: %s", got)
	}
	if got := DetectImportFormat("bank.bee", []byte("beeformat;1")); got != "bee" {
		t.Fatalf("bee ext: %s", got)
	}
	if got := DetectImportFormat("x.csv", []byte("beeformat;1\n[soal]")); got != "bee" {
		t.Fatalf("bee header: %s", got)
	}
	if got := DetectImportFormat("candy.csv", []byte("soal,jenis,jawaban")); got != "candy" {
		t.Fatalf("candy: %s", got)
	}
	_, err := PreviewBeeCSV(strings.NewReader("beeformat;1"))
	if err == nil || !strings.Contains(err.Error(), "Bee") || !strings.Contains(err.Error(), "Candy") {
		t.Fatalf("bee stub: %v", err)
	}
	_, err = PreviewDOCX(strings.NewReader("PK\x03\x04docx"))
	if err == nil || (!strings.Contains(err.Error(), "DOCX") && !strings.Contains(err.Error(), "dibuka") && !strings.Contains(err.Error(), "valid")) {
		t.Fatalf("invalid docx: %v", err)
	}
}

func TestCandyCSVPreviewAndCommit(t *testing.T) {
	csvData := "soal,jenis,pilA,pilB,pilC,pilD,pilE,jawaban\n" +
		"Satu tambah satu?,1,2,3,4,5,6,A\n" +
		"Jelaskan?,2,,,,,,\n"
	items, err := PreviewCandyCSV(strings.NewReader(csvData))
	if err != nil || len(items) != 2 || items[0].Kind != "multiple-choice" || items[1].Kind != "essay" {
		t.Fatalf("preview=%+v err=%v", items, err)
	}
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	_ = identity.New(store.DB).Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	_, _ = academic.New(store.DB).CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X", Name: "Kelas X"})
	bank, err := examdomain.New(store.DB).CreateBank(ctx, 1, examdomain.BankInput{Code: "IMP", Title: "Import Bank"})
	if err != nil {
		t.Fatal(err)
	}
	n, err := CommitCandy(ctx, store.DB, 1, bank.ID, items)
	if err != nil || n != 2 {
		t.Fatalf("commit n=%d err=%v", n, err)
	}
}
