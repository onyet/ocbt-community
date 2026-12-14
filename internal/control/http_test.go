package control

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ocbt/internal/academic"
	"ocbt/internal/announcement"
	"ocbt/internal/attempt"
	"ocbt/internal/dashboard"
	examdomain "ocbt/internal/exam"
	"ocbt/internal/identity"
	"ocbt/internal/media"
	"ocbt/internal/print"
	app "ocbt/internal/runtime"
	"ocbt/internal/storage"
)

func setup(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	log, err := app.NewLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	m, err := app.NewManager(store, log)
	if err != nil {
		t.Fatal(err)
	}
	assets := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("embedded UI")) })
	identities := identity.New(store.DB)
	identities.SetDataDir(dir)
	academics := academic.New(store.DB)
	exams := examdomain.New(store.DB)
	attempts := attempt.New(store.DB)
	dashboards := dashboard.New(store.DB)
	announcements := announcement.New(store.DB, dir)
	mediaSvc := media.New(store.DB, dir)
	printSvc := print.New(store.DB)
	m.SetHandler(PublicHandler(m, identities, academics, exams, dashboards, attempts, announcements, assets, PublicConfig{Media: mediaSvc, Print: printSvc}))
	s := &Server{Manager: m, Token: "test-token", CookieToken: "cookie-token", Host: "127.0.0.1:8090", DataDir: dir, Version: "test", Assets: assets, Identity: identities, Academic: academics, Exams: exams, Dashboard: dashboards, Attempts: attempts, Announcements: announcements, Media: mediaSvc, Print: printSvc}
	t.Cleanup(func() { m.Stop(); log.Close(); store.DB.Close() })
	return s, s.Handler()
}

func TestLoginLimiter(t *testing.T) {
	l := newLoginLimiter()
	key := "127.0.0.1\x00admin"
	for i := 0; i < 5; i++ {
		if !l.allowed(key, 5) {
			t.Fatalf("blocked too early at %d", i)
		}
		l.fail(key)
	}
	if l.allowed(key, 5) {
		t.Fatal("sixth attempt allowed")
	}
	l.clear(key)
	if !l.allowed(key, 5) {
		t.Fatal("successful login did not clear limiter")
	}
	l.fail(key)
	l.mu.Lock()
	a := l.attempts[key]
	a.Since = time.Now().Add(-6 * time.Minute)
	l.attempts[key] = a
	l.mu.Unlock()
	if !l.allowed(key, 5) {
		t.Fatal("expired limit remains blocked")
	}
}

func request(h http.Handler, method, path, host, origin, bearer, cookie, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+bearer)
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieName(host), Value: cookie})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func appRequest(h http.Handler, method, path, sessionToken string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, nil)
	if sessionToken != "" {
		r.AddCookie(&http.Cookie{Name: "ocbt_session", Value: sessionToken})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func appRequestWithCSRF(h http.Handler, method, path, sessionToken, csrfToken, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: "ocbt_session", Value: sessionToken})
	r.Header.Set("X-CSRF-Token", csrfToken)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestControlAuthorizationAndIsolation(t *testing.T) {
	s, h := setup(t)
	tests := []struct {
		name, method, path, host, origin, bearer, cookie string
		want                                             int
	}{
		{"unauthenticated", "GET", "/api/status", s.Host, "", "", "", 401},
		{"wrong credential", "GET", "/api/status", s.Host, "", "bad", "", 401},
		{"CLI", "GET", "/api/status", s.Host, "", s.Token, "", 200},
		{"cookie read", "GET", "/api/status", s.Host, "", "", s.CookieToken, 200},
		{"rebind", "GET", "/api/status", "evil.example:8090", "", s.Token, "", 403},
		{"cross site", "POST", "/api/server/stop", s.Host, "https://evil.example", s.Token, "", 403},
		{"cookie needs origin", "POST", "/api/server/stop", s.Host, "", "", s.CookieToken, 403},
		{"cookie same origin", "POST", "/api/server/stop", s.Host, "http://" + s.Host, "", s.CookieToken, 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := request(h, tt.method, tt.path, tt.host, tt.origin, tt.bearer, tt.cookie, "")
			if w.Code != tt.want {
				t.Fatalf("got %d want %d: %s", w.Code, tt.want, w.Body)
			}
		})
	}
	public := PublicHandler(s.Manager, s.Identity, s.Academic, s.Exams, s.Dashboard, s.Attempts, s.Announcements, s.Assets)
	for _, path := range []string{"/api/status", "/api/logs", "/api/config", "/api/server/stop"} {
		w := request(public, "GET", path, "192.0.2.1:8080", "", s.Token, "", "")
		if w.Code != 404 {
			t.Errorf("control route exposed on public listener: %s (%d)", path, w.Code)
		}
	}
}

func TestBootstrapAndControlSurvivesStop(t *testing.T) {
	s, h := setup(t)
	r := httptest.NewRequest("POST", "http://"+s.Host+"/api/session", nil)
	r.Header.Set("Origin", "http://"+s.Host)
	r.Header.Set("X-Control-Token", s.Token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("cookie protection missing")
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	if err := s.Manager.Configure(storage.Config{Host: "127.0.0.1", Port: port}); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"start", "stop"} {
		w = request(h, "POST", "/api/server/"+action, s.Host, "", s.Token, "", "")
		if w.Code != 200 {
			t.Fatal(w.Body)
		}
	}
	w = request(h, "GET", "/api/status", s.Host, "", s.Token, "", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"stopped"`) {
		t.Fatal(w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), s.Token) || strings.Contains(w.Body.String(), s.CookieToken) {
		t.Fatal("credential leaked")
	}
}

func TestSetupOnlyViaAuthenticatedControl(t *testing.T) {
	s, h := setup(t)
	body := `{"schoolName":"SMA Contoh","timezone":"Asia/Jakarta","adminName":"Admin Sekolah","username":"admin","password":"password-kuat-123"}`
	w := request(h, "POST", "/api/setup", s.Host, "http://"+s.Host, "", "", body)
	if w.Code != 401 {
		t.Fatal(w.Code, w.Body)
	}
	w = request(h, "POST", "/api/setup", s.Host, "http://"+s.Host, s.Token, "", body)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
	w = request(h, "POST", "/api/setup", s.Host, "http://"+s.Host, s.Token, "", body)
	if w.Code != 409 {
		t.Fatal(w.Code, w.Body)
	}
	public := PublicHandler(s.Manager, s.Identity, s.Academic, s.Exams, s.Dashboard, s.Attempts, s.Announcements, s.Assets)
	w = request(public, "POST", "/api/auth/login", "127.0.0.1:8080", "", "", "", `{"username":"admin","password":"password-kuat-123"}`)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if len(w.Result().Cookies()) != 2 {
		t.Fatal("session/csrf cookies missing")
	}
}

func TestRoleDashboardAndAdminIsolation(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	if err := s.Identity.Setup(ctx, identity.SetupInput{SchoolName: "SMA Contoh", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	accounts := []identity.AccountInput{
		{Username: "guru", DisplayName: "Guru", Role: "teacher", Password: "password-guru"},
		{Username: "proktor", DisplayName: "Proktor", Role: "proctor", Password: "password-proktor"},
		{Username: "pengawas", DisplayName: "Pengawas", Role: "supervisor", Password: "password-pengawas"},
	}
	for _, account := range accounts {
		if _, err := s.Identity.CreateStaff(ctx, 1, account); err != nil {
			t.Fatal(err)
		}
	}
	class, err := s.Academic.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-A", Name: "Kelas X A"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Academic.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "001", Username: "siswa", DisplayName: "Siswa", Password: "password-siswa", ClassID: &class.ID}); err != nil {
		t.Fatal(err)
	}
	public := PublicHandler(s.Manager, s.Identity, s.Academic, s.Exams, s.Dashboard, s.Attempts, s.Announcements, s.Assets)
	adminSession, err := s.Identity.Login(ctx, "admin", "password-kuat-123")
	if err != nil {
		t.Fatal(err)
	}
	createAnnouncement := `{"title":"Pengumuman sekolah","body":"Ujian dimulai Senin.","audience":"external"}`
	if w := appRequestWithCSRF(public, http.MethodPost, "/api/admin/announcements", adminSession.Token, adminSession.CSRF, createAnnouncement); w.Code != http.StatusCreated {
		t.Fatalf("admin announcement create returned %d: %s", w.Code, w.Body)
	}
	if w := appRequestWithCSRF(public, http.MethodPost, "/api/admin/announcements", adminSession.Token, "wrong", createAnnouncement); w.Code != http.StatusForbidden {
		t.Fatalf("announcement create without valid CSRF returned %d", w.Code)
	}
	for _, credential := range []struct{ username, password string }{{"admin", "password-kuat-123"}, {"guru", "password-guru"}, {"proktor", "password-proktor"}, {"pengawas", "password-pengawas"}, {"siswa", "password-siswa"}} {
		t.Run(credential.username, func(t *testing.T) {
			session, loginErr := s.Identity.Login(ctx, credential.username, credential.password)
			if loginErr != nil {
				t.Fatal(loginErr)
			}
			if credential.username == "guru" {
				if w := appRequestWithCSRF(public, http.MethodPost, "/api/admin/announcements", session.Token, session.CSRF, createAnnouncement); w.Code != http.StatusForbidden {
					t.Fatalf("teacher created announcement: %d %s", w.Code, w.Body)
				}
			}
			for _, path := range []string{"/api/dashboard", "/api/schedules", "/api/announcements"} {
				if w := appRequest(public, "GET", path, session.Token); w.Code != http.StatusOK {
					t.Fatalf("%s returned %d: %s", path, w.Code, w.Body.String())
				}
			}
			wantMasters := http.StatusForbidden
			if credential.username == "admin" || credential.username == "guru" {
				wantMasters = http.StatusOK
			}
			if w := appRequest(public, "GET", "/api/admin/masters/class", session.Token); w.Code != wantMasters {
				t.Fatalf("master read returned %d, want %d", w.Code, wantMasters)
			}
			wantAdmin := http.StatusForbidden
			if credential.username == "admin" {
				wantAdmin = http.StatusOK
			}
			if w := appRequest(public, "GET", "/api/admin/students", session.Token); w.Code != wantAdmin {
				t.Fatalf("admin API returned %d, want %d: %s", w.Code, wantAdmin, w.Body.String())
			}
		})
	}
	if w := appRequest(public, "GET", "/api/dashboard", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous dashboard returned %d", w.Code)
	}
}

func TestSecureCookiesFlag(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	log, err := app.NewLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	m, err := app.NewManager(store, log)
	if err != nil {
		t.Fatal(err)
	}
	identities := identity.New(store.DB)
	_ = identities.Setup(t.Context(), identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	assets := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	handler := PublicHandler(m, identities, academic.New(store.DB), examdomain.New(store.DB), dashboard.New(store.DB), attempt.New(store.DB), announcement.New(store.DB), assets, PublicConfig{SecureCookies: true})
	req := httptest.NewRequest("POST", "http://127.0.0.1:8080/api/auth/login", strings.NewReader(`{"username":"admin","password":"password-kuat-123"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("login status=%d body=%s", w.Code, w.Body.String())
	}
	foundSecure := false
	for _, c := range w.Result().Cookies() {
		if c.Name == "ocbt_session" {
			if !c.Secure {
				t.Fatal("ocbt_session missing Secure flag")
			}
			foundSecure = true
		}
	}
	if !foundSecure {
		t.Fatal("session cookie missing")
	}
}

func TestControlSecureCookie(t *testing.T) {
	s, _ := setup(t)
	s.SecureCookies = true
	h := s.Handler()
	r := httptest.NewRequest("POST", "http://"+s.Host+"/api/session", nil)
	r.Header.Set("Origin", "http://"+s.Host)
	r.Header.Set("X-Control-Token", s.Token)
	r.Host = s.Host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	found := false
	for _, c := range rec.Result().Cookies() {
		if strings.HasPrefix(c.Name, "ocbt_control_") {
			found = true
			if !c.Secure {
				t.Fatal("control cookie missing Secure")
			}
		}
	}
	if !found {
		t.Fatal("control cookie missing")
	}
}
