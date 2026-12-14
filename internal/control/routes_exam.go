package control

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	examdomain "ocbt/internal/exam"
	"ocbt/internal/identity"
)

// registerExam mendaftarkan rute: bank soal, soal, ujian.
func (p *publicRouter) registerExam(mux *http.ServeMux) {
	exams := p.exams
	examUser := p.examUser
	examStaffUser := p.examStaffUser
	mux.HandleFunc("GET /api/exams/banks", examUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		items, err := exams.ListBanks(r.Context(), s.User.ID, s.User.Role)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, items)
	}))
	mux.HandleFunc("POST /api/exams/banks", examUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		var input examdomain.BankInput
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data bank tidak valid"))
			return
		}
		if s.User.Role == "teacher" {
			input.OwnerUserID = s.User.ID
		}
		item, err := exams.CreateBank(r.Context(), s.User.ID, input)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 201, item)
	}))
	mux.HandleFunc("PUT /api/exams/banks/{id}", examUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		var input examdomain.BankInput
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("data bank tidak valid"))
			return
		}
		item, err := exams.UpdateBank(r.Context(), s.User.ID, s.User.Role, id, input)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, item)
	}))
	mux.HandleFunc("POST /api/exams/banks/{id}/copy", examUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID bank tidak valid"))
			return
		}
		var input examdomain.BankInput
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input)
		item, err := exams.CopyBank(r.Context(), s.User.ID, s.User.Role, id, input)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 201, item)
	}))
	mux.HandleFunc("PATCH /api/exams/banks/{id}/active", examUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		var input struct {
			Active bool `json:"active"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data status bank tidak valid"))
			return
		}
		if err = exams.SetBankActive(r.Context(), s.User.ID, s.User.Role, id, input.Active); err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/exams/banks/{id}/questions", examUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		var input examdomain.QuestionInput
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data soal tidak valid"))
			return
		}
		if err = exams.AddQuestion(r.Context(), s.User.ID, s.User.Role, id, input); err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 201, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/exams/banks/{id}/questions", examUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		items, err := exams.ListQuestions(r.Context(), s.User.ID, s.User.Role, id)
		if err != nil {
			Fail(w, 404, err)
			return
		}
		JSON(w, 200, items)
	}))
	mux.HandleFunc("PUT /api/exams/questions/{id}", examUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		var input examdomain.QuestionInput
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("data soal tidak valid"))
			return
		}
		if err = exams.UpdateQuestion(r.Context(), s.User.ID, s.User.Role, id, input); err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("DELETE /api/exams/questions/{id}", examUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		if err = exams.DeleteQuestion(r.Context(), s.User.ID, s.User.Role, id); err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/exams/questions/{id}/duplicate", examUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		if err = exams.DuplicateQuestion(r.Context(), s.User.ID, s.User.Role, id); err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 201, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/exams", examUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		var input examdomain.ExamInput
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data ujian tidak valid"))
			return
		}
		item, err := exams.CreateExam(r.Context(), s.User.ID, input)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 201, item)
	}))
	mux.HandleFunc("GET /api/exams", examStaffUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		items, err := exams.ListExams(r.Context(), s.User.ID, s.User.Role)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, items)
	}))
	mux.HandleFunc("PUT /api/exams/{id}", examUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		var input examdomain.ExamInput
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("data jadwal tidak valid"))
			return
		}
		item, err := exams.UpdateExam(r.Context(), s.User.ID, id, input)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, item)
	}))
	mux.HandleFunc("POST /api/exams/{id}/publish", examStaffUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		if err = exams.Publish(r.Context(), s.User.ID, id); err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/exams/{id}/close", examStaffUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		if err = exams.Close(r.Context(), s.User.ID, id); err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("PUT /api/exams/{id}/results/visibility", examUser(func(w http.ResponseWriter, r *http.Request, s identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID ujian tidak valid"))
			return
		}
		var input struct {
			Visible bool `json:"visible"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("status publikasi hasil tidak valid"))
			return
		}
		if err = exams.SetResultsVisible(r.Context(), s.User.ID, s.User.Role, id, input.Visible); err != nil {
			Fail(w, 403, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
}
