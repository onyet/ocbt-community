package control

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"ocbt/internal/identity"
	"ocbt/internal/media"
)

// registerMedia mendaftarkan rute: media soal.
func (p *publicRouter) registerMedia(mux *http.ServeMux) {
	conf := p.conf
	appUser := p.appUser
	examUser := p.examUser
	if conf.Media != nil {
		mux.HandleFunc("POST /api/banks/{id}/questions/{qid}/media", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			bankID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil {
				Fail(w, 400, fmt.Errorf("ID bank tidak valid"))
				return
			}
			qid, err := strconv.ParseInt(r.PathValue("qid"), 10, 64)
			if err != nil {
				Fail(w, 400, fmt.Errorf("ID soal tidak valid"))
				return
			}
			if err = r.ParseMultipartForm(media.MaxAudioBytes + (1 << 20)); err != nil {
				Fail(w, 400, fmt.Errorf("unggahan media tidak valid"))
				return
			}
			file, header, err := r.FormFile("file")
			if err != nil {
				Fail(w, 400, fmt.Errorf("berkas media wajib diunggah"))
				return
			}
			defer file.Close()
			var optionID *int64
			if raw := r.FormValue("optionId"); raw != "" {
				id, parseErr := strconv.ParseInt(raw, 10, 64)
				if parseErr != nil {
					Fail(w, 400, fmt.Errorf("ID opsi tidak valid"))
					return
				}
				optionID = &id
			}
			rec, err := conf.Media.Upload(r.Context(), session.User.ID, session.User.Role, bankID, qid, optionID, header.Filename, file)
			if err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 201, rec)
		}))
		mux.HandleFunc("DELETE /api/media/{id}", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil {
				Fail(w, 400, fmt.Errorf("ID media tidak valid"))
				return
			}
			if err = conf.Media.Delete(r.Context(), session.User.ID, session.User.Role, id); err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 200, map[string]bool{"ok": true})
		}))
		mux.HandleFunc("GET /api/media/{id}", appUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil {
				Fail(w, 400, fmt.Errorf("ID media tidak valid"))
				return
			}
			rec, f, err := conf.Media.Open(r.Context(), session.User.ID, session.User.Role, id)
			if err != nil {
				Fail(w, 404, err)
				return
			}
			defer f.Close()
			w.Header().Set("Content-Type", rec.Mime)
			w.Header().Set("Cache-Control", "private, max-age=60")
			http.ServeContent(w, r, filepath.Base(rec.RelativePath), time.Time{}, f)
		}))
	}
}
