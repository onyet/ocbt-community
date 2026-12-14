package control

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"ocbt/internal/attempt"
	"ocbt/internal/identity"
)

// registerProctor mendaftarkan rute: proktor, penilaian guru, laporan.
func (p *publicRouter) registerProctor(mux *http.ServeMux) {
	attempts := p.attempts
	examUser := p.examUser
	proctorUser := p.proctorUser
	mux.HandleFunc("GET /api/proctor/participants", proctorUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		items, err := attempts.ListParticipantStatuses(r.Context(), session.User.ID, session.User.Role, attempt.ParticipantFilter{Search: r.URL.Query().Get("q"), Status: r.URL.Query().Get("status")})
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, items)
	}))
	mux.HandleFunc("POST /api/proctor/attempts/reset", proctorUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if session.User.Role == "supervisor" {
			Fail(w, 403, fmt.Errorf("pengawas hanya dapat memantau peserta"))
			return
		}
		var input struct {
			AttemptIDs []int64 `json:"attemptIds"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("daftar attempt tidak valid"))
			return
		}
		if err := attempts.ResetMany(r.Context(), session.User.ID, input.AttemptIDs); err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/teacher/grading", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		items, err := attempts.ListEssayAnswers(r.Context(), session.User.ID, session.User.Role)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, items)
	}))
	mux.HandleFunc("GET /api/teacher/reports", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		items, err := attempts.ListResultReport(r.Context(), session.User.ID, session.User.Role)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, items)
	}))
	mux.HandleFunc("GET /api/teacher/attempts/{id}/answers", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		detail, err := attempts.GetAttemptAnswers(r.Context(), session.User.ID, session.User.Role, id)
		if err != nil {
			Fail(w, 403, err)
			return
		}
		JSON(w, 200, detail)
	}))
	mux.HandleFunc("PUT /api/teacher/attempts/{id}/essay", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		var input attempt.EssayGradeInput
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("nilai esai tidak valid"))
			return
		}
		if err = attempts.GradeEssay(r.Context(), session.User.ID, id, input); err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/proctor/attempts/{id}/reset", proctorUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if session.User.Role == "supervisor" {
			Fail(w, 403, fmt.Errorf("pengawas hanya dapat memantau peserta"))
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		if err = attempts.Reset(r.Context(), session.User.ID, id); err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/proctor/attempts/{id}/reset-exam", proctorUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if session.User.Role == "supervisor" {
			Fail(w, 403, fmt.Errorf("pengawas hanya dapat memantau peserta"))
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		if err = attempts.ResetExam(r.Context(), session.User.ID, id); err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/proctor/attempts/{id}/reset-shuffle", proctorUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if session.User.Role == "supervisor" {
			Fail(w, 403, fmt.Errorf("pengawas hanya dapat memantau peserta"))
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		if err = attempts.ResetShuffle(r.Context(), session.User.ID, id); err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/proctor/attempts/{id}/finish", proctorUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if session.User.Role == "supervisor" {
			Fail(w, 403, fmt.Errorf("pengawas hanya dapat memantau peserta"))
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		if err = attempts.ForceFinish(r.Context(), session.User.ID, id); err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/proctor/attempts/{id}/block", proctorUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if session.User.Role == "supervisor" {
			Fail(w, 403, fmt.Errorf("pengawas hanya dapat memantau peserta"))
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		if err = attempts.Block(r.Context(), session.User.ID, id); err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/proctor/attempts/{id}/unblock", proctorUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if session.User.Role == "supervisor" {
			Fail(w, 403, fmt.Errorf("pengawas hanya dapat memantau peserta"))
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		if err = attempts.Unblock(r.Context(), session.User.ID, id); err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/proctor/attempts/{id}/extend", proctorUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if session.User.Role == "supervisor" {
			Fail(w, 403, fmt.Errorf("pengawas hanya dapat memantau peserta"))
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID attempt tidak valid"))
			return
		}
		var input attempt.ExtendInput
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("tambahan waktu tidak valid"))
			return
		}
		if err = attempts.Extend(r.Context(), session.User.ID, id, input); err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
}
