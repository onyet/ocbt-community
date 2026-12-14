package importer

import (
	"os"
	"testing"
)

// The Playwright fixtures must stay parseable by the real importers.
func TestE2EFixturesParse(t *testing.T) {
	f, err := os.Open("../../../web/tests/fixtures/soal.xlsx")
	if err != nil {
		t.Skip("fixture not present")
	}
	defer f.Close()
	items, err := PreviewExcel(f)
	if err != nil || len(items) != 3 || items[2].Kind != "essay" {
		t.Fatalf("xlsx items=%+v err=%v", items, err)
	}
	d, err := os.Open("../../../web/tests/fixtures/soal.docx")
	if err != nil {
		t.Skip("fixture not present")
	}
	defer d.Close()
	items, err = PreviewDOCX(d)
	if err != nil || len(items) != 2 || items[0].Kind != "multiple-choice" {
		t.Fatalf("docx items=%+v err=%v", items, err)
	}
}
