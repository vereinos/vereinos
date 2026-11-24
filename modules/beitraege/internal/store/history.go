package store

import (
	"context"
	"database/sql"
	"fmt"
)

// HistoryPayment is a payment as the history shows it: without
// created_by_sub and retain_until.
type HistoryPayment struct {
	ID          string `json:"id"`
	ChargeID    string `json:"charge_id"`
	AmountCents int64  `json:"amount_cents"`
	PaidOn      string `json:"paid_on"`
	Method      string `json:"method"`
	// ReturnReason is the reason code of the bank of a RETURN.
	ReturnReason *string `json:"return_reason,omitempty"`
	Note         *string `json:"note"`
	CreatedAt    string  `json:"created_at"`
}

// HistoryCharge is a charge as the history shows it, with its payments:
// without created_by_sub and retain_until.
type HistoryCharge struct {
	ID              string           `json:"id"`
	Member          string           `json:"member"`
	FeeTypeID       string           `json:"fee_type_id"`
	DepartmentID    string           `json:"department_id"`
	Period          string           `json:"period"`
	Revision        int              `json:"revision"`
	DueOn           string           `json:"due_on"`
	BaseCents       int64            `json:"base_cents"`
	Reduction       *ReductionCopy   `json:"reduction"`
	AmountCents     int64            `json:"amount_cents"`
	CancelsChargeID *string          `json:"cancels_charge_id"`
	Cancelled       bool             `json:"cancelled"`
	Kind            string           `json:"kind"`
	CreatedAt       string           `json:"created_at"`
	Payments        []HistoryPayment `json:"payments"`
}

// ChargeHistory is one key (member, fee type, period): its balance as
// OpenItems has it, whether the member is held, and every charge of the
// key, sorted as Charges sorts them, each with its payments.
type ChargeHistory struct {
	Item    OpenItem        `json:"item"`
	Held    bool            `json:"held"`
	Charges []HistoryCharge `json:"charges"`
}

// ChargeHistory returns the history of the key; ErrNotFound if it has no
// charge. Everything is read in one transaction, so item and charges
// agree.
func (s *Store) ChargeHistory(ctx context.Context, member, feeTypeID, period string) (ChargeHistory, error) {
	var out ChargeHistory
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		cs, err := queryCharges(ctx, tx, `SELECT `+chargeColumns+` FROM charges c
			WHERE c.member = ? AND c.fee_type_id = ? AND c.period = ?
			ORDER BY c.revision, c.cancels_charge_id IS NOT NULL, c.created_at, c.id`, member, feeTypeID, period)
		if err != nil {
			return err
		}
		if len(cs) == 0 {
			return ErrNotFound
		}
		ps, err := queryPayments(ctx, tx, `SELECT `+paymentColumns+` FROM payments
			WHERE charge_id IN (SELECT id FROM charges WHERE member = ? AND fee_type_id = ? AND period = ?)
			ORDER BY created_at, id`, member, feeTypeID, period)
		if err != nil {
			return err
		}
		if out.Held, err = exists(ctx, tx, `SELECT 1 FROM member_holds WHERE member = ?`, member); err != nil {
			return err
		}
		byCharge := map[string][]HistoryPayment{}
		for _, p := range ps {
			byCharge[p.ChargeID] = append(byCharge[p.ChargeID], HistoryPayment{ID: p.ID, ChargeID: p.ChargeID, AmountCents: p.AmountCents,
				PaidOn: p.PaidOn, Method: p.Method, ReturnReason: p.ReturnReason, Note: p.Note, CreatedAt: p.CreatedAt})
		}
		out.Item, err = itemOf(cs, ps)
		if err != nil {
			return err
		}
		out.Charges = make([]HistoryCharge, 0, len(cs))
		for _, c := range cs {
			pays := byCharge[c.ID]
			if pays == nil {
				pays = []HistoryPayment{}
			}
			out.Charges = append(out.Charges, HistoryCharge{ID: c.ID, Member: c.Member, FeeTypeID: c.FeeTypeID, DepartmentID: c.DepartmentID,
				Period: c.Period, Revision: c.Revision, DueOn: c.DueOn, BaseCents: c.BaseCents, Reduction: c.Reduction, AmountCents: c.AmountCents,
				CancelsChargeID: c.CancelsChargeID, Cancelled: c.Cancelled, Kind: c.Kind, CreatedAt: c.CreatedAt, Payments: pays})
		}
		return nil
	})
	if err != nil {
		return ChargeHistory{}, fmt.Errorf("store: charge history: %w", err)
	}
	return out, nil
}

// itemOf is the open item of the charges of one key and their payments,
// by the rules of OpenItems: department and due day of the highest
// revision that is no cancellation, current_charge_id nil when that one
// is cancelled.
func itemOf(cs []Charge, ps []Payment) (OpenItem, error) {
	it := OpenItem{Member: cs[0].Member, FeeTypeID: cs[0].FeeTypeID, Period: cs[0].Period, Kind: cs[0].Kind}
	var cur *Charge
	var err error
	for i := range cs {
		c := &cs[i]
		if it.ChargedCents, err = addCents(it.ChargedCents, c.AmountCents); err != nil {
			return OpenItem{}, err
		}
		if c.CancelsChargeID == nil && (cur == nil || c.Revision > cur.Revision) {
			cur = c
		}
	}
	for _, p := range ps {
		if it.PaidCents, err = addCents(it.PaidCents, p.AmountCents); err != nil {
			return OpenItem{}, err
		}
	}
	if it.BalanceCents, err = subCents(it.ChargedCents, it.PaidCents); err != nil {
		return OpenItem{}, err
	}
	// A key always has a charge that is no cancellation: a cancellation
	// needs its charge, and both are kept and purged together.
	if cur != nil {
		it.DepartmentID, it.DueOn = cur.DepartmentID, cur.DueOn
		if !cur.Cancelled {
			id := cur.ID
			it.CurrentChargeID = &id
		}
	}
	return it, nil
}
