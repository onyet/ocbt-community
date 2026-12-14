package control

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"ocbt/internal/attempt"
	"ocbt/internal/identity"
)

// registerStudent mendaftarkan rute: alur peserta ujian.
func (p *publicRouter) registerStudent(mux *http.ServeMux) {
	attempts := p.attempts
	studentUser := p.studentUser
	mux.HandleFunc("POST /api/student/exams/{id}/start", studentUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		examID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID ujian tidak valid"))
			return
		}
		var input struct {
			Token    string `json:"token"`
			ClientID string `json:"clientId"`
		}
		if r.Body != nil && r.ContentLength != 0 {
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
			if err = decoder.Decode(&input); err != nil {
				Fail(w, 400, fmt.Errorf("token ujian tidak valid"))
				return
			}
		}
		created, err := attempts.StartForClient(r.Context(), session.User.ID, examID, input.Token, input.ClientID)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		view, err := attempts.View(r.Context(), session.User.ID, created.ID)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 201, view)
	}))
	mux.HandleFunc("GET /api/student/attempts/{id}", studentUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		attemptID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		if err = attempts.Heartbeat(r.Context(), session.User.ID, attemptID, r.URL.Query().Get("clientId")); err != nil {
			Fail(w, 409, err)
			return
		}
		view, err := attempts.View(r.Context(), session.User.ID, attemptID)
		if err != nil {
			Fail(w, 404, err)
			return
		}
		JSON(w, 200, view)
	}))
	mux.HandleFunc("POST /api/student/attempts/{id}/heartbeat", studentUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		attemptID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		var input struct {
			ClientID string `json:"clientId"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
		if err = decoder.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("identitas perangkat tidak valid"))
			return
		}
		if err = attempts.Heartbeat(r.Context(), session.User.ID, attemptID, input.ClientID); err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("PUT /api/student/attempts/{id}/answers", studentUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		attemptID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		var input attempt.AnswerInput
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("jawaban tidak valid"))
			return
		}
		ack, err := attempts.SaveAnswerForClient(r.Context(), session.User.ID, attemptID, input, input.ClientID)
		if err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, ack)
	}))
	mux.HandleFunc("PUT /api/student/attempts/{id}/questions/{questionId}/flag", studentUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		attemptID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		questionID, err := strconv.ParseInt(r.PathValue("questionId"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID soal tidak valid"))
			return
		}
		var input struct {
			Flagged  *bool  `json:"flagged"`
			ClientID string `json:"clientId"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("tanda ragu tidak valid"))
			return
		}
		if input.Flagged == nil {
			Fail(w, 400, fmt.Errorf("status tanda ragu wajib diisi"))
			return
		}
		if err = attempts.FlagQuestionForClient(r.Context(), session.User.ID, attemptID, questionID, *input.Flagged, input.ClientID); err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/student/attempts/{id}/submit", studentUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		attemptID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		var input struct {
			ClientID string `json:"clientId"`
		}
		if r.Body != nil && r.ContentLength != 0 {
			if err = json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&input); err != nil {
				Fail(w, 400, fmt.Errorf("identitas perangkat tidak valid"))
				return
			}
		}
		if err = attempts.SubmitForClient(r.Context(), session.User.ID, attemptID, input.ClientID); err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/student/attempts/{id}/result", studentUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		result, err := attempts.Result(r.Context(), session.User.ID, id)
		if err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, result)
	}))
	mux.HandleFunc("GET /api/student/results", studentUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		results, err := attempts.ListStudentResults(r.Context(), session.User.ID)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, results)
	}))
}
