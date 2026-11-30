package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
)

// The kinds of a row of the department report.
const (
	ReportKindFee = "fee"
	// ReportKindBankFees sums the bank fees of returns (KindReturnFee) of
	// a department in one row.
	ReportKindBankFees = "bank_fees"
)

// ReportSums are the amounts of a row, a department or the whole report.
// Paid is the sum of every payment: Received − Returned − Refunded +
// Offset. Open and Credit are summed per key (member, fee type, period),
// so Charged − Paid = Open − Credit everywhere. Members and ReturnedCount
// count distinct members and distinct collection items: a department or
// the total counts each once, so they are not the sum of their rows.
type ReportSums struct {
	Members       int   `json:"members"`
	ChargedCents  int64 `json:"charged_cents"`
	ReceivedCents int64 `json:"received_cents"`
	ReturnedCents int64 `json:"returned_cents"`
	ReturnedCount int   `json:"returned_count"`
	RefundedCents int64 `json:"refunded_cents"`
	OffsetCents   int64 `json:"offset_cents"`
	PaidCents     int64 `json:"paid_cents"`
	OpenCents     int64 `json:"open_cents"`
	CreditCents   int64 `json:"credit_cents"`
}

// ReportRow is a fee type of a department, or its bank fees (FeeTypeID
// nil). FeeTypeName is set by Label.
type ReportRow struct {
	Kind        string  `json:"kind"`
	FeeTypeID   *string `json:"fee_type_id"`
	FeeTypeName *string `json:"fee_type_name"`
	ReportSums
}

// ReportDepartment is a department with its rows and their sum.
// DepartmentName is set by Label; nil when the core does not know it.
type ReportDepartment struct {
	DepartmentID   string      `json:"department_id"`
	DepartmentName *string     `json:"department_name"`
	Rows           []ReportRow `json:"rows"`
	Total          ReportSums  `json:"total"`
}

// DepartmentReport is the account of the fees of every key whose period
// lies wholly in Within, per department and fee type: only sums and
// counts, no member.
type DepartmentReport struct {
	Within      string             `json:"within"`
	Departments []ReportDepartment `json:"departments"`
	Total       ReportSums         `json:"total"`
}

// reportTally adds keys up and counts members and returned items once.
type reportTally struct {
	sums    ReportSums
	members map[string]bool
	items   map[string]bool
}

func newTally() *reportTally {
	return &reportTally{members: map[string]bool{}, items: map[string]bool{}}
}

// reportKey is the balance of one key with what makes up its payments.
type reportKey struct {
	member                                              string
	charged, received, returned, refunded, offset, paid int64
	returnedItems                                       []string
}

func (t *reportTally) add(k reportKey) error {
	s := &t.sums
	open, credit := int64(0), int64(0)
	balance, err := subCents(k.charged, k.paid)
	if err != nil {
		return err
	}
	if balance > 0 {
		open = balance
	} else {
		credit = -balance
	}
	for _, f := range []struct {
		sum *int64
		v   int64
	}{
		{&s.ChargedCents, k.charged}, {&s.ReceivedCents, k.received}, {&s.ReturnedCents, k.returned}, {&s.RefundedCents, k.refunded},
		{&s.OffsetCents, k.offset}, {&s.PaidCents, k.paid}, {&s.OpenCents, open}, {&s.CreditCents, credit},
	} {
		if *f.sum, err = addCents(*f.sum, f.v); err != nil {
			return err
		}
	}
	t.members[k.member] = true
	for _, it := range k.returnedItems {
		t.items[it] = true
	}
	s.Members, s.ReturnedCount = len(t.members), len(t.items)
	return nil
}

// DepartmentReport sums every key (member, fee type, period) whose period
// lies wholly in within (as OpenItemFilter.Within) per department and fee
// type, in one query. The department of a key is that of its highest
// revision, as with OpenItems; the bank fees of returns go into one row
// per department. Payments count whenever they were made: the report is
// by period of the fee, not by day of payment. Rows are by fee type ID,
// departments by ID; Label names and sorts them.
func (s *Store) DepartmentReport(ctx context.Context, within string) (DepartmentReport, error) {
	periods, err := periodsWithin(within)
	if err != nil {
		return DepartmentReport{}, invalid("within")
	}
	raw, _ := json.Marshal(periods) // strings always encode
	rows, err := s.db.QueryContext(ctx, `WITH c AS (
			SELECT id, member, fee_type_id, period, department_id, revision, amount_cents, cancels_charge_id IS NULL AS original
			FROM charges WHERE period IN (SELECT value FROM json_each(:within))
		), k AS (
			SELECT member, fee_type_id, period, sum(amount_cents) AS charged FROM c GROUP BY member, fee_type_id, period
		), cur AS (
			SELECT member, fee_type_id, period, department_id,
				row_number() OVER (PARTITION BY member, fee_type_id, period ORDER BY revision DESC) AS rn
			FROM c WHERE original
		), p AS (
			SELECT c.member, c.fee_type_id, c.period,
				sum(CASE WHEN p.method IN ('DEBIT', 'TRANSFER', 'CASH', 'OTHER') THEN p.amount_cents ELSE 0 END) AS received,
				sum(CASE WHEN p.method = 'RETURN' THEN -p.amount_cents ELSE 0 END) AS returned,
				sum(CASE WHEN p.method = 'REFUND' THEN -p.amount_cents ELSE 0 END) AS refunded,
				sum(CASE WHEN p.method = 'OFFSET' THEN p.amount_cents ELSE 0 END) AS offset,
				sum(p.amount_cents) AS paid,
				json_group_array(p.collection_item_id) FILTER (WHERE p.method = 'RETURN' AND p.collection_item_id IS NOT NULL) AS items
			FROM payments p JOIN c ON c.id = p.charge_id
			GROUP BY c.member, c.fee_type_id, c.period
		)
		SELECT k.member, k.fee_type_id, cur.department_id, k.charged, coalesce(p.received, 0), coalesce(p.returned, 0),
			coalesce(p.refunded, 0), coalesce(p.offset, 0), coalesce(p.paid, 0), coalesce(p.items, '[]')
		FROM k JOIN cur ON cur.member = k.member AND cur.fee_type_id = k.fee_type_id AND cur.period = k.period AND cur.rn = 1
		LEFT JOIN p ON p.member = k.member AND p.fee_type_id = k.fee_type_id AND p.period = k.period`,
		sql.Named("within", string(raw)))
	if err != nil {
		return DepartmentReport{}, fmt.Errorf("store: department report: %w", err)
	}
	defer rows.Close()

	type rowID struct{ department, kind, feeType string }
	tallies := map[rowID]*reportTally{}
	departments := map[string]*reportTally{}
	total := newTally()
	for rows.Next() {
		var k reportKey
		var feeType, department, items string
		if err := rows.Scan(&k.member, &feeType, &department, &k.charged, &k.received, &k.returned, &k.refunded, &k.offset, &k.paid,
			&items); err != nil {
			return DepartmentReport{}, fmt.Errorf("store: department report: %w", err)
		}
		if err := json.Unmarshal([]byte(items), &k.returnedItems); err != nil {
			return DepartmentReport{}, fmt.Errorf("store: department report: %w", err)
		}
		id := rowID{department, ReportKindFee, feeType}
		if isReturnFee(feeType) {
			id = rowID{department, ReportKindBankFees, ""}
		}
		if tallies[id] == nil {
			tallies[id] = newTally()
		}
		if departments[department] == nil {
			departments[department] = newTally()
		}
		for _, t := range []*reportTally{tallies[id], departments[department], total} {
			if err := t.add(k); err != nil {
				return DepartmentReport{}, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return DepartmentReport{}, fmt.Errorf("store: department report: %w", err)
	}

	out := DepartmentReport{Within: within, Departments: []ReportDepartment{}, Total: total.sums}
	for _, dep := range sortedKeys(departments) {
		d := ReportDepartment{DepartmentID: dep, Rows: []ReportRow{}, Total: departments[dep].sums}
		for id, t := range tallies {
			if id.department != dep {
				continue
			}
			r := ReportRow{Kind: id.kind, ReportSums: t.sums}
			if id.kind == ReportKindFee {
				ft := id.feeType
				r.FeeTypeID = &ft
			}
			d.Rows = append(d.Rows, r)
		}
		out.Departments = append(out.Departments, d)
	}
	out.Label(nil, nil)
	return out, nil
}

// Label sets the names of departments and fee types from the maps (nil
// or missing: unknown, nil) and sorts: departments by name, unknown ones
// after them by ID; in each, the fee types by name, unknown ones by ID,
// the bank fees last.
func (r *DepartmentReport) Label(departments, feeTypes map[string]string) {
	name := func(m map[string]string, id string) *string {
		if n, ok := m[id]; ok && n != "" {
			return &n
		}
		return nil
	}
	byName := func(an, bn *string, a, b string) int {
		switch {
		case an != nil && bn != nil:
			return cmp.Or(cmp.Compare(*an, *bn), cmp.Compare(a, b))
		case an != nil:
			return -1
		case bn != nil:
			return 1
		}
		return cmp.Compare(a, b)
	}
	for i := range r.Departments {
		d := &r.Departments[i]
		d.DepartmentName = name(departments, d.DepartmentID)
		for j := range d.Rows {
			if id := d.Rows[j].FeeTypeID; id != nil {
				d.Rows[j].FeeTypeName = name(feeTypes, *id)
			}
		}
		slices.SortFunc(d.Rows, func(a, b ReportRow) int {
			if a.Kind != b.Kind {
				return cmp.Compare(boolInt(a.Kind == ReportKindBankFees), boolInt(b.Kind == ReportKindBankFees))
			}
			if a.FeeTypeID == nil || b.FeeTypeID == nil {
				return 0
			}
			return byName(a.FeeTypeName, b.FeeTypeName, *a.FeeTypeID, *b.FeeTypeID)
		})
	}
	slices.SortFunc(r.Departments, func(a, b ReportDepartment) int {
		return byName(a.DepartmentName, b.DepartmentName, a.DepartmentID, b.DepartmentID)
	})
}
