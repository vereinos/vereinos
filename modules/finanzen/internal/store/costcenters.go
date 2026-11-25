package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// MaxCostCenters bounds the cost centres of a club, inactive ones
// included.
const MaxCostCenters = 200

// departmentIDPattern is an ID of a department of the core
// (vos-departments.v1: 1 to 64 characters), here printable ASCII only.
var departmentIDPattern = regexp.MustCompile(`^[\x21-\x7e]{1,64}$`)

var (
	// ErrNameExists means another cost centre has the name, regardless
	// of case.
	ErrNameExists = errors.New("store: name exists")
	// ErrDepartmentTaken means another cost centre has the department.
	ErrDepartmentTaken = errors.New("store: department taken")
	// ErrTooManyCostCenters means the club has MaxCostCenters cost
	// centres.
	ErrTooManyCostCenters = errors.New("store: too many cost centers")

	// The errors of checkCostCenter; the API of F1b answers them with 422.
	ErrUnknownCostCenter  = errors.New("store: unknown cost center")
	ErrCostCenterInactive = errors.New("store: cost center inactive")
)

// CostCenter is a department or a project of the club, never a person.
type CostCenter struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	DepartmentID *string `json:"department_id"`
	Active       bool    `json:"active"`
	CreatedAt    string  `json:"created_at"`
}

// CostCenterInput is a POST /api/cost-centers; active nil is true.
type CostCenterInput struct {
	Name         string  `json:"name"`
	DepartmentID *string `json:"department_id"`
	Active       *bool   `json:"active"`
}

// CostCenterPatch is a PATCH /api/cost-centers/{id}.
type CostCenterPatch struct {
	Name         Opt[string] `json:"name"`
	DepartmentID Opt[string] `json:"department_id"`
	Active       Opt[bool]   `json:"active"`
}

func validDepartmentID(p *string) bool { return p == nil || departmentIDPattern.MatchString(*p) }

// Validate checks in and returns it with the name trimmed.
func (in CostCenterInput) Validate() (CostCenterInput, error) {
	name, ok := text(in.Name, 1, 60)
	if !ok {
		return in, invalid("name")
	}
	in.Name = name
	if !validDepartmentID(in.DepartmentID) {
		return in, invalid("department_id")
	}
	return in, nil
}

// Validate checks the fields set in p, without the database.
func (p CostCenterPatch) Validate() error {
	if !p.Name.Set && !p.DepartmentID.Set && !p.Active.Set {
		return invalid("patch")
	}
	if p.Name.Set {
		if p.Name.Value == nil {
			return invalid("name")
		}
		if _, ok := text(*p.Name.Value, 1, 60); !ok {
			return invalid("name")
		}
	}
	if p.DepartmentID.Set && !validDepartmentID(p.DepartmentID.Value) {
		return invalid("department_id")
	}
	if p.Active.Set && p.Active.Value == nil {
		return invalid("active")
	}
	return nil
}

const costCenterColumns = `id, name, department_id, active, created_at`

func scanCostCenter(row interface{ Scan(...any) error }) (CostCenter, error) {
	var c CostCenter
	err := row.Scan(&c.ID, &c.Name, &c.DepartmentID, &c.Active, &c.CreatedAt)
	return c, err
}

func readCostCenter(ctx context.Context, q querier, id string) (CostCenter, error) {
	c, err := scanCostCenter(q.QueryRowContext(ctx, `SELECT `+costCenterColumns+` FROM cost_centers WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return CostCenter{}, ErrNotFound
	}
	if err != nil {
		return CostCenter{}, fmt.Errorf("store: cost center: %w", err)
	}
	return c, nil
}

// CostCenter returns the cost centre id.
func (s *Store) CostCenter(ctx context.Context, id string) (CostCenter, error) {
	return readCostCenter(ctx, s.db, id)
}

// CostCenters returns the cost centres by name; only the active ones
// unless all.
func (s *Store) CostCenters(ctx context.Context, all bool) ([]CostCenter, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+costCenterColumns+` FROM cost_centers WHERE active = 1 OR ? ORDER BY name, id`, all)
	if err != nil {
		return nil, fmt.Errorf("store: cost centers: %w", err)
	}
	defer rows.Close()
	out := []CostCenter{}
	for rows.Next() {
		c, err := scanCostCenter(rows)
		if err != nil {
			return nil, fmt.Errorf("store: cost centers: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: cost centers: %w", err)
	}
	return out, nil
}

// checkUnique returns ErrNameExists or ErrDepartmentTaken when a cost
// centre other than id has the name (Unicode case folding) or the
// department.
func checkUnique(ctx context.Context, tx *sql.Tx, id, name string, department *string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, name, department_id FROM cost_centers WHERE id != ?`, id)
	if err != nil {
		return fmt.Errorf("store: cost centers: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var otherID, otherName string
		var otherDep *string
		if err := rows.Scan(&otherID, &otherName, &otherDep); err != nil {
			return fmt.Errorf("store: cost centers: %w", err)
		}
		switch {
		case strings.EqualFold(otherName, name):
			return ErrNameExists
		case department != nil && sameText(otherDep, department):
			return ErrDepartmentTaken
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: cost centers: %w", err)
	}
	return nil
}

// CreateCostCenter creates a cost centre as sub and writes
// COST_CENTER_CHANGED/CREATED. The caller has checked the department at
// the core.
func (s *Store) CreateCostCenter(ctx context.Context, in CostCenterInput, sub string) (CostCenter, error) {
	in, err := in.Validate()
	if err != nil {
		return CostCenter{}, err
	}
	c := CostCenter{ID: s.newID(), Name: in.Name, DepartmentID: in.DepartmentID, Active: in.Active == nil || *in.Active, CreatedAt: formatTime(s.now())}
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := checkUnique(ctx, tx, c.ID, c.Name, c.DepartmentID); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM cost_centers`).Scan(&n); err != nil {
			return fmt.Errorf("store: create cost center: %w", err)
		}
		if n >= MaxCostCenters {
			return ErrTooManyCostCenters
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO cost_centers (id, name, department_id, active, created_by_sub, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			c.ID, c.Name, c.DepartmentID, c.Active, nullable(sub), c.CreatedAt)
		if err != nil {
			return fmt.Errorf("store: create cost center: %w", err)
		}
		return s.audit(ctx, tx, sub, AuditCostCenterChanged, c.ID, DetailCreated)
	})
	if err != nil {
		return CostCenter{}, err
	}
	return c, nil
}

// PatchCostCenter changes the fields set in p as sub. A change of name or
// department writes COST_CENTER_CHANGED/UPDATED, a change of active
// DEACTIVATED or REACTIVATED; a patch that changes nothing writes
// nothing. The caller has checked a new department at the core.
func (s *Store) PatchCostCenter(ctx context.Context, id string, p CostCenterPatch, sub string) (CostCenter, error) {
	if err := p.Validate(); err != nil {
		return CostCenter{}, err
	}
	var out CostCenter
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		before, err := readCostCenter(ctx, tx, id)
		if err != nil {
			return err
		}
		after := before
		if p.Name.Set {
			after.Name, _ = text(*p.Name.Value, 1, 60)
		}
		if p.DepartmentID.Set {
			after.DepartmentID = p.DepartmentID.Value
		}
		if p.Active.Set {
			after.Active = *p.Active.Value
		}
		if err := checkUnique(ctx, tx, id, after.Name, after.DepartmentID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE cost_centers SET name = ?, department_id = ?, active = ? WHERE id = ?`,
			after.Name, after.DepartmentID, after.Active, id)
		if err != nil {
			return fmt.Errorf("store: patch cost center: %w", err)
		}
		if after.Name != before.Name || !sameText(after.DepartmentID, before.DepartmentID) {
			if err := s.audit(ctx, tx, sub, AuditCostCenterChanged, id, DetailUpdated); err != nil {
				return err
			}
		}
		if err := s.auditActive(ctx, tx, sub, AuditCostCenterChanged, id, before.Active, after.Active); err != nil {
			return err
		}
		out = after
		return nil
	})
	return out, err
}

// checkCostCenter checks in the transaction of a booking that the cost
// centre id exists and is active.
func checkCostCenter(ctx context.Context, q querier, id string) (CostCenter, error) {
	c, err := readCostCenter(ctx, q, id)
	switch {
	case errors.Is(err, ErrNotFound):
		return CostCenter{}, ErrUnknownCostCenter
	case err != nil:
		return CostCenter{}, err
	case !c.Active:
		return CostCenter{}, ErrCostCenterInactive
	}
	return c, nil
}
