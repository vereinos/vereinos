package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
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
