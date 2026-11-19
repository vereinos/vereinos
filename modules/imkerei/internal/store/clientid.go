package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

// ErrClientIDReused means a clientId came again with other content than
// the record written under it (409 client_id_reused).
var ErrClientIDReused = errors.New("store: client_id_reused")

// fingerprintOf tells a repeat of v from another request; v holds only
// strings, numbers, booleans and times.
func fingerprintOf(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// repeatOf looks for the record of table written under clientID where
// scope (a column) is scopeValue: its id if hash matches,
// ErrClientIDReused if it does not and "" if there is none. table and
// scope are constants of this package.
func repeatOf(ctx context.Context, tx *sql.Tx, table, scope, scopeValue, clientID, hash string) (string, error) {
	var id, stored string
	err := tx.QueryRowContext(ctx, `SELECT id, client_hash FROM `+table+` WHERE `+scope+` = ? AND client_id = ?`, scopeValue, clientID).
		Scan(&id, &stored)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("store: client id of %s: %w", table, err)
	case stored != hash:
		return "", ErrClientIDReused
	}
	return id, nil
}
