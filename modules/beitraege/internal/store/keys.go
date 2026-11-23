package store

import (
	"context"
	"crypto/hmac"
	"database/sql"
	"errors"
	"fmt"
)

// KeyState says whether the data key opens the IBANs of the database.
type KeyState int32

const (
	// KeyOK: the key matches settings.key_check.
	KeyOK KeyState = iota
	// KeyUnavailable: there is no valid key file. Mandates can be read
	// but not written; charges go on.
	KeyUnavailable
	// KeyChanged: the key is not the one the IBANs were sealed with
	// (another core.key). Creating and assigning mandates, showing an
	// IBAN and charge runs stop until the old core.key is back.
	KeyChanged
)

func (k KeyState) String() string {
	switch k {
	case KeyOK:
		return "ok"
	case KeyUnavailable:
		return "key_unavailable"
	default:
		return "key_changed"
	}
}

var (
	// ErrKeyUnavailable means the module has no data key.
	ErrKeyUnavailable = errors.New("store: data key unavailable")
	// ErrKeyChanged means the data key differs from the one the IBANs
	// were sealed with.
	ErrKeyChanged = errors.New("store: data key changed")
)

// KeyUse is what an operation needs of the data key.
type KeyUse int

const (
	// KeyForMandateWrite writes mandates without opening an IBAN (DELETE):
	// only a missing key stops it.
	KeyForMandateWrite KeyUse = iota
	// KeyForIBAN seals or opens an IBAN or assigns payers to a mandate: a
	// missing or changed key stops it.
	KeyForIBAN
	// KeyForCharges is a charge run: only a changed key stops it.
	KeyForCharges
)

// KeyState returns the state of the data key.
func (s *Store) KeyState() KeyState { return KeyState(s.keyState.Load()) }

// CheckKey is ErrKeyUnavailable or ErrKeyChanged when the state of the
// data key does not allow use, else nil.
func (s *Store) CheckKey(use KeyUse) error {
	switch st := s.KeyState(); {
	case st == KeyUnavailable && use != KeyForCharges:
		return ErrKeyUnavailable
	case st == KeyChanged && use != KeyForMandateWrite:
		return ErrKeyChanged
	}
	return nil
}

// keyChanged marks the key as changed after an IBAN did not open.
func (s *Store) keyChanged() {
	s.keyState.Store(int32(KeyChanged))
}

// initKey sets the state of the data key at the start. Without a key
// check yet and without mandates it writes the check of this key; with
// mandates but no check, a check that differs or an IBAN that does not
// open, the key has changed.
func (s *Store) initKey(ctx context.Context) error {
	if s.keys == nil {
		s.keyState.Store(int32(KeyUnavailable))
		return nil
	}
	var check sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT key_check FROM settings WHERE id = 1`).Scan(&check)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: key check: %w", err)
	}
	var id string
	var sealed []byte
	err = s.db.QueryRowContext(ctx, `SELECT id, iban_enc FROM mandates ORDER BY created_at DESC, id LIMIT 1`).Scan(&id, &sealed)
	hasMandate := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: key check: %w", err)
	}
	want := s.keys.Check()
	switch {
	case !check.Valid && !hasMandate:
		d := DefaultSettings
		_, err := s.db.ExecContext(ctx, `INSERT INTO settings (id, proration, lead_days, prenotice_days, key_check) VALUES (1, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET key_check = excluded.key_check WHERE settings.key_check IS NULL`,
			d.Proration, d.LeadDays, d.PrenoticeDays, want)
		if err != nil {
			return fmt.Errorf("store: write key check: %w", err)
		}
		s.keyState.Store(int32(KeyOK))
	case !check.Valid || !hmac.Equal([]byte(check.String), []byte(want)):
		s.keyState.Store(int32(KeyChanged))
	default:
		s.keyState.Store(int32(KeyOK))
		if hasMandate {
			if _, err := s.keys.Open(id, sealed); err != nil {
				s.keyChanged()
			}
		}
	}
	return nil
}
