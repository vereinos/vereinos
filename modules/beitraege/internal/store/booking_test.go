package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"vereinos.org/vereinos/modules/beitraege/internal/store/storetest"
)

// submitted creates the collection on 2027-03-03 and submits it.
func submitted(t *testing.T, s *Store) Collection {
	t.Helper()
	c := confirmCreate(t, s, "2027-03-03")
	if _, err := s.SetCollectionState(context.Background(), c.ID, CollectionSubmitted, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	return c
}

// debits lists the DEBIT payments as "member:amount:paid_on", by member.
func debits(t *testing.T, s *Store) []string {
	t.Helper()
	rows, err := s.db.Query(`SELECT c.member, p.amount_cents, p.paid_on, p.collection_item_id IS NOT NULL FROM payments p
		JOIN charges c ON c.id = p.charge_id WHERE p.method = 'DEBIT' ORDER BY c.member`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var m, on string
		var n int64
		var item bool
		if err := rows.Scan(&m, &n, &on, &item); err != nil {
			t.Fatal(err)
		}
		if !item {
			t.Errorf("DEBIT of %s without collection_item_id", m[:1])
		}
		out = append(out, fmt.Sprintf("%s:%d:%s", m[:1], n, on))
	}
	return out
}

func (s *Store) auditCount(t *testing.T, detail string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM audit WHERE action = 'STATE_CHANGED' AND detail = ?`, detail).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (s *Store) lastCollected(t *testing.T, id string) string {
	t.Helper()
	var v *string
	if err := s.db.QueryRow(`SELECT last_collected_on FROM mandates WHERE id = ?`, id).Scan(&v); err != nil {
		t.Fatal(err)
	}
	if v == nil {
		return ""
	}
	return *v
}

// TestBookCollection: booking writes one DEBIT per charge of an item and
// moves last_collected_on up; again it changes nothing; a booked charge
// stays out of the next collection and can be cancelled into credit.
func TestBookCollection(t *testing.T) {
	ctx := context.Background()
	s, now := collectStore(t)
	family := debitMandate(t, s, "2026-01-15", member("A"), member("B"))
	cleo := debitMandate(t, s, "2026-01-15", member("C"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	seedCharge(t, s, member("B"), "2027", "2027-01-31", 6000, day("2027-01-02"))
	seedCharge(t, s, member("C"), "2027", "2027-01-31", 3000, day("2027-01-02"))
	// An older last collection is moved up, a newer one stays.
	if _, err := s.db.Exec(`UPDATE mandates SET last_collected_on = CASE id WHEN ? THEN '2026-06-01' ELSE '2027-03-10' END`, family.ID); err != nil {
		t.Fatal(err)
	}
	c := submitted(t, s)

	if _, err := s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-book"); !errors.Is(err, ErrNotDue) {
		t.Fatalf("before the day: %v", err)
	}
	if got := debits(t, s); len(got) != 0 {
		t.Fatalf("payments before the day %v", got)
	}
	*now = time.Date(2027, 3, 3, 8, 0, 0, 0, time.UTC)
	b, err := s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-book")
	if err != nil || b.State != CollectionBooked || b.BookedCents == nil || *b.BookedCents != 21000 {
		t.Fatalf("book %+v %v", b, err)
	}
	want := "[A:12000:2027-03-03 B:6000:2027-03-03 C:3000:2027-03-03]"
	if got := debits(t, s); fmt.Sprint(got) != want {
		t.Fatalf("debits %v", got)
	}
	var linked int
	if err := s.db.QueryRow(`SELECT count(*) FROM payments p JOIN collection_items i ON i.id = p.collection_item_id
		JOIN collection_item_charges ic ON ic.item_id = i.id AND ic.charge_id = p.charge_id AND ic.amount_cents = p.amount_cents
		WHERE i.collection_id = ? AND p.created_by_sub = 'sub-book' AND p.retain_until = '2035-12-31'`, c.ID).Scan(&linked); err != nil || linked != 3 {
		t.Fatalf("linked %d %v", linked, err)
	}
	for _, m := range []string{"A", "B", "C"} {
		ch, err := charge(ctx, s.db, s.mustCurrent(t, member(m), "2027"))
		if err != nil {
			t.Fatal(err)
		}
		if bal, err := balance(ctx, s.db, ch); err != nil || bal != 0 {
			t.Fatalf("balance %s %d %v", m, bal, err)
		}
	}
	if got := s.lastCollected(t, family.ID); got != "2027-03-03" {
		t.Fatalf("family last collected %s", got)
	}
	if got := s.lastCollected(t, cleo.ID); got != "2027-03-10" {
		t.Fatalf("cleo last collected %s", got)
	}
	if n := s.auditCount(t, "SUBMITTED_BOOKED"); n != 1 {
		t.Fatalf("audit %d", n)
	}

	// Again: the same collection, nothing written.
	again, err := s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-other")
	if err != nil || again.State != CollectionBooked || again.StateAt != b.StateAt {
		t.Fatalf("again %+v %v", again, err)
	}
	if got := debits(t, s); fmt.Sprint(got) != want || s.auditCount(t, "SUBMITTED_BOOKED") != 1 {
		t.Fatalf("again wrote %v", got)
	}
	for _, to := range []string{CollectionRejected, CollectionDiscarded, CollectionSubmitted, CollectionCreated} {
		if _, err := s.SetCollectionState(ctx, c.ID, to, true, "sub-kasse"); !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("BOOKED → %s: %v", to, err)
		}
	}

	// The index stops a second DEBIT of the same charge and item.
	if _, err := s.db.Exec(`INSERT INTO payments (id, charge_id, amount_cents, paid_on, method, collection_item_id, created_at, retain_until)
		SELECT 'dup', charge_id, amount_cents, paid_on, 'DEBIT', collection_item_id, created_at, retain_until FROM payments WHERE method = 'DEBIT' LIMIT 1`); err == nil ||
		!strings.Contains(err.Error(), "UNIQUE") {
		t.Fatalf("second DEBIT: %v", err)
	}
	for _, q := range []string{
		`UPDATE payments SET amount_cents = 1 WHERE method = 'DEBIT'`,
		`UPDATE payments SET collection_item_id = NULL WHERE method = 'DEBIT'`,
		`DELETE FROM payments WHERE method = 'DEBIT'`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s: allowed", q)
		}
	}
	if _, err := s.CreatePayment(ctx, Payment{ChargeID: s.mustCurrent(t, member("A"), "2027"), AmountCents: 100, PaidOn: "2027-03-03", Method: "DEBIT"},
		"sub-kasse"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("DEBIT by hand: %v", err)
	}

	// The next collection takes nothing: all is paid.
	pv, err := s.PreviewCollection(ctx, "")
	if err != nil || pv.NbOfTxs != 0 || len(pv.Skipped) != 0 {
		t.Fatalf("preview after booking %+v %v", pv, err)
	}

	// A booked charge can be cancelled (B1b): its DEBIT stays and is
	// credit now.
	bc := s.mustCurrent(t, member("B"), "2027")
	if _, err := s.CancelCharge(ctx, bc, "sub-kasse"); err != nil {
		t.Fatalf("cancel booked: %v", err)
	}
	ch, _ := charge(ctx, s.db, bc)
	if bal, err := balance(ctx, s.db, ch); err != nil || bal != -6000 {
		t.Fatalf("credit after cancel %d %v", bal, err)
	}

	// Member export and erasure of the booking account.
	ex, err := s.ExportMember(ctx, member("A"))
	if err != nil || len(ex.Payments) != 1 || ex.Payments[0].Method != "DEBIT" || ex.Payments[0].AmountCents != 12000 {
		t.Fatalf("member export %+v %v", ex.Payments, err)
	}
	if _, _, err := s.EraseAccount(ctx, "sub-book"); err != nil {
		t.Fatal(err)
	}
	var subs int
	if err := s.db.QueryRow(`SELECT (SELECT count(*) FROM payments WHERE created_by_sub = 'sub-book') +
		(SELECT count(*) FROM collections WHERE state_by_sub = 'sub-book')`).Scan(&subs); err != nil || subs != 0 {
		t.Fatalf("subs left %d %v", subs, err)
	}
	if got := debits(t, s); fmt.Sprint(got) != want {
		t.Fatalf("debits after erase %v", got)
	}
}

// TestBookedInCollection: a charge of a booked item that is open again
// without a RETURN (only by hand in the database today) is skipped as
// in_collection; with a RETURN of its item it is skipped as returned
// and taken again only when the item is recollected (B3b).
func TestBookedInCollection(t *testing.T) {
	ctx := context.Background()
	s, now := collectStore(t)
	debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	c := submitted(t, s)
	*now = time.Date(2027, 3, 3, 8, 0, 0, 0, time.UTC)
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	ch := s.mustCurrent(t, member("A"), "2027")
	if _, err := s.db.Exec(`INSERT INTO payments (id, charge_id, amount_cents, paid_on, method, created_at, retain_until)
		VALUES ('off', ?, -3000, '2027-03-03', 'OFFSET', '2027-03-03T08:00:00.000Z', '2035-12-31')`, ch); err != nil {
		t.Fatal(err)
	}
	pv, err := s.PreviewCollection(ctx, "")
	if err != nil || pv.NbOfTxs != 0 || skippedReasons(pv)[member("A")+" 2027"] != SkipInCollection {
		t.Fatalf("booked without return %+v %v", pv, err)
	}
	if _, err := s.db.Exec(`INSERT INTO payments (id, charge_id, amount_cents, paid_on, method, collection_item_id, return_reason, created_at,
			retain_until)
		VALUES ('ret', ?, -12000, '2027-03-04', 'RETURN', ?, 'AM04', '2027-03-04T08:00:00.000Z', '2035-12-31')`, ch, c.Items[0].ID); err != nil {
		t.Fatal(err)
	}
	if pv, err = s.PreviewCollection(ctx, ""); err != nil || pv.NbOfTxs != 0 || skippedReasons(pv)[member("A")+" 2027"] != SkipReturned ||
		len(pv.Recollect) != 1 || pv.Recollect[0].ID != c.Items[0].ID {
		t.Fatalf("returned %+v %v", pv, err)
	}
	if pv, err = s.PreviewCollection(ctx, "", c.Items[0].ID); err != nil || pv.NbOfTxs != 1 || pv.CtrlSumCents != 15000 {
		t.Fatalf("after a return %+v %v", pv, err)
	}
}

// TestBookAmendments: booking clears the reports of SMNDA and an old
// creditor ID only when they did not change again after the collection
// was created; what stays is reported by the next collection again.
func TestBookAmendments(t *testing.T) {
	other := makeIBAN("DE", "500105175407324931")
	third := makeIBAN("DE", "370400440532013001")
	newIBAN := func(t *testing.T, s *Store, m Mandate, iban string) {
		t.Helper()
		if _, err := s.ChangeMandate(context.Background(), m.ID, MandateChange{IBAN: &iban, AllowDuplicate: true}, "sub-kasse"); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(t *testing.T, s *Store, q string, args ...any) {
		t.Helper()
		if _, err := s.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name string
		// before runs before the collection is created, after between
		// creating and booking; the clock moves a minute around each.
		before, after  func(t *testing.T, s *Store, m Mandate)
		smnda, oldIBAN bool
		oldCreditor    bool
	}{
		{name: "nothing to report"},
		{name: "SMNDA cleared", before: func(t *testing.T, s *Store, m Mandate) { newIBAN(t, s, m, other) }},
		{name: "IBAN changed after creating", before: func(t *testing.T, s *Store, m Mandate) { newIBAN(t, s, m, other) },
			after: func(t *testing.T, s *Store, m Mandate) { newIBAN(t, s, m, third) }, smnda: true, oldIBAN: true},
		{name: "item without report, IBAN changed after creating", after: func(t *testing.T, s *Store, m Mandate) { newIBAN(t, s, m, other) },
			smnda: true, oldIBAN: true},
		{name: "from before 0007, changed the day before", before: func(t *testing.T, s *Store, m Mandate) {
			newIBAN(t, s, m, other)
			exec(t, s, `UPDATE mandates SET iban_changed_at = NULL, iban_changed_on = '2027-02-28' WHERE id = ?`, m.ID)
		}},
		{name: "from before 0007, changed the same day", before: func(t *testing.T, s *Store, m Mandate) {
			newIBAN(t, s, m, other)
			exec(t, s, `UPDATE mandates SET iban_changed_at = NULL WHERE id = ?`, m.ID)
		}, smnda: true, oldIBAN: true},
		{name: "old creditor cleared", before: func(t *testing.T, s *Store, _ Mandate) { setCreditor(t, s, "AT61ZZZ01234567890") }},
		{name: "creditor changed again after creating", before: func(t *testing.T, s *Store, _ Mandate) { setCreditor(t, s, "AT61ZZZ01234567890") },
			after: func(t *testing.T, s *Store, _ Mandate) { setCreditor(t, s, "DE79ZZZ01234567890") }, oldCreditor: true},
		{name: "item without report, creditor changed after creating",
			after: func(t *testing.T, s *Store, _ Mandate) { setCreditor(t, s, "AT61ZZZ01234567890") }, oldCreditor: true},
		{name: "both cleared", before: func(t *testing.T, s *Store, m Mandate) {
			newIBAN(t, s, m, other)
			setCreditor(t, s, "AT61ZZZ01234567890")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s, now := collectStore(t)
			m := debitMandate(t, s, "2026-01-15", member("A"))
			seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
			tick := func() { *now = now.Add(time.Minute) }
			// The creditor of collectStore was set before: the first
			// collection confirms it.
			tick()
			if tc.before != nil {
				tc.before(t, s, m)
				tick()
			}
			c := submitted(t, s)
			tick()
			if tc.after != nil {
				tc.after(t, s, m)
			}
			*now = time.Date(2027, 3, 3, 8, 0, 0, 0, time.UTC)
			if _, err := s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-kasse"); err != nil {
				t.Fatal(err)
			}
			var smnda, oldIBAN, oldCreditor, changedOn, changedAt bool
			if err := s.db.QueryRow(`SELECT amend_smnda, old_iban_enc IS NOT NULL, amend_old_creditor_id IS NOT NULL, iban_changed_on IS NOT NULL,
					iban_changed_at IS NOT NULL FROM mandates WHERE id = ?`, m.ID).Scan(&smnda, &oldIBAN, &oldCreditor, &changedOn, &changedAt); err != nil {
				t.Fatal(err)
			}
			if smnda != tc.smnda || oldIBAN != tc.oldIBAN || oldCreditor != tc.oldCreditor {
				t.Fatalf("after booking smnda %v old IBAN %v old creditor %v", smnda, oldIBAN, oldCreditor)
			}
			if !tc.smnda && changedAt {
				t.Fatal("iban_changed_at not cleared")
			}
			if tc.before != nil && strings.Contains(tc.name, "IBAN") && !changedOn {
				t.Fatal("iban_changed_on is history and stays")
			}
			// The next collection reports what stays.
			seedCharge(t, s, member("A"), "2027-Q2", "2027-03-01", 100, day("2027-01-02"))
			pv, err := s.PreviewCollection(ctx, "")
			if err != nil {
				t.Fatal(err)
			}
			var at *string
			if pv.CreditorChange != nil {
				at = &pv.CreditorChange.ChangedAt
			}
			next, err := s.CreateCollection(ctx, pv.CollectionDate, at, "sub-kasse")
			if err != nil {
				t.Fatal(err)
			}
			_, file, err := s.CollectionFile(ctx, next.ID, "sub-kasse")
			if err != nil {
				t.Fatal(err)
			}
			f := string(file)
			if strings.Contains(f, "<AmdmntInd>true</AmdmntInd>") != (tc.smnda || tc.oldCreditor) ||
				strings.Contains(f, "<Id>SMNDA</Id>") != tc.smnda || strings.Contains(f, "OrgnlCdtrSchmeId") != tc.oldCreditor {
				t.Fatalf("next file:\n%s", f)
			}
		})
	}
}

// TestRejectCollection: REJECTED needs the bank statement checked; it
// writes no payment, leaves the mandate as it is and opens the charges
// again, with the same report in the next collection.
func TestRejectCollection(t *testing.T) {
	ctx := context.Background()
	s, now := collectStore(t)
	m := debitMandate(t, s, "2026-01-15", member("A"), member("B"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	seedCharge(t, s, member("B"), "2027", "2027-01-31", 6000, day("2027-01-02"))
	other := makeIBAN("DE", "500105175407324931")
	if _, err := s.ChangeMandate(ctx, m.ID, MandateChange{IBAN: &other, AllowDuplicate: true}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Minute)
	c := submitted(t, s)
	mandateRow := func() string {
		t.Helper()
		var row string
		if err := s.db.QueryRow(`SELECT quote(last_collected_on) || amend_smnda || quote(old_iban_enc) || quote(iban_changed_at) || updated_at
			FROM mandates WHERE id = ?`, m.ID).Scan(&row); err != nil {
			t.Fatal(err)
		}
		return row
	}
	before := mandateRow()
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionRejected, false, "sub-kasse"); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "statement_checked") {
		t.Fatalf("without the check: %v", err)
	}
	r, err := s.SetCollectionState(ctx, c.ID, CollectionRejected, true, "sub-kasse")
	if err != nil || r.State != CollectionRejected || r.BookedCents == nil || *r.BookedCents != 0 {
		t.Fatalf("reject %+v %v", r, err)
	}
	if got := debits(t, s); len(got) != 0 || mandateRow() != before || s.auditCount(t, "SUBMITTED_REJECTED") != 1 {
		t.Fatalf("reject wrote %v, mandate %s", got, mandateRow())
	}
	// Again: unchanged, the check still needed.
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionRejected, false, "sub-kasse"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("again without the check: %v", err)
	}
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionRejected, true, "sub-kasse"); err != nil || s.auditCount(t, "SUBMITTED_REJECTED") != 1 {
		t.Fatalf("again: %v", err)
	}
	for _, to := range []string{CollectionBooked, CollectionSubmitted, CollectionDiscarded} {
		if _, err := s.SetCollectionState(ctx, c.ID, to, true, "sub-kasse"); !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("REJECTED → %s: %v", to, err)
		}
	}
	// Open again: a charge can be cancelled, the next collection takes
	// the other with the report.
	if _, err := s.CancelCharge(ctx, s.mustCurrent(t, member("B"), "2027"), "sub-kasse"); err != nil {
		t.Fatalf("cancel after reject: %v", err)
	}
	*now = now.Add(time.Minute)
	next := confirmCreate(t, s, "2027-03-04")
	if next.NbOfTxs != 1 || next.CtrlSumCents != 12000 {
		t.Fatalf("next %+v", next)
	}
	if _, file, err := s.CollectionFile(ctx, next.ID, "sub-kasse"); err != nil || !strings.Contains(string(file), "<AmdmntInd>true</AmdmntInd>") ||
		!strings.Contains(string(file), "<Id>SMNDA</Id>") {
		t.Fatalf("next file %v\n%s", err, file)
	}
}

// TestBookConcurrent: two bookings at once write one set of payments.
func TestBookConcurrent(t *testing.T) {
	ctx := context.Background()
	s, now := collectStore(t)
	debitMandate(t, s, "2026-01-15", member("A"), member("B"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	seedCharge(t, s, member("B"), "2027", "2027-01-31", 6000, day("2027-01-02"))
	c := submitted(t, s)
	*now = time.Date(2027, 3, 3, 8, 0, 0, 0, time.UTC)
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-kasse")
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := debits(t, s); len(got) != 2 || s.auditCount(t, "SUBMITTED_BOOKED") != 1 {
		t.Fatalf("debits %v", got)
	}
}

// TestBookRestoreLock: a newer or unreadable restore marker locks
// booking and rejecting until it is confirmed.
func TestBookRestoreLock(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	mark := filepath.Join(dir, "restored_at")
	write := func(s string) {
		if err := os.WriteFile(mark, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	now := time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)
	s, err := Open(ctx, storetest.Migrated(t, filepath.Join(dir, "beitraege.db")), Options{Keys: testKeys(t, 1), Now: func() time.Time { return now }, RestoredAtFile: mark})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	setPrefix(t, s)
	setCreditor(t, s, creditorID)
	debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	c := submitted(t, s)
	now = time.Date(2027, 3, 3, 8, 0, 0, 0, time.UTC)
	for _, content := range []string{"2027-03-02T03:00:00Z", "gestern"} {
		write(content)
		for _, to := range []string{CollectionBooked, CollectionRejected} {
			if _, err := s.SetCollectionState(ctx, c.ID, to, true, "sub-kasse"); !errors.Is(err, ErrRestoreUnconfirmed) {
				t.Fatalf("%q %s: %v", content, to, err)
			}
		}
	}
	if got := debits(t, s); len(got) != 0 {
		t.Fatalf("debits while locked %v", got)
	}
	write("2027-03-02T03:00:00Z")
	if _, err := s.AckRestore(ctx, "2027-03-02T03:00:00Z", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if got := debits(t, s); len(got) != 1 {
		t.Fatalf("debits %v", got)
	}
}

// TestBookFailure: when the audit log or the update of a mandate fails,
// no payment stays and the collection stays SUBMITTED.
func TestBookFailure(t *testing.T) {
	for _, trigger := range []string{
		`CREATE TRIGGER fails BEFORE INSERT ON audit BEGIN SELECT RAISE(ABORT, 'disk full'); END`,
		`CREATE TRIGGER fails BEFORE UPDATE ON mandates BEGIN SELECT RAISE(ABORT, 'disk full'); END`,
	} {
		ctx := context.Background()
		s, now := collectStore(t)
		debitMandate(t, s, "2026-01-15", member("A"), member("B"))
		seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
		seedCharge(t, s, member("B"), "2027", "2027-01-31", 6000, day("2027-01-02"))
		c := submitted(t, s)
		*now = time.Date(2027, 3, 3, 8, 0, 0, 0, time.UTC)
		if _, err := s.db.Exec(trigger); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-kasse"); err == nil {
			t.Fatalf("%s: booked", trigger)
		}
		got, err := s.Collection(ctx, c.ID)
		if err != nil || got.State != CollectionSubmitted || *got.BookedCents != 0 || len(debits(t, s)) != 0 {
			t.Fatalf("%s: %+v %v %v", trigger, got, err, debits(t, s))
		}
		if _, err := s.db.Exec(`DROP TRIGGER fails`); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-kasse"); err != nil || len(debits(t, s)) != 2 {
			t.Fatalf("after the failure: %v", err)
		}
	}
}

// TestMigration0007 runs 0007 on a database of B3a-1 with a submitted
// collection and a mandate with a pending SMNDA: they stay, the
// collection can be booked (by iban_changed_on), and a second start
// changes nothing.
func TestMigration0007(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "beitraege.db")
	now := day("2027-03-01").Add(10 * time.Hour)
	b3a1 := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if name >= "migrations/0007" {
			break
		}
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		b3a1[name] = &fstest.MapFile{Data: body}
	}
	if len(b3a1) != 6 {
		t.Fatalf("migrations of B3a-1: %d", len(b3a1))
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, b3a1); err != nil {
		t.Fatal(err)
	}
	keys := testKeys(t, 1)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO settings (id, proration, lead_days, prenotice_days, mandate_prefix, key_check, mandate_seq, creditor_name, creditor_address,
				creditor_id, creditor_iban_enc, creditor_iban_head, creditor_iban_last4, creditor_changed_at)
			VALUES (1, 'MONTHS', 2, 14, 'TSV', ?, 1, 'TSV', 'Am Platz 1', ?, ?, 'DE02', '2051', '2027-01-01T00:00:00.000Z')`,
			[]any{keys.Check(), creditorID, keys.SealCreditor(clubIBAN)}},
		{`INSERT INTO mandates (id, reference, holder_name, iban_enc, iban_hmac, iban_head, iban_last4, signed_on, status, created_at, updated_at,
				amend_smnda, old_iban_enc, iban_changed_on)
			VALUES ('m1', 'TSV-1', 'Hilde', ?, ?, 'DE89', '3000', '2026-01-15', 'ACTIVE', '2026-01-15T00:00:00.000Z', '2027-02-27T00:00:00.000Z',
				1, ?, '2027-02-27')`,
			[]any{keys.Seal("m1", ibanDE), keys.IBANHMAC(ibanDE), keys.SealOld("m1", ibanAT)}},
		{`INSERT INTO payers (member, method, mandate_id) VALUES (?, 'DEBIT', 'm1')`, []any{member("A")}},
		{`INSERT INTO charges (id, member, fee_type_id, department_id, period, revision, due_on, base_cents, amount_cents, created_at, retain_until)
			VALUES ('c1', ?, 'fee-a', 'dep-1', '2027', 1, '2027-01-31', 12000, 12000, '2027-01-02T00:00:00.000Z', '2035-12-31')`, []any{member("A")}},
		{`INSERT INTO collections (id, msg_id, collection_date, count, total_cents, creditor_iban_last4, file_sha256, state, created_by_sub,
				created_at, state_by_sub, state_at, retain_until)
			VALUES ('k1', 'MSG1', '2027-03-03', 1, 12000, '2051', ?, 'SUBMITTED', 'sub-kasse', '2027-02-28T10:00:00.000Z', 'sub-kasse',
				'2027-02-28T10:05:00.000Z', '2035-12-31')`, []any{strings.Repeat("a", 64)}},
		{`INSERT INTO collection_items (id, collection_id, mandate_id, mandate_reference, end_to_end_id, amount_cents, holder_name, iban_last4,
				amend_smnda, retain_until)
			VALUES ('i1', 'k1', 'm1', 'TSV-1', 'E2E1', 12000, 'Hilde', '3000', 1, '2035-12-31')`, nil},
		{`INSERT INTO collection_item_charges (item_id, charge_id, amount_cents) VALUES ('i1', 'c1', 12000)`, nil},
	} {
		if _, err := db.Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s := keyStore(t, path, 1, &now)
	first := schema(t, s)
	if !strings.Contains(first, "0007_booking.sql") || !strings.Contains(first, "payments_debit_once") {
		t.Fatalf("0007 not run:\n%s", first)
	}
	var changedAt *string
	if err := s.db.QueryRow(`SELECT iban_changed_at FROM mandates WHERE id = 'm1'`).Scan(&changedAt); err != nil || changedAt != nil {
		t.Fatalf("iban_changed_at %v %v", changedAt, err)
	}
	now = day("2027-03-03").Add(8 * time.Hour)
	c, err := s.SetCollectionState(ctx, "k1", CollectionBooked, false, "sub-kasse")
	if err != nil || *c.BookedCents != 12000 {
		t.Fatalf("book %+v %v", c, err)
	}
	var smnda, old bool
	if err := s.db.QueryRow(`SELECT amend_smnda, old_iban_enc IS NOT NULL FROM mandates WHERE id = 'm1'`).Scan(&smnda, &old); err != nil || smnda || old {
		t.Fatalf("report not cleared %v %v %v", smnda, old, err)
	}
	s.Close()
	s = keyStore(t, path, 1, &now)
	if second := schema(t, s); second != first {
		t.Fatalf("second start changed the schema:\n%s\n---\n%s", first, second)
	}
}
