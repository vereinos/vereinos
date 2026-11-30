package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"
)

// reportCharge writes a charge of member for feeType in dep and period.
func reportCharge(t *testing.T, s *Store, member, feeType, dep, period string, amount int64) Charge {
	t.Helper()
	sub := "sub-kasse"
	c := Charge{Member: member, FeeTypeID: feeType, DepartmentID: dep, Period: period, Revision: 1, DueOn: "2027-01-31",
		BaseCents: amount, AmountCents: amount, CreatedBySub: &sub}
	if err := s.insertCharge(context.Background(), s.db, &c, day("2027-01-02")); err != nil {
		t.Fatal(err)
	}
	return c
}

func (s *Store) payReport(t *testing.T, chargeID string, cents int64, method string) {
	t.Helper()
	if _, err := s.CreatePayment(context.Background(), Payment{ChargeID: chargeID, AmountCents: cents, PaidOn: "2027-03-09", Method: method}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
}

// reportStore books the collection of bookedFamily (A, B and C in dep-1
// with fee-a) and returns the item of A and B with a fee of 350 for B;
// then in dep-2 with fee-b: A pays 7000 on 5000 and offsets 1000 of it to
// the returned 2027 of dep-1, E pays 5000 on 4000 and gets 500 back, F's
// charge is cancelled, G pays 1000 in cash on 4000 corrected to 2500, H
// owes 2000 for 2027-Q3 and 1000 for 2027-03. A charge of 2026 is never
// in the report.
func reportStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	s, _, c, _, _ := bookedFamily(t)
	fee := int64(350)
	if _, err := s.ReturnItem(ctx, c.Items[0].ID, ReturnInput{ReturnedOn: "2027-03-08", Reason: "AM04", FeeCents: &fee, FeeMember: ptr(member("B")),
		FeeActual: true}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	a1 := s.mustCurrent(t, member("A"), "2027")
	a2 := reportCharge(t, s, member("A"), "fee-b", "dep-2", "2027", 5000)
	s.payReport(t, a2.ID, 7000, "TRANSFER")
	if _, err := s.Offset(ctx, a2.ID, a1, 1000, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	e := reportCharge(t, s, member("E"), "fee-b", "dep-2", "2027", 4000)
	s.payReport(t, e.ID, 5000, "TRANSFER")
	if _, err := s.Refund(ctx, e.ID, 500, "2027-03-09", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	f := reportCharge(t, s, member("F"), "fee-b", "dep-2", "2027", 3000)
	if _, err := s.CancelCharge(ctx, f.ID, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	g := reportCharge(t, s, member("G"), "fee-b", "dep-2", "2027", 4000)
	s.payReport(t, g.ID, 1000, "CASH")
	if _, err := s.CorrectCharge(ctx, g.ID, 2500, nil, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	reportCharge(t, s, member("H"), "fee-b", "dep-2", "2027-Q3", 2000)
	reportCharge(t, s, member("H"), "fee-b", "dep-2", "2027-03", 1000)
	reportCharge(t, s, member("A"), "fee-b", "dep-2", "2026", 9000)
	return s
}

// checkBalance: charged − paid = open − credit, and paid is what its
// parts add up to.
func checkBalance(t *testing.T, what string, s ReportSums) {
	t.Helper()
	if s.ChargedCents-s.PaidCents != s.OpenCents-s.CreditCents {
		t.Errorf("%s: %d − %d ≠ %d − %d", what, s.ChargedCents, s.PaidCents, s.OpenCents, s.CreditCents)
	}
	if s.ReceivedCents-s.ReturnedCents-s.RefundedCents+s.OffsetCents != s.PaidCents {
		t.Errorf("%s: parts of paid %+v", what, s)
	}
}

// TestDepartmentReport: the sums per department and fee type over a
// charge run, transfer, cash, booked direct debit, return with fee,
// refund, offset between two departments, cancellation, correction and
// credit; a member in two departments counts in each and once in the
// total.
func TestDepartmentReport(t *testing.T) {
	s := reportStore(t)
	r, err := s.DepartmentReport(context.Background(), "2027")
	if err != nil {
		t.Fatal(err)
	}
	if r.Within != "2027" || len(r.Departments) != 2 || r.Departments[0].DepartmentID != "dep-1" || r.Departments[1].DepartmentID != "dep-2" {
		t.Fatalf("report %+v", r)
	}
	type rowWant struct {
		name string
		dep  int
		kind string
		want ReportSums
	}
	rows := []rowWant{
		{"dep-1 fee-a: debit, return of A and B, offset to A", 0, ReportKindFee, ReportSums{Members: 3, ChargedCents: 21000, ReceivedCents: 21000,
			ReturnedCents: 18000, ReturnedCount: 1, OffsetCents: 1000, PaidCents: 4000, OpenCents: 17000}},
		{"dep-1 bank fees of the return", 0, ReportKindBankFees, ReportSums{Members: 1, ChargedCents: 350, OpenCents: 350}},
		{"dep-2 fee-b: transfer, refund, offset, cancellation, correction, cash, credit", 1, ReportKindFee, ReportSums{Members: 5,
			ChargedCents: 14500, ReceivedCents: 13000, RefundedCents: 500, OffsetCents: -1000, PaidCents: 11500, OpenCents: 4500, CreditCents: 1500}},
	}
	got := map[string]ReportRow{}
	for i, d := range r.Departments {
		for _, row := range d.Rows {
			got[fmt.Sprint(i, row.Kind)] = row
			checkBalance(t, d.DepartmentID+" "+row.Kind, row.ReportSums)
		}
		checkBalance(t, d.DepartmentID, d.Total)
	}
	if len(got) != len(rows) {
		t.Fatalf("rows %+v", r.Departments)
	}
	for _, tc := range rows {
		row := got[fmt.Sprint(tc.dep, tc.kind)]
		if row.ReportSums != tc.want {
			t.Errorf("%s:\n%+v\nwant %+v", tc.name, row.ReportSums, tc.want)
		}
		if (tc.kind == ReportKindBankFees) != (row.FeeTypeID == nil) {
			t.Errorf("%s: fee type %v", tc.name, row.FeeTypeID)
		}
	}
	for _, tc := range []struct {
		name      string
		got, want ReportSums
	}{
		{"dep-1", r.Departments[0].Total, ReportSums{Members: 3, ChargedCents: 21350, ReceivedCents: 21000, ReturnedCents: 18000, ReturnedCount: 1,
			OffsetCents: 1000, PaidCents: 4000, OpenCents: 17350}},
		{"dep-2", r.Departments[1].Total, got["1fee"].ReportSums},
		{"total: A once", r.Total, ReportSums{Members: 7, ChargedCents: 35850, ReceivedCents: 34000, ReturnedCents: 18000, ReturnedCount: 1,
			RefundedCents: 500, PaidCents: 15500, OpenCents: 21850, CreditCents: 1500}},
	} {
		if tc.got != tc.want {
			t.Errorf("%s:\n%+v\nwant %+v", tc.name, tc.got, tc.want)
		}
	}
	checkBalance(t, "total", r.Total)
}

// TestDepartmentReportMatchesOpenItems: open and credit of the report are
// those of the open items of the same period.
func TestDepartmentReportMatchesOpenItems(t *testing.T) {
	ctx := context.Background()
	s := reportStore(t)
	for _, within := range []string{"2027", "2027-H1", "2027-H2", "2027-Q3", "2027-03", "2026", "2028"} {
		r, err := s.DepartmentReport(ctx, within)
		if err != nil {
			t.Fatal(err)
		}
		var open, credit int64
		for _, state := range []string{"open", "credit"} {
			page, err := s.OpenItems(ctx, OpenItemFilter{State: state, Within: within, Limit: MaxOpenItems})
			if err != nil || page.Next != nil {
				t.Fatalf("%s %s: %+v %v", within, state, page, err)
			}
			for _, it := range page.Items {
				if state == "open" {
					open += it.BalanceCents
				} else {
					credit -= it.BalanceCents
				}
			}
		}
		var depOpen, depCredit int64
		for _, d := range r.Departments {
			depOpen += d.Total.OpenCents
			depCredit += d.Total.CreditCents
		}
		if r.Total.OpenCents != open || r.Total.CreditCents != credit || depOpen != open || depCredit != credit {
			t.Errorf("%s: report %d/%d (departments %d/%d), open items %d/%d", within, r.Total.OpenCents, r.Total.CreditCents, depOpen, depCredit, open, credit)
		}
	}
}

// TestDepartmentReportPeriods: within takes the keys of periodsWithin;
// the bank fees (a year) only in a year; an empty period has no rows and
// zero sums; an invalid one is ErrInvalid.
func TestDepartmentReportPeriods(t *testing.T) {
	ctx := context.Background()
	s := reportStore(t)
	for _, tc := range []struct {
		within        string
		charged       int64
		deps, members int
		bankFees      bool
	}{
		{"2027", 35850, 2, 7, true},
		{"2027-H1", 1000, 1, 1, false},
		{"2027-H2", 2000, 1, 1, false},
		{"2027-Q3", 2000, 1, 1, false},
		{"2027-03", 1000, 1, 1, false},
		{"2027-04", 0, 0, 0, false},
		{"2028", 0, 0, 0, false},
	} {
		r, err := s.DepartmentReport(ctx, tc.within)
		if err != nil {
			t.Fatal(err)
		}
		fees := false
		for _, d := range r.Departments {
			for _, row := range d.Rows {
				fees = fees || row.Kind == ReportKindBankFees
			}
		}
		if r.Total.ChargedCents != tc.charged || len(r.Departments) != tc.deps || r.Total.Members != tc.members || fees != tc.bankFees ||
			r.Departments == nil {
			t.Errorf("%s: %+v", tc.within, r)
		}
		if tc.deps == 0 && r.Total != (ReportSums{}) {
			t.Errorf("%s: sums %+v", tc.within, r.Total)
		}
	}
	for _, within := range []string{"", "27", "2027-H3", "2027-13", "1899", "2027-Q1x"} {
		if _, err := s.DepartmentReport(ctx, within); !errors.Is(err, ErrInvalid) || err.Error() != "store: invalid: within" {
			t.Errorf("%q: %v", within, err)
		}
	}
}

// TestReportLabel: names from the core, departments and fee types by
// name, unknown ones (deleted at the core) after them by ID, the bank fees
// last.
func TestReportLabel(t *testing.T) {
	str := func(s string) *string { return &s }
	r := DepartmentReport{Departments: []ReportDepartment{
		{DepartmentID: "dep-z", Rows: []ReportRow{{Kind: ReportKindFee, FeeTypeID: str("f-1")}}},
		{DepartmentID: "dep-b", Rows: []ReportRow{
			{Kind: ReportKindBankFees}, {Kind: ReportKindFee, FeeTypeID: str("f-gone")}, {Kind: ReportKindFee, FeeTypeID: str("f-2")},
			{Kind: ReportKindFee, FeeTypeID: str("f-1")},
		}},
		{DepartmentID: "dep-a"},
		{DepartmentID: "dep-c"},
	}}
	r.Label(map[string]string{"dep-b": "Fußball", "dep-c": "Abteilung C", "dep-z": ""}, map[string]string{"f-1": "Jahresbeitrag", "f-2": "Aufnahme"})
	var got []string
	for _, d := range r.Departments {
		name := "<nil>"
		if d.DepartmentName != nil {
			name = *d.DepartmentName
		}
		got = append(got, d.DepartmentID+"="+name)
	}
	if fmt.Sprint(got) != "[dep-c=Abteilung C dep-b=Fußball dep-a=<nil> dep-z=<nil>]" {
		t.Fatalf("departments %v", got)
	}
	var rows []string
	for _, row := range r.Departments[1].Rows {
		switch {
		case row.FeeTypeID == nil:
			rows = append(rows, row.Kind)
		case row.FeeTypeName == nil:
			rows = append(rows, *row.FeeTypeID+"=<nil>")
		default:
			rows = append(rows, *row.FeeTypeID+"="+*row.FeeTypeName)
		}
	}
	if fmt.Sprint(rows) != "[f-2=Aufnahme f-1=Jahresbeitrag f-gone=<nil> bank_fees]" {
		t.Fatalf("rows %v", rows)
	}
}

// TestDepartmentReportOverflow: sums beyond int64 are an error, not a
// wrong number.
// TestDepartmentReportReturnWithoutItem: a RETURN without its item (the
// trigger forbids it, older data might hold one) counts in the amount,
// not as a returned item.
func TestDepartmentReportReturnWithoutItem(t *testing.T) {
	ctx := context.Background()
	s := reportStore(t)
	var id string
	if err := s.db.QueryRow(`SELECT id FROM charges WHERE period = '2027-03'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`DROP TRIGGER payments_return_reason`,
		`INSERT INTO payments (id, charge_id, amount_cents, paid_on, method, created_at, retain_until)
			VALUES ('ret-no-item', '` + id + `', -400, '2027-03-04', 'RETURN', '2027-03-04T08:00:00.000Z', '2035-12-31')`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	r, err := s.DepartmentReport(ctx, "2027-03")
	if err != nil {
		t.Fatal(err)
	}
	want := ReportSums{Members: 1, ChargedCents: 1000, ReturnedCents: 400, PaidCents: -400, OpenCents: 1400}
	if r.Total != want {
		t.Errorf("total %+v\nwant %+v", r.Total, want)
	}
	checkBalance(t, "total", r.Total)
}

func TestDepartmentReportOverflow(t *testing.T) {
	tl := newTally()
	if err := tl.add(reportKey{member: "a", charged: math.MaxInt64}); err != nil {
		t.Fatal(err)
	}
	if err := tl.add(reportKey{member: "b", charged: 1}); !errors.Is(err, errOverflow) {
		t.Fatalf("overflow: %v", err)
	}
}
