package importer

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func zipBomb(t *testing.T, name string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write(make([]byte, 8<<20)); err != nil {
		t.Fatal(err)
	}
	if err = zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPreviewDOCXRejectsZipBomb(t *testing.T) {
	_, err := PreviewDOCX(bytes.NewReader(zipBomb(t, "word/document.xml")))
	if err == nil || !strings.Contains(err.Error(), "tidak aman") {
		t.Fatalf("err=%v", err)
	}
}

func TestPreviewExcelRejectsZipBomb(t *testing.T) {
	_, err := PreviewExcel(bytes.NewReader(zipBomb(t, "xl/worksheets/sheet1.xml")))
	if err == nil || !strings.Contains(err.Error(), "tidak aman") {
		t.Fatalf("err=%v", err)
	}
}
