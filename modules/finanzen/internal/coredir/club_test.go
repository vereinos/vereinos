package coredir

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/fakecore"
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

// TestClubNameTimeout: a core that hangs costs one time limit and gives "".
func TestClubNameTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	c := newClubClient(srv.URL, clock, &logs, 100*time.Millisecond)
	start := time.Now()
	if got := c.ClubName(context.Background()); got != "" {
		t.Fatalf("ClubName = %q", got)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v", d)
	}
	if !strings.Contains(logs.String(), "level=WARN") {
		t.Fatalf("log: %s", &logs)
	}
}
