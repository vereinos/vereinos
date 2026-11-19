package store

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// Migration 0044 on a database at 0043 with an invitation: bindings of
// roles to groups refuse admin and every update, go with their role or
// group, and invitations get invited_by, NULL for the old one and when the
// inviting account is deleted (AC 1).
func TestMigration0044RoleGroups(t *testing.T) {
	const (
		mem    = "00000000-0000-4000-8000-0000000000a1"
		acc    = "00000000-0000-4000-8000-0000000000c1"
		group  = "00000000-0000-4000-8000-0000000000b1"
		group2 = "00000000-0000-4000-8000-0000000000b2"
		inv    = "00000000-0000-4000-8000-0000000000e1"
		stamp  = "'2026-11-19T08:00:00Z'"
	)
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0044")); err != nil {
		t.Fatal(err)
	}
	if tableExists(t, db, "role_group_assignments") {
		t.Fatal("role_group_assignments before 0044")
	}
	mustExec(t, db,
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('`+mem+`', 'A', 'A', '2020-01-01', `+stamp+`, `+stamp+`)`,
		`INSERT INTO invitations (id, token_hash, member_id, created_at, expires_at) VALUES ('`+inv+`', zeroblob(32), '`+mem+`', `+stamp+`, `+stamp+`)`)
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	var invitedBy *string
	if err := db.QueryRow(`SELECT invited_by FROM invitations WHERE id = ?`, inv).Scan(&invitedBy); err != nil || invitedBy != nil {
		t.Fatalf("invited_by of an old invitation = %v (%v), want NULL", invitedBy, err)
	}
	mustExec(t, db,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('trainer', 'Trainer', 0, `+stamp+`, `+stamp+`)`,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('kasse', 'Kasse', 0, `+stamp+`, `+stamp+`)`,
		`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES ('`+group+`', 'trainer', 'Trainer', 'manual', `+stamp+`, `+stamp+`)`,
		`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES ('`+group2+`', 'kasse', 'Kasse', 'manual', `+stamp+`, `+stamp+`)`,
		`INSERT INTO role_group_assignments (role_id, group_id, created_at) VALUES ('trainer', '`+group+`', `+stamp+`)`,
		`INSERT INTO role_group_assignments (role_id, group_id, created_at) VALUES ('kasse', '`+group2+`', `+stamp+`)`)

	exec := func(q string) func() error {
		return func() error { _, err := db.Exec(q); return err }
	}
	anyErr := func(err error) bool { return err != nil }
	for _, c := range []struct {
		name  string
		run   func() error
		check func(error) bool
	}{
		{"admin bound", exec(`INSERT INTO role_group_assignments (role_id, group_id, created_at) VALUES ('admin', '` + group + `', ` + stamp + `)`), isAdminBound},
		{"update to admin", exec(`UPDATE role_group_assignments SET role_id = 'admin' WHERE role_id = 'trainer'`), anyErr},
		{"update to another group", exec(`UPDATE role_group_assignments SET group_id = '` + group2 + `' WHERE role_id = 'trainer'`), isBindingFixed},
		{"update of the time", exec(`UPDATE role_group_assignments SET created_at = 'x'`), isBindingFixed},
		{"unknown role", exec(`INSERT INTO role_group_assignments (role_id, group_id, created_at) VALUES ('missing', '` + group + `', ` + stamp + `)`), anyErr},
		{"unknown group", exec(`INSERT INTO role_group_assignments (role_id, group_id, created_at) VALUES ('kasse', 'missing', ` + stamp + `)`), anyErr},
		{"twice", exec(`INSERT INTO role_group_assignments (role_id, group_id, created_at) VALUES ('trainer', '` + group + `', ` + stamp + `)`), anyErr},
		{"invited by an unknown account", exec(`UPDATE invitations SET invited_by = 'missing'`), anyErr},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := c.run(); !c.check(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}

	// Deleting the role or the group deletes the binding; deleting the
	// inviting account keeps the invitation without it.
	mustExec(t, db,
		`DELETE FROM roles WHERE id = 'trainer'`,
		`DELETE FROM groups WHERE id = '`+group2+`'`,
		`INSERT INTO accounts (id, display_name, created_at) VALUES ('`+acc+`', 'X', `+stamp+`)`,
		`UPDATE invitations SET invited_by = '`+acc+`'`,
		`DELETE FROM accounts WHERE id = '`+acc+`'`)
	if n := countRows(t, db, "role_group_assignments"); n != 0 {
		t.Fatalf("bindings after deleting role and group = %d", n)
	}
	if err := db.QueryRow(`SELECT invited_by FROM invitations WHERE id = ?`, inv).Scan(&invitedBy); err != nil || invitedBy != nil {
		t.Fatalf("invited_by after deleting the account = %v (%v)", invitedBy, err)
	}
}

// Messages of the triggers of migration 0044.
const (
	msgAdminBound   = "role group: admin cannot be bound to a group"
	msgBindingFixed = "role group: a binding cannot change"
)

func isAdminBound(err error) bool   { return hasMsg(err, msgAdminBound) }
func isBindingFixed(err error) bool { return hasMsg(err, msgBindingFixed) }

func TestRoleGroupTriggerMessages(t *testing.T) {
	sqlText, err := fs.ReadFile(embeddedMigrations(), "0044_role_groups.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, msg := range []string{msgAdminBound, msgBindingFixed} {
		if !strings.Contains(string(sqlText), "'"+msg+"'") {
			t.Errorf("%q is not a message of 0044", msg)
		}
	}
}
