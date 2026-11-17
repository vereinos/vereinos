package store

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// Migration 0043 on a database at 0042 with departments, fee types and
// members: the tables exist and the triggers refuse what groups.Service
// never writes; deleting a group or a member cascades.
func TestMigration0043Groups(t *testing.T) {
	const (
		mem    = "00000000-0000-4000-8000-0000000000a1"
		depF   = "00000000-0000-4000-8000-0000000000f1"
		depT   = "00000000-0000-4000-8000-0000000000f2"
		feeF   = "00000000-0000-4000-8000-0000000000e1"
		manual = "00000000-0000-4000-8000-0000000000b1"
		rule   = "00000000-0000-4000-8000-0000000000b2"
		stamp  = "'2026-11-16T08:00:00Z'"
	)
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0043")); err != nil {
		t.Fatal(err)
	}
	if tableExists(t, db, "groups") {
		t.Fatal("groups before 0043")
	}
	mustExec(t, db,
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('`+mem+`', 'A', 'A', '2020-01-01', `+stamp+`, `+stamp+`)`,
		`INSERT INTO departments (id, key, parent_id, name, created_at, updated_at) VALUES ('`+depF+`', 'fussball', NULL, 'Fußball', `+stamp+`, `+stamp+`)`,
		`INSERT INTO departments (id, key, parent_id, name, created_at, updated_at) VALUES ('`+depT+`', 'tennis', NULL, 'Tennis', `+stamp+`, `+stamp+`)`,
		`INSERT INTO fee_types (id, department_id, key, name, created_at, updated_at) VALUES ('`+feeF+`', '`+depF+`', 'jugend', 'Jugend', `+stamp+`, `+stamp+`)`)
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db,
		`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES ('`+manual+`', 'trainer', 'Übungsleiter', 'manual', `+stamp+`, `+stamp+`)`,
		`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES ('`+rule+`', 'jugend', 'Jugend Fußball', 'rule', `+stamp+`, `+stamp+`)`,
		`INSERT INTO group_rules (group_id, position, department_id, subtree, fee_type_id) VALUES ('`+rule+`', 0, '`+depF+`', 0, '`+feeF+`')`,
		`INSERT INTO group_members (group_id, member_id, added_at) VALUES ('`+manual+`', '`+mem+`', `+stamp+`)`)

	exec := func(q string) func() error {
		return func() error { _, err := db.Exec(q); return err }
	}
	anyErr := func(err error) bool { return err != nil }
	cases := []struct {
		name  string
		run   func() error
		check func(error) bool
	}{
		{"kind changes", exec(`UPDATE groups SET kind = 'rule' WHERE id = '` + manual + `'`), isGroupKindFixed},
		{"member in a rule group", exec(`INSERT INTO group_members (group_id, member_id, added_at) VALUES ('` + rule + `', '` + mem + `', ` + stamp + `)`), isMemberOfRuleGroup},
		{"entry moved to a rule group", exec(`UPDATE group_members SET group_id = '` + rule + `'`), isMemberOfRuleGroup},
		{"rule of a manual group", exec(`INSERT INTO group_rules (group_id, position, department_id, subtree) VALUES ('` + manual + `', 0, '` + depT + `', 0)`), isRuleOfManualGroup},
		{"fee type of another department", exec(`INSERT INTO group_rules (group_id, position, department_id, subtree, fee_type_id) VALUES ('` + rule + `', 1, '` + depT + `', 0, '` + feeF + `')`), isRuleFeeTypeOfOtherDepartment},
		{"fee type with subtree", exec(`INSERT INTO group_rules (group_id, position, department_id, subtree, fee_type_id) VALUES ('` + rule + `', 1, '` + depF + `', 1, '` + feeF + `')`), isRuleFeeTypeWithSubtree},
		{"update to subtree with a fee type", exec(`UPDATE group_rules SET subtree = 1 WHERE group_id = '` + rule + `'`), isRuleFeeTypeWithSubtree},
		{"update to a foreign department", exec(`UPDATE group_rules SET department_id = '` + depT + `' WHERE group_id = '` + rule + `'`), isRuleFeeTypeOfOtherDepartment},
		{"invalid key", exec(`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES ('x', 'Fuß', 'X', 'manual', ` + stamp + `, ` + stamp + `)`), anyErr},
		{"duplicate key", exec(`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES ('x', 'trainer', 'X', 'manual', ` + stamp + `, ` + stamp + `)`), anyErr},
		{"empty name", exec(`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES ('x', 'x', '', 'manual', ` + stamp + `, ` + stamp + `)`), anyErr},
		{"unknown kind", exec(`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES ('x', 'x', 'X', 'auto', ` + stamp + `, ` + stamp + `)`), anyErr},
		{"subtree 2", exec(`INSERT INTO group_rules (group_id, position, department_id, subtree) VALUES ('` + rule + `', 1, '` + depT + `', 2)`), anyErr},
		{"position 20", exec(`INSERT INTO group_rules (group_id, position, department_id, subtree) VALUES ('` + rule + `', 20, '` + depT + `', 0)`), anyErr},
		{"department named by a rule", exec(`DELETE FROM departments WHERE id = '` + depF + `'`), anyErr},
		{"fee type named by a rule", exec(`DELETE FROM fee_types WHERE id = '` + feeF + `'`), anyErr},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := c.run(); !c.check(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}

	// Allowed: a line without fee type and with subtree; renaming keeps the
	// kind. Deleting the member and the rule group cascades.
	mustExec(t, db,
		`INSERT INTO group_rules (group_id, position, department_id, subtree) VALUES ('`+rule+`', 1, '`+depT+`', 1)`,
		`UPDATE groups SET name = 'Trainer', kind = 'manual' WHERE id = '`+manual+`'`,
		`DELETE FROM members WHERE id = '`+mem+`'`,
		`DELETE FROM groups WHERE id = '`+rule+`'`)
	if n := countRows(t, db, "group_members"); n != 0 {
		t.Fatalf("entries after erasing the member = %d", n)
	}
	if n := countRows(t, db, "group_rules"); n != 0 {
		t.Fatalf("rule lines after deleting the group = %d", n)
	}
}

// Messages of the triggers of migration 0043.
const (
	msgGroupKindFixed       = "group: the kind cannot change"
	msgRuleNotRuleGroup     = "group rule: not a rule group"
	msgRuleOtherDepartment  = "group rule: fee type of another department"
	msgRuleFeeTypeSubtree   = "group rule: fee type with sub-departments"
	msgGroupMemberRuleGroup = "group member: rule group"
)

func isGroupKindFixed(err error) bool               { return hasMsg(err, msgGroupKindFixed) }
func isRuleOfManualGroup(err error) bool            { return hasMsg(err, msgRuleNotRuleGroup) }
func isRuleFeeTypeOfOtherDepartment(err error) bool { return hasMsg(err, msgRuleOtherDepartment) }
func isRuleFeeTypeWithSubtree(err error) bool       { return hasMsg(err, msgRuleFeeTypeSubtree) }
func isMemberOfRuleGroup(err error) bool            { return hasMsg(err, msgGroupMemberRuleGroup) }

func TestGroupTriggerMessages(t *testing.T) {
	sqlText, err := fs.ReadFile(embeddedMigrations(), "0043_groups.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, msg := range []string{msgGroupKindFixed, msgRuleNotRuleGroup, msgRuleOtherDepartment, msgRuleFeeTypeSubtree, msgGroupMemberRuleGroup} {
		if !strings.Contains(string(sqlText), "'"+msg+"'") {
			t.Errorf("%q is not a message of 0043", msg)
		}
	}
}
