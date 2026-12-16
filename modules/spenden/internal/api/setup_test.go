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
	e := newEnv(t, "2026-11-24")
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
// from the data without the core (AK 3).
func TestVosSetupSteps(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	admin := e.signIn("sub-admin", allRights...)
	want := func(done string) string {
		return `{"contract":"vos-setup.v1","module":"spenden","state":"open","steps":{"done":` + done + `,"total":4}}`
	}
	if got := e.vosSetup(); got != want("0") {
		t.Fatalf("new: %s", got)
	}
	settings := validSettings()
	for _, step := range []struct {
		name string
		do   func()
		done string
		ui   string
	}{
		{"club", func() { mustStatus(t, e.do(admin, "PUT", "/api/settings", settings), http.StatusOK) }, "1",
			`{"state":"open","steps":{"club":true,"fee":false,"backup":false,"exemption":false}}`},
		{"fee", func() {
			settings["fee_clause"] = false
			mustStatus(t, e.do(admin, "PUT", "/api/settings", settings), http.StatusOK)
		}, "2", `{"state":"open","steps":{"club":true,"fee":true,"backup":false,"exemption":false}}`},
		{"backup", func() {
			mustStatus(t, e.do(admin, "POST", "/api/settings/backup-confirmed", map[string]any{"confirm": true}), http.StatusOK)
		}, "3", `{"state":"open","steps":{"club":true,"fee":true,"backup":true,"exemption":false}}`},
		{"expired exemption", func() {
			ex := validExemption()
			ex["issued_on"], ex["period_to"] = "2015-01-02", 2013
			mustStatus(t, e.do(admin, "POST", "/api/exemptions", ex), http.StatusCreated)
		}, "3", `{"state":"open","steps":{"club":true,"fee":true,"backup":true,"exemption":false}}`},
		{"exemption", func() { mustStatus(t, e.do(admin, "POST", "/api/exemptions", receiptExemption()), http.StatusCreated) }, "4",
			`{"state":"open","steps":{"club":true,"fee":true,"backup":true,"exemption":true}}`},
		{"tax number removed", func() {
			delete(settings, "tax_number")
			mustStatus(t, e.do(admin, "PUT", "/api/settings", settings), http.StatusOK)
		}, "3", `{"state":"open","steps":{"club":false,"fee":true,"backup":true,"exemption":true}}`},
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
	// Without a core the progress is the same.
	e.withDirectory(nil)
	if got := e.vosSetup(); got != want("3") {
		t.Fatalf("without the directory: %s", got)
	}
}

// TestPutSetup: later, dismissed and done change the state, the same
// again answers the same; anything else is 400 invalid (AK 4).
func TestPutSetup(t *testing.T) {
	e := newEnv(t, "2026-11-24")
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
	if n := e.query(`SELECT count(*) FROM audit`); n != int64(0) {
		t.Fatalf("the state wrote %v audit rows", n)
	}
	// Nothing of the body reaches the log.
	if strings.Contains(e.logs.String(), "dismissed") {
		t.Fatalf("log names a state: %s", e.logs.String())
	}
}

// TestSetupRights: only spenden.einrichten reads and writes the state;
// without a session 401, a PUT from another origin 403 (AK 5).
func TestSetupRights(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	later := map[string]any{"state": "later"}
	for _, right := range []string{RightRead, RightManage, RightConfirm} {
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
