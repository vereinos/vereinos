package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// latestVersion is the number of the last migration.
func latestVersion(t *testing.T) int {
	t.Helper()
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	return len(names)
}

// TestMigrateToSubCash: a database at 0005 and one at 0006, each with an
// account, migrate to 0007; the account can then get roles (AK 2).
func TestMigrateToSubCash(t *testing.T) {
	for _, upTo := range []string{"0005", "0006"} {
		t.Run(upTo, func(t *testing.T) {
			ctx := context.Background()
			path := filepath.Join(t.TempDir(), "finanzen.db")
			db, err := openDB(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			old := fstest.MapFS{}
			names, _ := fs.Glob(migrationFiles, "migrations/*.sql")
			for _, name := range names {
				if filepath.Base(name)[:4] > upTo {
					continue
				}
				body, err := fs.ReadFile(migrationFiles, name)
				if err != nil {
					t.Fatal(err)
				}
				old[name] = &fstest.MapFile{Data: body}
			}
			if err := migrate(ctx, db, old); err != nil {
				t.Fatal(err)
			}
			acct := NewUUID()
			for _, q := range []string{
				`INSERT INTO settings (id, created_at) VALUES (1, '2026-01-01T00:00:00.000000Z')`,
				`INSERT INTO accounts (id, code, name, kind, cash_mode, created_at) VALUES ('` + acct + `', 'T', 'Theke', 'CASH', 'OPEN_TILL', '2026-01-01T00:00:00.000000Z')`,
			} {
				if _, err := db.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			db.Close()

			s := open(t, path, Options{Now: func() time.Time { return today }})
			f := fixture{s: s}
			if n := f.count(t, `SELECT max(version) FROM schema_migrations`); n != 7 || latestVersion(t) != 7 {
				t.Fatalf("version %d", n)
			}
			if _, changed, err := s.SetSubCash(ctx, acct, []string{"festkasse"}, "sub-setup"); err != nil || !changed {
				t.Fatal(changed, err)
			}
		})
	}
}

// TestSetSubCash: the roles of an account are replaced, sorted, audited
// only when they change; bad IDs, doubles and more than 8 roles fail, an
// unknown account is ErrNotFound (AK 2, 11).
func TestSetSubCash(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	audits := func() int {
		return f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'SCOPE_CHANGED' AND object_id = ? AND detail = 'UPDATED' AND sub = 'sub-setup'`, f.cash)
	}
	acct, changed, err := f.s.SetSubCash(ctx, f.cash, []string{"jugend", "fest-kasse"}, "sub-setup")
	if err != nil || !changed || acct.ID != f.cash || audits() != 1 {
		t.Fatalf("%+v %v %v %d", acct, changed, err, audits())
	}
	if _, changed, err := f.s.SetSubCash(ctx, f.cash, []string{"fest-kasse", "jugend"}, "sub-setup"); err != nil || changed || audits() != 1 {
		t.Fatalf("same roles: %v %v %d", changed, err, audits())
	}
	if _, _, err := f.s.SetSubCash(ctx, f.bank, []string{"jugend"}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	list, err := f.s.SubCashes(ctx)
	want := []SubCash{{f.cash, []string{"fest-kasse", "jugend"}}, {f.bank, []string{"jugend"}}}
	slices.SortFunc(want, func(a, b SubCash) int {
		if a.AccountID < b.AccountID {
			return -1
		}
		return 1
	})
	if err != nil || len(list) != 2 || list[0].AccountID != want[0].AccountID || !slices.Equal(list[0].RoleIDs, want[0].RoleIDs) ||
		!slices.Equal(list[1].RoleIDs, want[1].RoleIDs) {
		t.Fatalf("%+v %v", list, err)
	}
	if _, changed, err := f.s.SetSubCash(ctx, f.bank, []string{}, "sub-setup"); err != nil || !changed {
		t.Fatal(changed, err)
	}
	if list, _ := f.s.SubCashes(ctx); len(list) != 1 {
		t.Fatalf("%+v", list)
	}

	nine := make([]string, 9)
	for i := range nine {
		nine[i] = fmt.Sprintf("rolle-%d", i)
	}
	for _, tc := range []struct {
		name    string
		account string
		roles   []string
		want    error
	}{
		{"upper case", f.cash, []string{"Jugend"}, ErrInvalid},
		{"one letter", f.cash, []string{"j"}, ErrInvalid},
		{"digit first", f.cash, []string{"1a"}, ErrInvalid},
		{"too long", f.cash, []string{strings.Repeat("a", 33)}, ErrInvalid},
		{"twice", f.cash, []string{"jugend", "jugend"}, ErrInvalid},
		{"nine", f.cash, nine, ErrTooManyRoles},
		{"unknown account", NewUUID(), []string{"jugend"}, ErrNotFound},
	} {
		if _, _, err := f.s.SetSubCash(ctx, tc.account, tc.roles, "sub-setup"); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if _, _, err := f.s.SetSubCash(ctx, f.cash, nine[:8], "sub-setup"); err != nil {
		t.Fatal(err)
	}
	// The database holds the limit and the form of a role ID too.
	for _, q := range []string{
		`INSERT INTO sub_cash_roles (account_id, role_id) VALUES ('` + f.cash + `', 'neunte')`,
		`INSERT INTO sub_cash_roles (account_id, role_id) VALUES ('` + f.bank + `', 'Gross')`,
		`INSERT INTO sub_cash_roles (account_id, role_id) VALUES ('` + f.bank + `', '1abc')`,
		`INSERT INTO sub_cash_roles (account_id, role_id) VALUES ('` + NewUUID() + `', 'jugend')`,
	} {
		if _, err := f.s.db.Exec(q); err == nil {
			t.Errorf("%s went through", q)
		}
	}
}

// TestEntryAccounts: an entry gives its account, a half of a transfer
// both; an unknown one ErrNotFound.
func TestEntryAccounts(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	in := f.book(t, f.income(f.bank, "2026-11-20", 1_000))[0]
	pair, err := f.s.BookEntries(ctx, []NewEntry{{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.cash, BookedOn: "2026-11-21", Text: "Wechselgeld", AmountCents: 500}},
		Source{Kind: SourceManual}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	both := slices.Sorted(slices.Values([]string{f.bank, f.cash}))
	for _, tc := range []struct {
		id   string
		want []string
	}{{in.ID, []string{f.bank}}, {pair[0].ID, both}, {pair[1].ID, both}} {
		got, err := f.s.EntryAccounts(ctx, tc.id)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v %v", tc.id, got, err)
		}
	}
	if _, err := f.s.EntryAccounts(ctx, NewUUID()); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
