package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// Four eyes for changes of an account (F4d-vi, docs/finanzen-verfahren.md
// section 16): with four_eyes on, creating an account, deactivating or
// reactivating it, changing its cash mode, its sub cash box or its opening balance by hand
// are one ACCOUNT_CHANGE each, named by the code of the account.

// ActionAccountChange changes an account (object_id its code).
const ActionAccountChange = "ACCOUNT_CHANGE"

// The fields of an ACCOUNT_CHANGE.
const (
	FieldCreate   = "CREATE"
	FieldActive   = "ACTIVE"
	FieldCashMode = "CASH_MODE"
	FieldSubCash  = "SUB_CASH"
	FieldOpening  = "OPENING"
)

// ErrAccountChanged means the account of an ACCOUNT_CHANGE is no longer
// in the state the request showed (its check value).
var ErrAccountChanged = errors.New("store: account changed")

// maxRoleName bounds the name of a role kept in a payload.
const maxRoleName = 100

// RoleName is a role of a sub cash box with its name at the core, as an
// ACCOUNT_CHANGE of SUB_CASH shows it; the name is "" when the core did
// not know it.
type RoleName struct {
	RoleID string `json:"role_id"`
	Name   string `json:"name"`
}

// accountChangePayload is the payload of ACCOUNT_CHANGE. The order of the
// fields is fixed (reversePayload); a field the change does not use is
// null. before is the check value of the confirmation; for ACTIVE also
// balance_cents (the balance at the end of the latest fiscal year, as the
// card shows it) and open_balances (the balance of every open fiscal
// year, so an entry in an older open year counts as well).
type accountChangePayload struct {
	Action       string          `json:"action"`
	Code         string          `json:"code"`
	AccountID    *string         `json:"account_id"`
	Field        string          `json:"field"`
	Year         *int            `json:"year"`
	Before       json.RawMessage `json:"before"`
	After        json.RawMessage `json:"after"`
	BalanceCents *int64          `json:"balance_cents"`
	OpenBalances *[]YearBalance  `json:"open_balances"`
}

// YearBalance is the balance of an account at the end of an open fiscal
// year.
type YearBalance struct {
	Year         int   `json:"year"`
	BalanceCents int64 `json:"balance_cents"`
}

// payloadJSON encodes v for a payload.
func payloadJSON(v any) (json.RawMessage, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("store: account change: %w", err)
	}
	return b, nil
}

// strictJSON reads raw strictly into v; a part of a stored payload that
// does not fit is errOtherObject.
func strictJSON(raw json.RawMessage, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errOtherObject
	}
	return nil
}

// RequestCreateAccount asks for the account in as sub (field CREATE): in
// is checked as CreateAccount checks it, the creation runs in a savepoint
// that is rolled back (code_exists, too_many_accounts), then no
// ACCOUNT_CHANGE of the code may be open (ErrApprovalPending). It writes
// APPROVAL/REQUESTED. It does not read settings.four_eyes: the caller
// asks only when four eyes is on.
func (s *Store) RequestCreateAccount(ctx context.Context, in AccountInput, sub string) (Approval, error) {
	in, err := in.validate()
	if err != nil {
		return Approval{}, err
	}
	after, err := payloadJSON(in)
	if err != nil {
		return Approval{}, err
	}
	return s.requestAccountChange(ctx, sub, func(*sql.Tx) (accountChangePayload, error) {
		return accountChangePayload{Action: ActionAccountChange, Code: in.Code, Field: FieldCreate, After: after}, nil
	})
}

// RequestPatchAccount asks for the patch p of the account id as sub: it
// must deactivate or reactivate the account (ACTIVE, with its balances)
// or change its cash mode (CASH_MODE) and change nothing else (ErrInvalid with field patch); one that does neither (any
// more) is ErrAccountChanged. Same rules as RequestCreateAccount
// otherwise.
func (s *Store) RequestPatchAccount(ctx context.Context, id string, p AccountPatch, sub string) (Approval, error) {
	return s.requestAccountChange(ctx, sub, func(tx *sql.Tx) (accountChangePayload, error) {
		before, err := readAccount(ctx, tx, id)
		if err != nil {
			return accountChangePayload{}, err
		}
		after, err := patched(before, p)
		if err != nil {
			return accountChangePayload{}, err
		}
		field, err := gatedPatch(before, after)
		switch {
		case err != nil:
			return accountChangePayload{}, err
		case field == "":
			return accountChangePayload{}, ErrAccountChanged
		}
		out := accountChangePayload{Action: ActionAccountChange, Code: before.Code, AccountID: &before.ID, Field: field}
		if field == FieldActive {
			if out.BalanceCents, out.OpenBalances, err = balancesOf(ctx, tx, id); err != nil {
				return accountChangePayload{}, err
			}
			if out.Before, err = payloadJSON(before.Active); err != nil {
				return accountChangePayload{}, err
			}
			out.After, err = payloadJSON(after.Active)
			return out, err
		}
		if out.Before, err = payloadJSON(before.CashMode); err != nil {
			return accountChangePayload{}, err
		}
		out.After, err = payloadJSON(after.CashMode)
		return out, err
	})
}

// RequestSubCash asks for the roles roleIDs of the account id as sub
// (SUB_CASH); names are the names of the roles at the core, for the roles
// before and after. Roles that are already those of the account are
// ErrAccountChanged. Same rules as RequestCreateAccount otherwise.
func (s *Store) RequestSubCash(ctx context.Context, id string, roleIDs []string, names map[string]string, sub string) (Approval, error) {
	if err := CheckRoleIDs(roleIDs); err != nil {
		return Approval{}, err
	}
	want := slices.Sorted(slices.Values(roleIDs))
	return s.requestAccountChange(ctx, sub, func(tx *sql.Tx) (accountChangePayload, error) {
		a, err := readAccount(ctx, tx, id)
		if err != nil {
			return accountChangePayload{}, err
		}
		have, err := subCashRoles(ctx, tx, id)
		if err != nil {
			return accountChangePayload{}, err
		}
		if slices.Equal(have, want) {
			return accountChangePayload{}, ErrAccountChanged
		}
		out := accountChangePayload{Action: ActionAccountChange, Code: a.Code, AccountID: &a.ID, Field: FieldSubCash}
		if out.Before, err = payloadJSON(roleNames(have, names)); err != nil {
			return accountChangePayload{}, err
		}
		out.After, err = payloadJSON(roleNames(want, names))
		return out, err
	})
}

// roleNames are the sorted ids with their names, never nil.
func roleNames(ids []string, names map[string]string) []RoleName {
	out := make([]RoleName, 0, len(ids))
	for _, id := range ids {
		name, ok := text(names[id], 1, maxRoleName)
		if !ok {
			name = ""
		}
		out = append(out, RoleName{RoleID: id, Name: name})
	}
	return out
}

// RequestOpening asks for the opening balance amount of the account id in
// year as sub (OPENING): before is the balance set now, null without one.
// The setting runs in a savepoint that is rolled back, so the errors are
// those of SetOpening (opening_locked, opening_carried, year_closed); the
// same amount again is ErrAccountChanged. Same rules as
// RequestCreateAccount otherwise.
func (s *Store) RequestOpening(ctx context.Context, id string, year int, amount int64, sub string) (Approval, error) {
	return s.requestAccountChange(ctx, sub, func(tx *sql.Tx) (accountChangePayload, error) {
		a, err := readAccount(ctx, tx, id)
		if err != nil {
			return accountChangePayload{}, err
		}
		have, err := openingNow(ctx, tx, id, year)
		if err != nil {
			return accountChangePayload{}, err
		}
		if have != nil && *have == amount {
			return accountChangePayload{}, ErrAccountChanged
		}
		out := accountChangePayload{Action: ActionAccountChange, Code: a.Code, AccountID: &a.ID, Field: FieldOpening, Year: &year}
		if out.Before, err = payloadJSON(have); err != nil {
			return accountChangePayload{}, err
		}
		out.After, err = payloadJSON(amount)
		return out, err
	})
}

// requestAccountChange asks for the payload build returns as sub, in one
// immediate transaction that first lets due approvals expire: the change
// runs in a savepoint it rolls back (dryRun), so its errors are those of
// the change itself and no account, row or number stays; then
// insertApproval.
func (s *Store) requestAccountChange(ctx context.Context, sub string, build func(tx *sql.Tx) (accountChangePayload, error)) (Approval, error) {
	var out Approval
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.expireDue(ctx, tx, approvalTable); err != nil {
			return err
		}
		p, err := build(tx)
		if err != nil {
			return err
		}
		if err := dryRun(ctx, tx, func() error { return s.applyAccountChange(ctx, tx, p, sub) }); err != nil {
			return err
		}
		out, err = s.insertApproval(ctx, tx, ActionAccountChange, p.Code, p, sub)
		return err
	})
	if err != nil {
		return Approval{}, err
	}
	return out, nil
}

// applyAccountChange is the effect of p in tx as sub, after its check
// value: the account of account_id must have the code (errOtherObject),
// and its state must still be before (ErrAccountChanged). The change then
// runs with the checks of its route, without four eyes.
func (s *Store) applyAccountChange(ctx context.Context, tx *sql.Tx, p accountChangePayload, sub string) error {
	if p.Field == FieldCreate {
		var in AccountInput
		if err := strictJSON(p.After, &in); err != nil {
			return err
		}
		if p.AccountID != nil || p.Year != nil || !isNull(p.Before) || p.BalanceCents != nil || p.OpenBalances != nil || in.Code != p.Code {
			return errOtherObject
		}
		in, err := in.validate()
		if err != nil {
			return err
		}
		_, err = s.createAccount(ctx, tx, in, sub)
		return err
	}
	if p.AccountID == nil {
		return errOtherObject
	}
	a, err := readAccount(ctx, tx, *p.AccountID)
	if err != nil {
		return err
	}
	if a.Code != p.Code || (p.Year != nil) != (p.Field == FieldOpening) ||
		(p.BalanceCents != nil) != (p.Field == FieldActive) || (p.OpenBalances != nil) != (p.Field == FieldActive) {
		return errOtherObject
	}
	switch p.Field {
	case FieldActive:
		var before, after bool
		if err := strictJSON(p.Before, &before); err != nil {
			return err
		}
		if err := strictJSON(p.After, &after); err != nil {
			return err
		}
		if before == after {
			return errOtherObject
		}
		balance, open, err := balancesOf(ctx, tx, a.ID)
		if err != nil {
			return err
		}
		if a.Active != before || *balance != *p.BalanceCents || !slices.Equal(*open, *p.OpenBalances) {
			return ErrAccountChanged
		}
		_, err = s.patchAccount(ctx, tx, a.ID, AccountPatch{Active: Opt[bool]{Set: true, Value: &after}}, sub, false)
		return err
	case FieldCashMode:
		var before, after string
		if err := strictJSON(p.Before, &before); err != nil {
			return err
		}
		if err := strictJSON(p.After, &after); err != nil {
			return err
		}
		if !sameText(a.CashMode, &before) {
			return ErrAccountChanged
		}
		_, err = s.patchAccount(ctx, tx, a.ID, AccountPatch{CashMode: Opt[string]{Set: true, Value: &after}}, sub, false)
		return err
	case FieldSubCash:
		var before, after []RoleName
		if err := strictJSON(p.Before, &before); err != nil {
			return err
		}
		if err := strictJSON(p.After, &after); err != nil {
			return err
		}
		have, err := subCashRoles(ctx, tx, a.ID)
		if err != nil {
			return err
		}
		if !slices.Equal(have, roleIDs(before)) {
			return ErrAccountChanged
		}
		ids := roleIDs(after)
		if err := CheckRoleIDs(ids); err != nil {
			return err
		}
		_, _, err = s.setSubCash(ctx, tx, a.ID, ids, sub, false)
		return err
	case FieldOpening:
		var before *int64
		var after int64
		if err := strictJSON(p.Before, &before); err != nil {
			return err
		}
		if err := strictJSON(p.After, &after); err != nil {
			return err
		}
		have, err := openingNow(ctx, tx, a.ID, *p.Year)
		if err != nil {
			return err
		}
		if (have == nil) != (before == nil) || (have != nil && *have != *before) {
			return ErrAccountChanged
		}
		_, err = s.setOpening(ctx, tx, a.ID, *p.Year, after, sub, false)
		return err
	}
	return errOtherObject
}

// isNull reports whether a part of a payload is null.
func isNull(raw json.RawMessage) bool { return len(raw) == 0 || string(raw) == "null" }

// roleIDs are the ids of roles, in their order (sorted in a payload).
func roleIDs(roles []RoleName) []string {
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		out = append(out, r.RoleID)
	}
	return out
}

// openingNow is the opening balance of the account in year, of any
// source; nil without one.
func openingNow(ctx context.Context, q querier, id string, year int) (*int64, error) {
	var cents int64
	err := q.QueryRowContext(ctx, `SELECT amount_cents FROM opening_balances WHERE account_id = ? AND year = ?`, id, year).Scan(&cents)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("store: opening: %w", err)
	}
	return &cents, nil
}

// balancesOf are the check values of an ACTIVE change of the account:
// its balance at the end of the latest fiscal year (0 without one) and
// its balance at the end of every open fiscal year, oldest first.
func balancesOf(ctx context.Context, q querier, id string) (*int64, *[]YearBalance, error) {
	var latest sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT max(year) FROM fiscal_years`).Scan(&latest); err != nil {
		return nil, nil, fmt.Errorf("store: account balance: %w", err)
	}
	rows, err := q.QueryContext(ctx, `SELECT year FROM fiscal_years WHERE state = ? ORDER BY year`, YearOpen)
	if err != nil {
		return nil, nil, fmt.Errorf("store: account balance: %w", err)
	}
	var years []int
	for rows.Next() {
		var y int
		if err := rows.Scan(&y); err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("store: account balance: %w", err)
		}
		years = append(years, y)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, nil, fmt.Errorf("store: account balance: %w", err)
	}
	var balance int64
	if latest.Valid {
		if balance, err = yearEndBalance(ctx, q, id, int(latest.Int64)); err != nil {
			return nil, nil, err
		}
	}
	open := make([]YearBalance, 0, len(years))
	for _, y := range years {
		b, err := yearEndBalance(ctx, q, id, y)
		if err != nil {
			return nil, nil, err
		}
		open = append(open, YearBalance{Year: y, BalanceCents: b})
	}
	return &balance, &open, nil
}

// yearEndBalance is the balance of the account at the end of year: its
// opening balance and every entry of the year, as the balances of the
// overview.
func yearEndBalance(ctx context.Context, q querier, id string, year int) (int64, error) {
	opening, err := openingOf(ctx, q, id, year)
	if err != nil {
		return 0, err
	}
	sums, err := sideSums(ctx, q, id, year, "")
	if err != nil {
		return 0, err
	}
	return sums.balance(opening), nil
}

// AccountChange is the field and the account of an ACCOUNT_CHANGE, ""
// for another action or before the account exists (CREATE).
func (a Approval) AccountChange() (field, accountID string) {
	if a.Action != ActionAccountChange {
		return "", ""
	}
	var p struct {
		Field     string  `json:"field"`
		AccountID *string `json:"account_id"`
	}
	if err := json.Unmarshal(a.Payload, &p); err != nil {
		return "", ""
	}
	if p.AccountID != nil {
		accountID = *p.AccountID
	}
	return p.Field, accountID
}
