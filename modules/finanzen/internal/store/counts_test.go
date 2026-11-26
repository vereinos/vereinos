package store

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// tillFixture is clockFixture with the open till T (opening balance
// opening in 2026) and the category theke (IN) besides.
type tillFixture struct {
	fixture
	clock *clock
	till  string
}

func newTillFixture(t *testing.T, opening int64, opts Options) tillFixture {
	t.Helper()
	f, c := clockFixture(t, noon("2026-11-25"), opts)
	a, err := f.s.CreateAccount(context.Background(), AccountInput{Code: "T", Name: "Theke", Kind: KindCash, CashMode: ptr(CashOpenTill)}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	f.opening(t, a.ID, 2026, opening)
	f.opening(t, f.cash, 2026, opening)
	return tillFixture{fixture: f, clock: c, till: a.ID}
}

// coins are pieces worth cents in 1-euro coins and cents.
func coins(cents int64) map[string]int64 {
	return map[string]int64{"100": cents / 100, "1": cents % 100}
}

// line is one line of the category in of cents in the area WGB.
func (f tillFixture) line(category string, cents int64) []NewLine {
	return []NewLine{{Area: "WGB", CategoryID: category, AmountCents: cents}}
}

func (f tillFixture) save(t *testing.T, account, day string, counted int64, lines []NewLine, reason *string) Count {
	t.Helper()
	p, err := f.s.CountPreview(context.Background(), account, day)
	if err != nil {
		t.Fatal(err)
	}
	c, err := f.s.SaveCount(context.Background(), account, CountInput{CountedOn: day, Denominations: coins(counted), BookCents: p.BookCents,
		Lines: lines, Reason: reason}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestMigrateToCounts: a database of 0001–0005 migrates to 0006; an
// UPDATE of a count (but clearing counted_by_sub), a DELETE before
// retain_until and an INSERT into a closed year fail (AK 1).
func TestMigrateToCounts(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "finanzen.db")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	names, _ := fs.Glob(migrationFiles, "migrations/000[1-5]_*.sql")
	for _, name := range names {
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: body}
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	till := NewUUID()
	for _, q := range []string{
		`INSERT INTO settings (id, created_at) VALUES (1, '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2025, 'CLOSED', '2025-01-01T00:00:00.000000Z')`,
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2026, 'OPEN', '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO accounts (id, code, name, kind, cash_mode, created_at) VALUES ('` + till + `', 'T', 'Theke', 'CASH', 'OPEN_TILL', '2026-01-01T00:00:00.000000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	s := open(t, path, Options{Now: func() time.Time { return today }})
	f := fixture{s: s}
	if n := f.count(t, `SELECT max(version) FROM schema_migrations`); n != latestVersion(t) {
		t.Fatalf("version %d", n)
	}
	in, _, _, _ := seedCatalog(t, s)
	tf := tillFixture{fixture: f, till: till}
	c := tf.save(t, till, "2026-11-20", 1_000, tf.line(in, 1_000), nil)

	insert := `INSERT INTO cash_counts (id, account_id, year, counted_on, mode, denominations, counted_cents, book_cents, diff_cents, after_seq,
		counted_by_sub, created_at, hash, retain_until) VALUES (?, ?, ?, ?, 'OPEN_TILL', '{}', 0, 0, 0, 0, 'sub', 'x', ?, ?)`
	hash := strings.Repeat("a", 64)
	for _, tc := range []struct {
		name string
		q    string
		args []any
		ok   bool
	}{
		{"clear sub", `UPDATE cash_counts SET counted_by_sub = NULL WHERE id = ?`, []any{c.ID}, true},
		{"set sub", `UPDATE cash_counts SET counted_by_sub = 'other' WHERE id = ?`, []any{c.ID}, false},
		{"change amount", `UPDATE cash_counts SET counted_cents = 2000, diff_cents = 2000 WHERE id = ?`, []any{c.ID}, false},
		{"change reason", `UPDATE cash_counts SET reason = 'x' WHERE id = ?`, []any{c.ID}, false},
		{"change retain_until", `UPDATE cash_counts SET retain_until = '2020-01-01' WHERE id = ?`, []any{c.ID}, false},
		{"delete retained", `DELETE FROM cash_counts WHERE id = ?`, []any{c.ID}, false},
		{"insert closed year", insert, []any{NewUUID(), till, 2025, "2025-12-31", hash, "2035-12-31"}, false},
		{"insert open year", insert, []any{NewUUID(), till, 2026, "2026-01-02", hash, "2036-12-31"}, true},
		{"diff not counted minus book", strings.Replace(insert, "0, 0, 0, 0,", "5, 0, 0, 0,", 1), []any{NewUUID(), till, 2026, "2026-01-02", hash, "2036-12-31"}, false},
		{"day not in year", insert, []any{NewUUID(), till, 2026, "2025-01-02", hash, "2036-12-31"}, false},
	} {
		_, err := s.db.Exec(tc.q, tc.args...)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	// A count past its period goes.
	old2 := NewUUID()
	if _, err := s.db.Exec(insert, old2, till, 2026, "2026-01-03", hash, "2026-01-01"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM cash_counts WHERE id = ?`, old2); err != nil {
		t.Fatal(err)
	}
}

// TestCountPreview: the balance at the end of a day counts the opening
// balance, IN, OUT, both directions of a transfer, a reversal on the
// side of its original, takings already booked that day, and nothing
// after the day; a bank account is ErrNotCash (AK 2).
func TestCountPreview(t *testing.T) {
	f := newTillFixture(t, 10_000, Options{})
	ctx := context.Background()
	f.book(t, f.income(f.till, "2026-03-01", 1_000), f.expense(f.till, "2026-03-01", 300))
	f.book(t, NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.till, BookedOn: "2026-03-02", Text: "Wechselgeld", AmountCents: 500},
		NewEntry{Kind: BookTransfer, AccountID: f.till, ToAccountID: &f.bank, BookedOn: "2026-03-02", Text: "Einzahlung", AmountCents: 200})
	wrong := f.book(t, f.income(f.till, "2026-03-03", 700))[0]
	if _, err := f.s.ReverseEntry(ctx, wrong.ID, "2026-03-03", "Irrtum", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	f.save(t, f.till, "2026-03-03", 11_300, f.line(f.in, 300), nil) // takings 300
	f.book(t, f.expense(f.till, "2026-03-04", 50))

	for _, tc := range []struct {
		day  string
		want CountPreview
	}{
		{"2026-02-28", CountPreview{OpeningCents: 10_000, BookCents: 10_000}},
		{"2026-03-01", CountPreview{OpeningCents: 10_000, InCents: 1_000, OutCents: 300, BookCents: 10_700}},
		{"2026-03-02", CountPreview{OpeningCents: 10_000, InCents: 1_000, OutCents: 300, TransferInCents: 500, TransferOutCents: 200, BookCents: 11_000}},
		{"2026-03-03", CountPreview{OpeningCents: 10_000, InCents: 1_000, TakingsCents: 300, OutCents: 300, TransferInCents: 500, TransferOutCents: 200,
			BookCents: 11_300, LastCountedOn: ptr("2026-03-03")}},
		{"2026-03-04", CountPreview{OpeningCents: 10_000, InCents: 1_000, TakingsCents: 300, OutCents: 350, TransferInCents: 500, TransferOutCents: 200,
			BookCents: 11_250, LastCountedOn: ptr("2026-03-03")}},
	} {
		got, err := f.s.CountPreview(ctx, f.till, tc.day)
		if err != nil {
			t.Fatal(err)
		}
		tc.want.AccountID, tc.want.Mode, tc.want.Day, tc.want.Denominations = f.till, CashOpenTill, tc.day, Denominations
		if tc.want.LastCountedOn == nil {
			tc.want.LastCountedOn = ptr("2026-03-03")
		}
		if got.BookCents != tc.want.BookCents || got.InCents != tc.want.InCents || got.OutCents != tc.want.OutCents ||
			got.TakingsCents != tc.want.TakingsCents || got.TransferInCents != tc.want.TransferInCents ||
			got.TransferOutCents != tc.want.TransferOutCents || got.OpeningCents != tc.want.OpeningCents || *got.LastCountedOn != *tc.want.LastCountedOn ||
			got.Mode != CashOpenTill || len(got.Denominations) != 15 {
			t.Errorf("%s: %+v, want %+v", tc.day, got, tc.want)
		}
	}
	for _, tc := range []struct {
		name, account, day string
		want               error
	}{
		{"bank", f.bank, "2026-03-01", ErrNotCash},
		{"unknown", NewUUID(), "2026-03-01", ErrNotFound},
		{"future", f.till, "2026-11-26", ErrInvalid},
		{"no day", f.till, "2026-3-1", ErrInvalid},
		{"no fiscal year", f.till, "2025-12-31", ErrYearNotFound},
	} {
		if _, err := f.s.CountPreview(ctx, tc.account, tc.day); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
}

// TestSaveCountOpenTill: a positive difference books TAKINGS with the
// lines (source COUNT, next number); the chain stays complete and the
// overview counts the takings. Zero books nothing, a negative difference
// is ErrTakingsNegative without a trace (AK 3, 4).
func TestSaveCountOpenTill(t *testing.T) {
	f := newTillFixture(t, 5_000, Options{})
	ctx := context.Background()
	f.book(t, f.expense(f.till, "2026-11-20", 1_200))
	c := f.save(t, f.till, "2026-11-20", 10_000, f.line(f.in, 6_200), nil)
	if c.Mode != CashOpenTill || c.BookCents != 3_800 || c.CountedCents != 10_000 || c.DiffCents != 6_200 || c.Entry == nil ||
		c.Entry.DocNo != "T-2026-0002" || c.Entry.Kind != KindTakings || c.Denominations["100"] != 100 || c.Denominations["50000"] != 0 ||
		len(c.Denominations) != 15 || len(c.Hash) != 64 {
		t.Fatalf("%+v", c)
	}
	e, err := f.s.Entry(ctx, c.Entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != KindTakings || e.Source != SourceCount || e.Text != "Tageslosung 20.11.2026" || e.AmountCents != 6_200 || e.BookedOn != "2026-11-20" ||
		len(e.Lines) != 1 || e.Lines[0].Area != "WGB" || !e.Late {
		t.Fatalf("%+v", e)
	}
	chain, err := f.s.VerifyChain(ctx, 2026)
	if err != nil || chain.State != ChainComplete {
		t.Fatalf("%+v %v", chain, err)
	}
	o, err := f.s.Overview(ctx, 2026)
	if err != nil || o.Totals.InCents != 6_200 {
		t.Fatalf("overview %+v %v", o.Totals, err)
	}
	if got, err := f.s.Count(ctx, f.till, c.ID); err != nil || got.Hash != c.Hash || got.Entry == nil || got.Entry.DocNo != c.Entry.DocNo {
		t.Fatalf("%+v %v", got, err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'COUNT_SAVED' AND object_id = ? AND detail = 'TAKINGS'`, c.ID); n != 1 {
		t.Fatalf("audit %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'ENTRY_BOOKED' AND object_id = ? AND detail = 'COUNT'`, c.Entry.ID); n != 1 {
		t.Fatalf("audit entry %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM cash_counts WHERE id = ? AND counted_by_sub = 'sub-kasse' AND retain_until = '2036-12-31'`, c.ID); n != 1 {
		t.Fatal("sub or retain_until")
	}

	zero := f.save(t, f.till, "2026-11-21", 10_000, nil, nil)
	if zero.Entry != nil || zero.DiffCents != 0 {
		t.Fatalf("%+v", zero)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'COUNT_SAVED' AND object_id = ? AND detail = 'NO_ENTRY'`, zero.ID); n != 1 {
		t.Fatal("audit no entry")
	}

	counts, entries, audits := f.count(t, `SELECT count(*) FROM cash_counts`), f.count(t, `SELECT count(*) FROM entries`), f.count(t, `SELECT count(*) FROM audit_log`)
	_, err = f.s.SaveCount(ctx, f.till, CountInput{CountedOn: "2026-11-22", Denominations: coins(9_000), BookCents: 10_000,
		Lines: f.line(f.in, 1_000)}, "sub-kasse")
	if !errors.Is(err, ErrTakingsNegative) {
		t.Fatalf("%v", err)
	}
	if f.count(t, `SELECT count(*) FROM cash_counts`) != counts || f.count(t, `SELECT count(*) FROM entries`) != entries ||
		f.count(t, `SELECT count(*) FROM audit_log`) != audits {
		t.Fatal("a refused count left a trace")
	}
	list, err := f.s.Counts(ctx, f.till, 2026)
	if err != nil || len(list) != 2 || list[0].ID != zero.ID || list[1].ID != c.ID {
		t.Fatalf("%+v %v", list, err)
	}
}

// TestSaveCountLedger: a difference needs reason and lines; a surplus
// books IN, a shortfall OUT, a category of the wrong direction is
// ErrCategoryDirection; zero books nothing (AK 5).
func TestSaveCountLedger(t *testing.T) {
	f := newTillFixture(t, 5_000, Options{})
	ctx := context.Background()
	reason := ptr("Wechselgeld falsch herausgegeben")
	save := func(day string, counted int64, lines []NewLine, reason *string) (Count, error) {
		p, err := f.s.CountPreview(ctx, f.cash, day)
		if err != nil {
			t.Fatal(err)
		}
		return f.s.SaveCount(ctx, f.cash, CountInput{CountedOn: day, Denominations: coins(counted), BookCents: p.BookCents, Lines: lines, Reason: reason}, "sub-kasse")
	}
	for _, tc := range []struct {
		name    string
		counted int64
		lines   []NewLine
		reason  *string
		want    error
	}{
		{"no reason", 5_100, f.line(f.both, 100), nil, ErrInvalid},
		{"empty reason", 5_100, f.line(f.both, 100), ptr("  "), ErrInvalid},
		{"no line", 5_100, nil, reason, ErrInvalid},
		{"wrong sum", 5_100, f.line(f.both, 90), reason, ErrInvalid},
		{"surplus on OUT category", 5_100, f.line(f.out, 100), reason, ErrCategoryDirection},
		{"shortfall on IN category", 4_900, f.line(f.in, 100), reason, ErrCategoryDirection},
		{"lines without difference", 5_000, f.line(f.both, 100), nil, ErrInvalid},
		{"reason without difference", 5_000, nil, reason, ErrInvalid},
	} {
		if _, err := save("2026-11-01", tc.counted, tc.lines, tc.reason); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM cash_counts`); n != 0 {
		t.Fatalf("%d counts", n)
	}
	surplus, err := save("2026-11-01", 5_100, f.line(f.both, 100), reason)
	if err != nil || surplus.Entry == nil || surplus.Entry.Kind != KindIn || *surplus.Reason != *reason {
		t.Fatalf("%+v %v", surplus, err)
	}
	short, err := save("2026-11-02", 4_850, f.line(f.out, 250), ptr("Fehlbetrag"))
	if err != nil || short.Entry == nil || short.Entry.Kind != KindOut || short.DiffCents != -250 {
		t.Fatalf("%+v %v", short, err)
	}
	e, err := f.s.Entry(ctx, short.Entry.ID)
	if err != nil || e.Text != "Kassendifferenz Zählung 02.11.2026" || e.AmountCents != 250 || e.Source != SourceCount {
		t.Fatalf("%+v %v", e, err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'COUNT_SAVED' AND detail = 'DIFFERENCE'`); n != 2 {
		t.Fatalf("audit %d", n)
	}
	zero, err := save("2026-11-03", 4_850, nil, nil)
	if err != nil || zero.Entry != nil {
		t.Fatalf("%+v %v", zero, err)
	}
	// A ledger box does not close its counted days.
	f.book(t, f.expense(f.cash, "2026-11-01", 10))
}

// TestSaveCountRefused: the rules of a count (AK 6).
func TestSaveCountRefused(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	f := newTillFixture(t, 5_000, Options{RestoredAtFile: marker})
	ctx := context.Background()
	f.save(t, f.till, "2026-11-10", 5_000, nil, nil)
	inactive, err := f.s.CreateAccount(ctx, AccountInput{Code: "X", Name: "Alt", Kind: KindCash, CashMode: ptr(CashOpenTill)}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.PatchAccount(ctx, inactive.ID, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	good := func() CountInput {
		return CountInput{CountedOn: "2026-11-11", Denominations: coins(5_000), BookCents: 5_000}
	}
	for _, tc := range []struct {
		name    string
		account string
		change  func(*CountInput)
		want    error
	}{
		{"unknown denomination", f.till, func(c *CountInput) { c.Denominations["300"] = 1 }, ErrInvalid},
		{"padded denomination", f.till, func(c *CountInput) { c.Denominations["0100"] = 1 }, ErrInvalid},
		{"negative pieces", f.till, func(c *CountInput) { c.Denominations["200"] = -1 }, ErrInvalid},
		{"too many pieces", f.till, func(c *CountInput) { c.Denominations["200"] = MaxPieces + 1 }, ErrInvalid},
		{"no denominations", f.till, func(c *CountInput) { c.Denominations = nil }, ErrInvalid},
		{"lines not the difference", f.till, func(c *CountInput) {
			c.Denominations = coins(6_000)
			c.Lines = f.line(f.in, 999)
		}, ErrInvalid},
		{"takings on an OUT category", f.till, func(c *CountInput) {
			c.Denominations = coins(6_000)
			c.Lines = f.line(f.out, 1_000)
		}, ErrCategoryDirection},
		{"reason on a till", f.till, func(c *CountInput) {
			c.Denominations = coins(6_000)
			c.Lines = f.line(f.in, 1_000)
			c.Reason = ptr("Grund")
		}, ErrInvalid},
		{"future", f.till, func(c *CountInput) { c.CountedOn = "2026-11-26" }, ErrInvalid},
		{"before the last count", f.till, func(c *CountInput) { c.CountedOn = "2026-11-09" }, ErrCountOrder},
		{"bank", f.bank, func(*CountInput) {}, ErrNotCash},
		{"unknown account", NewUUID(), func(*CountInput) {}, ErrNotFound},
		{"inactive", inactive.ID, func(*CountInput) {}, ErrAccountInactive},
		{"changed", f.till, func(c *CountInput) { c.BookCents = 4_000 }, ErrCountChanged},
		{"no fiscal year", f.till, func(c *CountInput) { c.CountedOn = "2025-12-31" }, ErrYearNotOpen},
	} {
		in := good()
		tc.change(&in)
		if _, err := f.s.SaveCount(ctx, tc.account, in, "sub-kasse"); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	var changed *CountChangedError
	in := good()
	in.BookCents = 1
	if _, err := f.s.SaveCount(ctx, f.till, in, "sub-kasse"); !errors.As(err, &changed) || changed.BookCents != 5_000 {
		t.Fatalf("%v", err)
	}
	if err := os.WriteFile(marker, []byte("2026-11-20T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.SaveCount(ctx, f.till, good(), "sub-kasse"); !errors.Is(err, ErrRestoreUnconfirmed) {
		t.Fatalf("restore: %v", err)
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// A closed year stays closed (fiscal_years_state), so this comes last.
	if _, err := f.s.db.Exec(`UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2026`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.SaveCount(ctx, f.till, good(), "sub-kasse"); !errors.Is(err, ErrYearClosed) {
		t.Fatalf("closed: %v", err)
	}
}

// TestDayCounted: after a count of the open till on day D, booking and
// reversing before D on it fail, also as a half of a transfer; on D, on
// other accounts and on a ledger box it works. Reversing the takings on D
// and counting again books the right takings (AK 7).
func TestDayCounted(t *testing.T) {
	f := newTillFixture(t, 5_000, Options{})
	ctx := context.Background()
	early := f.book(t, f.income(f.till, "2026-11-01", 100))[0]
	first := f.save(t, f.till, "2026-11-10", 6_100, f.line(f.in, 1_000), nil)
	for _, tc := range []struct {
		name string
		in   NewEntry
		want error
	}{
		{"before D", f.expense(f.till, "2026-11-09", 10), ErrDayCounted},
		{"transfer into the till before D", NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.till, BookedOn: "2026-11-09", Text: "Wechselgeld", AmountCents: 10}, ErrDayCounted},
		{"transfer out of the till before D", NewEntry{Kind: BookTransfer, AccountID: f.till, ToAccountID: &f.bank, BookedOn: "2026-11-09", Text: "Einzahlung", AmountCents: 10}, ErrDayCounted},
		{"on D", f.expense(f.till, "2026-11-10", 10), nil},
		{"other account before D", f.expense(f.cash, "2026-11-09", 10), nil},
	} {
		_, err := f.s.BookEntries(ctx, []NewEntry{tc.in}, Source{Kind: SourceManual}, "sub-kasse")
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	if _, err := f.s.ReverseEntry(ctx, early.ID, "2026-11-09", "Irrtum", "sub-kasse"); !errors.Is(err, ErrDayCounted) {
		t.Fatalf("reverse before D: %v", err)
	}
	if _, err := f.s.ReverseEntry(ctx, early.ID, "2026-11-10", "Irrtum", "sub-kasse"); err != nil {
		t.Fatalf("reverse on D: %v", err)
	}
	// The takings of D were wrong: reverse them on D and count again.
	rev, err := f.s.ReverseEntry(ctx, first.Entry.ID, "2026-11-10", "Losung falsch", "sub-kasse")
	if err != nil || rev[0].Kind != KindOut {
		t.Fatalf("%+v %v", rev, err)
	}
	p, err := f.s.CountPreview(ctx, f.till, "2026-11-10")
	if err != nil || p.TakingsCents != 0 || p.BookCents != 5_000-10 {
		t.Fatalf("%+v %v", p, err)
	}
	second := f.save(t, f.till, "2026-11-10", 6_000, f.line(f.in, 1_010), nil)
	o, err := f.s.Overview(ctx, 2026)
	if err != nil || second.DiffCents != 1_010 || o.Totals.InCents != 1_010 {
		t.Fatalf("%+v %+v %v", second, o.Totals, err)
	}
}

// TestCountReport: the report of a count rests on the entries it saw:
// expenses one by one, transfers, other income, takings already booked,
// the balance of the day before; entries booked on the day after the
// count are not in it (AK 10).
func TestCountReport(t *testing.T) {
	f := newTillFixture(t, 5_000, Options{})
	ctx := context.Background()
	f.book(t, f.income(f.till, "2026-11-01", 1_000))
	f.book(t, f.expense(f.till, "2026-11-10", 300), f.income(f.till, "2026-11-10", 200),
		NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.till, BookedOn: "2026-11-10", Text: "Wechselgeld", AmountCents: 500},
		NewEntry{Kind: BookTransfer, AccountID: f.till, ToAccountID: &f.bank, BookedOn: "2026-11-10", Text: "Einzahlung", AmountCents: 400})
	first := f.save(t, f.till, "2026-11-10", 7_000, f.line(f.in, 1_000), nil)
	f.book(t, f.expense(f.till, "2026-11-10", 50))
	second := f.save(t, f.till, "2026-11-10", 7_450, f.line(f.in, 500), nil)
	f.book(t, f.expense(f.till, "2026-11-10", 70))

	r, err := f.s.CountReportData(ctx, f.till, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.AccountCode != "T" || r.DayOpeningCents != 6_000 || len(r.Expenses) != 1 || r.Expenses[0].AmountCents != 300 || r.Expenses[0].DocNo != "T-2026-0002" ||
		r.WithdrawalsCents != 400 || r.DepositsCents != 500 || r.OtherIncomeCents != 200 || r.TakingsBeforeCents != 0 || r.EntryCents != 1_000 {
		t.Fatalf("%+v", r)
	}
	r, err = f.s.CountReportData(ctx, f.till, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Expenses) != 2 || r.TakingsBeforeCents != 1_000 || r.Count.DiffCents != 500 {
		t.Fatalf("%+v", r)
	}
	if _, err := f.s.CountReportData(ctx, f.cash, first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other account: %v", err)
	}
}

// TestPurgeCounts: the purge run deletes a count past its period before
// the entries of its year (AK 11).
func TestPurgeCounts(t *testing.T) {
	f := newTillFixture(t, 5_000, Options{})
	ctx := context.Background()
	c := f.save(t, f.till, "2026-11-10", 6_000, f.line(f.in, 1_000), nil)
	f.save(t, f.till, "2026-11-11", 6_000, nil, nil)
	// Not yet: retain_until lies in 2036.
	if res, err := f.s.PurgeRecords(ctx); err != nil || res != (PurgeResult{}) {
		t.Fatalf("%+v %v", res, err)
	}
	for _, q := range []string{
		`DROP TRIGGER cash_counts_immutable`, `DROP TRIGGER entries_immutable`,
		`UPDATE cash_counts SET retain_until = '2020-12-31'`, `UPDATE entries SET retain_until = '2020-12-31' WHERE id = '` + c.Entry.ID + `'`,
	} {
		if _, err := f.s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	res, err := f.s.PurgeRecords(ctx)
	if err != nil || res.Counts != 2 || res.Entries != 1 || res.Years != 1 {
		t.Fatalf("%+v %v", res, err)
	}
}
