package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/beitraege/internal/fakecore"
)

type coreClubOut struct {
	Name *string `json:"name"`
	Fits bool    `json:"fits"`
}

// TestCoreClub: GET /api/settings/core-club answers 200 with the name of
// the core and whether it goes into a direct debit file unchanged, or
// null and false when the core has none, is older (404), down (503) or
// not wired; the name is never logged.
func TestCoreClub(t *testing.T) {
	long70 := strings.Repeat("ä", 36) + strings.Repeat("a", 34)
	for _, tc := range []struct {
		name     string
		set      func(*env)
		want     *string
		wantFits bool
	}{
		{"default", func(*env) {}, ptr(fakecore.ClubName), true},
		{"basic Latin", func(e *env) { e.core.SetClubName("TSV Muster e. V.") }, ptr("TSV Muster e. V."), true},
		{"umlaut", func(e *env) { e.core.SetClubName("Sportfreunde Köln") }, ptr("Sportfreunde Köln"), true},
		{"trimmed", func(e *env) { e.core.SetClubName("  Sportfreunde Köln ") }, ptr("Sportfreunde Köln"), true},
		{"71 characters", func(e *env) { e.core.SetClubName(strings.Repeat("a", 71)) }, ptr(strings.Repeat("a", 71)), false},
		{"star", func(e *env) { e.core.SetClubName("Verein ★") }, ptr("Verein ★"), false},
		{"longer spelt out", func(e *env) { e.core.SetClubName(long70) }, ptr(long70), false},
		{"control character", func(e *env) { e.core.SetClubName("TSV\u0007Muster") }, nil, false},
		{"format character U+202E", func(e *env) { e.core.SetClubName("TSV \u202eMuster") }, nil, false},
		{"format character U+200B", func(e *env) { e.core.SetClubName("TSV\u200bMuster") }, nil, false},
		{"empty name", func(e *env) { e.core.SetClubName("  ") }, nil, false},
		{"404, older core", func(e *env) { e.core.SetClubRoute(false) }, nil, false},
		{"503", func(e *env) { e.core.SetClubAnswer(http.StatusServiceUnavailable, "") }, nil, false},
		{"no directory", func(e *env) { e.withoutDirectory() }, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			setup := e.signIn("sub-setup", RightRead, RightSetup)
			tc.set(e)
			w := e.do(setup, "GET", "/api/settings/core-club", nil)
			mustStatus(t, w, http.StatusOK)
			raw := decodeBody[map[string]any](t, w)
			if len(raw) != 2 {
				t.Fatalf("answer %s", w.Body.String())
			}
			got := decodeBody[coreClubOut](t, w)
			if (got.Name == nil) != (tc.want == nil) || (got.Name != nil && *got.Name != *tc.want) || got.Fits != tc.wantFits {
				t.Fatalf("answer %s", w.Body.String())
			}
			if log := e.logs.String(); strings.Contains(log, "Musterhausen") || strings.Contains(log, "Muster\\u") ||
				strings.Contains(log, "Köln") || strings.Contains(log, "Verein ★") {
				t.Fatalf("log holds the name:\n%s", log)
			}
		})
	}
}

// TestCoreClubRight: without beitraege.einrichten 403, and the core is
// not asked; GET /api/settings never asks it either.
func TestCoreClubRight(t *testing.T) {
	e := newEnv(t)
	reader := e.signIn("sub-read", RightRead, RightManage, RightCollect)
	wantError(t, e.do(reader, "GET", "/api/settings/core-club", nil), http.StatusForbidden, "forbidden")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	mustStatus(t, e.do(setup, "GET", "/api/settings", nil), http.StatusOK)
	mustStatus(t, e.do(reader, "GET", "/api/settings", nil), http.StatusOK)
	if calls, _ := e.core.ClubCalls(); calls != 0 {
		t.Fatalf("%d calls to the club route", calls)
	}
}

func ptr[T any](v T) *T { return &v }
