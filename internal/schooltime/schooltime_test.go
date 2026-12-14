package schooltime

import (
	"testing"
	"time"

	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func TestParseSchoolLocalJakartaWindow(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	start, err := ParseSchoolLocal(loc, "2026-06-01 07:00")
	if err != nil {
		t.Fatal(err)
	}
	end, err := ParseSchoolLocal(loc, "2026-06-01 09:00")
	if err != nil {
		t.Fatal(err)
	}
	if start.UTC().Hour() != 0 || start.UTC().Minute() != 0 {
		t.Fatalf("expected 00:00 UTC for 07:00 WIB, got %s", start.UTC())
	}
	if end.UTC().Hour() != 2 {
		t.Fatalf("expected 02:00 UTC for 09:00 WIB, got %s", end.UTC())
	}
	inside := time.Date(2026, 6, 1, 0, 30, 0, 0, time.UTC)
	outside := time.Date(2026, 6, 1, 2, 0, 0, 0, time.UTC)
	if !InWindow(inside, start, end) {
		t.Fatal("07:30 WIB should be inside window")
	}
	if InWindow(outside, start, end) {
		t.Fatal("09:00 WIB / exclusive end should be outside window")
	}
}

func TestLoadTimezoneFromOrganization(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ids := identity.New(store.DB)
	if err = ids.Setup(t.Context(), identity.SetupInput{
		SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123",
	}); err != nil {
		t.Fatal(err)
	}
	loc, err := LoadTimezone(store.DB)
	if err != nil {
		t.Fatal(err)
	}
	if loc.String() != "Asia/Jakarta" {
		t.Fatalf("got %s", loc)
	}
}
