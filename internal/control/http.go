package control

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"ocbt/internal/academic"
	"ocbt/internal/announcement"
	"ocbt/internal/attempt"
	"ocbt/internal/backup"
	"ocbt/internal/dashboard"
	examdomain "ocbt/internal/exam"
	"ocbt/internal/identity"
	"ocbt/internal/lms"
	"ocbt/internal/media"
	"ocbt/internal/migrator"
	"ocbt/internal/print"
	app "ocbt/internal/runtime"
	"ocbt/internal/storage"
)

func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func Fail(w http.ResponseWriter, status int, err error) {
	JSON(w, status, map[string]string{"error": err.Error()})
}

func Headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; font-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

type Server struct {
	Manager *app.Manager
	Token   string
	// CookieToken is separate from the CLI/bootstrap credential and never exposed in JSON.
	CookieToken   string
	Host          string
	DataDir       string
	Version       string
	Assets        http.Handler
	Identity      *identity.Service
	Academic      *academic.Service
	Exams         *examdomain.Service
	Dashboard     *dashboard.Service
	Attempts      *attempt.Service
	Announcements *announcement.Service
	Media         *media.Service
	Print         *print.Service
	SecureCookies bool
}

func (s *Server) setCookie(w http.ResponseWriter, cookie *http.Cookie) {
	if s.SecureCookies {
		cookie.Secure = true
	}
	http.SetCookie(w, cookie)
}

func equal(a, b string) bool { return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func cookieName(host string) string { return "ocbt_control_" + strings.ReplaceAll(host, ":", "_") }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/meta", func(w http.ResponseWriter, r *http.Request) { JSON(w, 200, map[string]string{"mode": "control"}) })
	mux.HandleFunc("POST /api/session", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "http://"+s.Host || !equal(r.Header.Get("X-Control-Token"), s.Token) {
			Fail(w, 401, fmt.Errorf("buka Control Center melalui tautan dari terminal"))
			return
		}
		s.setCookie(w, &http.Cookie{Name: cookieName(s.Host), Value: s.CookieToken, Path: "/api/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		JSON(w, 200, map[string]bool{"ok": true})
	})
	mux.Handle("GET /api/status", s.protect(http.HandlerFunc(s.status)))
	mux.Handle("GET /api/logs", s.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { JSON(w, 200, s.Manager.Log.Entries()) })))
	mux.Handle("GET /api/backup/history", s.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		items, err := backup.History(s.DataDir)
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, items)
	})))
	mux.Handle("POST /api/backup", s.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		result, err := backup.Create(s.DataDir, s.Manager.StoreDB())
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 201, result)
	})))
	mux.Handle("GET /api/backup/download", s.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, err := backup.DownloadPath(s.DataDir, r.URL.Query().Get("name"))
		if err != nil {
			Fail(w, 404, err)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(path)+`"`)
		http.ServeFile(w, r, path)
	})))
	mux.Handle("POST /api/restore", s.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var zipPath string
		allowActive := false
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			if err := r.ParseMultipartForm(64 << 20); err != nil {
				Fail(w, 400, fmt.Errorf("berkas restore tidak valid"))
				return
			}
			file, header, err := r.FormFile("file")
			if err != nil {
				Fail(w, 400, fmt.Errorf("berkas restore wajib diunggah"))
				return
			}
			defer file.Close()
			allowActive = r.FormValue("allowActive") == "true"
			tmp := filepath.Join(s.DataDir, "backups", "upload-"+filepath.Base(header.Filename))
			_ = os.MkdirAll(filepath.Dir(tmp), 0700)
			out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
			if err != nil {
				Fail(w, 500, err)
				return
			}
			if _, err = io.Copy(out, file); err != nil {
				out.Close()
				Fail(w, 500, err)
				return
			}
			out.Close()
			zipPath = tmp
		} else {
			var input struct {
				Name        string `json:"name"`
				Path        string `json:"path"`
				AllowActive bool   `json:"allowActive"`
			}
			d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			d.DisallowUnknownFields()
			if err := d.Decode(&input); err != nil {
				Fail(w, 400, fmt.Errorf("data restore tidak valid"))
				return
			}
			allowActive = input.AllowActive
			if input.Path != "" {
				zipPath = input.Path
			} else {
				var err error
				zipPath, err = backup.DownloadPath(s.DataDir, input.Name)
				if err != nil {
					Fail(w, 404, err)
					return
				}
			}
		}
		active, err := backup.ActiveAttempts(s.Manager.StoreDB())
		if err != nil {
			Fail(w, 500, err)
			return
		}
		if active > 0 && !allowActive {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(409)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":          fmt.Sprintf("%d peserta sedang mengerjakan ujian; pemulihan akan menghapus jawaban mereka. Tunggu ujian selesai atau konfirmasi untuk tetap memulihkan.", active),
				"code":           "active-attempts",
				"activeAttempts": active,
			})
			return
		}
		_ = s.Manager.Stop()
		result, err := backup.RestoreLive(s.Manager.Store(), s.DataDir, zipPath)
		if err != nil {
			if result.NeedsRestart && result.Message != "" {
				// Database already swapped: return structured guidance instead of a bare Fail.
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(409)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error":        result.Message,
					"needsRestart": result.NeedsRestart,
					"partial":      result.Partial,
					"message":      result.Message,
				})
				return
			}
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, result)
	})))
	mux.Handle("POST /api/migrator/dry-run", s.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, cleanup, err := s.migratorUploadOrPath(w, r)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		if cleanup != "" {
			defer os.Remove(cleanup)
		}
		report, err := migrator.DryRun(path)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, report)
	})))
	mux.Handle("POST /api/migrator/apply", s.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, cleanup, err := s.migratorUploadOrPath(w, r)
		if err != nil {
			Fail(w, 400, err)
			return
		}
		if cleanup != "" {
			defer os.Remove(cleanup)
		}
		bak, err := backup.Create(s.DataDir, s.Manager.StoreDB())
		if err != nil {
			Fail(w, 500, fmt.Errorf("backup wajib sebelum apply: %w", err))
			return
		}
		_ = s.Manager.Stop()
		result, err := migrator.Apply(r.Context(), s.Manager.StoreDB(), migrator.ApplyOptions{
			Path:           path,
			DataDir:        s.DataDir,
			LegacyMediaDir: filepath.Join(s.DataDir, "legacy-files"),
		})
		if err != nil {
			Fail(w, 400, err)
			return
		}
		JSON(w, 200, map[string]any{"backup": bak, "apply": result})
	})))
	mux.Handle("POST /api/server/{action}", s.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		switch r.PathValue("action") {
		case "start":
			err = s.Manager.Start()
		case "stop":
			err = s.Manager.Stop()
		case "restart":
			err = s.Manager.Restart()
		default:
			http.NotFound(w, r)
			return
		}
		if err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, s.Manager.State())
	})))
	mux.Handle("PUT /api/config", s.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var c storage.Config
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if err := d.Decode(&c); err != nil {
			Fail(w, 400, fmt.Errorf("konfigurasi tidak valid"))
			return
		}
		if err := c.Validate(); err != nil {
			Fail(w, 400, err)
			return
		}
		if err := s.Manager.Configure(c); err != nil {
			Fail(w, 409, err)
			return
		}
		JSON(w, 200, c)
	})))
	mux.Handle("GET /api/setup", s.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, err := s.Identity.Status(r.Context())
		if err != nil {
			Fail(w, 500, err)
			return
		}
		JSON(w, 200, status)
	})))
	mux.Handle("POST /api/setup", s.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input identity.SetupInput
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if err := d.Decode(&input); err != nil {
			Fail(w, 400, fmt.Errorf("data setup tidak valid"))
			return
		}
		if err := s.Identity.Setup(r.Context(), input); err != nil {
			status := 400
			if errors.Is(err, identity.ErrAlreadyConfigured) {
				status = 409
			}
			Fail(w, status, err)
			return
		}
		s.Manager.Log.Add("INFO", "Setup sekolah dan admin pertama selesai.")
		JSON(w, 201, map[string]bool{"configured": true})
	})))
	mux.Handle("/api/", http.NotFoundHandler())
	mux.Handle("/", s.Assets)
	return Headers(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Exact loopback authority prevents DNS rebinding and forged Host headers.
		if r.Host != s.Host {
			Fail(w, 403, fmt.Errorf("host Control Center tidak diizinkan"))
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+s.Host {
			Fail(w, 403, fmt.Errorf("origin tidak diizinkan"))
			return
		}
		mux.ServeHTTP(w, r)
	}))
}

func (s *Server) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearer := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if equal(bearer, s.Token) {
			next.ServeHTTP(w, r)
			return
		}
		cookie, err := r.Cookie(cookieName(s.Host))
		if err != nil || !equal(cookie.Value, s.CookieToken) {
			Fail(w, 401, fmt.Errorf("sesi lokal belum aktif; buka tautan Control Center dari terminal"))
			return
		}
		if r.Method != "GET" && r.Header.Get("Origin") != "http://"+s.Host {
			Fail(w, 403, fmt.Errorf("origin diperlukan"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) migratorUploadOrPath(w http.ResponseWriter, r *http.Request) (path string, cleanup string, err error) {
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err = r.ParseMultipartForm(64 << 20); err != nil {
			return "", "", fmt.Errorf("berkas migrasi tidak valid")
		}
		file, header, openErr := r.FormFile("file")
		if openErr != nil {
			return "", "", fmt.Errorf("berkas SQL wajib diunggah")
		}
		defer file.Close()
		inbox := filepath.Join(s.DataDir, "migrations-inbox")
		_ = os.MkdirAll(inbox, 0700)
		tmp := filepath.Join(inbox, filepath.Base(header.Filename))
		out, createErr := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if createErr != nil {
			return "", "", createErr
		}
		if _, err = io.Copy(out, file); err != nil {
			out.Close()
			return "", "", err
		}
		out.Close()
		return tmp, tmp, nil
	}
	var input struct {
		Path string `json:"path"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if err = d.Decode(&input); err != nil || strings.TrimSpace(input.Path) == "" {
		return "", "", fmt.Errorf("path berkas migrasi wajib diisi")
	}
	return strings.TrimSpace(input.Path), "", nil
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	state := s.Manager.State()
	addresses, err := app.Addresses(state.Config.Host, state.Config.Port, state.Status == "running")
	networkError := ""
	if err != nil {
		networkError = err.Error()
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	var bytes int64
	for _, name := range []string{"ocbt.sqlite", "ocbt.sqlite-wal", "ocbt.sqlite-shm"} {
		if info, err := os.Stat(filepath.Join(s.DataDir, name)); err == nil {
			bytes += info.Size()
		}
	}
	JSON(w, 200, map[string]any{"state": state, "addresses": addresses, "networkError": networkError,
		"version": s.Version, "platform": runtime.GOOS + " / " + runtime.GOARCH, "dataDir": s.DataDir,
		"memoryBytes": mem.Alloc, "databaseBytes": bytes, "schemaVersion": storage.CurrentSchema, "now": time.Now().UTC()})
}

type loginAttempt struct {
	Failures int
	Since    time.Time
}
type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string]loginAttempt
}

func newLoginLimiter() *loginLimiter { return &loginLimiter{attempts: map[string]loginAttempt{}} }
func (l *loginLimiter) allowed(key string, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.attempts[key]
	if !ok {
		return true
	}
	if time.Since(a.Since) > 5*time.Minute {
		delete(l.attempts, key)
		return true
	}
	return a.Failures < limit
}
func (l *loginLimiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.attempts[key]
	if a.Since.IsZero() || time.Since(a.Since) > 5*time.Minute {
		a = loginAttempt{Since: time.Now()}
	}
	a.Failures++
	l.attempts[key] = a
	if len(l.attempts) > 10000 {
		for k, v := range l.attempts {
			if time.Since(v.Since) > 5*time.Minute {
				delete(l.attempts, k)
			}
		}
	}
}
func (l *loginLimiter) clear(key string) { l.mu.Lock(); delete(l.attempts, key); l.mu.Unlock() }

type PublicConfig struct {
	SecureCookies bool
	Media         *media.Service
	Print         *print.Service
	LMS           *lms.Service
}

type guardFunc = func(next func(http.ResponseWriter, *http.Request, identity.Session)) http.HandlerFunc

// publicRouter menyimpan dependensi bersama untuk semua rute aplikasi publik.
// Rute didaftarkan per domain di berkas routes_*.go.
type publicRouter struct {
	m             *app.Manager
	identities    *identity.Service
	academics     *academic.Service
	exams         *examdomain.Service
	dashboards    *dashboard.Service
	attempts      *attempt.Service
	announcements *announcement.Service
	conf          PublicConfig
	limiter       *loginLimiter

	appUser, admin, examUser, examStaffUser, studentUser, proctorUser guardFunc
}

func (p *publicRouter) setAppCookie(w http.ResponseWriter, cookie *http.Cookie) {
	if p.conf.SecureCookies {
		cookie.Secure = true
	}
	http.SetCookie(w, cookie)
}

// guard membuat pembungkus rute: sesi valid, peran yang diizinkan (kosong = semua
// peran), dan token CSRF untuk metode non-GET. Pesan penolakan dipakai test matriks.
func (p *publicRouter) guard(denial string, roles ...string) guardFunc {
	return func(next func(http.ResponseWriter, *http.Request, identity.Session)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie("ocbt_session")
			if err != nil {
				Fail(w, 401, identity.ErrInvalidCredentials)
				return
			}
			session, err := p.identities.Authenticate(r.Context(), cookie.Value)
			if err != nil {
				Fail(w, 401, identity.ErrInvalidCredentials)
				return
			}
			if len(roles) > 0 && !slices.Contains(roles, session.User.Role) {
				Fail(w, 403, errors.New(denial))
				return
			}
			if r.Method != http.MethodGet && !p.identities.ValidateCSRF(r.Context(), cookie.Value, r.Header.Get("X-CSRF-Token")) {
				Fail(w, 403, fmt.Errorf("token keamanan tidak valid"))
				return
			}
			next(w, r, session)
		}
	}
}

func PublicHandler(m *app.Manager, identities *identity.Service, academics *academic.Service, exams *examdomain.Service, dashboards *dashboard.Service, attempts *attempt.Service, announcements *announcement.Service, assets http.Handler, cfg ...PublicConfig) http.Handler {
	p := &publicRouter{m: m, identities: identities, academics: academics, exams: exams, dashboards: dashboards, attempts: attempts, announcements: announcements, limiter: newLoginLimiter()}
	if len(cfg) > 0 {
		p.conf = cfg[0]
	}
	p.appUser = p.guard("")
	p.admin = p.guard("akses hanya untuk admin", "admin")
	p.examUser = p.guard("akses hanya untuk admin atau guru", "admin", "teacher")
	p.examStaffUser = p.guard("akses hanya untuk admin, guru, atau proktor", "admin", "teacher", "proctor")
	p.studentUser = p.guard("akses hanya untuk siswa", "student")
	p.proctorUser = p.guard("akses hanya untuk petugas ujian", "admin", "proctor", "supervisor")

	mux := http.NewServeMux()
	p.registerCore(mux)
	p.registerStudent(mux)
	p.registerProctor(mux)
	p.registerAdmin(mux)
	p.registerExam(mux)
	p.registerMedia(mux)
	p.registerPrint(mux)
	p.registerImport(mux)
	p.registerLMS(mux)
	mux.Handle("/api/", http.NotFoundHandler())
	mux.Handle("/", assets)
	return Headers(mux)
}
