package control

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"ocbt/internal/exam/importer"
	"ocbt/internal/identity"
)

// registerImport mendaftarkan rute: impor soal.
func (p *publicRouter) registerImport(mux *http.ServeMux) {
	exams := p.exams
	examUser := p.examUser
	mux.HandleFunc("POST /api/banks/{id}/import/candy/preview", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			Fail(w, 400, fmt.Errorf("berkas impor tidak valid"))
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			Fail(w, 400, fmt.Errorf("file CSV Candy wajib"))
			return
		}
		defer file.Close()
		items, err := importer.PreviewCandyCSV(file)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, items)
	}))
	mux.HandleFunc("POST /api/banks/{id}/import/bee/preview", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			Fail(w, 400, fmt.Errorf("berkas impor tidak valid"))
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			Fail(w, 400, fmt.Errorf("file Bee wajib"))
			return
		}
		defer file.Close()
		head := make([]byte, 512)
		n, _ := io.ReadFull(file, head)
		head = head[:n]
		format := importer.DetectImportFormat(header.Filename, head)
		if format == "docx" {
			_, err = importer.PreviewDOCX(bytes.NewReader(head))
		} else {
			_, err = importer.PreviewBeeCSV(io.MultiReader(bytes.NewReader(head), file))
		}
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, []importer.QuestionPreview{})
	}))
	mux.HandleFunc("POST /api/banks/{id}/import/docx/preview", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			Fail(w, 400, fmt.Errorf("berkas impor tidak valid"))
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			Fail(w, 400, fmt.Errorf("file DOCX wajib"))
			return
		}
		defer file.Close()
		head := make([]byte, 512)
		n, _ := io.ReadFull(file, head)
		head = head[:n]
		format := importer.DetectImportFormat(header.Filename, head)
		var items []importer.QuestionPreview
		if format == "bee" {
			_, err = importer.PreviewBeeCSV(bytes.NewReader(head))
		} else {
			items, err = importer.PreviewDOCX(io.MultiReader(bytes.NewReader(head), file))
		}
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, items)
	}))
	mux.HandleFunc("POST /api/banks/{id}/import/excel/preview", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if err := r.ParseMultipartForm(12 << 20); err != nil {
			Fail(w, 400, fmt.Errorf("berkas impor tidak valid"))
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			Fail(w, 400, fmt.Errorf("file Excel wajib"))
			return
		}
		defer file.Close()
		items, err := importer.PreviewExcel(file)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, items)
	}))
	commitImportPreview := examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		bankID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID bank tidak valid"))
			return
		}
		var items []importer.QuestionPreview
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if err = d.Decode(&items); err != nil {
			Fail(w, 400, fmt.Errorf("payload impor tidak valid"))
			return
		}
		n, err := importer.CommitPreview(r.Context(), exams.DB(), session.User.ID, bankID, items)
		if err != nil {
			Fail(w, 403, err)
			return
		}
		JSON(w, 200, map[string]int{"imported": n})
	})
	// Shared commit for Candy/Excel/DOCX preview rows (same QuestionPreview JSON).
	mux.HandleFunc("POST /api/banks/{id}/import/commit", commitImportPreview)
	mux.HandleFunc("POST /api/banks/{id}/import/candy/commit", commitImportPreview)
	mux.HandleFunc("POST /api/banks/{id}/import/excel/commit", commitImportPreview)
	mux.HandleFunc("POST /api/banks/{id}/import/docx/commit", commitImportPreview)
}
