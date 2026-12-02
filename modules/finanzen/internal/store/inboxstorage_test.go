package store

import (
	"context"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// TestMigrateToSourceStorage: a database with connected sources (one of
// them disturbed and notified) and proposals keeps every source and row
// as it was after the migration of the code storage; the foreign keys,
// the index and the trigger of ledger_sources are back, and last_error
// takes storage besides the three codes of 0019 (F8-iii).
func TestMigrateToSourceStorage(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "finanzen.db")
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	var migration string
	for _, n := range names {
		if strings.HasSuffix(n, "_ledger_sources_storage.sql") {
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
		t.Fatal("no migration *_ledger_sources_storage.sql")
	}
	before, err := openFS(ctx, p, Options{Now: func() time.Time { return today }}, old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := before.OpenYear(ctx, 2026, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	drop := legacyColumns(t, before)
	f := fixture{s: before}
	f.connect(t, "2026-01-01")
	f.page(t, ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(2, 1, "2026-03-03"))
	if _, err := before.ConnectSource(ctx, "spenden", "2026-02-01", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, err := before.InboxSourceFailed(ctx, "spenden", SourceUnavailable); err != nil {
			t.Fatal(err)
		}
	}
	src, err := before.LedgerSource(ctx, "spenden")
	if err != nil || src.FailingSince == nil {
		t.Fatalf("%+v %v", src, err)
	}
	if err := before.MarkInboxNotified(ctx, "spenden", *src.FailingSince); err != nil {
		t.Fatal(err)
	}
	// The CHECK of 0019 knows no storage yet.
	if _, err := before.InboxSourceFailed(ctx, "spenden", SourceStorage); err == nil {
		t.Fatal("storage taken before the migration")
	}
	const (
		sourceRows = `SELECT group_concat(r, '|') FROM (SELECT concat_ws(',', module, cutoff_on, coalesce(connected_by_sub, '-'), connected_at,
			cursor, coalesce(epoch, '-'), head, coalesce(last_ok_at, '-'), coalesce(last_error, '-'), failures, coalesce(failing_since, '-'),
			coalesce(notified_at, '-'), coalesce(reset_at, '-')) AS r FROM ledger_sources ORDER BY module)`
		inboxRows = `SELECT group_concat(r, '|') FROM (SELECT concat_ws(',', n, source, id, rev, state, payload_sha256, retain_until) AS r
			FROM ledger_inbox ORDER BY n)`
	)
	drop()
	ff := fixture{s: before}
	wantSources, wantInbox := ff.str(t, sourceRows), ff.str(t, inboxRows)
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
	if n := f.count(t, `SELECT count(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Fatalf("%d foreign key violations", n)
	}
	if n := f.count(t, `SELECT count(*) FROM pragma_foreign_key_list('ledger_inbox') WHERE "table" = 'ledger_sources'`); n != 1 {
		t.Fatalf("%d foreign keys of ledger_inbox to ledger_sources", n)
	}
	for _, want := range []string{"ledger_sources_connected_by_sub", "ledger_sources_fixed"} {
		if n := f.count(t, `SELECT count(*) FROM sqlite_schema WHERE name = ? AND tbl_name = 'ledger_sources'`, want); n != 1 {
			t.Errorf("%s missing", want)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM sqlite_temp_schema`); n != 0 {
		t.Errorf("%d temporary objects left", n)
	}

	// The checks of 0019 still hold, and storage is taken.
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"unknown code", `UPDATE ledger_sources SET last_error = 'weird' WHERE module = 'spenden'`, false},
		{"error without failure", `UPDATE ledger_sources SET failures = 0, failing_since = NULL WHERE module = 'spenden'`, false},
		{"module changed", `UPDATE ledger_sources SET module = 'anders' WHERE module = 'spenden'`, false},
		{"proposal of an unknown source", `INSERT INTO ledger_inbox (source, id, rev, kind, date, direction, amount_cents, account_hint, text, count,
			payload_sha256, state, fetched_at, retain_until) VALUES ('fremd', '` + uuidN(9) + `', 1, 'x', '2026-03-02', 'IN', 1, 'BANK', 't', 1, '` +
			strings.Repeat("a", 64) + `', 'NEW', 'x', '2099-12-31')`, false},
		{"source with proposals deleted", `DELETE FROM ledger_sources WHERE module = 'beitraege'`, false},
		{"storage", `UPDATE ledger_sources SET last_error = 'storage' WHERE module = 'spenden'`, true},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	got, err := s.InboxSourceFailed(ctx, "beitraege", SourceStorage)
	if err != nil || got.Failures != 1 || got.LastError == nil || *got.LastError != SourceStorage || got.Cursor != 2 {
		t.Fatalf("%+v %v", got, err)
	}
}
