package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/sdk/vosconform"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

func setupRoleCases() []roleCase {
	return []roleCase{
		{"GET", "/api/setup", func(*env, *http.Cookie) (string, any) { return "/api/setup", nil }, 200},
		{"PUT", "/api/setup", func(*env, *http.Cookie) (string, any) { return "/api/setup", map[string]any{"state": "later"} }, 200},
	}
}

func TestSetupConformance(t *testing.T) {
	e := newEnv(t)
	raw := func(method, target, authorization string) *http.Response {
		r := httptest.NewRequest(method, target, nil)
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		return e.serve(r).Result()
	}
	conformtest.Setup(t, func(method, target string) *http.Response { return e.vosCall(method, target).Result() },
		conformtest.SetupOptions{ModuleID: moduleID, Raw: raw, Issuer: issuer, Kid: e.core.Key().Kid})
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
// from the data without the core.
func TestVosSetupSteps(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	want := func(done string) string {
		return `{"contract":"vos-setup.v1","module":"beitraege","state":"open","steps":{"done":` + done + `,"total":4}}`
	}
	if got := e.vosSetup(); got != want("0") {
		t.Fatalf("new: %s", got)
	}
	settings := map[string]any{"proration": "FULL", "lead_days": 3, "prenotice_days": 14, "mandate_prefix": nil}
	for _, step := range []struct {
		name string
		do   func()
		done string
		ui   string
	}{
		{"settings", func() { mustStatus(t, e.do(admin, "PUT", "/api/settings", settings), http.StatusOK) }, "1",
			`{"state":"open","steps":{"settings":true,"rates":false,"creditor":false,"prefix":false}}`},
		{"rate", func() { create(e, admin, "/api/fee-rates", feeRate(feeA, "2027-01-01", 100)) }, "2",
			`{"state":"open","steps":{"settings":true,"rates":true,"creditor":false,"prefix":false}}`},
		{"creditor", func() { e.setCreditor(admin) }, "3",
			`{"state":"open","steps":{"settings":true,"rates":true,"creditor":true,"prefix":false}}`},
		{"prefix", func() {
			settings["mandate_prefix"] = "TSV"
			mustStatus(t, e.do(admin, "PUT", "/api/settings", settings), http.StatusOK)
		}, "4", `{"state":"open","steps":{"settings":true,"rates":true,"creditor":true,"prefix":true}}`},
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

func TestPutSetup(t *testing.T) {
	e := newEnv(t)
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
	// Nothing of the body reaches the log.
	if strings.Contains(e.logs.String(), "dismissed") {
		t.Fatalf("log names a state: %s", e.logs.String())
	}
}
