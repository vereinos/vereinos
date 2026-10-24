package ingress

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/clientaddr"
	"codeberg.org/oerm/vereinos/core/internal/server"
)

const (
	testPublicURL = "https://verein.example"
	wantCSP       = "connect-src https://verein.example/m/imkerei/; worker-src https://verein.example/m/imkerei/; form-action https://verein.example/m/imkerei/ https://verein.example/oidc/; frame-ancestors 'none'; base-uri 'self'"
)

var quiet = slog.New(slog.DiscardHandler)

// fakeClock is a settable clock for the circuit breaker.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// upstream starts a module server and returns its address.
func upstream(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

// core builds the handler as vos-core does: clientaddr, ingress, core.
func core(t *testing.T, mods []Module, opts Options) http.Handler {
	t.Helper()
	if opts.PublicURL == "" {
		opts.PublicURL = testPublicURL
	}
	if opts.Logger == nil {
		opts.Logger = quiet
	}
	p, err := New(mods, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return clientaddr.New(nil).Middleware(p.Wrap(server.NewHandler("test")))
}

func imkerei(up string) []Module { return []Module{{ID: "imkerei", Upstream: up, Path: "/"}} }

func do(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Prefix stripped, X-Forwarded-Prefix set, forged forwarding headers gone.
func TestRequestRewrite(t *testing.T) {
	var got struct {
		uri    string
		header http.Header
		host   string
	}
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		got.uri, got.header, got.host = r.URL.RequestURI(), r.Header.Clone(), r.Host
	})
	h := core(t, imkerei(up), Options{})
	for _, tc := range []struct{ path, want string }{
		{"/m/imkerei/x?y=1", "/x?y=1"},
		{"/m/imkerei/", "/"},
		{"/m/imkerei/a/b/", "/a/b/"},
		{"/m/imkerei/a/./c/../b", "/a/b"},
		{"/m/imkerei/a%20b", "/a%20b"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest("GET", tc.path, nil)
			for k, v := range map[string]string{
				"X-Forwarded-For": "203.0.113.66", "X-Forwarded-Host": "evil.example", "X-Forwarded-Proto": "http",
				"X-Forwarded-Prefix": "/evil", "X-Forwarded-Port": "1", "Forwarded": "for=203.0.113.66", "X-Real-IP": "203.0.113.66",
			} {
				req.Header.Set(k, v)
			}
			if rec := do(h, req); rec.Code != http.StatusOK {
				t.Fatalf("status %d", rec.Code)
			}
			if got.uri != tc.want {
				t.Fatalf("upstream got %q, want %q", got.uri, tc.want)
			}
			want := map[string]string{
				"X-Forwarded-For": "192.0.2.1", "X-Forwarded-Host": "verein.example", "X-Forwarded-Proto": "https",
				"X-Forwarded-Prefix": "/m/imkerei", "X-Forwarded-Port": "", "Forwarded": "", "X-Real-Ip": "",
			}
			for k, v := range want {
				if vs := got.header.Values(k); strings.Join(vs, ",") != v {
					t.Errorf("%s = %q, want %q", k, vs, v)
				}
			}
			if strings.HasPrefix(got.host, "verein.example") {
				t.Errorf("Host = %q, want the upstream", got.host)
			}
		})
	}
}

func TestCookiesToModule(t *testing.T) {
	var cookie []string
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) { cookie = r.Header.Values("Cookie") })
	h := core(t, imkerei(up), Options{})
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{"vos_session=1; __Host-vos_session=2; __Secure-x=3; vos_external=4; a=b", []string{"a=b"}},
		{"vos_session=1; __Host-vos_session=2", nil},
		{"VOS_x=1; __host-y=2; c=d; e=f", []string{"c=d; e=f"}},
	} {
		req := httptest.NewRequest("GET", "/m/imkerei/", nil)
		req.Header.Set("Cookie", tc.in)
		do(h, req)
		if strings.Join(cookie, "|") != strings.Join(tc.want, "|") {
			t.Errorf("Cookie %q reached the module as %q, want %q", tc.in, cookie, tc.want)
		}
	}
}

func TestSetCookieFromModule(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		for _, c := range []string{
			"vos_session=x; Path=/", "__Host-x=1; Path=/; Secure", "__secure-x=1; Secure", "VOS_x=1",
			"a=1; Domain=verein.example; Path=/", "b=2; HttpOnly; path=/x; SameSite=Lax; domain=.verein.example",
			"novalue",
		} {
			w.Header().Add("Set-Cookie", c)
		}
	})
	rec := do(core(t, imkerei(up), Options{}), httptest.NewRequest("GET", "/m/imkerei/", nil))
	want := []string{"a=1; Path=/m/imkerei/", "b=2; HttpOnly; SameSite=Lax; Path=/m/imkerei/"}
	if got := rec.Header().Values("Set-Cookie"); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("Set-Cookie = %q, want %q", got, want)
	}
}

func TestVosPathsBlocked(t *testing.T) {
	var calls atomic.Int32
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1) })
	h := core(t, imkerei(up), Options{})
	for _, p := range []string{
		"/m/imkerei/vos/export?subject=1", "/m/imkerei/VOS/health", "/m/imkerei//vos/records",
		"/m/imkerei/x/../vos/erase", "/m/imkerei/vos", "/m/imkerei/%2Fvos/records", `/m/imkerei/\vos\export`,
		"/m/imkerei/Vos/",
	} {
		rec := do(h, httptest.NewRequest("POST", p, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", p, rec.Code)
		}
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("upstream called %d times", n)
	}
	// Paths that only look similar still reach the module.
	for _, p := range []string{"/m/imkerei/vosx", "/m/imkerei/x/vos/y"} {
		if rec := do(h, httptest.NewRequest("GET", p, nil)); rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", p, rec.Code)
		}
	}
}

func TestResponseHeaders(t *testing.T) {
	const moduleCSP = "default-src 'self' https://cdn.example"
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", moduleCSP)
		h.Set("Service-Worker-Allowed", "/")
		h.Set("Clear-Site-Data", `"*"`)
		h.Set("Strict-Transport-Security", "max-age=1")
		h.Set("X-Frame-Options", "ALLOWALL")
		h.Set("Location", "/oidc/authorize?x=1")
		w.WriteHeader(http.StatusFound)
	})
	rec := do(core(t, imkerei(up), Options{}), httptest.NewRequest("GET", "/m/imkerei/login", nil))
	h := rec.Header()
	if csp := h.Values("Content-Security-Policy"); len(csp) != 2 || csp[0] != moduleCSP || csp[1] != wantCSP {
		t.Fatalf("CSP = %q", csp)
	}
	for k, want := range map[string]string{
		"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Location": "/oidc/authorize?x=1",
		"Service-Worker-Allowed": "", "Clear-Site-Data": "", "Strict-Transport-Security": "", "Referrer-Policy": "",
	} {
		if got := strings.Join(h.Values(k), ","); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if rec.Code != http.StatusFound {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestTimeoutAndUnreachable(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	slow := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		case <-time.After(20 * time.Second):
		}
	})
	h := core(t, imkerei(slow), Options{ResponseHeaderTimeout: 200 * time.Millisecond})
	start := time.Now()
	rec := do(h, httptest.NewRequest("GET", "/m/imkerei/", nil))
	if took := time.Since(start); rec.Code != http.StatusGatewayTimeout || took < 150*time.Millisecond || took > 5*time.Second {
		t.Fatalf("slow module: %d after %v, want 504 after about 200ms", rec.Code, took)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); csp != "default-src 'none'; frame-ancestors 'none'" || strings.Contains(rec.Body.String(), "<script") ||
		!strings.Contains(rec.Body.String(), "antwortet nicht") || !strings.Contains(rec.Body.String(), "does not respond") {
		t.Fatalf("page: CSP %q, body %s", csp, rec.Body)
	}

	// The total limit applies as well.
	h = core(t, imkerei(slow), Options{ResponseHeaderTimeout: 5 * time.Second, TotalTimeout: 200 * time.Millisecond})
	if rec := do(h, httptest.NewRequest("GET", "/m/imkerei/", nil)); rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("total timeout: %d", rec.Code)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := "http://" + l.Addr().String()
	l.Close()
	rec = do(core(t, imkerei(closed), Options{}), httptest.NewRequest("GET", "/m/imkerei/", nil))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "nicht erreichbar") {
		t.Fatalf("closed port: %d %s", rec.Code, rec.Body)
	}
}

// The limits of the spec are the defaults.
func TestDefaultLimits(t *testing.T) {
	p, err := New(imkerei("http://imkerei:3000"), Options{PublicURL: testPublicURL, Logger: quiet})
	if err != nil {
		t.Fatal(err)
	}
	m := p.modules["imkerei"]
	if m.tr.ResponseHeaderTimeout != 15*time.Second || m.tr.IdleConnTimeout != 90*time.Second ||
		m.tr.MaxIdleConnsPerHost != 8 || m.tr.Proxy != nil || p.total != 30*time.Second {
		t.Fatalf("transport %+v, total %v", m.tr, p.total)
	}
	if DialTimeout != 2*time.Second || MaxBody != 10<<20 {
		t.Fatal("limits changed")
	}
}

func TestCircuitBreaker(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)}
	var calls atomic.Int32
	var healthy atomic.Bool
	probing := make(chan struct{})
	release := make(chan struct{})
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if !healthy.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if n == 6 {
			close(probing)
			<-release
		}
	})
	var logs bytes.Buffer
	var logMu sync.Mutex
	logger := slog.New(slog.NewTextHandler(&lockedWriter{w: &logs, mu: &logMu}, nil))
	h := core(t, imkerei(up), Options{Now: clock.Now, Logger: logger})
	get := func() *httptest.ResponseRecorder {
		return do(h, httptest.NewRequest("GET", "/m/imkerei/x?secret=1", nil))
	}
	for i := range 5 {
		if rec := get(); rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "" {
			t.Fatalf("request %d: %d, Retry-After %q", i+1, rec.Code, rec.Header().Get("Retry-After"))
		}
	}
	start := time.Now()
	rec := get()
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "30" || calls.Load() != 5 || time.Since(start) > time.Second {
		t.Fatalf("6th request: %d, Retry-After %q, %d upstream calls", rec.Code, rec.Header().Get("Retry-After"), calls.Load())
	}
	clock.Add(29 * time.Second)
	if get(); calls.Load() != 5 {
		t.Fatal("request went through before 30 s")
	}

	clock.Add(time.Second)
	healthy.Store(true)
	probe := make(chan int)
	go func() { probe <- get().Code }()
	<-probing
	if rec := get(); rec.Code != http.StatusServiceUnavailable || calls.Load() != 6 {
		t.Fatalf("second request during the probe: %d, %d calls", rec.Code, calls.Load())
	}
	close(release)
	if code := <-probe; code != http.StatusOK {
		t.Fatalf("probe: %d", code)
	}
	if rec := get(); rec.Code != http.StatusOK || calls.Load() != 7 {
		t.Fatalf("after the probe: %d, %d calls", rec.Code, calls.Load())
	}
	logMu.Lock()
	defer logMu.Unlock()
	out := logs.String()
	for _, want := range []string{"state=open", "state=half-open", "state=closed", "module=imkerei"} {
		if !strings.Contains(out, want) {
			t.Errorf("log lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "secret") || strings.Contains(out, "/x") || strings.Contains(out, "192.0.2.1") {
		t.Errorf("log holds request data:\n%s", out)
	}
}

type lockedWriter struct {
	w  io.Writer
	mu *sync.Mutex
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func TestBreakerProbeFailureReopens(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)}
	b := &breaker{module: "imkerei", now: clock.Now, log: quiet}
	for range 5 {
		if !b.allow() {
			t.Fatal("refused while closed")
		}
		b.done(outcomeFailure)
	}
	if b.allow() {
		t.Fatal("allowed while open")
	}
	clock.Add(30 * time.Second)
	if !b.allow() || b.allow() {
		t.Fatal("want exactly one probe")
	}
	b.done(outcomeFailure)
	if b.allow() {
		t.Fatal("allowed after a failed probe")
	}
	clock.Add(30 * time.Second)
	if !b.allow() {
		t.Fatal("no probe after another 30 s")
	}
	b.done(outcomeNeutral)
	if !b.allow() {
		t.Fatal("a neutral probe must free the slot")
	}
	b.done(outcomeOK)
	// Successes reset the count of failures in a row.
	for range 4 {
		b.allow()
		b.done(outcomeFailure)
	}
	b.allow()
	b.done(outcomeOK)
	for range 4 {
		b.allow()
		b.done(outcomeFailure)
	}
	if !b.allow() {
		t.Fatal("opened without 5 failures in a row")
	}
	b.done(outcomeOK)
}

// A hanging module A slows neither module B nor the core.
func TestHangingModuleIsolated(t *testing.T) {
	release := make(chan struct{})
	arrived := make(chan struct{}, 1)
	a := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case arrived <- struct{}{}:
		default:
		}
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	b := upstream(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "b") })
	h := core(t, []Module{{ID: "aaa", Upstream: a, Path: "/"}, {ID: "bbb", Upstream: b, Path: "/"}}, Options{})
	var wg sync.WaitGroup
	defer func() { close(release); wg.Wait() }()
	for range 3 {
		wg.Go(func() { do(h, httptest.NewRequest("GET", "/m/aaa/", nil)) })
	}
	<-arrived
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	results := make(chan string, 2)
	go func() { results <- do(h, httptest.NewRequest("GET", "/m/bbb/", nil)).Body.String() }()
	go func() { results <- do(h, httptest.NewRequest("GET", "/vos/health", nil)).Body.String() }()
	for range 2 {
		select {
		case got := <-results:
			if got != "b" && !strings.Contains(got, `"ok"`) {
				t.Fatalf("answer %q", got)
			}
		case <-ctx.Done():
			t.Fatal("module B or the core waited for module A")
		}
	}
}

func TestBodyLimitAndUpgrade(t *testing.T) {
	var calls atomic.Int32
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
	})
	h := core(t, imkerei(up), Options{})

	req := httptest.NewRequest("POST", "/m/imkerei/upload", nil)
	req.ContentLength = MaxBody + 1
	if rec := do(h, req); rec.Code != http.StatusRequestEntityTooLarge || calls.Load() != 0 {
		t.Fatalf("declared length: %d, %d calls", rec.Code, calls.Load())
	}

	// Without a declared length the proxy stops after 10 MiB.
	req = httptest.NewRequest("POST", "/m/imkerei/upload", io.MultiReader(bytes.NewReader(make([]byte, MaxBody)), strings.NewReader("x")))
	req.ContentLength = -1
	if rec := do(h, req); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("streamed body: %d", rec.Code)
	}
	req = httptest.NewRequest("POST", "/m/imkerei/upload", bytes.NewReader(make([]byte, MaxBody)))
	if rec := do(h, req); rec.Code != http.StatusOK {
		t.Fatalf("exactly 10 MiB: %d", rec.Code)
	}

	calls.Store(0)
	for _, hdr := range []map[string]string{
		{"Connection": "Upgrade", "Upgrade": "websocket"},
		{"Connection": "keep-alive, upgrade"},
	} {
		req := httptest.NewRequest("GET", "/m/imkerei/ws", nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		if rec := do(h, req); rec.Code != http.StatusNotImplemented {
			t.Fatalf("%v: %d", hdr, rec.Code)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("upgrade reached the module")
	}
}

func TestRouting(t *testing.T) {
	var calls atomic.Int32
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1) })
	h := core(t, []Module{{ID: "imkerei", Upstream: up, Path: "/app/"}}, Options{})
	for _, tc := range []struct {
		method, path string
		status       int
		location     string
	}{
		{"GET", "/m/imkerei", http.StatusPermanentRedirect, "/m/imkerei/"},
		{"POST", "/m/imkerei?a=1", http.StatusPermanentRedirect, "/m/imkerei/?a=1"},
		{"GET", "/m/imkerei/", http.StatusFound, "/m/imkerei/app/"},
		{"GET", "/m", http.StatusNotFound, ""},
		{"GET", "/m/", http.StatusNotFound, ""},
		{"GET", "/m/unbekannt/", http.StatusNotFound, ""},
		{"GET", "/m/unbekannt", http.StatusNotFound, ""},
	} {
		rec := do(h, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != tc.status || rec.Header().Get("Location") != tc.location {
			t.Errorf("%s %s: %d Location %q, want %d %q", tc.method, tc.path, rec.Code, rec.Header().Get("Location"), tc.status, tc.location)
		}
		if tc.status == http.StatusNotFound && (rec.Header().Get("Content-Security-Policy") != "default-src 'none'; frame-ancestors 'none'" ||
			!strings.Contains(rec.Body.String(), "Seite nicht gefunden") || strings.Contains(rec.Body.String(), "unbekannt")) {
			t.Errorf("%s: 404 page %q %s", tc.path, rec.Header().Get("Content-Security-Policy"), rec.Body)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("upstream called")
	}
	if rec := do(h, httptest.NewRequest("GET", "/m/imkerei/app/", nil)); rec.Code != http.StatusOK || calls.Load() != 1 {
		t.Fatalf("app: %d", rec.Code)
	}
	// Everything else is the core, with its own headers.
	rec := do(h, httptest.NewRequest("GET", "/vos/health", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Security-Policy") != "default-src 'self'; frame-ancestors 'none'" {
		t.Fatalf("core: %d %q", rec.Code, rec.Header().Get("Content-Security-Policy"))
	}
	if rec := do(h, httptest.NewRequest("GET", "/mx", nil)); calls.Load() != 1 || rec.Header().Get("Content-Security-Policy") != "default-src 'self'; frame-ancestors 'none'" {
		t.Fatal("/mx went to the proxy")
	}
}

func TestUnixSocketUpstream(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix sockets are for Linux and macOS servers")
	}
	dir, err := os.MkdirTemp("", "ingress")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "imkerei.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, r.URL.RequestURI()+" "+r.Header.Get("X-Forwarded-Prefix"))
	}), ReadHeaderTimeout: time.Second}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	rec := do(core(t, imkerei("unix:"+sock), Options{}), httptest.NewRequest("GET", "/m/imkerei/x?y=1", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "/x?y=1 /m/imkerei" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("%d %q", rec.Code, rec.Body)
	}
}

func TestNewRejects(t *testing.T) {
	for name, tc := range map[string]struct {
		mods []Module
		pub  string
	}{
		"bad public URL": {imkerei("http://imkerei:3000"), "verein.example"},
		"bad upstream":   {imkerei("https://imkerei:3000"), testPublicURL},
		"bad path":       {[]Module{{ID: "imkerei", Upstream: "http://imkerei:3000", Path: "app"}}, testPublicURL},
	} {
		if _, err := New(tc.mods, Options{PublicURL: tc.pub}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
