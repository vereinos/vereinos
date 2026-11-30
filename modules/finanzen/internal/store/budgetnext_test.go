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
	"testing/fstest"
	"time"
)

// budgetTriggers are the triggers of 0014, which 0015 creates anew.
var budgetTriggers = []string{"budgets_insert", "budgets_immutable", "budgets_adopt_empty", "budgets_retained",
	"budget_lines_insert", "budget_lines_update", "budget_lines_retained"}

// rowsOf is every row of q, each as its columns joined by "|".
func rowsOf(t *testing.T, f fixture, q string) []string {
	t.Helper()
	var out []string
	err := each(context.Background(), f.s.db, `SELECT `+q, func(r *sql.Rows) error {
		var s string
		if err := r.Scan(&s); err != nil {
			return err
		}
		out = append(out, s)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestMigrateToBudgetNextYear: a database at 0014 with an adopted
// version, a draft and their lines migrates to 0015 with every row as it
// was, the same lines_sha256, the audit log untouched, no foreign key
// left from budgets to fiscal_years, the old triggers word for word and
// working, budgets_year and the indexes (AK 1, 2).
func TestMigrateToBudgetNextYear(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "finanzen.db")
	old := fstest.MapFS{}
	names, _ := fs.Glob(migrationFiles, "migrations/00*.sql")
	for _, name := range names {
		if name >= "migrations/0015" {
			continue
		}
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: body}
	}
	s14, err := openFS(ctx, path, Options{Now: func() time.Time { return today }}, old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s14.OpenYear(ctx, 2026, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	f := fixture{s: s14}
	f.in, f.out, f.both, f.cc = seedCatalog(t, s14)
	adopted := f.adoptedBudget(t, 2026, "2026-03-01")
	draft, err := s14.CreateBudget(ctx, 2026, "sub-draft", "")
	if err != nil {
		t.Fatal(err)
	}
	draft, err = s14.SetBudgetLines(ctx, draft.ID, []BudgetLineInput{{CategoryID: f.both, Area: "VV", Direction: DirOut, AmountCents: 777}}, draft.LinesSHA256, "sub-draft")
	if err != nil {
		t.Fatal(err)
	}
	const (
		budgetRows = `id || '|' || year || '|' || version || '|' || state || '|' || coalesce(adopted_on, '-') || '|' || coalesce(adopted_body, '-') || '|' ||
			coalesce(adopted_ref, '-') || '|' || coalesce(created_by_sub, '-') || '|' || coalesce(adopted_by_sub, '-') || '|' || created_at || '|' ||
			coalesce(adopted_at, '-') || '|' || retain_until FROM budgets ORDER BY id`
		lineRows    = `budget_id || '|' || category_id || '|' || area || '|' || direction || '|' || amount_cents FROM budget_lines ORDER BY 1`
		auditRows   = `id || '|' || at || '|' || coalesce(sub, '-') || '|' || action || '|' || object_id || '|' || detail FROM audit_log ORDER BY rowid`
		triggerRows = `name || ' ' || sql FROM sqlite_schema WHERE type = 'trigger' AND tbl_name IN ('budgets', 'budget_lines') ORDER BY name`
	)
	budgetsBefore, linesBefore, auditBefore, triggersBefore := rowsOf(t, f, budgetRows), rowsOf(t, f, lineRows), rowsOf(t, f, auditRows), rowsOf(t, f, triggerRows)
	if len(budgetsBefore) != 2 || len(linesBefore) != 3 || len(auditBefore) == 0 || len(triggersBefore) != len(budgetTriggers) {
		t.Fatalf("before: %d budgets, %d lines, %d audit rows, %d triggers", len(budgetsBefore), len(linesBefore), len(auditBefore), len(triggersBefore))
	}
	s14.Close()

	f.s = open(t, path, Options{Now: func() time.Time { return today }})
	if n := f.count(t, `SELECT max(version) FROM schema_migrations`); n != latestVersion(t) || n < 15 {
		t.Fatalf("version %d", n)
	}
	for _, tc := range []struct {
		name   string
		q      string
		before []string
	}{
		{"budgets", budgetRows, budgetsBefore},
		{"lines", lineRows, linesBefore},
		{"audit", auditRows, auditBefore},
	} {
		if got := rowsOf(t, f, tc.q); !slices.Equal(got, tc.before) {
			t.Errorf("%s changed:\n%v\n%v", tc.name, tc.before, got)
		}
	}
	triggersAfter := rowsOf(t, f, triggerRows)
	for _, before := range triggersBefore {
		if !slices.Contains(triggersAfter, before) {
			t.Errorf("trigger not word for word: %s", before)
		}
	}
	if !slices.ContainsFunc(triggersAfter, func(s string) bool { return strings.HasPrefix(s, "budgets_year ") }) || len(triggersAfter) != len(budgetTriggers)+1 {
		t.Errorf("triggers %d", len(triggersAfter))
	}
	if got := rowsOf(t, f, `name FROM sqlite_schema WHERE type = 'index' AND tbl_name IN ('budgets', 'budget_lines') AND sql IS NOT NULL ORDER BY name`); !slices.Equal(got,
		[]string{"budget_lines_category", "budgets_adopted_by_sub", "budgets_created_by_sub", "budgets_draft"}) {
		t.Errorf("indexes %v", got)
	}
	if got := rowsOf(t, f, `name FROM sqlite_schema WHERE name LIKE '%_new'`); len(got) != 0 {
		t.Errorf("left over %v", got)
	}
	if got := rowsOf(t, f, `"table" || '.' || "from" || '>' || "to" FROM pragma_foreign_key_list('budget_lines') ORDER BY 1`); !slices.Equal(got,
		[]string{"budgets.budget_id>id", "categories.category_id>id"}) {
		t.Errorf("budget_lines refers to %v", got)
	}
	if n := f.count(t, `SELECT count(*) FROM pragma_foreign_key_list('budgets')`); n != 0 {
		t.Errorf("budgets has %d foreign keys", n)
	}
	if n := f.count(t, `SELECT count(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Errorf("foreign_key_check: %d rows", n)
	}
	if n := f.count(t, `SELECT count(*) FROM pragma_table_list WHERE name IN ('budgets', 'budget_lines') AND strict = 1`); n != 2 {
		t.Errorf("strict tables %d", n)
	}
	for _, id := range []string{adopted.ID, draft.ID} {
		want := adopted
		if id == draft.ID {
			want = draft
		}
		if got, err := f.s.Budget(ctx, id); err != nil || got.LinesSHA256 != want.LinesSHA256 || got.State != want.State {
			t.Errorf("%s: %+v %v", id, got, err)
		}
	}

	a, d := "'"+adopted.ID+"'", "'"+draft.ID+"'"
	for _, tc := range []struct{ name, q string }{
		{"change adopted", `UPDATE budgets SET adopted_ref = 'TOP 5' WHERE id = ` + a},
		{"change adopted line", `UPDATE budget_lines SET amount_cents = 1 WHERE budget_id = ` + a},
		{"delete adopted line", `DELETE FROM budget_lines WHERE budget_id = ` + a},
		{"delete adopted", `DELETE FROM budgets WHERE id = ` + a},
		{"replace adopted", `INSERT OR REPLACE INTO budgets (id, year, version, state, created_at, retain_until) VALUES (` + a + `, 2026, 1, 'DRAFT', 'x', '2036-12-31')`},
		{"replace adopted line", `INSERT OR REPLACE INTO budget_lines VALUES (` + a + `, '` + f.in + `', 'IDEELL', 'IN', 1)`},
		{"second draft", `INSERT INTO budgets (id, year, version, state, created_at, retain_until) VALUES ('` + NewUUID() + `', 2026, 3, 'DRAFT', 'x', '2036-12-31')`},
		{"line without budget", `INSERT INTO budget_lines VALUES ('` + NewUUID() + `', '` + f.in + `', 'IDEELL', 'IN', 1)`},
		{"line against direction", `INSERT INTO budget_lines VALUES (` + d + `, '` + f.out + `', 'VV', 'IN', 100)`},
		{"year of no fiscal year", `INSERT INTO budgets (id, year, version, state, created_at, retain_until) VALUES ('` + NewUUID() + `', 2028, 1, 'DRAFT', 'x', '2038-12-31')`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := f.s.db.Exec(tc.q); err == nil {
				t.Errorf("%s passed", tc.name)
			}
		})
	}
	if _, err := f.s.db.Exec(`DELETE FROM budget_lines WHERE budget_id = ` + d); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.db.Exec(`UPDATE budgets SET state = 'ADOPTED', adopted_on = '2026-01-01', adopted_body = 'BOARD', adopted_at = 'x' WHERE id = ` + d); err == nil {
		t.Error("empty draft adopted")
	}
	if got := rowsOf(t, f, lineRows); len(got) != 2 {
		t.Errorf("lines %v", got)
	}
}

// TestBudgetYear: a fiscal year is opened, the year after the last one
// is not, every other year, and every year without a fiscal year, is
// ErrYearNotFound; the trigger budgets_year holds the same rule (AK 3).
func TestBudgetYear(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.s.OpenYear(ctx, 2025, "sub-setup"); !errors.Is(err, ErrYearNotNext) {
		t.Fatalf("2025: %v", err)
	}
	empty := fixture{s: open(t, filepath.Join(t.TempDir(), "empty.db"), Options{Now: func() time.Time { return today }})}
	for _, tc := range []struct {
		name   string
		f      fixture
		year   int
		opened bool
		want   error
	}{
		{"fiscal year", f, 2026, true, nil},
		{"next year", f, 2027, false, nil},
		{"two years ahead", f, 2028, false, ErrYearNotFound},
		{"year before", f, 2025, false, ErrYearNotFound},
		{"no fiscal year", empty, 2026, false, ErrYearNotFound},
		{"no fiscal year, next", empty, 2027, false, ErrYearNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opened, err := budgetYear(ctx, tc.f.s.db, tc.year)
			if opened != tc.opened || !errors.Is(err, tc.want) {
				t.Fatalf("%v %v", opened, err)
			}
			if _, err := tc.f.s.Budgets(ctx, tc.year); !errors.Is(err, tc.want) {
				t.Fatalf("Budgets: %v", err)
			}
			_, err = tc.f.s.db.Exec(`INSERT INTO budgets (id, year, version, state, created_at, retain_until) VALUES (?, ?, 1, 'DRAFT', 'x', '2040-12-31')`,
				NewUUID(), tc.year)
			if refused := err != nil && strings.Contains(err.Error(), "a budget belongs to a fiscal year or the next one"); refused != (tc.want != nil) {
				t.Fatalf("insert: %v", err)
			}
		})
	}
}

// TestBudgetNextYear: the budget of 2027, before 2027 is opened, takes
// lines, a decision from 2026-01-01 on, a supplementary version and a
// discarded draft, and copies the current version of 2026; opening 2027
// changes none of it and moves the next year to 2028 (AK 4, 5, 7).
func TestBudgetNextYear(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	prev := f.adoptedBudget(t, 2026, "2026-02-01")
	if l, err := f.s.Budgets(ctx, 2026); err != nil || !l.Opened {
		t.Fatalf("2026: %+v %v", l, err)
	}
	if l, err := f.s.Budgets(ctx, 2027); err != nil || l.Opened || len(l.Budgets) != 0 || l.Current != nil {
		t.Fatalf("2027: %+v %v", l, err)
	}

	d, err := f.s.CreateBudget(ctx, 2027, "sub-kasse", "")
	if err != nil || d.Year != 2027 || d.Version != 1 || len(d.Lines) != 0 {
		t.Fatalf("%+v %v", d, err)
	}
	if err := f.s.DiscardBudget(ctx, d.ID, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	copied, err := f.s.CreateBudget(ctx, 2027, "sub-kasse", prev.ID)
	if err != nil || copied.Version != 1 || copied.LinesSHA256 != prev.LinesSHA256 {
		t.Fatalf("copy: %+v %v", copied, err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE object_id = ? AND detail = ?`, copied.ID, DetailCreatedFromPrevious); n != 1 {
		t.Fatalf("audit %d", n)
	}
	if _, err := f.s.CreateBudget(ctx, 2027, "sub-kasse", prev.ID); !errors.Is(err, ErrBudgetExists) {
		t.Fatalf("again: %v", err)
	}
	copied, err = f.s.SetBudgetLines(ctx, copied.ID, []BudgetLineInput{{CategoryID: f.in, Area: "IDEELL", Direction: DirIn, AmountCents: 90_000}}, copied.LinesSHA256, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.AdoptBudget(ctx, copied.ID, AdoptInput{AdoptedOn: "2025-12-31", AdoptedBody: BodyBoard, LinesSHA256: copied.LinesSHA256}, "sub-kasse"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("2025-12-31: %v", err)
	}
	v1, err := f.s.AdoptBudget(ctx, copied.ID, AdoptInput{AdoptedOn: "2026-01-01", AdoptedBody: BodyMembersMeeting, LinesSHA256: copied.LinesSHA256}, "sub-kasse")
	if err != nil || v1.State != BudgetAdopted {
		t.Fatalf("%+v %v", v1, err)
	}
	var retain string
	if err := f.s.db.QueryRow(`SELECT retain_until FROM budgets WHERE id = ?`, v1.ID).Scan(&retain); err != nil || retain != "2037-12-31" {
		t.Fatalf("%s %v", retain, err)
	}
	v2, err := f.s.CreateBudget(ctx, 2027, "sub-kasse", "")
	if err != nil || v2.Version != 2 || v2.LinesSHA256 != v1.LinesSHA256 {
		t.Fatalf("supplementary: %+v %v", v2, err)
	}
	if err := f.s.DiscardBudget(ctx, v2.ID, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CreateBudget(ctx, 2028, "sub-kasse", ""); !errors.Is(err, ErrYearNotFound) {
		t.Fatalf("2028: %v", err)
	}
	if _, err := f.s.Overview(ctx, 2027); !errors.Is(err, ErrYearNotFound) {
		t.Fatalf("overview: %v", err)
	}

	if _, err := f.s.OpenYear(ctx, 2027, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	l, err := f.s.Budgets(ctx, 2027)
	if err != nil || !l.Opened || len(l.Budgets) != 1 || l.Current == nil || *l.Current != v1.ID {
		t.Fatalf("after opening: %+v %v", l, err)
	}
	if got, err := f.s.Budget(ctx, v1.ID); err != nil || got.Version != 1 || got.State != BudgetAdopted || *got.AdoptedOn != "2026-01-01" ||
		*got.AdoptedBody != BodyMembersMeeting || got.LinesSHA256 != v1.LinesSHA256 || got.AdoptedAt == nil || *got.AdoptedAt != *v1.AdoptedAt {
		t.Fatalf("%+v %v", got, err)
	}
	if d, err := f.s.CreateBudget(ctx, 2028, "sub-kasse", v1.ID); err != nil || d.Year != 2028 || d.LinesSHA256 != v1.LinesSHA256 {
		t.Fatalf("2028: %+v %v", d, err)
	}
	if _, err := f.s.CreateBudget(ctx, 2029, "sub-kasse", ""); !errors.Is(err, ErrYearNotFound) {
		t.Fatalf("2029: %v", err)
	}
}
