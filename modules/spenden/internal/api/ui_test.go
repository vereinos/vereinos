package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/vereinos/vereinos/modules/spenden/internal/printout"
	"github.com/vereinos/vereinos/modules/spenden/internal/webui"
)

// TestMe: without a session 401; with a session, whatever its rights,
// exactly rights, coreUrl, today and self; no name or subject. The
// member cases are in TestMineRoutes.
func TestMe(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	wantError(t, e.do(nil, "GET", "/api/me", nil), http.StatusUnauthorized, "unauthorized")
	w := e.do(e.signIn("sub-reader", RightRead, RightConfirm), "GET", "/api/me", nil)
	mustStatus(t, w, http.StatusOK)
	got := decodeBody[map[string]any](t, w)
	var rights []string
	for _, r := range got["rights"].([]any) {
		rights = append(rights, r.(string))
	}
	if len(got) != 4 || got["coreUrl"] != issuer || got["today"] != "2026-11-24" || got["self"] != false || !slices.Equal(rights, []string{RightRead, RightConfirm}) {
		t.Fatalf("%v", got)
	}
	if strings.Contains(w.Body.String(), "sub-reader") {
		t.Fatalf("me holds the subject: %s", w.Body.String())
	}
	w = e.do(e.signIn("sub-none", RightManage), "GET", "/api/me", nil)
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[map[string]any](t, w); len(got["rights"].([]any)) != 1 || got["self"] != false {
		t.Fatalf("%v", got)
	}
}

// TestUICSP: the shell allows both styles of the receipts by the same
// hashes as the pages themselves, and nothing inline besides.
func TestUICSP(t *testing.T) {
	csp := uiCSP("https://verein.example/")
	if !strings.Contains(csp, "; style-src 'self' "+strings.Join(printout.StyleSources, " ")+";") || strings.Contains(csp, "unsafe") {
		t.Fatalf("CSP %q", csp)
	}
	if !strings.HasSuffix(printout.CSP, "style-src "+strings.Join(printout.StyleSources, " ")) || len(printout.StyleSources) != 2 {
		t.Fatalf("printout.CSP %q does not use StyleSources %q", printout.CSP, printout.StyleSources)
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
	for _, target := range []string{"/", "/donors", "/donor?id=d-1", "/import", "/receipts", "/settings"} {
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
