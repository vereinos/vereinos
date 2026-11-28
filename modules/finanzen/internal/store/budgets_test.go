package store

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

// adoptedBudget opens a budget of year with one income and one expense
// line, adopts it on adoptedOn and returns it.
func (f fixture) adoptedBudget(t *testing.T, year int, adoptedOn string) BudgetDetail {
	t.Helper()
	ctx := context.Background()
	d, err := f.s.CreateBudget(ctx, year, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	d, err = f.s.SetBudgetLines(ctx, d.ID, []BudgetLineInput{
		{CategoryID: f.in, Area: "IDEELL", Direction: DirIn, AmountCents: 50_000},
		{CategoryID: f.out, Area: "IDEELL", Direction: DirOut, AmountCents: 20_000},
	}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	d, err = f.s.AdoptBudget(ctx, d.ID, AdoptInput{AdoptedOn: adoptedOn, AdoptedBody: BodyMembersMeeting, LinesSHA256: d.LinesSHA256}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestBudgetTriggers: the database refuses every change of an adopted
// budget and of its lines, ADOPTED → DRAFT, a deletion before
// retain_until, a second draft of a year, a budget inserted as adopted
// and lines against the direction of their category; a draft may lose
// created_by_sub and go with its lines (AK 1).
func TestBudgetTriggers(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	adopted := f.adoptedBudget(t, 2026, "2026-03-01")
	draft, err := f.s.CreateBudget(ctx, 2026, "sub-kasse")
	if err != nil || draft.Version != 2 || len(draft.Lines) != 2 {
		t.Fatalf("%+v %v", draft, err)
	}
	a, d := "'"+adopted.ID+"'", "'"+draft.ID+"'"
	for _, tc := range []struct {
		name, q string
	}{
		{"change adopted", `UPDATE budgets SET adopted_ref = 'TOP 5' WHERE id = ` + a},
		{"touch adopted", `UPDATE budgets SET version = version WHERE id = ` + a},
		{"adopted to draft", `UPDATE budgets SET state = 'DRAFT', adopted_on = NULL, adopted_body = NULL, adopted_by_sub = NULL, adopted_at = NULL WHERE id = ` + a},
		{"clear sub of adopted", `UPDATE budgets SET created_by_sub = NULL WHERE id = ` + a},
		{"change adopted line", `UPDATE budget_lines SET amount_cents = 1 WHERE budget_id = ` + a},
		{"delete adopted line", `DELETE FROM budget_lines WHERE budget_id = ` + a},
		{"add adopted line", `INSERT INTO budget_lines VALUES (` + a + `, '` + f.both + `', 'VV', 'IN', 100)`},
		{"delete adopted", `DELETE FROM budgets WHERE id = ` + a},
		{"second draft", `INSERT INTO budgets (id, year, version, state, created_at, retain_until) VALUES ('` + NewUUID() + `', 2026, 3, 'DRAFT', 'x', '2036-12-31')`},
		{"insert adopted", `INSERT INTO budgets (id, year, version, state, adopted_on, adopted_body, created_at, adopted_at, retain_until)
			VALUES ('` + NewUUID() + `', 2026, 4, 'ADOPTED', '2026-01-01', 'BOARD', 'x', 'x', '2036-12-31')`},
		{"draft version", `UPDATE budgets SET version = 5 WHERE id = ` + d},
		{"draft retain_until", `UPDATE budgets SET retain_until = '2030-12-31' WHERE id = ` + d},
		{"draft other sub", `UPDATE budgets SET created_by_sub = 'sub-other' WHERE id = ` + d},
		{"adopt without day", `UPDATE budgets SET state = 'ADOPTED', adopted_body = 'BOARD', adopted_at = 'x' WHERE id = ` + d},
		{"line against direction", `INSERT INTO budget_lines VALUES (` + d + `, '` + f.out + `', 'VV', 'IN', 100)`},
		{"line of 0", `INSERT INTO budget_lines VALUES (` + d + `, '` + f.both + `', 'VV', 'IN', 0)`},
		{"line BOTH", `INSERT INTO budget_lines VALUES (` + d + `, '` + f.both + `', 'VV', 'BOTH', 100)`},
		{"version 21", `UPDATE budgets SET version = 21 WHERE id = ` + d},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := f.s.db.Exec(tc.q); err == nil {
				t.Errorf("%s passed", tc.name)
			}
		})
	}
	got, err := f.s.Budget(ctx, adopted.ID)
	if err != nil || got.LinesSHA256 != adopted.LinesSHA256 || got.State != BudgetAdopted || got.AdoptedRef != nil {
		t.Fatalf("%+v %v", got, err)
	}
	for _, q := range []string{
		`UPDATE budgets SET created_by_sub = NULL WHERE id = ` + d,
		`INSERT INTO budget_lines VALUES (` + d + `, '` + f.both + `', 'VV', 'OUT', 100)`,
		`UPDATE budget_lines SET amount_cents = 7 WHERE budget_id = ` + d,
		`DELETE FROM budget_lines WHERE budget_id = ` + d,
		`DELETE FROM budgets WHERE id = ` + d,
	} {
		if _, err := f.s.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// TestMigrateToBudgets: a database at 0013 with entries migrates to 0014
// and takes a budget (AK 1).
func TestMigrateToBudgets(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.book(t, f.income(f.bank, "2026-11-20", 100))
	var path string
	if err := f.s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path); err != nil {
		t.Fatal(err)
	}
	f.s.Close()
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`DROP TABLE budget_lines`, `DROP TABLE budgets`, `DELETE FROM schema_migrations WHERE version = 14`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s := open(t, path, Options{Now: func() time.Time { return today }})
	if v := latestVersion(t); v != 14 {
		t.Fatalf("latest migration %d", v)
	}
	f.s = s
	f.adoptedBudget(t, 2026, "2026-01-15")
	if res, err := s.VerifyChain(ctx, 2026); err != nil || res.State != ChainComplete || res.Count != 1 {
		t.Fatalf("%+v %v", res, err)
	}
}

// TestPurgeBudgets: the purge run deletes every version of a year with
// its lines on the day after retain_until (December 31st of the year +
// retention.RecordYears), not on that day (AK 10).
func TestPurgeBudgets(t *testing.T) {
	ctx := context.Background()
	f, c := clockFixture(t, noon("2015-06-01"), Options{})
	adopted := f.adoptedBudget(t, 2015, "2015-05-20")
	if adopted.Version != 1 {
		t.Fatalf("%+v", adopted)
	}
	var retain string
	if err := f.s.db.QueryRow(`SELECT retain_until FROM budgets WHERE id = ?`, adopted.ID).Scan(&retain); err != nil || retain != "2025-12-31" {
		t.Fatalf("%s %v", retain, err)
	}
	if _, err := f.s.CreateBudget(ctx, 2015, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	c.set(noon("2025-12-31"))
	if res, err := f.s.PurgeRecords(ctx); err != nil || res.Budgets != 0 || res.Years != 0 {
		t.Fatalf("on the last day: %+v %v", res, err)
	}
	c.set(noon("2026-01-01"))
	res, err := f.s.PurgeRecords(ctx)
	if err != nil || res.Budgets != 2 || res.BudgetLines != 4 || res.Years != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM budgets`) + f.count(t, `SELECT count(*) FROM budget_lines`); n != 0 {
		t.Fatalf("%d rows left", n)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'RECORDS_PURGED' AND object_id = '2015'`); n != 1 {
		t.Fatalf("audit %d", n)
	}
}

// TestBudgetSums: the sums of every area and both directions, and an
// overflow of int64 is ErrOverflow.
func TestBudgetSums(t *testing.T) {
	in, out, areas, err := budgetSums([]BudgetLine{
		{Area: "IDEELL", Direction: DirIn, AmountCents: 100}, {Area: "IDEELL", Direction: DirOut, AmountCents: 30},
		{Area: "WGB", Direction: DirIn, AmountCents: 5}, {Area: "VV", Direction: DirOut, AmountCents: 7},
	})
	want := []BudgetAreaSum{{"IDEELL", 100, 30}, {"VV", 0, 7}, {"ZB", 0, 0}, {"WGB", 5, 0}}
	if err != nil || in != 105 || out != 37 || len(areas) != 4 {
		t.Fatalf("%d %d %+v %v", in, out, areas, err)
	}
	for i := range want {
		if areas[i] != want[i] {
			t.Fatalf("%+v", areas)
		}
	}
	_, _, _, err = budgetSums([]BudgetLine{{Area: "VV", Direction: DirIn, AmountCents: math.MaxInt64}, {Area: "ZB", Direction: DirIn, AmountCents: 1}})
	if !errors.Is(err, ErrOverflow) {
		t.Fatalf("%v", err)
	}
}

// TestLinesDigest: the order of the lines does not matter, the amount
// does; no lines have a digest too.
func TestLinesDigest(t *testing.T) {
	a := BudgetLine{CategoryID: "a", Area: "VV", Direction: DirIn, AmountCents: 1, NameDe: "x"}
	b := BudgetLine{CategoryID: "b", Area: "IDEELL", Direction: DirOut, AmountCents: 2}
	if linesDigest([]BudgetLine{a, b}) != linesDigest([]BudgetLine{b, a}) {
		t.Fatal("order matters")
	}
	b2 := b
	b2.AmountCents = 3
	if linesDigest([]BudgetLine{a, b}) == linesDigest([]BudgetLine{a, b2}) || len(linesDigest(nil)) != 64 {
		t.Fatal("digest")
	}
	a2 := a
	a2.NameDe = "y"
	if linesDigest([]BudgetLine{a}) != linesDigest([]BudgetLine{a2}) {
		t.Fatal("names are not hashed")
	}
}
