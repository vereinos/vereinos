package directory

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

const secret = "directory-secret-Q7"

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
	clk := &clock{now: time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)}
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

func TestCacheAndETag(t *testing.T) {
	ctx := context.Background()
	d, core, clk := newDirectory(t)
	core.SetMembers(fakecore.Member{Sub: "sub-ada", Name: "Ada"}, fakecore.Member{Sub: "sub-bob", Name: "Bob"})

	people, ok := d.People(ctx)
	if !ok || len(people) != 2 || people[0] != (Person{"sub-ada", "Ada"}) {
		t.Fatalf("people %+v %v", people, ok)
	}
	// Within 5 minutes nothing goes to the core.
	clk.advance(4 * time.Minute)
	if name, found, ok := d.Name(ctx, "sub-bob"); !ok || !found || name != "Bob" {
		t.Fatalf("name %q %v %v", name, found, ok)
	}
	if n := core.MembersFetches(); n != 1 {
		t.Fatalf("%d fetches within 5 minutes", n)
	}
	// After that with If-None-Match; 304 keeps the data.
	clk.advance(time.Minute)
	if _, ok := d.People(ctx); !ok {
		t.Fatal("not available after 304")
	}
	inm := core.IfNoneMatch()
	if len(inm) != 2 || inm[0] != "" || inm[1] == "" {
		t.Fatalf("If-None-Match %q", inm)
	}
	// 304 counts as success: still available 14 minutes later.
	clk.advance(14 * time.Minute)
	core.SetMembersStatus(http.StatusInternalServerError)
	if people, ok := d.People(ctx); !ok || len(people) != 2 {
		t.Fatalf("after 14 minutes: %+v %v", people, ok)
	}
	if n := core.MembersFetches(); n != 3 {
		t.Fatalf("%d fetches", n)
	}
	// A changed directory replaces the data, gone accounts disappear.
	core.SetMembersStatus(0)
	core.SetMembers(fakecore.Member{Sub: "sub-bob", Name: "Robert"})
	clk.advance(Interval)
	if people, ok := d.People(ctx); !ok || len(people) != 1 || people[0].Name != "Robert" {
		t.Fatalf("after change: %+v %v", people, ok)
	}
	if _, found, _ := d.Name(ctx, "sub-ada"); found {
		t.Fatal("gone account still found")
	}
}

func TestJoinedFetches(t *testing.T) {
	d, core, _ := newDirectory(t)
	core.SetMembers(fakecore.Member{Sub: "sub-ada", Name: "Ada"})
	core.SetMembersDelay(100 * time.Millisecond)
	var wg sync.WaitGroup
	oks := make([]bool, 10)
	for i := range oks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, oks[i] = d.People(context.Background())
		}()
	}
	wg.Wait()
	for i, ok := range oks {
		if !ok {
			t.Fatalf("caller %d: not available", i)
		}
	}
	if n := core.MembersFetches(); n != 1 {
		t.Fatalf("%d fetches for 10 callers", n)
	}
}

func TestUnavailable(t *testing.T) {
	ctx := context.Background()
	logs := captureLogs(t)

	t.Run("no permission", func(t *testing.T) {
		d, core, _ := newDirectory(t)
		core.RemoveDirectory()
		if _, ok := d.People(ctx); ok {
			t.Fatal("available with 403")
		}
		if found, ok := d.Check(ctx, []string{"x"}); ok || found {
			t.Fatal("check available with 403")
		}
	})
	t.Run("wrong secret", func(t *testing.T) {
		core := fakecore.New(t, "https://verein.example", "chat", secret)
		core.SetMembers(fakecore.Member{Sub: "a", Name: "Ada"})
		d := New(Options{CoreURL: core.URL(), ClientID: "chat", ClientSecret: "other", Client: core.Server.Client()})
		if _, ok := d.People(ctx); ok {
			t.Fatal("available with 401")
		}
	})
	t.Run("core gone for 15 minutes", func(t *testing.T) {
		d, core, clk := newDirectory(t)
		core.SetMembers(fakecore.Member{Sub: "sub-ada", Name: "Ada Geheimname"})
		if _, ok := d.People(ctx); !ok {
			t.Fatal("not available")
		}
		core.SetMembersStatus(http.StatusBadGateway)
		clk.advance(MaxAge)
		if _, ok := d.People(ctx); !ok {
			t.Fatal("not available after exactly 15 minutes")
		}
		clk.advance(time.Second)
		if _, ok := d.People(ctx); ok {
			t.Fatal("available after more than 15 minutes without success")
		}
		d.mu.Lock()
		dropped := d.names == nil && d.people == nil
		d.mu.Unlock()
		if !dropped {
			t.Fatal("names kept after 15 minutes")
		}
	})
	t.Run("too large", func(t *testing.T) {
		big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"members":[{"sub":"a","name":"` + strings.Repeat("x", MaxBody) + `"}]}`))
		}))
		defer big.Close()
		d := New(Options{CoreURL: big.URL, ClientID: "chat", ClientSecret: secret})
		if _, ok := d.People(ctx); ok {
			t.Fatal("available with a body over 4 MiB")
		}
	})
	t.Run("not configured", func(t *testing.T) {
		d := New(Options{})
		if _, ok := d.People(ctx); ok || d.Fetches() != 0 {
			t.Fatal("available without core")
		}
	})

	out := logs.String()
	if !strings.Contains(out, "directory: fetch failed") {
		t.Fatalf("no log line: %s", out)
	}
	for _, leak := range []string{secret, "Ada", "Geheimname", "sub-ada"} {
		if strings.Contains(out, leak) {
			t.Fatalf("log holds %q: %s", leak, out)
		}
	}
}

func TestCheckForcesFetch(t *testing.T) {
	ctx := context.Background()
	d, core, clk := newDirectory(t)
	core.SetMembers(fakecore.Member{Sub: "sub-ada", Name: "Ada"})
	if found, ok := d.Check(ctx, []string{"sub-ada"}); !found || !ok {
		t.Fatal("ada not found")
	}
	// A brand-new account: the check fetches again at once.
	core.SetMembers(fakecore.Member{Sub: "sub-ada", Name: "Ada"}, fakecore.Member{Sub: "sub-new", Name: "Neu"})
	clk.advance(time.Second)
	if found, ok := d.Check(ctx, []string{"sub-ada", "sub-new"}); !found || !ok {
		t.Fatal("new account not found")
	}
	if n := core.MembersFetches(); n != 2 {
		t.Fatalf("%d fetches", n)
	}
	// Unknown subjects force at most one fetch per 30 seconds.
	for range 5 {
		if found, ok := d.Check(ctx, []string{"sub-nobody"}); found || !ok {
			t.Fatal("unknown subject found")
		}
	}
	if n := core.MembersFetches(); n != 2 {
		t.Fatalf("%d fetches within 30 s of the forced one", n)
	}
	clk.advance(ForceInterval)
	d.Check(ctx, []string{"sub-nobody"})
	if n := core.MembersFetches(); n != 3 {
		t.Fatalf("%d fetches after 30 s", n)
	}
	// An empty list needs no fetch and is found.
	if found, ok := d.Check(ctx, nil); !found || !ok {
		t.Fatal("empty list")
	}
}

// Acceptance 6: after Invalidate the old name is gone without a fetch
// in between, and the next access fetches without If-None-Match, once,
// though Interval has not passed.
func TestInvalidate(t *testing.T) {
	ctx := context.Background()
	d, core, clk := newDirectory(t)
	core.SetMembers(fakecore.Member{Sub: "sub-ada", Name: "Ada"}, fakecore.Member{Sub: "sub-bob", Name: "Bob"})
	if name, found, ok := d.Name(ctx, "sub-ada"); !ok || !found || name != "Ada" {
		t.Fatalf("name %q %v %v", name, found, ok)
	}
	d.Invalidate()
	core.SetMembersStatus(http.StatusInternalServerError)
	if name, found, ok := d.Name(ctx, "sub-ada"); ok || found || name != "" {
		t.Fatalf("after Invalidate: %q %v %v", name, found, ok)
	}
	if n := core.MembersFetches(); n != 2 {
		t.Fatalf("%d fetches, want 2", n)
	}
	// The failed fetch used the one extra fetch; the throttling holds.
	clk.advance(time.Minute)
	if _, ok := d.People(ctx); ok {
		t.Fatal("available without a successful fetch")
	}
	if n := core.MembersFetches(); n != 2 {
		t.Fatalf("%d fetches within Interval, want 2", n)
	}
	// Another Invalidate (another erase) allows one fetch again.
	core.SetMembersStatus(0)
	core.SetMembers(fakecore.Member{Sub: "sub-bob", Name: "Bob"})
	d.Invalidate()
	if _, found, ok := d.Name(ctx, "sub-ada"); !ok || found {
		t.Fatalf("erased name: found %v ok %v", found, ok)
	}
	if name, found, _ := d.Name(ctx, "sub-bob"); !found || name != "Bob" {
		t.Fatalf("bob: %q %v", name, found)
	}
	if inm := core.IfNoneMatch(); len(inm) != 3 || inm[1] != "" || inm[2] != "" {
		t.Fatalf("If-None-Match %q", inm)
	}
	var nilDir *Directory
	nilDir.Invalidate()
}

// A fetch that was running when Invalidate came is discarded.
func TestInvalidateDuringFetch(t *testing.T) {
	ctx := context.Background()
	d, core, _ := newDirectory(t)
	core.SetMembers(fakecore.Member{Sub: "sub-ada", Name: "Ada"})
	core.SetMembersDelay(100 * time.Millisecond)
	done := make(chan struct{})
	go func() {
		d.People(ctx)
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for d.Fetches() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no fetch")
		}
		time.Sleep(time.Millisecond)
	}
	d.Invalidate()
	<-done
	core.SetMembersDelay(0)
	core.SetMembers(fakecore.Member{Sub: "sub-bob", Name: "Bob"})
	if _, found, ok := d.Name(ctx, "sub-ada"); !ok || found {
		t.Fatalf("name from the discarded fetch: found %v ok %v", found, ok)
	}
	if n := core.MembersFetches(); n != 2 {
		t.Fatalf("%d fetches, want 2", n)
	}
}
