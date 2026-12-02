package store

import (
	"context"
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

// disconnect disconnects beitraege as sub-kasse with open and fails the
// test on an error.
func (f fixture) disconnect(t *testing.T, open int) Disconnected {
	t.Helper()
	got, err := f.s.DisconnectSource(context.Background(), "beitraege", open, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// openCount is the number of NEW rows of beitraege.
func (f fixture) openCount(t *testing.T) int {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM ledger_inbox WHERE source = 'beitraege' AND state = 'NEW'`)
}

// sourceState is the state of beitraege as one line, to compare.
func (f fixture) sourceState(t *testing.T) string {
	t.Helper()
	return f.str(t, `SELECT concat_ws(',', cutoff_on, connected_at, coalesce(connected_by_sub, '-'), cursor, coalesce(epoch, '-'), head,
		coalesce(last_error, '-'), failures, coalesce(failing_since, '-'), coalesce(notified_at, '-'), coalesce(reset_at, '-'),
		coalesce(disconnected_at, '-'), coalesce(disconnected_by_sub, '-')) FROM ledger_sources WHERE module = 'beitraege'`)
}

// legacyColumns lets the code of today fill a database of an older schema
// in a test of a migration: it adds the columns of
// *_ledger_sources_disconnect.sql, which every source query reads, and
// the returned func drops them again before the database is closed.
func legacyColumns(t *testing.T, s *Store) (drop func()) {
	t.Helper()
	for _, q := range []string{`ALTER TABLE ledger_sources ADD COLUMN disconnected_at TEXT`, `ALTER TABLE ledger_sources ADD COLUMN disconnected_by_sub TEXT`} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return func() {
		t.Helper()
		for _, q := range []string{`ALTER TABLE ledger_sources DROP COLUMN disconnected_by_sub`, `ALTER TABLE ledger_sources DROP COLUMN disconnected_at`} {
			if _, err := s.db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// TestMigrateToSourcesDisconnect: a database of 2026.11.67 (every
// migration before *_ledger_sources_disconnect.sql, chosen by name, the
// last of them 0028_audit_reconciliations.sql) with
// sources whose rows are in every state keeps sources and rows as they
// were, the new columns empty. Afterwards the rules of 0019, 0022 and 0024
// still hold – module never, connected_at and connected_by_sub only on
// reconnecting, the cutoff only without a BOOKED or MATCHED row – and the
// new ones: disconnecting only without a NEW, BOOKED or MATCHED row,
// disconnected_by_sub set only by disconnecting, and a disconnected source
// gets no open, booked or matched row (AK 1).
func TestMigrateToSourcesDisconnect(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "finanzen.db")
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	var migration string
	for _, n := range names {
		if strings.HasSuffix(n, "_ledger_sources_disconnect.sql") {
			migration = n
			break
		}
		body, err := fs.ReadFile(migrationFiles, n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: body}
	}
	if migration == "" || len(old) != 28 || old["migrations/0028_audit_reconciliations.sql"] == nil {
		t.Fatalf("migration %q after %d others", migration, len(old))
	}
	before, err := openFS(ctx, p, Options{Now: func() time.Time { return today }}, old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := before.OpenYear(ctx, 2026, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	drop := legacyColumns(t, before)
	// gebucht: BOOKED; verknuepft: MATCHED; offen: NEW; erledigt:
	// IGNORED and SUPERSEDED only; gestoert: failing, without rows.
	for _, m := range []string{"gebucht", "verknuepft", "offen", "erledigt", "gestoert"} {
		if _, err := before.ConnectSource(ctx, m, "2026-01-01", "sub-kasse"); err != nil {
			t.Fatal(err)
		}
	}
	row := func(module string, n int, state, reason string) string {
		entry, decided, why := "NULL", "NULL", "NULL"
		if state == InboxBooked || state == InboxMatched {
			entry = "'" + NewUUID() + "'"
		}
		if state != InboxNew {
			decided = "'2026-11-20T10:00:00.000000Z'"
		}
		if reason != "" {
			why = "'" + reason + "'"
		}
		return `INSERT INTO ledger_inbox (source, id, rev, kind, date, direction, amount_cents, account_hint, text, count, payload_sha256, state, reason,
			entry_id, decided_at, fetched_at, retain_until) VALUES ('` + module + `', '` + uuidN(n) + `', 1, 'x', '2026-03-02', 'IN', 1, 'BANK', 't', 1, '` +
			strings.Repeat("d", 64) + `', '` + state + `', ` + why + `, ` + entry + `, ` + decided + `, 'x', '2036-12-31')`
	}
	for _, q := range []string{
		row("gebucht", 1, InboxBooked, ""), row("gebucht", 2, InboxNew, ""),
		row("verknuepft", 3, InboxMatched, ""), row("offen", 4, InboxNew, ""),
		row("erledigt", 5, InboxIgnored, ReasonBeforeCutoff), row("erledigt", 6, InboxIgnored, IgnoreNotOurs),
		row("erledigt", 7, InboxSuperseded, ReasonNewRev),
		`UPDATE ledger_sources SET failures = 3, last_error = 'unavailable', failing_since = 'x', notified_at = 'y' WHERE module = 'gestoert'`,
	} {
		if _, err := before.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	const (
		sourceRows = `SELECT group_concat(r, '|') FROM (SELECT concat_ws(',', module, cutoff_on, coalesce(connected_by_sub, '-'), connected_at,
			cursor, coalesce(epoch, '-'), head, coalesce(last_error, '-'), failures, coalesce(failing_since, '-'), coalesce(notified_at, '-')) AS r
			FROM ledger_sources ORDER BY module)`
		inboxRows = `SELECT group_concat(r, '|') FROM (SELECT concat_ws(',', n, source, id, rev, state, coalesce(reason, '-'), coalesce(entry_id, '-'),
			coalesce(decided_at, '-'), retain_until) AS r FROM ledger_inbox ORDER BY n)`
	)
	drop()
	f := fixture{s: before}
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
	if n := f.count(t, `SELECT count(*) FROM ledger_sources WHERE disconnected_at IS NOT NULL OR disconnected_by_sub IS NOT NULL`); n != 0 {
		t.Fatalf("%d sources disconnected", n)
	}
	const disconnect = `UPDATE ledger_sources SET disconnected_at = '2026-11-25T11:00:00.000000Z', disconnected_by_sub = 'sub-x'`
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		// The rules of 0019, 0022 and 0024, once more after the migration.
		{"module", `UPDATE ledger_sources SET module = 'anders' WHERE module = 'offen'`, false},
		{"connected_at", `UPDATE ledger_sources SET connected_at = 'y' WHERE module = 'offen'`, false},
		{"connected_by_sub set", `UPDATE ledger_sources SET connected_by_sub = 'sub-x' WHERE module = 'offen'`, false},
		{"cutoff of a source with a booked row", `UPDATE ledger_sources SET cutoff_on = '2026-02-01' WHERE module = 'gebucht'`, false},
		{"cutoff of a source with a matched row", `UPDATE ledger_sources SET cutoff_on = '2026-02-01' WHERE module = 'verknuepft'`, false},
		{"cutoff of a source with open rows only", `UPDATE ledger_sources SET cutoff_on = '2026-02-01' WHERE module = 'offen'`, true},
		{"cursor of a booked source", `UPDATE ledger_sources SET cursor = 0 WHERE module = 'gebucht'`, true},
		{"connected_by_sub cleared", `UPDATE ledger_sources SET connected_by_sub = NULL WHERE module = 'offen'`, true},
		// Disconnecting: not with a NEW, BOOKED or MATCHED row.
		{"disconnect with a booked row", disconnect + ` WHERE module = 'gebucht'`, false},
		{"disconnect with a matched row", disconnect + ` WHERE module = 'verknuepft'`, false},
		{"disconnect with an open row", disconnect + ` WHERE module = 'offen'`, false},
		{"sub without disconnecting", `UPDATE ledger_sources SET disconnected_by_sub = 'sub-x' WHERE module = 'erledigt'`, false},
		{"disconnect with ignored and superseded rows", disconnect + ` WHERE module = 'erledigt'`, true},
		{"disconnect without rows", disconnect + ` WHERE module = 'gestoert'`, true},
		// Disconnected: the time stays, the sub may only be cleared.
		{"disconnected_at changed", `UPDATE ledger_sources SET disconnected_at = 'z' WHERE module = 'erledigt'`, false},
		{"disconnected_by_sub changed", `UPDATE ledger_sources SET disconnected_by_sub = 'sub-y' WHERE module = 'erledigt'`, false},
		{"connected_at while disconnected", `UPDATE ledger_sources SET connected_at = 'y' WHERE module = 'erledigt'`, false},
		{"connected_by_sub set while disconnected", `UPDATE ledger_sources SET connected_by_sub = 'sub-y' WHERE module = 'erledigt'`, false},
		{"disconnected_by_sub cleared", `UPDATE ledger_sources SET disconnected_by_sub = NULL WHERE module = 'erledigt'`, true},
		{"module while disconnected", `UPDATE ledger_sources SET module = 'anders' WHERE module = 'erledigt'`, false},
		// Reconnecting: connected_at and connected_by_sub anew.
		{"reconnect keeping a sub", `UPDATE ledger_sources SET disconnected_at = NULL WHERE module = 'gestoert'`, false},
		{"reconnect", `UPDATE ledger_sources SET disconnected_at = NULL, disconnected_by_sub = NULL, connected_at = 'neu', connected_by_sub = 'sub-y',
			cutoff_on = '2026-03-01' WHERE module = 'gestoert'`, true},
		{"connected_at after reconnecting", `UPDATE ledger_sources SET connected_at = 'y' WHERE module = 'gestoert'`, false},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	// A disconnected source gets no open, booked or matched row.
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"insert NEW", row("erledigt", 8, InboxNew, ""), false},
		{"insert BOOKED", row("erledigt", 9, InboxBooked, ""), false},
		{"insert MATCHED", row("erledigt", 10, InboxMatched, ""), false},
		{"insert IGNORED", row("erledigt", 11, InboxIgnored, ReasonBeforeCutoff), true},
		{"to NEW", `UPDATE ledger_inbox SET state = 'NEW', reason = NULL, decided_at = NULL WHERE id = '` + uuidN(5) + `'`, false},
		{"to BOOKED", `UPDATE ledger_inbox SET state = 'BOOKED', reason = NULL, entry_id = '` + NewUUID() + `' WHERE id = '` + uuidN(5) + `'`, false},
		{"to MATCHED", `UPDATE ledger_inbox SET state = 'MATCHED', reason = NULL, entry_id = '` + NewUUID() + `' WHERE id = '` + uuidN(6) + `'`, false},
		{"retain_until", `UPDATE ledger_inbox SET retain_until = '2030-01-01' WHERE id = '` + uuidN(5) + `'`, true},
		{"NEW on a source connected again", row("gestoert", 12, InboxNew, ""), true},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// TestDisconnectSource: every open row becomes IGNORED (disconnected),
// kept one year, without an account; every other row and open conflicts
// stay; the source loses its disturbance and writes exactly one
// INBOX_SOURCE/DISCONNECTED (AK 2).
func TestDisconnectSource(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		feed  []LedgerEntry
		setup func(fixture, *testing.T)
		want  string
	}{
		{"open rows", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-04-02")}, nil,
			"001/1:IGNORED/disconnected:2027-11-25 002/1:IGNORED/disconnected:2027-11-25"},
		{"no open row", []LedgerEntry{ledgerEntry(1, 1, "2026-01-02")}, nil, "001/1:IGNORED/before_cutoff:2027-11-25"},
		{"nothing fetched", nil, nil, ""},
		{"ignored by a person, superseded and before the cutoff stay",
			[]LedgerEntry{ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-03-02"), ledgerEntry(2, 2, "2026-03-03"), ledgerEntry(3, 1, "2026-01-02")},
			func(f fixture, t *testing.T) { f.ignore(t, 1, 1, IgnoreNotOurs) },
			"001/1:IGNORED/not_ours:2027-11-25 002/1:SUPERSEDED/new_rev:2036-12-31 002/2:IGNORED/disconnected:2027-11-25 003/1:IGNORED/before_cutoff:2027-11-25"},
		{"open conflict stays open", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02")}, func(f fixture, t *testing.T) {
			differ := ledgerEntry(1, 1, "2026-03-02")
			differ.Count = 9
			f.page(t, differ)
		}, "001/1:IGNORED/disconnected:2027-11-25"},
		{"disturbed source", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02")}, func(f fixture, t *testing.T) {
			for range 3 {
				if _, err := f.s.InboxSourceFailed(context.Background(), "beitraege", SourceUnavailable); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := f.s.db.Exec(`UPDATE ledger_sources SET notified_at = 'x'`); err != nil {
				t.Fatal(err)
			}
		}, "001/1:IGNORED/disconnected:2027-11-25"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.connect(t, "2026-02-01")
			f.page(t, tc.feed...)
			if tc.setup != nil {
				tc.setup(f, t)
			}
			conflicts := f.count(t, `SELECT count(*) FROM ledger_inbox WHERE conflict_at IS NOT NULL AND conflict_decided_at IS NULL`)
			open := f.openCount(t)
			if got := f.disconnect(t, open); got.Ignored != open {
				t.Fatalf("%+v, %d open", got, open)
			}
			if got := f.rowsOf(t); got != tc.want {
				t.Fatalf("%s\nwant %s", got, tc.want)
			}
			if n := f.count(t, `SELECT count(*) FROM ledger_inbox WHERE reason = 'disconnected' AND (decided_by_sub IS NOT NULL OR decided_at IS NULL)`); n != 0 {
				t.Fatalf("%d disconnected rows with a sub or without a time", n)
			}
			if n := f.count(t, `SELECT count(*) FROM ledger_inbox WHERE conflict_at IS NOT NULL AND conflict_decided_at IS NULL`); n != conflicts {
				t.Fatalf("%d open conflicts, were %d", n, conflicts)
			}
			src, err := f.s.LedgerSource(ctx, "beitraege")
			if err != nil || src.DisconnectedAt == nil || src.Failures != 0 || src.LastError != nil || src.FailingSince != nil || src.NotifiedAt != nil {
				t.Fatalf("%+v %v", src, err)
			}
			if got := f.str(t, `SELECT disconnected_by_sub FROM ledger_sources`); got != "sub-kasse" {
				t.Fatalf("sub %q", got)
			}
			if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'INBOX_SOURCE' AND detail = 'DISCONNECTED' AND object_id = 'beitraege' AND sub = 'sub-kasse'`); n != 1 {
				t.Fatalf("%d DISCONNECTED", n)
			}
			if n := f.count(t, `SELECT count(*) FROM audit_log WHERE detail = 'DISCONNECTED'`); n != 1 {
				t.Fatalf("%d DISCONNECTED in all", n)
			}
		})
	}
}

// TestDisconnectKeepsOthers: disconnecting a source leaves every other
// source as it is, its disturbance and notification too.
func TestDisconnectKeepsOthers(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.connect(t, "2026-02-01")
	f.page(t, ledgerEntry(1, 1, "2026-03-02"))
	if _, err := f.s.ConnectSource(ctx, "spenden", "2026-02-01", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, err := f.s.InboxSourceFailed(ctx, "spenden", SourceUnavailable); err != nil {
			t.Fatal(err)
		}
	}
	src, err := f.s.LedgerSource(ctx, "spenden")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.MarkInboxNotified(ctx, "spenden", *src.FailingSince); err != nil {
		t.Fatal(err)
	}
	other := `SELECT concat_ws(',', failures, last_error, failing_since, notified_at, cursor, coalesce(disconnected_at, '-')) FROM ledger_sources WHERE module = 'spenden'`
	want := f.str(t, other)
	f.disconnect(t, 1)
	if got := f.str(t, other); got != want {
		t.Fatalf("spenden changed: %s, was %s", got, want)
	}
	check, err := f.s.YearChecklist(ctx, 2026)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(check.DisturbedSources, ",") != "spenden" {
		t.Fatalf("disturbed %v", check.DisturbedSources)
	}
}

// TestDisconnectRefused: a booked row (also one whose entry was reversed
// since), a matched row, another number of open rows, a disconnected
// source, an unknown one and the restore lock refuse without a side
// effect; once the last link is taken back, disconnecting goes (AK 2).
func TestDisconnectRefused(t *testing.T) {
	ctx := context.Background()
	snapshot := func(f fixture) string {
		return f.sourceState(t) + "#" + f.str(t, `SELECT group_concat(state || coalesce('/' || reason, ''), ',') FROM ledger_inbox`) + "#" +
			f.str(t, `SELECT count(*) FROM audit_log`)
	}
	book := func(f fixture, t *testing.T) Entry {
		var n int64
		var sum string
		if err := f.s.db.QueryRow(`SELECT n, payload_sha256 FROM ledger_inbox WHERE id = ?`, uuidN(1)).Scan(&n, &sum); err != nil {
			t.Fatal(err)
		}
		d, err := f.s.BookInbox(ctx, n, BookInboxInput{PayloadSHA256: sum, AccountID: f.bank, ConfirmDuplicate: true,
			Lines: []NewLine{{Area: "IDEELL", CategoryID: f.in, AmountCents: 1000}}}, "sub-kasse")
		if err != nil {
			t.Fatal(err)
		}
		return *d.Entry
	}
	for _, tc := range []struct {
		name  string
		setup func(fixture, *testing.T)
		open  int
		want  error
	}{
		{"booked", func(f fixture, t *testing.T) { book(f, t) }, 1, ErrSourceBooked},
		{"booked and reversed", func(f fixture, t *testing.T) {
			e := book(f, t)
			if _, err := f.s.ReverseEntry(ctx, e.ID, "2026-11-25", "Falsch gebucht", "sub-kasse"); err != nil {
				t.Fatal(err)
			}
		}, 1, ErrSourceBooked},
		{"matched", func(f fixture, t *testing.T) {
			e := f.book(t, f.income(f.bank, "2026-03-02", 1000))[0]
			f.match(t, f.n(t, 1, 1), e.ID)
		}, 1, ErrSourceBooked},
		{"fewer open", nil, 1, ErrSourceChanged},
		{"more open", nil, 3, ErrSourceChanged},
		{"zero open", nil, 0, ErrSourceChanged},
		{"negative", nil, -1, ErrInvalid},
		{"disconnected", func(f fixture, t *testing.T) {
			f.disconnect(t, 2)
		}, 0, ErrSourceDisconnected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.connect(t, "2026-02-01")
			f.page(t, ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-03-03"))
			if tc.setup != nil {
				tc.setup(f, t)
			}
			before := snapshot(f)
			_, err := f.s.DisconnectSource(ctx, "beitraege", tc.open, "sub-kasse")
			if !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			var changed *SourceChangedError
			if errors.As(err, &changed) && changed.Open != f.openCount(t) {
				t.Fatalf("changed names %d open", changed.Open)
			}
			if after := snapshot(f); after != before {
				t.Fatalf("changed:\n%s\n%s", before, after)
			}
		})
	}
	f := newFixture(t)
	f.connect(t, "2026-02-01")
	for _, m := range []string{"fremd", "Bad!"} {
		if _, err := f.s.DisconnectSource(ctx, m, 0, "sub-kasse"); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", m, err)
		}
	}

	// The restore lock.
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	g, _ := clockFixture(t, noon("2026-11-25"), Options{RestoredAtFile: marker})
	g.connect(t, "2026-02-01")
	if err := os.WriteFile(marker, []byte("2026-11-24T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(g)
	if _, err := g.s.DisconnectSource(ctx, "beitraege", 0, "sub-kasse"); !errors.Is(err, ErrRestoreUnconfirmed) {
		t.Fatalf("restore: %v", err)
	}
	if after := snapshot(g); after != before {
		t.Fatalf("restore changed:\n%s\n%s", before, after)
	}

	// Linked only: taking back the last link frees it.
	h := newFixture(t)
	h.connect(t, "2026-02-01")
	n, e := h.matched(t, "2026-03-02")
	if _, err := h.s.DisconnectSource(ctx, "beitraege", 0, "sub-kasse"); !errors.Is(err, ErrSourceBooked) {
		t.Fatalf("linked: %v", err)
	}
	if _, err := h.s.UnlinkInbox(ctx, n, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if got := h.disconnect(t, 1); got.Ignored != 1 {
		t.Fatalf("%+v", got)
	}
	// The entry may be linked to the row once the source is back.
	h.connectAgain(t, "2026-02-01")
	h.match(t, n, e.ID)
}

// connectAgain connects beitraege again with cutoff and fails the test on
// an error.
func (f fixture) connectAgain(t *testing.T, cutoff string) LedgerSource {
	t.Helper()
	src, err := f.s.ConnectSource(context.Background(), "beitraege", cutoff, "sub-neu")
	if err != nil {
		t.Fatal(err)
	}
	return src
}

// TestDisconnectedSource: a disconnected source stores no page, resets
// nothing, counts no failure, keeps its cutoff and lets no ignore be taken
// back; the closing does not list it as disturbed (AK 4).
func TestDisconnectedSource(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.connect(t, "2026-02-01")
	f.page(t, ledgerEntry(1, 1, "2026-03-02"))
	if _, err := f.s.InboxSourceFailed(ctx, "beitraege", SourceInvalid); err != nil {
		t.Fatal(err)
	}
	f.disconnect(t, 1)
	before := f.sourceState(t) + "#" + f.rowsOf(t) + "#" + f.str(t, `SELECT count(*) FROM audit_log`)
	if _, err := f.s.StoreInboxPage(ctx, InboxPage{Module: "beitraege", Epoch: testEpoch, After: 1, Cursor: 2, Head: 2,
		Entries: []LedgerEntry{ledgerEntry(2, 1, "2026-03-04")}}, "", false); !errors.Is(err, ErrSourceDisconnected) {
		t.Errorf("page: %v", err)
	}
	if err := f.s.ResetInboxSource(ctx, "beitraege", "epoch-bbbbbbbbbbbbbbbb", 3, ""); !errors.Is(err, ErrSourceDisconnected) {
		t.Errorf("reset: %v", err)
	}
	if _, err := f.s.InboxSourceFailed(ctx, "beitraege", SourceUnavailable); !errors.Is(err, ErrSourceDisconnected) {
		t.Errorf("failed: %v", err)
	}
	for _, preview := range []bool{true, false} {
		if _, err := f.s.ChangeCutoff(ctx, "beitraege", "2026-01-01", "sub-kasse", preview); !errors.Is(err, ErrSourceDisconnected) {
			t.Errorf("cutoff: %v", err)
		}
	}
	n := f.n(t, 1, 1)
	var reopen *ReopenError
	if _, err := f.s.ReopenInbox(ctx, n, "sub-kasse"); !errors.As(err, &reopen) || !errors.Is(err, ErrNotIgnored) || reopen.Why != ReopenDisconnected {
		t.Errorf("reopen: %v", err)
	}
	p, err := f.s.InboxProposal(ctx, n)
	if err != nil || p.Reopen != nil {
		t.Fatalf("proposal: %v %v", p.Reopen, err)
	}
	if after := f.sourceState(t) + "#" + f.rowsOf(t) + "#" + f.str(t, `SELECT count(*) FROM audit_log`); after != before {
		t.Fatalf("changed:\n%s\n%s", before, after)
	}
	if err := f.s.MarkInboxNotified(ctx, "beitraege", "x"); err != nil {
		t.Fatal(err)
	}
	check, err := f.s.YearChecklist(ctx, 2026)
	if err != nil || len(check.DisturbedSources) != 0 {
		t.Fatalf("disturbed %v %v", check.DisturbedSources, err)
	}
	// A disturbance set by hand still does not count while disconnected.
	if _, err := f.s.db.Exec(`UPDATE ledger_sources SET failures = 1, last_error = 'invalid', failing_since = 'x'`); err != nil {
		t.Fatal(err)
	}
	if check, _ = f.s.YearChecklist(ctx, 2026); len(check.DisturbedSources) != 0 {
		t.Fatalf("disturbed %v", check.DisturbedSources)
	}
	list, err := f.s.LedgerSources(ctx)
	if err != nil || len(list) != 1 || list[0].DisconnectedAt == nil || list[0].Counts[InboxIgnored] != 1 {
		t.Fatalf("%+v %v", list, err)
	}
}

// TestDisconnectClosing: IGNORED (disconnected) does not hold up the
// closing, an open conflict of the disconnected source does until it is
// kept (AK 4).
func TestDisconnectClosing(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.connect(t, "2026-02-01")
	f.page(t, ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-03-03"))
	differ := ledgerEntry(2, 1, "2026-03-03")
	differ.Count = 9
	f.page(t, differ)
	f.disconnect(t, 2)
	inbox := func() string {
		check, err := f.s.YearChecklist(ctx, 2026)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("new=%v conflicts=%v", check.Inbox.New, check.Inbox.Conflicts)
	}
	n := f.n(t, 2, 1)
	if got := inbox(); got != fmt.Sprintf("new=[] conflicts=[%d]", n) {
		t.Fatal(got)
	}
	var sum string
	if err := f.s.db.QueryRow(`SELECT conflict_sha256 FROM ledger_inbox WHERE n = ?`, n).Scan(&sum); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.DecideInboxConflict(ctx, n, sum, ConflictIgnore, "sub-kasse"); !errors.Is(err, ErrInboxDecided) {
		t.Fatalf("ignore: %v", err)
	}
	if _, err := f.s.DecideInboxConflict(ctx, n, sum, ConflictKeep, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if got := inbox(); got != "new=[] conflicts=[]" {
		t.Fatal(got)
	}
}

// TestReconnect: connecting a disconnected source again sets it up as
// connected afresh with the new cutoff – cursor 0, no epoch,
// connected_at and the account anew, disconnected_* cleared – and gives
// the rows disconnecting ignored the state of a fresh source; fetching the
// feed again adds nothing (AK 3).
func TestReconnect(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to string
		feed     []LedgerEntry
		setup    func(fixture, *testing.T)
		want     string
	}{
		{"same cutoff", "2026-02-01", "2026-02-01", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-01-02")}, nil,
			"001/1:NEW:2036-12-31 002/1:IGNORED/before_cutoff:2027-11-25"},
		{"earlier cutoff", "2026-02-01", "2026-01-01", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-01-02")}, nil,
			"001/1:NEW:2036-12-31 002/1:NEW:2036-12-31"},
		{"later cutoff", "2026-02-01", "2026-04-01", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-05-02")}, nil,
			"001/1:IGNORED/before_cutoff:2027-11-25 002/1:NEW:2036-12-31"},
		{"ignored by a person stays", "2026-02-01", "2026-01-01", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02")},
			func(f fixture, t *testing.T) { f.ignore(t, 1, 1, IgnoreBookedByHand) }, "001/1:IGNORED/booked_by_hand:2027-11-25"},
		{"revisions", "2026-02-01", "2026-01-01", []LedgerEntry{ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(1, 2, "2026-03-03")}, nil,
			"001/1:SUPERSEDED/new_rev:2036-12-31 001/2:NEW:2036-12-31"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.connect(t, tc.from)
			f.page(t, tc.feed...)
			if tc.setup != nil {
				tc.setup(f, t)
			}
			f.disconnect(t, f.openCount(t))
			src := f.connectAgain(t, tc.to)
			if src.DisconnectedAt != nil || src.Cursor != 0 || src.Epoch != nil || src.CutoffOn != tc.to || src.ConnectedAt != formatTime(today) ||
				src.ResetAt == nil || src.Counts == nil {
				t.Fatalf("%+v", src)
			}
			if got := f.str(t, `SELECT concat_ws(',', coalesce(connected_by_sub, '-'), coalesce(disconnected_by_sub, '-')) FROM ledger_sources`); got != "sub-neu,-" {
				t.Fatalf("subs %s", got)
			}
			f.page(t, tc.feed...)
			got := f.rowsOf(t)
			if got != tc.want {
				t.Fatalf("%s\nwant %s", got, tc.want)
			}
			if n := f.count(t, `SELECT count(*) FROM ledger_inbox`); n != len(tc.feed) {
				t.Fatalf("%d rows for %d entries", n, len(tc.feed))
			}
			fresh := newFixture(t)
			fresh.connect(t, tc.to)
			fresh.page(t, tc.feed...)
			if tc.setup != nil {
				tc.setup(fresh, t)
			}
			if want := fresh.rowsOf(t); got != want {
				t.Fatalf("%s\nfresh %s", got, want)
			}
			if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'INBOX_SOURCE' AND detail = 'CONNECTED' AND object_id = 'beitraege'`); n != 2 {
				t.Fatalf("%d CONNECTED", n)
			}
		})
	}
}

// TestReconnectLikeFresh: for the feeds of TestCutoffLikeFresh with rows a
// person ignored, disconnecting, connecting again with another cutoff and
// fetching again leave the rows as a source connected afresh with that
// cutoff, the same feed and ignores; no entry comes twice. The one
// difference by rule is that of a later cutoff (TestCutoffLikeFresh)
// (AK 3).
func TestReconnectLikeFresh(t *testing.T) {
	cutoffs := []string{"2026-01-01", "2026-03-01", "2026-06-01", "2026-09-01"}
	r := rand.New(rand.NewPCG(8, 4))
	for i := range 40 {
		pages := genFeed(r)
		k := r.IntN(len(cutoffs))
		from, to := cutoffs[k], cutoffs[r.IntN(len(cutoffs))]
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
					if err := f.s.db.QueryRow(`SELECT n, payload_sha256 FROM ledger_inbox WHERE id || '/' || rev = ? AND state = 'NEW'`, key).Scan(&n, &sum); err != nil {
						continue
					}
					if _, err := f.s.IgnoreInbox(ctx, n, sum, IgnoreBookedByHand, "sub-kasse"); err != nil {
						t.Fatal(err)
					}
				}
			}
			ignore(changed)
			changed.disconnect(t, changed.openCount(t))
			changed.connectAgain(t, to)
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
			for _, kd := range strings.Fields(changed.str(t, `SELECT group_concat(substr(id, 34) || '/' || rev || '=' || date, ' ') FROM ledger_inbox`)) {
				key, day, _ := strings.Cut(kd, "=")
				dates[key] = day
			}
			for j := range got {
				if got[j] == want[j] {
					continue
				}
				g, w := strings.SplitN(got[j], ":", 3), strings.SplitN(want[j], ":", 3)
				if to > from && g[0] == w[0] && dates[g[0]] < to &&
					(g[1] == InboxSuperseded+"/"+ReasonNewRev || g[1] == InboxSuperseded+"/"+ReasonReversed) &&
					w[1] == InboxIgnored+"/"+ReasonBeforeCutoff {
					continue
				}
				t.Errorf("%s, fresh %s\nall %v\nfresh %v", got[j], want[j], got, want)
			}
			if n := changed.count(t, `SELECT count(*) FROM ledger_inbox WHERE reason = 'disconnected'`); n != 0 {
				t.Fatalf("%d rows still disconnected", n)
			}
		})
	}
}

// TestReconnectPurgedComesBack: rows disconnecting ignored are deleted one
// year later; connecting again and fetching brings them back NEW (AK 3).
// The store runs years ago, so the trigger's clock lets the rows go.
func TestReconnectPurgedComesBack(t *testing.T) {
	ctx := context.Background()
	f, c := clockFixture(t, noon("2023-03-01"), Options{})
	f.connect(t, "2023-01-01")
	feed := []LedgerEntry{ledgerEntry(1, 1, "2023-02-02"), ledgerEntry(2, 1, "2023-02-03")}
	f.page(t, feed...)
	f.ignore(t, 2, 1, IgnoreNotOurs)
	f.disconnect(t, 1)
	c.set(noon("2024-03-01"))
	if n, err := f.s.PurgeInbox(ctx); err != nil || n != 0 {
		t.Fatalf("purged %d before the year: %v", n, err)
	}
	c.set(noon("2024-03-02"))
	if n, err := f.s.PurgeInbox(ctx); err != nil || n != 2 {
		t.Fatalf("purged %d: %v", n, err)
	}
	f.connectAgain(t, "2023-01-01")
	if res := f.page(t, feed...); res.Stored != 2 || res.Ignored != 0 {
		t.Fatalf("%+v", res)
	}
	if got := f.rowsOf(t); got != "001/1:NEW:2033-12-31 002/1:NEW:2033-12-31" {
		t.Fatal(got)
	}
}

// TestReconnectMaxSources: only sources not disconnected count towards
// MaxLedgerSources, also when connecting one again (AK 3).
func TestReconnectMaxSources(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.connect(t, "2026-01-01")
	f.disconnect(t, 0)
	for i := range MaxLedgerSources {
		if _, err := f.s.ConnectSource(ctx, fmt.Sprintf("quelle-%d", i), "2026-01-01", ""); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
	}
	if _, err := f.s.ConnectSource(ctx, "noch-eine", "2026-01-01", ""); !errors.Is(err, ErrTooManySources) {
		t.Fatalf("22nd: %v", err)
	}
	if _, err := f.s.ConnectSource(ctx, "beitraege", "2026-01-01", ""); !errors.Is(err, ErrTooManySources) {
		t.Fatalf("reconnecting the 21st: %v", err)
	}
	if !strings.HasPrefix(f.sourceState(t), "2026-01-01,") || f.str(t, `SELECT disconnected_at IS NOT NULL FROM ledger_sources WHERE module = 'beitraege'`) != "1" {
		t.Fatal("refused reconnect changed the source")
	}
	if _, err := f.s.DisconnectSource(ctx, "quelle-0", 0, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ConnectSource(ctx, "noch-eine", "2026-01-01", ""); err != nil {
		t.Fatalf("after disconnecting one: %v", err)
	}
	if _, err := f.s.ConnectSource(ctx, "quelle-1", "2026-01-01", ""); !errors.Is(err, ErrAlreadyConnected) {
		t.Fatalf("connected: %v", err)
	}
}

// TestDisconnectRaces: disconnecting against booking, linking, a fetched
// page and a second disconnect at once: exactly one side wins, and a
// disconnected source never has a booked, matched or open row.
func TestDisconnectRaces(t *testing.T) {
	ctx := context.Background()
	type rival func(f fixture, n int64, sum string) error
	for _, rc := range []struct {
		name string
		do   rival
		lost error
	}{
		{"book", func(f fixture, n int64, sum string) error {
			_, err := f.s.BookInbox(ctx, n, BookInboxInput{PayloadSHA256: sum, AccountID: f.bank, ConfirmDuplicate: true,
				Lines: []NewLine{{Area: "IDEELL", CategoryID: f.in, AmountCents: 1000}}}, "sub-b")
			return err
		}, ErrInboxDecided},
		{"match", func(f fixture, n int64, sum string) error {
			_, err := f.s.MatchInbox(ctx, n, sum, f.str(t, `SELECT id FROM entries LIMIT 1`), "sub-b")
			return err
		}, ErrInboxDecided},
		{"page", func(f fixture, n int64, sum string) error {
			_, err := f.s.StoreInboxPage(ctx, InboxPage{Module: "beitraege", Epoch: testEpoch, After: 1, Cursor: 2, Head: 2,
				Entries: []LedgerEntry{ledgerEntry(2, 1, "2026-03-04")}}, "", false)
			return err
		}, ErrSourceDisconnected},
		{"disconnect", func(f fixture, n int64, sum string) error {
			_, err := f.s.DisconnectSource(ctx, "beitraege", 1, "sub-b")
			return err
		}, ErrSourceDisconnected},
	} {
		t.Run(rc.name, func(t *testing.T) {
			wins := map[string]int{}
			for i := range 6 {
				f := newFixture(t)
				f.connect(t, "2026-02-01")
				f.page(t, ledgerEntry(1, 1, "2026-03-02"))
				f.book(t, f.income(f.bank, "2026-03-02", 1000))
				var n int64
				var sum string
				if err := f.s.db.QueryRow(`SELECT n, payload_sha256 FROM ledger_inbox`).Scan(&n, &sum); err != nil {
					t.Fatal(err)
				}
				var wg sync.WaitGroup
				var discErr, rivalErr error
				wg.Add(2)
				go func() {
					defer wg.Done()
					_, discErr = f.s.DisconnectSource(ctx, "beitraege", 1, "sub-a")
				}()
				go func() {
					defer wg.Done()
					rivalErr = rc.do(f, n, sum)
				}()
				wg.Wait()
				switch {
				case discErr == nil && errors.Is(rivalErr, rc.lost):
					wins["disconnect"]++
				case rivalErr == nil && (errors.Is(discErr, ErrSourceBooked) || errors.Is(discErr, ErrSourceChanged) || errors.Is(discErr, ErrSourceDisconnected)):
					wins[rc.name]++
				default:
					t.Fatalf("%d: disconnect %v, %s %v", i, discErr, rc.name, rivalErr)
				}
				if bad := f.count(t, `SELECT count(*) FROM ledger_inbox WHERE state IN ('NEW', 'BOOKED', 'MATCHED')
					AND EXISTS (SELECT 1 FROM ledger_sources WHERE disconnected_at IS NOT NULL)`); bad != 0 {
					t.Fatalf("%d: %d rows of a disconnected source", i, bad)
				}
				want := 0
				if discErr == nil {
					want++
				}
				if rc.name == "disconnect" && rivalErr == nil {
					want++
				}
				if n := f.count(t, `SELECT count(*) FROM audit_log WHERE detail = 'DISCONNECTED'`); n != want {
					t.Fatalf("%d: %d DISCONNECTED, want %d", i, n, want)
				}
			}
			t.Logf("wins: %v", wins)
		})
	}
}

// TestDisconnectSubject: /vos/export names the sources an account
// disconnected while they stay so, /vos/erase clears disconnected_by_sub,
// reconnecting clears it too (AK 6).
func TestDisconnectSubject(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.connect(t, "2026-02-01")
	f.disconnect(t, 0)
	ex, err := f.s.ExportAccount(ctx, "sub-kasse")
	if err != nil || len(ex.LedgerSourcesDisconnected) != 1 || ex.LedgerSourcesDisconnected[0].Module != "beitraege" ||
		ex.LedgerSourcesDisconnected[0].DisconnectedAt != formatTime(today) {
		t.Fatalf("%+v %v", ex.LedgerSourcesDisconnected, err)
	}
	if ex, _ := f.s.ExportAccount(ctx, "sub-other"); len(ex.LedgerSourcesDisconnected) != 0 {
		t.Fatalf("other: %+v", ex.LedgerSourcesDisconnected)
	}
	if _, _, err := f.s.EraseAccount(ctx, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if got := f.str(t, `SELECT concat_ws(',', disconnected_at IS NOT NULL, coalesce(disconnected_by_sub, '-')) FROM ledger_sources`); got != "1,-" {
		t.Fatalf("after erase: %s", got)
	}
	if ex, _ := f.s.ExportAccount(ctx, "sub-kasse"); len(ex.LedgerSourcesDisconnected) != 0 {
		t.Fatalf("after erase: %+v", ex.LedgerSourcesDisconnected)
	}

	g := newFixture(t)
	g.connect(t, "2026-02-01")
	g.disconnect(t, 0)
	g.connectAgain(t, "2026-02-01")
	if got := g.str(t, `SELECT coalesce(disconnected_by_sub, '-') || coalesce(disconnected_at, '-') FROM ledger_sources`); got != "--" {
		t.Fatalf("after reconnecting: %s", got)
	}
	if ex, _ := g.s.ExportAccount(ctx, "sub-kasse"); len(ex.LedgerSourcesDisconnected) != 0 {
		t.Fatalf("after reconnecting: %+v", ex.LedgerSourcesDisconnected)
	}
}

// TestReconcileRowsDisconnected: the rows of a disconnected source are not
// read for the reconciliation; it says since when instead.
func TestReconcileRowsDisconnected(t *testing.T) {
	f := newFixture(t)
	f.connect(t, "2026-02-01")
	f.page(t, ledgerEntry(1, 1, "2026-03-02"))
	f.disconnect(t, 1)
	in, err := f.s.ReconcileRows(context.Background(), "beitraege", 2026)
	if err != nil || in.DisconnectedAt == nil || *in.DisconnectedAt != formatTime(today) || in.Rows != nil {
		t.Fatalf("%+v %v", in, err)
	}
}
