package roles

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
)

type meScopedBody struct {
	Rights []string            `json:"rights"`
	Scoped map[string][]string `json:"scoped"`
}

// GET /me/rights names where an account holds a scopable right it does
// not hold club-wide; rights stays club-wide, and an account that does
// not count (left, locked, guest) gets no scoped (part 4-ii, AC 1).
func TestMeRightsScoped(t *testing.T) {
	fbTree := []string{depFB, depJugend}
	tests := []struct {
		name   string
		p      person
		after  func(f *fixture, id string)
		rights []string
		scoped map[string][]string
	}{
		{"scope only", person{}, nil, []string{},
			map[string][]string{"core.members.read": fbTree, "core.members.write": fbTree}},
		{"club-wide read", person{direct: "lesen"}, nil, []string{"core.members.read"},
			map[string][]string{"core.members.write": fbTree}},
		{"club-wide read and write", person{direct: "kassenwart"}, nil,
			[]string{"core.members.read", "core.members.write", "core.roles.read", "core.roles.write"}, nil},
		{"left today", person{}, func(f *fixture, id string) {
			f.exec(`UPDATE members SET left_on = '2026-10-22' WHERE id = (SELECT member_id FROM accounts WHERE id = ?)`, id)
		}, []string{}, nil},
		{"locked", person{}, func(f *fixture, id string) {
			// The triggers of 0046 rule this out; dropped to test the filter.
			f.exec(`DROP TRIGGER accounts_no_lock_with_scoped_roles`)
			f.exec(`UPDATE accounts SET disabled_at = ?, disabled_reason = 'admin' WHERE id = ?`, stamp, id)
		}, []string{}, nil},
		{"scope fails", person{}, func(f *fixture, _ string) {
			f.exec(`ALTER TABLE departments RENAME TO departments_gone`)
		}, []string{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newScopeFixture(t)
			f.add("x", tt.p)
			id := acct("x")
			f.must(f.svc.AssignScoped(f.ctx, root, id, "leitung", depFB))
			if tt.after != nil {
				tt.after(f, id)
			}
			h := mustMe(t, f, fakeIdentifier{})
			rec := serve(h, id, http.MethodGet, MeRightsPath, "")
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control %q", cc)
			}
			got := decodeBody[meScopedBody](t, rec)
			if !reflect.DeepEqual(got.Rights, tt.rights) || !reflect.DeepEqual(got.Scoped, tt.scoped) {
				t.Fatalf("answer = %s, want rights %v scoped %v", rec.Body, tt.rights, tt.scoped)
			}
			if tt.scoped == nil && strings.Contains(rec.Body.String(), `"scoped"`) {
				t.Errorf("scoped present: %s", rec.Body)
			}
		})
	}

	t.Run("guest", func(t *testing.T) {
		f := newScopeFixture(t)
		f.add("g", person{guest: true})
		// Written past the service and the guest trigger, to test the filter.
		f.exec(`DROP TRIGGER scoped_role_assignments_no_guest`)
		f.exec(`INSERT INTO scoped_role_assignments (principal_id, role_id, department_id, created_at) VALUES (?, 'leitung', ?, ?)`, acct("g"), depFB, stamp)
		rec := serve(mustMe(t, f, fakeIdentifier{}), acct("g"), http.MethodGet, MeRightsPath, "")
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"scoped"`) {
			t.Fatalf("guest = %d %s", rec.Code, rec.Body)
		}
	})
	t.Run("admin", func(t *testing.T) {
		f := newScopeFixture(t)
		rec := serve(mustMe(t, f, fakeIdentifier{}), acct("root"), http.MethodGet, MeRightsPath, "")
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"scoped"`) {
			t.Fatalf("admin = %d %s", rec.Code, rec.Body)
		}
	})
}

// newScopeAPI serves the role API over newScopeFixture with x holding
// leitung for FB.
func newScopeAPI(t *testing.T) *apiTest {
	t.Helper()
	f := newScopeFixture(t)
	f.create("rollenleser", access.RolesRead)
	f.must(f.svc.AssignAs(f.ctx, root, acct("reader"), "rollenleser"))
	f.add("x", person{})
	f.must(f.svc.AssignScoped(f.ctx, root, acct("x"), "leitung", depFB))
	h, err := NewHandler(f.svc, NewAuthorizer(fakeIdentifier{}, f.svc))
	if err != nil {
		t.Fatal(err)
	}
	return &apiTest{fixture: f, h: h}
}

// Roles say whether they can be assigned with a scope; the roles of one
// account list its assignments with a scope (part 4-ii, AC 2).
func TestAPIRolesScopable(t *testing.T) {
	a := newScopeAPI(t)
	type roleBody struct {
		ID       string `json:"id"`
		Scopable *bool  `json:"scopable"`
	}
	rec := a.do(acct("reader"), "GET", Prefix, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}
	list := decodeBody[struct {
		Roles  []roleBody      `json:"roles"`
		Scoped json.RawMessage `json:"scoped"`
	}](t, rec)
	if list.Scoped != nil {
		t.Errorf("list of all roles has scoped: %s", list.Scoped)
	}
	want := map[string]bool{AdminRole: false, "kassenwart": false, "lesen": true, "leitung": true, "imker": false, "trainer": false}
	seen := 0
	for _, r := range list.Roles {
		if r.Scopable == nil {
			t.Fatalf("role %s without scopable", r.ID)
		}
		if w, ok := want[r.ID]; ok {
			seen++
			if *r.Scopable != w {
				t.Errorf("%s scopable = %v, want %v", r.ID, *r.Scopable, w)
			}
		}
	}
	if seen != len(want) {
		t.Fatalf("roles = %+v", list.Roles)
	}
	if got := decodeBody[roleBody](t, a.do(acct("reader"), "GET", Prefix+"/leitung", "")); got.Scopable == nil || !*got.Scopable {
		t.Errorf("GET leitung = %+v", got)
	}
	if got := decodeBody[roleBody](t, a.do(acct("reader"), "GET", Prefix+"/"+AdminRole, "")); got.Scopable == nil || *got.Scopable {
		t.Errorf("GET admin = %+v", got)
	}

	rec = a.do(acct("reader"), "GET", Prefix+"?principal="+acct("x"), "")
	if want := `"scoped":[{"role":"leitung","department":"` + depFB + `"}]`; rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("roles of x = %d %s, want %s", rec.Code, rec.Body, want)
	}
	rec = a.do(acct("reader"), "GET", Prefix+"?principal="+acct("kw"), "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"scoped":[]`) {
		t.Fatalf("roles of kw = %d %s", rec.Code, rec.Body)
	}
	// x reads members in FB, but not roles.
	a.wantMissing(a.do(acct("x"), "GET", Prefix+"?principal="+acct("x"), ""), access.RolesRead)
}

// not_scopable names the role in a message for people (part 4-ii, AC 9).
func TestAPINotScopableNamesRole(t *testing.T) {
	a := newScopeAPI(t)
	rec := a.do(acct("root"), "PUT", Prefix+"/kassenwart/scoped/"+acct("x")+"/"+depFB, "")
	got := decodeBody[struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}](t, rec)
	if rec.Code != http.StatusBadRequest || got.Error != "not_scopable" ||
		!strings.Contains(got.Message, `"KASSENWART"`) || !strings.Contains(got.Message, "whole club") {
		t.Fatalf("answer = %d %s", rec.Code, rec.Body)
	}
}
