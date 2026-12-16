package roles

import (
	"errors"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
)

func TestCatalogRequires(t *testing.T) {
	cat, err := NewCatalog(imkerei(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		right access.Right
		want  []access.Right
	}{
		{access.MembersWrite, []access.Right{access.MembersRead}},
		{access.AccountsManage, []access.Right{access.AccountsRead}},
		{access.MCPUse, []access.Right{}},
		{rStaendeSchrei, []access.Right{rStaendeLesen}},
		{"imkerei.nachweise.drucken", []access.Right{rStaendeLesen}},
		{rStaendeLesen, []access.Right{}},
		{"kasse.unknown", []access.Right{}},
	} {
		if got := cat.Requires(tc.right); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Requires(%s) = %v, want %v", tc.right, got, tc.want)
		}
	}
	cat.Requires(access.MembersWrite)[0] = "changed"
	if cat.Requires(access.MembersWrite)[0] != access.MembersRead {
		t.Fatal("Requires returns a shared slice")
	}
	for _, g := range cat.Groups() {
		for _, r := range g.Rights {
			if !reflect.DeepEqual(r.Requires, cat.Requires(r.ID)) {
				t.Errorf("group right %s requires %v, catalog %v", r.ID, r.Requires, cat.Requires(r.ID))
			}
		}
	}
}

// The rule "no new gap": a gap of the stored role may stay, a new one is
// refused, a prerequisite outside the catalog does not count.
func TestMissingRequirement(t *testing.T) {
	cat := Catalog{
		set: map[access.Right]bool{"a.write": true, "a.read": true, "b.write": true, "c.print": true},
		requires: map[access.Right][]access.Right{
			"a.write": {"a.read"},
			"b.write": {"b.read"}, // b.read left the catalog
			"c.print": {"a.read"},
		},
	}
	for _, tc := range []struct {
		name      string
		next, old []access.Right
		want      bool
	}{
		{"new role with prerequisite", []access.Right{"a.read", "a.write"}, nil, false},
		{"new role without", []access.Right{"a.write"}, nil, true},
		{"prerequisite outside the catalog", []access.Right{"b.write"}, nil, false},
		{"old gap stays", []access.Right{"a.write"}, []access.Right{"a.write"}, false},
		{"old gap stays, new right", []access.Right{"a.write", "b.write"}, []access.Right{"a.write"}, false},
		{"old gap stays, second right with the same gap", []access.Right{"a.write", "c.print"}, []access.Right{"a.write"}, true},
		{"prerequisite taken away", []access.Right{"a.write"}, []access.Right{"a.read", "a.write"}, true},
		{"right added without", []access.Right{"a.write"}, []access.Right{"b.write"}, true},
		{"old gap closed", []access.Right{"a.read", "a.write"}, []access.Right{"a.write"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := cat.missingRequirement(tc.next, tc.old); got != tc.want {
				t.Fatalf("missingRequirement(%v, %v) = %v, want %v", tc.next, tc.old, got, tc.want)
			}
		})
	}
}

func isMissingRequirement(err error) bool {
	var ve *ValidationError
	return errors.As(err, &ve) && ve.Fields["rights"] == CodeMissingRequirement
}

func TestCreateRoleRequires(t *testing.T) {
	a := newAPI(t)
	a.wantError(a.do(acct("root"), "POST", Prefix, `{"id":"pflege","name":"Pflege","rights":["core.members.write"]}`),
		http.StatusBadRequest, "invalid", map[string]string{"rights": CodeMissingRequirement})
	if rec := a.do(acct("root"), "POST", Prefix, `{"id":"pflege","name":"Pflege","rights":["core.members.write","core.members.read"]}`); rec.Code != http.StatusCreated {
		t.Fatalf("POST with the prerequisite = %d %s", rec.Code, rec.Body)
	}
	if _, err := a.svc.CreateRole(a.ctx, root, "imker2", "Imker", []access.Right{rStaendeSchrei}); !isMissingRequirement(err) {
		t.Fatalf("CreateRole without staende.lesen = %v", err)
	}
}

// A role stored before the prerequisites keeps working as it is; saving
// it keeps its gap but opens no new one.
func TestLegacyRoleGap(t *testing.T) {
	a := newAPI(t)
	if _, err := a.st.DB().ExecContext(a.ctx, `INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('alt', 'Alt', 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.st.DB().ExecContext(a.ctx, `INSERT INTO role_rights (role_id, "right") VALUES ('alt', 'core.members.write')`); err != nil {
		t.Fatal(err)
	}
	a.must(a.svc.AssignAs(a.ctx, root, acct("p1"), "alt"))
	if rec := a.do(acct("root"), "GET", Prefix+"/alt", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET alt = %d %s", rec.Code, rec.Body)
	}
	if !a.has(acct("p1"), access.MembersWrite) || a.has(acct("p1"), access.MembersRead) {
		t.Fatal("the stored role works differently now")
	}

	// The same gap plus an independent right: 200.
	if rec := a.do(acct("root"), "PUT", Prefix+"/alt/rights", `{"rights":["core.members.write","core.club.write"]}`); rec.Code != http.StatusOK {
		t.Fatalf("PUT with the old gap = %d %s", rec.Code, rec.Body)
	}
	// A new gap: 400.
	a.wantError(a.do(acct("root"), "PUT", Prefix+"/alt/rights", `{"rights":["core.members.write","core.club.write","core.accounts.invite"]}`),
		http.StatusBadRequest, "invalid", map[string]string{"rights": CodeMissingRequirement})
	// The same rule in ApplyDefinitions.
	old := []access.Right{access.MembersWrite, access.ClubWrite}
	err := a.svc.ApplyDefinitions(a.ctx, root, []Change{{ID: "alt", Name: "Alt", FromName: "Alt", FromRights: old,
		Rights: []access.Right{access.MembersWrite, access.ClubWrite, access.SystemRead}}})
	if err != nil {
		t.Fatalf("ApplyDefinitions with the old gap: %v", err)
	}
	old = append(old, access.SystemRead)
	err = a.svc.ApplyDefinitions(a.ctx, root, []Change{{ID: "alt", Name: "Alt", FromName: "Alt", FromRights: old,
		Rights: append(slices.Clone(old), access.RolesWrite)}})
	if !isMissingRequirement(err) {
		t.Fatalf("ApplyDefinitions with a new gap = %v", err)
	}
	err = a.svc.ApplyDefinitions(a.ctx, root, []Change{{ID: "neu", Create: true, Name: "Neu", Rights: []access.Right{access.MembersWrite}}})
	if !isMissingRequirement(err) {
		t.Fatalf("ApplyDefinitions creating a gap = %v", err)
	}
	role, err := a.svc.GetRole(a.ctx, "alt")
	if err != nil || !slices.Equal(role.Rights, []access.Right{access.ClubWrite, access.MembersWrite, access.SystemRead}) {
		t.Fatalf("alt = %+v, %v", role, err)
	}
}
