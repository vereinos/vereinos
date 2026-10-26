package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Hive states, the enum HiveStatus of Stockkarte.
const (
	StatusActive   = "ACTIVE"
	StatusInactive = "INACTIVE"
	StatusDead     = "DEAD"
	StatusSold     = "SOLD"
	StatusUnknown  = "UNKNOWN"
	StatusArchived = "ARCHIVED"
)

// Statuses lists every hive status.
var Statuses = []string{StatusActive, StatusInactive, StatusDead, StatusSold, StatusUnknown, StatusArchived}

// HiveSettings are the settings of a hive (hiveSettingsSchema in
// Stockkarte); they are stored as JSON.
type HiveSettings struct {
	AutumnFeeding *AutumnFeeding      `json:"autumnFeeding,omitempty"`
	Inspection    *InspectionSettings `json:"inspection,omitempty"`
}

// AutumnFeeding is when and how much a hive is fed in autumn.
type AutumnFeeding struct {
	StartMonth int     `json:"startMonth"`
	EndMonth   int     `json:"endMonth"`
	AmountKg   float64 `json:"amountKg"`
}

// InspectionSettings is how often a hive is inspected.
type InspectionSettings struct {
	FrequencyDays   int  `json:"frequencyDays"`
	CalendarEnabled bool `json:"calendarEnabled"`
}

// Hive is a Volk in an apiary of its owner.
type Hive struct {
	ID               string
	ApiaryID         string
	Name             string
	Notes            string
	InstallationDate *time.Time
	Status           string
	PositionRow      *int
	PositionCol      *int
	Settings         HiveSettings
	// InspectionType is the one of the apiary (read only).
	InspectionType string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

const hiveColumns = `h.id, h.apiary_id, h.name, h.notes, h.installation_date, h.status, h.position_row, h.position_col, h.settings,
	a.inspection_type, h.created_at, h.updated_at`

func scanHive(row scanner) (Hive, error) {
	var h Hive
	var inst sql.NullString
	var posRow, col sql.NullInt64
	var settings, created, updated string
	if err := row.Scan(&h.ID, &h.ApiaryID, &h.Name, &h.Notes, &inst, &h.Status, &posRow, &col, &settings, &h.InspectionType, &created, &updated); err != nil {
		return Hive{}, err
	}
	if inst.Valid {
		t, err := parseTime(inst.String)
		if err != nil {
			return Hive{}, err
		}
		h.InstallationDate = &t
	}
	if posRow.Valid {
		v := int(posRow.Int64)
		h.PositionRow = &v
	}
	if col.Valid {
		v := int(col.Int64)
		h.PositionCol = &v
	}
	if err := json.Unmarshal([]byte(settings), &h.Settings); err != nil {
		return Hive{}, fmt.Errorf("stored settings: %w", err)
	}
	var err error
	if h.CreatedAt, err = parseTime(created); err != nil {
		return Hive{}, err
	}
	if h.UpdatedAt, err = parseTime(updated); err != nil {
		return Hive{}, err
	}
	return h, nil
}

// HiveFilter selects hives of an owner.
type HiveFilter struct {
	// ApiaryID limits the list to one apiary; it must belong to the owner,
	// else Hives fails with ErrNotFound. Empty means all apiaries.
	ApiaryID string
	// Status limits the list to one status; empty means all.
	Status string
}

// Hives returns the hives of owner that match f, by apiary and name.
func (s *Store) Hives(ctx context.Context, owner string, f HiveFilter) ([]Hive, error) {
	q := `SELECT ` + hiveColumns + ` FROM hives h JOIN apiaries a ON a.id = h.apiary_id WHERE a.owner_sub = ?`
	args := []any{owner}
	if f.ApiaryID != "" {
		if _, err := s.Apiary(ctx, owner, f.ApiaryID); err != nil {
			return nil, err
		}
		q += ` AND h.apiary_id = ?`
		args = append(args, f.ApiaryID)
	}
	if f.Status != "" {
		q += ` AND h.status = ?`
		args = append(args, f.Status)
	}
	return s.queryHives(ctx, q+` ORDER BY a.name, a.id, h.name, h.id`, args...)
}

func (s *Store) queryHives(ctx context.Context, q string, args ...any) ([]Hive, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("store: hives: %w", err)
	}
	defer rows.Close()
	list := []Hive{}
	for rows.Next() {
		h, err := scanHive(rows)
		if err != nil {
			return nil, fmt.Errorf("store: hives: %w", err)
		}
		list = append(list, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: hives: %w", err)
	}
	return list, nil
}

// Hive returns hive id of owner, or ErrNotFound.
func (s *Store) Hive(ctx context.Context, owner, id string) (Hive, error) {
	return getHive(ctx, s.db, owner, id)
}

func getHive(ctx context.Context, q querier, owner, id string) (Hive, error) {
	h, err := scanHive(q.QueryRowContext(ctx, `SELECT `+hiveColumns+` FROM hives h JOIN apiaries a ON a.id = h.apiary_id
		WHERE h.id = ? AND a.owner_sub = ?`, id, owner))
	if errors.Is(err, sql.ErrNoRows) {
		return Hive{}, ErrNotFound
	}
	if err != nil {
		return Hive{}, fmt.Errorf("store: hive: %w", err)
	}
	return h, nil
}

// ownsApiary checks that apiary id belongs to owner, ErrNotFound if not.
func ownsApiary(ctx context.Context, q querier, owner, id string) error {
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM apiaries WHERE id = ? AND owner_sub = ?`, id, owner).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("store: apiary: %w", err)
	}
	return nil
}

func validStatus(s string) error {
	if !slices.Contains(Statuses, s) {
		return fmt.Errorf("store: invalid status %q", s)
	}
	return nil
}

// CreateHive stores a new hive of owner with the fields of h in apiary
// h.ApiaryID, which must belong to owner (else ErrNotFound). ID and times
// are set here; an empty status becomes StatusActive.
func (s *Store) CreateHive(ctx context.Context, owner string, h Hive) (Hive, error) {
	h.ID = s.newID()
	if h.Status == "" {
		h.Status = StatusActive
	}
	if err := validStatus(h.Status); err != nil {
		return Hive{}, err
	}
	settings, err := json.Marshal(h.Settings)
	if err != nil {
		return Hive{}, fmt.Errorf("store: create hive: %w", err)
	}
	now := FormatTime(s.now())
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := ownsApiary(ctx, tx, owner, h.ApiaryID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO hives (id, apiary_id, name, notes, installation_date, status, position_row, position_col, settings, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			h.ID, h.ApiaryID, h.Name, h.Notes, optTime(h.InstallationDate), h.Status, h.PositionRow, h.PositionCol, string(settings), now, now)
		if err != nil {
			return fmt.Errorf("store: create hive: %w", err)
		}
		return nil
	})
	if err != nil {
		return Hive{}, err
	}
	return s.Hive(ctx, owner, h.ID)
}

// UpdateHive loads hive id of owner, lets change edit it and stores the
// result. A new ApiaryID must belong to owner as well (else ErrNotFound).
// An error of change is returned as it is and nothing is stored.
func (s *Store) UpdateHive(ctx context.Context, owner, id string, change func(*Hive) error) (Hive, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		h, err := getHive(ctx, tx, owner, id)
		if err != nil {
			return err
		}
		apiary := h.ApiaryID
		if err := change(&h); err != nil {
			return err
		}
		if h.ApiaryID != apiary {
			if err := ownsApiary(ctx, tx, owner, h.ApiaryID); err != nil {
				return err
			}
		}
		if err := validStatus(h.Status); err != nil {
			return err
		}
		settings, err := json.Marshal(h.Settings)
		if err != nil {
			return fmt.Errorf("store: update hive: %w", err)
		}
		_, err = tx.ExecContext(ctx, `UPDATE hives SET apiary_id = ?, name = ?, notes = ?, installation_date = ?, status = ?,
			position_row = ?, position_col = ?, settings = ?, updated_at = ? WHERE id = ?`,
			h.ApiaryID, h.Name, h.Notes, optTime(h.InstallationDate), h.Status, h.PositionRow, h.PositionCol, string(settings), FormatTime(s.now()), id)
		if err != nil {
			return fmt.Errorf("store: update hive: %w", err)
		}
		return nil
	})
	if err != nil {
		return Hive{}, err
	}
	return s.Hive(ctx, owner, id)
}

// DeleteHive removes hive id of owner for good.
func (s *Store) DeleteHive(ctx context.Context, owner, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := getHive(ctx, tx, owner, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM hives WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete hive: %w", err)
		}
		return nil
	})
}

// ApiaryExport is an apiary with all its hives.
type ApiaryExport struct {
	Apiary
	Hives []Hive
}

// Export returns everything stored for owner (/vos/export).
func (s *Store) Export(ctx context.Context, owner string) ([]ApiaryExport, error) {
	apiaries, err := s.Apiaries(ctx, owner)
	if err != nil {
		return nil, err
	}
	hives, err := s.queryHives(ctx, `SELECT `+hiveColumns+` FROM hives h JOIN apiaries a ON a.id = h.apiary_id
		WHERE a.owner_sub = ? ORDER BY h.name, h.id`, owner)
	if err != nil {
		return nil, err
	}
	out := make([]ApiaryExport, 0, len(apiaries))
	for _, a := range apiaries {
		e := ApiaryExport{Apiary: a, Hives: []Hive{}}
		for _, h := range hives {
			if h.ApiaryID == a.ID {
				e.Hives = append(e.Hives, h)
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// Erase deletes every apiary of owner and with them their hives
// (/vos/erase). Erasing an owner without data is no error.
func (s *Store) Erase(ctx context.Context, owner string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM apiaries WHERE owner_sub = ?`, owner); err != nil {
		return fmt.Errorf("store: erase: %w", err)
	}
	return nil
}

func optTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return FormatTime(*t)
}
