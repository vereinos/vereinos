package store

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// auditFixture is 2025 kept by several subjects and closed on
// 2026-01-02 by sub-close, today: sub-setup opened the year, created B
// and K and set their openings; sub-kasse booked an income on B,
// sub-reverse reversed it, sub-kasse booked a late expense on K;
// sub-counter counted K with a shortfall of 2.00 (LEDGER); sub-import
// imported an income on B; sub-admin renamed B; sub-scope gave K to a
// sub cash role; sub-restore confirmed a restore with the next number of
// B raised to 10; sub-kasse booked B-2025-0010 and counted K on
// 2025-12-31. sub-pruefer kept no books.
type auditFixture struct {
	fixture
	clock  *clock
	marker string
	first  Entry
}

func newAuditFixture(t *testing.T) auditFixture {
	t.Helper()
	ctx := context.Background()
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, c := clockFixture(t, noon("2025-12-20"), Options{RestoredAtFile: marker})
	af := auditFixture{fixture: f, clock: c, marker: marker}
	f.opening(t, f.bank, 2025, 10_000)
	f.opening(t, f.cash, 2025, 5_000)
	af.first = f.book(t, f.income(f.bank, "2025-12-20", 20_000))[0]
	if _, err := f.s.ReverseEntry(ctx, af.first.ID, "2025-12-20", "Doppelt gebucht", "sub-reverse"); err != nil {
		t.Fatal(err)
	}
	f.book(t, f.expense(f.cash, "2025-12-10", 1_000))
	p, err := f.s.CountPreview(ctx, f.cash, "2025-12-20")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.s.SaveCount(ctx, f.cash, CountInput{CountedOn: "2025-12-20", Denominations: coins(p.BookCents - 200), BookCents: p.BookCents,
		Lines: []NewLine{{Area: "IDEELL", CategoryID: f.both, AmountCents: 200}}, Reason: ptr("Wechselgeld falsch")}, "sub-counter")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.BookEntries(ctx, []NewEntry{f.income(f.bank, "2025-12-20", 5_000)}, Source{Kind: SourceImport, ImportID: NewUUID()}, "sub-import"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.PatchAccount(ctx, f.bank, AccountPatch{Name: Opt[string]{Set: true, Value: ptr("Girokonto Sparkasse")}}, "sub-admin"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.s.SetSubCash(ctx, f.cash, []string{"kassierer"}, "sub-scope"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("2025-12-20T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := f.s.RestoreStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var next []NextNumber
	for _, n := range st.NextNumbers {
		if n.AccountID == f.bank {
			n.Next = 10
		}
		next = append(next, n)
	}
	if err := f.s.AckRestore(ctx, "2025-12-20T03:00:00Z", next, "sub-restore"); err != nil {
		t.Fatal(err)
	}
	c.set(noon("2025-12-31"))
	f.book(t, f.income(f.bank, "2025-12-31", 1_000))
	closingFixture{fixture: f, clock: c}.countCash(t, f.cash, "2025-12-31", 3_800)
	c.set(noon("2026-01-02"))
	cl, err := f.s.YearChecklist(ctx, 2025)
	if err != nil {
		t.Fatal(err)
	}
	var bank []BankStatement
	for _, b := range cl.Bank {
		bank = append(bank, BankStatement{AccountID: b.AccountID, StatementCents: b.ClosingCents})
	}
	if _, err := f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: cl.ChecklistSHA256, Bank: bank}, "sub-close"); err != nil {
		t.Fatalf("%v %+v", err, cl.Checks)
	}
	return af
}

func (f auditFixture) page(t *testing.T) AuditPage {
	t.Helper()
	p, err := f.s.AuditPage(context.Background(), 2025)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f auditFixture) exec(t *testing.T, qs ...string) {
	t.Helper()
	closingFixture{fixture: f.fixture}.exec(t, qs...)
}

// input is a clean draft for the facts of p, audited today, 2 auditors.
func (f auditFixture) input(p AuditPage) AuditDraftInput {
	return AuditDraftInput{FactsSHA256: p.FactsSHA256, AuditedOn: "2026-01-02", Result: AuditClean, Discharge: DischargeYes, AuditorsExpected: 2}
}

func (f auditFixture) draft(t *testing.T) AuditDraft {
	t.Helper()
	d, err := f.s.CreateAuditDraft(context.Background(), 2025, f.input(f.page(t)), "sub-pruefer")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestSampleSize(t *testing.T) {
	for n, want := range map[int]int{0: 0, 3: 3, 5: 5, 99: 5, 100: 5, 101: 6, 120: 6, 500: 25, 501: 25, 10_000: 25} {
		if got := SampleSize(n); got != want {
			t.Errorf("%d: %d, want %d", n, got, want)
		}
	}
}

// TestMigrateToAudits: a database at 0008 with data migrates to 0009;
// the triggers keep notes and signatures, let a draft change only its
// state away from OPEN and clear created_by_sub, and allow one open
// draft and one note per year (AK 1).
func TestMigrateToAudits(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "finanzen.db")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	names, _ := fs.Glob(migrationFiles, "migrations/000[1-8]_*.sql")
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
	hash := strings.Repeat("a", 64)
	closing := NewUUID()
	for _, q := range []string{
		`INSERT INTO settings (id, created_at) VALUES (1, '2025-01-01T00:00:00.000000Z')`,
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2025, 'OPEN', '2025-01-01T00:00:00.000000Z')`,
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2026, 'OPEN', '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO year_closings (id, year, closed_at, chain_head, entry_count, counts_sha256, count_count, balances, checklist_sha256, retain_until)
			VALUES ('` + closing + `', 2025, '2026-01-02T10:00:00.000000Z', '` + hash + `', 0, '` + hash + `', 0, '[]', '` + hash + `', '2035-12-31')`,
		`UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2025`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()

	s := open(t, path, Options{Now: func() time.Time { return today }})
	f := fixture{s: s}
	if n := f.count(t, `SELECT max(version) FROM schema_migrations`); n != latestVersion(t) || n < 9 {
		t.Fatalf("version %d", n)
	}
	draft := func(id string, year int, state string) string {
		return `INSERT INTO audit_drafts (id, year, closing_id, created_by_sub, created_at, audited_on, result, discharge, auditors_expected,
			snapshot, snapshot_sha256, sample, state, retain_until) VALUES ('` + id + `', ` + strconv.Itoa(year) + `, '` + closing + `', 'sub', 'x', '2026-01-02',
			'CLEAN', 'YES', 2, '{}', '` + hash + `', '[]', '` + state + `', '2035-12-31')`
	}
	signature := func(draft, sub string) string {
		return `INSERT INTO audit_signatures (audit_draft_id, sub, display_name, held_rights, signed_at) VALUES ('` + draft + `', '` + sub + `', 'Erika Muster', '[]', 'x')`
	}
	note := func(draft string) string {
		return `INSERT INTO audits (id, year, audit_draft_id, audited_on, auditors, result, discharge, snapshot_sha256, chain_head, closing_id, created_at, retain_until)
			VALUES ('` + NewUUID() + `', 2025, '` + draft + `', '2026-01-02', '[]', 'CLEAN', 'YES', '` + hash + `', '` + hash + `', '` + closing + `', 'x', '2035-12-31')`
	}
	d1, d2, d3 := NewUUID(), NewUUID(), NewUUID()
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"draft on an open year", draft(NewUUID(), 2026, "OPEN"), false},
		{"draft not open", draft(NewUUID(), 2025, "SIGNED"), false},
		{"draft", draft(d1, 2025, "OPEN"), true},
		{"second open draft", draft(NewUUID(), 2025, "OPEN"), false},
		{"findings without result", `UPDATE audit_drafts SET findings = 'x'`, false},
		{"draft audited_on", `UPDATE audit_drafts SET audited_on = '2026-01-03'`, false},
		{"draft snapshot", `UPDATE audit_drafts SET snapshot = '[]'`, false},
		{"draft set sub", `UPDATE audit_drafts SET created_by_sub = 'other'`, false},
		{"draft clear sub", `UPDATE audit_drafts SET created_by_sub = NULL`, true},
		{"signature", signature(d1, "sub-a"), true},
		{"signature twice", signature(d1, "sub-a"), false},
		{"signature update", `UPDATE audit_signatures SET display_name = 'Max'`, false},
		{"signature delete", `DELETE FROM audit_signatures`, false},
		{"draft discarded", `UPDATE audit_drafts SET state = 'DISCARDED' WHERE id = '` + d1 + `'`, true},
		{"draft reopened", `UPDATE audit_drafts SET state = 'OPEN' WHERE id = '` + d1 + `'`, false},
		{"signature on a discarded draft", signature(d1, "sub-b"), false},
		{"draft delete", `DELETE FROM audit_drafts`, false},
		{"new draft", draft(d2, 2025, "OPEN"), true},
		{"note", note(d2), true},
		{"second note", note(d1), false},
		{"draft after the note", draft(d3, 2025, "OPEN"), false},
		{"note update", `UPDATE audits SET result = 'FINDINGS', findings = 'x'`, false},
		{"note delete", `DELETE FROM audits`, false},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// TestAuditFacts: every section of the audit page has its entry; the
// hash stays for the same data (AK 2).
func TestAuditFacts(t *testing.T) {
	f := newAuditFixture(t)
	p := f.page(t)
	if p.FactsSHA256 != f.page(t).FactsSHA256 || len(p.FactsSHA256) != 64 || p.Draft != nil || p.Audit != nil {
		t.Fatalf("%+v", p)
	}
	var gap *NumberGap
	for i, g := range p.Chain.Gaps {
		if g.AccountID == f.bank {
			gap = &p.Chain.Gaps[i]
		}
	}
	for _, tc := range []struct {
		name string
		ok   bool
	}{
		{"closing", p.Closing != nil && p.Closing.HeadMatches && p.Closing.ChainHead == p.Chain.Head && p.Closing.EntryCount == p.Chain.Count},
		{"chain", p.Chain.State == ChainComplete && p.Chain.CountsState == ChainComplete && p.Chain.CountCount == 2},
		{"gap after restore", gap != nil && gap.AfterRestore && gap.From == 4 && gap.To == 9},
		{"reversal", p.Reversals.Count == 1 && p.Reversals.Items[0] == AuditReversal{DocNo: "B-2025-0002", AccountID: f.bank, BookedOn: "2025-12-20",
			AmountCents: 20_000, ReversesDocNo: "B-2025-0001", Reason: "Doppelt gebucht"}},
		{"difference", p.Differences.Count == 1 && p.Differences.Items[0].DiffCents == -200 && *p.Differences.Items[0].Reason == "Wechselgeld falsch" &&
			*p.Differences.Items[0].EntryDocNo == "K-2025-0002" && !p.Differences.Items[0].Witness && p.Differences.Items[0].CountedOn == "2025-12-20"},
		{"late", p.Late.Count == 1 && p.Late.Items[0] == AuditLate{DocNo: "K-2025-0001", AccountID: f.cash, BookedOn: "2025-12-10", WrittenOn: "2025-12-20", Days: 10}},
		{"no reopening", p.Reopenings.Count == 0 && len(p.Reopenings.ClosedAt) == 0},
		{"import", p.Imports.Count == 1 && p.Imports.Items[0] == AuditImport{AccountID: f.bank, Count: 1, SumCents: 5_000}},
	} {
		if !tc.ok {
			t.Errorf("%s: %+v", tc.name, p.AuditFacts)
		}
	}
	changes := map[string]int{}
	for _, c := range p.Changes.Items {
		changes[c.Action+"/"+c.Detail]++
		if c.At >= p.Closing.ClosedAt {
			t.Errorf("change of the closing: %+v", c)
		}
	}
	for k, n := range map[string]int{"ACCOUNT_CHANGED/CREATED": 2, "ACCOUNT_CHANGED/UPDATED": 1, "OPENING_SET/CREATED": 2,
		"SCOPE_CHANGED/UPDATED": 1, "RESTORE_ACK/CONFIRMED": 1} {
		if changes[k] != n {
			t.Errorf("changes %s: %d, want %d (%v)", k, changes[k], n, changes)
		}
	}
	body, _ := json.Marshal(p)
	if strings.Contains(string(body), "sub-") {
		t.Fatalf("page shows a sub: %s", body)
	}

	// A second closing (F4a-ii) and a manipulated chain.
	f.exec(t, `INSERT INTO year_closings (id, year, closed_at, chain_head, entry_count, counts_sha256, count_count, balances, checklist_sha256, retain_until, closing_no)
		SELECT '`+NewUUID()+`', year, '2026-01-02T11:30:00.000000Z', chain_head, entry_count, counts_sha256, count_count, balances, checklist_sha256, retain_until, closing_no + 1
		FROM year_closings`)
	p2 := f.page(t)
	if p2.Reopenings.Count != 1 || !slices.Equal(p2.Reopenings.ClosedAt, []string{"2026-01-02T11:30:00.000000Z"}) || p2.FactsSHA256 == p.FactsSHA256 {
		t.Fatalf("%+v", p2.Reopenings)
	}
	f.exec(t, `DROP TRIGGER entries_immutable`, `UPDATE entries SET hash = '`+strings.Repeat("f", 64)+`' WHERE chain_seq = (SELECT max(chain_seq) FROM entries WHERE year = 2025)`)
	if p3 := f.page(t); p3.Closing.HeadMatches || p3.Chain.State != ChainBroken {
		t.Fatalf("%+v %+v", p3.Closing, p3.Chain)
	}
}

// TestAuditFactsOpenYear: the page works for an open year and its hash
// changes with a new entry (AK 2).
func TestAuditFactsOpenYear(t *testing.T) {
	f := newAuditFixture(t)
	ctx := context.Background()
	before, err := f.s.AuditPage(ctx, 2026)
	if err != nil || before.Closing != nil {
		t.Fatalf("%+v %v", before, err)
	}
	f.book(t, f.income(f.bank, "2026-01-02", 100))
	after, err := f.s.AuditPage(ctx, 2026)
	if err != nil || after.FactsSHA256 == before.FactsSHA256 {
		t.Fatalf("%v", err)
	}
	if _, err := f.s.AuditPage(ctx, 2030); !errors.Is(err, ErrYearNotFound) {
		t.Fatal(err)
	}
}

// TestAuditLists: a list keeps MaxAuditList items and counts the rest.
func TestAuditLists(t *testing.T) {
	var l AuditList[int]
	for i := range MaxAuditList + 5 {
		l.add(i)
	}
	if len(l.Items) != MaxAuditList || l.Count != MaxAuditList+5 || !l.Truncated {
		t.Fatalf("%d %d %v", len(l.Items), l.Count, l.Truncated)
	}
}

// TestAuditorConflict: whoever booked, reversed, counted, imported,
// changed accounts, sub cash boxes or openings, confirmed a restore or
// closed the year is a bookkeeper of it; a stranger and one who booked
// only in the next year are not (AK 4).
func TestAuditorConflict(t *testing.T) {
	f := newAuditFixture(t)
	ctx := context.Background()
	if _, err := f.s.BookEntries(ctx, []NewEntry{f.income(f.bank, "2026-01-02", 100)}, Source{Kind: SourceManual}, "sub-later"); err != nil {
		t.Fatal(err)
	}
	for sub, want := range map[string]bool{
		"sub-kasse": true, "sub-reverse": true, "sub-counter": true, "sub-import": true, "sub-admin": true, "sub-scope": true,
		"sub-setup": true, "sub-restore": true, "sub-close": true, "sub-pruefer": false, "sub-later": false,
	} {
		got, err := f.s.AuditorConflict(ctx, 2025, sub)
		if err != nil || got != want {
			t.Errorf("%s: %v %v, want %v", sub, got, err, want)
		}
	}
	// In an open year without closing the window has no end.
	if got, err := f.s.AuditorConflict(ctx, 2026, "sub-later"); err != nil || !got {
		t.Fatalf("%v %v", got, err)
	}
}

// TestAuditorConflictOpening: whoever set an opening balance of the year
// by hand may not audit it, even before January 1st and after
// /vos/erase; a carried balance and another year bar no one (R13-c).
func TestAuditorConflictOpening(t *testing.T) {
	f, _ := clockFixture(t, noon("2025-12-20"), Options{})
	ctx := context.Background()
	if _, err := f.s.OpenYear(ctx, 2026, "sub-open"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.SetOpening(ctx, f.bank, 2026, 10_000, "sub-early"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.SetOpening(ctx, f.cash, 2026, 5_000, "sub-erased"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.s.EraseAccount(ctx, "sub-erased"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.SetOpening(ctx, f.bank, 2025, 1_000, "sub-2025"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO audit_log (id, at, sub, action, object_id, detail) VALUES ('` + NewUUID() + `', '2025-12-30T10:00:00Z', 'sub-carry', 'OPENING_SET', 'x:2026', 'CARRIED')`,
	} {
		if _, err := f.s.db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM opening_balances WHERE set_by_sub = 'sub-erased'`); n != 0 {
		t.Fatalf("erase kept %d", n)
	}
	for _, tc := range []struct {
		sub  string
		year int
		want bool
	}{
		{"sub-early", 2026, true},
		{"sub-erased", 2026, true},
		{"sub-carry", 2026, false},
		{"sub-open", 2026, false},
		{"sub-2025", 2026, false},
		{"sub-2025", 2025, true},
	} {
		got, err := f.s.AuditorConflict(ctx, tc.year, tc.sub)
		if err != nil || got != tc.want {
			t.Errorf("%s %d: %v %v, want %v", tc.sub, tc.year, got, err, tc.want)
		}
	}
}

// TestCreateAuditDraft: a draft on the closed year has its snapshot and
// sample; the refusals change nothing (AK 3, 4).
func TestCreateAuditDraft(t *testing.T) {
	f := newAuditFixture(t)
	ctx := context.Background()
	p := f.page(t)
	in := f.input(p)
	with := func(change func(*AuditDraftInput)) AuditDraftInput {
		c := in
		change(&c)
		return c
	}
	for _, tc := range []struct {
		name string
		year int
		in   AuditDraftInput
		sub  string
		want error
	}{
		{"findings without text", 2025, with(func(c *AuditDraftInput) { c.Result = AuditFindings }), "sub-pruefer", ErrInvalid},
		{"findings blank", 2025, with(func(c *AuditDraftInput) { c.Result, c.Findings = AuditFindings, ptr("  ") }), "sub-pruefer", ErrInvalid},
		{"findings too long", 2025, with(func(c *AuditDraftInput) {
			c.Result, c.Findings = AuditFindings, ptr(strings.Repeat("x", MaxFindings+1))
		}), "sub-pruefer", ErrInvalid},
		{"clean with findings", 2025, with(func(c *AuditDraftInput) { c.Findings = ptr("x") }), "sub-pruefer", ErrInvalid},
		{"unknown result", 2025, with(func(c *AuditDraftInput) { c.Result = "OK" }), "sub-pruefer", ErrInvalid},
		{"unknown discharge", 2025, with(func(c *AuditDraftInput) { c.Discharge = "MAYBE" }), "sub-pruefer", ErrInvalid},
		{"no auditor", 2025, with(func(c *AuditDraftInput) { c.AuditorsExpected = 0 }), "sub-pruefer", ErrInvalid},
		{"four auditors", 2025, with(func(c *AuditDraftInput) { c.AuditorsExpected = 4 }), "sub-pruefer", ErrInvalid},
		{"before the closing", 2025, with(func(c *AuditDraftInput) { c.AuditedOn = "2026-01-01" }), "sub-pruefer", ErrInvalid},
		{"in the future", 2025, with(func(c *AuditDraftInput) { c.AuditedOn = "2026-01-03" }), "sub-pruefer", ErrInvalid},
		{"not a day", 2025, with(func(c *AuditDraftInput) { c.AuditedOn = "2.1.2026" }), "sub-pruefer", ErrInvalid},
		{"open year", 2026, in, "sub-pruefer", ErrYearOpen},
		{"no fiscal year", 2030, in, "sub-pruefer", ErrYearNotFound},
		{"bookkeeper", 2025, in, "sub-kasse", ErrAuditorIsBookkeeper},
		{"old facts", 2025, with(func(c *AuditDraftInput) { c.FactsSHA256 = strings.Repeat("0", 64) }), "sub-pruefer", ErrFactsChanged},
	} {
		if _, err := f.s.CreateAuditDraft(ctx, tc.year, tc.in, tc.sub); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM audit_drafts`); n != 0 {
		t.Fatalf("%d drafts", n)
	}

	findings := with(func(c *AuditDraftInput) {
		c.Result, c.Findings, c.Discharge, c.AuditorsExpected = AuditFindings, ptr(" Beleg K-2025-0001 fehlt.\r\nSonst gut. "), DischargeNone, 1
	})
	d, err := f.s.CreateAuditDraft(ctx, 2025, findings, "sub-pruefer")
	if err != nil {
		t.Fatal(err)
	}
	entries := f.count(t, `SELECT count(*) FROM entries WHERE year = 2025`)
	if d.State != AuditDraftOpen || *d.Findings != "Beleg K-2025-0001 fehlt.\nSonst gut." || d.SnapshotSHA256 != p.FactsSHA256 ||
		len(d.Sample) != SampleSize(entries) || len(d.Signatures) != 0 || d.ClosingID != p.Closing.ID {
		t.Fatalf("%+v (%d entries)", d, entries)
	}
	seen := map[string]bool{}
	for _, e := range d.Sample {
		if seen[e.DocNo] || f.count(t, `SELECT count(*) FROM entries WHERE account_id = ? AND year = 2025 AND number = ? AND doc_no = ?`,
			e.AccountID, e.Number, e.DocNo) != 1 {
			t.Fatalf("sample %+v", d.Sample)
		}
		seen[e.DocNo] = true
	}
	var snapshot string
	if err := f.s.db.QueryRow(`SELECT snapshot FROM audit_drafts`).Scan(&snapshot); err != nil || !strings.Contains(snapshot, `"reversals"`) {
		t.Fatalf("%v", err)
	}
	if _, err := f.s.CreateAuditDraft(ctx, 2025, in, "sub-other"); !errors.Is(err, ErrDraftOpen) {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'AUDIT_DRAFT' AND detail = 'CREATED' AND object_id = ?`, d.ID); n != 1 {
		t.Fatal(n)
	}

	// A restore waits for its confirmation.
	if err := os.WriteFile(f.marker, []byte("2026-01-02T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.DiscardAuditDraft(ctx, d.ID, "sub-pruefer"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CreateAuditDraft(ctx, 2025, in, "sub-pruefer"); !errors.Is(err, ErrRestoreUnconfirmed) {
		t.Fatal(err)
	}
}

// TestSignAudit: the first of two signatures writes no note, the second
// writes it with both names; refusals after it (AK 5, 6).
func TestSignAudit(t *testing.T) {
	f := newAuditFixture(t)
	ctx := context.Background()
	d := f.draft(t)
	held := []string{"finanzen.buchen", "finanzen.pruefen", "finanzen.lesen"}
	for _, tc := range []struct {
		name, id, display, sub string
		want                   error
	}{
		{"no name", d.ID, "  ", "sub-pruefer", ErrInvalid},
		{"name too long", d.ID, strings.Repeat("x", MaxDisplayName+1), "sub-pruefer", ErrInvalid},
		{"control character", d.ID, "Erika‮Muster", "sub-pruefer", ErrInvalid},
		{"unknown draft", NewUUID(), "Erika Muster", "sub-pruefer", ErrNotFound},
		{"bookkeeper", d.ID, "Erika Muster", "sub-close", ErrAuditorIsBookkeeper},
	} {
		if _, _, err := f.s.SignAuditDraft(ctx, tc.id, tc.display, nil, tc.sub); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	got, note, err := f.s.SignAuditDraft(ctx, d.ID, " Erika Muster ", held, "sub-pruefer")
	if err != nil || note != nil || got.State != AuditDraftOpen || len(got.Signatures) != 1 || !got.SignedBy("sub-pruefer") ||
		got.Signatures[0].DisplayName != "Erika Muster" || !slices.Equal(got.Signatures[0].HeldRights, []string{"finanzen.buchen"}) {
		t.Fatalf("%+v %+v %v", got, note, err)
	}
	if audited, err := f.s.Audited(ctx, 2025); err != nil || audited {
		t.Fatalf("%v %v", audited, err)
	}
	if _, _, err := f.s.SignAuditDraft(ctx, d.ID, "Erika Muster", nil, "sub-pruefer"); !errors.Is(err, ErrAlreadySigned) {
		t.Fatal(err)
	}
	f.clock.set(noon("2026-01-03"))
	got, note, err = f.s.SignAuditDraft(ctx, d.ID, "Max Beispiel", nil, "sub-pruefer-2")
	if err != nil || note == nil || got.State != AuditDraftSigned || len(note.Auditors) != 2 || note.Auditors[0].DisplayName != "Erika Muster" ||
		note.Auditors[1].DisplayName != "Max Beispiel" || note.ChainHead != f.page(t).Closing.ChainHead || note.SnapshotSHA256 != d.SnapshotSHA256 {
		t.Fatalf("%+v %+v %v", got, note, err)
	}
	if audited, err := f.s.Audited(ctx, 2025); err != nil || !audited {
		t.Fatalf("%v %v", audited, err)
	}
	if p := f.page(t); p.Draft != nil || p.Audit == nil || p.Audit.ID != note.ID {
		t.Fatalf("%+v", p)
	}
	if _, _, err := f.s.SignAuditDraft(ctx, d.ID, "Dritte", nil, "sub-pruefer-3"); !errors.Is(err, ErrDraftClosed) {
		t.Fatal(err)
	}
	if _, err := f.s.DiscardAuditDraft(ctx, d.ID, "sub-pruefer"); !errors.Is(err, ErrAudited) {
		t.Fatal(err)
	}
	if _, err := f.s.CreateAuditDraft(ctx, 2025, f.input(f.page(t)), "sub-pruefer"); !errors.Is(err, ErrAudited) {
		t.Fatal(err)
	}
	for detail, want := range map[string]int{"SIGNED": 2, "COMPLETED": 1} {
		if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'AUDIT_SIGNED' AND detail = ?`, detail); n != want {
			t.Errorf("%s: %d", detail, n)
		}
	}
	if o, err := f.s.Overview(ctx, 2025); err != nil || o.Audit == nil || o.Audit.AuditedOn != "2026-01-02" || o.Audit.Result != AuditClean || o.Audit.CreatedAt == "" {
		t.Fatalf("%+v %v", o.Audit, err)
	}
	rep, err := f.s.YearAuditReport(ctx, 2025)
	if err != nil || rep.Draft || len(rep.Auditors) != 2 || rep.Facts.Reversals.Count != 1 || rep.ClosedAt == "" || len(rep.Sample) == 0 || rep.Sample[0].DocNo == "" {
		t.Fatalf("%+v %v", rep, err)
	}
	if _, err := f.s.YearAuditReport(ctx, 2026); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

// TestSignFactsChanged: a draft whose facts changed takes no signature.
func TestSignFactsChanged(t *testing.T) {
	f := newAuditFixture(t)
	d := f.draft(t)
	f.exec(t, `INSERT INTO year_closings (id, year, closed_at, chain_head, entry_count, counts_sha256, count_count, balances, checklist_sha256, retain_until, closing_no)
		SELECT '`+NewUUID()+`', year, '2026-01-02T11:30:00.000000Z', chain_head, entry_count, counts_sha256, count_count, balances, checklist_sha256, retain_until, closing_no + 1
		FROM year_closings`)
	if _, _, err := f.s.SignAuditDraft(context.Background(), d.ID, "Erika Muster", nil, "sub-pruefer"); !errors.Is(err, ErrFactsChanged) {
		t.Fatal(err)
	}
}

// TestDiscardAudit: a discarded draft keeps its signatures, takes no
// more and makes room for a new one (AK 6).
func TestDiscardAudit(t *testing.T) {
	f := newAuditFixture(t)
	ctx := context.Background()
	d := f.draft(t)
	if _, _, err := f.s.SignAuditDraft(ctx, d.ID, "Erika Muster", nil, "sub-pruefer"); err != nil {
		t.Fatal(err)
	}
	// The audited may not stop the audit (R13-c).
	for _, sub := range []string{"sub-kasse", "sub-close", "sub-setup"} {
		if _, err := f.s.DiscardAuditDraft(ctx, d.ID, sub); !errors.Is(err, ErrAuditorIsBookkeeper) {
			t.Fatalf("%s: %v", sub, err)
		}
	}
	got, err := f.s.DiscardAuditDraft(ctx, d.ID, "sub-pruefer-2")
	if err != nil || got.State != AuditDraftDiscarded || len(got.Signatures) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := f.s.DiscardAuditDraft(ctx, d.ID, "sub-pruefer"); !errors.Is(err, ErrDraftClosed) {
		t.Fatal(err)
	}
	if _, err := f.s.DiscardAuditDraft(ctx, NewUUID(), "sub-pruefer"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, _, err := f.s.SignAuditDraft(ctx, d.ID, "Max Beispiel", nil, "sub-pruefer-2"); !errors.Is(err, ErrDraftClosed) {
		t.Fatal(err)
	}
	second := f.draft(t)
	if second.ID == d.ID || f.count(t, `SELECT count(*) FROM audit_signatures`) != 1 {
		t.Fatal(second)
	}
	rep, err := f.s.AuditDraftReport(ctx, d.ID)
	if err != nil || !rep.Draft || len(rep.Auditors) != 1 {
		t.Fatalf("%+v %v", rep, err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'AUDIT_DRAFT' AND detail = 'DISCARDED'`); n != 1 {
		t.Fatal(n)
	}
}

// TestPurgeAudits: the run deletes the three tables with the year, not
// earlier (AK 10).
func TestPurgeAudits(t *testing.T) {
	f := newAuditFixture(t)
	ctx := context.Background()
	d := f.draft(t)
	for _, sub := range []string{"sub-pruefer", "sub-pruefer-2"} {
		if _, _, err := f.s.SignAuditDraft(ctx, d.ID, "Erika Muster", nil, sub); err != nil {
			t.Fatal(err)
		}
	}
	if res, err := f.s.PurgeRecords(ctx); err != nil || res != (PurgeResult{}) {
		t.Fatalf("%+v %v", res, err)
	}
	f.exec(t, `DROP TRIGGER year_closings_immutable`, `DROP TRIGGER entries_immutable`, `DROP TRIGGER cash_counts_immutable`,
		`DROP TRIGGER number_floors_immutable`, `DROP TRIGGER audit_drafts_immutable`, `DROP TRIGGER audits_immutable`,
		`UPDATE year_closings SET retain_until = '2020-12-31'`, `UPDATE entries SET retain_until = '2020-12-31' WHERE year = 2025`,
		`UPDATE cash_counts SET retain_until = '2020-12-31'`, `UPDATE number_floors SET retain_until = '2020-12-31'`)
	// The audit alone is still kept: the closing it points to stays too.
	if _, err := f.s.PurgeRecords(ctx); err == nil {
		t.Fatal("closing deleted under its audit")
	}
	f.exec(t, `UPDATE audit_drafts SET retain_until = '2020-12-31'`, `UPDATE audits SET retain_until = '2020-12-31'`)
	res, err := f.s.PurgeRecords(ctx)
	if err != nil || res.Audits != 1 || res.AuditDrafts != 1 || res.AuditSignatures != 2 || res.Closings != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	for _, table := range []string{"audits", "audit_drafts", "audit_signatures"} {
		if n := f.count(t, `SELECT count(*) FROM `+table); n != 0 {
			t.Errorf("%s: %d", table, n)
		}
	}
}

// TestAuditSubjects: export lists the signatures and drafts of the
// subject; erase clears only created_by_sub (AK 10).
func TestAuditSubjects(t *testing.T) {
	f := newAuditFixture(t)
	ctx := context.Background()
	d := f.draft(t)
	if _, _, err := f.s.SignAuditDraft(ctx, d.ID, "Erika Muster", nil, "sub-pruefer"); err != nil {
		t.Fatal(err)
	}
	exp, err := f.s.ExportAccount(ctx, "sub-pruefer")
	if err != nil || len(exp.AuditSignatures) != 1 || exp.AuditSignatures[0].DisplayName != "Erika Muster" || exp.AuditSignatures[0].Year != 2025 ||
		len(exp.AuditDrafts) != 1 || exp.AuditDrafts[0].ID != d.ID || exp.AuditDrafts[0].State != AuditDraftOpen {
		t.Fatalf("%+v %v", exp, err)
	}
	if _, _, err := f.s.EraseAccount(ctx, "sub-pruefer"); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_drafts WHERE created_by_sub IS NULL`); n != 1 {
		t.Fatal(n)
	}
	if by, err := f.s.AuditsBy(ctx, "sub-pruefer"); err != nil || !by {
		t.Fatalf("%v %v", by, err)
	}
	if by, err := f.s.AuditsBy(ctx, "sub-other"); err != nil || by {
		t.Fatalf("%v %v", by, err)
	}
}

// TestAuditWindow: the window ends at the latest closed_at of all
// closings, also when a later closing has an earlier time (clock set
// back); without a closing it has no end.
func TestAuditWindow(t *testing.T) {
	for _, tc := range []struct {
		name     string
		closings []YearClosing
		end      string
	}{
		{"none", nil, ""},
		{"one", []YearClosing{{ClosedAt: "2026-01-05T10:00:00.000000Z"}}, "2026-01-05T10:00:00.000000Z"},
		{"in order", []YearClosing{{ClosedAt: "2026-01-05T10:00:00.000000Z"}, {ClosedAt: "2026-01-09T10:00:00.000000Z"}}, "2026-01-09T10:00:00.000000Z"},
		{"clock back", []YearClosing{{ClosedAt: "2026-01-05T10:00:00.000000Z"}, {ClosedAt: "2026-01-02T10:00:00.000000Z"}}, "2026-01-05T10:00:00.000000Z"},
	} {
		start, end := auditWindow(2025, tc.closings)
		if start != formatTime(retention.YearStart(2025)) || end != tc.end {
			t.Errorf("%s: %s %s", tc.name, start, end)
		}
	}
}
