package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

// undoApprovals takes a database back before the migration of approvals,
// for the tests that migrate an older state again; the ledger inbox of a
// later migration, the trigger of 0030 and the imports of 0031 go first.
var undoApprovals = []string{`DROP TABLE imports`, `DROP TRIGGER entries_no_reverse_closed_cash`, `DROP TABLE audit_reconciliations`, `DROP TABLE ledger_inbox`, `DROP TABLE ledger_sources`, `DROP TABLE approvals`, `ALTER TABLE settings DROP COLUMN four_eyes`}

// approvalsMigration is the name of the migration of approvals; the tests
// find it by its file name, not by its number.
func approvalsMigration(t *testing.T) (name string, before []string) {
	t.Helper()
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range names {
		if strings.HasSuffix(n, "_approvals.sql") {
			return n, names[:i]
		}
	}
	t.Fatal("no migration *_approvals.sql")
	return "", nil
}

// setFourEyes switches four eyes as sub-setup; switching it off when it
// is on is a FOUR_EYES_OFF that sub-zweite confirms.
func (f fixture) setFourEyes(t *testing.T, on bool) {
	t.Helper()
	ctx := context.Background()
	_, a, err := f.s.PutSettings(ctx, SettingsInput{SmallBusiness: ptr(true), FourEyes: &on}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	if a != nil {
		if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-zweite"); err != nil {
			t.Fatal(err)
		}
	}
}

// withoutFourEyes runs fn with four_eyes 0 in the database, as a change
// made before the switch was turned on, and sets it back as it was; no
// approval is written.
func (f fixture) withoutFourEyes(t *testing.T, fn func() error) {
	t.Helper()
	was := f.count(t, `SELECT four_eyes FROM settings`)
	if _, err := f.s.db.Exec(`UPDATE settings SET four_eyes = 0`); err != nil {
		t.Fatal(err)
	}
	err := fn()
	if _, err := f.s.db.Exec(`UPDATE settings SET four_eyes = ?`, was); err != nil {
		t.Fatal(err)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// TestMigrateToApprovals: a database before the migration of approvals
// gets four_eyes = 0; the checks and triggers hold an approval to one
// change of state, the second person, its content and its period (AK 1,
// 7).
func TestMigrateToApprovals(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "finanzen.db")
	db, err := openDB(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	name, before := approvalsMigration(t)
	old := fstest.MapFS{}
	for _, n := range before {
		body, err := fs.ReadFile(migrationFiles, n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: body}
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO settings (id, created_at) VALUES (1, '2025-01-01T00:00:00.000000Z')`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s := open(t, p, Options{Now: func() time.Time { return today }})
	f := fixture{s: s}
	if got := f.str(t, `SELECT name FROM schema_migrations WHERE name = ?`, path.Base(name)); got != path.Base(name) {
		t.Fatalf("not migrated: %q", got)
	}
	if st, err := s.Settings(ctx); err != nil || st.FourEyes {
		t.Fatalf("%+v %v", st, err)
	}
	entry, other := NewUUID(), NewUUID()
	payload := func(id string) string {
		return `{"action":"REVERSE","entry_id":"` + id + `","booked_on":"2026-11-25","reason":"Doppelt"}`
	}
	hash := strings.Repeat("a", 64)
	insert := func(id, object, body, state string) string {
		return `INSERT INTO approvals (id, action, object_id, payload, payload_sha256, requested_by_sub, requested_at, expires_at, state, retain_until)
			VALUES ('` + id + `', 'REVERSE', '` + object + `', '` + body + `', '` + hash + `', 'sub-a', 'x', 'y', '` + state + `', '2099-12-31')`
	}
	a1, a2 := NewUUID(), NewUUID()
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"four_eyes 2", `UPDATE settings SET four_eyes = 2`, false},
		{"confirmed at once", insert(a2, entry, payload(entry), "CONFIRMED"), false},
		{"payload of another entry", insert(a2, entry, payload(other), "PENDING"), false},
		{"payload no JSON", insert(a2, entry, "kein JSON", "PENDING"), false},
		{"other action", strings.Replace(insert(a2, entry, payload(entry), "PENDING"), "'REVERSE'", "'CLOSE_YEAR'", 1), false},
		{"hash not hex", strings.Replace(insert(a2, entry, payload(entry), "PENDING"), hash, strings.Repeat("A", 64), 1), false},
		{"request", insert(a1, entry, payload(entry), "PENDING"), true},
		{"second pending on the entry", insert(a2, entry, payload(entry), "PENDING"), false},
		{"payload", `UPDATE approvals SET payload = '` + strings.Replace(payload(entry), "Doppelt", "anders", 1) + `'`, false},
		{"hash", `UPDATE approvals SET payload_sha256 = '` + strings.Repeat("b", 64) + `'`, false},
		{"expires_at", `UPDATE approvals SET expires_at = 'z'`, false},
		{"retain_until", `UPDATE approvals SET retain_until = '2020-01-01'`, false},
		{"state without decided_at", `UPDATE approvals SET state = 'DECLINED'`, false},
		{"confirmed by the same sub", `UPDATE approvals SET state = 'CONFIRMED', decided_by_sub = 'sub-a', decided_at = 'z'`, false},
		{"confirmed without sub", `UPDATE approvals SET state = 'CONFIRMED', decided_at = 'z'`, false},
		{"decided_by_sub while pending", `UPDATE approvals SET decided_by_sub = 'sub-b'`, false},
		{"confirmed", `UPDATE approvals SET state = 'CONFIRMED', decided_by_sub = 'sub-b', decided_at = 'z'`, true},
		{"decided again", `UPDATE approvals SET state = 'DECLINED', decided_at = 'w'`, false},
		{"other sub", `UPDATE approvals SET decided_by_sub = 'sub-c'`, false},
		{"pending again on the entry", insert(a2, entry, payload(entry), "PENDING"), true},
		{"delete", `DELETE FROM approvals`, false},
		{"clearing the subs", `UPDATE approvals SET requested_by_sub = NULL, decided_by_sub = NULL`, true},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// TestFourEyesSettings: four_eyes is off by default, PUT without it keeps
// it, switching on writes FOUR_EYES_ON; switching off with it on saves
// the other fields and requests FOUR_EYES_OFF instead, a second request
// is ErrApprovalPending and changes nothing; the confirmation by another
// account switches off as the requesting one (F4d-ii AK 2–4).
func TestFourEyesSettings(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	switched := func() string {
		return f.str(t, `SELECT group_concat(detail || ':' || coalesce(sub, ''), ',') FROM (SELECT detail, sub FROM audit_log
			WHERE action = 'SETTINGS_CHANGED' AND detail LIKE 'FOUR_EYES_%' ORDER BY at, rowid)`)
	}
	for _, tc := range []struct {
		in   *bool
		want bool
		log  string
	}{
		{nil, false, ""},
		{ptr(false), false, ""},
		{ptr(true), true, "FOUR_EYES_ON:sub-setup"},
		{ptr(true), true, "FOUR_EYES_ON:sub-setup"},
		{nil, true, "FOUR_EYES_ON:sub-setup"},
	} {
		st, a, err := f.s.PutSettings(ctx, SettingsInput{SmallBusiness: ptr(true), FourEyes: tc.in}, "sub-setup")
		if err != nil || st.FourEyes != tc.want || a != nil {
			t.Fatalf("%v: %+v %+v %v", tc.in, st, a, err)
		}
		if got := switched(); got != tc.log {
			t.Fatalf("%v: log %q, want %q", tc.in, got, tc.log)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM approvals`); n != 0 {
		t.Fatalf("%d approvals while switching on", n)
	}

	// The default role named as such is no change of the role (F4d-ix):
	// it is saved with the other fields.
	st, a, err := f.s.PutSettings(ctx, SettingsInput{SmallBusiness: ptr(false), NotifyRole: ptr(DefaultNotifyRole), FourEyes: ptr(false)}, "sub-setup")
	if err != nil || a == nil || !st.FourEyes || st.SmallBusiness || f.str(t, `SELECT notify_role FROM settings`) != DefaultNotifyRole {
		t.Fatalf("%+v %+v %v", st, a, err)
	}
	if a.Action != ActionFourEyesOff || a.ObjectID != "settings" || string(a.Payload) != `{"action":"FOUR_EYES_OFF"}` || a.State != ApprovalPending ||
		!a.Mine || len(a.Accounts()) != 0 {
		t.Fatalf("%+v", a)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND object_id = ? AND detail = 'REQUESTED' AND sub = 'sub-setup'`, a.ID); n != 1 {
		t.Fatalf("%d REQUESTED", n)
	}
	audit := f.count(t, `SELECT count(*) FROM audit_log`)
	if _, _, err := f.s.PutSettings(ctx, SettingsInput{SmallBusiness: ptr(true), FourEyes: ptr(false)}, "sub-other"); !errors.Is(err, ErrApprovalPending) {
		t.Fatal(err)
	}
	if st, _ := f.s.Settings(ctx); st.SmallBusiness || !st.FourEyes || f.count(t, `SELECT count(*) FROM audit_log`) != audit {
		t.Fatalf("second request changed something: %+v", st)
	}
	// Other fields while it waits are saved as before.
	if st, a2, err := f.s.PutSettings(ctx, SettingsInput{SmallBusiness: ptr(true), FourEyes: ptr(true)}, "sub-setup"); err != nil || a2 != nil ||
		!st.SmallBusiness || !st.FourEyes {
		t.Fatalf("%+v %+v %v", st, a2, err)
	}
	if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-setup"); !errors.Is(err, ErrSamePerson) {
		t.Fatal(err)
	}
	got, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand")
	if err != nil || got.State != ApprovalConfirmed {
		t.Fatalf("%+v %v", got, err)
	}
	if st, _ := f.s.Settings(ctx); st.FourEyes {
		t.Fatal("still on")
	}
	if got := switched(); got != "FOUR_EYES_ON:sub-setup,FOUR_EYES_OFF:sub-setup" {
		t.Fatalf("log %q", got)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND object_id = ? AND detail = 'CONFIRMED' AND sub = 'sub-vorstand'`, a.ID); n != 1 {
		t.Fatalf("%d CONFIRMED", n)
	}

	// Off already (only through the database): confirmed without a
	// second row.
	f.setFourEyes(t, true)
	_, a, err = f.s.PutSettings(ctx, SettingsInput{SmallBusiness: ptr(true), FourEyes: ptr(false)}, "sub-setup")
	if err != nil || a == nil {
		t.Fatal(err)
	}
	if _, err := f.s.db.Exec(`UPDATE settings SET four_eyes = 0`); err != nil {
		t.Fatal(err)
	}
	if got, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); err != nil || got.State != ApprovalConfirmed {
		t.Fatalf("%+v %v", got, err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'SETTINGS_CHANGED' AND detail = 'FOUR_EYES_OFF'`); n != 1 {
		t.Fatalf("%d FOUR_EYES_OFF", n)
	}
}

// TestApprovalReverse: with four eyes on a reversal is an approval:
// nothing booked, the payload and its hash stored, a second request on
// the entry or the other half of its transfer refused; the confirmation
// by another account books as the requesting one (AK 3–7).
func TestApprovalReverse(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	income := f.book(t, f.income(f.bank, "2026-11-20", 500))[0]
	pair := f.book(t, NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.cash, BookedOn: "2026-11-20", Text: "Wechselgeld", AmountCents: 300})
	f.setFourEyes(t, true)
	entries := f.count(t, `SELECT count(*) FROM entries`)
	audit := f.count(t, `SELECT count(*) FROM audit_log`)
	if _, err := f.s.ReverseEntry(ctx, income.ID, "2026-11-25", "Doppelt", "sub-kasse"); !errors.Is(err, ErrFourEyes) {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log`); n != audit {
		t.Fatalf("audit %d, was %d", n, audit)
	}
	for _, tc := range []struct {
		name, id, day, reason string
		want                  error
	}{
		{"unknown entry", NewUUID(), "2026-11-25", "Doppelt", ErrNotFound},
		{"day", income.ID, "2026-11-31", "Doppelt", ErrInvalid},
		{"day before the entry", income.ID, "2026-11-19", "Doppelt", ErrInvalid},
		{"day after today", income.ID, "2026-11-26", "Doppelt", ErrInvalid},
		{"empty reason", income.ID, "2026-11-25", " ", ErrInvalid},
	} {
		if _, err := f.s.RequestReverse(ctx, tc.id, tc.day, tc.reason, "sub-kasse"); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	a, err := f.s.RequestReverse(ctx, income.ID, "2026-11-25", " Doppelt <gebucht> ", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(a.Payload)
	stored := f.str(t, `SELECT payload FROM approvals WHERE id = ?`, a.ID)
	requested, _ := time.Parse(timeLayout, a.RequestedAt)
	expires, _ := time.Parse(timeLayout, a.ExpiresAt)
	if a.State != ApprovalPending || a.Action != ActionReverse || a.ObjectID != income.ID || !a.Mine || a.PayloadSHA256 != hex.EncodeToString(sum[:]) ||
		stored != string(a.Payload) || !expires.Equal(requested.AddDate(0, 0, 7)) ||
		f.str(t, `SELECT retain_until FROM approvals WHERE id = ?`, a.ID) != "2027-11-25" {
		t.Fatalf("%+v %s", a, stored)
	}
	if want := `{"action":"REVERSE","entry_id":"` + income.ID + `","booked_on":"2026-11-25","reason":"Doppelt ` + "\\u003cgebucht\\u003e" + `"}`; stored != want {
		t.Fatalf("payload %s, want %s", stored, want)
	}
	if n := f.count(t, `SELECT count(*) FROM entries`); n != entries {
		t.Fatalf("%d entries, were %d", n, entries)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND object_id = ? AND detail = 'REQUESTED' AND sub = 'sub-kasse'`, a.ID); n != 1 {
		t.Fatalf("%d REQUESTED", n)
	}
	if _, err := f.s.RequestReverse(ctx, income.ID, "2026-11-24", "anders", "sub-other"); !errors.Is(err, ErrApprovalPending) {
		t.Fatal(err)
	}
	// A transfer is one approval, whichever half was asked for.
	p, err := f.s.RequestReverse(ctx, pair[1].ID, "2026-11-25", "Falsche Kasse", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if p.ObjectID != pair[0].ID || pair[0].Kind != KindTransferOut || len(p.Accounts()) != 2 {
		t.Fatalf("%+v %v", p, p.Accounts())
	}
	if _, err := f.s.RequestReverse(ctx, pair[0].ID, "2026-11-25", "Falsche Kasse", "sub-kasse"); !errors.Is(err, ErrApprovalPending) {
		t.Fatal(err)
	}

	// The same person; a wrong or missing hash: nothing changes.
	for _, tc := range []struct {
		sub, sum string
		want     error
	}{
		{"sub-kasse", a.PayloadSHA256, ErrSamePerson},
		{"", a.PayloadSHA256, ErrSamePerson},
		{"sub-vorstand", "", ErrPayloadMismatch},
		{"sub-vorstand", strings.Repeat("0", 64), ErrPayloadMismatch},
	} {
		if _, err := f.s.ConfirmApproval(ctx, a.ID, tc.sum, tc.sub); !errors.Is(err, tc.want) {
			t.Errorf("%q: %v, want %v", tc.sub, err, tc.want)
		}
	}
	if st := f.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID); st != ApprovalPending {
		t.Fatal(st)
	}
	if _, err := f.s.ConfirmApproval(ctx, NewUUID(), a.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	got, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand")
	if err != nil {
		t.Fatal(err)
	}
	if got.State != ApprovalConfirmed || got.DecidedAt == nil || got.Mine {
		t.Fatalf("%+v", got)
	}
	rev := f.str(t, `SELECT id FROM entries WHERE reverses_id = ? AND created_by_sub = 'sub-kasse' AND text = 'Doppelt <gebucht>'
		AND booked_on = '2026-11-25' AND kind = 'OUT'`, income.ID)
	if rev == "" {
		t.Fatal("no reversal by the requesting account")
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'ENTRY_REVERSED' AND object_id = ? AND sub = 'sub-kasse'`, rev); n != 1 {
		t.Fatalf("%d ENTRY_REVERSED", n)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND object_id = ? AND detail = 'CONFIRMED' AND sub = 'sub-vorstand'`, a.ID); n != 1 {
		t.Fatalf("%d CONFIRMED", n)
	}
	for _, fn := range []func() error{
		func() error { _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-dritter"); return err },
		func() error { _, err := f.s.CancelApproval(ctx, a.ID, "sub-kasse"); return err },
	} {
		if err := fn(); !errors.Is(err, ErrApprovalClosed) {
			t.Fatal(err)
		}
	}
	// A confirmed approval was the reversal: a new request is a second
	// reversal.
	if _, err := f.s.RequestReverse(ctx, income.ID, "2026-11-25", "noch einmal", "sub-kasse"); !errors.Is(err, ErrAlreadyReversed) {
		t.Fatal(err)
	}

	// The transfer: both halves, as a pair, by the buchen account.
	if _, err := f.s.ConfirmApproval(ctx, p.ID, p.PayloadSHA256, "sub-buchen"); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM entries WHERE reverses_id IN (?, ?) AND created_by_sub = 'sub-kasse' AND transfer_pair_id IS NOT NULL`,
		pair[0].ID, pair[1].ID); n != 2 {
		t.Fatalf("%d reversals of the pair", n)
	}
	if res, err := f.s.VerifyChain(ctx, 2026); err != nil || res.State != ChainComplete {
		t.Fatalf("%+v %v", res, err)
	}
	// Switching off keeps what is open; ReverseEntry books again.
	f.setFourEyes(t, false)
	other := f.book(t, f.income(f.bank, "2026-11-21", 100))[0]
	if _, err := f.s.ReverseEntry(ctx, other.ID, "2026-11-25", "Irrtum", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
}

// TestApprovalSituationChanged: what changed between request and
// confirmation answers with the error of ReverseEntry, rolls back and
// leaves the approval PENDING (AK 9); a request on a closed year fails
// at once (AK 3).
func TestApprovalSituationChanged(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	f.setFourEyes(t, true)
	type step struct {
		name   string
		entry  func() Entry
		day    string
		change func()
		undo   func()
		want   error
	}
	cashIn := func() Entry { return f.book(t, f.income(f.cash, "2026-01-02", 700))[0] }
	f.exec(t, `INSERT INTO fiscal_years (year, state, opened_at) VALUES (2026, 'OPEN', '2026-01-01T00:00:00.000000Z')`)
	for _, tc := range []step{
		{"year closed", func() Entry { return f.book(t, f.income(f.bank, "2025-12-30", 100))[0] }, "2025-12-31",
			func() { f.closeYear(t, 2025, "sub-close") }, nil, ErrYearClosed},
		{"cash negative", cashIn, "2026-01-02", func() { f.book(t, f.expense(f.cash, "2026-01-02", 4_700)) }, nil, ErrCashNegative},
		{"restore", func() Entry { return f.book(t, f.income(f.bank, "2026-01-02", 100))[0] }, "2026-01-02",
			func() {
				if err := os.WriteFile(f.marker, []byte("2026-01-02T03:00:00Z\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}, func() {
				if err := os.WriteFile(f.marker, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}, ErrRestoreUnconfirmed},
	} {
		e := tc.entry()
		a, err := f.s.RequestReverse(ctx, e.ID, tc.day, "Irrtum", "sub-kasse")
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		tc.change()
		entries := f.count(t, `SELECT count(*) FROM entries`)
		if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
		if st := f.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID); st != ApprovalPending || f.count(t, `SELECT count(*) FROM entries`) != entries {
			t.Errorf("%s: %s", tc.name, st)
		}
		if tc.undo != nil {
			tc.undo()
		}
	}
	// The year is closed now: a request on it fails at once.
	e := f.str(t, `SELECT id FROM entries WHERE year = 2025 AND reverses_id IS NULL AND kind = 'IN' ORDER BY chain_seq LIMIT 1`)
	if _, err := f.s.RequestReverse(ctx, e, "2025-12-31", "Irrtum", "sub-kasse"); !errors.Is(err, ErrYearClosed) {
		t.Fatal(err)
	}
}

// TestApprovalDayCounted: an open till counted after the request on a
// later day refuses the confirmation with day_counted; the approval stays
// PENDING (AK 9).
func TestApprovalDayCounted(t *testing.T) {
	ctx := context.Background()
	f := newTillFixture(t, 5_000, Options{})
	f.setFourEyes(t, true)
	early := f.book(t, f.income(f.till, "2026-11-01", 100))[0]
	a, err := f.s.RequestReverse(ctx, early.ID, "2026-11-09", "Irrtum", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	f.save(t, f.till, "2026-11-10", 5_100, nil, nil)
	if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrDayCounted) {
		t.Fatal(err)
	}
	if st := f.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID); st != ApprovalPending {
		t.Fatal(st)
	}
	// Asked for now, the same day fails at once.
	if _, err := f.s.CancelApproval(ctx, a.ID, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.RequestReverse(ctx, early.ID, "2026-11-09", "Irrtum", "sub-kasse"); !errors.Is(err, ErrDayCounted) {
		t.Fatal(err)
	}
}

// TestApprovalExpiryAndCancel: an approval expires after 7 days, also
// when a call finds it, without sub; the requesting account withdraws,
// another declines (AK 8, 9).
func TestApprovalExpiryAndCancel(t *testing.T) {
	ctx := context.Background()
	f, c := clockFixture(t, noon("2026-11-20"), Options{})
	f.setFourEyes(t, true)
	first := f.book(t, f.income(f.bank, "2026-11-20", 100))[0]
	a, err := f.s.RequestReverse(ctx, first.ID, "2026-11-20", "Irrtum", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	c.set(noon("2026-11-27").Add(-time.Minute))
	if n, err := f.s.ExpireApprovals(ctx); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
	c.set(noon("2026-11-27"))
	if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
	if st := f.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID); st != ApprovalExpired {
		t.Fatal(st)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'EXPIRED' AND sub IS NULL`); n != 1 {
		t.Fatalf("%d EXPIRED", n)
	}
	if _, err := f.s.CancelApproval(ctx, a.ID, "sub-kasse"); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
	// The daily run expires the next one; a second run changes nothing.
	b, err := f.s.RequestReverse(ctx, first.ID, "2026-11-27", "Irrtum", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	c.set(noon("2026-12-05"))
	for want := range []int{1, 0} {
		if n, err := f.s.ExpireApprovals(ctx); err != nil || n != 1-want {
			t.Fatalf("run %d: %d %v", want, n, err)
		}
	}
	if st := f.str(t, `SELECT state FROM approvals WHERE id = ?`, b.ID); st != ApprovalExpired {
		t.Fatal(st)
	}
	for _, tc := range []struct{ sub, state, detail string }{
		{"sub-kasse", ApprovalWithdrawn, DetailWithdrawn},
		{"sub-vorstand", ApprovalDeclined, DetailDeclined},
	} {
		r, err := f.s.RequestReverse(ctx, first.ID, "2026-12-05", "Irrtum", "sub-kasse")
		if err != nil {
			t.Fatal(err)
		}
		got, err := f.s.CancelApproval(ctx, r.ID, tc.sub)
		if err != nil || got.State != tc.state {
			t.Fatalf("%s: %+v %v", tc.sub, got, err)
		}
		if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND object_id = ? AND detail = ? AND sub = ?`, r.ID, tc.detail, tc.sub); n != 1 {
			t.Fatalf("%s: %d", tc.sub, n)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM entries WHERE reverses_id IS NOT NULL`); n != 0 {
		t.Fatalf("%d reversals", n)
	}
	list, err := f.s.Approvals(ctx, ApprovalExpired)
	if err != nil || len(list) != 2 {
		t.Fatalf("%d %v", len(list), err)
	}
	if _, err := f.s.Approvals(ctx, "OPEN"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

// TestApprovalSubjects: /vos/export lists the approvals of an account
// with payload; /vos/erase withdraws its open ones, clears it from those
// without effect and keeps it on confirmed ones; the purge run deletes an
// approval after retain_until (AK 11).
func TestApprovalSubjects(t *testing.T) {
	ctx := context.Background()
	f, c := clockFixture(t, noon("2025-03-03"), Options{})
	f.setFourEyes(t, true)
	e1 := f.book(t, f.income(f.bank, "2025-03-03", 100))[0]
	e2 := f.book(t, f.income(f.bank, "2025-03-03", 200))[0]
	e3 := f.book(t, f.income(f.bank, "2025-03-03", 300))[0]
	confirmed, err := f.s.RequestReverse(ctx, e1.ID, "2025-03-03", "Hilde zahlte doppelt", "sub-a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ConfirmApproval(ctx, confirmed.ID, confirmed.PayloadSHA256, "sub-b"); err != nil {
		t.Fatal(err)
	}
	declined, err := f.s.RequestReverse(ctx, e2.ID, "2025-03-03", "Irrtum", "sub-b")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CancelApproval(ctx, declined.ID, "sub-a"); err != nil {
		t.Fatal(err)
	}
	open, err := f.s.RequestReverse(ctx, e3.ID, "2025-03-03", "Irrtum", "sub-a")
	if err != nil {
		t.Fatal(err)
	}
	exp, err := f.s.ExportAccount(ctx, "sub-a")
	if err != nil {
		t.Fatal(err)
	}
	refs := map[string]ApprovalRef{}
	for _, r := range exp.Approvals {
		refs[r.ID] = r
	}
	if len(exp.Approvals) != 3 || !refs[confirmed.ID].Requested || refs[confirmed.ID].Decided || !refs[declined.ID].Decided ||
		refs[declined.ID].Requested || !refs[open.ID].Requested || !strings.Contains(string(refs[confirmed.ID].Payload), "Hilde") {
		raw, _ := json.Marshal(exp.Approvals)
		t.Fatalf("%s", raw)
	}
	if by, err := f.s.ApprovalsBy(ctx, "sub-a"); err != nil || !by {
		t.Fatalf("%v %v", by, err)
	}
	if _, _, err := f.s.EraseAccount(ctx, "sub-a"); err != nil {
		t.Fatal(err)
	}
	if st := f.str(t, `SELECT state FROM approvals WHERE id = ?`, open.ID); st != ApprovalWithdrawn {
		t.Fatal(st)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND object_id = ? AND detail = 'WITHDRAWN' AND sub IS NULL`, open.ID); n != 1 {
		t.Fatalf("%d WITHDRAWN", n)
	}
	if n := f.count(t, `SELECT count(*) FROM approvals WHERE (requested_by_sub = 'sub-a' OR decided_by_sub = 'sub-a') AND state <> 'CONFIRMED'`); n != 0 {
		t.Fatalf("%d with sub", n)
	}
	if n := f.count(t, `SELECT count(*) FROM approvals WHERE id = ? AND requested_by_sub = 'sub-a' AND decided_by_sub = 'sub-b'`, confirmed.ID); n != 1 {
		t.Fatal("confirmed approval lost its subs")
	}
	c.set(noon("2026-03-03"))
	if n, err := f.s.PurgeApprovals(ctx); err != nil || n != 0 {
		t.Fatalf("on the last day: %d %v", n, err)
	}
	c.set(noon("2026-03-04"))
	if n, err := f.s.PurgeApprovals(ctx); err != nil || n != 3 {
		t.Fatalf("%d %v", n, err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'RECORDS_PURGED' AND object_id = 'approvals'`); n != 1 {
		t.Fatalf("%d RECORDS_PURGED", n)
	}
	if n, err := f.s.PurgeApprovals(ctx); err != nil || n != 0 {
		t.Fatalf("again: %d %v", n, err)
	}
}
