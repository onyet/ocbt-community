package control

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	examdomain "ocbt/internal/exam"
	"ocbt/internal/identity"
)

func TestCommitImportRoutesShareOwnershipAndValidation(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	if err := s.Identity.Setup(ctx, identity.SetupInput{SchoolName: "SMA Impor", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	owner, _ := s.Identity.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru1", DisplayName: "Guru 1", Role: "teacher", Password: "password-guru-1"})
	if _, err := s.Identity.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru2", DisplayName: "Guru 2", Role: "teacher", Password: "password-guru-2"}); err != nil {
		t.Fatal(err)
	}
	bank, err := s.Exams.CreateBank(ctx, 1, examdomain.BankInput{Code: "HTTP-IMP", Title: "Bank Impor", OwnerUserID: owner.ID})
	if err != nil {
		t.Fatal(err)
	}
	public := PublicHandler(s.Manager, s.Identity, s.Academic, s.Exams, s.Dashboard, s.Attempts, s.Announcements, s.Assets, PublicConfig{Media: s.Media, Print: s.Print})
	login := func(user, pw string) identity.Session {
		session, e := s.Identity.Login(ctx, user, pw)
		if e != nil {
			t.Fatal(e)
		}
		return session
	}
	t1, t2 := login("guru1", "password-guru-1"), login("guru2", "password-guru-2")
	good := `[{"kind":"multiple-choice","prompt":"Satu tambah satu?","weight":1,"options":[{"label":"A","content":"2","correct":true},{"label":"B","content":"3"},{"label":"C","content":"4"}]}]`
	tampered := `[{"kind":"multiple-choice","prompt":"Satu tambah satu?","weight":1,"options":[{"label":"A","content":"2","correct":true},{"label":"B","content":"3","correct":true},{"label":"C","content":"4"}]}]`
	for _, format := range []string{"import/commit", "import/candy/commit", "import/excel/commit", "import/docx/commit"} {
		path := fmt.Sprintf("/api/banks/%d/%s", bank.ID, format)
		if w := appRequestWithCSRF(public, http.MethodPost, path, t1.Token, t1.CSRF, good); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"imported":1`) {
			t.Fatalf("%s owner got %d %s", format, w.Code, w.Body)
		}
		if w := appRequestWithCSRF(public, http.MethodPost, path, t2.Token, t2.CSRF, good); w.Code != http.StatusForbidden {
			t.Fatalf("%s other teacher got %d %s", format, w.Code, w.Body)
		}
		if w := appRequestWithCSRF(public, http.MethodPost, path, t1.Token, t1.CSRF, tampered); w.Code == http.StatusOK {
			t.Fatalf("%s accepted a row with two answer keys", format)
		}
		if w := appRequestWithCSRF(public, http.MethodPost, path, t1.Token, t1.CSRF, "bukan json"); w.Code != http.StatusBadRequest {
			t.Fatalf("%s malformed body got %d", format, w.Code)
		}
	}
	if w := appRequestWithCSRF(public, http.MethodPost, "/api/banks/abc/import/commit", t1.Token, t1.CSRF, good); w.Code != http.StatusBadRequest {
		t.Fatalf("bad bank id got %d", w.Code)
	}
	var n int
	_ = s.Exams.DB().QueryRow("SELECT COUNT(*) FROM questions WHERE bank_id=?", bank.ID).Scan(&n)
	if n != 4 {
		t.Fatalf("questions=%d want 4 (one per accepted commit)", n)
	}
}
