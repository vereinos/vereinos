package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/vereinos/vereinos/modules/beitraege/internal/printout"
	"github.com/vereinos/vereinos/modules/beitraege/internal/webui"
)

// TestMe: the rights of the session and the core, no name or subject.
func TestMe(t *testing.T) {
	e := newEnv(t)
	w := e.do(e.signIn("sub-reader", RightRead), "GET", "/api/me", nil)
	mustStatus(t, w, http.StatusOK)
	got := decodeBody[map[string]any](t, w)
	if len(got) != 3 || got["coreUrl"] != issuer || got["today"] == nil || !slices.Equal(toStrings(got["rights"]), []string{RightRead}) {
		t.Fatalf("%v", got)
	}
	if strings.Contains(w.Body.String(), "sub-reader") || strings.Contains(w.Body.String(), "Kassenwartin") {
		t.Fatalf("me holds the subject or the name: %s", w.Body.String())
	}
}

func toStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

// TestFeeTypesEndpoint: the fee types of the core with the name of the
// department and the rate of today; a later rate does not count yet.
func TestFeeTypesEndpoint(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	create(e, admin, "/api/fee-rates", feeRate(feeA, "2020-01-01", 9000))
	create(e, admin, "/api/fee-rates", feeRate(feeA, "2021-01-01", 9600))
	create(e, admin, "/api/fee-rates", feeRate(feeB, "2999-01-01", 100))
	w := e.do(e.signIn("sub-reader", RightRead), "GET", "/api/fee-types", nil)
	mustStatus(t, w, http.StatusOK)
	got := decodeBody[[]feeTypeOut](t, w)
	if len(got) != 2 || got[0].ID != feeA || got[0].Name != "Beitragsart 0" || got[0].DepartmentID != "dep-1" || got[0].DepartmentName != "Fußball" {
		t.Fatalf("%+v", got)
	}
	if got[0].CurrentRate == nil || got[0].CurrentRate.AmountCents != 9600 || got[1].CurrentRate != nil {
		t.Fatalf("rates %+v %+v", got[0].CurrentRate, got[1].CurrentRate)
	}
	fresh := newEnv(t)
	fresh.core.SetStatus(http.StatusBadGateway)
	wantError(t, fresh.do(fresh.signIn("sub-reader", RightRead), "GET", "/api/fee-types", nil), http.StatusServiceUnavailable, "core_unavailable")
}

// TestMembersEndpoint: only pseudonym, names and member number; while the
// core fails the cache answers, without a cache 503.
func TestMembersEndpoint(t *testing.T) {
	e := newEnv(t)
	reader := e.signIn("sub-reader", RightRead)
	w := e.do(reader, "GET", "/api/members", nil)
	mustStatus(t, w, http.StatusOK)
	var got []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got) != 4 {
		t.Fatalf("%s %v", w.Body.String(), err)
	}
	for _, m := range got {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, []string{"family_name", "given_name", "member", "member_number"}) {
			t.Fatalf("fields %v", keys)
		}
	}
	if first := got[0]; first["member"] != anna || first["given_name"] != "Vorname0" || first["member_number"] != "1" {
		t.Fatalf("first %v", first)
	}
	for _, leak := range []string{"joined_on", "left_on", "sub-member", "2020-01-01"} {
		if strings.Contains(w.Body.String(), leak) {
			t.Fatalf("answer holds %q: %s", leak, w.Body.String())
		}
	}
	// The core fails: the cache of this module answers, a fresh one cannot.
	e.core.SetStatus(http.StatusInternalServerError)
	mustStatus(t, e.do(reader, "GET", "/api/members", nil), http.StatusOK)
	down := newEnv(t)
	downReader := down.signIn("sub-reader", RightRead)
	down.core.Server.Close()
	wantError(t, down.do(downReader, "GET", "/api/members", nil), http.StatusServiceUnavailable, "core_unavailable")
	none := (&env{t: t, handler: New(Config{Store: e.store, Sessions: nil})})
	wantError(t, none.serve(httptest.NewRequest("GET", "/api/members", nil)), http.StatusServiceUnavailable, "not_configured")
}

// TestUICSP: the shell allows the style of the pages to print by the
// same hash as the pages themselves, and nothing inline besides.
func TestUICSP(t *testing.T) {
	csp := uiCSP("https://verein.example/")
	if !strings.Contains(csp, "; style-src 'self' "+printout.StyleSource+";") || strings.Contains(csp, "unsafe") {
		t.Fatalf("CSP %q", csp)
	}
	if !strings.HasSuffix(printout.CSP, "style-src "+printout.StyleSource) {
		t.Fatalf("printout.CSP %q does not use StyleSource %q", printout.CSP, printout.StyleSource)
	}
}

// TestUIShell: with a build the module serves the shell with its CSP on
// / and the app routes, never on the paths of the server.
func TestUIShell(t *testing.T) {
	files := fstest.MapFS{
		"index.html":  {Data: []byte(`<!doctype html><div id="root"></div>`)},
		"assets/a.js": {Data: []byte(`1`)},
	}
	h := New(Config{ModuleID: moduleID, CorePublicURL: "https://verein.example/", UI: webui.New(files, webui.CSP(origin("https://verein.example/")))})
	for _, target := range []string{"/", "/rates", "/reductions", "/payers"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", target, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `id="root"`) || w.Header().Get("Cache-Control") != "no-store" ||
			!strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'self' https://verein.example;") {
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
}

// TestPageLogs: reading the members and a charge run through the pages
// leave no name, pseudonym or amount in the log.
func TestPageLogs(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	e.setupRun(kasse)
	mustStatus(t, e.do(kasse, "GET", "/api/members", nil), http.StatusOK)
	mustStatus(t, e.do(kasse, "GET", "/api/fee-types", nil), http.StatusOK)
	pv := e.preview(kasse, "2027")
	w := e.do(kasse, "POST", "/api/charge-runs", map[string]any{"period": "2027", "expect": map[string]any{"count": pv.Count, "total_cents": pv.TotalCents + 1}})
	wantError(t, w, http.StatusConflict, "preview_changed")
	e.run(kasse, "2027")
	mustStatus(t, e.do(kasse, "GET", "/api/open-items?state=all&within=2027", nil), http.StatusOK)
	logs := e.logs.String()
	if !strings.Contains(logs, `"route":"/api/members"`) || !strings.Contains(logs, `"msg":"charges created"`) {
		t.Fatalf("expected lines missing:\n%s", logs)
	}
	for _, secret := range []string{anna, ben, cleo, dora, "Vorname", "Nachname", "sub-kasse", "sub-member", "12000", "48000", "Fußball", "Beitragsart"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}
