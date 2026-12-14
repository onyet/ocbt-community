// Capacity smoke for Wave A exam-day readiness.
//
// Usage:
//
//	go run ./scripts/capacity_bench.go
//	go run ./scripts/capacity_bench.go -students 50 -saves 20
//
// Measures concurrent attempt heartbeats and answer saves against a temporary
// SQLite store (MaxOpenConns=1). Results are observational; they do not certify
// a 300-user production claim.
//
//go:build ignore

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"ocbt/internal/academic"
	"ocbt/internal/attempt"
	examdomain "ocbt/internal/exam"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func main() {
	studentsN := flag.Int("students", 25, "number of concurrent student workers")
	savesN := flag.Int("saves", 10, "answer saves per student")
	flag.Parse()

	dir, err := os.MkdirTemp("", "ocbt-capacity-*")
	if err != nil {
		fatal(err)
	}
	defer os.RemoveAll(dir)

	store, err := storage.Open(dir)
	if err != nil {
		fatal(err)
	}
	defer store.DB.Close()

	ctx := context.Background()
	ids := identity.New(store.DB)
	if err = ids.Setup(ctx, identity.SetupInput{
		SchoolName: "SMA Capacity", Timezone: "Asia/Jakarta",
		AdminName: "Admin", Username: "admin", Password: "password-kuat-123",
	}); err != nil {
		fatal(err)
	}
	masters := academic.New(store.DB)
	class, err := masters.CreateMaster(ctx, 1, "class", academic.MasterInput{Code: "X-01", Name: "Kelas X"})
	if err != nil {
		fatal(err)
	}
	exams := examdomain.New(store.DB)
	bank, err := exams.CreateBank(ctx, 1, examdomain.BankInput{Code: "BANK-CAP", Title: "Bank Capacity"})
	if err != nil {
		fatal(err)
	}
	if err = exams.AddQuestion(ctx, 1, "admin", bank.ID, examdomain.QuestionInput{
		Kind: "multiple-choice", Prompt: "Satu tambah satu?", Weight: 1,
		Options: []examdomain.OptionInput{{Label: "A", Content: "2", Correct: true}, {Label: "B", Content: "3"}, {Label: "C", Content: "4"}},
	}); err != nil {
		fatal(err)
	}
	now := time.Now().UTC()
	exam, err := exams.CreateExam(ctx, 1, examdomain.ExamInput{
		Code: "CAP-01", Title: "Ujian Capacity", BankID: bank.ID, DurationMinutes: 120,
		StartsAt: now.Add(-time.Minute), EndsAt: now.Add(2 * time.Hour), ClassIDs: []int64{class.ID},
	})
	if err != nil {
		fatal(err)
	}
	if err = exams.Publish(ctx, 1, exam.ID); err != nil {
		fatal(err)
	}

	service := attempt.New(store.DB)

	type worker struct {
		userID    int64
		attemptID int64
		clientID  string
	}
	workers := make([]worker, 0, *studentsN)
	for i := 0; i < *studentsN; i++ {
		st, err := masters.CreateStudent(ctx, 1, academic.StudentInput{
			StudentNumber: fmt.Sprintf("%05d", i+1),
			Username:      fmt.Sprintf("cap%05d", i+1),
			DisplayName:   fmt.Sprintf("Peserta %d", i+1),
			Password:      "password-siswa",
			ClassID:       &class.ID,
		})
		if err != nil {
			fatal(err)
		}
		client := fmt.Sprintf("client-%d", i+1)
		started, err := service.StartForClient(ctx, st.UserID, exam.ID, "", client)
		if err != nil {
			fatal(err)
		}
		workers = append(workers, worker{userID: st.UserID, attemptID: started.ID, clientID: client})
	}

	var (
		saveOK, saveErr, beatOK, beatErr atomic.Int64
		latencies                        []time.Duration
		latMu                            sync.Mutex
	)

	start := time.Now()
	var wg sync.WaitGroup
	for _, w := range workers {
		wg.Add(1)
		go func(w worker) {
			defer wg.Done()
			for i := 0; i < *savesN; i++ {
				if err := service.Heartbeat(ctx, w.userID, w.attemptID, w.clientID); err != nil {
					beatErr.Add(1)
				} else {
					beatOK.Add(1)
				}
				t0 := time.Now()
				_, err := service.SaveAnswerForClient(ctx, w.userID, w.attemptID, attempt.AnswerInput{
					QuestionID:     1,
					Answer:         "A",
					Revision:       i + 1,
					IdempotencyKey: fmt.Sprintf("%d-%d", w.attemptID, i+1),
				}, w.clientID)
				elapsed := time.Since(t0)
				latMu.Lock()
				latencies = append(latencies, elapsed)
				latMu.Unlock()
				if err != nil {
					saveErr.Add(1)
				} else {
					saveOK.Add(1)
				}
			}
		}(w)
	}
	wg.Wait()
	total := time.Since(start)

	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p50 := percentile(latencies, 50)
	p95 := percentile(latencies, 95)
	p99 := percentile(latencies, 99)

	fmt.Printf("OCBT capacity smoke\n")
	fmt.Printf("  students=%d saves/student=%d schema=%d\n", *studentsN, *savesN, storage.CurrentSchema)
	fmt.Printf("  wall=%s save_ok=%d save_err=%d heartbeat_ok=%d heartbeat_err=%d\n",
		total.Round(time.Millisecond), saveOK.Load(), saveErr.Load(), beatOK.Load(), beatErr.Load())
	fmt.Printf("  save latency p50=%s p95=%s p99=%s\n", p50, p95, p99)
	fmt.Printf("  note: SQLite MaxOpenConns=1 serializes writers; interpret numbers on this host only.\n")
	if saveErr.Load() > 0 || beatErr.Load() > 0 {
		os.Exit(1)
	}
}

func percentile(values []time.Duration, p int) time.Duration {
	if len(values) == 0 {
		return 0
	}
	idx := (p * (len(values) - 1)) / 100
	return values[idx].Round(time.Millisecond)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "capacity_bench:", err)
	os.Exit(1)
}
