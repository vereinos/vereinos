package coredir

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
)

type clubClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clubClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

func (c *clubClock) add(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.now = c.now.Add(d) }

func newClubClient(url string, clock *clubClock, logs *bytes.Buffer, timeout time.Duration) *Client {
	return New(Config{CoreURL: url, ClientID: "finanzen", ClientSecret: "secret", Client: &http.Client{Timeout: timeout},
		Now: clock.Now, Logger: slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))})
}

// TestClubName: the name of the fake core, cached for MaxAge, then
// revalidated with If-None-Match; a change is seen after MaxAge.
func TestClubName(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	c := newClubClient(core.URL(), clock, &logs, 5*time.Second)
	ctx := context.Background()
	if got := c.ClubName(ctx); got != fakecore.ClubName {
		t.Fatalf("ClubName = %q", got)
	}
	clock.add(MaxAge - time.Second)
	if got := c.ClubName(ctx); got != fakecore.ClubName {
		t.Fatalf("cached ClubName = %q", got)
	}
	if calls, _ := core.ClubCalls(); calls != 1 {
		t.Fatalf("%d calls within MaxAge", calls)
	}
	clock.add(time.Second)
	if got := c.ClubName(ctx); got != fakecore.ClubName {
		t.Fatalf("revalidated ClubName = %q", got)
	}
	if calls, nm := core.ClubCalls(); calls != 2 || nm != 1 {
		t.Fatalf("calls %d, 304 %d", calls, nm)
	}
	core.SetClubName("TSV <Muster> & Co")
	clock.add(MaxAge)
	if got := c.ClubName(ctx); got != "TSV <Muster> & Co" {
		t.Fatalf("changed ClubName = %q", got)
	}
	if logs.Len() != 0 {
		t.Fatalf("log: %s", &logs)
	}
}

// TestClubNameFailures: every failure is "" without a panic, the name
// of before included; 404 is only debug and asks again after MaxAge,
// other failures warn once per ClubWarnEvery and ask again after
// RetryAfter; the name is never logged.
func TestClubNameFailures(t *testing.T) {
	long := strings.Repeat("ä", MaxClubNameLen+1)
	for _, tc := range []struct {
		name   string
		set    func(*fakecore.Core)
		level  string
		reason string
		pause  time.Duration
	}{
		{"404, older core", func(c *fakecore.Core) { c.SetClubRoute(false) }, "DEBUG", "has no club name", MaxAge},
		{"500", func(c *fakecore.Core) { c.SetClubAnswer(http.StatusInternalServerError, "") }, "WARN", "status 500", RetryAfter},
		{"401", func(c *fakecore.Core) { c.SetClubAnswer(http.StatusUnauthorized, "") }, "WARN", "status 401", RetryAfter},
		{"broken JSON", func(c *fakecore.Core) { c.SetClubAnswer(0, `{"name":`) }, "WARN", "does not fit", RetryAfter},
		{"no name", func(c *fakecore.Core) { c.SetClubAnswer(0, `{"title":"TSV"}`) }, "WARN", "does not fit vos-club", RetryAfter},
		{"name not a string", func(c *fakecore.Core) { c.SetClubAnswer(0, `{"name":7}`) }, "WARN", "does not fit", RetryAfter},
		{"name too long", func(c *fakecore.Core) { c.SetClubAnswer(0, `{"name":"`+long+`"}`) }, "WARN", "does not fit vos-club", RetryAfter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
			clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
			var logs bytes.Buffer
			c := newClubClient(core.URL(), clock, &logs, 5*time.Second)
			ctx := context.Background()
			if got := c.ClubName(ctx); got != fakecore.ClubName {
				t.Fatalf("before: %q", got)
			}
			tc.set(core)
			clock.add(MaxAge)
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
			if strings.Count(log, "\n") != 1 && tc.level == "WARN" {
				t.Fatalf("not one warning in ClubWarnEvery:\n%s", log)
			}
			if !strings.Contains(log, "level="+tc.level) || !strings.Contains(log, tc.reason) {
				t.Fatalf("log:\n%s", log)
			}
			if strings.Contains(log, "Musterstadt") || strings.Contains(log, "secret") || strings.Contains(log, "ä") {
				t.Fatalf("log holds data:\n%s", log)
			}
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
// with the 15 s of the HTTP client in main.go, gives "" with a warning
// and is not asked again within RetryAfter.
func TestClubNameTimeout(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	t.Cleanup(core.HoldClub())
	clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	c := newClubClient(core.URL(), clock, &logs, 15*time.Second)
	start := time.Now()
	if got := c.ClubName(context.Background()); got != "" {
		t.Fatalf("ClubName = %q", got)
	}
	if d := time.Since(start); d < ClubTimeout || d > ClubTimeout+time.Second {
		t.Fatalf("took %v, want about %v", d, ClubTimeout)
	}
	if !strings.Contains(logs.String(), "level=WARN") {
		t.Fatalf("log: %s", &logs)
	}
	if got := c.ClubName(context.Background()); got != "" {
		t.Fatal(got)
	}
	if calls, _ := core.ClubCalls(); calls != 1 {
		t.Fatalf("%d calls within RetryAfter", calls)
	}
}

// TestClubNameConcurrent: while one call asks the core, the others do not
// wait and do not ask: they get "" at first, the name of before while it
// is revalidated.
func TestClubNameConcurrent(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	c := newClubClient(core.URL(), clock, &logs, 15*time.Second)
	for _, tc := range []struct {
		name   string
		before func()
		want   string
		calls  int
	}{
		{"first fetch", func() {}, "", 1},
		{"revalidation", func() { clock.add(MaxAge) }, fakecore.ClubName, 2},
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
	if logs.Len() != 0 {
		t.Fatalf("log: %s", &logs)
	}
}

// TestClubNameCanceled: a caller giving up ends its call at once and says
// nothing about the core: no warning, no pause; the next call asks again
// itself, the others did not wait for it.
func TestClubNameCanceled(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	release := core.HoldClub()
	defer release()
	clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	c := newClubClient(core.URL(), clock, &logs, 15*time.Second)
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
	if logs.Len() != 0 {
		t.Fatalf("log: %s", &logs)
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

// TestClubNamePauseFromEnd: a fetch that fails at ClubTimeout starts the
// pause RetryAfter at its end, while the clock ran on during it (AK 7).
func TestClubNamePauseFromEnd(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	release := core.HoldClub()
	defer release()
	clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	c := newClubClient(core.URL(), clock, &logs, 15*time.Second)
	first := make(chan string, 1)
	go func() { first <- c.ClubName(context.Background()) }()
	waitClubCalls(t, core, 1)
	clock.add(10 * time.Second)
	if got := <-first; got != "" {
		t.Fatalf("hanging core: %q", got)
	}
	release()
	clock.add(RetryAfter - time.Second)
	if got := c.ClubName(context.Background()); got != "" {
		t.Fatalf("within RetryAfter from the end: %q", got)
	}
	if calls, _ := core.ClubCalls(); calls != 1 {
		t.Fatalf("%d calls within RetryAfter from the end", calls)
	}
	clock.add(time.Second)
	if got := c.ClubName(context.Background()); got != fakecore.ClubName {
		t.Fatalf("after RetryAfter: %q", got)
	}
}

// TestClubNameFetchingReset: every path of a fetch frees the next one, a
// panic of the transport included (AK 7).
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
			c.cfg.Client = &http.Client{Timeout: 15 * time.Second, Transport: &panicky{}}
			return context.Background()
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
			clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
			var logs bytes.Buffer
			c := newClubClient(core.URL(), clock, &logs, 15*time.Second)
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
