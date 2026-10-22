package roles

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/store"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

const (
	rStaendeLesen  access.Right = "imkerei.staende.lesen"
	rStaendeSchrei access.Right = "imkerei.staende.schreiben"
)

type fixture struct {
	t   *testing.T
	ctx context.Context
	st  *store.Store
	log *audit.Log
	svc *Service
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{})
	if err != nil {
		t.Fatal(err)
	}
	cat, err := NewCatalog(imkerei(t))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(st, log, cat)
	if err != nil {
		t.Fatal(err)
	}
	svc.now = func() time.Time { return time.Date(2026, 10, 22, 9, 30, 0, 0, time.UTC) }
	return &fixture{t: t, ctx: context.Background(), st: st, log: log, svc: svc}
}

func user(id string) audit.Actor { return audit.Actor{Type: audit.ActorUser, ID: id} }

var root = user("root")

// setup gives "root" the admin role and creates roles:
//
//	kassenwart: members read/write, roles read/write (held by "kw")
//	lesen:      members read
//	imker:      imkerei.staende.lesen
//	leer:       no rights
//
// It returns the number of audit entries written so far.
func (f *fixture) setup() int {
	f.t.Helper()
	f.must(f.svc.Assign(f.ctx, "root", AdminRole))
	f.create("kassenwart", access.MembersRead, access.MembersWrite, access.RolesRead, access.RolesWrite)
	f.create("lesen", access.MembersRead)
	f.create("imker", rStaendeLesen)
	f.create("leer")
	f.must(f.svc.AssignAs(f.ctx, root, "kw", "kassenwart"))
	return len(f.entries())
}

func (f *fixture) create(id string, rights ...access.Right) Role {
	f.t.Helper()
	r, err := f.svc.CreateRole(f.ctx, root, id, strings.ToUpper(id), rights)
	if err != nil {
		f.t.Fatalf("CreateRole(%s): %v", id, err)
	}
	return r
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

// entries returns all audit entries, oldest first.
func (f *fixture) entries() []audit.Entry {
	f.t.Helper()
	recs, err := f.log.List(f.ctx, audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		f.t.Fatal(err)
	}
	out := make([]audit.Entry, 0, len(recs))
	for i := len(recs) - 1; i >= 0; i-- {
		out = append(out, recs[i].Entry)
	}
	return out
}

func (f *fixture) has(principal string, right access.Right) bool {
	f.t.Helper()
	ok, err := f.svc.HasRight(f.ctx, principal, right)
	if err != nil {
		f.t.Fatal(err)
	}
	return ok
}

func (f *fixture) principals(role string) []string {
	f.t.Helper()
	ps, err := f.svc.Principals(f.ctx, role)
	if err != nil {
		f.t.Fatal(err)
	}
	return ps
}

func roleEntry(by audit.Actor, action, role string, details map[string]string) audit.Entry {
	return audit.Entry{Actor: by, Action: action, Target: audit.Target{Type: "role", ID: role}, Details: details}
}

func assignEntry(by audit.Actor, action, principal, role string) audit.Entry {
	return audit.Entry{Actor: by, Action: action, Target: audit.Target{Type: "principal", ID: principal}, Details: map[string]string{"role": role}}
}

func TestNewChecksArguments(t *testing.T) {
	st := storetest.New(t)
	log, _ := audit.New(st, audit.Options{})
	cat, _ := NewCatalog()
	if _, err := New(nil, log, cat); err == nil {
		t.Error("New without store succeeded")
	}
	if _, err := New(st, nil, cat); err == nil {
		t.Error("New without audit log succeeded")
	}
	if _, err := New(st, log, Catalog{}); err == nil {
		t.Error("New with zero catalog succeeded")
	}
}

func TestAdminIsBuiltin(t *testing.T) {
	f := newFixture(t)
	f.must(f.svc.Assign(f.ctx, "root", AdminRole))
	admin, err := f.svc.GetRole(f.ctx, AdminRole)
	if err != nil {
		t.Fatal(err)
	}
	if !admin.Builtin || admin.Name != "Administration" || len(admin.Rights) != 0 {
		t.Fatalf("admin = %+v, want builtin \"Administration\" without stored rights", admin)
	}
	before := len(f.entries())
	if _, err := f.svc.RenameRole(f.ctx, root, AdminRole, "Chef"); !errors.Is(err, ErrBuiltin) {
		t.Errorf("RenameRole(admin) = %v, want ErrBuiltin", err)
	}
	if _, err := f.svc.SetRights(f.ctx, root, AdminRole, []access.Right{access.MembersRead}); !errors.Is(err, ErrBuiltin) {
		t.Errorf("SetRights(admin) = %v, want ErrBuiltin", err)
	}
	if err := f.svc.DeleteRole(f.ctx, root, AdminRole); !errors.Is(err, ErrBuiltin) {
		t.Errorf("DeleteRole(admin) = %v, want ErrBuiltin", err)
	}
	if after, _ := f.svc.GetRole(f.ctx, AdminRole); !reflect.DeepEqual(after, admin) {
		t.Errorf("admin changed: %+v", after)
	}
	if n := len(f.entries()); n != before {
		t.Errorf("rejected changes wrote %d audit entries", n-before)
	}
}

func TestDatabaseGuardsBuiltinRole(t *testing.T) {
	f := newFixture(t)
	f.setup()
	f.must(f.svc.AssignAs(f.ctx, root, "root2", AdminRole))
	db := f.st.DB()
	const now = `'2026-10-22T09:30:00Z'`
	for _, q := range []string{
		`DELETE FROM roles WHERE id = 'admin'`,
		`UPDATE roles SET name = 'x' WHERE id = 'admin'`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('admin', 'core.members.read')`,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('rights', 'x', 0, '', '')`,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('Bad', 'x', 0, '', '')`,
		`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('p', 'missing', '')`,
		// REPLACE deletes the stored row without firing the delete trigger,
		// but the cascade would still drop every admin assignment.
		`REPLACE INTO roles (id, name, builtin, created_at, updated_at) VALUES ('admin', 'x', 0, ` + now + `, ` + now + `)`,
		`INSERT OR REPLACE INTO roles (id, name, builtin, created_at, updated_at) VALUES ('admin', 'Administration', 1, ` + now + `, ` + now + `)`,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('chef', 'Chef', 1, ` + now + `, ` + now + `)`,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('admin', 'x', 0, ` + now + `, ` + now + `)
		 ON CONFLICT (id) DO UPDATE SET builtin = 0`,
		`INSERT OR IGNORE INTO roles (id, name, builtin, created_at, updated_at) VALUES ('admin', 'x', 0, ` + now + `, ` + now + `)`,
		`UPDATE OR REPLACE roles SET id = 'admin' WHERE id = 'leer'`,
		`UPDATE roles SET id = 'leer2' WHERE id = 'leer'`,
		`UPDATE role_rights SET role_id = 'admin' WHERE role_id = 'lesen'`,
		`REPLACE INTO role_rights (role_id, "right") VALUES ('admin', 'core.members.read')`,
		`UPDATE role_assignments SET role_id = 'lesen' WHERE role_id = 'admin'`,
		`UPDATE OR REPLACE role_assignments SET principal_id = 'root2' WHERE principal_id = 'root' AND role_id = 'admin'`,
	} {
		if _, err := db.ExecContext(f.ctx, q); err == nil {
			t.Errorf("%s succeeded", q)
		}
	}
	admin, err := f.svc.GetRole(f.ctx, AdminRole)
	if err != nil || !admin.Builtin || admin.Name != "Administration" || len(admin.Rights) != 0 {
		t.Fatalf("admin = %+v, %v", admin, err)
	}
	if ps := f.principals(AdminRole); !slices.Equal(ps, []string{"root", "root2"}) {
		t.Fatalf("admins = %v, want root and root2", ps)
	}
	if _, err := f.svc.GetRole(f.ctx, "chef"); !errors.Is(err, ErrNotFound) {
		t.Errorf("built-in role chef was created: %v", err)
	}
	if r, err := f.svc.GetRole(f.ctx, "lesen"); err != nil || !slices.Equal(r.Rights, []access.Right{access.MembersRead}) {
		t.Errorf("lesen = %+v, %v", r, err)
	}

	// REPLACE on an assignment re-inserts the same principal and role, so
	// it keeps the administrator; deleting one of two is allowed, the last
	// one is kept.
	for _, q := range []string{
		`REPLACE INTO role_assignments (principal_id, role_id, created_at) VALUES ('root', 'admin', ` + now + `)`,
		`INSERT OR REPLACE INTO role_assignments (principal_id, role_id, created_at) VALUES ('root2', 'admin', ` + now + `)`,
		`DELETE FROM role_assignments WHERE principal_id = 'root2' AND role_id = 'admin'`,
	} {
		if _, err := db.ExecContext(f.ctx, q); err != nil {
			t.Errorf("%s: %v", q, err)
		}
	}
	if _, err := db.ExecContext(f.ctx, `DELETE FROM role_assignments WHERE role_id = 'admin'`); err == nil {
		t.Error("deleting the last admin assignment succeeded")
	}
	if ps := f.principals(AdminRole); !slices.Equal(ps, []string{"root"}) {
		t.Fatalf("admins = %v, want root", ps)
	}
}

func TestHasRight(t *testing.T) {
	f := newFixture(t)
	f.setup()
	f.must(f.svc.AssignAs(f.ctx, root, "leser", "lesen"))
	f.must(f.svc.AssignAs(f.ctx, root, "beekeeper", "imker"))

	tests := []struct {
		principal string
		right     access.Right
		want      bool
	}{
		{"nobody", access.MembersRead, false},
		{"leser", access.MembersRead, true},
		{"leser", access.MembersWrite, false},
		{"leser", rStaendeLesen, false},
		{"beekeeper", rStaendeLesen, true},
		{"beekeeper", rStaendeSchrei, false},
		{"kw", access.RolesWrite, true},
		{"root", access.MembersRead, true},
		{"root", access.RolesWrite, true},
		{"root", rStaendeLesen, true},
		{"root", rStaendeSchrei, true},
		{"root", "imkerei.nachweise.drucken", true},
		{"root", "core.unknown", false},
		{"root", "", false},
		{"leser", "core.unknown", false},
		{"", access.MembersRead, false},
		{"bad id!", access.MembersRead, false},
	}
	for _, tt := range tests {
		if got := f.has(tt.principal, tt.right); got != tt.want {
			t.Errorf("HasRight(%q, %q) = %v, want %v", tt.principal, tt.right, got, tt.want)
		}
	}
}

func TestCreateAndReadRoles(t *testing.T) {
	f := newFixture(t)
	got, err := f.svc.CreateRole(f.ctx, root, "kassenwart", "  Kassenwart  ",
		[]access.Right{access.MembersWrite, access.MembersRead, access.MembersWrite})
	if !errors.Is(err, access.ErrForbidden) {
		t.Fatalf("CreateRole without admin = %v, want ErrForbidden", err)
	}
	f.must(f.svc.Assign(f.ctx, "root", AdminRole))
	got, err = f.svc.CreateRole(f.ctx, root, "kassenwart", "  Kassenwart  ",
		[]access.Right{access.MembersWrite, access.MembersRead, access.MembersWrite})
	if err != nil {
		t.Fatal(err)
	}
	ts := time.Date(2026, 10, 22, 9, 30, 0, 0, time.UTC)
	want := Role{ID: "kassenwart", Name: "Kassenwart", Rights: []access.Right{access.MembersRead, access.MembersWrite}, CreatedAt: ts, UpdatedAt: ts}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CreateRole = %+v, want %+v", got, want)
	}
	if r, err := f.svc.GetRole(f.ctx, "kassenwart"); err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("GetRole = %+v, %v; want %+v", r, err, want)
	}
	if _, err := f.svc.CreateRole(f.ctx, root, "kassenwart", "Zweiter", nil); !errors.Is(err, ErrExists) {
		t.Fatalf("second CreateRole = %v, want ErrExists", err)
	}
	all, err := f.svc.ListRoles(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if ids := roleIDs(all); !slices.Equal(ids, []string{"admin", "kassenwart"}) {
		t.Fatalf("ListRoles ids = %v", ids)
	}
	if !reflect.DeepEqual(all[1], want) {
		t.Fatalf("ListRoles[1] = %+v, want %+v", all[1], want)
	}
	f.must(f.svc.AssignAs(f.ctx, root, "kw", "kassenwart"))
	mine, err := f.svc.RolesOf(f.ctx, "kw")
	if err != nil || len(mine) != 1 || !reflect.DeepEqual(mine[0], want) {
		t.Fatalf("RolesOf(kw) = %+v, %v", mine, err)
	}
	none, err := f.svc.RolesOf(f.ctx, "nobody")
	if err != nil || none == nil || len(none) != 0 {
		t.Fatalf("RolesOf(nobody) = %#v, %v; want empty slice", none, err)
	}
	if _, err := f.svc.GetRole(f.ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetRole(missing) = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.GetRole(f.ctx, "Not Valid"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetRole(invalid) = %v, want ErrNotFound", err)
	}
	if ps := f.principals("kassenwart"); !slices.Equal(ps, []string{"kw"}) {
		t.Fatalf("Principals = %v", ps)
	}
	if _, err := f.svc.Principals(f.ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Principals(missing) = %v, want ErrNotFound", err)
	}
}

func roleIDs(rs []Role) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return out
}

func TestValidation(t *testing.T) {
	f := newFixture(t)
	f.setup()
	before := len(f.entries())
	long := strings.Repeat("x", 65)
	createTests := []struct {
		id, name string
		rights   []access.Right
		want     map[string]string
	}{
		{"", "Name", nil, map[string]string{"id": CodeRequired}},
		{"a", "Name", nil, map[string]string{"id": CodeInvalid}},
		{"Kasse", "Name", nil, map[string]string{"id": CodeInvalid}},
		{"1kasse", "Name", nil, map[string]string{"id": CodeInvalid}},
		{"kasse_wart", "Name", nil, map[string]string{"id": CodeInvalid}},
		{strings.Repeat("a", 33), "Name", nil, map[string]string{"id": CodeInvalid}},
		{"rights", "Name", nil, map[string]string{"id": CodeReserved}},
		{"kasse", " ", nil, map[string]string{"name": CodeRequired}},
		{"kasse", long, nil, map[string]string{"name": CodeTooLong}},
		{"kasse", "Kasse\nwart", nil, map[string]string{"name": CodeInvalidChars}},
		{"kasse", "Kasse‮wart", nil, map[string]string{"name": CodeInvalidChars}},
		{"kasse", "Kasse", []access.Right{"core.unknown"}, map[string]string{"rights": CodeUnknownRight}},
		{"", "", []access.Right{"x"}, map[string]string{"id": CodeRequired, "name": CodeRequired, "rights": CodeUnknownRight}},
	}
	for _, tt := range createTests {
		_, err := f.svc.CreateRole(f.ctx, root, tt.id, tt.name, tt.rights)
		var verr *ValidationError
		if !errors.As(err, &verr) || !reflect.DeepEqual(verr.Fields, tt.want) {
			t.Errorf("CreateRole(%q, %q, %v) = %v, want fields %v", tt.id, tt.name, tt.rights, err, tt.want)
		}
	}
	if _, err := f.svc.CreateRole(f.ctx, root, "ok", strings.Repeat("ä", 64), nil); err != nil {
		t.Errorf("64-character name rejected: %v", err)
	}
	before++ // role.create of "ok"

	if _, err := f.svc.RenameRole(f.ctx, root, "lesen", ""); !isField(err, "name", CodeRequired) {
		t.Errorf("RenameRole empty = %v", err)
	}
	if _, err := f.svc.SetRights(f.ctx, root, "lesen", []access.Right{"core.unknown"}); !isField(err, "rights", CodeUnknownRight) {
		t.Errorf("SetRights unknown = %v", err)
	}
	for _, p := range []string{"", "with space", "ümlaut", "a/b", strings.Repeat("p", 65)} {
		if err := f.svc.AssignAs(f.ctx, root, p, "lesen"); !isField(err, "principal", CodeInvalid) {
			t.Errorf("AssignAs(%q) = %v", p, err)
		}
		if err := f.svc.UnassignAs(f.ctx, root, p, "lesen"); !isField(err, "principal", CodeInvalid) {
			t.Errorf("UnassignAs(%q) = %v", p, err)
		}
		if err := f.svc.RemovePrincipal(f.ctx, root, p); !isField(err, "principal", CodeInvalid) {
			t.Errorf("RemovePrincipal(%q) = %v", p, err)
		}
		if _, err := f.svc.RolesOf(f.ctx, p); !isField(err, "principal", CodeInvalid) {
			t.Errorf("RolesOf(%q) = %v", p, err)
		}
	}
	for _, p := range []string{"a", "User.Name_1-x", strings.Repeat("p", 64)} {
		if err := f.svc.AssignAs(f.ctx, root, p, "lesen"); err != nil {
			t.Errorf("AssignAs(%q) = %v", p, err)
		}
		before++
	}
	for _, id := range []string{"missing", "Bad"} {
		if err := f.svc.AssignAs(f.ctx, root, "p", id); !errors.Is(err, ErrNotFound) {
			t.Errorf("AssignAs(role %q) = %v, want ErrNotFound", id, err)
		}
		if _, err := f.svc.RenameRole(f.ctx, root, id, "x"); !errors.Is(err, ErrNotFound) {
			t.Errorf("RenameRole(%q) = %v, want ErrNotFound", id, err)
		}
		if err := f.svc.DeleteRole(f.ctx, root, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("DeleteRole(%q) = %v, want ErrNotFound", id, err)
		}
	}
	for _, by := range []audit.Actor{{}, {Type: "robot", ID: "x"}, {Type: audit.ActorUser}} {
		if _, err := f.svc.CreateRole(f.ctx, by, "neu", "Neu", nil); err == nil {
			t.Errorf("CreateRole by %+v succeeded", by)
		}
		if err := f.svc.AssignAs(f.ctx, by, "p", "leer"); err == nil {
			t.Errorf("AssignAs by %+v succeeded", by)
		}
	}
	if n := len(f.entries()); n != before {
		t.Errorf("audit entries = %d, want %d", n, before)
	}
}

func isField(err error, field, code string) bool {
	var verr *ValidationError
	return errors.As(err, &verr) && len(verr.Fields) == 1 && verr.Fields[field] == code
}

func TestEscalationRules(t *testing.T) {
	kw := user("kw")
	type op struct {
		name string
		do   func(f *fixture) error
	}
	forbidden := []op{
		{"assign admin", func(f *fixture) error { return f.svc.AssignAs(f.ctx, kw, "other", AdminRole) }},
		{"assign admin to self", func(f *fixture) error { return f.svc.AssignAs(f.ctx, kw, "kw", AdminRole) }},
		{"unassign admin", func(f *fixture) error { return f.svc.UnassignAs(f.ctx, kw, "root", AdminRole) }},
		{"create with foreign right", func(f *fixture) error {
			_, err := f.svc.CreateRole(f.ctx, kw, "neu", "Neu", []access.Right{access.MembersRead, rStaendeLesen})
			return err
		}},
		{"grant foreign right", func(f *fixture) error {
			_, err := f.svc.SetRights(f.ctx, kw, "lesen", []access.Right{access.MembersRead, rStaendeLesen})
			return err
		}},
		{"grant foreign right to own role", func(f *fixture) error {
			_, err := f.svc.SetRights(f.ctx, kw, "kassenwart", []access.Right{access.MembersRead, access.MembersWrite, access.RolesRead, access.RolesWrite, rStaendeLesen})
			return err
		}},
		{"revoke foreign right", func(f *fixture) error {
			_, err := f.svc.SetRights(f.ctx, kw, "imker", nil)
			return err
		}},
		{"assign role with foreign right", func(f *fixture) error { return f.svc.AssignAs(f.ctx, kw, "kw", "imker") }},
		{"unassign role with foreign right", func(f *fixture) error { return f.svc.UnassignAs(f.ctx, kw, "beekeeper", "imker") }},
		{"rename role with foreign right", func(f *fixture) error {
			_, err := f.svc.RenameRole(f.ctx, kw, "imker", "Gast")
			return err
		}},
		{"delete role with foreign right", func(f *fixture) error { return f.svc.DeleteRole(f.ctx, kw, "imker") }},
		{"remove other principal with foreign role", func(f *fixture) error { return f.svc.RemovePrincipal(f.ctx, kw, "beekeeper") }},
		{"remove admin principal", func(f *fixture) error { return f.svc.RemovePrincipal(f.ctx, kw, "root") }},
		{"user without roles", func(f *fixture) error { return f.svc.AssignAs(f.ctx, user("nobody"), "x", "leer") }},
		{"user without roles.write", func(f *fixture) error { return f.svc.AssignAs(f.ctx, user("leser"), "x", "leer") }},
		{"system actor", func(f *fixture) error {
			return f.svc.AssignAs(f.ctx, audit.Actor{Type: audit.ActorSystem, ID: "x"}, "x", "leer")
		}},
		{"module actor", func(f *fixture) error {
			return f.svc.AssignAs(f.ctx, audit.Actor{Type: audit.ActorModule, ID: "imkerei"}, "x", "lesen")
		}},
	}
	for _, tt := range forbidden {
		t.Run("forbidden/"+tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.setup()
			f.must(f.svc.AssignAs(f.ctx, root, "beekeeper", "imker"))
			f.must(f.svc.AssignAs(f.ctx, root, "leser", "lesen"))
			roles, _ := f.svc.ListRoles(f.ctx)
			kwRoles, _ := f.svc.RolesOf(f.ctx, "kw")
			bkRoles, _ := f.svc.RolesOf(f.ctx, "beekeeper")
			before := len(f.entries())
			if err := tt.do(f); !errors.Is(err, access.ErrForbidden) {
				t.Fatalf("err = %v, want ErrForbidden", err)
			}
			if after, _ := f.svc.ListRoles(f.ctx); !reflect.DeepEqual(after, roles) {
				t.Errorf("roles changed:\n%+v\nwant\n%+v", after, roles)
			}
			if after, _ := f.svc.RolesOf(f.ctx, "kw"); !reflect.DeepEqual(after, kwRoles) {
				t.Errorf("roles of kw changed: %+v", after)
			}
			if after, _ := f.svc.RolesOf(f.ctx, "beekeeper"); !reflect.DeepEqual(after, bkRoles) {
				t.Errorf("roles of beekeeper changed: %+v", after)
			}
			if ps := f.principals(AdminRole); !slices.Equal(ps, []string{"root"}) {
				t.Errorf("admins = %v", ps)
			}
			if n := len(f.entries()); n != before {
				t.Errorf("forbidden change wrote %d audit entries", n-before)
			}
		})
	}

	allowed := []op{
		{"create with own rights", func(f *fixture) error {
			_, err := f.svc.CreateRole(f.ctx, kw, "neu", "Neu", []access.Right{access.MembersRead})
			return err
		}},
		{"grant own right", func(f *fixture) error {
			_, err := f.svc.SetRights(f.ctx, kw, "lesen", []access.Right{access.MembersRead, access.MembersWrite})
			return err
		}},
		{"revoke own right", func(f *fixture) error {
			_, err := f.svc.SetRights(f.ctx, kw, "lesen", nil)
			return err
		}},
		{"assign role with own rights", func(f *fixture) error { return f.svc.AssignAs(f.ctx, kw, "leser", "lesen") }},
		{"assign role without rights", func(f *fixture) error { return f.svc.AssignAs(f.ctx, kw, "leser", "leer") }},
		{"unassign role with own rights", func(f *fixture) error { return f.svc.UnassignAs(f.ctx, kw, "kw", "kassenwart") }},
		{"rename role with own rights", func(f *fixture) error {
			_, err := f.svc.RenameRole(f.ctx, kw, "lesen", "Leser")
			return err
		}},
		{"delete role with own rights", func(f *fixture) error { return f.svc.DeleteRole(f.ctx, kw, "lesen") }},
		{"remove self", func(f *fixture) error { return f.svc.RemovePrincipal(f.ctx, user("beekeeper"), "beekeeper") }},
		{"system removes principal", func(f *fixture) error {
			return f.svc.RemovePrincipal(f.ctx, audit.Actor{Type: audit.ActorSystem, ID: "accounts"}, "beekeeper")
		}},
		{"admin manages foreign role", func(f *fixture) error { return f.svc.UnassignAs(f.ctx, root, "beekeeper", "imker") }},
	}
	for _, tt := range allowed {
		t.Run("allowed/"+tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.setup()
			f.must(f.svc.AssignAs(f.ctx, root, "beekeeper", "imker"))
			if err := tt.do(f); err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
		})
	}
}

func TestLastAdmin(t *testing.T) {
	f := newFixture(t)
	f.setup()
	before := len(f.entries())
	if err := f.svc.UnassignAs(f.ctx, root, "root", AdminRole); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("UnassignAs(root, admin) = %v, want ErrLastAdmin", err)
	}
	for _, by := range []audit.Actor{root, {Type: audit.ActorSystem, ID: "accounts"}} {
		if err := f.svc.RemovePrincipal(f.ctx, by, "root"); !errors.Is(err, ErrLastAdmin) {
			t.Errorf("RemovePrincipal(root) by %v = %v, want ErrLastAdmin", by, err)
		}
	}
	if !f.has("root", access.RolesWrite) {
		t.Fatal("root lost admin")
	}
	if n := len(f.entries()); n != before {
		t.Fatalf("rejected changes wrote %d audit entries", n-before)
	}

	f.must(f.svc.AssignAs(f.ctx, root, "root2", AdminRole))
	f.must(f.svc.UnassignAs(f.ctx, root, "root", AdminRole))
	if f.has("root", access.RolesRead) {
		t.Fatal("root is still admin")
	}
	if err := f.svc.RemovePrincipal(f.ctx, user("root2"), "root2"); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("RemovePrincipal(root2) = %v, want ErrLastAdmin", err)
	}
	f.must(f.svc.Assign(f.ctx, "root", AdminRole))
	f.must(f.svc.RemovePrincipal(f.ctx, user("root2"), "root2"))
	if ps := f.principals(AdminRole); !slices.Equal(ps, []string{"root"}) {
		t.Fatalf("admins = %v", ps)
	}
	// Withdrawing admin from someone who does not hold it is no change.
	f.must(f.svc.UnassignAs(f.ctx, root, "root2", AdminRole))
}

func TestAuditEntries(t *testing.T) {
	f := newFixture(t)
	sys := audit.Actor{Type: audit.ActorSystem, ID: "roles"}
	kw := user("kw")
	f.must(f.svc.Assign(f.ctx, "root", AdminRole))
	f.must(f.svc.Assign(f.ctx, "root", AdminRole)) // no change, no entry
	f.create("kassenwart", access.RolesWrite, access.MembersRead)
	f.must(f.svc.AssignAs(f.ctx, root, "kw", "kassenwart"))
	f.must(f.svc.AssignAs(f.ctx, root, "kw", "kassenwart")) // no change
	if _, err := f.svc.CreateRole(f.ctx, kw, "lesen", "Lesen", []access.Right{access.MembersRead}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RenameRole(f.ctx, kw, "lesen", "Leser"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RenameRole(f.ctx, kw, "lesen", "Leser"); err != nil { // no change
		t.Fatal(err)
	}
	if _, err := f.svc.SetRights(f.ctx, root, "lesen", []access.Right{rStaendeLesen, rStaendeSchrei}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SetRights(f.ctx, root, "lesen", []access.Right{rStaendeSchrei, rStaendeLesen}); err != nil { // no change
		t.Fatal(err)
	}
	f.must(f.svc.AssignAs(f.ctx, root, "p1", "lesen"))
	f.must(f.svc.AssignAs(f.ctx, root, "p2", "lesen"))
	f.must(f.svc.UnassignAs(f.ctx, root, "p1", "lesen"))
	f.must(f.svc.UnassignAs(f.ctx, root, "p1", "lesen")) // no change
	f.must(f.svc.DeleteRole(f.ctx, root, "lesen"))
	f.must(f.svc.RemovePrincipal(f.ctx, root, "kw"))
	f.must(f.svc.RemovePrincipal(f.ctx, root, "kw")) // no change

	// Rejected and failed changes leave no entry.
	_, _ = f.svc.CreateRole(f.ctx, root, "kassenwart", "Doppelt", nil)
	_, _ = f.svc.SetRights(f.ctx, root, "kassenwart", []access.Right{"core.unknown"})
	_ = f.svc.UnassignAs(f.ctx, root, "root", AdminRole)
	_ = f.svc.AssignAs(f.ctx, kw, "x", "kassenwart")

	want := []audit.Entry{
		assignEntry(sys, ActionAssign, "root", AdminRole),
		roleEntry(root, ActionCreate, "kassenwart", nil),
		roleEntry(root, ActionRightGrant, "kassenwart", map[string]string{"right": "core.members.read"}),
		roleEntry(root, ActionRightGrant, "kassenwart", map[string]string{"right": "core.roles.write"}),
		assignEntry(root, ActionAssign, "kw", "kassenwart"),
		roleEntry(kw, ActionCreate, "lesen", nil),
		roleEntry(kw, ActionRightGrant, "lesen", map[string]string{"right": "core.members.read"}),
		roleEntry(kw, ActionRename, "lesen", nil),
		roleEntry(root, ActionRightRevoke, "lesen", map[string]string{"right": "core.members.read"}),
		roleEntry(root, ActionRightGrant, "lesen", map[string]string{"right": "imkerei.staende.lesen"}),
		roleEntry(root, ActionRightGrant, "lesen", map[string]string{"right": "imkerei.staende.schreiben"}),
		assignEntry(root, ActionAssign, "p1", "lesen"),
		assignEntry(root, ActionAssign, "p2", "lesen"),
		assignEntry(root, ActionUnassign, "p1", "lesen"),
		{Actor: root, Action: ActionUnassign, Target: audit.Target{Type: "principal", ID: "p2"},
			Details: map[string]string{"role": "lesen", "reason": ReasonRoleDeleted}},
		roleEntry(root, ActionDelete, "lesen", map[string]string{"assignments": "1"}),
		assignEntry(root, ActionUnassign, "kw", "kassenwart"),
	}
	if got := f.entries(); !reflect.DeepEqual(got, want) {
		t.Fatalf("audit entries:\n%s\nwant:\n%s", fmtEntries(got), fmtEntries(want))
	}

	// Access requests (GDPR Art. 15) find assignments by principal.
	// Both the withdrawal and the deletion of the role end an assignment.
	for _, p := range []string{"p1", "p2"} {
		recs, err := f.log.ListBySubject(f.ctx, p, 0, 0)
		if err != nil || len(recs) != 2 || recs[0].Action != ActionUnassign {
			t.Fatalf("ListBySubject(%s) = %+v, %v; want assign and unassign", p, recs, err)
		}
	}
}

func fmtEntries(es []audit.Entry) string {
	var b strings.Builder
	for _, e := range es {
		b.WriteString("  ")
		b.WriteString(e.Actor.Type + "/" + e.Actor.ID + " " + e.Action + " " + e.Target.Type + "/" + e.Target.ID)
		for k, v := range e.Details {
			b.WriteString(" " + k + "=" + v)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func TestDeleteRoleCascades(t *testing.T) {
	f := newFixture(t)
	f.setup()
	f.must(f.svc.AssignAs(f.ctx, root, "leser", "lesen"))
	f.must(f.svc.AssignAs(f.ctx, root, "leser2", "lesen"))
	if !f.has("leser", access.MembersRead) {
		t.Fatal("leser cannot read before delete")
	}
	before := len(f.entries())
	f.must(f.svc.DeleteRole(f.ctx, root, "lesen"))
	for _, p := range []string{"leser", "leser2"} {
		if f.has(p, access.MembersRead) {
			t.Errorf("%s can still read after delete", p)
		}
	}
	// Each former holder gets an unassign entry, then the delete follows.
	want := []audit.Entry{
		{Actor: root, Action: ActionUnassign, Target: audit.Target{Type: "principal", ID: "leser"},
			Details: map[string]string{"role": "lesen", "reason": ReasonRoleDeleted}},
		{Actor: root, Action: ActionUnassign, Target: audit.Target{Type: "principal", ID: "leser2"},
			Details: map[string]string{"role": "lesen", "reason": ReasonRoleDeleted}},
		roleEntry(root, ActionDelete, "lesen", map[string]string{"assignments": "2"}),
	}
	if got := f.entries()[before:]; !reflect.DeepEqual(got, want) {
		t.Fatalf("audit entries:\n%s\nwant:\n%s", fmtEntries(got), fmtEntries(want))
	}
	var rights, assignments int
	db := f.st.DB()
	f.must(db.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM role_rights WHERE role_id = 'lesen'`).Scan(&rights))
	f.must(db.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM role_assignments WHERE role_id = 'lesen'`).Scan(&assignments))
	if rights != 0 || assignments != 0 {
		t.Fatalf("left %d rights and %d assignments", rights, assignments)
	}
	if _, err := f.svc.GetRole(f.ctx, "lesen"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetRole after delete = %v", err)
	}
	// The id can be used again.
	f.create("lesen")
}

func TestRightsOfRemovedModule(t *testing.T) {
	f := newFixture(t)
	f.setup()
	f.must(f.svc.AssignAs(f.ctx, root, "beekeeper", "imker"))
	// The catalog without the module, as after removing it.
	core, _ := NewCatalog()
	f.svc.cat = core
	if f.has("beekeeper", rStaendeLesen) || f.has("root", rStaendeLesen) {
		t.Fatal("right of a removed module still works")
	}
	r, err := f.svc.GetRole(f.ctx, "imker")
	if err != nil || !slices.Equal(r.Rights, []access.Right{rStaendeLesen}) {
		t.Fatalf("stored rights = %v, %v; want kept", r.Rights, err)
	}
	// Keeping a stored right is fine, granting an unknown one is not.
	if _, err := f.svc.SetRights(f.ctx, root, "imker", []access.Right{rStaendeLesen, access.MembersRead}); err != nil {
		t.Fatalf("SetRights keeping stale right: %v", err)
	}
	if _, err := f.svc.SetRights(f.ctx, root, "imker", []access.Right{rStaendeSchrei}); !isField(err, "rights", CodeUnknownRight) {
		t.Fatalf("SetRights with unknown right = %v", err)
	}
	// Non-admins cannot manage a role with a right they do not hold.
	if err := f.svc.AssignAs(f.ctx, user("kw"), "x", "imker"); !errors.Is(err, access.ErrForbidden) {
		t.Fatalf("AssignAs stale role by kw = %v, want ErrForbidden", err)
	}
}

func TestHasRightFailsClosed(t *testing.T) {
	f := newFixture(t)
	f.setup()
	if err := f.st.Close(); err != nil {
		t.Fatal(err)
	}
	ok, err := f.svc.HasRight(f.ctx, "root", access.MembersRead)
	if err == nil || ok {
		t.Fatalf("HasRight on closed store = %v, %v; want false and error", ok, err)
	}
}
