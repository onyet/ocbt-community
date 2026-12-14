package control

import (
	"fmt"
	"net/http"
	"strconv"

	"ocbt/internal/identity"
	"ocbt/internal/print"
)

// registerPrint mendaftarkan rute: cetak.
func (p *publicRouter) registerPrint(mux *http.ServeMux) {
	attempts := p.attempts
	conf := p.conf
	admin := p.admin
	examUser := p.examUser
	proctorUser := p.proctorUser
	if conf.Print != nil {
		mux.HandleFunc("GET /api/print/kartu", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			classID, err := strconv.ParseInt(r.URL.Query().Get("classId"), 10, 64)
			if err != nil {
				Fail(w, 400, fmt.Errorf("kelas tidak valid"))
				return
			}
			doc, err := conf.Print.Kartu(r.Context(), session.User.ID, session.User.Role, classID)
			if err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, doc)
		}))
		mux.HandleFunc("GET /api/print/hadir", proctorUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			examID, _ := strconv.ParseInt(r.URL.Query().Get("examId"), 10, 64)
			roomID, _ := strconv.ParseInt(r.URL.Query().Get("roomId"), 10, 64)
			sessionID, _ := strconv.ParseInt(r.URL.Query().Get("sessionId"), 10, 64)
			doc, err := conf.Print.Hadir(r.Context(), session.User.ID, session.User.Role, examID, roomID, sessionID)
			if err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, doc)
		}))
		mux.HandleFunc("GET /api/print/soal", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			examID, _ := strconv.ParseInt(r.URL.Query().Get("examId"), 10, 64)
			withKeys := r.URL.Query().Get("keys") == "1"
			doc, err := conf.Print.SoalJawaban(r.Context(), session.User.ID, session.User.Role, examID, withKeys)
			if err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, doc)
		}))
		mux.HandleFunc("GET /api/print/berita-acara", proctorUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			examID, _ := strconv.ParseInt(r.URL.Query().Get("examId"), 10, 64)
			roomID, _ := strconv.ParseInt(r.URL.Query().Get("roomId"), 10, 64)
			sessionID, _ := strconv.ParseInt(r.URL.Query().Get("sessionId"), 10, 64)
			doc, err := conf.Print.BeritaAcara(r.Context(), session.User.ID, session.User.Role, examID, roomID, sessionID)
			if err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, doc)
		}))
		mux.HandleFunc("GET /api/print/jawaban", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			attemptID, err := strconv.ParseInt(r.URL.Query().Get("attemptId"), 10, 64)
			if err != nil || attemptID < 1 {
				Fail(w, 400, fmt.Errorf("attemptId tidak valid"))
				return
			}
			withKeys := r.URL.Query().Get("keys") == "1"
			detail, err := attempts.GetAttemptAnswers(r.Context(), session.User.ID, session.User.Role, attemptID)
			if err != nil {
				Fail(w, 403, err)
				return
			}
			rows := make([]print.AttemptAnswerRow, 0, len(detail.Items))
			for _, item := range detail.Items {
				rows = append(rows, print.AttemptAnswerRow{
					Position: item.Position, Kind: item.Kind, Prompt: item.Prompt,
					Answer: item.Answer, CorrectKey: item.CorrectKey, Displayed: item.Displayed,
				})
			}
			doc, err := conf.Print.AttemptJawaban(r.Context(), session.User.ID, session.User.Role, print.AttemptAnswersInput{
				ExamTitle: detail.ExamTitle, StudentName: detail.StudentName, Username: detail.Username,
				SubmittedAt: detail.SubmittedAt, WithKeys: withKeys,
				Items: rows,
			})
			if err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, doc)
		}))
	}
}
