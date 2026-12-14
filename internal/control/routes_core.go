package control

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"

	"ocbt/internal/announcement"
	"ocbt/internal/identity"
)

// registerCore mendaftarkan rute: login, sesi, dasbor, pengumuman, jadwal.
func (p *publicRouter) registerCore(mux *http.ServeMux) {
	m := p.m
	identities := p.identities
	exams := p.exams
	dashboards := p.dashboards
	announcements := p.announcements
	setAppCookie := p.setAppCookie
	limiter := p.limiter
	appUser := p.appUser
	admin := p.admin
	mux.HandleFunc("GET /api/meta", func(w http.ResponseWriter, r *http.Request) {
		info, err := identities.PublicInfo(r.Context())
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, map[string]any{"mode": "application", "configured": info.Configured, "schoolName": info.SchoolName, "logoPath": info.LogoPath, "registrationEnabled": info.RegistrationEnabled})
	})
	mux.HandleFunc("GET /api/public/school-logo", func(w http.ResponseWriter, r *http.Request) {
		info, err := identities.PublicInfo(r.Context())
		if err != nil || !info.Configured || info.LogoPath == "" {
			http.NotFound(w, r)
			return
		}
		abs, err := identities.AbsoluteLogo(info.LogoPath)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, abs)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("POST /api/connectivity", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-OCBT-Probe") != "1" {
			Fail(w, 400, fmt.Errorf("tes tidak valid"))
			return
		}
		m.RecordProof(r.RemoteAddr)
		JSON(w, 200, map[string]string{"message": "Koneksi ke server berhasil. Hasil tes telah dikirim ke Control Center."})
	})
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if err := d.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("data login tidak valid"))
			return
		}
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		ipKey := "ip:" + host
		accountKey := "account:" + host + "\x00" + strings.ToLower(strings.TrimSpace(input.Username))
		if !limiter.allowed(ipKey, 50) || !limiter.allowed(accountKey, 5) {
			Fail(w, http.StatusTooManyRequests, fmt.Errorf("terlalu banyak percobaan login; coba lagi beberapa menit"))
			return
		}
		session, err := identities.Login(r.Context(), input.Username, input.Password)
		if err != nil {
			limiter.fail(ipKey)
			limiter.fail(accountKey)
			Fail(w, 401, identity.ErrInvalidCredentials)
			return
		}
		limiter.clear(accountKey)
		setAppCookie(w, &http.Cookie{Name: "ocbt_session", Value: session.Token, Path: "/api/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Expires: session.ExpiresAt})
		setAppCookie(w, &http.Cookie{Name: "ocbt_csrf", Value: session.CSRF, Path: "/", SameSite: http.SameSiteLaxMode, Expires: session.ExpiresAt})
		JSON(w, 200, session)
	})
	mux.HandleFunc("GET /api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("ocbt_session")
		if err != nil {
			Fail(w, 401, identity.ErrInvalidCredentials)
			return
		}
		session, err := identities.Authenticate(r.Context(), cookie.Value)
		if err != nil {
			Fail(w, 401, err)
			return
		}
		JSON(w, 200, session)
	})
	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("ocbt_session")
		if err != nil || !identities.ValidateCSRF(r.Context(), cookie.Value, r.Header.Get("X-CSRF-Token")) {
			Fail(w, 403, fmt.Errorf("permintaan logout tidak valid"))
			return
		}
		_ = identities.Logout(r.Context(), cookie.Value)
		setAppCookie(w, &http.Cookie{Name: "ocbt_session", Value: "", Path: "/api/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		setAppCookie(w, &http.Cookie{Name: "ocbt_csrf", Value: "", Path: "/", MaxAge: -1, SameSite: http.SameSiteLaxMode})
		JSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("PUT /api/auth/password", func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("ocbt_session")
		if err != nil || !identities.ValidateCSRF(r.Context(), cookie.Value, r.Header.Get("X-CSRF-Token")) {
			Fail(w, 403, fmt.Errorf("token keamanan tidak valid"))
			return
		}
		session, err := identities.Authenticate(r.Context(), cookie.Value)
		if err != nil {
			Fail(w, 401, identity.ErrInvalidCredentials)
			return
		}
		var input struct {
			CurrentPassword string `json:"currentPassword"`
			NewPassword     string `json:"newPassword"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&input) != nil {
			Fail(w, 400, fmt.Errorf("data password tidak valid"))
			return
		}
		if err = identities.ChangePassword(r.Context(), session.User.ID, input.CurrentPassword, input.NewPassword); err != nil {
			Fail(w, 400, err)
			return
		}
		setAppCookie(w, &http.Cookie{Name: "ocbt_session", Value: "", Path: "/api/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		setAppCookie(w, &http.Cookie{Name: "ocbt_csrf", Value: "", Path: "/", MaxAge: -1, SameSite: http.SameSiteLaxMode})
		JSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /api/dashboard", appUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		summary, err := dashboards.Summary(r.Context(), session.User.ID, session.User.Role)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, summary)
	}))
	mux.HandleFunc("GET /api/announcements", appUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		items, err := announcements.List(r.Context(), session.User.ID, session.User.Role)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, items)
	}))
	mux.HandleFunc("POST /api/admin/announcements", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		var input announcement.Input
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 82000))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("data pengumuman tidak valid"))
			return
		}
		item, err := announcements.Create(r.Context(), session.User.ID, input)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 201, item)
	}))
	mux.HandleFunc("POST /api/admin/announcements/images", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		r.Body = http.MaxBytesReader(w, r.Body, announcement.MaxImageBytes+(256<<10))
		if err := r.ParseMultipartForm(announcement.MaxImageBytes + (256 << 10)); err != nil {
			Fail(w, 400, fmt.Errorf("gambar maksimal %d MB", announcement.MaxImageBytes>>20))
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			Fail(w, 400, fmt.Errorf("file gambar wajib"))
			return
		}
		defer file.Close()
		image, err := announcements.StoreImage(r.Context(), session.User.ID, file)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 201, image)
	}))
	mux.HandleFunc("GET /api/announcements/images/{id}", appUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			Fail(w, 404, fmt.Errorf("gambar tidak ditemukan"))
			return
		}
		path, mime, err := announcements.OpenImage(r.Context(), session.User.ID, session.User.Role, id)
		if err != nil {
			Fail(w, 404, err)
			return
		}
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Header().Set("Content-Disposition", "inline")
		http.ServeFile(w, r, path)
	}))
	mux.HandleFunc("DELETE /api/admin/announcements/{id}", admin(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			Fail(w, 400, fmt.Errorf("ID pengumuman tidak valid"))
			return
		}
		if err = announcements.Delete(r.Context(), session.User.ID, id); err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/schedules", appUser(func(w http.ResponseWriter, r *http.Request, session identity.Session) {
		items, err := exams.ListPublishedSchedules(r.Context(), session.User.ID, session.User.Role)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, items)
	}))
}
