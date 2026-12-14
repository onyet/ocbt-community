package control

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"ocbt/internal/identity"
	"ocbt/internal/lms"
)

// registerLMS mendaftarkan rute: materi, tugas, absensi, registrasi, banner.
func (p *publicRouter) registerLMS(mux *http.ServeMux) {
	conf := p.conf
	identities := p.identities
	appUser := p.appUser
	admin := p.admin
	examUser := p.examUser
	studentUser := p.studentUser
	if conf.LMS != nil {
		mux.HandleFunc("GET /api/materi", appUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			items, err := conf.LMS.ListMateri(r.Context(), session.User.ID)
			if err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, items)
		}))
		mux.HandleFunc("POST /api/materi", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			var input struct {
				Title   string `json:"title"`
				Body    string `json:"body"`
				ClassID *int64 `json:"classId"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
				Fail(w, 400, fmt.Errorf("materi tidak valid"))
				return
			}
			item, err := conf.LMS.CreateMateri(r.Context(), session.User.ID, input.Title, input.Body, input.ClassID)
			if err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 201, item)
		}))
		mux.HandleFunc("GET /api/tugas", appUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			items, err := conf.LMS.ListTugas(r.Context(), session.User.ID)
			if err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, items)
		}))
		mux.HandleFunc("POST /api/tugas", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			var input struct {
				Title   string `json:"title"`
				Body    string `json:"body"`
				DueAt   string `json:"dueAt"`
				ClassID *int64 `json:"classId"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
				Fail(w, 400, fmt.Errorf("tugas tidak valid"))
				return
			}
			item, err := conf.LMS.CreateTugas(r.Context(), session.User.ID, input.Title, input.Body, input.DueAt, input.ClassID)
			if err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 201, item)
		}))
		mux.HandleFunc("POST /api/tugas/{id}/submit", studentUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			tugasID, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
			ct := r.Header.Get("Content-Type")
			if strings.HasPrefix(ct, "multipart/form-data") {
				if err := r.ParseMultipartForm(8 << 20); err != nil {
					Fail(w, 400, fmt.Errorf("unggahan tugas tidak valid"))
					return
				}
				body := r.FormValue("body")
				file, header, err := r.FormFile("file")
				if err == nil {
					defer file.Close()
					item, err := conf.LMS.SubmitTugasFile(r.Context(), session.User.ID, tugasID, body, header.Filename, file)
					if err != nil {
						Fail(w, 400, err)
						return
					}
					JSON(w, 200, item)
					return
				}
				item, err := conf.LMS.SubmitTugas(r.Context(), session.User.ID, tugasID, body)
				if err != nil {
					Fail(w, 400, err)
					return
				}
				JSON(w, 200, item)
				return
			}
			var input struct {
				Body string `json:"body"`
			}
			_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input)
			item, err := conf.LMS.SubmitTugas(r.Context(), session.User.ID, tugasID, input.Body)
			if err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 200, item)
		}))
		mux.HandleFunc("POST /api/materi/{id}/attachments", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			materiID, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err := r.ParseMultipartForm(8 << 20); err != nil {
				Fail(w, 400, fmt.Errorf("unggahan lampiran tidak valid"))
				return
			}
			file, header, err := r.FormFile("file")
			if err != nil {
				Fail(w, 400, fmt.Errorf("berkas lampiran wajib"))
				return
			}
			defer file.Close()
			item, err := conf.LMS.AddMateriAttachment(r.Context(), session.User.ID, materiID, header.Filename, file)
			if err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 201, item)
		}))
		mux.HandleFunc("GET /api/materi/{id}/attachments", appUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			materiID, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
			items, err := conf.LMS.ListMateriAttachments(r.Context(), session.User.ID, materiID)
			if err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, items)
		}))
		mux.HandleFunc("GET /api/materi/{id}/comments", appUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			materiID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil {
				Fail(w, 400, fmt.Errorf("ID materi tidak valid"))
				return
			}
			items, err := conf.LMS.ListMateriComments(r.Context(), session.User.ID, materiID)
			if err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, items)
		}))
		mux.HandleFunc("POST /api/materi/{id}/comments", appUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			materiID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil {
				Fail(w, 400, fmt.Errorf("ID materi tidak valid"))
				return
			}
			var input struct {
				Body string `json:"body"`
			}
			if err = json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil {
				Fail(w, 400, fmt.Errorf("komentar tidak valid"))
				return
			}
			item, err := conf.LMS.CreateMateriComment(r.Context(), session.User.ID, materiID, input.Body)
			if err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 201, item)
		}))
		mux.HandleFunc("GET /api/tugas/{id}/print", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			tugasID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil {
				Fail(w, 400, fmt.Errorf("ID tugas tidak valid"))
				return
			}
			htmlDoc, err := conf.LMS.PrintTugasHTML(r.Context(), session.User.ID, tugasID)
			if err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, map[string]string{"html": htmlDoc, "title": "Rekap Tugas"})
		}))
		mux.HandleFunc("GET /api/lms/files", appUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			rel := r.URL.Query().Get("path")
			abs, err := conf.LMS.AbsoluteFile(rel)
			if err != nil {
				Fail(w, 400, err)
				return
			}
			http.ServeFile(w, r, abs)
		}))
		mux.HandleFunc("GET /api/tugas/{id}/submissions", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			tugasID, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
			items, err := conf.LMS.ListTugasSubmissions(r.Context(), session.User.ID, tugasID)
			if err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, items)
		}))
		mux.HandleFunc("POST /api/tugas/submissions/{id}/grade", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			submissionID, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
			var input struct {
				Score    float64 `json:"score"`
				Feedback string  `json:"feedback"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
				Fail(w, 400, fmt.Errorf("nilai tugas tidak valid"))
				return
			}
			if err := conf.LMS.GradeSubmission(r.Context(), session.User.ID, submissionID, input.Score, input.Feedback); err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 200, map[string]bool{"ok": true})
		}))
		mux.HandleFunc("GET /api/absensi", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			tanggal := r.URL.Query().Get("tanggal")
			if classRaw := r.URL.Query().Get("classId"); classRaw != "" {
				cid, _ := strconv.ParseInt(classRaw, 10, 64)
				rekap, err := conf.LMS.RekapAbsensi(r.Context(), session.User.ID, tanggal, &cid)
				if err != nil {
					Fail(w, 403, err)
					return
				}
				JSON(w, 200, rekap)
				return
			}
			if r.URL.Query().Get("rekap") == "1" {
				rekap, err := conf.LMS.RekapAbsensi(r.Context(), session.User.ID, tanggal, nil)
				if err != nil {
					Fail(w, 403, err)
					return
				}
				JSON(w, 200, rekap)
				return
			}
			items, err := conf.LMS.ListAbsensi(r.Context(), session.User.ID, tanggal)
			if err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, items)
		}))
		mux.HandleFunc("POST /api/absensi", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			var input struct {
				StudentID int64  `json:"studentUserId"`
				Tanggal   string `json:"tanggal"`
				Status    string `json:"status"`
				Note      string `json:"note"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
				Fail(w, 400, fmt.Errorf("absensi tidak valid"))
				return
			}
			item, err := conf.LMS.UpsertAbsensi(r.Context(), session.User.ID, input.StudentID, input.Tanggal, input.Status, input.Note)
			if err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 200, item)
		}))
		mux.HandleFunc("POST /api/absensi/kelas", examUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			var input struct {
				Tanggal string             `json:"tanggal"`
				ClassID int64              `json:"classId"`
				Entries []lms.AbsensiEntry `json:"entries"`
			}
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512*1024))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&input); err != nil {
				Fail(w, 400, fmt.Errorf("absensi tidak valid"))
				return
			}
			saved, err := conf.LMS.SaveAbsensiKelas(r.Context(), session.User.ID, input.Tanggal, input.ClassID, input.Entries)
			if err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 200, map[string]int{"saved": saved})
		}))
		mux.HandleFunc("POST /api/register", func(w http.ResponseWriter, r *http.Request) {
			info, err := identities.PublicInfo(r.Context())
			if err != nil {
				Fail(w, 500, err)
				return
			}
			if !info.RegistrationEnabled {
				Fail(w, http.StatusForbidden, fmt.Errorf("registrasi calon siswa sedang ditutup oleh admin"))
				return
			}
			var input struct {
				StudentNumber string `json:"studentNumber"`
				DisplayName   string `json:"displayName"`
				Username      string `json:"username"`
				Password      string `json:"password"`
				ClassCode     string `json:"classCode"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil {
				Fail(w, 400, fmt.Errorf("registrasi tidak valid"))
				return
			}
			item, err := conf.LMS.Register(r.Context(), input.StudentNumber, input.DisplayName, input.Username, input.Password, input.ClassCode)
			if err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 201, item)
		})
		mux.HandleFunc("PUT /api/admin/registration", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			var input struct {
				Enabled bool `json:"enabled"`
			}
			d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
			d.DisallowUnknownFields()
			if d.Decode(&input) != nil {
				Fail(w, 400, fmt.Errorf("pengaturan registrasi tidak valid"))
				return
			}
			if err := identities.SetRegistrationEnabled(r.Context(), session.User.ID, input.Enabled); err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, map[string]bool{"enabled": input.Enabled})
		}))
		mux.HandleFunc("GET /api/admin/registrasi", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			items, err := conf.LMS.ListRegistrasi(r.Context(), session.User.ID)
			if err != nil {
				Fail(w, 403, err)
				return
			}
			JSON(w, 200, items)
		}))
		mux.HandleFunc("POST /api/admin/registrasi/{id}/approve", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err := conf.LMS.ApproveRegistrasi(r.Context(), session.User.ID, id); err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 200, map[string]bool{"ok": true})
		}))
		mux.HandleFunc("POST /api/admin/registrasi/{id}/reject", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err := conf.LMS.RejectRegistrasi(r.Context(), session.User.ID, id); err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 200, map[string]bool{"ok": true})
		}))
		mux.HandleFunc("GET /api/banners", func(w http.ResponseWriter, r *http.Request) {
			items, err := conf.LMS.ListBanners(r.Context(), true)
			if err != nil {
				Fail(w, 500, err)
				return
			}
			JSON(w, 200, items)
		})
		mux.HandleFunc("POST /api/admin/banners", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
			ct := r.Header.Get("Content-Type")
			if strings.HasPrefix(ct, "multipart/form-data") {
				if err := r.ParseMultipartForm(8 << 20); err != nil {
					Fail(w, 400, fmt.Errorf("banner tidak valid"))
					return
				}
				title := r.FormValue("title")
				link := r.FormValue("linkUrl")
				sortOrder, _ := strconv.Atoi(r.FormValue("sortOrder"))
				file, header, err := r.FormFile("file")
				if err == nil {
					defer file.Close()
					item, err := conf.LMS.CreateBannerImage(r.Context(), session.User.ID, title, link, sortOrder, header.Filename, file)
					if err != nil {
						Fail(w, 400, err)
						return
					}
					JSON(w, 201, item)
					return
				}
				item, err := conf.LMS.CreateBanner(r.Context(), session.User.ID, title, link, sortOrder)
				if err != nil {
					Fail(w, 400, err)
					return
				}
				JSON(w, 201, item)
				return
			}
			var input struct {
				Title     string `json:"title"`
				LinkURL   string `json:"linkUrl"`
				SortOrder int    `json:"sortOrder"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
				Fail(w, 400, fmt.Errorf("banner tidak valid"))
				return
			}
			item, err := conf.LMS.CreateBanner(r.Context(), session.User.ID, input.Title, input.LinkURL, input.SortOrder)
			if err != nil {
				Fail(w, 400, err)
				return
			}
			JSON(w, 201, item)
		}))
	}
}
