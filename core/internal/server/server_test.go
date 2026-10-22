package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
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
		httptest.NewRequest(http.MethodGet, "/nope", nil),
		httptest.NewRequest(http.MethodPost, "/vos/health", nil),
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code < 400 {
			t.Errorf("%s %s: want error status, got %d", req.Method, req.URL.Path, rec.Code)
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
		{http.MethodGet, "/api/v1/other", http.StatusNotFound},
		{http.MethodGet, "/vos/health", http.StatusOK},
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
	if want := []string{"GET /api/v1/things", "POST /api/v1/things/abc/leave"}; !slices.Equal(seen, want) {
		t.Fatalf("API saw %q, want %q", seen, want)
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
