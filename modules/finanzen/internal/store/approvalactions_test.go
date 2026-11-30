package store

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// TestMigrateToApprovalActions: a database with open and decided
// reversals before the migration of the actions keeps every row as it
// was; the checks and triggers of 0017 still hold, the new actions are
// bound to their object (F4d-ii AK 1).
func TestMigrateToApprovalActions(t *testing.T) {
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
	var migration string
	for _, n := range names {
		if strings.HasSuffix(n, "_approvals_actions.sql") {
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
		t.Fatal("no migration *_approvals_actions.sql")
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	entry, other := NewUUID(), NewUUID()
	reverse := func(id string) string {
		return `{"action":"REVERSE","entry_id":"` + id + `","booked_on":"2026-11-25","reason":"Doppelt"}`
	}
	hash := strings.Repeat("a", 64)
	pending, confirmed := NewUUID(), NewUUID()
	for _, q := range []string{
		`INSERT INTO settings (id, created_at, four_eyes) VALUES (1, '2025-01-01T00:00:00.000000Z', 1)`,
		`INSERT INTO approvals (id, action, object_id, payload, payload_sha256, requested_by_sub, requested_at, expires_at, state, retain_until)
			VALUES ('` + pending + `', 'REVERSE', '` + entry + `', '` + reverse(entry) + `', '` + hash + `', 'sub-a', 'x', 'y', 'PENDING', '2099-12-31')`,
		`INSERT INTO approvals (id, action, object_id, payload, payload_sha256, requested_by_sub, requested_at, expires_at, state, retain_until)
			VALUES ('` + confirmed + `', 'REVERSE', '` + other + `', '` + reverse(other) + `', '` + hash + `', 'sub-a', 'x', 'y', 'PENDING', '2099-12-31')`,
		`UPDATE approvals SET state = 'CONFIRMED', decided_by_sub = 'sub-b', decided_at = 'z' WHERE id = '` + confirmed + `'`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	rows := func(db *sql.DB) string {
		var out string
		if err := db.QueryRow(`SELECT group_concat(r, '|') FROM (SELECT concat_ws(',', id, action, object_id, payload, payload_sha256,
			requested_by_sub, requested_at, expires_at, state, decided_by_sub, decided_at, retain_until) AS r FROM approvals ORDER BY id)`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := rows(db)
	db.Close()

	s := open(t, p, Options{Now: func() time.Time { return today }})
	f := fixture{s: s}
	if got := f.str(t, `SELECT name FROM schema_migrations WHERE name = ?`, path.Base(migration)); got != path.Base(migration) {
		t.Fatalf("not migrated: %q", got)
	}
	if after := rows(s.db); after != before {
		t.Fatalf("rows changed:\n%s\n%s", before, after)
	}
	if st, err := s.Settings(ctx); err != nil || !st.FourEyes {
		t.Fatalf("%+v %v", st, err)
	}
	if n := f.count(t, `SELECT count(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Fatalf("%d foreign key violations", n)
	}
	for _, want := range []string{"approvals_pending", "approvals_state", "approvals_requested_by_sub", "approvals_decided_by_sub",
		"approvals_insert", "approvals_immutable", "approvals_retained"} {
		if n := f.count(t, `SELECT count(*) FROM sqlite_schema WHERE name = ? AND tbl_name = 'approvals'`, want); n != 1 {
			t.Errorf("%s missing", want)
		}
	}

	insert := func(id, action, object, body, state string) string {
		return `INSERT INTO approvals (id, action, object_id, payload, payload_sha256, requested_by_sub, requested_at, expires_at, state, retain_until)
			VALUES ('` + id + `', '` + action + `', '` + object + `', '` + body + `', '` + hash + `', 'sub-a', 'x', 'y', '` + state + `', '2099-12-31')`
	}
	off := `{"action":"FOUR_EYES_OFF"}`
	closeYear := func(year string) string {
		return `{"action":"CLOSE_YEAR","year":` + year + `,"checklist_sha256":"` + hash + `","bank":[],"corrections":[]}`
	}
	sized := func(n int) string {
		head, tail := `{"action":"REVERSE","entry_id":"`+other+`","reason":"`, `"}`
		return head + strings.Repeat("x", n-len(head)-len(tail)) + tail
	}
	a1, a2, a3 := NewUUID(), NewUUID(), NewUUID()
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"second pending reversal", insert(a1, "REVERSE", entry, reverse(entry), "PENDING"), false},
		{"pending changed", `UPDATE approvals SET payload_sha256 = '` + strings.Repeat("b", 64) + `' WHERE id = '` + pending + `'`, false},
		{"confirmed by the same sub", `UPDATE approvals SET state = 'CONFIRMED', decided_by_sub = 'sub-a', decided_at = 'z' WHERE id = '` + pending + `'`, false},
		{"confirmed decided again", `UPDATE approvals SET state = 'DECLINED' WHERE id = '` + confirmed + `'`, false},
		{"confirmed deleted", `DELETE FROM approvals WHERE id = '` + confirmed + `'`, false},
		{"unknown action", insert(a1, "OPEN_CASH", "settings", `{"action":"OPEN_CASH"}`, "PENDING"), false},
		{"four eyes off on another object", insert(a1, "FOUR_EYES_OFF", "settingx", off, "PENDING"), false},
		{"four eyes off with more content", insert(a1, "FOUR_EYES_OFF", "settings", `{"action":"FOUR_EYES_OFF","x":1}`, "PENDING"), false},
		{"four eyes off decided at once", insert(a1, "FOUR_EYES_OFF", "settings", off, "CONFIRMED"), false},
		{"four eyes off", insert(a1, "FOUR_EYES_OFF", "settings", off, "PENDING"), true},
		{"second four eyes off", insert(a2, "FOUR_EYES_OFF", "settings", off, "PENDING"), false},
		{"close another year", insert(a2, "CLOSE_YEAR", "2025", closeYear("2024"), "PENDING"), false},
		{"close year as text", insert(a2, "CLOSE_YEAR", "2025", closeYear(`"2025"`), "PENDING"), false},
		{"close year not four digits", insert(a2, "CLOSE_YEAR", "20255", closeYear("20255"), "PENDING"), false},
		{"close year", insert(a2, "CLOSE_YEAR", "2025", closeYear("2025"), "PENDING"), true},
		{"second close of the year", insert(a3, "CLOSE_YEAR", "2025", closeYear("2025"), "PENDING"), false},
		{"close the next year", insert(a3, "CLOSE_YEAR", "2026", closeYear("2026"), "PENDING"), true},
		{"payload over 16384 bytes", insert(NewUUID(), "REVERSE", other, sized(16385), "PENDING"), false},
		{"payload of 16384 bytes", insert(NewUUID(), "REVERSE", other, sized(16384), "PENDING"), true},
		{"confirm four eyes off", `UPDATE approvals SET state = 'CONFIRMED', decided_by_sub = 'sub-b', decided_at = 'z' WHERE id = '` + a1 + `'`, true},
		{"four eyes off changed", `UPDATE approvals SET object_id = 'x' WHERE id = '` + a1 + `'`, false},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if n := f.count(t, `SELECT max(length(payload)) FROM approvals`); n != 16384 {
		t.Errorf("longest payload %d", n)
	}
}

// closeInput is the input of a closing of 2025 with every bank balance
// as the book has it and the corrections corr.
func (f closingFixture) closeInput(t *testing.T, corr ...CarryCorrectionInput) CloseInput {
	t.Helper()
	cl := f.checklist(t, 2025)
	in := CloseInput{ChecklistSHA256: cl.ChecklistSHA256, Corrections: corr}
	for _, b := range cl.Bank {
		in.Bank = append(in.Bank, BankStatement{AccountID: b.AccountID, StatementCents: b.ClosingCents})
	}
	return in
}

// TestApprovalCloseYear: with four eyes on a closing is an approval: the
// checks of the closing at once, nothing closed; the confirmation by
// another account closes from the stored payload as the requesting one
// (F4d-ii AK 5, 6).
func TestApprovalCloseYear(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	conflictCounted(t, f)
	f.clock.set(noon("2026-01-05"))
	f.setFourEyes(t, true)
	in := f.closeInput(t, CarryCorrectionInput{AccountID: f.cash, Area: "WGB", Reason: "  Anfangsbestand <geschätzt> "})
	audit := f.count(t, `SELECT count(*) FROM audit_log`)
	if _, err := f.s.CloseYear(ctx, 2025, in, "sub-close"); !errors.Is(err, ErrFourEyes) {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log`); n != audit {
		t.Fatalf("audit %d, was %d", n, audit)
	}
	wrongBank := in
	wrongBank.Bank = []BankStatement{{AccountID: f.bank, StatementCents: 1}}
	noCorrection := in
	noCorrection.Corrections = nil
	var failed *ChecklistFailedError
	var bank *BankMismatchError
	for _, tc := range []struct {
		name string
		year int
		in   CloseInput
		want error
	}{
		{"unknown year", 2019, in, ErrYearNotFound},
		{"checklist", 2025, CloseInput{ChecklistSHA256: strings.Repeat("0", 64), Bank: in.Bank, Corrections: in.Corrections}, ErrChecklistChanged},
		{"bank", 2025, wrongBank, ErrBankMismatch},
		{"conflict without correction", 2025, noCorrection, ErrChecklistFailed},
		{"correction twice", 2025, CloseInput{ChecklistSHA256: in.ChecklistSHA256, Bank: in.Bank,
			Corrections: append(in.Corrections, in.Corrections...)}, ErrInvalid},
	} {
		if _, err := f.s.RequestClose(ctx, tc.year, tc.in, "sub-close"); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	if _, err := f.s.RequestClose(ctx, 2025, wrongBank, "sub-close"); !errors.As(err, &bank) || len(bank.Accounts) != 1 {
		t.Fatal(err)
	}
	if _, err := f.s.RequestClose(ctx, 2025, noCorrection, "sub-close"); !errors.As(err, &failed) {
		t.Fatal(err)
	}
	years := f.count(t, `SELECT count(*) FROM fiscal_years`)
	entries := f.count(t, `SELECT count(*) FROM entries`)
	a, err := f.s.RequestClose(ctx, 2025, in, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	want := `{"action":"CLOSE_YEAR","year":2025,"checklist_sha256":"` + in.ChecklistSHA256 + `","bank":[{"account_id":"` + f.bank +
		`","statement_cents":30000}],"corrections":[{"account_id":"` + f.cash + `","area":"WGB","reason":"Anfangsbestand \u003cgeschätzt\u003e"}]}`
	if a.Action != ActionCloseYear || a.ObjectID != "2025" || string(a.Payload) != want || a.State != ApprovalPending || len(a.Accounts()) != 0 {
		t.Fatalf("%+v\n%s\n%s", a, a.Payload, want)
	}
	cl := f.checklist(t, 2025)
	if cl.State != YearOpen || len(cl.Closings) != 0 || f.count(t, `SELECT count(*) FROM fiscal_years`) != years ||
		f.count(t, `SELECT count(*) FROM entries`) != entries {
		t.Fatalf("request changed the books: %+v", cl)
	}
	if _, err := f.s.RequestClose(ctx, 2025, in, "sub-other"); !errors.Is(err, ErrApprovalPending) {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sub, sum string
		want     error
	}{
		{"sub-close", a.PayloadSHA256, ErrSamePerson},
		{"sub-vorstand", strings.Repeat("0", 64), ErrPayloadMismatch},
	} {
		if _, err := f.s.ConfirmApproval(ctx, a.ID, tc.sum, tc.sub); !errors.Is(err, tc.want) {
			t.Errorf("%q: %v, want %v", tc.sub, err, tc.want)
		}
	}
	got, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand")
	if err != nil || got.State != ApprovalConfirmed {
		t.Fatalf("%+v %v", got, err)
	}
	cl = f.checklist(t, 2025)
	if cl.State != YearClosed || len(cl.Closings) != 1 {
		t.Fatalf("%+v", cl)
	}
	if by := f.str(t, `SELECT closed_by_sub FROM year_closings WHERE year = 2025`); by != "sub-close" {
		t.Fatalf("closed by %q", by)
	}
	for _, q := range []string{
		`SELECT count(*) FROM audit_log WHERE action = 'YEAR_CLOSED' AND object_id = '2025' AND sub = 'sub-close'`,
		`SELECT count(*) FROM entries WHERE text = 'Übertragskorrektur 2025' AND created_by_sub = 'sub-close'`,
		`SELECT count(*) FROM carry_corrections WHERE reason = 'Anfangsbestand <geschätzt>'`,
		`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'CONFIRMED' AND sub = 'sub-vorstand'`,
	} {
		if n := f.count(t, q); n != 1 {
			t.Errorf("%s: %d", q, n)
		}
	}
	for _, year := range []int{2025, 2026} {
		if res, err := f.s.VerifyChain(ctx, year); err != nil || res.State != ChainComplete {
			t.Fatalf("%d: %+v %v", year, res, err)
		}
	}
}

// TestApprovalCloseYearChanged: what changed between request and
// confirmation answers with the error of the closing, rolls back and
// leaves the approval PENDING (F4d-ii AK 7).
func TestApprovalCloseYearChanged(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name   string
		change func(*testing.T, closingFixture)
		want   error
	}{
		{"new entry", func(t *testing.T, f closingFixture) { f.book(t, f.income(f.bank, "2025-12-30", 100)) }, ErrChecklistChanged},
		{"restore", func(t *testing.T, f closingFixture) {
			if err := os.WriteFile(f.marker, []byte("2026-01-02T03:00:00Z\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, ErrRestoreUnconfirmed},
		{"closed meanwhile", func(t *testing.T, f closingFixture) {
			f.setFourEyes(t, false)
			f.closeYear(t, 2025, "sub-close")
		}, ErrYearClosed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newClosingFixture(t)
			f.setFourEyes(t, true)
			a, err := f.s.RequestClose(ctx, 2025, f.closeInput(t), "sub-close")
			if err != nil {
				t.Fatal(err)
			}
			tc.change(t, f)
			closings := f.count(t, `SELECT count(*) FROM year_closings`)
			audit := f.count(t, `SELECT count(*) FROM audit_log`)
			if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			if st := f.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID); st != ApprovalPending ||
				f.count(t, `SELECT count(*) FROM year_closings`) != closings || f.count(t, `SELECT count(*) FROM audit_log`) != audit {
				t.Fatalf("changed: %s", st)
			}
		})
	}
}

// TestApprovalNewActionsDecided: both new actions expire after 7 days,
// are withdrawn or declined, and a decided one is closed; switching off
// leaves other open approvals as they are (F4d-ii AK 4, 8).
func TestApprovalNewActionsDecided(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	f.setFourEyes(t, true)
	request := func(action string) Approval {
		t.Helper()
		var a Approval
		var err error
		if action == ActionFourEyesOff {
			var p *Approval
			if _, p, err = f.s.PutSettings(ctx, SettingsInput{SmallBusiness: ptr(true), FourEyes: ptr(false)}, "sub-req"); p != nil {
				a = *p
			}
		} else {
			a, err = f.s.RequestClose(ctx, 2025, f.closeInput(t), "sub-req")
		}
		if err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		return a
	}
	for _, action := range []string{ActionFourEyesOff, ActionCloseYear} {
		start := f.s.now()
		a := request(action)
		f.clock.set(start.AddDate(0, 0, 7))
		if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrExpired) {
			t.Fatalf("%s: %v", action, err)
		}
		for _, tc := range []struct{ sub, state string }{{"sub-req", ApprovalWithdrawn}, {"sub-vorstand", ApprovalDeclined}} {
			r := request(action)
			got, err := f.s.CancelApproval(ctx, r.ID, tc.sub)
			if err != nil || got.State != tc.state {
				t.Fatalf("%s %s: %+v %v", action, tc.sub, got, err)
			}
			if _, err := f.s.ConfirmApproval(ctx, r.ID, r.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrApprovalClosed) {
				t.Fatalf("%s: %v", action, err)
			}
		}
		f.clock.set(start)
	}
	if st, _ := f.s.Settings(ctx); !st.FourEyes {
		t.Fatal("switched off")
	}
	closing := request(ActionCloseYear)
	off := request(ActionFourEyesOff)
	if _, err := f.s.ConfirmApproval(ctx, off.ID, off.PayloadSHA256, "sub-vorstand"); err != nil {
		t.Fatal(err)
	}
	if st := f.str(t, `SELECT state FROM approvals WHERE id = ?`, closing.ID); st != ApprovalPending {
		t.Fatalf("closing %s", st)
	}
	if res, err := f.s.VerifyChain(ctx, 2025); err != nil || res.State != ChainComplete {
		t.Fatalf("%+v %v", res, err)
	}
}
