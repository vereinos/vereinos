package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
)

// The sources of a pre-notification (prenotices.source).
const (
	PrenoticeForm = "FORM"
)

// PlanLine is a due day of the plan on the mandate form with the sum
// collected that day and what it is for.
type PlanLine struct {
	DueOn       string
	AmountCents int64
	// Items are the fee types and periods of the sum, sorted by fee type
	// and period.
	Items []PlanItem
}

// PlanItem is the part of a PlanLine for one fee type and period: Count
// members, AmountCents together.
type PlanItem struct {
	FeeTypeID, Period string
	Count             int
	AmountCents       int64
}

// Prenotice is a pre-notification of a mandate, without who wrote it.
type Prenotice struct {
	ID          string `json:"id"`
	CreatedAt   string `json:"created_at"`
	AmountCents int64  `json:"amount_cents"`
	DueOn       string `json:"due_on"`
	Source      string `json:"source"`
}

// MandateForm is what the printed mandate form shows. Members are the
// pseudonyms of the payers; their names come from the register cache of
// the caller and are never stored.
type MandateForm struct {
	CreditorName, CreditorAddress, CreditorID string
	Reference, HolderName, IBAN               string
	// HolderIsMember is false for an account holder without membership,
	// who gets the notice of Art. 14 GDPR.
	HolderIsMember bool
	Members        []string
	Plan           []PlanLine
	Today          time.Time
}

// HolderReport is what an account holder gets on request (Art. 15
// GDPR), also without membership: no names or pseudonyms of the payers,
// only how many there are.
type HolderReport struct {
	Reference, HolderName, Status, SignedOn string
	EndedOn, LastCollectedOn                *string
	IBAN                                    string
	// OldIBAN is the IBAN replaced by a change not yet collected (SMNDA).
	OldIBAN    *string
	Prenotices []Prenotice
	PayerCount int
	Today      time.Time
}

// MandatePrintForm reads the mandate form of the active mandate id
// (ErrMandateEnded otherwise; ErrCreditorMissing without a creditor ID),
// computes its plan from snap and calls render in one transaction with
// one prenotices row (FORM) per due day and IBAN_SHOWN FORM by sub: if
// render or the audit log fails, nothing stays.
func (s *Store) MandatePrintForm(ctx context.Context, id string, snap Snapshot, sub string, render func(MandateForm) error) error {
	if err := s.CheckKey(KeyForIBAN); err != nil {
		return err
	}
	today := s.today()
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		cred, err := creditorView(ctx, tx)
		if err != nil {
			return err
		}
		if cred == nil {
			return ErrCreditorMissing
		}
		f := MandateForm{CreditorName: cred.Name, CreditorAddress: cred.Address, CreditorID: cred.CreditorID, Today: today}
		var ended bool
		var sealed []byte
		err = tx.QueryRowContext(ctx, `SELECT reference, holder_name, holder_member IS NOT NULL, iban_enc, ended_on IS NOT NULL FROM mandates WHERE id = ?`, id).
			Scan(&f.Reference, &f.HolderName, &f.HolderIsMember, &sealed, &ended)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: mandate: %w", err)
		}
		if ended {
			return ErrMandateEnded
		}
		if f.IBAN, err = s.keys.Open(id, sealed); err != nil {
			s.keyChanged()
			return ErrKeyChanged
		}
		if f.Members, err = mandatePayers(ctx, tx, id); err != nil {
			return err
		}
		if f.Plan, err = mandatePlan(ctx, tx, f.Members, snap, today); err != nil {
			return err
		}
		at := formatTime(s.now())
		for _, l := range f.Plan {
			_, err := tx.ExecContext(ctx, `INSERT INTO prenotices (id, mandate_id, created_at, created_by_sub, amount_cents, due_on, source)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, s.newID(), id, at, sub, l.AmountCents, l.DueOn, PrenoticeForm)
			if err != nil {
				return fmt.Errorf("store: prenotice: %w", err)
			}
		}
		if err := s.audit(ctx, tx, &sub, AuditIBANShown, id, detailForm); err != nil {
			return err
		}
		return render(f)
	})
}

// HolderPrintReport reads the report for the account holder of the
// mandate id and calls render in one transaction with IBAN_SHOWN
// HOLDER_REPORT by sub.
func (s *Store) HolderPrintReport(ctx context.Context, id, sub string, render func(HolderReport) error) error {
	if err := s.CheckKey(KeyForIBAN); err != nil {
		return err
	}
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		r := HolderReport{Today: s.today()}
		var sealed, oldSealed []byte
		err := tx.QueryRowContext(ctx, `SELECT reference, holder_name, status, signed_on, ended_on, last_collected_on, iban_enc, old_iban_enc,
				(SELECT count(*) FROM payers p WHERE p.mandate_id = m.id)
			FROM mandates m WHERE id = ?`, id).
			Scan(&r.Reference, &r.HolderName, &r.Status, &r.SignedOn, &r.EndedOn, &r.LastCollectedOn, &sealed, &oldSealed, &r.PayerCount)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: mandate: %w", err)
		}
		if r.IBAN, err = s.keys.Open(id, sealed); err != nil {
			s.keyChanged()
			return ErrKeyChanged
		}
		if oldSealed != nil {
			old, err := s.keys.OpenOld(id, oldSealed)
			if err != nil {
				s.keyChanged()
				return ErrKeyChanged
			}
			r.OldIBAN = &old
		}
		if r.Prenotices, err = prenotices(ctx, tx, id); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, &sub, AuditIBANShown, id, detailHolderReport); err != nil {
			return err
		}
		return render(r)
	})
}

// Prenotices returns the pre-notifications of the mandate id by due day.
func (s *Store) Prenotices(ctx context.Context, id string) ([]Prenotice, error) {
	if err := mustExist(ctx, s.db, `SELECT 1 FROM mandates WHERE id = ?`, id); err != nil {
		return nil, err
	}
	return prenotices(ctx, s.db, id)
}

func prenotices(ctx context.Context, q querier, mandateID string) ([]Prenotice, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, created_at, amount_cents, due_on, source FROM prenotices WHERE mandate_id = ?
		ORDER BY due_on, created_at, rowid`, mandateID)
	if err != nil {
		return nil, fmt.Errorf("store: prenotices: %w", err)
	}
	defer rows.Close()
	out := []Prenotice{}
	for rows.Next() {
		var p Prenotice
		if err := rows.Scan(&p.ID, &p.CreatedAt, &p.AmountCents, &p.DueOn, &p.Source); err != nil {
			return nil, fmt.Errorf("store: prenotices: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func mandatePayers(ctx context.Context, q querier, mandateID string) ([]string, error) {
	set, err := stringSet(ctx, q, `SELECT member FROM payers WHERE mandate_id = ?`, mandateID)
	if err != nil {
		return nil, err
	}
	return sortedKeys(set), nil
}

// mandatePlan is the plan of due days from today of the members: the
// open charges, plus what a charge run would create in this calendar
// year and the next (keys with a charge already are not counted twice),
// summed per due day.
func mandatePlan(ctx context.Context, q querier, members []string, snap Snapshot, today time.Time) ([]PlanLine, error) {
	if len(members) == 0 {
		return []PlanLine{}, nil
	}
	type itemKey struct{ day, feeTypeID, period string }
	items := map[itemKey]*PlanItem{}
	add := func(day, feeTypeID, period string, cents int64) error {
		k := itemKey{day, feeTypeID, period}
		it := items[k]
		if it == nil {
			it = &PlanItem{FeeTypeID: feeTypeID, Period: period}
			items[k] = it
		}
		var err error
		it.AmountCents, err = addCents(it.AmountCents, cents)
		it.Count++
		return err
	}
	todayS := today.Format(dateLayout)
	raw, _ := json.Marshal(members) // strings always encode
	rows, err := q.QueryContext(ctx, `WITH c AS (
			SELECT c.member, c.fee_type_id, c.period, c.revision, c.due_on, c.amount_cents,
				c.cancels_charge_id IS NOT NULL AS is_cancellation,
				coalesce((SELECT sum(amount_cents) FROM payments p WHERE p.charge_id = c.id), 0) AS paid
			FROM charges c WHERE c.member IN (SELECT value FROM json_each(?))
		), k AS (
			SELECT member, fee_type_id, period, sum(amount_cents) AS charged, sum(paid) AS paid FROM c GROUP BY member, fee_type_id, period
		), cur AS (
			SELECT member, fee_type_id, period, due_on,
				row_number() OVER (PARTITION BY member, fee_type_id, period ORDER BY revision DESC) AS rn
			FROM c WHERE NOT is_cancellation
		)
		SELECT cur.due_on, cur.fee_type_id, cur.period, k.charged - k.paid FROM k JOIN cur ON cur.member = k.member AND cur.fee_type_id = k.fee_type_id AND cur.period = k.period
		WHERE cur.rn = 1 AND k.charged - k.paid > 0 AND cur.due_on >= ?`, string(raw), todayS)
	if err != nil {
		return nil, fmt.Errorf("store: plan: %w", err)
	}
	for rows.Next() {
		var day, feeTypeID, period string
		var cents int64
		if err := rows.Scan(&day, &feeTypeID, &period, &cents); err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: plan: %w", err)
		}
		if err := add(day, feeTypeID, period, cents); err != nil {
			rows.Close()
			return nil, err
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: plan: %w", err)
	}
	var ms []Membership
	for _, m := range snap.Memberships {
		if slices.Contains(members, m.Member) {
			ms = append(ms, m)
		}
	}
	for _, year := range []int{today.Year(), today.Year() + 1} {
		p := Period{Kind: "YEAR", Start: time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)}
		in, err := planInputFor(ctx, q, p, ms)
		if err != nil {
			return nil, err
		}
		pl, err := computePlan(in)
		if err != nil {
			return nil, err
		}
		for _, c := range pl.candidates {
			if c.dueOn.Before(today) || c.amount <= 0 {
				continue
			}
			if err := add(c.dueOn.Format(dateLayout), c.key.feeTypeID, c.key.period, c.amount); err != nil {
				return nil, err
			}
		}
	}
	keys := slices.Collect(maps.Keys(items))
	slices.SortFunc(keys, func(a, b itemKey) int {
		return cmp.Or(cmp.Compare(a.day, b.day), cmp.Compare(a.feeTypeID, b.feeTypeID), cmp.Compare(a.period, b.period))
	})
	out := []PlanLine{}
	for _, k := range keys {
		it := items[k]
		if it.AmountCents <= 0 {
			continue
		}
		if n := len(out); n == 0 || out[n-1].DueOn != k.day {
			out = append(out, PlanLine{DueOn: k.day})
		}
		l := &out[len(out)-1]
		var err error
		if l.AmountCents, err = addCents(l.AmountCents, it.AmountCents); err != nil {
			return nil, err
		}
		l.Items = append(l.Items, *it)
	}
	return out, nil
}
