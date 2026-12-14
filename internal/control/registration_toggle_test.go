package control

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ocbt/internal/identity"
	"ocbt/internal/lms"
)

func TestAdminTogglesPublicRegistration(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	if err := s.Identity.Setup(ctx, identity.SetupInput{SchoolName: "SMA Registrasi", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Identity.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru", DisplayName: "Guru", Role: "teacher", Password: "password-guru-1"}); err != nil {
		t.Fatal(err)
	}
	public := PublicHandler(s.Manager, s.Identity, s.Academic, s.Exams, s.Dashboard, s.Attempts, s.Announcements, s.Assets, PublicConfig{Media: s.Media, Print: s.Print, LMS: lms.New(s.Exams.DB(), t.TempDir())})
	call := func(method, path, body string, session *identity.Session) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if session != nil {
			req.AddCookie(&http.Cookie{Name: "ocbt_session", Value: session.Token})
			req.Header.Set("X-CSRF-Token", session.CSRF)
		}
		w := httptest.NewRecorder()
		public.ServeHTTP(w, req)
		return w
	}
	admin, err := s.Identity.Login(ctx, "admin", "password-kuat-123")
	if err != nil {
		t.Fatal(err)
	}
	teacher, err := s.Identity.Login(ctx, "guru", "password-guru-1")
	if err != nil {
		t.Fatal(err)
	}
	form := `{"studentNumber":"900","displayName":"Calon Siswa","username":"calon900","password":"password-calon","classCode":""}`

	if w := call("GET", "/api/meta", "", nil); !strings.Contains(w.Body.String(), `"registrationEnabled":true`) {
		t.Fatalf("registration should be on by default: %s", w.Body)
	}
	if w := call("PUT", "/api/admin/registration", `{"enabled":false}`, &teacher); w.Code != http.StatusForbidden {
		t.Fatalf("a teacher must not toggle registration: %d %s", w.Code, w.Body)
	}
	if w := call("PUT", "/api/admin/registration", `{"enabled":false}`, &admin); w.Code != http.StatusOK {
		t.Fatalf("admin toggle: %d %s", w.Code, w.Body)
	}
	if w := call("GET", "/api/meta", "", nil); !strings.Contains(w.Body.String(), `"registrationEnabled":false`) {
		t.Fatalf("meta should report the form as hidden: %s", w.Body)
	}
	if w := call("POST", "/api/register", form, nil); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "ditutup") {
		t.Fatalf("closed registration must be refused server-side: %d %s", w.Code, w.Body)
	}
	if w := call("PUT", "/api/admin/registration", `{"enabled":true}`, &admin); w.Code != http.StatusOK {
		t.Fatalf("admin re-enable: %d %s", w.Code, w.Body)
	}
	if w := call("POST", "/api/register", form, nil); w.Code != http.StatusCreated {
		t.Fatalf("open registration should accept: %d %s", w.Code, w.Body)
	}
	var audits int
	if err = s.Exams.DB().QueryRow("SELECT COUNT(*) FROM audit_events WHERE action IN ('registration.enable','registration.disable')").Scan(&audits); err != nil || audits != 2 {
		t.Fatalf("toggles must be audited: %d %v", audits, err)
	}
}
