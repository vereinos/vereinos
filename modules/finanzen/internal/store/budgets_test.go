package store

import (
	"context"
	"errors"
	"math"
	"strings"
	"sync"
	"testing"
	"time"
)

// adoptedBudget opens a budget of year with one income and one expense
// line, adopts it on adoptedOn and returns it.
func (f fixture) adoptedBudget(t *testing.T, year int, adoptedOn string) BudgetDetail {
	t.Helper()
	ctx := context.Background()
	d, err := f.s.CreateBudget(ctx, year, "sub-kasse", "")
	if err != nil {
		t.Fatal(err)
	}
	d, err = f.s.SetBudgetLines(ctx, d.ID, []BudgetLineInput{
		{CategoryID: f.in, Area: "IDEELL", Direction: DirIn, AmountCents: 50_000},
		{CategoryID: f.out, Area: "IDEELL", Direction: DirOut, AmountCents: 20_000},
	}, d.LinesSHA256, "sub-kasse")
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
// retain_until, a second draft of a year, a budget inserted as adopted,
// adopting a draft without lines and lines against the direction of
// their category; a draft may lose created_by_sub and go with its lines
// (AK 1).
func TestBudgetTriggers(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	adopted := f.adoptedBudget(t, 2026, "2026-03-01")
	draft, err := f.s.CreateBudget(ctx, 2026, "sub-kasse", "")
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
		{"replace draft by id", `INSERT OR REPLACE INTO budgets (id, year, version, state, created_at, retain_until) VALUES (` + d + `, 2026, 2, 'DRAFT', 'x', '2030-12-31')`},
		{"update or replace draft onto adopted", `UPDATE OR REPLACE budgets SET version = 1 WHERE id = ` + d},
		{"move line onto adopted", `UPDATE OR REPLACE budget_lines SET budget_id = ` + a + ` WHERE budget_id = ` + d},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := f.s.db.Exec(tc.q); err == nil {
				t.Errorf("%s passed", tc.name)
			}
		})
	}
	got, err := f.s.Budget(ctx, adopted.ID)
	if err != nil || got.LinesSHA256 != adopted.LinesSHA256 || got.State != BudgetAdopted || got.AdoptedRef != nil ||
		got.AdoptedOn == nil || *got.AdoptedOn != "2026-03-01" {
		t.Fatalf("%+v %v", got, err)
	}
	var n int
	if err := f.s.db.QueryRow(`SELECT count(*) FROM budgets`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("budgets %d %v", n, err)
	}
	adoptEmpty := `UPDATE budgets SET state = 'ADOPTED', adopted_on = '2026-01-01', adopted_body = 'BOARD', adopted_at = 'x' WHERE id = ` + d
	for _, q := range []string{
		`UPDATE budgets SET created_by_sub = NULL WHERE id = ` + d,
		`INSERT INTO budget_lines VALUES (` + d + `, '` + f.both + `', 'VV', 'OUT', 100)`,
		`INSERT OR REPLACE INTO budget_lines VALUES (` + d + `, '` + f.both + `', 'VV', 'OUT', 200)`,
		`UPDATE budget_lines SET amount_cents = 7 WHERE budget_id = ` + d,
		`DELETE FROM budget_lines WHERE budget_id = ` + d,
		adoptEmpty,
		`DELETE FROM budgets WHERE id = ` + d,
	} {
		_, err := f.s.db.Exec(q)
		switch {
		case q == adoptEmpty && err == nil:
			t.Fatal("empty draft adopted")
		case q != adoptEmpty && err != nil:
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// TestBudgetReplace: INSERT OR REPLACE, UPSERT and ON CONFLICT DO NOTHING
// fail and do not turn an adopted budget, the only version of its year,
// back into a draft or change its lines; a supplementary version still
// opens afterwards.
func TestBudgetReplace(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	adopted := f.adoptedBudget(t, 2026, "2026-03-01")
	a := "'" + adopted.ID + "'"
	const budgetsInsert, linesInsert = "a budget starts as a new draft", "budget lines only on a draft"
	for _, tc := range []struct {
		name, q string
		// refusal is the message of the trigger, if the case must hit one.
		refusal string
	}{
		{"replace by id", `INSERT OR REPLACE INTO budgets (id, year, version, state, created_at, retain_until) VALUES (` + a + `, 2026, 1, 'DRAFT', 'x', '2036-12-31')`, ""},
		{"replace by version", `REPLACE INTO budgets (id, year, version, state, created_at, retain_until) VALUES ('` + NewUUID() + `', 2026, 1, 'DRAFT', 'x', '2036-12-31')`, ""},
		{"upsert", `INSERT INTO budgets (id, year, version, state, created_at, retain_until) VALUES (` + a + `, 2026, 1, 'DRAFT', 'x', '2036-12-31')
			ON CONFLICT (id) DO UPDATE SET state = 'DRAFT', adopted_on = NULL, adopted_body = NULL, adopted_ref = NULL, adopted_by_sub = NULL, adopted_at = NULL`, ""},
		{"replace line", `INSERT OR REPLACE INTO budget_lines VALUES (` + a + `, '` + f.in + `', 'IDEELL', 'IN', 1)`, ""},
		{"upsert line", `INSERT INTO budget_lines VALUES (` + a + `, '` + f.in + `', 'IDEELL', 'IN', 1)
			ON CONFLICT DO UPDATE SET amount_cents = 1`, ""},
		{"do nothing by id", `INSERT INTO budgets (id, year, version, state, created_at, retain_until) VALUES (` + a + `, 2026, 1, 'DRAFT', 'x', '2036-12-31')
			ON CONFLICT DO NOTHING`, budgetsInsert},
		{"do nothing by version", `INSERT INTO budgets (id, year, version, state, created_at, retain_until) VALUES ('` + NewUUID() + `', 2026, 1, 'DRAFT', 'x', '2036-12-31')
			ON CONFLICT DO NOTHING`, budgetsInsert},
		{"do nothing line", `INSERT INTO budget_lines VALUES (` + a + `, '` + f.in + `', 'IDEELL', 'IN', 1) ON CONFLICT DO NOTHING`, linesInsert},
		{"do nothing new line", `INSERT INTO budget_lines VALUES (` + a + `, '` + f.both + `', 'VV', 'IN', 1) ON CONFLICT DO NOTHING`, linesInsert},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.s.db.Exec(tc.q)
			if err == nil || !strings.Contains(err.Error(), tc.refusal) {
				t.Errorf("%s: %v", tc.name, err)
			}
		})
	}
	got, err := f.s.Budget(ctx, adopted.ID)
	if err != nil || got.State != BudgetAdopted || got.LinesSHA256 != adopted.LinesSHA256 || got.AdoptedOn == nil || *got.AdoptedOn != "2026-03-01" {
		t.Fatalf("%+v %v", got, err)
	}
	if d, err := f.s.CreateBudget(ctx, 2026, "sub-kasse", ""); err != nil || d.Version != 2 || d.LinesSHA256 != adopted.LinesSHA256 {
		t.Fatalf("%+v %v", d, err)
	}
}

// parallel runs fn n times at once and returns the errors.
func parallel(n int, fn func() error) []error {
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = fn()
		}()
	}
	wg.Wait()
	return errs
}

// TestBudgetParallel: of several drafts opened at once for one year
// exactly one is created, the others get ErrBudgetDraftExists; of
// several adoptions of one draft at once exactly one passes, the others
// get ErrBudgetAdopted (run with -race).
func TestBudgetParallel(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	const n = 8
	var ids sync.Map
	created := 0
	for _, err := range parallel(n, func() error {
		d, err := f.s.CreateBudget(ctx, 2026, "sub-kasse", "")
		if err == nil {
			ids.Store(d.ID, true)
		}
		return err
	}) {
		switch {
		case err == nil:
			created++
		case !errors.Is(err, ErrBudgetDraftExists):
			t.Fatal(err)
		}
	}
	list, err := f.s.Budgets(ctx, 2026)
	if created != 1 || err != nil || len(list.Budgets) != 1 {
		t.Fatalf("created %d, %+v %v", created, list, err)
	}
	draft := list.Budgets[0]
	if _, ok := ids.Load(draft.ID); !ok || draft.Version != 1 {
		t.Fatalf("%+v", draft)
	}
	d, err := f.s.SetBudgetLines(ctx, draft.ID, []BudgetLineInput{{CategoryID: f.in, Area: "IDEELL", Direction: DirIn, AmountCents: 100}}, emptyLinesSHA256, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	adopted := 0
	for _, err := range parallel(n, func() error {
		_, err := f.s.AdoptBudget(ctx, d.ID, AdoptInput{AdoptedOn: "2026-03-01", AdoptedBody: BodyBoard, LinesSHA256: d.LinesSHA256}, "sub-kasse")
		return err
	}) {
		switch {
		case err == nil:
			adopted++
		case !errors.Is(err, ErrBudgetAdopted):
			t.Fatal(err)
		}
	}
	var events int
	if err := f.s.db.QueryRow(`SELECT count(*) FROM audit_log WHERE object_id = ? AND detail = ?`, d.ID, DetailAdopted).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if got, err := f.s.Budget(ctx, d.ID); adopted != 1 || events != 1 || err != nil || got.State != BudgetAdopted {
		t.Fatalf("adopted %d, events %d, %+v %v", adopted, events, got, err)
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
	// Back to 0013: the tables of later migrations go too.
	for _, q := range append(undoApprovals, `DROP TABLE reserve_moves`, `DROP TABLE reserves`, `DROP TABLE budget_lines`, `DROP TABLE budgets`,
		`DELETE FROM schema_migrations WHERE version >= 14`) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s := open(t, path, Options{Now: func() time.Time { return today }})
	if n := (fixture{s: s}).count(t, `SELECT max(version) FROM schema_migrations`); n != latestVersion(t) || n < 15 {
		t.Fatalf("version %d", n)
	}
	f.s = s
	f.adoptedBudget(t, 2026, "2026-01-15")
	if res, err := s.VerifyChain(ctx, 2026); err != nil || res.State != ChainComplete || res.Count != 1 {
		t.Fatalf("%+v %v", res, err)
	}
}

// TestPurgeBudgets: the purge run deletes every version of a year with
// its lines on the day after retain_until (December 31st of the year +
// retention.RecordYears), not on that day (AK 10); the budget of the next
// year, not opened, keeps its own retain_until.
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
	if _, err := f.s.CreateBudget(ctx, 2015, "sub-kasse", ""); err != nil {
		t.Fatal(err)
	}
	next := f.adoptedBudget(t, 2016, "2015-05-21")
	if err := f.s.db.QueryRow(`SELECT retain_until FROM budgets WHERE id = ?`, next.ID).Scan(&retain); err != nil || retain != "2026-12-31" {
		t.Fatalf("next year: %s %v", retain, err)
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
	if n := f.count(t, `SELECT count(*) FROM budgets WHERE year = 2015`); n != 0 {
		t.Fatalf("%d budgets of 2015 left", n)
	}
	if n := f.count(t, `SELECT count(*) FROM budgets WHERE id = ?`, next.ID) + f.count(t, `SELECT count(*) FROM budget_lines`); n != 3 {
		t.Fatalf("next year: %d rows", n)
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

// TestBudgetCopyFromPrevious: version 1 of 2027 as a copy of version 2,
// the current one, of 2026 has exactly its lines, an inactive category
// too, and adopts; the source stays as it was; every refusal leaves no
// budget behind (F5-iv, AK 1–3).
func TestBudgetCopyFromPrevious(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.s.OpenYear(ctx, 2027, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	v1 := f.adoptedBudget(t, 2026, "2026-01-10")
	v2, err := f.s.CreateBudget(ctx, 2026, "sub-kasse", "")
	if err != nil {
		t.Fatal(err)
	}
	v2, err = f.s.SetBudgetLines(ctx, v2.ID, []BudgetLineInput{
		{CategoryID: f.in, Area: "IDEELL", Direction: DirIn, AmountCents: 60_000},
		{CategoryID: f.out, Area: "IDEELL", Direction: DirOut, AmountCents: 20_000},
		{CategoryID: f.both, Area: "WGB", Direction: DirOut, AmountCents: 1_234},
	}, v2.LinesSHA256, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	v2, err = f.s.AdoptBudget(ctx, v2.ID, AdoptInput{AdoptedOn: "2026-06-01", AdoptedBody: BodyBoard, LinesSHA256: v2.LinesSHA256}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.PatchCategory(ctx, f.both, CategoryPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	budgets := func() int { return f.count(t, `SELECT count(*) FROM budgets`) }
	before := budgets()

	for _, tc := range []struct {
		name string
		year int
		from string
		want error
	}{
		{"no longer current", 2027, v1.ID, ErrBudgetChanged},
		{"unknown", 2027, NewUUID(), ErrBudgetChanged},
		{"of the same year", 2026, v2.ID, ErrBudgetExists},
		{"no UUID", 2027, "kaputt", ErrInvalid},
		{"upper case", 2027, strings.ToUpper(v2.ID), ErrInvalid},
		{"no fiscal year", 2029, v2.ID, ErrYearNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := f.s.CreateBudget(ctx, tc.year, "sub-kasse", tc.from); !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
		})
	}
	if n := budgets(); n != before {
		t.Fatalf("refusals left %d budgets", n-before)
	}
	// The current version of 2026 is no source for 2028: only the year
	// right before counts. OpenYear refuses 2028 while today is in 2026.
	if _, err := f.s.db.Exec(`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2028, 'OPEN', '2026-11-30T00:00:00.000000Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CreateBudget(ctx, 2028, "sub-kasse", v2.ID); !errors.Is(err, ErrBudgetChanged) {
		t.Fatalf("other year: %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM budgets WHERE year = 2028`); n != 0 {
		t.Fatalf("%d budgets of 2028", n)
	}

	copied, err := f.s.CreateBudget(ctx, 2027, "sub-copy", v2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if copied.Year != 2027 || copied.Version != 1 || copied.State != BudgetDraft || copied.LinesSHA256 != v2.LinesSHA256 || len(copied.Lines) != 3 ||
		copied.InCents != v2.InCents || copied.OutCents != v2.OutCents || copied.AdoptedOn != nil || copied.AdoptedRef != nil {
		t.Fatalf("%+v", copied)
	}
	var sub, retain string
	if err := f.s.db.QueryRow(`SELECT created_by_sub, retain_until FROM budgets WHERE id = ?`, copied.ID).Scan(&sub, &retain); err != nil ||
		sub != "sub-copy" || retain != "2037-12-31" {
		t.Fatalf("%s %s %v", sub, retain, err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = ? AND object_id = ? AND detail = ?`,
		AuditBudgetChanged, copied.ID, DetailCreatedFromPrevious); n != 1 {
		t.Fatalf("audit %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE object_id = ?`, v2.ID); n != 3 {
		t.Fatalf("the copy wrote to the source: %d audit rows", n)
	}
	if got, err := f.s.Budget(ctx, v2.ID); err != nil || got.LinesSHA256 != v2.LinesSHA256 || got.State != BudgetAdopted || *got.AdoptedOn != "2026-06-01" {
		t.Fatalf("source %+v %v", got, err)
	}

	// The year has a version now: draft and adopted.
	if _, err := f.s.CreateBudget(ctx, 2027, "sub-kasse", v2.ID); !errors.Is(err, ErrBudgetExists) {
		t.Fatalf("draft: %v", err)
	}
	adopted, err := f.s.AdoptBudget(ctx, copied.ID, AdoptInput{AdoptedOn: "2026-11-20", AdoptedBody: BodyMembersMeeting, LinesSHA256: copied.LinesSHA256}, "sub-kasse")
	if err != nil || adopted.State != BudgetAdopted {
		t.Fatalf("%+v %v", adopted, err)
	}
	if _, err := f.s.CreateBudget(ctx, 2027, "sub-kasse", v2.ID); !errors.Is(err, ErrBudgetExists) {
		t.Fatalf("adopted: %v", err)
	}
	// Without from a supplementary version copies the year itself, as before.
	if d, err := f.s.CreateBudget(ctx, 2027, "sub-kasse", ""); err != nil || d.Version != 2 || d.LinesSHA256 != copied.LinesSHA256 {
		t.Fatalf("%+v %v", d, err)
	}
}

// TestBudgetCopyDraftSource: a year before that is no fiscal year has no
// source; a draft of the year before is none, neither alone nor next to
// an adopted version (F5-iv, AK 2).
func TestBudgetCopyDraftSource(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.s.CreateBudget(ctx, 2026, "sub-kasse", NewUUID()); !errors.Is(err, ErrBudgetChanged) {
		t.Fatalf("2025 is no fiscal year: %v", err)
	}
	if _, err := f.s.OpenYear(ctx, 2027, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	draft, err := f.s.CreateBudget(ctx, 2026, "sub-kasse", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CreateBudget(ctx, 2027, "sub-kasse", draft.ID); !errors.Is(err, ErrBudgetChanged) {
		t.Fatalf("only a draft: %v", err)
	}
	if err := f.s.DiscardBudget(ctx, draft.ID, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	f.adoptedBudget(t, 2026, "2026-01-10")
	draft, err = f.s.CreateBudget(ctx, 2026, "sub-kasse", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CreateBudget(ctx, 2027, "sub-kasse", draft.ID); !errors.Is(err, ErrBudgetChanged) {
		t.Fatalf("a draft next to an adopted version: %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM budgets WHERE year = 2027`); n != 0 {
		t.Fatalf("%d budgets of 2027", n)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE detail = ?`, DetailCreatedFromPrevious); n != 0 {
		t.Fatalf("audit %d", n)
	}
}
