package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
