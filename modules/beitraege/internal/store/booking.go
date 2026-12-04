package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrNotDue means a collection cannot be booked before its day of
// collection: nothing is on the bank statement yet.
var ErrNotDue = errors.New("store: collection not due")

// bookItem is an item of a collection with what booking needs of it.
type bookItem struct {
	id, mandateID string
	amendSMNDA    bool
	amendOld      bool
	charges       []bookCharge
}

type bookCharge struct {
	chargeID string
	amount   int64
}

// creditorNote is what booking a collection does with the old creditor
// ID noted at the mandates of its items.
type creditorNote struct {
	// clearReported clears it where the item reported one.
	clearReported bool
	// known, when set, is the creditor ID the bank knows for every
	// mandate of the collection after it: noted as the old one, or
	// cleared when it is the creditor ID of today.
	known   *string
	current string
}

// book writes, in tx, what the collection id on date, created at
// createdAt with the creditor ID creditorID (NULL before 0010),
// collected: one DEBIT per charge of an item, paid on date, by sub; at
// every mandate still there last_collected_on and the reports the
// collection made (bookMandate). Before date it is ErrNotDue.
func (s *Store) book(ctx context.Context, tx *sql.Tx, id, date, createdAt string, creditorID sql.NullString, sub string) error {
	d, ok := parseDate(date)
	if !ok {
		return fmt.Errorf("store: collection date %q", date)
	}
	if s.today().Before(d) {
		return ErrNotDue
	}
	created, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return fmt.Errorf("store: collection created at: %w", err)
	}
	var creditorAt, current sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT creditor_changed_at, creditor_id FROM settings WHERE id = 1`).Scan(&creditorAt, &current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: creditor changed at: %w", err)
	}
	// The creditor data unchanged since the collection was created: the
	// old creditor ID it reported is the one the bank now knows.
	creditorBefore := false
	if creditorAt.Valid {
		at, err := time.Parse(time.RFC3339Nano, creditorAt.String)
		if err != nil {
			return fmt.Errorf("store: creditor changed at: %w", err)
		}
		creditorBefore = !at.After(created)
	}
	// Changed since: the bank now knows the creditor ID of the file (X →
	// Y, collection, Y → Z: Y is the original of the next file, not X).
	// A collection from before 0010 does not know its ID and leaves it.
	note := creditorNote{clearReported: creditorBefore}
	if !creditorBefore && creditorID.Valid && current.Valid {
		note.known, note.current = &creditorID.String, current.String
	}
	items, err := bookItems(ctx, tx, id)
	if err != nil {
		return err
	}
	at := s.now()
	for _, it := range items {
		for _, c := range it.charges {
			p := Payment{ChargeID: c.chargeID, AmountCents: c.amount, PaidOn: date, Method: "DEBIT", CollectionItemID: &it.id, CreatedBySub: &sub}
			if err := s.insertPayment(ctx, tx, &p, at); err != nil {
				return err
			}
		}
		if err := s.bookMandate(ctx, tx, it, d, created, note); err != nil {
			return err
		}
	}
	return nil
}

func bookItems(ctx context.Context, q querier, id string) ([]*bookItem, error) {
	rows, err := q.QueryContext(ctx, `SELECT i.id, i.mandate_id, i.amend_smnda, i.amend_old_creditor_id IS NOT NULL, ic.charge_id, ic.amount_cents
		FROM collection_items i JOIN collection_item_charges ic ON ic.item_id = i.id
		WHERE i.collection_id = ? ORDER BY i.mandate_reference, ic.charge_id`, id)
	if err != nil {
		return nil, fmt.Errorf("store: book items: %w", err)
	}
	defer rows.Close()
	var out []*bookItem
	for rows.Next() {
		var it bookItem
		var c bookCharge
		if err := rows.Scan(&it.id, &it.mandateID, &it.amendSMNDA, &it.amendOld, &c.chargeID, &c.amount); err != nil {
			return nil, fmt.Errorf("store: book items: %w", err)
		}
		if n := len(out); n == 0 || out[n-1].id != it.id {
			out = append(out, &it)
		}
		last := out[len(out)-1]
		last.charges = append(last.charges, c)
	}
	return out, rows.Err()
}

// bookMandate sets, at the mandate of it, last_collected_on to the later
// of it and date (and retain_until anew when the mandate has ended).
// The SMNDA report of it is cleared with the old IBAN when the IBAN has
// not changed since the collection was created: by iban_changed_at, or
// without it by iban_changed_on before the day of created (on the same
// day it stays: rather report twice than not at all). The old creditor
// ID follows note; note.known only when no later collection of the
// mandate is booked already (its creditor ID is the one the bank knows).
// A mandate gone is skipped.
func (s *Store) bookMandate(ctx context.Context, tx *sql.Tx, it *bookItem, date, created time.Time, note creditorNote) error {
	var last, ended, changedAt, changedOn sql.NullString
	var amend, hasOld bool
	err := tx.QueryRowContext(ctx, `SELECT last_collected_on, ended_on, amend_smnda, iban_changed_at, iban_changed_on, amend_old_creditor_id IS NOT NULL
		FROM mandates WHERE id = ?`, it.mandateID).Scan(&last, &ended, &amend, &changedAt, &changedOn, &hasOld)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: mandate of collection: %w", err)
	}
	newLast := date
	later := false
	if last.Valid {
		if l, ok := parseDate(last.String); ok && l.After(date) {
			newLast, later = l, true
		}
	}
	set := `last_collected_on = ?`
	args := []any{newLast.Format(dateLayout)}
	if ended.Valid {
		end, ok := parseDate(ended.String)
		if !ok {
			return fmt.Errorf("store: mandate ended on %q", ended.String)
		}
		set += `, retain_until = ?`
		args = append(args, MandateRetainUntil(&newLast, &end))
	}
	if it.amendSMNDA && amend {
		unchanged, err := s.ibanUnchangedSince(changedAt, changedOn, created)
		if err != nil {
			return err
		}
		if unchanged {
			set += `, amend_smnda = 0, old_iban_enc = NULL, iban_changed_at = NULL`
		}
	}
	switch {
	case note.known != nil && !later && *note.known == note.current:
		if hasOld {
			set += `, amend_old_creditor_id = NULL`
		}
	case note.known != nil && !later:
		set += `, amend_old_creditor_id = ?`
		args = append(args, *note.known)
	case note.clearReported && it.amendOld && hasOld:
		set += `, amend_old_creditor_id = NULL`
	}
	if _, err := tx.ExecContext(ctx, `UPDATE mandates SET `+set+` WHERE id = ?`, append(args, it.mandateID)...); err != nil {
		return fmt.Errorf("store: book mandate: %w", err)
	}
	return nil
}

// ibanUnchangedSince tells whether the IBAN of a mandate last changed
// before created: at changedAt, or without it on changedOn (a day in the
// time zone of the club) before the day of created.
func (s *Store) ibanUnchangedSince(changedAt, changedOn sql.NullString, created time.Time) (bool, error) {
	if changedAt.Valid {
		at, err := time.Parse(time.RFC3339Nano, changedAt.String)
		if err != nil {
			return false, fmt.Errorf("store: iban changed at: %w", err)
		}
		return at.Before(created), nil
	}
	if !changedOn.Valid {
		return false, nil
	}
	return changedOn.String < created.In(s.loc).Format(dateLayout), nil
}

// bookedCents is the sum of the DEBIT payments of the collection id.
func bookedCents(ctx context.Context, q querier, id string) (int64, error) {
	var n int64
	err := q.QueryRowContext(ctx, `SELECT coalesce(sum(amount_cents), 0) FROM payments
		WHERE method = 'DEBIT' AND collection_item_id IN (SELECT id FROM collection_items WHERE collection_id = ?)`, id).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("store: booked: %w", err)
	}
	return n, nil
}
