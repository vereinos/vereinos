package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// checkCash checks, in the transaction q, the cash box account from the
// day from to the last day with entries of its year: the opening balance
// of the year (0 without one) plus every income and minus every expense
// up to the end of a day must not be below 0. It returns the first such
// day, nil when there is none or the account is a bank account (it may
// go below 0). Later years have an opening balance of their own and are
// not checked.
func checkCash(ctx context.Context, q querier, account, from string) (*CashNegativeError, error) {
	var kind string
	var opening int64
	year := from[:4]
	err := q.QueryRowContext(ctx, `SELECT a.kind, coalesce(o.amount_cents, 0) FROM accounts a
		LEFT JOIN opening_balances o ON o.account_id = a.id AND o.year = CAST(?2 AS INTEGER) WHERE a.id = ?1`, account, year).Scan(&kind, &opening)
	if err != nil {
		return nil, fmt.Errorf("store: cash balance: %w", err)
	}
	if kind != KindCash {
		return nil, nil
	}
	day, err := firstNegativeDay(ctx, q, account, year, opening, from)
	if err != nil || day == "" {
		return nil, err
	}
	return &CashNegativeError{AccountID: account, Day: day}, nil
}

// firstNegativeDay is the first day from from on whose end the entries of
// account in year (YYYY) put opening below 0, "" when there is none.
func firstNegativeDay(ctx context.Context, q querier, account, year string, opening int64, from string) (string, error) {
	rows, err := q.QueryContext(ctx, `SELECT booked_on, sum(CASE WHEN kind IN ('IN', 'TRANSFER_IN', 'TAKINGS') THEN amount_cents ELSE -amount_cents END)
		FROM entries WHERE account_id = ? AND year = CAST(? AS INTEGER) GROUP BY booked_on ORDER BY booked_on`, account, year)
	if err != nil {
		return "", fmt.Errorf("store: cash balance: %w", err)
	}
	defer rows.Close()
	balance := opening
	for rows.Next() {
		var day string
		var delta int64
		if err := rows.Scan(&day, &delta); err != nil {
			return "", fmt.Errorf("store: cash balance: %w", err)
		}
		balance += delta
		if balance < 0 && day >= from {
			return day, nil
		}
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("store: cash balance: %w", err)
	}
	return "", nil
}

// checkRestore is ErrRestoreUnconfirmed while a restore waits for its
// confirmation (also with a broken marker: fail closed).
func (s *Store) checkRestore(ctx context.Context, q querier) error {
	pending, err := s.restorePending(ctx, q)
	if err != nil {
		return err
	}
	if pending {
		return ErrRestoreUnconfirmed
	}
	return nil
}

func (s *Store) restorePending(ctx context.Context, q querier) (bool, error) {
	var ack *string
	err := q.QueryRowContext(ctx, `SELECT restore_ack FROM settings WHERE id = 1`).Scan(&ack)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("store: restore ack: %w", err)
	}
	return s.readMarker().pending(ack), nil
}
