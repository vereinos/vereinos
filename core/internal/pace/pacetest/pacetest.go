// Package pacetest provides floors for tests: one that never waits and one
// that records when it would have waited.
package pacetest

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/pace"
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
