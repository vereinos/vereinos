package store

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"
)

// emptyStore is a store without years, accounts or categories.
func emptyStore(t *testing.T) *Store {
	t.Helper()
	return open(t, filepath.Join(t.TempDir(), "finanzen.db"), Options{Now: func() time.Time { return today }})
}

func (s *Store) mustSetup(t *testing.T) Setup {
	t.Helper()
	got, err := s.Setup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestSetupSteps: without data no step is done and the state is open;
// each step counts on its own, read from the data (AK 3).
func TestSetupSteps(t *testing.T) {
	ctx := context.Background()
	if got := emptyStore(t).mustSetup(t); got != (Setup{State: SetupOpen}) || got.Steps.Done() != 0 {
		t.Fatalf("new: %+v", got)
	}
	account := func(s *Store, code, kind string) string {
		in := AccountInput{Code: code, Name: "Konto " + code, Kind: kind}
		if kind == KindCash {
			in.CashMode = ptr(CashLedger)
		}
		a, err := s.CreateAccount(ctx, in, "s")
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	year := func(s *Store) {
		if _, err := s.OpenYear(ctx, 2026, "s"); err != nil {
			t.Fatal(err)
		}
	}
	opening := func(s *Store, id string) {
		if _, err := s.SetOpening(ctx, id, 2026, 0, "s"); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name string
		do   func(s *Store)
		want SetupSteps
	}{
		{"year", year, SetupSteps{FiscalYear: true}},
		{"closed year only", func(s *Store) {
			year(s)
			if _, err := s.db.Exec(`UPDATE fiscal_years SET state = 'CLOSED'`); err != nil {
				t.Fatal(err)
			}
		}, SetupSteps{}},
		{"account without year", func(s *Store) { account(s, "B", KindBank) }, SetupSteps{}},
		{"account without opening", func(s *Store) { year(s); account(s, "B", KindBank) }, SetupSteps{FiscalYear: true}},
		{"account with opening 0", func(s *Store) { year(s); opening(s, account(s, "B", KindBank)) },
			SetupSteps{FiscalYear: true, Accounts: true}},
		{"second account without opening", func(s *Store) {
			year(s)
			opening(s, account(s, "B", KindBank))
			account(s, "K", KindCash)
		}, SetupSteps{FiscalYear: true}},
		{"second account deactivated", func(s *Store) {
			year(s)
			opening(s, account(s, "B", KindBank))
			id := account(s, "K", KindCash)
			if _, err := s.PatchAccount(ctx, id, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}}, "s"); err != nil {
				t.Fatal(err)
			}
		}, SetupSteps{FiscalYear: true, Accounts: true}},
		{"only account deactivated", func(s *Store) {
			year(s)
			id := account(s, "B", KindBank)
			opening(s, id)
			if _, err := s.PatchAccount(ctx, id, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}}, "s"); err != nil {
				t.Fatal(err)
			}
		}, SetupSteps{FiscalYear: true}},
		{"opening in an older year only", func(s *Store) {
			if _, err := s.OpenYear(ctx, 2025, "s"); err != nil {
				t.Fatal(err)
			}
			id := account(s, "B", KindBank)
			if _, err := s.SetOpening(ctx, id, 2025, 100, "s"); err != nil {
				t.Fatal(err)
			}
			year(s)
		}, SetupSteps{FiscalYear: true}},
		{"category", func(s *Store) {
			if _, err := s.CreateCategory(ctx, CategoryInput{Key: "donations", NameDe: "Spenden", Direction: DirIn, DefaultArea: "IDEELL"}, "s"); err != nil {
				t.Fatal(err)
			}
		}, SetupSteps{Categories: true}},
		{"template", func(s *Store) {
			if _, err := s.ApplyTemplate(ctx, "SPORT", "s"); err != nil {
				t.Fatal(err)
			}
		}, SetupSteps{Categories: true}},
		{"cost centre only", func(s *Store) {
			if _, err := s.CreateCostCenter(ctx, CostCenterInput{Name: "Sommerfest"}, "s"); err != nil {
				t.Fatal(err)
			}
		}, SetupSteps{}},
		{"settings with small business", func(s *Store) {
			if _, _, err := s.PutSettings(ctx, SettingsInput{SmallBusiness: ptr(true)}, "s"); err != nil {
				t.Fatal(err)
			}
		}, SetupSteps{Settings: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := emptyStore(t)
			tc.do(s)
			got := s.mustSetup(t)
			if got.State != SetupOpen || got.Steps != tc.want {
				t.Fatalf("%+v, want %+v", got, tc.want)
			}
			if (got.Year != nil) != tc.want.FiscalYear {
				t.Fatalf("year %v", got.Year)
			}
		})
	}
	// The default small_business alone does not count.
	if st, err := emptyStore(t).Settings(ctx); err != nil || !st.SmallBusiness || st.UpdatedAt != nil {
		t.Fatalf("defaults %+v %v", st, err)
	}
}

// TestSetupBooked: an account booked in the year without an opening
// balance counts as done, since its opening is locked (AK 3).
func TestSetupBooked(t *testing.T) {
	f := newFixture(t)
	// newFixture: B and K without opening balances.
	if got := f.s.mustSetup(t); got.Steps.Accounts {
		t.Fatalf("without openings: %+v", got)
	}
	f.book(t, f.income(f.bank, "2026-03-01", 500))
	if got := f.s.mustSetup(t); got.Steps.Accounts {
		t.Fatalf("K still lacks its opening: %+v", got)
	}
	f.opening(t, f.cash, 2026, 0)
	got := f.s.mustSetup(t)
	if !got.Steps.Accounts || got.Year == nil || *got.Year != 2026 {
		t.Fatalf("booked bank and cash with opening: %+v", got)
	}
	list, err := f.s.Accounts(context.Background(), 2026)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range list {
		if a.OpeningLocked != (a.ID == f.bank) {
			t.Errorf("%s locked %v", a.Code, a.OpeningLocked)
		}
	}
	list, err = f.s.Accounts(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range list {
		if a.OpeningLocked {
			t.Errorf("%s locked without a year", a.Code)
		}
	}
}

func TestPutSetupState(t *testing.T) {
	ctx := context.Background()
	c, clk := clockFixture(t, today, Options{})
	s := c.s
	for _, state := range []string{SetupOpen, "", "DONE", "unknown"} {
		if _, err := s.PutSetupState(ctx, state); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v, want ErrInvalid", state, err)
		}
	}
	if n := c.count(t, `SELECT count(*) FROM setup`); n != 0 {
		t.Fatalf("a refused state wrote %d rows", n)
	}
	audits := c.count(t, `SELECT count(*) FROM audit_log`)
	updated := func() string {
		var at string
		if err := s.db.QueryRow(`SELECT updated_at FROM setup WHERE id = 1`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	for _, state := range []string{SetupLater, SetupDismissed, SetupDone, SetupLater} {
		clk.set(clk.Now().Add(time.Hour))
		got, err := s.PutSetupState(ctx, state)
		if err != nil || got.State != state {
			t.Fatalf("%s: %+v %v", state, got, err)
		}
		at := updated()
		clk.set(clk.Now().Add(time.Hour))
		again, err := s.PutSetupState(ctx, state)
		if err != nil || again.State != got.State || again.Steps != got.Steps {
			t.Fatalf("%s again: %+v %v, want %+v", state, again, err, got)
		}
		if updated() != at {
			t.Errorf("%s again changed updated_at", state)
		}
		if read := s.mustSetup(t); read.State != state {
			t.Fatalf("%s read: %+v", state, read)
		}
	}
	if n := c.count(t, `SELECT count(*) FROM setup`); n != 1 {
		t.Fatalf("rows %d", n)
	}
	if n := c.count(t, `SELECT count(*) FROM audit_log`); n != audits {
		t.Fatalf("the state wrote %d audit rows", n-audits)
	}
}

// TestSetupChecks: the table takes only the row 1 and the four states
// (AK 5).
func TestSetupChecks(t *testing.T) {
	s := emptyStore(t)
	for _, q := range []string{
		`INSERT INTO setup (id, state, updated_at) VALUES (2, 'open', 'x')`,
		`INSERT INTO setup (id, state, updated_at) VALUES (1, 'finished', 'x')`,
		`INSERT INTO setup (id, state, updated_at) VALUES (1, NULL, 'x')`,
		`INSERT INTO setup (id, state, updated_at) VALUES (1, 'open', NULL)`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
	for _, state := range []string{SetupOpen, SetupLater, SetupDismissed, SetupDone} {
		if _, err := s.db.Exec(`INSERT INTO setup (id, state, updated_at) VALUES (1, ?, 'x') ON CONFLICT (id) DO UPDATE SET state = excluded.state`, state); err != nil {
			t.Errorf("%s: %v", state, err)
		}
	}
}

// TestMigration0005: a database at 0004 with settings, a year, accounts,
// an opening balance, entries and a draft keeps them; the chain stays
// complete and the wizard is open with its steps read from the data
// (AK 5).
func TestMigration0005(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "finanzen.db")
	old := fstest.MapFS{}
	for _, name := range []string{"0001_init.sql", "0002_categories.sql", "0003_entries.sql", "0004_drafts_floors.sql"} {
		raw, err := fs.ReadFile(migrationFiles, "migrations/"+name)
		if err != nil {
			t.Fatal(err)
		}
		old["migrations/"+name] = &fstest.MapFile{Data: raw}
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	bank, cash, draft := NewUUID(), NewUUID(), NewUUID()
	for _, q := range []string{
		`INSERT INTO settings (id, created_at, updated_at) VALUES (1, '2026-01-01T00:00:00.000000Z', '2026-01-02T00:00:00.000000Z')`,
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2026, 'OPEN', '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO accounts (id, code, name, kind, created_at) VALUES ('` + bank + `', 'B', 'Girokonto', 'BANK', '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO accounts (id, code, name, kind, cash_mode, created_at) VALUES ('` + cash + `', 'K', 'Barkasse', 'CASH', 'LEDGER', '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO opening_balances (account_id, year, amount_cents, source, set_at) VALUES ('` + cash + `', 2026, 5000, 'MANUAL', '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO drafts (id, account_id, payload, created_at, updated_at, retain_until) VALUES ('` + draft + `', '` + cash + `', '{}',
			'2026-11-25T10:00:00.000000Z', '2026-11-25T10:00:00.000000Z', '2026-11-25')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%v: %s", err, q)
		}
	}
	// A transfer from the bank to the cash box, written as insertEntry
	// does: the bank is booked without an opening balance.
	prev := ChainStart(2026)
	pair := NewUUID()
	var last Entry
	for i, acc := range []string{bank, cash} {
		kind, code := KindTransferOut, "B"
		if i == 1 {
			kind, code = KindTransferIn, "K"
		}
		e := Entry{ID: NewUUID(), AccountID: acc, Year: 2026, Number: 1, ChainSeq: i + 1, BookedOn: "2026-01-02", Kind: kind,
			AmountCents: 100, Text: "Bareinzahlung", TransferPairID: &pair, Source: SourceManual, CreatedAt: "2026-01-02T10:00:00.000000Z",
			PrevHash: prev, RetainUntil: "2036-12-31", Lines: []Line{}, DocNo: code + "-2026-0001"}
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
	f := fixture{s: s}
	if n := f.count(t, `SELECT max(version) FROM schema_migrations`); n != latestVersion(t) {
		t.Fatalf("version %d", n)
	}
	for table, want := range map[string]int{"accounts": 2, "opening_balances": 1, "entries": 2, "drafts": 1, "settings": 1, "setup": 0} {
		if n := f.count(t, `SELECT count(*) FROM `+table); n != want {
			t.Errorf("%s: %d rows, want %d", table, n, want)
		}
	}
	res, err := s.VerifyChain(ctx, 2026)
	if err != nil || res.State != ChainComplete || res.Head != last.Hash || res.Count != 2 {
		t.Fatalf("chain %+v %v", res, err)
	}
	got := s.mustSetup(t)
	if got.State != SetupOpen || got.Steps != (SetupSteps{FiscalYear: true, Accounts: true, Settings: true}) || got.Year == nil || *got.Year != 2026 {
		t.Fatalf("setup %+v", got)
	}
	var check string
	if err := s.db.QueryRow(`PRAGMA integrity_check`).Scan(&check); err != nil || check != "ok" {
		t.Fatalf("integrity %s %v", check, err)
	}
}
