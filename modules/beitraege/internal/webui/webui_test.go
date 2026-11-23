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
		"manifest.webmanifest": {Data: []byte(`{"name":"Beiträge"}`)},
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
		{"rates route", "GET", "/rates", built(), 200, "text/html", "no-store", `<div id="root">`},
		{"payers route", "GET", "/payers", built(), 200, "text/html", "no-store", `<div id="root">`},
		{"setup route with step", "GET", "/einrichten?step=3", built(), 200, "text/html", "no-store", `<div id="root">`},
		{"reductions route", "GET", "/reductions", built(), 200, "text/html", "no-store", `<div id="root">`},
		{"item route with pseudonym", "GET", "/item?member=AnnaAnna&fee_type=ft&period=2027", built(), 200, "text/html", "no-store", `<div id="root">`},
		{"service worker", "GET", "/sw.js", built(), 200, "javascript", "no-cache", "self"},
		{"index by name", "GET", "/index.html", built(), 200, "text/html", "no-store", `<div id="root">`},
		{"asset is immutable", "GET", "/assets/x.js", built(), 200, "javascript", immutable, "console.log"},
		{"css asset", "GET", "/assets/x.css", built(), 200, "text/css", immutable, "body{}"},
		{"manifest", "GET", "/manifest.webmanifest", built(), 200, "application/manifest+json", "no-cache", "Beiträge"},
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
		{"not built: route", "GET", "/rates", notBuilt, 404, "application/json", "no-store", "ui_not_built"},
		{"not built: dot file", "GET", "/.gitkeep", notBuilt, 404, "application/json", "no-store", "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			New(tt.files, testCSP).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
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
			// The shell carries its CSP; every other file keeps the
			// default of the ingress.
			wantCSP := ""
			if tt.status == 200 && strings.Contains(tt.ctype, "text/html") {
				wantCSP = testCSP
			}
			if csp := rec.Header().Get("Content-Security-Policy"); csp != wantCSP {
				t.Errorf("CSP %q, want %q", csp, wantCSP)
			}
			// Pseudonyms in the address of a page stay in the origin.
			if rp := rec.Header().Get("Referrer-Policy"); rp != "same-origin" {
				t.Errorf("Referrer-Policy %q, want same-origin", rp)
			}
			if tt.status == 404 && strings.Contains(rec.Body.String(), "root") {
				t.Error("404 with the shell")
			}
		})
	}
}

const testCSP = "default-src 'self'; script-src 'self' https://verein.example"

// TestCSP: the default CSP of the ingress plus the core for scripts and
// requests; without a core only 'self'. Never a third host.
func TestCSP(t *testing.T) {
	for _, tc := range []struct {
		name, core, want string
	}{
		{"core", "https://verein.example",
			"default-src 'self'; script-src 'self' https://verein.example; connect-src 'self' https://verein.example; img-src 'self'; frame-ancestors 'none'"},
		{"test core", "http://localhost:8399",
			"default-src 'self'; script-src 'self' http://localhost:8399; connect-src 'self' http://localhost:8399; img-src 'self'; frame-ancestors 'none'"},
		{"no core", "",
			"default-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self'; frame-ancestors 'none'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			csp := CSP(tc.core)
			if csp != tc.want {
				t.Fatalf("CSP = %q\nwant  %q", csp, tc.want)
			}
			if strings.Contains(csp, "unsafe") {
				t.Fatalf("CSP allows unsafe sources: %q", csp)
			}
			h := New(built(), csp)
			for _, p := range []string{"/", "/index.html", "/rates", "/payers"} {
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
				if got := rec.Header().Get("Content-Security-Policy"); got != tc.want {
					t.Errorf("%s: CSP %q", p, got)
				}
			}
			for _, p := range []string{"/assets/x.js", "/assets/x.css", "/sw.js", "/icon.svg", "/api/x"} {
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
				if got := rec.Header().Get("Content-Security-Policy"); got != "" {
					t.Errorf("%s: CSP %q, want the default of the ingress", p, got)
				}
			}
		})
	}
}

// The style hash of the pages to print goes into style-src, beside the
// files of the UI; still no 'unsafe-inline'. The hash is a fixed sample:
// CSP only places what it gets, so a change of print.css does not touch
// this test (TestUICSP in package api checks the real printout.StyleSource).
func TestCSPStyles(t *testing.T) {
	const hash = "'sha256-YneXq2IiG7g++n0iet0x/UM/vAhKgUwezkwCMbstTzY='"
	got := CSP("https://verein.example", hash)
	want := "default-src 'self'; script-src 'self' https://verein.example; connect-src 'self' https://verein.example; style-src 'self' " + hash + "; img-src 'self'; frame-ancestors 'none'"
	if got != want {
		t.Fatalf("CSP = %q\nwant  %q", got, want)
	}
	if strings.Contains(got, "unsafe") {
		t.Fatalf("CSP allows unsafe sources: %q", got)
	}
}

func TestEmbedded(t *testing.T) {
	// Compiles and answers with or without a build in static/.
	rec := httptest.NewRecorder()
	Handler(CSP("")).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != 200 && !(rec.Code == 404 && strings.Contains(rec.Body.String(), "ui_not_built")) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
