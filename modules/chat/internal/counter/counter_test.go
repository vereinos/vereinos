package counter

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/chat/internal/fakecore"
)

const secret = "client-secret-for-tests-XYZ"

var t0 = time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)

// fakeStore holds the sums per subject and the accounts.
type fakeStore struct {
	mu       sync.Mutex
	totals   map[string]int
	accounts []string
	err      error
}

func (f *fakeStore) UnreadTotals(_ context.Context, subjects []string) (map[string]int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	out := map[string]int{}
	for _, s := range subjects {
		out[s] = f.totals[s]
	}
	return out, nil
}

func (f *fakeStore) AccountSubjects(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return append([]string(nil), f.accounts...), nil
}

func (f *fakeStore) set(subject string, n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.totals[subject] = n
}

type env struct {
	t     *testing.T
	core  *fakecore.Core
	store *fakeStore
	r     *Reporter
	mu    sync.Mutex
	now   time.Time
	logs  *syncBuffer
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// newEnv starts a reporter with a long tick, so only Flush sends.
func newEnv(t *testing.T, accounts ...string) *env {
	t.Helper()
	e := &env{t: t, core: fakecore.New(t, "https://verein.example", "chat", secret), now: t0, logs: &syncBuffer{}}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(e.logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	e.store = &fakeStore{totals: map[string]int{}, accounts: accounts}
	e.r = New(Options{
		CoreURL: e.core.URL(), ClientID: "chat", ClientSecret: secret, Store: e.store,
		Client: e.core.Server.Client(), Now: e.clock, Interval: time.Hour,
	})
	t.Cleanup(e.r.Close)
	return e
}

func (e *env) clock() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.now
}

func (e *env) advance(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = e.now.Add(d)
}

// flush runs one tick and returns the calls it made.
func (e *env) flush() []fakecore.CounterReport {
	e.t.Helper()
	before := len(e.core.Counters())
	e.r.Flush(context.Background())
	return e.core.Counters()[before:]
}

// The first tick after start is a full run: every account, zeros
// included.
func TestFullRunAtStart(t *testing.T) {
	e := newEnv(t, "ada", "bob")
	e.store.set("bob", 2)
	calls := e.flush()
	if len(calls) != 1 || calls[0].Status != 202 || len(calls[0].Counts) != 2 || calls[0].Unread("ada") != 0 || calls[0].Unread("bob") != 2 || calls[0].Counter != "chat" {
		t.Fatalf("calls = %+v", calls)
	}
	if calls := e.flush(); len(calls) != 0 {
		t.Fatalf("second tick without changes: %+v", calls)
	}
}

// Acceptance 9: ten messages to B within one tick are one call with the
// final sum; without a change there is no further call; reading leads to
// 0 with the next tick.
func TestTouchCoalesces(t *testing.T) {
	e := newEnv(t, "ada", "bob")
	e.flush() // the full run
	for i := 1; i <= 10; i++ {
		e.store.set("bob", i)
		e.r.Touch("bob")
	}
	if n := e.r.Pending(); n != 1 {
		t.Fatalf("pending = %d", n)
	}
	calls := e.flush()
	if len(calls) != 1 || len(calls[0].Counts) != 1 || calls[0].Unread("bob") != 10 {
		t.Fatalf("calls = %+v", calls)
	}
	e.r.Touch("bob", "ada")
	if calls := e.flush(); len(calls) != 0 {
		t.Fatalf("unchanged: %+v", calls)
	}
	e.store.set("bob", 0)
	e.r.Touch("bob")
	calls = e.flush()
	if len(calls) != 1 || len(calls[0].Counts) != 1 || calls[0].Unread("bob") != 0 {
		t.Fatalf("after reading: %+v", calls)
	}
	// Touch never blocks, nor does it send.
	done := make(chan struct{})
	go func() {
		e.r.Touch("ada")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Touch blocked")
	}
}

// Acceptance 9: 1200 accounts in a full run are three calls of 500, 500
// and 200, one after the other.
func TestFullRunBatches(t *testing.T) {
	accounts := make([]string, 1200)
	for i := range accounts {
		accounts[i] = fmt.Sprintf("s%04d", i)
	}
	e := newEnv(t, accounts...)
	calls := e.flush()
	if len(calls) != 3 || len(calls[0].Counts) != 500 || len(calls[1].Counts) != 500 || len(calls[2].Counts) != 200 {
		sizes := []int{}
		for _, c := range calls {
			sizes = append(sizes, len(c.Counts))
		}
		t.Fatalf("batches = %v", sizes)
	}
	seen := map[string]bool{}
	for _, c := range calls {
		for _, n := range c.Counts {
			seen[n.Subject] = true
		}
	}
	if len(seen) != 1200 {
		t.Fatalf("%d subjects reported", len(seen))
	}
	// Every FullInterval the run repeats, and Full asks for one at once.
	if calls := e.flush(); len(calls) != 0 {
		t.Fatalf("no change: %+v", calls)
	}
	e.advance(FullInterval)
	if calls := e.flush(); len(calls) != 3 {
		t.Fatalf("after a day: %d calls", len(calls))
	}
	e.r.Full()
	if calls := e.flush(); len(calls) != 3 {
		t.Fatalf("after Full: %d calls", len(calls))
	}
	// More than MaxPending marked subjects become a full run.
	for i := range MaxPending + 1 {
		e.r.Touch(fmt.Sprint("x", i))
	}
	if n := e.r.Pending(); n != 1 {
		t.Fatalf("pending = %d, want a full run", n)
	}
	if calls := e.flush(); len(calls) != 3 {
		t.Fatalf("after overflow: %d calls", len(calls))
	}
}

// Acceptance 9: after 503 the next tick repeats; a 429 waits for
// Retry-After; after 403 there is no call for an hour and exactly one
// log entry.
func TestRetryAndPause(t *testing.T) {
	e := newEnv(t, "ada", "bob")
	e.flush()
	e.store.set("bob", 1)
	e.r.Touch("bob")
	e.core.SetCountersStatus(503)
	if calls := e.flush(); len(calls) != 1 || calls[0].Status != 503 {
		t.Fatalf("calls = %+v", calls)
	}
	if calls := e.flush(); len(calls) != 1 || calls[0].Status != 202 || calls[0].Unread("bob") != 1 {
		t.Fatalf("retry = %+v", calls)
	}
	// 429: the subject stays marked, the next tick within Retry-After
	// sends nothing, the one after does.
	e.store.set("bob", 2)
	e.r.Touch("bob")
	e.core.SetCountersStatus(429)
	if calls := e.flush(); len(calls) != 1 || calls[0].Status != 429 {
		t.Fatalf("429 = %+v", calls)
	}
	if calls := e.flush(); len(calls) != 0 {
		t.Fatalf("within Retry-After: %+v", calls)
	}
	e.advance(time.Second)
	if calls := e.flush(); len(calls) != 1 || calls[0].Unread("bob") != 2 {
		t.Fatalf("after Retry-After: %+v", calls)
	}
	// A network error keeps the subject too.
	e.store.set("bob", 3)
	e.r.Touch("bob")
	broken := New(Options{CoreURL: "http://127.0.0.1:1", ClientID: "chat", ClientSecret: secret, Store: e.store, Now: e.clock, Interval: time.Hour})
	t.Cleanup(broken.Close)
	broken.Touch("bob")
	broken.Flush(context.Background())
	if n := broken.Pending(); n != 1 {
		t.Fatalf("pending after a network error = %d", n)
	}
	// 400: dropped, logged at most once per hour.
	e.core.SetCountersStatus(400, 400)
	if calls := e.flush(); len(calls) != 1 || calls[0].Status != 400 || e.r.Pending() != 0 {
		t.Fatalf("400 = %+v, pending %d", calls, e.r.Pending())
	}
	e.store.set("bob", 4)
	e.r.Touch("bob")
	e.flush()
	if n := strings.Count(e.logs.String(), "refused by the core"); n != 1 {
		t.Fatalf("400 logged %d times:\n%s", n, e.logs.String())
	}
	// 403: an hour of silence, one log line.
	e.store.set("bob", 5)
	e.r.Touch("bob")
	e.core.SetCountersStatus(403)
	if calls := e.flush(); len(calls) != 1 || calls[0].Status != 403 {
		t.Fatalf("403 = %+v", calls)
	}
	for range 3 {
		e.advance(10 * time.Minute)
		if calls := e.flush(); len(calls) != 0 {
			t.Fatalf("within the pause: %+v", calls)
		}
	}
	e.advance(31 * time.Minute)
	if calls := e.flush(); len(calls) != 1 || calls[0].Unread("bob") != 5 {
		t.Fatalf("after the pause: %+v", calls)
	}
	if n := strings.Count(e.logs.String(), "pausing for an hour"); n != 1 {
		t.Fatalf("403 logged %d times:\n%s", n, e.logs.String())
	}
	// Acceptance 7: the log names no subject and no number of an account.
	for _, leak := range []string{"ada", "bob", `"unread"`, e.core.URL(), secret} {
		if strings.Contains(e.logs.String(), leak) {
			t.Fatalf("log holds %q:\n%s", leak, e.logs.String())
		}
	}
}

// A full run that fails is repeated whole with the next tick.
func TestFullRunRetry(t *testing.T) {
	e := newEnv(t, "ada", "bob", "cem")
	e.core.SetCountersStatus(503)
	if calls := e.flush(); len(calls) != 1 || calls[0].Status != 503 {
		t.Fatalf("calls = %+v", calls)
	}
	if calls := e.flush(); len(calls) != 1 || len(calls[0].Counts) != 3 {
		t.Fatalf("retry = %+v", calls)
	}
	// A store error keeps the full run too.
	e.r.Full()
	e.store.err = fmt.Errorf("closed")
	if calls := e.flush(); len(calls) != 0 || e.r.Pending() != 1 {
		t.Fatalf("store error: %+v, pending %d", calls, e.r.Pending())
	}
	e.store.err = nil
	if calls := e.flush(); len(calls) != 1 {
		t.Fatalf("after the store error: %+v", calls)
	}
}

// A nil reporter and a reporter without sign-in do nothing; Close drops
// what is marked.
func TestOffAndClose(t *testing.T) {
	var r *Reporter
	r.Touch("x")
	r.Full()
	r.Flush(context.Background())
	r.Close()
	if r.Pending() != 0 {
		t.Fatal("pending on nil")
	}
	if New(Options{CoreURL: "http://core", ClientID: "chat"}) != nil {
		t.Fatal("reporter without secret")
	}
	e := newEnv(t, "ada")
	e.r.Touch("ada")
	e.r.Close()
	if e.r.Pending() != 0 || len(e.flush()) != 0 {
		t.Fatal("closed reporter still has work")
	}
	e.r.Touch("ada")
	if e.r.Pending() != 0 {
		t.Fatal("touch after close")
	}
}

// The loop ticks by itself with a short interval.
func TestLoop(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "chat", secret)
	st := &fakeStore{totals: map[string]int{"ada": 1}, accounts: []string{"ada"}}
	r := New(Options{CoreURL: core.URL(), ClientID: "chat", ClientSecret: secret, Store: st, Client: core.Server.Client(), Interval: 10 * time.Millisecond})
	t.Cleanup(r.Close)
	deadline := time.Now().Add(5 * time.Second)
	for len(core.Counters()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no call from the loop")
		}
		time.Sleep(time.Millisecond)
	}
	if c := core.Counters()[0]; c.Unread("ada") != 1 {
		t.Fatalf("call = %+v", c)
	}
}

// confirmedCopy returns the values the reporter holds as confirmed.
func (r *Reporter) confirmedCopy() map[string]int {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]int, len(r.confirmed))
	for s, n := range r.confirmed {
		out[s] = n
	}
	return out
}

func sameCounts(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for s, n := range a {
		if m, ok := b[s]; !ok || m != n {
			return false
		}
	}
	return true
}

// A confirmed 0 is forgotten, a full run drops deleted accounts, and a
// run that fails leaves confirmed as it was.
func TestConfirmedForgets(t *testing.T) {
	e := newEnv(t, "ada", "bob", "cem")
	e.store.set("bob", 2)
	e.store.set("cem", 3)
	e.flush()
	if got, want := e.r.confirmedCopy(), map[string]int{"bob": 2, "cem": 3}; !sameCounts(got, want) {
		t.Fatalf("after the first run: %v, want %v", got, want)
	}
	e.store.set("bob", 0)
	e.r.Touch("bob")
	if calls := e.flush(); len(calls) != 1 || calls[0].Unread("bob") != 0 {
		t.Fatalf("calls = %+v", calls)
	}
	if got, want := e.r.confirmedCopy(), map[string]int{"cem": 3}; !sameCounts(got, want) {
		t.Fatalf("after 0: %v, want %v", got, want)
	}
	// A failed full run changes nothing.
	e.store.mu.Lock()
	e.store.accounts = []string{"ada", "bob"}
	e.store.mu.Unlock()
	e.store.set("ada", 1)
	e.core.SetCountersStatus(503)
	e.r.Full()
	if calls := e.flush(); len(calls) != 1 || calls[0].Status != 503 {
		t.Fatalf("calls = %+v", calls)
	}
	if got, want := e.r.confirmedCopy(), map[string]int{"cem": 3}; !sameCounts(got, want) {
		t.Fatalf("after a failed run: %v, want %v", got, want)
	}
	// The repeated full run without cem drops it.
	if calls := e.flush(); len(calls) != 1 || calls[0].Status != 202 {
		t.Fatalf("calls = %+v", calls)
	}
	if got, want := e.r.confirmedCopy(), map[string]int{"ada": 1}; !sameCounts(got, want) {
		t.Fatalf("after the full run: %v, want %v", got, want)
	}
}

// blockingStore blocks UnreadTotals until its context ends.
type blockingStore struct {
	started chan struct{}
	once    sync.Once
}

func (b *blockingStore) UnreadTotals(ctx context.Context, _ []string) (map[string]int, error) {
	b.once.Do(func() { close(b.started) })
	<-ctx.Done()
	return nil, ctx.Err()
}

func (b *blockingStore) AccountSubjects(context.Context) ([]string, error) {
	return []string{"ada"}, nil
}

// Acceptance 8: Close during UnreadTotals, which then fails with
// context.Canceled, writes no ERROR; neither does a caller that goes
// away.
func TestNoErrorOnShutdown(t *testing.T) {
	logs := &syncBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	core := fakecore.New(t, "https://verein.example", "chat", secret)

	// The loop's first tick is a full run.
	st := &blockingStore{started: make(chan struct{})}
	r := New(Options{CoreURL: core.URL(), ClientID: "chat", ClientSecret: secret, Store: st, Client: core.Server.Client(), Interval: time.Millisecond})
	select {
	case <-st.started:
	case <-time.After(5 * time.Second):
		t.Fatal("UnreadTotals not called")
	}
	r.Close()

	// A tick with marked subjects, whose caller goes away.
	st2 := &blockingStore{started: make(chan struct{})}
	r2 := New(Options{CoreURL: core.URL(), ClientID: "chat", ClientSecret: secret, Store: st2, Client: core.Server.Client(), Interval: time.Hour})
	t.Cleanup(r2.Close)
	r2.mu.Lock()
	r2.full = false
	r2.mu.Unlock()
	r2.Touch("ada")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		r2.Flush(ctx)
		close(done)
	}()
	<-st2.started
	cancel()
	<-done

	if strings.Contains(logs.String(), `"level":"ERROR"`) {
		t.Fatalf("ERROR on shutdown:\n%s", logs.String())
	}
}

// Acceptance 9: Retry-After in seconds or as a date, capped.
func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	date := func(d time.Duration) string { return now.Add(d).Format(http.TimeFormat) }
	for _, tc := range []struct {
		in   string
		want time.Duration
	}{
		{"30", 30 * time.Second},
		{date(20 * time.Second), 20 * time.Second},
		{date(-time.Minute), 0},
		{"x", 0},
		{"", 0},
		{"0", 0},
		{"-5", 0},
		{"3600", MaxRetryAfter},
		{"99999999999", MaxRetryAfter},
		{date(time.Hour), MaxRetryAfter},
	} {
		if got := retryAfter(tc.in, now); got != tc.want {
			t.Errorf("retryAfter(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
