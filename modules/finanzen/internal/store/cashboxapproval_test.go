package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// TestMigrateToApprovalsCashBox: a database with approvals of every
// older action in every state migrates to the cash box actions without
// losing a row; checks, indexes and triggers of 0018 still hold, the new
// actions are bound to their object (F4d-viii AK 1).
func TestMigrateToApprovalsCashBox(t *testing.T) {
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
		if strings.HasSuffix(n, "_approvals_cash_box.sql") {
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
		t.Fatal("no migration *_approvals_cash_box.sql")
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
	reverse := func(id string) string {
		return `{"action":"REVERSE","entry_id":"` + id + `","booked_on":"2026-11-25","reason":"Doppelt"}`
	}
	closeYear := func(year string) string {
		return `{"action":"CLOSE_YEAR","year":` + year + `,"checklist_sha256":"` + hash + `","bank":[],"corrections":[]}`
	}
	off := `{"action":"FOUR_EYES_OFF"}`
	// Every older action in every state, one object per row.
	var stmts []string
	var ids []string
	for i, state := range ApprovalStates {
		for _, action := range []string{ActionReverse, ActionCloseYear, ActionFourEyesOff} {
			id := NewUUID()
			ids = append(ids, id)
			switch action {
			case ActionReverse:
				e := NewUUID()
				stmts = append(stmts, insert(id, action, e, reverse(e)))
			case ActionCloseYear:
				year := fmt.Sprint(2020 + i)
				stmts = append(stmts, insert(id, action, year, closeYear(year)))
			default:
				// One FOUR_EYES_OFF may be pending at a time: decide the
				// earlier ones first.
				stmts = append(stmts, insert(id, action, "settings", off))
			}
			if state != ApprovalPending {
				by := "NULL"
				if state == ApprovalConfirmed || state == ApprovalDeclined {
					by = "'sub-b'"
				}
				stmts = append(stmts, decide(id, state, by))
			}
		}
	}
	// The pending FOUR_EYES_OFF goes last, after the decided ones.
	var pendingOff []string
	var rest []string
	for i, q := range stmts {
		if strings.Contains(q, "'FOUR_EYES_OFF'") && i+1 < len(stmts) && !strings.HasPrefix(strings.TrimSpace(stmts[i+1]), "UPDATE") {
			pendingOff = append(pendingOff, q)
			continue
		}
		rest = append(rest, q)
	}
	for _, q := range append(append([]string{`INSERT INTO settings (id, created_at, four_eyes) VALUES (1, '2025-01-01T00:00:00.000000Z', 1)`}, rest...),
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
	var states, actions int
	if err := db.QueryRow(`SELECT count(DISTINCT state), count(DISTINCT action) FROM approvals`).Scan(&states, &actions); err != nil || states != 5 || actions != 3 {
		t.Fatalf("%d states, %d actions before: %v", states, actions, err)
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
	if n := f.count(t, `SELECT count(*) FROM approvals`); n != len(ids) {
		t.Fatalf("%d rows, want %d", n, len(ids))
	}
	for _, want := range []string{"approvals_pending", "approvals_state", "approvals_requested_by_sub", "approvals_decided_by_sub",
		"approvals_insert", "approvals_immutable", "approvals_retained"} {
		if n := f.count(t, `SELECT count(*) FROM sqlite_schema WHERE name = ? AND tbl_name = 'approvals'`, want); n != 1 {
			t.Errorf("%s missing", want)
		}
	}

	box := NewUUID()
	open := func(code, payloadCode string) string {
		return `{"action":"OPEN_CASH_BOX","code":"` + payloadCode + `","name":"Fest","default_area":"WGB","from_account_id":"","amount_cents":0,"booked_on":"2026-11-25"}`
	}
	closeBox := func(account string) string {
		return `{"action":"CLOSE_CASH_BOX","account_id":"` + account + `","to_account_id":"x","day":"2026-11-25","count_id":"c","amount_cents":0}`
	}
	pendingReverse := f.str(t, `SELECT id FROM approvals WHERE action = 'REVERSE' AND state = 'PENDING'`)
	confirmed := f.str(t, `SELECT id FROM approvals WHERE action = 'CLOSE_YEAR' AND state = 'CONFIRMED'`)
	a1, a2, a3 := NewUUID(), NewUUID(), NewUUID()
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"open with another code in the payload", insert(a1, ActionOpenCashBox, "F1", open("F1", "F2")), false},
		{"open with a code as number", insert(a1, ActionOpenCashBox, "F1", strings.Replace(open("F1", "F1"), `"F1"`, `1`, 1)), false},
		{"open with a lower case code", insert(a1, ActionOpenCashBox, "f1", open("f1", "f1")), false},
		{"open with a code too long", insert(a1, ActionOpenCashBox, "F12345", open("F12345", "F12345")), false},
		{"open with a code of a digit first", insert(a1, ActionOpenCashBox, "1F", open("1F", "1F")), false},
		{"open decided at once", strings.Replace(insert(a1, ActionOpenCashBox, "F1", open("F1", "F1")), "'PENDING'", "'CONFIRMED'", 1), false},
		{"open", insert(a1, ActionOpenCashBox, "F1", open("F1", "F1")), true},
		{"second open of the code", insert(a2, ActionOpenCashBox, "F1", open("F1", "F1")), false},
		{"close another account", insert(a2, ActionCloseCashBox, box, closeBox(NewUUID())), false},
		{"close without account", insert(a2, ActionCloseCashBox, box, `{"action":"CLOSE_CASH_BOX"}`), false},
		{"close a short object", insert(a2, ActionCloseCashBox, "F1", closeBox("F1")), false},
		{"close", insert(a2, ActionCloseCashBox, box, closeBox(box)), true},
		{"second close of the account", insert(a3, ActionCloseCashBox, box, closeBox(box)), false},
		{"open object changed", `UPDATE approvals SET object_id = 'F2' WHERE id = '` + a1 + `'`, false},
		{"confirm open by the same sub", decide(a1, ApprovalConfirmed, "'sub-a'"), false},
		{"confirm open", decide(a1, ApprovalConfirmed, "'sub-b'"), true},
		{"open again after the decision", insert(a3, ActionOpenCashBox, "F1", open("F1", "F1")), true},
		{"pending reversal changed", `UPDATE approvals SET payload_sha256 = '` + strings.Repeat("b", 64) + `' WHERE id = '` + pendingReverse + `'`, false},
		{"confirmed deleted", `DELETE FROM approvals WHERE id = '` + confirmed + `'`, false},
		{"unknown action", insert(NewUUID(), "OPEN_CASH", "F1", `{"action":"OPEN_CASH"}`), false},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// cashBoxApprovalFixture is festFixture with four eyes on.
func cashBoxApprovalFixture(t *testing.T) festFixture {
	t.Helper()
	f := newFestFixture(t)
	f.setFourEyes(t, true)
	return f
}

// approvalState is state with the approvals.
func (f festFixture) approvalState(t *testing.T) string {
	t.Helper()
	return f.state(t) + fmt.Sprint(" ", f.count(t, `SELECT count(*) FROM approvals`), f.count(t, `SELECT count(*) FROM cash_box_closings`),
		f.count(t, `SELECT count(*) FROM approvals WHERE state = 'PENDING'`))
}

func (f festFixture) requestOpen(t *testing.T, in FestkasseInput, sub string) Approval {
	t.Helper()
	a, err := f.s.RequestOpenFestkasse(context.Background(), in, sub)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// TestApprovalOpenCashBox: with four eyes on, opening changes nothing
// and answers ErrFourEyes; a request checks like the opening, leaves no
// account, entry or number behind, and the confirmation by another
// account opens from the payload as the requesting one (F4d-viii AK 3, 4).
func TestApprovalOpenCashBox(t *testing.T) {
	ctx := context.Background()
	f := cashBoxApprovalFixture(t)
	in := FestkasseInput{Code: "F1", Name: "  Sommerfest <A> ", FromAccountID: f.bank, AmountCents: 20_000, BookedOn: "2026-06-13"}
	before := f.approvalState(t)
	if _, err := f.s.OpenFestkasse(ctx, in, "sub-kasse"); !errors.Is(err, ErrFourEyes) {
		t.Fatal(err)
	}
	if after := f.approvalState(t); after != before {
		t.Fatalf("state %s, was %s", after, before)
	}
	a := f.requestOpen(t, in, "sub-kasse")
	want := `{"action":"OPEN_CASH_BOX","code":"F1","name":"Sommerfest \u003cA\u003e","default_area":"WGB","from_account_id":"` + f.bank +
		`","amount_cents":20000,"booked_on":"2026-06-13"}`
	if a.Action != ActionOpenCashBox || a.ObjectID != "F1" || string(a.Payload) != want || a.State != ApprovalPending || a.CashBox != "F1" ||
		len(a.Accounts()) != 0 {
		t.Fatalf("%+v\n%s\n%s", a, a.Payload, want)
	}
	if n := f.count(t, `SELECT count(*) FROM accounts WHERE code = 'F1'`); n != 0 {
		t.Fatal("account created")
	}
	if n := f.count(t, `SELECT count(*) FROM entries`); n != 0 {
		t.Fatalf("%d entries", n)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'REQUESTED' AND sub = 'sub-kasse' AND object_id = '` + a.ID + `'`: 1,
		`SELECT count(*) FROM audit_log WHERE action IN ('ACCOUNT_CHANGED', 'ENTRY_BOOKED') AND sub = 'sub-kasse'`:                               0,
	} {
		if n := f.count(t, q); n != want {
			t.Errorf("%s: %d, want %d", q, n, want)
		}
	}
	// The dry run used no document number: the next entry of the bank is
	// its first.
	if e := f.book(t, f.income(f.bank, "2026-06-13", 30_000)); e[0].DocNo != "B-2026-0001" {
		t.Fatalf("doc no %s", e[0].DocNo)
	}
	if _, err := f.s.RequestOpenFestkasse(ctx, FestkasseInput{Code: "F1", Name: "Anders", BookedOn: "2026-06-13"}, "sub-other"); !errors.Is(err, ErrApprovalPending) {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sub, sum string
		want     error
	}{
		{"sub-kasse", a.PayloadSHA256, ErrSamePerson},
		{"", a.PayloadSHA256, ErrSamePerson},
		{"sub-vorstand", strings.Repeat("0", 64), ErrPayloadMismatch},
	} {
		if _, err := f.s.ConfirmApproval(ctx, a.ID, tc.sum, tc.sub); !errors.Is(err, tc.want) {
			t.Errorf("%q: %v, want %v", tc.sub, err, tc.want)
		}
	}
	got, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand")
	if err != nil || got.State != ApprovalConfirmed || got.CashBox != "F1" {
		t.Fatalf("%+v %v", got, err)
	}
	box := f.str(t, `SELECT id FROM accounts WHERE code = 'F1'`)
	for q, want := range map[string]int{
		`SELECT count(*) FROM accounts WHERE code = 'F1' AND name = 'Sommerfest <A>' AND cash_mode = 'OPEN_TILL' AND default_area = 'WGB'
			AND active = 1 AND created_by_sub = 'sub-kasse'`: 1,
		`SELECT count(*) FROM audit_log WHERE action = 'ACCOUNT_CHANGED' AND detail = 'CREATED' AND object_id = '` + box + `' AND sub = 'sub-kasse'`: 1,
		`SELECT count(*) FROM entries WHERE text = 'Wechselgeld Sommerfest <A>' AND created_by_sub = 'sub-kasse'`:                                    2,
		`SELECT count(*) FROM entries WHERE doc_no IN ('B-2026-0002', 'F1-2026-0001')`:                                                               2,
		// The income booked above and both halves of the change money.
		`SELECT count(*) FROM audit_log WHERE action = 'ENTRY_BOOKED' AND sub = 'sub-kasse'`:                         3,
		`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'CONFIRMED' AND sub = 'sub-vorstand'`: 1,
	} {
		if n := f.count(t, q); n != want {
			t.Errorf("%s: %d, want %d", q, n, want)
		}
	}
	if chain, err := f.s.VerifyChain(ctx, 2026); err != nil || chain.State != ChainComplete {
		t.Fatalf("%+v %v", chain, err)
	}
	if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrApprovalClosed) {
		t.Fatalf("second confirmation: %v", err)
	}
}

// TestApprovalOpenCashBoxRefused: a request that could not open fails at
// once with the error of the opening and leaves nothing behind (F4d-viii
// AK 3).
func TestApprovalOpenCashBoxRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		prep func(t *testing.T, f festFixture) FestkasseInput
		want error
	}{
		{"code taken", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "K", Name: "Fest", FromAccountID: f.bank, AmountCents: 100, BookedOn: "2026-06-13"}
		}, ErrCodeExists},
		{"cash negative", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: f.cash, AmountCents: 1, BookedOn: "2026-06-13"}
		}, ErrCashNegative},
		{"year closed", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: f.bank, AmountCents: 100, BookedOn: "2025-12-31"}
		}, ErrYearClosed},
		{"source inactive", func(t *testing.T, f festFixture) FestkasseInput {
			off := false
			f.withoutFourEyes(t, func() error {
				_, err := f.s.PatchAccount(context.Background(), f.bank, AccountPatch{Active: Opt[bool]{Set: true, Value: &off}}, "sub-setup")
				return err
			})
			return FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: f.bank, AmountCents: 100, BookedOn: "2026-06-13"}
		}, ErrAccountInactive},
		{"restore unconfirmed", func(t *testing.T, f festFixture) FestkasseInput {
			f.restored(t)
			return FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: f.bank, AmountCents: 100, BookedOn: "2026-06-13"}
		}, ErrRestoreUnconfirmed},
		{"bad code", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "f1", Name: "Fest", FromAccountID: f.bank, AmountCents: 100, BookedOn: "2026-06-13"}
		}, ErrInvalid},
		{"day in the future", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: f.bank, AmountCents: 100, BookedOn: "2026-06-14"}
		}, ErrInvalid},
		{"amount without source", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "F1", Name: "Fest", AmountCents: 100, BookedOn: "2026-06-13"}
		}, ErrInvalid},
		{"pending already", func(t *testing.T, f festFixture) FestkasseInput {
			in := FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: f.bank, AmountCents: 100, BookedOn: "2026-06-13"}
			f.requestOpen(t, in, "sub-kasse")
			return in
		}, ErrApprovalPending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := cashBoxApprovalFixture(t)
			in := tc.prep(t, f)
			before := f.approvalState(t)
			if _, err := f.s.RequestOpenFestkasse(context.Background(), in, "sub-kasse"); !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			if after := f.approvalState(t); after != before {
				t.Fatalf("state %s, was %s", after, before)
			}
		})
	}
}

// TestApprovalOpenCashBoxChanged: a code taken or a source that no longer
// covers the amount between request and confirmation answers with the
// error of the opening, rolls back and leaves the approval PENDING
// (F4d-viii AK 4).
func TestApprovalOpenCashBoxChanged(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, f festFixture)
		want   error
	}{
		{"code taken", func(t *testing.T, f festFixture) {
			f.withoutFourEyes(t, func() error {
				_, err := f.s.CreateAccount(context.Background(), AccountInput{Code: "F1", Name: "Andere", Kind: KindCash, CashMode: ptr(CashLedger)},
					"sub-setup")
				return err
			})
		}, ErrCodeExists},
		{"source short", func(t *testing.T, f festFixture) {
			f.book(t, f.expense(f.cash, "2026-06-13", 15_000))
		}, ErrCashNegative},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := cashBoxApprovalFixture(t)
			f.book(t, f.income(f.cash, "2026-06-13", 20_000))
			a := f.requestOpen(t, FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: f.cash, AmountCents: 10_000, BookedOn: "2026-06-13"}, "sub-kasse")
			tc.change(t, f)
			before := f.approvalState(t)
			if _, err := f.s.ConfirmApproval(context.Background(), a.ID, a.PayloadSHA256, "sub-vorstand"); !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			if after := f.approvalState(t); after != before {
				t.Fatalf("state %s, was %s", after, before)
			}
			if st := f.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID); st != ApprovalPending {
				t.Fatalf("state %s", st)
			}
		})
	}
}

// closeBoxFixture is cashBoxApprovalFixture with the open till F1 (200 €
// change money) counted on 2026-06-13 with 500 €.
func closeBoxFixture(t *testing.T) (festFixture, string) {
	t.Helper()
	f := newFestFixture(t)
	box := f.open(t, "F1", 20_000, "2026-06-13").Account.ID
	f.countAt(t, box, "2026-06-13", 50_000)
	f.setFourEyes(t, true)
	return f, box
}

func (f festFixture) requestCloseBox(t *testing.T, box, to, day, sub string) Approval {
	t.Helper()
	a, err := f.s.RequestCloseCashBox(context.Background(), box, to, day, sub)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// TestApprovalCloseCashBox: with four eyes on, closing changes nothing
// and answers ErrFourEyes; the request names the last count and the
// balance, the box stays active; the confirmation by another account
// books back, marks the closing and deactivates as the requesting one
// (F4d-viii AK 5, 6).
func TestApprovalCloseCashBox(t *testing.T) {
	ctx := context.Background()
	f, box := closeBoxFixture(t)
	count := f.str(t, `SELECT id FROM cash_counts WHERE account_id = ?`, box)
	before := f.approvalState(t)
	if _, err := f.s.CloseCashBox(ctx, box, f.bank, "2026-06-13", "sub-kasse"); !errors.Is(err, ErrFourEyes) {
		t.Fatal(err)
	}
	if after := f.approvalState(t); after != before {
		t.Fatalf("state %s, was %s", after, before)
	}
	a := f.requestCloseBox(t, box, f.bank, "2026-06-13", "sub-kasse")
	want := `{"action":"CLOSE_CASH_BOX","account_id":"` + box + `","to_account_id":"` + f.bank + `","day":"2026-06-13","count_id":"` + count +
		`","amount_cents":50000}`
	if a.Action != ActionCloseCashBox || a.ObjectID != box || string(a.Payload) != want || a.CashBox != "F1" || len(a.Accounts()) != 0 {
		t.Fatalf("%+v\n%s\n%s", a, a.Payload, want)
	}
	if p, err := f.s.CountPreview(ctx, box, "2026-06-13"); err != nil || p.BookCents != 50_000 {
		t.Fatalf("%+v %v", p, err)
	}
	if n := f.count(t, `SELECT count(*) FROM accounts WHERE id = ? AND active = 1`, box); n != 1 {
		t.Fatal("deactivated")
	}
	if _, err := f.s.RequestCloseCashBox(ctx, box, f.cash, "2026-06-13", "sub-other"); !errors.Is(err, ErrApprovalPending) {
		t.Fatal(err)
	}
	if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-kasse"); !errors.Is(err, ErrSamePerson) {
		t.Fatal(err)
	}
	got, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand")
	if err != nil || got.State != ApprovalConfirmed || got.CashBox != "F1" {
		t.Fatalf("%+v %v", got, err)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM accounts WHERE id = '` + box + `' AND active = 0`:                                                                             1,
		`SELECT count(*) FROM cash_box_closings WHERE account_id = '` + box + `' AND closed_on = '2026-06-13'`:                                              1,
		`SELECT count(*) FROM entries WHERE account_id = '` + box + `' AND kind = 'TRANSFER_OUT' AND amount_cents = 50000 AND created_by_sub = 'sub-kasse'`: 1,
		`SELECT count(*) FROM audit_log WHERE action = 'ACCOUNT_CHANGED' AND detail = 'DEACTIVATED' AND object_id = '` + box + `' AND sub = 'sub-kasse'`:    1,
		`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'CONFIRMED' AND sub = 'sub-vorstand'`:                                        1,
	} {
		if n := f.count(t, q); n != want {
			t.Errorf("%s: %d, want %d", q, n, want)
		}
	}
	if p, err := f.s.CountPreview(ctx, box, "2026-06-13"); err != nil || p.BookCents != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if chain, err := f.s.VerifyChain(ctx, 2026); err != nil || chain.State != ChainComplete {
		t.Fatalf("%+v %v", chain, err)
	}
}

// TestApprovalCloseCashBoxRefused: a request that could not close fails
// at once with the error of the closing and changes nothing (F4d-viii
// AK 5).
func TestApprovalCloseCashBoxRefused(t *testing.T) {
	type call struct{ id, to, day string }
	for _, tc := range []struct {
		name string
		prep func(t *testing.T, f festFixture, box string) call
		want error
	}{
		{"not counted on the day", func(t *testing.T, f festFixture, box string) call {
			f.clock.set(noon("2026-06-14"))
			return call{box, f.bank, "2026-06-14"}
		}, ErrNotCounted},
		{"entry after the count", func(t *testing.T, f festFixture, box string) call {
			f.book(t, f.income(box, "2026-06-13", 500))
			return call{box, f.bank, "2026-06-13"}
		}, ErrCountStale},
		{"target counted later", func(t *testing.T, f festFixture, box string) call {
			f.clock.set(noon("2026-06-14"))
			f.countAt(t, f.cash, "2026-06-14", 0)
			return call{box, f.cash, "2026-06-13"}
		}, ErrTargetCounted},
		{"inactive box", func(t *testing.T, f festFixture, box string) call {
			off := false
			f.withoutFourEyes(t, func() error {
				_, err := f.s.PatchAccount(context.Background(), box, AccountPatch{Active: Opt[bool]{Set: true, Value: &off}}, "sub-setup")
				return err
			})
			return call{box, f.bank, "2026-06-13"}
		}, ErrAccountInactive},
		{"target is the box", func(t *testing.T, f festFixture, box string) call { return call{box, box, "2026-06-13"} }, ErrInvalid},
		{"bad day", func(t *testing.T, f festFixture, box string) call { return call{box, f.bank, "13.06.2026"} }, ErrInvalid},
		{"restore unconfirmed", func(t *testing.T, f festFixture, box string) call {
			f.restored(t)
			return call{box, f.bank, "2026-06-13"}
		}, ErrRestoreUnconfirmed},
		{"pending already", func(t *testing.T, f festFixture, box string) call {
			f.requestCloseBox(t, box, f.bank, "2026-06-13", "sub-kasse")
			return call{box, f.cash, "2026-06-13"}
		}, ErrApprovalPending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, box := closeBoxFixture(t)
			c := tc.prep(t, f, box)
			before := f.approvalState(t)
			_, err := f.s.RequestCloseCashBox(context.Background(), c.id, c.to, c.day, "sub-kasse")
			var target *TargetCountedError
			if !errors.Is(err, tc.want) && !(tc.want == ErrTargetCounted && errors.As(err, &target)) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			if after := f.approvalState(t); after != before {
				t.Fatalf("state %s, was %s", after, before)
			}
		})
	}
}

// ErrTargetCounted stands for *TargetCountedError in the tables of these
// tests.
var ErrTargetCounted = errors.New("test: target counted")

// TestApprovalCloseCashBoxNewYear: a request for a box whose count lies
// before a year with an opening balance of it fails with ErrCountNewYear.
func TestApprovalCloseCashBoxNewYear(t *testing.T) {
	base, c := clockFixture(t, noon("2026-12-31"), Options{})
	f := festFixture{fixture: base, clock: c}
	f.opening(t, f.bank, 2026, 100_000)
	box := f.open(t, "F1", 20_000, "2026-12-31").Account.ID
	f.countAt(t, box, "2026-12-31", 30_000)
	c.set(noon("2027-01-04"))
	f.openYear(t, 2027)
	f.opening(t, box, 2027, 0)
	f.setFourEyes(t, true)
	before := f.approvalState(t)
	if _, err := f.s.RequestCloseCashBox(context.Background(), box, f.bank, "2026-12-31", "sub-kasse"); !errors.Is(err, ErrCountNewYear) {
		t.Fatal(err)
	}
	if after := f.approvalState(t); after != before {
		t.Fatalf("state %s, was %s", after, before)
	}
}

// TestApprovalCloseCashBoxChanged: a new count on the day or another
// balance is ErrCashBoxChanged, an entry after the count that leaves the
// balance as it was ErrCountStale, a target counted later
// *TargetCountedError; each changes nothing and leaves the approval
// PENDING (F4d-viii AK 6).
func TestApprovalCloseCashBoxChanged(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, f festFixture, box string)
		want   error
	}{
		{"new count on the day", func(t *testing.T, f festFixture, box string) {
			f.countAt(t, box, "2026-06-13", 50_000)
		}, ErrCashBoxChanged},
		{"other balance on the day", func(t *testing.T, f festFixture, box string) {
			f.book(t, f.income(box, "2026-06-13", 500))
		}, ErrCashBoxChanged},
		{"entry on a later day", func(t *testing.T, f festFixture, box string) {
			f.clock.set(noon("2026-06-14"))
			f.book(t, f.income(box, "2026-06-14", 500))
		}, ErrCountStale},
		{"entries that cancel out on the day", func(t *testing.T, f festFixture, box string) {
			f.book(t, f.income(box, "2026-06-13", 500), f.expense(box, "2026-06-13", 500))
		}, ErrCountStale},
		{"target counted later", func(t *testing.T, f festFixture, box string) {
			f.clock.set(noon("2026-06-14"))
			f.countAt(t, f.cash, "2026-06-14", 0)
		}, ErrTargetCounted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, box := closeBoxFixture(t)
			a := f.requestCloseBox(t, box, f.cash, "2026-06-13", "sub-kasse")
			tc.change(t, f, box)
			before := f.approvalState(t)
			_, err := f.s.ConfirmApproval(context.Background(), a.ID, a.PayloadSHA256, "sub-vorstand")
			var target *TargetCountedError
			if !errors.Is(err, tc.want) && !(tc.want == ErrTargetCounted && errors.As(err, &target)) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			if after := f.approvalState(t); after != before {
				t.Fatalf("state %s, was %s", after, before)
			}
			if st := f.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID); st != ApprovalPending {
				t.Fatalf("state %s", st)
			}
		})
	}
}

// TestApprovalCashBoxDecided: both actions expire after 7 days, are
// withdrawn or declined, and a decided one is closed; a confirmation
// racing a withdrawal or another confirmation has exactly one winner and
// takes effect once only if a confirmation wins (F4d-viii AK 7).
func TestApprovalCashBoxDecided(t *testing.T) {
	ctx := context.Background()
	f, box := closeBoxFixture(t)
	request := func(action string) Approval {
		t.Helper()
		if action == ActionOpenCashBox {
			return f.requestOpen(t, FestkasseInput{Code: "F9", Name: "Fest", BookedOn: "2026-06-13"}, "sub-req")
		}
		return f.requestCloseBox(t, box, f.bank, "2026-06-13", "sub-req")
	}
	for _, action := range []string{ActionOpenCashBox, ActionCloseCashBox} {
		start := f.s.now()
		a := request(action)
		f.clock.set(start.AddDate(0, 0, 7))
		if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrExpired) {
			t.Fatalf("%s: %v", action, err)
		}
		f.clock.set(start)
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
	}
	if n := f.count(t, `SELECT count(*) FROM accounts WHERE code = 'F9' OR (id = ? AND active = 0)`, box); n != 0 {
		t.Fatalf("%d effects", n)
	}

	// Racing: confirm against withdraw, and two confirmations. Every pass
	// has a fresh database, so each one checks the invariant on its own:
	// exactly one winner, the state of the winner, and one effect only
	// for a confirmation.
	for _, action := range []string{ActionOpenCashBox, ActionCloseCashBox} {
		for _, second := range []string{"withdraw", "confirm"} {
			for round := range 3 {
				raceCashBoxApproval(t, action, second, round)
			}
		}
	}
}

func raceCashBoxApproval(t *testing.T, action, second string, round int) {
	t.Helper()
	ctx := context.Background()
	f, box := closeBoxFixture(t)
	var a Approval
	if action == ActionOpenCashBox {
		a = f.requestOpen(t, FestkasseInput{Code: "F9", Name: "Fest", BookedOn: "2026-06-13"}, "sub-req")
	} else {
		a = f.requestCloseBox(t, box, f.bank, "2026-06-13", "sub-req")
	}
	name := fmt.Sprintf("%s/%s/%d", action, second, round)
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
			_, err := f.s.CancelApproval(ctx, a.ID, "sub-req")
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
	var effect int
	if action == ActionOpenCashBox {
		effect = f.count(t, `SELECT count(*) FROM accounts WHERE code = 'F9'`)
	} else {
		effect = f.count(t, `SELECT count(*) FROM accounts WHERE id = ? AND active = 0`, box)
	}
	if state != want || effect != wantEffect {
		t.Fatalf("%s: winner %d, state %s (want %s), effect %d (want %d)", name, winner, state, want, effect, wantEffect)
	}
}
