package schooltime

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

const DefaultTimezone = "Asia/Jakarta"

// LoadTimezone reads organizations.timezone for the single-school row.
func LoadTimezone(db *sql.DB) (*time.Location, error) {
	var name string
	err := db.QueryRow("SELECT timezone FROM organizations WHERE id=1").Scan(&name)
	if err == sql.ErrNoRows {
		loc, loadErr := time.LoadLocation(DefaultTimezone)
		if loadErr != nil {
			return time.UTC, nil
		}
		return loc, nil
	}
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = DefaultTimezone
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("zona waktu sekolah tidak valid: %s", name)
	}
	return loc, nil
}

// ParseSchoolLocal parses a wall-clock value in the school timezone.
// Accepts RFC3339/RFC3339Nano (honors embedded zone) or "2006-01-02 15:04[:05]" / "2006-01-02T15:04[:05]".
func ParseSchoolLocal(tz *time.Location, wall string) (time.Time, error) {
	wall = strings.TrimSpace(wall)
	if wall == "" {
		return time.Time{}, fmt.Errorf("waktu tidak boleh kosong")
	}
	if tz == nil {
		tz = time.UTC
	}
	if t, err := time.Parse(time.RFC3339Nano, wall); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339, wall); err == nil {
		return t, nil
	}
	layouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02T15:04",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, wall, tz); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("format waktu tidak valid")
}

// FormatSchool formats t in the school timezone using RFC3339.
func FormatSchool(tz *time.Location, t time.Time) string {
	if tz == nil {
		tz = time.UTC
	}
	return t.In(tz).Format(time.RFC3339)
}

// FormatSchoolNano formats t in the school timezone using RFC3339Nano.
func FormatSchoolNano(tz *time.Location, t time.Time) string {
	if tz == nil {
		tz = time.UTC
	}
	return t.In(tz).Format(time.RFC3339Nano)
}

// InWindow reports whether now is within [start, end) in absolute time (typically UTC-stored instants).
func InWindow(now, start, end time.Time) bool {
	now = now.UTC()
	start = start.UTC()
	end = end.UTC()
	return !now.Before(start) && now.Before(end)
}
