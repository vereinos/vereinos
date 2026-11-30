package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode"
	"unicode/utf8"
)

// RetainYears is how many years after the end of the year of their
// latest date charges and payments are kept (§ 147 AO; Prüfpunkt R6 in
// docs/datenschutz/beitraege.md). RetainUntil is the only place that uses
// it.
const RetainYears = 8

// RetainUntil is the last day (YYYY-MM-DD) a charge or payment is kept:
// December 31st of the year RetainYears after the latest of dates. For a
// charge they are created_at and due_on, for a payment created_at and
// paid_on. It is the only way retain_until is set. The year stops at
// 9999: a five-digit year would sort before date('now') and let the row
// be purged at once.
func RetainUntil(dates ...time.Time) string {
	var latest time.Time
	for _, d := range dates {
		if d.After(latest) {
			latest = d
		}
	}
	return fmt.Sprintf("%04d-12-31", min(latest.Year()+RetainYears, 9999))
}

// MaxNoteLen bounds the note of a payment, in characters.
const MaxNoteLen = 200

// Payment methods the API takes in B1b; DEBIT and RETURN come with B3.
var manualMethods = map[string]bool{"TRANSFER": true, "CASH": true, "OTHER": true}

const timeLayout = "2006-01-02T15:04:05.000Z"

func formatTime(t time.Time) string { return t.UTC().Format(timeLayout) }

// Charge is what a member owes for a fee type in a period, or the
// cancellation of one (CancelsChargeID, amount negated).
type Charge struct {
	ID              string         `json:"id"`
	Member          string         `json:"member"`
	FeeTypeID       string         `json:"fee_type_id"`
	DepartmentID    string         `json:"department_id"`
	Period          string         `json:"period"`
	Revision        int            `json:"revision"`
	DueOn           string         `json:"due_on"`
	BaseCents       int64          `json:"base_cents"`
	Reduction       *ReductionCopy `json:"reduction"`
	AmountCents     int64          `json:"amount_cents"`
	CancelsChargeID *string        `json:"cancels_charge_id"`
	// Cancelled is true when a cancellation of this charge exists.
	Cancelled bool `json:"cancelled"`
	// Kind is KindReturnFee for the bank fee of a return, else KindFee.
	Kind         string  `json:"kind"`
	CreatedBySub *string `json:"created_by_sub"`
	CreatedAt    string  `json:"created_at"`
	RetainUntil  string  `json:"retain_until"`
}

// Payment is money in (positive) or out (negative) for a charge.
type Payment struct {
	ID          string `json:"id"`
	ChargeID    string `json:"charge_id"`
	AmountCents int64  `json:"amount_cents"`
	PaidOn      string `json:"paid_on"`
	Method      string `json:"method"`
	// CollectionItemID is the item of a booked collection a DEBIT pays.
	CollectionItemID *string `json:"collection_item_id"`
	// ReturnReason is the reason code of the bank of a RETURN.
	ReturnReason *string `json:"return_reason,omitempty"`
	Note         *string `json:"note"`
	CreatedBySub *string `json:"created_by_sub"`
	CreatedAt    string  `json:"created_at"`
	RetainUntil  string  `json:"retain_until"`
}

// ChargeDetail is a charge with its payments.
type ChargeDetail struct {
	Charge
	Payments []Payment `json:"payments"`
}

// Snapshot is what a charge run reads from the core: the memberships with
// a fee type and the pseudonyms of the register. It lives only for the
// run.
type Snapshot struct {
	Memberships []Membership
	Register    map[string]bool
}

// DepartmentSum is the part of a run in one department.
type DepartmentSum struct {
	DepartmentID string `json:"department_id"`
	Count        int    `json:"count"`
	TotalCents   int64  `json:"total_cents"`
}

// Hint is a note of the preview with the members it concerns.
type Hint struct {
	Code       string   `json:"code"`
	Count      int      `json:"count"`
	Members    []string `json:"members"`
	FeeTypeIDs []string `json:"fee_type_ids,omitempty"`
}

// Preview is what a charge run would create.
type Preview struct {
	Period      string          `json:"period"`
	Count       int             `json:"count"`
	TotalCents  int64           `json:"total_cents"`
	Departments []DepartmentSum `json:"departments"`
	Hints       []Hint          `json:"hints"`
}

// Expect is the outcome of the preview a run must match.
type Expect struct {
	Count      int
	TotalCents int64
}

const chargeColumns = `c.id, c.member, c.fee_type_id, c.department_id, c.period, c.revision, c.due_on, c.base_cents,
	c.reduction, c.amount_cents, c.cancels_charge_id,
	EXISTS (SELECT 1 FROM charges x WHERE x.cancels_charge_id = c.id), c.created_by_sub, c.created_at, c.retain_until`

func scanCharge(row interface{ Scan(...any) error }) (Charge, error) {
	var c Charge
	var red *string
	if err := row.Scan(&c.ID, &c.Member, &c.FeeTypeID, &c.DepartmentID, &c.Period, &c.Revision, &c.DueOn, &c.BaseCents,
		&red, &c.AmountCents, &c.CancelsChargeID, &c.Cancelled, &c.CreatedBySub, &c.CreatedAt, &c.RetainUntil); err != nil {
		return Charge{}, err
	}
	c.Kind = chargeKind(c.FeeTypeID)
	if red != nil {
		c.Reduction = &ReductionCopy{}
		if err := json.Unmarshal([]byte(*red), c.Reduction); err != nil {
			return Charge{}, fmt.Errorf("store: reduction of a charge: %w", err)
		}
	}
	return c, nil
}

func queryCharges(ctx context.Context, q querier, query string, args ...any) ([]Charge, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: charges: %w", err)
	}
	defer rows.Close()
	out := []Charge{}
	for rows.Next() {
		c, err := scanCharge(rows)
		if err != nil {
			return nil, fmt.Errorf("store: charges: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func charge(ctx context.Context, q querier, id string) (Charge, error) {
	c, err := scanCharge(q.QueryRowContext(ctx, `SELECT `+chargeColumns+` FROM charges c WHERE c.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Charge{}, ErrNotFound
	}
	if err != nil {
		return Charge{}, fmt.Errorf("store: charge: %w", err)
	}
	return c, nil
}

// insertCharge writes c, created at at; it sets ID, CreatedAt, Kind and
// RetainUntil.
func (s *Store) insertCharge(ctx context.Context, q querier, c *Charge, at time.Time) error {
	due, ok := parseDate(c.DueOn)
	if !ok {
		return invalid("due_on")
	}
	c.ID, c.CreatedAt, c.Kind = s.newID(), formatTime(at), chargeKind(c.FeeTypeID)
	c.RetainUntil = RetainUntil(at, due)
	var red *string
	if c.Reduction != nil {
		b, err := json.Marshal(c.Reduction)
		if err != nil {
			return fmt.Errorf("store: reduction: %w", err)
		}
		r := string(b)
		red = &r
	}
	_, err := q.ExecContext(ctx, `INSERT INTO charges (id, member, fee_type_id, department_id, period, revision, due_on, base_cents,
		reduction, amount_cents, cancels_charge_id, created_by_sub, created_at, retain_until)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.Member, c.FeeTypeID, c.DepartmentID, c.Period, c.Revision, c.DueOn, c.BaseCents,
		red, c.AmountCents, c.CancelsChargeID, c.CreatedBySub, c.CreatedAt, c.RetainUntil)
	if err != nil {
		return fmt.Errorf("store: insert charge: %w", err)
	}
	return nil
}

// insertPayment writes p, created at at; it sets ID, CreatedAt and
// RetainUntil.
func (s *Store) insertPayment(ctx context.Context, q querier, p *Payment, at time.Time) error {
	paid, ok := parseDate(p.PaidOn)
	if !ok {
		return invalid("paid_on")
	}
	p.ID, p.CreatedAt = s.newID(), formatTime(at)
	p.RetainUntil = RetainUntil(at, paid)
	_, err := q.ExecContext(ctx, `INSERT INTO payments (id, charge_id, amount_cents, paid_on, method, collection_item_id, return_reason, note,
			created_by_sub, created_at, retain_until)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.ChargeID, p.AmountCents, p.PaidOn, p.Method, p.CollectionItemID, p.ReturnReason, p.Note, p.CreatedBySub, p.CreatedAt, p.RetainUntil)
	if err != nil {
		return fmt.Errorf("store: insert payment: %w", err)
	}
	return nil
}

func stringSet(ctx context.Context, q querier, query string, args ...any) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		out[v] = true
	}
	return out, rows.Err()
}

// prepareRun computes the run for period from q and snap, after checking
// the period against today and that the core still resolves the members
// with charges.
func prepareRun(ctx context.Context, q querier, period string, today time.Time, snap Snapshot) (*plan, Preview, error) {
	p, err := ParsePeriod(period)
	if err != nil {
		return nil, Preview{}, err
	}
	if !validRunPeriod(p, today) {
		return nil, Preview{}, invalid("period")
	}
	known, err := stringSet(ctx, q, `SELECT DISTINCT member FROM charges WHERE member NOT IN (SELECT member FROM member_holds)`)
	if err != nil {
		return nil, Preview{}, err
	}
	resolvable := map[string]bool{}
	for m := range snap.Register {
		resolvable[m] = true
	}
	for _, m := range snap.Memberships {
		resolvable[m.Member] = true
	}
	if err := checkResolvable(sortedKeys(known), resolvable); err != nil {
		return nil, Preview{}, err
	}
	in, err := planInputFor(ctx, q, p, snap.Memberships)
	if err != nil {
		return nil, Preview{}, err
	}
	pl, err := computePlan(in)
	if err != nil {
		return nil, Preview{}, err
	}
	pv, err := pl.preview(p)
	return pl, pv, err
}

// planInputFor reads from q what a charge run for p is computed from,
// beside the memberships.
func planInputFor(ctx context.Context, q querier, p Period, memberships []Membership) (planInput, error) {
	in := planInput{Period: p, Memberships: memberships, Reductions: map[string]Reduction{}, Existing: map[chargeKey]bool{}}
	set, err := settings(ctx, q)
	if err != nil {
		return planInput{}, err
	}
	in.Proration = set.Proration
	if in.Rates, err = feeRates(ctx, q); err != nil {
		return planInput{}, err
	}
	reds, err := reductions(ctx, q)
	if err != nil {
		return planInput{}, err
	}
	for _, r := range reds {
		in.Reductions[r.ID] = r
	}
	if in.MemberReductions, err = memberReductions(ctx, q, ""); err != nil {
		return planInput{}, err
	}
	if in.Held, err = stringSet(ctx, q, `SELECT member FROM member_holds`); err != nil {
		return planInput{}, err
	}
	if in.HasPayer, err = stringSet(ctx, q, `SELECT member FROM payers`); err != nil {
		return planInput{}, err
	}
	// Every sub-period of p lies in its year, so the keys of that year are
	// all that can exist already; periods across years would need more.
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT member, fee_type_id, period FROM charges WHERE substr(period, 1, 4) = ?`, p.String()[:4])
	if err != nil {
		return planInput{}, fmt.Errorf("store: existing charges: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var k chargeKey
		if err := rows.Scan(&k.member, &k.feeTypeID, &k.period); err != nil {
			return planInput{}, fmt.Errorf("store: existing charges: %w", err)
		}
		in.Existing[k] = true
	}
	if err := rows.Err(); err != nil {
		return planInput{}, fmt.Errorf("store: existing charges: %w", err)
	}
	return in, nil
}

func (pl *plan) preview(p Period) (Preview, error) {
	out := Preview{Period: p.String(), Departments: []DepartmentSum{}, Hints: []Hint{}}
	deps := map[string]*DepartmentSum{}
	var err error
	for _, c := range pl.candidates {
		out.Count++
		if out.TotalCents, err = addCents(out.TotalCents, c.amount); err != nil {
			return Preview{}, err
		}
		d := deps[c.departmentID]
		if d == nil {
			d = &DepartmentSum{DepartmentID: c.departmentID}
			deps[c.departmentID] = d
		}
		d.Count++
		if d.TotalCents, err = addCents(d.TotalCents, c.amount); err != nil {
			return Preview{}, err
		}
	}
	for _, id := range sortedKeys(deps) {
		out.Departments = append(out.Departments, *deps[id])
	}
	for _, code := range sortedKeys(pl.hints) {
		h := Hint{Code: code, Members: sortedKeys(pl.hints[code])}
		h.Count = len(h.Members)
		if code == HintFeeTypeWithoutRate {
			h.FeeTypeIDs = sortedKeys(pl.feeTypes)
		}
		out.Hints = append(out.Hints, h)
	}
	return out, nil
}

// PreviewCharges computes what a charge run for period would create;
// ErrKeyChanged while the data key has changed.
func (s *Store) PreviewCharges(ctx context.Context, period string, snap Snapshot) (Preview, error) {
	if err := s.CheckKey(KeyForCharges); err != nil {
		return Preview{}, err
	}
	_, pv, err := prepareRun(ctx, s.db, period, s.today(), snap)
	return pv, err
}

// RunCharges creates the charges of period in one transaction, by the
// account sub, if they are what expect says (ErrPreviewChanged
// otherwise, nothing written). Only keys without any charge get one.
func (s *Store) RunCharges(ctx context.Context, period string, snap Snapshot, expect Expect, sub string) (Preview, error) {
	if err := s.CheckKey(KeyForCharges); err != nil {
		return Preview{}, err
	}
	var out Preview
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		pl, pv, err := prepareRun(ctx, tx, period, s.today(), snap)
		if err != nil {
			return err
		}
		if pv.Count != expect.Count || pv.TotalCents != expect.TotalCents {
			return ErrPreviewChanged
		}
		at := s.now()
		for _, c := range pl.candidates {
			ch := Charge{Member: c.key.member, FeeTypeID: c.key.feeTypeID, DepartmentID: c.departmentID, Period: c.key.period, Revision: 1,
				DueOn: c.dueOn.Format(dateLayout), BaseCents: c.base, Reduction: c.reduction, AmountCents: c.amount, CreatedBySub: &sub}
			if err := s.insertCharge(ctx, tx, &ch, at); err != nil {
				return err
			}
		}
		out = pv
		return nil
	})
	return out, err
}

// ChargeFilter selects charges; empty fields select all.
type ChargeFilter struct {
	Member, Period, FeeTypeID string
}

// Charges returns the charges that match f, by key, revision and the
// cancellation after its charge.
func (s *Store) Charges(ctx context.Context, f ChargeFilter) ([]Charge, error) {
	return queryCharges(ctx, s.db, `SELECT `+chargeColumns+` FROM charges c
		WHERE (? = '' OR c.member = ?) AND (? = '' OR c.period = ?) AND (? = '' OR c.fee_type_id = ?)
		ORDER BY c.member, c.fee_type_id, c.period, c.revision, c.cancels_charge_id IS NOT NULL, c.created_at, c.id`,
		f.Member, f.Member, f.Period, f.Period, f.FeeTypeID, f.FeeTypeID)
}

// ChargeWithPayments returns the charge id with its payments.
func (s *Store) ChargeWithPayments(ctx context.Context, id string) (ChargeDetail, error) {
	c, err := charge(ctx, s.db, id)
	if err != nil {
		return ChargeDetail{}, err
	}
	ps, err := queryPayments(ctx, s.db, `SELECT `+paymentColumns+` FROM payments WHERE charge_id = ? ORDER BY created_at, id`, id)
	if err != nil {
		return ChargeDetail{}, err
	}
	return ChargeDetail{Charge: c, Payments: ps}, nil
}

const paymentColumns = `id, charge_id, amount_cents, paid_on, method, collection_item_id, return_reason, note, created_by_sub, created_at,
	retain_until`

func queryPayments(ctx context.Context, q querier, query string, args ...any) ([]Payment, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: payments: %w", err)
	}
	defer rows.Close()
	out := []Payment{}
	for rows.Next() {
		var p Payment
		if err := rows.Scan(&p.ID, &p.ChargeID, &p.AmountCents, &p.PaidOn, &p.Method, &p.CollectionItemID, &p.ReturnReason, &p.Note, &p.CreatedBySub, &p.CreatedAt, &p.RetainUntil); err != nil {
			return nil, fmt.Errorf("store: payments: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// cancellation is the cancellation of c by sub: same key and revision,
// amount negated.
func cancellation(c Charge, sub string) Charge {
	id := c.ID
	return Charge{Member: c.Member, FeeTypeID: c.FeeTypeID, DepartmentID: c.DepartmentID, Period: c.Period, Revision: c.Revision,
		DueOn: c.DueOn, BaseCents: c.BaseCents, Reduction: c.Reduction, AmountCents: -c.AmountCents, CancelsChargeID: &id, CreatedBySub: &sub}
}

// CancelCharge writes the cancellation of the charge id by sub; not while
// it is in a collection CREATED or SUBMITTED (ErrChargeInCollection).
func (s *Store) CancelCharge(ctx context.Context, id, sub string) (Charge, error) {
	var out Charge
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		c, err := charge(ctx, tx, id)
		switch {
		case err != nil:
			return err
		case c.CancelsChargeID != nil:
			return ErrIsCancellation
		case c.Cancelled:
			return ErrAlreadyCancelled
		}
		if err := checkNotInCollection(ctx, tx, c.ID); err != nil {
			return err
		}
		out = cancellation(c, sub)
		return s.insertCharge(ctx, tx, &out, s.now())
	})
	return out, err
}

// Correction is the cancellation and the new charge of a correction.
type Correction struct {
	Cancellation Charge `json:"cancellation"`
	Charge       Charge `json:"charge"`
}

// CorrectCharge cancels the charge id and writes a new one with the next
// revision, amount and dueOn (nil: the old one), in one transaction, by
// sub. Only the highest revision not cancelled can be corrected
// (ErrNotLatest), not that of a held member (ErrMemberHeld) and not one
// in a collection CREATED or SUBMITTED (ErrChargeInCollection). The new
// charge has amount as base and no reduction: it is set by hand.
func (s *Store) CorrectCharge(ctx context.Context, id string, amount int64, dueOn *string, sub string) (Correction, error) {
	if amount < 0 || amount > MaxAmountCents {
		return Correction{}, invalid("amount_cents")
	}
	if dueOn != nil {
		if _, ok := parseDate(*dueOn); !ok {
			return Correction{}, invalid("due_on")
		}
	}
	var out Correction
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		c, err := charge(ctx, tx, id)
		if err != nil {
			return err
		}
		if c.CancelsChargeID != nil {
			return ErrIsCancellation
		}
		if err := checkNotInCollection(ctx, tx, c.ID); err != nil {
			return err
		}
		held, err := exists(ctx, tx, `SELECT 1 FROM member_holds WHERE member = ?`, c.Member)
		if err != nil {
			return err
		}
		if held {
			return ErrMemberHeld
		}
		var latest int
		if err := tx.QueryRowContext(ctx, `SELECT max(revision) FROM charges WHERE member = ? AND fee_type_id = ? AND period = ? AND cancels_charge_id IS NULL`,
			c.Member, c.FeeTypeID, c.Period).Scan(&latest); err != nil {
			return fmt.Errorf("store: latest revision: %w", err)
		}
		if c.Cancelled || c.Revision != latest {
			return ErrNotLatest
		}
		if dueOn != nil {
			p, err := ParsePeriod(c.Period)
			if err != nil {
				return fmt.Errorf("store: period of charge: %w", err)
			}
			if !validDueOn(*dueOn, p) {
				return invalid("due_on")
			}
		}
		out.Cancellation = cancellation(c, sub)
		at := s.now()
		if err := s.insertCharge(ctx, tx, &out.Cancellation, at); err != nil {
			return err
		}
		due := c.DueOn
		if dueOn != nil {
			due = *dueOn
		}
		out.Charge = Charge{Member: c.Member, FeeTypeID: c.FeeTypeID, DepartmentID: c.DepartmentID, Period: c.Period, Revision: c.Revision + 1,
			DueOn: due, BaseCents: amount, AmountCents: amount, CreatedBySub: &sub}
		return s.insertCharge(ctx, tx, &out.Charge, at)
	})
	return out, err
}

// payable returns the charge id that a payment may go to: it exists
// (ErrUnknownCharge) and is no cancellation (ErrIsCancellation).
func payable(ctx context.Context, q querier, id string) (Charge, error) {
	c, err := charge(ctx, q, id)
	switch {
	case errors.Is(err, ErrNotFound):
		return Charge{}, ErrUnknownCharge
	case err != nil:
		return Charge{}, err
	case c.CancelsChargeID != nil:
		return Charge{}, ErrIsCancellation
	}
	return c, nil
}

// validNote is at most MaxNoteLen characters of valid UTF-8 without
// control or format characters.
func validNote(s string) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxNoteLen {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

// Validate checks a payment by hand: 1–10⁷ cents, a day from 2000-01-01
// to a year after today, TRANSFER, CASH or OTHER, a note of at most 200
// characters.
func (p Payment) Validate(today time.Time) error {
	switch {
	case p.AmountCents < 1 || p.AmountCents > MaxAmountCents:
		return invalid("amount_cents")
	case !validPaidOn(p.PaidOn, today):
		return invalid("paid_on")
	case !manualMethods[p.Method]:
		return invalid("method")
	case p.Note != nil && !validNote(*p.Note):
		return invalid("note")
	}
	return nil
}

// CreatePayment writes a payment by hand to a charge, by sub, and brings
// the day total of the feed for the cash book up to date. Payments to
// charges of held members are allowed: the books must be settled.
func (s *Store) CreatePayment(ctx context.Context, p Payment, sub string) (Payment, error) {
	if p.Note != nil && *p.Note == "" {
		p.Note = nil
	}
	if err := p.Validate(s.today()); err != nil {
		return Payment{}, err
	}
	p.CreatedBySub = &sub
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		c, err := payable(ctx, tx, p.ChargeID)
		if err != nil {
			return err
		}
		if err := s.insertPayment(ctx, tx, &p, s.now()); err != nil {
			return err
		}
		return s.feedPayment(ctx, tx, c, p)
	})
	return p, err
}

// balance returns what the key of c owes minus what was paid on it, over
// every revision and cancellation: > 0 open, < 0 credit.
func balance(ctx context.Context, q querier, c Charge) (int64, error) {
	var charged, paid int64
	if err := q.QueryRowContext(ctx, `SELECT coalesce(sum(amount_cents), 0) FROM charges WHERE member = ? AND fee_type_id = ? AND period = ?`,
		c.Member, c.FeeTypeID, c.Period).Scan(&charged); err != nil {
		return 0, fmt.Errorf("store: balance: %w", err)
	}
	if err := q.QueryRowContext(ctx, `SELECT coalesce(sum(p.amount_cents), 0) FROM payments p JOIN charges c ON c.id = p.charge_id
		WHERE c.member = ? AND c.fee_type_id = ? AND c.period = ?`, c.Member, c.FeeTypeID, c.Period).Scan(&paid); err != nil {
		return 0, fmt.Errorf("store: balance: %w", err)
	}
	return subCents(charged, paid)
}

// Offset moves amount of credit from the key of the charge from to the
// open amount of the key of the charge to, as a pair of OFFSET payments
// -amount/+amount paid today in the time zone of the club, by sub. Both
// charges belong to the same member (ErrDifferentMembers); the credit at
// from and the open amount at to must each be at least amount
// (ErrInsufficient).
func (s *Store) Offset(ctx context.Context, from, to string, amount int64, sub string) ([]Payment, error) {
	if amount < 1 || amount > MaxAmountCents {
		return nil, invalid("amount_cents")
	}
	var out []Payment
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		src, err := payable(ctx, tx, from)
		if err != nil {
			return err
		}
		dst, err := payable(ctx, tx, to)
		if err != nil {
			return err
		}
		if src.Member != dst.Member {
			return ErrDifferentMembers
		}
		credit, err := balance(ctx, tx, src)
		if err != nil {
			return err
		}
		open, err := balance(ctx, tx, dst)
		if err != nil {
			return err
		}
		if -credit < amount || open < amount {
			return ErrInsufficient
		}
		at := s.now()
		today := s.today().Format(dateLayout)
		out = []Payment{
			{ChargeID: src.ID, AmountCents: -amount, PaidOn: today, Method: "OFFSET", CreatedBySub: &sub},
			{ChargeID: dst.ID, AmountCents: amount, PaidOn: today, Method: "OFFSET", CreatedBySub: &sub},
		}
		for i := range out {
			if err := s.insertPayment(ctx, tx, &out[i], at); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// Refund writes a REFUND of amount paid on paidOn to the charge id, by
// sub, with the day total of refunds in the feed for the cash book; the
// key needs at least that much credit (ErrInsufficient).
func (s *Store) Refund(ctx context.Context, id string, amount int64, paidOn, sub string) (Payment, error) {
	if amount < 1 || amount > MaxAmountCents {
		return Payment{}, invalid("amount_cents")
	}
	if !validPaidOn(paidOn, s.today()) {
		return Payment{}, invalid("paid_on")
	}
	out := Payment{ChargeID: id, AmountCents: -amount, PaidOn: paidOn, Method: "REFUND", CreatedBySub: &sub}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		c, err := payable(ctx, tx, id)
		if err != nil {
			return err
		}
		credit, err := balance(ctx, tx, c)
		if err != nil {
			return err
		}
		if -credit < amount {
			return ErrInsufficient
		}
		if err := s.insertPayment(ctx, tx, &out, s.now()); err != nil {
			return err
		}
		return s.feedPayment(ctx, tx, c, out)
	})
	return out, err
}

// OpenItem is the balance of one key.
type OpenItem struct {
	Member       string `json:"member"`
	FeeTypeID    string `json:"fee_type_id"`
	Period       string `json:"period"`
	DepartmentID string `json:"department_id"`
	DueOn        string `json:"due_on"`
	ChargedCents int64  `json:"charged_cents"`
	PaidCents    int64  `json:"paid_cents"`
	// BalanceCents > 0 is open, < 0 credit.
	BalanceCents int64 `json:"balance_cents"`
	// CurrentChargeID is the highest revision not cancelled; nil when
	// every charge of the key is cancelled.
	CurrentChargeID *string `json:"current_charge_id"`
	// Kind is that of the charges of the key (Charge.Kind).
	Kind string `json:"kind"`
}

// OpenItemFilter selects open items: State open (default), credit or
// all; empty fields select all. Within selects the keys of every period
// that lies wholly in that period (2027 takes 2027-Q2 and 2027-03 too).
// Limit is the size of a page (DefaultOpenItems when 0), After the cursor
// of the page before (OpenItemPage.Next).
type OpenItemFilter struct {
	State, DepartmentID, Period, FeeTypeID, Member, Within string
	Limit                                                  int
	After                                                  string
}

// Bounds of a page of open items.
const (
	DefaultOpenItems = 100
	MaxOpenItems     = 500
)

// OpenItemPage is a page of open items; Next is the cursor of the next
// page, nil on the last.
type OpenItemPage struct {
	Items []OpenItem `json:"items"`
	Next  *string    `json:"next"`
}

// openItemCursor is the sort key of the last item of a page: due day,
// member, fee type, period. It goes to the client as base64url of a JSON
// array, opaque there.
type openItemCursor [4]string

func (c openItemCursor) encode() string {
	raw, _ := json.Marshal(c) // four strings always encode
	return base64.RawURLEncoding.EncodeToString(raw)
}

// ParseOpenItemCursor reads a cursor of OpenItemPage.Next; ErrInvalid if
// it is not one.
func ParseOpenItemCursor(s string) error {
	_, err := decodeOpenItemCursor(s)
	return err
}

func decodeOpenItemCursor(s string) (openItemCursor, error) {
	var c openItemCursor
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(raw) > 512 || json.Unmarshal(raw, &c) != nil || c[1] == "" || c[2] == "" || c[3] == "" {
		return c, invalid("after")
	}
	return c, nil
}

// periodsWithin are within and every period of a shorter kind that lies
// wholly in it.
func periodsWithin(within string) ([]string, error) {
	p, err := ParsePeriod(within)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, kind := range periodKinds {
		for _, sub := range p.Sub(kind) {
			out = append(out, sub.String())
		}
	}
	return out, nil
}

// OpenItems returns a page of the balance per key (member, fee type,
// period) that matches f, by due day, member, fee type and period.
// Department and due day are those of the current charge, or of the
// highest revision if every charge is cancelled. Every filter and the
// page run in SQL.
func (s *Store) OpenItems(ctx context.Context, f OpenItemFilter) (OpenItemPage, error) {
	limit := f.Limit
	if limit == 0 {
		limit = DefaultOpenItems
	}
	if limit < 1 || limit > MaxOpenItems {
		return OpenItemPage{}, invalid("limit")
	}
	state := f.State
	if state == "" {
		state = "open"
	}
	if state != "open" && state != "credit" && state != "all" {
		return OpenItemPage{}, invalid("state")
	}
	within := "[]"
	if f.Within != "" {
		periods, err := periodsWithin(f.Within)
		if err != nil {
			return OpenItemPage{}, err
		}
		raw, _ := json.Marshal(periods)
		within = string(raw)
	}
	var after openItemCursor
	if f.After != "" {
		var err error
		if after, err = decodeOpenItemCursor(f.After); err != nil {
			return OpenItemPage{}, err
		}
	}
	rows, err := s.db.QueryContext(ctx, `WITH c AS (
			SELECT c.id, c.member, c.fee_type_id, c.period, c.department_id, c.revision, c.due_on, c.amount_cents,
				c.cancels_charge_id IS NOT NULL AS is_cancellation,
				EXISTS (SELECT 1 FROM charges x WHERE x.cancels_charge_id = c.id) AS cancelled,
				coalesce((SELECT sum(amount_cents) FROM payments p WHERE p.charge_id = c.id), 0) AS paid
			FROM charges c
			WHERE (:member = '' OR c.member = :member) AND (:period = '' OR c.period = :period)
				AND (:fee_type = '' OR c.fee_type_id = :fee_type)
				AND (:within = '[]' OR c.period IN (SELECT value FROM json_each(:within)))
		), k AS (
			SELECT member, fee_type_id, period, sum(amount_cents) AS charged, sum(paid) AS paid
			FROM c GROUP BY member, fee_type_id, period
		), cur AS (
			SELECT member, fee_type_id, period, id, department_id, due_on, cancelled,
				row_number() OVER (PARTITION BY member, fee_type_id, period ORDER BY revision DESC) AS rn
			FROM c WHERE NOT is_cancellation
		)
		SELECT k.member, k.fee_type_id, k.period, cur.department_id, cur.due_on, k.charged, k.paid,
			CASE WHEN cur.cancelled THEN NULL ELSE cur.id END
		FROM k JOIN cur ON cur.member = k.member AND cur.fee_type_id = k.fee_type_id AND cur.period = k.period AND cur.rn = 1
		WHERE (:department = '' OR cur.department_id = :department)
			AND (:state = 'all' OR (:state = 'open' AND k.charged - k.paid > 0) OR (:state = 'credit' AND k.charged - k.paid < 0))
			AND (:after = 0 OR (cur.due_on, k.member, k.fee_type_id, k.period) > (:a_due, :a_member, :a_fee_type, :a_period))
		ORDER BY cur.due_on, k.member, k.fee_type_id, k.period
		LIMIT :limit`,
		sql.Named("member", f.Member), sql.Named("period", f.Period), sql.Named("fee_type", f.FeeTypeID),
		sql.Named("within", within), sql.Named("department", f.DepartmentID), sql.Named("state", state),
		sql.Named("after", boolInt(f.After != "")), sql.Named("a_due", after[0]), sql.Named("a_member", after[1]),
		sql.Named("a_fee_type", after[2]), sql.Named("a_period", after[3]), sql.Named("limit", limit+1))
	if err != nil {
		return OpenItemPage{}, fmt.Errorf("store: open items: %w", err)
	}
	defer rows.Close()
	out := OpenItemPage{Items: []OpenItem{}}
	for rows.Next() {
		var it OpenItem
		if err := rows.Scan(&it.Member, &it.FeeTypeID, &it.Period, &it.DepartmentID, &it.DueOn, &it.ChargedCents, &it.PaidCents,
			&it.CurrentChargeID); err != nil {
			return OpenItemPage{}, fmt.Errorf("store: open items: %w", err)
		}
		it.Kind = chargeKind(it.FeeTypeID)
		if it.BalanceCents, err = subCents(it.ChargedCents, it.PaidCents); err != nil {
			return OpenItemPage{}, err
		}
		out.Items = append(out.Items, it)
	}
	if err := rows.Err(); err != nil {
		return OpenItemPage{}, fmt.Errorf("store: open items: %w", err)
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		last := out.Items[limit-1]
		next := openItemCursor{last.DueOn, last.Member, last.FeeTypeID, last.Period}.encode()
		out.Next = &next
	}
	return out, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Purged counts what PurgeCharges deleted.
type Purged struct {
	Keys, Charges, Payments, Holds int
}

// PurgeCharges deletes every key (member, fee type, period) whose charges
// and payments are all past retain_until, by the earlier of the clock of
// the store and that of the database, then the holds of members without
// charges left. A key goes only as a whole: otherwise its balance would
// change, as when a cancellation outlives its charge.
func (s *Store) PurgeCharges(ctx context.Context) (Purged, error) {
	var out Purged
	today := s.now().UTC().Format(dateLayout)
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT c.member, c.fee_type_id, c.period FROM charges c LEFT JOIN payments p ON p.charge_id = c.id
			GROUP BY c.member, c.fee_type_id, c.period
			HAVING max(c.retain_until) < min(:today, date('now')) AND coalesce(max(p.retain_until), '') < min(:today, date('now'))
			ORDER BY 1, 2, 3`, sql.Named("today", today))
		if err != nil {
			return fmt.Errorf("store: purge charges: %w", err)
		}
		var keys []chargeKey
		for rows.Next() {
			var k chargeKey
			if err := rows.Scan(&k.member, &k.feeTypeID, &k.period); err != nil {
				rows.Close()
				return fmt.Errorf("store: purge charges: %w", err)
			}
			keys = append(keys, k)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: purge charges: %w", err)
		}
		const ofKey = `member = ? AND fee_type_id = ? AND period = ?`
		for _, k := range keys {
			n, err := count(tx.ExecContext(ctx, `DELETE FROM payments WHERE charge_id IN (SELECT id FROM charges WHERE `+ofKey+`)`, k.member, k.feeTypeID, k.period))
			if err != nil {
				return fmt.Errorf("store: purge payments: %w", err)
			}
			out.Payments += n
			if n, err = count(tx.ExecContext(ctx, `DELETE FROM charges WHERE `+ofKey, k.member, k.feeTypeID, k.period)); err != nil {
				return fmt.Errorf("store: purge charges: %w", err)
			}
			out.Charges += n
		}
		out.Keys = len(keys)
		n, err := count(tx.ExecContext(ctx, `DELETE FROM member_holds WHERE member NOT IN (SELECT member FROM charges)`))
		if err != nil {
			return fmt.Errorf("store: purge holds: %w", err)
		}
		out.Holds = n
		return nil
	})
	if err != nil {
		return Purged{}, err
	}
	return out, nil
}

// count returns the rows an Exec changed.
func count(res sql.Result, err error) (int, error) {
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
