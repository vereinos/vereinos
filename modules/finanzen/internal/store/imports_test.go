package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/importcsv"
)

// TestImportLimitsAgree: the limits importcsv copies are those of the
// store.
func TestImportLimitsAgree(t *testing.T) {
	if importcsv.MaxAmountCents != MaxEntryCents || importcsv.MaxText != MaxEntryText || !slices.Equal(importcsv.Areas, Areas) {
		t.Fatal("importcsv and store disagree")
	}
}

// importFixture is a store with 2025 open, the cash box K with 100,00 and
// the bank B with 0 opening, and the categories of newFixture.
func importFixture(t *testing.T) fixture {
	t.Helper()
	s := open(t, filepath.Join(t.TempDir(), "finanzen.db"), Options{Now: func() time.Time { return today }})
	ctx := context.Background()
	if _, err := s.OpenYear(ctx, 2025, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	f := fixture{s: s}
	for _, a := range []AccountInput{{Code: "B", Name: "Girokonto", Kind: KindBank}, {Code: "K", Name: "Barkasse", Kind: KindCash, CashMode: ptr(CashLedger)}} {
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
	f.opening(t, f.cash, 2025, 10_000)
	f.opening(t, f.bank, 2025, 0)
	return f
}

// importInput is two incomes and a transfer of a file, with the stated
// balances they give.
func (f fixture) importInput(commit bool) ImportInput {
	sum := sha256.Sum256([]byte("file"))
	return ImportInput{Year: 2025, FileSHA256: hex.EncodeToString(sum[:]), Rows: 4, Skipped: 1, Commit: commit,
		Items: []importcsv.Item{
			{Line: 2, BookedOn: "2025-03-01", Kind: importcsv.KindIn, AccountID: f.cash, AmountCents: 500, Text: "Spende", CategoryID: f.in},
			{Line: 3, BookedOn: "2025-02-01", Kind: importcsv.KindTransferOut, AccountID: f.cash, CounterAccountID: f.bank, AmountCents: 2_000, Text: "Einzahlung"},
			{Line: 4, BookedOn: "2025-02-01", Kind: importcsv.KindOut, AccountID: f.bank, AmountCents: 300, Text: "Versicherung", CategoryID: f.out, Area: "VV", CostCenterID: f.cc},
		},
		EndBalances: map[string]int64{f.cash: 8_500, f.bank: 1_700}}
}

// TestImportStore: a preview writes nothing and fills the default area;
// a commit books by day and line, numbers per account, one row of
// imports and IMPORT_DONE; the same file again is AlreadyImportedError
// (AK 7, 10).
func TestImportStore(t *testing.T) {
	ctx := context.Background()
	f := importFixture(t)
	p, err := f.s.Import(ctx, f.importInput(false), "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Errors) != 0 || len(p.Items) != 3 || p.Items[0].Area != "IDEELL" || p.Items[2].Area != "VV" || p.ImportID != "" || len(p.Accounts) != 2 {
		t.Fatalf("preview %+v", p)
	}
	for _, q := range []string{`SELECT count(*) FROM entries`, `SELECT count(*) FROM imports`, `SELECT count(*) FROM audit_log WHERE action IN ('ENTRY_BOOKED', 'IMPORT_DONE')`} {
		if n := f.count(t, q); n != 0 {
			t.Fatalf("%s: %d", q, n)
		}
	}
	out, err := f.s.Import(ctx, f.importInput(true), "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if out.Entries != 4 || out.Transfers != 1 || out.ImportID == "" {
		t.Fatalf("commit %+v", out)
	}
	got := f.str(t, `SELECT group_concat(doc_no || ' ' || booked_on || ' ' || kind, ', ') FROM (SELECT * FROM entries ORDER BY chain_seq)`)
	if got != "K-2025-0001 2025-02-01 TRANSFER_OUT, B-2025-0001 2025-02-01 TRANSFER_IN, B-2025-0002 2025-02-01 OUT, K-2025-0002 2025-03-01 IN" {
		t.Fatalf("entries %s", got)
	}
	if n := f.count(t, `SELECT count(*) FROM imports WHERE id = ? AND entry_count = 4 AND row_count = 4 AND skipped_count = 1`, out.ImportID); n != 1 {
		t.Fatal("imports row")
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'IMPORT_DONE' AND object_id = ?`, out.ImportID); n != 1 {
		t.Fatal("IMPORT_DONE")
	}
	_, err = f.s.Import(ctx, f.importInput(true), "sub-kasse")
	var already *AlreadyImportedError
	if !errors.As(err, &already) || already.ImportID != out.ImportID || !errors.Is(err, ErrAlreadyImported) {
		t.Fatalf("again: %v", err)
	}
	if _, err := f.s.db.Exec(`UPDATE imports SET row_count = 2`); err == nil {
		t.Fatal("imports changed")
	}
	if _, err := f.s.db.Exec(`DELETE FROM imports`); err == nil {
		t.Fatal("imports deleted")
	}
	ok, err := f.s.ImportsBy(ctx, "sub-kasse")
	if err != nil || !ok {
		t.Fatalf("ImportsBy %v %v", ok, err)
	}
	list, err := f.s.Imports(ctx, 2025)
	if err != nil || len(list) != 1 || list[0].EntryCount != 4 {
		t.Fatalf("Imports %+v %v", list, err)
	}
	exp, err := f.s.ExportAccount(ctx, "sub-kasse")
	if err != nil || len(exp.Imports) != 1 || exp.Imports[0].ID != out.ImportID {
		t.Fatalf("export %+v %v", exp.Imports, err)
	}
}

// TestImportStoreErrors: errors of the database on rows, a blocked file,
// a mismatch and an empty import; nothing is written (AK 8, 9).
func TestImportStoreErrors(t *testing.T) {
	ctx := context.Background()
	f := importFixture(t)
	in := f.importInput(true)
	in.Items[0].CategoryID = f.out
	in.Items[2].CostCenterID = "nope"
	_, err := f.s.Import(ctx, in, "sub-kasse")
	var bad *ImportInvalidError
	if !errors.As(err, &bad) || len(bad.Errors) != 2 || bad.Errors[0].Code != CodeCategoryDirection || bad.Errors[1].Code != CodeUnknownCostCenter {
		t.Fatalf("errors %v %+v", err, bad)
	}
	in = f.importInput(true)
	in.Blocked = true
	if _, err := f.s.Import(ctx, in, "sub-kasse"); !errors.Is(err, ErrImportInvalid) {
		t.Fatalf("blocked %v", err)
	}
	in = f.importInput(true)
	in.EndBalances[f.bank] = 1_701
	var mismatch *EndBalanceMismatchError
	if _, err := f.s.Import(ctx, in, "sub-kasse"); !errors.As(err, &mismatch) || len(mismatch.Accounts) != 2 {
		t.Fatalf("mismatch %v", err)
	}
	in = f.importInput(true)
	in.Items = nil
	if _, err := f.s.Import(ctx, in, "sub-kasse"); !errors.As(err, &bad) || bad.Errors[0].Code != importcsv.CodeNoEntries {
		t.Fatalf("empty %v", err)
	}
	in = f.importInput(true)
	in.Year = 2026
	if _, err := f.s.Import(ctx, in, "sub-kasse"); !errors.Is(err, ErrYearNotOpen) {
		t.Fatalf("2026 %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM entries`) + f.count(t, `SELECT count(*) FROM imports`); n != 0 {
		t.Fatal("written")
	}
}

// TestImportStatedWithBooked: entries of the year already booked and not
// in the file count in the balance after, so the stated balance is the
// file's closing balance plus their income and minus their expenses (the
// example of the help #endbestand).
func TestImportStatedWithBooked(t *testing.T) {
	ctx := context.Background()
	f := importFixture(t)
	file := func(name string, items []importcsv.Item, stated int64, commit bool) ImportInput {
		sum := sha256.Sum256([]byte(name))
		return ImportInput{Year: 2025, FileSHA256: hex.EncodeToString(sum[:]), Rows: len(items), Commit: commit,
			Items: items, EndBalances: map[string]int64{f.cash: stated}}
	}
	booked := []importcsv.Item{
		{Line: 2, BookedOn: "2025-01-10", Kind: importcsv.KindIn, AccountID: f.cash, AmountCents: 5_000, Text: "Spende", CategoryID: f.in},
		{Line: 3, BookedOn: "2025-01-11", Kind: importcsv.KindOut, AccountID: f.cash, AmountCents: 2_000, Text: "Porto", CategoryID: f.out},
	}
	if _, err := f.s.Import(ctx, file("booked", booked, 13_000, true), "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	excel := []importcsv.Item{{Line: 2, BookedOn: "2025-02-01", Kind: importcsv.KindIn, AccountID: f.cash, AmountCents: 90_000, Text: "Beiträge", CategoryID: f.in}}
	// The Excel ends at 100,00 + 900,00 = 1.000,00.
	for _, tc := range []struct {
		stated int64
		diff   int64
	}{
		{100_000, 3_000},
		{103_000, 0},
	} {
		p, err := f.s.Import(ctx, file("excel", excel, tc.stated, false), "sub-kasse")
		if err != nil || len(p.Accounts) != 1 {
			t.Fatalf("stated %d: %+v %v", tc.stated, p, err)
		}
		a := p.Accounts[0]
		if a.ExistingCount != 2 || a.ExistingCents != 3_000 || a.BalanceAfterCents != 103_000 || a.DifferenceCents == nil || *a.DifferenceCents != tc.diff {
			t.Fatalf("stated %d: %+v", tc.stated, a)
		}
	}
}

// TestImportTimeout: a transaction that runs past its time after booking
// is rolled back: no entry, no row of imports, no audit (AK 10).
func TestImportTimeout(t *testing.T) {
	ctx := context.Background()
	f := importFixture(t)
	audits := f.count(t, `SELECT count(*) FROM audit_log`)
	f.s.importTimeout = 50 * time.Millisecond
	booked := false
	f.s.importHook = func() {
		booked = f.count(t, `SELECT count(*) FROM entries`) == 0 // another connection sees nothing yet
		time.Sleep(100 * time.Millisecond)
	}
	if _, err := f.s.Import(ctx, f.importInput(true), "sub-kasse"); !errors.Is(err, ErrImportTimeout) {
		t.Fatalf("err %v", err)
	}
	if !booked {
		t.Fatal("the hook did not run")
	}
	if f.count(t, `SELECT count(*) FROM entries`)+f.count(t, `SELECT count(*) FROM imports`) != 0 || f.count(t, `SELECT count(*) FROM audit_log`) != audits {
		t.Fatal("written")
	}
}

// TestPurgeImports: the purge run deletes a row of imports only after
// retain_until and without an entry that names it.
func TestPurgeImports(t *testing.T) {
	ctx := context.Background()
	f := importFixture(t)
	out, err := f.s.Import(ctx, f.importInput(true), "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	for i, q := range []string{
		`DROP TRIGGER imports_retained`,
		`DROP TRIGGER imports_immutable`,
		`INSERT INTO imports (id, year, file_sha256, row_count, entry_count, skipped_count, created_at, retain_until)
			VALUES ('00000000-0000-4000-8000-000000000001', 2025, '` + strings.Repeat("a", 64) + `', 1, 1, 0, 'x', '2020-12-31')`,
		`INSERT INTO imports (id, year, file_sha256, row_count, entry_count, skipped_count, created_at, retain_until)
			VALUES ('00000000-0000-4000-8000-000000000002', 2025, '` + strings.Repeat("b", 64) + `', 1, 1, 0, 'x', '2099-12-31')`,
		`UPDATE imports SET retain_until = '2020-12-31' WHERE id = '` + out.ImportID + `'`,
	} {
		if _, err := f.s.db.Exec(q); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
	}
	res, err := f.s.PurgeRecords(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Imports != 1 || f.str(t, `SELECT group_concat(id, ',') FROM (SELECT id FROM imports ORDER BY id)`) != "00000000-0000-4000-8000-000000000002,"+out.ImportID {
		t.Fatalf("purged %d: %s", res.Imports, f.str(t, `SELECT group_concat(id, ',') FROM imports`))
	}
	// Idempotent: the row with entries does not make every run write.
	if res, err := f.s.PurgeRecords(ctx); err != nil || res.Years != 0 {
		t.Fatalf("again %+v %v", res, err)
	}
}

// TestMigrateToImports: a database before *_imports.sql (chosen by name)
// with an entry of an old import migrates; the entry stays, the table is
// empty and its triggers hold (AK 1).
func TestMigrateToImports(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "finanzen.db")
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	var migration string
	for _, n := range names {
		if strings.HasSuffix(n, "_imports.sql") {
			migration = n
			break
		}
		body, err := fs.ReadFile(migrationFiles, n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: body}
	}
	if migration == "" || len(old) < 30 {
		t.Fatalf("migration %q after %d others", migration, len(old))
	}
	before, err := openFS(ctx, p, Options{Now: func() time.Time { return today }}, old)
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{s: before}
	if _, err := before.OpenYear(ctx, 2026, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	acc, err := before.CreateAccount(ctx, AccountInput{Code: "B", Name: "Giro", Kind: KindBank}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	f.bank = acc.ID
	f.in, f.out, f.both, f.cc = seedCatalog(t, before)
	if _, err := before.BookEntries(ctx, []NewEntry{f.income(f.bank, "2026-11-20", 100)}, Source{Kind: SourceImport, ImportID: NewUUID()}, "sub"); err != nil {
		t.Fatal(err)
	}
	want := f.str(t, `SELECT group_concat(id || hash, ',') FROM entries`)
	if err := before.Close(); err != nil {
		t.Fatal(err)
	}
	s := open(t, p, Options{Now: func() time.Time { return today }})
	g := fixture{s: s}
	if got := g.str(t, `SELECT name FROM schema_migrations WHERE name = ?`, path.Base(migration)); got != path.Base(migration) {
		t.Fatalf("not migrated: %q", got)
	}
	if g.str(t, `SELECT group_concat(id || hash, ',') FROM entries`) != want || g.count(t, `SELECT count(*) FROM imports`) != 0 {
		t.Fatal("data changed")
	}
	var strict int
	if err := s.db.QueryRow(`SELECT strict FROM pragma_table_list WHERE name = 'imports'`).Scan(&strict); err != nil || strict != 1 {
		t.Fatalf("strict %d %v", strict, err)
	}
	insert := `INSERT INTO imports (id, year, file_sha256, row_count, entry_count, skipped_count, created_at, retain_until)
		VALUES (?, ?, ?, 1, 1, 0, 'x', '2036-12-31')`
	for _, tc := range []struct {
		name string
		args []any
		ok   bool
	}{
		{"open year", []any{NewUUID(), 2026, strings.Repeat("c", 64)}, true},
		{"same file", []any{NewUUID(), 2026, strings.Repeat("c", 64)}, false},
		{"no year", []any{NewUUID(), 2025, strings.Repeat("d", 64)}, false},
		{"bad sha", []any{NewUUID(), 2026, strings.Repeat("C", 64)}, false},
	} {
		if _, err := s.db.Exec(insert, tc.args...); (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if _, err := s.db.Exec(`UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2026`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(insert, NewUUID(), 2026, strings.Repeat("e", 64)); err == nil {
		t.Error("closed year")
	}
}
