package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ReturnFeeHint is the i18n key of the text beside the bank fee of a
// return: only the fee the bank actually charged (Prüfpunkt R8).
const ReturnFeeHint = "returns.feeHint"

// Limits of a return (docs/konzept-beitraege.md, section 5, flow 6).
const (
	// MaxReturnFeeCents bounds the bank fee of a return (Prüfpunkt R8).
	MaxReturnFeeCents = 5000
	// ReturnMonths is how long after the day of collection a return can
	// be booked (unauthorised debits, MD01).
	ReturnMonths = 13
	// MaxRecollect bounds recollect_item_ids.
	MaxRecollect = 5000
)

// The kinds of a charge.
const (
	KindFee       = "fee"
	KindReturnFee = "return_fee"
)

// returnFeePrefix starts the fee type of the bank fee of a return,
// followed by the ID of the item: one key per return, never a fee type of
// the core (FeeRate.Validate refuses it).
const returnFeePrefix = "rf:"

func isReturnFee(feeTypeID string) bool { return strings.HasPrefix(feeTypeID, returnFeePrefix) }

func chargeKind(feeTypeID string) string {
	if isReturnFee(feeTypeID) {
		return KindReturnFee
	}
	return KindFee
}

// The reasons why the preview of a collection skips a charge, beside
// those of collections.go.
const (
	// SkipReturned: the last collection of the key was returned; it is
	// collected again only when its item is in recollect.
	SkipReturned = "returned"
	// SkipReturnFee: the bank fee of a return is never collected by
	// direct debit.
	SkipReturnFee = "return_fee"
)

const mandateStatusInvalid = "INVALID"

// detailInvalid: a return with MD01 or AC04 made the mandate INVALID.
const detailInvalid = "INVALID"

// returnReasons are the reason codes of a return with the detail of
// RETURN_BOOKED: the audit log takes no digits.
var returnReasons = map[string]string{
	"AC04": "ACCOUNT_CLOSED", "AC06": "ACCOUNT_BLOCKED", "AM04": "INSUFFICIENT_FUNDS", "MD01": "NOT_AUTHORISED",
	"MD06": "REFUND_REQUEST", "MS02": "REFUSED_BY_DEBTOR", "SL01": "DEBTOR_BANK_SERVICE", "OTHER": "OTHER",
}

// invalidatingReasons end the mandate as INVALID; any other leaves it.
var invalidatingReasons = map[string]bool{"MD01": true, "AC04": true}

// noFeeReasons allow no bank fee: an unauthorised debit is the club's
// fault (Prüfpunkt R8).
var noFeeReasons = map[string]bool{"MD01": true}

// recollectReasons are those after which an item may be collected again.
var recollectReasons = map[string]bool{"AM04": true, "MS02": true, "SL01": true}

var (
	// ErrCollectionNotBooked means only an item of a booked collection
	// can be returned.
	ErrCollectionNotBooked = errors.New("store: collection not booked")
	// ErrAlreadyReturned means the item has a return already.
	ErrAlreadyReturned = errors.New("store: already returned")
	// ErrReturnTooLate means the return lies more than ReturnMonths
	// after the day of collection.
	ErrReturnTooLate = errors.New("store: return too late")
	// ErrFeeNotConfirmed means a bank fee without fee_actual.
	ErrFeeNotConfirmed = errors.New("store: fee not confirmed")
	// ErrFeeNotAllowed means a bank fee for a reason that allows none.
	ErrFeeNotAllowed = errors.New("store: fee not allowed")
	// ErrRecollectInvalid means an item asked to be collected again is
	// not in the recollect list of the preview.
	ErrRecollectInvalid = errors.New("store: recollect invalid")
)

// ReturnDeadline is the last day a return of a collection on collected
// can be booked: ReturnMonths after it, on the last day of the month when
// that month is shorter (2027-01-31 gives 2028-02-29).
func ReturnDeadline(collected time.Time) time.Time { return addMonthsClamped(collected, ReturnMonths) }

// ReturnInput is what POST /api/collection-items/{id}/return takes.
type ReturnInput struct {
	ReturnedOn string
	Reason     string
	// FeeCents is the bank fee charged for the return, nil for none.
	FeeCents *int64
	// FeeMember owes the fee; it may be nil when the item collected the
	// charges of one member only.
	FeeMember *string
	// FeeActual confirms the fee is the one on the bank statement.
	FeeActual bool
}

// Validate checks what needs no database: a known reason, returned_on a
// day up to today, the fee 1–MaxReturnFeeCents, allowed for the reason
// (ErrFeeNotAllowed) and confirmed.
func (in ReturnInput) Validate(today time.Time) error {
	if _, ok := returnReasons[in.Reason]; !ok {
		return invalid("reason")
	}
	if d, ok := parseDate(in.ReturnedOn); !ok || d.After(today) {
		return invalid("returned_on")
	}
	if in.FeeCents == nil {
		if in.FeeMember != nil {
			return invalid("fee_member")
		}
		return nil
	}
	if noFeeReasons[in.Reason] {
		return ErrFeeNotAllowed
	}
	if *in.FeeCents < 1 || *in.FeeCents > MaxReturnFeeCents {
		return invalid("fee_cents")
	}
	if in.FeeMember != nil && !ValidMember(*in.FeeMember) {
		return invalid("fee_member")
	}
	if !in.FeeActual {
		return ErrFeeNotConfirmed
	}
	return nil
}

// ItemReturn is the return of an item.
type ItemReturn struct {
	ReturnedOn string `json:"returned_on"`
	Reason     string `json:"reason"`
}

// ReturnResult is the item returned and the charge of the bank fee.
type ReturnResult struct {
	Item        CollectionItem `json:"item"`
	FeeChargeID *string        `json:"fee_charge_id"`
}

// returnedCharge is a charge an item collected, with its DEBIT.
type returnedCharge struct {
	chargeID, member, departmentID string
	debit                          int64
}

// ReturnItem books the return of the item itemID by sub, in one
// transaction: per charge of the item a RETURN of the amount of its
// DEBIT paid on in.ReturnedOn, with MD01 and AC04 the mandate INVALID,
// with a fee a charge of kind KindReturnFee, the entries of the feed for
// the cash book and RETURN_BOOKED. Only an
// item of a booked collection (ErrCollectionNotBooked), only once
// (ErrAlreadyReturned), from the day of collection to ReturnMonths after
// it (ErrReturnTooLate).
func (s *Store) ReturnItem(ctx context.Context, itemID string, in ReturnInput, sub string) (ReturnResult, error) {
	var out ReturnResult
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var state, date, mandateID string
		err := tx.QueryRowContext(ctx, `SELECT c.state, c.collection_date, i.mandate_id FROM collection_items i
			JOIN collections c ON c.id = i.collection_id WHERE i.id = ?`, itemID).Scan(&state, &date, &mandateID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: return item: %w", err)
		}
		// After the lookup, so an unknown item answers ErrNotFound.
		if err := in.Validate(s.today()); err != nil {
			return err
		}
		returned, _ := parseDate(in.ReturnedOn) // checked by Validate
		if state != CollectionBooked {
			return ErrCollectionNotBooked
		}
		done, err := exists(ctx, tx, `SELECT 1 FROM payments WHERE collection_item_id = ? AND method = 'RETURN' LIMIT 1`, itemID)
		if err != nil {
			return err
		}
		if done {
			return ErrAlreadyReturned
		}
		collected, ok := parseDate(date)
		if !ok {
			return fmt.Errorf("store: collection date %q", date)
		}
		if returned.Before(collected) {
			return invalid("returned_on")
		}
		if returned.After(ReturnDeadline(collected)) {
			return ErrReturnTooLate
		}
		charges, err := returnedCharges(ctx, tx, itemID)
		if err != nil {
			return err
		}
		at := s.now()
		for _, c := range charges {
			p := Payment{ChargeID: c.chargeID, AmountCents: -c.debit, PaidOn: in.ReturnedOn, Method: "RETURN", CollectionItemID: &itemID,
				ReturnReason: &in.Reason, CreatedBySub: &sub}
			if err := s.insertPayment(ctx, tx, &p, at); err != nil {
				return err
			}
		}
		if invalidatingReasons[in.Reason] {
			if err := s.invalidateMandate(ctx, tx, mandateID, returned, sub); err != nil {
				return err
			}
		}
		if in.FeeCents != nil {
			fee, err := returnFee(charges, itemID, in)
			if err != nil {
				return err
			}
			fee.CreatedBySub = &sub
			if err := s.insertCharge(ctx, tx, &fee, at); err != nil {
				return err
			}
			out.FeeChargeID = &fee.ID
		}
		keys := []ledgerKey{{kind: kindReturn, date: in.ReturnedOn, src: itemID}}
		if in.FeeCents != nil {
			keys = append(keys, ledgerKey{kind: kindReturnFee, date: in.ReturnedOn, src: itemID})
		}
		if err := s.updateLedger(ctx, tx, keys); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, &sub, AuditReturnBooked, itemID, returnReasons[in.Reason]); err != nil {
			return err
		}
		items, err := collectionItems(ctx, tx, `i.id = ?`, itemID)
		if err != nil {
			return err
		}
		out.Item = items[0]
		return nil
	})
	if err != nil {
		return ReturnResult{}, err
	}
	return out, nil
}

// returnedCharges are the charges of the item with their DEBIT, by
// member and key; every charge of the item must have one.
func returnedCharges(ctx context.Context, q querier, itemID string) ([]returnedCharge, error) {
	rows, err := q.QueryContext(ctx, `SELECT ic.charge_id, c.member, c.department_id, p.amount_cents
		FROM collection_item_charges ic JOIN charges c ON c.id = ic.charge_id
			JOIN payments p ON p.collection_item_id = ic.item_id AND p.charge_id = ic.charge_id AND p.method = 'DEBIT'
		WHERE ic.item_id = ? ORDER BY c.member, c.fee_type_id, c.period, ic.charge_id`, itemID)
	if err != nil {
		return nil, fmt.Errorf("store: returned charges: %w", err)
	}
	defer rows.Close()
	var out []returnedCharge
	for rows.Next() {
		var c returnedCharge
		if err := rows.Scan(&c.chargeID, &c.member, &c.departmentID, &c.debit); err != nil {
			return nil, fmt.Errorf("store: returned charges: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: returned charges: %w", err)
	}
	var n int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM collection_item_charges WHERE item_id = ?`, itemID).Scan(&n); err != nil {
		return nil, fmt.Errorf("store: returned charges: %w", err)
	}
	if n == 0 || n != len(out) {
		return nil, fmt.Errorf("store: returned charges: %d of %d with a debit", len(out), n)
	}
	return out, nil
}

// returnFee is the charge of the bank fee of the return of itemID: owed
// by in.FeeMember, which must be a member of the charges (without it the
// only one), in the department of that member's first charge.
func returnFee(charges []returnedCharge, itemID string, in ReturnInput) (Charge, error) {
	var member *returnedCharge
	for i := range charges {
		c := &charges[i]
		switch {
		case in.FeeMember == nil && member != nil && member.member != c.member:
			return Charge{}, invalid("fee_member")
		case member == nil && (in.FeeMember == nil || *in.FeeMember == c.member):
			member = c
		}
	}
	if member == nil {
		return Charge{}, invalid("fee_member")
	}
	return Charge{Member: member.member, FeeTypeID: returnFeePrefix + itemID, DepartmentID: member.departmentID,
		Period: in.ReturnedOn[:4], Revision: 1, DueOn: in.ReturnedOn, BaseCents: *in.FeeCents, AmountCents: *in.FeeCents}, nil
}

// invalidateMandate ends the active mandate id as INVALID on day, by
// sub, as RevokeMandate does: retain_until MandateRetainUntil,
// MANDATE_CHANGED INVALID. A mandate gone or ended already stays.
func (s *Store) invalidateMandate(ctx context.Context, tx *sql.Tx, id string, day time.Time, sub string) error {
	var ended bool
	var lastS *string
	err := tx.QueryRowContext(ctx, `SELECT ended_on IS NOT NULL, last_collected_on FROM mandates WHERE id = ?`, id).Scan(&ended, &lastS)
	if errors.Is(err, sql.ErrNoRows) || err == nil && ended {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: mandate: %w", err)
	}
	var last *time.Time
	if lastS != nil {
		d, ok := parseDate(*lastS)
		if !ok {
			return errors.New("store: invalidate mandate: last_collected_on is not a date")
		}
		last = &d
	}
	_, err = tx.ExecContext(ctx, `UPDATE mandates SET status = ?, ended_on = ?, retain_until = ?, updated_by_sub = ?, updated_at = ? WHERE id = ?`,
		mandateStatusInvalid, day.Format(dateLayout), MandateRetainUntil(last, &day), sub, formatTime(s.now()), id)
	if err != nil {
		return fmt.Errorf("store: invalidate mandate: %w", err)
	}
	return s.audit(ctx, tx, &sub, AuditMandateChanged, id, detailInvalid)
}

// RecollectItem is a returned item the next collection may take again,
// if asked (recollect_item_ids).
type RecollectItem struct {
	ID               string `json:"id"`
	MandateReference string `json:"mandate_reference"`
	// AmountCents is the amount of the item returned.
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
	ReturnedOn  string `json:"returned_on"`
}

type returnedItem struct {
	RecollectItem
	mandateID string
}

// returnSelection is what a collection needs of returns: the keys whose
// last booked item was returned (keyItem: key → item), those of them it
// takes again, and the items it may take again.
type returnSelection struct {
	keyItem   map[string]string
	take      map[string]bool
	recollect []RecollectItem
}

func keyID(member, feeTypeID, period string) string {
	return member + "\x00" + feeTypeID + "\x00" + period
}

// skips tells whether the collection skips the key as SkipReturned.
func (r returnSelection) skips(k keyBalance) bool {
	id := r.keyItem[keyID(k.member, k.feeTypeID, k.period)]
	return id != "" && !r.take[id]
}

// selectReturns finds the returned keys and the items a collection on
// date may take again: reason AM04, MS02 or SL01, the mandate of the
// item active and not expired by date, and a key of it still open and
// in no collection. recollect are the items to take again: at most
// MaxRecollect without duplicates (ErrInvalid), each one of those
// (ErrRecollectInvalid).
func selectReturns(ctx context.Context, q querier, date time.Time, keys []keyBalance, inColl map[string]bool,
	mandates map[string]*mandateRow, recollect []string) (returnSelection, error) {
	if len(recollect) > MaxRecollect {
		return returnSelection{}, invalid("recollect")
	}
	out := returnSelection{take: map[string]bool{}, recollect: []RecollectItem{}}
	for _, id := range recollect {
		if out.take[id] {
			return returnSelection{}, invalid("recollect")
		}
		out.take[id] = true
	}
	var items map[string]*returnedItem
	var err error
	if out.keyItem, items, err = returnedKeys(ctx, q); err != nil {
		return returnSelection{}, err
	}
	open := map[string]bool{}
	for _, k := range keys {
		id := out.keyItem[keyID(k.member, k.feeTypeID, k.period)]
		if id == "" || k.chargeID == nil || inColl[*k.chargeID] {
			continue
		}
		if k.charged > k.paid {
			open[id] = true
		}
	}
	allowed := map[string]bool{}
	for _, id := range sortedKeys(items) {
		it := items[id]
		m := mandates[it.mandateID]
		if !recollectReasons[it.Reason] || !open[id] || m == nil || m.status != mandateStatusAct || m.endedOn != nil {
			continue
		}
		exp, err := expiresOn(m.signedOn, m.lastCollected)
		if err != nil {
			return returnSelection{}, err
		}
		if exp.Before(date) {
			continue
		}
		allowed[id] = true
		out.recollect = append(out.recollect, it.RecollectItem)
	}
	for id := range out.take {
		if !allowed[id] {
			return returnSelection{}, ErrRecollectInvalid
		}
	}
	slices.SortFunc(out.recollect, func(a, b RecollectItem) int {
		return strings.Compare(a.ReturnedOn+"\x00"+a.MandateReference+"\x00"+a.ID, b.ReturnedOn+"\x00"+b.MandateReference+"\x00"+b.ID)
	})
	return out, nil
}

// returnedKeys maps every key whose last item in a booked collection has
// a RETURN to that item, and returns those items.
func returnedKeys(ctx context.Context, q querier) (map[string]string, map[string]*returnedItem, error) {
	rows, err := q.QueryContext(ctx, `WITH ki AS (
			SELECT c.member, c.fee_type_id, c.period, ic.item_id,
				row_number() OVER (PARTITION BY c.member, c.fee_type_id, c.period ORDER BY k.created_at DESC, k.id DESC) AS rn
			FROM collection_item_charges ic JOIN collection_items i ON i.id = ic.item_id
				JOIN collections k ON k.id = i.collection_id JOIN charges c ON c.id = ic.charge_id
			WHERE k.state = 'BOOKED'
		)
		SELECT ki.member, ki.fee_type_id, ki.period, i.id, i.mandate_id, i.mandate_reference, i.amount_cents, r.return_reason, r.paid_on
		FROM ki JOIN collection_items i ON i.id = ki.item_id
			JOIN payments r ON r.id = (SELECT p.id FROM payments p WHERE p.collection_item_id = ki.item_id AND p.method = 'RETURN' LIMIT 1)
		WHERE ki.rn = 1`)
	if err != nil {
		return nil, nil, fmt.Errorf("store: returned keys: %w", err)
	}
	defer rows.Close()
	keys, items := map[string]string{}, map[string]*returnedItem{}
	for rows.Next() {
		var member, feeTypeID, period string
		var it returnedItem
		if err := rows.Scan(&member, &feeTypeID, &period, &it.ID, &it.mandateID, &it.MandateReference, &it.AmountCents, &it.Reason,
			&it.ReturnedOn); err != nil {
			return nil, nil, fmt.Errorf("store: returned keys: %w", err)
		}
		keys[keyID(member, feeTypeID, period)] = it.ID
		items[it.ID] = &it
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("store: returned keys: %w", err)
	}
	return keys, items, nil
}
