package roles

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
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
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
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
	f := &fixture{t: t, ctx: context.Background(), st: st, log: log, svc: svc}
	for _, name := range accounts {
		f.account(acct(name))
	}
	return f
}

// accounts get an account row in every fixture. Other names used in the
// tests, such as "nobody", "other" or "x", have none.
var accounts = []string{"root", "root2", "kw", "leser", "leser2", "beekeeper", "reader", "p1", "p2"}

// acct returns the account ID tests use for name: account IDs are UUIDs
// of 36 characters, padded with "-" so that IDs sort like their names.
func acct(name string) string { return name + strings.Repeat("-", 36-len(name)) }

// account adds an account row as package auth would.
func (f *fixture) account(id string) {
	f.t.Helper()
	if _, err := f.st.DB().ExecContext(f.ctx,
		`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'Test', '2026-10-22T09:00:00Z')`, id); err != nil {
		f.t.Fatalf("add account: %v", err)
	}
}

// orphan assigns role to a principal without an account, as databases from
// before migration 0007 may hold. Only this insert bypasses the trigger
// role_assignments_need_account.
func (f *fixture) orphan(principal, role string) {
	f.t.Helper()
	f.must(f.st.Tx(f.ctx, func(tx *sql.Tx) error {
		var trigger string
		if err := tx.QueryRowContext(f.ctx,
			`SELECT sql FROM sqlite_schema WHERE type = 'trigger' AND name = 'role_assignments_need_account'`).Scan(&trigger); err != nil {
			return err
		}
		if _, err := tx.ExecContext(f.ctx, `DROP TRIGGER role_assignments_need_account`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(f.ctx,
			`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, ?, '2026-01-01T00:00:00Z')`,
			principal, role); err != nil {
			return err
		}
		_, err := tx.ExecContext(f.ctx, trigger)
		return err
	}))
}

func user(id string) audit.Actor { return audit.Actor{Type: audit.ActorUser, ID: id} }

var root = user(acct("root"))

// setup gives "root" the admin role and creates roles (names stand for
// account IDs, see acct):
//
//	kassenwart: members read/write, roles read/write (held by "kw")
//	lesen:      members read
//	imker:      imkerei.staende.lesen
//	leer:       no rights
//
// It returns the number of audit entries written so far.
func (f *fixture) setup() int {
	f.t.Helper()
	f.must(f.svc.Assign(f.ctx, acct("root"), AdminRole))
	f.create("kassenwart", access.MembersRead, access.MembersWrite, access.RolesRead, access.RolesWrite)
	f.create("lesen", access.MembersRead)
	f.create("imker", rStaendeLesen)
	f.create("leer")
	f.must(f.svc.AssignAs(f.ctx, root, acct("kw"), "kassenwart"))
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
	log, _ := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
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
	f.must(f.svc.Assign(f.ctx, acct("root"), AdminRole))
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
	f.must(f.svc.AssignAs(f.ctx, root, acct("root2"), AdminRole))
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
		`UPDATE OR REPLACE role_assignments SET principal_id = '` + acct("root2") + `' WHERE principal_id = '` + acct("root") + `' AND role_id = 'admin'`,
	} {
		if _, err := db.ExecContext(f.ctx, q); err == nil {
			t.Errorf("%s succeeded", q)
		}
	}
	admin, err := f.svc.GetRole(f.ctx, AdminRole)
	if err != nil || !admin.Builtin || admin.Name != "Administration" || len(admin.Rights) != 0 {
		t.Fatalf("admin = %+v, %v", admin, err)
	}
	if ps := f.principals(AdminRole); !slices.Equal(ps, []string{acct("root"), acct("root2")}) {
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
		`REPLACE INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + acct("root") + `', 'admin', ` + now + `)`,
		`INSERT OR REPLACE INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + acct("root2") + `', 'admin', ` + now + `)`,
		`DELETE FROM role_assignments WHERE principal_id = '` + acct("root2") + `' AND role_id = 'admin'`,
	} {
		if _, err := db.ExecContext(f.ctx, q); err != nil {
			t.Errorf("%s: %v", q, err)
		}
	}
	if _, err := db.ExecContext(f.ctx, `DELETE FROM role_assignments WHERE role_id = 'admin'`); err == nil {
		t.Error("deleting the last admin assignment succeeded")
	}
	if ps := f.principals(AdminRole); !slices.Equal(ps, []string{acct("root")}) {
		t.Fatalf("admins = %v, want root", ps)
	}
}

func TestHasRight(t *testing.T) {
	f := newFixture(t)
	f.setup()
	f.must(f.svc.AssignAs(f.ctx, root, acct("leser"), "lesen"))
	f.must(f.svc.AssignAs(f.ctx, root, acct("beekeeper"), "imker"))
	f.create("ki", access.MCPUse)
	f.must(f.svc.AssignAs(f.ctx, root, acct("p2"), "ki"))
	f.must(f.svc.AssignAs(f.ctx, root, acct("root2"), AdminRole))
	f.must(f.svc.AssignAs(f.ctx, root, acct("root2"), "ki"))

	tests := []struct {
		principal string
		right     access.Right
		want      bool
	}{
		{"nobody", access.MembersRead, false},
		// The explicit right: only through a role that lists it.
		{acct("root"), access.MCPUse, false},
		{acct("p2"), access.MCPUse, true},
		{acct("p2"), access.MembersRead, false},
		{acct("root2"), access.MCPUse, true},
		{acct("leser"), access.MCPUse, false},
		{acct("leser"), access.MembersRead, true},
		{acct("leser"), access.MembersWrite, false},
		{acct("leser"), rStaendeLesen, false},
		{acct("beekeeper"), rStaendeLesen, true},
		{acct("beekeeper"), rStaendeSchrei, false},
		{acct("kw"), access.RolesWrite, true},
		{acct("root"), access.MembersRead, true},
		{acct("root"), access.RolesWrite, true},
		{acct("root"), rStaendeLesen, true},
		{acct("root"), rStaendeSchrei, true},
		{acct("root"), "imkerei.nachweise.drucken", true},
		{acct("root"), "core.unknown", false},
		{acct("root"), "", false},
		{acct("leser"), "core.unknown", false},
		{"", access.MembersRead, false},
		{"bad id!", access.MembersRead, false},
	}
	for _, tt := range tests {
		if got := f.has(tt.principal, tt.right); got != tt.want {
			t.Errorf("HasRight(%q, %q) = %v, want %v", tt.principal, tt.right, got, tt.want)
		}
	}
}

// HoldersOfAny frees no one HasRight does not: for every list of rights a
// principal is a holder exactly when it has one of them (admin, explicit
// right, right outside the catalog).
func TestHoldersOfAny(t *testing.T) {
	f := newFixture(t)
	f.setup()
	f.must(f.svc.AssignAs(f.ctx, root, acct("leser"), "lesen"))
	f.must(f.svc.AssignAs(f.ctx, root, acct("beekeeper"), "imker"))
	f.create("ki", access.MCPUse)
	f.must(f.svc.AssignAs(f.ctx, root, acct("p2"), "ki"))
	principals := []string{acct("root"), acct("kw"), acct("leser"), acct("beekeeper"), acct("p2"), acct("nobody")}

	for _, tc := range []struct {
		name   string
		rights []access.Right
		want   []string
	}{
		{"none", nil, nil},
		{"module right", []access.Right{rStaendeLesen}, []string{acct("root"), acct("beekeeper")}},
		{"any of two", []access.Right{rStaendeSchrei, access.MembersRead}, []string{acct("root"), acct("kw"), acct("leser")}},
		{"explicit only", []access.Right{access.MCPUse}, []string{acct("p2")}},
		{"explicit and another", []access.Right{access.MCPUse, rStaendeSchrei}, []string{acct("root"), acct("p2")}},
		{"outside the catalog", []access.Right{"imkerei.unbekannt"}, nil},
		{"outside the catalog and a known one", []access.Right{"imkerei.unbekannt", rStaendeLesen}, []string{acct("root"), acct("beekeeper")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			holders, err := f.svc.HoldersOfAny(f.ctx, tc.rights)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for id := range holders {
				got = append(got, id)
			}
			slices.Sort(got)
			want := slices.Sorted(slices.Values(tc.want))
			if !slices.Equal(got, want) {
				t.Fatalf("holders %v, want %v", got, want)
			}
			for _, p := range principals {
				has := false
				for _, r := range tc.rights {
					has = has || f.has(p, r)
				}
				if holders[p] != has {
					t.Errorf("%s: holder %v, HasRight %v", p, holders[p], has)
				}
			}
		})
	}
	if err := f.st.Close(); err != nil {
		t.Fatal(err)
	}
	if h, err := f.svc.HoldersOfAny(f.ctx, []access.Right{access.MembersRead}); err == nil || h != nil {
		t.Fatalf("HoldersOfAny on a closed store = %v, %v; want an error", h, err)
	}
}

func TestCreateAndReadRoles(t *testing.T) {
	f := newFixture(t)
	got, err := f.svc.CreateRole(f.ctx, root, "kassenwart", "  Kassenwart  ",
		[]access.Right{access.MembersWrite, access.MembersRead, access.MembersWrite})
	if !errors.Is(err, access.ErrForbidden) {
		t.Fatalf("CreateRole without admin = %v, want ErrForbidden", err)
	}
	f.must(f.svc.Assign(f.ctx, acct("root"), AdminRole))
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
	f.must(f.svc.AssignAs(f.ctx, root, acct("kw"), "kassenwart"))
	mine, err := f.svc.RolesOf(f.ctx, acct("kw"))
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
	if ps := f.principals("kassenwart"); !slices.Equal(ps, []string{acct("kw")}) {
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
	// Well-formed principals without an account: the role is only assigned
	// to accounts, also by the system.
	for _, p := range []string{"a", "User.Name_1-x", strings.Repeat("p", 64), acct("nobody")} {
		if err := f.svc.AssignAs(f.ctx, root, p, "lesen"); !isField(err, "principal", CodeUnknownAccount) {
			t.Errorf("AssignAs(%q) = %v, want unknown_account", p, err)
		}
		if err := f.svc.Assign(f.ctx, p, AdminRole); !isField(err, "principal", CodeUnknownAccount) {
			t.Errorf("Assign(%q) = %v, want unknown_account", p, err)
		}
	}
	if ps := f.principals("lesen"); len(ps) != 0 {
		t.Errorf("lesen assigned to %v", ps)
	}
	for _, name := range []string{"leser", "p1"} {
		if err := f.svc.AssignAs(f.ctx, root, acct(name), "lesen"); err != nil {
			t.Errorf("AssignAs(%s) = %v", name, err)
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
	kw := user(acct("kw"))
	type op struct {
		name string
		do   func(f *fixture) error
	}
	forbidden := []op{
		{"assign admin", func(f *fixture) error { return f.svc.AssignAs(f.ctx, kw, "other", AdminRole) }},
		{"assign admin to self", func(f *fixture) error { return f.svc.AssignAs(f.ctx, kw, acct("kw"), AdminRole) }},
		{"unassign admin", func(f *fixture) error { return f.svc.UnassignAs(f.ctx, kw, acct("root"), AdminRole) }},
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
		{"assign role with foreign right", func(f *fixture) error { return f.svc.AssignAs(f.ctx, kw, acct("kw"), "imker") }},
		// 403 before the account check: no hint which accounts exist.
		{"assign role with foreign right to no account", func(f *fixture) error { return f.svc.AssignAs(f.ctx, kw, "x", "imker") }},
		{"unassign role with foreign right", func(f *fixture) error { return f.svc.UnassignAs(f.ctx, kw, acct("beekeeper"), "imker") }},
		{"rename role with foreign right", func(f *fixture) error {
			_, err := f.svc.RenameRole(f.ctx, kw, "imker", "Gast")
			return err
		}},
		{"delete role with foreign right", func(f *fixture) error { return f.svc.DeleteRole(f.ctx, kw, "imker") }},
		{"remove other principal with foreign role", func(f *fixture) error { return f.svc.RemovePrincipal(f.ctx, kw, acct("beekeeper")) }},
		{"remove admin principal", func(f *fixture) error { return f.svc.RemovePrincipal(f.ctx, kw, acct("root")) }},
		{"user without roles", func(f *fixture) error { return f.svc.AssignAs(f.ctx, user("nobody"), "x", "leer") }},
		{"user without roles.write", func(f *fixture) error { return f.svc.AssignAs(f.ctx, user(acct("leser")), "x", "leer") }},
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
			f.must(f.svc.AssignAs(f.ctx, root, acct("beekeeper"), "imker"))
			f.must(f.svc.AssignAs(f.ctx, root, acct("leser"), "lesen"))
			roles, _ := f.svc.ListRoles(f.ctx)
			kwRoles, _ := f.svc.RolesOf(f.ctx, acct("kw"))
			bkRoles, _ := f.svc.RolesOf(f.ctx, acct("beekeeper"))
			before := len(f.entries())
			if err := tt.do(f); !errors.Is(err, access.ErrForbidden) {
				t.Fatalf("err = %v, want ErrForbidden", err)
			}
			if after, _ := f.svc.ListRoles(f.ctx); !reflect.DeepEqual(after, roles) {
				t.Errorf("roles changed:\n%+v\nwant\n%+v", after, roles)
			}
			if after, _ := f.svc.RolesOf(f.ctx, acct("kw")); !reflect.DeepEqual(after, kwRoles) {
				t.Errorf("roles of kw changed: %+v", after)
			}
			if after, _ := f.svc.RolesOf(f.ctx, acct("beekeeper")); !reflect.DeepEqual(after, bkRoles) {
				t.Errorf("roles of beekeeper changed: %+v", after)
			}
			if ps := f.principals(AdminRole); !slices.Equal(ps, []string{acct("root")}) {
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
		{"assign role with own rights", func(f *fixture) error { return f.svc.AssignAs(f.ctx, kw, acct("leser"), "lesen") }},
		{"assign role without rights", func(f *fixture) error { return f.svc.AssignAs(f.ctx, kw, acct("leser"), "leer") }},
		{"unassign role with own rights", func(f *fixture) error { return f.svc.UnassignAs(f.ctx, kw, acct("kw"), "kassenwart") }},
		{"rename role with own rights", func(f *fixture) error {
			_, err := f.svc.RenameRole(f.ctx, kw, "lesen", "Leser")
			return err
		}},
		{"delete role with own rights", func(f *fixture) error { return f.svc.DeleteRole(f.ctx, kw, "lesen") }},
		{"remove self", func(f *fixture) error {
			return f.svc.RemovePrincipal(f.ctx, user(acct("beekeeper")), acct("beekeeper"))
		}},
		{"system removes principal", func(f *fixture) error {
			return f.svc.RemovePrincipal(f.ctx, audit.Actor{Type: audit.ActorSystem, ID: "accounts"}, acct("beekeeper"))
		}},
		{"admin manages foreign role", func(f *fixture) error { return f.svc.UnassignAs(f.ctx, root, acct("beekeeper"), "imker") }},
	}
	for _, tt := range allowed {
		t.Run("allowed/"+tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.setup()
			f.must(f.svc.AssignAs(f.ctx, root, acct("beekeeper"), "imker"))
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
	if err := f.svc.UnassignAs(f.ctx, root, acct("root"), AdminRole); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("UnassignAs(root, admin) = %v, want ErrLastAdmin", err)
	}
	for _, by := range []audit.Actor{root, {Type: audit.ActorSystem, ID: "accounts"}} {
		if err := f.svc.RemovePrincipal(f.ctx, by, acct("root")); !errors.Is(err, ErrLastAdmin) {
			t.Errorf("RemovePrincipal(root) by %v = %v, want ErrLastAdmin", by, err)
		}
	}
	if !f.has(acct("root"), access.RolesWrite) {
		t.Fatal("root lost admin")
	}
	if n := len(f.entries()); n != before {
		t.Fatalf("rejected changes wrote %d audit entries", n-before)
	}

	f.must(f.svc.AssignAs(f.ctx, root, acct("root2"), AdminRole))
	f.must(f.svc.UnassignAs(f.ctx, root, acct("root"), AdminRole))
	if f.has(acct("root"), access.RolesRead) {
		t.Fatal("root is still admin")
	}
	if err := f.svc.RemovePrincipal(f.ctx, user(acct("root2")), acct("root2")); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("RemovePrincipal(root2) = %v, want ErrLastAdmin", err)
	}
	f.must(f.svc.Assign(f.ctx, acct("root"), AdminRole))
	f.must(f.svc.RemovePrincipal(f.ctx, user(acct("root2")), acct("root2")))
	if ps := f.principals(AdminRole); !slices.Equal(ps, []string{acct("root")}) {
		t.Fatalf("admins = %v", ps)
	}
	// Withdrawing admin from someone who does not hold it is no change.
	f.must(f.svc.UnassignAs(f.ctx, root, acct("root2"), AdminRole))
}

// Only effective administrators (view effective_admins) count for the
// last one: while root2's member is leaving, root may not give up admin,
// whoever asks; UnassignAs, RemovePrincipal and MayRemove answer
// ErrLastAdmin before the trigger of migration 0036 would. root2 itself
// may still lose admin.
func TestLastEffectiveAdmin(t *testing.T) {
	f := newFixture(t)
	f.setup()
	r1, r2 := acct("root"), acct("root2")
	f.must(f.svc.AssignAs(f.ctx, root, r2, AdminRole))
	last := func(id string) bool {
		t.Helper()
		ok, err := f.svc.LastEffectiveAdmin(f.ctx, id)
		f.must(err)
		return ok
	}
	if last(r1) || last(r2) || last(acct("kw")) {
		t.Fatal("last effective admin with two")
	}
	_, err := f.st.DB().ExecContext(f.ctx, `INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at)
		VALUES ('m2', 'E', 'M', '2020-01-01', '2026-10-22T09:00:00Z', '2026-10-22T09:00:00Z')`)
	f.must(err)
	_, err = f.st.DB().ExecContext(f.ctx, `UPDATE accounts SET member_id = 'm2' WHERE id = ?`, r2)
	f.must(err)
	_, err = f.st.DB().ExecContext(f.ctx, `UPDATE members SET left_on = '2099-12-31' WHERE id = 'm2'`)
	f.must(err)
	if !last(r1) || last(r2) {
		t.Fatalf("last effective admin: root %v, root2 %v; want root only", last(r1), last(r2))
	}

	before := len(f.entries())
	for _, by := range []audit.Actor{root, user(r2), {Type: audit.ActorSystem, ID: "accounts"}} {
		if err := f.svc.UnassignAs(f.ctx, by, r1, AdminRole); by.Type == audit.ActorUser && !errors.Is(err, ErrLastAdmin) {
			t.Errorf("UnassignAs(root, admin) by %v = %v, want ErrLastAdmin", by, err)
		}
		if err := f.svc.RemovePrincipal(f.ctx, by, r1); !errors.Is(err, ErrLastAdmin) {
			t.Errorf("RemovePrincipal(root) by %v = %v, want ErrLastAdmin", by, err)
		}
		if err := f.svc.MayRemove(f.ctx, by, r1); !errors.Is(err, ErrLastAdmin) {
			t.Errorf("MayRemove(root) by %v = %v, want ErrLastAdmin", by, err)
		}
	}
	if n := len(f.entries()); n != before || !last(r1) {
		t.Fatalf("refused changes wrote %d audit entries; root last %v", n-before, last(r1))
	}
	f.must(f.svc.UnassignAs(f.ctx, root, r2, AdminRole))
}

// Issue #40: only accounts count as administrators. Principals without an
// account ("ghost") can only hold admin from before migration 0007.
func TestLastAdminCountsAccounts(t *testing.T) {
	root, root2, ghost, ghost2 := acct("root"), acct("root2"), acct("ghost"), acct("ghost2")
	tests := []struct {
		name    string
		admins  []string // accounts holding admin
		orphans []string // principals without an account holding admin
		lose    string
		want    error
	}{
		{"only account, orphan left", []string{root}, []string{ghost}, root, ErrLastAdmin},
		{"only account, two orphans left", []string{root}, []string{ghost, ghost2}, root, ErrLastAdmin},
		{"one of two accounts", []string{root, root2}, nil, root, nil},
		{"one of two accounts, orphan left", []string{root, root2}, []string{ghost}, root, nil},
		{"orphan, account keeps admin", []string{root}, []string{ghost}, ghost, nil},
		{"orphan, no account holds admin", nil, []string{ghost, ghost2}, ghost, nil},
		// Mirrors role_assignments_keep_admin: the very last holder stays.
		{"last orphan", nil, []string{ghost}, ghost, ErrLastAdmin},
	}
	type op struct {
		name string
		do   func(f *fixture, admins []string, p string) error
	}
	ops := []op{
		{"unassign", func(f *fixture, admins []string, p string) error {
			return f.svc.UnassignAs(f.ctx, user(admins[0]), p, AdminRole)
		}},
		{"remove principal", func(f *fixture, _ []string, p string) error {
			return f.svc.RemovePrincipal(f.ctx, audit.Actor{Type: audit.ActorSystem, ID: "accounts"}, p)
		}},
	}
	for _, tt := range tests {
		for _, o := range ops {
			if len(tt.admins) == 0 && o.name == "unassign" {
				continue // nobody may withdraw roles
			}
			t.Run(tt.name+"/"+o.name, func(t *testing.T) {
				f := newFixture(t)
				for _, p := range tt.admins {
					f.must(f.svc.Assign(f.ctx, p, AdminRole))
				}
				for _, p := range tt.orphans {
					f.orphan(p, AdminRole)
				}
				holders := f.principals(AdminRole)
				before := len(f.entries())
				err := o.do(f, tt.admins, tt.lose)
				if !errors.Is(err, tt.want) || (tt.want == nil && err != nil) {
					t.Fatalf("err = %v, want %v", err, tt.want)
				}
				want, entries := holders, before
				if tt.want == nil {
					want = slices.DeleteFunc(slices.Clone(holders), func(p string) bool { return p == tt.lose })
					entries++
				}
				if got := f.principals(AdminRole); !slices.Equal(got, want) {
					t.Errorf("admins = %v, want %v", got, want)
				}
				if n := len(f.entries()); n != entries {
					t.Errorf("audit entries = %d, want %d", n, entries)
				}
			})
		}
	}
}

func TestAuditEntries(t *testing.T) {
	f := newFixture(t)
	sys := audit.Actor{Type: audit.ActorSystem, ID: "roles"}
	kw := user(acct("kw"))
	f.must(f.svc.Assign(f.ctx, acct("root"), AdminRole))
	f.must(f.svc.Assign(f.ctx, acct("root"), AdminRole)) // no change, no entry
	f.create("kassenwart", access.RolesWrite, access.RolesRead, access.MembersRead)
	f.must(f.svc.AssignAs(f.ctx, root, acct("kw"), "kassenwart"))
	f.must(f.svc.AssignAs(f.ctx, root, acct("kw"), "kassenwart")) // no change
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
	f.must(f.svc.AssignAs(f.ctx, root, acct("p1"), "lesen"))
	f.must(f.svc.AssignAs(f.ctx, root, acct("p2"), "lesen"))
	f.must(f.svc.UnassignAs(f.ctx, root, acct("p1"), "lesen"))
	f.must(f.svc.UnassignAs(f.ctx, root, acct("p1"), "lesen")) // no change
	f.must(f.svc.DeleteRole(f.ctx, root, "lesen"))
	f.must(f.svc.RemovePrincipal(f.ctx, root, acct("kw")))
	f.must(f.svc.RemovePrincipal(f.ctx, root, acct("kw"))) // no change

	// Rejected and failed changes leave no entry.
	_, _ = f.svc.CreateRole(f.ctx, root, "kassenwart", "Doppelt", nil)
	_, _ = f.svc.SetRights(f.ctx, root, "kassenwart", []access.Right{"core.unknown"})
	_ = f.svc.UnassignAs(f.ctx, root, acct("root"), AdminRole)
	_ = f.svc.AssignAs(f.ctx, kw, "x", "kassenwart")

	want := []audit.Entry{
		assignEntry(sys, ActionAssign, acct("root"), AdminRole),
		roleEntry(root, ActionCreate, "kassenwart", nil),
		roleEntry(root, ActionRightGrant, "kassenwart", map[string]string{"right": "core.members.read"}),
		roleEntry(root, ActionRightGrant, "kassenwart", map[string]string{"right": "core.roles.read"}),
		roleEntry(root, ActionRightGrant, "kassenwart", map[string]string{"right": "core.roles.write"}),
		assignEntry(root, ActionAssign, acct("kw"), "kassenwart"),
		roleEntry(kw, ActionCreate, "lesen", nil),
		roleEntry(kw, ActionRightGrant, "lesen", map[string]string{"right": "core.members.read"}),
		roleEntry(kw, ActionRename, "lesen", nil),
		roleEntry(root, ActionRightRevoke, "lesen", map[string]string{"right": "core.members.read"}),
		roleEntry(root, ActionRightGrant, "lesen", map[string]string{"right": "imkerei.staende.lesen"}),
		roleEntry(root, ActionRightGrant, "lesen", map[string]string{"right": "imkerei.staende.schreiben"}),
		assignEntry(root, ActionAssign, acct("p1"), "lesen"),
		assignEntry(root, ActionAssign, acct("p2"), "lesen"),
		assignEntry(root, ActionUnassign, acct("p1"), "lesen"),
		{Actor: root, Action: ActionUnassign, Target: audit.Target{Type: "principal", ID: acct("p2")},
			Details: map[string]string{"role": "lesen", "reason": ReasonRoleDeleted}},
		roleEntry(root, ActionDelete, "lesen", map[string]string{"assignments": "1"}),
		assignEntry(root, ActionUnassign, acct("kw"), "kassenwart"),
	}
	if got := f.entries(); !reflect.DeepEqual(got, want) {
		t.Fatalf("audit entries:\n%s\nwant:\n%s", fmtEntries(got), fmtEntries(want))
	}

	// Access requests (GDPR Art. 15) find assignments by principal.
	// Both the withdrawal and the deletion of the role end an assignment.
	for _, p := range []string{acct("p1"), acct("p2")} {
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
	f.must(f.svc.AssignAs(f.ctx, root, acct("leser"), "lesen"))
	f.must(f.svc.AssignAs(f.ctx, root, acct("leser2"), "lesen"))
	if !f.has(acct("leser"), access.MembersRead) {
		t.Fatal("leser cannot read before delete")
	}
	before := len(f.entries())
	f.must(f.svc.DeleteRole(f.ctx, root, "lesen"))
	for _, p := range []string{acct("leser"), acct("leser2")} {
		if f.has(p, access.MembersRead) {
			t.Errorf("%s can still read after delete", p)
		}
	}
	// Each former holder gets an unassign entry, then the delete follows.
	want := []audit.Entry{
		{Actor: root, Action: ActionUnassign, Target: audit.Target{Type: "principal", ID: acct("leser")},
			Details: map[string]string{"role": "lesen", "reason": ReasonRoleDeleted}},
		{Actor: root, Action: ActionUnassign, Target: audit.Target{Type: "principal", ID: acct("leser2")},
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
	f.must(f.svc.AssignAs(f.ctx, root, acct("beekeeper"), "imker"))
	// The catalog without the module, as after removing it.
	core, _ := NewCatalog()
	f.must(f.svc.SetCatalog(core))
	if f.has(acct("beekeeper"), rStaendeLesen) || f.has(acct("root"), rStaendeLesen) {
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
	if err := f.svc.AssignAs(f.ctx, user(acct("kw")), "x", "imker"); !errors.Is(err, access.ErrForbidden) {
		t.Fatalf("AssignAs stale role by kw = %v, want ErrForbidden", err)
	}
}

// A module installed while the core runs: its rights can be granted as
// soon as the catalog has them, without a new service.
func TestSetCatalogAddsModuleRights(t *testing.T) {
	f := newFixture(t)
	f.setup()
	core, _ := NewCatalog()
	f.must(f.svc.SetCatalog(core))
	if _, err := f.svc.CreateRole(f.ctx, root, "neu", "Neu", []access.Right{rStaendeLesen}); !isField(err, "rights", CodeUnknownRight) {
		t.Fatalf("right before the module = %v", err)
	}
	with, err := NewCatalog(imkerei(t))
	if err != nil {
		t.Fatal(err)
	}
	f.must(f.svc.SetCatalog(with))
	if _, err := f.svc.CreateRole(f.ctx, root, "neu", "Neu", []access.Right{rStaendeLesen}); err != nil {
		t.Fatalf("right after the module = %v", err)
	}
	f.must(f.svc.AssignAs(f.ctx, root, acct("reader"), "neu"))
	if !f.has(acct("reader"), rStaendeLesen) {
		t.Fatal("granted module right not held")
	}
	if err := f.svc.SetCatalog(Catalog{}); !errors.Is(err, errNoCatalog) {
		t.Fatalf("empty catalog = %v", err)
	}
}

func TestHasRightFailsClosed(t *testing.T) {
	f := newFixture(t)
	f.setup()
	if err := f.st.Close(); err != nil {
		t.Fatal(err)
	}
	ok, err := f.svc.HasRight(f.ctx, acct("root"), access.MembersRead)
	if err == nil || ok {
		t.Fatalf("HasRight on closed store = %v, %v; want false and error", ok, err)
	}
}

// A locked account (migration 0009) gets no role, neither from an admin
// nor from the system; the service answers before the trigger, without an
// audit entry.
func TestAssignToDisabledAccount(t *testing.T) {
	f := newFixture(t)
	before := f.setup()
	if _, err := f.st.DB().ExecContext(f.ctx,
		`UPDATE accounts SET disabled_at = '2026-10-22T09:00:00Z', disabled_reason = 'admin' WHERE id = ?`, acct("p1")); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.AssignAs(f.ctx, root, acct("p1"), "lesen"); !isField(err, "principal", CodeAccountDisabled) {
		t.Errorf("AssignAs = %v, want account_disabled", err)
	}
	if err := f.svc.Assign(f.ctx, acct("p1"), AdminRole); !isField(err, "principal", CodeAccountDisabled) {
		t.Errorf("Assign = %v, want account_disabled", err)
	}
	// The rights check still comes first.
	if err := f.svc.AssignAs(f.ctx, user(acct("leser")), acct("p1"), "lesen"); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("AssignAs without rights = %v, want ErrForbidden", err)
	}
	if n := len(f.entries()); n != before {
		t.Errorf("audit entries = %d, want %d", n, before)
	}
	if rs, err := f.svc.RolesOf(f.ctx, acct("p1")); err != nil || len(rs) != 0 {
		t.Errorf("RolesOf = %v, %v, want none", rs, err)
	}
}

// An account whose member has a leaving date gets no new role, whether
// the date lies in the past, today or the future: on that day its roles
// end without a further check. The service answers before the trigger
// (migration 0026), without an audit entry; roles held already stay.
func TestAssignToLeavingMember(t *testing.T) {
	for _, tc := range []struct {
		name   string
		leftOn any // nil: no leaving date
		want   string
	}{
		{"no leaving date", nil, ""},
		{"past", "2026-01-31", CodeMemberLeaving},
		{"today", "2026-10-22", CodeMemberLeaving},
		{"future", "2027-01-01", CodeMemberLeaving},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.setup()
			f.must(f.svc.AssignAs(f.ctx, root, acct("p1"), "lesen"))
			for _, q := range []struct {
				sql  string
				args []any
			}{
				{`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at)
				  VALUES ('m1', 'P', 'Eins', '2020-01-01', ?, '2026-10-22T09:00:00Z', '2026-10-22T09:00:00Z')`, []any{tc.leftOn}},
				{`UPDATE accounts SET member_id = 'm1' WHERE id = ?`, []any{acct("p1")}},
			} {
				if _, err := f.st.DB().ExecContext(f.ctx, q.sql, q.args...); err != nil {
					t.Fatal(err)
				}
			}
			before := len(f.entries())
			err := f.svc.AssignAs(f.ctx, root, acct("p1"), "kassenwart")
			if tc.want == "" {
				if err != nil {
					t.Fatalf("AssignAs = %v", err)
				}
				return
			}
			if !isField(err, "principal", tc.want) {
				t.Errorf("AssignAs = %v, want %s", err, tc.want)
			}
			if err := f.svc.Assign(f.ctx, acct("p1"), AdminRole); !isField(err, "principal", tc.want) {
				t.Errorf("Assign = %v, want %s", err, tc.want)
			}
			// The rights check still comes first.
			if err := f.svc.AssignAs(f.ctx, user(acct("leser")), acct("p1"), "lesen"); !errors.Is(err, access.ErrForbidden) {
				t.Errorf("AssignAs without rights = %v, want ErrForbidden", err)
			}
			if n := len(f.entries()); n != before {
				t.Errorf("audit entries = %d, want %d", n, before)
			}
			if rs, err := f.svc.RolesOf(f.ctx, acct("p1")); err != nil || len(rs) != 1 || rs[0].ID != "lesen" {
				t.Errorf("RolesOf = %v, %v, want lesen only", rs, err)
			}
			// The trigger backs the service.
			if _, err := f.st.DB().ExecContext(f.ctx,
				`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'kassenwart', '2026-10-22T09:00:00Z')`, acct("p1")); err == nil {
				t.Error("insert past the service succeeded, want the trigger to abort it")
			}
			// Withdrawing stays possible.
			f.must(f.svc.UnassignAs(f.ctx, root, acct("p1"), "lesen"))
		})
	}
}

func TestMayAssign(t *testing.T) {
	f := newFixture(t)
	before := f.setup()
	kw := user(acct("kw"))
	for _, tc := range []struct {
		by    audit.Actor
		roles []string
		want  error
	}{
		{root, []string{AdminRole, "kassenwart", "imker"}, nil},
		{root, nil, nil},
		{kw, []string{"lesen", "leer"}, nil},
		{kw, []string{"lesen", "imker"}, access.ErrForbidden},
		{kw, []string{AdminRole}, access.ErrForbidden},
		{user(acct("leser")), []string{"leer"}, access.ErrForbidden},
		{root, []string{"lesen", "missing"}, ErrNotFound},
	} {
		if err := f.svc.MayAssign(f.ctx, tc.by, tc.roles); !errors.Is(err, tc.want) {
			t.Errorf("MayAssign(%s, %v) = %v, want %v", tc.by.ID, tc.roles, err, tc.want)
		}
	}
	if n := len(f.entries()); n != before {
		t.Errorf("audit entries = %d, want %d", n, before)
	}
}

// MayRemove applies the rules of RemovePrincipal without changing anything.
func TestMayRemove(t *testing.T) {
	f := newFixture(t)
	f.setup()
	f.must(f.svc.AssignAs(f.ctx, root, acct("beekeeper"), "imker"))
	f.must(f.svc.AssignAs(f.ctx, root, acct("leser"), "lesen"))
	before := len(f.entries())
	kw := user(acct("kw"))
	system := audit.Actor{Type: audit.ActorSystem, ID: "accounts"}
	for _, tc := range []struct {
		by        audit.Actor
		principal string
		want      error
	}{
		{root, acct("kw"), nil},
		{root, acct("nobody"), nil},
		{kw, acct("leser"), nil},
		{kw, acct("beekeeper"), access.ErrForbidden},
		{kw, acct("root"), access.ErrForbidden},
		{user(acct("beekeeper")), acct("beekeeper"), nil},
		{root, acct("root"), ErrLastAdmin},
		{system, acct("root"), ErrLastAdmin},
		{system, acct("beekeeper"), nil},
	} {
		if err := f.svc.MayRemove(f.ctx, tc.by, tc.principal); !errors.Is(err, tc.want) {
			t.Errorf("MayRemove(%s, %s) = %v, want %v", tc.by.ID, tc.principal, err, tc.want)
		}
	}
	if err := f.svc.MayRemove(f.ctx, root, ""); !isField(err, "principal", CodeInvalid) {
		t.Errorf("MayRemove(\"\") = %v", err)
	}
	if n := len(f.entries()); n != before {
		t.Errorf("audit entries = %d, want %d", n, before)
	}
	if ps := f.principals("imker"); !slices.Equal(ps, []string{acct("beekeeper")}) {
		t.Errorf("imker = %v", ps)
	}
}

// A guest gets no role, not even admin through the system, and counts as
// a guest for ModuleVisible; an unknown account is none.
func TestGuestGetsNoRole(t *testing.T) {
	f := newFixture(t)
	f.setup()
	guest := acct("guest")
	if _, err := f.st.DB().ExecContext(f.ctx,
		`INSERT INTO accounts (id, display_name, created_at, kind) VALUES (?, 'Tom', '2026-10-22T09:00:00Z', 'guest')`, guest); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"Assign admin":   f.svc.Assign(f.ctx, guest, AdminRole),
		"AssignAs":       f.svc.AssignAs(f.ctx, root, guest, "lesen"),
		"AssignAs admin": f.svc.AssignAs(f.ctx, root, guest, AdminRole),
	} {
		var verr *ValidationError
		if !errors.As(err, &verr) || verr.Fields["principal"] != CodeGuest {
			t.Errorf("%s: err = %v, want principal=%s", name, err, CodeGuest)
		}
	}
	if rs, err := f.svc.RolesOf(f.ctx, guest); err != nil || len(rs) != 0 {
		t.Fatalf("roles of the guest = %v, %v", rs, err)
	}
	for id, want := range map[string]bool{guest: true, acct("root"): false, acct("nobody"): false} {
		if got, err := f.svc.Guest(f.ctx, id); err != nil || got != want {
			t.Errorf("Guest(%s) = %v, %v; want %v", id, got, err, want)
		}
	}
}

// Every change that may take a right away runs the hook of SetAfterChange
// in its transaction with the actor; an error aborts the change.
func TestAfterChange(t *testing.T) {
	f := newFixture(t)
	f.setup()
	var calls []string
	f.svc.SetAfterChange(func(_ context.Context, tx *sql.Tx, by audit.Actor) error {
		if tx == nil {
			t.Error("no transaction")
		}
		calls = append(calls, by.ID)
		return nil
	})
	f.must(f.svc.AssignAs(f.ctx, root, acct("leser"), "lesen"))
	if len(calls) != 0 {
		t.Fatalf("assigning ran the hook %d times", len(calls))
	}
	_, err := f.svc.SetRights(f.ctx, root, "lesen", []access.Right{access.MembersRead, access.MembersWrite})
	f.must(err)
	f.must(f.svc.UnassignAs(f.ctx, root, acct("leser"), "lesen"))
	f.must(f.svc.RemovePrincipal(f.ctx, root, acct("kw")))
	f.must(f.svc.DeleteRole(f.ctx, root, "leer"))
	if len(calls) != 4 {
		t.Fatalf("hook ran %d times, want 4", len(calls))
	}
	boom := errors.New("boom")
	f.svc.SetAfterChange(func(context.Context, *sql.Tx, audit.Actor) error { return boom })
	if err := f.svc.DeleteRole(f.ctx, root, "lesen"); !errors.Is(err, boom) {
		t.Fatalf("DeleteRole with a failing hook = %v", err)
	}
	if _, err := f.svc.GetRole(f.ctx, "lesen"); err != nil {
		t.Fatalf("role gone after a failed hook: %v", err)
	}
}
