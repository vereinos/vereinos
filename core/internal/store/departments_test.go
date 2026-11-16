package store

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// Migration 0040 on an empty database and on one at 0039 with members: the
// tables exist, the club gets structure_wizard "open", and the triggers
// refuse what departments.Service never writes.
func TestMigration0040Departments(t *testing.T) {
	const (
		memA  = "00000000-0000-4000-8000-0000000000a1" // joined 2020-01-01
		memB  = "00000000-0000-4000-8000-0000000000b1" // joined 2024-06-01
		depF  = "00000000-0000-4000-8000-0000000000f1"
		depT  = "00000000-0000-4000-8000-0000000000f2"
		feeF  = "00000000-0000-4000-8000-0000000000e1"
		feeT  = "00000000-0000-4000-8000-0000000000e2"
		msA1  = "00000000-0000-4000-8000-0000000000c1"
		stamp = "'2026-11-16T08:00:00Z'"
	)
	ctx := context.Background()
	for _, from := range []string{"empty", "0039"} {
		t.Run(from, func(t *testing.T) {
			db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
			addMembers := func() {
				mustExec(t, db,
					`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('`+memA+`', 'A', 'A', '2020-01-01', `+stamp+`, `+stamp+`)`,
					`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('`+memB+`', 'B', 'B', '2024-06-01', `+stamp+`, `+stamp+`)`)
			}
			if from == "0039" {
				if err := migrate(ctx, db, migrationsBefore(t, "0040")); err != nil {
					t.Fatal(err)
				}
				if tableExists(t, db, "departments") {
					t.Fatal("departments before 0040")
				}
				addMembers()
			}
			if err := migrate(ctx, db, embeddedMigrations()); err != nil {
				t.Fatal(err)
			}
			if from == "empty" {
				addMembers()
			}
			var wizard string
			if err := db.QueryRow(`SELECT structure_wizard FROM club WHERE id = 1`).Scan(&wizard); err != nil || wizard != "open" {
				t.Fatalf("structure_wizard = %q, %v", wizard, err)
			}
			if n := countRows(t, db, "members"); n != 2 {
				t.Fatalf("members = %d", n)
			}
			mustExec(t, db,
				`INSERT INTO departments (id, key, parent_id, name, created_at, updated_at) VALUES ('`+depF+`', 'fussball', NULL, 'Fußball', `+stamp+`, `+stamp+`)`,
				`INSERT INTO departments (id, key, parent_id, name, created_at, updated_at) VALUES ('`+depT+`', 'tennis', NULL, 'Tennis', `+stamp+`, `+stamp+`)`,
				`INSERT INTO fee_types (id, department_id, key, name, created_at, updated_at) VALUES ('`+feeF+`', '`+depF+`', 'erwachsene', 'Erwachsene', `+stamp+`, `+stamp+`)`,
				`INSERT INTO fee_types (id, department_id, key, name, created_at, updated_at) VALUES ('`+feeT+`', '`+depT+`', 'erwachsene', 'Erwachsene', `+stamp+`, `+stamp+`)`,
				`INSERT INTO department_memberships (id, member_id, department_id, fee_type_id, started_on, ended_on, created_at, updated_at)
					VALUES ('`+msA1+`', '`+memA+`', '`+depF+`', '`+feeF+`', '2021-01-01', '2022-12-31', `+stamp+`, `+stamp+`)`)

			insert := func(id, member, dept, fee, start, end string) error {
				var f, e any
				if fee != "" {
					f = fee
				}
				if end != "" {
					e = end
				}
				_, err := db.Exec(`INSERT INTO department_memberships (id, member_id, department_id, fee_type_id, started_on, ended_on, created_at, updated_at)
					VALUES (?, ?, ?, ?, ?, ?, `+stamp+`, `+stamp+`)`, id, member, dept, f, start, e)
				return err
			}
			const n1 = "00000000-0000-4000-8000-0000000000d1"
			cases := []struct {
				name  string
				run   func() error
				check func(error) bool
			}{
				{"fee type of another department", func() error { return insert(n1, memA, depF, feeT, "2023-01-01", "") }, IsFeeTypeOfOtherDepartment},
				{"start before joining", func() error { return insert(n1, memB, depF, "", "2024-05-31", "") }, IsMembershipBeforeJoined},
				{"overlap with an ended period", func() error { return insert(n1, memA, depF, "", "2022-12-31", "") }, IsMembershipOverlap},
				{"overlap from before", func() error { return insert(n1, memA, depF, "", "2020-01-01", "2021-01-01") }, IsMembershipOverlap},
				{"end before start", func() error { return insert(n1, memA, depF, "", "2023-02-01", "2023-01-31") }, func(err error) bool { return err != nil }},
				{"bad date", func() error { return insert(n1, memA, depF, "", "1.1.2023", "") }, func(err error) bool { return err != nil }},
				{"update into an overlap", func() error {
					if err := insert(n1, memA, depF, "", "2023-01-01", ""); err != nil {
						return nil
					}
					_, err := db.Exec(`UPDATE department_memberships SET started_on = '2022-06-01' WHERE id = ?`, n1)
					return err
				}, IsMembershipOverlap},
				{"update to a foreign fee type", func() error {
					_, err := db.Exec(`UPDATE department_memberships SET fee_type_id = ? WHERE id = ?`, feeT, msA1)
					return err
				}, IsFeeTypeOfOtherDepartment},
				{"joined_on behind a start", func() error {
					_, err := db.Exec(`UPDATE members SET joined_on = '2021-01-02' WHERE id = ?`, memA)
					return err
				}, IsJoinedAfterDepartmentStart},
				{"fee type moves", func() error {
					_, err := db.Exec(`UPDATE fee_types SET department_id = ? WHERE id = ?`, depT, feeF)
					return err
				}, func(err error) bool { return err != nil }},
				{"department used by a membership", func() error {
					_, err := db.Exec(`DELETE FROM departments WHERE id = ?`, depF)
					return err
				}, func(err error) bool { return err != nil }},
				{"fee type used by a membership", func() error {
					_, err := db.Exec(`DELETE FROM fee_types WHERE id = ?`, feeF)
					return err
				}, func(err error) bool { return err != nil }},
				{"invalid key", func() error {
					_, err := db.Exec(`INSERT INTO departments (id, key, name, created_at, updated_at) VALUES ('x', 'Fuß', 'X', ` + stamp + `, ` + stamp + `)`)
					return err
				}, func(err error) bool { return err != nil }},
				{"invalid wizard state", func() error {
					_, err := db.Exec(`UPDATE club SET structure_wizard = 'step2'`)
					return err
				}, func(err error) bool { return err != nil }},
			}
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					err := c.run()
					if !c.check(err) {
						t.Fatalf("err = %v", err)
					}
					mustExec(t, db, `DELETE FROM department_memberships WHERE id = '`+n1+`'`)
				})
			}

			// Allowed: adjacent periods, joined_on earlier, the first start
			// on the joining day, and the cascade with the member.
			if err := insert(n1, memA, depF, feeF, "2023-01-01", ""); err != nil {
				t.Fatalf("adjacent period: %v", err)
			}
			if err := insert("00000000-0000-4000-8000-0000000000d2", memB, depF, "", "2024-06-01", ""); err != nil {
				t.Fatalf("start on the joining day: %v", err)
			}
			mustExec(t, db, `UPDATE members SET joined_on = '2019-01-01' WHERE id = '`+memA+`'`,
				`UPDATE members SET joined_on = '2021-01-01' WHERE id = '`+memA+`'`,
				`UPDATE club SET structure_wizard = 'later'`,
				`DELETE FROM members WHERE id = '`+memA+`'`)
			var left int
			if err := db.QueryRow(`SELECT count(*) FROM department_memberships WHERE member_id = ?`, memA).Scan(&left); err != nil || left != 0 {
				t.Fatalf("memberships after erasing the member = %d, %v", left, err)
			}
			if n := countRows(t, db, "department_memberships"); n != 1 {
				t.Fatalf("memberships = %d, want the one of B", n)
			}
		})
	}
}

func TestDepartmentTriggerMessages(t *testing.T) {
	sqlText, err := fs.ReadFile(embeddedMigrations(), "0040_departments.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		msg   string
		check func(error) bool
	}{
		{msgOtherDepartment, IsFeeTypeOfOtherDepartment},
		{msgBeforeJoined, IsMembershipBeforeJoined},
		{msgOverlap, IsMembershipOverlap},
		{msgJoinedAfterDepartment, IsJoinedAfterDepartmentStart},
	} {
		if c.check(nil) || c.check(sql.ErrNoRows) {
			t.Errorf("%q matches an unrelated error", c.msg)
		}
		if !strings.Contains(string(sqlText), "'"+c.msg+"'") {
			t.Errorf("%q is not a message of 0040", c.msg)
		}
		if !c.check(&wrapped{c.msg}) {
			t.Errorf("%q not recognised", c.msg)
		}
	}
}

type wrapped struct{ msg string }

func (w *wrapped) Error() string { return "constraint failed: " + w.msg + " (1811)" }
