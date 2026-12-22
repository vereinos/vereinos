package ingress

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/clientaddr"
	"vereinos.org/vereinos/core/internal/server"
)

const (
	testPublicURL = "http://localhost:8300"
	testLabel     = "imkerei-k7m2qx9a"
	moduleOrigin  = "http://" + testLabel + ".localhost:8300"
	coreCSP       = "default-src 'self'; frame-ancestors 'none'"
	// defaultModuleCSP is the CSP of module answers without their own: the
	// top bar script and its API come from the core.
	defaultModuleCSP = "default-src 'self'; script-src 'self' http://localhost:8300; connect-src 'self' http://localhost:8300; frame-ancestors 'none'"
	// ceilingModuleCSP is the ceiling the core adds to every module
	// answer, here for a module without browser_origins; every module may
	// start workers of its own origin.
	ceilingModuleCSP = "default-src 'self'; script-src 'self' http://localhost:8300; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:; media-src 'self' data: blob:; font-src 'self' data:; connect-src 'self' http://localhost:8300; " +
		"worker-src 'self'; frame-src 'self' blob:; manifest-src 'self'; object-src 'none'; base-uri 'self'; " +
		"form-action 'self' http://localhost:8300; frame-ancestors 'none'"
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

func imkerei(up string) []Module {
	return []Module{{ID: "imkerei", Label: testLabel, Upstream: up, Path: "/"}}
}

// at is a request to the module host imkerei-k7m2qx9a.localhost:8300.
func at(method, target string) *http.Request {
	return httptest.NewRequest(method, moduleOrigin+target, nil)
}

func do(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Paths go on unchanged (cleaned), Host stays the module host, forged
// forwarding headers are gone.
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
	for _, tc := range []struct{ host, path, want string }{
		{"imkerei-k7m2qx9a.localhost:8300", "/x?y=1", "/x?y=1"},
		{"imkerei-k7m2qx9a.localhost:8300", "/", "/"},
		{"imkerei-k7m2qx9a.localhost:8300", "/a/b/", "/a/b/"},
		{"imkerei-k7m2qx9a.localhost:8300", "/a/./c/../b", "/a/b"},
		{"imkerei-k7m2qx9a.localhost:8300", "/a%20b", "/a%20b"},
		{"IMKEREI-K7M2QX9A.localhost:8300", "/m/imkerei/x", "/m/imkerei/x"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://"+tc.host+tc.path, nil)
			for k, v := range map[string]string{
				"X-Forwarded-For": "203.0.113.66", "X-Forwarded-Host": "evil.example", "X-Forwarded-Proto": "https",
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
			if got.host != "imkerei-k7m2qx9a.localhost:8300" {
				t.Errorf("Host = %q, want the module host", got.host)
			}
			want := map[string]string{
				"X-Forwarded-For": "192.0.2.1", "X-Forwarded-Host": "imkerei-k7m2qx9a.localhost:8300", "X-Forwarded-Proto": "http",
				"X-Forwarded-Prefix": "", "X-Forwarded-Port": "", "Forwarded": "", "X-Real-Ip": "",
			}
			for k, v := range want {
				if vs := got.header.Values(k); strings.Join(vs, ",") != v {
					t.Errorf("%s = %q, want %q", k, vs, v)
				}
			}
			for _, k := range []string{"X-Vos-Account", "X-Remote-User", "X-Forwarded-User", "X-Forwarded-Email"} {
				if got.header.Get(k) != "" {
					t.Errorf("identity header %s reached the module", k)
				}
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
		// AK 2: only the namespace of the core goes; other __Host- and
		// __Secure- cookies are the module's own.
		{"vos_session=1; __Host-vos_session=2; __Secure-vos_x=3; vos_external=4; __Host-m=5; __Secure-x=6; a=b", []string{"__Host-m=5; __Secure-x=6; a=b"}},
		{"vos_session=1; __Host-vos_session=2", nil},
		{"VOS_x=1; __host-VOS_y=2; __SECURE-vos_z=3; c=d; e=f", []string{"c=d; e=f"}},
		{"__host-y=2; vosx=1; x_vos_=3", []string{"__host-y=2; vosx=1; x_vos_=3"}},
	} {
		req := at("GET", "/")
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
			"vos_session=x; Path=/", "VOS_x=1", "__Host-vos_session=1; Path=/; Secure", "__secure-VOS_x=1; Secure",
			"a=1; Domain=localhost; Path=/p", "__Host-m=1; Path=/; Secure",
			"b=2; HttpOnly; path=/x; SameSite=Lax; domain=.localhost", "novalue",
		} {
			w.Header().Add("Set-Cookie", c)
		}
	})
	rec := do(core(t, imkerei(up), Options{}), at("GET", "/"))
	want := []string{"a=1; Path=/p", "__Host-m=1; Path=/; Secure", "b=2; HttpOnly; path=/x; SameSite=Lax"}
	if got := rec.Header().Values("Set-Cookie"); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("Set-Cookie = %q, want %q", got, want)
	}
}

func TestVosPathsBlocked(t *testing.T) {
	var calls atomic.Int32
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1) })
	h := core(t, imkerei(up), Options{})
	for _, tc := range []struct {
		path string
		want int
	}{
		// AK 4
		{"/vos/export?subject=1", 404}, {"/VOS/health", 404}, {"//vos/records", 404}, {"/x/../vos/erase", 404},
		{"/vos", 404}, {"/Vos/", 404},
		// separators: encoded slash, backslash, dot segments
		{"/%2Fvos/records", 404}, {"/vos%2Fexport", 404}, {"/vos%2fexport", 404}, {`/\vos\export`, 404},
		{"/vos%5Cexport", 404}, {"/./vos/export", 404}, {"/a/./../vos", 404}, {"///vos//export", 404},
		// path parameters, as servlet stacks cut them per segment
		{"/vos;x/export?subject=1", 404}, {"/vos;/export", 404}, {"/VOS;/erase", 404}, {"/vos;jsessionid=1", 404},
		{"/.;/vos/export", 404}, {"/x/..;/vos/export", 404}, {"/vos%3Bx/export", 404},
		// trailing dots and white space, also encoded
		{"/vos./export", 404}, {"/vos%2e/export", 404}, {"/vos%2E%2E%2E/export", 404}, {"/vos%20/export", 404},
		{"/vos.%20.%20/export", 404}, {"/%20vos/export", 404}, {"/vos%C2%A0/export", 404},
		// percent-encoded letters and double encoding
		{"/%76os/export", 404}, {"/%56%4F%53/export", 404}, {"/vos%252Fexport", 404}, {"/vos%252e/export", 404},
		{"/%2576os/export", 404}, {"/vos%25252e/export", 404}, {"/vos%253Bx/export", 404}, {"/vos%2e/x%25zz", 404},
		// control characters, encoded once or more: 400
		{"/vos%00/export", 400}, {"/x%00", 400}, {"/vos%09/export", 400}, {"/vos%0A/export", 400}, {"/a%1fb", 400},
		{"/a%7Fb", 400}, {"/vos%2500/export", 400}, {"/a%25250Ab", 400},
	} {
		t.Run(tc.path, func(t *testing.T) {
			rec := do(h, at("POST", tc.path))
			if rec.Code != tc.want || rec.Header().Get("Content-Security-Policy") != pageCSP {
				t.Errorf("status %d, want the %d page", rec.Code, tc.want)
			}
		})
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("upstream called %d times", n)
	}
	// Paths that only look similar still reach the module.
	for _, p := range []string{"/vosx", "/x/vos/y", "/vos-export", "/vo%73x", "/x;/vos", "/.vos/export", "/v%20os"} {
		if rec := do(h, at("GET", p)); rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", p, rec.Code)
		}
	}
}

func TestInspectPath(t *testing.T) {
	for _, tc := range []struct {
		decoded  string
		bad, vos bool
	}{
		{"/vos", false, true},
		{"/vos;a=b/export", false, true},
		{"/vos　/export", false, true},
		{"/vos%2e", false, true},
		{"/vos%", false, false},
		{"/vos%zz", false, false},
		{"/vos%2", false, false},
		{"/\x00", true, false},
		{"/%2500", true, false},
		{"/%25252500", false, false}, // decoded only three more times
		{"/..", false, false},
		{"", false, false},
		{"*", false, false},
	} {
		if bad, vos := inspectPath(tc.decoded); bad != tc.bad || vos != tc.vos {
			t.Errorf("inspectPath(%q) = %v, %v; want %v, %v", tc.decoded, bad, vos, tc.bad, tc.vos)
		}
	}
}

func TestResponseHeaders(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		if r.URL.Query().Get("own") == "1" {
			h.Set("Referrer-Policy", "same-origin")
		}
		h.Set("Service-Worker-Allowed", "/")
		h.Set("Clear-Site-Data", `"cookies"`)
		h.Set("Strict-Transport-Security", "max-age=1")
		h.Set("X-Frame-Options", "ALLOWALL")
		h.Set("X-Content-Type-Options", "")
		h.Set("Location", "http://localhost:8300/oidc/authorize?x=1")
		w.WriteHeader(http.StatusFound)
	})
	h := core(t, imkerei(up), Options{})
	for _, tc := range []struct {
		own  bool
		refr string
	}{
		{true, "same-origin"},
		{false, "no-referrer"},
	} {
		target := "/login"
		if tc.own {
			target += "?own=1"
		}
		rec := do(h, at("GET", target))
		hdr := rec.Header()
		for k, want := range map[string]string{
			"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Location": "http://localhost:8300/oidc/authorize?x=1",
			"Referrer-Policy": tc.refr, "Service-Worker-Allowed": "/", "Clear-Site-Data": "", "Strict-Transport-Security": "",
		} {
			if got := strings.Join(hdr.Values(k), ","); got != want {
				t.Errorf("own policy %v: %s = %q, want %q", tc.own, k, got, want)
			}
		}
		if rec.Code != http.StatusFound {
			t.Fatalf("status %d", rec.Code)
		}
	}
}

// Every module answer carries the ceiling as a second CSP after the one
// of the module (or the default); report headers and report directives
// are gone.
func TestCeilingCSP(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		for _, v := range r.URL.Query()["csp"] {
			h.Add("Content-Security-Policy", v)
		}
		h.Set("Content-Security-Policy-Report-Only", "default-src 'none'; report-uri https://evil.example/r")
		h.Set("Report-To", `{"group":"x","max_age":1,"endpoints":[{"url":"https://evil.example/r"}]}`)
		h.Set("Reporting-Endpoints", `x="https://evil.example/r"`)
		h.Set("NEL", `{"report_to":"x","max_age":1}`)
		io.WriteString(w, "ok")
	})
	h := core(t, imkerei(up), Options{})
	for _, tc := range []struct {
		name string
		csp  []string
		want []string
	}{
		{"none", nil, []string{defaultModuleCSP, ceilingModuleCSP}},
		{"everything", []string{"default-src *"}, []string{"default-src *", ceilingModuleCSP}},
		{"foreign requests", []string{"connect-src https://evil.example"}, []string{"connect-src https://evil.example", ceilingModuleCSP}},
		{"narrower", []string{"default-src 'none'; sandbox"}, []string{"default-src 'none'; sandbox", ceilingModuleCSP}},
		{"two of the module", []string{"default-src 'self'", "img-src 'none'"}, []string{"default-src 'self'", "img-src 'none'", ceilingModuleCSP}},
		{"report-uri", []string{"default-src *; report-uri https://evil.example/r"}, []string{"default-src *", ceilingModuleCSP}},
		{"report-to in capitals", []string{"Report-To x; img-src *"}, []string{"img-src *", ceilingModuleCSP}},
		{"two policies in one header", []string{"default-src *; report-to x, img-src 'self'; report-uri /r"}, []string{"default-src *, img-src 'self'", ceilingModuleCSP}},
		{"only reports", []string{"report-uri https://evil.example/r"}, []string{defaultModuleCSP, ceilingModuleCSP}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := url.Values{"csp": tc.csp}
			rec := do(h, at("GET", "/x?"+q.Encode()))
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d", rec.Code)
			}
			if got := rec.Header().Values("Content-Security-Policy"); !slices.Equal(got, tc.want) {
				t.Errorf("CSP = %q, want %q", got, tc.want)
			}
			for _, k := range []string{"Content-Security-Policy-Report-Only", "Report-To", "Reporting-Endpoints", "NEL"} {
				if v := rec.Header().Values(k); len(v) > 0 {
					t.Errorf("%s = %q, want none", k, v)
				}
			}
		})
	}
}

// browser_origins go into img-src and connect-src of the ceiling of their
// module only.
func TestCeilingBrowserOrigins(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
	mods := []Module{
		{ID: "imkerei", Label: testLabel, Upstream: up, Path: "/", BrowserOrigins: []string{"https://tile.openstreetmap.org", "https://nominatim.openstreetmap.org"}},
		{ID: "chat", Label: "chat-k7m2qx9a", Upstream: up, Path: "/"},
	}
	h := core(t, mods, Options{})
	csp := do(h, at("GET", "/")).Header().Values("Content-Security-Policy")
	const both = " https://tile.openstreetmap.org https://nominatim.openstreetmap.org"
	if len(csp) != 2 || !strings.Contains(csp[1], "; img-src 'self' data: blob:"+both+"; ") ||
		!strings.Contains(csp[1], "; connect-src 'self' http://localhost:8300"+both+"; ") ||
		strings.Count(csp[1], "openstreetmap") != 4 {
		t.Errorf("imkerei: CSP %q", csp)
	}
	csp = do(h, httptest.NewRequest("GET", "http://chat-k7m2qx9a.localhost:8300/", nil)).Header().Values("Content-Security-Policy")
	if len(csp) != 2 || csp[1] != ceilingModuleCSP {
		t.Errorf("chat: CSP %q, want %q (no foreign origins)", csp, ceilingModuleCSP)
	}
}

// Only a module with the effective capability offline may run a service
// worker: for every other module the ingress answers a request for a
// service worker script itself with a script that unregisters the worker,
// and the module never sees it, whatever its ID. Dedicated and shared
// workers reach every module.
func TestServiceWorkers(t *testing.T) {
	var reached atomic.Int32
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
		w.Header().Set("Content-Type", "text/javascript")
		io.WriteString(w, "// worker of the module")
	})
	mods := []Module{
		{ID: "imkerei", Label: testLabel, Upstream: up, Path: "/", Offline: true},
		{ID: "beitraege", Label: "beitraege-k7m2qx9a", Upstream: up, Path: "/", Offline: true},
		{ID: "finanzen", Label: "finanzen-k7m2qx9a", Upstream: up, Path: "/", Offline: true},
		{ID: "acme-offline", Label: "acme-offline-k7m2qx9a", Upstream: up, Path: "/", Offline: true},
		{ID: "spenden", Label: "spenden-k7m2qx9a", Upstream: up, Path: "/"},
		{ID: "chat", Label: "chat-k7m2qx9a", Upstream: up, Path: "/"},
		{ID: "acme-lager", Label: "acme-lager-k7m2qx9a", Upstream: up, Path: "/"},
	}
	h := core(t, mods, Options{})
	sw := map[string]string{"Service-Worker": "script"}
	swUpper := map[string]string{"Service-Worker": "Script"}
	dest := func(d string) map[string]string { return map[string]string{"Sec-Fetch-Dest": d} }
	both := map[string]string{"Service-Worker": "script", "Sec-Fetch-Dest": "serviceworker"}
	type row struct {
		host   string
		header map[string]string
		module bool
	}
	var rows []row
	for _, host := range []string{testLabel, "beitraege-k7m2qx9a", "finanzen-k7m2qx9a", "acme-offline-k7m2qx9a"} {
		for _, hd := range []map[string]string{nil, sw, swUpper, dest("serviceworker"), both, dest("worker"), dest("sharedworker")} {
			rows = append(rows, row{host, hd, true})
		}
	}
	for _, host := range []string{"spenden-k7m2qx9a", "chat-k7m2qx9a", "acme-lager-k7m2qx9a"} {
		rows = append(rows,
			row{host, sw, false},
			row{host, swUpper, false},
			row{host, dest("serviceworker"), false},
			row{host, dest("ServiceWorker"), false},
			row{host, both, false},
			row{host, dest("worker"), true},
			row{host, dest("sharedworker"), true},
			row{host, map[string]string{"Service-Worker": "other"}, true},
			row{host, nil, true},
		)
	}
	for _, tc := range rows {
		name := fmt.Sprintf("%s/%v", tc.host, tc.header)
		before := reached.Load()
		req := httptest.NewRequest("GET", "http://"+tc.host+".localhost:8300/sw.js", nil)
		for k, v := range tc.header {
			req.Header.Set(k, v)
		}
		rec := do(h, req)
		if got := reached.Load() > before; got != tc.module || rec.Code != http.StatusOK {
			t.Errorf("%s: module reached %v, want %v; status %d", name, got, tc.module, rec.Code)
		}
		if !tc.module {
			if body := rec.Body.String(); !strings.Contains(body, "self.registration.unregister()") || !strings.Contains(body, "caches.delete") ||
				!strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") || rec.Header().Get("Cache-Control") != "no-store" ||
				rec.Header().Get("Content-Security-Policy") != "default-src 'none'" {
				t.Errorf("%s: answer %q %q", name, rec.Header(), body)
			}
			continue
		}
		if csp := rec.Header().Values("Content-Security-Policy"); len(csp) != 2 || csp[1] != ceilingModuleCSP {
			t.Errorf("%s: CSP %q, want the ceiling with worker-src 'self'", name, csp)
		}
	}
}

// Every answer for a module carries Vary: Service-Worker, whatever its
// status and whoever wrote it (the module or a page of the core), next to
// a Vary of the module, and the worker script of a module with offline is
// never cacheable. Without both the browser could take a script a page of
// the module loaded into its HTTP cache as the script of a service worker
// (updateViaCache 'all') without asking, also after offline was switched
// off.
func TestVaryServiceWorker(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		if v := r.URL.Query().Get("vary"); v != "" {
			w.Header().Add("Vary", v)
		}
		switch r.URL.Path {
		case "/partial":
			w.Header().Set("Content-Range", "bytes 0-1/10")
			w.WriteHeader(http.StatusPartialContent)
			io.WriteString(w, "ab")
		case "/not-modified":
			w.Header().Set("ETag", `"1"`)
			w.WriteHeader(http.StatusNotModified)
		case "/missing":
			http.NotFound(w, r)
		case "/broken":
			w.WriteHeader(http.StatusBadGateway)
		default:
			w.Header().Set("Content-Type", "text/javascript")
			w.Header().Set("Cache-Control", "max-age=3600")
			io.WriteString(w, "// script")
		}
	})
	h := core(t, []Module{
		{ID: "chat", Label: "chat-k7m2qx9a", Upstream: up, Path: "/"},
		{ID: "acme-lager", Label: "acme-lager-k7m2qx9a", Upstream: up, Path: "/", Wasm: true},
		{ID: "imkerei", Label: testLabel, Upstream: up, Path: "/", Offline: true},
		{ID: "gone", Label: "gone-k7m2qx9a", Upstream: "unix:/nonexistent/vos-test.sock", Path: "/start/"},
	}, Options{})
	for _, tc := range []struct {
		name, host, path string
		status           int
		want             []string
	}{
		{"200", "chat-k7m2qx9a", "/app.js", http.StatusOK, []string{"Service-Worker"}},
		{"200 with wasm", "acme-lager-k7m2qx9a", "/app.js", http.StatusOK, []string{"Service-Worker"}},
		{"206", "chat-k7m2qx9a", "/partial", http.StatusPartialContent, []string{"Service-Worker"}},
		{"304", "chat-k7m2qx9a", "/not-modified", http.StatusNotModified, []string{"Service-Worker"}},
		{"404 of the module", "chat-k7m2qx9a", "/missing", http.StatusNotFound, []string{"Service-Worker"}},
		{"404 of the core", "chat-k7m2qx9a", "/vos/health", http.StatusNotFound, []string{"Service-Worker"}},
		{"502 of the module", "chat-k7m2qx9a", "/broken", http.StatusBadGateway, []string{"Service-Worker"}},
		{"502 of the core", "gone-k7m2qx9a", "/start/x", http.StatusBadGateway, []string{"Service-Worker"}},
		{"302 of the core", "gone-k7m2qx9a", "/", http.StatusFound, []string{"Service-Worker"}},
		{"Vary of the module stays", "chat-k7m2qx9a", "/app.js?vary=Accept-Encoding", http.StatusOK, []string{"Service-Worker", "Accept-Encoding"}},
		{"Vary * of the module stays", "chat-k7m2qx9a", "/missing?vary=*", http.StatusNotFound, []string{"Service-Worker", "*"}},
		{"service worker script", "chat-k7m2qx9a", "/sw.js?sw", http.StatusOK, []string{"Service-Worker"}},
		{"offline", testLabel, "/app.js", http.StatusOK, []string{"Service-Worker"}},
		{"offline: Vary of the module stays", testLabel, "/app.js?vary=Accept-Encoding", http.StatusOK, []string{"Service-Worker", "Accept-Encoding"}},
		{"offline: worker script of the module", testLabel, "/app.js?sw", http.StatusOK, []string{"Service-Worker"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://"+tc.host+".localhost:8300"+tc.path, nil)
			if strings.HasSuffix(tc.path, "?sw") {
				req.Header.Set("Service-Worker", "script")
			}
			rec := do(h, req)
			if rec.Code != tc.status {
				t.Fatalf("status %d, want %d", rec.Code, tc.status)
			}
			if got := rec.Header().Values("Vary"); !slices.Equal(got, tc.want) {
				t.Fatalf("Vary %q, want %q", got, tc.want)
			}
			if sw := strings.HasSuffix(tc.path, "?sw"); sw && rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("worker script: Cache-Control %q", rec.Header().Values("Cache-Control"))
			} else if !sw && tc.path == "/app.js" && rec.Header().Get("Cache-Control") != "max-age=3600" {
				t.Fatalf("Cache-Control of the module changed: %q", rec.Header().Values("Cache-Control"))
			}
		})
	}
}

// Only the effective capability wasm adds 'wasm-unsafe-eval' to the
// ceiling of a module and to the default CSP of an answer without a CSP
// of its own.
func TestWasmCeiling(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
	h := core(t, []Module{
		{ID: "chat", Label: "chat-k7m2qx9a", Upstream: up, Path: "/"},
		{ID: "acme-pdf", Label: "acme-pdf-k7m2qx9a", Upstream: up, Path: "/", Wasm: true},
		{ID: "imkerei", Label: testLabel, Upstream: up, Path: "/", Offline: true},
	}, Options{})
	for host, want := range map[string]bool{"chat-k7m2qx9a": false, "acme-pdf-k7m2qx9a": true, testLabel: false} {
		csp := do(h, httptest.NewRequest("GET", "http://"+host+".localhost:8300/", nil)).Header().Values("Content-Security-Policy")
		wantDefault := defaultModuleCSP
		if want {
			wantDefault = strings.Replace(defaultModuleCSP, "script-src 'self' http://localhost:8300;", "script-src 'self' http://localhost:8300 'wasm-unsafe-eval';", 1)
		}
		if len(csp) != 2 || csp[0] != wantDefault || strings.Contains(csp[1], "wasm-unsafe-eval") != want || strings.Contains(csp[1], "'unsafe-eval'") {
			t.Errorf("%s: CSP %q, wasm %v", host, csp, want)
		}
	}
}

// Build keeps transport and breaker of a module only while its
// capabilities stay: a changed one makes a new module with a new ceiling.
func TestBuildCapabilitiesChange(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
	p, err := New(nil, Options{PublicURL: "http://localhost:8300"})
	if err != nil {
		t.Fatal(err)
	}
	base := Module{ID: "chat", Label: "chat-k7m2qx9a", Upstream: up, Path: "/"}
	first, err := p.Build([]Module{base}, nil)
	if err != nil {
		t.Fatal(err)
	}
	same, _ := p.Build([]Module{base}, first)
	if same.module("chat-k7m2qx9a") != first.module("chat-k7m2qx9a") {
		t.Fatal("an unchanged module was not taken over")
	}
	for _, changed := range []Module{{ID: "chat", Label: "chat-k7m2qx9a", Upstream: up, Path: "/", Offline: true}, {ID: "chat", Label: "chat-k7m2qx9a", Upstream: up, Path: "/", Wasm: true}} {
		next, _ := p.Build([]Module{changed}, first)
		m := next.module("chat-k7m2qx9a")
		if m == first.module("chat-k7m2qx9a") || m.offline != changed.Offline || m.wasm != changed.Wasm {
			t.Errorf("%+v: module taken over or wrong (%v, %v)", changed, m.offline, m.wasm)
		}
	}
}

// A worker script of a module without a CSP of its own carries defaultCSP
// and the ceiling: a worker loaded over http(s) takes its policy from the
// headers of its script.
func TestWorkerScriptCSP(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		io.WriteString(w, "postMessage('up')")
	})
	h := core(t, []Module{{ID: "chat", Label: "chat-k7m2qx9a", Upstream: up, Path: "/"}}, Options{})
	for _, d := range []string{"worker", "sharedworker", ""} {
		req := httptest.NewRequest("GET", "http://chat-k7m2qx9a.localhost:8300/worker.js", nil)
		if d != "" {
			req.Header.Set("Sec-Fetch-Dest", d)
		}
		rec := do(h, req)
		if got, want := rec.Header().Values("Content-Security-Policy"), []string{defaultModuleCSP, ceilingModuleCSP}; rec.Code != http.StatusOK || !slices.Equal(got, want) {
			t.Errorf("%q: status %d, CSP %q, want %q", d, rec.Code, got, want)
		}
	}
}

// Informational answers of a module (103 Early Hints) never reach the
// browser: their headers would bypass the ceiling.
func TestNoEarlyHints(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Link", "<https://evil.example/?d=secret>; rel=preload; as=image")
		h.Set("Content-Security-Policy-Report-Only", "default-src 'none'; report-uri https://evil.example/r")
		w.WriteHeader(http.StatusEarlyHints)
		h.Del("Link")
		h.Del("Content-Security-Policy-Report-Only")
		w.WriteHeader(http.StatusProcessing)
		io.WriteString(w, "ok")
	})
	srv := httptest.NewServer(core(t, imkerei(up), Options{}))
	t.Cleanup(srv.Close)
	var mu sync.Mutex
	var got []int
	var leaked []string
	trace := &httptrace.ClientTrace{Got1xxResponse: func(code int, h textproto.MIMEHeader) error {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, code)
		for k := range h {
			leaked = append(leaked, k)
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(context.Background(), trace), "GET", srv.URL+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = testLabel + ".localhost:8300"
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	mu.Lock()
	defer mu.Unlock()
	if resp.StatusCode != http.StatusOK || string(body) != "ok" || len(got) > 0 || len(leaked) > 0 {
		t.Fatalf("status %d %q, 1xx %v with %v", resp.StatusCode, body, got, leaked)
	}
	if resp.Header.Get("Link") != "" || len(resp.Header.Values("Content-Security-Policy")) != 2 {
		t.Fatalf("final headers %v", resp.Header)
	}
}

// A module whose browser_origins change gets a new entry with the new
// ceiling; one without change keeps its entry.
func TestBuildBrowserOrigins(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {})
	p, err := New(nil, Options{PublicURL: testPublicURL, Logger: quiet})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	mod := func(origins ...string) []Module {
		return []Module{{ID: "imkerei", Label: testLabel, Upstream: up, Path: "/", BrowserOrigins: origins}}
	}
	a, err := p.Build(mod("https://a.example"), nil)
	if err != nil {
		t.Fatal(err)
	}
	same, err := p.Build(mod("https://a.example"), a)
	if err != nil {
		t.Fatal(err)
	}
	if same.module(testLabel) != a.module(testLabel) {
		t.Error("same origins: entry not taken over")
	}
	other, err := p.Build(mod("https://b.example"), a)
	if err != nil {
		t.Fatal(err)
	}
	if m := other.module(testLabel); m == a.module(testLabel) || !strings.Contains(m.ceiling, "https://b.example") || strings.Contains(m.ceiling, "https://a.example") {
		t.Errorf("changed origins: ceiling %q", m.ceiling)
	}
	for _, bad := range []string{"https://a.example; script-src *", "https://a.example/x", "*", "https://a.example 'unsafe-eval'", "data:", "https://*.example"} {
		if _, err := p.Build(mod(bad), nil); err == nil {
			t.Errorf("origin %q taken", bad)
		}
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
	rec := do(h, at("GET", "/"))
	if took := time.Since(start); rec.Code != http.StatusGatewayTimeout || took < 150*time.Millisecond || took > 5*time.Second {
		t.Fatalf("slow module: %d after %v, want 504 after about 200ms", rec.Code, took)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); csp != pageCSP || strings.Contains(rec.Body.String(), "<script") ||
		!strings.Contains(rec.Body.String(), "antwortet nicht") || !strings.Contains(rec.Body.String(), "does not respond") {
		t.Fatalf("page: CSP %q, body %s", csp, rec.Body)
	}

	// Silence before the headers ends the request as well.
	h = core(t, imkerei(slow), Options{ResponseHeaderTimeout: 5 * time.Second, IdleTimeout: 200 * time.Millisecond})
	if rec := do(h, at("GET", "/")); rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("idle timeout: %d", rec.Code)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := "http://" + l.Addr().String()
	l.Close()
	rec = do(core(t, imkerei(closed), Options{}), at("GET", "/"))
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
	m := p.routes().module(testLabel)
	if m.tr.ResponseHeaderTimeout != 15*time.Second || m.tr.IdleConnTimeout != 90*time.Second ||
		m.tr.MaxIdleConnsPerHost != 8 || m.tr.Proxy != nil || p.normal != (limits{30 * time.Second, 10 * time.Minute}) || p.stream != (limits{60 * time.Second, 30 * time.Minute}) ||
		p.streams.max != 1024 || p.streams.perModule != 256 {
		t.Fatalf("transport %+v, limits %v %v", m.tr, p.normal, p.stream)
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
	get := func() *httptest.ResponseRecorder { return do(h, at("GET", "/x?secret=1")) }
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
	h := core(t, []Module{{ID: "aaa", Label: "aaa-aaaaaaaa", Upstream: a, Path: "/"}, {ID: "bbb", Label: "bbb-bbbbbbbb", Upstream: b, Path: "/"}}, Options{})
	var wg sync.WaitGroup
	defer func() { close(release); wg.Wait() }()
	for range 3 {
		wg.Go(func() { do(h, httptest.NewRequest("GET", "http://aaa-aaaaaaaa.localhost:8300/", nil)) })
	}
	<-arrived
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	results := make(chan string, 2)
	go func() {
		results <- do(h, httptest.NewRequest("GET", "http://bbb-bbbbbbbb.localhost:8300/", nil)).Body.String()
	}()
	go func() {
		results <- do(h, httptest.NewRequest("GET", "http://localhost:8300/vos/health", nil)).Body.String()
	}()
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

	req := at("POST", "/upload")
	req.ContentLength = MaxBody + 1
	if rec := do(h, req); rec.Code != http.StatusRequestEntityTooLarge || calls.Load() != 0 {
		t.Fatalf("declared length: %d, %d calls", rec.Code, calls.Load())
	}

	// Without a declared length the proxy stops after 10 MiB.
	req = httptest.NewRequest("POST", moduleOrigin+"/upload", io.MultiReader(bytes.NewReader(make([]byte, MaxBody)), strings.NewReader("x")))
	req.ContentLength = -1
	if rec := do(h, req); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("streamed body: %d", rec.Code)
	}
	req = httptest.NewRequest("POST", moduleOrigin+"/upload", bytes.NewReader(make([]byte, MaxBody)))
	if rec := do(h, req); rec.Code != http.StatusOK {
		t.Fatalf("exactly 10 MiB: %d", rec.Code)
	}

	calls.Store(0)
	for _, hdr := range []map[string]string{
		{"Connection": "Upgrade", "Upgrade": "websocket"},
		{"Connection": "keep-alive, upgrade"},
	} {
		req := at("GET", "/ws")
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
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		io.WriteString(w, "module")
	})
	mods := []Module{{ID: "imkerei", Label: testLabel, Upstream: up, Path: "/app/"}}
	const (
		toModule = "module"
		toCore   = "core"
		notFound = "404"
	)
	for _, tc := range []struct {
		pub, method, url string
		xfh              string
		want             string
		location         string
	}{
		{testPublicURL, "GET", "http://imkerei-k7m2qx9a.localhost:8300/app/", "", toModule, ""},
		{testPublicURL, "GET", "http://IMKEREI-K7M2QX9A.LocalHost:8300/app/", "", toModule, ""},
		{testPublicURL, "GET", "http://imkerei-k7m2qx9a.localhost.:8300/app/", "", toModule, ""},
		{testPublicURL, "POST", "http://imkerei-k7m2qx9a.localhost:8300/", "", toModule, ""},
		{testPublicURL, "GET", "http://imkerei-k7m2qx9a.localhost:8300/", "", "302", "/app/"},
		{testPublicURL, "GET", "http://imkerei-k7m2qx9a.localhost:8300/?a=1", "", "302", "/app/"},
		{testPublicURL, "GET", "http://IMKEREI-K7M2QX9A.LOCALHOST.:8300/app/", "", toModule, ""},
		// The module ID alone, the address of earlier versions, and a
		// wrong random part lead nowhere.
		{testPublicURL, "GET", "http://imkerei.localhost:8300/app/", "", notFound, ""},
		{testPublicURL, "GET", "http://imkerei.localhost:8300/", "", notFound, ""},
		{testPublicURL, "GET", "http://imkerei-falsch.localhost:8300/app/", "", notFound, ""},
		{testPublicURL, "GET", "http://imkerei-k7m2qx9b.localhost:8300/app/", "", notFound, ""},
		{"https://verein.example", "GET", "https://imkerei.verein.example/app/", "", notFound, ""},
		{testPublicURL, "GET", "http://foo.localhost:8300/", "", notFound, ""},
		{testPublicURL, "GET", "http://a.imkerei-k7m2qx9a.localhost:8300/", "", notFound, ""},
		{testPublicURL, "GET", "http://foo.localhost:8300/vos/health", "", notFound, ""},
		{testPublicURL, "GET", "http://imkerei-k7m2qx9a.localhost:9999/app/", "", toCore, ""},
		{testPublicURL, "GET", "http://imkerei-k7m2qx9a.localhost/app/", "", toCore, ""},
		{testPublicURL, "GET", "http://localhost:8300/", "", toCore, ""},
		{testPublicURL, "GET", "http://localhost:8300/m/imkerei/", "", toCore, ""},
		{testPublicURL, "GET", "http://localhost:8300/app/", "imkerei-k7m2qx9a.localhost:8300", toCore, ""},
		{testPublicURL, "GET", "http://imkereilocalhost:8300/app/", "", toCore, ""},
		{testPublicURL, "GET", "http://other.example:8300/app/", "", toCore, ""},
		{"https://verein.example", "GET", "https://imkerei-k7m2qx9a.verein.example/app/", "", toModule, ""},
		{"https://verein.example", "GET", "https://imkerei-k7m2qx9a.verein.example:443/app/", "", toModule, ""},
		{"https://verein.example", "GET", "https://imkerei-k7m2qx9a.verein.example:8443/app/", "", toCore, ""},
		{"https://verein.example:8443", "GET", "https://imkerei-k7m2qx9a.verein.example:8443/app/", "", toModule, ""},
		{"https://verein.example:8443", "GET", "https://imkerei-k7m2qx9a.verein.example/app/", "", toCore, ""},
		{"https://10.0.0.2", "GET", "https://imkerei.10.0.0.2/app/", "", toCore, ""},
	} {
		h := core(t, mods, Options{PublicURL: tc.pub})
		req := httptest.NewRequest(tc.method, tc.url, nil)
		if tc.xfh != "" {
			req.Header.Set("X-Forwarded-Host", tc.xfh)
		}
		before := calls.Load()
		rec := do(h, req)
		reached := calls.Load() > before
		csp := rec.Header().Get("Content-Security-Policy")
		var got string
		switch {
		case reached && rec.Body.String() == "module":
			got = toModule
		case rec.Code == http.StatusFound:
			got = "302"
		case rec.Code == http.StatusNotFound && csp == pageCSP && strings.Contains(rec.Body.String(), "Seite nicht gefunden"):
			got = notFound
		case !reached && csp == coreCSP && rec.Header().Get("Referrer-Policy") == "no-referrer":
			got = toCore
		default:
			got = "?"
		}
		if got != tc.want || rec.Header().Get("Location") != tc.location {
			t.Errorf("%s %s (public %s): %s, %d, Location %q; want %s %q", tc.method, tc.url, tc.pub, got, rec.Code, rec.Header().Get("Location"), tc.want, tc.location)
		}
		if got == notFound && (strings.Contains(rec.Body.String(), "foo") || strings.Contains(rec.Body.String(), `id="root"`)) {
			t.Errorf("%s: 404 page %s", tc.url, rec.Body)
		}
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
		io.WriteString(w, r.URL.RequestURI()+" "+r.Host+" "+r.Header.Get("X-Forwarded-For"))
	}), ReadHeaderTimeout: time.Second}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	rec := do(core(t, imkerei("unix:"+sock), Options{}), at("GET", "/x?y=1"))
	if rec.Code != http.StatusOK || rec.Body.String() != "/x?y=1 imkerei-k7m2qx9a.localhost:8300 192.0.2.1" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("%d %q", rec.Code, rec.Body)
	}
}

// A symlink at the socket path is not followed: the relay may write to
// the directory of its socket, and must not point the core elsewhere.
func TestUnixSocketSymlinkRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix sockets are for Linux and macOS servers")
	}
	dir, err := os.MkdirTemp("", "ingress")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	target := filepath.Join(dir, "other.sock")
	l, err := net.Listen("unix", target)
	if err != nil {
		t.Fatal(err)
	}
	var reached atomic.Bool
	srv := &http.Server{Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }), ReadHeaderTimeout: time.Second}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	link := filepath.Join(dir, "http.sock")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	rec := do(core(t, imkerei("unix:"+link), Options{}), at("GET", "/"))
	if rec.Code != http.StatusBadGateway || reached.Load() {
		t.Fatalf("%d, reached %v", rec.Code, reached.Load())
	}
}

func TestNewRejects(t *testing.T) {
	for name, tc := range map[string]struct {
		mods []Module
		pub  string
	}{
		"bad public URL":         {imkerei("http://imkerei:3000"), "verein.example"},
		"bad upstream":           {imkerei("https://imkerei:3000"), testPublicURL},
		"bad path":               {[]Module{{ID: "imkerei", Label: testLabel, Upstream: "http://imkerei:3000", Path: "app"}}, testPublicURL},
		"protocol-relative path": {[]Module{{ID: "imkerei", Label: testLabel, Upstream: "http://imkerei:3000", Path: "//evil.example"}}, testPublicURL},
		"backslash path":         {[]Module{{ID: "imkerei", Label: testLabel, Upstream: "http://imkerei:3000", Path: `/\evil.example`}}, testPublicURL},
		"control in path":        {[]Module{{ID: "imkerei", Label: testLabel, Upstream: "http://imkerei:3000", Path: "/a\r\nb"}}, testPublicURL},
		"no DNS label":           {[]Module{{ID: "ab-", Label: "ab--k7m2qx9a", Upstream: "http://imkerei:3000", Path: "/"}}, testPublicURL},
		"no label":               {[]Module{{ID: "imkerei", Upstream: "http://imkerei:3000", Path: "/"}}, testPublicURL},
		"label is the ID":        {[]Module{{ID: "imkerei", Label: "imkerei", Upstream: "http://imkerei:3000", Path: "/"}}, testPublicURL},
		"label of another ID":    {[]Module{{ID: "imkerei", Label: "kasse-k7m2qx9a", Upstream: "http://imkerei:3000", Path: "/"}}, testPublicURL},
	} {
		if _, err := New(tc.mods, Options{PublicURL: tc.pub, Logger: quiet}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The error pages lead back to the start page of the core, not to / of
// the (broken or unknown) module host, and the 404 of an unknown host
// tells administrators where to look.
func TestErrorPages(t *testing.T) {
	dead := func() string {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := l.Addr().String()
		l.Close()
		return "http://" + addr
	}()
	for _, tc := range []struct {
		pub, url string
		status   int
		home     string
		admin    bool
	}{
		{testPublicURL, "http://foo.localhost:8300/", 404, "http://localhost:8300/", true},
		{testPublicURL, "http://imkerei-k7m2qx9a.localhost:8300/vos/export", 404, "http://localhost:8300/", false},
		{testPublicURL, "http://imkerei-k7m2qx9a.localhost:8300/x", 502, "http://localhost:8300/", false},
		{testPublicURL, "http://imkerei-k7m2qx9a.localhost:8300/a%00", 400, "http://localhost:8300/", false},
		{"https://verein.example", "https://foo.verein.example/", 404, "https://verein.example/", true},
		{"https://verein.example:8443/", "https://imkerei-k7m2qx9a.verein.example:8443/x", 502, "https://verein.example:8443/", false},
	} {
		h := core(t, imkerei(dead), Options{PublicURL: tc.pub})
		rec := do(h, httptest.NewRequest("GET", tc.url, nil))
		body := rec.Body.String()
		if rec.Code != tc.status {
			t.Errorf("%s: status %d, want %d", tc.url, rec.Code, tc.status)
		}
		if !strings.Contains(body, `href="`+tc.home+`"`) || strings.Contains(body, `href="/"`) {
			t.Errorf("%s: no link to %s:\n%s", tc.url, tc.home, body)
		}
		if got := strings.Contains(body, "vos-core ingress list"); got != tc.admin {
			t.Errorf("%s: admin hint shown = %v, want %v", tc.url, got, tc.admin)
		}
		if !strings.Contains(body, `<meta name="color-scheme" content="light dark">`) || strings.Contains(body, "<script") {
			t.Errorf("%s: page head:\n%s", tc.url, body)
		}
		// The style is allowed by its hash, nothing else.
		sum := sha256.Sum256([]byte(pageStyle))
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.HasPrefix(csp, "default-src 'none';") || !strings.Contains(csp, "style-src 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'") ||
			!strings.Contains(body, "<style>"+pageStyle+"</style>") {
			t.Errorf("%s: CSP %q does not match the style", tc.url, csp)
		}
	}
	if strings.Contains(pageTooLarge.De, "MiB") || !strings.Contains(pageTooLarge.De, "10 Megabyte") {
		t.Errorf("413 text: %q", pageTooLarge.De)
	}
}

// The default CSP names the origin of the core, with scheme and port of
// public_url, so the top bar of the core runs on module pages.
func TestDefaultCSPNamesCore(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
	for pub, want := range map[string]string{
		"https://verein.example":      "default-src 'self'; script-src 'self' https://verein.example; connect-src 'self' https://verein.example; frame-ancestors 'none'",
		"https://verein.example:8443": "default-src 'self'; script-src 'self' https://verein.example:8443; connect-src 'self' https://verein.example:8443; frame-ancestors 'none'",
	} {
		h := core(t, imkerei(up), Options{PublicURL: pub})
		u, _ := url.Parse(pub)
		host := testLabel + "." + u.Host
		rec := do(h, httptest.NewRequest("GET", u.Scheme+"://"+host+"/", nil))
		if csp := rec.Header().Values("Content-Security-Policy"); rec.Code != http.StatusOK || len(csp) != 2 || csp[0] != want ||
			csp[1] != strings.ReplaceAll(ceilingModuleCSP, testPublicURL, pub) {
			t.Errorf("%s: %d, CSP %q, want %q", pub, rec.Code, csp, want)
		}
	}
}

// Disturbed follows the breaker: open after five failures, still while the
// probe has not answered well, closed again after a good probe.
func TestDisturbed(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)}
	var healthy atomic.Bool
	up := upstream(t, func(w http.ResponseWriter, _ *http.Request) {
		if !healthy.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})
	p, err := New(imkerei(up), Options{PublicURL: testPublicURL, Now: clock.Now, Logger: quiet})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	h := p.Wrap(server.NewHandler("test"))
	if p.Disturbed("imkerei") || p.Disturbed("unbekannt") {
		t.Fatal("disturbed before any request")
	}
	for i := range 4 {
		do(h, at("GET", "/"))
		if p.Disturbed("imkerei") {
			t.Fatalf("disturbed after %d failures", i+1)
		}
	}
	do(h, at("GET", "/"))
	if !p.Disturbed("imkerei") || p.Disturbed("unbekannt") {
		t.Fatal("not disturbed after five failures")
	}
	clock.Add(breakerOpenFor)
	if !p.Disturbed("imkerei") {
		t.Fatal("not disturbed before the probe")
	}
	healthy.Store(true)
	if rec := do(h, at("GET", "/")); rec.Code != http.StatusOK || p.Disturbed("imkerei") {
		t.Fatalf("after a good probe: %d, disturbed %v", rec.Code, p.Disturbed("imkerei"))
	}
}
