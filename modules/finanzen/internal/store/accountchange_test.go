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

// TestMigrateToApprovalsAccountChange: a database with approvals of every
// older action in every state migrates to ACCOUNT_CHANGE without losing
// a row; indexes and triggers still hold, and the new action is bound to
// the code and a known field (F4d-vi AK 1). The migration is found by its
// name, not its number.
func TestMigrateToApprovalsAccountChange(t *testing.T) {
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
		if strings.HasSuffix(n, "_approvals_account_change.sql") {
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
		t.Fatal("no migration *_approvals_account_change.sql")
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
	// Every older action in every state, one object per row; the pending
	// FOUR_EYES_OFF goes in last, after the decided ones.
	var stmts, pendingOff []string
	for i, state := range ApprovalStates {
		for _, action := range []string{ActionReverse, ActionCloseYear, ActionFourEyesOff, ActionOpenCashBox, ActionCloseCashBox} {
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
			default:
				box := NewUUID()
				q = insert(id, action, box, `{"action":"CLOSE_CASH_BOX","account_id":"`+box+`","to_account_id":"x","day":"2026-11-25","count_id":"c","amount_cents":0}`)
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
		states != 5 || actions != 5 || n != 25 {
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
	change := func(code, payloadCode, field string) string {
		return `{"action":"ACCOUNT_CHANGE","code":"` + payloadCode + `","account_id":null,"field":` + field +
			`,"year":null,"before":null,"after":{},"balance_cents":null}`
	}
	pendingOpen := f.str(t, `SELECT id FROM approvals WHERE action = 'OPEN_CASH_BOX' AND state = 'PENDING'`)
	confirmed := f.str(t, `SELECT id FROM approvals WHERE action = 'CLOSE_CASH_BOX' AND state = 'CONFIRMED'`)
	a1, a2 := NewUUID(), NewUUID()
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"another code in the payload", insert(a1, ActionAccountChange, "K2", change("K2", "K3", `"CREATE"`)), false},
		{"lower case code", insert(a1, ActionAccountChange, "k2", change("k2", "k2", `"CREATE"`)), false},
		{"code too long", insert(a1, ActionAccountChange, "K12345", change("K12345", "K12345", `"CREATE"`)), false},
		{"unknown field", insert(a1, ActionAccountChange, "K2", change("K2", "K2", `"NAME"`)), false},
		{"field as number", insert(a1, ActionAccountChange, "K2", change("K2", "K2", `1`)), false},
		{"field missing", insert(a1, ActionAccountChange, "K2", `{"action":"ACCOUNT_CHANGE","code":"K2"}`), false},
		{"decided at once", strings.Replace(insert(a1, ActionAccountChange, "K2", change("K2", "K2", `"CREATE"`)), "'PENDING'", "'CONFIRMED'", 1), false},
		{"create", insert(a1, ActionAccountChange, "K2", change("K2", "K2", `"CREATE"`)), true},
		{"second change of the code", insert(a2, ActionAccountChange, "K2", change("K2", "K2", `"ACTIVE"`)), false},
		{"another code", insert(a2, ActionAccountChange, "K3", change("K3", "K3", `"OPENING"`)), true},
		{"object changed", `UPDATE approvals SET object_id = 'K4' WHERE id = '` + a1 + `'`, false},
		{"confirm by the same sub", decide(a1, ApprovalConfirmed, "'sub-a'"), false},
		{"confirm", decide(a1, ApprovalConfirmed, "'sub-b'"), true},
		{"pending opening changed", `UPDATE approvals SET payload_sha256 = '` + strings.Repeat("b", 64) + `' WHERE id = '` + pendingOpen + `'`, false},
		{"confirmed deleted", `DELETE FROM approvals WHERE id = '` + confirmed + `'`, false},
		{"unknown action", insert(NewUUID(), "ACCOUNT", "K5", `{"action":"ACCOUNT"}`), false},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// accountFixture is festFixture with an opening balance of the cash box,
// a second cash box K2 with open till and four eyes on as asked.
type accountFixture struct {
	festFixture
	k2 string
}

func newAccountFixture(t *testing.T, fourEyes bool) accountFixture {
	t.Helper()
	ctx := context.Background()
	f := accountFixture{festFixture: newFestFixture(t)}
	if _, err := f.s.SetOpening(ctx, f.cash, 2026, 10_000, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	k2, err := f.s.CreateAccount(ctx, AccountInput{Code: "K2", Name: "Kiosk", Kind: KindCash, CashMode: ptr(CashOpenTill)}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	f.k2 = k2.ID
	if _, _, err := f.s.SetSubCash(ctx, f.k2, []string{"kiosk"}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	if fourEyes {
		f.setFourEyes(t, true)
	}
	return f
}

// accounts is the state of every account, its roles and opening
// balances, and of the approvals: what a change could touch.
func (f accountFixture) accounts(t *testing.T) string {
	t.Helper()
	return f.str(t, `SELECT group_concat(r, '|') FROM (
			SELECT concat_ws(',', code, name, cash_mode, default_area, iban_last4, active) AS r FROM accounts
			UNION ALL SELECT concat_ws(',', account_id, role_id) FROM sub_cash_roles
			UNION ALL SELECT concat_ws(',', account_id, year, amount_cents, source) FROM opening_balances
			UNION ALL SELECT concat_ws(',', action, object_id, state) FROM approvals ORDER BY 1)`) +
		fmt.Sprint(" audit ", f.count(t, `SELECT count(*) FROM audit_log`))
}

// accountCall is one way to change an account in the store.
type accountCall struct {
	name string
	call func(f accountFixture) error
	// gated: with four eyes on the store answers ErrFourEyes and changes
	// nothing; otherwise the change takes effect at once.
	gated bool
	// none: the call changes nothing even without four eyes.
	none bool
	// prep, if set, readies the fixture before the call.
	prep func(t *testing.T, f accountFixture)
}

// inactive readies a fixture with the account of id deactivated, without
// four eyes.
func inactive(id func(f accountFixture) string) func(t *testing.T, f accountFixture) {
	return func(t *testing.T, f accountFixture) {
		t.Helper()
		f.withoutFourEyes(t, func() error {
			_, err := f.s.PatchAccount(context.Background(), id(f), AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}}, "sub-setup")
			return err
		})
	}
}

func accountCalls() []accountCall {
	ctx := context.Background()
	patch := func(id func(f accountFixture) string, p AccountPatch) func(f accountFixture) error {
		return func(f accountFixture) error {
			_, err := f.s.PatchAccount(ctx, id(f), p, "sub-kasse")
			return err
		}
	}
	cash := func(f accountFixture) string { return f.cash }
	bank := func(f accountFixture) string { return f.bank }
	return []accountCall{
		{name: "create bank", gated: true, call: func(f accountFixture) error {
			_, err := f.s.CreateAccount(ctx, AccountInput{Code: "B2", Name: "Tagesgeld", Kind: KindBank}, "sub-kasse")
			return err
		}},
		{name: "create cash ledger", gated: true, call: func(f accountFixture) error {
			_, err := f.s.CreateAccount(ctx, AccountInput{Code: "K3", Name: "Kasse", Kind: KindCash, CashMode: ptr(CashLedger)}, "sub-kasse")
			return err
		}},
		{name: "create open till", gated: true, call: func(f accountFixture) error {
			_, err := f.s.CreateAccount(ctx, AccountInput{Code: "K3", Name: "Kasse", Kind: KindCash, CashMode: ptr(CashOpenTill)}, "sub-kasse")
			return err
		}},
		{name: "deactivate cash", gated: true, call: patch(cash, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}})},
		{name: "deactivate bank", gated: true, call: patch(bank, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}})},
		{name: "deactivate with an unchanged name", gated: true, call: patch(cash, AccountPatch{Name: Opt[string]{Set: true, Value: ptr("Barkasse")},
			Active: Opt[bool]{Set: true, Value: ptr(false)}})},
		{name: "reactivate cash", gated: true, prep: inactive(cash), call: patch(cash, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(true)}})},
		{name: "reactivate open till", gated: true, prep: inactive(func(f accountFixture) string { return f.k2 }),
			call: patch(func(f accountFixture) string { return f.k2 }, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(true)}})},
		{name: "reactivate bank", gated: true, prep: inactive(bank), call: patch(bank, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(true)}})},
		{name: "cash mode", gated: true, call: patch(cash, AccountPatch{CashMode: Opt[string]{Set: true, Value: ptr(CashOpenTill)}})},
		{name: "sub cash", gated: true, call: func(f accountFixture) error {
			_, _, err := f.s.SetSubCash(ctx, f.cash, []string{"kasse"}, "sub-kasse")
			return err
		}},
		{name: "sub cash removed", gated: true, call: func(f accountFixture) error {
			_, _, err := f.s.SetSubCash(ctx, f.k2, []string{}, "sub-kasse")
			return err
		}},
		{name: "opening changed", gated: true, call: func(f accountFixture) error {
			_, err := f.s.SetOpening(ctx, f.cash, 2026, 12_000, "sub-kasse")
			return err
		}},
		{name: "opening new", gated: true, call: func(f accountFixture) error {
			_, err := f.s.SetOpening(ctx, f.bank, 2026, 50_000, "sub-kasse")
			return err
		}},
		{name: "name", call: patch(cash, AccountPatch{Name: Opt[string]{Set: true, Value: ptr("Handkasse")}})},
		{name: "default area", call: patch(cash, AccountPatch{DefaultArea: Opt[string]{Set: true, Value: ptr("WGB")}})},
		{name: "iban digits", call: patch(bank, AccountPatch{IBANLast4: Opt[string]{Set: true, Value: ptr("1234")}})},
		{name: "cash mode unchanged with a name", call: patch(cash, AccountPatch{Name: Opt[string]{Set: true, Value: ptr("Handkasse")},
			CashMode: Opt[string]{Set: true, Value: ptr(CashLedger)}})},
		{name: "active on an active account", none: true, call: patch(cash, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(true)}})},
		{name: "inactive on an inactive account", none: true, prep: inactive(bank), call: patch(bank, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}})},
		{name: "sub cash unchanged", none: true, call: func(f accountFixture) error {
			_, _, err := f.s.SetSubCash(ctx, f.k2, []string{"kiosk"}, "sub-kasse")
			return err
		}},
		{name: "opening unchanged", none: true, call: func(f accountFixture) error {
			_, err := f.s.SetOpening(ctx, f.cash, 2026, 10_000, "sub-kasse")
			return err
		}},
	}
}

// TestAccountChangeGated: every way the store changes an account. With
// four eyes on, each change of the table of F4d-vi answers ErrFourEyes
// and changes nothing, a free change takes effect at once; with four eyes
// off every change takes effect as before, without an approval (F4d-vi
// AK 2–7).
func TestAccountChangeGated(t *testing.T) {
	for _, on := range []bool{true, false} {
		for _, tc := range accountCalls() {
			name := fmt.Sprintf("four eyes %v/%s", on, tc.name)
			f := newAccountFixture(t, on)
			if tc.prep != nil {
				tc.prep(t, f)
			}
			before := f.accounts(t)
			err := tc.call(f)
			after := f.accounts(t)
			switch {
			case on && tc.gated:
				if !errors.Is(err, ErrFourEyes) || after != before {
					t.Errorf("%s: %v\n%s\n%s", name, err, before, after)
				}
			case tc.none:
				if err != nil || after != before {
					t.Errorf("%s: %v\n%s\n%s", name, err, before, after)
				}
			default:
				if err != nil || after == before {
					t.Errorf("%s: %v, changed %v", name, err, after != before)
				}
			}
			if n := f.count(t, `SELECT count(*) FROM approvals WHERE action = 'ACCOUNT_CHANGE'`); n != 0 {
				t.Errorf("%s: %d approvals", name, n)
			}
		}
	}
}

// TestAccountChangeMixed: with four eyes on, a patch that deactivates,
// reactivates or changes the cash mode and changes anything else is
// ErrInvalid (patch) and changes nothing; without four eyes it is allowed
// (F4d-vi AK 5, decision 6).
func TestAccountChangeMixed(t *testing.T) {
	ctx := context.Background()
	on := Opt[bool]{Set: true, Value: ptr(true)}
	for _, tc := range []struct {
		p        AccountPatch
		inactive bool
	}{
		{p: AccountPatch{CashMode: Opt[string]{Set: true, Value: ptr(CashOpenTill)}, Name: Opt[string]{Set: true, Value: ptr("Handkasse")}}},
		{p: AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}, DefaultArea: Opt[string]{Set: true, Value: ptr("WGB")}}},
		{p: AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}, CashMode: Opt[string]{Set: true, Value: ptr(CashOpenTill)}}},
		{p: AccountPatch{Active: on, CashMode: Opt[string]{Set: true, Value: ptr(CashOpenTill)}}, inactive: true},
		{p: AccountPatch{Active: on, Name: Opt[string]{Set: true, Value: ptr("Handkasse")}}, inactive: true},
		{p: AccountPatch{Active: on, IBANLast4: Opt[string]{Set: true, Value: nil}, DefaultArea: Opt[string]{Set: true, Value: ptr("WGB")}}, inactive: true},
	} {
		p := tc.p
		cash := func(f accountFixture) string { return f.cash }
		f := newAccountFixture(t, true)
		if tc.inactive {
			inactive(cash)(t, f)
		}
		before := f.accounts(t)
		if _, err := f.s.PatchAccount(ctx, f.cash, p, "sub-kasse"); !invalidPatch(err) {
			t.Errorf("%+v: %v", p, err)
		}
		if _, err := f.s.RequestPatchAccount(ctx, f.cash, p, "sub-kasse"); !invalidPatch(err) {
			t.Errorf("request %+v: %v", p, err)
		}
		if after := f.accounts(t); after != before {
			t.Errorf("%+v changed:\n%s\n%s", p, before, after)
		}
		off := newAccountFixture(t, false)
		if tc.inactive {
			inactive(cash)(t, off)
		}
		if _, err := off.s.PatchAccount(ctx, off.cash, p, "sub-kasse"); err != nil {
			t.Errorf("without four eyes %+v: %v", p, err)
		}
	}
}

// invalidPatch reports whether err is ErrInvalid with field patch.
func invalidPatch(err error) bool {
	return errors.Is(err, ErrInvalid) && strings.HasSuffix(err.Error(), ": patch")
}

// confirm confirms a as sub-vorstand.
func (f accountFixture) confirm(t *testing.T, a Approval) Approval {
	t.Helper()
	got, err := f.s.ConfirmApproval(context.Background(), a.ID, a.PayloadSHA256, "sub-vorstand")
	if err != nil {
		t.Fatal(err)
	}
	if got.State != ApprovalConfirmed {
		t.Fatalf("state %s", got.State)
	}
	return got
}

func (f accountFixture) mustCount(t *testing.T, want map[string]int) {
	t.Helper()
	for q, n := range want {
		if got := f.count(t, q); got != n {
			t.Errorf("%s: %d, want %d", q, got, n)
		}
	}
}

// TestApprovalCreateAccount: a request of a bank account and a cash box
// creates nothing and writes APPROVAL/REQUESTED only; code_exists,
// too_many_accounts and invalid come at once; a second request of the
// code is ErrApprovalPending; the confirmation creates the account as the
// requesting one (F4d-vi AK 3).
func TestApprovalCreateAccount(t *testing.T) {
	ctx := context.Background()
	f := newAccountFixture(t, true)
	before := f.accounts(t)
	audit := f.count(t, `SELECT count(*) FROM audit_log`)
	bank, err := f.s.RequestCreateAccount(ctx, AccountInput{Code: "B2", Name: " Tagesgeld ", Kind: KindBank, IBANLast4: ptr("4711")}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	want := `{"action":"ACCOUNT_CHANGE","code":"B2","account_id":null,"field":"CREATE","year":null,"before":null,` +
		`"after":{"code":"B2","name":"Tagesgeld","kind":"BANK","cash_mode":null,"default_area":null,"iban_last4":"4711"},"balance_cents":null,"open_balances":null}`
	if bank.Action != ActionAccountChange || bank.ObjectID != "B2" || string(bank.Payload) != want || len(bank.Accounts()) != 0 {
		t.Fatalf("%+v\n%s\n%s", bank, bank.Payload, want)
	}
	cash, err := f.s.RequestCreateAccount(ctx, AccountInput{Code: "K3", Name: "Kasse", Kind: KindCash, CashMode: ptr(CashLedger)}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM accounts WHERE code IN ('B2', 'K3')`); n != 0 {
		t.Fatal("created")
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log`); n != audit+2 {
		t.Fatalf("%d rows of the audit log, want %d", n, audit+2)
	}
	f.mustCount(t, map[string]int{`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'REQUESTED' AND sub = 'sub-kasse'`: 2})
	if before == f.accounts(t) {
		t.Fatal("no approval")
	}
	for _, tc := range []struct {
		in   AccountInput
		want error
	}{
		{AccountInput{Code: "K2", Name: "Doppelt", Kind: KindBank}, ErrCodeExists},
		{AccountInput{Code: "B2", Name: "Anders", Kind: KindBank}, ErrApprovalPending},
		{AccountInput{Code: "x", Name: "Klein", Kind: KindBank}, ErrInvalid},
		{AccountInput{Code: "B3", Name: "Bank", Kind: KindBank, CashMode: ptr(CashLedger)}, ErrInvalid},
	} {
		if _, err := f.s.RequestCreateAccount(ctx, tc.in, "sub-kasse"); !errors.Is(err, tc.want) {
			t.Errorf("%+v: %v, want %v", tc.in, err, tc.want)
		}
	}
	got := f.confirm(t, bank)
	if field, id := got.AccountChange(); field != FieldCreate || id != "" {
		t.Fatalf("%s %s", field, id)
	}
	f.confirm(t, cash)
	f.mustCount(t, map[string]int{
		`SELECT count(*) FROM accounts WHERE code = 'B2' AND name = 'Tagesgeld' AND iban_last4 = '4711' AND active = 1 AND created_by_sub = 'sub-kasse'`: 1,
		`SELECT count(*) FROM accounts WHERE code = 'K3' AND cash_mode = 'LEDGER' AND created_by_sub = 'sub-kasse'`:                                      1,
		`SELECT count(*) FROM audit_log WHERE action = 'ACCOUNT_CHANGED' AND detail = 'CREATED' AND sub = 'sub-kasse'`:                                   2,
	})

	// MaxAccounts is checked by the dry run, too.
	full := newAccountFixture(t, false)
	for i := full.count(t, `SELECT count(*) FROM accounts`); i < MaxAccounts; i++ {
		if _, err := full.s.CreateAccount(ctx, AccountInput{Code: fmt.Sprintf("X%d", i), Name: "Konto", Kind: KindBank}, "sub-setup"); err != nil {
			t.Fatal(err)
		}
	}
	full.setFourEyes(t, true)
	if _, err := full.s.RequestCreateAccount(ctx, AccountInput{Code: "Y", Name: "Zuviel", Kind: KindBank}, "sub-kasse"); !errors.Is(err, ErrTooManyAccounts) {
		t.Fatal(err)
	}
	// A code taken before the confirmation leaves it pending.
	f2 := newAccountFixture(t, true)
	a, err := f2.s.RequestCreateAccount(ctx, AccountInput{Code: "B9", Name: "Bank", Kind: KindBank}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	f2.withoutFourEyes(t, func() error {
		_, err := f2.s.CreateAccount(ctx, AccountInput{Code: "B9", Name: "Andere", Kind: KindBank}, "sub-setup")
		return err
	})
	if _, err := f2.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrCodeExists) {
		t.Fatal(err)
	}
	if s := f2.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID); s != ApprovalPending {
		t.Fatal(s)
	}
}

// TestApprovalDeactivate: a request holds the balance of the latest year
// and of every open year; an entry (also in an older open year) or
// another deactivation before the confirmation is ErrAccountChanged and
// leaves it pending; the confirmation deactivates as the requesting
// account (F4d-vi AK 4).
func TestApprovalDeactivate(t *testing.T) {
	ctx := context.Background()
	off := AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}}
	oneYear := `"balance_cents":10000,"open_balances":[{"year":2026,"balance_cents":10000}]}`
	for _, tc := range []struct {
		name     string
		twoYears bool
		change   func(t *testing.T, f accountFixture)
		want     error
	}{
		{"unchanged", false, func(*testing.T, accountFixture) {}, nil},
		{"entry", false, func(t *testing.T, f accountFixture) { f.book(t, f.income(f.cash, "2026-06-13", 500)) }, ErrAccountChanged},
		{"deactivated otherwise", false, func(t *testing.T, f accountFixture) {
			f.withoutFourEyes(t, func() error {
				_, err := f.s.PatchAccount(ctx, f.cash, off, "sub-setup")
				return err
			})
		}, ErrAccountChanged},
		{"two open years unchanged", true, func(*testing.T, accountFixture) {}, nil},
		{"entry in the older open year", true, func(t *testing.T, f accountFixture) { f.book(t, f.income(f.cash, "2026-06-13", 500)) }, ErrAccountChanged},
	} {
		f := newAccountFixture(t, true)
		want := `{"action":"ACCOUNT_CHANGE","code":"K","account_id":"` + f.cash + `","field":"ACTIVE","year":null,"before":true,"after":false,` + oneYear
		if tc.twoYears {
			// 2027 is open as well: the balance at the end of the latest
			// year does not see an entry in 2026, open_balances does.
			if _, err := f.s.db.Exec(`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2027, 'OPEN', '2026-06-13T00:00:00.000000Z')`); err != nil {
				t.Fatal(err)
			}
			want = `{"action":"ACCOUNT_CHANGE","code":"K","account_id":"` + f.cash + `","field":"ACTIVE","year":null,"before":true,"after":false,` +
				`"balance_cents":0,"open_balances":[{"year":2026,"balance_cents":10000},{"year":2027,"balance_cents":0}]}`
		}
		a, err := f.s.RequestPatchAccount(ctx, f.cash, off, "sub-kasse")
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if string(a.Payload) != want {
			t.Fatalf("%s\n%s", a.Payload, want)
		}
		if f.count(t, `SELECT active FROM accounts WHERE id = ?`, f.cash) != 1 {
			t.Fatal("deactivated")
		}
		tc.change(t, f)
		_, err = f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand")
		if !errors.Is(err, tc.want) {
			t.Fatalf("%s: %v, want %v", tc.name, err, tc.want)
		}
		if tc.want != nil {
			if s := f.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID); s != ApprovalPending {
				t.Fatalf("%s: %s", tc.name, s)
			}
			continue
		}
		f.mustCount(t, map[string]int{
			`SELECT count(*) FROM accounts WHERE id = '` + f.cash + `' AND active = 0`:                                         1,
			`SELECT count(*) FROM audit_log WHERE action = 'ACCOUNT_CHANGED' AND detail = 'DEACTIVATED' AND sub = 'sub-kasse'`: 1,
		})
	}
}

// TestApprovalReactivate: with four eyes on, reactivating a closed cash
// box changes nothing and asks for an ACCOUNT_CHANGE of ACTIVE (false →
// true, with the balance); a transfer to the box stays refused until the
// confirmation; another reactivation meanwhile is ErrAccountChanged; the
// confirmation reactivates as the requesting account (security review
// F4d-vi round 1).
func TestApprovalReactivate(t *testing.T) {
	ctx := context.Background()
	on := AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(true)}}
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, f accountFixture)
		want   error
	}{
		{"unchanged", func(*testing.T, accountFixture) {}, nil},
		{"reactivated otherwise", func(t *testing.T, f accountFixture) {
			f.withoutFourEyes(t, func() error {
				_, err := f.s.PatchAccount(ctx, f.k2, on, "sub-setup")
				return err
			})
		}, ErrAccountChanged},
	} {
		f := newAccountFixture(t, false)
		box := f.open(t, "F1", 5_000, "2026-06-13").Account
		f.countAt(t, box.ID, "2026-06-13", 5_000)
		if _, err := f.s.CloseCashBox(ctx, box.ID, f.bank, "2026-06-13", "sub-kasse"); err != nil {
			t.Fatal(err)
		}
		f.setFourEyes(t, true)
		f.k2 = box.ID
		if _, err := f.s.PatchAccount(ctx, f.k2, on, "sub-kasse"); !errors.Is(err, ErrFourEyes) {
			t.Fatalf("%s: %v", tc.name, err)
		}
		a, err := f.s.RequestPatchAccount(ctx, f.k2, on, "sub-kasse")
		if err != nil {
			t.Fatal(err)
		}
		want := `{"action":"ACCOUNT_CHANGE","code":"F1","account_id":"` + f.k2 + `","field":"ACTIVE","year":null,"before":false,"after":true,` +
			`"balance_cents":0,"open_balances":[{"year":2026,"balance_cents":0}]}`
		if string(a.Payload) != want {
			t.Fatalf("%s\n%s", a.Payload, want)
		}
		if f.count(t, `SELECT active FROM accounts WHERE id = ?`, f.k2) != 0 {
			t.Fatal("reactivated")
		}
		transfer := NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.k2, BookedOn: "2026-06-13", Text: "Wechselgeld", AmountCents: 1_000}
		if _, err := f.s.BookEntries(ctx, []NewEntry{transfer}, Source{Kind: SourceManual}, "sub-kasse"); !errors.Is(err, ErrAccountInactive) {
			t.Fatalf("transfer to the closed box: %v", err)
		}
		tc.change(t, f)
		_, err = f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand")
		if !errors.Is(err, tc.want) {
			t.Fatalf("%s: %v, want %v", tc.name, err, tc.want)
		}
		if tc.want != nil {
			if s := f.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID); s != ApprovalPending {
				t.Fatalf("%s: %s", tc.name, s)
			}
			continue
		}
		f.mustCount(t, map[string]int{
			`SELECT count(*) FROM accounts WHERE id = '` + f.k2 + `' AND active = 1 AND cash_mode = 'OPEN_TILL'`:               1,
			`SELECT count(*) FROM audit_log WHERE action = 'ACCOUNT_CHANGED' AND detail = 'REACTIVATED' AND sub = 'sub-kasse'`: 1,
		})
	}
}

// TestApprovalCashMode: the confirmation changes the cash mode as the
// requesting account; another mode set meanwhile is ErrAccountChanged
// (F4d-vi AK 5).
func TestApprovalCashMode(t *testing.T) {
	ctx := context.Background()
	f := newAccountFixture(t, true)
	p := AccountPatch{CashMode: Opt[string]{Set: true, Value: ptr(CashOpenTill)}}
	a, err := f.s.RequestPatchAccount(ctx, f.cash, p, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	want := `{"action":"ACCOUNT_CHANGE","code":"K","account_id":"` + f.cash + `","field":"CASH_MODE","year":null,"before":"LEDGER","after":"OPEN_TILL","balance_cents":null,"open_balances":null}`
	if string(a.Payload) != want {
		t.Fatalf("%s", a.Payload)
	}
	if _, err := f.s.RequestPatchAccount(ctx, f.cash, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}}, "sub-kasse"); !errors.Is(err, ErrApprovalPending) {
		t.Fatalf("second change of the account: %v", err)
	}
	if _, err := f.s.RequestPatchAccount(ctx, f.cash, AccountPatch{Name: Opt[string]{Set: true, Value: ptr("Neu")}}, "sub-kasse"); !errors.Is(err, ErrAccountChanged) {
		t.Fatalf("free patch requested: %v", err)
	}
	f.confirm(t, a)
	f.mustCount(t, map[string]int{
		`SELECT count(*) FROM accounts WHERE id = '` + f.cash + `' AND cash_mode = 'OPEN_TILL'`:                        1,
		`SELECT count(*) FROM audit_log WHERE action = 'ACCOUNT_CHANGED' AND detail = 'UPDATED' AND sub = 'sub-kasse'`: 1,
	})
	back, err := f.s.RequestPatchAccount(ctx, f.cash, AccountPatch{CashMode: Opt[string]{Set: true, Value: ptr(CashLedger)}}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	f.withoutFourEyes(t, func() error {
		_, err := f.s.PatchAccount(ctx, f.cash, AccountPatch{CashMode: Opt[string]{Set: true, Value: ptr(CashLedger)}}, "sub-setup")
		return err
	})
	if _, err := f.s.ConfirmApproval(ctx, back.ID, back.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrAccountChanged) {
		t.Fatal(err)
	}
}

// TestApprovalSubCash: the payload holds the roles before and after with
// their names, sorted; the confirmation sets the roles and writes
// SCOPE_CHANGED as the requesting account; roles changed meanwhile are
// ErrAccountChanged (F4d-vi AK 6).
func TestApprovalSubCash(t *testing.T) {
	ctx := context.Background()
	f := newAccountFixture(t, true)
	names := map[string]string{"kiosk": "Kiosk-Team", "zelt": "Zelt <b>", "bar": " Bar "}
	a, err := f.s.RequestSubCash(ctx, f.k2, []string{"zelt", "bar", "weg"}, names, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	want := `{"action":"ACCOUNT_CHANGE","code":"K2","account_id":"` + f.k2 + `","field":"SUB_CASH","year":null,` +
		`"before":[{"role_id":"kiosk","name":"Kiosk-Team"}],` +
		`"after":[{"role_id":"bar","name":"Bar"},{"role_id":"weg","name":""},{"role_id":"zelt","name":"Zelt \u003cb\u003e"}],"balance_cents":null,"open_balances":null}`
	if string(a.Payload) != want {
		t.Fatalf("%s\n%s", a.Payload, want)
	}
	if _, err := f.s.RequestSubCash(ctx, f.cash, []string{}, names, "sub-kasse"); !errors.Is(err, ErrAccountChanged) {
		t.Fatalf("unchanged: %v", err)
	}
	if roles := f.str(t, `SELECT group_concat(role_id) FROM sub_cash_roles WHERE account_id = ?`, f.k2); roles != "kiosk" {
		t.Fatal(roles)
	}
	got := f.confirm(t, a)
	if field, id := got.AccountChange(); field != FieldSubCash || id != f.k2 {
		t.Fatalf("%s %s", field, id)
	}
	if roles := f.str(t, `SELECT group_concat(role_id) FROM (SELECT role_id FROM sub_cash_roles WHERE account_id = ? ORDER BY 1)`, f.k2); roles != "bar,weg,zelt" {
		t.Fatal(roles)
	}
	f.mustCount(t, map[string]int{`SELECT count(*) FROM audit_log WHERE action = 'SCOPE_CHANGED' AND sub = 'sub-kasse'`: 1})

	again, err := f.s.RequestSubCash(ctx, f.k2, []string{}, names, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	f.withoutFourEyes(t, func() error {
		_, _, err := f.s.SetSubCash(ctx, f.k2, []string{"kiosk"}, "sub-setup")
		return err
	})
	if _, err := f.s.ConfirmApproval(ctx, again.ID, again.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrAccountChanged) {
		t.Fatal(err)
	}
}

// TestApprovalOpening: the errors of SetOpening come at once; a request
// holds the balance before (null without one); an entry before the
// confirmation is ErrOpeningLocked, another balance ErrAccountChanged,
// and the approval stays pending; the confirmation sets it as the
// requesting account (F4d-vi AK 7).
func TestApprovalOpening(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name    string
		prep    func(t *testing.T, f accountFixture) (string, int, int64)
		request error
	}{
		{"locked", func(t *testing.T, f accountFixture) (string, int, int64) {
			f.book(t, f.income(f.cash, "2026-06-13", 100))
			return f.cash, 2026, 5_000
		}, ErrOpeningLocked},
		{"closed year", func(t *testing.T, f accountFixture) (string, int, int64) { return f.cash, 2025, 5_000 }, ErrYearClosed},
		{"carried", func(t *testing.T, f accountFixture) (string, int, int64) {
			if _, err := f.s.db.Exec(`UPDATE opening_balances SET source = 'CARRIED' WHERE account_id = ?`, f.cash); err != nil {
				t.Fatal(err)
			}
			return f.cash, 2026, 5_000
		}, ErrOpeningCarried},
		{"negative cash", func(t *testing.T, f accountFixture) (string, int, int64) { return f.cash, 2026, -1 }, ErrInvalid},
		{"unknown year", func(t *testing.T, f accountFixture) (string, int, int64) { return f.cash, 2030, 5_000 }, ErrYearNotFound},
		{"unknown account", func(t *testing.T, f accountFixture) (string, int, int64) { return NewUUID(), 2026, 5_000 }, ErrNotFound},
	} {
		f := newAccountFixture(t, true)
		id, year, amount := tc.prep(t, f)
		before := f.accounts(t)
		if _, err := f.s.SetOpening(ctx, id, year, amount, "sub-kasse"); !errors.Is(err, tc.request) {
			t.Errorf("%s: set %v", tc.name, err)
		}
		if _, err := f.s.RequestOpening(ctx, id, year, amount, "sub-kasse"); !errors.Is(err, tc.request) {
			t.Errorf("%s: request %v", tc.name, err)
		}
		if after := f.accounts(t); after != before {
			t.Errorf("%s: changed", tc.name)
		}
	}

	for _, tc := range []struct {
		name   string
		change func(t *testing.T, f accountFixture)
		want   error
	}{
		{"unchanged", func(*testing.T, accountFixture) {}, nil},
		{"entry", func(t *testing.T, f accountFixture) { f.book(t, f.income(f.bank, "2026-06-13", 100)) }, ErrOpeningLocked},
		{"other balance", func(t *testing.T, f accountFixture) {
			f.withoutFourEyes(t, func() error {
				_, err := f.s.SetOpening(ctx, f.bank, 2026, 1, "sub-setup")
				return err
			})
		}, ErrAccountChanged},
	} {
		f := newAccountFixture(t, true)
		a, err := f.s.RequestOpening(ctx, f.bank, 2026, 50_000, "sub-kasse")
		if err != nil {
			t.Fatal(err)
		}
		want := `{"action":"ACCOUNT_CHANGE","code":"B","account_id":"` + f.bank + `","field":"OPENING","year":2026,"before":null,"after":50000,"balance_cents":null,"open_balances":null}`
		if string(a.Payload) != want {
			t.Fatalf("%s", a.Payload)
		}
		tc.change(t, f)
		before := f.accounts(t)
		_, err = f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand")
		if !errors.Is(err, tc.want) {
			t.Fatalf("%s: %v, want %v", tc.name, err, tc.want)
		}
		if tc.want != nil {
			if after := f.accounts(t); after != before {
				t.Fatalf("%s: changed\n%s\n%s", tc.name, before, after)
			}
			continue
		}
		f.mustCount(t, map[string]int{
			`SELECT count(*) FROM opening_balances WHERE account_id = '` + f.bank + `' AND amount_cents = 50000 AND set_by_sub = 'sub-kasse'`: 1,
			`SELECT count(*) FROM audit_log WHERE action = 'OPENING_SET' AND sub = 'sub-kasse'`:                                               1,
		})
	}
	// before is the balance set now.
	f := newAccountFixture(t, true)
	a, err := f.s.RequestOpening(ctx, f.cash, 2026, 12_000, "sub-kasse")
	if err != nil || !strings.Contains(string(a.Payload), `"before":10000,"after":12000`) {
		t.Fatalf("%s %v", a.Payload, err)
	}
	if _, err := f.s.RequestOpening(ctx, f.k2, 2026, 10_000, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
}

// TestApprovalAccountChangeDecided: same person, another payload, expiry,
// withdrawal and decline hold for ACCOUNT_CHANGE; a confirmation racing a
// withdrawal or another confirmation has one winner and takes effect
// once only if a confirmation wins (F4d-vi AK 8).
func TestApprovalAccountChangeDecided(t *testing.T) {
	ctx := context.Background()
	f := newAccountFixture(t, true)
	a, err := f.s.RequestCreateAccount(ctx, AccountInput{Code: "B9", Name: "Bank", Kind: KindBank}, "sub-req")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sub, sum string
		want     error
	}{
		{"sub-req", a.PayloadSHA256, ErrSamePerson},
		{"", a.PayloadSHA256, ErrSamePerson},
		{"sub-vorstand", strings.Repeat("0", 64), ErrPayloadMismatch},
	} {
		if _, err := f.s.ConfirmApproval(ctx, a.ID, tc.sum, tc.sub); !errors.Is(err, tc.want) {
			t.Errorf("%q: %v, want %v", tc.sub, err, tc.want)
		}
	}
	start := f.s.now()
	f.clock.set(start.AddDate(0, 0, 7))
	if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
	f.clock.set(start)
	for _, tc := range []struct{ sub, state string }{{"sub-req", ApprovalWithdrawn}, {"sub-vorstand", ApprovalDeclined}} {
		r, err := f.s.RequestCreateAccount(ctx, AccountInput{Code: "B9", Name: "Bank", Kind: KindBank}, "sub-req")
		if err != nil {
			t.Fatal(err)
		}
		got, err := f.s.CancelApproval(ctx, r.ID, tc.sub)
		if err != nil || got.State != tc.state {
			t.Fatalf("%s: %+v %v", tc.sub, got, err)
		}
		if _, err := f.s.ConfirmApproval(ctx, r.ID, r.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrApprovalClosed) {
			t.Fatal(err)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM accounts WHERE code = 'B9'`); n != 0 {
		t.Fatal("created")
	}

	// Every pass has a fresh database and checks the invariant on its
	// own: exactly one winner, its state, and one effect only for a
	// confirmation.
	for _, field := range []string{FieldCreate, FieldActive} {
		for _, second := range []string{"withdraw", "confirm"} {
			for round := range 3 {
				raceAccountChange(t, field, second, round)
			}
		}
	}
}

func raceAccountChange(t *testing.T, field, second string, round int) {
	t.Helper()
	ctx := context.Background()
	f := newAccountFixture(t, true)
	var a Approval
	var err error
	if field == FieldCreate {
		a, err = f.s.RequestCreateAccount(ctx, AccountInput{Code: "B9", Name: "Bank", Kind: KindBank}, "sub-req")
	} else {
		a, err = f.s.RequestPatchAccount(ctx, f.cash, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}}, "sub-req")
	}
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("%s/%s/%d", field, second, round)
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
	if field == FieldCreate {
		effect = f.count(t, `SELECT count(*) FROM accounts WHERE code = 'B9'`)
	} else {
		effect = f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'ACCOUNT_CHANGED' AND detail = 'DEACTIVATED' AND object_id = ?`, f.cash)
	}
	if state != want || effect != wantEffect {
		t.Fatalf("%s: winner %d, state %s (want %s), effect %d (want %d)", name, winner, state, want, effect, wantEffect)
	}
}
