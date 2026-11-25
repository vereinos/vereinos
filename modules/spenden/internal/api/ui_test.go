package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/webui"
)

// TestMe: without a session 401, without spenden.lesen 403, else exactly
// rights, coreUrl and today; no name or subject.
func TestMe(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	wantError(t, e.do(nil, "GET", "/api/me", nil), http.StatusUnauthorized, "unauthorized")
	wantError(t, e.do(e.signIn("sub-none", RightManage), "GET", "/api/me", nil), http.StatusForbidden, "forbidden")
	w := e.do(e.signIn("sub-reader", RightRead, RightConfirm), "GET", "/api/me", nil)
	mustStatus(t, w, http.StatusOK)
	got := decodeBody[map[string]any](t, w)
	var rights []string
	for _, r := range got["rights"].([]any) {
		rights = append(rights, r.(string))
	}
	if len(got) != 3 || got["coreUrl"] != issuer || got["today"] != "2026-11-24" || !slices.Equal(rights, []string{RightRead, RightConfirm}) {
		t.Fatalf("%v", got)
	}
	if strings.Contains(w.Body.String(), "sub-reader") {
		t.Fatalf("me holds the subject: %s", w.Body.String())
	}
}

// TestUIShell: with a build the module serves the shell with its CSP on
// / and the app routes, never on the paths of the server; without one
// 404 ui_not_built.
func TestUIShell(t *testing.T) {
	files := fstest.MapFS{
		"index.html":  {Data: []byte(`<!doctype html><div id="root"></div>`)},
		"assets/a.js": {Data: []byte(`1`)},
	}
	h := New(Config{ModuleID: moduleID, CorePublicURL: "https://verein.example/", UI: webui.New(files, webui.CSP(origin("https://verein.example/")))})
	for _, target := range []string{"/", "/donors", "/donor?id=d-1", "/import", "/settings"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", target, nil))
		csp := w.Header().Get("Content-Security-Policy")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `id="root"`) || w.Header().Get("Cache-Control") != "no-store" ||
			!strings.Contains(csp, "script-src 'self' https://verein.example;") || strings.Contains(csp, "unsafe") {
			t.Fatalf("%s: %d %q %v", target, w.Code, w.Body.String(), w.Header())
		}
	}
	for _, target := range []string{"/api/x", "/vos/x", "/login", "/callback", "/logout"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", target, nil))
		if w.Code == http.StatusOK || strings.Contains(w.Body.String(), "root") {
			t.Fatalf("%s: %d %s", target, w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/assets/a.js", nil))
	if w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("asset: %v", w.Header())
	}
	e := newEnv(t, "2026-11-24")
	wantError(t, e.serve(httptest.NewRequest("GET", "/", nil)), http.StatusNotFound, "ui_not_built")
}
