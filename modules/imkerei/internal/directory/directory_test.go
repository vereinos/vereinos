package directory

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/sdk/vosconform"
)

const (
	clientID = "imkerei"
	secret   = "s3cret+/=with:colon"
)

// fakeCore serves the member directory like the core does.
type fakeCore struct {
	t   *testing.T
	srv *httptest.Server

	mu      sync.Mutex
	members []map[string]string
	status  int // answer instead of the directory, 0 for none
	// helpers is the helper directory; helperStatus and helperBody, if
	// set, its answer instead; helperSlow makes it wait until the
	// request ends.
	helpers      []map[string]any
	helperStatus int
	helperBody   string
	helperSlow   bool
	helperCalls  int
	// helperConditional counts helper calls with If-None-Match.
	helperConditional int
	// down closes every connection without an answer, like the core
	// when it is not running.
	down  bool
	calls int
	// conditional counts calls with If-None-Match.
	conditional int
	notModified int
	badAuth     int
	// hold makes the handler wait until it is closed.
	hold chan struct{}
}

func newFakeCore(t *testing.T) *fakeCore {
	f := &fakeCore{t: t, members: []map[string]string{{"sub": "s-anna", "name": "Anna"}, {"sub": "s-bernd", "name": "Bernd"}},
		helpers: []map[string]any{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeCore) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	hold := f.hold
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	if r.URL.Path == HelpersPath {
		f.serveHelpers(w, r)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.down {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = conn.Close()
		}
		return
	}
	if r.Method != http.MethodGet || r.URL.Path != Path || r.URL.RawQuery != "" {
		f.t.Errorf("request %s %s", r.Method, r.URL)
	}
	id, sec, ok := r.BasicAuth()
	id, _ = url.QueryUnescape(id)
	sec, _ = url.QueryUnescape(sec)
	if !ok || id != clientID || sec != secret {
		f.badAuth++
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		_, _ = w.Write([]byte(`{"error":"forbidden"}`))
		return
	}
	body, _ := json.Marshal(map[string]any{"members": f.members})
	sum := sha256.Sum256(body)
	etag := `"` + base64.RawURLEncoding.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", etag)
	if inm := r.Header.Get("If-None-Match"); inm != "" {
		f.conditional++
		if inm == etag {
			f.notModified++
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// authorized checks the client credentials like the core.
func authorized(r *http.Request) bool {
	id, sec, ok := r.BasicAuth()
	id, _ = url.QueryUnescape(id)
	sec, _ = url.QueryUnescape(sec)
	return ok && id == clientID && sec == secret
}

// serveHelpers serves the helper directory like the core does.
func (f *fakeCore) serveHelpers(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.helperCalls++
	slow, down := f.helperSlow, f.down
	f.mu.Unlock()
	if slow {
		<-r.Context().Done()
		return
	}
	if down {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = conn.Close()
		}
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Method != http.MethodGet || r.URL.RawQuery != "" {
		f.t.Errorf("request %s %s", r.Method, r.URL)
	}
	if !authorized(r) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if f.helperStatus != 0 {
		w.WriteHeader(f.helperStatus)
		_, _ = w.Write([]byte(`{"error":"forbidden"}`))
		return
	}
	if f.helperBody != "" {
		_, _ = w.Write([]byte(f.helperBody))
		return
	}
	body, _ := json.Marshal(map[string]any{"helpers": f.helpers})
	if err := vosconform.ValidateHelpers(body); err != nil {
		f.t.Errorf("fake helper directory: %v", err)
	}
	sum := sha256.Sum256(body)
	etag := `"` + base64.RawURLEncoding.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", etag)
	if inm := r.Header.Get("If-None-Match"); inm != "" {
		f.helperConditional++
		if inm == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

func (f *fakeCore) set(fn func(f *fakeCore)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *fakeCore) count() (calls, conditional, notModified int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, f.conditional, f.notModified
}

type testClient struct {
	*Client
	now        time.Time
	mu         sync.Mutex
	reconciled []map[string]bool
	// lastSnap is the snapshot of the last reconciliation.
	lastSnap *Snapshot
	failWith error
	logs     *bytes.Buffer
}

func newTestClient(t *testing.T, core *fakeCore) *testClient {
	tc := &testClient{now: time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC), logs: &bytes.Buffer{}}
	tc.Client = New(Config{
		CoreURL: core.srv.URL + "/", ClientID: clientID, ClientSecret: secret, Client: core.srv.Client(),
		Now: func() time.Time {
			tc.mu.Lock()
			defer tc.mu.Unlock()
			return tc.now
		},
		Logger: slog.New(slog.NewTextHandler(&lockedWriter{w: tc.logs}, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Reconcile: func(_ context.Context, snap *Snapshot) error {
			tc.mu.Lock()
			defer tc.mu.Unlock()
			if tc.failWith != nil {
				return tc.failWith
			}
			seen := map[string]bool{}
			for _, sub := range []string{"s-anna", "s-bernd", "s-clara"} {
				seen[sub] = snap.Known(sub)
			}
			tc.reconciled = append(tc.reconciled, seen)
			tc.lastSnap = snap
			return nil
		},
	})
	return tc
}

func (tc *testClient) advance(d time.Duration) {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	tc.now = tc.now.Add(d)
}

type lockedWriter struct {
	mu sync.Mutex
	w  *bytes.Buffer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func TestFetchAndCache(t *testing.T) {
	core := newFakeCore(t)
	c := newTestClient(t, core)
	ctx := context.Background()

	snap, ok := c.Current(ctx)
	if !ok {
		t.Fatal("directory not fresh after the first fetch")
	}
	if name, found := snap.Name("s-anna"); !found || name != "Anna" {
		t.Fatalf("Anna: %q %v", name, found)
	}
	if calls, _, _ := core.count(); calls != 1 || core.badAuth != 0 {
		t.Fatalf("calls %d, bad auth %d", calls, core.badAuth)
	}
	// Within RefreshEvery: no second fetch.
	c.advance(RefreshEvery - time.Second)
	if _, ok := c.Current(ctx); !ok {
		t.Fatal("not fresh")
	}
	if calls, _, _ := core.count(); calls != 1 {
		t.Fatalf("calls within %v: %d", RefreshEvery, calls)
	}
	// Then a conditional fetch; 304 keeps the list.
	c.advance(time.Second)
	snap2, ok := c.Current(ctx)
	if calls, cond, nm := core.count(); calls != 2 || cond != 1 || nm != 1 {
		t.Fatalf("calls %d, conditional %d, not modified %d", calls, cond, nm)
	}
	if !ok || snap2 != snap || !snap2.Has("s-bernd") {
		t.Fatal("304 lost the list")
	}
	if len(c.reconciled) != 2 || !c.reconciled[1]["s-anna"] || c.reconciled[1]["s-clara"] {
		t.Fatalf("reconciled %v", c.reconciled)
	}
	// A changed directory comes in full.
	core.set(func(f *fakeCore) { f.members = f.members[:1] })
	c.advance(RefreshEvery)
	snap3, _ := c.Current(ctx)
	if snap3.Has("s-bernd") || !snap3.Has("s-anna") {
		t.Fatal("new directory not taken")
	}
	if last := c.reconciled[len(c.reconciled)-1]; last["s-bernd"] {
		t.Fatalf("reconciled with Bernd present: %v", last)
	}
	members := snap.Members("s-anna")
	if len(members) != 1 || members[0] != (Member{"s-bernd", "Bernd"}) {
		t.Fatalf("members without Anna: %v", members)
	}
}

func TestParallelFetchIsOne(t *testing.T) {
	core := newFakeCore(t)
	hold := make(chan struct{})
	core.set(func(f *fakeCore) { f.hold = hold })
	c := newTestClient(t, core)
	var wg sync.WaitGroup
	fresh := make(chan bool, 10)
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, ok := c.Current(context.Background())
			fresh <- ok
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(hold)
	wg.Wait()
	close(fresh)
	for ok := range fresh {
		if !ok {
			t.Error("a caller got no directory")
		}
	}
	if calls, _, _ := core.count(); calls != 1 {
		t.Fatalf("10 parallel callers made %d fetches", calls)
	}
}

func TestFailClosed(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(*fakeCore)
	}{
		{"core gone", func(f *fakeCore) { f.down = true }},
		{"500", func(f *fakeCore) { f.status = http.StatusInternalServerError }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := newFakeCore(t)
			c := newTestClient(t, core)
			ctx := context.Background()
			if _, ok := c.Current(ctx); !ok {
				t.Fatal("not fresh at first")
			}
			core.set(tc.fail)
			// Failed fetches keep the last directory for MaxAge.
			c.advance(RefreshEvery)
			if _, ok := c.Current(ctx); !ok {
				t.Fatal("not fresh after one failed fetch")
			}
			c.advance(MaxAge - RefreshEvery)
			if _, ok := c.Current(ctx); !ok {
				t.Fatal("not fresh at MaxAge")
			}
			c.advance(time.Second)
			if snap, ok := c.Current(ctx); ok || snap != nil {
				t.Fatalf("after MaxAge: fresh %v, names still in memory %v", ok, snap != nil)
			}
			if c.memberTag != "" || c.helperTag != "" {
				t.Fatal("ETag kept after MaxAge")
			}
			if _, _, err := c.FindFor(ctx, "s-bernd", "s-anna"); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("FindFor without a fresh directory: %v", err)
			}
			// The core is back: fresh again, with a full answer.
			core.set(func(f *fakeCore) { f.status, f.down = 0, false })
			_, conditional, _ := core.count()
			c.advance(RefreshEvery)
			if snap, ok := c.Current(ctx); !ok || !snap.Has("s-anna") {
				t.Fatal("not fresh after the core came back")
			}
			if _, now, _ := core.count(); now != conditional {
				t.Fatal("If-None-Match with a dropped ETag")
			}
		})
	}
	// 401 or 403: the core refuses the module, the directory goes at once.
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			core := newFakeCore(t)
			c := newTestClient(t, core)
			ctx := context.Background()
			if _, ok := c.Current(ctx); !ok {
				t.Fatal("not fresh at first")
			}
			core.set(func(f *fakeCore) { f.status = status })
			c.advance(RefreshEvery)
			if snap, ok := c.Current(ctx); ok || snap != nil {
				t.Fatalf("after %d: fresh %v, names still in memory %v", status, ok, snap != nil)
			}
			if c.memberTag != "" || c.helperTag != "" {
				t.Fatalf("ETag kept after %d", status)
			}
			if _, _, err := c.FindFor(ctx, "s-bernd", "s-anna"); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("FindFor after %d: %v", status, err)
			}
			core.set(func(f *fakeCore) { f.status = 0 })
			c.advance(RefreshEvery)
			if snap, ok := c.Current(ctx); !ok || !snap.Has("s-anna") {
				t.Fatal("not fresh after the core came back")
			}
		})
	}
	// Run drops an old directory without a request (and without a fetch).
	t.Run("expires without requests", func(t *testing.T) {
		core := newFakeCore(t)
		c := newTestClient(t, core)
		if _, ok := c.Current(context.Background()); !ok {
			t.Fatal("not fresh at first")
		}
		calls, _, _ := core.count()
		c.advance(MaxAge)
		c.current()
		if c.snap == nil {
			t.Fatal("dropped at MaxAge")
		}
		c.advance(time.Second)
		c.current()
		if c.snap != nil || c.memberTag != "" || c.helperTag != "" {
			t.Fatal("directory kept after MaxAge")
		}
		if now, _, _ := core.count(); now != calls {
			t.Fatal("expiring fetched")
		}
	})
	t.Run("403 from the start", func(t *testing.T) {
		core := newFakeCore(t)
		core.set(func(f *fakeCore) { f.status = http.StatusForbidden })
		c := newTestClient(t, core)
		if _, ok := c.Current(context.Background()); ok {
			t.Fatal("fresh without any successful fetch")
		}
	})
	t.Run("not configured", func(t *testing.T) {
		var c *Client
		if snap, ok := c.Current(context.Background()); ok || snap != nil {
			t.Fatal("nil client is fresh")
		}
		if _, _, err := c.FindFor(context.Background(), "s-bernd", "s-anna"); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("nil client FindFor: %v", err)
		}
		c.Run(context.Background())
	})
	t.Run("reconcile fails", func(t *testing.T) {
		core := newFakeCore(t)
		c := newTestClient(t, core)
		c.failWith = errors.New("disk full")
		if _, ok := c.Current(context.Background()); ok {
			t.Fatal("fresh although the shares were not reconciled")
		}
	})
}

func TestFindForcesFetch(t *testing.T) {
	core := newFakeCore(t)
	c := newTestClient(t, core)
	ctx := context.Background()
	if _, ok, err := c.FindFor(ctx, "s-bernd", "s-anna"); !ok || err != nil {
		t.Fatalf("Anna: %v %v", ok, err)
	}
	// Clara joins the club; her sub is unknown and forces a fetch, but
	// only once per ForceEvery.
	core.set(func(f *fakeCore) { f.members = append(f.members, map[string]string{"sub": "s-clara", "name": "Clara"}) })
	c.advance(ForceEvery - time.Second)
	if _, ok, err := c.FindFor(ctx, "s-anna", "s-clara"); ok || err != nil {
		t.Fatalf("Clara before ForceEvery: %v %v", ok, err)
	}
	if calls, _, _ := core.count(); calls != 1 {
		t.Fatalf("calls: %d", calls)
	}
	c.advance(time.Second)
	name, ok, err := c.FindFor(ctx, "s-anna", "s-clara")
	if !ok || err != nil || name != "Clara" {
		t.Fatalf("Clara after ForceEvery: %q %v %v", name, ok, err)
	}
	if _, ok, _ := c.FindFor(ctx, "s-anna", "s-nobody"); ok {
		t.Fatal("unknown sub found")
	}
	if calls, _, _ := core.count(); calls != 2 {
		t.Fatalf("calls: %d", calls)
	}
}

func TestBadAnswers(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"too large", `{"members":[{"sub":"s","name":"` + strings.Repeat("a", MaxBody) + `"}]}`},
		{"no members", `{}`},
		{"empty sub", `{"members":[{"sub":"","name":"x"}]}`},
		{"not JSON", `members`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c := New(Config{CoreURL: srv.URL, ClientID: clientID, ClientSecret: secret, Client: srv.Client()})
			if _, ok := c.Current(context.Background()); ok {
				t.Fatal("bad answer accepted")
			}
		})
	}
}

// TestLogs: failures are logged with status or error, never with
// credentials, subjects or names.
func TestLogs(t *testing.T) {
	core := newFakeCore(t)
	c := newTestClient(t, core)
	ctx := context.Background()
	c.Current(ctx)
	core.set(func(f *fakeCore) { f.status = http.StatusForbidden })
	c.advance(RefreshEvery)
	c.Current(ctx)
	c.advance(ForceEvery)
	c.FindFor(ctx, "s-anna", "s-clara")
	logs := c.logs.String()
	if !strings.Contains(logs, "403") {
		t.Errorf("log lacks the status: %s", logs)
	}
	basic := base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(clientID) + ":" + url.QueryEscape(secret)))
	for _, word := range []string{secret, url.QueryEscape(secret), basic, "s-anna", "s-bernd", "s-clara", "Anna", "Bernd"} {
		if strings.Contains(logs, word) {
			t.Errorf("log holds %q", word)
		}
	}
}

// helperPairs are the pairs of the fake core: Anna is the host of Bernd
// (a member) and the guest Tom, Clara of the guests Gina and Tom.
var helperPairs = []map[string]any{
	{"host": "s-anna", "sub": "s-bernd", "name": "Bernd", "guest": false},
	{"host": "s-anna", "sub": "s-tom", "name": "Tom", "guest": true},
	{"host": "s-clara", "sub": "s-gina", "name": "Gina", "guest": true},
	{"host": "s-clara", "sub": "s-tom", "name": "Tom", "guest": true},
}

func TestHelpers(t *testing.T) {
	core := newFakeCore(t)
	core.set(func(f *fakeCore) { f.helpers = helperPairs })
	c := newTestClient(t, core)
	ctx := context.Background()
	snap, ok := c.Current(ctx)
	if !ok {
		t.Fatal("not fresh")
	}
	if got, want := snap.Helpers("s-anna"), []Helper{{"s-bernd", "Bernd", false}, {"s-tom", "Tom", true}}; !slices.Equal(got, want) {
		t.Errorf("helpers of Anna: %+v", got)
	}
	if got, want := snap.Helpers("s-clara"), []Helper{{"s-gina", "Gina", true}, {"s-tom", "Tom", true}}; !slices.Equal(got, want) {
		t.Errorf("helpers of Clara: %+v", got)
	}
	if got := snap.Helpers("s-bernd"); got == nil || len(got) != 0 {
		t.Errorf("helpers of Bernd: %#v", got)
	}
	for _, tc := range []struct {
		host, sub string
		want      bool
	}{
		{"s-anna", "s-tom", true},
		{"s-anna", "s-bernd", true},
		{"s-anna", "s-gina", false}, // a guest of Clara
		{"s-bernd", "s-anna", true}, // a member
		{"s-bernd", "s-tom", false},
		{"s-anna", "s-nobody", false},
	} {
		if got := snap.Allowed(tc.host, tc.sub); got != tc.want {
			t.Errorf("Allowed(%s, %s) = %v", tc.host, tc.sub, got)
		}
	}
	if name, ok := snap.Name("s-gina"); !ok || name != "Gina" {
		t.Errorf("name of a guest: %q %v", name, ok)
	}
	if snap.Has("s-gina") || !snap.Known("s-gina") || snap.Known("s-nobody") {
		t.Error("Has or Known of a guest")
	}
	if !c.lastSnap.Known("s-tom") {
		t.Error("reconciled without the helpers")
	}
	// A guest the core lists twice for one host shows once.
	twice := newSnapshot(map[string]string{}, []helperEntry{{"h", "g", "Gast", true}, {"h", "g", "Gast", true}})
	if got := twice.Helpers("h"); len(got) != 1 {
		t.Errorf("one guest twice: %+v", got)
	}
	// 304 for both keeps the snapshot.
	c.advance(RefreshEvery)
	if again, _ := c.Current(ctx); again != snap {
		t.Error("304 for both made a new snapshot")
	}
	core.mu.Lock()
	cond := core.helperConditional
	core.mu.Unlock()
	if cond != 1 {
		t.Errorf("conditional helper calls: %d", cond)
	}
	// A new pair comes with the next fetch, the members stay.
	core.set(func(f *fakeCore) { f.helpers = helperPairs[:1] })
	c.advance(RefreshEvery)
	snap, _ = c.Current(ctx)
	if snap.Allowed("s-anna", "s-tom") || !snap.Has("s-anna") {
		t.Error("changed helpers not taken")
	}
	// FindFor: a guest of another host is not found, the own one is.
	if _, ok, err := c.FindFor(ctx, "s-anna", "s-gina"); ok || err != nil {
		t.Errorf("guest of Clara for Anna: %v %v", ok, err)
	}
	core.set(func(f *fakeCore) { f.helpers = helperPairs })
	c.advance(ForceEvery)
	if name, ok, err := c.FindFor(ctx, "s-anna", "s-tom"); !ok || err != nil || name != "Tom" {
		t.Errorf("own guest after a forced fetch: %q %v %v", name, ok, err)
	}
}

// TestHelperFailures: the directory is fresh only when both lists come.
// 403 and 404 for the helpers mean "no helpers" (core.helpers.read not
// confirmed, or an older core): members still count.
func TestHelperFailures(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fail  func(*fakeCore)
		fresh bool
	}{
		{"401", func(f *fakeCore) { f.helperStatus = http.StatusUnauthorized }, false},
		{"500", func(f *fakeCore) { f.helperStatus = http.StatusInternalServerError }, false},
		{"502", func(f *fakeCore) { f.helperStatus = http.StatusBadGateway }, false},
		{"timeout", func(f *fakeCore) { f.helperSlow = true }, false},
		{"not JSON", func(f *fakeCore) { f.helperBody = `helpers` }, false},
		{"no helpers", func(f *fakeCore) { f.helperBody = `{}` }, false},
		{"empty sub", func(f *fakeCore) { f.helperBody = `{"helpers":[{"host":"s-anna","sub":"","name":"x","guest":true}]}` }, false},
		{"403", func(f *fakeCore) { f.helperStatus = http.StatusForbidden }, true},
		{"404", func(f *fakeCore) { f.helperStatus = http.StatusNotFound }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := newFakeCore(t)
			core.set(func(f *fakeCore) { f.helpers = helperPairs })
			core.set(tc.fail)
			c := newTestClient(t, core)
			client := *core.srv.Client()
			client.Timeout = 200 * time.Millisecond
			c.cfg.Client = &client
			ctx := context.Background()
			snap, ok := c.Current(ctx)
			if ok != tc.fresh {
				t.Fatalf("fresh %v, want %v", ok, tc.fresh)
			}
			_, found, err := c.FindFor(ctx, "s-anna", "s-bernd")
			if !tc.fresh {
				if snap != nil || !errors.Is(err, ErrUnavailable) || len(c.reconciled) != 0 {
					t.Fatalf("snapshot %v, FindFor %v, reconciled %v", snap, err, c.reconciled)
				}
				return
			}
			if !found || err != nil || !snap.Allowed("s-anna", "s-bernd") {
				t.Fatalf("member without helpers: %v %v", found, err)
			}
			if snap.Allowed("s-anna", "s-tom") || len(snap.Helpers("s-anna")) != 0 || snap.Known("s-tom") {
				t.Fatal("helpers although the core refused them")
			}
			if !strings.Contains(c.logs.String(), "status="+tc.name) {
				t.Errorf("log lacks the status: %s", c.logs.String())
			}
		})
	}
	// Refused later: the helpers go at once, members stay; with 401 all.
	for _, tc := range []struct {
		status int
		fresh  bool
	}{{http.StatusForbidden, true}, {http.StatusNotFound, true}, {http.StatusUnauthorized, false}} {
		t.Run(fmt.Sprintf("later %d", tc.status), func(t *testing.T) {
			core := newFakeCore(t)
			core.set(func(f *fakeCore) { f.helpers = helperPairs })
			c := newTestClient(t, core)
			ctx := context.Background()
			if snap, _ := c.Current(ctx); !snap.Allowed("s-anna", "s-tom") {
				t.Fatal("no helpers at first")
			}
			core.set(func(f *fakeCore) { f.helperStatus = tc.status })
			c.advance(RefreshEvery)
			snap, ok := c.Current(ctx)
			if ok != tc.fresh || snap.Allowed("s-anna", "s-tom") {
				t.Fatalf("after %d: fresh %v, Tom allowed %v", tc.status, ok, snap.Allowed("s-anna", "s-tom"))
			}
		})
	}
	// A failure of 5xx keeps the last directory with its helpers until
	// MaxAge, like one of the members.
	t.Run("later 500", func(t *testing.T) {
		core := newFakeCore(t)
		core.set(func(f *fakeCore) { f.helpers = helperPairs })
		c := newTestClient(t, core)
		ctx := context.Background()
		c.Current(ctx)
		core.set(func(f *fakeCore) { f.helperStatus = http.StatusInternalServerError })
		c.advance(RefreshEvery)
		if snap, ok := c.Current(ctx); !ok || !snap.Allowed("s-anna", "s-tom") {
			t.Fatal("last directory lost after one failure")
		}
		c.advance(MaxAge)
		if _, ok := c.Current(ctx); ok {
			t.Fatal("fresh after MaxAge of failures")
		}
	})
}

// TestNameFor: the name of a creator goes only to readers of an apiary
// of a host the creator helps, or of anyone's for a member.
func TestNameFor(t *testing.T) {
	snap := newSnapshot(map[string]string{"s-anna": "Anna", "s-bernd": "Bernd"}, []helperEntry{
		{"s-anna", "s-bernd", "Bernd B.", false},
		{"s-anna", "s-gina", "Gina", true},
		{"s-clara", "s-gina", "Gina C.", true},
		{"s-clara", "s-tom", "Tom", true},
	})
	for _, tc := range []struct {
		name       string
		snap       *Snapshot
		owner, sub string
		want       string
		wantOK     bool
	}{
		{"member", snap, "s-clara", "s-anna", "Anna", true},
		{"member who helps", snap, "s-anna", "s-bernd", "Bernd", true},
		{"helper of the owner", snap, "s-anna", "s-gina", "Gina", true},
		{"helper of two hosts, name of this one", snap, "s-clara", "s-gina", "Gina C.", true},
		{"helper of another host only", snap, "s-anna", "s-tom", "", false},
		{"helper at a host without helpers", snap, "s-bernd", "s-gina", "", false},
		{"unknown", snap, "s-anna", "s-nobody", "", false},
		{"no owner", snap, "", "s-gina", "", false},
		{"nil", nil, "s-anna", "s-anna", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tc.snap.NameFor(tc.owner, tc.sub)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("NameFor(%s, %s) = %q, %v; want %q, %v", tc.owner, tc.sub, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
