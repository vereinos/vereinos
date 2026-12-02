package store

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// TestInboxDecisionTriggers: every CHECK and trigger of 0020 at its
// boundary: a BOOKED or MATCHED row and only it names an entry, an entry
// belongs to one row, a booked row keeps state, entry and time and may
// only lose its sub, a conflict decision needs a conflict (F8-ii AK 1);
// the one way out of MATCHED of 0027 (F8-ii-e AK 4).
func TestInboxDecisionTriggers(t *testing.T) {
	f := newFixture(t)
	f.connect(t, "2026-01-01")
	f.page(t, ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-03-02"), ledgerEntry(3, 1, "2026-03-02"))
	entry := NewUUID()
	n1, n2 := `id = '`+uuidN(1)+`'`, `id = '`+uuidN(2)+`'`
	run := func(q string, ok bool) {
		t.Helper()
		_, err := f.s.db.Exec(q)
		if ok && err != nil {
			t.Errorf("%s: %v", q, err)
		}
		if !ok && err == nil {
			t.Errorf("%s went through", q)
		}
	}
	for _, tc := range []struct {
		q  string
		ok bool
	}{
		{`UPDATE ledger_inbox SET state = 'BOOKED', decided_at = 'x' WHERE ` + n1, false},
		{`UPDATE ledger_inbox SET state = 'MATCHED', decided_at = 'x' WHERE ` + n1, false},
		{`UPDATE ledger_inbox SET entry_id = '` + entry + `' WHERE ` + n1, false},
		{`UPDATE ledger_inbox SET state = 'IGNORED', reason = 'not_ours', decided_at = 'x', entry_id = '` + entry + `' WHERE ` + n1, false},
		{`UPDATE ledger_inbox SET state = 'BOOKED', decided_at = 'x', decided_by_sub = 'sub-a', entry_id = '` + entry + `' WHERE ` + n1, true},
		// One entry, one row.
		{`UPDATE ledger_inbox SET state = 'MATCHED', decided_at = 'x', entry_id = '` + entry + `' WHERE ` + n2, false},
		{`UPDATE ledger_inbox SET state = 'MATCHED', decided_at = 'x', entry_id = '` + NewUUID() + `' WHERE ` + n2, true},
		// A booked row is fixed but for clearing its sub and its conflict.
		{`UPDATE ledger_inbox SET state = 'NEW', decided_at = NULL, entry_id = NULL WHERE ` + n1, false},
		{`UPDATE ledger_inbox SET state = 'MATCHED' WHERE ` + n1, false},
		{`UPDATE ledger_inbox SET entry_id = '` + NewUUID() + `' WHERE ` + n1, false},
		{`UPDATE ledger_inbox SET decided_at = 'y' WHERE ` + n1, false},
		{`UPDATE ledger_inbox SET decided_by_sub = 'sub-b' WHERE ` + n1, false},
		{`UPDATE ledger_inbox SET retain_until = '2040-12-31' WHERE ` + n1, true},
		{`UPDATE ledger_inbox SET decided_by_sub = NULL WHERE ` + n1, true},
		{`UPDATE ledger_inbox SET decided_by_sub = 'sub-a' WHERE ` + n1, false},
		// A conflict decision needs a conflict, its sub a decision.
		{`UPDATE ledger_inbox SET conflict_decided_at = 'x' WHERE ` + n1, false},
		{`UPDATE ledger_inbox SET conflict_sha256 = '` + strings.Repeat("a", 64) + `', conflict_payload = '{}', conflict_at = 'x' WHERE ` + n1, true},
		{`UPDATE ledger_inbox SET conflict_decided_by_sub = 'sub-a' WHERE ` + n1, false},
		{`UPDATE ledger_inbox SET conflict_decided_at = 'y', conflict_decided_by_sub = 'sub-a' WHERE ` + n1, true},
		{`UPDATE ledger_inbox SET conflict_decided_at = NULL WHERE ` + n1, false},
		{`UPDATE ledger_inbox SET conflict_decided_by_sub = NULL WHERE ` + n1, true},
	} {
		run(tc.q, tc.ok)
	}
	// Inserts: BOOKED needs an entry, NEW has none.
	insert := func(n int, state, entryID string) string {
		return `INSERT INTO ledger_inbox (source, id, rev, kind, date, direction, amount_cents, account_hint, text, count, payload_sha256, state,
			entry_id, decided_at, fetched_at, retain_until) VALUES ('beitraege', '` + uuidN(n) + `', 1, 'fees.collection', '2026-03-02', 'IN', 1,
			'BANK', 'x', 1, '` + strings.Repeat("b", 64) + `', '` + state + `', ` + entryID + `, ` + map[bool]string{true: "NULL", false: "'x'"}[state == "NEW"] + `,
			'x', '2036-12-31')`
	}
	run(insert(7, "BOOKED", "NULL"), false)
	run(insert(7, "NEW", "'"+NewUUID()+"'"), false)
	run(insert(7, "BOOKED", "'"+NewUUID()+"'"), true)
	run(insert(8, "NEW", "NULL"), true)

	// 0027 (F8-ii-e): a MATCHED row may become NEW with entry, reason,
	// decision and sub cleared, unless the source has a higher revision
	// or a reversal of its id; BOOKED never.
	unlink := `UPDATE ledger_inbox SET state = 'NEW', entry_id = NULL, reason = NULL, decided_at = NULL, decided_by_sub = NULL WHERE `
	n3, n9, n10 := `id = '`+uuidN(3)+`'`, `id = '`+uuidN(9)+`'`, `id = '`+uuidN(10)+`'`
	run(insert(9, "MATCHED", "'"+NewUUID()+"'"), true)
	run(insert(10, "MATCHED", "'"+NewUUID()+"'"), true)
	run(`UPDATE ledger_inbox SET state = 'MATCHED', decided_at = 'x', decided_by_sub = 'sub-a', entry_id = '`+NewUUID()+`' WHERE `+n3, true)
	for _, tc := range []struct {
		q  string
		ok bool
	}{
		{unlink + n1, false},
		{`UPDATE ledger_inbox SET state = 'NEW', decided_at = NULL, decided_by_sub = NULL WHERE ` + n9, false},
		{`UPDATE ledger_inbox SET state = 'NEW', entry_id = NULL, decided_at = NULL WHERE ` + n3, false},
		{`UPDATE ledger_inbox SET state = 'NEW', entry_id = NULL, decided_at = NULL, decided_by_sub = 'sub-b' WHERE ` + n9, false},
		{`UPDATE ledger_inbox SET state = 'NEW', entry_id = NULL, reason = 'not_ours', decided_at = NULL, decided_by_sub = NULL WHERE ` + n9, false},
		{`UPDATE ledger_inbox SET state = 'IGNORED', reason = 'not_ours', entry_id = NULL, decided_by_sub = NULL WHERE ` + n9, false},
		{`UPDATE ledger_inbox SET state = 'IGNORED', reason = 'not_ours', entry_id = NULL, decided_at = 'y', decided_by_sub = NULL WHERE ` + n9, false},
		{`UPDATE ledger_inbox SET state = 'SUPERSEDED', reason = 'new_rev', entry_id = NULL, decided_by_sub = NULL WHERE ` + n9, false},
		{`UPDATE ledger_inbox SET state = 'BOOKED' WHERE ` + n9, false},
		{`UPDATE ledger_inbox SET state = 'NEW', entry_id = NULL, reason = NULL, decided_at = NULL, decided_by_sub = NULL WHERE ` + n3, true},
		{unlink + n9, true},
		{unlink + n10, true},
	} {
		run(tc.q, tc.ok)
	}
	// A higher revision or a reversal of the id keeps the link.
	for _, q := range []string{
		`UPDATE ledger_inbox SET state = 'MATCHED', decided_at = 'x', entry_id = '` + NewUUID() + `' WHERE ` + n9,
		`UPDATE ledger_inbox SET state = 'MATCHED', decided_at = 'x', entry_id = '` + NewUUID() + `' WHERE ` + n10,
		`INSERT INTO ledger_inbox (source, id, rev, kind, date, direction, amount_cents, account_hint, text, count, payload_sha256, state,
			fetched_at, retain_until) VALUES ('beitraege', '` + uuidN(9) + `', 2, 'fees.collection', '2026-03-02', 'IN', 1, 'BANK', 'x', 1, '` +
			strings.Repeat("b", 64) + `', 'NEW', 'x', '2036-12-31')`,
		`INSERT INTO ledger_inbox (source, id, rev, kind, date, direction, amount_cents, account_hint, text, count, payload_sha256, state,
			fetched_at, retain_until, reverses, reason, decided_at) VALUES ('beitraege', '` + uuidN(11) + `', 1, 'fees.collection', '2026-03-02', 'OUT', 1, 'BANK', 'x', 1, '` +
			strings.Repeat("b", 64) + `', 'SUPERSEDED', 'x', '2036-12-31', '` + uuidN(10) + `', 'reversed', 'x')`,
	} {
		run(q, true)
	}
	run(unlink+n9, false)
	run(unlink+n10, false)
	run(`UPDATE ledger_inbox SET decided_by_sub = NULL WHERE `+n9, true)
}

// TestMigrateToInboxDecisions: a database of 2026.11.52 (migrations up
// to 0019) with the edge case of review F8-i finding 2 – revision 1
// booked, revision 2 and the reversal open – gets revision 2
// SUPERSEDED/reversed; the reversal stays NEW, an id with nothing booked
// is not touched (F8-ii AK 1).
func TestMigrateToInboxDecisions(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "finanzen.db")
	db, err := openDB(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	for _, n := range names {
		if strings.HasSuffix(n, "_ledger_inbox_decisions.sql") {
			break
		}
		body, err := fs.ReadFile(migrationFiles, n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: body}
	}
	if len(old) != 19 {
		t.Fatalf("%d migrations before the decisions", len(old))
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	row := func(n, rev int, state, extra string) string {
		entry, decided := "NULL", "NULL"
		if state != "NEW" {
			entry, decided = "'"+NewUUID()+"'", "'2026-11-30T10:00:00.000000Z'"
		}
		return `INSERT INTO ledger_inbox (source, id, rev, kind, date, direction, amount_cents, account_hint, text, count, payload_sha256, state,
			entry_id, decided_at, fetched_at, retain_until, reverses) VALUES ('beitraege', '` + uuidN(n) + `', ` + string(rune('0'+rev)) + `,
			'fees.collection', '2026-03-02', 'IN', 100, 'BANK', 'Beitragseinzug', 1, '` + strings.Repeat("c", 64) + `', '` + state + `', ` + entry + `,
			` + decided + `, '2026-11-30T09:00:00.000000Z', '2036-12-31', ` + extra + `)`
	}
	for _, q := range []string{
		`INSERT INTO settings (id, created_at) VALUES (1, '2025-01-01T00:00:00.000000Z')`,
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2026, 'OPEN', 'x')`,
		`INSERT INTO ledger_sources (module, cutoff_on, connected_at) VALUES ('beitraege', '2026-01-01', 'x')`,
		// id 1: revision 1 booked, revision 2 open, reversal 2 open.
		row(1, 1, "BOOKED", "NULL"), row(1, 2, "NEW", "NULL"), row(2, 1, "NEW", "'"+uuidN(1)+"'"),
		// id 3: nothing booked, a reversal 4 open (not possible in F8-i, left as it is).
		row(3, 1, "NEW", "NULL"), row(4, 1, "NEW", "'"+uuidN(3)+"'"),
		// id 5: booked, revision 2 open, no reversal.
		row(5, 1, "BOOKED", "NULL"), row(5, 2, "NEW", "NULL"),
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()
	s := open(t, p, Options{Now: func() time.Time { return today }})
	f := fixture{s: s}
	for n, want := range map[int]string{1: "1:BOOKED 2:SUPERSEDED/reversed", 2: "1:NEW", 3: "1:NEW", 4: "1:NEW", 5: "1:BOOKED 2:NEW"} {
		if got := f.states(t, n); got != want {
			t.Errorf("id %d: %q, want %q", n, got, want)
		}
	}
	at := f.str(t, `SELECT decided_at FROM ledger_inbox WHERE id = ? AND rev = 2`, uuidN(1))
	if _, err := time.Parse(timeLayout, at); err != nil || len(at) != len(formatTime(today)) {
		t.Fatalf("decided_at %q: %v", at, err)
	}
	if n := f.count(t, `SELECT count(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Fatalf("%d foreign key violations", n)
	}
}

// TestBookInboxSourceOnly: BookEntries never books with source LEDGER;
// only BookInbox does.
func TestBookInboxSourceOnly(t *testing.T) {
	f := newFixture(t)
	_, err := f.s.BookEntries(context.Background(), []NewEntry{f.income(f.bank, "2026-03-02", 100)},
		Source{Kind: SourceLedger, LedgerRef: "beitraege/x/1"}, "sub-kasse")
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("%v", err)
	}
}

// ledgerBooked books cents on the bank with lineKey as if from another
// proposal, without linking it.
func (f fixture) ledgerBooked(t *testing.T, day string, cents int64, lineKey string) Entry {
	t.Helper()
	var out []Entry
	err := inTx(context.Background(), f.s.db, func(tx *sql.Tx) error {
		var err error
		out, err = f.s.book(context.Background(), tx, []NewEntry{f.income(f.bank, day, cents)},
			Source{Kind: SourceLedger, LedgerRef: "andere/x/1", LineKey: lineKey}, "sub-kasse")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out[0]
}

// TestInboxLineKey: an entry not reversed with the line_key of the row
// refuses booking (line_key_known) and takes the match; a reversed one
// does not count, the booking then goes without line_key (AK 5).
func TestInboxLineKey(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.connect(t, "2026-01-01")
	held := f.ledgerBooked(t, "2026-03-01", 1000, "k-1")
	other := f.ledgerBooked(t, "2026-03-01", 2000, "k-other")
	f.page(t, ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-03-02"))
	n1, n2 := int64(f.count(t, `SELECT n FROM ledger_inbox WHERE id = ?`, uuidN(1))), int64(f.count(t, `SELECT n FROM ledger_inbox WHERE id = ?`, uuidN(2)))
	p, err := f.s.InboxProposal(ctx, n1)
	if err != nil || p.Proposal.LineKeyEntry == nil || p.Proposal.LineKeyEntry.ID != held.ID {
		t.Fatalf("%+v %v", p.Proposal.LineKeyEntry, err)
	}
	in := BookInboxInput{PayloadSHA256: p.PayloadSHA256, AccountID: f.bank, Lines: []NewLine{{Area: "IDEELL", CategoryID: f.in, AmountCents: 1000}},
		ConfirmDuplicate: true}
	var known *LineKeyKnownError
	if _, err := f.s.BookInbox(ctx, n1, in, "sub-kasse"); !errors.As(err, &known) || known.EntryID != held.ID {
		t.Fatalf("%v", err)
	}
	p2, err := f.s.InboxProposal(ctx, n2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.MatchInbox(ctx, n2, p2.PayloadSHA256, other.ID, "sub-kasse"); !errors.Is(err, ErrEntryMismatch) {
		t.Fatalf("other line_key: %v", err)
	}
	got, err := f.s.MatchInbox(ctx, n1, p.PayloadSHA256, held.ID, "sub-kasse")
	if err != nil || got.Item.State != InboxMatched || *got.Item.EntryID != held.ID {
		t.Fatalf("%+v %v", got, err)
	}
	if n := f.count(t, `SELECT count(*) FROM entries`); n != 2 {
		t.Fatalf("%d entries", n)
	}

	// Reversed: the line_key is free for the proposal, the entry keeps it.
	g := newFixture(t)
	g.connect(t, "2026-01-01")
	old := g.ledgerBooked(t, "2026-03-01", 500, "k-1")
	if _, err := g.s.ReverseEntry(ctx, old.ID, "2026-03-01", "Irrtum", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	g.page(t, ledgerEntry(1, 1, "2026-03-02"))
	n := int64(g.count(t, `SELECT n FROM ledger_inbox`))
	p, err = g.s.InboxProposal(ctx, n)
	if err != nil || p.Proposal.LineKeyEntry != nil {
		t.Fatalf("%+v %v", p.Proposal.LineKeyEntry, err)
	}
	in.PayloadSHA256, in.AccountID, in.Lines[0].CategoryID = p.PayloadSHA256, g.bank, g.in
	got, err = g.s.BookInbox(ctx, n, in, "sub-kasse")
	if err != nil || got.Entry.LineKey != nil {
		t.Fatalf("%+v %v", got.Entry, err)
	}
	// On another account the reversed entry does not hold it.
	h := newFixture(t)
	h.connect(t, "2026-01-01")
	old = h.ledgerBooked(t, "2026-03-01", 500, "k-1")
	if _, err := h.s.ReverseEntry(ctx, old.ID, "2026-03-01", "Irrtum", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	h.page(t, ledgerEntry(1, 1, "2026-03-02"))
	n = int64(h.count(t, `SELECT n FROM ledger_inbox`))
	if p, err = h.s.InboxProposal(ctx, n); err != nil {
		t.Fatal(err)
	}
	in.PayloadSHA256, in.AccountID, in.Lines[0].CategoryID = p.PayloadSHA256, h.cash, h.in
	got, err = h.s.BookInbox(ctx, n, in, "sub-kasse")
	if err != nil || got.Entry.LineKey == nil || *got.Entry.LineKey != "k-1" {
		t.Fatalf("other account keeps the line_key: %+v %v", got.Entry, err)
	}
}
