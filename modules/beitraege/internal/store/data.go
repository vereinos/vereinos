package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Settings are the settings of the club for fees (row id=1). Without a row
// the defaults apply.
type Settings struct {
	// Proration is FULL, MONTHS or NEXT (E4).
	Proration     string  `json:"proration"`
	LeadDays      int     `json:"lead_days"`
	PrenoticeDays int     `json:"prenotice_days"`
	MandatePrefix *string `json:"mandate_prefix"`
}

// DefaultSettings apply until someone saves settings.
var DefaultSettings = Settings{Proration: "MONTHS", LeadDays: 2, PrenoticeDays: 14}

// FeeRate is the amount and period of a fee type of the core from a day
// on.
type FeeRate struct {
	ID            string `json:"id"`
	FeeTypeID     string `json:"fee_type_id"`
	ValidFrom     string `json:"valid_from"`
	AmountCents   int64  `json:"amount_cents"`
	PeriodKind    string `json:"period_kind"`
	DueOffsetDays int    `json:"due_offset_days"`
}

// Reduction is a named reduction of the fee.
type Reduction struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is PERCENT (Value 1–100) or FIXED (Value in cents).
	Kind       string `json:"kind"`
	Value      int64  `json:"value"`
	NeedsProof bool   `json:"needs_proof"`
}

// MemberReduction is a reduction of a member for a time; ValidTo nil is
// open.
type MemberReduction struct {
	ID             string  `json:"id"`
	Member         string  `json:"member"`
	ReductionID    string  `json:"reduction_id"`
	ValidFrom      string  `json:"valid_from"`
	ValidTo        *string `json:"valid_to"`
	ProofCheckedOn *string `json:"proof_checked_on"`
}

// Payer says who pays the fees of a member: PayerMember nil is the member
// themselves.
type Payer struct {
	Member      string  `json:"member"`
	PayerMember *string `json:"payer_member"`
	Method      string  `json:"method"`
	// MandateID is the mandate the fees are collected through; only
	// POST /api/mandates and PUT /api/mandates/{id}/payers set it.
	MandateID    *string `json:"mandate_id"`
	UpdatedBySub *string `json:"updated_by_sub"`
}

// Settings returns the saved settings or the defaults.
func (s *Store) Settings(ctx context.Context) (Settings, error) {
	return settings(ctx, s.db)
}

func settings(ctx context.Context, q querier) (Settings, error) {
	var out Settings
	err := q.QueryRowContext(ctx, `SELECT proration, lead_days, prenotice_days, mandate_prefix FROM settings WHERE id = 1`).
		Scan(&out.Proration, &out.LeadDays, &out.PrenoticeDays, &out.MandatePrefix)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultSettings, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("store: settings: %w", err)
	}
	return out, nil
}

// PutSettings saves in and notes when (saved_at, a step of the setup).
func (s *Store) PutSettings(ctx context.Context, in Settings) error {
	if err := in.Validate(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (id, proration, lead_days, prenotice_days, mandate_prefix, saved_at) VALUES (1, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET proration = excluded.proration, lead_days = excluded.lead_days,
			prenotice_days = excluded.prenotice_days, mandate_prefix = excluded.mandate_prefix, saved_at = excluded.saved_at`,
		in.Proration, in.LeadDays, in.PrenoticeDays, in.MandatePrefix, formatTime(s.now()))
	if err != nil {
		return fmt.Errorf("store: put settings: %w", err)
	}
	return nil
}

// FeeRates returns every fee rate by fee type and start.
func (s *Store) FeeRates(ctx context.Context) ([]FeeRate, error) {
	return feeRates(ctx, s.db)
}

func feeRates(ctx context.Context, q querier) ([]FeeRate, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, fee_type_id, valid_from, amount_cents, period_kind, due_offset_days
		FROM fee_rates ORDER BY fee_type_id, valid_from`)
	if err != nil {
		return nil, fmt.Errorf("store: fee rates: %w", err)
	}
	defer rows.Close()
	out := []FeeRate{}
	for rows.Next() {
		var r FeeRate
		if err := rows.Scan(&r.ID, &r.FeeTypeID, &r.ValidFrom, &r.AmountCents, &r.PeriodKind, &r.DueOffsetDays); err != nil {
			return nil, fmt.Errorf("store: fee rates: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CurrentRates returns per fee type the rate that applies today in the
// time zone of the club: the one with the latest start on or before
// today. Fee types whose rates all start later are missing.
func (s *Store) CurrentRates(ctx context.Context) (map[string]FeeRate, error) {
	rates, err := feeRates(ctx, s.db)
	if err != nil {
		return nil, err
	}
	today := s.today().Format(dateLayout)
	out := map[string]FeeRate{}
	// By fee type and start: a later start of the same fee type wins.
	for _, r := range rates {
		if r.ValidFrom <= today {
			out[r.FeeTypeID] = r
		}
	}
	return out, nil
}

// CreateFeeRate stores r under a new ID; ErrConflict if the fee type has a
// rate from the same day.
func (s *Store) CreateFeeRate(ctx context.Context, r FeeRate) (FeeRate, error) {
	r.ID = s.newID()
	return r, s.saveFeeRate(ctx, r, true)
}

// UpdateFeeRate replaces the fee rate r.ID.
func (s *Store) UpdateFeeRate(ctx context.Context, r FeeRate) (FeeRate, error) {
	return r, s.saveFeeRate(ctx, r, false)
}

func (s *Store) saveFeeRate(ctx context.Context, r FeeRate, create bool) error {
	if err := r.Validate(); err != nil {
		return err
	}
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if !create {
			if err := mustExist(ctx, tx, `SELECT 1 FROM fee_rates WHERE id = ?`, r.ID); err != nil {
				return err
			}
		}
		dup, err := exists(ctx, tx, `SELECT 1 FROM fee_rates WHERE fee_type_id = ? AND valid_from = ? AND id <> ?`, r.FeeTypeID, r.ValidFrom, r.ID)
		if err != nil {
			return err
		}
		if dup {
			return ErrConflict
		}
		if create {
			_, err = tx.ExecContext(ctx, `INSERT INTO fee_rates (id, fee_type_id, valid_from, amount_cents, period_kind, due_offset_days)
				VALUES (?, ?, ?, ?, ?, ?)`, r.ID, r.FeeTypeID, r.ValidFrom, r.AmountCents, r.PeriodKind, r.DueOffsetDays)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE fee_rates SET fee_type_id = ?, valid_from = ?, amount_cents = ?, period_kind = ?, due_offset_days = ?
				WHERE id = ?`, r.FeeTypeID, r.ValidFrom, r.AmountCents, r.PeriodKind, r.DueOffsetDays, r.ID)
		}
		if err != nil {
			return fmt.Errorf("store: save fee rate: %w", err)
		}
		return nil
	})
}

// DeleteFeeRate deletes the fee rate id.
func (s *Store) DeleteFeeRate(ctx context.Context, id string) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM fee_rates WHERE id = ?`, id))
}

// Reductions returns every reduction by name.
func (s *Store) Reductions(ctx context.Context) ([]Reduction, error) {
	return reductions(ctx, s.db)
}

func reductions(ctx context.Context, q querier) ([]Reduction, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name, kind, value, needs_proof FROM reductions ORDER BY name, id`)
	if err != nil {
		return nil, fmt.Errorf("store: reductions: %w", err)
	}
	defer rows.Close()
	out := []Reduction{}
	for rows.Next() {
		var r Reduction
		if err := rows.Scan(&r.ID, &r.Name, &r.Kind, &r.Value, &r.NeedsProof); err != nil {
			return nil, fmt.Errorf("store: reductions: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateReduction stores r under a new ID.
func (s *Store) CreateReduction(ctx context.Context, r Reduction) (Reduction, error) {
	if err := r.Validate(); err != nil {
		return Reduction{}, err
	}
	r.ID = s.newID()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO reductions (id, name, kind, value, needs_proof) VALUES (?, ?, ?, ?, ?)`,
		r.ID, r.Name, r.Kind, r.Value, r.NeedsProof); err != nil {
		return Reduction{}, fmt.Errorf("store: create reduction: %w", err)
	}
	return r, nil
}

// UpdateReduction replaces the reduction r.ID. Taking needs_proof away is
// ErrInUse while a member has a checked proof for it.
func (s *Store) UpdateReduction(ctx context.Context, r Reduction) (Reduction, error) {
	if err := r.Validate(); err != nil {
		return Reduction{}, err
	}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := mustExist(ctx, tx, `SELECT 1 FROM reductions WHERE id = ?`, r.ID); err != nil {
			return err
		}
		if !r.NeedsProof {
			used, err := exists(ctx, tx, `SELECT 1 FROM member_reductions WHERE reduction_id = ? AND proof_checked_on IS NOT NULL LIMIT 1`, r.ID)
			if err != nil {
				return err
			}
			if used {
				return ErrInUse
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE reductions SET name = ?, kind = ?, value = ?, needs_proof = ? WHERE id = ?`,
			r.Name, r.Kind, r.Value, r.NeedsProof, r.ID)
		if err != nil {
			return fmt.Errorf("store: update reduction: %w", err)
		}
		return nil
	})
	return r, err
}

// DeleteReduction deletes the reduction id; ErrInUse while a member has
// it.
func (s *Store) DeleteReduction(ctx context.Context, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		used, err := exists(ctx, tx, `SELECT 1 FROM member_reductions WHERE reduction_id = ? LIMIT 1`, id)
		if err != nil {
			return err
		}
		if used {
			return ErrInUse
		}
		return affected(tx.ExecContext(ctx, `DELETE FROM reductions WHERE id = ?`, id))
	})
}

// MemberReductions returns the reductions of member, of every member if
// it is "", by member and start.
func (s *Store) MemberReductions(ctx context.Context, member string) ([]MemberReduction, error) {
	return memberReductions(ctx, s.db, member)
}

func memberReductions(ctx context.Context, q querier, member string) ([]MemberReduction, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, member, reduction_id, valid_from, valid_to, proof_checked_on
		FROM member_reductions WHERE ? = '' OR member = ? ORDER BY member, valid_from, id`, member, member)
	if err != nil {
		return nil, fmt.Errorf("store: member reductions: %w", err)
	}
	defer rows.Close()
	out := []MemberReduction{}
	for rows.Next() {
		var m MemberReduction
		if err := rows.Scan(&m.ID, &m.Member, &m.ReductionID, &m.ValidFrom, &m.ValidTo, &m.ProofCheckedOn); err != nil {
			return nil, fmt.Errorf("store: member reductions: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// CreateMemberReduction stores m under a new ID.
func (s *Store) CreateMemberReduction(ctx context.Context, m MemberReduction) (MemberReduction, error) {
	m.ID = s.newID()
	return m, s.saveMemberReduction(ctx, m, true)
}

// UpdateMemberReduction replaces the reduction of a member m.ID.
func (s *Store) UpdateMemberReduction(ctx context.Context, m MemberReduction) (MemberReduction, error) {
	return m, s.saveMemberReduction(ctx, m, false)
}

// saveMemberReduction checks that the reduction exists
// (ErrUnknownReduction), that a checked proof is only given for a
// reduction that needs one (ErrInvalid), and that the member has no other
// reduction at the same time (ErrOverlap): the charge keeps a copy of one
// reduction only.
func (s *Store) saveMemberReduction(ctx context.Context, m MemberReduction, create bool) error {
	if err := m.Validate(); err != nil {
		return err
	}
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if !create {
			if err := mustExist(ctx, tx, `SELECT 1 FROM member_reductions WHERE id = ?`, m.ID); err != nil {
				return err
			}
		}
		var needsProof bool
		err := tx.QueryRowContext(ctx, `SELECT needs_proof FROM reductions WHERE id = ?`, m.ReductionID).Scan(&needsProof)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnknownReduction
		}
		if err != nil {
			return fmt.Errorf("store: reduction: %w", err)
		}
		if m.ProofCheckedOn != nil && !needsProof {
			return invalid("proof_checked_on")
		}
		overlap, err := exists(ctx, tx, `SELECT 1 FROM member_reductions WHERE member = ? AND id <> ?
			AND valid_from <= coalesce(?, '9999-12-31') AND ? <= coalesce(valid_to, '9999-12-31') LIMIT 1`,
			m.Member, m.ID, m.ValidTo, m.ValidFrom)
		if err != nil {
			return err
		}
		if overlap {
			return ErrOverlap
		}
		if create {
			_, err = tx.ExecContext(ctx, `INSERT INTO member_reductions (id, member, reduction_id, valid_from, valid_to, proof_checked_on)
				VALUES (?, ?, ?, ?, ?, ?)`, m.ID, m.Member, m.ReductionID, m.ValidFrom, m.ValidTo, m.ProofCheckedOn)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE member_reductions SET member = ?, reduction_id = ?, valid_from = ?, valid_to = ?, proof_checked_on = ?
				WHERE id = ?`, m.Member, m.ReductionID, m.ValidFrom, m.ValidTo, m.ProofCheckedOn, m.ID)
		}
		if err != nil {
			return fmt.Errorf("store: save member reduction: %w", err)
		}
		return nil
	})
}

// DeleteMemberReduction deletes the reduction of a member id.
func (s *Store) DeleteMemberReduction(ctx context.Context, id string) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM member_reductions WHERE id = ?`, id))
}

// Payers returns the payer of member, of every member if it is "".
func (s *Store) Payers(ctx context.Context, member string) ([]Payer, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT member, payer_member, method, mandate_id, updated_by_sub FROM payers
		WHERE ? = '' OR member = ? ORDER BY member`, member, member)
	if err != nil {
		return nil, fmt.Errorf("store: payers: %w", err)
	}
	defer rows.Close()
	out := []Payer{}
	for rows.Next() {
		var p Payer
		if err := rows.Scan(&p.Member, &p.PayerMember, &p.Method, &p.MandateID, &p.UpdatedBySub); err != nil {
			return nil, fmt.Errorf("store: payers: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PutPayer saves the payer of p.Member, changed by the account sub. There
// are no chains (ErrPayerChain): whoever pays for others has no payer
// themselves. A new method or payer takes the row off its mandate; a
// mandate left without payers ends.
func (s *Store) PutPayer(ctx context.Context, p Payer, sub string) (Payer, error) {
	if err := p.Validate(); err != nil {
		return Payer{}, err
	}
	p.UpdatedBySub = &sub
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if p.PayerMember != nil {
			payerHasPayer, err := exists(ctx, tx, `SELECT 1 FROM payers WHERE member = ? AND payer_member IS NOT NULL`, *p.PayerMember)
			if err != nil {
				return err
			}
			paysForOthers, err := exists(ctx, tx, `SELECT 1 FROM payers WHERE payer_member = ? LIMIT 1`, p.Member)
			if err != nil {
				return err
			}
			if payerHasPayer || paysForOthers {
				return ErrPayerChain
			}
		}
		err := tx.QueryRowContext(ctx, `INSERT INTO payers (member, payer_member, method, updated_by_sub) VALUES (?, ?, ?, ?)
			ON CONFLICT (member) DO UPDATE SET payer_member = excluded.payer_member, method = excluded.method,
				mandate_id = CASE WHEN payers.method IS excluded.method AND payers.payer_member IS excluded.payer_member
					THEN payers.mandate_id END,
				updated_by_sub = excluded.updated_by_sub
			RETURNING mandate_id`, p.Member, p.PayerMember, p.Method, sub).Scan(&p.MandateID)
		if err != nil {
			return fmt.Errorf("store: put payer: %w", err)
		}
		_, err = s.endOrphanedMandates(ctx, tx, &sub, false)
		return err
	})
	return p, err
}

// DeletePayer deletes the payer row of member, changed by the account
// sub; a mandate left without payers ends.
func (s *Store) DeletePayer(ctx context.Context, member, sub string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := affected(tx.ExecContext(ctx, `DELETE FROM payers WHERE member = ?`, member)); err != nil {
			return err
		}
		_, err := s.endOrphanedMandates(ctx, tx, &sub, false)
		return err
	})
}
