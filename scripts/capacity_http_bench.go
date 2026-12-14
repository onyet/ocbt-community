// HTTP capacity smoke against a running OCBT app server.
//
// Measures concurrent login → schedules (and optional heartbeat/save when
// -attempt-id is set) against -base URL. Supports staged runs via -stages.
//
//	go run ./scripts/capacity_http_bench.go -base http://127.0.0.1:8080 -students 25
//	go run ./scripts/capacity_http_bench.go -base http://127.0.0.1:8080 -stages 25,50,100
//	go run ./scripts/capacity_http_bench.go -base URL -students 25 -attempt-id 1 -client-id e2e-client
//
//go:build ignore

package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	base := flag.String("base", "http://127.0.0.1:8080", "application base URL")
	user := flag.String("user", "admin", "username for login storm")
	pass := flag.String("pass", "password-kuat-123", "password")
	n := flag.Int("students", 25, "concurrent workers when -stages empty")
	stagesFlag := flag.String("stages", "", "comma stages e.g. 25,50,100 (overrides -students)")
	attemptID := flag.Int64("attempt-id", 0, "optional active attempt for heartbeat/save path")
	clientID := flag.String("client-id", "capacity-bench", "clientId for heartbeat/save when -attempt-id set")
	questionID := flag.Int64("question-id", 0, "question id for answer save (required with -attempt-id for save step)")
	spread := flag.Duration("spread", 0, "spread worker start over this duration (0 = simultaneous burst, e.g. 5s mimics staggered arrival)")
	flag.Parse()
	startSpread = *spread

	stages := []int{}
	if strings.TrimSpace(*stagesFlag) != "" {
		for _, part := range strings.Split(*stagesFlag, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			v, err := strconv.Atoi(part)
			if err != nil || v < 1 {
				fatal(fmt.Errorf("stage tidak valid: %s", part))
			}
			stages = append(stages, v)
		}
	} else {
		stages = []int{*n}
	}

	fmt.Printf("OCBT HTTP capacity smoke\n")
	fmt.Printf("  base=%s stages=%v attempt=%d\n", *base, stages, *attemptID)
	anyErr := false
	for _, workers := range stages {
		okN, errN, loginP95, pathP95, wall := runStage(*base, *user, *pass, workers, *attemptID, *clientID, *questionID)
		fmt.Printf("  stage workers=%d wall=%s ok=%d err=%d login_p95=%s path_p95=%s\n",
			workers, wall.Round(time.Millisecond), okN, errN, loginP95.Round(time.Millisecond), pathP95.Round(time.Millisecond))
		if errN > 0 {
			anyErr = true
			reasonMu.Lock()
			for k, v := range reasons {
				fmt.Printf("    error x%d: %s\n", v, k)
			}
			reasonMu.Unlock()
		}
	}
	fmt.Printf("  note: observational only; copy lines above into school capacity log. Not a 300-user certification.\n")
	if anyErr {
		os.Exit(1)
	}
}

var startSpread time.Duration

var portPattern = regexp.MustCompile(`:\d+`)

var (
	reasonMu sync.Mutex
	reasons  = map[string]int{}
)

func noteReason(step string, status int, err error) {
	key := fmt.Sprintf("%s status=%d", step, status)
	if err != nil {
		msg := portPattern.ReplaceAllString(err.Error(), ":PORT")
		if i := strings.LastIndex(msg, ": "); i >= 0 {
			msg = msg[i+2:]
		}
		key = step + " err=" + msg
	}
	reasonMu.Lock()
	reasons[key]++
	reasonMu.Unlock()
}

func runStage(base, user, pass string, n int, attemptID int64, clientID string, questionID int64) (okN, errN int64, loginP95, pathP95, wall time.Duration) {
	reasonMu.Lock()
	reasons = map[string]int{}
	reasonMu.Unlock()
	var okA, errA atomic.Int64
	var loginLats, pathLats []time.Duration
	var mu sync.Mutex
	start := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if startSpread > 0 {
				time.Sleep(startSpread * time.Duration(i) / time.Duration(n))
			}
			jar, _ := cookiejar.New(nil)
			client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
			t0 := time.Now()
			body, _ := json.Marshal(map[string]string{"username": user, "password": pass})
			resp, err := client.Post(base+"/api/auth/login", "application/json", bytes.NewReader(body))
			loginElapsed := time.Since(t0)
			mu.Lock()
			loginLats = append(loginLats, loginElapsed)
			mu.Unlock()
			if err != nil {
				noteReason("login", 0, err)
				errA.Add(1)
				return
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode >= 300 {
				noteReason("login", resp.StatusCode, nil)
				errA.Add(1)
				return
			}
			pathStart := time.Now()
			r2, err := client.Get(base + "/api/schedules")
			if err != nil {
				noteReason("schedules", 0, err)
				errA.Add(1)
				return
			}
			io.Copy(io.Discard, r2.Body)
			r2.Body.Close()
			if r2.StatusCode >= 300 {
				noteReason("schedules", r2.StatusCode, nil)
				errA.Add(1)
				return
			}
			if attemptID > 0 {
				hb, _ := json.Marshal(map[string]string{"clientId": clientID})
				r3, err := client.Post(fmt.Sprintf("%s/api/student/attempts/%d/heartbeat", base, attemptID), "application/json", bytes.NewReader(hb))
				if err != nil {
					errA.Add(1)
					return
				}
				io.Copy(io.Discard, r3.Body)
				r3.Body.Close()
				if r3.StatusCode >= 300 {
					errA.Add(1)
					return
				}
				if questionID > 0 {
					csrf := cookieValue(jar, base, "ocbt_csrf")
					ans, _ := json.Marshal(map[string]any{
						"questionId": questionID, "answer": "A", "revision": 1,
						"idempotencyKey": fmt.Sprintf("cap-%d-%d", attemptID, time.Now().UnixNano()),
						"clientId":       clientID,
					})
					req, _ := http.NewRequest(http.MethodPut, fmt.Sprintf("%s/api/student/attempts/%d/answers", base, attemptID), bytes.NewReader(ans))
					req.Header.Set("Content-Type", "application/json")
					if csrf != "" {
						req.Header.Set("X-CSRF-Token", csrf)
					}
					r4, err := client.Do(req)
					if err != nil {
						errA.Add(1)
						return
					}
					io.Copy(io.Discard, r4.Body)
					r4.Body.Close()
					if r4.StatusCode >= 300 {
						errA.Add(1)
						return
					}
				}
			}
			mu.Lock()
			pathLats = append(pathLats, time.Since(pathStart))
			mu.Unlock()
			okA.Add(1)
		}(i)
	}
	wg.Wait()
	return okA.Load(), errA.Load(), pct(loginLats, 95), pct(pathLats, 95), time.Since(start)
}

func cookieValue(jar http.CookieJar, base, name string) string {
	u, err := http.NewRequest(http.MethodGet, base, nil)
	if err != nil {
		return ""
	}
	for _, c := range jar.Cookies(u.URL) {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

func pct(v []time.Duration, p int) time.Duration {
	if len(v) == 0 {
		return 0
	}
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	return v[(p*(len(v)-1))/100]
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
