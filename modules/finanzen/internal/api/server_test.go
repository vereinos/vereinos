package api

import (
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
)

// TestRouteAllows: the right of a route is fail-closed: a route without
// right and without anyRight is closed to every session, an empty entry
// of anyRight or allRights matches nothing, anyRight replaces right and
// allRights replaces both.
func TestRouteAllows(t *testing.T) {
	all := &session.Session{Rights: append(append([]string{}, allRights...), RightSubCash, "")}
	confirmOnly := &session.Session{Rights: []string{RightConfirm}}
	setupBook := &session.Session{Rights: []string{RightSetup, RightBook}}
	readBook := &session.Session{Rights: []string{RightRead, RightBook}}
	for _, tc := range []struct {
		name string
		rt   route
		sess *session.Session
		want bool
	}{
		{"route without right and without anyRight is closed", route{}, all, false},
		{"empty anyRight entries", route{anyRight: []string{"", ""}}, all, false},
		{"right", route{right: RightClose}, all, true},
		{"right missing", route{right: RightClose}, confirmOnly, false},
		{"one of anyRight", route{anyRight: []string{RightClose, RightConfirm}}, confirmOnly, true},
		{"anyRight replaces right", route{right: RightConfirm, anyRight: []string{RightClose}}, confirmOnly, false},
		{"no rights", route{anyRight: []string{RightClose, RightConfirm}}, &session.Session{}, false},
		{"empty allRights entry", route{allRights: []string{RightSetup, ""}}, all, false},
		{"allRights replaces right", route{right: RightRead, allRights: []string{RightSetup, RightBook}}, readBook, false},
		{"every one of allRights", route{allRights: []string{RightSetup, RightBook}}, setupBook, true},
	} {
		if got := tc.rt.allows(tc.sess); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
	// Through the wrapper: a route without right answers 403 to a
	// session with every right.
	e := newEnv(t, "2026-11-25")
	every := e.signIn("sub-all", append(allRights, RightSubCash)...)
	called := false
	probe := e.srv.api(route{pattern: "GET /api/probe", handler: func(w http.ResponseWriter, _ *http.Request, _ *session.Session, _ scope) {
		called = true
	}})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/probe", probe)
	e.handler = mux
	wantError(t, e.do(every, "GET", "/api/probe", nil), http.StatusForbidden, "forbidden")
	if called {
		t.Fatal("probe ran")
	}
}
