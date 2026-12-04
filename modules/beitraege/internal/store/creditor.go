package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Limits of the creditor data.
const (
	MaxCreditorNameLen    = 70
	MaxCreditorAddressLen = 140
	MaxCreditorAddrLines  = 3
	minCreditorIDLen      = 8
	maxCreditorIDLen      = 35
	creditorIDLenDE       = 18
)

// ErrCreditorMissing means the club has no creditor identifier yet.
var ErrCreditorMissing = errors.New("store: creditor missing")

// ValidCreditorID returns the SEPA creditor identifier id in capitals
// without spaces if its check digits are right: ISO 7064 Mod 97-10 over
// the national identifier, the country code and "00", without the
// creditor business code (positions 5–7). A German one has 18
// characters, any other 8–35. No error holds the input.
func ValidCreditorID(id string) (string, error) {
	s := strings.ToUpper(strings.ReplaceAll(id, " ", ""))
	if len(s) < minCreditorIDLen || len(s) > maxCreditorIDLen || (strings.HasPrefix(s, "DE") && len(s) != creditorIDLenDE) {
		return "", invalid("creditor_id")
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter, digit := c >= 'A' && c <= 'Z', c >= '0' && c <= '9'
		if (i < 2 && !letter) || (i >= 2 && i < 4 && !digit) || (!letter && !digit) {
			return "", invalid("creditor_id")
		}
	}
	// The national identifier, then country and check digits, as an IBAN
	// moves its first four characters to the end.
	if !ibanChecksum(s[:4] + s[7:]) {
		return "", invalid("creditor_id")
	}
	return s, nil
}

// Creditor is what PUT /api/settings/creditor takes.
type Creditor struct {
	Name       string
	Address    string
	CreditorID string
	IBAN       string
}

// CreditorView is the creditor as GET /api/settings shows it: the IBAN
// masked.
type CreditorView struct {
	Name       string `json:"name"`
	Address    string `json:"address"`
	CreditorID string `json:"creditor_id"`
	IBAN       string `json:"iban"`
	ChangedAt  string `json:"changed_at"`
}

// validAddress is 1–MaxCreditorAddressLen characters in at most
// MaxCreditorAddrLines lines, each a text without control characters.
func validAddress(s string) bool {
	if !validText(strings.ReplaceAll(s, "\n", " "), MaxCreditorAddressLen) {
		return false
	}
	lines := strings.Split(s, "\n")
	if len(lines) > MaxCreditorAddrLines {
		return false
	}
	for _, l := range lines {
		if !validText(l, MaxCreditorAddressLen) {
			return false
		}
	}
	return true
}

// Validate checks c and puts creditor ID and IBAN in their electronic
// form; no error holds either.
func (c *Creditor) Validate() error {
	switch {
	case !ValidCreditorName(c.Name):
		return invalid("name")
	case !validAddress(c.Address):
		return invalid("address")
	}
	id, err := ValidCreditorID(c.CreditorID)
	if err != nil {
		return err
	}
	iban, err := ValidIBAN(c.IBAN)
	if err != nil {
		return err
	}
	c.CreditorID, c.IBAN = id, iban
	return nil
}

// Creditor returns the creditor data of the club, nil without.
func (s *Store) Creditor(ctx context.Context) (*CreditorView, error) {
	return creditorView(ctx, s.db)
}

func creditorView(ctx context.Context, q querier) (*CreditorView, error) {
	var v CreditorView
	var id sql.NullString
	var name, addr, head, last4, at sql.NullString
	err := q.QueryRowContext(ctx, `SELECT creditor_id, creditor_name, creditor_address, creditor_iban_head, creditor_iban_last4, creditor_changed_at
		FROM settings WHERE id = 1`).Scan(&id, &name, &addr, &head, &last4, &at)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !id.Valid {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: creditor: %w", err)
	}
	v.CreditorID, v.Name, v.Address, v.IBAN, v.ChangedAt = id.String, name.String, addr.String, maskIBAN(head.String, last4.String), at.String
	return &v, nil
}

// PutCreditor saves the creditor data of the club, by the account sub,
// and writes CREDITOR_CHANGED CREATED or CHANGED. A new creditor ID is
// noted at every active mandate that has no old one noted yet
// (amend_old_creditor_id, MANDATE_CHANGED CREDITOR): the next collection
// reports the change. Where the old one noted is the new ID, it is
// cleared.
func (s *Store) PutCreditor(ctx context.Context, in Creditor, sub string) (*CreditorView, error) {
	if err := s.CheckKey(KeyForIBAN); err != nil {
		return nil, err
	}
	if err := in.Validate(); err != nil {
		return nil, err
	}
	var out *CreditorView
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		d := DefaultSettings
		if _, err := tx.ExecContext(ctx, `INSERT INTO settings (id, proration, lead_days, prenotice_days) VALUES (1, ?, ?, ?)
			ON CONFLICT (id) DO NOTHING`, d.Proration, d.LeadDays, d.PrenoticeDays); err != nil {
			return fmt.Errorf("store: settings: %w", err)
		}
		var old sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT creditor_id FROM settings WHERE id = 1`).Scan(&old); err != nil {
			return fmt.Errorf("store: creditor: %w", err)
		}
		_, err := tx.ExecContext(ctx, `UPDATE settings SET creditor_name = ?, creditor_address = ?, creditor_id = ?, creditor_iban_enc = ?,
				creditor_iban_head = ?, creditor_iban_last4 = ?, creditor_changed_by_sub = ?, creditor_changed_at = ? WHERE id = 1`,
			in.Name, in.Address, in.CreditorID, s.keys.SealCreditor(in.IBAN), in.IBAN[:4], in.IBAN[len(in.IBAN)-4:], sub, formatTime(s.now()))
		if err != nil {
			return fmt.Errorf("store: put creditor: %w", err)
		}
		detail := detailCreated
		if old.Valid {
			detail = detailChanged
		}
		if err := s.audit(ctx, tx, &sub, AuditCreditorChanged, "", detail); err != nil {
			return err
		}
		if old.Valid && old.String != in.CreditorID {
			if err := s.noteOldCreditor(ctx, tx, old.String, sub); err != nil {
				return err
			}
			// Back to the ID the bank knows (A → B → A): nothing to report.
			if _, err := tx.ExecContext(ctx, `UPDATE mandates SET amend_old_creditor_id = NULL, updated_by_sub = ?, updated_at = ?
				WHERE amend_old_creditor_id = ?`, sub, formatTime(s.now()), in.CreditorID); err != nil {
				return fmt.Errorf("store: clear old creditor: %w", err)
			}
		}
		out, err = creditorView(ctx, tx)
		return err
	})
	return out, err
}

// noteOldCreditor sets amend_old_creditor_id of every active mandate
// that has none yet to old.
func (s *Store) noteOldCreditor(ctx context.Context, tx *sql.Tx, old, sub string) error {
	rows, err := tx.QueryContext(ctx, `UPDATE mandates SET amend_old_creditor_id = ?, updated_by_sub = ?, updated_at = ?
		WHERE ended_on IS NULL AND amend_old_creditor_id IS NULL RETURNING id`, old, sub, formatTime(s.now()))
	if err != nil {
		return fmt.Errorf("store: note old creditor: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return fmt.Errorf("store: note old creditor: %w", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: note old creditor: %w", err)
	}
	for _, id := range ids {
		if err := s.audit(ctx, tx, &sub, AuditMandateChanged, id, detailCreditor); err != nil {
			return err
		}
	}
	return nil
}

// ValidCreditorName reports whether PutCreditor takes s as the name of
// the creditor: 1–70 characters, not only spaces, without control or
// format characters.
func ValidCreditorName(s string) bool { return validText(s, MaxCreditorNameLen) }
