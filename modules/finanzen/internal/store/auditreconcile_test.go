package store

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// reconcileSources are a source that matched with one entry open and
// one that ran out of time (its groups go).
func reconcileSources() []RecordedSource {
	return []RecordedSource{
		{Module: "beitraege", Name: &SourceName{De: "Beiträge", En: "Fees"}, CutoffOn: "2025-01-01", State: ReconcileComplete,
			Groups: &ReconcileGroups{Booked: CashGroup{Count: 2, InCents: 3_000}, Open: CashGroup{Count: 1, InCents: 500}}},
		{Module: "spenden", CutoffOn: "2025-03-01", State: "timeout", Groups: &ReconcileGroups{Booked: CashGroup{Count: 9}}},
	}
}

func reconcileInput(checkedAt string) ReconciliationInput {
	return ReconciliationInput{CheckedAt: checkedAt, Sources: reconcileSources()}
}

// TestReconciliationVerdictDisconnected: the one rule of the verdict for
// the page, the recorded state and the report: a disconnected source is
// not complete, so the verdict is never ok while one is disconnected,
// and a deviation still wins (F8-ii-d, decision of 2026-12-02).
func TestReconciliationVerdictDisconnected(t *testing.T) {
	clean := RecordedSource{Module: "beitraege", CutoffOn: "2025-01-01", State: ReconcileComplete, Groups: &ReconcileGroups{Booked: CashGroup{Count: 1}}}
	gone := RecordedSource{Module: "beitraege", CutoffOn: "2025-01-01", State: ReconcileComplete, Groups: &ReconcileGroups{Gone: CashGroup{Count: 1}}}
	open := RecordedSource{Module: "beitraege", CutoffOn: "2025-01-01", State: ReconcileComplete, Groups: &ReconcileGroups{Open: CashGroup{Count: 1}}}
	disc := RecordedSource{Module: "spenden", CutoffOn: "2025-01-01", State: ReconcileDisconnected}
	for _, tc := range []struct {
		name    string
		sources []RecordedSource
		want    string
	}{
		{"clean", []RecordedSource{clean}, VerdictOK},
		{"clean and disconnected", []RecordedSource{clean, disc}, VerdictIncomplete},
		{"only disconnected", []RecordedSource{disc}, VerdictIncomplete},
		{"pending and disconnected", []RecordedSource{open, disc}, VerdictIncomplete},
		{"deviation and disconnected", []RecordedSource{gone, disc}, VerdictDeviations},
	} {
		if got := ReconciliationVerdict(tc.sources); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
	if !KnownReconcileState(ReconcileDisconnected) {
		t.Error("disconnected is no state of a recorded source")
	}
}

// TestRecordReconciliationDisconnected: a state with a source
// disconnected in the inbox can be recorded; the source keeps its state
// only, and the verdict is incomplete (F8-ii-d).
func TestRecordReconciliationDisconnected(t *testing.T) {
	f := newAuditFixture(t)
	ctx := context.Background()
	in := reconcileInput("2026-01-02T10:00:00Z")
	in.Sources = append(in.Sources[:1], RecordedSource{Module: "imkerei", CutoffOn: "2025-01-01", State: ReconcileDisconnected})
	got, err := f.s.RecordReconciliation(ctx, 2025, in, "sub-pruefer")
	if err != nil || got.Verdict != VerdictIncomplete || len(got.Sources) != 2 || got.Sources[1].State != ReconcileDisconnected || got.Sources[1].Groups != nil {
		t.Fatalf("%+v %v", got, err)
	}
	read, err := f.s.RecordedReconciliation(ctx, 2025)
	if err != nil || read == nil || read.Sources[1].State != ReconcileDisconnected || read.Verdict != VerdictIncomplete {
		t.Fatalf("%+v %v", read, err)
	}
}

// TestRecordReconciliation: recorded on a closed year without draft,
// replaced by a second one; the refusals of CreateAuditDraft; frozen by
// an open draft and by the note, also against SQL (AK 1, 3, 4).
func TestRecordReconciliation(t *testing.T) {
	f := newAuditFixture(t)
	ctx := context.Background()
	in := reconcileInput("2026-01-02T10:00:00Z")
	with := func(change func(*ReconciliationInput)) ReconciliationInput {
		c := ReconciliationInput{CheckedAt: in.CheckedAt, Sources: reconcileSources()}
		change(&c)
		return c
	}
	for _, tc := range []struct {
		name string
		year int
		in   ReconciliationInput
		sub  string
		want error
	}{
		{"open year", 2026, in, "sub-pruefer", ErrYearOpen},
		{"no fiscal year", 2030, in, "sub-pruefer", ErrYearNotFound},
		{"bookkeeper", 2025, in, "sub-kasse", ErrAuditorIsBookkeeper},
		{"closed it", 2025, in, "sub-close", ErrAuditorIsBookkeeper},
		{"time not RFC 3339", 2025, with(func(c *ReconciliationInput) { c.CheckedAt = "2.1.2026" }), "sub-pruefer", ErrInvalid},
		{"unknown state", 2025, with(func(c *ReconciliationInput) { c.Sources[0].State = "fine" }), "sub-pruefer", ErrInvalid},
		{"complete without groups", 2025, with(func(c *ReconciliationInput) { c.Sources[0].Groups = nil }), "sub-pruefer", ErrInvalid},
		{"no module", 2025, with(func(c *ReconciliationInput) { c.Sources[0].Module = "" }), "sub-pruefer", ErrInvalid},
		{"cutoff not a day", 2025, with(func(c *ReconciliationInput) { c.Sources[0].CutoffOn = "x" }), "sub-pruefer", ErrInvalid},
		{"too many sources", 2025, with(func(c *ReconciliationInput) {
			c.Sources = slices.Repeat(c.Sources[:1], MaxRecordedSources+1)
		}), "sub-pruefer", ErrInvalid},
	} {
		if _, err := f.s.RecordReconciliation(ctx, tc.year, tc.in, tc.sub); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM audit_reconciliations`); n != 0 {
		t.Fatalf("%d rows", n)
	}
	if got, err := f.s.RecordedReconciliation(ctx, 2025); err != nil || got != nil {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := f.s.RecordedReconciliation(ctx, 2030); !errors.Is(err, ErrYearNotFound) {
		t.Fatal(err)
	}

	got, err := f.s.RecordReconciliation(ctx, 2025, in, "sub-pruefer")
	if err != nil {
		t.Fatal(err)
	}
	p := f.page(t)
	// A source that timed out keeps no groups: incomplete, never ok.
	if got.Verdict != VerdictIncomplete || got.ClosingID != p.Closing.ID || got.CheckedAt != in.CheckedAt || got.Sources[1].Groups != nil ||
		got.Sources[0].Groups.Open.Count != 1 || got.RecordedAt != formatTime(f.clock.now) {
		t.Fatalf("%+v", got)
	}
	read, err := f.s.RecordedReconciliation(ctx, 2025)
	if err != nil || read == nil {
		t.Fatalf("%+v %v", read, err)
	}
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(read)
	if string(a) != string(b) {
		t.Fatalf("recorded %s, read %s", a, b)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'AUDIT_RECONCILIATION' AND detail = 'RECORDED' AND object_id = '2025' AND sub = 'sub-pruefer'`); n != 1 {
		t.Fatal(n)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_reconciliations WHERE retain_until = '2035-12-31'`); n != 1 {
		t.Fatal("retain_until")
	}

	// Recording again replaces the row.
	f.clock.set(f.clock.now.Add(time.Minute))
	again := with(func(c *ReconciliationInput) {
		c.CheckedAt = "2026-01-02T10:01:00Z"
		c.Sources = c.Sources[:1]
		c.Sources[0].Groups = &ReconcileGroups{Booked: CashGroup{Count: 3, InCents: 3_500}}
	})
	got, err = f.s.RecordReconciliation(ctx, 2025, again, "sub-pruefer-2")
	if err != nil || got.Verdict != VerdictOK {
		t.Fatalf("%+v %v", got, err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_reconciliations WHERE checked_at = '2026-01-02T10:01:00Z' AND verdict = 'ok'`); n != 1 ||
		f.count(t, `SELECT count(*) FROM audit_reconciliations`) != 1 {
		t.Fatal("not replaced")
	}

	// The draft freezes it, in Go and in the database.
	d := f.draft(t)
	if _, err := f.s.RecordReconciliation(ctx, 2025, in, "sub-pruefer"); !errors.Is(err, ErrDraftOpen) {
		t.Fatal(err)
	}
	frozen := func(when string) {
		t.Helper()
		for _, q := range []string{
			`UPDATE audit_reconciliations SET verdict = 'ok'`,
			`DELETE FROM audit_reconciliations`,
			`INSERT OR REPLACE INTO audit_reconciliations (year, closing_id, checked_at, recorded_at, verdict, sources, retain_until)
				VALUES (2025, '` + p.Closing.ID + `', '2026-01-02T10:00:00Z', 'x', 'ok', '[]', '2035-12-31')`,
		} {
			if _, err := f.s.db.Exec(q); err == nil {
				t.Errorf("%s: %s went through", when, q)
			}
		}
	}
	frozen("open draft")
	if _, err := f.s.DiscardAuditDraft(ctx, d.ID, "sub-pruefer"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.RecordReconciliation(ctx, 2025, in, "sub-pruefer"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.db.Exec(`DELETE FROM audit_reconciliations`); err == nil {
		t.Fatal("deleted before retain_until")
	}
	d = f.draft(t)
	for _, sub := range []string{"sub-pruefer", "sub-pruefer-2"} {
		if _, _, err := f.s.SignAuditDraft(ctx, d.ID, "Erika Muster", nil, sub); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.s.RecordReconciliation(ctx, 2025, in, "sub-pruefer"); !errors.Is(err, ErrAudited) {
		t.Fatal(err)
	}
	frozen("audit note")
}

// TestRecordReconciliationRestore: a restore waits for its confirmation.
func TestRecordReconciliationRestore(t *testing.T) {
	f := newAuditFixture(t)
	if err := os.WriteFile(f.marker, []byte("2026-01-02T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.RecordReconciliation(context.Background(), 2025, reconcileInput("2026-01-02T10:00:00Z"), "sub-pruefer"); !errors.Is(err, ErrRestoreUnconfirmed) {
		t.Fatal(err)
	}
}

// TestRecordedKeys: the stored JSON holds module, name, cutoff, state and
// groups only; no lists of entries, no kinds, no sub (AK 4).
func TestRecordedKeys(t *testing.T) {
	f := newAuditFixture(t)
	if _, err := f.s.RecordReconciliation(context.Background(), 2025, reconcileInput("2026-01-02T10:00:00Z"), "sub-pruefer"); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := f.s.db.QueryRow(`SELECT sources FROM audit_reconciliations`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var sources []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &sources); err != nil {
		t.Fatal(err)
	}
	for _, s := range sources {
		keys := make([]string, 0, len(s))
		for k := range s {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, []string{"cutoff_on", "groups", "module", "name", "state"}) {
			t.Errorf("keys %v", keys)
		}
	}
	for _, bad := range []string{"gone_items", "missing_items", "kinds", "sub", "pruefer"} {
		if strings.Contains(raw, bad) {
			t.Errorf("stored %q: %s", bad, raw)
		}
	}
	var cols []string
	rows, err := f.s.db.Query(`SELECT name FROM pragma_table_info('audit_reconciliations')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		cols = append(cols, c)
	}
	if slices.ContainsFunc(cols, func(c string) bool { return strings.Contains(c, "sub") }) {
		t.Errorf("columns %v", cols)
	}
}

// TestReportReconciliation: the report of a draft has the state recorded
// before it; one recorded later, after a discard, is not in the report
// of the discarded draft, and the signed note keeps its own (AK 5).
func TestReportReconciliation(t *testing.T) {
	f := newAuditFixture(t)
	ctx := context.Background()
	in := reconcileInput("2026-01-02T10:00:00Z")
	if _, err := f.s.RecordReconciliation(ctx, 2025, in, "sub-pruefer"); err != nil {
		t.Fatal(err)
	}
	f.clock.set(f.clock.now.Add(time.Minute))
	first := f.draft(t)
	rep, err := f.s.AuditDraftReport(ctx, first.ID)
	if err != nil || rep.Reconciliation == nil || rep.Reconciliation.CheckedAt != in.CheckedAt {
		t.Fatalf("%+v %v", rep.Reconciliation, err)
	}
	if _, err := f.s.DiscardAuditDraft(ctx, first.ID, "sub-pruefer"); err != nil {
		t.Fatal(err)
	}
	f.clock.set(f.clock.now.Add(time.Minute))
	if _, err := f.s.RecordReconciliation(ctx, 2025, reconcileInput("2026-01-02T10:02:00Z"), "sub-pruefer"); err != nil {
		t.Fatal(err)
	}
	if rep, err := f.s.AuditDraftReport(ctx, first.ID); err != nil || rep.Reconciliation != nil {
		t.Fatalf("later state in the discarded draft: %+v %v", rep.Reconciliation, err)
	}
	f.clock.set(f.clock.now.Add(time.Minute))
	second := f.draft(t)
	for _, sub := range []string{"sub-pruefer", "sub-pruefer-2"} {
		if _, _, err := f.s.SignAuditDraft(ctx, second.ID, "Erika Muster", nil, sub); err != nil {
			t.Fatal(err)
		}
	}
	note, err := f.s.YearAuditReport(ctx, 2025)
	if err != nil || note.Reconciliation == nil || note.Reconciliation.CheckedAt != "2026-01-02T10:02:00Z" {
		t.Fatalf("%+v %v", note.Reconciliation, err)
	}
	// Another closing: the state is not that of the draft.
	other := NewUUID()
	f.exec(t, `DROP TRIGGER year_closings_no`, `DROP TRIGGER audit_reconciliations_update`,
		`INSERT INTO year_closings (id, year, closing_no, closed_at, chain_head, entry_count, counts_sha256, count_count, balances, checklist_sha256, retain_until)
			SELECT '`+other+`', year, closing_no + 1, closed_at, chain_head, entry_count, counts_sha256, count_count, balances, checklist_sha256, retain_until FROM year_closings LIMIT 1`,
		`UPDATE audit_reconciliations SET closing_id = '`+other+`'`)
	if note, err := f.s.YearAuditReport(ctx, 2025); err != nil || note.Reconciliation != nil {
		t.Fatalf("state of another closing: %+v %v", note.Reconciliation, err)
	}
}

// TestMigrateToReconciliations: a database at 0027 with a closed year
// takes the migration (found by its name) and then a recorded state (AK 1).
func TestMigrateToReconciliations(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "finanzen.db")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	names, _ := fs.Glob(migrationFiles, "migrations/*.sql")
	mine := 0
	for _, name := range names {
		// Only the migrations before it, by name; later ones come with open.
		if strings.HasSuffix(name, "_audit_reconciliations.sql") {
			mine++
			break
		}
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: body}
	}
	if mine != 1 || len(old) != 27 {
		t.Fatalf("%d migrations before, %d of the reconciliation", len(old), mine)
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
		`INSERT INTO year_closings (id, year, closing_no, closed_at, chain_head, entry_count, counts_sha256, count_count, balances, checklist_sha256, retain_until)
			VALUES ('` + closing + `', 2025, 1, '2026-01-02T10:00:00.000000Z', '` + hash + `', 0, '` + hash + `', 0, '[]', '` + hash + `', '2035-12-31')`,
		`UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2025`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()
	s := open(t, path, Options{Now: func() time.Time { return today }})
	f := fixture{s: s}
	if n := f.count(t, `SELECT max(version) FROM schema_migrations`); n != latestVersion(t) {
		t.Fatalf("version %d", n)
	}
	row := func(year int, verdict string) string {
		return `INSERT INTO audit_reconciliations (year, closing_id, checked_at, recorded_at, verdict, sources, retain_until)
			VALUES (` + map[int]string{2025: "2025", 2026: "2026"}[year] + `, '` + closing + `', '2026-01-02T10:00:00Z', 'x', '` + verdict + `', '[]', '2035-12-31')`
	}
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"open year", row(2026, "ok"), false},
		{"unknown verdict", row(2025, "fine"), false},
		{"sources not an array", strings.Replace(row(2025, "ok"), "'[]'", `'{}'`, 1), false},
		{"recorded", row(2025, "no_sources"), true},
		{"second row of the year", row(2025, "ok"), false},
		{"replaced", `UPDATE audit_reconciliations SET verdict = 'ok'`, true},
		{"other year", `UPDATE audit_reconciliations SET year = 2026`, false},
		{"deleted", `DELETE FROM audit_reconciliations`, false},
	} {
		if _, err := s.db.Exec(tc.q); (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// TestPurgeReconciliations: the purge run deletes a recorded state with
// its year and before the closing it points to (AK 6).
func TestPurgeReconciliations(t *testing.T) {
	f := newAuditFixture(t)
	ctx := context.Background()
	if _, err := f.s.RecordReconciliation(ctx, 2025, reconcileInput("2026-01-02T10:00:00Z"), "sub-pruefer"); err != nil {
		t.Fatal(err)
	}
	f.exec(t, `DROP TRIGGER year_closings_immutable`, `DROP TRIGGER entries_immutable`, `DROP TRIGGER cash_counts_immutable`,
		`DROP TRIGGER number_floors_immutable`,
		`UPDATE year_closings SET retain_until = '2020-12-31'`, `UPDATE entries SET retain_until = '2020-12-31' WHERE year = 2025`,
		`UPDATE cash_counts SET retain_until = '2020-12-31'`, `UPDATE number_floors SET retain_until = '2020-12-31'`)
	// Still kept, it holds its closing.
	if _, err := f.s.PurgeRecords(ctx); err == nil {
		t.Fatal("closing deleted under its recorded reconciliation")
	}
	f.exec(t, `DROP TRIGGER audit_reconciliations_update`, `UPDATE audit_reconciliations SET retain_until = '2020-12-31'`)
	res, err := f.s.PurgeRecords(ctx)
	if err != nil || res.AuditReconciliations != 1 || res.Closings != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_reconciliations`); n != 0 {
		t.Fatal(n)
	}
}
