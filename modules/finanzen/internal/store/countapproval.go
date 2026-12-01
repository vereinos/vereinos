package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// Four eyes for the difference of a count (F4d-vii, docs/finanzen-
// verfahren.md section 16): with four_eyes on, a count of a cash box with
// single entries (LEDGER) whose difference is not 0 is an approval
// COUNT_DIFFERENCE named by the account. Neither the count nor its entry
// exists before another account confirms it (decision of 2026-12-01,
// variant A); until then the cash box counts as not counted.

// ActionCountDifference saves a count with a difference (object_id the
// cash box).
const ActionCountDifference = "COUNT_DIFFERENCE"

// countLine is a line of the entry of a count in a payload, as POST
// /api/entries names it.
type countLine struct {
	Area         string  `json:"area"`
	CategoryID   string  `json:"category_id"`
	CostCenterID *string `json:"cost_center_id"`
	AmountCents  int64   `json:"amount_cents"`
}

// countDifferencePayload is the payload of COUNT_DIFFERENCE: the whole
// count. mode, book_cents (the balance on counted_on) and last_count_id
// (the last count of the cash box, null without one) are its check
// value; the order of the fields is fixed (reversePayload).
type countDifferencePayload struct {
	Action        string          `json:"action"`
	AccountID     string          `json:"account_id"`
	CountedOn     string          `json:"counted_on"`
	Mode          string          `json:"mode"`
	Denominations json.RawMessage `json:"denominations"`
	CountedCents  int64           `json:"counted_cents"`
	BookCents     int64           `json:"book_cents"`
	DiffCents     int64           `json:"diff_cents"`
	LastCountID   *string         `json:"last_count_id"`
	Lines         []countLine     `json:"lines"`
	Reason        string          `json:"reason"`
}

// input is the count of the payload as SaveCount takes it.
func (p countDifferencePayload) input() (CountInput, error) {
	var denoms map[string]int64
	if err := strictJSON(p.Denominations, &denoms); err != nil {
		return CountInput{}, err
	}
	in := CountInput{CountedOn: p.CountedOn, Denominations: denoms, BookCents: p.BookCents, Reason: &p.Reason}
	for _, l := range p.Lines {
		in.Lines = append(in.Lines, NewLine{Area: l.Area, CategoryID: l.CategoryID, CostCenterID: l.CostCenterID, AmountCents: l.AmountCents})
	}
	return in, nil
}

// lastCountID is the last count of the cash box id, nil without one.
func lastCountID(ctx context.Context, q querier, id string) (*string, error) {
	var out string
	err := q.QueryRowContext(ctx, `SELECT id FROM cash_counts WHERE account_id = ? ORDER BY `+lastCountOrder+` LIMIT 1`, id).Scan(&out)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("store: last count: %w", err)
	}
	return &out, nil
}

// RequestCountDifference asks for the count in of the cash box accountID
// as sub, in one immediate transaction that first lets due approvals
// expire. The count runs in a savepoint it rolls back (dryRun), so its
// errors are those of SaveCount and no count, entry or number stays; a
// count that books no difference of a ledger box (any more) is
// ErrCountChanged. Then no COUNT_DIFFERENCE of the cash box may be open
// (ErrApprovalPending). It writes APPROVAL/REQUESTED. It does not read
// settings.four_eyes: the caller asks only when four eyes is on. Should
// four eyes go off in between, the request still stands and its
// confirmation has the effect of a count at once, with a second person
// on top: harmless, so not checked again.
func (s *Store) RequestCountDifference(ctx context.Context, accountID string, in CountInput, sub string) (Approval, error) {
	var out Approval
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.expireDue(ctx, tx, approvalTable); err != nil {
			return err
		}
		last, err := lastCountID(ctx, tx, accountID)
		if err != nil {
			return err
		}
		var c Count
		if err := dryRun(ctx, tx, func() error {
			var err error
			c, err = s.saveCount(ctx, tx, accountID, in, sub, false)
			return err
		}); err != nil {
			return err
		}
		if c.Mode != CashLedger || c.DiffCents == 0 || c.Reason == nil {
			return &CountChangedError{BookCents: c.BookCents}
		}
		denoms, _, err := denominationsJSON(in.Denominations)
		if err != nil {
			return err
		}
		p := countDifferencePayload{Action: ActionCountDifference, AccountID: accountID, CountedOn: c.CountedOn, Mode: c.Mode,
			Denominations: json.RawMessage(denoms), CountedCents: c.CountedCents, BookCents: c.BookCents, DiffCents: c.DiffCents,
			LastCountID: last, Lines: []countLine{}, Reason: *c.Reason}
		for _, l := range in.Lines {
			p.Lines = append(p.Lines, countLine{Area: l.Area, CategoryID: l.CategoryID, CostCenterID: l.CostCenterID, AmountCents: l.AmountCents})
		}
		out, err = s.insertApproval(ctx, tx, ActionCountDifference, accountID, p, sub)
		return err
	})
	if err != nil {
		return Approval{}, err
	}
	return out, nil
}

// applyCountDifference is the effect of p in tx as sub: the check value
// first (ErrCountChanged with the balance now), then the count with the
// checks of SaveCount, without four eyes. The count must give the
// numbers of the payload (errOtherObject).
func (s *Store) applyCountDifference(ctx context.Context, tx *sql.Tx, p countDifferencePayload, sub string) error {
	in, err := p.input()
	if err != nil {
		return err
	}
	if p.Mode != CashLedger || p.DiffCents == 0 {
		return errOtherObject
	}
	last, err := lastCountID(ctx, tx, p.AccountID)
	if err != nil {
		return err
	}
	pv, err := s.preview(ctx, tx, p.AccountID, p.CountedOn)
	if err != nil {
		return err
	}
	if pv.Mode != p.Mode || pv.BookCents != p.BookCents || !sameText(last, p.LastCountID) {
		return &CountChangedError{BookCents: pv.BookCents}
	}
	c, err := s.saveCount(ctx, tx, p.AccountID, in, sub, false)
	if err != nil {
		return err
	}
	if c.CountedCents != p.CountedCents || c.DiffCents != p.DiffCents {
		return errOtherObject
	}
	return nil
}

// countCategories are the category ids of the lines of a
// COUNT_DIFFERENCE, nil for another action.
func (a Approval) countCategories() []string {
	if a.Action != ActionCountDifference {
		return nil
	}
	var p struct {
		Lines []countLine `json:"lines"`
	}
	if err := json.Unmarshal(a.Payload, &p); err != nil {
		return nil
	}
	var out []string
	for _, l := range p.Lines {
		if !slices.Contains(out, l.CategoryID) {
			out = append(out, l.CategoryID)
		}
	}
	return out
}

// withCountView sets CashBox, the accounts and the names of the
// categories of a COUNT_DIFFERENCE: the payload names categories by id
// only, and who may confirm need not read the catalogue.
func withCountView(ctx context.Context, q querier, a *Approval) error {
	a.accounts = []string{a.ObjectID}
	err := q.QueryRowContext(ctx, `SELECT code FROM accounts WHERE id = ?`, a.ObjectID).Scan(&a.CashBox)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: approval: %w", err)
	}
	ids := a.countCategories()
	if len(ids) == 0 {
		return nil
	}
	a.Categories = map[string]CategoryName{}
	for _, id := range ids {
		var n CategoryName
		err := q.QueryRowContext(ctx, `SELECT name_de, name_en FROM categories WHERE id = ?`, id).Scan(&n.De, &n.En)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			continue
		case err != nil:
			return fmt.Errorf("store: approval: %w", err)
		}
		a.Categories[id] = n
	}
	return nil
}

// CategoryName is the name of a category in an approval.
type CategoryName struct {
	De string  `json:"de"`
	En *string `json:"en"`
}
