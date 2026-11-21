package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// MemberExport is what the module keeps about a member
// (/vos/export?subject_kind=member). It names no other member: who pays
// for the member is only "another member", and for whom the member pays
// only a count.
type MemberExport struct {
	Reductions   []MemberReductionExport `json:"reductions"`
	Payer        *PayerExport            `json:"payer"`
	PaysForCount int                     `json:"pays_for_count"`
}

// MemberReductionExport is a reduction of the member with its name and
// value.
type MemberReductionExport struct {
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	Value          int64   `json:"value"`
	ValidFrom      string  `json:"valid_from"`
	ValidTo        *string `json:"valid_to"`
	ProofCheckedOn *string `json:"proof_checked_on"`
}

// PayerExport is the payer row of the member.
type PayerExport struct {
	Method            string `json:"method"`
	PaidByOtherMember bool   `json:"paid_by_other_member"`
}

// AccountExport is what the module keeps about an account: the payer rows
// it changed last, without the members they belong to.
type AccountExport struct {
	PayersUpdated []PayerUpdateExport `json:"payers_updated"`
}

// PayerUpdateExport is a payer row last changed by the account.
type PayerUpdateExport struct {
	Method       string `json:"method"`
	PaysSelf     bool   `json:"pays_self"`
	UpdatedBySub string `json:"updated_by_sub"`
}

// ExportMember returns the data of member; an unknown member gets the
// same form, empty.
func (s *Store) ExportMember(ctx context.Context, member string) (MemberExport, error) {
	out := MemberExport{Reductions: []MemberReductionExport{}}
	rows, err := s.db.QueryContext(ctx, `SELECT r.name, r.kind, r.value, m.valid_from, m.valid_to, m.proof_checked_on
		FROM member_reductions m JOIN reductions r ON r.id = m.reduction_id WHERE m.member = ? ORDER BY m.valid_from, m.id`, member)
	if err != nil {
		return MemberExport{}, fmt.Errorf("store: export member: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var e MemberReductionExport
		if err := rows.Scan(&e.Name, &e.Kind, &e.Value, &e.ValidFrom, &e.ValidTo, &e.ProofCheckedOn); err != nil {
			return MemberExport{}, fmt.Errorf("store: export member: %w", err)
		}
		out.Reductions = append(out.Reductions, e)
	}
	if err := rows.Err(); err != nil {
		return MemberExport{}, fmt.Errorf("store: export member: %w", err)
	}
	var p PayerExport
	err = s.db.QueryRowContext(ctx, `SELECT method, payer_member IS NOT NULL FROM payers WHERE member = ?`, member).Scan(&p.Method, &p.PaidByOtherMember)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return MemberExport{}, fmt.Errorf("store: export member: %w", err)
	default:
		out.Payer = &p
	}
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM payers WHERE payer_member = ?`, member).Scan(&out.PaysForCount); err != nil {
		return MemberExport{}, fmt.Errorf("store: export member: %w", err)
	}
	return out, nil
}

// EraseMember deletes the reductions and the payer row of member and
// clears it as payer of others, who then lack a payer. It returns how
// many rows changed, for the log.
func (s *Store) EraseMember(ctx context.Context, member string) (int64, error) {
	var n int64
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		for _, q := range []string{
			`DELETE FROM member_reductions WHERE member = ?`,
			`DELETE FROM payers WHERE member = ?`,
			`UPDATE payers SET payer_member = NULL WHERE payer_member = ?`,
		} {
			res, err := tx.ExecContext(ctx, q, member)
			if err != nil {
				return fmt.Errorf("store: erase member: %w", err)
			}
			c, err := res.RowsAffected()
			if err != nil {
				return fmt.Errorf("store: erase member: %w", err)
			}
			n += c
		}
		return nil
	})
	return n, err
}

// ExportAccount returns the data of the account sub; an unknown one gets
// the same form, empty.
func (s *Store) ExportAccount(ctx context.Context, sub string) (AccountExport, error) {
	out := AccountExport{PayersUpdated: []PayerUpdateExport{}}
	rows, err := s.db.QueryContext(ctx, `SELECT method, payer_member IS NULL FROM payers WHERE updated_by_sub = ? ORDER BY rowid`, sub)
	if err != nil {
		return AccountExport{}, fmt.Errorf("store: export account: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		e := PayerUpdateExport{UpdatedBySub: sub}
		if err := rows.Scan(&e.Method, &e.PaysSelf); err != nil {
			return AccountExport{}, fmt.Errorf("store: export account: %w", err)
		}
		out.PayersUpdated = append(out.PayersUpdated, e)
	}
	if err := rows.Err(); err != nil {
		return AccountExport{}, fmt.Errorf("store: export account: %w", err)
	}
	return out, nil
}

// EraseAccount clears the account sub as the last to change payer rows.
// It returns how many rows changed, for the log.
func (s *Store) EraseAccount(ctx context.Context, sub string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE payers SET updated_by_sub = NULL WHERE updated_by_sub = ?`, sub)
	if err != nil {
		return 0, fmt.Errorf("store: erase account: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: erase account: %w", err)
	}
	return n, nil
}
