package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// closeYear closes year as sub with every bank balance as the book has
// it.
func (f closingFixture) closeYear(t *testing.T, year int, sub string) YearClosing {
	t.Helper()
	cl := f.checklist(t, year)
	var bank []BankStatement
	for _, b := range cl.Bank {
		bank = append(bank, BankStatement{AccountID: b.AccountID, StatementCents: b.ClosingCents})
	}
	ctx := context.Background()
	in := CloseInput{ChecklistSHA256: cl.ChecklistSHA256, Bank: bank}
	c, err := f.s.CloseYear(ctx, year, in, sub)
	if errors.Is(err, ErrFourEyes) {
		// With four eyes on, sub requests and sub-zweite confirms.
		var a Approval
		if a, err = f.s.RequestClose(ctx, year, in, sub); err == nil {
			_, err = f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-zweite")
		}
		if err == nil {
			closings := f.checklist(t, year).Closings
			c = closings[len(closings)-1]
		}
	}
	if err != nil {
		t.Fatalf("%v %+v", err, cl.Checks)
	}
	return c
}

func (f fixture) str(t *testing.T, q string, args ...any) string {
	t.Helper()
	var v sql.NullString
	if err := f.s.db.QueryRow(q, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return v.String
}

// TestMigrateToReopenings: a database at 0009 with data migrates to
// 0010; the triggers and checks hold a request to one change of state,
// the second person and the year closed without a confirmed request on
// its last closing (AK 1).
func TestMigrateToReopenings(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "finanzen.db")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	names, _ := fs.Glob(migrationFiles, "migrations/000[1-9]_*.sql")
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
	first, last := NewUUID(), NewUUID()
	closing := func(id, at string) string {
		return `INSERT INTO year_closings (id, year, closed_at, chain_head, entry_count, counts_sha256, count_count, balances, checklist_sha256, retain_until)
			VALUES ('` + id + `', 2025, '` + at + `', '` + hash + `', 0, '` + hash + `', 0, '[]', '` + hash + `', '2035-12-31')`
	}
	for _, q := range []string{
		`INSERT INTO settings (id, created_at) VALUES (1, '2025-01-01T00:00:00.000000Z')`,
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2025, 'OPEN', '2025-01-01T00:00:00.000000Z')`,
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2026, 'OPEN', '2026-01-01T00:00:00.000000Z')`,
		closing(first, "2026-01-02T10:00:00.000000Z"), closing(last, "2026-01-09T10:00:00.000000Z"),
		`UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2025`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()

	s := open(t, path, Options{Now: func() time.Time { return today }})
	f := fixture{s: s}
	if n := f.count(t, `SELECT max(version) FROM schema_migrations`); n != latestVersion(t) || n < 10 {
		t.Fatalf("version %d", n)
	}
	if got := f.str(t, `SELECT group_concat(id || ':' || closing_no, ',') FROM (SELECT id, closing_no FROM year_closings ORDER BY closing_no)`); got != first+":1,"+last+":2" {
		t.Fatalf("numbered %s", got)
	}
	r1, r2 := NewUUID(), NewUUID()
	request := func(id, closingID, state string) string {
		return `INSERT INTO year_reopenings (id, year, closing_id, reason, requested_by_sub, requested_at, expires_at, state, retain_until)
			VALUES ('` + id + `', 2025, '` + closingID + `', 'Beleg fehlt', 'sub-a', 'x', 'y', '` + state + `', '2035-12-31')`
	}
	reopen := `UPDATE fiscal_years SET state = 'OPEN' WHERE year = 2025`
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"closed to open without request", reopen, false},
		{"request confirmed at once", request(r2, last, "CONFIRMED"), false},
		{"request on a closing of another year", strings.Replace(request(r2, last, "PENDING"), "2025,", "2026,", 1), false},
		{"request", request(r1, last, "PENDING"), true},
		{"second pending request", request(r2, last, "PENDING"), false},
		{"closed to open with a pending request", reopen, false},
		{"reason", `UPDATE year_reopenings SET reason = 'anders'`, false},
		{"year", `UPDATE year_reopenings SET year = 2026`, false},
		{"closing", `UPDATE year_reopenings SET closing_id = '` + first + `'`, false},
		{"empty reason", strings.Replace(request(r2, last, "PENDING"), "'Beleg fehlt'", "''", 1), false},
		{"state without decided_at", `UPDATE year_reopenings SET state = 'DECLINED'`, false},
		{"confirmed by the same sub", `UPDATE year_reopenings SET state = 'CONFIRMED', decided_by_sub = 'sub-a', decided_at = 'z'`, false},
		{"confirmed without sub", `UPDATE year_reopenings SET state = 'CONFIRMED', decided_at = 'z'`, false},
		{"decided_by_sub while pending", `UPDATE year_reopenings SET decided_by_sub = 'sub-b'`, false},
		{"confirmed", `UPDATE year_reopenings SET state = 'CONFIRMED', decided_by_sub = 'sub-b', decided_at = 'z'`, true},
		{"decided again", `UPDATE year_reopenings SET state = 'DECLINED', decided_at = 'w'`, false},
		{"decided_at again", `UPDATE year_reopenings SET decided_at = 'w'`, false},
		{"retain_until after the decision", `UPDATE year_reopenings SET retain_until = '2020-01-01'`, false},
		{"other sub", `UPDATE year_reopenings SET decided_by_sub = 'sub-c'`, false},
		{"delete", `DELETE FROM year_reopenings`, false},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	// Each in a transaction rolled back: an audit note or a closed year +
	// 1 keeps the year closed despite the confirmed request.
	for name, qs := range map[string][]string{
		"audited": {
			`INSERT INTO audit_drafts (id, year, closing_id, created_at, audited_on, result, discharge, auditors_expected, snapshot, snapshot_sha256,
				sample, state, retain_until) VALUES ('` + r2 + `', 2025, '` + last + `', 'x', '2026-01-10', 'CLEAN', 'YES', 1, '{}', '` + hash + `', '[]', 'OPEN', '2035-12-31')`,
			`INSERT INTO audits (id, year, audit_draft_id, audited_on, auditors, result, discharge, snapshot_sha256, chain_head, closing_id, created_at, retain_until)
				VALUES ('` + NewUUID() + `', 2025, '` + r2 + `', '2026-01-10', '[]', 'CLEAN', 'YES', '` + hash + `', '` + hash + `', '` + last + `', 'x', '2035-12-31')`,
		},
		"next year closed": {`UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2026`},
		// Made after the confirmation with the clock set back: still the
		// last closing.
		"other closing": {strings.Replace(strings.Replace(closing(NewUUID(), "2026-01-01T10:00:00.000000Z"),
			"retain_until)", "retain_until, closing_no)", 1), "'2035-12-31')", "'2035-12-31', 3)", 1)},
	} {
		tx, err := s.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range qs {
			if _, err := tx.Exec(q); err != nil {
				t.Fatalf("%s: %s: %v", name, q, err)
			}
		}
		if _, err := tx.Exec(reopen); err == nil {
			t.Errorf("%s: reopened", name)
		}
		_ = tx.Rollback()
	}
	if _, err := s.db.Exec(reopen); err != nil {
		t.Fatalf("confirmed on the last closing: %v", err)
	}
	if _, err := s.db.Exec(`UPDATE year_reopenings SET requested_by_sub = NULL, decided_by_sub = NULL`); err != nil {
		t.Fatalf("clearing the subs: %v", err)
	}
}

// TestReopenClockBack: closing again with the clock set back before the
// first closing still makes the new closing the last one; the old
// confirmed request reopens nothing, neither in Go nor by direct SQL.
func TestReopenClockBack(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	f.clock.set(noon("2026-01-05"))
	closed := f.closeYear(t, 2025, "sub-close")
	r, err := f.s.RequestReopen(ctx, 2025, "Beleg fehlt", closed.ID, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ConfirmReopen(ctx, r.ID, "sub-vorstand"); err != nil {
		t.Fatal(err)
	}
	f.clock.set(noon("2026-01-02"))
	second := f.closeYear(t, 2025, "sub-close")
	if second.ClosedAt >= closed.ClosedAt {
		t.Fatalf("clock not back: %s, %s", second.ClosedAt, closed.ClosedAt)
	}
	cl := f.checklist(t, 2025)
	if n := len(cl.Closings); n != 2 || cl.Closings[1].ID != second.ID {
		t.Fatalf("%+v", cl.Closings)
	}
	if _, err := f.s.RequestReopen(ctx, 2025, "Fehler", closed.ID, "sub-close"); !errors.Is(err, ErrClosingChanged) {
		t.Fatalf("old closing: %v", err)
	}
	if _, err := f.s.db.Exec(`UPDATE fiscal_years SET state = 'OPEN' WHERE year = 2025`); err == nil {
		t.Fatal("reopened by the old confirmed request")
	}
	if _, err := f.s.RequestReopen(ctx, 2025, "Fehler", second.ID, "sub-close"); err != nil {
		t.Fatal(err)
	}
}

// TestReopenFlow: a request on the closed year, its refusals, the
// confirmation by another account and what stays; booking in the year
// again and closing it a second time (AK 2, 3, 4, 7).
func TestReopenFlow(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	closed := f.closeYear(t, 2025, "sub-close")
	for _, tc := range []struct {
		name            string
		year            int
		reason, closing string
		want            error
	}{
		{"open year", 2026, "Fehler", closed.ID, ErrYearOpen},
		{"no year", 2030, "Fehler", closed.ID, ErrYearNotFound},
		{"empty reason", 2025, "  ", closed.ID, ErrInvalid},
		{"reason too long", 2025, strings.Repeat("ä", MaxReopenReason+1), closed.ID, ErrInvalid},
		{"control character", 2025, "Fehler\x00", closed.ID, ErrInvalid},
		{"other closing", 2025, "Fehler", NewUUID(), ErrClosingChanged},
	} {
		if _, err := f.s.RequestReopen(ctx, tc.year, tc.reason, tc.closing, "sub-close"); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM year_reopenings`); n != 0 {
		t.Fatalf("%d requests", n)
	}
	r, err := f.s.RequestReopen(ctx, 2025, " "+strings.Repeat("ä", MaxReopenReason)+" ", closed.ID, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	requested, _ := time.Parse(timeLayout, r.RequestedAt)
	expires, _ := time.Parse(timeLayout, r.ExpiresAt)
	if r.State != ReopenPending || !expires.Equal(requested.AddDate(0, 0, 7)) || r.Reason != strings.Repeat("ä", MaxReopenReason) || !r.Mine {
		t.Fatalf("%+v", r)
	}
	if _, err := f.s.RequestReopen(ctx, 2025, "noch einmal", closed.ID, "sub-other"); !errors.Is(err, ErrReopeningPending) {
		t.Fatal(err)
	}
	cl := f.checklist(t, 2025)
	if len(cl.Reopenings) != 1 || cl.Reopenings[0].ID != r.ID || cl.ReopenBlocked == nil || *cl.ReopenBlocked != BlockedPending {
		t.Fatalf("%+v %v", cl.Reopenings, cl.ReopenBlocked)
	}
	if _, err := f.s.ConfirmReopen(ctx, r.ID, "sub-close"); !errors.Is(err, ErrSamePerson) {
		t.Fatal(err)
	}
	if _, err := f.s.ConfirmReopen(ctx, NewUUID(), "sub-vorstand"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if st := f.str(t, `SELECT state FROM fiscal_years WHERE year = 2025`); st != YearClosed {
		t.Fatal(st)
	}
	closingsBefore := f.str(t, `SELECT group_concat(id || closed_at || chain_head || balances || retain_until) FROM year_closings`)
	openingsBefore := f.str(t, `SELECT group_concat(account_id || amount_cents || source || set_at) FROM opening_balances WHERE year = 2026`)
	got, err := f.s.ConfirmReopen(ctx, r.ID, "sub-vorstand")
	if err != nil {
		t.Fatal(err)
	}
	if got.State != ReopenConfirmed || got.DecidedAt == nil || got.Mine {
		t.Fatalf("%+v", got)
	}
	if st := f.str(t, `SELECT state FROM fiscal_years WHERE year = 2025`); st != YearOpen {
		t.Fatal(st)
	}
	if after := f.str(t, `SELECT group_concat(id || closed_at || chain_head || balances || retain_until) FROM year_closings`); after != closingsBefore {
		t.Fatal("closing changed")
	}
	if after := f.str(t, `SELECT group_concat(account_id || amount_cents || source || set_at) FROM opening_balances WHERE year = 2026`); after != openingsBefore {
		t.Fatal("carried openings changed")
	}
	if _, err := f.s.SetOpening(ctx, f.cash, 2026, 1, "sub-setup"); !errors.Is(err, ErrOpeningCarried) {
		t.Fatalf("carried opening: %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'YEAR_REOPENED' AND object_id = '2025' AND detail = 'OPEN' AND sub = 'sub-vorstand'`); n != 1 {
		t.Fatalf("%d YEAR_REOPENED", n)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'REOPEN_REQUEST' AND object_id = ? AND detail = 'REQUESTED'`, r.ID); n != 1 {
		t.Fatalf("%d REQUESTED", n)
	}
	for _, fn := range []func(context.Context, string, string) (Reopening, error){f.s.ConfirmReopen, f.s.CancelReopen} {
		if _, err := fn(ctx, r.ID, "sub-dritter"); !errors.Is(err, ErrReopeningClosed) {
			t.Fatal(err)
		}
	}
	if cl := f.checklist(t, 2025); cl.ReopenBlocked == nil || *cl.ReopenBlocked != BlockedYearOpen || cl.Reopenings[0].State != ReopenConfirmed {
		t.Fatalf("%+v", cl.ReopenBlocked)
	}

	// The year takes entries again; closing it again writes a second
	// closing and carries only what changed.
	f.book(t, f.income(f.bank, "2025-12-30", 1_000))
	carried := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'OPENING_SET' AND detail = 'CARRIED'`)
	f.clock.set(noon("2026-01-03"))
	second := f.closeYear(t, 2025, "sub-close")
	if n := f.count(t, `SELECT count(*) FROM year_closings WHERE year = 2025`); n != 2 || second.ID == closed.ID {
		t.Fatalf("%d closings", n)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'OPENING_SET' AND detail = 'CARRIED'`); n != carried+1 {
		t.Fatalf("OPENING_SET CARRIED %d, want %d", n, carried+1)
	}
	if n := f.count(t, `SELECT amount_cents FROM opening_balances WHERE account_id = ? AND year = 2026`, f.bank); n != 31_000 {
		t.Fatalf("carried %d", n)
	}
	// The confirmed request was on the first closing: a new one is needed.
	if _, err := f.s.RequestReopen(ctx, 2025, "Fehler", closed.ID, "sub-close"); !errors.Is(err, ErrClosingChanged) {
		t.Fatal(err)
	}
	if _, err := f.s.RequestReopen(ctx, 2025, "Fehler", second.ID, "sub-close"); err != nil {
		t.Fatal(err)
	}
}

// TestReopenCarryConflict: after reopening, a cash box counted in the
// next year with another closing balance blocks closing again (R4-m,
// AK 7).
func TestReopenCarryConflict(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	closed := f.closeYear(t, 2025, "sub-close")
	r, err := f.s.RequestReopen(ctx, 2025, "Ausgabe fehlt", closed.ID, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ConfirmReopen(ctx, r.ID, "sub-vorstand"); err != nil {
		t.Fatal(err)
	}
	f.book(t, f.expense(f.cash, "2025-12-31", 500))
	f.countCash(t, f.cash, "2025-12-31", 3_500)
	f.countCash(t, f.cash, "2026-01-02", 4_000)
	cl := f.checklist(t, 2025)
	_, err = f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: cl.ChecklistSHA256, Bank: []BankStatement{{AccountID: f.bank, StatementCents: 30_000}}}, "sub-close")
	var failed *ChecklistFailedError
	if !errors.As(err, &failed) || !slices.Equal(failed.Keys, []string{CheckCarryPossible}) {
		t.Fatalf("%v", err)
	}
}

// TestReopenExpiry: a request expires after 7 days, also when a call
// finds it; the expiry stays and a new request is possible; the daily
// call changes nothing the second time (AK 4, 8).
func TestReopenExpiry(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	closed := f.closeYear(t, 2025, "sub-close")
	r, err := f.s.RequestReopen(ctx, 2025, "Fehler", closed.ID, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	f.clock.set(noon("2026-01-09").Add(-time.Minute))
	if n, err := f.s.ExpireReopenings(ctx); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
	f.clock.set(noon("2026-01-09"))
	if _, err := f.s.ConfirmReopen(ctx, r.ID, "sub-vorstand"); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
	if st := f.str(t, `SELECT state FROM year_reopenings WHERE id = ?`, r.ID); st != ReopenExpired {
		t.Fatal(st)
	}
	if st := f.str(t, `SELECT state FROM fiscal_years WHERE year = 2025`); st != YearClosed {
		t.Fatal(st)
	}
	if _, err := f.s.CancelReopen(ctx, r.ID, "sub-close"); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'REOPEN_REQUEST' AND detail = 'EXPIRED' AND sub IS NULL`); n != 1 {
		t.Fatalf("%d EXPIRED", n)
	}
	r2, err := f.s.RequestReopen(ctx, 2025, "Fehler", closed.ID, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	f.clock.set(noon("2026-01-20"))
	// The checklist lets the due request expire before it answers.
	if cl := f.checklist(t, 2025); cl.ReopenBlocked != nil || cl.Reopenings[len(cl.Reopenings)-1].State != ReopenExpired {
		t.Fatalf("%+v %v", cl.Reopenings, cl.ReopenBlocked)
	}
	for run := range 2 {
		if n, err := f.s.ExpireReopenings(ctx); err != nil || n != 0 {
			t.Fatalf("run %d: %d %v", run, n, err)
		}
	}
	if st := f.str(t, `SELECT state FROM year_reopenings WHERE id = ?`, r2.ID); st != ReopenExpired {
		t.Fatal(st)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'REOPEN_REQUEST' AND detail = 'EXPIRED'`); n != 2 {
		t.Fatalf("%d EXPIRED", n)
	}
}

// TestReopenCancel: the requesting account withdraws, another declines;
// the year stays closed and the request closed (AK 4, 6).
func TestReopenCancel(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	closed := f.closeYear(t, 2025, "sub-close")
	for _, tc := range []struct {
		sub, state, detail string
	}{
		{"sub-close", ReopenWithdrawn, DetailWithdrawn},
		{"sub-vorstand", ReopenDeclined, DetailDeclined},
	} {
		r, err := f.s.RequestReopen(ctx, 2025, "Fehler", closed.ID, "sub-close")
		if err != nil {
			t.Fatal(err)
		}
		got, err := f.s.CancelReopen(ctx, r.ID, tc.sub)
		if err != nil || got.State != tc.state || got.DecidedAt == nil {
			t.Fatalf("%+v %v", got, err)
		}
		if _, err := f.s.ConfirmReopen(ctx, r.ID, "sub-vorstand"); !errors.Is(err, ErrReopeningClosed) {
			t.Fatal(err)
		}
		if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'REOPEN_REQUEST' AND object_id = ? AND detail = ? AND sub = ?`, r.ID, tc.detail, tc.sub); n != 1 {
			t.Fatalf("%s: %d rows", tc.state, n)
		}
		retain := f.str(t, `SELECT retain_until FROM year_reopenings WHERE id = ?`, r.ID)
		if retain != "2027-01-02" {
			t.Fatalf("retain_until %s", retain)
		}
	}
	if st := f.str(t, `SELECT state FROM fiscal_years WHERE year = 2025`); st != YearClosed {
		t.Fatal(st)
	}
}

// TestReopenNextYearClosed: with year + 1 closed only that year can be
// reopened (R4-s).
func TestReopenNextYearClosed(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	first := f.closeYear(t, 2025, "sub-close")
	f.clock.set(noon("2026-12-31"))
	f.countCash(t, f.cash, "2026-12-31", 4_000)
	f.clock.set(noon("2027-01-02"))
	second := f.closeYear(t, 2026, "sub-close")
	if _, err := f.s.RequestReopen(ctx, 2025, "Fehler", first.ID, "sub-close"); !errors.Is(err, ErrNextYearClosed) {
		t.Fatal(err)
	}
	if cl := f.checklist(t, 2025); cl.ReopenBlocked == nil || *cl.ReopenBlocked != BlockedNextYearClosed {
		t.Fatalf("%v", cl.ReopenBlocked)
	}
	r, err := f.s.RequestReopen(ctx, 2026, "Fehler", second.ID, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ReopenYear(ctx, 2025, r.ID, "sub-vorstand"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	for _, sub := range []string{"", "sub-close"} {
		if _, err := f.s.ReopenYear(ctx, 2026, r.ID, sub); !errors.Is(err, ErrSamePerson) {
			t.Fatalf("%q: %v", sub, err)
		}
	}
	if _, err := f.s.ReopenYear(ctx, 2026, r.ID, "sub-vorstand"); err != nil {
		t.Fatal(err)
	}
	if cl := f.checklist(t, 2025); cl.ReopenBlocked != nil {
		t.Fatalf("%v", *cl.ReopenBlocked)
	}
}

// TestReopenAudit: confirming discards the open audit draft, its
// signature stays and signing ends; the audit page lists the confirmed
// request with its reason; an audit note between request and
// confirmation refuses it (AK 5, 10).
func TestReopenAudit(t *testing.T) {
	ctx := context.Background()
	f := newAuditFixture(t)
	page := f.page(t)
	if body, _ := json.Marshal(page.AuditFacts); strings.Contains(string(body), `"requests"`) {
		t.Fatal("requests without a reopening")
	}
	d := f.draft(t)
	if _, _, err := f.s.SignAuditDraft(ctx, d.ID, "Erika Muster", nil, "sub-pruefer"); err != nil {
		t.Fatal(err)
	}
	last, err := lastClosing(ctx, f.s.db, 2025)
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.s.RequestReopen(ctx, 2025, "Beleg 17 fehlt", last.ID, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ConfirmReopen(ctx, r.ID, "sub-vorstand"); err != nil {
		t.Fatal(err)
	}
	got, err := f.s.AuditDraft(ctx, d.ID)
	if err != nil || got.State != AuditDraftDiscarded || len(got.Signatures) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if id := f.str(t, `SELECT discarded_draft_id FROM year_reopenings WHERE id = ?`, r.ID); id != d.ID {
		t.Fatalf("discarded %q", id)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'AUDIT_DRAFT' AND object_id = ? AND detail = 'DISCARDED'`, d.ID); n != 1 {
		t.Fatalf("%d DISCARDED", n)
	}
	if _, _, err := f.s.SignAuditDraft(ctx, d.ID, "Max Beispiel", nil, "sub-pruefer2"); !errors.Is(err, ErrDraftClosed) {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE object_id LIKE '%Beleg%' OR detail LIKE '%Beleg%'`); n != 0 {
		t.Fatal("reason in audit_log")
	}

	f.clock.set(noon("2026-01-03"))
	second := closingFixture{fixture: f.fixture, clock: f.clock}.closeYear(t, 2025, "sub-close")
	after := f.page(t)
	if after.FactsSHA256 == page.FactsSHA256 || after.Reopenings.Count != 1 || len(after.Reopenings.Requests) != 1 {
		t.Fatalf("%+v", after.Reopenings)
	}
	if req := after.Reopenings.Requests[0]; req.Reason != "Beleg 17 fehlt" || req.RequestedAt != r.RequestedAt || req.ConfirmedAt == "" {
		t.Fatalf("%+v", req)
	}

	r2, err := f.s.RequestReopen(ctx, 2025, "Noch ein Fehler", second.ID, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	in := f.input(after)
	in.AuditorsExpected, in.AuditedOn = 1, "2026-01-03"
	note, err := f.s.CreateAuditDraft(ctx, 2025, in, "sub-pruefer")
	if err != nil {
		t.Fatal(err)
	}
	if _, n, err := f.s.SignAuditDraft(ctx, note.ID, "Erika Muster", nil, "sub-pruefer"); err != nil || n == nil {
		t.Fatalf("%v %v", n, err)
	}
	if _, err := f.s.ConfirmReopen(ctx, r2.ID, "sub-vorstand"); !errors.Is(err, ErrAudited) {
		t.Fatal(err)
	}
	if _, err := f.s.RequestReopen(ctx, 2025, "Fehler", second.ID, "sub-other"); !errors.Is(err, ErrAudited) {
		t.Fatal(err)
	}
	if st := f.str(t, `SELECT state FROM fiscal_years WHERE year = 2025`); st != YearClosed {
		t.Fatal(st)
	}
	if cl := (closingFixture{fixture: f.fixture}).checklist(t, 2025); cl.ReopenBlocked == nil || *cl.ReopenBlocked != BlockedAudited {
		t.Fatalf("%v", cl.ReopenBlocked)
	}
}

// TestReopenSubjects: /vos/erase withdraws the open requests of the
// subject and clears it from those that did not take effect, a
// confirmed one keeps both subs; the export lists requests with their
// reason and decisions without; the purge run deletes a request that did
// not take effect a year after its decision, not earlier, and a
// confirmed one only with the year (AK 11).
func TestReopenSubjects(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	closed := f.closeYear(t, 2025, "sub-close")
	declined, err := f.s.RequestReopen(ctx, 2025, "Abgelehnt", closed.ID, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CancelReopen(ctx, declined.ID, "sub-vorstand"); err != nil {
		t.Fatal(err)
	}
	f.clock.set(noon("2026-01-02").Add(time.Hour))
	confirmed, err := f.s.RequestReopen(ctx, 2025, "Bestätigt", closed.ID, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ConfirmReopen(ctx, confirmed.ID, "sub-vorstand"); err != nil {
		t.Fatal(err)
	}
	f.clock.set(noon("2026-01-03"))
	second := f.closeYear(t, 2025, "sub-close")
	pending, err := f.s.RequestReopen(ctx, 2025, "Offen", second.ID, "sub-close")
	if err != nil {
		t.Fatal(err)
	}

	exp, err := f.s.ExportAccount(ctx, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	reasons := map[string]string{}
	for _, r := range exp.ReopenRequests {
		reasons[r.ID] = r.Reason
	}
	if len(exp.ReopenRequests) != 3 || reasons[declined.ID] != "Abgelehnt" || reasons[pending.ID] != "Offen" || len(exp.ReopenDecisions) != 0 {
		t.Fatalf("%+v %+v", exp.ReopenRequests, exp.ReopenDecisions)
	}
	exp, err = f.s.ExportAccount(ctx, "sub-vorstand")
	if err != nil {
		t.Fatal(err)
	}
	if len(exp.ReopenRequests) != 0 || len(exp.ReopenDecisions) != 2 || exp.ReopenDecisions[0].ID != declined.ID || exp.ReopenDecisions[0].State != ReopenDeclined {
		t.Fatalf("%+v", exp.ReopenDecisions)
	}
	if body, _ := json.Marshal(exp); strings.Contains(string(body), "Bestätigt") {
		t.Fatal("decision shows the reason of another person")
	}

	for _, sub := range []string{"sub-close", "sub-vorstand"} {
		if by, err := f.s.ReopeningsBy(ctx, sub); err != nil || !by {
			t.Fatalf("%s: %v %v", sub, by, err)
		}
		if _, _, err := f.s.EraseAccount(ctx, sub); err != nil {
			t.Fatal(err)
		}
	}
	if st := f.str(t, `SELECT state FROM year_reopenings WHERE id = ?`, pending.ID); st != ReopenWithdrawn {
		t.Fatal(st)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'REOPEN_REQUEST' AND object_id = ? AND detail = 'WITHDRAWN' AND sub IS NULL`, pending.ID); n != 1 {
		t.Fatalf("%d WITHDRAWN", n)
	}
	if n := f.count(t, `SELECT count(*) FROM year_reopenings WHERE state <> 'CONFIRMED' AND (requested_by_sub IS NOT NULL OR decided_by_sub IS NOT NULL)`); n != 0 {
		t.Fatalf("%d subs left", n)
	}
	if subs := f.str(t, `SELECT requested_by_sub || decided_by_sub FROM year_reopenings WHERE id = ?`, confirmed.ID); subs != "sub-closesub-vorstand" {
		t.Fatalf("confirmed %q", subs)
	}
	if _, _, err := f.s.EraseAccount(ctx, "sub-close"); err != nil {
		t.Fatal("erase twice:", err)
	}

	// The decline of 2026-01-02 is kept until 2027-01-02 by the clock of
	// the store; pretend it was a year earlier to see both days.
	f.exec(t, `DROP TRIGGER year_reopenings_immutable`)
	f.exec(t, fmt.Sprintf(`UPDATE year_reopenings SET retain_until = '2026-01-05' WHERE id = '%s'`, declined.ID))
	f.clock.set(noon("2026-01-05"))
	if res, err := f.s.PurgeRecords(ctx); err != nil || res.Reopenings != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	f.clock.set(noon("2026-01-06"))
	res, err := f.s.PurgeRecords(ctx)
	if err != nil || res.Reopenings != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM year_reopenings WHERE id = ?`, declined.ID); n != 0 {
		t.Fatal("declined kept")
	}
	if n := f.count(t, `SELECT count(*) FROM year_reopenings WHERE id = ?`, confirmed.ID); n != 1 {
		t.Fatal("confirmed purged")
	}
	if retain := f.str(t, `SELECT retain_until FROM year_reopenings WHERE id = ?`, confirmed.ID); retain != "2035-12-31" {
		t.Fatal(retain)
	}
}
