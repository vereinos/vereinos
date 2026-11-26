package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// today is the clock of these tests: noon of 2026-11-25 in Berlin.
var today = time.Date(2026, 11, 25, 11, 0, 0, 0, time.UTC)

// fixture is a store with the year 2026 open, the bank account B and the
// cash box K, and the categories and cost centres of F1a-ii written by
// SQL (seedCatalog).
type fixture struct {
	s          *Store
	bank, cash string
	// in, out and both are categories of that direction; cc a cost centre.
	in, out, both, cc string
}

// seedCatalog creates categories of each direction and a cost centre
// through the store of F1a-ii.
func seedCatalog(t *testing.T, s *Store) (in, out, both, cc string) {
	t.Helper()
	ctx := context.Background()
	ids := map[string]string{}
	for _, c := range []CategoryInput{
		{Key: "donations", NameDe: "Spenden", Direction: DirIn, DefaultArea: "IDEELL"},
		{Key: "insurance", NameDe: "Versicherungen", Direction: DirOut, DefaultArea: "IDEELL"},
		{Key: "cash_difference", NameDe: "Kassendifferenz", Direction: DirBoth, DefaultArea: "IDEELL"},
	} {
		got, err := s.CreateCategory(ctx, c, "sub-setup")
		if err != nil {
			t.Fatal(err)
		}
		ids[c.Direction] = got.ID
	}
	c, err := s.CreateCostCenter(ctx, CostCenterInput{Name: "Sommerfest"}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	return ids[DirIn], ids[DirOut], ids[DirBoth], c.ID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	s := open(t, filepath.Join(t.TempDir(), "finanzen.db"), Options{Now: func() time.Time { return today }})
	ctx := context.Background()
	if _, err := s.OpenYear(ctx, 2026, "sub-setup"); err != nil {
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
	return f
}

func ptr[T any](v T) *T { return &v }

// income is an income of cents on day on account with one line.
func (f fixture) income(account, day string, cents int64) NewEntry {
	return NewEntry{Kind: BookIn, AccountID: account, BookedOn: day, Text: "Spende",
		Lines: []NewLine{{Area: "IDEELL", CategoryID: f.in, AmountCents: cents}}}
}

func (f fixture) book(t *testing.T, in ...NewEntry) []Entry {
	t.Helper()
	out, err := f.s.BookEntries(context.Background(), in, Source{Kind: SourceManual}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (f fixture) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := f.s.db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestMigrateToEntries: a database of F1a-ii with an account migrates to
// 0003 and keeps its data; then the triggers and CHECKs of entries and
// entry_lines hold (AK 1).
func TestMigrateToEntries(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "finanzen.db")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	for _, name := range []string{"migrations/0001_init.sql", "migrations/0002_categories.sql"} {
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: body}
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	accountID := NewUUID()
	for _, q := range []string{
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2010, 'OPEN', '2010-01-01T00:00:00.000000Z'), (2026, 'OPEN', '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO accounts (id, code, name, kind, created_at) VALUES ('` + accountID + `', 'B', 'Girokonto', 'BANK', '2026-01-01T00:00:00.000000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	s := open(t, path, Options{Now: func() time.Time { return today }})
	in, _, _, _ := seedCatalog(t, s)
	f := fixture{s: s, bank: accountID, in: in}
	if n := f.count(t, `SELECT max(version) FROM schema_migrations`); n != latestVersion(t) {
		t.Fatalf("version %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM accounts WHERE id = ? AND code = 'B'`, accountID); n != 1 {
		t.Fatal("account lost")
	}

	// raw writes an entry of year with retain_until by SQL, hashes need
	// only the form.
	hash := strings.Repeat("a", 64)
	raw := func(id string, year, number int, docNo, kind string, pair, source, importID any, retain string) error {
		_, err := s.db.Exec(`INSERT INTO entries (id, account_id, year, number, doc_no, chain_seq, booked_on, kind, amount_cents, text,
				transfer_pair_id, source, import_id, created_at, prev_hash, hash, retain_until)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 100, 'Text', ?, ?, ?, '2026-01-01T00:00:00.000000Z', ?, ?, ?)`,
			id, accountID, year, number, docNo, number, fmt.Sprintf("%04d-03-01", year), kind, pair, source, importID, hash, hash, retain)
		return err
	}
	oldID := NewUUID()
	if err := raw(oldID, 2010, 1, "B-2010-0001", KindIn, nil, SourceManual, nil, "2020-12-31"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO entry_lines (entry_id, line_no, area, category_id, amount_cents) VALUES (?, 1, 'IDEELL', ?, 100)`, oldID, in); err != nil {
		t.Fatal(err)
	}
	entries := f.book(t, f.income(accountID, "2026-03-01", 100))
	cur := entries[0].ID

	for _, tc := range []struct {
		name string
		q    string
		args []any
		ok   bool
	}{
		{"update entry", `UPDATE entries SET text = 'anders' WHERE id = ?`, []any{cur}, false},
		{"update old entry", `UPDATE entries SET created_by_sub = NULL WHERE id = ?`, []any{oldID}, false},
		{"update line", `UPDATE entry_lines SET area = 'WGB' WHERE entry_id = ?`, []any{cur}, false},
		{"delete line before retain_until", `DELETE FROM entry_lines WHERE entry_id = ?`, []any{cur}, false},
		{"delete entry before retain_until", `DELETE FROM entries WHERE id = ?`, []any{cur}, false},
		{"delete line after retain_until", `DELETE FROM entry_lines WHERE entry_id = ?`, []any{oldID}, true},
		{"delete entry after retain_until", `DELETE FROM entries WHERE id = ?`, []any{oldID}, true},
	} {
		_, err := s.db.Exec(tc.q, tc.args...)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}

	pair := NewUUID()
	for _, tc := range []struct {
		name                   string
		number                 int
		docNo, kind            string
		pair, source, importID any
		ok                     bool
	}{
		{"import without import_id", 10, "B-2026-0010", KindIn, nil, SourceImport, nil, false},
		{"manual with import_id", 11, "B-2026-0011", KindIn, nil, SourceManual, NewUUID(), false},
		{"import with import_id", 12, "B-2026-0012", KindIn, nil, SourceImport, NewUUID(), true},
		{"transfer without pair", 13, "B-2026-0013", KindTransferOut, nil, SourceManual, nil, false},
		{"income with pair", 14, "B-2026-0014", KindIn, NewUUID(), SourceManual, nil, false},
		{"transfer with pair", 15, "B-2026-0015", KindTransferOut, pair, SourceManual, nil, true},
		{"second half of the same kind", 16, "B-2026-0016", KindTransferOut, pair, SourceManual, nil, false},
		{"doc_no of another number", 17, "B-2026-0018", KindIn, nil, SourceManual, nil, false},
		{"doc_no of another year", 19, "B-2025-0019", KindIn, nil, SourceManual, nil, false},
		{"doc_no without code", 20, "-2026-0020", KindIn, nil, SourceManual, nil, false},
		{"unknown kind", 21, "B-2026-0021", "GIFT", nil, SourceManual, nil, false},
	} {
		err := raw(NewUUID(), 2026, tc.number, tc.docNo, tc.kind, tc.pair, tc.source, tc.importID, "2036-12-31")
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}

	if _, err := s.db.Exec(`UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2026`); err != nil {
		t.Fatal(err)
	}
	if err := raw(NewUUID(), 2026, 30, "B-2026-0030", KindIn, nil, SourceManual, nil, "2036-12-31"); err == nil {
		t.Error("insert into a closed year")
	}
	if _, err := s.db.Exec(`INSERT INTO entry_lines (entry_id, line_no, area, category_id, amount_cents) VALUES (?, 2, 'IDEELL', ?, 100)`, cur, in); err == nil {
		t.Error("line into a closed year")
	}
}

// TestBookEntriesBatch: a batch with a bad third booking writes nothing
// and names index 2; an IMPORT batch marks every entry (AK 8).
func TestBookEntriesBatch(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	batch := []NewEntry{
		f.income(f.bank, "2026-01-02", 100), f.income(f.bank, "2026-01-03", 200), f.income(f.bank, "2026-01-04", 0),
		f.income(f.cash, "2026-01-05", 300), {Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.cash, BookedOn: "2026-01-06", Text: "Bar", AmountCents: 50},
	}
	_, err := f.s.BookEntries(ctx, batch, Source{Kind: SourceManual}, "sub-kasse")
	var ee *EntryError
	if !errors.As(err, &ee) || ee.Index != 2 || !errors.Is(err, ErrInvalid) {
		t.Fatalf("%v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM entries`) + f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'ENTRY_BOOKED'`); n != 0 {
		t.Fatalf("%d rows written", n)
	}
	if n, err := nextNumber(ctx, f.s.db, f.bank, 2026); err != nil || n != 1 {
		t.Fatalf("next number %d %v", n, err)
	}

	batch[2] = f.income(f.bank, "2026-01-04", 150)
	importID := NewUUID()
	out, err := f.s.BookEntries(ctx, batch, Source{Kind: SourceImport, ImportID: importID}, "sub-kasse")
	if err != nil || len(out) != 6 {
		t.Fatalf("%d %v", len(out), err)
	}
	for _, e := range out {
		if e.Source != SourceImport || e.ImportID == nil || *e.ImportID != importID {
			t.Fatalf("%+v", e)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'ENTRY_BOOKED' AND detail = 'IMPORT'`); n != 6 {
		t.Fatalf("audit rows %d", n)
	}
	for _, tc := range []struct {
		src Source
		n   int
	}{
		{Source{Kind: SourceImport}, 1}, {Source{Kind: SourceImport, ImportID: "nope"}, 1}, {Source{Kind: SourceManual, ImportID: importID}, 1},
		{Source{Kind: "BANK"}, 1}, {Source{Kind: SourceManual}, 0}, {Source{Kind: SourceManual}, MaxBatch + 1},
	} {
		in := make([]NewEntry, tc.n)
		for i := range in {
			in[i] = f.income(f.bank, "2026-02-01", 1)
		}
		if _, err := f.s.BookEntries(ctx, in, tc.src, "sub-kasse"); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v × %d: %v", tc.src, tc.n, err)
		}
	}
}

// TestNumbersParallel: 20 bookings at once on one account get exactly the
// numbers 1 to 20 (AK 5; run with -race).
func TestNumbersParallel(t *testing.T) {
	f := newFixture(t)
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.s.BookEntries(context.Background(), []NewEntry{f.income(f.cash, "2026-05-01", 100)}, Source{Kind: SourceManual}, "sub-kasse")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	list, more, err := f.s.Entries(context.Background(), f.cash, 2026, 0, 500)
	if err != nil || more || len(list) != 20 {
		t.Fatalf("%d %v %v", len(list), more, err)
	}
	for i, e := range list {
		if e.Number != i+1 || e.DocNo != fmt.Sprintf("K-2026-%04d", i+1) || e.ChainSeq != i+1 {
			t.Fatalf("%d: %+v", i, e)
		}
	}
	if res, err := f.s.VerifyChain(context.Background(), 2026); err != nil || res.State != ChainComplete || res.Count != 20 {
		t.Fatalf("%+v %v", res, err)
	}
}

// TestChainVector fixes ChainStart and the hash of an example entry: a
// change of chainRecord or its encoding breaks every existing chain (AK 7).
func TestChainVector(t *testing.T) {
	if got := ChainStart(2026); got != chainStart2026 {
		t.Fatalf("ChainStart(2026) = %s", got)
	}
	cc := "6f1f3c1e-2b9a-4c55-9d0e-1a2b3c4d5e6f"
	e := Entry{
		ID: "0b6c0c58-3f0e-4f5e-8c3a-0d2b1e7a9c41", Year: 2026, ChainSeq: 1, AccountID: "9a7d1e0c-5b2f-4a8e-b1c3-2d4e6f8a0b1c",
		Number: 1, DocNo: "K1-2026-0001", BookedOn: "2026-03-14", Kind: KindIn, AmountCents: 12550, Text: "Kuchenverkauf <Sommerfest> & Spende",
		Source: SourceManual, CreatedAt: "2026-03-14T17:02:03.000000Z", PrevHash: ChainStart(2026),
		Lines: []Line{
			{LineNo: 1, Area: "WGB", CategoryID: "3c9e7f1a-0d2b-4e6c-8a1f-5b7d9e0c2a4f", AmountCents: 10050},
			{LineNo: 2, Area: "IDEELL", CategoryID: "7e1a3c5d-9b0f-4d2e-a6c8-1f3b5d7e9a0c", CostCenterID: &cc, AmountCents: 2500},
		},
	}
	if got := entryHash(e); got != exampleEntryHash {
		t.Fatalf("hash %s", got)
	}
}

const (
	chainStart2026   = "abf37875c84d322731b4c7bb364ef0990d7ea1fe4d1ec0c6758290da16d10ebf"
	exampleEntryHash = "07908e55839e397f6c65aa8d089e7ff32415cff4dc8b97b06dd8f46882c497f3"
)

// TestVerifyChain: after bookings, a transfer and a reversal on two
// accounts the chain is complete with head = last hash; a change of an
// amount or of the area of a line, or a deleted entry, breaks it at that
// entry, and the deleted number shows as a gap (AK 7).
func TestVerifyChain(t *testing.T) {
	for _, tc := range []struct {
		name   string
		tamper []string
		broken int
		gaps   int
	}{
		{"untouched", nil, 0, 0},
		{"amount", []string{`DROP TRIGGER entries_immutable`, `UPDATE entries SET amount_cents = 1 WHERE chain_seq = 3`}, 3, 0},
		{"area", []string{`DROP TRIGGER entry_lines_immutable`, `UPDATE entry_lines SET area = 'VV' WHERE entry_id = (SELECT id FROM entries WHERE chain_seq = 2)`}, 2, 0},
		{"deleted", []string{`DROP TRIGGER entries_retained`, `DROP TRIGGER entry_lines_retained`,
			`DELETE FROM entry_lines WHERE entry_id = (SELECT id FROM entries WHERE chain_seq = 2)`, `DELETE FROM entries WHERE chain_seq = 2`}, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			ctx := context.Background()
			f.book(t, f.income(f.bank, "2026-02-01", 100), f.income(f.bank, "2026-02-02", 200), f.income(f.cash, "2026-02-03", 300),
				NewEntry{Kind: BookTransfer, AccountID: f.cash, ToAccountID: &f.bank, BookedOn: "2026-02-04", Text: "Einzahlung", AmountCents: 300},
				f.income(f.bank, "2026-02-05", 400))
			rev, err := f.s.ReverseEntry(ctx, mustFirst(t, f, f.bank, 4).ID, "2026-02-06", "Doppelt gebucht", "sub-kasse")
			if err != nil || len(rev) != 1 {
				t.Fatalf("%v", err)
			}
			for _, q := range tc.tamper {
				if _, err := f.s.db.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			res, err := f.s.VerifyChain(ctx, 2026)
			if err != nil {
				t.Fatal(err)
			}
			if tc.broken == 0 {
				if res.State != ChainComplete || res.BrokenAt != nil || res.Count != 7 || res.Head != rev[0].Hash || len(res.Gaps) != 0 {
					t.Fatalf("%+v", res)
				}
				return
			}
			if res.State != ChainBroken || res.BrokenAt == nil || *res.BrokenAt != tc.broken || len(res.Gaps) != tc.gaps {
				t.Fatalf("%+v", res)
			}
			if tc.gaps == 1 && res.Gaps[0] != (NumberGap{AccountID: f.bank, From: 2, To: 2}) {
				t.Fatalf("gaps %+v", res.Gaps)
			}
		})
	}
	f := newFixture(t)
	if res, err := f.s.VerifyChain(context.Background(), 2026); err != nil || res.State != ChainComplete || res.Count != 0 || res.Head != ChainStart(2026) {
		t.Fatalf("empty %+v %v", res, err)
	}
	if _, err := f.s.VerifyChain(context.Background(), 2030); !errors.Is(err, ErrYearNotFound) {
		t.Fatalf("%v", err)
	}
}

// mustFirst returns the entry number n of account in 2026.
func mustFirst(t *testing.T, f fixture, account string, n int) Entry {
	t.Helper()
	list, _, err := f.s.Entries(context.Background(), account, 2026, n-1, 1)
	if err != nil || len(list) != 1 {
		t.Fatalf("%v", err)
	}
	return list[0]
}
