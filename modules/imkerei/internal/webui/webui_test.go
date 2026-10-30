package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

const shell = `<!doctype html><html><head><script type="module" src="/assets/x.js"></script></head><body><div id="root"></div></body></html>`

func built() fstest.MapFS {
	return fstest.MapFS{
		".gitkeep":             {},
		"index.html":           {Data: []byte(shell)},
		"assets/x.js":          {Data: []byte("console.log(1)")},
		"assets/x.css":         {Data: []byte("body{}")},
		"icon.svg":             {Data: []byte("<svg/>")},
		"sw.js":                {Data: []byte("self.addEventListener()")},
		"manifest.webmanifest": {Data: []byte(`{"name":"Imkerei"}`)},
	}
}

func TestHandler(t *testing.T) {
	const immutable = "public, max-age=31536000, immutable"
	notBuilt := fstest.MapFS{".gitkeep": {}}
	tests := []struct {
		name   string
		method string
		path   string
		files  fstest.MapFS
		status int
		ctype  string
		cache  string
		body   string
	}{
		{"root is the shell", "GET", "/", built(), 200, "text/html", "no-store", `<div id="root">`},
		{"head on root", "HEAD", "/", built(), 200, "text/html", "no-store", ""},
		{"apiaries route", "GET", "/apiaries", built(), 200, "text/html", "no-store", `<div id="root">`},
		{"hive route", "GET", "/hives/00000000-0000-4000-8000-000000000002", built(), 200, "text/html", "no-store", `<div id="root">`},
		{"inspection edit route", "GET", "/inspections/x/edit", built(), 200, "text/html", "no-store", `<div id="root">`},
		{"service worker", "GET", "/sw.js", built(), 200, "javascript", "no-cache", "self"},
		{"index by name", "GET", "/index.html", built(), 200, "text/html", "no-store", `<div id="root">`},
		{"asset is immutable", "GET", "/assets/x.js", built(), 200, "javascript", immutable, "console.log"},
		{"css asset", "GET", "/assets/x.css", built(), 200, "text/css", immutable, "body{}"},
		{"manifest", "GET", "/manifest.webmanifest", built(), 200, "application/manifest+json", "no-cache", "Imkerei"},
		{"icon", "GET", "/icon.svg", built(), 200, "image/svg+xml", "no-cache", "<svg/>"},
		{"api is never the shell", "GET", "/api/unknown", built(), 404, "application/json", "no-store", "not_found"},
		{"api root", "GET", "/api", built(), 404, "application/json", "no-store", "not_found"},
		{"vos is never the shell", "GET", "/vos/x", built(), 404, "application/json", "no-store", "not_found"},
		{"login is never the shell", "GET", "/login", built(), 404, "application/json", "no-store", "not_found"},
		{"below login", "GET", "/login/x", built(), 404, "application/json", "no-store", "not_found"},
		{"callback", "GET", "/callback", built(), 404, "application/json", "no-store", "not_found"},
		{"logout by GET", "GET", "/logout", built(), 404, "application/json", "no-store", "not_found"},
		{"dot file", "GET", "/.gitkeep", built(), 404, "application/json", "no-store", "not_found"},
		{"missing asset", "GET", "/assets/gone.js", built(), 404, "application/json", "no-store", "not_found"},
		{"missing file", "GET", "/favicon.ico", built(), 404, "application/json", "no-store", "not_found"},
		{"post", "POST", "/", built(), 404, "application/json", "no-store", "not_found"},
		{"traversal is cleaned", "GET", "/assets/../index.html", built(), 200, "text/html", "no-store", `<div id="root">`},
		{"not built: root", "GET", "/", notBuilt, 404, "application/json", "no-store", `{"error":"ui_not_built"}`},
		{"not built: route", "GET", "/apiaries", notBuilt, 404, "application/json", "no-store", "ui_not_built"},
		{"not built: dot file", "GET", "/.gitkeep", notBuilt, 404, "application/json", "no-store", "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			New(tt.files).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.status {
				t.Fatalf("status %d, want %d", rec.Code, tt.status)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, tt.ctype) {
				t.Errorf("Content-Type %q, want %q", ct, tt.ctype)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != tt.cache {
				t.Errorf("Cache-Control %q, want %q", cc, tt.cache)
			}
			if !strings.Contains(rec.Body.String(), tt.body) {
				t.Errorf("body %q, want %q", rec.Body.String(), tt.body)
			}
			if csp := rec.Header().Get("Content-Security-Policy"); csp != "" {
				t.Errorf("own CSP %q, the ingress sets it", csp)
			}
			if tt.status == 404 && strings.Contains(rec.Body.String(), "root") {
				t.Error("404 with the shell")
			}
		})
	}
}

func TestEmbedded(t *testing.T) {
	// Compiles and answers with or without a build in static/.
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != 200 && !(rec.Code == 404 && strings.Contains(rec.Body.String(), "ui_not_built")) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
