// Package counter reports the sum of unread messages of each account to
// the core (POST <VOS_CORE_URL>/api/v1/module/counters, counter.v1 in
// sdk/counters.md), with the module's client ID and secret as Basic auth
// like the notifications. The core shows the sum in the top bar; muted
// conversations do not count (store.UnreadTotals).
//
// Touch marks subjects whose sum may have changed; it only takes a note
// and never blocks on the network. Every Interval the reporter computes
// the sums of the marked subjects and sends what differs from the value
// the core last confirmed, in calls of at most Batch entries, one after
// the other, each with CallTimeout. A full run (all subjects of the
// accounts table, zeros included) renews the numbers in the core: with
// the first tick after start, every FullInterval, and after a run of the
// retention that deleted something (Full). More than MaxPending marked
// subjects become a full run as well.
//
// Network errors, 5xx and 429 keep the subjects marked for the next tick
// (Retry-After up to MaxRetryAfter); 400 drops them and is logged at
// most once per BadReport; 401 and 403 pause all reporting for
// RefusedPause and are logged once. Close drops everything.
//
// Logs name neither subjects nor numbers of an account, only status
// codes and counts. The last confirmed values and the marked subjects
// live in memory only.
package counter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// Defaults and limits.
const (
	Interval      = 5 * time.Second
	FullInterval  = 24 * time.Hour
	CallTimeout   = 5 * time.Second
	Batch         = 500
	MaxPending    = 10_000
	RefusedPause  = time.Hour
	MaxRetryAfter = time.Minute
	BadReport     = time.Hour
	// Key is the counter of the top bar the chat provides (manifest
	// provides.counters).
	Key = "chat"
)

// Store is what the reporter reads (*store.Store).
type Store interface {
	UnreadTotals(ctx context.Context, subjects []string) (map[string]int, error)
	AccountSubjects(ctx context.Context) ([]string, error)
}

// Options of a Reporter; zero values take the defaults.
type Options struct {
	CoreURL      string
	ClientID     string
	ClientSecret string
	Store        Store
	Client       *http.Client // nil: a client without own time limit (each call has CallTimeout)
	Now          func() time.Time
	// Interval between two ticks; tests set a long one and call Flush.
	Interval time.Duration
}

// Reporter reports the sums. A nil *Reporter does nothing.
type Reporter struct {
	opts   Options
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu        sync.Mutex
	pending   map[string]struct{}
	full      bool
	confirmed map[string]int
	nextFull  time.Time
	paused    time.Time // no call before
	badLogged time.Time // when a 400 was last logged
	closed    bool
	// flushing serializes Flush: the loop and a caller never run at once.
	flushing sync.Mutex
}

// New starts the reporter. Without core address, client ID, secret or
// store it returns nil: reporting is off.
func New(opts Options) *Reporter {
	if opts.CoreURL == "" || opts.ClientID == "" || opts.ClientSecret == "" || opts.Store == nil {
		return nil
	}
	if opts.Client == nil {
		opts.Client = &http.Client{}
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Interval <= 0 {
		opts.Interval = Interval
	}
	r := &Reporter{opts: opts, pending: map[string]struct{}{}, confirmed: map[string]int{}, full: true}
	r.ctx, r.cancel = context.WithCancel(context.Background())
	r.wg.Add(1)
	go r.loop()
	return r
}

// Touch marks subjects whose sum may have changed. It returns at once.
func (r *Reporter) Touch(subjects ...string) {
	if r == nil || len(subjects) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.full {
		return
	}
	for _, s := range subjects {
		r.pending[s] = struct{}{}
	}
	if len(r.pending) > MaxPending {
		r.full, r.pending = true, map[string]struct{}{}
	}
}

// Full asks for a full run with the next tick.
func (r *Reporter) Full() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closed {
		r.full, r.pending = true, map[string]struct{}{}
	}
}

// Pending returns how many subjects are marked; a full run counts as
// one.
func (r *Reporter) Pending() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.full {
		return 1
	}
	return len(r.pending)
}

// Close ends the loop, waits for a running call and drops everything.
func (r *Reporter) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	r.mu.Unlock()
	r.cancel()
	r.wg.Wait()
	r.mu.Lock()
	r.pending, r.confirmed, r.full = map[string]struct{}{}, map[string]int{}, false
	r.mu.Unlock()
}

func (r *Reporter) loop() {
	defer r.wg.Done()
	t := time.NewTicker(r.opts.Interval)
	defer t.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-t.C:
			r.Flush(r.ctx)
		}
	}
}

// Flush is one tick: it computes and sends what is due now. It returns
// when the calls are done or ctx ends; the loop calls it every Interval,
// tests directly.
func (r *Reporter) Flush(ctx context.Context) {
	if r == nil {
		return
	}
	r.flushing.Lock()
	defer r.flushing.Unlock()
	r.mu.Lock()
	now := r.opts.Now()
	if r.closed || now.Before(r.paused) {
		r.mu.Unlock()
		return
	}
	if !r.nextFull.IsZero() && !now.Before(r.nextFull) {
		r.full = true
	}
	full, pending := r.full, r.pending
	r.full, r.pending = false, map[string]struct{}{}
	r.mu.Unlock()
	if full {
		r.runFull(ctx, now)
		return
	}
	if len(pending) == 0 {
		return
	}
	subjects := make([]string, 0, len(pending))
	for s := range pending {
		subjects = append(subjects, s)
	}
	totals, err := r.opts.Store.UnreadTotals(ctx, subjects)
	if err != nil {
		if r.stopping(ctx) {
			return
		}
		slog.ErrorContext(ctx, "counter: unread totals", "err", err)
		r.remark(subjects, false)
		return
	}
	r.mu.Lock()
	changed := make([]count, 0, len(subjects))
	for _, s := range subjects {
		if n := totals[s]; n != r.confirmed[s] {
			changed = append(changed, count{Subject: s, Unread: n})
		}
	}
	r.mu.Unlock()
	r.send(ctx, changed, false)
}

// runFull sends the sums of all accounts, zeros included, and sets the
// next full run.
func (r *Reporter) runFull(ctx context.Context, now time.Time) {
	subjects, err := r.opts.Store.AccountSubjects(ctx)
	if err == nil {
		var totals map[string]int
		totals, err = r.opts.Store.UnreadTotals(ctx, subjects)
		if err == nil {
			all := make([]count, 0, len(subjects))
			for _, s := range subjects {
				all = append(all, count{Subject: s, Unread: totals[s]})
			}
			r.mu.Lock()
			r.nextFull = now.Add(FullInterval)
			r.mu.Unlock()
			r.send(ctx, all, true)
			return
		}
	}
	if r.stopping(ctx) {
		return
	}
	slog.ErrorContext(ctx, "counter: full run", "err", err)
	r.remark(nil, true)
}

// stopping reports whether the reporter or the caller is going away; an
// error then is the shutdown, not worth a log entry.
func (r *Reporter) stopping(ctx context.Context) bool {
	return ctx.Err() != nil || r.ctx.Err() != nil
}

// count is one entry of a report.
type count struct {
	Subject string `json:"subject"`
	Unread  int    `json:"unread"`
}

// send reports counts in batches, one after the other. A batch that
// fails for a reason a retry may mend keeps its subjects marked, and the
// rest of the round waits for the next tick; a full run that fails is
// repeated whole. A confirmed 0 is not kept: a missing entry means 0.
// After a full run whose batches were all sent, confirmed holds only
// subjects of that run, so deleted accounts drop out.
func (r *Reporter) send(ctx context.Context, counts []count, full bool) {
	allSent := true
	for start := 0; start < len(counts); start += Batch {
		batch := counts[start:min(start+Batch, len(counts))]
		res, status, wait := r.call(ctx, batch)
		switch res {
		case sent:
			r.mu.Lock()
			if !r.closed {
				for _, c := range batch {
					if c.Unread == 0 {
						delete(r.confirmed, c.Subject)
					} else {
						r.confirmed[c.Subject] = c.Unread
					}
				}
			}
			r.mu.Unlock()
		case failed:
			allSent = false
			r.mu.Lock()
			now := r.opts.Now()
			log := now.Sub(r.badLogged) >= BadReport
			if log {
				r.badLogged = now
			}
			r.mu.Unlock()
			if log {
				slog.Warn("counter: report refused by the core", "status", status, "entries", len(batch))
			}
		case refused:
			r.pause(status)
			r.remark(subjectsOf(counts[start:]), full)
			return
		case retry:
			if wait > 0 {
				r.mu.Lock()
				r.paused = r.opts.Now().Add(wait)
				r.mu.Unlock()
			}
			r.remark(subjectsOf(counts[start:]), full)
			return
		case stopped:
			return
		}
	}
	if full && allSent {
		r.prune(counts)
	}
}

// prune drops confirmed values of subjects that are not in counts.
func (r *Reporter) prune(counts []count) {
	keep := make(map[string]struct{}, len(counts))
	for _, c := range counts {
		keep[c.Subject] = struct{}{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for s := range r.confirmed {
		if _, ok := keep[s]; !ok {
			delete(r.confirmed, s)
		}
	}
}

func subjectsOf(counts []count) []string {
	out := make([]string, len(counts))
	for i, c := range counts {
		out[i] = c.Subject
	}
	return out
}

// remark marks subjects again, or asks for a full run again.
func (r *Reporter) remark(subjects []string, full bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	if full {
		r.full, r.pending = true, map[string]struct{}{}
		return
	}
	if r.full {
		return
	}
	for _, s := range subjects {
		r.pending[s] = struct{}{}
	}
}

// pause stops reporting for RefusedPause and logs that once per pause.
func (r *Reporter) pause(status int) {
	r.mu.Lock()
	now := r.opts.Now()
	already := now.Before(r.paused)
	if !already {
		r.paused = now.Add(RefusedPause)
	}
	r.mu.Unlock()
	if !already {
		slog.Warn("counter: the core refuses the counters, pausing for an hour", "status", status)
	}
}

// outcome of one call.
type outcome int

const (
	sent    outcome = iota
	retry           // network error, 5xx, 429
	refused         // 401, 403: pause
	failed          // 400 and other 4xx: drop
	stopped         // the reporter is closing
)

// call sends one batch. wait is the pause the core asked for (429 with
// Retry-After), 0 if none.
func (r *Reporter) call(ctx context.Context, batch []count) (res outcome, status int, wait time.Duration) {
	body, err := json.Marshal(struct {
		Counter string  `json:"counter"`
		Counts  []count `json:"counts"`
	}{Key, batch})
	if err != nil {
		return failed, 0, 0
	}
	ctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.opts.CoreURL+"/api/v1/module/counters", bytes.NewReader(body))
	if err != nil {
		return stopped, 0, 0
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	// Like at the token endpoint: id and secret form-encoded before Basic.
	req.SetBasicAuth(url.QueryEscape(r.opts.ClientID), url.QueryEscape(r.opts.ClientSecret))
	resp, err := r.opts.Client.Do(req)
	if err != nil {
		// The error holds the URL of the core; it is not logged.
		if r.ctx.Err() != nil || errors.Is(ctx.Err(), context.Canceled) {
			return stopped, 0, 0
		}
		return retry, 0, 0
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	switch st := resp.StatusCode; {
	case st >= 200 && st < 300:
		return sent, st, 0
	case st == http.StatusTooManyRequests:
		return retry, st, retryAfter(resp.Header.Get("Retry-After"), r.opts.Now())
	case st >= 500:
		return retry, st, 0
	case st == http.StatusUnauthorized || st == http.StatusForbidden:
		return refused, st, 0
	default:
		return failed, st, 0
	}
}

// retryAfter reads Retry-After in seconds or as an HTTP date, at most
// MaxRetryAfter; 0 if absent, invalid or in the past.
func retryAfter(v string, now time.Time) time.Duration {
	if n, err := strconv.Atoi(v); err == nil {
		switch {
		case n <= 0:
			return 0
		case n >= int(MaxRetryAfter/time.Second): // also before n*Second overflows
			return MaxRetryAfter
		}
		return time.Duration(n) * time.Second
	}
	t, err := http.ParseTime(v)
	if err != nil {
		return 0
	}
	return min(max(t.Sub(now), 0), MaxRetryAfter)
}
