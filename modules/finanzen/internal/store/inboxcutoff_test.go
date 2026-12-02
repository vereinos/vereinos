package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// reversalOf is entry n on day reversing entry of.
func reversalOf(n, of int, day string) LedgerEntry {
	e := ledgerEntry(n, 1, day)
	e.Direction, e.Reverses = "OUT", uuidN(of)
	e.BankRef = nil
	return e
}

// rowsOf is "id/rev:state/reason:retain_until" of every row of beitraege
// by id and rev.
func (f fixture) rowsOf(t *testing.T) string {
	t.Helper()
	return f.str(t, `SELECT group_concat(r, ' ') FROM (SELECT substr(id, 34) || '/' || rev || ':' || state || coalesce('/' || reason, '') || ':' || retain_until AS r
		FROM ledger_inbox WHERE source = 'beitraege' ORDER BY id, rev)`)
}

// cutoff changes the cutoff of beitraege and fails the test on an error.
func (f fixture) cutoff(t *testing.T, day string) CutoffChange {
	t.Helper()
	got, err := f.s.ChangeCutoff(context.Background(), "beitraege", day, "sub-kasse", false)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// ignore ignores the row of entry n in rev with reason.
func (f fixture) ignore(t *testing.T, n, rev int, reason string) int64 {
	t.Helper()
	var row int64
	var sum string
	if err := f.s.db.QueryRow(`SELECT n, payload_sha256 FROM ledger_inbox WHERE id = ? AND rev = ?`, uuidN(n), rev).Scan(&row, &sum); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.IgnoreInbox(context.Background(), row, sum, reason, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	return row
}

// TestMigrateToSourcesCutoff: a database with every migration before
// *_ledger_sources_cutoff.sql (chosen by name, not by number) with three sources – one with a BOOKED row (its entry reversed
// since), one with a MATCHED row, one with open rows only – keeps every
// row; afterwards the cutoff changes only on the third, module and
// connected_at never, connected_by_sub only to NULL (F8-ii-b AK 1).
func TestMigrateToSourcesCutoff(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "finanzen.db")
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	var migration string
	for _, n := range names {
		if strings.HasSuffix(n, "_ledger_sources_cutoff.sql") {
			migration = n
			break
		}
		body, err := fs.ReadFile(migrationFiles, n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: body}
	}
	if migration == "" {
		t.Fatal("no migration *_ledger_sources_cutoff.sql")
	}
	before, err := openFS(ctx, p, Options{Now: func() time.Time { return today }}, old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := before.OpenYear(ctx, 2026, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	drop := legacyColumns(t, before)
	for _, m := range []string{"beitraege", "spenden", "ehrenamt"} {
		if _, err := before.ConnectSource(ctx, m, "2026-01-01", "sub-kasse"); err != nil {
			t.Fatal(err)
		}
	}
	f := fixture{s: before}
	f.page(t, ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-03-03"))
	row := func(module string, n int, state string) string {
		entry, decided := "NULL", "NULL"
		if state != InboxNew {
			entry, decided = "'"+NewUUID()+"'", "'2026-11-20T10:00:00.000000Z'"
		}
		return `INSERT INTO ledger_inbox (source, id, rev, kind, date, direction, amount_cents, account_hint, text, count, payload_sha256, state,
			entry_id, decided_at, fetched_at, retain_until) VALUES ('` + module + `', '` + uuidN(n) + `', 1, 'x', '2026-03-02', 'IN', 1, 'BANK', 't', 1, '` +
			strings.Repeat("d", 64) + `', '` + state + `', ` + entry + `, ` + decided + `, 'x', '2036-12-31')`
	}
	for _, q := range []string{
		row("spenden", 5, InboxBooked), row("spenden", 6, InboxNew), row("ehrenamt", 7, InboxMatched),
		`UPDATE ledger_inbox SET state = 'BOOKED', decided_at = 'x', entry_id = '` + NewUUID() + `' WHERE id = '` + uuidN(1) + `'`,
	} {
		if _, err := before.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	// beitraege now has a booked row: open rows only on a fresh source.
	if _, err := before.ConnectSource(ctx, "offen", "2026-01-01", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, err := before.db.Exec(row("offen", 8, InboxNew)); err != nil {
		t.Fatal(err)
	}
	const (
		sourceRows = `SELECT group_concat(r, '|') FROM (SELECT concat_ws(',', module, cutoff_on, coalesce(connected_by_sub, '-'), connected_at,
			cursor, coalesce(epoch, '-'), head) AS r FROM ledger_sources ORDER BY module)`
		inboxRows = `SELECT group_concat(r, '|') FROM (SELECT concat_ws(',', n, source, id, rev, state, coalesce(entry_id, '-'), retain_until) AS r
			FROM ledger_inbox ORDER BY n)`
	)
	drop()
	wantSources, wantInbox := f.str(t, sourceRows), f.str(t, inboxRows)
	if err := before.Close(); err != nil {
		t.Fatal(err)
	}

	s := open(t, p, Options{Now: func() time.Time { return today }})
	f = fixture{s: s}
	if got := f.str(t, `SELECT name FROM schema_migrations WHERE name = ?`, path.Base(migration)); got != path.Base(migration) {
		t.Fatalf("not migrated: %q", got)
	}
	if got := f.str(t, sourceRows); got != wantSources {
		t.Fatalf("sources changed:\n%s\n%s", wantSources, got)
	}
	if got := f.str(t, inboxRows); got != wantInbox {
		t.Fatalf("rows changed:\n%s\n%s", wantInbox, got)
	}
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"cutoff of a source with open rows only", `UPDATE ledger_sources SET cutoff_on = '2026-02-01' WHERE module = 'offen'`, true},
		{"cutoff of a source with a booked row", `UPDATE ledger_sources SET cutoff_on = '2026-02-01' WHERE module = 'beitraege'`, false},
		{"cutoff of a source with a booked row beside open ones", `UPDATE ledger_sources SET cutoff_on = '2026-02-01' WHERE module = 'spenden'`, false},
		{"cutoff of a source with a matched row", `UPDATE ledger_sources SET cutoff_on = '2026-02-01' WHERE module = 'ehrenamt'`, false},
		{"cursor of a booked source", `UPDATE ledger_sources SET cursor = 0 WHERE module = 'beitraege'`, true},
		{"module", `UPDATE ledger_sources SET module = 'anders' WHERE module = 'offen'`, false},
		{"connected_at", `UPDATE ledger_sources SET connected_at = 'y' WHERE module = 'offen'`, false},
		{"connected_by_sub set", `UPDATE ledger_sources SET connected_by_sub = 'sub-x' WHERE module = 'offen'`, false},
		{"connected_by_sub cleared", `UPDATE ledger_sources SET connected_by_sub = NULL WHERE module = 'offen'`, true},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
		if err != nil && !strings.Contains(err.Error(), fixedMessage) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	// The trigger refuses the cutoff of a booked source behind the check
	// of the store too: ErrSourceBooked, not an error of the database.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := setCutoff(ctx, tx, "spenden", "2026-02-01", "x"); !errors.Is(err, ErrSourceBooked) {
		t.Fatalf("trigger: %v", err)
	}
}

// TestCutoffLater: a later cutoff sets the open rows before it IGNORED
// (before_cutoff, kept one year); rows a person ignored and superseded
// rows stay; the cursor is 0 and fetching again adds nothing (AK 2).
func TestCutoffLater(t *testing.T) {
	for _, tc := range []struct {
		name  string
		feed  []LedgerEntry
		setup func(fixture, *testing.T)
		want  string
		res   CutoffChange
	}{
		{"open row before the new cutoff", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-07-02")}, nil,
			"001/1:IGNORED/before_cutoff:2027-11-25 002/1:NEW:2036-12-31", CutoffChange{CutoffOn: "2026-06-01", Ignored: 1}},
		{"ignored by a person stays", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02")}, func(f fixture, t *testing.T) { f.ignore(t, 1, 1, IgnoreNotOurs) },
			"001/1:IGNORED/not_ours:2027-11-25", CutoffChange{CutoffOn: "2026-06-01"}},
		{"superseded stays", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(1, 2, "2026-03-03")}, nil,
			"001/1:SUPERSEDED/new_rev:2036-12-31 001/2:IGNORED/before_cutoff:2027-11-25", CutoffChange{CutoffOn: "2026-06-01", Ignored: 1}},
		{"reversed stays", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02"), reversalOf(2, 1, "2026-03-05")}, nil,
			"001/1:SUPERSEDED/reversed:2036-12-31 002/1:SUPERSEDED/reversed:2036-12-31", CutoffChange{CutoffOn: "2026-06-01"}},
		{"before the old cutoff stays", []LedgerEntry{ledgerEntry(1, 1, "2026-01-02")}, nil,
			"001/1:IGNORED/before_cutoff:2027-11-25", CutoffChange{CutoffOn: "2026-06-01"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.connect(t, "2026-02-01")
			f.page(t, tc.feed...)
			if tc.setup != nil {
				tc.setup(f, t)
			}
			if got := f.cutoff(t, "2026-06-01"); got != tc.res {
				t.Fatalf("%+v, want %+v", got, tc.res)
			}
			if got := f.rowsOf(t); got != tc.want {
				t.Fatalf("%s\nwant %s", got, tc.want)
			}
			src, err := f.s.LedgerSource(context.Background(), "beitraege")
			if err != nil || src.Cursor != 0 || src.CutoffOn != "2026-06-01" || src.ResetAt == nil {
				t.Fatalf("%+v %v", src, err)
			}
			if n := f.count(t, `SELECT count(*) FROM ledger_inbox WHERE state <> 'NEW' AND decided_by_sub IS NOT NULL AND reason = 'before_cutoff'`); n != 0 {
				t.Fatalf("%d rows with a sub", n)
			}
			// Fetching the feed again stores nothing and changes nothing.
			if res := f.page(t, tc.feed...); res.Stored != 0 || res.Superseded != 0 || res.Ignored != 0 {
				t.Fatalf("again: %+v", res)
			}
			if got := f.rowsOf(t); got != tc.want {
				t.Fatalf("after fetching again: %s", got)
			}
		})
	}
}

// TestCutoffEarlier: an earlier cutoff sets the rows before the old one
// as the fetch would under the new one: the highest revision NEW, an older
// one superseded, a reversed id and a reversal of a known id cancelled
// out; the states equal those of a source connected afresh with the new
// cutoff and the same feed (AK 3).
func TestCutoffEarlier(t *testing.T) {
	for _, tc := range []struct {
		name string
		feed []LedgerEntry
		want string
		res  CutoffChange
	}{
		{"highest revision", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02")},
			"001/1:NEW:2036-12-31", CutoffChange{CutoffOn: "2026-02-01", Reopened: 1}},
		{"older revision", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(1, 2, "2026-03-03")},
			"001/1:SUPERSEDED/new_rev:2036-12-31 001/2:NEW:2036-12-31", CutoffChange{CutoffOn: "2026-02-01", Reopened: 1, Superseded: 1}},
		{"older revision came later", []LedgerEntry{ledgerEntry(1, 2, "2026-03-03"), ledgerEntry(1, 1, "2026-03-02")},
			"001/1:SUPERSEDED/old_rev:2036-12-31 001/2:NEW:2036-12-31", CutoffChange{CutoffOn: "2026-02-01", Reopened: 1, Superseded: 1}},
		{"older revision before the new cutoff", []LedgerEntry{ledgerEntry(1, 1, "2026-01-15"), ledgerEntry(1, 2, "2026-03-03")},
			"001/1:SUPERSEDED/new_rev:2036-12-31 001/2:NEW:2036-12-31", CutoffChange{CutoffOn: "2026-02-01", Reopened: 1, Superseded: 1}},
		{"reversal after the entry", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02"), reversalOf(2, 1, "2026-03-05")},
			"001/1:SUPERSEDED/reversed:2036-12-31 002/1:SUPERSEDED/reversed:2036-12-31", CutoffChange{CutoffOn: "2026-02-01", Superseded: 2}},
		{"reversal before the entry", []LedgerEntry{reversalOf(2, 1, "2026-03-05"), ledgerEntry(1, 1, "2026-03-02")},
			"001/1:NEW:2036-12-31 002/1:NEW:2036-12-31", CutoffChange{CutoffOn: "2026-02-01", Reopened: 2}},
		{"reversal alone", []LedgerEntry{reversalOf(2, 9, "2026-03-05")},
			"002/1:NEW:2036-12-31", CutoffChange{CutoffOn: "2026-02-01", Reopened: 1}},
		{"reversal of an open entry after the old cutoff", []LedgerEntry{ledgerEntry(1, 1, "2026-05-02"), reversalOf(2, 1, "2026-03-05")},
			"001/1:SUPERSEDED/reversed:2036-12-31 002/1:SUPERSEDED/reversed:2036-12-31", CutoffChange{CutoffOn: "2026-02-01", Superseded: 2}},
		{"still before the new cutoff", []LedgerEntry{ledgerEntry(1, 1, "2026-01-15")},
			"001/1:IGNORED/before_cutoff:2027-11-25", CutoffChange{CutoffOn: "2026-02-01"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.connect(t, "2026-04-01")
			f.page(t, tc.feed...)
			if got := f.cutoff(t, "2026-02-01"); got != tc.res {
				t.Fatalf("%+v, want %+v", got, tc.res)
			}
			f.page(t, tc.feed...)
			got := f.rowsOf(t)
			if got != tc.want {
				t.Fatalf("%s\nwant %s", got, tc.want)
			}
			fresh := newFixture(t)
			fresh.connect(t, "2026-02-01")
			fresh.page(t, tc.feed...)
			if want := fresh.rowsOf(t); got != want {
				t.Fatalf("%s\nfresh %s", got, want)
			}
		})
	}
}

// genFeed is a feed of a source as a module writes one: new entries,
// later revisions of them and reversals dated on or after their entry, in
// pages of one to four entries, all in 2026.
func genFeed(r *rand.Rand) [][]LedgerEntry {
	type known struct {
		rev      int
		date     string
		reversal bool
		reversed bool
	}
	day := func(from time.Time) string {
		end := time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)
		span := int(end.Sub(from).Hours() / 24)
		return from.AddDate(0, 0, r.IntN(span+1)).Format(time.DateOnly)
	}
	jan := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var feed []LedgerEntry
	ids := map[int]*known{}
	next := 1
	for range 4 + r.IntN(10) {
		var open []int
		for id, k := range ids {
			if !k.reversal && !k.reversed {
				open = append(open, id)
			}
		}
		// The map gives no order: sort for a feed by the seed only.
		for i := range open {
			for j := i + 1; j < len(open); j++ {
				if open[j] < open[i] {
					open[i], open[j] = open[j], open[i]
				}
			}
		}
		switch k := r.IntN(10); {
		case k < 5 || len(open) == 0:
			d := day(jan)
			feed = append(feed, ledgerEntry(next, 1, d))
			ids[next] = &known{rev: 1, date: d}
			next++
		case k < 8:
			id := open[r.IntN(len(open))]
			ids[id].rev++
			ids[id].date = day(jan)
			feed = append(feed, ledgerEntry(id, ids[id].rev, ids[id].date))
		default:
			id := open[r.IntN(len(open))]
			from, _ := time.Parse(time.DateOnly, ids[id].date)
			d := day(from)
			feed = append(feed, reversalOf(next, id, d))
			ids[id].reversed = true
			ids[next] = &known{rev: 1, date: d, reversal: true}
			next++
		}
	}
	var pages [][]LedgerEntry
	for len(feed) > 0 {
		n := min(len(feed), 1+r.IntN(4))
		pages, feed = append(pages, feed[:n]), feed[n:]
	}
	return pages
}

// TestCutoffLikeFresh: for many feeds with revisions, reversals and rows
// a person ignored, a changed cutoff and a fetch again leave the rows as
// a source connected afresh with that cutoff and the same feed and
// ignores, also with links taken back (F8-ii-e). The one difference by rule: a later cutoff leaves a SUPERSEDED
// row as it is where the fresh source has it IGNORED before the cutoff
// (neither is offered).
func TestCutoffLikeFresh(t *testing.T) {
	cutoffs := []string{"2026-01-01", "2026-03-01", "2026-06-01", "2026-09-01"}
	r := rand.New(rand.NewPCG(8, 2))
	excepted := map[string]int{}
	unlinked := 0
	for i := range 60 {
		pages := genFeed(r)
		k := r.IntN(len(cutoffs))
		from, to := cutoffs[k], cutoffs[(k+1+r.IntN(len(cutoffs)-1))%len(cutoffs)]
		pick := r.Uint64()
		t.Run(fmt.Sprintf("%d %s to %s", i, from, to), func(t *testing.T) {
			ctx := context.Background()
			fetch := func(f fixture) {
				for _, p := range pages {
					f.page(t, p...)
				}
			}
			changed := newFixture(t)
			changed.connect(t, from)
			fetch(changed)
			// A person ignores some open rows on or after both cutoffs.
			ignored := map[string]bool{}
			rows, err := changed.s.db.Query(`SELECT id || '/' || rev FROM ledger_inbox WHERE state = 'NEW' AND date >= ? ORDER BY n`, max(from, to))
			if err != nil {
				t.Fatal(err)
			}
			for j := 0; rows.Next(); j++ {
				var key string
				if err := rows.Scan(&key); err != nil {
					t.Fatal(err)
				}
				if pick>>(j%64)&1 == 1 {
					ignored[key] = true
				}
			}
			rows.Close()
			ignore := func(f fixture) {
				for key := range ignored {
					var n int64
					var sum string
					err := f.s.db.QueryRow(`SELECT n, payload_sha256 FROM ledger_inbox WHERE id || '/' || rev = ? AND state = 'NEW'`, key).Scan(&n, &sum)
					if errors.Is(err, sql.ErrNoRows) {
						continue
					}
					if err != nil {
						t.Fatal(err)
					}
					if _, err := f.s.IgnoreInbox(ctx, n, sum, IgnoreBookedByHand, "sub-kasse"); err != nil {
						t.Fatal(err)
					}
				}
			}
			// A person links some open rows and takes the link back
			// (F8-ii-e): the change treats them as fetched fresh.
			var linked []int64
			rows, err = changed.s.db.Query(`SELECT n FROM ledger_inbox WHERE state = 'NEW' AND reverses IS NULL AND conflict_at IS NULL ORDER BY n`)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var n int64
				if err := rows.Scan(&n); err != nil {
					t.Fatal(err)
				}
				linked = append(linked, n)
			}
			rows.Close()
			for j, n := range linked {
				if pick>>((j+32)%64)&1 == 0 {
					continue
				}
				amount := int64(changed.count(t, `SELECT amount_cents FROM ledger_inbox WHERE n = ?`, n))
				e := changed.book(t, changed.income(changed.bank, "2026-11-20", amount))[0]
				changed.match(t, n, e.ID)
				if _, err := changed.s.UnlinkInbox(ctx, n, "sub-kasse"); err != nil {
					t.Fatal(err)
				}
				unlinked++
			}
			ignore(changed)
			changed.cutoff(t, to)
			fetch(changed)

			fresh := newFixture(t)
			fresh.connect(t, to)
			fetch(fresh)
			ignore(fresh)

			got, want := strings.Fields(changed.rowsOf(t)), strings.Fields(fresh.rowsOf(t))
			if len(got) != len(want) {
				t.Fatalf("%v\nfresh %v", got, want)
			}
			dates := map[string]string{}
			for _, kd := range strings.Fields(changed.str(t, `SELECT group_concat(substr(id, 34) || '/' || rev || '=' || date, ' ') FROM ledger_inbox WHERE source = 'beitraege'`)) {
				key, day, _ := strings.Cut(kd, "=")
				dates[key] = day
			}
			for j := range got {
				g, w := strings.SplitN(got[j], ":", 3), strings.SplitN(want[j], ":", 3)
				if got[j] == want[j] {
					continue
				}
				// The one difference allowed: a later cutoff keeps a row
				// SUPERSEDED (by a newer revision or a reversal) that lies
				// before it, where the fresh source has it IGNORED before
				// the cutoff.
				if to > from && g[0] == w[0] && dates[g[0]] < to &&
					(g[1] == InboxSuperseded+"/"+ReasonNewRev || g[1] == InboxSuperseded+"/"+ReasonReversed) &&
					w[1] == InboxIgnored+"/"+ReasonBeforeCutoff {
					excepted[g[1]]++
					continue
				}
				t.Errorf("%s, fresh %s\nall %v\nfresh %v\nfeed %+v", got[j], want[j], got, want, pages)
			}
		})
	}
	t.Logf("allowed differences: %v, links taken back: %d", excepted, unlinked)
	if unlinked == 0 {
		t.Fatal("no case took back a link: the cases no longer check unlinking")
	}
}

// TestCutoffPreview: preview answers the counts of the change and leaves
// rows, source and audit as they were; the change itself then gives the
// same counts. The same cutoff again changes nothing and writes no audit
// (AK 4).
func TestCutoffPreview(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.connect(t, "2026-02-01")
	f.page(t, ledgerEntry(1, 1, "2026-01-15"), ledgerEntry(2, 1, "2026-03-02"), ledgerEntry(3, 1, "2026-05-02"))
	state := func() string {
		return f.str(t, `SELECT group_concat(r, '|') FROM (SELECT concat_ws(',', n, state, coalesce(reason, '-'), coalesce(decided_at, '-'), retain_until) AS r
			FROM ledger_inbox ORDER BY n)`) + "#" +
			f.str(t, `SELECT concat_ws(',', cutoff_on, cursor, coalesce(reset_at, '-')) FROM ledger_sources`) + "#" +
			f.str(t, `SELECT count(*) FROM audit_log`)
	}
	before := state()
	for _, day := range []string{"2026-04-01", "2026-01-01"} {
		preview, err := f.s.ChangeCutoff(ctx, "beitraege", day, "sub-kasse", true)
		if err != nil {
			t.Fatal(err)
		}
		if got := state(); got != before {
			t.Fatalf("preview %s changed:\n%s\n%s", day, before, got)
		}
		done := f.cutoff(t, day)
		if done != preview {
			t.Fatalf("%s: %+v, preview %+v", day, done, preview)
		}
		before = state()
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'INBOX_SOURCE' AND detail = 'CUTOFF' AND object_id = 'beitraege' AND sub = 'sub-kasse'`); n != 2 {
		t.Fatalf("%d CUTOFF", n)
	}
	got, err := f.s.ChangeCutoff(ctx, "beitraege", "2026-01-01", "sub-kasse", false)
	if err != nil || got != (CutoffChange{CutoffOn: "2026-01-01"}) {
		t.Fatalf("same cutoff: %+v %v", got, err)
	}
	if after := state(); after != before {
		t.Fatalf("same cutoff changed:\n%s\n%s", before, after)
	}
}

// TestCutoffErrors: every refusal leaves source, rows and audit as they
// were (AK 4).
func TestCutoffErrors(t *testing.T) {
	ctx := context.Background()
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, _ := clockFixture(t, noon("2026-11-25"), Options{RestoredAtFile: marker})
	f.connect(t, "2026-02-01")
	f.page(t, ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-03-03"))
	if _, err := f.s.ConnectSource(ctx, "spenden", "2026-02-01", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.db.Exec(`UPDATE ledger_inbox SET state = 'BOOKED', decided_at = 'x', entry_id = ? WHERE id = ?`, NewUUID(), uuidN(2)); err != nil {
		t.Fatal(err)
	}
	snapshot := func() string {
		return f.str(t, `SELECT group_concat(r, '|') FROM (SELECT concat_ws(',', module, cutoff_on, cursor) AS r FROM ledger_sources ORDER BY module)`) + "#" +
			f.str(t, `SELECT group_concat(state, ',') FROM ledger_inbox`) + "#" + f.str(t, `SELECT count(*) FROM audit_log`)
	}
	before := snapshot()
	for _, tc := range []struct {
		module, day string
		want        error
	}{
		{"fremd", "2026-02-01", ErrNotFound},
		{"Bad!", "2026-02-01", ErrNotFound},
		{"spenden", "2026-02-30", ErrInvalidCutoff},
		{"spenden", "", ErrInvalidCutoff},
		{"spenden", "2025-12-31", ErrInvalidCutoff},
		{"spenden", "2027-01-01", ErrInvalidCutoff},
		{"beitraege", "2026-03-01", ErrSourceBooked},
		{"beitraege", "2026-02-01", ErrSourceBooked},
	} {
		for _, preview := range []bool{true, false} {
			if _, err := f.s.ChangeCutoff(ctx, tc.module, tc.day, "sub-kasse", preview); !errors.Is(err, tc.want) {
				t.Errorf("%s %s %v: %v, want %v", tc.module, tc.day, preview, err, tc.want)
			}
		}
	}
	if err := os.WriteFile(marker, []byte("2026-11-24T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ChangeCutoff(ctx, "spenden", "2026-03-01", "sub-kasse", false); !errors.Is(err, ErrRestoreUnconfirmed) {
		t.Errorf("restore: %v", err)
	}
	if after := snapshot(); after != before {
		t.Fatalf("changed:\n%s\n%s", before, after)
	}

	empty := open(t, filepath.Join(t.TempDir(), "finanzen.db"), Options{Now: func() time.Time { return today }})
	if _, err := empty.db.Exec(`INSERT INTO ledger_sources (module, cutoff_on, connected_at) VALUES ('spenden', '2026-01-01', 'x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := empty.ChangeCutoff(ctx, "spenden", "2026-02-01", "", false); !errors.Is(err, ErrNoOpenYear) {
		t.Fatalf("without a year: %v", err)
	}
}

// TestCutoffSourcesFixed: LedgerSources says a source with a booked or
// matched row has a fixed cutoff.
func TestCutoffSourcesFixed(t *testing.T) {
	ctx := context.Background()
	for _, state := range []string{InboxBooked, InboxMatched} {
		f := newFixture(t)
		f.connect(t, "2026-02-01")
		f.page(t, ledgerEntry(1, 1, "2026-03-02"))
		if _, err := f.s.ConnectSource(ctx, "spenden", "2026-02-01", ""); err != nil {
			t.Fatal(err)
		}
		fixed := func() string {
			list, err := f.s.LedgerSources(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, s := range list {
				out = append(out, fmt.Sprintf("%s=%v", s.Module, s.CutoffFixed))
			}
			return strings.Join(out, " ")
		}
		if got := fixed(); got != "beitraege=false spenden=false" {
			t.Fatal(got)
		}
		if _, err := f.s.db.Exec(`UPDATE ledger_inbox SET state = ?, decided_at = 'x', entry_id = ? WHERE id = ?`, state, NewUUID(), uuidN(1)); err != nil {
			t.Fatal(err)
		}
		if got := fixed(); got != "beitraege=true spenden=false" {
			t.Fatalf("%s: %s", state, got)
		}
	}
}

// TestCutoffRaceBooking: a cutoff that ignores a row and a booking of it
// at once: exactly one wins, never both (AK 5).
func TestCutoffRaceBooking(t *testing.T) {
	ctx := context.Background()
	for i := range 6 {
		f := newFixture(t)
		f.connect(t, "2026-02-01")
		f.page(t, ledgerEntry(1, 1, "2026-03-02"))
		var n int64
		var sum string
		if err := f.s.db.QueryRow(`SELECT n, payload_sha256 FROM ledger_inbox`).Scan(&n, &sum); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		var cutErr, bookErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, cutErr = f.s.ChangeCutoff(ctx, "beitraege", "2026-06-01", "sub-a", false)
		}()
		go func() {
			defer wg.Done()
			_, bookErr = f.s.BookInbox(ctx, n, BookInboxInput{PayloadSHA256: sum, AccountID: f.bank, ConfirmDuplicate: true,
				Lines: []NewLine{{Area: "IDEELL", CategoryID: f.in, AmountCents: 1000}}}, "sub-b")
		}()
		wg.Wait()
		state := f.str(t, `SELECT state || '/' || coalesce(reason, '') || '/' || (SELECT cutoff_on FROM ledger_sources) FROM ledger_inbox`)
		switch {
		case cutErr == nil && errors.Is(bookErr, ErrInboxDecided):
			if state != "IGNORED/before_cutoff/2026-06-01" {
				t.Fatalf("%d: cutoff won, %s", i, state)
			}
		case bookErr == nil && errors.Is(cutErr, ErrSourceBooked):
			if state != "BOOKED//2026-02-01" {
				t.Fatalf("%d: booking won, %s", i, state)
			}
		default:
			t.Fatalf("%d: cutoff %v, booking %v, %s", i, cutErr, bookErr, state)
		}
	}
}

// TestCutoffPurgedComesBack: an entry before the cutoff deleted one year
// after it came comes back NEW with the next fetch once the cutoff lies
// before it (AK 3). The store runs years ago, so the trigger's clock lets
// the row go.
func TestCutoffPurgedComesBack(t *testing.T) {
	ctx := context.Background()
	f, c := clockFixture(t, noon("2023-03-01"), Options{})
	f.connect(t, "2023-06-01")
	feed := []LedgerEntry{ledgerEntry(1, 1, "2023-03-02"), ledgerEntry(2, 1, "2023-07-02")}
	f.page(t, feed...)
	c.set(noon("2024-03-02"))
	if n, err := f.s.PurgeInbox(ctx); err != nil || n != 1 {
		t.Fatalf("purged %d: %v", n, err)
	}
	if got := f.cutoff(t, "2023-01-01"); got != (CutoffChange{CutoffOn: "2023-01-01"}) {
		t.Fatalf("%+v", got)
	}
	if res := f.page(t, feed...); res.Stored != 1 || res.Ignored != 0 {
		t.Fatalf("%+v", res)
	}
	if got := f.rowsOf(t); got != "001/1:NEW:2033-12-31 002/1:NEW:2033-12-31" {
		t.Fatal(got)
	}
}

// TestReopenInbox: each reason a person gives (and an ignored conflict)
// is taken back: NEW without reason, decision and account, kept as a NEW
// row, the conflict open again, INBOX_DECIDED/REOPENED; booking goes
// afterwards (AK 6).
func TestReopenInbox(t *testing.T) {
	ctx := context.Background()
	for _, reason := range append(append([]string{}, IgnoreReasons...), ReasonConflict) {
		t.Run(reason, func(t *testing.T) {
			f := newFixture(t)
			f.connect(t, "2026-02-01")
			f.page(t, ledgerEntry(1, 1, "2026-03-02"))
			var n int64
			if reason == ReasonConflict {
				differ := ledgerEntry(1, 1, "2026-03-02")
				differ.Count = 9
				f.page(t, differ)
				var sum string
				if err := f.s.db.QueryRow(`SELECT n, conflict_sha256 FROM ledger_inbox`).Scan(&n, &sum); err != nil {
					t.Fatal(err)
				}
				if _, err := f.s.DecideInboxConflict(ctx, n, sum, ConflictIgnore, "sub-a"); err != nil {
					t.Fatal(err)
				}
			} else {
				n = f.ignore(t, 1, 1, reason)
			}
			p, err := f.s.InboxProposal(ctx, n)
			if err != nil || p.Reopen == nil || *p.Reopen != ReopenOK {
				t.Fatalf("%v %v", p.Reopen, err)
			}
			got, err := f.s.ReopenInbox(ctx, n, "sub-b")
			if err != nil {
				t.Fatal(err)
			}
			it := got.Item
			if it.State != InboxNew || it.Reason != nil || it.DecidedAt != nil || it.RetainUntil != "2036-12-31" || got.Entry != nil {
				t.Fatalf("%+v", it)
			}
			if f.count(t, `SELECT count(*) FROM ledger_inbox WHERE decided_by_sub IS NOT NULL OR conflict_decided_by_sub IS NOT NULL`) != 0 {
				t.Fatal("sub kept")
			}
			if it.ConflictDecidedAt != nil {
				t.Fatalf("conflict still decided: %+v", it)
			}
			if p, _ := f.s.InboxProposal(ctx, n); p.Reopen != nil || (reason == ReasonConflict && (p.Proposal.Locked == nil || *p.Proposal.Locked != LockedConflict)) {
				t.Fatalf("%v %v", p.Reopen, p.Proposal.Locked)
			}
			if c := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'INBOX_DECIDED' AND detail = 'REOPENED' AND sub = 'sub-b' AND object_id = ?`,
				"beitraege/"+uuidN(1)+"/1"); c != 1 {
				t.Fatalf("%d REOPENED", c)
			}
			if reason == ReasonConflict {
				var sum string
				if err := f.s.db.QueryRow(`SELECT conflict_sha256 FROM ledger_inbox`).Scan(&sum); err != nil {
					t.Fatal(err)
				}
				if _, err := f.s.DecideInboxConflict(ctx, n, sum, ConflictKeep, "sub-b"); err != nil {
					t.Fatal(err)
				}
			}
			p, _ = f.s.InboxProposal(ctx, n)
			if _, err := f.s.BookInbox(ctx, n, BookInboxInput{PayloadSHA256: p.PayloadSHA256, AccountID: f.bank, ConfirmDuplicate: true,
				Lines: []NewLine{{Area: "IDEELL", CategoryID: f.in, AmountCents: 1000}}}, "sub-b"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestReopenRefused: a row not ignored or ignored before the cutoff is
// not_ignored; a higher revision, a reversal, a row that reverses a known
// id with nothing booked and a day before the cutoff are
// not_reopenable with why; nothing changes (AK 6).
func TestReopenRefused(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		setup func(fixture, *testing.T) int64
		want  error
		why   string
	}{
		{"open", func(f fixture, t *testing.T) int64 {
			f.page(t, ledgerEntry(1, 1, "2026-03-02"))
			return f.n(t, 1, 1)
		}, ErrNotIgnored, ""},
		{"superseded", func(f fixture, t *testing.T) int64 {
			f.page(t, ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(1, 2, "2026-03-02"))
			return f.n(t, 1, 1)
		}, ErrNotIgnored, ""},
		{"before the cutoff", func(f fixture, t *testing.T) int64 {
			f.page(t, ledgerEntry(1, 1, "2026-01-02"))
			return f.n(t, 1, 1)
		}, ErrNotIgnored, ReopenBeforeCutoff},
		{"higher revision", func(f fixture, t *testing.T) int64 {
			f.page(t, ledgerEntry(1, 1, "2026-03-02"))
			n := f.ignore(t, 1, 1, IgnoreNotOurs)
			f.page(t, ledgerEntry(1, 2, "2026-01-02"))
			return n
		}, ErrNotReopenable, ReopenNewerRev},
		{"reversed", func(f fixture, t *testing.T) int64 {
			f.page(t, ledgerEntry(1, 1, "2026-03-02"))
			n := f.ignore(t, 1, 1, IgnoreNotOurs)
			f.page(t, reversalOf(2, 1, "2026-03-05"))
			return n
		}, ErrNotReopenable, ReopenReversed},
		{"reversal of a known entry", func(f fixture, t *testing.T) int64 {
			f.page(t, reversalOf(2, 1, "2026-03-05"), ledgerEntry(1, 1, "2026-03-02"))
			return f.ignore(t, 2, 1, IgnoreNoChange)
		}, ErrNotReopenable, ReopenReversed},
		{"day before a later cutoff", func(f fixture, t *testing.T) int64 {
			f.page(t, ledgerEntry(1, 1, "2026-03-02"))
			n := f.ignore(t, 1, 1, IgnoreNotOurs)
			f.cutoff(t, "2026-04-01")
			return n
		}, ErrNotReopenable, ReopenBeforeCutoff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.connect(t, "2026-02-01")
			n := tc.setup(f, t)
			before := f.rowsOf(t) + f.str(t, `SELECT count(*) FROM audit_log`)
			_, err := f.s.ReopenInbox(ctx, n, "sub-b")
			var refused *ReopenError
			if !errors.Is(err, tc.want) || !errors.As(err, &refused) || refused.Why != tc.why {
				t.Fatalf("%v, want %v %s", err, tc.want, tc.why)
			}
			if after := f.rowsOf(t) + f.str(t, `SELECT count(*) FROM audit_log`); after != before {
				t.Fatalf("changed: %s", after)
			}
			p, err := f.s.InboxProposal(ctx, n)
			switch {
			case err != nil:
				t.Fatal(err)
			case tc.want == ErrNotIgnored && p.Reopen != nil:
				t.Fatalf("reopen %s", *p.Reopen)
			case tc.want == ErrNotReopenable && (p.Reopen == nil || *p.Reopen != tc.why):
				t.Fatalf("reopen %v", p.Reopen)
			}
		})
	}
	f := newFixture(t)
	if _, err := f.s.ReopenInbox(ctx, 99, "sub-b"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

// n is the row of entry n in rev.
func (f fixture) n(t *testing.T, n, rev int) int64 {
	t.Helper()
	var row int64
	if err := f.s.db.QueryRow(`SELECT n FROM ledger_inbox WHERE id = ? AND rev = ?`, uuidN(n), rev).Scan(&row); err != nil {
		t.Fatal(err)
	}
	return row
}

// TestReopenRaces: two at once, one wins and the other finds the row NEW;
// against a new revision either order ends with the older one superseded
// (AK 5, 6).
func TestReopenRaces(t *testing.T) {
	ctx := context.Background()
	for i := range 4 {
		f := newFixture(t)
		f.connect(t, "2026-02-01")
		f.page(t, ledgerEntry(1, 1, "2026-03-02"))
		n := f.ignore(t, 1, 1, IgnoreNotOurs)
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for j := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[j] = f.s.ReopenInbox(ctx, n, "sub-b")
			}()
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), ErrNotIgnored) {
			t.Fatalf("%d: %v", i, errs)
		}

		g := newFixture(t)
		g.connect(t, "2026-02-01")
		g.page(t, ledgerEntry(1, 1, "2026-03-02"))
		m := g.ignore(t, 1, 1, IgnoreNotOurs)
		var reopenErr, pageErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, reopenErr = g.s.ReopenInbox(ctx, m, "sub-b")
		}()
		go func() {
			defer wg.Done()
			_, pageErr = g.s.StoreInboxPage(ctx, InboxPage{Module: "beitraege", Epoch: testEpoch, After: 1, Cursor: 2, Head: 2,
				Entries: []LedgerEntry{ledgerEntry(1, 2, "2026-03-04")}}, "", false)
		}()
		wg.Wait()
		if pageErr != nil || (reopenErr != nil && !errors.Is(reopenErr, ErrNotIgnored)) {
			t.Fatalf("%d: %v %v", i, reopenErr, pageErr)
		}
		if got := g.states(t, 1); got != "1:SUPERSEDED/new_rev 2:NEW" {
			t.Fatalf("%d: %s (%v)", i, got, reopenErr)
		}
	}
}
