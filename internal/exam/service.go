package exam

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"ocbt/internal/schooltime"
)

type Service struct {
	db  *sql.DB
	now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{db: db, now: time.Now} }

// DB exposes the underlying handle for importers and control wiring.
func (s *Service) DB() *sql.DB { return s.db }

// SchoolLocation returns the school's configured timezone location.
func (s *Service) SchoolLocation(ctx context.Context) (*time.Location, error) {
	_ = ctx
	return schooltime.LoadTimezone(s.db)
}

func validateActiveReligion(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, name string) error {
	name = clean(name)
	if name == "" {
		return nil
	}
	var count int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM religion_masters WHERE name=? AND active=1", name).Scan(&count); err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("filter agama tidak valid atau sudah diarsipkan")
	}
	return nil
}

func clean(v string) string { return strings.TrimSpace(v) }

func archivedTargetName(name string, active bool) string {
	if active {
		return name
	}
	return name + " (diarsipkan)"
}

type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func ensureActorRole(ctx context.Context, q queryRower, actorID int64, claimedRole string, allowed ...string) error {
	var actualRole string
	if err := q.QueryRowContext(ctx, "SELECT role FROM users WHERE id=? AND active=1", actorID).Scan(&actualRole); err != nil || actualRole != claimedRole {
		return fmt.Errorf("akun atau peran petugas tidak valid")
	}
	for _, role := range allowed {
		if actualRole == role {
			return nil
		}
	}
	return fmt.Errorf("peran tidak diizinkan melakukan tindakan ini")
}

func countEligibleParticipants(ctx context.Context, q queryRower, examID int64) (int, error) {
	var count int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM students s JOIN users u ON u.id=s.user_id
		WHERE u.active=1
		AND EXISTS(SELECT 1 FROM exam_classes ec WHERE ec.exam_id=? AND ec.class_id=s.class_id)
		AND (NOT EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=?) OR EXISTS(SELECT 1 FROM exam_rooms er WHERE er.exam_id=? AND er.room_id=s.room_id))
		AND (NOT EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=?) OR EXISTS(SELECT 1 FROM exam_school_sessions es WHERE es.exam_id=? AND es.school_session_id=s.school_session_id))
		AND EXISTS(SELECT 1 FROM exams e WHERE e.id=? AND (e.religion_filter='' OR e.religion_filter=s.religion))`, examID, examID, examID, examID, examID, examID).Scan(&count)
	return count, err
}
