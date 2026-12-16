package conformtest

import (
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/sdk/vosauth/vosauthtest"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// setupModule is the reference of GET /vos/setup; broken changes one
// thing about it.
type setupModule struct {
	state  string
	broken string
}

func (m *setupModule) handler() http.Handler {
	ref := &refModule{}
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, _ *http.Request) {
		a := map[string]any{"contract": vosconform.Setup, "module": "ref", "state": m.state, "steps": map[string]int{"done": 1, "total": 3}}
		switch m.broken {
		case "url":
			a["url"] = "https://evil.example/"
		case "steps":
			a["steps"] = map[string]int{"done": 4, "total": 3}
		case "module":
			a["module"] = "other"
		}
		ref.write(w, http.StatusOK, a)
	}
	if m.broken == "post" {
		mux.HandleFunc(SetupPath, answer)
	} else {
		mux.HandleFunc(SetupPath, ref.only(http.MethodGet, answer))
	}
	return mux
}

func TestSetup(t *testing.T) {
	opts := SetupOptions{ModuleID: "ref"}
	for _, state := range []string{"open", "later", "dismissed", "done"} {
		Setup(t, callOf((&setupModule{state: state}).handler()), opts)
	}

	key := vosauthtest.NewKey(t, "k-1")
	m := &setupModule{state: "later"}
	_, call, raw := guarded(t, m.handler(), key)
	Setup(t, call, SetupOptions{ModuleID: "ref", Raw: raw, Issuer: refIssuer, Kid: key.Kid})
	if m.state != "later" {
		t.Fatalf("Setup changed the state to %q", m.state)
	}

	for _, tc := range []struct{ broken, fails string }{
		{"post", "POST /vos/setup: status 200, want 405"},
		{"url", "a property not in the contract"},
		{"steps", "$.steps.done: more than $.steps.total"},
		{"module", "not the module asked"},
	} {
		t.Run(tc.broken, func(t *testing.T) {
			var r recorder
			setup(&r, callOf((&setupModule{state: "open", broken: tc.broken}).handler()), opts, "")
			if all := strings.Join(r.errs, "\n"); !strings.Contains(all, tc.fails) {
				t.Fatalf("failures %q, want %q in them", all, tc.fails)
			}
		})
	}
	// Without a token the guard must refuse; a module that answers fails.
	var r recorder
	h := (&setupModule{state: "open"}).handler()
	setup(&r, callOf(h), SetupOptions{ModuleID: "ref", Raw: rawOf(h)}, "forged")
	if all := strings.Join(r.errs, "\n"); !strings.Contains(all, "without a token") || !strings.Contains(all, "with a forged token") {
		t.Fatalf("failures %q", all)
	}
}
