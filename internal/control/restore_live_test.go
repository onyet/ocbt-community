package control

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ocbt/internal/identity"
)

func controlCall(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://127.0.0.1:8090"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestControlRestoreReloadsLiveAndGuardsActiveAttempts(t *testing.T) {
	s, h := setup(t)
	ctx := t.Context()
	if err := s.Identity.Setup(ctx, identity.SetupInput{SchoolName: "SMA Awal", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	db := s.Manager.StoreDB()
	w := controlCall(t, h, "POST", "/api/backup", "")
	if w.Code != 201 {
		t.Fatalf("backup: %d %s", w.Code, w.Body)
	}
	var backup struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &backup); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE organizations SET name='SMA Diubah' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	// A student is mid-exam: the restore must be refused until explicitly confirmed.
	now := time.Now().UTC().Format(time.RFC3339Nano)
	deadline := time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
	if _, err := db.Exec("PRAGMA foreign_keys=OFF"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO exam_attempts(exam_id,user_id,attempt_no,status,snapshot_json,started_at,deadline_at,created_at,updated_at) VALUES(1,1,1,'active','{}',?,?,?,?)`, now, deadline, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		t.Fatal(err)
	}
	body := `{"name":"` + backup.Name + `"}`
	w = controlCall(t, h, "POST", "/api/restore", body)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"active-attempts"`) {
		t.Fatalf("restore with an active attempt: %d %s", w.Code, w.Body)
	}
	var name string
	if err := db.QueryRow("SELECT name FROM organizations WHERE id=1").Scan(&name); err != nil || name != "SMA Diubah" {
		t.Fatalf("a refused restore must not touch data: %q %v", name, err)
	}
	w = controlCall(t, h, "POST", "/api/restore", `{"name":"`+backup.Name+`","allowActive":true}`)
	if w.Code != 200 {
		t.Fatalf("confirmed restore: %d %s", w.Code, w.Body)
	}
	var result struct {
		Reloaded     bool `json:"reloaded"`
		NeedsRestart bool `json:"needsRestart"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || !result.Reloaded || result.NeedsRestart {
		t.Fatalf("result=%+v err=%v body=%s", result, err, w.Body)
	}
	if err := db.QueryRow("SELECT name FROM organizations WHERE id=1").Scan(&name); err != nil || name != "SMA Awal" {
		t.Fatalf("restored data not visible through the same handle: %q %v", name, err)
	}
	// The app keeps working: login against the restored database.
	if _, err := s.Identity.Login(ctx, "admin", "password-kuat-123"); err != nil {
		t.Fatalf("login after live restore: %v", err)
	}
	// And the application server can be started again.
	if w = controlCall(t, h, "PUT", "/api/config", `{"host":"127.0.0.1","port":18555}`); w.Code != 200 {
		t.Fatalf("config after restore: %d %s", w.Code, w.Body)
	}
	if w = controlCall(t, h, "POST", "/api/server/start", ""); w.Code != 200 {
		t.Fatalf("start after restore: %d %s", w.Code, w.Body)
	}
}
