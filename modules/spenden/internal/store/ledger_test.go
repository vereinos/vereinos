package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// feedRow is an entry of ledger_feed with its internal columns.
type feedRow struct {
	seq                         int64
	id                          string
	rev                         int
	kind, date, direction, text string
	amount                      int64
	count                       int
	account                     string
	category                    *string
	reverses                    *string
	method                      string
}

func feedRows(t *testing.T, db *sql.DB) []feedRow {
	t.Helper()
	rows, err := db.Query(`SELECT seq, id, rev, kind, date, direction, text, amount_cents, count, account_hint, category_hint, reverses, method
		FROM ledger_feed ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []feedRow
	for rows.Next() {
		var r feedRow
		if err := rows.Scan(&r.seq, &r.id, &r.rev, &r.kind, &r.date, &r.direction, &r.text, &r.amount, &r.count, &r.account, &r.category,
			&r.reverses, &r.method); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

type total struct {
	amount int64
	count  int
}

func keyOf(kind, date, method string) string { return kind + "|" + date + "|" + method }

// latest is the total of every key whose newest entry is not a reversal.
func latest(rows []feedRow) map[string]total {
	last := map[string]feedRow{}
	for _, r := range rows {
		last[keyOf(r.kind, r.date, r.method)] = r
	}
	out := map[string]total{}
	for k, r := range last {
		if r.reverses == nil {
			out[k] = total{r.amount, r.count}
		}
	}
	return out
}

// expected sums the donations of s without the code of the feed: money
// not cancelled for another reason than RETURNED by day received, the
// RETURNED cancellations by their day of entry in Berlin.
func expected(t *testing.T, s *Store) map[string]total {
	t.Helper()
	all, err := s.Donations(context.Background(), DonationFilter{})
	if err != nil {
		t.Fatal(err)
	}
	reason := map[string]string{}
	for _, d := range all {
		if d.CancelsID != nil {
			reason[*d.CancelsID] = *d.CancelReason
		}
	}
	out := map[string]total{}
	add := func(k string, amount int64) {
		v := out[k]
		out[k] = total{v.amount + amount, v.count + 1}
	}
	for _, d := range all {
		if d.Kind != KindMoney {
			continue
		}
		earmark := "free"
		if d.Earmark != nil {
			earmark = "earmarked"
		}
		switch {
		case d.CancelsID == nil:
			if r, ok := reason[d.ID]; !ok || r == "RETURNED" {
				add(keyOf("donations."+earmark, d.ReceivedOn, d.Method), d.AmountCents)
			}
		case *d.CancelReason == "RETURNED":
			at, err := time.Parse(timeLayout, d.CreatedAt)
			if err != nil {
				t.Fatal(err)
			}
			add(keyOf("donations.refund."+earmark, at.In(berlin).Format(time.DateOnly), d.Method), -d.AmountCents)
		}
	}
	return out
}

// oldDatabase creates a database of migration 0008 at path with money
// donations and cancellations of all three reasons.
func oldDatabase(t *testing.T, path string) {
	t.Helper()
	ctx := context.Background()
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if strings.HasPrefix(filepath.Base(name), "0009") {
			continue
		}
		raw, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: raw}
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	const donor = "d0000000-0000-4000-8000-000000000000"
	if _, err := db.Exec(`INSERT INTO donors (id, member, created_at, retain_until) VALUES (?, ?, '2026-03-01T10:00:00.000000Z', '2034-12-31')`,
		donor, pseudo("m1")); err != nil {
		t.Fatal(err)
	}
	give := func(n int, day string, cents int64, method string, earmark any) string {
		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
		if _, err := db.Exec(`INSERT INTO donations (id, donor_id, kind, received_on, amount_cents, method, earmark, consideration, member_obligation,
			source, created_at, retain_until) VALUES (?, ?, 'MONEY', ?, ?, ?, ?, 0, 0, 'MANUAL', ?, '2034-12-31')`,
			id, donor, day, cents, method, earmark, day+"T10:00:00.000000Z"); err != nil {
			t.Fatal(err)
		}
		return id
	}
	cancel := func(n int, of, reason, at string) {
		if _, err := db.Exec(`INSERT INTO donations (id, donor_id, kind, received_on, amount_cents, method, earmark, consideration, member_obligation,
			cancels_id, cancel_reason, source, created_at, retain_until)
			SELECT ?, donor_id, kind, received_on, -amount_cents, method, earmark, consideration, member_obligation, id, ?, 'MANUAL', ?, retain_until
			FROM donations WHERE id = ?`, fmt.Sprintf("10000000-0000-4000-8000-%012d", n), reason, at, of); err != nil {
			t.Fatal(err)
		}
	}
	give(1, "2026-03-01", 1000, "TRANSFER", nil)
	give(2, "2026-03-01", 2500, "TRANSFER", nil)
	give(3, "2026-03-01", 700, "CASH", "Jugendarbeit")
	cancel(4, give(4, "2026-03-02", 400, "DEBIT", nil), "ENTRY_ERROR", "2026-03-02T11:00:00.000000Z")
	// 23:30 UTC on the 4th is 00:30 on the 5th in Berlin.
	cancel(5, give(5, "2026-03-03", 900, "BANK_DEPOSIT", "Jugendarbeit"), "RETURNED", "2026-03-04T23:30:00.000000Z")
	cancel(6, give(6, "2026-03-01", 300, "TRANSFER", nil), "OTHER", "2026-03-06T11:00:00.000000Z")
}

func epochHead(t *testing.T, s *Store) (string, int64) {
	t.Helper()
	p, err := s.Ledger(context.Background(), 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	return p.Epoch, p.Head
}

// TestMigration0009: a database of 0008 with donations gets the feed with
// one entry rev 1 per key at the first start, sorted by day; the triggers
// stop UPDATE and an early DELETE; a second start changes nothing (S7-i
// AK 2, AK 9).
func TestMigration0009(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spenden.db")
	oldDatabase(t, path)
	now := time.Date(2026, 3, 10, 11, 0, 0, 0, time.UTC)
	s := open(t, path, Options{Now: func() time.Time { return now }})
	donations, refunds := "donations", (*string)(nil)
	want := []feedRow{
		{seq: 1, rev: 1, kind: "donations.free", date: "2026-03-01", direction: "IN", text: "Geldspenden, Überweisung, ohne Zweckbindung, 2 Spenden", amount: 3500, count: 2,
			account: "BANK", category: &donations, method: "TRANSFER"},
		{seq: 2, rev: 1, kind: "donations.earmarked", date: "2026-03-01", direction: "IN", text: "Geldspenden, bar, zweckgebunden, 1 Spende", amount: 700, count: 1,
			account: "CASH", category: &donations, method: "CASH"},
		{seq: 3, rev: 1, kind: "donations.earmarked", date: "2026-03-03", direction: "IN", text: "Geldspenden, Bareinzahlung bei der Bank, zweckgebunden, 1 Spende",
			amount: 900, count: 1, account: "BANK", category: &donations, method: "BANK_DEPOSIT"},
		{seq: 4, rev: 1, kind: "donations.refund.earmarked", date: "2026-03-05", direction: "OUT",
			text: "Rückzahlung Geldspenden, Bareinzahlung bei der Bank, zweckgebunden, 1 Spende", amount: 900, count: 1, account: "BANK", category: refunds,
			method: "BANK_DEPOSIT"},
	}
	got := feedRows(t, s.db)
	if len(got) != len(want) {
		t.Fatalf("%d entries, want %d: %+v", len(got), len(want), got)
	}
	for i, g := range got {
		w := want[i]
		w.id = g.id
		if g.reverses != nil || g.seq != w.seq || g.rev != w.rev || g.kind != w.kind || g.date != w.date || g.direction != w.direction ||
			g.text != w.text || g.amount != w.amount || g.count != w.count || g.account != w.account || g.method != w.method ||
			(g.category == nil) != (w.category == nil) || (g.category != nil && *g.category != *w.category) {
			t.Errorf("entry %d: %+v, want %+v", i, g, w)
		}
	}
	if !maps.Equal(latest(got), expected(t, s)) {
		t.Fatalf("feed %v, donations %v", latest(got), expected(t, s))
	}
	for _, q := range []string{
		`UPDATE ledger_feed SET text = 'x' WHERE seq = 1`,
		`UPDATE ledger_feed SET retain_until = '2000-12-31' WHERE seq = 1`,
		`DELETE FROM ledger_feed WHERE seq = 1`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s passed", q)
		}
	}
	epoch, head := epochHead(t, s)
	if len(epoch) < 16 || head != 4 {
		t.Fatalf("epoch %q head %d", epoch, head)
	}
	s.Close()
	s = open(t, path, Options{Now: func() time.Time { return now }})
	if e, h := epochHead(t, s); e != epoch || h != head || len(feedRows(t, s.db)) != 4 {
		t.Fatalf("second start: epoch %q head %d", e, h)
	}
}

// TestLedgerTextChange: entries written with the texts of an earlier
// build ("frei (1)") get no new revision when their total is unchanged,
// neither at a restart nor when the key is brought up to date.
func TestLedgerTextChange(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "spenden.db")
	oldDatabase(t, path)
	now := time.Date(2026, 3, 10, 11, 0, 0, 0, time.UTC)
	s := open(t, path, Options{Now: func() time.Time { return now }})
	if _, err := s.db.Exec(`INSERT INTO ledger_feed (id, rev, kind, date, direction, amount_cents, account_hint, area_hint, category_hint,
		text, count, reverses, method, earmarked, retain_until)
		SELECT id, rev + 1, kind, date, direction, amount_cents, account_hint, area_hint, category_hint,
		'Geldspenden, Überweisung, frei (2)', count, reverses, method, earmarked, retain_until FROM ledger_feed WHERE seq = 1`); err != nil {
		t.Fatal(err)
	}
	before := feedRows(t, s.db)
	s.Close()
	s = open(t, path, Options{Now: func() time.Time { return now }})
	if got := feedRows(t, s.db); len(got) != len(before) {
		t.Fatalf("restart wrote %d entries", len(got)-len(before))
	}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		keys, err := allLedgerKeys(ctx, tx)
		if err != nil {
			return err
		}
		return s.updateLedger(ctx, tx, keys)
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := feedRows(t, s.db); len(got) != len(before) {
		t.Fatalf("update wrote %d entries: %+v", len(got)-len(before), got[len(before):])
	}
}

// TestLedgerText: kind without earmark spelled out, number of donations
// in words.
func TestLedgerText(t *testing.T) {
	for _, tc := range []struct {
		kind     int
		method   string
		count    int
		reversal bool
		want     string
	}{
		{0, "TRANSFER", 3, false, "Geldspenden, Überweisung, ohne Zweckbindung, 3 Spenden"},
		{1, "CASH", 1, false, "Geldspenden, bar, zweckgebunden, 1 Spende"},
		{2, "DEBIT", 1, false, "Rückzahlung Geldspenden, Lastschrift, ohne Zweckbindung, 1 Spende"},
		{3, "OTHER", 2, true, "Storno: Rückzahlung Geldspenden, sonstige Zahlart, zweckgebunden, 2 Spenden"},
	} {
		if got := ledgerText(ledgerKinds[tc.kind], tc.method, tc.count, tc.reversal); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

// TestLedgerRefundIndex: the refunds of a day are found by index, not by
// reading every donation.
func TestLedgerRefundIndex(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "spenden.db"), Options{})
	rows, err := s.db.Query(`EXPLAIN QUERY PLAN SELECT coalesce(sum(-amount_cents), 0), count(*) FROM donations
		WHERE kind = ? AND cancel_reason = 'RETURNED' AND created_at >= ? AND created_at < ? AND method = ? AND (earmark IS NOT NULL) = ?`,
		KindMoney, "a", "b", "CASH", true)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if !strings.Contains(strings.Join(plan, "; "), "donations_returned_at") {
		t.Errorf("plan %q", plan)
	}
}

func refundText(n int) string {
	if n == 1 {
		return "Rückzahlung Geldspenden, bar, zweckgebunden, 1 Spende"
	}
	return fmt.Sprintf("Rückzahlung Geldspenden, bar, zweckgebunden, %d Spenden", n)
}

// TestLedgerStartInterrupted: a first start that fails half-way through
// the entries leaves neither an epoch nor an entry; the next one writes
// them all, the one after that nothing (S7-i AK 9).
func TestLedgerStartInterrupted(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "spenden.db")
	oldDatabase(t, path)
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, migrationFiles); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER stop_ledger BEFORE INSERT ON ledger_feed WHEN (SELECT count(*) FROM ledger_feed) >= 2
		BEGIN SELECT RAISE(ABORT, 'stop'); END`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	now := time.Date(2026, 3, 10, 11, 0, 0, 0, time.UTC)
	if _, err := Open(ctx, path, Options{Now: func() time.Time { return now }}); err == nil {
		t.Fatal("start with a failing entry passed")
	}
	db, err = openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	var states, entries int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM ledger_state), (SELECT count(*) FROM ledger_feed)`).Scan(&states, &entries); err != nil {
		t.Fatal(err)
	}
	if states != 0 || entries != 0 {
		t.Fatalf("%d states %d entries after the failed start", states, entries)
	}
	if _, err := db.Exec(`DROP TRIGGER stop_ledger`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s := open(t, path, Options{Now: func() time.Time { return now }})
	epoch, head := epochHead(t, s)
	if head != 4 || !maps.Equal(latest(feedRows(t, s.db)), expected(t, s)) {
		t.Fatalf("head %d", head)
	}
	s.Close()
	s = open(t, path, Options{Now: func() time.Time { return now }})
	if e, h := epochHead(t, s); e != epoch || h != head {
		t.Fatalf("third start: epoch %q head %d", e, h)
	}
}

// TestLedgerRevisions: entering, a second donation on the same day, a
// cancellation ENTRY_ERROR, the cancellation of the last donation of the
// key and a new donation after it (S7-i AK 4).
func TestLedgerRevisions(t *testing.T) {
	ctx := context.Background()
	s := openClock(t, "2026-11-24", key(t, 1))
	gift := func(cents int64) Donation {
		t.Helper()
		d := memberDonation(pseudo("m1"), "2026-11-02", cents)
		added, err := s.AddDonations(ctx, []NewDonation{d}, "sub-k")
		if err != nil {
			t.Fatal(err)
		}
		return added[0]
	}
	cancel := func(d Donation, reason string) {
		t.Helper()
		if _, err := s.CancelDonation(ctx, d.ID, reason, "sub-k"); err != nil {
			t.Fatal(err)
		}
	}
	var first, second Donation
	for i, step := range []struct {
		name     string
		do       func()
		rev      int
		amount   int64
		count    int
		dir      string
		reverses int // index of the step whose id is reversed, -1 none
		sameID   int // index of the step whose id this one has, -1 a new one
		text     string
	}{
		{"enter", func() { first = gift(5000) }, 1, 5000, 1, "IN", -1, -1, "Geldspenden, Überweisung, ohne Zweckbindung, 1 Spende"},
		{"second on the day", func() { second = gift(2000) }, 2, 7000, 2, "IN", -1, 0, "Geldspenden, Überweisung, ohne Zweckbindung, 2 Spenden"},
		{"entry error", func() { cancel(second, "ENTRY_ERROR") }, 3, 5000, 1, "IN", -1, 0, "Geldspenden, Überweisung, ohne Zweckbindung, 1 Spende"},
		{"last one cancelled", func() { cancel(first, "OTHER") }, 1, 5000, 1, "OUT", 2, -1, "Storno: Geldspenden, Überweisung, ohne Zweckbindung, 1 Spende"},
		{"new after it", func() { gift(3000) }, 1, 3000, 1, "IN", -1, -1, "Geldspenden, Überweisung, ohne Zweckbindung, 1 Spende"},
	} {
		step.do()
		rows := feedRows(t, s.db)
		if len(rows) != i+1 {
			t.Fatalf("%s: %d entries", step.name, len(rows))
		}
		r := rows[i]
		if r.rev != step.rev || r.amount != step.amount || r.count != step.count || r.direction != step.dir || r.text != step.text ||
			r.kind != "donations.free" || r.date != "2026-11-02" {
			t.Errorf("%s: %+v", step.name, r)
		}
		switch {
		case step.reverses >= 0 && (r.reverses == nil || *r.reverses != rows[step.reverses].id):
			t.Errorf("%s: reverses %v, want %s", step.name, r.reverses, rows[step.reverses].id)
		case step.reverses < 0 && r.reverses != nil:
			t.Errorf("%s: reverses %s", step.name, *r.reverses)
		case step.sameID >= 0 && r.id != rows[step.sameID].id:
			t.Errorf("%s: a new id", step.name)
		case step.sameID < 0 && slices.ContainsFunc(rows[:i], func(o feedRow) bool { return o.id == r.id }):
			t.Errorf("%s: the id of an earlier entry", step.name)
		}
	}
}

// TestLedgerReturned: a return leaves the day total and counts as a
// refund on the day of entry in Berlin; a second one revises it (S7-i
// AK 5).
func TestLedgerReturned(t *testing.T) {
	ctx := context.Background()
	s := openClock(t, "2026-11-24", key(t, 1))
	d := memberDonation(pseudo("m1"), "2026-11-02", 4000)
	d.Method, d.Earmark = "CASH", ptr("Jugendfahrt")
	added, err := s.AddDonations(ctx, []NewDonation{d, d}, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	// 23:30 UTC on the 24th is 00:30 on the 25th in Berlin.
	s.now = time.Date(2026, 11, 24, 23, 30, 0, 0, time.UTC)
	for i, want := range []struct {
		rev  int
		cent int64
		n    int
	}{{1, 4000, 1}, {2, 8000, 2}} {
		if _, err := s.CancelDonation(ctx, added[i].ID, "RETURNED", "sub-k"); err != nil {
			t.Fatal(err)
		}
		rows := feedRows(t, s.db)
		if len(rows) != 2+i {
			t.Fatalf("%d entries: %+v", len(rows), rows)
		}
		day, refund := rows[0], rows[len(rows)-1]
		if day.kind != "donations.earmarked" || day.amount != 8000 || day.count != 2 || day.rev != 1 {
			t.Fatalf("day total %+v", day)
		}
		if refund.kind != "donations.refund.earmarked" || refund.date != "2026-11-25" || refund.direction != "OUT" || refund.account != "CASH" ||
			refund.category != nil || refund.rev != want.rev || refund.amount != want.cent || refund.count != want.n || refund.reverses != nil ||
			refund.text != refundText(want.n) {
			t.Fatalf("refund %+v", refund)
		}
	}
	if !maps.Equal(latest(feedRows(t, s.db)), expected(t, s.Store)) {
		t.Fatal("feed and donations differ")
	}
}

// TestLedgerImport: an import with several donations per key writes one
// revision per key; a failing import writes nothing (S7-i AK 6).
func TestLedgerImport(t *testing.T) {
	ctx := context.Background()
	s := openClock(t, "2026-11-24", key(t, 1))
	if _, err := s.AddDonations(ctx, []NewDonation{memberDonation(pseudo("m1"), "2026-11-02", 1000)}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	var rows []NewDonation
	for i := range 5 {
		rows = append(rows, memberDonation(pseudo(fmt.Sprintf("m%d", i)), "2026-11-02", 100))
	}
	other := memberDonation(pseudo("m9"), "2026-11-03", 250)
	other.Method = "DEBIT"
	rows = append(rows, other, other)
	if _, err := s.ImportDonations(ctx, Import{FileSHA256: strings.Repeat("ab", 32)}, rows, "sub-k"); err != nil {
		t.Fatal(err)
	}
	got := feedRows(t, s.db)
	if len(got) != 3 {
		t.Fatalf("%d entries: %+v", len(got), got)
	}
	if r := got[1]; r.id != got[0].id || r.rev != 2 || r.amount != 1500 || r.count != 6 {
		t.Fatalf("revision %+v", r)
	}
	if r := got[2]; r.rev != 1 || r.amount != 500 || r.count != 2 || r.method != "DEBIT" || r.text != "Geldspenden, Lastschrift, ohne Zweckbindung, 2 Spenden" {
		t.Fatalf("new key %+v", r)
	}
	bad := slices.Clone(rows)
	bad[len(bad)-1].AmountCents = 0
	if _, err := s.ImportDonations(ctx, Import{FileSHA256: strings.Repeat("cd", 32)}, bad, "sub-k"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("failing import: %v", err)
	}
	if n := len(feedRows(t, s.db)); n != 3 {
		t.Fatalf("%d entries after a failed import", n)
	}
}

// TestLedgerFullID: after rev 1000 the id is reversed and a new one
// starts, so the cash book never books both.
func TestLedgerFullID(t *testing.T) {
	ctx := context.Background()
	s := openClock(t, "2026-11-24", key(t, 1))
	if _, err := s.AddDonations(ctx, []NewDonation{memberDonation(pseudo("m1"), "2026-11-02", 1000)}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	first := feedRows(t, s.db)[0]
	if _, err := s.db.Exec(`INSERT INTO ledger_feed (id, rev, kind, date, direction, amount_cents, account_hint, area_hint, category_hint, text, count,
		method, earmarked, retain_until) SELECT id, 1000, kind, date, direction, amount_cents, account_hint, area_hint, category_hint, text, count,
		method, earmarked, retain_until FROM ledger_feed WHERE seq = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddDonations(ctx, []NewDonation{memberDonation(pseudo("m2"), "2026-11-02", 500)}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	rows := feedRows(t, s.db)
	if len(rows) != 4 {
		t.Fatalf("%d entries", len(rows))
	}
	rev, fresh := rows[2], rows[3]
	if rev.reverses == nil || *rev.reverses != first.id || rev.direction != "OUT" || rev.amount != 1000 || rev.id == first.id {
		t.Fatalf("reversal %+v", rev)
	}
	if fresh.reverses != nil || fresh.rev != 1 || fresh.amount != 1500 || fresh.count != 2 || fresh.id == first.id || fresh.id == rev.id {
		t.Fatalf("new id %+v", fresh)
	}
}

// TestLedgerProperty: over random sequences of entering, importing and
// cancelling, the newest entry of every key that is not a reversal is the
// sum and count of its donations, no event writes more than one entry per
// key, gifts in kind never show, and a fresh start of the feed from the
// same donations gives the same totals (S7-i AK 7, AK 9).
func TestLedgerProperty(t *testing.T) {
	for seed := range uint64(4) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) { ledgerProperty(t, seed) })
	}
}

func ledgerProperty(t *testing.T, seed uint64) {
	ctx := context.Background()
	rnd := rand.New(rand.NewPCG(seed, 7))
	s := openClock(t, "2026-11-10", key(t, 1))
	methods := []string{"TRANSFER", "DEBIT", "CASH", "OTHER", "BANK_DEPOSIT"}
	newDonation := func() NewDonation {
		day := s.Today().AddDate(0, 0, -rnd.IntN(4)).Format(time.DateOnly)
		d := memberDonation(pseudo(fmt.Sprintf("m%d", rnd.IntN(4))), day, int64(1+rnd.IntN(50000)))
		d.Method = methods[rnd.IntN(len(methods))]
		if rnd.IntN(2) == 0 {
			d.Earmark = ptr("Zweck")
		}
		return d
	}
	imports := 0
	for op := range 150 {
		before := feedRows(t, s.db)
		var err error
		switch rnd.IntN(6) {
		case 0, 1:
			var in []NewDonation
			for range 1 + rnd.IntN(3) {
				in = append(in, newDonation())
			}
			_, err = s.AddDonations(ctx, in, "sub-k")
		case 2:
			var in []NewDonation
			for range 1 + rnd.IntN(8) {
				in = append(in, newDonation())
			}
			failing := rnd.IntN(4) == 0
			if failing {
				in[len(in)-1].Method = "CHEQUE"
			}
			imports++
			_, err = s.ImportDonations(ctx, Import{FileSHA256: fmt.Sprintf("%064x", imports)}, in, "sub-k")
			if failing {
				if err == nil {
					t.Fatal("failing import passed")
				}
				err = nil
				if after := feedRows(t, s.db); len(after) != len(before) {
					t.Fatalf("op %d: a failed import wrote %d entries", op, len(after)-len(before))
				}
			}
		case 3:
			_, err = s.AddInKindDonation(ctx, inKind(pseudo("m1"), s.Today().Format(time.DateOnly), int64(1+rnd.IntN(50000)), inKindDetails()), "sub-k")
		case 4:
			all, lerr := s.Donations(ctx, DonationFilter{})
			if lerr != nil {
				t.Fatal(lerr)
			}
			candidates := slices.DeleteFunc(all, func(d Donation) bool { return d.CancelsID != nil || d.Cancelled })
			if len(candidates) > 0 {
				d := candidates[rnd.IntN(len(candidates))]
				_, err = s.CancelDonation(ctx, d.ID, cancelReasons[rnd.IntN(len(cancelReasons))], "sub-k")
			}
		case 5:
			s.now = s.now.Add(time.Duration(rnd.IntN(30*60)) * time.Minute)
		}
		if err != nil {
			t.Fatalf("op %d: %v", op, err)
		}
		after := feedRows(t, s.db)
		perKey := map[string]int{}
		for _, r := range after[len(before):] {
			if r.reverses == nil {
				perKey[keyOf(r.kind, r.date, r.method)]++
			}
		}
		for k, n := range perKey {
			if n > 1 {
				t.Fatalf("op %d: %d entries for %s", op, n, k)
			}
		}
		if got, want := latest(after), expected(t, s.Store); !maps.Equal(got, want) {
			t.Fatalf("op %d: feed %v, donations %v", op, got, want)
		}
	}
	final := feedRows(t, s.db)
	if !slices.ContainsFunc(final, func(r feedRow) bool { return r.reverses != nil }) ||
		!slices.ContainsFunc(final, func(r feedRow) bool { return strings.HasPrefix(r.kind, "donations.refund.") }) ||
		!slices.ContainsFunc(final, func(r feedRow) bool { return r.rev > 1 }) {
		t.Fatal("the sequence has no reversal, refund or revision")
	}
	running := latest(final)

	// The same donations in a database without the feed: the first start
	// writes the same totals.
	copyPath := filepath.Join(t.TempDir(), "copy.db")
	if _, err := s.db.Exec(`VACUUM INTO ?`, copyPath); err != nil {
		t.Fatal(err)
	}
	db, err := openDB(ctx, copyPath)
	if err != nil {
		t.Fatal(err)
	}
	var trigger string
	if err := db.QueryRow(`SELECT sql FROM sqlite_schema WHERE name = 'ledger_feed_retained'`).Scan(&trigger); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`DROP TRIGGER ledger_feed_retained`, `DELETE FROM ledger_feed`, `DELETE FROM ledger_state`,
		`DELETE FROM sqlite_sequence WHERE name = 'ledger_feed'`, trigger} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	c := open(t, copyPath, Options{Key: key(t, 1), Now: func() time.Time { return s.now }})
	rows := feedRows(t, c.db)
	if got := latest(rows); !maps.Equal(got, running) {
		t.Fatalf("first start %v, running %v", got, running)
	}
	for i, r := range rows {
		if r.rev != 1 || r.reverses != nil || (i > 0 && r.date < rows[i-1].date) {
			t.Fatalf("first start: entry %d %+v", i, r)
		}
	}
}

// TestLedgerPurge: the daily purge deletes entries only after their
// period and writes no revision; deleting donations leaves the feed as
// it is (S7-i AK 11).
func TestLedgerPurge(t *testing.T) {
	ctx := context.Background()
	s := openClock(t, "2016-03-01", key(t, 1))
	added, err := s.AddDonations(ctx, []NewDonation{memberDonation(pseudo("m1"), "2015-06-30", 1000), memberDonation(pseudo("m1"), "2016-02-01", 500)}, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CancelDonation(ctx, added[1].ID, "ENTRY_ERROR", "sub-k"); err != nil {
		t.Fatal(err)
	}
	before := feedRows(t, s.db)
	if len(before) != 3 {
		t.Fatalf("%d entries", len(before))
	}
	for _, step := range []struct {
		day     string
		purged  int
		entries int
	}{{"2023-12-31", 0, 3}, {"2024-01-01", 1, 2}, {"2024-12-31", 0, 2}, {"2025-01-01", 2, 0}} {
		s.setDay(step.day)
		if _, _, err := s.PurgeDonations(ctx); err != nil {
			t.Fatal(err)
		}
		if n := len(feedRows(t, s.db)); n != step.entries+step.purged {
			t.Fatalf("%s: purging donations changed the feed to %d entries", step.day, n)
		}
		n, err := s.PurgeLedger(ctx)
		if err != nil || n != step.purged {
			t.Fatalf("%s: purged %d %v, want %d", step.day, n, err, step.purged)
		}
		rows := feedRows(t, s.db)
		if len(rows) != step.entries {
			t.Fatalf("%s: %d entries", step.day, len(rows))
		}
		for _, r := range rows {
			if !slices.ContainsFunc(before, func(b feedRow) bool { return b.seq == r.seq }) {
				t.Fatalf("%s: a new entry %+v", step.day, r)
			}
		}
	}
	if _, head := epochHead(t, s.Store); head != 0 {
		t.Fatalf("head %d of an empty feed", head)
	}
}

// TestLedgerPages: pages after a seq up to limit, head the highest seq,
// IDs by year.
func TestLedgerPages(t *testing.T) {
	ctx := context.Background()
	s := openClock(t, "2026-11-24", key(t, 1))
	for _, day := range []string{"2025-12-31", "2026-01-01", "2026-01-02"} {
		if _, err := s.AddDonations(ctx, []NewDonation{memberDonation(pseudo("m1"), day, 100)}, "sub-k"); err != nil {
			t.Fatal(err)
		}
	}
	p, err := s.Ledger(ctx, 1, 1)
	if err != nil || p.Head != 3 || len(p.Entries) != 1 || p.Entries[0].Seq != 2 || p.Entries[0].Date != "2026-01-01" {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err := s.Ledger(ctx, 3, 200); err != nil || p.Head != 3 || len(p.Entries) != 0 || p.Epoch == "" {
		t.Fatalf("after head %+v %v", p, err)
	}
	ids, err := s.LedgerIDs(ctx, 2026, 0, 2000)
	if err != nil || len(ids.IDs) != 2 || ids.IDs[0].Seq != 2 || ids.IDs[1].Seq != 3 || ids.Epoch != p.Epoch {
		t.Fatalf("%+v %v", ids, err)
	}
	if ids, err := s.LedgerIDs(ctx, 2026, 2, 1); err != nil || len(ids.IDs) != 1 || ids.IDs[0].Seq != 3 {
		t.Fatalf("%+v %v", ids, err)
	}
	if ids, err := s.LedgerIDs(ctx, 2024, 0, 2000); err != nil || len(ids.IDs) != 0 {
		t.Fatalf("%+v %v", ids, err)
	}
}

// TestLedgerKinds: four kinds, all personal, each a kind of the money
// donations; gifts in kind feed none.
func TestLedgerKinds(t *testing.T) {
	kinds := LedgerKinds()
	if len(kinds) != 4 {
		t.Fatalf("%d kinds", len(kinds))
	}
	for _, k := range kinds {
		if !k.Personal || k.Name["de"] == "" || k.Name["en"] == "" {
			t.Errorf("%+v", k)
		}
	}
	for _, refund := range []bool{false, true} {
		for _, earmarked := range []bool{false, true} {
			if _, ok := kindOf(KindMoney, refund, earmarked); !ok {
				t.Errorf("no kind for money, refund %v earmarked %v", refund, earmarked)
			}
			if _, ok := kindOf(KindInKind, refund, earmarked); ok {
				t.Errorf("a kind for gifts in kind")
			}
		}
	}
	for m := range methodText {
		if !slices.Contains(methods, m) {
			t.Errorf("text for unknown method %s", m)
		}
	}
	for _, m := range methods {
		if methodText[m] == "" {
			t.Errorf("no text for %s", m)
		}
	}
}

// TestAckRestoreEpoch: confirming a restore sets a new epoch and leaves
// the entries as they are (S7-i AK 10).
func TestAckRestoreEpoch(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	marker := filepath.Join(dir, "restored_at")
	if err := os.WriteFile(marker, []byte("2026-11-20T02:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 24, 11, 0, 0, 0, time.UTC)
	s := open(t, filepath.Join(dir, "spenden.db"), Options{Key: key(t, 1), RestoredAtFile: marker, Now: func() time.Time { return now }})
	if _, err := s.AddDonations(ctx, []NewDonation{memberDonation(pseudo("m1"), "2026-11-02", 100)}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	epoch, head := epochHead(t, s)
	rows := feedRows(t, s.db)
	if err := s.AckRestore(ctx, "2026-11-20T02:00:00Z", map[int]int{2026: 1}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	e, h := epochHead(t, s)
	if e == epoch || h != head || !slices.EqualFunc(rows, feedRows(t, s.db), func(a, b feedRow) bool { return a.seq == b.seq && a.id == b.id && a.rev == b.rev }) {
		t.Fatalf("epoch %q→%q head %d→%d", epoch, e, head, h)
	}
}
