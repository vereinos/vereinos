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

// Apiary is a Stand of one owner.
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
	CreatedAt time.Time
	UpdatedAt time.Time
}

const apiaryColumns = `a.id, a.name, a.location, a.latitude, a.longitude, a.inspection_type, a.created_at, a.updated_at,
	(SELECT count(*) FROM hives h WHERE h.apiary_id = a.id)`

type scanner interface{ Scan(dest ...any) error }

func scanApiary(row scanner) (Apiary, error) {
	var a Apiary
	var loc sql.NullString
	var lat, lon sql.NullFloat64
	var created, updated string
	if err := row.Scan(&a.ID, &a.Name, &loc, &lat, &lon, &a.InspectionType, &created, &updated, &a.HiveCount); err != nil {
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

// Apiaries returns the apiaries of owner by name.
func (s *Store) Apiaries(ctx context.Context, owner string) ([]Apiary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+apiaryColumns+` FROM apiaries a WHERE a.owner_sub = ? ORDER BY a.name, a.id`, owner)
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

// Apiary returns apiary id of owner, or ErrNotFound.
func (s *Store) Apiary(ctx context.Context, owner, id string) (Apiary, error) {
	return getApiary(ctx, s.db, owner, id)
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func getApiary(ctx context.Context, q querier, owner, id string) (Apiary, error) {
	a, err := scanApiary(q.QueryRowContext(ctx, `SELECT `+apiaryColumns+` FROM apiaries a WHERE a.id = ? AND a.owner_sub = ?`, id, owner))
	if errors.Is(err, sql.ErrNoRows) {
		return Apiary{}, ErrNotFound
	}
	if err != nil {
		return Apiary{}, fmt.Errorf("store: apiary: %w", err)
	}
	return a, nil
}

// CreateApiary stores a new apiary of owner with the fields of a; ID and
// times are set here.
func (s *Store) CreateApiary(ctx context.Context, owner string, a Apiary) (Apiary, error) {
	a.ID = s.newID()
	now := FormatTime(s.now())
	if a.InspectionType == "" {
		a.InspectionType = InspectionDataDriven
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO apiaries (id, owner_sub, name, location, latitude, longitude, inspection_type, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, a.ID, owner, a.Name, a.Location, a.Latitude, a.Longitude, a.InspectionType, now, now)
	if err != nil {
		return Apiary{}, fmt.Errorf("store: create apiary: %w", err)
	}
	return s.Apiary(ctx, owner, a.ID)
}

// UpdateApiary loads apiary id of owner, lets change edit name, location,
// coordinates and inspection type, and stores the result. An error of
// change is returned as it is and nothing is stored.
func (s *Store) UpdateApiary(ctx context.Context, owner, id string, change func(*Apiary) error) (Apiary, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		a, err := getApiary(ctx, tx, owner, id)
		if err != nil {
			return err
		}
		if err := change(&a); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE apiaries SET name = ?, location = ?, latitude = ?, longitude = ?, inspection_type = ?, updated_at = ?
			WHERE id = ? AND owner_sub = ?`, a.Name, a.Location, a.Latitude, a.Longitude, a.InspectionType, FormatTime(s.now()), id, owner)
		if err != nil {
			return fmt.Errorf("store: update apiary: %w", err)
		}
		return nil
	})
	if err != nil {
		return Apiary{}, err
	}
	return s.Apiary(ctx, owner, id)
}

// DeleteApiary deletes apiary id of owner together with its hives and
// returns it as it was.
func (s *Store) DeleteApiary(ctx context.Context, owner, id string) (Apiary, error) {
	var a Apiary
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		if a, err = getApiary(ctx, tx, owner, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM apiaries WHERE id = ? AND owner_sub = ?`, id, owner); err != nil {
			return fmt.Errorf("store: delete apiary: %w", err)
		}
		return nil
	})
	return a, err
}
