package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Inspection types of an apiary (settings.inspectionType in Stockkarte).
const (
	InspectionSubjective = "subjective"
	InspectionDataDriven = "data_driven"
)

// Apiary is a Stand, as one actor sees it.
type Apiary struct {
	ID        string
	Name      string
	Location  *string
	Latitude  *float64
	Longitude *float64
	// InspectionType is InspectionSubjective or InspectionDataDriven.
	InspectionType string
	// HiveCount counts all hives of the apiary, archived ones included.
	HiveCount int
	// Role is the role of the actor that read the apiary.
	Role Role
	// OwnerSub is the subject of the keeper; it never leaves the module.
	OwnerSub  string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// apiaryColumns need the aliases a (apiaries) and x (access, or a
// constant role).
const apiaryColumns = `a.id, a.name, a.location, a.latitude, a.longitude, a.inspection_type, a.created_at, a.updated_at,
	(SELECT count(*) FROM hives h WHERE h.apiary_id = a.id), x.role, a.owner_sub`

type scanner interface{ Scan(dest ...any) error }

func scanApiary(row scanner) (Apiary, error) {
	var a Apiary
	var loc sql.NullString
	var lat, lon sql.NullFloat64
	var created, updated string
	if err := row.Scan(&a.ID, &a.Name, &loc, &lat, &lon, &a.InspectionType, &created, &updated, &a.HiveCount, &a.Role, &a.OwnerSub); err != nil {
		return Apiary{}, err
	}
	if loc.Valid {
		a.Location = &loc.String
	}
	if lat.Valid {
		a.Latitude = &lat.Float64
	}
	if lon.Valid {
		a.Longitude = &lon.Float64
	}
	var err error
	if a.CreatedAt, err = parseTime(created); err != nil {
		return Apiary{}, err
	}
	if a.UpdatedAt, err = parseTime(updated); err != nil {
		return Apiary{}, err
	}
	return a, nil
}

// Apiaries returns the apiaries actor reaches, its own and shared ones, by
// name.
func (s *Store) Apiaries(ctx context.Context, actor Actor) ([]Apiary, error) {
	return s.queryApiaries(ctx, accessCTE+`SELECT `+apiaryColumns+` FROM apiaries a JOIN access x ON x.apiary_id = a.id
		ORDER BY a.name, a.id`, actor.args()...)
}

func (s *Store) queryApiaries(ctx context.Context, q string, args ...any) ([]Apiary, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("store: apiaries: %w", err)
	}
	defer rows.Close()
	list := []Apiary{}
	for rows.Next() {
		a, err := scanApiary(rows)
		if err != nil {
			return nil, fmt.Errorf("store: apiaries: %w", err)
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: apiaries: %w", err)
	}
	return list, nil
}

// Apiary returns apiary id as actor sees it, or ErrNotFound.
func (s *Store) Apiary(ctx context.Context, actor Actor, id string) (Apiary, error) {
	return getApiary(ctx, s.db, actor, id)
}

// querier is *sql.DB or *sql.Tx.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func getApiary(ctx context.Context, q querier, actor Actor, id string) (Apiary, error) {
	a, err := scanApiary(q.QueryRowContext(ctx, accessCTE+`SELECT `+apiaryColumns+` FROM apiaries a JOIN access x ON x.apiary_id = a.id
		WHERE a.id = :id`, actor.args(sql.Named("id", id))...))
	if errors.Is(err, sql.ErrNoRows) {
		return Apiary{}, ErrNotFound
	}
	if err != nil {
		return Apiary{}, fmt.Errorf("store: apiary: %w", err)
	}
	return a, nil
}

// ownApiary returns apiary id if actor reaches it as owner: ErrNotFound if
// it does not reach it at all, a *ForbiddenError for a helper.
func ownApiary(ctx context.Context, q querier, actor Actor, id string) (Apiary, error) {
	a, err := getApiary(ctx, q, actor, id)
	if err != nil {
		return Apiary{}, err
	}
	if a.Role != RoleOwner {
		return Apiary{}, &ForbiddenError{Role: a.Role}
	}
	return a, nil
}

// CreateApiary stores a new apiary owned by actor with the fields of a; ID
// and times are set here.
func (s *Store) CreateApiary(ctx context.Context, actor Actor, a Apiary) (Apiary, error) {
	a.ID = s.newID()
	now := FormatTime(s.now())
	if a.InspectionType == "" {
		a.InspectionType = InspectionDataDriven
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO apiaries (id, owner_sub, name, location, latitude, longitude, inspection_type, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, a.ID, actor.Sub, a.Name, a.Location, a.Latitude, a.Longitude, a.InspectionType, now, now)
	if err != nil {
		return Apiary{}, fmt.Errorf("store: create apiary: %w", err)
	}
	return s.Apiary(ctx, actor, a.ID)
}

// UpdateApiary loads apiary id, which actor must own, lets change edit
// name, location, coordinates and inspection type, and stores the result.
// An error of change is returned as it is and nothing is stored.
func (s *Store) UpdateApiary(ctx context.Context, actor Actor, id string, change func(*Apiary) error) (Apiary, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		a, err := ownApiary(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if err := change(&a); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE apiaries SET name = ?, location = ?, latitude = ?, longitude = ?, inspection_type = ?, updated_at = ?
			WHERE id = ? AND owner_sub = ?`, a.Name, a.Location, a.Latitude, a.Longitude, a.InspectionType, FormatTime(s.now()), id, actor.Sub)
		if err != nil {
			return fmt.Errorf("store: update apiary: %w", err)
		}
		return nil
	})
	if err != nil {
		return Apiary{}, err
	}
	return s.Apiary(ctx, actor, id)
}

// DeleteApiary deletes apiary id, which actor must own, together with its
// hives and shares, and returns it as it was. The treatments at its hives
// are held for the medicine record first.
func (s *Store) DeleteApiary(ctx context.Context, actor Actor, id string) (Apiary, error) {
	var a Apiary
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		if a, err = ownApiary(ctx, tx, actor, id); err != nil {
			return err
		}
		if err := holdAdministrations(ctx, tx, s.loc, s.now(), actor.Sub, `h.apiary_id = :apiary`, sql.Named("apiary", id)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM apiaries WHERE id = ? AND owner_sub = ?`, id, actor.Sub); err != nil {
			return fmt.Errorf("store: delete apiary: %w", err)
		}
		return nil
	})
	return a, err
}
