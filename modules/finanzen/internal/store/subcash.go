package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
)

// MaxSubCashRoles bounds the roles assigned to one account (F3b).
const MaxSubCashRoles = 8

// ErrTooManyRoles means more than MaxSubCashRoles roles for an account.
var ErrTooManyRoles = errors.New("store: too many roles")

// SubCash is the assignment of an account to roles of the core: the
// holders of these roles keep the account with finanzen.teilkasse.
// RoleIDs are sorted.
type SubCash struct {
	AccountID string   `json:"account_id"`
	RoleIDs   []string `json:"role_ids"`
}

// CheckRoleIDs checks a list of roles for an account: each a role ID of
// the core, none twice (ErrInvalid), at most MaxSubCashRoles
// (ErrTooManyRoles).
func CheckRoleIDs(ids []string) error {
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !rolePattern.MatchString(id) || seen[id] {
			return invalid("role_ids")
		}
		seen[id] = true
	}
	if len(ids) > MaxSubCashRoles {
		return ErrTooManyRoles
	}
	return nil
}

// SubCashes returns every account with at least one role, by account ID.
func (s *Store) SubCashes(ctx context.Context) ([]SubCash, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT account_id, role_id FROM sub_cash_roles ORDER BY account_id, role_id`)
	if err != nil {
		return nil, fmt.Errorf("store: sub cash: %w", err)
	}
	defer rows.Close()
	out := []SubCash{}
	for rows.Next() {
		var account, role string
		if err := rows.Scan(&account, &role); err != nil {
			return nil, fmt.Errorf("store: sub cash: %w", err)
		}
		if n := len(out); n == 0 || out[n-1].AccountID != account {
			out = append(out, SubCash{AccountID: account})
		}
		out[len(out)-1].RoleIDs = append(out[len(out)-1].RoleIDs, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: sub cash: %w", err)
	}
	return out, nil
}

// SetSubCash replaces the roles of the account accountID by roleIDs as
// sub and writes SCOPE_CHANGED when they change. It returns the account
// and whether anything changed. An unknown account is ErrNotFound. The
// caller checks the roles at the core; they are stored as given. With
// four eyes on (read in the same transaction) a change changes nothing
// and answers ErrFourEyes: RequestSubCash asks for it then.
func (s *Store) SetSubCash(ctx context.Context, accountID string, roleIDs []string, sub string) (Account, bool, error) {
	if err := CheckRoleIDs(roleIDs); err != nil {
		return Account{}, false, err
	}
	var (
		acct    Account
		changed bool
	)
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		acct, changed, err = s.setSubCash(ctx, tx, accountID, roleIDs, sub, true)
		return err
	})
	if err != nil {
		return Account{}, false, err
	}
	return acct, changed, nil
}

// setSubCash is SetSubCash in tx for roleIDs already checked; gated false
// skips four eyes (the effect of a confirmed ACCOUNT_CHANGE).
func (s *Store) setSubCash(ctx context.Context, tx *sql.Tx, accountID string, roleIDs []string, sub string, gated bool) (Account, bool, error) {
	want := slices.Sorted(slices.Values(roleIDs))
	acct, err := readAccount(ctx, tx, accountID)
	if err != nil {
		return Account{}, false, err
	}
	have, err := subCashRoles(ctx, tx, accountID)
	if err != nil {
		return Account{}, false, err
	}
	if slices.Equal(have, want) {
		return acct, false, nil
	}
	if gated {
		if err := refuseFourEyes(ctx, tx); err != nil {
			return Account{}, false, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sub_cash_roles WHERE account_id = ?`, accountID); err != nil {
		return Account{}, false, fmt.Errorf("store: sub cash: %w", err)
	}
	for _, role := range want {
		if _, err := tx.ExecContext(ctx, `INSERT INTO sub_cash_roles (account_id, role_id) VALUES (?, ?)`, accountID, role); err != nil {
			return Account{}, false, fmt.Errorf("store: sub cash: %w", err)
		}
	}
	if err := s.audit(ctx, tx, sub, AuditScopeChanged, accountID, DetailUpdated); err != nil {
		return Account{}, false, err
	}
	return acct, true, nil
}

func subCashRoles(ctx context.Context, q querier, accountID string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT role_id FROM sub_cash_roles WHERE account_id = ? ORDER BY role_id`, accountID)
	if err != nil {
		return nil, fmt.Errorf("store: sub cash: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return nil, fmt.Errorf("store: sub cash: %w", err)
		}
		out = append(out, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: sub cash: %w", err)
	}
	return out, nil
}

// EntryAccounts returns the accounts of the entry id and, for a half of
// a transfer, of its other half; an unknown entry is ErrNotFound.
func (s *Store) EntryAccounts(ctx context.Context, id string) ([]string, error) {
	return entryAccounts(ctx, s.db, id)
}

// entryAccounts is EntryAccounts in q.
func entryAccounts(ctx context.Context, q querier, id string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT account_id FROM entries WHERE id = ?1
		OR transfer_pair_id = (SELECT transfer_pair_id FROM entries WHERE id = ?1) ORDER BY account_id`, id)
	if err != nil {
		return nil, fmt.Errorf("store: entry accounts: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var account string
		if err := rows.Scan(&account); err != nil {
			return nil, fmt.Errorf("store: entry accounts: %w", err)
		}
		out = append(out, account)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: entry accounts: %w", err)
	}
	if len(out) == 0 {
		return nil, ErrNotFound
	}
	return out, nil
}
