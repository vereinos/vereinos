package api

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
	"github.com/vereinos/vereinos/modules/finanzen/internal/printout"
	"github.com/vereinos/vereinos/modules/finanzen/internal/webui"
)

// TestMe: without a session 401, with neither finanzen.lesen nor a right
// of meRights (pruefen alone) 403, else exactly rights, coreUrl, today
// (Europe/Berlin), clubName, four_eyes and approval_notice; no name of a
// person, subject or account. A session with a right to decide but
// without lesen gets the same keys and nothing of the books, so the UI
// can tell it which right it lacks.
func TestMe(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	e.openYears(setup, 2026, 2026)
	acc := e.createAccount(setup, bank())
	wantError(t, e.do(nil, "GET", "/api/me", nil), http.StatusUnauthorized, "unauthorized")
	wantError(t, e.do(e.signIn("sub-none"), "GET", "/api/me", nil), http.StatusForbidden, "forbidden")
	wantError(t, e.do(e.signIn("sub-audit", RightAudit), "GET", "/api/me", nil), http.StatusForbidden, "forbidden")
	keys := []string{"approval_notice", "clubName", "coreUrl", "four_eyes", "rights", "today"}
	for _, tc := range []struct {
		name   string
		rights []string
	}{
		{"reader", []string{RightRead}},
		{"treasurer", []string{RightRead, RightBook, RightClose}},
		{"buchen", []string{RightBook}},
		{"bestaetigen", []string{RightConfirm}},
		{"abschliessen", []string{RightClose}},
		{"einrichten", []string{RightSetup}},
		{"pruefen-bestaetigen", []string{RightAudit, RightConfirm}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := e.do(e.signIn("sub-"+tc.name, tc.rights...), "GET", "/api/me", nil)
			mustStatus(t, w, http.StatusOK)
			got := decodeBody[map[string]any](t, w)
			var rights []string
			for _, r := range got["rights"].([]any) {
				rights = append(rights, r.(string))
			}
			if !slices.Equal(slices.Sorted(maps.Keys(got)), keys) || got["four_eyes"] != false || got["approval_notice"] != true ||
				got["coreUrl"] != issuer || got["clubName"] != fakecore.ClubName || got["today"] != "2026-11-25" || !slices.Equal(rights, tc.rights) {
				t.Fatalf("%v", got)
			}
			if body := w.Body.String(); strings.Contains(body, "sub-"+tc.name) || strings.Contains(body, acc.ID) || strings.Contains(body, acc.Name) {
				t.Fatalf("me holds the subject or an account: %s", body)
			}
		})
	}
	// Late in the evening in UTC it is the next day in Berlin.
	e.now = time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)
	got := decodeBody[map[string]any](t, e.do(e.signIn("sub-late", RightRead), "GET", "/api/me", nil))
	if got["today"] != "2027-01-01" {
		t.Fatalf("today %v, want the day in Berlin", got["today"])
	}
}

// TestUICSP: the shell allows the style of the printouts by the same
// hash as the pages themselves, nothing inline besides and no foreign
// host.
func TestUICSP(t *testing.T) {
	csp := uiCSP("https://verein.example/path")
	want := "default-src 'self'; script-src 'self' https://verein.example; connect-src 'self' https://verein.example; style-src 'self' " +
		printout.StyleSource + "; img-src 'self'; frame-ancestors 'none'"
	if csp != want || strings.Contains(csp, "unsafe") {
		t.Fatalf("CSP %q, want %q", csp, want)
	}
	if printout.CSP != "default-src 'none'; style-src "+printout.StyleSource {
		t.Fatalf("printout.CSP %q does not use StyleSource %q", printout.CSP, printout.StyleSource)
	}
	if got := uiCSP(""); strings.Contains(got, "https:") || !strings.Contains(got, "style-src 'self' "+printout.StyleSource+";") {
		t.Fatalf("CSP without core %q", got)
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
	h := New(Config{ModuleID: moduleID, CorePublicURL: "https://verein.example/", UI: webui.New(files, uiCSP("https://verein.example/"))})
	for _, target := range []string{"/", "/?account=a-1&year=2026", "/book", "/book?draft=d-1", "/settings", "/accounts?year=2026", "/categories", "/overview?year=2026"} {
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
	e := newEnv(t, "2026-11-25")
	wantError(t, e.serve(httptest.NewRequest("GET", "/", nil)), http.StatusNotFound, "ui_not_built")
	wantError(t, e.serve(httptest.NewRequest("GET", "/api/unknown", nil)), http.StatusNotFound, "not_found")
}
