package control

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"ocbt/internal/academic"
	"ocbt/internal/identity"
	"ocbt/internal/lms"
)

// guardSpec describes the role gate each wrapper in PublicHandler enforces.
type guardSpec struct {
	allowed map[string]bool
	message string // exact middleware denial message
}

var guards = map[string]guardSpec{
	"admin":               {map[string]bool{"admin": true}, "akses hanya untuk admin"},
	"examUser":            {map[string]bool{"admin": true, "teacher": true}, "akses hanya untuk admin atau guru"},
	"commitImportPreview": {map[string]bool{"admin": true, "teacher": true}, "akses hanya untuk admin atau guru"},
	"examStaffUser":       {map[string]bool{"admin": true, "teacher": true, "proctor": true}, "akses hanya untuk admin, guru, atau proktor"},
	"studentUser":         {map[string]bool{"student": true}, "akses hanya untuk siswa"},
	"proctorUser":         {map[string]bool{"admin": true, "proctor": true, "supervisor": true}, "akses hanya untuk petugas ujian"},
	"appUser":             {map[string]bool{"admin": true, "teacher": true, "proctor": true, "supervisor": true, "student": true}, ""},
}

// Routes in PublicHandler that intentionally have no role wrapper. Adding a new
// unguarded route must be a conscious decision: extend this list.
var unguardedRoutes = map[string]string{
	"GET /api/meta":               "public",
	"GET /api/public/school-logo": "public",
	"GET /healthz":                "public",
	"POST /api/connectivity":      "public probe",
	"POST /api/auth/login":        "public login (rate limited)",
	"GET /api/auth/me":            "checks session itself",
	"POST /api/auth/logout":       "checks session itself",
	"PUT /api/auth/password":      "checks session itself",
	"POST /api/register":          "public registration request",
	"GET /api/banners":            "public banners",
}

type route struct{ method, path, guard string }

var routeLineRe = regexp.MustCompile(`mux\.HandleFunc\("([A-Z]+) (/[^"]*)",\s*([A-Za-z]+)`)

func parsePublicRoutes(t *testing.T) (guarded []route, unguarded []string) {
	t.Helper()
	files, err := filepath.Glob("routes_*.go")
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sb.Write(src)
	}
	text := sb.String()
	if text == "" {
		t.Fatal("no routes_*.go files found")
	}
	for _, m := range routeLineRe.FindAllStringSubmatch(text, -1) {
		if _, ok := guards[m[3]]; ok {
			guarded = append(guarded, route{m[1], m[2], m[3]})
			continue
		}
		unguarded = append(unguarded, m[1]+" "+m[2])
	}
	return guarded, unguarded
}

func TestPublicRoutesAreEitherGuardedOrExplicitlyAllowListed(t *testing.T) {
	guarded, unguarded := parsePublicRoutes(t)
	if len(guarded) < 100 {
		t.Fatalf("route parser found only %d guarded routes; regex out of date?", len(guarded))
	}
	seen := map[string]bool{}
	for _, key := range unguarded {
		seen[key] = true
		if _, ok := unguardedRoutes[key]; !ok {
			t.Errorf("route %q has no role wrapper and is not in the unguarded allow-list", key)
		}
	}
	var missing []string
	for key := range unguardedRoutes {
		if !seen[key] {
			missing = append(missing, key)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("allow-list entries no longer registered: %v", missing)
	}
	// A wrapper that is declared but never used means the parser or the matrix is stale.
	used := map[string]int{}
	for _, r := range guarded {
		used[r.guard]++
	}
	for name := range guards {
		if used[name] == 0 {
			t.Errorf("guard %q is not used by any route", name)
		}
	}
}

func TestRoleMatrixAcrossAllGuardedRoutes(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	if err := s.Identity.Setup(ctx, identity.SetupInput{SchoolName: "SMA Matriks", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	passwords := map[string]string{"admin": "password-kuat-123"}
	for _, role := range []string{"teacher", "proctor", "supervisor"} {
		passwords[role] = "password-" + role
		if _, err := s.Identity.CreateStaff(ctx, 1, identity.AccountInput{Username: role, DisplayName: role, Role: role, Password: passwords[role]}); err != nil {
			t.Fatal(err)
		}
	}
	class, err := s.Academic.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-A", Name: "Kelas X A"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Academic.CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "001", Username: "student", DisplayName: "Siswa", Password: "password-student", ClassID: &class.ID}); err != nil {
		t.Fatal(err)
	}
	passwords["student"] = "password-student"
	lmsSvc := lms.New(s.Exams.DB(), t.TempDir())
	public := PublicHandler(s.Manager, s.Identity, s.Academic, s.Exams, s.Dashboard, s.Attempts, s.Announcements, s.Assets, PublicConfig{Media: s.Media, Print: s.Print, LMS: lmsSvc})

	sessions := map[string]identity.Session{}
	for role, pw := range passwords {
		session, loginErr := s.Identity.Login(ctx, role, pw)
		if loginErr != nil {
			t.Fatal(loginErr)
		}
		sessions[role] = session
	}
	guarded, _ := parsePublicRoutes(t)
	placeholder := regexp.MustCompile(`\{[^}]+\}`)
	// Some admin routes (e.g. deactivating student 1) legitimately revoke other
	// sessions during the sweep, so refresh a role's session when it dies.
	session := func(role string) (identity.Session, bool) {
		cur, ok := sessions[role]
		if !ok {
			return identity.Session{}, false
		}
		if _, authErr := s.Identity.Authenticate(ctx, cur.Token); authErr == nil {
			return cur, true
		}
		if _, execErr := s.Exams.DB().Exec("UPDATE users SET active=1 WHERE username=?", role); execErr != nil {
			t.Fatal(execErr)
		}
		fresh, loginErr := s.Identity.Login(ctx, role, passwords[role])
		if loginErr != nil {
			t.Fatalf("re-login %s: %v", role, loginErr)
		}
		sessions[role] = fresh
		return fresh, true
	}
	do := func(r route, role string) *httptest.ResponseRecorder {
		path := placeholder.ReplaceAllString(r.path, "1")
		var body *strings.Reader
		if r.method == http.MethodGet || r.method == http.MethodDelete {
			body = strings.NewReader("")
		} else {
			body = strings.NewReader("{}")
		}
		req := httptest.NewRequest(r.method, "http://127.0.0.1:8080"+path, body)
		if cur, ok := session(role); ok {
			req.AddCookie(&http.Cookie{Name: "ocbt_session", Value: cur.Token})
			req.Header.Set("X-CSRF-Token", cur.CSRF)
		}
		w := httptest.NewRecorder()
		public.ServeHTTP(w, req)
		return w
	}
	roles := []string{"admin", "teacher", "proctor", "supervisor", "student"}
	for _, r := range guarded {
		spec := guards[r.guard]
		name := r.method + " " + r.path
		if w := do(r, ""); w.Code != http.StatusUnauthorized {
			t.Errorf("%s anonymous got %d, want 401", name, w.Code)
		}
		for _, role := range roles {
			w := do(r, role)
			body := w.Body.String()
			if spec.allowed[role] {
				if w.Code == http.StatusUnauthorized {
					t.Errorf("%s as %s got 401", name, role)
				}
				if spec.message != "" && strings.Contains(body, spec.message) {
					t.Errorf("%s as %s was denied by its role guard: %s", name, role, body)
				}
				if strings.Contains(body, "token keamanan tidak valid") {
					t.Errorf("%s as %s failed CSRF with a valid token", name, role)
				}
				if w.Code >= 500 {
					t.Errorf("%s as %s returned %d: %s", name, role, w.Code, body)
				}
				continue
			}
			if w.Code != http.StatusForbidden || !strings.Contains(body, spec.message) {
				t.Errorf("%s as %s got %d %q, want 403 %q", name, role, w.Code, strings.TrimSpace(body), spec.message)
			}
		}
	}
}

func TestMutatingRoutesRejectMissingCSRF(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	if err := s.Identity.Setup(ctx, identity.SetupInput{SchoolName: "SMA CSRF", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	public := PublicHandler(s.Manager, s.Identity, s.Academic, s.Exams, s.Dashboard, s.Attempts, s.Announcements, s.Assets, PublicConfig{Media: s.Media, Print: s.Print, LMS: lms.New(s.Exams.DB(), t.TempDir())})
	session, err := s.Identity.Login(ctx, "admin", "password-kuat-123")
	if err != nil {
		t.Fatal(err)
	}
	guarded, _ := parsePublicRoutes(t)
	placeholder := regexp.MustCompile(`\{[^}]+\}`)
	checked := 0
	for _, r := range guarded {
		if r.method == http.MethodGet {
			continue
		}
		path := placeholder.ReplaceAllString(r.path, "1")
		req := httptest.NewRequest(r.method, "http://127.0.0.1:8080"+path, strings.NewReader("{}"))
		req.AddCookie(&http.Cookie{Name: "ocbt_session", Value: session.Token})
		w := httptest.NewRecorder()
		public.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s %s without CSRF header got %d, want 403", r.method, r.path, w.Code)
		}
		checked++
	}
	if checked < 50 {
		t.Fatalf("only %d mutating routes checked", checked)
	}
}
