// Package pace gives responses a minimum duration, so the time an answer
// takes says nothing about what the handler found.
//
// The module endpoints answer byte-identically whether a subject names an
// account or not, but a hit costs a rights check and a write. A Floor makes
// every authenticated answer leave no earlier than a fixed time after the
// start, so all paths end at the same moment as long as the real work is
// shorter.
package pace

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// Module is the minimum duration of an authenticated module call. The
// natural work (an HMAC over every active account, a few SQLite rows) stays
// well below it for usual club sizes.
//
// Residual risk: work longer than Module (very many accounts, a role with
// many members, a large PDF to the inbox) still differs measurably beyond
// it. For the inbox, upload time and network jitter outweigh the difference
// of a few recipient rows.
const Module = 50 * time.Millisecond

// Floor delays the first byte of a response until min has passed since the
// response writer was made. It keeps no state between requests.
type Floor struct {
	min   time.Duration
	now   func() time.Time
	sleep func(ctx context.Context, d time.Duration)
	log   *slog.Logger
}

// Option configures a Floor.
type Option func(*Floor)

// WithLogger logs to l instead of slog.Default().
func WithLogger(l *slog.Logger) Option {
	return func(f *Floor) {
		if l != nil {
			f.log = l
		}
	}
}

// WithClock replaces the clock and the sleeper, for tests. A nil value
// keeps the real one.
func WithClock(now func() time.Time, sleep func(ctx context.Context, d time.Duration)) Option {
	return func(f *Floor) {
		if now != nil {
			f.now = now
		}
		if sleep != nil {
			f.sleep = sleep
		}
	}
}

// New returns a Floor of min.
func New(min time.Duration, opts ...Option) *Floor {
	f := &Floor{min: min, now: time.Now, sleep: sleep, log: slog.Default()}
	for _, o := range opts {
		o(f)
	}
	return f
}

// sleep waits d or until ctx ends, whichever comes first.
func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

// Writer returns w with the floor: the first WriteHeader or Write waits
// until min has passed since now, in the calling goroutine, then passes
// through. module names the caller in the log if the floor was exceeded;
// it must not be personal data.
func (f *Floor) Writer(ctx context.Context, w http.ResponseWriter, module string) http.ResponseWriter {
	return &writer{ResponseWriter: w, f: f, ctx: ctx, start: f.now(), module: module}
}

type writer struct {
	http.ResponseWriter
	f      *Floor
	ctx    context.Context
	start  time.Time
	module string
	waited bool
}

func (w *writer) wait() {
	if w.waited {
		return
	}
	w.waited = true
	elapsed := w.f.now().Sub(w.start)
	if elapsed >= w.f.min {
		w.f.log.DebugContext(w.ctx, "pace: floor exceeded", "module", w.module, "elapsed", elapsed, "floor", w.f.min)
		return
	}
	w.f.sleep(w.ctx, w.f.min-elapsed)
}

func (w *writer) WriteHeader(status int) {
	w.wait()
	w.ResponseWriter.WriteHeader(status)
}

func (w *writer) Write(b []byte) (int, error) {
	w.wait()
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach w; a Flush through it sends
// the header without waiting, and no module handler flushes.
//
// http.MaxBytesReader does not unwrap: given this writer it cannot mark
// the connection for closing on a body over the limit. Handlers pass it
// the server's own writer instead.
func (w *writer) Unwrap() http.ResponseWriter { return w.ResponseWriter }
