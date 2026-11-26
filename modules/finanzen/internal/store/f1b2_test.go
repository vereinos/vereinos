package store

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// clock is a settable clock for a store.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// noon is noon of day in Berlin.
func noon(day string) time.Time {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	return d.Add(11 * time.Hour)
}

// clockFixture is newFixture on a settable clock starting at now, with
// opts besides.
func clockFixture(t *testing.T, now time.Time, opts Options) (fixture, *clock) {
	t.Helper()
	c := &clock{now: now}
	opts.Now = c.Now
	s := open(t, filepath.Join(t.TempDir(), "finanzen.db"), opts)
	ctx := context.Background()
	if _, err := s.OpenYear(ctx, now.Year(), "sub-setup"); err != nil {
		t.Fatal(err)
	}
	f := fixture{s: s}
	for _, a := range []AccountInput{
		{Code: "B", Name: "Girokonto", Kind: KindBank},
		{Code: "K", Name: "Barkasse", Kind: KindCash, CashMode: ptr(CashLedger)},
	} {
		acc, err := s.CreateAccount(ctx, a, "sub-setup")
		if err != nil {
			t.Fatal(err)
		}
		if a.Code == "B" {
			f.bank = acc.ID
		} else {
			f.cash = acc.ID
		}
	}
	f.in, f.out, f.both, f.cc = seedCatalog(t, s)
	return f, c
}

// expense is an expense of cents on day on account with one line.
func (f fixture) expense(account, day string, cents int64) NewEntry {
	return NewEntry{Kind: BookOut, AccountID: account, BookedOn: day, Text: "Einkauf",
		Lines: []NewLine{{Area: "IDEELL", CategoryID: f.out, AmountCents: cents}}}
}

func (f fixture) opening(t *testing.T, account string, year int, cents int64) {
	t.Helper()
	if _, err := f.s.SetOpening(context.Background(), account, year, cents, "sub-setup"); err != nil {
		t.Fatal(err)
	}
}

// TestMigrateToFloors: a database of F1b-i with entries migrates to 0004;
// the entries are not late, the chain stays complete, and the triggers
// of number_floors and against appended lines hold (AK 1).
func TestMigrateToFloors(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "finanzen.db")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	for _, name := range []string{"migrations/0001_init.sql", "migrations/0002_categories.sql", "migrations/0003_entries.sql"} {
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: body}
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	bank, cash := NewUUID(), NewUUID()
	for _, q := range []string{
		`INSERT INTO settings (id, created_at) VALUES (1, '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2026, 'OPEN', '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO accounts (id, code, name, kind, created_at) VALUES ('` + bank + `', 'B', 'Girokonto', 'BANK', '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO accounts (id, code, name, kind, cash_mode, created_at) VALUES ('` + cash + `', 'K', 'Barkasse', 'CASH', 'LEDGER', '2026-01-01T00:00:00.000000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	// Two transfers of F1b-i, written as its insertEntry did, months late.
	prev := ChainStart(2026)
	var last Entry
	for i, acc := range []string{bank, cash, cash, bank} {
		kind, pair := KindTransferOut, "11111111-1111-4111-8111-11111111111"+string(rune('1'+i/2))
		if i%2 == 1 {
			kind = KindTransferIn
		}
		e := Entry{ID: NewUUID(), AccountID: acc, Year: 2026, Number: 1 + i/2, ChainSeq: i + 1, BookedOn: "2026-01-02", Kind: kind,
			AmountCents: 100, Text: "Umbuchung", TransferPairID: &pair, Source: SourceManual, CreatedAt: "2026-06-01T10:00:00.000000Z",
			PrevHash: prev, RetainUntil: "2036-12-31", Lines: []Line{}}
		code := "B"
		if acc == cash {
			code = "K"
		}
		e.DocNo = code + "-2026-000" + string(rune('0'+e.Number))
		e.Hash = entryHash(e)
		_, err := db.Exec(`INSERT INTO entries (id, account_id, year, number, doc_no, chain_seq, booked_on, kind, amount_cents, text,
				transfer_pair_id, source, created_at, prev_hash, hash, retain_until)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			e.ID, e.AccountID, e.Year, e.Number, e.DocNo, e.ChainSeq, e.BookedOn, e.Kind, e.AmountCents, e.Text, e.TransferPairID, e.Source,
			e.CreatedAt, e.PrevHash, e.Hash, e.RetainUntil)
		if err != nil {
			t.Fatal(err)
		}
		prev, last = e.Hash, e
	}
	db.Close()

	s := open(t, path, Options{Now: func() time.Time { return today }})
	f := fixture{s: s, bank: bank, cash: cash}
	if n := f.count(t, `SELECT count(*) FROM entries WHERE late = 0`); n != 4 {
		t.Fatalf("late %d", n)
	}
	res, err := s.VerifyChain(ctx, 2026)
	if err != nil || res.State != ChainComplete || res.Head != last.Hash || res.Count != 4 {
		t.Fatalf("%+v %v", res, err)
	}
	e, err := s.Entry(ctx, last.ID)
	if err != nil || e.Late || e.Hash != last.Hash {
		t.Fatalf("%+v %v", e, err)
	}

	floor := NewUUID()
	ins := func(id, retain string) error {
		_, err := s.db.Exec(`INSERT INTO number_floors (id, account_id, year, floor, prev_next, restored_at, set_by_sub, set_at, retain_until)
			VALUES (?, ?, 2026, 10, 3, '2026-11-01T00:00:00Z', 'sub-kasse', '2026-11-02T00:00:00Z', ?)`, id, bank, retain)
		return err
	}
	if err := ins(floor, "2036-12-31"); err != nil {
		t.Fatal(err)
	}
	if err := ins(NewUUID(), "2020-12-31"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"change floor", `UPDATE number_floors SET floor = 11 WHERE id = '` + floor + `'`, false},
		{"change prev_next", `UPDATE number_floors SET prev_next = 2 WHERE id = '` + floor + `'`, false},
		{"set another sub", `UPDATE number_floors SET set_by_sub = 'sub-other' WHERE id = '` + floor + `'`, false},
		{"clear sub", `UPDATE number_floors SET set_by_sub = NULL WHERE id = '` + floor + `'`, true},
		{"delete before retain_until", `DELETE FROM number_floors WHERE id = '` + floor + `'`, false},
		{"delete after retain_until", `DELETE FROM number_floors WHERE retain_until = '2020-12-31'`, true},
		{"floor below prev_next", `INSERT INTO number_floors (id, account_id, year, floor, prev_next, restored_at, set_at, retain_until)
			VALUES ('` + NewUUID() + `', '` + bank + `', 2026, 2, 3, 'x', 'x', '2036-12-31')`, false},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if n, err := nextNumber(ctx, s.db, bank, 2026); err != nil || n != 10 {
		t.Fatalf("next %d %v", n, err)
	}
}

// TestLinesOnlyWithEntry: no line may be added to a booked entry, nor to
// a transfer (Nachtrag: lines only with their entry).
func TestLinesOnlyWithEntry(t *testing.T) {
	f := newFixture(t)
	got := f.book(t, f.income(f.bank, "2026-02-01", 100),
		NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.cash, BookedOn: "2026-02-02", Text: "Bar", AmountCents: 50})
	for _, tc := range []struct {
		name, entry string
		line        int
		cents       int64
	}{
		{"next line of a booked income", got[0].ID, 2, 1},
		{"line on a transfer", got[1].ID, 1, 50},
		{"line number taken", got[0].ID, 1, 1},
	} {
		_, err := f.s.db.Exec(`INSERT INTO entry_lines (entry_id, line_no, area, category_id, amount_cents) VALUES (?, ?, 'IDEELL', ?, ?)`,
			tc.entry, tc.line, f.in, tc.cents)
		if err == nil {
			t.Errorf("%s: written", tc.name)
		}
	}
	if res, err := f.s.VerifyChain(context.Background(), 2026); err != nil || res.State != ChainComplete {
		t.Fatalf("%+v %v", res, err)
	}
}

// TestLate: late by the day in Berlin of the clock (23:30 UTC is the next
// day there): bank after 10 days, cash after 1 day, never an import; a
// reversal by its own account (AK 2).
func TestLate(t *testing.T) {
	at := time.Date(2026, 3, 11, 23, 30, 0, 0, time.UTC) // 2026-03-12 in Berlin
	f, _ := clockFixture(t, at, Options{})
	ctx := context.Background()
	f.opening(t, f.cash, 2026, 100000)
	book := func(src Source, e NewEntry) Entry {
		t.Helper()
		out, err := f.s.BookEntries(ctx, []NewEntry{e}, src, "sub-kasse")
		if err != nil {
			t.Fatal(err)
		}
		return out[0]
	}
	manual := Source{Kind: SourceManual}
	for _, tc := range []struct {
		name string
		src  Source
		e    NewEntry
		want bool
	}{
		{"bank 10 days", manual, f.income(f.bank, "2026-03-02", 100), false},
		{"bank 11 days", manual, f.income(f.bank, "2026-03-01", 100), true},
		{"cash 1 day", manual, f.income(f.cash, "2026-03-11", 100), false},
		{"cash 2 days", manual, f.expense(f.cash, "2026-03-10", 100), true},
		{"import 30 days", Source{Kind: SourceImport, ImportID: NewUUID()}, f.income(f.bank, "2026-02-10", 100), false},
	} {
		if got := book(tc.src, tc.e); got.Late != tc.want {
			t.Errorf("%s: late %v", tc.name, got.Late)
		}
	}
	orig := book(manual, f.income(f.bank, "2026-03-12", 100))
	rev, err := f.s.ReverseEntry(ctx, orig.ID, "2026-03-01", "Falsches Datum", "sub-kasse")
	if err == nil {
		t.Fatalf("reversal before the original: %+v", rev)
	}
	orig = book(manual, f.income(f.bank, "2026-03-01", 100))
	rev, err = f.s.ReverseEntry(ctx, orig.ID, "2026-03-01", "Doppelt", "sub-kasse")
	if err != nil || !rev[0].Late {
		t.Fatalf("reversal after 11 days on a bank account: %+v %v", rev, err)
	}
	// Late is read back and not in the chain.
	if e, err := f.s.Entry(ctx, rev[0].ID); err != nil || !e.Late {
		t.Fatalf("%+v %v", e, err)
	}
	if res, err := f.s.VerifyChain(ctx, 2026); err != nil || res.State != ChainComplete {
		t.Fatalf("%+v %v", res, err)
	}
}

// TestCashNegative: opening 50 €, +100 € on 3/10, −120 € on 3/12 books; a
// backdated −40 € on 3/11 fails on 3/12, as a transfer out of the cash
// box and the reversal of a cash income do; nothing is written then. A
// bank account may go below 0 (AK 3).
func TestCashNegative(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.opening(t, f.cash, 2026, 5000)
	income := f.book(t, f.income(f.cash, "2026-03-10", 10000))[0]
	f.book(t, f.expense(f.cash, "2026-03-12", 12000))
	entries := f.count(t, `SELECT count(*) FROM entries`)
	for _, tc := range []struct {
		name string
		fn   func() error
	}{
		{"backdated expense", func() error {
			_, err := f.s.BookEntries(ctx, []NewEntry{f.expense(f.cash, "2026-03-11", 4000)}, Source{Kind: SourceManual}, "sub-kasse")
			return err
		}},
		{"transfer out of the cash box", func() error {
			_, err := f.s.BookEntries(ctx, []NewEntry{{Kind: BookTransfer, AccountID: f.cash, ToAccountID: &f.bank, BookedOn: "2026-03-11",
				Text: "Einzahlung", AmountCents: 4000}}, Source{Kind: SourceManual}, "sub-kasse")
			return err
		}},
		{"reversal of a cash income", func() error {
			_, err := f.s.ReverseEntry(ctx, income.ID, "2026-03-11", "Falsch gezählt", "sub-kasse")
			return err
		}},
	} {
		err := tc.fn()
		var cn *CashNegativeError
		if !errors.Is(err, ErrCashNegative) || !errors.As(err, &cn) || cn.Day != "2026-03-12" || cn.AccountID != f.cash {
			t.Errorf("%s: %v", tc.name, err)
		}
		if n := f.count(t, `SELECT count(*) FROM entries`); n != entries {
			t.Errorf("%s: %d entries", tc.name, n)
		}
	}
	for _, acc := range []string{f.cash, f.bank} {
		want := map[string]int{f.cash: 3, f.bank: 1}[acc]
		if n, err := nextNumber(ctx, f.s.db, acc, 2026); err != nil || n != want {
			t.Errorf("next number %d %v", n, err)
		}
	}
	f.book(t, f.expense(f.bank, "2026-03-11", 999999))
	// The opening balance is locked once the account has entries.
	if _, err := f.s.SetOpening(ctx, f.cash, 2026, 900000, "sub-setup"); !errors.Is(err, ErrOpeningLocked) {
		t.Fatalf("opening: %v", err)
	}
	if _, err := f.s.SetOpening(ctx, f.cash, 2026, 5000, "sub-setup"); err != nil {
		t.Fatalf("same opening again: %v", err)
	}
}

// TestCashNegativeBatch: a batch whose sum takes the cash box below 0 on
// the day of its second input fails at index 1 and writes nothing (AK 4).
func TestCashNegativeBatch(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.opening(t, f.cash, 2026, 5000)
	batch := []NewEntry{f.income(f.bank, "2026-03-01", 100), f.expense(f.cash, "2026-03-05", 3000), f.expense(f.cash, "2026-03-04", 3000),
		f.income(f.cash, "2026-03-06", 10000)}
	_, err := f.s.BookEntries(ctx, batch, Source{Kind: SourceManual}, "sub-kasse")
	var ee *EntryError
	var cn *CashNegativeError
	if !errors.As(err, &ee) || ee.Index != 1 || !errors.Is(err, ErrCashNegative) || !errors.As(err, &cn) || cn.Day != "2026-03-05" {
		t.Fatalf("%v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM entries`) + f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'ENTRY_BOOKED'`); n != 0 {
		t.Fatalf("%d rows", n)
	}
	// In another order the batch is fine: only the days count.
	batch[1], batch[3] = batch[3], batch[1]
	batch[3].BookedOn = "2026-03-07"
	if _, err := f.s.BookEntries(ctx, batch, Source{Kind: SourceManual}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}

	// A batch over the turn of the year checks each year of the cash box:
	// 2027 has no opening balance, so its expense goes below 0.
	g, c := clockFixture(t, noon("2026-12-31"), Options{})
	g.opening(t, g.cash, 2026, 5000)
	c.set(noon("2027-01-10"))
	if _, err := g.s.OpenYear(ctx, 2027, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	_, err = g.s.BookEntries(ctx, []NewEntry{g.income(g.cash, "2026-12-30", 100), g.expense(g.cash, "2027-01-05", 300)},
		Source{Kind: SourceManual}, "sub-kasse")
	if !errors.As(err, &ee) || ee.Index != 1 || !errors.As(err, &cn) || cn.Day != "2027-01-05" {
		t.Fatalf("turn of the year: %v", err)
	}
	if n := g.count(t, `SELECT count(*) FROM entries`) + g.count(t, `SELECT count(*) FROM audit_log WHERE action = 'ENTRY_BOOKED'`); n != 0 {
		t.Fatalf("turn of the year: %d rows", n)
	}
}

// TestCashParallel: 20 expenses at once on a cash box holding 10 of them
// book exactly 10 (AK 4; run with -race).
func TestCashParallel(t *testing.T) {
	f := newFixture(t)
	f.opening(t, f.cash, 2026, 10*700)
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.s.BookEntries(context.Background(), []NewEntry{f.expense(f.cash, "2026-05-01", 700)}, Source{Kind: SourceManual}, "sub-kasse")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	refused := 0
	for err := range errs {
		switch {
		case errors.Is(err, ErrCashNegative):
			refused++
		case err != nil:
			t.Fatal(err)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM entries`); n != 10 || refused != 10 {
		t.Fatalf("%d booked, %d refused", n, refused)
	}
}

// TestRestore: with a marker newer than restore_ack (or a broken one)
// booking, reversing and booking a draft are ErrRestoreUnconfirmed, a
// draft is still saved; AckRestore checks its pairs, writes the floors
// and the next entry takes the floor, the gap is after_restore (AK 5, 6).
func TestRestore(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	f, _ := clockFixture(t, noon("2026-11-25"), Options{RestoredAtFile: marker})
	ctx := context.Background()
	first := f.book(t, f.income(f.bank, "2026-11-01", 100))[0]
	if err := os.WriteFile(marker, []byte("2026-11-20T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	draft, err := f.s.CreateDraft(ctx, f.bank, json.RawMessage(`{"text":"Miete"}`), "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	locked := func(name string) {
		t.Helper()
		if _, err := f.s.BookEntries(ctx, []NewEntry{f.income(f.bank, "2026-11-02", 100)}, Source{Kind: SourceManual}, "sub-kasse"); !errors.Is(err, ErrRestoreUnconfirmed) {
			t.Errorf("%s: book %v", name, err)
		}
		if _, err := f.s.ReverseEntry(ctx, first.ID, "2026-11-02", "Falsch", "sub-kasse"); !errors.Is(err, ErrRestoreUnconfirmed) {
			t.Errorf("%s: reverse %v", name, err)
		}
		if _, err := f.s.BookDraft(ctx, draft.ID, f.income(f.bank, "2026-11-02", 100), "sub-kasse", AnyAccount); !errors.Is(err, ErrRestoreUnconfirmed) {
			t.Errorf("%s: book draft %v", name, err)
		}
	}
	locked("marker")
	st, err := f.s.RestoreStatus(ctx)
	if err != nil || !st.Locked || st.RestoredAt == nil || len(st.NextNumbers) != 2 {
		t.Fatalf("%+v %v", st, err)
	}
	next := map[string]int{}
	for _, n := range st.NextNumbers {
		next[n.AccountID] = n.Next
	}
	if next[f.bank] != 2 || next[f.cash] != 1 {
		t.Fatalf("proposal %+v", st.NextNumbers)
	}
	pairs := []NextNumber{{AccountID: f.bank, Year: 2026, Next: 5}, {AccountID: f.cash, Year: 2026, Next: 1}}
	for _, tc := range []struct {
		name string
		at   string
		next []NextNumber
		want error
	}{
		{"missing pair", "2026-11-20T03:00:00Z", pairs[:1], ErrInvalid},
		{"extra pair", "2026-11-20T03:00:00Z", append(pairs[:2:2], NextNumber{AccountID: f.bank, Year: 2025, Next: 1}), ErrInvalid},
		{"twice the same pair", "2026-11-20T03:00:00Z", []NextNumber{pairs[0], pairs[0]}, ErrInvalid},
		{"below next", "2026-11-20T03:00:00Z", []NextNumber{{AccountID: f.bank, Year: 2026, Next: 1}, pairs[1]}, ErrInvalid},
		{"above MaxNumber", "2026-11-20T03:00:00Z", []NextNumber{{AccountID: f.bank, Year: 2026, Next: MaxNumber + 1}, pairs[1]}, ErrInvalid},
		{"other marker", "2026-11-19T03:00:00Z", pairs, ErrInvalid},
	} {
		if err := f.s.AckRestore(ctx, tc.at, tc.next, "sub-kasse"); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM number_floors`); n != 0 {
		t.Fatalf("floors %d", n)
	}
	if err := f.s.AckRestore(ctx, "2026-11-20T03:00:00Z", pairs, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.AckRestore(ctx, "2026-11-20T03:00:00Z", pairs, "sub-kasse"); !errors.Is(err, ErrRestoreNotPending) {
		t.Fatalf("twice: %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM number_floors WHERE prev_next = 2 AND floor = 5`); n != 1 {
		t.Fatalf("floor %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'RESTORE_ACK' AND object_id = 'settings' AND detail = 'CONFIRMED'`); n != 1 {
		t.Fatalf("audit %d", n)
	}
	got := f.book(t, f.income(f.bank, "2026-11-02", 100))[0]
	if got.Number != 5 || got.DocNo != "B-2026-0005" {
		t.Fatalf("%+v", got)
	}
	res, err := f.s.VerifyChain(ctx, 2026)
	if err != nil || res.State != ChainComplete || len(res.Gaps) != 1 || res.Gaps[0] != (NumberGap{AccountID: f.bank, From: 2, To: 4, AfterRestore: true}) {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := f.s.BookDraft(ctx, draft.ID, f.income(f.bank, "2026-11-02", 100), "sub-kasse", AnyAccount); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(marker, []byte("yesterday"), 0o600); err != nil {
		t.Fatal(err)
	}
	locked("broken marker")
	if err := f.s.AckRestore(ctx, "2026-11-20T03:00:00Z", pairs, "sub-kasse"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("broken: %v", err)
	}
}

// TestCovered: a gap counts as after a restore only when the floors cover
// all of it.
func TestCovered(t *testing.T) {
	ranges := []floorRange{{2, 5}, {5, 8}}
	for _, tc := range []struct {
		from, to int
		want     bool
	}{{2, 4, true}, {2, 7, true}, {3, 7, true}, {2, 8, false}, {1, 3, false}, {8, 9, false}} {
		if got := covered(tc.from, tc.to, ranges); got != tc.want {
			t.Errorf("%d–%d: %v", tc.from, tc.to, got)
		}
	}
}

// TestDraftPeriods: a cash draft goes the next day, a bank draft reminds
// from day 3 and goes on day 11; an update keeps the day of creation
// (AK 7, 8).
func TestDraftPeriods(t *testing.T) {
	f, c := clockFixture(t, noon("2026-11-10"), Options{})
	ctx := context.Background()
	payload := json.RawMessage(`{ "kind": "IN", "text": "Miete" }`)
	cash, err := f.s.CreateDraft(ctx, f.cash, payload, "sub-kasse")
	if err != nil || cash.ExpiresOn != "2026-11-10" || cash.Reminder || string(cash.Payload) != `{"kind":"IN","text":"Miete"}` {
		t.Fatalf("%+v %v", cash, err)
	}
	bank, err := f.s.CreateDraft(ctx, f.bank, payload, "sub-kasse")
	if err != nil || bank.ExpiresOn != "2026-11-20" {
		t.Fatalf("%+v %v", bank, err)
	}
	if _, err := f.s.CreateDraft(ctx, NewUUID(), payload, "sub-kasse"); !errors.Is(err, ErrUnknownAccount) {
		t.Fatalf("unknown account: %v", err)
	}
	for _, p := range []string{`[]`, `"x"`, `{`, `{"text":"` + string(make([]byte, MaxDraftPayload)) + `"}`} {
		if _, err := f.s.CreateDraft(ctx, f.bank, json.RawMessage(p), "sub-kasse"); !errors.Is(err, ErrInvalid) {
			t.Errorf("payload %.10q: %v", p, err)
		}
	}
	c.set(noon("2026-11-12"))
	if d, err := f.s.Draft(ctx, bank.ID); err != nil || d.Reminder {
		t.Fatalf("day 2: %+v %v", d, err)
	}
	if _, err := f.s.Draft(ctx, cash.ID); !errors.Is(err, ErrDraftNotFound) {
		t.Fatalf("cash next day: %v", err)
	}
	if _, err := f.s.UpdateDraft(ctx, cash.ID, f.cash, payload, AnyAccount); !errors.Is(err, ErrDraftNotFound) {
		t.Fatalf("update expired: %v", err)
	}
	if err := f.s.DeleteDraft(ctx, cash.ID, AnyAccount); !errors.Is(err, ErrDraftNotFound) {
		t.Fatalf("delete expired: %v", err)
	}
	c.set(noon("2026-11-13"))
	d, err := f.s.UpdateDraft(ctx, bank.ID, f.bank, json.RawMessage(`{"text":"Miete Dezember"}`), AnyAccount)
	if err != nil || !d.Reminder || d.ExpiresOn != "2026-11-20" || d.UpdatedAt == d.CreatedAt {
		t.Fatalf("day 3: %+v %v", d, err)
	}
	// Moved to the cash box, the draft ends on the day it was created.
	if _, err := f.s.UpdateDraft(ctx, bank.ID, f.cash, payload, AnyAccount); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Draft(ctx, bank.ID); !errors.Is(err, ErrDraftNotFound) {
		t.Fatalf("moved to cash: %v", err)
	}
	if n, err := f.s.PurgeDrafts(ctx); err != nil || n != 2 {
		t.Fatalf("purge %d %v", n, err)
	}
	if list, err := f.s.Drafts(ctx); err != nil || len(list) != 0 {
		t.Fatalf("%+v %v", list, err)
	}
	for range MaxDrafts {
		if _, err := f.s.CreateDraft(ctx, f.bank, payload, "sub-kasse"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.s.CreateDraft(ctx, f.bank, payload, "sub-kasse"); !errors.Is(err, ErrTooManyDrafts) {
		t.Fatalf("too many: %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action NOT IN ('YEAR_OPENED', 'ACCOUNT_CHANGED', 'CATEGORY_CHANGED', 'COST_CENTER_CHANGED')`); n != 0 {
		t.Fatalf("drafts wrote %d audit rows", n)
	}
}

// TestBookDraft: booking from a draft deletes it in the same
// transaction; a failed booking keeps it (AK 8).
func TestBookDraft(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	d, err := f.s.CreateDraft(ctx, f.cash, json.RawMessage(`{}`), "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.BookDraft(ctx, d.ID, f.expense(f.cash, "2026-11-25", 100), "sub-kasse", AnyAccount); !errors.Is(err, ErrCashNegative) {
		t.Fatalf("%v", err)
	}
	if _, err := f.s.Draft(ctx, d.ID); err != nil {
		t.Fatalf("draft lost: %v", err)
	}
	out, err := f.s.BookDraft(ctx, d.ID, f.income(f.cash, "2026-11-25", 100), "sub-kasse", AnyAccount)
	if err != nil || len(out) != 1 {
		t.Fatalf("%+v %v", out, err)
	}
	if _, err := f.s.Draft(ctx, d.ID); !errors.Is(err, ErrDraftNotFound) {
		t.Fatalf("draft kept: %v", err)
	}
	if _, err := f.s.BookDraft(ctx, d.ID, f.income(f.cash, "2026-11-25", 100), "sub-kasse", AnyAccount); !errors.Is(err, ErrDraftNotFound) {
		t.Fatalf("twice: %v", err)
	}
}

// TestDraftWithin: UpdateDraft, DeleteDraft and BookDraft act only on a
// draft on an account within takes, checked in their own transaction: a
// draft moved to another account after the caller looked is
// ErrDraftNotFound and stays as it is; nil takes no account.
func TestDraftWithin(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	onCash := func(id string) bool { return id == f.cash }
	d, err := f.s.CreateDraft(ctx, f.cash, json.RawMessage(`{"text":"Wechselgeld"}`), "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.UpdateDraft(ctx, d.ID, f.cash, json.RawMessage(`{}`), nil); !errors.Is(err, ErrDraftNotFound) {
		t.Fatalf("update with nil: %v", err)
	}
	// Moved to the bank account after a sub cash box of the cash box
	// checked it.
	if _, err := f.s.UpdateDraft(ctx, d.ID, f.bank, json.RawMessage(`{"text":"Bank"}`), AnyAccount); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.UpdateDraft(ctx, d.ID, f.cash, json.RawMessage(`{}`), onCash); !errors.Is(err, ErrDraftNotFound) {
		t.Fatalf("update: %v", err)
	}
	if err := f.s.DeleteDraft(ctx, d.ID, onCash); !errors.Is(err, ErrDraftNotFound) {
		t.Fatalf("delete: %v", err)
	}
	if _, err := f.s.BookDraft(ctx, d.ID, f.income(f.cash, "2026-11-25", 100), "sub-kasse", onCash); !errors.Is(err, ErrDraftNotFound) {
		t.Fatalf("book: %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM entries`); n != 0 {
		t.Fatalf("%d entries booked", n)
	}
	got, err := f.s.Draft(ctx, d.ID)
	if err != nil || got.AccountID != f.bank || string(got.Payload) != `{"text":"Bank"}` {
		t.Fatalf("draft changed: %+v %v", got, err)
	}
	// Back on the cash box it may.
	if _, err := f.s.UpdateDraft(ctx, d.ID, f.cash, json.RawMessage(`{}`), AnyAccount); err != nil {
		t.Fatal(err)
	}
	if err := f.s.DeleteDraft(ctx, d.ID, onCash); err != nil {
		t.Fatalf("delete own: %v", err)
	}
}

// TestPurge: on 2026-01-01 the entries, lines and floors of 2015 go with
// RECORDS_PURGED, those of 2016 stay; expired drafts and audit rows go; a
// second run deletes nothing. SQLite's date('now') is the real day, so
// the years are 2015/2016 instead of 2026/2027 of AK 9 (TestPurgeByDatabaseDay
// covers a clock ahead of the database).
func TestPurge(t *testing.T) {
	f, c := clockFixture(t, noon("2015-12-01"), Options{})
	ctx := context.Background()
	in := f.book(t, f.income(f.bank, "2015-11-01", 100), f.income(f.bank, "2015-11-02", 200))
	if _, err := f.s.ReverseEntry(ctx, in[0].ID, "2015-11-03", "Doppelt", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	c.set(noon("2016-06-01"))
	if _, err := f.s.OpenYear(ctx, 2016, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	f.book(t, f.income(f.bank, "2016-05-01", 300))
	for _, row := range []struct {
		year   int
		retain string
	}{{2015, "2025-12-31"}, {2016, "2026-12-31"}} {
		if _, err := f.s.db.Exec(`INSERT INTO number_floors (id, account_id, year, floor, prev_next, restored_at, set_at, retain_until)
			VALUES (?, ?, ?, 10, 5, '2016-05-01T00:00:00Z', '2016-05-02T00:00:00Z', ?)`, NewUUID(), f.cash, row.year, row.retain); err != nil {
			t.Fatal(err)
		}
	}
	c.set(noon("2025-12-31"))
	if _, err := f.s.CreateDraft(ctx, f.cash, json.RawMessage(`{}`), "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CreateDraft(ctx, f.bank, json.RawMessage(`{}`), "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if res, err := f.s.PurgeRecords(ctx); err != nil || res.Years != 0 {
		t.Fatalf("on the last day: %+v %v", res, err)
	}
	audit2015 := f.count(t, `SELECT count(*) FROM audit_log WHERE at < '2016'`)
	c.set(noon("2026-01-01"))
	res, err := f.s.PurgeRecords(ctx)
	if err != nil || res != (PurgeResult{Years: 1, Entries: 3, Lines: 3, Floors: 1}) {
		t.Fatalf("%+v %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM entries WHERE year = 2016`) + f.count(t, `SELECT count(*) FROM number_floors WHERE year = 2016`); n != 2 {
		t.Fatalf("2016: %d rows", n)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'RECORDS_PURGED' AND object_id = '2015' AND detail = 'DELETED'`); n != 1 {
		t.Fatalf("audit %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM fiscal_years`); n != 2 {
		t.Fatalf("years %d", n)
	}
	if n, err := f.s.PurgeDrafts(ctx); err != nil || n != 1 {
		t.Fatalf("drafts %d %v", n, err)
	}
	if n, err := f.s.PurgeAudit(ctx); err != nil || n != audit2015 || n == 0 {
		t.Fatalf("audit purged %d of %d: %v", n, audit2015, err)
	}
	if res, err := f.s.PurgeRecords(ctx); err != nil || res != (PurgeResult{}) {
		t.Fatalf("second run %+v %v", res, err)
	}
	if n, err := f.s.PurgeDrafts(ctx); err != nil || n != 0 {
		t.Fatalf("drafts again %d %v", n, err)
	}
	if res, err := f.s.VerifyChain(ctx, 2016); err != nil || res.State != ChainComplete || res.Count != 1 {
		t.Fatalf("%+v %v", res, err)
	}
}

// TestPurgeByDatabaseDay: with the clock on 2037-01-01 the entries of
// 2026 stay, because the database is still in its real day.
func TestPurgeByDatabaseDay(t *testing.T) {
	f, c := clockFixture(t, noon("2026-11-25"), Options{})
	f.book(t, f.income(f.bank, "2026-11-01", 100))
	c.set(noon("2037-01-01"))
	if res, err := f.s.PurgeRecords(context.Background()); err != nil || res.Years != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM entries`); n != 1 {
		t.Fatalf("%d", n)
	}
}

// TestSubjects: export names drafts and floors of the account, erase
// deletes its drafts, clears set_by_sub and keeps the entries.
func TestSubjects(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, []byte("2026-11-20T03:00:00Z"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, _ := clockFixture(t, noon("2026-11-25"), Options{RestoredAtFile: marker})
	ctx := context.Background()
	if err := f.s.AckRestore(ctx, "2026-11-20T03:00:00Z", []NextNumber{{AccountID: f.bank, Year: 2026, Next: 3}, {AccountID: f.cash, Year: 2026, Next: 1}}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	f.book(t, f.income(f.bank, "2026-11-25", 100))
	d, err := f.s.CreateDraft(ctx, f.bank, json.RawMessage(`{"text":"Hilde Muster"}`), "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CreateDraft(ctx, f.bank, json.RawMessage(`{}`), "sub-other"); err != nil {
		t.Fatal(err)
	}
	exp, err := f.s.ExportAccount(ctx, "sub-kasse")
	if err != nil || len(exp.Drafts) != 1 || exp.Drafts[0].ID != d.ID || len(exp.NumberFloorsSet) != 2 || len(exp.EntriesBooked) != 1 {
		t.Fatalf("%+v %v", exp, err)
	}
	if _, _, err := f.s.EraseAccount(ctx, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM drafts`); n != 1 {
		t.Fatalf("drafts %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM number_floors WHERE set_by_sub IS NOT NULL`); n != 0 {
		t.Fatalf("floors %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM entries WHERE created_by_sub = 'sub-kasse'`); n != 1 {
		t.Fatalf("entries %d", n)
	}
}
