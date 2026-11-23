package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// MandateChange is what PATCH /api/mandates/{id} takes; nil fields stay.
type MandateChange struct {
	HolderName *string
	IBAN       *string
	// AllowDuplicate stores the IBAN even if another active mandate has
	// it.
	AllowDuplicate bool
}

// Validate checks c and puts a new IBAN in its electronic form; no
// error holds the IBAN.
func (c *MandateChange) Validate() error {
	if c.HolderName == nil && c.IBAN == nil {
		return invalid("change")
	}
	if c.HolderName != nil && !validHolderName(*c.HolderName) {
		return invalid("holder_name")
	}
	if c.IBAN != nil {
		iban, err := ValidIBAN(*c.IBAN)
		if err != nil {
			return err
		}
		c.IBAN = &iban
	}
	return nil
}

// ChangeMandate changes holder name or IBAN of the active mandate id
// (ErrMandateEnded otherwise), by the account sub. A new name writes
// MANDATE_CHANGED NAME. A new IBAN must not be at another active mandate
// (IBANExistsError) unless allowed; it marks the mandate for SMNDA with
// today as iban_changed_on (and the time as iban_changed_at) and writes
// MANDATE_CHANGED IBAN. The IBAN it replaces is sealed in old_iban_enc
// unless one is there already: that one is the IBAN last collected from,
// until a booked collection reports the change (book).
func (s *Store) ChangeMandate(ctx context.Context, id string, in MandateChange, sub string) (Mandate, error) {
	if err := s.CheckKey(KeyForIBAN); err != nil {
		return Mandate{}, err
	}
	if err := in.Validate(); err != nil {
		return Mandate{}, err
	}
	var out Mandate
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var ended bool
		var name, hmac string
		var sealed, oldSealed []byte
		err := tx.QueryRowContext(ctx, `SELECT ended_on IS NOT NULL, holder_name, iban_hmac, iban_enc, old_iban_enc FROM mandates WHERE id = ?`, id).
			Scan(&ended, &name, &hmac, &sealed, &oldSealed)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: mandate: %w", err)
		}
		if ended {
			return ErrMandateEnded
		}
		at := formatTime(s.now())
		if in.HolderName != nil && *in.HolderName != name {
			if _, err := tx.ExecContext(ctx, `UPDATE mandates SET holder_name = ?, updated_by_sub = ?, updated_at = ? WHERE id = ?`,
				*in.HolderName, sub, at, id); err != nil {
				return fmt.Errorf("store: change mandate: %w", err)
			}
			if err := s.audit(ctx, tx, &sub, AuditMandateChanged, id, detailName); err != nil {
				return err
			}
		}
		if in.IBAN != nil {
			if newHMAC := s.keys.IBANHMAC(*in.IBAN); newHMAC != hmac {
				if err := s.changeIBAN(ctx, tx, id, *in.IBAN, newHMAC, sealed, oldSealed, in.AllowDuplicate, sub, at); err != nil {
					return err
				}
			}
		}
		out, err = mandate(ctx, tx, id)
		return err
	})
	return out, err
}

func (s *Store) changeIBAN(ctx context.Context, tx *sql.Tx, id, iban, hmac string, sealed, oldSealed []byte, allowDuplicate bool, sub, at string) error {
	if !allowDuplicate {
		if err := checkIBANFree(ctx, tx, hmac, id); err != nil {
			return err
		}
	}
	if oldSealed == nil {
		cur, err := s.keys.Open(id, sealed)
		if err != nil {
			s.keyChanged()
			return ErrKeyChanged
		}
		oldSealed = s.keys.SealOld(id, cur)
	}
	_, err := tx.ExecContext(ctx, `UPDATE mandates SET iban_enc = ?, iban_hmac = ?, iban_head = ?, iban_last4 = ?, old_iban_enc = ?,
			amend_smnda = 1, iban_changed_on = ?, iban_changed_at = ?, updated_by_sub = ?, updated_at = ? WHERE id = ?`,
		s.keys.Seal(id, iban), hmac, iban[:4], iban[len(iban)-4:], oldSealed, s.today().Format(dateLayout), at, sub, at, id)
	if err != nil {
		return fmt.Errorf("store: change iban: %w", err)
	}
	return s.audit(ctx, tx, &sub, AuditMandateChanged, id, detailIBAN)
}

// RevokeMandate ends the active mandate id as revoked on the day on
// (from signed_on to today), by the account sub: retain_until is
// MandateRetainUntil, MANDATE_CHANGED REVOKED. Its payers keep the
// reference; the collection skips them (B3a). The same way blocks a
// mandate the account holder no longer wants collected from.
func (s *Store) RevokeMandate(ctx context.Context, id, on, sub string) (Mandate, error) {
	if err := s.CheckKey(KeyForMandateWrite); err != nil {
		return Mandate{}, err
	}
	day, ok := parseDate(on)
	if !ok || day.After(s.today()) {
		return Mandate{}, invalid("on")
	}
	var out Mandate
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var ended bool
		var signedOn string
		var lastS *string
		err := tx.QueryRowContext(ctx, `SELECT ended_on IS NOT NULL, signed_on, last_collected_on FROM mandates WHERE id = ?`, id).
			Scan(&ended, &signedOn, &lastS)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: mandate: %w", err)
		}
		if ended {
			return ErrMandateEnded
		}
		if on < signedOn {
			return invalid("on")
		}
		var last *time.Time
		if lastS != nil {
			d, ok := parseDate(*lastS)
			if !ok {
				return errors.New("store: revoke mandate: last_collected_on is not a date")
			}
			last = &d
		}
		_, err = tx.ExecContext(ctx, `UPDATE mandates SET status = ?, ended_on = ?, retain_until = ?, updated_by_sub = ?, updated_at = ? WHERE id = ?`,
			mandateStatusRevok, on, MandateRetainUntil(last, &day), sub, formatTime(s.now()), id)
		if err != nil {
			return fmt.Errorf("store: revoke mandate: %w", err)
		}
		if err := s.audit(ctx, tx, &sub, AuditMandateChanged, id, detailRevoked); err != nil {
			return err
		}
		out, err = mandate(ctx, tx, id)
		return err
	})
	return out, err
}

// ExpireMandates ends every active mandate whose MandateExpiresOn lies
// before today: EXPIRED, ended_on the day after it, retain_until
// MandateRetainUntil, MANDATE_CHANGED EXPIRED by the module (sub NULL).
// It returns how many expired.
func (s *Store) ExpireMandates(ctx context.Context) (int, error) {
	today := s.today()
	n := 0
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id, signed_on, last_collected_on FROM mandates WHERE ended_on IS NULL ORDER BY id`)
		if err != nil {
			return fmt.Errorf("store: expire mandates: %w", err)
		}
		type expiry struct {
			id   string
			last *time.Time
			end  time.Time
		}
		var list []expiry
		for rows.Next() {
			var id, signed string
			var lastS *string
			if err := rows.Scan(&id, &signed, &lastS); err != nil {
				rows.Close()
				return fmt.Errorf("store: expire mandates: %w", err)
			}
			exp, err := expiresOn(signed, lastS)
			if err != nil {
				rows.Close()
				return err
			}
			if !exp.Before(today) {
				continue
			}
			e := expiry{id: id, end: exp.AddDate(0, 0, 1)}
			if lastS != nil {
				d, _ := parseDate(*lastS) // checked by expiresOn
				e.last = &d
			}
			list = append(list, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: expire mandates: %w", err)
		}
		at := formatTime(s.now())
		for _, e := range list {
			_, err := tx.ExecContext(ctx, `UPDATE mandates SET status = ?, ended_on = ?, retain_until = ?, updated_at = ? WHERE id = ?`,
				mandateStatusExp, e.end.Format(dateLayout), MandateRetainUntil(e.last, &e.end), at, e.id)
			if err != nil {
				return fmt.Errorf("store: expire mandate: %w", err)
			}
			if err := s.audit(ctx, tx, nil, AuditMandateChanged, e.id, detailExpired); err != nil {
				return err
			}
		}
		n = len(list)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}
