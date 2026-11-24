package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// bookedFamily books the collection of 2027-03-03: the mandate of A
// (12000) and B (6000) and that of C (3000); today is then 2027-03-10.
// Items[0] is the family's, Items[1] C's.
func bookedFamily(t *testing.T) (*Store, *time.Time, Collection, Mandate, Mandate) {
	t.Helper()
	s, now := collectStore(t)
	family := debitMandate(t, s, "2026-01-15", member("A"), member("B"))
	cleo := debitMandate(t, s, "2026-01-15", member("C"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	seedCharge(t, s, member("B"), "2027", "2027-01-31", 6000, day("2027-01-02"))
	seedCharge(t, s, member("C"), "2027", "2027-01-31", 3000, day("2027-01-02"))
	c := submitted(t, s)
	*now = time.Date(2027, 3, 3, 8, 0, 0, 0, time.UTC)
	if _, err := s.SetCollectionState(context.Background(), c.ID, CollectionBooked, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	*now = time.Date(2027, 3, 10, 8, 0, 0, 0, time.UTC)
	if len(c.Items) != 2 || c.Items[0].AmountCents != 18000 || c.Items[1].AmountCents != 3000 {
		t.Fatalf("items %+v", c.Items)
	}
	return s, now, c, family, cleo
}

// returns lists the RETURN payments as "member:amount:paid_on:reason".
func returns(t *testing.T, s *Store) []string {
	t.Helper()
	rows, err := s.db.Query(`SELECT c.member, p.amount_cents, p.paid_on, p.return_reason, p.retain_until FROM payments p
		JOIN charges c ON c.id = p.charge_id WHERE p.method = 'RETURN' ORDER BY c.member`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var m, on, reason, retain string
		var n int64
		if err := rows.Scan(&m, &n, &on, &reason, &retain); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%s:%d:%s:%s:%s", m[:1], n, on, reason, retain))
	}
	return out
}

func (s *Store) openCents(t *testing.T, m string) int64 {
	t.Helper()
	c, err := charge(context.Background(), s.db, s.mustCurrent(t, member(m), "2027"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := balance(context.Background(), s.db, c)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (s *Store) auditDetails(t *testing.T, action string) []string {
	t.Helper()
	rows, err := s.db.Query(`SELECT coalesce(object_id, '') || ' ' || coalesce(detail, '') FROM audit WHERE action = ? ORDER BY rowid`, action)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

// TestReturnItem: a return books one RETURN per charge of the item in
// the amount of its DEBIT, opens the keys again and writes RETURN_BOOKED;
// a second return of the same item is refused.
func TestReturnItem(t *testing.T) {
	ctx := context.Background()
	s, _, c, family, _ := bookedFamily(t)
	item := c.Items[0].ID
	res, err := s.ReturnItem(ctx, item, ReturnInput{ReturnedOn: "2027-03-08", Reason: "AM04"}, "sub-kasse")
	if err != nil || res.FeeChargeID != nil || res.Item.ID != item || res.Item.Returned == nil ||
		*res.Item.Returned != (ItemReturn{ReturnedOn: "2027-03-08", Reason: "AM04"}) {
		t.Fatalf("return %+v %v", res, err)
	}
	want := "[A:-12000:2027-03-08:AM04:2035-12-31 B:-6000:2027-03-08:AM04:2035-12-31]"
	if got := returns(t, s); fmt.Sprint(got) != want {
		t.Fatalf("returns %v", got)
	}
	if s.openCents(t, "A") != 12000 || s.openCents(t, "B") != 6000 || s.openCents(t, "C") != 0 {
		t.Fatalf("open %d %d %d", s.openCents(t, "A"), s.openCents(t, "B"), s.openCents(t, "C"))
	}
	if got := s.auditDetails(t, AuditReturnBooked); fmt.Sprint(got) != "["+item+" INSUFFICIENT_FUNDS]" {
		t.Fatalf("audit %v", got)
	}
	if m, err := s.Mandate(ctx, family.ID); err != nil || m.Status != mandateStatusAct || m.EndedOn != nil {
		t.Fatalf("mandate %+v %v", m, err)
	}
	if _, err := s.ReturnItem(ctx, item, ReturnInput{ReturnedOn: "2027-03-09", Reason: "MS02"}, "sub-kasse"); !errors.Is(err, ErrAlreadyReturned) {
		t.Fatalf("again: %v", err)
	}
	got, err := s.Collection(ctx, c.ID)
	if err != nil || got.Items[0].Returned == nil || got.Items[1].Returned != nil || *got.BookedCents != 21000 {
		t.Fatalf("collection %+v %v", got, err)
	}
	if _, err := s.ReturnItem(ctx, "nope", ReturnInput{ReturnedOn: "2027-03-08", Reason: "AM04"}, "sub-kasse"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown item: %v", err)
	}
	// The detail of the charge shows the reason code.
	d, err := s.ChargeWithPayments(ctx, s.mustCurrent(t, member("A"), "2027"))
	if err != nil || len(d.Payments) != 2 || d.Payments[1].ReturnReason == nil || *d.Payments[1].ReturnReason != "AM04" ||
		d.Payments[0].ReturnReason != nil {
		t.Fatalf("detail %+v %v", d, err)
	}
}

// TestReturnConcurrent: returns of one item at the same time book it
// once.
func TestReturnConcurrent(t *testing.T) {
	s, _, c, _, _ := bookedFamily(t)
	var wg sync.WaitGroup
	errs := make([]error, 6)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.ReturnItem(context.Background(), c.Items[0].ID, ReturnInput{ReturnedOn: "2027-03-08", Reason: "AM04"}, "sub-kasse")
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, ErrAlreadyReturned):
			t.Fatal(err)
		}
	}
	if got := returns(t, s); ok != 1 || len(got) != 2 || len(s.auditDetails(t, AuditReturnBooked)) != 1 {
		t.Fatalf("ok %d, returns %v", ok, got)
	}
	// The index stops a second set even without the check of the store.
	if _, err := s.db.Exec(`INSERT INTO payments (id, charge_id, amount_cents, paid_on, method, collection_item_id, return_reason, created_at, retain_until)
		SELECT 'x', charge_id, -1, paid_on, 'RETURN', collection_item_id, 'AM04', created_at, retain_until FROM payments WHERE method = 'RETURN' LIMIT 1`); err == nil {
		t.Fatal("second RETURN of a charge of an item allowed")
	}
}

// TestReturnNotBooked: only an item of a booked collection can be
// returned.
func TestReturnNotBooked(t *testing.T) {
	ctx := context.Background()
	for _, to := range []string{CollectionCreated, CollectionSubmitted, CollectionDiscarded, CollectionRejected} {
		s, _ := collectStore(t)
		debitMandate(t, s, "2026-01-15", member("A"))
		seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
		c := confirmCreate(t, s, "2027-03-03")
		for _, step := range map[string][]string{CollectionSubmitted: {CollectionSubmitted}, CollectionDiscarded: {CollectionDiscarded},
			CollectionRejected: {CollectionSubmitted, CollectionRejected}}[to] {
			if _, err := s.SetCollectionState(ctx, c.ID, step, true, "sub-kasse"); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.ReturnItem(ctx, c.Items[0].ID, ReturnInput{ReturnedOn: "2027-03-01", Reason: "AM04"}, "sub-kasse"); !errors.Is(err, ErrCollectionNotBooked) {
			t.Errorf("%s: %v", to, err)
		}
		if n := rowCounts(t, s)["payments"]; n != 0 {
			t.Errorf("%s: %d payments", to, n)
		}
	}
}

func TestReturnDeadline(t *testing.T) {
	for _, tc := range []struct{ collected, want string }{
		{"2027-03-03", "2028-04-03"},
		{"2027-01-31", "2028-02-29"},
		{"2026-01-31", "2027-02-28"},
		{"2027-12-31", "2029-01-31"},
	} {
		if got := ReturnDeadline(day(tc.collected)).Format(dateLayout); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.collected, got, tc.want)
		}
	}
}

// TestReturnDates: returned_on lies from the day of collection to today
// and at most ReturnMonths after the day of collection.
func TestReturnDates(t *testing.T) {
	ctx := context.Background()
	s, now, c, _, _ := bookedFamily(t)
	item := c.Items[1].ID
	*now = time.Date(2028, 5, 1, 8, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		on   string
		want error
	}{
		{"2027-03-02", ErrInvalid},
		{"2028-05-02", ErrInvalid},
		{"2027-3-5", ErrInvalid},
		{"", ErrInvalid},
		{"2028-04-04", ErrReturnTooLate},
		{"2028-04-30", ErrReturnTooLate},
	} {
		if _, err := s.ReturnItem(ctx, item, ReturnInput{ReturnedOn: tc.on, Reason: "MD01"}, "sub-kasse"); !errors.Is(err, tc.want) {
			t.Errorf("%q: %v, want %v", tc.on, err, tc.want)
		}
	}
	if got := returns(t, s); len(got) != 0 {
		t.Fatalf("returns %v", got)
	}
	for _, on := range []string{"2028-04-03"} {
		if _, err := s.ReturnItem(ctx, item, ReturnInput{ReturnedOn: on, Reason: "MD01"}, "sub-kasse"); err != nil {
			t.Fatalf("%s: %v", on, err)
		}
	}
	s2, _, c2, _, _ := bookedFamily(t)
	if _, err := s2.ReturnItem(ctx, c2.Items[1].ID, ReturnInput{ReturnedOn: "2027-03-03", Reason: "AM04"}, "sub-kasse"); err != nil {
		t.Fatalf("on the day of collection: %v", err)
	}
}

// TestReturnMandate: MD01 and AC04 make the mandate INVALID from the day
// of the return; every other code leaves it.
func TestReturnMandate(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		reason, detail string
		invalid        bool
	}{
		{"MD01", "NOT_AUTHORISED", true},
		{"AC04", "ACCOUNT_CLOSED", true},
		{"MD06", "REFUND_REQUEST", false},
		{"AM04", "INSUFFICIENT_FUNDS", false},
		{"AC06", "ACCOUNT_BLOCKED", false},
		{"MS02", "REFUSED_BY_DEBTOR", false},
		{"SL01", "DEBTOR_BANK_SERVICE", false},
		{"OTHER", "OTHER", false},
	} {
		s, _, c, _, cleo := bookedFamily(t)
		if _, err := s.ReturnItem(ctx, c.Items[1].ID, ReturnInput{ReturnedOn: "2027-03-08", Reason: tc.reason}, "sub-kasse"); err != nil {
			t.Fatalf("%s: %v", tc.reason, err)
		}
		m, err := s.Mandate(ctx, cleo.ID)
		if err != nil {
			t.Fatal(err)
		}
		var retain *string
		if err := s.db.QueryRow(`SELECT retain_until FROM mandates WHERE id = ?`, cleo.ID).Scan(&retain); err != nil {
			t.Fatal(err)
		}
		changed := s.auditDetails(t, AuditMandateChanged)
		if tc.invalid {
			// Last collected 2027-03-03, ended 2027-03-08: 14 months after.
			if m.Status != mandateStatusInvalid || m.EndedOn == nil || *m.EndedOn != "2027-03-08" || retain == nil || *retain != "2028-05-08" ||
				changed[len(changed)-1] != cleo.ID+" INVALID" {
				t.Errorf("%s: %+v %v %v", tc.reason, m, retain, changed)
			}
		} else if m.Status != mandateStatusAct || m.EndedOn != nil || retain != nil || strings.Contains(fmt.Sprint(changed), "INVALID") {
			t.Errorf("%s: %+v %v", tc.reason, m, changed)
		}
		if got := s.auditDetails(t, AuditReturnBooked); fmt.Sprint(got) != "["+c.Items[1].ID+" "+tc.detail+"]" {
			t.Errorf("%s: audit %v", tc.reason, got)
		}
	}
	s, _, c, _, _ := bookedFamily(t)
	for _, reason := range []string{"XX01", "", "am04", "AM04 "} {
		if _, err := s.ReturnItem(ctx, c.Items[1].ID, ReturnInput{ReturnedOn: "2027-03-08", Reason: reason}, "sub-kasse"); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v", reason, err)
		}
	}
	ch := s.mustCurrent(t, member("C"), "2027")
	for _, q := range []string{
		`INSERT INTO payments (id, charge_id, amount_cents, paid_on, method, collection_item_id, return_reason, created_at, retain_until)
			VALUES ('r', '` + ch + `', -1, '2027-03-08', 'RETURN', '` + c.Items[1].ID + `', 'XX01', '2027-03-08', '2035-12-31')`,
		`INSERT INTO payments (id, charge_id, amount_cents, paid_on, method, collection_item_id, return_reason, created_at, retain_until)
			VALUES ('r', '` + ch + `', -1, '2027-03-08', 'RETURN', '` + c.Items[1].ID + `', NULL, '2027-03-08', '2035-12-31')`,
		`INSERT INTO payments (id, charge_id, amount_cents, paid_on, method, return_reason, created_at, retain_until)
			VALUES ('r', '` + ch + `', -1, '2027-03-08', 'RETURN', 'AM04', '2027-03-08', '2035-12-31')`,
		`INSERT INTO payments (id, charge_id, amount_cents, paid_on, method, return_reason, created_at, retain_until)
			VALUES ('r', '` + ch + `', 1, '2027-03-08', 'CASH', 'AM04', '2027-03-08', '2035-12-31')`,
	} {
		if _, err := s.db.Exec(q); err == nil || !strings.Contains(err.Error(), "invalid return") {
			t.Errorf("%s: %v", q, err)
		}
	}
}

// TestRecollect: a returned key is skipped as returned; it is collected
// again only when its item is ticked, and only after AM04, MS02 or SL01
// with a valid mandate and a key still open.
func TestRecollect(t *testing.T) {
	ctx := context.Background()
	s, _, c, _, _ := bookedFamily(t)
	pv, err := s.PreviewCollection(ctx, "")
	if err != nil || len(pv.Recollect) != 0 || pv.NbOfTxs != 0 || pv.Recollect == nil {
		t.Fatalf("without returns %+v %v", pv, err)
	}
	item := c.Items[0]
	if _, err := s.ReturnItem(ctx, item.ID, ReturnInput{ReturnedOn: "2027-03-08", Reason: "AM04"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	pv, err = s.PreviewCollection(ctx, "")
	want := RecollectItem{ID: item.ID, MandateReference: item.MandateReference, AmountCents: 18000, Reason: "AM04", ReturnedOn: "2027-03-08"}
	if err != nil || pv.NbOfTxs != 0 || len(pv.Recollect) != 1 || pv.Recollect[0] != want {
		t.Fatalf("preview %+v %v", pv, err)
	}
	if r := skippedReasons(pv); r[member("A")+" 2027"] != SkipReturned || r[member("B")+" 2027"] != SkipReturned || len(r) != 2 {
		t.Fatalf("skipped %v", r)
	}
	if _, err := s.CreateCollection(ctx, pv.CollectionDate, nil, "sub-kasse"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("without recollect: %v", err)
	}
	before := rowCounts(t, s)
	for _, ids := range [][]string{{"nope"}, {item.ID, c.Items[1].ID}} {
		if _, err := s.PreviewCollection(ctx, "", ids...); !errors.Is(err, ErrRecollectInvalid) {
			t.Fatalf("preview %v: %v", ids, err)
		}
		if _, err := s.CreateCollection(ctx, pv.CollectionDate, nil, "sub-kasse", ids...); !errors.Is(err, ErrRecollectInvalid) {
			t.Fatalf("create %v: %v", ids, err)
		}
	}
	if _, err := s.CreateCollection(ctx, pv.CollectionDate, nil, "sub-kasse", item.ID, item.ID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("duplicate: %v", err)
	}
	if after := rowCounts(t, s); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatalf("rows %v → %v", before, after)
	}
	ticked, err := s.PreviewCollection(ctx, "", item.ID)
	if err != nil || ticked.NbOfTxs != 1 || ticked.CtrlSumCents != 18000 || len(ticked.Skipped) != 0 || len(ticked.Recollect) != 1 {
		t.Fatalf("ticked %+v %v", ticked, err)
	}
	second, err := s.CreateCollection(ctx, ticked.CollectionDate, nil, "sub-kasse", item.ID)
	if err != nil || second.NbOfTxs != ticked.NbOfTxs || second.CtrlSumCents != ticked.CtrlSumCents {
		t.Fatalf("second %+v %v", second, err)
	}
	pv, err = s.PreviewCollection(ctx, "")
	if err != nil || len(pv.Recollect) != 0 || skippedReasons(pv)[member("A")+" 2027"] != SkipInCollection {
		t.Fatalf("after the second %+v %v", pv, err)
	}
	// Discarded, the key is returned again.
	if _, err := s.SetCollectionState(ctx, second.ID, CollectionDiscarded, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if pv, err = s.PreviewCollection(ctx, ""); err != nil || len(pv.Recollect) != 1 || skippedReasons(pv)[member("A")+" 2027"] != SkipReturned {
		t.Fatalf("after discarding %+v %v", pv, err)
	}
}

// TestRecollectNot: which returned items the preview does not offer.
func TestRecollectNot(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, reason string
		after        func(t *testing.T, s *Store, family Mandate)
	}{
		{"AC04", "AC04", nil},
		{"AC06", "AC06", nil},
		{"MD01", "MD01", nil},
		{"MD06", "MD06", nil},
		{"OTHER", "OTHER", nil},
		{"revoked", "AM04", func(t *testing.T, s *Store, m Mandate) {
			if _, err := s.RevokeMandate(ctx, m.ID, "2027-03-09", "sub-kasse"); err != nil {
				t.Fatal(err)
			}
		}},
		{"expired", "AM04", func(t *testing.T, s *Store, m Mandate) {
			if _, err := s.db.Exec(`UPDATE mandates SET status = 'EXPIRED', ended_on = '2027-03-09', retain_until = '2028-05-09' WHERE id = ?`, m.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{"expiring before the day", "SL01", func(t *testing.T, s *Store, m Mandate) {
			if _, err := s.db.Exec(`UPDATE mandates SET signed_on = '2024-01-01', last_collected_on = '2024-03-11' WHERE id = ?`, m.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{"paid", "MS02", func(t *testing.T, s *Store, _ Mandate) {
			for _, m := range []string{"A", "B"} {
				if _, err := s.CreatePayment(ctx, Payment{ChargeID: s.mustCurrent(t, member(m), "2027"), AmountCents: 18000, PaidOn: "2027-03-09",
					Method: "TRANSFER"}, "sub-kasse"); err != nil {
					t.Fatal(err)
				}
			}
		}},
	} {
		s, _, c, family, _ := bookedFamily(t)
		if _, err := s.ReturnItem(ctx, c.Items[0].ID, ReturnInput{ReturnedOn: "2027-03-08", Reason: tc.reason}, "sub-kasse"); err != nil {
			t.Fatal(err)
		}
		if tc.after != nil {
			tc.after(t, s, family)
		}
		pv, err := s.PreviewCollection(ctx, "2027-03-12")
		if err != nil || len(pv.Recollect) != 0 || pv.NbOfTxs != 0 {
			t.Errorf("%s: %+v %v", tc.name, pv, err)
		}
		if _, err := s.CreateCollection(ctx, "2027-03-12", nil, "sub-kasse", c.Items[0].ID); !errors.Is(err, ErrRecollectInvalid) {
			t.Errorf("%s: create %v", tc.name, err)
		}
	}
}

// TestReturnFee: the bank fee becomes one charge of kind return_fee of
// the chosen member; it is never collected and can be cancelled or paid
// by transfer.
func TestReturnFee(t *testing.T) {
	ctx := context.Background()
	fee := func(cents int64) *int64 { return &cents }
	s, _, c, _, _ := bookedFamily(t)
	family := c.Items[0].ID
	for _, tc := range []struct {
		in   ReturnInput
		want error
	}{
		{ReturnInput{FeeCents: fee(350), FeeMember: ptr(member("B"))}, ErrFeeNotConfirmed},
		{ReturnInput{FeeCents: fee(350), FeeActual: true}, ErrInvalid},
		{ReturnInput{FeeCents: fee(350), FeeMember: ptr(member("C")), FeeActual: true}, ErrInvalid},
		{ReturnInput{FeeCents: fee(350), FeeMember: ptr("kein Mitglied"), FeeActual: true}, ErrInvalid},
		{ReturnInput{FeeCents: fee(0), FeeMember: ptr(member("B")), FeeActual: true}, ErrInvalid},
		{ReturnInput{FeeCents: fee(5001), FeeMember: ptr(member("B")), FeeActual: true}, ErrInvalid},
		{ReturnInput{FeeMember: ptr(member("B"))}, ErrInvalid},
		{ReturnInput{Reason: "MD01", FeeCents: fee(350), FeeMember: ptr(member("B")), FeeActual: true}, ErrFeeNotAllowed},
	} {
		in := tc.in
		in.ReturnedOn = "2027-03-08"
		if in.Reason == "" {
			in.Reason = "AM04"
		}
		if _, err := s.ReturnItem(ctx, family, in, "sub-kasse"); !errors.Is(err, tc.want) {
			t.Errorf("%+v: %v, want %v", tc.in, err, tc.want)
		}
	}
	if got := returns(t, s); len(got) != 0 {
		t.Fatalf("returns %v", got)
	}
	res, err := s.ReturnItem(ctx, family, ReturnInput{ReturnedOn: "2027-03-08", Reason: "AM04", FeeCents: fee(350), FeeMember: ptr(member("B")),
		FeeActual: true}, "sub-kasse")
	if err != nil || res.FeeChargeID == nil {
		t.Fatalf("return %+v %v", res, err)
	}
	f, err := charge(ctx, s.db, *res.FeeChargeID)
	if err != nil || f.Member != member("B") || f.FeeTypeID != "rf:"+family || f.Kind != KindReturnFee || f.DepartmentID != "dep-1" ||
		f.Period != "2027" || f.DueOn != "2027-03-08" || f.Revision != 1 || f.BaseCents != 350 || f.AmountCents != 350 || f.RetainUntil != "2035-12-31" {
		t.Fatalf("fee %+v %v", f, err)
	}
	page, err := s.OpenItems(ctx, OpenItemFilter{Member: member("B")})
	if err != nil || len(page.Items) != 2 || page.Items[0].Kind != KindFee || page.Items[1].Kind != KindReturnFee || page.Items[1].BalanceCents != 350 {
		t.Fatalf("open items %+v %v", page, err)
	}
	pv, err := s.PreviewCollection(ctx, "", family)
	if err != nil || pv.NbOfTxs != 1 || pv.CtrlSumCents != 18000 || len(pv.Skipped) != 1 || pv.Skipped[0].Reason != SkipReturnFee ||
		pv.Skipped[0].OpenCents != 350 {
		t.Fatalf("preview %+v %v", pv, err)
	}
	if _, err := s.CreatePayment(ctx, Payment{ChargeID: f.ID, AmountCents: 350, PaidOn: "2027-03-09", Method: "TRANSFER"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if b, err := balance(ctx, s.db, f); err != nil || b != 0 {
		t.Fatalf("paid %d %v", b, err)
	}
	cancel, err := s.CancelCharge(ctx, f.ID, "sub-kasse")
	if err != nil || cancel.Kind != KindReturnFee || cancel.AmountCents != -350 {
		t.Fatalf("cancel %+v %v", cancel, err)
	}

	// One member alone needs no fee_member; a failing charge rolls the
	// whole return back.
	s2, _, c2, _, _ := bookedFamily(t)
	in := ReturnInput{ReturnedOn: "2027-03-08", Reason: "AM04", FeeCents: fee(5000), FeeActual: true}
	if _, err := s2.db.Exec(`CREATE TRIGGER fails BEFORE INSERT ON charges BEGIN SELECT RAISE(ABORT, 'disk full'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.ReturnItem(ctx, c2.Items[1].ID, in, "sub-kasse"); err == nil {
		t.Fatal("returned without fee")
	}
	if got := returns(t, s2); len(got) != 0 || len(s2.auditDetails(t, AuditReturnBooked)) != 0 {
		t.Fatalf("after the failure %v", got)
	}
	if _, err := s2.db.Exec(`DROP TRIGGER fails`); err != nil {
		t.Fatal(err)
	}
	res, err = s2.ReturnItem(ctx, c2.Items[1].ID, in, "sub-kasse")
	if err != nil || res.FeeChargeID == nil {
		t.Fatalf("one member %+v %v", res, err)
	}
	if f, err := charge(ctx, s2.db, *res.FeeChargeID); err != nil || f.Member != member("C") || f.AmountCents != 5000 {
		t.Fatalf("fee %+v %v", f, err)
	}
	// MD06 (refund by the payer) allows a fee, unlike MD01.
	s3, _, c3, _, _ := bookedFamily(t)
	res, err = s3.ReturnItem(ctx, c3.Items[1].ID, ReturnInput{ReturnedOn: "2027-03-08", Reason: "MD06", FeeCents: fee(350), FeeActual: true}, "sub-kasse")
	if err != nil || res.FeeChargeID == nil {
		t.Fatalf("MD06 with a fee %+v %v", res, err)
	}
	// The fee type of a return fee is no fee type of a rate.
	if err := rate("rf:x", "2027-01-01", 100, "YEAR", 0).Validate(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("rate of a return fee: %v", err)
	}
}

// TestMigration0008: the index and the trigger of returns are there, and
// a second start changes nothing (TestSchema).
func TestMigration0008(t *testing.T) {
	s := open(t)
	sch := schema(t, s)
	for _, want := range []string{"0008_returns.sql", "index payments_return_once", "trigger payments_return_reason"} {
		if !strings.Contains(sch, want) {
			t.Errorf("schema lacks %q", want)
		}
	}
}
