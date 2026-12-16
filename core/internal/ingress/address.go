package ingress

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/store"
)

// The random part of a module address: 8 characters of an alphabet
// without 0, o, 1, l and i, about 39 bits.
const (
	addressAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	addressRandLen  = 8
	// addressTries is how often a label is drawn before giving up when it
	// collides with an existing one.
	addressTries = 5
)

var (
	// ErrNoAddress means the module has no address yet.
	ErrNoAddress = errors.New("ingress: the module has no address")
	// ErrAddressCollision means every drawn label was taken.
	ErrAddressCollision = errors.New("ingress: no free module address found")
)

// randomSuffix draws the random part of a label from crypto/rand without
// modulo bias.
func randomSuffix() (string, error) {
	n := big.NewInt(int64(len(addressAlphabet)))
	var b strings.Builder
	for range addressRandLen {
		i, err := rand.Int(rand.Reader, n)
		if err != nil {
			return "", fmt.Errorf("ingress: random: %w", err)
		}
		b.WriteByte(addressAlphabet[i.Int64()])
	}
	return b.String(), nil
}

// ValidAddress reports whether label is an address of module id:
// <id>-<8 characters of the address alphabet>.
func ValidAddress(id, label string) bool {
	suffix, ok := strings.CutPrefix(label, id+"-")
	if !ok || !ValidLabel(id) || len(suffix) != addressRandLen {
		return false
	}
	for i := range len(suffix) {
		if strings.IndexByte(addressAlphabet, suffix[i]) < 0 {
			return false
		}
	}
	return true
}

// EnsureAddress returns the address label of module id and makes one if
// there is none. Calling it again returns the same label until the OIDC
// client of the module is removed.
func EnsureAddress(ctx context.Context, st *store.Store, id string) (string, error) {
	return ensureAddress(ctx, st, id, randomSuffix, time.Now())
}

func ensureAddress(ctx context.Context, st *store.Store, id string, suffix func() (string, error), now time.Time) (string, error) {
	var label string
	err := st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		label, err = ensureAddressTx(ctx, tx, id, suffix, now)
		return err
	})
	if errors.Is(err, ErrNotDNSLabel) || errors.Is(err, ErrAddressCollision) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("ingress: ensure address: %w", err)
	}
	return label, nil
}

func ensureAddressTx(ctx context.Context, tx *sql.Tx, id string, suffix func() (string, error), now time.Time) (string, error) {
	if !ValidLabel(id) {
		return "", ErrNotDNSLabel
	}
	label, err := addressTx(ctx, tx, id)
	if !errors.Is(err, ErrNoAddress) {
		return label, err
	}
	ts := now.UTC().Format(time.RFC3339)
	for range addressTries {
		s, err := suffix()
		if err != nil {
			return "", err
		}
		label := id + "-" + s
		if !ValidAddress(id, label) {
			return "", fmt.Errorf("ingress: drawn label %q is invalid", label)
		}
		// A conflict on the label is a collision; one on module_id
		// cannot happen inside this transaction after the read above.
		res, err := tx.ExecContext(ctx, `INSERT INTO module_addresses (module_id, label, created_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, id, label, ts)
		if err != nil {
			return "", err
		}
		if n, err := res.RowsAffected(); err != nil {
			return "", err
		} else if n == 1 {
			return label, nil
		}
		if label, err := addressTx(ctx, tx, id); !errors.Is(err, ErrNoAddress) {
			return label, err
		}
	}
	return "", ErrAddressCollision
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func addressTx(ctx context.Context, q querier, id string) (string, error) {
	var label string
	err := q.QueryRowContext(ctx, `SELECT label FROM module_addresses WHERE module_id = ?`, id).Scan(&label)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoAddress
	}
	return label, err
}

// Address returns the address label of module id, or ErrNoAddress.
func Address(ctx context.Context, st *store.Store, id string) (string, error) {
	label, err := addressTx(ctx, st.DB(), id)
	if err != nil && !errors.Is(err, ErrNoAddress) {
		return "", fmt.Errorf("ingress: address: %w", err)
	}
	return label, err
}

// Addresses returns the address labels of all modules by module ID.
func Addresses(ctx context.Context, st *store.Store) (map[string]string, error) {
	rows, err := st.DB().QueryContext(ctx, `SELECT module_id, label FROM module_addresses`)
	if err != nil {
		return nil, fmt.Errorf("ingress: addresses: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, label string
		if err := rows.Scan(&id, &label); err != nil {
			return nil, fmt.Errorf("ingress: addresses: %w", err)
		}
		out[id] = label
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ingress: addresses: %w", err)
	}
	return out, nil
}

// DropUnusedAddress deletes the address of module id if no OIDC client of
// that ID exists, for a registration that failed after EnsureAddress.
func DropUnusedAddress(ctx context.Context, st *store.Store, id string) error {
	if _, err := st.DB().ExecContext(ctx, `DELETE FROM module_addresses WHERE module_id = ? AND NOT EXISTS (SELECT 1 FROM oidc_clients WHERE id = ?)`, id, id); err != nil {
		return fmt.Errorf("ingress: drop address: %w", err)
	}
	return nil
}
