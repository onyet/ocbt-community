package importer

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestPreviewExcelFromCandyColumns(t *testing.T) {
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	rows := [][]string{
		{"soal", "jenis", "pilA", "pilB", "pilC", "pilD", "pilE", "jawaban"},
		{"Berapa 2+2?", "1", "3", "4", "5", "6", "7", "B"},
		{"Jelaskan fotosintesis", "2", "", "", "", "", "", ""},
	}
	for i, row := range rows {
		for j, cell := range row {
			cellName, _ := excelize.CoordinatesToCellName(j+1, i+1)
			_ = f.SetCellValue(sheet, cellName, cell)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	items, err := PreviewExcel(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Kind != "multiple-choice" || items[0].Key != "B" || items[1].Kind != "essay" {
		t.Fatalf("unexpected %+v", items)
	}
}

func TestPreviewDOCXHeuristic(t *testing.T) {
	paras := []string{
		"Berapa hasil 1+1?",
		"A. 1",
		"B. 2",
		"C. 3",
		"D. 4",
		"Kunci: B",
		"Jenis: esai",
		"Jelaskan gaya gravitasi.",
	}
	docXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`
	for _, p := range paras {
		docXML += `<w:p><w:r><w:t>` + p + `</w:t></w:r></w:p>`
	}
	docXML += `</w:body></w:document>`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte(docXML)); err != nil {
		t.Fatal(err)
	}
	if err = zw.Close(); err != nil {
		t.Fatal(err)
	}
	items, err := PreviewDOCX(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) < 2 {
		t.Fatalf("expected >=2 questions, got %+v", items)
	}
	if items[0].Kind != "multiple-choice" || items[0].Key != "B" || len(items[0].Options) < 3 {
		t.Fatalf("pg=%+v", items[0])
	}
	foundEssay := false
	for _, item := range items {
		if item.Kind == "essay" && strings.Contains(strings.ToLower(item.Prompt), "gravitasi") {
			foundEssay = true
		}
	}
	if !foundEssay {
		t.Fatalf("essay missing: %+v", items)
	}
}
