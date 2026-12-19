package web

import (
	"io"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestReserveLetsOnlyTheLimitThroughAtOnce(t *testing.T) {
	limiter := newLoginLimiter()
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for range 50 {
		wg.Go(func() {
			if _, ok := limiter.reserve("192.0.2.1"); ok {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if allowed != maxFailures {
		t.Errorf("%d attempts allowed at once, want %d", allowed, maxFailures)
	}
}

func TestRightPasswordsAreNotCounted(t *testing.T) {
	limiter := newLoginLimiter()
	for i := range 2 * maxFailures {
		attempt, ok := limiter.reserve("192.0.2.1")
		if !ok {
			t.Fatalf("attempt %d refused, though every earlier one was forgiven", i+1)
		}
		limiter.forgive("192.0.2.1", attempt)
	}
	if _, kept := limiter.attempts["192.0.2.1"]; kept {
		t.Error("a forgiven address should be forgotten")
	}
}

func TestOldAttemptsAreForgotten(t *testing.T) {
	limiter := newLoginLimiter()
	limiter.attempts["192.0.2.1"] = []time.Time{time.Now().Add(-2 * time.Minute)}
	if _, ok := limiter.reserve("192.0.2.2"); !ok {
		t.Fatal("another address should be allowed")
	}
	if got := limiter.recent("192.0.2.1", time.Now()); got != nil {
		t.Errorf("recent = %v, want none after a minute", got)
	}
}

// TestSlowLoginsAreLimitedTogether sends many wrong logins whose bodies
// arrive only after all of them have started, as in the attack of
// 2026-12-19: at most maxFailures may reach the password check.
func TestSlowLoginsAreLimitedTogether(t *testing.T) {
	app := newTestApp(t)
	bodies, statuses := app.startSlowLogins(t, 20)
	time.Sleep(500 * time.Millisecond) // every request is now waiting for its body
	for _, body := range bodies {
		_, _ = io.WriteString(body, "password=fout")
		_ = body.Close()
	}
	checked := 0
	for range bodies {
		if <-statuses == http.StatusUnauthorized {
			checked++
		}
	}
	if checked > maxFailures {
		t.Errorf("%d slow logins reached the password check, want at most %d", checked, maxFailures)
	}
}

// startSlowLogins starts n logins whose bodies the caller writes later.
func (a *testApp) startSlowLogins(t *testing.T, n int) ([]*io.PipeWriter, chan int) {
	statuses := make(chan int, n)
	bodies := make([]*io.PipeWriter, n)
	for i := range bodies {
		reader, writer := io.Pipe()
		bodies[i] = writer
		req, err := http.NewRequest(http.MethodPost, a.url+"/login", reader)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		go func() { statuses <- statusOf(req) }()
	}
	return bodies, statuses
}

func statusOf(req *http.Request) int {
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	return resp.StatusCode
}
