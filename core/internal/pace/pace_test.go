package pace

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fake is a clock that moves only when told and a sleeper that records.
type fake struct {
	t      time.Time
	sleeps []time.Duration
}

func (f *fake) now() time.Time { return f.t }

func (f *fake) sleep(_ context.Context, d time.Duration) { f.sleeps = append(f.sleeps, d) }

func newFake(logs *bytes.Buffer) (*fake, *Floor) {
	f := &fake{t: time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC)}
	l := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return f, New(50*time.Millisecond, WithClock(f.now, f.sleep), WithLogger(l))
}

// Acceptance 1: the first write waits for the rest of min, once; a late
// write does not wait and is logged.
func TestFloorWaits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		after  time.Duration
		header bool
		want   []time.Duration
	}{
		{"header after 10ms", 10 * time.Millisecond, true, []time.Duration{40 * time.Millisecond}},
		{"write without header after 10ms", 10 * time.Millisecond, false, []time.Duration{40 * time.Millisecond}},
		{"at once", 0, true, []time.Duration{50 * time.Millisecond}},
		{"after 60ms", 60 * time.Millisecond, true, nil},
		{"exactly at min", 50 * time.Millisecond, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := &bytes.Buffer{}
			f, floor := newFake(logs)
			rec := httptest.NewRecorder()
			w := floor.Writer(context.Background(), rec, "imkerei")
			f.t = f.t.Add(tc.after)
			if tc.header {
				w.WriteHeader(http.StatusAccepted)
			}
			if _, err := w.Write([]byte("{}")); err != nil {
				t.Fatal(err)
			}
			f.t = f.t.Add(time.Millisecond)
			if _, err := w.Write([]byte("\n")); err != nil {
				t.Fatal(err)
			}
			if len(f.sleeps) != len(tc.want) || (len(tc.want) > 0 && f.sleeps[0] != tc.want[0]) {
				t.Fatalf("sleeps = %v, want %v", f.sleeps, tc.want)
			}
			if rec.Body.String() != "{}\n" {
				t.Fatalf("body = %q", rec.Body.String())
			}
			exceeded := strings.Contains(logs.String(), "pace: floor exceeded")
			if exceeded != (tc.want == nil) {
				t.Fatalf("log: %s", logs.String())
			}
			if exceeded && !strings.Contains(logs.String(), "module=imkerei") {
				t.Fatalf("log without module: %s", logs.String())
			}
		})
	}
}

// Acceptance 2: a client that is gone ends the wait at once; the answer is
// still written. No time is measured: with a floor of an hour the test
// would hang if the wait did not end.
func TestFloorEndsWithContext(t *testing.T) {
	floor := New(time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	rec := httptest.NewRecorder()
	w := floor.Writer(ctx, rec, "imkerei")
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.WriteHeader(http.StatusAccepted)
	}()
	cancel()
	<-done
	if ctx.Err() == nil || rec.Code != http.StatusAccepted {
		t.Fatalf("ctx %v, status %d", ctx.Err(), rec.Code)
	}
}

// A real floor that is shorter than the work does not wait at all.
func TestFloorRealSleeper(t *testing.T) {
	floor := New(time.Nanosecond)
	rec := httptest.NewRecorder()
	w := floor.Writer(context.Background(), rec, "imkerei")
	time.Sleep(time.Millisecond)
	w.WriteHeader(http.StatusNoContent)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d", rec.Code)
	}
}

// flushRecorder notes a flush.
type flushRecorder struct {
	*httptest.ResponseRecorder
	flushed bool
}

func (f *flushRecorder) Flush() { f.flushed = true }

// Acceptance 3: ResponseController and Unwrap reach the inner writer.
func TestFloorUnwrap(t *testing.T) {
	_, floor := newFake(&bytes.Buffer{})
	inner := &flushRecorder{ResponseRecorder: httptest.NewRecorder()}
	w := floor.Writer(context.Background(), inner, "imkerei")
	u, ok := w.(interface{ Unwrap() http.ResponseWriter })
	if !ok || u.Unwrap() != http.ResponseWriter(inner) {
		t.Fatal("Unwrap does not return the inner writer")
	}
	if err := http.NewResponseController(w).Flush(); err != nil || !inner.flushed {
		t.Fatalf("flush: %v, flushed %v", err, inner.flushed)
	}
}
