package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
)

// Inspection states, the enum InspectionStatus of Stockkarte.
const (
	InspectionScheduled = "SCHEDULED"
	InspectionOverdue   = "OVERDUE"
	InspectionCompleted = "COMPLETED"
	InspectionCancelled = "CANCELLED"
)

// InspectionStatuses lists every inspection status.
var InspectionStatuses = []string{InspectionScheduled, InspectionOverdue, InspectionCompleted, InspectionCancelled}

var (
	// ErrIDTaken means a record with the ID given exists already.
	ErrIDTaken = errors.New("store: id is taken")
	// ErrReplay means the ID given was already stored by the same actor
	// for the same hive (or apiary): the request is a repeat, nothing was
	// changed and the stored record comes back. It is also ErrIDTaken, so
	// that callers without replays answer 409.
	ErrReplay = fmt.Errorf("store: repeated request: %w", ErrIDTaken)
	// ErrInspectionOtherOwner means an inspection would move to a hive of
	// another owner.
	ErrInspectionOtherOwner = fmt.Errorf("store: inspection would change its owner: %w", ErrForbidden)
	// ErrNotPlanned means a change for a planned inspection met one that
	// is completed or cancelled by now.
	ErrNotPlanned = errors.New("store: inspection is no longer planned")
	// ErrChanged means a change based on an older state of an inspection
	// met one changed by now.
	ErrChanged = errors.New("store: inspection has changed")
	// ErrUnchanged, returned by the change of UpdateInspection, leaves the
	// inspection as it is without an error.
	ErrUnchanged = errors.New("store: nothing to change")
)

// IsPlanned reports whether status is one of a planned inspection.
func IsPlanned(status string) bool {
	return status == InspectionScheduled || status == InspectionOverdue
}

// SameInspection reports whether b holds what a holds: hive, date,
// fields, status, scores, observations in any order and actions as
// UpdateInspection would keep them.
func SameInspection(a, b Inspection) bool {
	if a.HiveID != b.HiveID || !a.Date.Equal(b.Date) || a.IsAllDay != b.IsAllDay || a.Status != b.Status ||
		!reflect.DeepEqual(a.Temperature, b.Temperature) || !reflect.DeepEqual(a.WeatherConditions, b.WeatherConditions) ||
		!reflect.DeepEqual(a.Notes, b.Notes) || !reflect.DeepEqual(a.Scores, b.Scores) {
		return false
	}
	byType := func(obs []Observation) []Observation {
		out := slices.Clone(obs)
		slices.SortFunc(out, func(x, y Observation) int { return strings.Compare(x.Type, y.Type) })
		return out
	}
	if len(a.Observations) != len(b.Observations) {
		return false
	}
	x, y := byType(a.Observations), byType(b.Observations)
	for i := range x {
		if !reflect.DeepEqual(x[i], y[i]) {
			return false
		}
	}
	if len(a.Actions) != len(b.Actions) {
		return false
	}
	kept := make([]bool, len(a.Actions))
next:
	for _, x := range b.Actions {
		for i, old := range a.Actions {
			if !kept[i] && sameAction(old, x) {
				kept[i] = true
				continue next
			}
		}
		return false
	}
	return true
}

// Observation is one observed value of an inspection (Observation of
// Stockkarte): a type such as "strength" or "additional_calm" with a
// number, a text or a flag.
type Observation struct {
	Type   string
	Number *float64
	Text   *string
	Flag   *bool
}

// Scores are the scores of an inspection set by hand, each 0 to 10 or
// nil. Calculated scores are never stored.
type Scores struct {
	Overall, Population, Stores, Queen *float64
}

// Inspection is a Durchsicht of a hive, as one actor sees it.
type Inspection struct {
	ID                string
	HiveID            string
	Date              time.Time
	IsAllDay          bool
	Temperature       *float64
	WeatherConditions *string
	Notes             *string
	Status            string
	Scores            Scores
	Observations      []Observation
	// Actions are the actions done at the inspection, oldest first. They
	// take hive and date of the inspection.
	Actions []Action
	// CreatedBy is the subject that created the inspection, nil once it
	// was erased or its share expired (read only).
	CreatedBy *string
	// OwnerSub is the owner of the apiary of the hive (read only).
	OwnerSub string
	// ApiaryID, InspectionType and Role are those of the apiary of the
	// hive and the role of the actor there (read only).
	ApiaryID       string
	InspectionType string
	Role           Role
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// inspectionColumns need the aliases i (inspections), h (hives),
// a (apiaries) and x (access, or a constant role).
const inspectionColumns = `i.id, i.hive_id, i.date, i.is_all_day, i.temperature, i.weather_conditions, i.notes, i.status,
	i.overall_score, i.population_score, i.stores_score, i.queen_score, i.created_by_sub, a.owner_sub, h.apiary_id, a.inspection_type, x.role,
	i.created_at, i.updated_at`

// inspectionsFrom joins inspections with hive, apiary and the access of
// the actor.
const inspectionsFrom = ` FROM inspections i JOIN hives h ON h.id = i.hive_id JOIN apiaries a ON a.id = h.apiary_id
	JOIN access x ON x.apiary_id = a.id `

func scanInspection(row scanner) (Inspection, error) {
	var in Inspection
	var date, created, updated string
	var temp, overall, population, stores, queen sql.NullFloat64
	var weather, notes, by sql.NullString
	if err := row.Scan(&in.ID, &in.HiveID, &date, &in.IsAllDay, &temp, &weather, &notes, &in.Status,
		&overall, &population, &stores, &queen, &by, &in.OwnerSub, &in.ApiaryID, &in.InspectionType, &in.Role, &created, &updated); err != nil {
		return Inspection{}, err
	}
	in.Temperature, in.WeatherConditions, in.Notes, in.CreatedBy = optFloat(temp), optString(weather), optString(notes), optString(by)
	in.Scores = Scores{optFloat(overall), optFloat(population), optFloat(stores), optFloat(queen)}
	var err error
	if in.Date, err = parseTime(date); err != nil {
		return Inspection{}, err
	}
	if in.CreatedAt, err = parseTime(created); err != nil {
		return Inspection{}, err
	}
	if in.UpdatedAt, err = parseTime(updated); err != nil {
		return Inspection{}, err
	}
	return in, nil
}

// queryInspections runs q and loads the observations and actions of the
// result.
func queryInspections(ctx context.Context, db querier, q string, args ...any) ([]Inspection, error) {
	list, err := scanInspections(ctx, db, q, args...)
	if err != nil {
		return nil, err
	}
	if err := loadObservations(ctx, db, list); err != nil {
		return nil, err
	}
	if err := loadActions(ctx, db, list); err != nil {
		return nil, err
	}
	return list, nil
}

// scanInspections runs q and returns the inspections without observations
// and actions.
func scanInspections(ctx context.Context, db querier, q string, args ...any) ([]Inspection, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("store: inspections: %w", err)
	}
	list := []Inspection{}
	for rows.Next() {
		in, err := scanInspection(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: inspections: %w", err)
		}
		list = append(list, in)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("store: inspections: %w", err)
	}
	return list, nil
}

// loadObservations fills the observations of list with one query.
func loadObservations(ctx context.Context, db querier, list []Inspection) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]string, len(list))
	for i, in := range list {
		ids[i] = in.ID
	}
	obs, err := observationsOf(ctx, db, ids)
	if err != nil {
		return err
	}
	for i := range list {
		list[i].Observations = obs[list[i].ID]
		if list[i].Observations == nil {
			list[i].Observations = []Observation{}
		}
	}
	return nil
}

// observationsOf returns the observations of the inspections ids by
// inspection, each by type, with one query.
func observationsOf(ctx context.Context, db querier, ids []string) (map[string][]Observation, error) {
	rows, err := db.QueryContext(ctx, `SELECT inspection_id, type, numeric_value, text_value, boolean_value FROM inspection_observations
		WHERE inspection_id IN (SELECT value FROM json_each(?)) ORDER BY inspection_id, type`, idList(ids))
	if err != nil {
		return nil, fmt.Errorf("store: observations: %w", err)
	}
	defer rows.Close()
	out := map[string][]Observation{}
	for rows.Next() {
		var id string
		var o Observation
		var num sql.NullFloat64
		var text sql.NullString
		var flag sql.NullBool
		if err := rows.Scan(&id, &o.Type, &num, &text, &flag); err != nil {
			return nil, fmt.Errorf("store: observations: %w", err)
		}
		o.Number, o.Text = optFloat(num), optString(text)
		if flag.Valid {
			o.Flag = &flag.Bool
		}
		out[id] = append(out[id], o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: observations: %w", err)
	}
	return out, nil
}

func (s *Store) insertObservations(ctx context.Context, tx *sql.Tx, id string, obs []Observation) error {
	for _, o := range obs {
		_, err := tx.ExecContext(ctx, `INSERT INTO inspection_observations (id, inspection_id, type, numeric_value, text_value, boolean_value)
			VALUES (?, ?, ?, ?, ?, ?)`, s.newID(), id, o.Type, o.Number, o.Text, o.Flag)
		if err != nil {
			return fmt.Errorf("store: insert observation: %w", err)
		}
	}
	return nil
}

// startOfDay is 00:00 in loc of the day of t in loc. The next day starts
// at AddDate(0, 0, 1), which keeps days of 23 or 25 hours right.
func startOfDay(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

// markOverdue sets every SCHEDULED inspection dated before today (in the
// time zone of the club) to OVERDUE, in place of the cron job of
// Stockkarte. It runs before every read of inspections and writes only
// when there is something to change.
func (s *Store) markOverdue(ctx context.Context) error {
	today := FormatTime(startOfDay(s.now(), s.loc))
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM inspections WHERE status = 'SCHEDULED' AND date < ? LIMIT 1`, today).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: overdue inspections: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE inspections SET status = 'OVERDUE' WHERE status = 'SCHEDULED' AND date < ?`, today); err != nil {
		return fmt.Errorf("store: overdue inspections: %w", err)
	}
	return nil
}

// Due selects inspections by their due date.
type Due int

const (
	// DueAny selects by the other fields of InspectionFilter.
	DueAny Due = iota
	// DueOverdue selects the OVERDUE inspections.
	DueOverdue
	// DueToday selects the SCHEDULED inspections of the current day in
	// the time zone of the club.
	DueToday
)

// InspectionFilter selects inspections an actor reaches.
type InspectionFilter struct {
	// ApiaryID limits the list to one apiary; the actor must reach it,
	// else Inspections fails with ErrNotFound. Empty means all.
	ApiaryID string
	// HiveID limits the list to one hive; empty means all.
	HiveID string
	// From and To limit the date, both inclusive; nil means open.
	From, To *time.Time
	// Status limits the list to one status; empty means all.
	Status string
	// Due other than DueAny lists those inspections, oldest first.
	Due Due
}

// Inspections returns the inspections of the hives actor reaches that
// match f, newest first.
func (s *Store) Inspections(ctx context.Context, actor Actor, f InspectionFilter) ([]Inspection, error) {
	if err := s.markOverdue(ctx); err != nil {
		return nil, err
	}
	q := accessCTE + `SELECT ` + inspectionColumns + inspectionsFrom + `WHERE 1 = 1`
	args := actor.args()
	if f.ApiaryID != "" {
		if _, err := requireRole(ctx, s.db, actor, f.ApiaryID, RoleViewer); err != nil {
			return nil, err
		}
		q += ` AND h.apiary_id = :apiary`
		args = append(args, sql.Named("apiary", f.ApiaryID))
	}
	if f.HiveID != "" {
		q += ` AND i.hive_id = :hive`
		args = append(args, sql.Named("hive", f.HiveID))
	}
	if f.From != nil {
		q += ` AND i.date >= :from`
		args = append(args, sql.Named("from", FormatTime(*f.From)))
	}
	if f.To != nil {
		q += ` AND i.date <= :to`
		args = append(args, sql.Named("to", FormatTime(*f.To)))
	}
	if f.Status != "" {
		q += ` AND i.status = :status`
		args = append(args, sql.Named("status", f.Status))
	}
	switch f.Due {
	case DueOverdue:
		q += ` AND i.status = 'OVERDUE' ORDER BY i.date, i.id`
	case DueToday:
		today := startOfDay(s.now(), s.loc)
		q += ` AND i.status = 'SCHEDULED' AND i.date >= :today AND i.date < :tomorrow ORDER BY i.date, i.id`
		args = append(args, sql.Named("today", FormatTime(today)), sql.Named("tomorrow", FormatTime(today.AddDate(0, 0, 1))))
	default:
		q += ` ORDER BY i.date DESC, i.id DESC`
	}
	return queryInspections(ctx, s.db, q, args...)
}

// CompletedInspections returns at most limit COMPLETED inspections of hive
// hiveID, newest first, with their observations but without actions; an
// empty list if actor does not reach the hive. Unlike Inspections it only
// reads: overdue inspections stay as they are.
func (s *Store) CompletedInspections(ctx context.Context, actor Actor, hiveID string, limit int) ([]Inspection, error) {
	list, err := scanInspections(ctx, s.db, accessCTE+`SELECT `+inspectionColumns+inspectionsFrom+
		`WHERE i.hive_id = :hive AND i.status = 'COMPLETED' ORDER BY i.date DESC, i.id DESC LIMIT :limit`,
		actor.args(sql.Named("hive", hiveID), sql.Named("limit", limit))...)
	if err != nil {
		return nil, err
	}
	if err := loadObservations(ctx, s.db, list); err != nil {
		return nil, err
	}
	return list, nil
}

// Inspection returns inspection id with its observations if actor reaches
// the apiary of its hive, or ErrNotFound.
func (s *Store) Inspection(ctx context.Context, actor Actor, id string) (Inspection, error) {
	if err := s.markOverdue(ctx); err != nil {
		return Inspection{}, err
	}
	return getInspection(ctx, s.db, actor, id, RoleViewer)
}

// getInspection returns inspection id with its observations if actor's
// role at its apiary is at least need: ErrNotFound if the actor does not
// reach it, else a *ForbiddenError.
func getInspection(ctx context.Context, q querier, actor Actor, id string, need Role) (Inspection, error) {
	list, err := queryInspections(ctx, q, accessCTE+`SELECT `+inspectionColumns+inspectionsFrom+`WHERE i.id = :id`,
		actor.args(sql.Named("id", id))...)
	if err != nil {
		return Inspection{}, err
	}
	if len(list) == 0 {
		return Inspection{}, ErrNotFound
	}
	if !list[0].Role.allows(need) {
		return Inspection{}, &ForbiddenError{Role: list[0].Role}
	}
	return list[0], nil
}

func validInspection(in Inspection) error {
	if !slices.Contains(InspectionStatuses, in.Status) {
		return fmt.Errorf("store: invalid inspection status %q", in.Status)
	}
	return nil
}

// CreateInspection stores a new inspection with the fields of in for hive
// in.HiveID, where actor must be owner or editor (ErrNotFound if it does
// not reach the hive, else a *ForbiddenError). An empty ID gets a new one;
// a taken one is ErrIDTaken, unless the actor created it for the same hive:
// then nothing changes and the stored inspection (ID, hive, status and date)
// comes back with ErrReplay. An empty status is SCHEDULED for a date in
// the future, else COMPLETED. The actor is stored as the creator of the
// inspection and its actions; their frames go to the brood boxes of the
// hive.
func (s *Store) CreateInspection(ctx context.Context, actor Actor, in Inspection) (Inspection, error) {
	var out Inspection
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		out, err = s.createInspectionTx(ctx, tx, actor, in)
		return err
	})
	if errors.Is(err, ErrReplay) {
		return out, err
	}
	if err != nil {
		return Inspection{}, err
	}
	return out, nil
}

// createInspectionTx is CreateInspection within tx, so that a batch
// inspection can store the inspection and its own change together.
func (s *Store) createInspectionTx(ctx context.Context, tx *sql.Tx, actor Actor, in Inspection) (Inspection, error) {
	if in.ID == "" {
		in.ID = s.newID()
	}
	now := s.now()
	if in.Status == "" {
		in.Status = InspectionCompleted
		if in.Date.After(now) {
			in.Status = InspectionScheduled
		}
	}
	if err := validInspection(in); err != nil {
		return Inspection{}, err
	}
	in.CreatedBy = &actor.Sub
	h, err := writableHive(ctx, tx, actor, in.HiveID, RoleEditor)
	if err != nil {
		return Inspection{}, err
	}
	var hive, status, date string
	var by sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT hive_id, status, date, created_by_sub FROM inspections WHERE id = ?`, in.ID).
		Scan(&hive, &status, &date, &by)
	if err == nil {
		if hive != in.HiveID || !by.Valid || by.String != actor.Sub {
			return Inspection{}, ErrIDTaken
		}
		stored := Inspection{ID: in.ID, HiveID: hive, Status: status}
		if stored.Date, err = parseTime(date); err != nil {
			return Inspection{}, err
		}
		return stored, ErrReplay
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Inspection{}, fmt.Errorf("store: create inspection: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO inspections (id, hive_id, date, is_all_day, temperature, weather_conditions, notes, status,
		created_by_sub, overall_score, population_score, stores_score, queen_score, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.ID, in.HiveID, FormatTime(in.Date), in.IsAllDay, in.Temperature, in.WeatherConditions, in.Notes, in.Status,
		actor.Sub, in.Scores.Overall, in.Scores.Population, in.Scores.Stores, in.Scores.Queen, FormatTime(now), FormatTime(now))
	if err != nil {
		return Inspection{}, fmt.Errorf("store: create inspection: %w", err)
	}
	in.ApiaryID, in.InspectionType, in.Role = h.ApiaryID, h.InspectionType, h.Role
	if err := s.insertObservations(ctx, tx, in.ID, in.Observations); err != nil {
		return Inspection{}, err
	}
	frames, err := s.insertInspectionActions(ctx, tx, actor, in, in.Actions)
	if err != nil {
		return Inspection{}, err
	}
	if err := applyFrameDelta(ctx, tx, in.HiveID, frames); err != nil {
		return Inspection{}, err
	}
	if slices.ContainsFunc(in.Actions, isStatusChange) {
		if err := recomputeStatus(ctx, tx, now, in.HiveID); err != nil {
			return Inspection{}, err
		}
	}
	if err := s.inspectionTasks(ctx, tx, in, nil); err != nil {
		return Inspection{}, err
	}
	in.CreatedAt, in.UpdatedAt = now, now
	return in, nil
}

// UpdateInspection loads inspection id, where actor must be owner or
// editor, lets change edit it and stores the result; the observations are
// replaced by those change leaves. The actions change leaves replace the
// old ones (updateActions of Stockkarte): an old action with the same
// type, notes and details stays with its ID and creator, the others go,
// and new ones get the actor as their creator; a new treatment that is the
// only one of its product against one old one of it that goes keeps its
// exact quantity (keepStoredQuantities). Only the difference of their
// frames goes to the brood boxes of the hive the inspection has
// afterwards. Its actions follow a new hive or date. If a status change
// is among the old or new actions, the status of the hive, and of the old
// one after a move, follows the newest. A new HiveID needs the same role
// at the apiary of that hive (ErrNotFound if the actor does not reach it,
// else a *ForbiddenError) and the same owner (else ErrInspectionOtherOwner). An
// error of change is returned as it is and nothing is stored; with
// ErrUnchanged nothing is stored and the inspection comes back.
func (s *Store) UpdateInspection(ctx context.Context, actor Actor, id string, change func(*Inspection) error) (Inspection, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		in, err := getInspection(ctx, tx, actor, id, RoleEditor)
		if err != nil {
			return err
		}
		hive, apiary, date, observed, actions, status := in.HiveID, in.ApiaryID, FormatTime(in.Date), in.Observations, in.Actions, in.Status
		if err := change(&in); err != nil {
			return err
		}
		if in.HiveID != hive {
			target, err := writableHive(ctx, tx, actor, in.HiveID, RoleEditor)
			if err != nil {
				return err
			}
			same, err := ownersMatch(ctx, tx, apiary, target.ApiaryID)
			if err != nil {
				return err
			}
			if !same {
				return ErrInspectionOtherOwner
			}
		}
		if err := validInspection(in); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE inspections SET hive_id = ?, date = ?, is_all_day = ?, temperature = ?, weather_conditions = ?,
			notes = ?, status = ?, overall_score = ?, population_score = ?, stores_score = ?, queen_score = ?, updated_at = ? WHERE id = ?`,
			in.HiveID, FormatTime(in.Date), in.IsAllDay, in.Temperature, in.WeatherConditions, in.Notes, in.Status,
			in.Scores.Overall, in.Scores.Population, in.Scores.Stores, in.Scores.Queen, FormatTime(s.now()), id)
		if err != nil {
			return fmt.Errorf("store: update inspection: %w", err)
		}
		if !reflect.DeepEqual(observed, in.Observations) {
			if _, err := tx.ExecContext(ctx, `DELETE FROM inspection_observations WHERE inspection_id = ?`, id); err != nil {
				return fmt.Errorf("store: update inspection: %w", err)
			}
			if err := s.insertObservations(ctx, tx, id, in.Observations); err != nil {
				return err
			}
		}
		kept := make([]bool, len(actions))
		var added []Action
	next:
		for _, a := range in.Actions {
			for i, old := range actions {
				if !kept[i] && sameAction(old, a) {
					kept[i] = true
					continue next
				}
			}
			added = append(added, a)
		}
		keepStoredQuantities(actions, kept, added)
		delta := 0
		for i, old := range actions {
			if kept[i] {
				continue
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM actions WHERE id = ?`, old.ID); err != nil {
				return fmt.Errorf("store: update inspection: %w", err)
			}
			delta -= old.frameDelta()
		}
		if in.HiveID != hive || FormatTime(in.Date) != date {
			_, err = tx.ExecContext(ctx, `UPDATE actions SET hive_id = ?, date = ? WHERE inspection_id = ?`, in.HiveID, FormatTime(in.Date), id)
			if err != nil {
				return fmt.Errorf("store: update inspection: %w", err)
			}
			for i, old := range actions {
				// The consumption of a treatment or feeding follows the date.
				if kept[i] && consumes(old.Type) {
					if err := s.syncConsumption(ctx, tx, old.ID); err != nil {
						return err
					}
				}
				if kept[i] && old.Type == ActionTreatment {
					if err := s.syncWithdrawalTask(ctx, tx, old.ID); err != nil {
						return err
					}
				}
			}
		}
		frames, err := s.insertInspectionActions(ctx, tx, actor, in, added)
		if err != nil {
			return err
		}
		if err := applyFrameDelta(ctx, tx, in.HiveID, delta+frames); err != nil {
			return err
		}
		// Flags already set on a completed inspection made their tasks
		// then; an edit closes none of them.
		had := observed
		if status != InspectionCompleted {
			had = nil
		}
		if err := s.inspectionTasks(ctx, tx, in, had); err != nil {
			return err
		}
		if slices.ContainsFunc(actions, isStatusChange) || slices.ContainsFunc(in.Actions, isStatusChange) {
			return recomputeStatus(ctx, tx, s.now(), slices.Compact([]string{in.HiveID, hive})...)
		}
		return nil
	})
	if err != nil && !errors.Is(err, ErrUnchanged) {
		return Inspection{}, err
	}
	return s.Inspection(ctx, actor, id)
}

// DeleteOptions are the options of DeleteInspection.
type DeleteOptions struct {
	// RevertFrames takes the frames of the actions of the inspection back
	// from the brood boxes first, else the boxes stay.
	RevertFrames bool
	// IfUpdatedAt, if set, is the time of the last change the delete is
	// based on: an inspection changed since then stays (ErrChanged).
	IfUpdatedAt *time.Time
	// CommandID, if set, is the id the client gave the delete: a tombstone
	// keeps it, so that a repeat succeeds without the inspection.
	CommandID string
}

// DeletionRetention is how long the tombstone of a delete with a command
// id is kept, longer than the 14 days an offline queue keeps a command.
const DeletionRetention = 30 * 24 * time.Hour

// DeleteInspection removes inspection id with its observations and
// actions, where actor must be owner or editor. With a status change
// among its actions the status of the hive follows the newest one left.
// Access is checked before every precondition of o. Without the
// inspection, a delete with the command id of a tombstone is a repeat and
// succeeds if actor is owner or editor of its apiary today; else it is
// ErrNotFound.
func (s *Store) DeleteInspection(ctx context.Context, actor Actor, id string, o DeleteOptions) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		in, err := getInspection(ctx, tx, actor, id, RoleEditor)
		if errors.Is(err, ErrNotFound) && o.CommandID != "" {
			return deletedBefore(ctx, tx, actor, id, o.CommandID)
		}
		if err != nil {
			return err
		}
		if o.IfUpdatedAt != nil && !o.IfUpdatedAt.Equal(in.UpdatedAt) {
			return ErrChanged
		}
		if o.RevertFrames {
			frames, err := inspectionFrames(ctx, tx, id)
			if err != nil {
				return err
			}
			if err := applyFrameDelta(ctx, tx, in.HiveID, -frames); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM inspections WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete inspection: %w", err)
		}
		if o.CommandID != "" {
			_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO inspection_deletions (inspection_id, command_id, apiary_id, deleted_at) VALUES (?, ?, ?, ?)`,
				id, o.CommandID, in.ApiaryID, FormatTime(s.now()))
			if err != nil {
				return fmt.Errorf("store: delete inspection: %w", err)
			}
		}
		if slices.ContainsFunc(in.Actions, isStatusChange) {
			return recomputeStatus(ctx, tx, s.now(), in.HiveID)
		}
		return nil
	})
}

// deletedBefore returns nil if inspection id was deleted with command and
// actor is owner or editor of its apiary today, else ErrNotFound: the
// answer tells nothing about inspections of others.
func deletedBefore(ctx context.Context, q querier, actor Actor, id, command string) error {
	var apiary string
	err := q.QueryRowContext(ctx, `SELECT apiary_id FROM inspection_deletions WHERE inspection_id = ? AND command_id = ?`, id, command).Scan(&apiary)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("store: inspection deletion: %w", err)
	}
	if _, err := requireRole(ctx, q, actor, apiary, RoleEditor); err != nil {
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrForbidden) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// PurgeDeletions deletes the tombstones of deletes older than
// DeletionRetention and returns how many.
func (s *Store) PurgeDeletions(ctx context.Context) (int, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM inspection_deletions WHERE deleted_at < ?`, FormatTime(s.now().Add(-DeletionRetention)))
	if err != nil {
		return 0, fmt.Errorf("store: purge deletions: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: purge deletions: %w", err)
	}
	return int(n), nil
}
