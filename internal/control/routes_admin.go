package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"ocbt/internal/academic"
	"ocbt/internal/identity"
)

// registerAdmin mendaftarkan rute: sekolah, staf, akun, master, siswa.
func (p *publicRouter) registerAdmin(mux *http.ServeMux) {
	identities := p.identities
	academics := p.academics
	exams := p.exams
	admin := p.admin
	examUser := p.examUser
	mux.HandleFunc("GET /api/admin/school", admin(func(w http.ResponseWriter, r *http.Request, _ identity.Session) {
		profile, err := identities.SchoolProfile(r.Context())
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, profile)
	}))
	mux.HandleFunc("PUT /api/admin/school", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		var profile identity.SchoolProfile
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if d.Decode(&profile) != nil {
			Fail(w, 400, fmt.Errorf("detail sekolah tidak valid"))
			return
		}
		if err := identities.UpdateSchoolProfile(r.Context(), session.User.ID, profile); err != nil {
			Fail(w, 400, err)
			return
		}
		got, err := identities.SchoolProfile(r.Context())
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, got)
	}))
	mux.HandleFunc("POST /api/admin/school/logo", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if err := r.ParseMultipartForm(3 << 20); err != nil {
			Fail(w, 400, fmt.Errorf("unggahan logo tidak valid"))
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			Fail(w, 400, fmt.Errorf("berkas logo wajib"))
			return
		}
		defer file.Close()
		path, err := identities.UploadSchoolLogo(r.Context(), session.User.ID, header.Filename, file)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, map[string]string{"logoPath": path})
	}))
	mux.HandleFunc("GET /api/admin/staff", admin(func(w http.ResponseWriter, r *http.Request, _ identity.Session) {
		items, err := identities.ListStaff(r.Context())
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, items)
	}))
	mux.HandleFunc("POST /api/admin/staff", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		var input identity.AccountInput
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data akun tidak valid"))
			return
		}
		item, err := identities.CreateStaff(r.Context(), session.User.ID, input)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 201, item)
	}))
	mux.HandleFunc("PUT /api/admin/staff/{id}", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID akun tidak valid"))
			return
		}
		var input struct {
			Username    string `json:"username"`
			DisplayName string `json:"displayName"`
			Role        string `json:"role"`
			StaffNumber string `json:"staffNumber"`
			Gender      string `json:"gender"`
			BirthPlace  string `json:"birthPlace"`
			BirthDate   string `json:"birthDate"`
			Phone       string `json:"phone"`
			Email       string `json:"email"`
			Address     string `json:"address"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("data akun tidak valid"))
			return
		}
		item, err := identities.UpdateStaff(r.Context(), session.User.ID, id, identity.AccountInput{Username: input.Username, DisplayName: input.DisplayName, Role: input.Role, StaffNumber: input.StaffNumber, Gender: input.Gender, BirthPlace: input.BirthPlace, BirthDate: input.BirthDate, Phone: input.Phone, Email: input.Email, Address: input.Address})
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, item)
	}))
	mux.HandleFunc("GET /api/admin/staff/{id}/rooms", admin(func(w http.ResponseWriter, r *http.Request, _ identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID akun tidak valid"))
			return
		}
		items, err := academics.ListStaffRooms(r.Context(), id)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, map[string][]int64{"roomIds": items})
	}))
	mux.HandleFunc("PUT /api/admin/staff/{id}/rooms", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID akun tidak valid"))
			return
		}
		var input struct {
			RoomIDs []int64 `json:"roomIds"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("penugasan ruang tidak valid"))
			return
		}
		if err = academics.SetStaffRooms(r.Context(), session.User.ID, id, input.RoomIDs); err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/admin/staff/{id}/sessions", admin(func(w http.ResponseWriter, r *http.Request, _ identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID akun tidak valid"))
			return
		}
		items, err := academics.ListStaffSessions(r.Context(), id)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, map[string][]int64{"sessionIds": items})
	}))
	mux.HandleFunc("PUT /api/admin/staff/{id}/sessions", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID akun tidak valid"))
			return
		}
		var input struct {
			SessionIDs []int64 `json:"sessionIds"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("penugasan sesi tidak valid"))
			return
		}
		if err = academics.SetStaffSessions(r.Context(), session.User.ID, id, input.SessionIDs); err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("PATCH /api/admin/accounts/{id}/active", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		var input struct {
			Active bool `json:"active"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data tidak valid"))
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		if err = identities.SetAccountActive(r.Context(), session.User.ID, id, input.Active); err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("PUT /api/admin/accounts/{id}/password", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		var input struct {
			Password string `json:"password"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data tidak valid"))
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		if err = identities.ResetPassword(r.Context(), session.User.ID, id, input.Password); err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/admin/exam-token", admin(func(w http.ResponseWriter, r *http.Request, _ identity.Session) {
		item, err := exams.GetGlobalToken(r.Context())
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, item)
	}))
	mux.HandleFunc("PUT /api/admin/exam-token", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		var input struct {
			Token string `json:"token"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("token global tidak valid"))
			return
		}
		item, err := exams.SetGlobalToken(r.Context(), session.User.ID, input.Token)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, item)
	}))
	mux.HandleFunc("POST /api/admin/exam-token/rotate", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		item, err := exams.RotateGlobalToken(r.Context(), session.User.ID)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, item)
	}))
	mux.HandleFunc("GET /api/admin/masters/{kind}", examUser(func(w http.ResponseWriter, r *http.Request, _ identity.Session) {
		items, err := academics.ListMasters(r.Context(), r.PathValue("kind"), r.URL.Query().Get("archived") == "1")
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, items)
	}))
	mux.HandleFunc("POST /api/admin/masters/{kind}", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		var input academic.MasterInput
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data master tidak valid"))
			return
		}
		item, err := academics.CreateMaster(r.Context(), session.User.ID, r.PathValue("kind"), input)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 201, item)
	}))
	mux.HandleFunc("POST /api/admin/masters/{kind}/import/preview", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			Fail(w, 400, fmt.Errorf("berkas impor tidak valid"))
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			Fail(w, 400, fmt.Errorf("file CSV atau Excel wajib"))
			return
		}
		defer file.Close()
		rows, err := academics.PreviewMasters(r.Context(), session.User.ID, r.PathValue("kind"), file)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, rows)
	}))
	mux.HandleFunc("POST /api/admin/masters/{kind}/import", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		var input struct {
			Rows []academic.MasterInput `json:"rows"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data impor tidak valid"))
			return
		}
		result, err := academics.ImportMasters(r.Context(), session.User.ID, r.PathValue("kind"), input.Rows)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, result)
	}))
	mux.HandleFunc("PUT /api/admin/masters/{id}", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID master tidak valid"))
			return
		}
		var input academic.MasterInput
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("data master tidak valid"))
			return
		}
		item, err := academics.UpdateMaster(r.Context(), session.User.ID, id, input)
		if err != nil {
			status := 400
			if errors.Is(err, academic.ErrNotFound) {
				status = 404
			}
			Fail(w, status, err)
			return
		}
		JSON(w, 200, item)
	}))
	mux.HandleFunc("PATCH /api/admin/masters/{id}/active", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		var input struct {
			Active bool `json:"active"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data tidak valid"))
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		if err = academics.SetMasterActive(r.Context(), session.User.ID, id, input.Active); err != nil {
			Fail(w, 404, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/admin/students", admin(func(w http.ResponseWriter, r *http.Request, _ identity.Session) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
		filter := academic.StudentFilter{Search: r.URL.Query().Get("q"), Page: page, PageSize: pageSize}
		if raw := r.URL.Query().Get("classId"); raw != "" {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				Fail(w, 400, fmt.Errorf("filter kelas tidak valid"))
				return
			}
			filter.ClassID = &id
		}
		if raw := r.URL.Query().Get("roomId"); raw != "" {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				Fail(w, 400, fmt.Errorf("filter ruang tidak valid"))
				return
			}
			filter.RoomID = &id
		}
		if raw := r.URL.Query().Get("schoolSessionId"); raw != "" {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				Fail(w, 400, fmt.Errorf("filter sesi tidak valid"))
				return
			}
			filter.SchoolSessionID = &id
		}
		if raw := r.URL.Query().Get("active"); raw != "" {
			value, err := strconv.ParseBool(raw)
			if err != nil {
				Fail(w, 400, fmt.Errorf("filter status tidak valid"))
				return
			}
			filter.Active = &value
		}
		items, err := academics.FilterStudents(r.Context(), filter)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, items)
	}))
	mux.HandleFunc("POST /api/admin/students/import/xlsx/preview", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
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
		items, err := academics.PreviewStudentsXLSX(r.Context(), session.User.ID, file)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, items)
	}))
	mux.HandleFunc("POST /api/admin/students/import", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		var input struct {
			Rows []academic.StudentInput `json:"rows"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data impor tidak valid"))
			return
		}
		result, err := academics.ImportStudents(r.Context(), session.User.ID, input.Rows)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, result)
	}))
	mux.HandleFunc("PUT /api/admin/students/{id}", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		var input academic.StudentUpdate
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data siswa tidak valid"))
			return
		}
		item, err := academics.UpdateStudent(r.Context(), session.User.ID, id, input)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, item)
	}))
	mux.HandleFunc("POST /api/admin/students", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		var input academic.StudentInput
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data siswa tidak valid"))
			return
		}
		item, err := academics.CreateStudent(r.Context(), session.User.ID, input)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 201, item)
	}))
	mux.HandleFunc("PATCH /api/admin/students/{id}/active", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		var input struct {
			Active bool `json:"active"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data tidak valid"))
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		if err = academics.SetStudentActive(r.Context(), session.User.ID, id, input.Active); err != nil {
			Fail(w, 404, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/admin/students/{id}/photo", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID tidak valid"))
			return
		}
		if err = r.ParseMultipartForm(3 << 20); err != nil {
			Fail(w, 400, fmt.Errorf("unggahan foto tidak valid"))
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			Fail(w, 400, fmt.Errorf("berkas foto wajib"))
			return
		}
		defer file.Close()
		path, err := academics.UploadStudentPhoto(r.Context(), session.User.ID, id, header.Filename, file)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, map[string]string{"photoPath": path})
	}))
}
