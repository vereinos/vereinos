package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

const testEpoch = "epoch-aaaaaaaaaaaaaaaa"

// uuidN is a fixed UUID for n.
func uuidN(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// ledgerEntry is entry n in revision rev on day.
func ledgerEntry(n, rev int, day string) LedgerEntry {
	return LedgerEntry{ID: uuidN(n), Rev: rev, Kind: "fees.collection", Date: day, Direction: "IN", AmountCents: 1000 * int64(n),
		AccountHint: "BANK", AreaHint: "IDEELL", CategoryHint: "mitgliedsbeitraege", Text: "Beitragseinzug", Count: 3,
		BankRef: &BankRef{MsgID: "VOS-1", LineKey: "k-1"}}
}

// connect opens the source beitraege with cutoff on f.
func (f fixture) connect(t *testing.T, cutoff string) {
	t.Helper()
	if _, err := f.s.ConnectSource(context.Background(), "beitraege", cutoff, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
}

// page stores entries after the cursor of beitraege, ending at the last
// entry's position.
func (f fixture) page(t *testing.T, entries ...LedgerEntry) PageResult {
	t.Helper()
	src, err := f.s.LedgerSource(context.Background(), "beitraege")
	if err != nil {
		t.Fatal(err)
	}
	p := InboxPage{Module: "beitraege", Epoch: testEpoch, After: src.Cursor, Cursor: src.Cursor + int64(len(entries)), Entries: entries}
	p.Head = p.Cursor
	res, err := f.s.StoreInboxPage(context.Background(), p, "sub-kasse", false)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// states is "rev:state/reason" of every row of id n by rev.
func (f fixture) states(t *testing.T, n int) string {
	t.Helper()
	return f.str(t, `SELECT group_concat(r, ' ') FROM (SELECT rev || ':' || state || coalesce('/' || reason, '') AS r
		FROM ledger_inbox WHERE id = ? ORDER BY rev)`, uuidN(n))
}

// TestInboxRules: the rules of StoreInboxPage in order, one case each
// (F8-i AK 4, 6, 7).
func TestInboxRules(t *testing.T) {
	type step struct {
		entries []LedgerEntry
		want    PageResult
	}
	booked := func(f fixture, t *testing.T) {
		if _, err := f.s.db.Exec(`UPDATE ledger_inbox SET state = 'BOOKED', decided_at = 'x', entry_id = ? WHERE id = ? AND rev = 1`,
			NewUUID(), uuidN(1)); err != nil {
			t.Fatal(err)
		}
	}
	reversal := func(n, of int) LedgerEntry {
		e := ledgerEntry(n, 1, "2026-03-05")
		e.Direction, e.Reverses = "OUT", uuidN(of)
		return e
	}
	for _, tc := range []struct {
		name  string
		steps []step
		// between runs after the first step.
		between func(fixture, *testing.T)
		want    map[int]string
	}{
		{"new entries", []step{{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-02-01")}, PageResult{Stored: 2}}},
			nil, map[int]string{1: "1:NEW", 2: "1:NEW"}},
		{"before the cutoff", []step{{[]LedgerEntry{ledgerEntry(1, 1, "2026-01-31"), ledgerEntry(2, 1, "2026-02-01")}, PageResult{Stored: 2, Ignored: 1}}},
			nil, map[int]string{1: "1:IGNORED/before_cutoff", 2: "1:NEW"}},
		{"same again changes nothing", []step{
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-02")}, PageResult{Stored: 1}},
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-02")}, PageResult{}}},
			nil, map[int]string{1: "1:NEW"}},
		{"new revision", []step{
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-02")}, PageResult{Stored: 1}},
			{[]LedgerEntry{ledgerEntry(1, 2, "2026-03-03")}, PageResult{Stored: 1, Superseded: 1}}},
			nil, map[int]string{1: "1:SUPERSEDED/new_rev 2:NEW"}},
		{"old revision after a newer one", []step{
			{[]LedgerEntry{ledgerEntry(1, 3, "2026-03-02")}, PageResult{Stored: 1}},
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-02")}, PageResult{Stored: 1, Superseded: 1}}},
			nil, map[int]string{1: "1:SUPERSEDED/old_rev 3:NEW"}},
		{"new revision supersedes an ignored one", []step{
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-01-02")}, PageResult{Stored: 1, Ignored: 1}},
			{[]LedgerEntry{ledgerEntry(1, 2, "2026-03-02")}, PageResult{Stored: 1, Superseded: 1}}},
			nil, map[int]string{1: "1:SUPERSEDED/new_rev 2:NEW"}},
		{"revision moved before the cutoff", []step{
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-02")}, PageResult{Stored: 1}},
			{[]LedgerEntry{ledgerEntry(1, 2, "2026-01-02")}, PageResult{Stored: 1, Ignored: 1, Superseded: 1}}},
			nil, map[int]string{1: "1:SUPERSEDED/new_rev 2:IGNORED/before_cutoff"}},
		{"reversal of a new entry", []step{
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-05")}, PageResult{Stored: 1}},
			{[]LedgerEntry{reversal(2, 1)}, PageResult{Stored: 1, Superseded: 2}}},
			nil, map[int]string{1: "1:SUPERSEDED/reversed", 2: "1:SUPERSEDED/reversed"}},
		{"reversal of a booked entry", []step{
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-05")}, PageResult{Stored: 1}},
			{[]LedgerEntry{reversal(2, 1)}, PageResult{Stored: 1}}},
			booked, map[int]string{1: "1:BOOKED", 2: "1:NEW"}},
		{"reversal of an unknown entry", []step{{[]LedgerEntry{reversal(2, 9)}, PageResult{Stored: 1}}},
			nil, map[int]string{2: "1:NEW"}},
		// Rule 5 of F8-ii: with a booked revision the reversal stays the
		// proposal, open revisions before or after it cancel out.
		{"reversal of a booked entry with a newer revision", []step{
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-05")}, PageResult{Stored: 1}},
			{[]LedgerEntry{ledgerEntry(1, 2, "2026-03-05")}, PageResult{Stored: 1}},
			{[]LedgerEntry{reversal(2, 1)}, PageResult{Stored: 1, Superseded: 1}}},
			booked, map[int]string{1: "1:BOOKED 2:SUPERSEDED/reversed", 2: "1:NEW"}},
		{"revision after a reversal of a booked entry", []step{
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-05")}, PageResult{Stored: 1}},
			{[]LedgerEntry{reversal(2, 1)}, PageResult{Stored: 1}},
			{[]LedgerEntry{ledgerEntry(1, 3, "2026-03-06")}, PageResult{Stored: 1, Superseded: 1}}},
			booked, map[int]string{1: "1:BOOKED 3:SUPERSEDED/reversed", 2: "1:NEW"}},
		{"reversal and revision in one page after a booking", []step{
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-05")}, PageResult{Stored: 1}},
			{[]LedgerEntry{ledgerEntry(1, 2, "2026-03-05"), reversal(2, 1), ledgerEntry(1, 3, "2026-03-06")}, PageResult{Stored: 3, Superseded: 2}}},
			booked, map[int]string{1: "1:BOOKED 2:SUPERSEDED/reversed 3:SUPERSEDED/reversed", 2: "1:NEW"}},
		{"revision after a cancelled reversal, nothing booked", []step{
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-05")}, PageResult{Stored: 1}},
			{[]LedgerEntry{reversal(2, 1)}, PageResult{Stored: 1, Superseded: 2}},
			{[]LedgerEntry{ledgerEntry(1, 2, "2026-03-06")}, PageResult{Stored: 1}}},
			nil, map[int]string{1: "1:SUPERSEDED/reversed 2:NEW", 2: "1:SUPERSEDED/reversed"}},
		{"entry after its reversal, nothing booked", []step{
			{[]LedgerEntry{reversal(2, 1)}, PageResult{Stored: 1}},
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-05")}, PageResult{Stored: 1}}},
			nil, map[int]string{1: "1:NEW", 2: "1:NEW"}},
		{"conflict", []step{
			{[]LedgerEntry{ledgerEntry(1, 1, "2026-03-02")}, PageResult{Stored: 1}},
			{[]LedgerEntry{func() LedgerEntry { e := ledgerEntry(1, 1, "2026-03-02"); e.AmountCents++; return e }()}, PageResult{Conflicts: 1}},
			{[]LedgerEntry{func() LedgerEntry { e := ledgerEntry(1, 1, "2026-03-02"); e.AmountCents += 2; return e }()}, PageResult{}}},
			nil, map[int]string{1: "1:NEW"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.connect(t, "2026-02-01")
			for i, st := range tc.steps {
				if i == 1 && tc.between != nil {
					tc.between(f, t)
				}
				got := f.page(t, st.entries...)
				got.Audited = false
				if got != st.want {
					t.Fatalf("step %d: %+v, want %+v", i, got, st.want)
				}
			}
			for n, want := range tc.want {
				if got := f.states(t, n); got != want {
					t.Errorf("id %d: %q, want %q", n, got, want)
				}
			}
		})
	}
}

// TestInboxConflict: a conflict keeps state and content, holds the first
// differing version and writes INBOX_CONFLICT once (AK 8).
func TestInboxConflict(t *testing.T) {
	f := newFixture(t)
	f.connect(t, "2026-01-01")
	orig := ledgerEntry(1, 1, "2026-03-02")
	f.page(t, orig)
	_, origSum := orig.Canonical()
	other := orig
	other.Text = "Beitragseinzug geändert"
	raw, otherSum := other.Canonical()
	f.page(t, other)
	if got := f.str(t, `SELECT payload_sha256 || ' ' || conflict_sha256 || ' ' || conflict_payload || ' ' || text FROM ledger_inbox`); got != origSum+" "+otherSum+" "+string(raw)+" Beitragseinzug" {
		t.Fatalf("%s", got)
	}
	third := orig
	third.Count = 4
	f.page(t, third)
	f.page(t, other)
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'INBOX_CONFLICT' AND object_id = ?`, "beitraege/"+orig.ID+"/1"); n != 1 {
		t.Fatalf("%d conflicts in the log", n)
	}
	if got := f.str(t, `SELECT conflict_sha256 FROM ledger_inbox`); got != otherSum {
		t.Fatalf("first conflict replaced: %s", got)
	}
}

// TestInboxCanonicalBound: the largest entry the contract allows fits
// into conflict_payload.
func TestInboxCanonicalBound(t *testing.T) {
	e := LedgerEntry{ID: uuidN(1), Rev: 1000, Kind: strings.Repeat("a", 64), Date: "2026-12-31", Direction: "OUT", AmountCents: 100_000_000_000,
		AccountHint: "CASH", AreaHint: "IDEELL", CategoryHint: "a" + strings.Repeat("b", 63), Text: strings.Repeat("<", 140), Count: 1_000_000,
		BankRef:  &BankRef{MsgID: strings.Repeat("'", 35), PmtInfID: strings.Repeat("+", 35), EndToEndID: strings.Repeat("/", 35), LineKey: strings.Repeat("k", 64)},
		Reverses: uuidN(2), DocRef: strings.Repeat("D", 32)}
	if !e.valid(latestEntryDate(today)) {
		t.Fatal("largest entry invalid")
	}
	raw, _ := e.Canonical()
	if len(raw) > 2048 {
		t.Fatalf("%d bytes", len(raw))
	}
	f := newFixture(t)
	f.connect(t, "2026-01-01")
	f.page(t, e)
	e.Count--
	if res := f.page(t, e); res.Conflicts != 1 {
		t.Fatalf("%+v", res)
	}
}

// TestInboxStoreChecks: the store refuses what the contract forbids even
// if the fetch let it through, and a page whose cursor moved.
func TestInboxStoreChecks(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.connect(t, "2026-01-01")
	good := ledgerEntry(1, 1, "2026-03-02")
	bad := map[string]func(*LedgerEntry){
		"control character": func(e *LedgerEntry) { e.Text = "a\u0007b" },
		"format character":  func(e *LedgerEntry) { e.Text = "a\u202eb" },
		"text too long":     func(e *LedgerEntry) { e.Text = strings.Repeat("x", 141) },
		"no date":           func(e *LedgerEntry) { e.Date = "2026-02-30" },
		"reverses itself":   func(e *LedgerEntry) { e.Reverses = e.ID },
		"amount zero":       func(e *LedgerEntry) { e.AmountCents = 0 },
		"empty bank_ref":    func(e *LedgerEntry) { e.BankRef = &BankRef{} },
		"html in doc_ref":   func(e *LedgerEntry) { e.DocRef = "<b>" },
		"rev 1001":          func(e *LedgerEntry) { e.Rev = 1001 },
	}
	for name, change := range bad {
		e := good
		change(&e)
		_, err := f.s.StoreInboxPage(ctx, InboxPage{Module: "beitraege", Epoch: testEpoch, Head: 1, Cursor: 1, Entries: []LedgerEntry{e}}, "", false)
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, p := range map[string]InboxPage{
		"cursor above head": {Module: "beitraege", Epoch: testEpoch, Head: 1, Cursor: 2},
		"bad epoch":         {Module: "beitraege", Epoch: "short", Head: 1, Cursor: 1},
	} {
		if _, err := f.s.StoreInboxPage(ctx, p, "", false); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	f.page(t, good)
	if _, err := f.s.StoreInboxPage(ctx, InboxPage{Module: "beitraege", Epoch: testEpoch, Head: 5, After: 0, Cursor: 1, Entries: []LedgerEntry{good}}, "", false); !errors.Is(err, ErrInboxMoved) {
		t.Fatalf("stale cursor: %v", err)
	}
	if _, err := f.s.StoreInboxPage(ctx, InboxPage{Module: "beitraege", Epoch: "epoch-bbbbbbbbbbbbbbbb", Head: 5, After: 1, Cursor: 1}, "", false); !errors.Is(err, ErrInboxMoved) {
		t.Fatalf("other epoch: %v", err)
	}
	if _, err := f.s.StoreInboxPage(ctx, InboxPage{Module: "spenden", Epoch: testEpoch, Head: 1, Cursor: 1}, "", false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown source: %v", err)
	}
}

// TestInboxFeedBounds: every CHECK of ledger_inbox and ledger_sources a
// feed reaches, at its edge from the feed side. What valid() lets through
// the database takes; what it refuses is ErrInvalid, never a failed
// CHECK that would leave the source stuck on the page.
func TestInboxFeedBounds(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.connect(t, "2026-01-01")
	upper := "ABCDEF00-0000-4000-8000-000000000001"
	for i, tc := range []struct {
		name   string
		change func(*LedgerEntry)
		ok     bool
	}{
		{"id upper case", func(e *LedgerEntry) { e.ID = upper }, false},
		{"rev 1000", func(e *LedgerEntry) { e.Rev = 1000 }, true},
		{"rev 0", func(e *LedgerEntry) { e.Rev = 0 }, false},
		{"kind 64", func(e *LedgerEntry) { e.Kind = strings.Repeat("k", 64) }, true},
		{"kind 65", func(e *LedgerEntry) { e.Kind = strings.Repeat("k", 65) }, false},
		{"kind upper case", func(e *LedgerEntry) { e.Kind = "Fees" }, false},
		{"date year 0", func(e *LedgerEntry) { e.Date = "0000-01-01" }, true},
		{"date year 1", func(e *LedgerEntry) { e.Date = "0001-01-01" }, true},
		{"date end of next year", func(e *LedgerEntry) { e.Date = "2027-12-31" }, true},
		{"date after next year", func(e *LedgerEntry) { e.Date = "2028-01-01" }, false},
		{"date 9995", func(e *LedgerEntry) { e.Date = "9995-06-01" }, false},
		{"date 9999", func(e *LedgerEntry) { e.Date = "9999-12-31" }, false},
		{"direction lower case", func(e *LedgerEntry) { e.Direction = "in" }, false},
		{"amount 1", func(e *LedgerEntry) { e.AmountCents = 1 }, true},
		{"amount highest", func(e *LedgerEntry) { e.AmountCents = 100_000_000_000 }, true},
		{"amount above", func(e *LedgerEntry) { e.AmountCents = 100_000_000_001 }, false},
		{"amount negative", func(e *LedgerEntry) { e.AmountCents = -1 }, false},
		{"account lower case", func(e *LedgerEntry) { e.AccountHint = "bank" }, false},
		{"area WGB", func(e *LedgerEntry) { e.AreaHint = "WGB" }, true},
		{"area unknown", func(e *LedgerEntry) { e.AreaHint = "SPORT" }, false},
		{"category 64", func(e *LedgerEntry) { e.CategoryHint = strings.Repeat("c", 64) }, true},
		{"category 65", func(e *LedgerEntry) { e.CategoryHint = strings.Repeat("c", 65) }, false},
		{"text 140 runes of 4 bytes", func(e *LedgerEntry) { e.Text = strings.Repeat("\U0001F600", 140) }, true},
		{"text 140 line separators", func(e *LedgerEntry) { e.Text = strings.Repeat("\u2028", 140) }, true},
		{"text 141", func(e *LedgerEntry) { e.Text = strings.Repeat("ü", 141) }, false},
		{"text empty", func(e *LedgerEntry) { e.Text = "" }, false},
		{"text not UTF-8", func(e *LedgerEntry) { e.Text = "a\xffb" }, false},
		{"count highest", func(e *LedgerEntry) { e.Count = 1_000_000 }, true},
		{"count above", func(e *LedgerEntry) { e.Count = 1_000_001 }, false},
		{"bank_ref largest", func(e *LedgerEntry) {
			e.BankRef = &BankRef{MsgID: strings.Repeat("'", 35), PmtInfID: strings.Repeat("+", 35), EndToEndID: strings.Repeat("/", 35), LineKey: strings.Repeat("k", 64)}
		}, true},
		{"bank_ref field 36", func(e *LedgerEntry) { e.BankRef = &BankRef{MsgID: strings.Repeat("m", 36)} }, false},
		{"bank_ref empty", func(e *LedgerEntry) { e.BankRef = &BankRef{} }, false},
		{"reverses upper case", func(e *LedgerEntry) { e.Reverses = upper }, false},
		{"doc_ref 32", func(e *LedgerEntry) { e.DocRef = strings.Repeat("d", 32) }, true},
		{"doc_ref 33", func(e *LedgerEntry) { e.DocRef = strings.Repeat("d", 33) }, false},
	} {
		e := ledgerEntry(100+i, 1, "2026-03-02")
		tc.change(&e)
		src, err := f.s.LedgerSource(ctx, "beitraege")
		if err != nil {
			t.Fatal(err)
		}
		p := InboxPage{Module: "beitraege", Epoch: testEpoch, After: src.Cursor, Cursor: src.Cursor + 1, Head: src.Cursor + 1, Entries: []LedgerEntry{e}}
		_, err = f.s.StoreInboxPage(ctx, p, "", false)
		switch {
		case tc.ok && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case !tc.ok && !errors.Is(err, ErrInvalid):
			t.Errorf("%s: %v, want ErrInvalid", tc.name, err)
		}
	}
	// retain_until of an entry of the year 0 and of the last allowed day,
	// each superseded by a later revision (supersededUntil).
	for n, days := range map[int][2]string{900: {"0000-01-01", "2026-03-02"}, 901: {"2027-12-31", "2027-12-31"}} {
		f.page(t, ledgerEntry(n, 1, days[0]))
		f.page(t, ledgerEntry(n, 2, days[1]))
	}
	if got := f.str(t, `SELECT group_concat(state || ' ' || retain_until, ', ') FROM (SELECT state, retain_until FROM ledger_inbox
		WHERE id IN (?, ?) ORDER BY id, rev)`, uuidN(900), uuidN(901)); got != "SUPERSEDED 0010-12-31, NEW 2036-12-31, SUPERSEDED 2037-12-31, NEW 2037-12-31" {
		t.Fatalf("%s", got)
	}

	src, err := f.s.LedgerSource(ctx, "beitraege")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		head int64
		want error
	}{{maxSeq + 1, ErrInvalid}, {maxSeq, nil}} {
		p := InboxPage{Module: "beitraege", Epoch: testEpoch, After: src.Cursor, Cursor: src.Cursor, Head: tc.head}
		if _, err := f.s.StoreInboxPage(ctx, p, "", false); !errors.Is(err, tc.want) {
			t.Errorf("page head %d: %v", tc.head, err)
		}
		if err := f.s.ResetInboxSource(ctx, "beitraege", "epoch-bbbbbbbbbbbbbbbb", tc.head, ""); !errors.Is(err, tc.want) {
			t.Errorf("reset head %d: %v", tc.head, err)
		}
	}
}

// TestConnectSource: the cutoff is between January 1st of the earliest
// open year and December 31st of the latest year (AK 3).
func TestConnectSource(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.s.OpenYear(ctx, 2027, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		module, cutoff string
		want           error
	}{
		{"beitraege", "2025-12-31", ErrInvalidCutoff},
		{"beitraege", "2028-01-01", ErrInvalidCutoff},
		{"beitraege", "2026-02-30", ErrInvalidCutoff},
		{"beitraege", "", ErrInvalidCutoff},
		{"Beitraege", "2026-01-01", ErrInvalid},
		{"a-very-long-module-id-x", "2026-01-01", ErrInvalid},
		{"beitraege", "2027-12-31", nil},
		{"beitraege", "2026-01-01", ErrAlreadyConnected},
		{"spenden", "2026-01-01", nil},
	} {
		_, err := f.s.ConnectSource(ctx, tc.module, tc.cutoff, "sub-kasse")
		if !errors.Is(err, tc.want) && !(tc.want == nil && err == nil) {
			t.Errorf("%s %s: %v, want %v", tc.module, tc.cutoff, err, tc.want)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'INBOX_SOURCE' AND detail = 'CONNECTED' AND sub = 'sub-kasse'`); n != 2 {
		t.Fatalf("%d CONNECTED", n)
	}
	for i := 0; i < MaxLedgerSources-2; i++ {
		if _, err := f.s.ConnectSource(ctx, fmt.Sprintf("quelle-%d", i), "2026-01-01", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.s.ConnectSource(ctx, "noch-eine", "2026-01-01", ""); !errors.Is(err, ErrTooManySources) {
		t.Fatalf("21st source: %v", err)
	}
	if _, err := f.s.db.Exec(`UPDATE ledger_sources SET cutoff_on = '2026-06-01' WHERE module = 'beitraege'`); err == nil {
		t.Fatal("cutoff changed")
	}
	if _, err := f.s.db.Exec(`UPDATE ledger_sources SET connected_by_sub = NULL WHERE module = 'beitraege'`); err != nil {
		t.Fatalf("clearing the sub: %v", err)
	}

	empty := open(t, filepath.Join(t.TempDir(), "finanzen.db"), Options{Now: func() time.Time { return today }})
	if _, err := empty.ConnectSource(ctx, "beitraege", "2026-01-01", ""); !errors.Is(err, ErrNoOpenYear) {
		t.Fatalf("without a year: %v", err)
	}
	if d, err := empty.CutoffDefault(ctx); err != nil || d != nil {
		t.Fatalf("%v %v", d, err)
	}
	if d, err := f.s.CutoffDefault(ctx); err != nil || *d != "2026-01-01" {
		t.Fatalf("%v %v", d, err)
	}
}

// TestInboxFailures: failures count up with the first time kept, success
// clears them, the notification is remembered per disturbance (AK 10).
func TestInboxFailures(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.connect(t, "2026-01-01")
	var src LedgerSource
	var err error
	for i := 1; i <= 3; i++ {
		if src, err = f.s.InboxSourceFailed(ctx, "beitraege", SourceUnavailable); err != nil || src.Failures != i {
			t.Fatalf("%d: %+v %v", i, src, err)
		}
	}
	if err := f.s.MarkInboxNotified(ctx, "beitraege", *src.FailingSince); err != nil {
		t.Fatal(err)
	}
	if src, _ = f.s.LedgerSource(ctx, "beitraege"); src.NotifiedAt == nil || *src.LastError != SourceUnavailable {
		t.Fatalf("%+v", src)
	}
	if _, err := f.s.InboxSourceFailed(ctx, "beitraege", "weird"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	f.page(t)
	if src, _ = f.s.LedgerSource(ctx, "beitraege"); src.Failures != 0 || src.FailingSince != nil || src.NotifiedAt != nil || src.LastError != nil || src.LastOKAt == nil {
		t.Fatalf("after success: %+v", src)
	}
}

// TestInboxTriggers: the content of a row never changes, a row is not
// deleted before retain_until (AK 1).
func TestInboxTriggers(t *testing.T) {
	f := newFixture(t)
	f.connect(t, "2026-01-01")
	f.page(t, ledgerEntry(1, 1, "2026-03-02"))
	for _, q := range []string{
		`UPDATE ledger_inbox SET amount_cents = 1`,
		`UPDATE ledger_inbox SET text = 'x'`,
		`UPDATE ledger_inbox SET bank_ref = NULL`,
		`UPDATE ledger_inbox SET payload_sha256 = '` + strings.Repeat("0", 64) + `'`,
		`UPDATE ledger_inbox SET date = '2026-03-03'`,
		`DELETE FROM ledger_inbox`,
	} {
		if _, err := f.s.db.Exec(q); err == nil {
			t.Errorf("%s went through", q)
		}
	}
	for _, q := range []string{
		`UPDATE ledger_inbox SET state = 'IGNORED', reason = 'manual', decided_at = 'x'`,
		`UPDATE ledger_inbox SET retain_until = '2000-01-01'`,
		`DELETE FROM ledger_inbox`,
	} {
		if _, err := f.s.db.Exec(q); err != nil {
			t.Errorf("%s: %v", q, err)
		}
	}
}

// TestPurgeInbox: IGNORED goes one year after the decision, every other
// row after December 31st of its year plus ten years (AK 11). The store
// runs years ago, so the trigger's clock (the real one) lets go.
func TestPurgeInbox(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2023, 3, 1, 11, 0, 0, 0, time.UTC)
	s := open(t, filepath.Join(t.TempDir(), "finanzen.db"), Options{Now: func() time.Time { return now }})
	if _, err := s.OpenYear(ctx, 2015, "sub"); err != nil {
		t.Fatal(err)
	}
	f := fixture{s: s}
	f.connect(t, "2015-02-01")
	f.page(t, ledgerEntry(1, 1, "2015-01-15"), ledgerEntry(2, 1, "2015-03-02"))
	if got := f.str(t, `SELECT group_concat(retain_until, ' ') FROM (SELECT retain_until FROM ledger_inbox ORDER BY n)`); got != "2024-03-01 2025-12-31" {
		t.Fatalf("retain_until %s", got)
	}
	for _, tc := range []struct {
		day  string
		want int
	}{{"2024-03-01", 0}, {"2024-03-02", 1}, {"2025-12-31", 0}, {"2026-01-01", 1}, {"2026-01-02", 0}} {
		d, err := time.Parse(time.DateOnly, tc.day)
		if err != nil {
			t.Fatal(err)
		}
		now = d.Add(11 * time.Hour)
		if got, err := s.PurgeInbox(ctx); err != nil || got != tc.want {
			t.Fatalf("%s: purged %d, want %d: %v", tc.day, got, tc.want, err)
		}
	}
}

// TestMigrateToInbox: a database of 2026.11.50 (migrations up to 0018)
// with data migrates to 0019 without touching it (AK 1).
func TestMigrateToInbox(t *testing.T) {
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
		if strings.HasSuffix(n, "_ledger_inbox.sql") {
			break
		}
		body, err := fs.ReadFile(migrationFiles, n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: body}
	}
	if len(old) != 18 {
		t.Fatalf("%d migrations before the inbox", len(old))
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO settings (id, created_at) VALUES (1, '2025-01-01T00:00:00.000000Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2026, 'OPEN', 'x')`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s := open(t, p, Options{Now: func() time.Time { return today }})
	f := fixture{s: s}
	if n := f.count(t, `SELECT count(*) FROM schema_migrations WHERE name = '0019_ledger_inbox.sql'`); n != 1 {
		t.Fatal("not migrated")
	}
	f.connect(t, "2026-01-01")
	f.page(t, ledgerEntry(1, 1, "2026-03-02"))
	if n := f.count(t, `SELECT count(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Fatalf("%d foreign key violations", n)
	}
}
