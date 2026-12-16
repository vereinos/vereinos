package roles

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
)

type meBody struct {
	Admin  *bool     `json:"admin"`
	Rights *[]string `json:"rights"`
}

func newMeAPI(t *testing.T) (*fixture, http.Handler) {
	t.Helper()
	f := newFixture(t)
	f.setup()
	f.must(f.svc.AssignAs(f.ctx, root, acct("leser"), "lesen"))
	f.must(f.svc.AssignAs(f.ctx, root, acct("beekeeper"), "imker"))
	f.create("gemischt", access.MembersRead, rStaendeLesen)
	f.must(f.svc.AssignAs(f.ctx, root, acct("leser2"), "gemischt"))
	f.create("ki", access.MCPUse)
	f.must(f.svc.AssignAs(f.ctx, root, acct("root2"), AdminRole))
	f.must(f.svc.AssignAs(f.ctx, root, acct("root2"), "ki"))
	h, err := NewMeHandler(f.svc, fakeIdentifier{})
	if err != nil {
		t.Fatal(err)
	}
	return f, h
}

// coreRightStrings are the core rights, sorted; without the explicit ones
// unless explicit is set.
func coreRightStrings(explicit bool) []string {
	var out []string
	for _, r := range access.CoreRights() {
		if explicit || !access.Explicit(r) {
			out = append(out, string(r))
		}
	}
	slices.Sort(out)
	return out
}

func TestMeRights(t *testing.T) {
	_, h := newMeAPI(t)
	fromModule := func(r *http.Request) { r.Header.Set("Origin", "https://imkerei-k7m2qx9a.verein.example") }
	tests := []struct {
		name      string
		principal string
		mods      []func(*http.Request)
		admin     bool
		rights    []string
	}{
		{"no roles", acct("p1"), nil, false, []string{}},
		{"only a module right", acct("beekeeper"), nil, false, []string{}},
		{"members read", acct("leser"), nil, false, []string{"core.members.read"}},
		{"module right left out", acct("leser2"), nil, false, []string{"core.members.read"}},
		{"several roles, sorted", acct("kw"), nil, false, []string{"core.members.read", "core.members.write", "core.roles.read", "core.roles.write"}},
		{"admin holds every core right but the explicit ones", acct("root"), nil, true, coreRightStrings(false)},
		{"admin with a role for the explicit right", acct("root2"), nil, true, coreRightStrings(true)},
		{"from a module origin", acct("leser"), []func(*http.Request){fromModule}, false, []string{"core.members.read"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(h, tt.principal, http.MethodGet, MeRightsPath, "", tt.mods...)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control %q", cc)
			}
			for k := range rec.Header() {
				if strings.HasPrefix(k, "Access-Control-") {
					t.Errorf("CORS header %s", k)
				}
			}
			got := decodeBody[meBody](t, rec)
			if got.Admin == nil || got.Rights == nil {
				t.Fatalf("missing field: %s", rec.Body)
			}
			if *got.Admin != tt.admin || !slices.Equal(*got.Rights, tt.rights) {
				t.Fatalf("answer = %s, want admin %v rights %v", rec.Body, tt.admin, tt.rights)
			}
			if strings.Contains(rec.Body.String(), "imkerei") {
				t.Errorf("module right in answer: %s", rec.Body)
			}
		})
	}
}

func TestMeRightsErrors(t *testing.T) {
	f, h := newMeAPI(t)
	tests := []struct {
		name      string
		h         http.Handler
		principal string
		method    string
		path      string
		status    int
		code      string
	}{
		{"without session", h, "", http.MethodGet, MeRightsPath, http.StatusUnauthorized, "unauthenticated"},
		{"post", h, acct("root"), http.MethodPost, MeRightsPath, http.StatusMethodNotAllowed, "method_not_allowed"},
		{"other path", h, acct("root"), http.MethodGet, MeRightsPath + "/x", http.StatusNotFound, "not_found"},
		{"identifier fails", mustMe(t, f, fakeIdentifier{err: errors.New("db gone")}), acct("root"), http.MethodGet, MeRightsPath, http.StatusInternalServerError, "internal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(tt.h, tt.principal, tt.method, tt.path, "")
			if rec.Code != tt.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, tt.status, rec.Body)
			}
			if got := decodeBody[errBody](t, rec); got.Error != tt.code {
				t.Fatalf("error %q, want %q", got.Error, tt.code)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control %q", cc)
			}
		})
	}
}

func mustMe(t *testing.T, f *fixture, id access.Identifier) http.Handler {
	t.Helper()
	h, err := NewMeHandler(f.svc, id)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestNewMeHandlerChecksArguments(t *testing.T) {
	f := newFixture(t)
	if _, err := NewMeHandler(nil, fakeIdentifier{}); err == nil {
		t.Error("nil service accepted")
	}
	if _, err := NewMeHandler(f.svc, nil); err == nil {
		t.Error("nil identifier accepted")
	}
}

// GET /me/rights counts the roles through groups and names where each role
// comes from (AC 3).
func TestMeRightsWithGroupRoles(t *testing.T) {
	f := newGroupFixture(t)
	f.add("x", person{start: "2026-01-01", direct: "lesen"})
	h, err := NewMeHandler(f.svc, fakeIdentifier{})
	if err != nil {
		t.Fatal(err)
	}
	rec := serve(h, acct("x"), http.MethodGet, MeRightsPath, "")
	want := `{"admin":false,"rights":["core.members.read","core.roles.read","core.roles.write"],` +
		`"roles":[{"id":"lesen","origins":["direct"]},{"id":"trainer","origins":["group:` + ruleGroup + `"]}]}`
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("me rights = %d %s, want %s", rec.Code, rec.Body, want)
	}
	rec = serve(h, acct("p1"), http.MethodGet, MeRightsPath, "")
	if want := `{"admin":false,"rights":[],"roles":[]}`; strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("me rights without roles = %s", rec.Body)
	}
}
