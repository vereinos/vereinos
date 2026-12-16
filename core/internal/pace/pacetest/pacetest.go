// Package pacetest provides floors for tests, one that never waits and one
// that records when it would have waited, and checks that a handler behind
// a floor keeps the body limit and waits for the write lock on every path.
package pacetest

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/pace"
)

// stopped is the time of the stopped clock.
var stopped = time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC)

// None returns a floor of pace.Module that never waits, so tests of a
// handler run at full speed.
func None() *pace.Floor {
	return pace.New(pace.Module, pace.WithClock(func() time.Time { return stopped }, func(context.Context, time.Duration) {}))
}

// Recorder is a floor of pace.Module with a stopped clock that records
// each wait and each write to the response, in order.
type Recorder struct {
	mu     sync.Mutex
	events []string
}

// Floor returns the floor that records into r.
func (r *Recorder) Floor() *pace.Floor {
	return pace.New(pace.Module, pace.WithClock(func() time.Time { return stopped }, func(_ context.Context, d time.Duration) {
		r.add("sleep " + d.String())
	}))
}

// Wrap returns h with every response writer recording its writes into r.
func (r *Recorder) Wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		h.ServeHTTP(&writer{ResponseWriter: w, r: r}, req)
	})
}

// Events returns what happened so far: "sleep <duration>" and "write".
func (r *Recorder) Events() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.events...)
}

// Reset forgets the events.
func (r *Recorder) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = nil
}

// CheckOnce returns an error unless r slept exactly once for pace.Module,
// before anything was written.
func (r *Recorder) CheckOnce() error {
	ev := r.Events()
	want := "sleep " + pace.Module.String()
	sleeps := 0
	for _, e := range ev {
		if e != "write" {
			sleeps++
		}
	}
	if sleeps != 1 || len(ev) == 0 || ev[0] != want {
		return fmt.Errorf("events %v, want one %q before the first write", ev, want)
	}
	return nil
}

// CheckNone returns an error if r slept.
func (r *Recorder) CheckNone() error {
	for _, e := range r.Events() {
		if e != "write" {
			return fmt.Errorf("events %v, want no sleep", r.Events())
		}
	}
	return nil
}

func (r *Recorder) add(e string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// Consecutive writes are one event: only the order to the sleep counts.
	if e == "write" && len(r.events) > 0 && r.events[len(r.events)-1] == "write" {
		return
	}
	r.events = append(r.events, e)
}

type writer struct {
	http.ResponseWriter
	r *Recorder
}

func (w *writer) WriteHeader(status int) {
	w.r.add("write")
	w.ResponseWriter.WriteHeader(status)
}

func (w *writer) Write(b []byte) (int, error) {
	w.r.add("write")
	return w.ResponseWriter.Write(b)
}

func (w *writer) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// CheckTooLargeCloses sends a JSON body of more than size bytes to h
// through a real server and fails unless the answer is 413 and closes the
// connection. http.MaxBytesReader marks the connection only through the
// server's own writer, not through one of pace.
func CheckTooLargeCloses(t testing.TB, h http.Handler, method, path string, size int, prepare func(*http.Request)) {
	t.Helper()
	srv := httptest.NewServer(h)
	defer srv.Close()
	body := `{"x":"` + strings.Repeat("x", size) + `"}`
	req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if prepare != nil {
		prepare(req)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusRequestEntityTooLarge || !resp.Close {
		t.Fatalf("status %d, close %v; want 413 and close", resp.StatusCode, resp.Close)
	}
}

// CheckWaitsForWriteLock serves req with h while a transaction on db holds
// the write lock (the store begins every transaction IMMEDIATE). It fails
// if the answer comes before the lock is released or is not status.
func CheckWaitsForWriteLock(t testing.TB, db *sql.DB, h http.Handler, req *http.Request, status int) {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		done <- w.Code
	}()
	select {
	case code := <-done:
		_ = tx.Rollback()
		t.Fatalf("answered %d while the write lock was held", code)
	case <-time.After(150 * time.Millisecond):
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		if code != status {
			t.Fatalf("status %d, want %d", code, status)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no answer after the lock was released")
	}
}
