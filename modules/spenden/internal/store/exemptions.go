package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
)

// Exemption is a notice of the tax office.
type Exemption struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Office   string   `json:"office"`
	IssuedOn string   `json:"issued_on"`
	PeriodTo *int     `json:"period_to"`
	Purposes []string `json:"purposes"`
	// CreatedAt orders notices of the same day (R3-a).
	CreatedAt string `json:"created_at"`
}

// ExemptionInput is a POST /api/exemptions.
type ExemptionInput struct {
	Kind     string   `json:"kind"`
	Office   string   `json:"office"`
	IssuedOn string   `json:"issued_on"`
	PeriodTo *int     `json:"period_to"`
	Purposes []string `json:"purposes"`
}

// The bounds of a notice.
const (
	minYear     = 1900
	maxPurposes = 20
)

// validate checks in against today and returns it trimmed, or ErrInvalid
// naming the field. A notice dated after today is refused (R3-f).
func (in ExemptionInput) validate(today time.Time) (ExemptionInput, error) {
	out := ExemptionInput{Kind: in.Kind, PeriodTo: in.PeriodTo}
	if !slices.Contains(exemption.Kinds, in.Kind) {
		return out, invalid("kind")
	}
	var ok bool
	if out.Office, ok = text(in.Office, 1, 100); !ok {
		return out, invalid("office")
	}
	issued, err := time.Parse(time.DateOnly, in.IssuedOn)
	if err != nil || issued.Year() < minYear || issued.After(today) {
		return out, invalid("issued_on")
	}
	out.IssuedOn = issued.Format(time.DateOnly)
	if in.PeriodTo != nil && (*in.PeriodTo < minYear || *in.PeriodTo > issued.Year()) {
		return out, invalid("period_to")
	}
	if len(in.Purposes) < 1 || len(in.Purposes) > maxPurposes {
		return out, invalid("purposes")
	}
	for _, p := range in.Purposes {
		t, ok := text(p, 1, 200)
		if !ok {
			return out, invalid("purposes")
		}
		out.Purposes = append(out.Purposes, t)
	}
	return out, nil
}

// Exemptions returns every notice, newest first (issued_on, then
// created_at).
func (s *Store) Exemptions(ctx context.Context) ([]Exemption, error) {
	return readExemptions(ctx, s.db)
}

func readExemptions(ctx context.Context, q querier) ([]Exemption, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, kind, office, issued_on, period_to, purposes, created_at FROM exemptions
		ORDER BY issued_on DESC, created_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("store: exemptions: %w", err)
	}
	defer rows.Close()
	out := []Exemption{}
	for rows.Next() {
		var e Exemption
		var purposes string
		if err := rows.Scan(&e.ID, &e.Kind, &e.Office, &e.IssuedOn, &e.PeriodTo, &purposes, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("store: exemptions: %w", err)
		}
		if err := json.Unmarshal([]byte(purposes), &e.Purposes); err != nil {
			return nil, fmt.Errorf("store: exemption purposes: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: exemptions: %w", err)
	}
	return out, nil
}

// CreateExemption saves a notice entered by sub and writes
// EXEMPTION_CHANGED (CREATED).
func (s *Store) CreateExemption(ctx context.Context, in ExemptionInput, sub string) (Exemption, error) {
	in, err := in.validate(s.Today())
	if err != nil {
		return Exemption{}, err
	}
	purposes, err := json.Marshal(in.Purposes)
	if err != nil {
		return Exemption{}, fmt.Errorf("store: exemption purposes: %w", err)
	}
	e := Exemption{ID: s.newID(), Kind: in.Kind, Office: in.Office, IssuedOn: in.IssuedOn, PeriodTo: in.PeriodTo,
		Purposes: in.Purposes, CreatedAt: formatTime(s.now())}
	var by *string
	if sub != "" {
		by = &sub
	}
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO exemptions (id, kind, office, issued_on, period_to, purposes, created_by_sub, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, e.ID, e.Kind, e.Office, e.IssuedOn, e.PeriodTo, string(purposes), by, e.CreatedAt)
		if err != nil {
			return fmt.Errorf("store: create exemption: %w", err)
		}
		return s.audit(ctx, tx, sub, AuditExemptionChanged, e.ID, detailCreated)
	})
	if err != nil {
		return Exemption{}, err
	}
	return e, nil
}

// DeleteExemption deletes a notice entered by mistake and writes
// EXEMPTION_CHANGED (DELETED); ErrNotFound if there is none, ErrInUse
// while a receipt rests on it.
func (s *Store) DeleteExemption(ctx context.Context, id, sub string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM receipts WHERE exemption_id = ? LIMIT 1`, id).Scan(&one)
		switch {
		case err == nil:
			return ErrInUse
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("store: delete exemption: %w", err)
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM exemptions WHERE id = ?`, id)
		if err != nil {
			return fmt.Errorf("store: delete exemption: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("store: delete exemption: %w", err)
		}
		if n == 0 {
			return ErrNotFound
		}
		return s.audit(ctx, tx, sub, AuditExemptionChanged, id, detailDeleted)
	})
}

// ExemptionStatus is exemption.Status of all notices today.
func (s *Store) ExemptionStatus(ctx context.Context) (exemption.Result, error) {
	list, err := s.Exemptions(ctx)
	if err != nil {
		return exemption.Result{}, err
	}
	notices, err := asNotices(list)
	if err != nil {
		return exemption.Result{}, err
	}
	return exemption.Status(notices, s.Today()), nil
}

// asNotices are the notices of list as package exemption needs them.
func asNotices(list []Exemption) ([]exemption.Notice, error) {
	notices := make([]exemption.Notice, 0, len(list))
	for _, e := range list {
		issued, err := time.Parse(time.DateOnly, e.IssuedOn)
		if err != nil {
			return nil, fmt.Errorf("store: exemption %s: %w", e.ID, err)
		}
		created, err := time.Parse(time.RFC3339Nano, e.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("store: exemption %s: %w", e.ID, err)
		}
		notices = append(notices, exemption.Notice{ID: e.ID, Kind: e.Kind, IssuedOn: issued, CreatedAt: created})
	}
	return notices, nil
}
