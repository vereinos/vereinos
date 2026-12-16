package roles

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

	"github.com/vereinos/vereinos/modules/chat/internal/fakecore"
)

const secret = "roles-secret-Q7"

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newDirectory(t *testing.T) (*Directory, *fakecore.Core, *clock) {
	t.Helper()
	core := fakecore.New(t, "https://verein.example", "chat", secret)
	clk := &clock{now: time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)}
	d := New(Options{CoreURL: core.URL(), ClientID: "chat", ClientSecret: secret, Client: core.Server.Client(), Now: clk.Now})
	return d, core, clk
}

// captureLogs sends slog output to a buffer for the rest of the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var mu sync.Mutex
	buf := &bytes.Buffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(lockedWriter{&mu, buf}, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return buf
}

type lockedWriter struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

var trainer = fakecore.Role{ID: "trainer", Name: "Trainer", Members: []string{"sub-bob", "sub-ada"}}

func TestCacheAndETag(t *testing.T) {
	ctx := context.Background()
	d, core, clk := newDirectory(t)
	core.SetRoles(trainer, fakecore.Role{ID: "jugendwart", Name: "Jugendwart"})

	roles, at, ok := d.Snapshot(ctx)
	if !ok || len(roles) != 2 || roles[0].ID != "jugendwart" || len(roles[0].Members) != 0 ||
		roles[1].Name != "Trainer" || strings.Join(roles[1].Members, ",") != "sub-ada,sub-bob" || !at.Equal(clk.Now()) {
		t.Fatalf("roles %+v %v %v", roles, at, ok)
	}
	clk.advance(4 * time.Minute)
	if held, ok := d.Of(ctx, "sub-ada"); !ok || len(held) != 1 || held[0].ID != "trainer" {
		t.Fatalf("of %+v %v", held, ok)
	}
	if n := core.RolesFetches(); n != 1 {
		t.Fatalf("fetches %d, want 1", n)
	}
	// After 5 minutes: If-None-Match, 304, and a new time of success.
	clk.advance(time.Minute)
	if _, at2, ok := d.Snapshot(ctx); !ok || !at2.Equal(clk.Now()) {
		t.Fatalf("after 304: %v %v", at2, ok)
	}
	if n := core.RolesFetches(); n != 2 {
		t.Fatalf("fetches %d, want 2", n)
	}
}

// A role or holder not in the cache forces a fetch, at most every
// ForceInterval.
func TestLookupForces(t *testing.T) {
	ctx := context.Background()
	d, core, clk := newDirectory(t)
	core.SetRoles(trainer)
	if r, found, ok := d.Lookup(ctx, "trainer", "sub-ada"); !ok || !found || r.Name != "Trainer" {
		t.Fatalf("lookup %+v %v %v", r, found, ok)
	}
	core.SetRoles(fakecore.Role{ID: "trainer", Name: "Trainer", Members: []string{"sub-ada", "sub-bob", "sub-cem"}})
	if r, found, ok := d.Lookup(ctx, "trainer", "sub-cem"); !ok || !found || !r.Has("sub-cem") {
		t.Fatalf("new holder %+v %v %v", r, found, ok)
	}
	if n := core.RolesFetches(); n != 2 {
		t.Fatalf("fetches %d, want 2", n)
	}
	// Within ForceInterval an unknown role asks nobody.
	clk.advance(10 * time.Second)
	if _, found, ok := d.Lookup(ctx, "gibt-es-nicht", "sub-ada"); !ok || found {
		t.Fatalf("unknown role %v %v", found, ok)
	}
	if n := core.RolesFetches(); n != 2 {
		t.Fatalf("fetches %d, want 2", n)
	}
	clk.advance(ForceInterval)
	d.Lookup(ctx, "gibt-es-nicht", "sub-ada")
	if n := core.RolesFetches(); n != 3 {
		t.Fatalf("fetches %d, want 3", n)
	}
}

// Without the permission, with errors of the core or a timeout the roles
// are not available; a lasting failure is logged once, without secret.
func TestUnavailable(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		setup func(*fakecore.Core)
	}{
		{"403 without permission", func(c *fakecore.Core) {}},
		{"500", func(c *fakecore.Core) { c.SetRoles(trainer); c.SetRolesStatus(http.StatusInternalServerError) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLogs(t)
			d, core, clk := newDirectory(t)
			tc.setup(core)
			for range 3 {
				if _, _, ok := d.Snapshot(ctx); ok {
					t.Fatal("available")
				}
				if _, ok := d.Of(ctx, "sub-ada"); ok {
					t.Fatal("of available")
				}
				clk.advance(Interval)
			}
			if n := core.RolesFetches(); n != 3 {
				t.Errorf("fetches %d", n)
			}
			if n := strings.Count(logs.String(), "roles: fetch failed"); n != 1 {
				t.Errorf("%d log lines:\n%s", n, logs)
			}
			if strings.Contains(logs.String(), secret) {
				t.Errorf("secret in log:\n%s", logs)
			}
		})
	}
}

func TestTimeout(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "chat", secret)
	core.SetRoles(trainer)
	core.SetRolesDelay(time.Second)
	client := core.Server.Client()
	client.Timeout = 50 * time.Millisecond
	d := New(Options{CoreURL: core.URL(), ClientID: "chat", ClientSecret: secret, Client: client})
	if _, _, ok := d.Snapshot(context.Background()); ok {
		t.Fatal("available after a timeout")
	}
}

// After MaxAge without success the roles are dropped.
func TestMaxAge(t *testing.T) {
	ctx := context.Background()
	d, core, clk := newDirectory(t)
	core.SetRoles(trainer)
	if _, _, ok := d.Snapshot(ctx); !ok {
		t.Fatal("not available")
	}
	core.SetRolesStatus(http.StatusBadGateway)
	clk.advance(10 * time.Minute)
	if _, _, ok := d.Snapshot(ctx); !ok {
		t.Fatal("dropped too early")
	}
	clk.advance(6 * time.Minute)
	if _, _, ok := d.Snapshot(ctx); ok {
		t.Fatal("still available after MaxAge")
	}
	core.SetRolesStatus(0)
	clk.advance(Interval)
	if _, _, ok := d.Snapshot(ctx); !ok {
		t.Fatal("not back")
	}
}

// Invalidate drops the roles; the next access fetches at once, and a
// fetch running at the time is discarded.
func TestInvalidate(t *testing.T) {
	ctx := context.Background()
	d, core, _ := newDirectory(t)
	core.SetRoles(trainer)
	d.Snapshot(ctx)
	core.SetRoles(fakecore.Role{ID: "trainer", Name: "Trainer", Members: []string{"sub-bob"}})
	d.Invalidate()
	roles, _, ok := d.Snapshot(ctx)
	if !ok || len(roles) != 1 || roles[0].Has("sub-ada") {
		t.Fatalf("after invalidate %+v %v", roles, ok)
	}
	var nilDir *Directory
	nilDir.Invalidate()

	core.SetRolesDelay(200 * time.Millisecond)
	d.Invalidate()
	done := make(chan struct{})
	go func() { defer close(done); d.Snapshot(ctx) }()
	for core.RolesFetches() < 3 {
		time.Sleep(5 * time.Millisecond)
	}
	d.Invalidate()
	<-done
	core.SetRolesDelay(0)
	d.mu.Lock()
	stale, gotRoles := d.stale, d.roles
	d.mu.Unlock()
	if !stale || gotRoles != nil {
		t.Fatalf("a fetch begun before Invalidate was kept: %v %v", stale, gotRoles)
	}
}

func TestBadBodies(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		body string
	}{
		{"not JSON", "<html>"},
		{"no roles", `{"members":[]}`},
		{"too large", `{"roles":[{"id":"x","name":"` + strings.Repeat("a", MaxBody) + `"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)
			d := New(Options{CoreURL: srv.URL, ClientID: "chat", ClientSecret: secret, Client: srv.Client()})
			if _, _, ok := d.Snapshot(ctx); ok {
				t.Fatal("available")
			}
		})
	}
}

// Duplicates and empty entries from a broken core do not break the
// sorting the lookups rely on.
func TestNormalises(t *testing.T) {
	ctx := context.Background()
	d, core, _ := newDirectory(t)
	core.SetRoles(fakecore.Role{ID: "b", Members: []string{"y", "", "x", "y"}}, fakecore.Role{ID: ""}, fakecore.Role{ID: "a"})
	roles, _, ok := d.Snapshot(ctx)
	if !ok || len(roles) != 2 || roles[0].ID != "a" || strings.Join(roles[1].Members, ",") != "x,y" {
		t.Fatalf("%+v %v", roles, ok)
	}
	if r, found, _ := d.Lookup(ctx, "b", "x"); !found || !r.Has("y") || r.Has("") {
		t.Fatalf("lookup %+v %v", r, found)
	}
}

func TestWithoutCoreURL(t *testing.T) {
	d := New(Options{})
	if _, _, ok := d.Snapshot(context.Background()); ok {
		t.Fatal("available without core")
	}
}
