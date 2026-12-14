package attempt

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Service struct {
	db  *sql.DB
	now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{db: db, now: time.Now} }

// ErrClientLeaseConflict is returned when single-session lock rejects this client.
// Callers should use errors.Is; do not match Indonesian message text.
var ErrClientLeaseConflict = errors.New("sesi ujian sedang aktif di perangkat lain")

// leaseStampLayout formats lease timestamps with fixed 9-digit fractional seconds so
// SQLite TEXT comparisons (last_activity_at < ?) stay chronological. Prefer
// time.RFC3339Nano when parsing, which accepts both fixed-width and truncated forms.
const leaseStampLayout = "2006-01-02T15:04:05.000000000Z07:00"

func formatLeaseStamp(t time.Time) string {
	return t.UTC().Format(leaseStampLayout)
}

func parseLeaseStamp(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, fmt.Errorf("waktu aktivitas kosong")
	}
	// RFC3339Nano (.999999999) accepts 1–9 fractional digits; fixed-width lease
	// stamps written with leaseStampLayout also parse here.
	return time.Parse(time.RFC3339Nano, raw)
}

type roleQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func requireActorRole(ctx context.Context, q roleQueryer, actorID int64, claimedRole string, allowed ...string) error {
	var actualRole string
	if err := q.QueryRowContext(ctx, "SELECT role FROM users WHERE id=? AND active=1", actorID).Scan(&actualRole); err != nil || actualRole != claimedRole {
		return fmt.Errorf("akun atau peran petugas tidak valid")
	}
	for _, role := range allowed {
		if actualRole == role {
			return nil
		}
	}
	return fmt.Errorf("peran tidak diizinkan melihat data ini")
}
