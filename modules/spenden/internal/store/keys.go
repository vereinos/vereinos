package store

import (
	"context"
	"crypto/hmac"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/vereinos/vereinos/sdk/vosdatakey"
)

// KeyCheckInfo is the purpose of the key check (HKDF info); every module
// has its own (sdk/datenschluessel.md).
const KeyCheckInfo = "spenden key check v1"

// keyCheckText is what the key check signs.
const keyCheckText = "vereinos spenden key check v1"

// The purposes (HKDF info) of the data key besides the key check.
const (
	// AddressKeyInfo seals the addresses of external donors.
	AddressKeyInfo = "spenden donor address enc v1"
	// MatchKeyInfo signs NormalizeMatch for donors.match_hmac.
	MatchKeyInfo = "spenden donor match v1"
	// ReceiptKeyInfo seals the copies of receipts and their recipients.
	ReceiptKeyInfo = "spenden receipt enc v1"
	// InKindKeyInfo seals the details of gifts in kind (S3).
	InKindKeyInfo = "spenden in kind enc v1"
)

var (
	// ErrKeyUnavailable means the module has no data key.
	ErrKeyUnavailable = errors.New("store: data key unavailable")
	// ErrKeyChanged means the data key differs from the one of the first
	// start, or a sealed value does not open with it.
	ErrKeyChanged = errors.New("store: data key changed")
)

// KeyState says whether the data key is the one the module started with.
// Only KeyOK seals, opens and signs: external donors need it, S2a locks
// receipts on anything else.
type KeyState string

const (
	// KeyOK: the key matches settings.key_check.
	KeyOK KeyState = "ok"
	// KeyUnavailable: there is no valid key file.
	KeyUnavailable KeyState = "key_unavailable"
	// KeyChanged: the key is not the one of settings.key_check (another
	// core.key).
	KeyChanged KeyState = "key_changed"
)

// KeyState returns the state of the data key at the start.
func (s *Store) KeyState() KeyState { return s.keyState }

// CheckKey is ErrKeyUnavailable or ErrKeyChanged unless the state of the
// data key is KeyOK.
func (s *Store) CheckKey() error {
	switch s.keyState {
	case KeyOK:
		return nil
	case KeyUnavailable:
		return ErrKeyUnavailable
	default:
		return ErrKeyChanged
	}
}

// initKey sets the state of the data key at the start: without a key
// KeyUnavailable; without a key check yet it writes the check of key
// (KeyOK); a check that differs is KeyChanged.
func initKey(ctx context.Context, db *sql.DB, key *vosdatakey.Key) (KeyState, error) {
	if key == nil {
		return KeyUnavailable, nil
	}
	want := key.Check(KeyCheckInfo, keyCheckText)
	var check sql.NullString
	err := inTx(ctx, db, func(tx *sql.Tx) error {
		if err := ensureSettings(ctx, tx); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT key_check FROM settings WHERE id = 1`).Scan(&check); err != nil {
			return fmt.Errorf("store: key check: %w", err)
		}
		if check.Valid {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE settings SET key_check = ? WHERE id = 1`, want); err != nil {
			return fmt.Errorf("store: write key check: %w", err)
		}
		check = sql.NullString{String: want, Valid: true}
		return nil
	})
	if err != nil {
		return "", err
	}
	if !hmac.Equal([]byte(check.String), []byte(want)) {
		return KeyChanged, nil
	}
	return KeyOK, nil
}

// marker is the restore marker as read: set false without a restore;
// broken true when the file cannot be read or holds no time.
type marker struct {
	at          time.Time
	set, broken bool
}

// readMarker reads the restore marker afresh (sdk/datenschluessel.md):
// empty is no restore, a line RFC 3339 the time of the data, anything
// else (a missing file too) broken. Without a file configured there is
// no marker. The content never goes into an error.
func (s *Store) readMarker() marker {
	if s.restoredAtFile == "" {
		return marker{}
	}
	raw, err := os.ReadFile(s.restoredAtFile)
	if err != nil || len(raw) > 128 {
		return marker{broken: true}
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return marker{}
	}
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return marker{broken: true}
	}
	return marker{at: at.UTC(), set: true}
}

// pending reports whether m is newer than the confirmed time ack (nil:
// never confirmed); a broken marker is always pending (fail closed).
func (m marker) pending(ack *string) bool {
	switch {
	case m.broken:
		return true
	case !m.set:
		return false
	case ack == nil:
		return true
	}
	confirmed, err := time.Parse(time.RFC3339, *ack)
	return err != nil || m.at.After(confirmed)
}

// RestoreLocked reports whether the data were restored from a backup
// after the last confirmation (settings.restore_ack, AckRestore): receipts
// wait for it, entering donations does not.
func (s *Store) RestoreLocked(ctx context.Context) (bool, error) {
	return s.restoreLocked(ctx, s.db)
}

func (s *Store) restoreLocked(ctx context.Context, q querier) (bool, error) {
	var ack *string
	err := q.QueryRowContext(ctx, `SELECT restore_ack FROM settings WHERE id = 1`).Scan(&ack)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("store: restore ack: %w", err)
	}
	return s.readMarker().pending(ack), nil
}

// RestoredAt is the time of the data after the last restore (the marker),
// nil without one or when it is unreadable.
func (s *Store) RestoredAt() *string {
	m := s.readMarker()
	if !m.set {
		return nil
	}
	at := m.at.Format(time.RFC3339Nano)
	return &at
}
