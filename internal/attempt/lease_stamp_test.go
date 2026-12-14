package attempt

import (
	"testing"
	"time"
)

func TestParseLeaseStampAcceptsFixedAndTruncated(t *testing.T) {
	fixed := formatLeaseStamp(time.Date(2026, 12, 2, 13, 14, 15, 123456789, time.UTC))
	got, err := parseLeaseStamp(fixed)
	if err != nil || got.Nanosecond() != 123456789 {
		t.Fatalf("fixed lease stamp: %q -> %v err=%v", fixed, got, err)
	}
	// RFC3339Nano may omit trailing zeros; presence/online must still parse.
	truncated := "2026-12-02T13:14:15.601313Z"
	if _, err = parseLeaseStamp(truncated); err != nil {
		t.Fatalf("truncated stamp should parse: %v", err)
	}
	if _, err = parseLeaseStamp("2026-12-02T13:14:15Z"); err != nil {
		t.Fatalf("whole-second stamp should parse: %v", err)
	}
}
