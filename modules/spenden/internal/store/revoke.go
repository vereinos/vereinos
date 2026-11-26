package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
)

// MaxPrints bounds the receipts of one PrintReceipts call.
const MaxPrints = 50

// coreObject is the object_id of AuditAddressReadCore.
const coreObject = "core"

// RevokeReceipt revokes the receipt id by sub for reason (1–200
// characters): state REVOKED, its items inactive, a PENDING mail
// SKIPPED/revoked, RECEIPT_REVOKED. The
// number stays; its donations may be receipted, proven or cancelled again.
// ErrRestoreUnconfirmed while a restore waits, ErrNotFound,
// ErrAlreadyRevoked.
func (s *Store) RevokeReceipt(ctx context.Context, id, reason, sub string) (Receipt, error) {
	why, ok := text(reason, 1, 200)
	if !ok {
		return Receipt{}, invalid("reason")
	}
	var out Receipt
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		locked, err := s.restoreLocked(ctx, tx)
		if err != nil {
			return err
		}
		if locked {
			return ErrRestoreUnconfirmed
		}
		r, err := scanReceipt(tx.QueryRowContext(ctx, `SELECT `+receiptColumns+` FROM receipts WHERE id = ?`, id))
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return fmt.Errorf("store: receipt: %w", err)
		case r.State == ReceiptRevoked:
			return ErrAlreadyRevoked
		}
		if _, err := tx.ExecContext(ctx, `UPDATE receipts SET state = ?, revoked_reason = ? WHERE id = ?`, ReceiptRevoked, why, id); err != nil {
			return fmt.Errorf("store: revoke receipt: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE receipt_items SET active = 0 WHERE receipt_id = ? AND active = 1`, id); err != nil {
			return fmt.Errorf("store: revoke receipt items: %w", err)
		}
		// A mail the core took already is not called back (S5-ii).
		if _, err := tx.ExecContext(ctx, `UPDATE receipt_mails SET state = ?, code = ?, updated_at = ? WHERE receipt_id = ? AND state = ?`,
			MailSkipped, MailRevoked, formatTime(s.now()), id, MailPending); err != nil {
			return fmt.Errorf("store: revoke receipt mail: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditReceiptRevoked, id, string(r.Kind)); err != nil {
			return err
		}
		r.State = ReceiptRevoked
		out = r
		return nil
	})
	if err != nil {
		return Receipt{}, err
	}
	return out, nil
}

// Printed is a receipt as PrintReceipts gives it out: the page without
// footer and whether this output is a second copy.
type Printed struct {
	Receipt   Receipt
	Page      []byte
	Duplicate bool
}

// PrintReceipts gives out the receipts ids (1–MaxPrints, each once) in
// their order and records each output by sub in one transaction: a row of
// receipt_prints and RECEIPT_PRINTED for the first, RECEIPT_REPRINTED for
// every later one. ErrInvalid, an error of the key, ErrNotFound,
// ErrRevoked or ErrCopyMismatch for any of them writes nothing. A restore
// does not lock it: the receipts exist.
func (s *Store) PrintReceipts(ctx context.Context, ids []string, sub string) ([]Printed, error) {
	if len(ids) == 0 || len(ids) > MaxPrints || len(slices.Compact(slices.Sorted(slices.Values(ids)))) != len(ids) {
		return nil, invalid("ids")
	}
	if err := s.CheckKey(); err != nil {
		return nil, err
	}
	out := make([]Printed, 0, len(ids))
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		now := formatTime(s.now())
		for _, id := range ids {
			var sealed []byte
			var prints int
			r, err := scanReceipt(tx.QueryRowContext(ctx, `SELECT `+receiptColumns+`, html_enc,
				(SELECT count(*) FROM receipt_prints p WHERE p.receipt_id = receipts.id) FROM receipts WHERE id = ?`, id), &sealed, &prints)
			switch {
			case errors.Is(err, sql.ErrNoRows):
				return ErrNotFound
			case err != nil:
				return fmt.Errorf("store: receipt: %w", err)
			case r.State == ReceiptRevoked:
				return ErrRevoked
			}
			page, err := s.openCopy(id, sealed, r.SHA256)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO receipt_prints (receipt_id, printed_at) VALUES (?, ?)`, id, now); err != nil {
				return fmt.Errorf("store: receipt print: %w", err)
			}
			action := AuditReceiptPrinted
			if prints > 0 {
				action = AuditReceiptReprinted
			}
			if err := s.audit(ctx, tx, sub, action, id, ""); err != nil {
				return err
			}
			out = append(out, Printed{Receipt: r, Page: page, Duplicate: prints > 0})
		}
		return nil
	})
	if busy(err) {
		return nil, fmt.Errorf("%w: %w", ErrBusy, err)
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// AddressesRead writes ADDRESS_READ_CORE by sub for every request to the
// core, with the number of members it asked for: counts.
func (s *Store) AddressesRead(ctx context.Context, counts []int, sub string) error {
	if len(counts) == 0 {
		return nil
	}
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		for _, n := range counts {
			if err := s.audit(ctx, tx, sub, AuditAddressReadCore, coreObject, strconv.Itoa(n)); err != nil {
				return err
			}
		}
		return nil
	})
}
