package store

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"vereinos.org/vereinos/modules/beitraege/internal/store/storetest"
)

func day(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

// clockStore opens a store whose clock is *now.
func clockStore(t *testing.T, now *time.Time) *Store {
	t.Helper()
	s, err := Open(context.Background(), storetest.Migrated(t, filepath.Join(t.TempDir(), "beitraege.db")), Options{Now: func() time.Time { return *now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// seedCharge writes a charge of member for period, revision 1, created at
// at and due on due.
func seedCharge(t *testing.T, s *Store, member, period, due string, amount int64, at time.Time) Charge {
	t.Helper()
	sub := "sub-kasse"
	c := Charge{Member: member, FeeTypeID: "fee-a", DepartmentID: "dep-1", Period: period, Revision: 1, DueOn: due,
		BaseCents: amount, AmountCents: amount, CreatedBySub: &sub}
	if err := s.insertCharge(context.Background(), s.db, &c, at); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRetainUntil(t *testing.T) {
	for _, tc := range []struct {
		name  string
		dates []time.Time
		want  string
	}{
		{"charge created before it is due", []time.Time{day("2026-12-30"), day("2027-01-15")}, "2035-12-31"},
		{"charge due before it is created", []time.Time{day("2027-03-01"), day("2027-01-31")}, "2035-12-31"},
		{"payment paid in the next year", []time.Time{day("2030-12-31"), day("2031-01-02")}, "2039-12-31"},
		{"payment on the last day", []time.Time{time.Date(2031, 12, 31, 23, 59, 0, 0, time.UTC), day("2031-12-01")}, "2039-12-31"},
		{"one date", []time.Time{day("2027-01-01")}, "2035-12-31"},
		{"last four-digit year", []time.Time{day("9991-06-01")}, "9999-12-31"},
		{"never five digits", []time.Time{day("9992-01-01"), day("9999-12-31")}, "9999-12-31"},
	} {
		if got := RetainUntil(tc.dates...); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
	if RetainYears != 8 {
		t.Errorf("RetainYears %d: the table above and the docs (Prüfpunkt R6) assume 8", RetainYears)
	}
}

// TestDateBounds: due_on and paid_on stay in a plausible range, so a
// typo cannot move retain_until by centuries.
func TestDateBounds(t *testing.T) {
	today := day("2026-11-23")
	for _, tc := range []struct {
		paidOn string
		ok     bool
	}{
		{"2000-01-01", true},
		{"1999-12-31", false},
		{"2026-11-23", true},
		{"2027-11-23", true},
		{"2027-11-24", false},
		{"2207-01-15", false},
		{"9999-12-31", false},
		{"2027-02-30", false},
	} {
		if got := validPaidOn(tc.paidOn, today); got != tc.ok {
			t.Errorf("paid_on %s: %v", tc.paidOn, got)
		}
	}
	for _, tc := range []struct {
		period, dueOn string
		ok            bool
	}{
		{"2027", "2029-12-31", true},
		{"2027", "2030-01-01", false},
		{"2027-Q1", "2029-03-31", true},
		{"2027-Q1", "2029-04-01", false},
		{"2027-02", "2029-02-28", true},
		{"2027-02", "2029-03-01", false},
		{"2027", "2000-01-01", true},
		{"2027", "1999-12-31", false},
		{"2027", "2207-01-15", false},
	} {
		p, err := ParsePeriod(tc.period)
		if err != nil {
			t.Fatal(err)
		}
		if got := validDueOn(tc.dueOn, p); got != tc.ok {
			t.Errorf("%s due_on %s: %v", tc.period, tc.dueOn, got)
		}
	}
	for _, tc := range []struct {
		period string
		ok     bool
	}{
		{"2000", true},
		{"2000-01", true},
		{"1999", false},
		{"1999-12", false},
		{"2026-Q4", true},
		{"2028", true},
		{"2028-12", true},
		{"2029", false},
		{"2029-H1", false},
		{"2207", false},
		{"9999", false},
	} {
		p, err := ParsePeriod(tc.period)
		if err != nil {
			t.Fatal(err)
		}
		if got := validRunPeriod(p, today); got != tc.ok {
			t.Errorf("run period %s: %v", tc.period, got)
		}
	}
}

// TestToday: today and the day of an offset count in the time zone of
// the club, not in UTC.
func TestToday(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC) // 2027-01-01 00:30 in Berlin
	s := clockStore(t, &now)
	if got := s.today().Format(time.DateOnly); got != "2027-01-01" {
		t.Fatalf("today %s", got)
	}
	if _, err := s.CreatePayment(ctx, Payment{ChargeID: "x", AmountCents: 1, PaidOn: "2028-01-01", Method: "CASH"}, "sub-kasse"); !errors.Is(err, ErrUnknownCharge) {
		t.Fatalf("a year after today in Berlin: %v", err)
	}
	from := seedCharge(t, s, anna, "2026", "2026-01-31", 100, now)
	to := seedCharge(t, s, anna, "2027", "2027-01-31", 100, now)
	if _, err := s.CreatePayment(ctx, Payment{ChargeID: from.ID, AmountCents: 200, PaidOn: "2026-12-31", Method: "TRANSFER"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	pair, err := s.Offset(ctx, from.ID, to.ID, 100, "sub-kasse")
	if err != nil || len(pair) != 2 || pair[0].PaidOn != "2027-01-01" || pair[1].PaidOn != "2027-01-01" {
		t.Fatalf("offset %+v %v", pair, err)
	}
	if _, err := s.Refund(ctx, from.ID, 1, "2028-01-02", "sub-kasse"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("refund after a year: %v", err)
	}
	if _, err := s.PreviewCharges(ctx, "2029", Snapshot{}); err != nil {
		t.Fatalf("run two years after today in Berlin: %v", err)
	}
	if _, err := s.PreviewCharges(ctx, "2030", Snapshot{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("run three years ahead: %v", err)
	}
}

// TestRetainUntilOnlyHere: retain_until is written only by the two insert
// functions, both of which call RetainUntil, and never updated.
func TestRetainUntilOnlyHere(t *testing.T) {
	insert := regexp.MustCompile(`(?i)\binsert\s+into\s+(charges|payments)\b`)
	update := regexp.MustCompile(`(?is)\bupdate\s+(charges|payments)\b.*\bretain_until\b`)
	inserts := map[string][]string{}
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			callsRetain := false
			var tables []string
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CallExpr:
					if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "RetainUntil" {
						callsRetain = true
					}
				case *ast.BasicLit:
					if n.Kind != token.STRING {
						return true
					}
					v, err := strconv.Unquote(n.Value)
					if err != nil {
						return true
					}
					if m := insert.FindStringSubmatch(v); m != nil {
						tables = append(tables, strings.ToLower(m[1]))
					}
					if update.MatchString(v) {
						t.Errorf("%s: %s updates retain_until", path, fn.Name.Name)
					}
				}
				return true
			})
			for _, table := range tables {
				inserts[table] = append(inserts[table], fn.Name.Name)
				if !callsRetain {
					t.Errorf("%s: %s inserts into %s without RetainUntil", path, fn.Name.Name, table)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(inserts); got != "map[charges:[insertCharge] payments:[insertPayment]]" {
		t.Errorf("inserts %s", got)
	}
}

// TestMigration0002 runs 0002 on a database of B1a: its rows stay, the
// new tables are STRICT, a second start changes nothing.
func TestMigration0002(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "beitraege.db")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	b1a, err := fs.ReadFile(migrationFiles, "migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, fstest.MapFS{"migrations/0001_init.sql": {Data: b1a}}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO fee_rates (id, fee_type_id, valid_from, amount_cents, period_kind, due_offset_days) VALUES ('r1', 'fee-a', '2027-01-01', 12000, 'YEAR', 30)`,
		`INSERT INTO payers (member, payer_member, method, updated_by_sub) VALUES ('` + anna + `', NULL, 'DEBIT', 'sub-kasse')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s, err := Open(ctx, path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	first := schema(t, s)
	rates, err := s.FeeRates(ctx)
	if err != nil || len(rates) != 1 || rates[0].AmountCents != 12000 {
		t.Fatalf("rates %+v %v", rates, err)
	}
	if payers, err := s.Payers(ctx, ""); err != nil || len(payers) != 1 {
		t.Fatalf("payers %+v %v", payers, err)
	}
	for _, table := range []string{"charges", "payments", "member_holds"} {
		var strict bool
		if err := s.db.QueryRow(`SELECT strict FROM pragma_table_list WHERE name = ?`, table).Scan(&strict); err != nil || !strict {
			t.Errorf("%s: strict %v %v", table, strict, err)
		}
	}
	s.Close()
	s, err = Open(ctx, path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if second := schema(t, s); second != first {
		t.Fatalf("second start changed the schema:\n%s\n---\n%s", first, second)
	}
	if !strings.Contains(first, "0002_charges.sql") {
		t.Fatalf("0002 not recorded:\n%s", first)
	}
}

// TestImmutable: no column of charges or payments can change, except
// created_by_sub to NULL; rows go only after retain_until.
func TestImmutable(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	s := clockStore(t, &now)
	c := seedCharge(t, s, anna, "2027", "2027-01-31", 12000, now)
	p, err := s.CreatePayment(ctx, Payment{ChargeID: c.ID, AmountCents: 100, PaidOn: "2027-02-01", Method: "CASH", Note: ptr("bar")}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CancelCharge(ctx, c.ID, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	for table, id := range map[string]string{"charges": c.ID, "payments": p.ID} {
		rows, err := s.db.Query(`SELECT name, type FROM pragma_table_info(?)`, table)
		if err != nil {
			t.Fatal(err)
		}
		cols := map[string]string{}
		for rows.Next() {
			var name, typ string
			if err := rows.Scan(&name, &typ); err != nil {
				t.Fatal(err)
			}
			cols[name] = typ
		}
		rows.Close()
		if len(cols) < 9 {
			t.Fatalf("%s: columns %v", table, cols)
		}
		for col, typ := range cols {
			value := "coalesce(" + col + ", '') || 'x'"
			if typ == "INTEGER" {
				value = "coalesce(" + col + ", 0) + 1"
			}
			_, err := s.db.Exec(`UPDATE `+table+` SET `+col+` = `+value+` WHERE id = ?`, id)
			if err == nil || !strings.Contains(err.Error(), "immutable") {
				t.Errorf("UPDATE %s.%s: %v", table, col, err)
			}
		}
		if _, err := s.db.Exec(`UPDATE `+table+` SET created_by_sub = NULL, retain_until = '2000-12-31' WHERE id = ?`, id); err == nil {
			t.Errorf("%s: created_by_sub with retain_until changed", table)
		}
		if _, err := s.db.Exec(`UPDATE `+table+` SET created_by_sub = NULL WHERE id = ?`, id); err != nil {
			t.Errorf("%s: created_by_sub to NULL: %v", table, err)
		}
		if _, err := s.db.Exec(`UPDATE `+table+` SET created_by_sub = 'sub-x' WHERE id = ?`, id); err == nil {
			t.Errorf("%s: created_by_sub set again", table)
		}
	}
	for _, q := range []string{`DELETE FROM payments WHERE id = ?`, `DELETE FROM charges WHERE cancels_charge_id = ?`} {
		arg := p.ID
		if strings.Contains(q, "charges") {
			arg = c.ID
		}
		if _, err := s.db.Exec(q, arg); err == nil || !strings.Contains(err.Error(), "retained") {
			t.Errorf("%s before retain_until: %v", q, err)
		}
	}
	// Written long ago, past retain_until: it can go.
	old := seedCharge(t, s, ben, "2007", "2007-01-31", 100, day("2007-01-01"))
	if old.RetainUntil != "2015-12-31" {
		t.Fatalf("retain_until %s", old.RetainUntil)
	}
	if _, err := s.db.Exec(`DELETE FROM charges WHERE id = ?`, old.ID); err != nil {
		t.Fatalf("DELETE after retain_until: %v", err)
	}
}

// TestPurgeCharges: a key goes only when every row of it has expired, by
// the clock of the store and that of the database.
func TestPurgeCharges(t *testing.T) {
	ctx := context.Background()
	now := day("2005-01-01")
	s := clockStore(t, &now)
	gone := seedCharge(t, s, cleo, "2005", "2005-01-31", 100, now)
	if _, err := s.CreatePayment(ctx, Payment{ChargeID: gone.ID, AmountCents: 100, PaidOn: "2005-02-01", Method: "CASH"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	now = day("2007-01-01")
	c := seedCharge(t, s, anna, "2007", "2007-01-31", 100, now)
	if _, err := s.CreatePayment(ctx, Payment{ChargeID: c.ID, AmountCents: 100, PaidOn: "2007-02-01", Method: "TRANSFER"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	now = day("2010-05-01")
	storno, err := s.CancelCharge(ctx, c.ID, "sub-kasse")
	if err != nil || storno.RetainUntil != "2018-12-31" {
		t.Fatalf("storno %+v %v", storno, err)
	}
	if e, err := s.EraseMember(ctx, anna); err != nil || !e.Held {
		t.Fatalf("hold %+v %v", e, err)
	}
	// Written today: the database keeps it, whatever the clock says.
	now = time.Now()
	seedCharge(t, s, dora, "2026", "2026-01-31", 100, now)

	for _, tc := range []struct {
		clock string
		want  Purged
	}{
		{"2012-01-01", Purged{}},
		{"2016-01-01", Purged{Keys: 1, Charges: 1, Payments: 1}},
		{"2017-06-01", Purged{}},
		{"2019-01-01", Purged{Keys: 1, Charges: 2, Payments: 1, Holds: 1}},
		{"2100-01-01", Purged{}},
	} {
		now = day(tc.clock)
		got, err := s.PurgeCharges(ctx)
		if err != nil || got != tc.want {
			t.Errorf("%s: %+v %v, want %+v", tc.clock, got, err, tc.want)
		}
	}
	left, err := s.Charges(ctx, ChargeFilter{})
	if err != nil || len(left) != 1 || left[0].Member != dora {
		t.Fatalf("left %+v %v", left, err)
	}
}

func TestPeriods(t *testing.T) {
	for _, tc := range []struct {
		in, start, end string
		months         int
	}{
		{"2027", "2027-01-01", "2027-12-31", 12},
		{"2027-H2", "2027-07-01", "2027-12-31", 6},
		{"2027-Q1", "2027-01-01", "2027-03-31", 3},
		{"2028-02", "2028-02-01", "2028-02-29", 1},
	} {
		p, err := ParsePeriod(tc.in)
		if err != nil || p.String() != tc.in || p.Start.Format(dateLayout) != tc.start || p.End().Format(dateLayout) != tc.end || p.Months() != tc.months {
			t.Errorf("%s: %+v %v", tc.in, p, err)
		}
	}
	for _, bad := range []string{"", "27", "2027-H3", "2027-Q0", "2027-Q5", "2027-00", "2027-13", "2027-1", "1899", "2027-03-01", " 2027"} {
		if _, err := ParsePeriod(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	year, _ := ParsePeriod("2027")
	half, _ := ParsePeriod("2027-H2")
	var got []string
	for _, kind := range periodKinds {
		for _, p := range year.Sub(kind) {
			got = append(got, p.String())
		}
	}
	if len(got) != 1+2+4+12 || got[0] != "2027" || got[2] != "2027-H2" || got[6] != "2027-Q4" || got[18] != "2027-12" {
		t.Fatalf("subperiods %v", got)
	}
	if len(half.Sub("YEAR")) != 0 || len(half.Sub("QUARTER")) != 2 || half.Sub("QUARTER")[0].String() != "2027-Q3" {
		t.Fatalf("half %v", half.Sub("QUARTER"))
	}
}

// TestComputePlan: amounts, due days and hints of a run.
func TestComputePlan(t *testing.T) {
	yearRate := FeeRate{ID: "r1", FeeTypeID: "fee-a", ValidFrom: "2026-01-01", AmountCents: 12000, PeriodKind: "YEAR", DueOffsetDays: 30}
	monthRate := FeeRate{ID: "r2", FeeTypeID: "fee-a", ValidFrom: "2026-01-01", AmountCents: 1000, PeriodKind: "MONTH", DueOffsetDays: 14}
	percent := Reduction{ID: "p", Name: "Schüler", Kind: "PERCENT", Value: 33, NeedsProof: true}
	fixed := Reduction{ID: "f", Name: "Ehrenamt", Kind: "FIXED", Value: 500}
	huge := Reduction{ID: "h", Name: "Ehrenmitglied", Kind: "FIXED", Value: 20000}
	type want struct {
		amounts []int64
		due     string
	}
	for _, tc := range []struct {
		name       string
		period     string
		rates      []FeeRate
		started    string
		ended      *string
		proration  string
		reduction  *Reduction
		redFrom    string
		proof      *string
		want       want
		hints      map[string]int
		wantPeriod string
	}{
		{name: "member all year", period: "2027", rates: []FeeRate{yearRate}, started: "2020-01-01", proration: "MONTHS", want: want{[]int64{12000}, "2027-01-31"}},
		{name: "FULL with entry", period: "2027", rates: []FeeRate{yearRate}, started: "2027-03-15", proration: "FULL", want: want{[]int64{12000}, "2027-03-15"}},
		{name: "MONTHS with entry", period: "2027", rates: []FeeRate{yearRate}, started: "2027-03-15", proration: "MONTHS", want: want{[]int64{10000}, "2027-03-15"}},
		{name: "MONTHS with entry on the first day", period: "2027", rates: []FeeRate{yearRate}, started: "2027-01-01", proration: "MONTHS", want: want{[]int64{12000}, "2027-01-31"}},
		{name: "NEXT with entry", period: "2027", rates: []FeeRate{yearRate}, started: "2027-03-15", proration: "NEXT", want: want{nil, ""}},
		{name: "NEXT with entry on the first day", period: "2027", rates: []FeeRate{yearRate}, started: "2027-01-01", proration: "NEXT", want: want{[]int64{12000}, "2027-01-31"}},
		{name: "leaving in the period counts in full", period: "2027", rates: []FeeRate{yearRate}, started: "2020-01-01", ended: ptr("2027-02-10"), proration: "MONTHS", want: want{[]int64{12000}, "2027-01-31"}},
		{name: "left before", period: "2027", rates: []FeeRate{yearRate}, started: "2020-01-01", ended: ptr("2026-12-31"), proration: "MONTHS", want: want{nil, ""}},
		{name: "entry after", period: "2027", rates: []FeeRate{yearRate}, started: "2028-01-01", proration: "MONTHS", want: want{nil, ""}},
		{name: "rounding of MONTHS", period: "2027", rates: []FeeRate{{FeeTypeID: "fee-a", ValidFrom: "2026-01-01", AmountCents: 1001, PeriodKind: "YEAR"}},
			started: "2027-07-20", proration: "MONTHS", want: want{[]int64{501}, "2027-07-20"}},
		{name: "rounding down of MONTHS", period: "2027", rates: []FeeRate{{FeeTypeID: "fee-a", ValidFrom: "2026-01-01", AmountCents: 1000, PeriodKind: "YEAR"}},
			started: "2027-12-01", proration: "MONTHS", want: want{[]int64{83}, "2027-12-01"}},
		{name: "PERCENT on the prorated amount", period: "2027", rates: []FeeRate{yearRate}, started: "2027-03-15", proration: "MONTHS",
			reduction: &percent, redFrom: "2027-01-01", proof: ptr("2027-01-10"), want: want{[]int64{6700}, "2027-03-15"}},
		{name: "PERCENT rounds the share half up", period: "2027", rates: []FeeRate{{FeeTypeID: "fee-a", ValidFrom: "2026-01-01", AmountCents: 1001, PeriodKind: "YEAR"}},
			started: "2020-01-01", proration: "MONTHS", reduction: &percent, redFrom: "2020-01-01", proof: ptr("2026-06-01"), want: want{[]int64{671}, "2027-01-01"}},
		{name: "FIXED", period: "2027", rates: []FeeRate{yearRate}, started: "2020-01-01", proration: "MONTHS", reduction: &fixed, redFrom: "2027-01-01", want: want{[]int64{11500}, "2027-01-31"}},
		{name: "FIXED below 0", period: "2027", rates: []FeeRate{yearRate}, started: "2020-01-01", proration: "MONTHS", reduction: &huge, redFrom: "2027-01-01", want: want{[]int64{0}, "2027-01-31"}},
		{name: "reduction from after the first day", period: "2027", rates: []FeeRate{yearRate}, started: "2027-03-15", proration: "MONTHS", reduction: &fixed, redFrom: "2027-04-01", want: want{[]int64{10000}, "2027-03-15"}},
		{name: "reduction at the entry", period: "2027", rates: []FeeRate{yearRate}, started: "2027-04-10", proration: "MONTHS", reduction: &fixed, redFrom: "2027-04-01", want: want{[]int64{8500}, "2027-04-10"}},
		{name: "rate change in the year: the rate at the start", period: "2027",
			rates:   []FeeRate{yearRate, {FeeTypeID: "fee-a", ValidFrom: "2027-07-01", AmountCents: 15000, PeriodKind: "YEAR", DueOffsetDays: 0}},
			started: "2020-01-01", proration: "MONTHS", want: want{[]int64{12000}, "2027-01-31"}},
		{name: "rate from the next year", period: "2027", rates: []FeeRate{{FeeTypeID: "fee-a", ValidFrom: "2028-01-01", AmountCents: 15000, PeriodKind: "YEAR"}},
			started: "2020-01-01", proration: "MONTHS", want: want{nil, ""}, hints: map[string]int{HintFeeTypeWithoutRate: 1}},
		{name: "monthly rate over a year", period: "2027", rates: []FeeRate{monthRate}, started: "2020-01-01", proration: "MONTHS",
			want: want{[]int64{1000, 1000, 1000, 1000, 1000, 1000, 1000, 1000, 1000, 1000, 1000, 1000}, "2027-01-15"}, wantPeriod: "2027-01"},
		{name: "monthly rate over a half", period: "2027-H2", rates: []FeeRate{monthRate}, started: "2020-01-01", proration: "MONTHS",
			want: want{[]int64{1000, 1000, 1000, 1000, 1000, 1000}, "2027-07-15"}, wantPeriod: "2027-07"},
		{name: "monthly rate over a quarter", period: "2027-Q2", rates: []FeeRate{monthRate}, started: "2020-01-01", proration: "MONTHS",
			want: want{[]int64{1000, 1000, 1000}, "2027-04-15"}, wantPeriod: "2027-04"},
		{name: "monthly rate for a month", period: "2027-03", rates: []FeeRate{monthRate}, started: "2020-01-01", proration: "MONTHS",
			want: want{[]int64{1000}, "2027-03-15"}, wantPeriod: "2027-03"},
		{name: "yearly rate for a quarter", period: "2027-Q2", rates: []FeeRate{yearRate}, started: "2020-01-01", proration: "MONTHS", want: want{nil, ""}},
		{name: "quarterly rate over a year", period: "2027", rates: []FeeRate{{FeeTypeID: "fee-a", ValidFrom: "2026-01-01", AmountCents: 3000, PeriodKind: "QUARTER", DueOffsetDays: 5}},
			started: "2027-05-20", proration: "MONTHS", want: want{[]int64{2000, 3000, 3000}, "2027-05-20"}, wantPeriod: "2027-Q2"},
		{name: "half-yearly rate for a half", period: "2027-H1", rates: []FeeRate{{FeeTypeID: "fee-a", ValidFrom: "2026-01-01", AmountCents: 6000, PeriodKind: "HALF"}},
			started: "2020-01-01", proration: "MONTHS", want: want{[]int64{6000}, "2027-01-01"}, wantPeriod: "2027-H1"},
		{name: "proof missing", period: "2027", rates: []FeeRate{yearRate}, started: "2020-01-01", proration: "MONTHS",
			reduction: &percent, redFrom: "2020-01-01", want: want{[]int64{8040}, "2027-01-31"}, hints: map[string]int{HintProofMissingOrOld: 1}},
		{name: "proof older than 12 months", period: "2027", rates: []FeeRate{yearRate}, started: "2020-01-01", proration: "MONTHS",
			reduction: &percent, redFrom: "2020-01-01", proof: ptr("2025-12-31"), want: want{[]int64{8040}, "2027-01-31"}, hints: map[string]int{HintProofMissingOrOld: 1}},
		{name: "proof exactly 12 months old", period: "2027", rates: []FeeRate{yearRate}, started: "2020-01-01", proration: "MONTHS",
			reduction: &percent, redFrom: "2020-01-01", proof: ptr("2026-01-01"), want: want{[]int64{8040}, "2027-01-31"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := ParsePeriod(tc.period)
			if err != nil {
				t.Fatal(err)
			}
			in := planInput{Period: p, Rates: tc.rates, Proration: tc.proration, Reductions: map[string]Reduction{},
				Memberships: []Membership{{Member: anna, DepartmentID: "dep-1", FeeTypeID: "fee-a", StartedOn: tc.started, EndedOn: tc.ended}},
				HasPayer:    map[string]bool{anna: true}}
			if tc.reduction != nil {
				in.Reductions[tc.reduction.ID] = *tc.reduction
				in.MemberReductions = []MemberReduction{{Member: anna, ReductionID: tc.reduction.ID, ValidFrom: tc.redFrom, ProofCheckedOn: tc.proof}}
			}
			pl, err := computePlan(in)
			if err != nil {
				t.Fatal(err)
			}
			var amounts []int64
			for _, c := range pl.candidates {
				amounts = append(amounts, c.amount)
			}
			if fmt.Sprint(amounts) != fmt.Sprint(tc.want.amounts) {
				t.Fatalf("amounts %v, want %v", amounts, tc.want.amounts)
			}
			if len(pl.candidates) > 0 {
				first := pl.candidates[0]
				if first.dueOn.Format(dateLayout) != tc.want.due || first.departmentID != "dep-1" {
					t.Errorf("due %s dep %s, want %s", first.dueOn.Format(dateLayout), first.departmentID, tc.want.due)
				}
				wantPeriod := tc.wantPeriod
				if wantPeriod == "" {
					wantPeriod = tc.period
				}
				if first.key.period != wantPeriod {
					t.Errorf("period %s, want %s", first.key.period, wantPeriod)
				}
				if first.reduction != nil && (*first.reduction != ReductionCopy{tc.reduction.Name, tc.reduction.Kind, tc.reduction.Value}) {
					t.Errorf("reduction copy %+v", first.reduction)
				}
			}
			got := map[string]int{}
			for code, ms := range pl.hints {
				got[code] = len(ms)
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.hints) && !(len(got) == 0 && len(tc.hints) == 0) {
				t.Errorf("hints %v, want %v", got, tc.hints)
			}
		})
	}
}

// TestComputePlanMembers: held members, existing keys and members without
// a payer row; the department comes from the membership.
func TestComputePlanMembers(t *testing.T) {
	p, _ := ParsePeriod("2027")
	in := planInput{Period: p, Proration: "MONTHS",
		Rates: []FeeRate{{FeeTypeID: "fee-a", ValidFrom: "2026-01-01", AmountCents: 100, PeriodKind: "YEAR"}},
		Memberships: []Membership{
			{Member: anna, DepartmentID: "dep-1", FeeTypeID: "fee-a", StartedOn: "2020-01-01"},
			{Member: ben, DepartmentID: "dep-2", FeeTypeID: "fee-a", StartedOn: "2020-01-01"},
			{Member: cleo, DepartmentID: "dep-1", FeeTypeID: "fee-a", StartedOn: "2020-01-01"},
			{Member: dora, DepartmentID: "dep-1", FeeTypeID: "fee-a", StartedOn: "2020-01-01"},
			{Member: dora, DepartmentID: "dep-1", FeeTypeID: "fee-b", StartedOn: "2020-01-01"},
		},
		Held:     map[string]bool{cleo: true},
		HasPayer: map[string]bool{anna: true},
		Existing: map[chargeKey]bool{{dora, "fee-a", "2027"}: true},
	}
	pl, err := computePlan(in)
	if err != nil {
		t.Fatal(err)
	}
	pv, err := pl.preview(p)
	if err != nil {
		t.Fatal(err)
	}
	if pv.Count != 2 || pv.TotalCents != 200 || len(pv.Departments) != 2 || pv.Departments[1] != (DepartmentSum{"dep-2", 1, 100}) {
		t.Fatalf("%+v", pv)
	}
	got := fmt.Sprint(pv.Hints)
	want := fmt.Sprintf("[{%s 1 [%s] [fee-b]} {%s 1 [%s] []} {%s 1 [%s] []}]", HintFeeTypeWithoutRate, dora, HintHeldSkipped, cleo, HintMemberWithoutPayerRow, ben)
	if got != want {
		t.Fatalf("hints %s\nwant %s", got, want)
	}
}

func TestCheckResolvable(t *testing.T) {
	for _, tc := range []struct {
		known, missing int
		refused        bool
	}{
		{0, 0, false},
		{4, 4, false},
		{10, 4, false},
		{20, 5, true},
		{25, 5, false},
		{30, 5, false},
		{30, 6, false},
		{30, 7, true},
		{5, 5, true},
	} {
		var known []string
		resolvable := map[string]bool{}
		for i := range tc.known {
			m := fmt.Sprintf("m%02d", i)
			known = append(known, m)
			if i >= tc.missing {
				resolvable[m] = true
			}
		}
		err := checkResolvable(known, resolvable)
		if errors.Is(err, ErrPseudonymsUnresolved) != tc.refused {
			t.Errorf("%d of %d missing: %v", tc.missing, tc.known, err)
		}
	}
}

// TestPseudonymsHeld: held members are not known members; a hold takes
// them out of the check.
func TestPseudonymsHeld(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	s := clockStore(t, &now)
	snap := Snapshot{Register: map[string]bool{}}
	for i := range 20 {
		m := fmt.Sprintf("Member%02dxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx", i)
		seedCharge(t, s, m, "2026", "2026-01-31", 100, now)
		if i >= 5 {
			snap.Register[m] = true
		}
	}
	if _, err := s.PreviewCharges(ctx, "2027", snap); !errors.Is(err, ErrPseudonymsUnresolved) {
		t.Fatalf("5 of 20: %v", err)
	}
	for i := range 5 {
		if _, err := s.EraseMember(ctx, fmt.Sprintf("Member%02dxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.PreviewCharges(ctx, "2027", snap); err != nil {
		t.Fatalf("held members counted: %v", err)
	}
}

// TestOverflow: sums check int64.
func TestOverflow(t *testing.T) {
	if _, err := addCents(1<<62, 1<<62); !errors.Is(err, errOverflow) {
		t.Error("no overflow on +")
	}
	if _, err := addCents(-1<<62, -1<<62-1); !errors.Is(err, errOverflow) {
		t.Error("no overflow on -")
	}
	if _, err := subCents(0, -1<<63); !errors.Is(err, errOverflow) {
		t.Error("no overflow on min")
	}
	if v, err := subCents(5, 7); err != nil || v != -2 {
		t.Errorf("%d %v", v, err)
	}
}
