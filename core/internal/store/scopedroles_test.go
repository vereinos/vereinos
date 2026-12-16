package store

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
)

// Messages of the triggers of migration 0046.
const (
	msgScopedAdmin      = "scoped role: admin cannot be assigned with a scope"
	msgScopedNotScoped  = "scoped role: the role has a right that acts club-wide only"
	msgScopedFixed      = "scoped role: an assignment cannot change"
	msgScopedLeaving    = "roles cannot be assigned to an account whose member is leaving"
	msgScopedNoAccount  = "roles can only be assigned to accounts"
	msgScopedLocked     = "roles cannot be assigned to a locked account"
	msgScopedGuest      = "guests get no role"
	msgScopedDeleteAcct = "withdraw the roles of an account before deleting it"
	msgScopedLockAcct   = "withdraw the roles of an account before locking it"
)

// Migration 0046 on a database at 0045 with members, accounts, roles and
// departments, and again on an empty one: assignments with a scope refuse
// admin, roles with a right that acts club-wide only, such a right added
// later, an account whose member is leaving, every update and the deletion
// or lock of an account that holds one (AC 1).
func TestMigration0046ScopedRoles(t *testing.T) {
	const (
		memA   = "00000000-0000-4000-8000-0000000000a1"
		memL   = "00000000-0000-4000-8000-0000000000a2"
		accA   = "00000000-0000-4000-8000-0000000000c1"
		accL   = "00000000-0000-4000-8000-0000000000c2"
		accG   = "00000000-0000-4000-8000-0000000000c3"
		accX   = "00000000-0000-4000-8000-0000000000c4"
		dept   = "00000000-0000-4000-8000-0000000000d1"
		dept2  = "00000000-0000-4000-8000-0000000000d2"
		stamp  = "'2026-11-19T08:00:00Z'"
		insert = `INSERT INTO scoped_role_assignments (principal_id, role_id, department_id, created_at) VALUES `
	)
	ctx := context.Background()

	empty := newDB(t, filepath.Join(t.TempDir(), "empty.db"))
	if err := migrate(ctx, empty, embeddedMigrations()); err != nil {
		t.Fatalf("on an empty database: %v", err)
	}
	if !tableExists(t, empty, "scoped_role_assignments") {
		t.Fatal("no scoped_role_assignments on an empty database")
	}

	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0046")); err != nil {
		t.Fatal(err)
	}
	if tableExists(t, db, "scoped_role_assignments") {
		t.Fatal("scoped_role_assignments before 0046")
	}
	mustExec(t, db,
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('`+memA+`', 'A', 'A', '2020-01-01', `+stamp+`, `+stamp+`)`,
		`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at) VALUES ('`+memL+`', 'L', 'L', '2020-01-01', '2099-01-01', `+stamp+`, `+stamp+`)`,
		`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES ('`+accA+`', 'A', `+stamp+`, '`+memA+`')`,
		`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES ('`+accL+`', 'L', `+stamp+`, '`+memL+`')`,
		`INSERT INTO accounts (id, display_name, created_at, kind) VALUES ('`+accG+`', 'G', `+stamp+`, 'guest')`,
		`INSERT INTO accounts (id, display_name, created_at, disabled_at, disabled_reason) VALUES ('`+accX+`', 'X', `+stamp+`, `+stamp+`, 'admin')`,
		`INSERT INTO departments (id, key, name, created_at, updated_at) VALUES ('`+dept+`', 'fussball', 'Fußball', `+stamp+`, `+stamp+`)`,
		`INSERT INTO departments (id, key, name, created_at, updated_at) VALUES ('`+dept2+`', 'tennis', 'Tennis', `+stamp+`, `+stamp+`)`,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('leitung', 'Leitung', 0, `+stamp+`, `+stamp+`)`,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('gruppen', 'Gruppen', 0, `+stamp+`, `+stamp+`)`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('leitung', 'core.members.read'), ('leitung', 'core.members.write')`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('gruppen', 'core.members.read'), ('gruppen', 'core.groups.read')`)
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, insert+`('`+accA+`', 'leitung', '`+dept+`', `+stamp+`)`)

	exec := func(q string) func() error {
		return func() error { _, err := db.Exec(q); return err }
	}
	msg := func(m string) func(error) bool { return func(err error) bool { return hasMsg(err, m) } }
	anyErr := func(err error) bool { return err != nil }
	for _, c := range []struct {
		name  string
		run   func() error
		check func(error) bool
	}{
		{"admin", exec(insert + `('` + accA + `', 'admin', '` + dept + `', ` + stamp + `)`), msg(msgScopedAdmin)},
		{"role with a club-wide right", exec(insert + `('` + accA + `', 'gruppen', '` + dept + `', ` + stamp + `)`), msg(msgScopedNotScoped)},
		{"club-wide right added later", exec(`INSERT INTO role_rights (role_id, "right") VALUES ('leitung', 'core.groups.read')`), msg(msgScopedNotScoped)},
		{"module right added later", exec(`INSERT INTO role_rights (role_id, "right") VALUES ('leitung', 'kasse.read')`), msg(msgScopedNotScoped)},
		{"right changed to a club-wide one", exec(`UPDATE role_rights SET "right" = 'core.roles.write' WHERE role_id = 'leitung' AND "right" = 'core.members.write'`), msg(msgScopedNotScoped)},
		{"member leaving", exec(insert + `('` + accL + `', 'leitung', '` + dept + `', ` + stamp + `)`), msg(msgScopedLeaving)},
		{"no account", exec(insert + `('missing', 'leitung', '` + dept + `', ` + stamp + `)`), msg(msgScopedNoAccount)},
		{"locked account", exec(insert + `('` + accX + `', 'leitung', '` + dept + `', ` + stamp + `)`), msg(msgScopedLocked)},
		{"guest", exec(insert + `('` + accG + `', 'leitung', '` + dept + `', ` + stamp + `)`), msg(msgScopedGuest)},
		{"update of the department", exec(`UPDATE scoped_role_assignments SET department_id = '` + dept2 + `'`), msg(msgScopedFixed)},
		{"update to admin", exec(`UPDATE scoped_role_assignments SET role_id = 'admin'`), anyErr},
		{"update of the time", exec(`UPDATE scoped_role_assignments SET created_at = 'x'`), msg(msgScopedFixed)},
		{"delete the account", exec(`DELETE FROM accounts WHERE id = '` + accA + `'`), msg(msgScopedDeleteAcct)},
		{"lock the account", exec(`UPDATE accounts SET disabled_at = ` + stamp + `, disabled_reason = 'admin' WHERE id = '` + accA + `'`), msg(msgScopedLockAcct)},
		{"delete the department", exec(`DELETE FROM departments WHERE id = '` + dept + `'`), anyErr},
		{"unknown role", exec(insert + `('` + accA + `', 'missing', '` + dept + `', ` + stamp + `)`), anyErr},
		{"unknown department", exec(insert + `('` + accA + `', 'leitung', 'missing', ` + stamp + `)`), anyErr},
		{"twice", exec(insert + `('` + accA + `', 'leitung', '` + dept + `', ` + stamp + `)`), anyErr},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := c.run(); !c.check(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}

	// A scopable right still comes and goes; deleting the role deletes its
	// assignments, and then the department and the account can go.
	mustExec(t, db,
		`DELETE FROM role_rights WHERE role_id = 'leitung' AND "right" = 'core.members.write'`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('leitung', 'core.members.write')`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('gruppen', 'core.groups.write')`,
		`DELETE FROM roles WHERE id = 'leitung'`)
	if n := countRows(t, db, "scoped_role_assignments"); n != 0 {
		t.Fatalf("assignments after deleting the role = %d", n)
	}
	mustExec(t, db, `DELETE FROM departments WHERE id = '`+dept+`'`, `DELETE FROM accounts WHERE id = '`+accA+`'`)
}

func TestScopedRoleTriggerMessages(t *testing.T) {
	// 0047 and 0051 created the triggers of the scopable rights again;
	// their messages stay those of 0046.
	texts := map[string]string{}
	for _, name := range []string{"0046_scoped_roles.sql", "0047_mail_broadcast.sql", latestScopable} {
		b, err := fs.ReadFile(embeddedMigrations(), name)
		if err != nil {
			t.Fatal(err)
		}
		texts[name] = string(b)
	}
	for _, msg := range []string{msgScopedAdmin, msgScopedNotScoped, msgScopedFixed, msgScopedLeaving, msgScopedNoAccount,
		msgScopedLocked, msgScopedGuest, msgScopedDeleteAcct, msgScopedLockAcct} {
		if !strings.Contains(texts["0046_scoped_roles.sql"], "'"+msg+"'") {
			t.Errorf("%q is not a message of 0046", msg)
		}
	}
	for _, name := range []string{"0047_mail_broadcast.sql", latestScopable} {
		if n := strings.Count(texts[name], "'"+msgScopedNotScoped+"'"); n != 3 {
			t.Errorf("%s raises %q %d times, want 3", name, msgScopedNotScoped, n)
		}
	}
	latest := texts[latestScopable]
	// The triggers list exactly the scopable rights of package access.
	var quoted []string
	for _, r := range access.ScopableRights() {
		quoted = append(quoted, "'"+string(r)+"'")
	}
	list := `NOT IN (` + strings.Join(quoted, ", ") + `)`
	if n := strings.Count(latest, list); n != 3 {
		t.Errorf("%s appears %d times in %s, want 3 (one per trigger)", list, n, latestScopable)
	}
	if strings.Count(latest, "NOT IN (") != 3 {
		t.Errorf("%s lists rights in a trigger that does not match access.ScopableRights", latestScopable)
	}
	// No later migration re-creates the triggers without this test knowing.
	names, err := fs.Glob(embeddedMigrations(), "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if name > latestScopable {
			b, _ := fs.ReadFile(embeddedMigrations(), name)
			if strings.Contains(string(b), "scopable") {
				t.Errorf("%s touches the scopable triggers; make it latestScopable", name)
			}
		}
	}
}

// latestScopable is the migration that last created the triggers of the
// scopable rights.
const latestScopable = "0051_mail_mandatory_scope.sql"

// Migration 0051 on a database at 0050 with roles and a scoped assignment:
// a role with core.mail.mandatory can then be assigned with a scope, one
// with core.roles.read still cannot (same message); roles and assignments
// stay as they were (AC 4).
func TestMigration0051ScopableMailMandatory(t *testing.T) {
	const (
		mem    = "00000000-0000-4000-8000-0000000000a1"
		acc    = "00000000-0000-4000-8000-0000000000c1"
		dept   = "00000000-0000-4000-8000-0000000000d1"
		stamp  = "'2026-11-23T08:00:00Z'"
		insert = `INSERT INTO scoped_role_assignments (principal_id, role_id, department_id, created_at) VALUES `
	)
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0051")); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db,
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('`+mem+`', 'A', 'A', '2020-01-01', `+stamp+`, `+stamp+`)`,
		`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES ('`+acc+`', 'A', `+stamp+`, '`+mem+`')`,
		`INSERT INTO departments (id, key, name, created_at, updated_at) VALUES ('`+dept+`', 'fussball', 'Fußball', `+stamp+`, `+stamp+`)`,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('leitung', 'Leitung', 0, `+stamp+`, `+stamp+`)`,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('pflicht', 'Pflicht', 0, `+stamp+`, `+stamp+`)`,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('lesen', 'Rollen lesen', 0, `+stamp+`, `+stamp+`)`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('leitung', 'core.mail.broadcast')`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('pflicht', 'core.mail.mandatory')`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('lesen', 'core.roles.read')`,
		insert+`('`+acc+`', 'leitung', '`+dept+`', `+stamp+`)`)
	if _, err := db.Exec(insert + `('` + acc + `', 'pflicht', '` + dept + `', ` + stamp + `)`); !hasMsg(err, msgScopedNotScoped) {
		t.Fatalf("before 0051: err = %v", err)
	}
	dump := func() string {
		var out []string
		for _, q := range []string{
			`SELECT role_id || ':' || "right" FROM role_rights ORDER BY 1`,
			`SELECT principal_id || ':' || role_id || ':' || department_id FROM scoped_role_assignments ORDER BY 1`,
			`SELECT id || ':' || name FROM roles ORDER BY 1`,
		} {
			rows, err := db.Query(q)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var s string
				if err := rows.Scan(&s); err != nil {
					t.Fatal(err)
				}
				out = append(out, s)
			}
			rows.Close()
		}
		return strings.Join(out, "\n")
	}
	before := dump()
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	if after := dump(); after != before {
		t.Fatalf("0051 changed data:\n%s\nwas\n%s", after, before)
	}
	mustExec(t, db,
		insert+`('`+acc+`', 'pflicht', '`+dept+`', `+stamp+`)`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('leitung', 'core.mail.mandatory')`)
	for _, q := range []string{
		insert + `('` + acc + `', 'lesen', '` + dept + `', ` + stamp + `)`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('pflicht', 'core.roles.read')`,
		`UPDATE role_rights SET "right" = 'core.roles.read' WHERE role_id = 'leitung' AND "right" = 'core.mail.mandatory'`,
	} {
		if _, err := db.Exec(q); !hasMsg(err, msgScopedNotScoped) {
			t.Errorf("%s: err = %v", q, err)
		}
	}
}

// Migration 0047 on a database at 0046 that already has a scoped role:
// a role with core.mail.broadcast can be assigned with a scope and get the
// right later, core.groups.read still cannot (AC 2).
func TestMigration0047ScopableMailBroadcast(t *testing.T) {
	const (
		mem    = "00000000-0000-4000-8000-0000000000a1"
		acc    = "00000000-0000-4000-8000-0000000000c1"
		dept   = "00000000-0000-4000-8000-0000000000d1"
		stamp  = "'2026-11-19T08:00:00Z'"
		insert = `INSERT INTO scoped_role_assignments (principal_id, role_id, department_id, created_at) VALUES `
	)
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0047")); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db,
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('`+mem+`', 'A', 'A', '2020-01-01', `+stamp+`, `+stamp+`)`,
		`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES ('`+acc+`', 'A', `+stamp+`, '`+mem+`')`,
		`INSERT INTO departments (id, key, name, created_at, updated_at) VALUES ('`+dept+`', 'fussball', 'Fußball', `+stamp+`, `+stamp+`)`,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('leitung', 'Leitung', 0, `+stamp+`, `+stamp+`)`,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('rundmail', 'Rundmail', 0, `+stamp+`, `+stamp+`)`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('leitung', 'core.members.read')`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('rundmail', 'core.mail.broadcast')`,
		insert+`('`+acc+`', 'leitung', '`+dept+`', `+stamp+`)`)
	if _, err := db.Exec(insert + `('` + acc + `', 'rundmail', '` + dept + `', ` + stamp + `)`); !hasMsg(err, msgScopedNotScoped) {
		t.Fatalf("before 0047: err = %v", err)
	}
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db,
		insert+`('`+acc+`', 'rundmail', '`+dept+`', `+stamp+`)`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('leitung', 'core.mail.broadcast')`)
	for _, q := range []string{
		`INSERT INTO role_rights (role_id, "right") VALUES ('rundmail', 'core.groups.read')`,
		`UPDATE role_rights SET "right" = 'core.groups.read' WHERE role_id = 'leitung' AND "right" = 'core.mail.broadcast'`,
	} {
		if _, err := db.Exec(q); !hasMsg(err, msgScopedNotScoped) {
			t.Errorf("%s: err = %v", q, err)
		}
	}
	for _, table := range []string{"mail_objections", "mail_broadcasts", "mail_broadcast_recipients"} {
		if !tableExists(t, db, table) {
			t.Errorf("no table %s after 0047", table)
		}
	}
}
