package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// The carry correction of a closing (F4a-iii, R4-x): when the opening
// balance O of year + 1 of a cash box conflicts with the closing balance
// E of year (ClosingCarry.Correctable), the closing carries E all the
// same and books O − E on January 1st of year + 1, so that every balance
// of a day of year + 1, and with it every count, stays as it was.

// CarryCorrectionText is the fixed text of the entry, followed by the
// closed year. A record of the club, so German only (as DifferenceText).
const CarryCorrectionText = "Übertragskorrektur"

// CategoryCashDifference is the key of the category a carry correction
// books on, also when it is deactivated.
const CategoryCashDifference = "cash_difference"

var (
	// ErrCategoryMissing means the club has no category cash_difference
	// that fits the direction of a carry correction.
	ErrCategoryMissing = errors.New("store: category cash_difference missing")
	// ErrCarryCorrection means the entry to reverse is a carry correction:
	// it is undone only by reopening the year.
	ErrCarryCorrection = errors.New("store: entry is a carry correction")
)

// CarryCorrectionInput is a carry correction a closing books for the
// account AccountID: Area of the line ("" for the default area of the
// category) and the reason, 1 to MaxEntryText characters.
type CarryCorrectionInput struct {
	AccountID string
	Area      string
	Reason    string
}

// EntryCarry marks an entry as carry correction of the closing of
// ClosedYear, with its reason and the opening balance before (FromCents)
// and after (ToCents).
type EntryCarry struct {
	ClosedYear int    `json:"closed_year"`
	Reason     string `json:"reason"`
	FromCents  int64  `json:"from_cents"`
	ToCents    int64  `json:"to_cents"`
}

// CarryCorrection is a carry correction as the overview, the cash report
// and a closing show it: the account, the entry and its amount with sign
// (O − E: positive an income, negative an expense).
type CarryCorrection struct {
	AccountID   string `json:"account_id"`
	EntryID     string `json:"entry_id"`
	DocNo       string `json:"doc_no"`
	AmountCents int64  `json:"amount_cents"`
}

// correctable is a conflict of a carry the closing can correct: a cash
// box with a closing balance from 0 to MaxOpeningCents whose difference
// to the opening balance is an amount of an entry.
func correctable(kind string, current, carried int64) bool {
	diff := current - carried
	return kind == KindCash && carried >= 0 && carried <= MaxOpeningCents && diff != 0 && diff >= -MaxEntryCents && diff <= MaxEntryCents
}

// checkCorrections checks the form of the corrections of a CloseInput and
// returns them by account with the reason trimmed.
func checkCorrections(in []CarryCorrectionInput) (map[string]CarryCorrectionInput, error) {
	out := map[string]CarryCorrectionInput{}
	for _, c := range in {
		if c.AccountID == "" {
			return nil, invalid("corrections")
		}
		if _, twice := out[c.AccountID]; twice {
			return nil, invalid("corrections")
		}
		if c.Area != "" && !slices.Contains(Areas, c.Area) {
			return nil, invalid("area")
		}
		reason, ok := text(c.Reason, 1, MaxEntryText)
		if !ok {
			return nil, invalid("reason")
		}
		c.Reason = reason
		out[c.AccountID] = c
	}
	return out, nil
}

// carryCovered reports whether every conflict of c is correctable and has
// a correction in corr: carry_possible then does not stop the closing.
func carryCovered(c ClosingCheck, corr map[string]CarryCorrectionInput) bool {
	conflicts := false
	for _, cr := range c.Carry {
		if !cr.Conflict {
			continue
		}
		if _, ok := corr[cr.AccountID]; !ok || !cr.Correctable {
			return false
		}
		conflicts = true
	}
	return conflicts
}

// cashDifference is the category cash_difference for an entry of kind
// (IN or OUT), active or not; ErrCategoryMissing without one that fits.
func cashDifference(ctx context.Context, q querier, kind string) (Category, error) {
	row := q.QueryRowContext(ctx, `SELECT `+categoryColumns+` FROM categories WHERE key = ?`, CategoryCashDifference)
	c, err := scanCategory(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Category{}, ErrCategoryMissing
	case err != nil:
		return Category{}, fmt.Errorf("store: category: %w", err)
	case c.Direction != DirBoth && c.Direction != kind:
		return Category{}, ErrCategoryMissing
	}
	return c, nil
}

// bookCarryCorrection books the correction in of the carry cr of the
// closing closingID of year in tx as sub, after the opening balance of
// year + 1 was set to cr.CarriedCents: the entry on January 1st of
// year + 1 with ENTRY_BOOKED/CARRY_CORRECTION and its row of
// carry_corrections. No day of year + 1 changes its balance, so neither
// a later count of an open till (checkDayCounted) nor its book_cents is
// touched; the cash box is checked all the same.
func (s *Store) bookCarryCorrection(ctx context.Context, tx *sql.Tx, year int, closingID string, cr ClosingCarry, in CarryCorrectionInput,
	sub string) (CarryCorrection, error) {
	var from int64
	if cr.CurrentCents != nil {
		from = *cr.CurrentCents
	}
	diff := from - cr.CarriedCents
	kind := KindIn
	if diff < 0 {
		kind = KindOut
	}
	cat, err := cashDifference(ctx, tx, kind)
	if err != nil {
		return CarryCorrection{}, err
	}
	area := in.Area
	if area == "" {
		area = cat.DefaultArea
	}
	next := year + 1
	amount := max(diff, -diff)
	e := Entry{AccountID: cr.AccountID, BookedOn: fmt.Sprintf("%04d-01-01", next), Kind: kind, AmountCents: amount,
		Text: CarryCorrectionText + " " + strconv.Itoa(year), Source: SourceManual,
		Lines: []Line{{LineNo: 1, Area: area, CategoryID: cat.ID, AmountCents: amount}}}
	if err := s.insertEntry(ctx, tx, &e, sub); err != nil {
		return CarryCorrection{}, err
	}
	if err := s.audit(ctx, tx, sub, AuditEntryBooked, e.ID, DetailCarryCorrection); err != nil {
		return CarryCorrection{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO carry_corrections (id, year, closing_id, account_id, entry_id, from_cents, to_cents, reason,
			created_by_sub, created_at, retain_until) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.newID(), year, closingID, cr.AccountID, e.ID, from, cr.CarriedCents, in.Reason, nullable(sub), e.CreatedAt,
		retention.RecordRetainUntil(next).Format(time.DateOnly))
	if err != nil {
		return CarryCorrection{}, fmt.Errorf("store: carry correction: %w", err)
	}
	cn, err := checkCash(ctx, tx, cr.AccountID, e.BookedOn)
	if err != nil {
		return CarryCorrection{}, err
	}
	if cn != nil {
		return CarryCorrection{}, cn
	}
	return CarryCorrection{AccountID: cr.AccountID, EntryID: e.ID, DocNo: e.DocNo, AmountCents: diff}, nil
}

// carryCorrections returns the carry corrections booked in year (their
// entries lie in year; the closing was the one of year − 1), by chain.
func carryCorrections(ctx context.Context, q querier, year int) ([]CarryCorrection, error) {
	out := []CarryCorrection{}
	err := each(ctx, q, `SELECT c.account_id, e.id, e.doc_no, c.from_cents - c.to_cents FROM carry_corrections c
		JOIN entries e ON e.id = c.entry_id WHERE e.year = ? ORDER BY e.chain_seq`, func(r *sql.Rows) error {
		var v CarryCorrection
		if err := r.Scan(&v.AccountID, &v.EntryID, &v.DocNo, &v.AmountCents); err != nil {
			return err
		}
		out = append(out, v)
		return nil
	}, year)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CarryCorrectionsBy reports whether sub booked a carry correction that
// is still kept: /vos/erase names carry_corrections in retained then.
func (s *Store) CarryCorrectionsBy(ctx context.Context, sub string) (bool, error) {
	var found bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM carry_corrections WHERE created_by_sub = ?)`, sub).Scan(&found); err != nil {
		return false, fmt.Errorf("store: carry corrections by: %w", err)
	}
	return found, nil
}
