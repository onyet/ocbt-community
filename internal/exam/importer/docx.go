package importer

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"

	"ocbt/internal/safezip"
)

var (
	optionLineRe = regexp.MustCompile(`(?i)^\s*([A-E])[\.\)\:\-]\s*(.+)$`)
	keyLineRe    = regexp.MustCompile(`(?i)^\s*(?:kunci|jawaban)\s*[:\-]\s*([A-E])\s*$`)
	essayHintRe  = regexp.MustCompile(`(?i)^\s*(?:jenis|tipe)\s*[:\-]\s*(?:2|esai|essay)\s*$`)
)

// PreviewDOCX extracts paragraphs from OOXML word/document.xml and maps them
// to Candy-compatible preview rows (PG with A–E labels / essay).
func PreviewDOCX(r io.Reader) ([]QuestionPreview, error) {
	data, err := io.ReadAll(io.LimitReader(r, 12<<20))
	if err != nil {
		return nil, fmt.Errorf("gagal membaca berkas DOCX")
	}
	if len(data) < 4 || data[0] != 'P' || data[1] != 'K' {
		return nil, fmt.Errorf("berkas bukan DOCX yang valid")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("DOCX tidak dapat dibuka: %w", err)
	}
	if err = safezip.Validate(zr); err != nil {
		return nil, fmt.Errorf("DOCX tidak aman: %w", err)
	}
	var docFile *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return nil, fmt.Errorf("DOCX tidak memiliki word/document.xml")
	}
	rc, err := docFile.Open()
	if err != nil {
		return nil, fmt.Errorf("gagal membaca document.xml")
	}
	defer rc.Close()
	paras, err := extractDOCXParagraphs(safezip.LimitedReader(rc))
	if err != nil {
		return nil, err
	}
	items := mapDOCXParagraphs(paras)
	if len(items) == 0 {
		return nil, fmt.Errorf("struktur soal DOCX tidak dikenali; gunakan paragraf soal diikuti opsi A–E dan baris Kunci: A")
	}
	return items, nil
}

func extractDOCXParagraphs(r io.Reader) ([]string, error) {
	dec := xml.NewDecoder(r)
	var paras []string
	var buf strings.Builder
	inText := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("XML DOCX tidak valid")
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "t" {
				inText = true
			}
			if t.Name.Local == "tab" || t.Name.Local == "br" {
				buf.WriteByte(' ')
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inText = false
			}
			if t.Name.Local == "p" {
				line := strings.TrimSpace(buf.String())
				buf.Reset()
				if line != "" {
					paras = append(paras, line)
				}
			}
		case xml.CharData:
			if inText {
				buf.Write(t)
			}
		}
	}
	return paras, nil
}

func mapDOCXParagraphs(paras []string) []QuestionPreview {
	out := []QuestionPreview{}
	var current *QuestionPreview
	essayMode := false
	flush := func() {
		if current == nil {
			return
		}
		if current.Kind == "" {
			if essayMode || len(current.Options) == 0 {
				current.Kind = "essay"
			} else {
				current.Kind = "multiple-choice"
			}
		}
		if current.Kind == "multiple-choice" {
			if len(current.Options) < 3 {
				current.Error = "pilihan ganda membutuhkan minimal 3 opsi"
			}
			if current.Key == "" {
				current.Error = "kunci jawaban wajib"
			}
			for i := range current.Options {
				current.Options[i].Correct = current.Options[i].Label == current.Key
			}
		}
		if current.Prompt == "" {
			current.Error = "teks soal kosong"
		}
		out = append(out, *current)
		current = nil
		essayMode = false
	}
	for _, line := range paras {
		if essayHintRe.MatchString(line) {
			essayMode = true
			if current != nil {
				current.Kind = "essay"
			}
			continue
		}
		if m := keyLineRe.FindStringSubmatch(line); m != nil {
			if current != nil {
				current.Key = strings.ToUpper(m[1])
			}
			flush()
			continue
		}
		if m := optionLineRe.FindStringSubmatch(line); m != nil {
			if current == nil {
				continue
			}
			label := strings.ToUpper(m[1])
			current.Options = append(current.Options, Option{Label: label, Content: strings.TrimSpace(m[2])})
			continue
		}
		// New question prompt
		if current != nil && (len(current.Options) > 0 || current.Key != "" || current.Kind == "essay") {
			flush()
		}
		if current == nil {
			current = &QuestionPreview{Prompt: line, Weight: 1}
			if essayMode {
				current.Kind = "essay"
			}
		} else {
			current.Prompt = strings.TrimSpace(current.Prompt + " " + line)
		}
	}
	flush()
	return out
}
