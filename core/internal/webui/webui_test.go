package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

const indexHTML = `<!doctype html><html><head><script type="module" src="/assets/x.js"></script></head><body><div id="root"></div></body></html>`

func builtFS() fstest.MapFS {
	return fstest.MapFS{
		".gitkeep":             {},
		"index.html":           {Data: []byte(indexHTML)},
		"assets/x.js":          {Data: []byte("console.log(1)")},
		"assets/x.css":         {Data: []byte("body{}")},
		"robots.txt":           {Data: []byte("User-agent: *")},
		"assets/sub/y.svg":     {Data: []byte("<svg/>")},
		"sdk/topbar.v1.js":     {Data: []byte("customElements.define('vos-topbar', X)")},
		"sdk/nav.v1.js":        {Data: []byte("customElements.define('vos-nav', X)")},
		"sw.js":                {Data: []byte("self.addEventListener('push', f)")},
		"manifest.webmanifest": {Data: []byte(`{"name":"VereinOS"}`)},
		"icon-192.png":         {Data: []byte("\x89PNG\r\n\x1a\n")},
	}
}

func TestHandler(t *testing.T) {
	const immutable = "public, max-age=31536000, immutable"
	tests := []struct {
		name        string
		method      string
		path        string
		files       fstest.MapFS
		status      int
		contentType string
		cache       string
		bodyHas     string
	}{
		{"root serves index", http.MethodGet, "/", builtFS(), 200, "text/html", "no-store", `<div id="root">`},
		{"index by name", http.MethodGet, "/index.html", builtFS(), 200, "text/html", "no-store", `<div id="root">`},
		{"head on root", http.MethodHead, "/", builtFS(), 200, "text/html", "no-store", ""},
		{"asset is immutable", http.MethodGet, "/assets/x.js", builtFS(), 200, "javascript", immutable, "console.log"},
		{"css asset", http.MethodGet, "/assets/x.css", builtFS(), 200, "text/css", immutable, "body{}"},
		{"nested asset", http.MethodGet, "/assets/sub/y.svg", builtFS(), 200, "image/svg+xml", immutable, "<svg/>"},
		// The top bar for modules: a fixed, versioned URL, revalidated so a
		// new core takes effect at once (sdk/topbar.md).
		{"topbar script", http.MethodGet, "/sdk/topbar.v1.js", builtFS(), 200, "text/javascript", "no-cache", "vos-topbar"},
		// The module menu, the same way (sdk/nav.md).
		{"nav script", http.MethodGet, "/sdk/nav.v1.js", builtFS(), 200, "text/javascript", "no-cache", "vos-nav"},
		// Web push: the service worker is revalidated on every check, the
		// manifest has its own type (docs/benachrichtigungen.md#push).
		{"service worker", http.MethodGet, "/sw.js", builtFS(), 200, "text/javascript", "no-cache", "addEventListener"},
		{"web app manifest", http.MethodGet, "/manifest.webmanifest", builtFS(), 200, "application/manifest+json", "no-cache", "VereinOS"},
		{"app icon is revalidated", http.MethodGet, "/icon-192.png", builtFS(), 200, "image/png", "no-cache", "PNG"},
		{"other file is revalidated", http.MethodGet, "/robots.txt", builtFS(), 200, "text/plain", "no-cache", "User-agent"},
		{"spa route", http.MethodGet, "/mitglieder", builtFS(), 200, "text/html", "no-store", `<div id="root">`},
		{"nested spa route", http.MethodGet, "/mitglieder/42/bearbeiten", builtFS(), 200, "text/html", "no-store", `<div id="root">`},
		{"spa route with trailing slash", http.MethodGet, "/mitglieder/", builtFS(), 200, "text/html", "no-store", `<div id="root">`},
		{"core api is not the ui", http.MethodGet, "/vos/nope", builtFS(), 404, "", "", ""},
		{"core api root", http.MethodGet, "/vos", builtFS(), 404, "", "", ""},
		{"module api is not the ui", http.MethodGet, "/api/x", builtFS(), 404, "", "", ""},
		{"mcp endpoint is not the ui", http.MethodGet, "/mcp", builtFS(), 404, "", "", ""},
		{"mcp oauth is not the ui", http.MethodGet, "/mcp/oauth/authorize", builtFS(), 404, "", "", ""},
		{"mcpx is a spa route", http.MethodGet, "/mcpx", builtFS(), 200, "text/html", "no-store", `<div id="root">`},
		// Module surfaces live on subdomains (package ingress); /m is no
		// longer reserved.
		{"spa route m", http.MethodGet, "/m/x", builtFS(), 200, "text/html", "no-store", `<div id="root">`},
		{"missing asset", http.MethodGet, "/assets/fehlt.js", builtFS(), 404, "", "", ""},
		{"missing asset without extension", http.MethodGet, "/assets/fehlt", builtFS(), 404, "", "", ""},
		{"assets directory", http.MethodGet, "/assets/", builtFS(), 404, "", "", ""},
		{"missing file with extension", http.MethodGet, "/favicon.ico", builtFS(), 404, "", "", ""},
		{"dot files stay hidden", http.MethodGet, "/.gitkeep", builtFS(), 404, "", "", ""},
		{"traversal is cleaned", http.MethodGet, "/assets/../index.html", builtFS(), 200, "text/html", "no-store", `<div id="root">`},
		{"not built: root shows hint", http.MethodGet, "/", fstest.MapFS{".gitkeep": {}}, 503, "text/html", "no-store", "pnpm build"},
		{"not built: spa route shows hint", http.MethodGet, "/mitglieder", fstest.MapFS{".gitkeep": {}}, 503, "text/html", "no-store", "Oberfläche nicht gebaut"},
		{"not built: api still 404", http.MethodGet, "/vos/nope", fstest.MapFS{".gitkeep": {}}, 404, "", "", ""},
		{"not built: asset still 404", http.MethodGet, "/assets/x.js", fstest.MapFS{".gitkeep": {}}, 404, "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newHandler(tt.files).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))

			if rec.Code != tt.status {
				t.Fatalf("status %d, want %d", rec.Code, tt.status)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, tt.contentType) {
				t.Errorf("Content-Type %q, want it to contain %q", ct, tt.contentType)
			}
			if tt.cache != "" && rec.Header().Get("Cache-Control") != tt.cache {
				t.Errorf("Cache-Control %q, want %q", rec.Header().Get("Cache-Control"), tt.cache)
			}
			if !strings.Contains(rec.Body.String(), tt.bodyHas) {
				t.Errorf("body %q does not contain %q", rec.Body.String(), tt.bodyHas)
			}
		})
	}
}

// The pages of guests carry their link token in the fragment; search
// engines must not index them. Other pages say nothing.
func TestGuestPagesNoIndex(t *testing.T) {
	for _, tt := range []struct {
		path    string
		noindex bool
	}{
		{"/gast", true},
		{"/gast/", true},
		{"/gast/zugang", true},
		{"/gast/start", true},
		{"/", false},
		{"/gastro", false},
		{"/konto/helfer", false},
	} {
		t.Run(tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newHandler(builtFS()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<div id="root">`) {
				t.Fatalf("GET %s: %d, want the SPA", tt.path, rec.Code)
			}
			got := rec.Header().Get("X-Robots-Tag")
			if want := map[bool]string{true: "noindex", false: ""}[tt.noindex]; got != want {
				t.Errorf("X-Robots-Tag %q, want %q", got, want)
			}
		})
	}
}

func TestNotBuiltPageIsCSPSafe(t *testing.T) {
	for _, forbidden := range []string{"<script", "<style", "style=", "version", "/home", "C:\\"} {
		if strings.Contains(strings.ToLower(notBuiltPage), strings.ToLower(forbidden)) {
			t.Errorf("hint page contains %q", forbidden)
		}
	}
}

func TestEmbeddedHandlerCompiles(t *testing.T) {
	// Works with an empty static/ (only .gitkeep) as well as with a UI build.
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK && rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("Content-Type %q", rec.Header().Get("Content-Type"))
	}
}

// After `pnpm build` (web/), the embedded UI serves the top bar and the
// module menu under their fixed URLs as JavaScript. Without a build there
// is nothing to check.
func TestEmbeddedSDKScripts(t *testing.T) {
	for _, tt := range []struct{ file, element string }{
		{"topbar.v1.js", "vos-topbar"},
		{"nav.v1.js", "vos-nav"},
	} {
		t.Run(tt.file, func(t *testing.T) {
			if _, err := static.Open("static/sdk/" + tt.file); err != nil {
				t.Skip("UI not built (cd web && pnpm build)")
			}
			rec := httptest.NewRecorder()
			Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sdk/"+tt.file, nil))
			if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") ||
				rec.Header().Get("Cache-Control") != "no-cache" || !strings.Contains(rec.Body.String(), tt.element) {
				t.Fatalf("GET /sdk/%s: %d %q %q", tt.file, rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Cache-Control"))
			}
		})
	}
}

// The service worker of the app (web/app/public/sw.js) handles web push
// only: no fetch handler, no cache, so nothing is ever served past the
// core (docs/benachrichtigungen.md#push).
func TestServiceWorkerSourceHasNoFetchHandler(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "app", "public", "sw.js"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for _, re := range []string{`addEventListener\(\s*['"]fetch['"]`, `\bonfetch\b`, `\bcaches\b`, `importScripts`} {
		if regexp.MustCompile(re).MatchString(s) {
			t.Errorf("sw.js matches %s", re)
		}
	}
	for _, want := range []string{"'push'", "'notificationclick'", "'pushsubscriptionchange'"} {
		if !strings.Contains(s, "addEventListener("+want) {
			t.Errorf("sw.js has no listener %s", want)
		}
	}
	listeners := regexp.MustCompile(`addEventListener\(\s*'([a-z]+)'`).FindAllStringSubmatch(s, -1)
	if len(listeners) != 3 {
		t.Errorf("sw.js has %d listeners, want 3: %v", len(listeners), listeners)
	}
	manifest, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "app", "public", "manifest.webmanifest"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Name     string                                       `json:"name"`
		Display  string                                       `json:"display"`
		StartURL string                                       `json:"start_url"`
		Icons    []struct{ Src, Sizes, Type, Purpose string } `json:"icons"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		t.Fatal(err)
	}
	if m.Name != "VereinOS" || m.Display != "standalone" || m.StartURL != "/" {
		t.Errorf("manifest %+v", m)
	}
	want := []struct{ Src, Sizes, Type, Purpose string }{
		{"/icon.svg", "any", "image/svg+xml", "any"},
		{"/icon-192.png", "192x192", "image/png", "any"},
		{"/icon-512.png", "512x512", "image/png", "any"},
		{"/icon-maskable-512.png", "512x512", "image/png", "maskable"},
	}
	if len(m.Icons) != len(want) {
		t.Fatalf("manifest has %d icons, want %d: %+v", len(m.Icons), len(want), m.Icons)
	}
	for i, w := range want {
		if m.Icons[i] != w {
			t.Errorf("icon %d = %+v, want %+v", i, m.Icons[i], w)
		}
	}
}
