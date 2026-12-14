package safezip

import (
	"archive/zip"
	"bytes"
	"fmt"
	"testing"
)

func build(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestValidateAcceptsNormalArchive(t *testing.T) {
	data := build(t, map[string][]byte{"a.xml": bytes.Repeat([]byte("<a/>"), 1000), "b.xml": []byte("<b/>")})
	if _, err := ValidateBytes(data); err != nil {
		t.Fatalf("normal archive rejected: %v", err)
	}
}

func TestValidateRejectsHighRatioEntry(t *testing.T) {
	// 8 MiB of zeros compresses to a few KiB: ratio far above MaxRatio.
	data := build(t, map[string][]byte{"bom.xml": make([]byte, 8<<20)})
	if _, err := ValidateBytes(data); err == nil {
		t.Fatal("high-ratio entry accepted")
	}
}

func TestValidateRejectsOversizedEntry(t *testing.T) {
	data := build(t, map[string][]byte{"huge.xml": make([]byte, MaxEntryBytes+1)})
	if _, err := ValidateBytes(data); err == nil {
		t.Fatal("oversized entry accepted")
	}
}

func TestValidateRejectsTooManyEntries(t *testing.T) {
	files := map[string][]byte{}
	for i := 0; i < MaxEntries+1; i++ {
		files[fmt.Sprintf("f%05d.txt", i)] = []byte("x")
	}
	if _, err := ValidateBytes(build(t, files)); err == nil {
		t.Fatal("archive with too many entries accepted")
	}
}

func TestValidateRejectsNonZip(t *testing.T) {
	if _, err := ValidateBytes([]byte("bukan zip")); err == nil {
		t.Fatal("garbage accepted")
	}
}
