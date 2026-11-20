package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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

// Hive is a Volk in an apiary, as one actor sees it.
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
	// ParentHiveID is the mother the hive was split from, nil without one
	// (read only; SplitHive sets it).
	ParentHiveID *string
	// Lineage is the mother and the daughters the actor reaches; nil
	// where it was not loaded (read only).
	Lineage *Lineage
	// InspectionType is the one of the apiary (read only).
	InspectionType string
	// Role is the role of the actor in the apiary of the hive (read only).
	Role      Role
	CreatedAt time.Time
	UpdatedAt time.Time
	// Boxes are the boxes by position; nil where they were not loaded. On
	// CreateHive they are the boxes of the new hive.
	Boxes []Box
	// Last is what the last two completed inspections tell (read only).
	Last InspectionStats
	// ActiveQueen is the current queen (ACTIVE or VIRGIN), nil without
	// one (read only).
	ActiveQueen *Queen
}

// InspectionStats sums up the last two completed inspections of a hive.
// Every field is nil without such an inspection or value.
type InspectionStats struct {
	Date        *time.Time
	Strength    *float64
	TotalFrames *float64
	// Scores are the scores stored with the last one, Observations all of
	// its observations: the score is calculated from them when read.
	Scores           Scores
	Observations     []Observation
	PreviousStrength *float64
}

// hiveColumns need the aliases h (hives), a (apiaries) and x (access, or
// a constant role).
const hiveColumns = `h.id, h.apiary_id, h.name, h.notes, h.installation_date, h.status, h.position_row, h.position_col, h.settings,
	h.parent_hive_id, a.inspection_type, x.role, h.created_at, h.updated_at`

// hivesFrom joins hives with their apiary and the access of the actor.
const hivesFrom = ` FROM hives h JOIN apiaries a ON a.id = h.apiary_id JOIN access x ON x.apiary_id = a.id `

func scanHive(row scanner) (Hive, error) {
	var h Hive
	var inst, parent sql.NullString
	var posRow, col sql.NullInt64
	var settings, created, updated string
	if err := row.Scan(&h.ID, &h.ApiaryID, &h.Name, &h.Notes, &inst, &h.Status, &posRow, &col, &settings, &parent, &h.InspectionType,
		&h.Role, &created, &updated); err != nil {
		return Hive{}, err
	}
	h.ParentHiveID = optString(parent)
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

// HiveFilter selects hives an actor reaches.
type HiveFilter struct {
	// ApiaryID limits the list to one apiary; the actor must reach it,
	// else Hives fails with ErrNotFound. Empty means all apiaries.
	ApiaryID string
	// Status limits the list to one status; empty means all.
	Status string
	// ExcludeArchived leaves out ARCHIVED hives.
	ExcludeArchived bool
	// WithBoxes loads the boxes of every hive.
	WithBoxes bool
}

// Hives returns the hives of the apiaries actor reaches that match f, by
// apiary and name.
func (s *Store) Hives(ctx context.Context, actor Actor, f HiveFilter) ([]Hive, error) {
	q := accessCTE + `SELECT ` + hiveColumns + hivesFrom + `WHERE 1 = 1`
	args := actor.args()
	if f.ApiaryID != "" {
		if _, err := requireRole(ctx, s.db, actor, f.ApiaryID, RoleViewer); err != nil {
			return nil, err
		}
		q += ` AND h.apiary_id = :apiary`
		args = append(args, sql.Named("apiary", f.ApiaryID))
	}
	if f.Status != "" {
		q += ` AND h.status = :status`
		args = append(args, sql.Named("status", f.Status))
	}
	if f.ExcludeArchived {
		q += ` AND h.status <> 'ARCHIVED'`
	}
	list, err := s.queryHives(ctx, q+` ORDER BY a.name, a.id, h.name, h.id`, args...)
	if err != nil {
		return nil, err
	}
	if err := fillHives(ctx, s.db, list, f.WithBoxes); err != nil {
		return nil, err
	}
	return list, nil
}

// fillHives loads the inspection stats, the current queens and, if boxes, the boxes of
// hives, with a constant number of queries.
func fillHives(ctx context.Context, q querier, hives []Hive, boxes bool) error {
	if len(hives) == 0 {
		return nil
	}
	ids := make([]string, len(hives))
	for i, h := range hives {
		ids[i] = h.ID
	}
	stats, err := statsOf(ctx, q, ids)
	if err != nil {
		return err
	}
	queens, err := currentQueens(ctx, q, ids)
	if err != nil {
		return err
	}
	var byHive map[string][]Box
	if boxes {
		if byHive, err = boxesOf(ctx, q, ids); err != nil {
			return err
		}
	}
	for i := range hives {
		h := &hives[i]
		h.Last = stats[h.ID]
		if qu, ok := queens[h.ID]; ok {
			h.ActiveQueen = &qu
		}
		if boxes {
			h.Boxes = byHive[h.ID]
			if h.Boxes == nil {
				h.Boxes = []Box{}
			}
		}
	}
	return nil
}

// statsOf returns the stats of the last two completed inspections of the
// hives ids, with two queries however many hives there are.
func statsOf(ctx context.Context, q querier, ids []string) (map[string]InspectionStats, error) {
	rows, err := q.QueryContext(ctx, `SELECT t.id, t.hive_id, t.rn, t.date, t.overall_score, t.population_score, t.stores_score, t.queen_score,
		(SELECT o.numeric_value FROM inspection_observations o WHERE o.inspection_id = t.id AND o.type = 'strength'),
		(SELECT o.numeric_value FROM inspection_observations o WHERE o.inspection_id = t.id AND o.type = 'total_frames')
		FROM (SELECT i.id, i.hive_id, i.date, i.overall_score, i.population_score, i.stores_score, i.queen_score,
			row_number() OVER (PARTITION BY i.hive_id ORDER BY i.date DESC, i.id DESC) AS rn
			FROM inspections i WHERE i.status = 'COMPLETED' AND i.hive_id IN (SELECT value FROM json_each(?))) t
		WHERE t.rn <= 2`, idList(ids))
	if err != nil {
		return nil, fmt.Errorf("store: inspection stats: %w", err)
	}
	out := map[string]InspectionStats{}
	last := map[string]string{} // inspection → hive
	for rows.Next() {
		var id, hive, date string
		var rn int
		var overall, population, stores, queen, strength, frames sql.NullFloat64
		if err := rows.Scan(&id, &hive, &rn, &date, &overall, &population, &stores, &queen, &strength, &frames); err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: inspection stats: %w", err)
		}
		st := out[hive]
		if rn == 1 {
			t, err := parseTime(date)
			if err != nil {
				rows.Close()
				return nil, err
			}
			st.Date, st.Strength, st.TotalFrames = &t, optFloat(strength), optFloat(frames)
			st.Scores = Scores{optFloat(overall), optFloat(population), optFloat(stores), optFloat(queen)}
			st.Observations = []Observation{}
			last[id] = hive
		} else {
			st.PreviousStrength = optFloat(strength)
		}
		out[hive] = st
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("store: inspection stats: %w", err)
	}
	if len(last) == 0 {
		return out, nil
	}
	obs, err := observationsOf(ctx, q, slices.Sorted(maps.Keys(last)))
	if err != nil {
		return nil, err
	}
	for id, list := range obs {
		st := out[last[id]]
		st.Observations = list
		out[last[id]] = st
	}
	return out, nil
}

func optFloat(f sql.NullFloat64) *float64 {
	if !f.Valid {
		return nil
	}
	return &f.Float64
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

// Hive returns hive id with its boxes and lineage if actor reaches its
// apiary, or ErrNotFound.
func (s *Store) Hive(ctx context.Context, actor Actor, id string) (Hive, error) {
	h, err := getHive(ctx, s.db, actor, id)
	if err != nil {
		return Hive{}, err
	}
	list := []Hive{h}
	if err := fillHives(ctx, s.db, list, true); err != nil {
		return Hive{}, err
	}
	l, err := lineageOf(ctx, s.db, actor, h)
	if err != nil {
		return Hive{}, err
	}
	list[0].Lineage = &l
	return list[0], nil
}

func getHive(ctx context.Context, q querier, actor Actor, id string) (Hive, error) {
	h, err := scanHive(q.QueryRowContext(ctx, accessCTE+`SELECT `+hiveColumns+hivesFrom+`WHERE h.id = :id`,
		actor.args(sql.Named("id", id))...))
	if errors.Is(err, sql.ErrNoRows) {
		return Hive{}, ErrNotFound
	}
	if err != nil {
		return Hive{}, fmt.Errorf("store: hive: %w", err)
	}
	return h, nil
}

// writableHive returns hive id if actor's role in its apiary is at least
// need: ErrNotFound if the actor does not reach it, else a
// *ForbiddenError.
func writableHive(ctx context.Context, q querier, actor Actor, id string, need Role) (Hive, error) {
	h, err := getHive(ctx, q, actor, id)
	if err != nil {
		return Hive{}, err
	}
	if !h.Role.allows(need) {
		return Hive{}, &ForbiddenError{Role: h.Role}
	}
	return h, nil
}

func validStatus(s string) error {
	if !slices.Contains(Statuses, s) {
		return fmt.Errorf("store: invalid status %q", s)
	}
	return nil
}

// CreateHive stores a new hive with the fields of h in apiary h.ApiaryID,
// where actor must be owner or editor (ErrNotFound if it does not reach the
// apiary, else a *ForbiddenError). ID and times are set here; an empty
// status becomes StatusActive. h.Boxes are stored with new IDs; the caller
// validates them.
func (s *Store) CreateHive(ctx context.Context, actor Actor, h Hive) (Hive, error) {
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
		if _, err := requireRole(ctx, tx, actor, h.ApiaryID, RoleEditor); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO hives (id, apiary_id, name, notes, installation_date, status, position_row, position_col, settings, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			h.ID, h.ApiaryID, h.Name, h.Notes, optTime(h.InstallationDate), h.Status, h.PositionRow, h.PositionCol, string(settings), now, now)
		if err != nil {
			return fmt.Errorf("store: create hive: %w", err)
		}
		boxes := make([]Box, len(h.Boxes))
		for i, b := range h.Boxes {
			b.ID = s.newID()
			if b.AddedAt.IsZero() {
				b.AddedAt = s.now()
			}
			boxes[i] = b
		}
		return insertBoxes(ctx, tx, h.ID, boxes)
	})
	if err != nil {
		return Hive{}, err
	}
	return s.Hive(ctx, actor, h.ID)
}

// UpdateHive loads hive id, where actor must be owner or editor, lets
// change edit it and stores the result. A new ApiaryID needs the same role
// there (ErrNotFound if the actor does not reach it, else a
// *ForbiddenError) and the same owner (else ErrOtherOwner); the quick
// checks of the hive move with it, and its pending entries in batches of
// other apiaries are cancelled. An error of change is returned as it is
// and nothing is stored.
func (s *Store) UpdateHive(ctx context.Context, actor Actor, id string, change func(*Hive) error) (Hive, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		h, err := writableHive(ctx, tx, actor, id, RoleEditor)
		if err != nil {
			return err
		}
		apiary := h.ApiaryID
		if err := change(&h); err != nil {
			return err
		}
		if h.ApiaryID != apiary {
			if _, err := requireRole(ctx, tx, actor, h.ApiaryID, RoleEditor); err != nil {
				return err
			}
			if err := sameOwner(ctx, tx, apiary, h.ApiaryID); err != nil {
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
		if h.ApiaryID == apiary {
			return nil
		}
		// Quick checks and varroa counts go along, or helpers of the old
		// apiary would still see them; the hive leaves the queues of
		// batches there.
		for _, table := range []string{"quick_checks", "varroa_counts"} {
			// The table names are constants of this package.
			if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET apiary_id = ? WHERE hive_id = ?`, h.ApiaryID, id); err != nil {
				return fmt.Errorf("store: update hive: %w", err)
			}
		}
		return leaveBatchesElsewhere(ctx, tx, id, h.ApiaryID, s.now())
	})
	if err != nil {
		return Hive{}, err
	}
	return s.Hive(ctx, actor, id)
}

// ErrOtherOwner means a hive would move to an apiary of another owner.
var ErrOtherOwner = fmt.Errorf("store: hive would change its owner: %w", ErrForbidden)

// sameOwner returns ErrOtherOwner unless apiaries from and to have the same
// owner. A hive moved to another owner would take its data along to
// people the owner never shared it with, and a helper who owns the target
// could delete it for good.
func sameOwner(ctx context.Context, tx *sql.Tx, from, to string) error {
	same, err := ownersMatch(ctx, tx, from, to)
	if err != nil {
		return err
	}
	if !same {
		return ErrOtherOwner
	}
	return nil
}

// ownersMatch reports whether apiaries from and to have the same owner.
func ownersMatch(ctx context.Context, tx *sql.Tx, from, to string) (bool, error) {
	var same bool
	err := tx.QueryRowContext(ctx, `SELECT f.owner_sub = t.owner_sub FROM apiaries f, apiaries t WHERE f.id = ? AND t.id = ?`, from, to).Scan(&same)
	if err != nil {
		return false, fmt.Errorf("store: owner of apiaries: %w", err)
	}
	return same, nil
}

// DeleteHive removes hive id for good. Only the owner of the apiary may:
// it cannot be undone (stricter than Stockkarte, where editors may). Its
// treatments are held for the medicine record first.
func (s *Store) DeleteHive(ctx context.Context, actor Actor, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := writableHive(ctx, tx, actor, id, RoleOwner); err != nil {
			return err
		}
		if err := holdAdministrations(ctx, tx, s.loc, s.now(), actor.Sub, `h.id = :hive`, sql.Named("hive", id)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM hives WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete hive: %w", err)
		}
		return nil
	})
}

func optTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return FormatTime(*t)
}
