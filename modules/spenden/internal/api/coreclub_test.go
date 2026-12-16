package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/spenden/internal/fakecore"
)

// TestCoreClub: GET /api/settings/core-club needs spenden.einrichten and
// answers 200 with the name of the core, or null when the core has none,
// is older (404), down (503) or not wired; the name is never logged.
func TestCoreClub(t *testing.T) {
	name := fakecore.ClubName
	for _, tc := range []struct {
		name string
		set  func(*env)
		want *string
	}{
		{"name", func(*env) {}, &name},
		{"empty name", func(e *env) { e.core.SetClubName("  ") }, nil},
		{"name with U+202E", func(e *env) { e.core.SetClubName("TSV \u202eMusterstadt") }, nil},
		{"name with U+0007", func(e *env) { e.core.SetClubName("TSV \u0007Musterstadt") }, nil},
		{"404, older core", func(e *env) { e.core.SetClubRoute(false) }, nil},
		{"503", func(e *env) { e.core.SetClubAnswer(http.StatusServiceUnavailable, "") }, nil},
		{"no directory", func(e *env) { e.withDirectory(nil) }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, "2026-11-28")
			tc.set(e)
			setup := e.signIn("sub-setup", RightRead, RightSetup)
			w := e.do(setup, "GET", "/api/settings/core-club", nil)
			mustStatus(t, w, http.StatusOK)
			got := decodeBody[map[string]*string](t, w)
			if v, ok := got["name"]; !ok || len(got) != 1 || (v == nil) != (tc.want == nil) || (v != nil && *v != *tc.want) {
				t.Fatalf("answer %s", w.Body.String())
			}
			if strings.Contains(e.logs.String(), "Musterstadt") {
				t.Fatalf("log holds the name:\n%s", e.logs.String())
			}
		})
	}
}

// TestCoreClubRight: without spenden.einrichten 403, and the core is not
// asked; GET /api/settings never asks it either.
func TestCoreClubRight(t *testing.T) {
	e := newEnv(t, "2026-11-28")
	reader := e.signIn("sub-read", RightRead, RightManage, RightConfirm)
	wantError(t, e.do(reader, "GET", "/api/settings/core-club", nil), http.StatusForbidden, "forbidden")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	mustStatus(t, e.do(setup, "GET", "/api/settings", nil), http.StatusOK)
	mustStatus(t, e.do(reader, "GET", "/api/settings", nil), http.StatusOK)
	if calls, _ := e.core.ClubCalls(); calls != 0 {
		t.Fatalf("%d calls to the club route", calls)
	}
}
