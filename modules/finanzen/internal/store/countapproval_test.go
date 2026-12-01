package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// TestMigrateToApprovalsCountDifference: a database with approvals of
// every older action in every state migrates to COUNT_DIFFERENCE without
// losing a row; indexes and triggers still hold, and the new action is
// bound to the cash box of its payload (F4d-vii AK 1). The migration is
// found by its name, not its number.
func TestMigrateToApprovalsCountDifference(t *testing.T) {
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
		if strings.HasSuffix(n, "_approvals_count_difference.sql") {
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
		t.Fatal("no migration *_approvals_count_difference.sql")
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("a", 64)
	insert := func(id, action, object, body string) string {
		return `INSERT INTO approvals (id, action, object_id, payload, payload_sha256, requested_by_sub, requested_at, expires_at, state, retain_until)
			VALUES ('` + id + `', '` + action + `', '` + object + `', '` + body + `', '` + hash + `', 'sub-a', 'x', 'y', 'PENDING', '2099-12-31')`
	}
	decide := func(id, state, by string) string {
		return `UPDATE approvals SET state = '` + state + `', decided_by_sub = ` + by + `, decided_at = 'z' WHERE id = '` + id + `'`
	}
	older := []string{ActionReverse, ActionCloseYear, ActionFourEyesOff, ActionOpenCashBox, ActionCloseCashBox, ActionAccountChange}
	var stmts, pendingOff []string
	for i, state := range ApprovalStates {
		for _, action := range older {
			id := NewUUID()
			var q string
			switch action {
			case ActionReverse:
				e := NewUUID()
				q = insert(id, action, e, `{"action":"REVERSE","entry_id":"`+e+`","booked_on":"2026-11-25","reason":"Doppelt"}`)
			case ActionCloseYear:
				year := fmt.Sprint(2020 + i)
				q = insert(id, action, year, `{"action":"CLOSE_YEAR","year":`+year+`,"checklist_sha256":"`+hash+`","bank":[],"corrections":[]}`)
			case ActionFourEyesOff:
				q = insert(id, action, "settings", `{"action":"FOUR_EYES_OFF"}`)
			case ActionOpenCashBox:
				code := fmt.Sprintf("F%d", i)
				q = insert(id, action, code, `{"action":"OPEN_CASH_BOX","code":"`+code+`","name":"Fest","default_area":"WGB","from_account_id":"","amount_cents":0,"booked_on":"2026-11-25"}`)
			case ActionCloseCashBox:
				box := NewUUID()
				q = insert(id, action, box, `{"action":"CLOSE_CASH_BOX","account_id":"`+box+`","to_account_id":"x","day":"2026-11-25","count_id":"c","amount_cents":0}`)
			default:
				code := fmt.Sprintf("K%d", i)
				q = insert(id, action, code, `{"action":"ACCOUNT_CHANGE","code":"`+code+`","account_id":null,"field":"CREATE","year":null,"before":null,"after":{},"balance_cents":null,"open_balances":null}`)
			}
			if state == ApprovalPending {
				if action == ActionFourEyesOff {
					pendingOff = append(pendingOff, q)
				} else {
					stmts = append(stmts, q)
				}
				continue
			}
			by := "NULL"
			if state == ApprovalConfirmed || state == ApprovalDeclined {
				by = "'sub-b'"
			}
			stmts = append(stmts, q, decide(id, state, by))
		}
	}
	for _, q := range append(append([]string{`INSERT INTO settings (id, created_at, four_eyes) VALUES (1, '2025-01-01T00:00:00.000000Z', 1)`}, stmts...),
		pendingOff...) {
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
	var states, actions, n int
	if err := db.QueryRow(`SELECT count(DISTINCT state), count(DISTINCT action), count(*) FROM approvals`).Scan(&states, &actions, &n); err != nil ||
		states != 5 || actions != 6 || n != 30 {
		t.Fatalf("%d states, %d actions, %d rows before: %v", states, actions, n, err)
	}
	db.Close()

	s := open(t, p, Options{Now: func() time.Time { return today }})
	f := fixture{s: s}
	if got := f.str(t, `SELECT name FROM schema_migrations WHERE name = ?`, path.Base(migration)); got != path.Base(migration) {
		t.Fatalf("not migrated: %q", got)
	}
	if after := rows(s.db); after != before {
		t.Fatalf("rows changed:\n%s\n%s", before, after)
	}
	for _, want := range []string{"approvals_pending", "approvals_state", "approvals_requested_by_sub", "approvals_decided_by_sub",
		"approvals_insert", "approvals_immutable", "approvals_retained"} {
		if n := f.count(t, `SELECT count(*) FROM sqlite_schema WHERE name = ? AND tbl_name = 'approvals'`, want); n != 1 {
			t.Errorf("%s missing", want)
		}
	}
	box, other := NewUUID(), NewUUID()
	count := func(account, day string) string {
		return `{"action":"COUNT_DIFFERENCE","account_id":"` + account + `","counted_on":` + day + `,"mode":"LEDGER","denominations":{},"counted_cents":0,` +
			`"book_cents":100,"diff_cents":-100,"last_count_id":null,"lines":[],"reason":"Fehlbetrag"}`
	}
	pendingChange := f.str(t, `SELECT id FROM approvals WHERE action = 'ACCOUNT_CHANGE' AND state = 'PENDING'`)
	confirmed := f.str(t, `SELECT id FROM approvals WHERE action = 'ACCOUNT_CHANGE' AND state = 'CONFIRMED'`)
	a1, a2 := NewUUID(), NewUUID()
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"another account in the payload", insert(a1, ActionCountDifference, box, count(other, `"2026-11-25"`)), false},
		{"account missing", insert(a1, ActionCountDifference, box, `{"action":"COUNT_DIFFERENCE","counted_on":"2026-11-25"}`), false},
		{"object no uuid", insert(a1, ActionCountDifference, "K", count("K", `"2026-11-25"`)), false},
		{"day missing", insert(a1, ActionCountDifference, box, count(box, `null`)), false},
		{"day invalid", insert(a1, ActionCountDifference, box, count(box, `"25.11.2026"`)), false},
		{"decided at once", strings.Replace(insert(a1, ActionCountDifference, box, count(box, `"2026-11-25"`)), "'PENDING'", "'CONFIRMED'", 1), false},
		{"count", insert(a1, ActionCountDifference, box, count(box, `"2026-11-25"`)), true},
		{"second count of the box", insert(a2, ActionCountDifference, box, count(box, `"2026-11-25"`)), false},
		{"another box", insert(a2, ActionCountDifference, other, count(other, `"2026-11-24"`)), true},
		{"object changed", `UPDATE approvals SET object_id = '` + other + `' WHERE id = '` + a1 + `'`, false},
		{"confirm by the same sub", decide(a1, ApprovalConfirmed, "'sub-a'"), false},
		{"confirm", decide(a1, ApprovalConfirmed, "'sub-b'"), true},
		{"pending change changed", `UPDATE approvals SET payload_sha256 = '` + strings.Repeat("b", 64) + `' WHERE id = '` + pendingChange + `'`, false},
		{"confirmed deleted", `DELETE FROM approvals WHERE id = '` + confirmed + `'`, false},
		{"unknown action", insert(NewUUID(), "COUNT", box, `{"action":"COUNT"}`), false},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// countFixture is tillFixture (ledger box K and open till T, 50 € each,
// on 2026-11-25) with four eyes on as asked and a restore marker.
type countFixture struct {
	tillFixture
	marker string
}

func newCountFixture(t *testing.T, fourEyes bool) countFixture {
	t.Helper()
	return newCountFixtureAt(t, fourEyes, "")
}

// newCountFixtureAt is newCountFixture on day ("" for 2026-11-25).
func newCountFixtureAt(t *testing.T, fourEyes bool, day string) countFixture {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f := newTillFixture(t, 5_000, Options{RestoredAtFile: marker})
	if day != "" {
		f.clock.set(noon(day))
	}
	if fourEyes {
		f.setFourEyes(t, true)
	}
	return countFixture{tillFixture: f, marker: marker}
}

// input is a count of counted cents of account on day against the
// balance of the cash book, with a line of the category both and a
// reason when a ledger box has a difference, with a line of in for the
// takings of an open till.
func (f countFixture) input(t *testing.T, account, day string, counted int64) CountInput {
	t.Helper()
	p, err := f.s.CountPreview(context.Background(), account, day)
	if err != nil {
		t.Fatal(err)
	}
	in := CountInput{CountedOn: day, Denominations: coins(counted), BookCents: p.BookCents}
	diff := counted - p.BookCents
	switch {
	case diff == 0:
	case p.Mode == CashOpenTill:
		in.Lines = f.line(f.in, diff)
	default:
		in.Lines, in.Reason = f.line(f.both, max(diff, -diff)), ptr("Fehlbetrag beim Wechseln")
	}
	return in
}

// request asks for the count of counted cents of K on day as sub-kasse.
func (f countFixture) request(t *testing.T, day string, counted int64) Approval {
	t.Helper()
	a, err := f.s.RequestCountDifference(context.Background(), f.cash, f.input(t, f.cash, day, counted), "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// state is what a refused or waiting count must not change.
func (f countFixture) state(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("%d %d %d %s", f.count(t, `SELECT count(*) FROM cash_counts`), f.count(t, `SELECT count(*) FROM entries`),
		f.count(t, `SELECT count(*) FROM audit_log WHERE action <> 'APPROVAL'`), f.str(t, `SELECT group_concat(id || state) FROM approvals`))
}

// TestCountDifferenceGated: every way to save a count, with and without
// four eyes. Only a ledger box with a difference and four eyes on is
// ErrFourEyes and changes nothing; the rest saves at once (F4d-vii AK 2,
// 3).
func TestCountDifferenceGated(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name    string
		till    bool
		counted int64
		gated   bool
	}{
		{"ledger shortfall", false, 4_900, true},
		{"ledger surplus", false, 5_200, true},
		{"ledger without difference", false, 5_000, false},
		{"open till without takings", true, 5_000, false},
		{"open till with takings", true, 7_500, false},
	} {
		for _, on := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/four eyes %v", tc.name, on), func(t *testing.T) {
				f := newCountFixture(t, on)
				account := f.cash
				if tc.till {
					account = f.till
				}
				before := f.state(t)
				c, err := f.s.SaveCount(ctx, account, f.input(t, account, "2026-11-25", tc.counted), "sub-kasse")
				if tc.gated && on {
					if !errors.Is(err, ErrFourEyes) {
						t.Fatalf("%+v %v", c, err)
					}
					if after := f.state(t); after != before {
						t.Fatalf("state %s, was %s", after, before)
					}
					return
				}
				if err != nil || c.CountedCents != tc.counted || f.count(t, `SELECT count(*) FROM cash_counts`) != 1 {
					t.Fatalf("%+v %v", c, err)
				}
				if (c.Entry != nil) != (tc.counted != 5_000) {
					t.Fatalf("entry %+v", c.Entry)
				}
			})
		}
	}
}

// TestApprovalCountDifference: a request saves nothing but the approval
// with the whole count; the cash box counts as not counted until another
// account confirms, which saves count and entry in one go as the
// requesting account, with the hash an immediate count has (F4d-vii AK 3,
// 4, 5).
func TestApprovalCountDifference(t *testing.T) {
	ctx := context.Background()
	f := newCountFixture(t, true)
	remindersBefore, err := f.s.DueCountReminders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	before := f.state(t)
	audits := f.count(t, `SELECT count(*) FROM audit_log`)
	in := f.input(t, f.cash, "2026-11-25", 4_850)
	a, err := f.s.RequestCountDifference(ctx, f.cash, in, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if a.Action != ActionCountDifference || a.ObjectID != f.cash || a.State != ApprovalPending || a.CashBox != "K" ||
		!slices.Equal(a.Accounts(), []string{f.cash}) || a.Categories[f.both].De != "Kassendifferenz" {
		t.Fatalf("%+v", a)
	}
	want := `{"action":"COUNT_DIFFERENCE","account_id":"` + f.cash + `","counted_on":"2026-11-25","mode":"LEDGER","denominations":` +
		`{"50000":0,"20000":0,"10000":0,"5000":0,"2000":0,"1000":0,"500":0,"200":0,"100":48,"50":0,"20":0,"10":0,"5":0,"2":0,"1":50},` +
		`"counted_cents":4850,"book_cents":5000,"diff_cents":-150,"last_count_id":null,` +
		`"lines":[{"area":"WGB","category_id":"` + f.both + `","cost_center_id":null,"amount_cents":150}],"reason":"Fehlbetrag beim Wechseln"}`
	if string(a.Payload) != want {
		t.Fatalf("payload\n%s\nwant\n%s", a.Payload, want)
	}
	if after := f.state(t); strings.Join(strings.Fields(after)[:3], " ") != strings.Join(strings.Fields(before)[:3], " ") ||
		f.count(t, `SELECT count(*) FROM audit_log`) != audits+1 ||
		f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'REQUESTED' AND object_id = ?`, a.ID) != 1 {
		t.Fatalf("state %s, was %s", after, before)
	}
	if _, err := f.s.RequestCountDifference(ctx, f.cash, in, "sub-other"); !errors.Is(err, ErrApprovalPending) {
		t.Fatalf("second request: %v", err)
	}

	// Until the confirmation the cash box counts as not counted.
	p, err := f.s.CountPreview(ctx, f.cash, "2026-11-25")
	if err != nil || p.LastCountedOn != nil {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := f.s.RequestCloseCashBox(ctx, f.cash, f.bank, "2026-11-25", "sub-kasse"); !errors.Is(err, ErrNotCounted) {
		t.Fatalf("close: %v", err)
	}
	if got, err := f.s.DueCountReminders(ctx); err != nil || fmt.Sprint(got) != fmt.Sprint(remindersBefore) || len(got) == 0 {
		t.Fatalf("reminders %+v, were %+v: %v", got, remindersBefore, err)
	}

	got, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-zweite")
	if err != nil || got.State != ApprovalConfirmed {
		t.Fatalf("%+v %v", got, err)
	}
	counts, err := f.s.Counts(ctx, f.cash, 2026)
	if err != nil || len(counts) != 1 {
		t.Fatalf("%+v %v", counts, err)
	}
	c := counts[0]
	if c.CountedOn != "2026-11-25" || c.CountedCents != 4_850 || c.BookCents != 5_000 || c.DiffCents != -150 || c.Entry == nil ||
		c.Entry.Kind != KindOut || c.Entry.DocNo != "K-2026-0001" || *c.Reason != "Fehlbetrag beim Wechseln" {
		t.Fatalf("%+v", c)
	}
	for q, want := range map[string]string{
		`SELECT counted_by_sub FROM cash_counts WHERE id = ?`:                                                                     "sub-kasse",
		`SELECT created_by_sub FROM entries WHERE id = (SELECT entry_id FROM cash_counts WHERE id = ?)`:                           "sub-kasse",
		`SELECT sub || detail FROM audit_log WHERE action = 'COUNT_SAVED' AND object_id = ?`:                                      "sub-kasseDIFFERENCE",
		`SELECT sub FROM audit_log WHERE action = 'ENTRY_BOOKED' AND object_id = (SELECT entry_id FROM cash_counts WHERE id = ?)`: "sub-kasse",
	} {
		if v := f.str(t, q, c.ID); v != want {
			t.Errorf("%s: %q, want %q", q, v, want)
		}
	}
	if v := f.str(t, `SELECT sub FROM audit_log WHERE action = 'APPROVAL' AND detail = 'CONFIRMED' AND object_id = ?`, a.ID); v != "sub-zweite" {
		t.Errorf("confirmed by %q", v)
	}
	e, err := f.s.Entry(ctx, c.Entry.ID)
	if err != nil || e.Late || e.Source != SourceCount || e.BookedOn != "2026-11-25" || e.Text != "Kassendifferenz Zählung 25.11.2026" {
		t.Fatalf("%+v %v", e, err)
	}
	chain, err := f.s.VerifyChain(ctx, 2026)
	if err != nil || chain.State != ChainComplete || chain.CountsState != ChainComplete {
		t.Fatalf("%+v %v", chain, err)
	}
	if _, err := f.s.CountReportData(ctx, f.cash, c.ID); err != nil {
		t.Fatal(err)
	}
	reminders, err := f.s.DueCountReminders(ctx)
	if err != nil || slices.ContainsFunc(reminders, func(r CountReminder) bool { return r.AccountID == f.cash && r.Occasion == ReminderLedger }) {
		t.Fatalf("reminders after the count %+v %v", reminders, err)
	}

	// The same count saved at once without four eyes has the same hash
	// but for id, time, the entries it saw and the id of its entry.
	twin := newCountFixture(t, false)
	direct, err := twin.s.SaveCount(ctx, twin.cash, twin.input(t, twin.cash, "2026-11-25", 4_850), "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	denoms := f.str(t, `SELECT denominations FROM cash_counts WHERE id = ?`, c.ID)
	direct.ID, direct.AccountID, direct.CreatedAt, direct.AfterSeq, direct.Entry = c.ID, c.AccountID, c.CreatedAt, c.AfterSeq, &CountEntry{ID: c.Entry.ID}
	if countHash(direct, denoms) != c.Hash || countHash(c, denoms) != c.Hash {
		t.Fatalf("hash %s, immediate %s", c.Hash, countHash(direct, denoms))
	}
	c.Entry.ID = NewUUID()
	if countHash(c, denoms) == c.Hash {
		t.Fatal("hash without entry_id")
	}
}

// TestApprovalCountDifferenceLate: a confirmation books on the day of the
// count; more than a day after it the entry is a late one, the next day
// not yet. The count keeps its day and is created at the confirmation
// (F4d-vii AK 5).
func TestApprovalCountDifferenceLate(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		confirmed string
		late      bool
	}{
		{"2026-11-26", false},
		{"2026-11-27", true},
	} {
		t.Run(tc.confirmed, func(t *testing.T) {
			f := newCountFixture(t, true)
			a := f.request(t, "2026-11-25", 5_300)
			f.clock.set(noon(tc.confirmed))
			if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-zweite"); err != nil {
				t.Fatal(err)
			}
			counts, err := f.s.Counts(ctx, f.cash, 2026)
			if err != nil || len(counts) != 1 || counts[0].CountedOn != "2026-11-25" || !strings.HasPrefix(counts[0].CreatedAt, tc.confirmed) {
				t.Fatalf("%+v %v", counts, err)
			}
			e, err := f.s.Entry(ctx, counts[0].Entry.ID)
			if err != nil || e.Late != tc.late || e.BookedOn != "2026-11-25" || e.Kind != KindIn {
				t.Fatalf("%+v %v", e, err)
			}
		})
	}
}

// TestApprovalCountDifferenceYearEnd: a waiting count of December 31st
// leaves cash_counted of the closing unfulfilled, the confirmed one
// fulfils it (F4d-vii AK 4).
func TestApprovalCountDifferenceYearEnd(t *testing.T) {
	ctx := context.Background()
	f := newCountFixtureAt(t, true, "2026-12-31")
	cashCounted := func() bool {
		t.Helper()
		cl, err := f.s.YearChecklist(ctx, 2026)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cl.Checks {
			if c.Key == CheckCashCounted {
				return !slices.Contains(c.Accounts, f.cash)
			}
		}
		t.Fatal("no cash_counted")
		return false
	}
	a := f.request(t, "2026-12-31", 4_000)
	if cashCounted() {
		t.Fatal("counted while waiting")
	}
	if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-zweite"); err != nil {
		t.Fatal(err)
	}
	if !cashCounted() {
		t.Fatal("not counted after the confirmation")
	}
}

// TestApprovalCountDifferenceRefused: a request checks what SaveCount
// checks and changes nothing when it fails (F4d-vii AK 3).
func TestApprovalCountDifferenceRefused(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		prep func(t *testing.T, f countFixture) CountInput
		want error
	}{
		{"no reason", func(t *testing.T, f countFixture) CountInput {
			in := f.input(t, f.cash, "2026-11-25", 4_900)
			in.Reason = nil
			return in
		}, ErrInvalid},
		{"lines of another sum", func(t *testing.T, f countFixture) CountInput {
			in := f.input(t, f.cash, "2026-11-25", 4_900)
			in.Lines = f.line(f.both, 90)
			return in
		}, ErrInvalid},
		{"day in the future", func(t *testing.T, f countFixture) CountInput {
			in := f.input(t, f.cash, "2026-11-25", 4_900)
			in.CountedOn = "2026-11-26"
			return in
		}, ErrInvalid},
		{"count order", func(t *testing.T, f countFixture) CountInput {
			in := f.input(t, f.cash, "2026-11-24", 4_900)
			f.save(t, f.cash, "2026-11-25", 5_000, nil, nil)
			return in
		}, ErrCountOrder},
		{"count changed", func(t *testing.T, f countFixture) CountInput {
			in := f.input(t, f.cash, "2026-11-25", 4_900)
			f.book(t, f.expense(f.cash, "2026-11-25", 10))
			return in
		}, ErrCountChanged},
		{"inactive", func(t *testing.T, f countFixture) CountInput {
			in := f.input(t, f.cash, "2026-11-25", 4_900)
			f.exec(t, `UPDATE accounts SET active = 0 WHERE id = ?`, f.cash)
			return in
		}, ErrAccountInactive},
		{"year closed", func(t *testing.T, f countFixture) CountInput {
			in := f.input(t, f.cash, "2026-11-25", 4_900)
			f.exec(t, `UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2026`)
			return in
		}, ErrYearClosed},
		{"restore unconfirmed", func(t *testing.T, f countFixture) CountInput {
			if err := os.WriteFile(f.marker, []byte("2026-11-20T03:00:00Z\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			return f.input(t, f.cash, "2026-11-25", 4_900)
		}, ErrRestoreUnconfirmed},
		{"cash negative later", func(t *testing.T, f countFixture) CountInput {
			f.book(t, f.expense(f.cash, "2026-11-25", 4_500))
			return f.input(t, f.cash, "2026-11-24", 0)
		}, ErrCashNegative},
		{"no difference", func(t *testing.T, f countFixture) CountInput {
			return f.input(t, f.cash, "2026-11-25", 5_000)
		}, ErrCountChanged},
		{"open till", func(t *testing.T, f countFixture) CountInput {
			return f.input(t, f.till, "2026-11-25", 5_500)
		}, ErrCountChanged},
		{"pending already", func(t *testing.T, f countFixture) CountInput {
			f.request(t, "2026-11-25", 4_900)
			return f.input(t, f.cash, "2026-11-25", 4_800)
		}, ErrApprovalPending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCountFixture(t, true)
			in := tc.prep(t, f)
			account := f.cash
			if tc.name == "open till" {
				account = f.till
			}
			before := f.state(t)
			numbers := f.str(t, `SELECT group_concat(doc_no) FROM entries`)
			if _, err := f.s.RequestCountDifference(ctx, account, in, "sub-kasse"); !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			if after := f.state(t); after != before || f.str(t, `SELECT group_concat(doc_no) FROM entries`) != numbers {
				t.Fatalf("state %s, was %s", after, before)
			}
		})
	}
}

// exec runs q on the database of f.
func (f countFixture) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := f.s.db.Exec(q, args...); err != nil {
		t.Fatal(err)
	}
}

// TestApprovalCountDifferenceChanged: the check value and the checks of
// SaveCount at the confirmation. Each failure leaves count, entries and
// the approval as they were (F4d-vii AK 6).
func TestApprovalCountDifferenceChanged(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, f countFixture)
		want   error
	}{
		{"entry on the day", func(t *testing.T, f countFixture) { f.book(t, f.income(f.cash, "2026-11-25", 100)) }, ErrCountChanged},
		{"entry before the day", func(t *testing.T, f countFixture) { f.book(t, f.expense(f.cash, "2026-11-20", 100)) }, ErrCountChanged},
		{"count without difference", func(t *testing.T, f countFixture) { f.save(t, f.cash, "2026-11-25", 5_000, nil, nil) }, ErrCountChanged},
		{"cash mode changed", func(t *testing.T, f countFixture) {
			a, err := f.s.RequestPatchAccount(ctx, f.cash, AccountPatch{CashMode: Opt[string]{Set: true, Value: ptr(CashOpenTill)}}, "sub-setup")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-zweite"); err != nil {
				t.Fatal(err)
			}
		}, ErrCountChanged},
		{"inactive", func(t *testing.T, f countFixture) { f.exec(t, `UPDATE accounts SET active = 0 WHERE id = ?`, f.cash) }, ErrAccountInactive},
		{"year closed", func(t *testing.T, f countFixture) {
			f.exec(t, `UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2026`)
		}, ErrYearClosed},
		{"restore unconfirmed", func(t *testing.T, f countFixture) {
			if err := os.WriteFile(f.marker, []byte("2026-11-20T03:00:00Z\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, ErrRestoreUnconfirmed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCountFixture(t, true)
			a := f.request(t, "2026-11-25", 4_900)
			tc.change(t, f)
			before := f.state(t)
			if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-zweite"); !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			if after := f.state(t); after != before {
				t.Fatalf("state %s, was %s", after, before)
			}
			if st := f.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID); st != ApprovalPending {
				t.Fatalf("state %s", st)
			}
		})
	}
}

// TestApprovalCountDifferenceOtherBox: counting another cash box changes
// nothing of the waiting count, which is confirmed.
func TestApprovalCountDifferenceOtherBox(t *testing.T) {
	f := newCountFixture(t, true)
	a := f.request(t, "2026-11-25", 4_900)
	f.save(t, f.till, "2026-11-25", 5_000, nil, nil)
	if _, err := f.s.ConfirmApproval(context.Background(), a.ID, a.PayloadSHA256, "sub-zweite"); err != nil {
		t.Fatal(err)
	}
}

// TestApprovalCountDifferenceDecided: same person, another payload,
// expiry, withdrawal and decline hold; a confirmation racing a withdrawal
// or another confirmation has one winner and saves the count once only if
// a confirmation wins (F4d-vii AK 7).
func TestApprovalCountDifferenceDecided(t *testing.T) {
	ctx := context.Background()
	f := newCountFixture(t, true)
	a := f.request(t, "2026-11-25", 4_900)
	for _, tc := range []struct {
		sub, sum string
		want     error
	}{
		{"sub-kasse", a.PayloadSHA256, ErrSamePerson},
		{"", a.PayloadSHA256, ErrSamePerson},
		{"sub-zweite", strings.Repeat("0", 64), ErrPayloadMismatch},
	} {
		if _, err := f.s.ConfirmApproval(ctx, a.ID, tc.sum, tc.sub); !errors.Is(err, tc.want) {
			t.Errorf("%q: %v, want %v", tc.sub, err, tc.want)
		}
	}
	start := f.s.now()
	f.clock.set(start.AddDate(0, 0, 7))
	if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-zweite"); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
	f.clock.set(start)
	for _, tc := range []struct{ sub, state string }{{"sub-kasse", ApprovalWithdrawn}, {"sub-zweite", ApprovalDeclined}} {
		r := f.request(t, "2026-11-25", 4_900)
		got, err := f.s.CancelApproval(ctx, r.ID, tc.sub)
		if err != nil || got.State != tc.state {
			t.Fatalf("%s: %+v %v", tc.sub, got, err)
		}
		if _, err := f.s.ConfirmApproval(ctx, r.ID, r.PayloadSHA256, "sub-zweite"); !errors.Is(err, ErrApprovalClosed) {
			t.Fatal(err)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM cash_counts`) + f.count(t, `SELECT count(*) FROM entries`); n != 0 {
		t.Fatalf("%d rows", n)
	}

	// Every pass has a fresh database and checks the invariant on its
	// own: exactly one winner, its state, and one count only for a
	// confirmation.
	for _, second := range []string{"withdraw", "confirm"} {
		for round := range 3 {
			raceCountDifference(t, second, round)
		}
	}
}

func raceCountDifference(t *testing.T, second string, round int) {
	t.Helper()
	ctx := context.Background()
	f := newCountFixture(t, true)
	a := f.request(t, "2026-11-25", 4_900)
	name := fmt.Sprintf("%s/%d", second, round)
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, 2)
	run := func(i int, fn func() error) {
		defer wg.Done()
		<-start
		errs[i] = fn()
	}
	wg.Add(2)
	go run(0, func() error { _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); return err })
	go run(1, func() error {
		if second == "withdraw" {
			_, err := f.s.CancelApproval(ctx, a.ID, "sub-kasse")
			return err
		}
		_, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-zweite")
		return err
	})
	close(start)
	wg.Wait()
	winner := -1
	for i, err := range errs {
		switch {
		case err == nil:
			if winner >= 0 {
				t.Fatalf("%s: both succeeded", name)
			}
			winner = i
		case !errors.Is(err, ErrApprovalClosed):
			t.Fatalf("%s: %v", name, err)
		}
	}
	if winner < 0 {
		t.Fatalf("%s: no winner: %v", name, errs)
	}
	want, wantEffect := ApprovalConfirmed, 1
	if winner == 1 && second == "withdraw" {
		want, wantEffect = ApprovalWithdrawn, 0
	}
	state := f.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID)
	counts, entries := f.count(t, `SELECT count(*) FROM cash_counts`), f.count(t, `SELECT count(*) FROM entries`)
	if state != want || counts != wantEffect || entries != wantEffect {
		t.Fatalf("%s: winner %d, state %s (want %s), %d counts, %d entries (want %d)", name, winner, state, want, counts, entries, wantEffect)
	}
}

// TestCountDifferencePayloadBound: a stored payload whose numbers do not
// give its count is refused and leaves it pending.
func TestCountDifferencePayloadBound(t *testing.T) {
	f := newCountFixture(t, true)
	a := f.request(t, "2026-11-25", 4_900)
	var p countDifferencePayload
	if err := json.Unmarshal(a.Payload, &p); err != nil {
		t.Fatal(err)
	}
	p.DiffCents = -50
	err := inTx(context.Background(), f.s.db, func(tx *sql.Tx) error {
		return f.s.applyCountDifference(context.Background(), tx, p, "sub-kasse")
	})
	if !errors.Is(err, errOtherObject) || f.count(t, `SELECT count(*) FROM cash_counts`) != 0 {
		t.Fatalf("%v", err)
	}
}
