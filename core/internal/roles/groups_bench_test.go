package roles

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// benchClub fills f with the size docs/konzept-vereinsstruktur.md (risk 8)
// names: 5 000 members with an account each, 200 departments (20 at the
// top with 9 below each, one fee type per top department), one or two
// memberships per member, and 50 rule groups, each bound to a role of its
// own. It returns an account whose member is in some of the groups.
func benchClub(b *testing.B, f *fixture) string {
	b.Helper()
	const members, tops, subs, groupCount = 5000, 20, 9, 50
	id := func(kind, n int) string { return fmt.Sprintf("00000000-0000-4000-8%03x-%012x", kind, n) }
	top := func(i int) string { return id(1, i%tops) }
	err := f.st.Tx(f.ctx, func(tx *sql.Tx) error {
		exec := func(q string, args ...any) error { _, err := tx.ExecContext(f.ctx, q, args...); return err }
		var depts []string
		for i := range tops {
			if err := exec(`INSERT INTO departments (id, key, parent_id, name, created_at, updated_at) VALUES (?, ?, NULL, ?, ?, ?)`, top(i), fmt.Sprintf("t%d", i), fmt.Sprintf("T%d", i), stamp, stamp); err != nil {
				return err
			}
			if err := exec(`INSERT INTO fee_types (id, department_id, key, name, created_at, updated_at) VALUES (?, ?, 'aktiv', 'Aktiv', ?, ?)`, id(2, i), top(i), stamp, stamp); err != nil {
				return err
			}
			depts = append(depts, top(i))
			for j := range subs {
				sub := id(3, i*subs+j)
				if err := exec(`INSERT INTO departments (id, key, parent_id, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, sub, fmt.Sprintf("s%d", i*subs+j), top(i), fmt.Sprintf("S%d", j), stamp, stamp); err != nil {
					return err
				}
				depts = append(depts, sub)
			}
		}
		for i := range members {
			m := id(4, i)
			if err := exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES (?, 'M', 'M', '2020-01-01', ?, ?)`, m, stamp, stamp); err != nil {
				return err
			}
			if err := exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'M', ?, ?)`, id(5, i), stamp, m); err != nil {
				return err
			}
			if err := exec(`INSERT INTO department_memberships (id, member_id, department_id, started_on, created_at, updated_at) VALUES (?, ?, ?, '2024-01-01', ?, ?)`,
				id(6, i), m, depts[i%len(depts)], stamp, stamp); err != nil {
				return err
			}
			if i%3 == 0 && depts[i%len(depts)] != top(i+1) {
				if err := exec(`INSERT INTO department_memberships (id, member_id, department_id, fee_type_id, started_on, created_at, updated_at) VALUES (?, ?, ?, ?, '2024-01-01', ?, ?)`,
					id(7, i), m, top(i+1), id(2, (i+1)%tops), stamp, stamp); err != nil {
					return err
				}
			}
		}
		for g := range groupCount {
			gid := id(8, g)
			if err := exec(`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES (?, ?, ?, 'rule', ?, ?)`, gid, fmt.Sprintf("g%d", g), fmt.Sprintf("G%d", g), stamp, stamp); err != nil {
				return err
			}
			if err := exec(`INSERT INTO group_rules (group_id, position, department_id, subtree) VALUES (?, 0, ?, 1)`, gid, top(g)); err != nil {
				return err
			}
			if g%2 == 1 {
				if err := exec(`INSERT INTO group_rules (group_id, position, department_id, subtree, fee_type_id) VALUES (?, 1, ?, 0, ?)`, gid, top(g+1), id(2, (g+1)%tops)); err != nil {
					return err
				}
			}
			role := fmt.Sprintf("rolle-%02d", g)
			if err := exec(`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES (?, ?, 0, ?, ?)`, role, role, stamp, stamp); err != nil {
				return err
			}
			if err := exec(`INSERT INTO role_rights (role_id, "right") VALUES (?, ?)`, role, string(access.MembersRead)); err != nil {
				return err
			}
			if err := exec(`INSERT INTO role_group_assignments (role_id, group_id, created_at) VALUES (?, ?, ?)`, role, gid, stamp); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	return id(5, 42)
}

// newBenchFixture is newFixture for a benchmark: store, log and service,
// no accounts.
func newBenchFixture(b *testing.B) *fixture {
	b.Helper()
	st := storetest.New(b)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		b.Fatal(err)
	}
	cat, err := NewCatalog()
	if err != nil {
		b.Fatal(err)
	}
	svc, err := New(st, log, cat)
	if err != nil {
		b.Fatal(err)
	}
	return &fixture{ctx: context.Background(), st: st, log: log, svc: svc}
}

// benchHasRight measures one rights check of an account whose member is
// in groups with bound roles, or the same check once no role is bound
// (docs/tests-unter-last.md, "Rollen über Gruppen").
func benchHasRight(b *testing.B, withBindings bool, right access.Right, want bool) {
	f := newBenchFixture(b)
	f.svc.SetGroupRoles(testResolver{})
	account := benchClub(b, f)
	if !withBindings {
		if _, err := f.st.DB().Exec(`DELETE FROM role_group_assignments`); err != nil {
			b.Fatal(err)
		}
		want = false
	}
	ctx := context.Background()
	b.ResetTimer()
	for b.Loop() {
		ok, err := f.svc.HasRight(ctx, account, right)
		if err != nil || ok != want {
			b.Fatalf("HasRight = %v, %v", ok, err)
		}
	}
}

func BenchmarkHasRightThroughGroups(b *testing.B) {
	benchHasRight(b, true, access.MembersRead, true)
}

func BenchmarkHasRightMissingThroughGroups(b *testing.B) {
	benchHasRight(b, true, access.ClubWrite, false)
}

func BenchmarkHasRightWithoutBindings(b *testing.B) {
	benchHasRight(b, false, access.MembersRead, false)
}
