package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/sdk/vosconform"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

// TestSetupConformance: GET /vos/setup in vos-setup.v1, 401 without a
// token and with a forged one, 405 for POST (AK 2).
func TestSetupConformance(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	raw := func(method, target, authorization string) *http.Response {
		r := httptest.NewRequest(method, target, nil)
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		return e.serve(r).Result()
	}
	conformtest.Setup(t, func(method, target string) *http.Response { return e.vosCall(method, target).Result() },
		conformtest.SetupOptions{ModuleID: moduleID, Raw: raw, Issuer: issuer, Kid: e.core.Key().Kid})
	w := e.vosCall("POST", "/vos/setup")
	wantError(t, w, http.StatusMethodNotAllowed, "method_not_allowed")
	if allow := w.Header().Get("Allow"); allow != "GET" {
		t.Fatalf("Allow %q", allow)
	}
}

// vosSetup reads GET /vos/setup and checks it against vos-setup.v1.
func (e *env) vosSetup() string {
	e.t.Helper()
	w := e.vosCall("GET", "/vos/setup")
	mustStatus(e.t, w, http.StatusOK)
	if err := vosconform.ValidateSetup(w.Body.Bytes(), moduleID); err != nil {
		e.t.Fatal(err)
	}
	return strings.TrimSpace(w.Body.String())
}

// TestVosSetupSteps: each step of the wizard done counts one more, read
// from the data; a second account without an opening
// balance opens step 2 again (AK 3).
func TestVosSetupSteps(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	admin := e.signIn("sub-admin", allRights...)
	want := func(done string) string {
		return `{"contract":"vos-setup.v1","module":"finanzen","state":"open","steps":{"done":` + done + `,"total":4}}`
	}
	if got := e.vosSetup(); got != want("0") {
		t.Fatalf("new: %s", got)
	}
	var second string
	for _, step := range []struct {
		name string
		do   func()
		done string
		ui   string
	}{
		{"year", func() { e.openYears(admin, 2026, 2026) }, "1",
			`{"state":"open","steps":{"fiscal_year":true,"accounts":false,"categories":false,"settings":false},"year":2026}`},
		{"account without opening", func() { e.createAccount(admin, bank()) }, "1",
			`{"state":"open","steps":{"fiscal_year":true,"accounts":false,"categories":false,"settings":false},"year":2026}`},
		{"opening", func() {
			id := e.accounts(admin)[0]
			mustStatus(t, e.do(admin, "PUT", "/api/accounts/"+id+"/opening/2026", map[string]any{"amount_cents": 0}), http.StatusOK)
		}, "2", `{"state":"open","steps":{"fiscal_year":true,"accounts":true,"categories":false,"settings":false},"year":2026}`},
		{"second account", func() { second = e.createAccount(admin, cash()).ID }, "1",
			`{"state":"open","steps":{"fiscal_year":true,"accounts":false,"categories":false,"settings":false},"year":2026}`},
		{"second deactivated", func() { e.setActive(admin, "/api/accounts/"+second, false) }, "2",
			`{"state":"open","steps":{"fiscal_year":true,"accounts":true,"categories":false,"settings":false},"year":2026}`},
		{"template", func() {
			mustStatus(t, e.do(admin, "POST", "/api/categories/template", map[string]any{"template": "SPORT"}), http.StatusOK)
		}, "3", `{"state":"open","steps":{"fiscal_year":true,"accounts":true,"categories":true,"settings":false},"year":2026}`},
		{"settings", func() {
			mustStatus(t, e.do(admin, "PUT", "/api/settings", map[string]any{"small_business": true}), http.StatusOK)
		}, "4", `{"state":"open","steps":{"fiscal_year":true,"accounts":true,"categories":true,"settings":true},"year":2026}`},
	} {
		step.do()
		if got := e.vosSetup(); got != want(step.done) {
			t.Fatalf("after %s: %s", step.name, got)
		}
		w := e.do(admin, "GET", "/api/setup", nil)
		mustStatus(t, w, http.StatusOK)
		if got := strings.TrimSpace(w.Body.String()); got != step.ui {
			t.Fatalf("after %s: /api/setup %s", step.name, got)
		}
	}
}

// accounts returns the IDs of every account by code.
func (e *env) accounts(cookie *http.Cookie) []string {
	e.t.Helper()
	w := e.do(cookie, "GET", "/api/accounts", nil)
	mustStatus(e.t, w, http.StatusOK)
	var ids []string
	for _, a := range decodeBody[accountsBody](e.t, w).Accounts {
		ids = append(ids, a.ID)
	}
	return ids
}

// TestOpeningLocked: an account with entries in the year is locked there,
// one without is not; without ?year= nothing is locked (AK 6).
func TestOpeningLocked(t *testing.T) {
	b := newBooks(t)
	b.book(b.income(b.cash.ID, "2026-03-01", 500))
	locked := func(query string) map[string]bool {
		w := b.do(b.kasse, "GET", "/api/accounts"+query, nil)
		mustStatus(t, w, http.StatusOK)
		out := map[string]bool{}
		for _, a := range decodeBody[accountsBody](t, w).Accounts {
			out[a.Code] = a.OpeningLocked
		}
		return out
	}
	if got := locked("?year=2026"); !got["K1"] || got["B1"] {
		t.Fatalf("2026: %v", got)
	}
	if got := locked(""); got["K1"] || got["B1"] {
		t.Fatalf("without year: %v", got)
	}
	// The lock is the rule of ErrOpeningLocked.
	wantError(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.cash.ID+"/opening/2026", map[string]any{"amount_cents": 1}), http.StatusConflict, "opening_locked")
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.bank.ID+"/opening/2026", map[string]any{"amount_cents": 1}), http.StatusOK)
	// The cash box has its opening and is booked, the bank has one now:
	// step 2 is done.
	w := b.do(b.kasse, "GET", "/api/setup", nil)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"accounts":true`) {
		t.Fatalf("setup %s", w.Body.String())
	}
}

// TestPutSetup: later, dismissed and done change the state, the same
// again answers the same; anything else is 400 invalid (AK 4).
func TestPutSetup(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	c := e.signIn("sub-setup", RightRead, RightSetup)
	for _, state := range []string{"later", "dismissed", "done", "later"} {
		var first string
		for i := range 2 {
			w := e.do(c, "PUT", "/api/setup", map[string]any{"state": state})
			mustStatus(t, w, http.StatusOK)
			if i == 0 {
				first = w.Body.String()
			} else if w.Body.String() != first {
				t.Fatalf("%s again: %s, want %s", state, w.Body.String(), first)
			}
		}
		if got := e.vosSetup(); !strings.Contains(got, `"state":"`+state+`"`) {
			t.Fatalf("%s: /vos/setup %s", state, got)
		}
	}
	for name, body := range map[string]any{
		"open":          map[string]any{"state": "open"},
		"unknown":       map[string]any{"state": "finished"},
		"empty":         map[string]any{"state": ""},
		"null":          map[string]any{"state": nil},
		"missing":       map[string]any{},
		"number":        map[string]any{"state": 1},
		"further field": map[string]any{"state": "done", "step": 3},
		"two values":    `{"state":"done"}{"state":"later"}`,
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do(c, "PUT", "/api/setup", body), http.StatusBadRequest, "invalid")
		})
	}
	if got := e.vosSetup(); !strings.Contains(got, `"state":"later"`) {
		t.Fatalf("a refused PUT changed the state: %s", got)
	}
	if n := e.query(`SELECT count(*) FROM audit_log`); n != int64(0) {
		t.Fatalf("the state wrote %v audit rows", n)
	}
	// Nothing of the body reaches the log.
	if strings.Contains(e.logs.String(), "dismissed") {
		t.Fatalf("log names a state: %s", e.logs.String())
	}
}

// TestSetupRights: only finanzen.einrichten reads and writes the state;
// without a session 401, a PUT from another origin 403 (AK 4).
func TestSetupRights(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	later := map[string]any{"state": "later"}
	for _, right := range []string{RightRead, RightBook, RightConfirm} {
		c := e.signIn("sub-"+right, RightRead, right)
		wantError(t, e.do(c, "GET", "/api/setup", nil), http.StatusForbidden, "forbidden")
		wantError(t, e.do(c, "PUT", "/api/setup", later), http.StatusForbidden, "forbidden")
	}
	wantError(t, e.do(nil, "GET", "/api/setup", nil), http.StatusUnauthorized, "unauthorized")
	wantError(t, e.do(nil, "PUT", "/api/setup", later), http.StatusUnauthorized, "unauthorized")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	wantError(t, e.doOrigin(setup, "https://evil.example", "PUT", "/api/setup", later), http.StatusForbidden, "forbidden")
	if got := e.vosSetup(); !strings.Contains(got, `"state":"open"`) {
		t.Fatalf("a refused PUT changed the state: %s", got)
	}
}
