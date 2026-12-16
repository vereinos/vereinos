package coredir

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

	"github.com/vereinos/vereinos/modules/beitraege/internal/fakecore"
)

type clubClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clubClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

func (c *clubClock) add(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.now = c.now.Add(d) }

// logBuffer is a bytes.Buffer safe for the handler and the test at once.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.buf.String() }

func newClubClient(url string, clock *clubClock, logs *logBuffer, timeout time.Duration) *Client {
	return New(Config{CoreURL: url, ClientID: "beitraege", ClientSecret: "secret", Client: &http.Client{Timeout: timeout},
		Now: clock.Now, Logger: slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))})
}

func clubSetup(t *testing.T, timeout time.Duration) (*Client, *fakecore.Core, *clubClock, *logBuffer) {
	t.Helper()
	core := fakecore.New(t, "https://verein.example", "beitraege", "secret")
	clock := &clubClock{now: time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)}
	logs := &logBuffer{}
	return newClubClient(core.URL(), clock, logs, timeout), core, clock, logs
}

// noName fails if the log holds the name of the club or the secret.
func noName(t *testing.T, logs *logBuffer, names ...string) {
	t.Helper()
	log := logs.String()
	for _, n := range append(names, fakecore.ClubName, "Musterhausen", "secret") {
		if n != "" && strings.Contains(log, n) {
			t.Fatalf("log holds %q:\n%s", n, log)
		}
	}
}

// TestClubNameAnswers: what the core answers and what ClubName gives;
// every failure is "".
func TestClubNameAnswers(t *testing.T) {
	long := strings.Repeat("ä", MaxClubNameLen+1)
	for _, tc := range []struct {
		name string
		set  func(*fakecore.Core)
		want string
	}{
		{"200", func(*fakecore.Core) {}, fakecore.ClubName},
		{"200 with markup", func(c *fakecore.Core) { c.SetClubName("TSV <Muster> & Co") }, "TSV <Muster> & Co"},
		{"empty name", func(c *fakecore.Core) { c.SetClubName("") }, ""},
		{"404, older core", func(c *fakecore.Core) { c.SetClubRoute(false) }, ""},
		{"500", func(c *fakecore.Core) { c.SetClubAnswer(http.StatusInternalServerError, "") }, ""},
		{"401", func(c *fakecore.Core) { c.SetClubAnswer(http.StatusUnauthorized, "") }, ""},
		{"broken JSON", func(c *fakecore.Core) { c.SetClubAnswer(0, `{"name":`) }, ""},
		{"no name", func(c *fakecore.Core) { c.SetClubAnswer(0, `{"title":"TSV"}`) }, ""},
		{"name null", func(c *fakecore.Core) { c.SetClubAnswer(0, `{"name":null}`) }, ""},
		{"name not a string", func(c *fakecore.Core) { c.SetClubAnswer(0, `{"name":7}`) }, ""},
		{"name too long", func(c *fakecore.Core) { c.SetClubAnswer(0, `{"name":"`+long+`"}`) }, ""},
		{"name with U+202E", func(c *fakecore.Core) { c.SetClubName("TSV \u202eMuster") }, ""},
		{"name with U+0007", func(c *fakecore.Core) { c.SetClubAnswer(0, `{"name":"TSV \u0007Muster"}`) }, ""},
		{"name with U+200B", func(c *fakecore.Core) { c.SetClubName("TSV\u200bMuster") }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, core, _, logs := clubSetup(t, 5*time.Second)
			tc.set(core)
			if got := c.ClubName(context.Background()); got != tc.want {
				t.Fatalf("ClubName = %q, want %q", got, tc.want)
			}
			noName(t, logs, "TSV", "ä")
		})
	}
}

// TestClubNameUnsafe: a name with control or format characters is no
// name and no failure: no log line, no pause, cached like a good name.
func TestClubNameUnsafe(t *testing.T) {
	for _, r := range []rune{'\u202e', '\u0007', '\u200b'} {
		t.Run(fmt.Sprintf("%U", r), func(t *testing.T) {
			name := "TSV " + string(r) + "Muster"
			c, core, clock, logs := clubSetup(t, 5*time.Second)
			core.SetClubName(name)
			if got := c.ClubName(context.Background()); got != "" {
				t.Fatalf("ClubName = %q", got)
			}
			core.SetClubName("TSV Muster")
			clock.add(ClubMaxAge)
			if got := c.ClubName(context.Background()); got != "TSV Muster" {
				t.Fatalf("after ClubMaxAge: %q", got)
			}
			if log := logs.String(); log != "" {
				t.Fatalf("log: %s", log)
			}
		})
	}
}

// TestClubNameCache: cached for ClubMaxAge, then revalidated with
// If-None-Match; a change is seen after ClubMaxAge.
func TestClubNameCache(t *testing.T) {
	c, core, clock, logs := clubSetup(t, 5*time.Second)
	ctx := context.Background()
	if got := c.ClubName(ctx); got != fakecore.ClubName {
		t.Fatalf("ClubName = %q", got)
	}
	clock.add(ClubMaxAge - time.Second)
	if got := c.ClubName(ctx); got != fakecore.ClubName {
		t.Fatalf("cached ClubName = %q", got)
	}
	if calls, _ := core.ClubCalls(); calls != 1 {
		t.Fatalf("%d calls within ClubMaxAge", calls)
	}
	clock.add(time.Second)
	if got := c.ClubName(ctx); got != fakecore.ClubName {
		t.Fatalf("revalidated ClubName = %q", got)
	}
	if calls, nm := core.ClubCalls(); calls != 2 || nm != 1 {
		t.Fatalf("calls %d, 304 %d", calls, nm)
	}
	core.SetClubName("TSV Muster e. V.")
	clock.add(ClubMaxAge)
	if got := c.ClubName(ctx); got != "TSV Muster e. V." {
		t.Fatalf("changed ClubName = %q", got)
	}
	if log := logs.String(); log != "" {
		t.Fatalf("log: %s", log)
	}
}

// TestClubNameFailures: after a failure the name of before is gone; 404
// is only debug and asks again after ClubMaxAge, other failures warn once
// per ClubWarnEvery and ask again after ClubRetryAfter; the name is never
// logged.
func TestClubNameFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		set    func(*fakecore.Core)
		level  string
		reason string
		pause  time.Duration
	}{
		{"404, older core", func(c *fakecore.Core) { c.SetClubRoute(false) }, "DEBUG", "has no club name", ClubMaxAge},
		{"500", func(c *fakecore.Core) { c.SetClubAnswer(http.StatusInternalServerError, "") }, "WARN", "answered 500", ClubRetryAfter},
		{"403", func(c *fakecore.Core) { c.SetClubAnswer(http.StatusForbidden, "") }, "WARN", "answered 403", ClubRetryAfter},
		{"no name", func(c *fakecore.Core) { c.SetClubAnswer(0, `{"title":"TSV"}`) }, "WARN", "does not fit vos-club", ClubRetryAfter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, core, clock, logs := clubSetup(t, 5*time.Second)
			ctx := context.Background()
			if got := c.ClubName(ctx); got != fakecore.ClubName {
				t.Fatalf("before: %q", got)
			}
			tc.set(core)
			clock.add(ClubMaxAge)
			if got := c.ClubName(ctx); got != "" {
				t.Fatalf("ClubName = %q", got)
			}
			// Within the pause it does not ask again, after it it does.
			clock.add(tc.pause - time.Second)
			if got := c.ClubName(ctx); got != "" {
				t.Fatal(got)
			}
			if calls, _ := core.ClubCalls(); calls != 2 {
				t.Fatalf("%d calls within the pause", calls)
			}
			clock.add(time.Second)
			if got := c.ClubName(ctx); got != "" {
				t.Fatal(got)
			}
			if calls, _ := core.ClubCalls(); calls != 3 {
				t.Fatalf("%d calls after the pause", calls)
			}
			log := logs.String()
			if n := strings.Count(log, "\n"); n != 1 && tc.level == "WARN" {
				t.Fatalf("not one warning in ClubWarnEvery:\n%s", log)
			}
			if !strings.Contains(log, "level="+tc.level) || !strings.Contains(log, tc.reason) {
				t.Fatalf("log:\n%s", log)
			}
			noName(t, logs)
			if tc.level == "WARN" {
				clock.add(ClubWarnEvery)
				c.ClubName(ctx)
				if n := strings.Count(logs.String(), "level=WARN"); n != 2 {
					t.Fatalf("%d warnings after ClubWarnEvery", n)
				}
			}
		})
	}
}

// TestClubNameTimeout: a core that hangs costs at most ClubTimeout, even
// with the 15 s of the HTTP client, gives "" with a warning and is not
// asked again within ClubRetryAfter.
func TestClubNameTimeout(t *testing.T) {
	c, core, _, logs := clubSetup(t, 15*time.Second)
	t.Cleanup(core.HoldClub())
	start := time.Now()
	if got := c.ClubName(context.Background()); got != "" {
		t.Fatalf("ClubName = %q", got)
	}
	if d := time.Since(start); d < ClubTimeout || d > ClubTimeout+time.Second {
		t.Fatalf("took %v, want about %v", d, ClubTimeout)
	}
	if !strings.Contains(logs.String(), "level=WARN") {
		t.Fatalf("log: %s", logs)
	}
	if got := c.ClubName(context.Background()); got != "" {
		t.Fatal(got)
	}
	if calls, _ := core.ClubCalls(); calls != 1 {
		t.Fatalf("%d calls within ClubRetryAfter", calls)
	}
	noName(t, logs)
}

// TestClubNameConcurrent: while one call asks the core, the others do not
// wait and do not ask: they get "" at first, the name of before while it
// is revalidated.
func TestClubNameConcurrent(t *testing.T) {
	c, core, clock, logs := clubSetup(t, 15*time.Second)
	for _, tc := range []struct {
		name   string
		before func()
		want   string
		calls  int
	}{
		{"first fetch", func() {}, "", 1},
		{"revalidation", func() { clock.add(ClubMaxAge) }, fakecore.ClubName, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.before()
			release := core.HoldClub()
			defer release()
			first := make(chan string)
			go func() { first <- c.ClubName(context.Background()) }()
			waitClubCalls(t, core, tc.calls)
			const n = 20
			got := make([]string, n)
			var wg sync.WaitGroup
			start := time.Now()
			for i := range n {
				wg.Add(1)
				go func() {
					defer wg.Done()
					got[i] = c.ClubName(context.Background())
				}()
			}
			wg.Wait()
			if d := time.Since(start); d > time.Second {
				t.Fatalf("the others waited %v", d)
			}
			for i, g := range got {
				if g != tc.want {
					t.Fatalf("call %d: %q, want %q", i, g, tc.want)
				}
			}
			release()
			if g := <-first; g != fakecore.ClubName {
				t.Fatalf("first: %q", g)
			}
			if calls, _ := core.ClubCalls(); calls != tc.calls {
				t.Fatalf("%d calls at the core, want %d", calls, tc.calls)
			}
		})
	}
	if log := logs.String(); log != "" {
		t.Fatalf("log: %s", log)
	}
}

// TestClubNameCanceled: a caller giving up ends its call at once and says
// nothing about the core: no warning, no pause; the next call asks again.
func TestClubNameCanceled(t *testing.T) {
	c, core, _, logs := clubSetup(t, 15*time.Second)
	release := core.HoldClub()
	defer release()
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan string)
	start := time.Now()
	go func() { first <- c.ClubName(ctx) }()
	waitClubCalls(t, core, 1)
	if got := c.ClubName(context.Background()); got != "" {
		t.Fatalf("while asking: %q", got)
	}
	cancel()
	if got := <-first; got != "" {
		t.Fatalf("canceled: %q", got)
	}
	if d := time.Since(start); d >= ClubTimeout {
		t.Fatalf("canceled call took %v", d)
	}
	release()
	if got := c.ClubName(context.Background()); got != fakecore.ClubName {
		t.Fatalf("after: %q", got)
	}
	if calls, _ := core.ClubCalls(); calls != 2 {
		t.Fatalf("%d calls", calls)
	}
	if log := logs.String(); log != "" {
		t.Fatalf("log: %s", log)
	}
}

// TestClubNamePauseFromEnd: a fetch that fails at ClubTimeout starts the
// pause ClubRetryAfter at its end, while the clock ran on during it.
func TestClubNamePauseFromEnd(t *testing.T) {
	c, core, clock, _ := clubSetup(t, 15*time.Second)
	release := core.HoldClub()
	defer release()
	first := make(chan string, 1)
	go func() { first <- c.ClubName(context.Background()) }()
	waitClubCalls(t, core, 1)
	clock.add(10 * time.Second)
	if got := <-first; got != "" {
		t.Fatalf("hanging core: %q", got)
	}
	release()
	clock.add(ClubRetryAfter - time.Second)
	if got := c.ClubName(context.Background()); got != "" {
		t.Fatalf("within ClubRetryAfter from the end: %q", got)
	}
	if calls, _ := core.ClubCalls(); calls != 1 {
		t.Fatalf("%d calls within ClubRetryAfter from the end", calls)
	}
	clock.add(time.Second)
	if got := c.ClubName(context.Background()); got != fakecore.ClubName {
		t.Fatalf("after ClubRetryAfter: %q", got)
	}
}

// panicTransport panics on every request.
type panicTransport struct{}

func (panicTransport) RoundTrip(*http.Request) (*http.Response, error) { panic("broken transport") }

// TestClubNameFetchingReset: every path of a fetch frees the next one, a
// panic of the transport included.
func TestClubNameFetchingReset(t *testing.T) {
	for _, tc := range []struct {
		name string
		prep func(*fakecore.Core, *Client) context.Context
	}{
		{"good", func(*fakecore.Core, *Client) context.Context { return context.Background() }},
		{"failed", func(core *fakecore.Core, _ *Client) context.Context {
			core.SetClubAnswer(http.StatusInternalServerError, "")
			return context.Background()
		}},
		{"caller gave up", func(*fakecore.Core, *Client) context.Context {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return ctx
		}},
		{"panic", func(_ *fakecore.Core, c *Client) context.Context {
			c.cfg.Client = &http.Client{Timeout: 15 * time.Second, Transport: panicTransport{}}
			return context.Background()
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, core, _, _ := clubSetup(t, 15*time.Second)
			ctx := tc.prep(core, c)
			func() {
				defer func() { _ = recover() }()
				c.ClubName(ctx)
			}()
			c.club.mu.Lock()
			fetching := c.club.fetching
			c.club.mu.Unlock()
			if fetching {
				t.Fatal("fetching stayed set")
			}
		})
	}
}

// waitClubCalls waits until the fake core counted n requests to the club
// route.
func waitClubCalls(t *testing.T, core *fakecore.Core, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if calls, _ := core.ClubCalls(); calls >= n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the core got no request %d", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
