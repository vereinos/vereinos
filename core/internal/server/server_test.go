package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/clientaddr"
	"github.com/vereinos/vereinos/core/internal/ingress"
)

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler("v-test").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/vos/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" || body["version"] != "v-test" {
		t.Fatalf("unexpected body %v", body)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("security headers missing")
	}
}

func TestUnknownPathAndMethod(t *testing.T) {
	h := NewHandler("v-test")
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/vos/nope", nil),
		httptest.NewRequest(http.MethodGet, "/assets/fehlt.js", nil),
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s: want 404, got %d", req.Method, req.URL.Path, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/vos/health", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /vos/health: want 405, got %d", rec.Code)
	}
}

func TestSecurityHeadersOnUI(t *testing.T) {
	h := NewHandler("v-test")
	for _, path := range []string{"/", "/mitglieder", "/assets/fehlt.js"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if got := rec.Header().Get("Content-Security-Policy"); got != "default-src 'self'; frame-ancestors 'none'" {
			t.Errorf("%s: CSP %q", path, got)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s: security headers missing", path)
		}
	}
}

func TestWithAPI(t *testing.T) {
	var seen []string
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusTeapot)
	})
	h := NewHandler("v-test", WithAPI("/api/v1/things", api))

	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/api/v1/things", http.StatusTeapot},
		{http.MethodPost, "/api/v1/things/abc/leave", http.StatusTeapot},
		{http.MethodGet, "/api/v1/thingsx", http.StatusNotFound},
		{http.MethodDelete, "/api/v1/things/abc", http.StatusTeapot},
		{"PROPFIND", "/api/v1/things", http.StatusTeapot},
		{http.MethodGet, "/api/v1/other", http.StatusNotFound},
		{http.MethodHead, "/api/v1/other", http.StatusNotFound},
		{http.MethodGet, "/api", http.StatusNotFound},
		{http.MethodGet, "/api/", http.StatusNotFound},
		{http.MethodPost, "/api/v1/other", http.StatusMethodNotAllowed},
		{http.MethodPost, "/", http.StatusMethodNotAllowed},
		{http.MethodGet, "/vos/health", http.StatusOK},
		{http.MethodPost, "/vos/health", http.StatusMethodNotAllowed},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != tc.want {
			t.Errorf("%s %s: status %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s %s: security headers missing", tc.method, tc.path)
		}
	}
	want := []string{"GET /api/v1/things", "POST /api/v1/things/abc/leave", "DELETE /api/v1/things/abc", "PROPFIND /api/v1/things"}
	if !slices.Equal(seen, want) {
		t.Fatalf("API saw %q, want %q", seen, want)
	}

	// The UI fallback still serves everything else; 503 until the UI is built.
	seen = nil
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/mitglieder", nil))
	if rec.Code != http.StatusOK && rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") || seen != nil {
		t.Fatalf("GET /mitglieder: status %d, type %q, API saw %q", rec.Code, rec.Header().Get("Content-Type"), seen)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/mitglieder", nil))
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("PUT /mitglieder: status %d, Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
}

func TestWithAPIRejectsBadMount(t *testing.T) {
	ok := http.NotFoundHandler()
	for _, tc := range []struct {
		prefix string
		h      http.Handler
	}{
		{"/vos/health", ok},
		{"/api/v1/things/", ok},
		{"api/v1/things", ok},
		{"/api/v1/things", nil},
		{"/oidc/", ok},
		{"/oidcx", ok},
		{"/mcp/", ok},
		{"/mcpx", ok},
		{"/.well-known/", ok},
		{"/anmelden", ok},
	} {
		t.Run(tc.prefix, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("WithAPI(%q) did not panic", tc.prefix)
				}
			}()
			WithAPI(tc.prefix, tc.h)
		})
	}
}

// The MCP gateway lives at /mcp and below; the UI fallback never sees it.
func TestWithAPIMCP(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	h := NewHandler("v-test", WithAPI("/mcp", api))
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodPost, "/mcp", http.StatusTeapot},
		{http.MethodGet, "/mcp", http.StatusTeapot},
		{http.MethodGet, "/mcp/oauth/authorize", http.StatusTeapot},
		{http.MethodPost, "/mcp/oauth/token", http.StatusTeapot},
		{http.MethodPost, "/mcpx", http.StatusMethodNotAllowed},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != tc.want {
			t.Errorf("%s %s: status %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}

func TestWithCanonicalHost(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	trusted := func(r *http.Request) bool { return r.RemoteAddr == "10.0.0.5:4000" }
	opts := []Option{
		WithAPI("/api/v1/auth", api), WithAPI("/oidc", api), WithAPI("/.well-known/openid-configuration", api), WithAPI("/mcp", api),
		WithCanonicalHost("http://verein.localhost:8300", trusted),
	}
	h := NewHandler("v-test", opts...)
	tls := NewHandler("v-test", WithCanonicalHost("https://verein.example", nil))

	const target = "http://verein.localhost:8300"
	for _, tc := range []struct {
		name         string
		h            http.Handler
		method, host string
		target       string
		remote       string
		want         string // Location, "" for no redirect
	}{
		{"foreign host", h, http.MethodGet, "localhost:8300", "/mitglieder?x=1", "", target + "/mitglieder?x=1"},
		{"HEAD", h, http.MethodHead, "localhost:8300", "/", "", target + "/"},
		{"IP address", h, http.MethodGet, "127.0.0.1:8300", "/gast", "", target + "/gast"},
		{"other port", h, http.MethodGet, "verein.localhost:9000", "/", "", target + "/"},
		{"no port is port 80", h, http.MethodGet, "verein.localhost", "/", "", target + "/"},
		{"escaped slashes stay in the path", h, http.MethodGet, "evil.example", "/%2F%2Fevil.example", "", target + "/%2F%2Fevil.example"},
		{"right host", h, http.MethodGet, "verein.localhost:8300", "/mitglieder", "", ""},
		{"case and trailing dot", h, http.MethodGet, "VERein.localhost.:8300", "/mitglieder", "", ""},
		{"https default port", tls, http.MethodGet, "verein.example", "/", "", ""},
		{"https explicit default port", tls, http.MethodGet, "verein.example:443", "/", "", ""},
		{"https foreign host", tls, http.MethodGet, "other.example", "/a", "", "https://verein.example/a"},
		{"POST", h, http.MethodPost, "localhost:8300", "/mitglieder", "", ""},
		{"health", h, http.MethodGet, "localhost:8300", "/vos/health", "", ""},
		{"unknown /vos path", h, http.MethodGet, "localhost:8300", "/vos/nope", "", ""},
		{"auth status", h, http.MethodGet, "localhost:8300", "/api/v1/auth/status", "", ""},
		{"unmounted API", h, http.MethodGet, "localhost:8300", "/api/v1/other", "", ""},
		{"oidc", h, http.MethodGet, "localhost:8300", "/oidc/authorize", "", ""},
		{"well-known", h, http.MethodGet, "localhost:8300", "/.well-known/openid-configuration", "", ""},
		{"mcp", h, http.MethodGet, "localhost:8300", "/mcp", "", ""},
		{"empty host", h, http.MethodGet, "", "/mitglieder", "", ""},
		{"trusted proxy", h, http.MethodGet, "intern:8300", "/mitglieder", "10.0.0.5:4000", ""},
		{"untrusted sender", h, http.MethodGet, "intern:8300", "/mitglieder", "10.0.0.6:4000", target + "/mitglieder"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.target, nil)
			r.Host = tc.host
			if tc.remote != "" {
				r.RemoteAddr = tc.remote
			}
			r.Header.Set("X-Forwarded-Host", "evil.example")
			rec := httptest.NewRecorder()
			tc.h.ServeHTTP(rec, r)
			if tc.want == "" {
				if rec.Code == http.StatusFound || rec.Header().Get("Location") != "" {
					t.Fatalf("redirected (%d) to %q", rec.Code, rec.Header().Get("Location"))
				}
				return
			}
			if rec.Code != http.StatusFound || rec.Header().Get("Location") != tc.want || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status %d, Location %q, Cache-Control %q; want 302 to %q, no-store",
					rec.Code, rec.Header().Get("Location"), rec.Header().Get("Cache-Control"), tc.want)
			}
		})
	}
}

// A foreign host and a path that looks like a host lead only to public_url:
// ServeMux first cleans the path with a relative redirect, then the
// canonical host takes over.
func TestWithCanonicalHostNoOpenRedirect(t *testing.T) {
	h := NewHandler("v-test", WithCanonicalHost("http://verein.localhost:8300", nil))
	uri := "//evil.example"
	for hop := 0; hop < 3; hop++ {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.URL.Path, r.RequestURI = uri, uri
		r.Host = "evil.example"
		r.Header.Set("X-Forwarded-Host", "evil.example")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		loc := rec.Header().Get("Location")
		if strings.HasPrefix(loc, "http://verein.localhost:8300/") {
			return
		}
		if !strings.HasPrefix(loc, "/") || strings.HasPrefix(loc, "//") {
			t.Fatalf("hop %d: status %d, Location %q leaves the core", hop, rec.Code, loc)
		}
		uri = loc
	}
	t.Fatal("no redirect to public_url")
}

// Module hosts are served by ingress.Wrap before the core handler, so the
// redirect never sees them.
func TestWithCanonicalHostLeavesModuleHosts(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	defer up.Close()
	const public = "http://verein.localhost:8300"
	p, err := ingress.New([]ingress.Module{{ID: "imkerei", Label: "imkerei-k7m2qx9a", Upstream: up.URL, Path: "/"}},
		ingress.Options{PublicURL: public, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	h := clientaddr.New(nil).Middleware(p.Wrap(NewHandler("v-test", WithCanonicalHost(public, nil))))
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "imkerei-k7m2qx9a.verein.localhost:8300"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusTeapot {
		t.Fatalf("module host: status %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestWithCanonicalHostRejectsBadURL(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	WithCanonicalHost("ftp://verein.example", nil)
}
