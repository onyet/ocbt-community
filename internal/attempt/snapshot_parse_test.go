package attempt

import "testing"

func TestParseAttemptSnapshotQuestions(t *testing.T) {
	qs, err := parseAttemptSnapshotQuestions(`[{"id":1,"kind":"essay","prompt":"A","weight":1,"position":1}]`)
	if err != nil || len(qs) != 1 || qs[0].ID != 1 {
		t.Fatalf("valid array: %+v err=%v", qs, err)
	}
	qs, err = parseAttemptSnapshotQuestions(`{"legacy":true}`)
	if err != nil || len(qs) != 0 {
		t.Fatalf("migrator placeholder should be empty list: %+v err=%v", qs, err)
	}
	qs, err = parseAttemptSnapshotQuestions("")
	if err != nil || len(qs) != 0 {
		t.Fatalf("empty: %+v err=%v", qs, err)
	}
	if _, err = parseAttemptSnapshotQuestions(`{not-json`); err == nil {
		t.Fatal("corrupt snapshot must fail")
	}
	if _, err = parseAttemptSnapshotQuestions(`{"unexpected":1}`); err == nil {
		t.Fatal("non-array non-legacy object must fail")
	}
}
