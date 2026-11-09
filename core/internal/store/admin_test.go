package store

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	effA = "00000000-0000-4000-8000-0000000000a1"
	effB = "00000000-0000-4000-8000-0000000000b1"
	memA = "00000000-0000-4000-8000-0000000000a2"
	memB = "00000000-0000-4000-8000-0000000000b2"
	ts   = "'2026-10-01T08:00:00Z'"
)

func mustExec(t *testing.T, db *sql.DB, stmts ...string) {
	t.Helper()
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// adminAccount adds a member (if memberID is set) and an account holding
// admin for it.
func adminAccount(t *testing.T, db *sql.DB, accountID, memberID string) {
	t.Helper()
	member := "NULL"
	if memberID != "" {
		member = "'" + memberID + "'"
		mustExec(t, db, `INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at)
			VALUES ('`+memberID+`', 'E', 'M', '2020-01-01', `+ts+`, `+ts+`)`)
	}
	mustExec(t, db,
		`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES ('`+accountID+`', 'A', `+ts+`, `+member+`)`,
		`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('`+accountID+`', 'admin', `+ts+`)`)
}

func effectiveAdmins(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT account_id FROM effective_admins ORDER BY account_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ids
}

func leftOn(t *testing.T, db *sql.DB, memberID string) sql.NullString {
	t.Helper()
	var v sql.NullString
	if err := db.QueryRow(`SELECT left_on FROM members WHERE id = ?`, memberID).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// The view counts an active account holding admin whose member, if any,
// has no leaving date.
func TestEffectiveAdminsView(t *testing.T) {
	for _, tc := range []struct {
		name      string
		member    bool
		prep      string // runs after the admin assignment of effA
		effective bool
	}{
		{name: "account without member", effective: true},
		{name: "member without leaving date", member: true, effective: true},
		{name: "member leaving in the future", member: true, prep: `UPDATE members SET left_on = '2099-12-31'`},
		{name: "member left in the past", member: true, prep: `UPDATE members SET left_on = '2021-01-01'`},
		{name: "member erased", member: true, prep: `UPDATE accounts SET member_erased_at = ` + ts + `, member_id = NULL`},
		{name: "locked", prep: `DELETE FROM role_assignments; UPDATE accounts SET disabled_at = ` + ts + `, disabled_reason = 'admin'`},
		{name: "other role only", prep: `INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('kasse', 'Kasse', 0, ` + ts + `, ` + ts + `);
			INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + effA + `', 'kasse', ` + ts + `);
			DELETE FROM role_assignments WHERE role_id = 'admin'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
			if err := migrate(context.Background(), db, embeddedMigrations()); err != nil {
				t.Fatal(err)
			}
			member := ""
			if tc.member {
				member = memA
			}
			adminAccount(t, db, effA, member)
			if tc.prep != "" {
				// Builds states the triggers refuse, as older databases
				// may hold them.
				mustExec(t, db, `DROP TRIGGER role_assignments_keep_effective_admin`, `DROP TRIGGER members_leave_keeps_admin`,
					`DROP TRIGGER role_assignments_keep_admin`, `DROP TRIGGER role_assignments_keep_account_admin`, tc.prep)
			}
			got := effectiveAdmins(t, db)
			if want := tc.effective; (len(got) == 1 && got[0] == effA) != want || len(got) > 1 {
				t.Fatalf("effective_admins = %v, want effA %v", got, want)
			}
		})
	}
}

// The triggers of 0036 keep the last effective administrator. Without a
// second one, neither the admin assignment goes nor the member's leaving
// date comes; with a second one, both work once.
func TestMigration0036EffectiveAdmin(t *testing.T) {
	base := func(t *testing.T, second bool) *sql.DB {
		t.Helper()
		db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
		if err := migrate(context.Background(), db, embeddedMigrations()); err != nil {
			t.Fatal(err)
		}
		adminAccount(t, db, effA, memA)
		if second {
			adminAccount(t, db, effB, memB)
		}
		return db
	}
	refused := func(t *testing.T, err error) {
		t.Helper()
		if !IsLastEffectiveAdmin(err) {
			t.Fatalf("err = %v, want the trigger of 0036", err)
		}
	}

	t.Run("one admin", func(t *testing.T) {
		for _, on := range []string{"2021-01-01", time.Now().Format(time.DateOnly), "2099-12-31"} {
			db := base(t, false)
			_, err := db.Exec(`UPDATE members SET left_on = ? WHERE id = ?`, on, memA)
			refused(t, err)
			if v := leftOn(t, db, memA); v.Valid {
				t.Fatalf("left_on = %v after the refused update", v)
			}
		}
		db := base(t, false)
		_, err := db.Exec(`DELETE FROM role_assignments WHERE principal_id = ?`, effA)
		refused(t, err)
		// Other columns of the member stay free.
		mustExec(t, db, `UPDATE members SET given_name = 'Neu' WHERE id = '`+memA+`'`)
	})

	t.Run("two admins", func(t *testing.T) {
		db := base(t, true)
		mustExec(t, db, `UPDATE members SET left_on = '2099-12-31' WHERE id = '`+memA+`'`)
		if got := effectiveAdmins(t, db); !slices.Equal(got, []string{effB}) {
			t.Fatalf("effective_admins = %v", got)
		}
		_, err := db.Exec(`UPDATE members SET left_on = '2099-12-31' WHERE id = ?`, memB)
		refused(t, err)
		_, err = db.Exec(`DELETE FROM role_assignments WHERE principal_id = ?`, effB)
		refused(t, err)
		// Replacing or cancelling the date of A and withdrawing A's admin
		// are fine: A is no effective administrator.
		mustExec(t, db, `UPDATE members SET left_on = '2099-06-30' WHERE id = '`+memA+`'`)
		mustExec(t, db, `UPDATE members SET left_on = NULL WHERE id = '`+memA+`'`)
		mustExec(t, db, `UPDATE members SET left_on = '2099-06-30' WHERE id = '`+memA+`'`)
		mustExec(t, db, `DELETE FROM role_assignments WHERE principal_id = '`+effA+`'`)
	})

	t.Run("legacy database migrates", func(t *testing.T) {
		db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
		if err := migrate(context.Background(), db, migrationsBefore(t, "0036")); err != nil {
			t.Fatal(err)
		}
		adminAccount(t, db, effA, memA)
		mustExec(t, db, `UPDATE members SET left_on = '2021-01-01' WHERE id = '`+memA+`'`)
		if err := migrate(context.Background(), db, embeddedMigrations()); err != nil {
			t.Fatalf("migrate with the last admin left: %v", err)
		}
		if got := effectiveAdmins(t, db); len(got) != 0 {
			t.Fatalf("effective_admins = %v, want none", got)
		}
		// Nothing is repaired; cancelling the leaving makes A effective.
		mustExec(t, db, `UPDATE members SET left_on = NULL WHERE id = '`+memA+`'`)
		if got := effectiveAdmins(t, db); !slices.Equal(got, []string{effA}) {
			t.Fatalf("effective_admins after cancelling = %v", got)
		}
	})
}

// Two transactions record the leaving of the two effective administrators
// at the same time: SQLite serialises them, so exactly one passes.
func TestEffectiveAdminRace(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, filepath.Join(t.TempDir(), "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	adminAccount(t, st.DB(), effA, memA)
	adminAccount(t, st.DB(), effB, memB)
	leave := func(memberID string) error {
		return st.Tx(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE members SET left_on = '2099-12-31' WHERE id = ?`, memberID)
			return err
		})
	}

	second := make(chan error, 1)
	err = st.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE members SET left_on = '2099-12-31' WHERE id = ?`, memA); err != nil {
			return err
		}
		// B's transaction starts while A's holds the write lock and waits
		// for it (busy_timeout).
		go func() { second <- leave(memB) }()
		time.Sleep(100 * time.Millisecond)
		return nil
	})
	if err != nil {
		t.Fatalf("first leaving: %v", err)
	}
	if err := <-second; !IsLastEffectiveAdmin(err) {
		t.Fatalf("second leaving = %v, want the trigger of 0036", err)
	}
	if leftOn(t, st.DB(), memB).Valid || !leftOn(t, st.DB(), memA).Valid {
		t.Fatal("wrong leaving stored")
	}

	// Started together, in any order: still exactly one.
	st2, err := Open(ctx, filepath.Join(t.TempDir(), "core2.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st2.Close() })
	st = st2
	adminAccount(t, st.DB(), effA, memA)
	adminAccount(t, st.DB(), effB, memB)
	start := make(chan struct{})
	errs := make(chan error, 2)
	for _, m := range []string{memA, memB} {
		go func() {
			<-start
			errs <- leave(m)
		}()
	}
	close(start)
	var ok, last int
	for range 2 {
		switch err := <-errs; {
		case err == nil:
			ok++
		case IsLastEffectiveAdmin(err):
			last++
		default:
			t.Fatalf("leaving: %v", err)
		}
	}
	if ok != 1 || last != 1 {
		t.Fatalf("passed %d, refused %d; want 1 and 1", ok, last)
	}
}

func TestIsLastEffectiveAdmin(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errors.New("constraint failed: the last effective administrator cannot be removed (1811)"), true},
		{errors.New("constraint failed: the last administrator cannot be removed (1811)"), false},
	} {
		if got := IsLastEffectiveAdmin(tc.err); got != tc.want {
			t.Errorf("IsLastEffectiveAdmin(%v) = %v", tc.err, got)
		}
	}
	sqlText, err := fs.ReadFile(embeddedMigrations(), "0036_effective_admin.sql")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(sqlText), "'"+lastEffectiveAdminMsg+"'"); n != 2 {
		t.Fatalf("message appears %d times in 0036, want 2", n)
	}
}
