package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"
)

// Action types, the enum ActionType of Stockkarte.
const (
	ActionFeeding          = "FEEDING"
	ActionTreatment        = "TREATMENT"
	ActionFrame            = "FRAME"
	ActionHarvest          = "HARVEST"
	ActionBoxConfiguration = "BOX_CONFIGURATION"
	ActionMaintenance      = "MAINTENANCE"
	ActionNote             = "NOTE"
	ActionStatusChange     = "STATUS_CHANGE"
	ActionSplit            = "SPLIT"
	ActionOther            = "OTHER"
)

// ActionTypes lists every action type of Stockkarte, in the order of its
// enum; the table knows them all.
var ActionTypes = []string{ActionFeeding, ActionTreatment, ActionFrame, ActionHarvest, ActionBoxConfiguration,
	ActionMaintenance, ActionNote, ActionStatusChange, ActionSplit, ActionOther}

// SupportedActionTypes are the action types the module stores. SPLIT
// and HARVEST are among them, but only a split of a hive (SplitHive) and
// the finish of a harvest (FinalizeHarvest) create them.
var SupportedActionTypes = []string{ActionFeeding, ActionTreatment, ActionFrame, ActionHarvest, ActionBoxConfiguration, ActionMaintenance,
	ActionNote, ActionStatusChange, ActionSplit, ActionOther}

// ErrHarvestAction means a HARVEST action was to be changed or deleted on
// its own: it changes only with its harvest (reopen, finalize).
var ErrHarvestAction = errors.New("store: a HARVEST action changes only with its harvest")

// Roles of the two SPLIT actions of a split.
const (
	SplitSource = "SOURCE"
	SplitNew    = "NEW"
)

// QueenDispositions are the values of queenDispositionSchema in
// Stockkarte; the module only stores them until queens come.
var QueenDispositions = []string{"STAYED_WITH_SOURCE", "MOVED_TO_NEW", "NEW_IS_QUEENLESS"}

// Feeding is what a FEEDING action fed (FeedingAction of Stockkarte):
// the old fields FeedType, Amount, Unit and Concentration and the v2
// fields, of which AmountG and SugarG are derived.
type Feeding struct {
	FeedType      string
	Amount        float64
	Unit          string
	Concentration *string
	FeedTypeID    *string
	EnteredAmount *float64
	EnteredUnit   *string
	AmountG       *float64
	Density       *float64
	SugarContent  *float64
	SugarG        *float64
	WaterAddedMl  *float64
}

// BoxSummary is one box of a hive after a change of its boxes.
type BoxSummary struct {
	Type       string `json:"type"`
	FrameCount int    `json:"frameCount"`
}

// BoxConfiguration is a change of the boxes of a hive
// (BoxConfigurationAction of Stockkarte).
type BoxConfiguration struct {
	BoxesAdded, BoxesRemoved   int
	FramesAdded, FramesRemoved int
	TotalBoxes, TotalFrames    int
	// Boxes are the boxes after the change by position, nil if not known.
	Boxes []BoxSummary
}

// Maintenance is what was done to a part of the hive.
type Maintenance struct {
	Component string // BOX, BOTTOM_BOARD, COVER
	Status    string // CLEANED, REPLACED
}

// StatusChange is a change of the status of a hive (StatusChangeAction of
// Stockkarte).
type StatusChange struct {
	// From is the status before; nil on input takes the status of the
	// hive when the action is stored.
	From *string
	To   string
}

// Split is one half of a split (SplitAction of Stockkarte).
type Split struct {
	SplitID string
	Role    string // SplitSource or SplitNew
	// CounterpartHiveID is the other hive of the split, nil once it is
	// deleted, and when read, nil if the actor does not reach it.
	CounterpartHiveID *string
	FramesMoved       int
	QueenDisposition  string
}

// HarvestDetails is the honey a HARVEST action took from its hive
// (HarvestAction of Stockkarte).
type HarvestDetails struct {
	Amount float64
	Unit   string // kg or g
}

// Action is something done at a hive (Action of Stockkarte), alone or at
// an inspection. Only the details of its type are set.
type Action struct {
	ID     string
	HiveID string
	// InspectionID is the inspection the action belongs to, nil for an
	// action of its own. Its hive and date follow the inspection.
	InspectionID *string
	// HarvestID is the harvest that made a HARVEST action when it was
	// finished, nil for every other action (read only).
	HarvestID *string
	// HarvestApiary is the apiary of that harvest, where its honey comes
	// from also after the hive moved; nil without a harvest, and its ID
	// and name nil if the actor does not reach it (read only, filled by
	// Actions).
	HarvestApiary *ApiaryRef
	Type          string
	// Notes holds the content of a NOTE.
	Notes            *string
	Date             time.Time
	Feeding          *Feeding
	Treatment        *Treatment
	Frames           *int // FRAME: frames added (positive) or taken
	BoxConfiguration *BoxConfiguration
	Maintenance      *Maintenance
	StatusChange     *StatusChange
	Split            *Split
	Harvest          *HarvestDetails
	// CreatedBy is the subject that created the action (for a HARVEST
	// whoever finished the harvest), nil once it was erased or its share
	// expired, and for changes of the boxes (read only).
	CreatedBy *string
	// OwnerSub is the owner of the apiary of the hive (read only).
	OwnerSub string
	// ApiaryID and Role are those of the apiary of the hive and the role
	// of the actor there (read only).
	ApiaryID  string
	Role      Role
	CreatedAt time.Time
	UpdatedAt time.Time
	// ClientID is the id the offline queue gave a new action of its own
	// (input only): a repeat finds the action written then.
	ClientID *string `json:",omitempty"`
}

// frameDelta is the number of frames a FRAME action adds, 0 for others.
func (a Action) frameDelta() int {
	if a.Type == ActionFrame && a.Frames != nil {
		return *a.Frames
	}
	return 0
}

// sameAction reports whether the stored action old and the new one a say
// the same: type, notes and details. ID, hive, date, creator and what is
// read only do not count, nor what a feeding or treatment copied from its
// feed type or product and what the module derived. A status change of a
// without From matches any From of old: storing it again would take the
// status of today.
func sameAction(old, a Action) bool {
	if a.StatusChange != nil && a.StatusChange.From == nil && old.StatusChange != nil {
		c := *a.StatusChange
		c.From = old.StatusChange.From
		a.StatusChange = &c
	}
	return old.Type == a.Type && reflect.DeepEqual(old.Notes, a.Notes) && sameFeeding(old.Feeding, a.Feeding) &&
		sameTreatment(old.Treatment, a.Treatment) &&
		reflect.DeepEqual(old.Frames, a.Frames) && reflect.DeepEqual(old.BoxConfiguration, a.BoxConfiguration) &&
		reflect.DeepEqual(old.Maintenance, a.Maintenance) && reflect.DeepEqual(old.StatusChange, a.StatusChange) &&
		reflect.DeepEqual(old.Split, a.Split) && reflect.DeepEqual(old.Harvest, a.Harvest)
}

// validAction checks an action to create or change; a SPLIT only comes
// from SplitHive, a HARVEST from FinalizeHarvest.
func validAction(a Action) error {
	if !slices.Contains(SupportedActionTypes, a.Type) || a.Type == ActionSplit || a.Type == ActionHarvest {
		return fmt.Errorf("store: unsupported action type %q", a.Type)
	}
	missing := a.Type == ActionFeeding && a.Feeding == nil || a.Type == ActionTreatment && a.Treatment == nil ||
		a.Type == ActionFrame && a.Frames == nil ||
		a.Type == ActionBoxConfiguration && a.BoxConfiguration == nil || a.Type == ActionMaintenance && a.Maintenance == nil ||
		a.Type == ActionStatusChange && a.StatusChange == nil
	if missing {
		return fmt.Errorf("store: action of type %s without its details", a.Type)
	}
	if c := a.StatusChange; a.Type == ActionStatusChange {
		if err := validStatus(c.To); err != nil {
			return err
		}
		if c.From != nil {
			if err := validStatus(*c.From); err != nil {
				return err
			}
		}
	}
	return nil
}

// isStatusChange reports whether a is a status change.
func isStatusChange(a Action) bool { return a.Type == ActionStatusChange }

// resolveDetails takes the copies a feeding or treatment makes of its
// feed type or product before a is written (resolveFeeding,
// resolveTreatment); a.HiveID must be set.
func resolveDetails(ctx context.Context, q querier, a *Action) error {
	if err := resolveFeeding(ctx, q, a); err != nil {
		return err
	}
	return resolveTreatment(ctx, q, a)
}

// actionColumns need the aliases ac (actions), h (hives), x (access, or
// a constant role) and those of actionDetails. The owner comes by a
// subquery so that every FROM of actions works without another join.
const actionColumns = `ac.id, ac.hive_id, ac.inspection_id, ac.harvest_id, ac.type, ac.notes, ac.date, ac.created_by_sub,
	(SELECT ow.owner_sub FROM apiaries ow WHERE ow.id = h.apiary_id), h.apiary_id, x.role,
	ac.created_at, ac.updated_at,
	f.action_id IS NOT NULL, f.feed_type, f.amount, f.unit, f.concentration, f.feed_type_id, f.entered_amount, f.entered_unit,
	f.amount_g, f.density, f.sugar_content, f.sugar_g, f.water_added_ml,
	tr.action_id IS NOT NULL, tr.product, tr.product_id, tr.quantity, tr.unit, tr.lot_number, tr.duration, tr.withdrawal_period_days,
	tr.mite_count_method, tr.mite_count_before, tr.mite_count_after, tr.mite_sample_size,
	fr.quantity,
	bc.action_id IS NOT NULL, bc.boxes_added, bc.boxes_removed, bc.frames_added, bc.frames_removed, bc.total_boxes, bc.total_frames, bc.boxes,
	m.component, m.status,
	sc.from_status, sc.to_status,
	sp.split_id, sp.role, sp.counterpart_hive_id, sp.frames_moved, sp.queen_disposition,
	ha.amount, ha.unit`

// actionDetails joins the details of every type: one query for any
// number of actions.
const actionDetails = ` LEFT JOIN feeding_actions f ON f.action_id = ac.id LEFT JOIN treatment_actions tr ON tr.action_id = ac.id
	LEFT JOIN frame_actions fr ON fr.action_id = ac.id
	LEFT JOIN box_configuration_actions bc ON bc.action_id = ac.id LEFT JOIN maintenance_actions m ON m.action_id = ac.id
	LEFT JOIN status_change_actions sc ON sc.action_id = ac.id LEFT JOIN split_actions sp ON sp.action_id = ac.id
	LEFT JOIN harvest_actions ha ON ha.action_id = ac.id `

// actionsFrom joins actions with their hive, the access of the actor and
// their details.
const actionsFrom = ` FROM actions ac JOIN hives h ON h.id = ac.hive_id JOIN access x ON x.apiary_id = h.apiary_id` + actionDetails

func scanAction(row scanner) (Action, error) {
	var a Action
	var inspection, harvest, notes, by, harvestUnit sql.NullString
	var harvestAmount sql.NullFloat64
	var date, created, updated string
	var hasFeeding, hasBoxes bool
	var feedType, unit, concentration, feedTypeID, enteredUnit, boxes, component, status sql.NullString
	var fromStatus, toStatus, splitID, splitRole, counterpart, queen sql.NullString
	var amount, enteredAmount, amountG, density, sugarContent, sugarG, water sql.NullFloat64
	var frames, boxesAdded, boxesRemoved, framesAdded, framesRemoved, totalBoxes, totalFrames, framesMoved sql.NullInt64
	var hasTreatment bool
	var product, productID, treatmentUnit, lot, duration, miteMethod sql.NullString
	var treatmentQuantity, miteBefore, miteAfter sql.NullFloat64
	var withdrawal, sampleSize sql.NullInt64
	if err := row.Scan(&a.ID, &a.HiveID, &inspection, &harvest, &a.Type, &notes, &date, &by, &a.OwnerSub, &a.ApiaryID, &a.Role, &created, &updated,
		&hasFeeding, &feedType, &amount, &unit, &concentration, &feedTypeID, &enteredAmount, &enteredUnit,
		&amountG, &density, &sugarContent, &sugarG, &water,
		&hasTreatment, &product, &productID, &treatmentQuantity, &treatmentUnit, &lot, &duration, &withdrawal,
		&miteMethod, &miteBefore, &miteAfter, &sampleSize,
		&frames,
		&hasBoxes, &boxesAdded, &boxesRemoved, &framesAdded, &framesRemoved, &totalBoxes, &totalFrames, &boxes,
		&component, &status,
		&fromStatus, &toStatus,
		&splitID, &splitRole, &counterpart, &framesMoved, &queen,
		&harvestAmount, &harvestUnit); err != nil {
		return Action{}, err
	}
	a.InspectionID, a.HarvestID, a.Notes, a.CreatedBy = optString(inspection), optString(harvest), optString(notes), optString(by)
	var err error
	if a.Date, err = parseTime(date); err != nil {
		return Action{}, err
	}
	if a.CreatedAt, err = parseTime(created); err != nil {
		return Action{}, err
	}
	if a.UpdatedAt, err = parseTime(updated); err != nil {
		return Action{}, err
	}
	if hasFeeding {
		a.Feeding = &Feeding{
			FeedType: feedType.String, Amount: amount.Float64, Unit: unit.String, Concentration: optString(concentration),
			FeedTypeID: optString(feedTypeID), EnteredAmount: optFloat(enteredAmount), EnteredUnit: optString(enteredUnit),
			AmountG: optFloat(amountG), Density: optFloat(density), SugarContent: optFloat(sugarContent), SugarG: optFloat(sugarG),
			WaterAddedMl: optFloat(water),
		}
	}
	if hasTreatment {
		a.Treatment = &Treatment{
			Product: product.String, ProductID: optString(productID), Quantity: optFloat(treatmentQuantity), Unit: treatmentUnit.String,
			LotNumber: optString(lot), Duration: optString(duration), WithdrawalPeriodDays: optInt(withdrawal),
			MiteCountMethod: optString(miteMethod), MiteCountBefore: optFloat(miteBefore), MiteCountAfter: optFloat(miteAfter),
			MiteSampleSize: optInt(sampleSize),
		}
	}
	if frames.Valid {
		n := int(frames.Int64)
		a.Frames = &n
	}
	if hasBoxes {
		a.BoxConfiguration = &BoxConfiguration{
			BoxesAdded: int(boxesAdded.Int64), BoxesRemoved: int(boxesRemoved.Int64),
			FramesAdded: int(framesAdded.Int64), FramesRemoved: int(framesRemoved.Int64),
			TotalBoxes: int(totalBoxes.Int64), TotalFrames: int(totalFrames.Int64),
		}
		if boxes.Valid {
			if err := json.Unmarshal([]byte(boxes.String), &a.BoxConfiguration.Boxes); err != nil {
				return Action{}, fmt.Errorf("stored boxes of an action: %w", err)
			}
		}
	}
	if component.Valid {
		a.Maintenance = &Maintenance{Component: component.String, Status: status.String}
	}
	if toStatus.Valid {
		a.StatusChange = &StatusChange{From: optString(fromStatus), To: toStatus.String}
	}
	if splitID.Valid {
		a.Split = &Split{SplitID: splitID.String, Role: splitRole.String, CounterpartHiveID: optString(counterpart),
			FramesMoved: int(framesMoved.Int64), QueenDisposition: queen.String}
	}
	if harvestAmount.Valid {
		a.Harvest = &HarvestDetails{Amount: harvestAmount.Float64, Unit: harvestUnit.String}
	}
	return a, nil
}

// queryActions runs q, which selects actionColumns.
func queryActions(ctx context.Context, db querier, q string, args ...any) ([]Action, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("store: actions: %w", err)
	}
	defer rows.Close()
	list := []Action{}
	for rows.Next() {
		a, err := scanAction(rows)
		if err != nil {
			return nil, fmt.Errorf("store: actions: %w", err)
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: actions: %w", err)
	}
	return list, nil
}

// loadActions fills the actions of the inspections of list with one
// query, oldest first; they take apiary and role of their inspection.
func loadActions(ctx context.Context, db querier, list []Inspection) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]string, len(list))
	index := make(map[string]int, len(list))
	for i, in := range list {
		ids[i], index[in.ID] = in.ID, i
		list[i].Actions = []Action{}
	}
	actions, err := queryActions(ctx, db, `SELECT `+actionColumns+` FROM actions ac JOIN hives h ON h.id = ac.hive_id
		JOIN (SELECT '' AS role) x`+actionDetails+`WHERE ac.inspection_id IN (SELECT value FROM json_each(?)) ORDER BY ac.date, ac.id`,
		idList(ids))
	if err != nil {
		return err
	}
	for _, a := range actions {
		in := &list[index[*a.InspectionID]]
		a.ApiaryID, a.Role = in.ApiaryID, in.Role
		in.Actions = append(in.Actions, a)
	}
	return nil
}

// insertAction stores a with its details; ID, hive, date and creator must
// be set.
func insertAction(ctx context.Context, tx *sql.Tx, a Action, now time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO actions (id, hive_id, inspection_id, harvest_id, type, notes, date, created_by_sub, created_at,
		updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.HiveID, a.InspectionID, a.HarvestID, a.Type, a.Notes, FormatTime(a.Date), a.CreatedBy, FormatTime(now), FormatTime(now))
	if err != nil {
		return fmt.Errorf("store: insert action: %w", err)
	}
	return insertActionDetails(ctx, tx, a)
}

// insertActionDetails stores the details of the type of a.
func insertActionDetails(ctx context.Context, tx *sql.Tx, a Action) error {
	var err error
	switch a.Type {
	case ActionFeeding:
		f := a.Feeding
		_, err = tx.ExecContext(ctx, `INSERT INTO feeding_actions (action_id, feed_type, amount, unit, concentration, feed_type_id,
			entered_amount, entered_unit, amount_g, density, sugar_content, sugar_g, water_added_ml) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			a.ID, f.FeedType, f.Amount, f.Unit, f.Concentration, f.FeedTypeID, f.EnteredAmount, f.EnteredUnit, f.AmountG, f.Density,
			f.SugarContent, f.SugarG, f.WaterAddedMl)
	case ActionTreatment:
		t := a.Treatment
		_, err = tx.ExecContext(ctx, `INSERT INTO treatment_actions (action_id, product, product_id, quantity, unit, lot_number, duration,
			withdrawal_period_days, mite_count_method, mite_count_before, mite_count_after, mite_sample_size)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			a.ID, t.Product, t.ProductID, t.Quantity, t.Unit, t.LotNumber, t.Duration, t.WithdrawalPeriodDays, t.MiteCountMethod,
			t.MiteCountBefore, t.MiteCountAfter, t.MiteSampleSize)
	case ActionFrame:
		_, err = tx.ExecContext(ctx, `INSERT INTO frame_actions (action_id, quantity) VALUES (?, ?)`, a.ID, *a.Frames)
	case ActionBoxConfiguration:
		b := a.BoxConfiguration
		var boxes *string
		if b.Boxes != nil {
			j, _ := json.Marshal(b.Boxes) // a list of plain structs always marshals
			s := string(j)
			boxes = &s
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO box_configuration_actions (action_id, boxes_added, boxes_removed, frames_added,
			frames_removed, total_boxes, total_frames, boxes) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			a.ID, b.BoxesAdded, b.BoxesRemoved, b.FramesAdded, b.FramesRemoved, b.TotalBoxes, b.TotalFrames, boxes)
	case ActionMaintenance:
		_, err = tx.ExecContext(ctx, `INSERT INTO maintenance_actions (action_id, component, status) VALUES (?, ?, ?)`,
			a.ID, a.Maintenance.Component, a.Maintenance.Status)
	case ActionStatusChange:
		// Without a status before, the one of the hive now (createActionDetails).
		_, err = tx.ExecContext(ctx, `INSERT INTO status_change_actions (action_id, from_status, to_status)
			VALUES (?, COALESCE(?, (SELECT status FROM hives WHERE id = ?)), ?)`, a.ID, a.StatusChange.From, a.HiveID, a.StatusChange.To)
	case ActionSplit:
		p := a.Split
		_, err = tx.ExecContext(ctx, `INSERT INTO split_actions (action_id, split_id, role, counterpart_hive_id, frames_moved, queen_disposition)
			VALUES (?, ?, ?, ?, ?, ?)`, a.ID, p.SplitID, p.Role, p.CounterpartHiveID, p.FramesMoved, p.QueenDisposition)
	case ActionHarvest:
		_, err = tx.ExecContext(ctx, `INSERT INTO harvest_actions (action_id, amount, unit) VALUES (?, ?, ?)`, a.ID, a.Harvest.Amount, a.Harvest.Unit)
	}
	if err != nil {
		return fmt.Errorf("store: insert action details: %w", err)
	}
	return nil
}

// ActionFilter selects actions an actor reaches.
type ActionFilter struct {
	// ApiaryID limits the list to one apiary; the actor must reach it,
	// else Actions fails with ErrNotFound. Empty means all.
	ApiaryID string
	// HiveID and Type limit the list; empty means all.
	HiveID, Type string
	// From and To limit the date, both inclusive; nil means open.
	From, To *time.Time
}

// Actions returns the actions at the hives actor reaches that match f,
// newest first, with one query for any number.
func (s *Store) Actions(ctx context.Context, actor Actor, f ActionFilter) ([]Action, error) {
	q := accessCTE + `SELECT ` + actionColumns + actionsFrom + `WHERE 1 = 1`
	args := actor.args()
	if f.ApiaryID != "" {
		if _, err := requireRole(ctx, s.db, actor, f.ApiaryID, RoleViewer); err != nil {
			return nil, err
		}
		q += ` AND h.apiary_id = :apiary`
		args = append(args, sql.Named("apiary", f.ApiaryID))
	}
	if f.HiveID != "" {
		q += ` AND ac.hive_id = :hive`
		args = append(args, sql.Named("hive", f.HiveID))
	}
	if f.Type != "" {
		q += ` AND ac.type = :type`
		args = append(args, sql.Named("type", f.Type))
	}
	if f.From != nil {
		q += ` AND ac.date >= :from`
		args = append(args, sql.Named("from", FormatTime(*f.From)))
	}
	if f.To != nil {
		q += ` AND ac.date <= :to`
		args = append(args, sql.Named("to", FormatTime(*f.To)))
	}
	list, err := queryActions(ctx, s.db, q+` ORDER BY ac.date DESC, ac.id`, args...)
	if err != nil {
		return nil, err
	}
	if err := hideCounterparts(ctx, s.db, actor, list); err != nil {
		return nil, err
	}
	if err := harvestApiaries(ctx, s.db, actor, list); err != nil {
		return nil, err
	}
	return list, nil
}

// ApiaryRef names an apiary; ID and Name are nil where the reader does
// not reach it.
type ApiaryRef struct {
	ID, Name *string
}

// harvestApiaries fills HarvestApiary of the actions in list that a
// harvest made, with one query.
func harvestApiaries(ctx context.Context, q querier, actor Actor, list []Action) error {
	var ids []string
	for _, a := range list {
		if a.HarvestID != nil {
			ids = append(ids, *a.HarvestID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.QueryContext(ctx, accessCTE+`SELECT hv.id, CASE WHEN x.role IS NULL THEN NULL ELSE a.id END,
		CASE WHEN x.role IS NULL THEN NULL ELSE a.name END
		FROM harvests hv JOIN apiaries a ON a.id = hv.apiary_id LEFT JOIN access x ON x.apiary_id = a.id
		WHERE hv.id IN (SELECT value FROM json_each(:ids))`, actor.args(sql.Named("ids", idList(ids)))...)
	if err != nil {
		return fmt.Errorf("store: apiaries of harvests: %w", err)
	}
	defer rows.Close()
	refs := map[string]ApiaryRef{}
	for rows.Next() {
		var id string
		var apiary, name sql.NullString
		if err := rows.Scan(&id, &apiary, &name); err != nil {
			return fmt.Errorf("store: apiaries of harvests: %w", err)
		}
		refs[id] = ApiaryRef{ID: optString(apiary), Name: optString(name)}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: apiaries of harvests: %w", err)
	}
	for i := range list {
		if a := list[i]; a.HarvestID != nil {
			if ref, ok := refs[*a.HarvestID]; ok {
				list[i].HarvestApiary = &ref
			}
		}
	}
	return nil
}

// hideCounterparts drops the counterpart of every split in list that
// actor does not reach, with one query: a link to a hive of an apiary
// the actor was never shared must not show.
func hideCounterparts(ctx context.Context, q querier, actor Actor, list []Action) error {
	var ids []string
	for _, a := range list {
		if a.Split != nil && a.Split.CounterpartHiveID != nil {
			ids = append(ids, *a.Split.CounterpartHiveID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	reached, err := reachedHives(ctx, q, actor, ids)
	if err != nil {
		return err
	}
	for i := range list {
		if p := list[i].Split; p != nil && p.CounterpartHiveID != nil && !reached[*p.CounterpartHiveID] {
			c := *p
			c.CounterpartHiveID = nil
			list[i].Split = &c
		}
	}
	return nil
}

// reachedHives returns which of the hives ids actor reaches.
func reachedHives(ctx context.Context, q querier, actor Actor, ids []string) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, accessCTE+`SELECT h.id FROM hives h JOIN access x ON x.apiary_id = h.apiary_id
		WHERE h.id IN (SELECT value FROM json_each(:ids))`, actor.args(sql.Named("ids", idList(ids)))...)
	if err != nil {
		return nil, fmt.Errorf("store: reached hives: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("store: reached hives: %w", err)
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: reached hives: %w", err)
	}
	return out, nil
}

// getAction returns action id if actor's role at its apiary is at least
// need: ErrNotFound if the actor does not reach it, else a
// *ForbiddenError.
func getAction(ctx context.Context, q querier, actor Actor, id string, need Role) (Action, error) {
	list, err := queryActions(ctx, q, accessCTE+`SELECT `+actionColumns+actionsFrom+`WHERE ac.id = :id`,
		actor.args(sql.Named("id", id))...)
	if err != nil {
		return Action{}, err
	}
	if len(list) == 0 {
		return Action{}, ErrNotFound
	}
	if !list[0].Role.allows(need) {
		return Action{}, &ForbiddenError{Role: list[0].Role}
	}
	if err := hideCounterparts(ctx, q, actor, list); err != nil {
		return Action{}, err
	}
	return list[0], nil
}

// CreateAction stores an action of its own (no inspection) with the
// fields of a at hive a.HiveID, where actor must be owner or editor
// (ErrNotFound if it does not reach the hive, else a *ForbiddenError).
// The actor is stored as its creator; a zero date is now. Frames of a
// FRAME action do not change the boxes: only actions at inspections do.
// A status change sets the status of the hive if it is the newest. A
// treatment takes name and withdrawal period of its product
// (ErrUnknownProduct if the keeper may not use it) and books its
// consumption; a feeding takes label, density and sugar content of its
// feed type (ErrUnknownFeedType) and its derived amounts.
func (s *Store) CreateAction(ctx context.Context, actor Actor, a Action) (Action, error) {
	a, _, err := s.CreateActionOnce(ctx, actor, a)
	return a, err
}

// CreateActionOnce is CreateAction that reports whether it wrote the
// action. With a.ClientID, after the rights at the hive, an action the
// actor wrote under the same client id comes back with created false if
// the request is the same (nothing is booked again), else
// ErrClientIDReused; only a new action goes through the rules.
func (s *Store) CreateActionOnce(ctx context.Context, actor Actor, a Action) (Action, bool, error) {
	var hash *string
	if a.ClientID != nil {
		h := fingerprintOf(a)
		hash = &h
	}
	a.ID, a.InspectionID, a.CreatedBy = s.newID(), nil, &actor.Sub
	if a.Date.IsZero() {
		a.Date = s.now()
	}
	if err := validAction(a); err != nil {
		return Action{}, false, err
	}
	created := true
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := writableHive(ctx, tx, actor, a.HiveID, RoleEditor); err != nil {
			return err
		}
		if hash != nil {
			id, err := repeatOf(ctx, tx, "actions", "created_by_sub", actor.Sub, *a.ClientID, *hash)
			if err != nil {
				return err
			}
			if id != "" {
				a.ID, created = id, false
				return nil
			}
		}
		if err := resolveDetails(ctx, tx, &a); err != nil {
			return err
		}
		if err := insertAction(ctx, tx, a, s.now()); err != nil {
			return err
		}
		if hash != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE actions SET client_id = ?, client_hash = ? WHERE id = ?`, *a.ClientID, *hash, a.ID); err != nil {
				return fmt.Errorf("store: create action: %w", err)
			}
		}
		if err := s.bookConsumption(ctx, tx, a); err != nil {
			return err
		}
		if err := s.syncWithdrawalTask(ctx, tx, a.ID); err != nil {
			return err
		}
		if isStatusChange(a) {
			return recomputeStatus(ctx, tx, s.now(), a.HiveID)
		}
		return nil
	})
	if err != nil {
		return Action{}, false, err
	}
	out, err := getAction(ctx, s.db, actor, a.ID, RoleViewer)
	return out, created, err
}

// UpdateAction loads action id, where actor must be owner or editor, lets
// change edit date, type, notes and details and stores the result; the
// details are replaced. Hive, inspection and creator stay. A HARVEST
// changes only with its harvest (ErrHarvestAction). An error of
// change is returned as it is and nothing is stored. For an action at an
// inspection the change of its frames goes to the brood boxes, as a PATCH
// of the inspection would do, so the frames of the stored actions stay
// what the boxes got; an action of its own leaves the boxes alone. A
// status change without From keeps the From it had. If the action is or
// was a status change, the status of the hive follows the newest. A
// treatment that changes takes its product anew and rebooks its
// consumption, a feeding that changes its feed type; an unchanged one
// keeps what it copied.
//
// A SPLIT changes only its date and notes (updateSplitActionPair of
// Stockkarte); change must leave its type. A new date goes to the other
// half and to the installation date of the daughter. The actor needs
// write access at the apiaries of both hives (else ErrBothApiaries).
func (s *Store) UpdateAction(ctx context.Context, actor Actor, id string, change func(*Action) error) (Action, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		a, err := getAction(ctx, tx, actor, id, RoleEditor)
		if err != nil {
			return err
		}
		if a.Type == ActionHarvest {
			return ErrHarvestAction
		}
		old := a
		if a.Treatment != nil {
			t := *a.Treatment
			a.Treatment = &t
		}
		if a.Feeding != nil {
			f := *a.Feeding
			a.Feeding = &f
		}
		if err := change(&a); err != nil {
			return err
		}
		a.ID, a.HiveID, a.InspectionID, a.CreatedBy = old.ID, old.HiveID, old.InspectionID, old.CreatedBy
		if old.Type == ActionSplit {
			return s.updateSplitAction(ctx, tx, actor, old, a)
		}
		if a.StatusChange != nil && a.StatusChange.From == nil && old.StatusChange != nil {
			c := *a.StatusChange
			c.From = old.StatusChange.From
			a.StatusChange = &c
		}
		if err := validAction(a); err != nil {
			return err
		}
		if old.Type == ActionTreatment && a.Type == ActionTreatment {
			a.Treatment = keepStoredQuantity(old.Treatment, a.Treatment)
		}
		// Unchanged details keep the copies as they were written.
		switch {
		case old.Type == ActionTreatment && a.Type == ActionTreatment && sameTreatment(old.Treatment, a.Treatment):
			a.Treatment = old.Treatment
		case old.Type == ActionFeeding && a.Type == ActionFeeding && sameFeeding(old.Feeding, a.Feeding):
			a.Feeding = old.Feeding
		default:
			if err := resolveDetails(ctx, tx, &a); err != nil {
				return err
			}
		}
		if a.InspectionID != nil {
			if err := applyFrameDelta(ctx, tx, a.HiveID, a.frameDelta()-old.frameDelta()); err != nil {
				return err
			}
			if err := touchInspection(ctx, tx, *a.InspectionID, s.now()); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE actions SET type = ?, notes = ?, date = ?, updated_at = ? WHERE id = ?`,
			a.Type, a.Notes, FormatTime(a.Date), FormatTime(s.now()), id)
		if err != nil {
			return fmt.Errorf("store: update action: %w", err)
		}
		if err := deleteActionDetails(ctx, tx, id); err != nil {
			return err
		}
		if err := insertActionDetails(ctx, tx, a); err != nil {
			return err
		}
		if err := s.syncConsumption(ctx, tx, id); err != nil {
			return err
		}
		if err := s.syncWithdrawalTask(ctx, tx, id); err != nil {
			return err
		}
		if isStatusChange(a) || isStatusChange(old) {
			return recomputeStatus(ctx, tx, s.now(), a.HiveID)
		}
		return nil
	})
	if err != nil {
		return Action{}, err
	}
	return getAction(ctx, s.db, actor, id, RoleViewer)
}

func deleteActionDetails(ctx context.Context, tx *sql.Tx, id string) error {
	for _, table := range []string{"feeding_actions", "treatment_actions", "frame_actions", "box_configuration_actions", "maintenance_actions",
		"status_change_actions", "split_actions", "harvest_actions"} {
		// The table names are constants of this function.
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE action_id = ?`, id); err != nil {
			return fmt.Errorf("store: delete action details: %w", err)
		}
	}
	return nil
}

// DeleteAction removes action id with its details, where actor must be
// owner or editor; a HARVEST goes only with its harvest (ErrHarvestAction)
// while that harvest exists. One whose harvest was deleted goes like any
// other action.
// The frames of an action at an inspection are taken back
// from the brood boxes, as a PATCH of the inspection without it would do;
// an action of its own leaves the boxes alone. Without a status change
// the status of the hive follows the newest one left; with none left it
// stays.
//
// A SPLIT goes with its other half; hives and boxes stay. The actor needs
// write access at the apiaries of both hives (else ErrBothApiaries). The
// consumption of a treatment goes with it; the treatment is not held for
// the medicine record: deleting it is a correction by the keeper.
func (s *Store) DeleteAction(ctx context.Context, actor Actor, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		a, err := getAction(ctx, tx, actor, id, RoleEditor)
		if err != nil {
			return err
		}
		if a.Type == ActionHarvest && a.HarvestID != nil {
			return ErrHarvestAction
		}
		if a.Type == ActionSplit && a.Split != nil {
			return deleteSplitPair(ctx, tx, actor, a)
		}
		if a.InspectionID != nil {
			if err := applyFrameDelta(ctx, tx, a.HiveID, -a.frameDelta()); err != nil {
				return err
			}
			if err := touchInspection(ctx, tx, *a.InspectionID, s.now()); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM actions WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete action: %w", err)
		}
		if isStatusChange(a) {
			return recomputeStatus(ctx, tx, s.now(), a.HiveID)
		}
		return nil
	})
}

// touchInspection sets updated_at of inspection id: a change of one of
// its actions changes the inspection, so that a patch with ifUpdatedAt
// from before sees it.
func touchInspection(ctx context.Context, tx *sql.Tx, id string, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `UPDATE inspections SET updated_at = ? WHERE id = ?`, FormatTime(now), id); err != nil {
		return fmt.Errorf("store: touch inspection: %w", err)
	}
	return nil
}

// recomputeStatus sets the status of each of hives to to_status of its
// newest STATUS_CHANGE action, by date, then ID
// (recomputeHiveStatusFromChanges of Stockkarte). A hive without one keeps
// its status; updated_at changes only with the status.
func recomputeStatus(ctx context.Context, tx *sql.Tx, now time.Time, hives ...string) error {
	for _, hive := range hives {
		_, err := tx.ExecContext(ctx, `UPDATE hives SET status = n.to_status, updated_at = ?
			FROM (SELECT sc.to_status FROM actions ac JOIN status_change_actions sc ON sc.action_id = ac.id
				WHERE ac.hive_id = ? ORDER BY ac.date DESC, ac.id DESC LIMIT 1) n
			WHERE hives.id = ? AND hives.status <> n.to_status`, FormatTime(now), hive, hive)
		if err != nil {
			return fmt.Errorf("store: status of hive: %w", err)
		}
	}
	return nil
}

// insertInspectionActions stores actions for inspection in, with its
// hive and date and actor as creator, and returns the frames they add.
func (s *Store) insertInspectionActions(ctx context.Context, tx *sql.Tx, actor Actor, in Inspection, actions []Action) (int, error) {
	now, delta := s.now(), 0
	for _, a := range actions {
		a.ID, a.HiveID, a.InspectionID, a.Date, a.CreatedBy = s.newID(), in.HiveID, &in.ID, in.Date, &actor.Sub
		if err := validAction(a); err != nil {
			return 0, err
		}
		if err := resolveDetails(ctx, tx, &a); err != nil {
			return 0, err
		}
		if err := insertAction(ctx, tx, a, now); err != nil {
			return 0, err
		}
		if err := s.bookConsumption(ctx, tx, a); err != nil {
			return 0, err
		}
		if a.Type == ActionTreatment {
			if err := s.syncWithdrawalTask(ctx, tx, a.ID); err != nil {
				return 0, err
			}
		}
		delta += a.frameDelta()
	}
	return delta, nil
}

// inspectionFrames returns the frames the stored FRAME actions of
// inspection id add.
func inspectionFrames(ctx context.Context, tx *sql.Tx, id string) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(fr.quantity), 0) FROM frame_actions fr JOIN actions ac ON ac.id = fr.action_id
		WHERE ac.inspection_id = ?`, id).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("store: frames of inspection: %w", err)
	}
	return n, nil
}

// maxBoxFrames is the most frames a box may hold, the limit of the check
// of boxes; a surplus of frame actions stops there.
const maxBoxFrames = 1000

// applyFrameDelta adds delta frames to the brood boxes of hive
// (applyFrameDeltaToBroodBoxes of Stockkarte): from the topmost brood box
// down, within maxFrameCount and never below 0. A surplus that does not
// fit goes to the topmost brood box, up to maxBoxFrames, so the change is
// not lost; frames beyond 0 are.
func applyFrameDelta(ctx context.Context, tx *sql.Tx, hive string, delta int) error {
	if delta == 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, frame_count, max_frame_count FROM boxes WHERE hive_id = ? AND type = 'BROOD'
		ORDER BY position DESC`, hive)
	if err != nil {
		return fmt.Errorf("store: brood boxes: %w", err)
	}
	type brood struct {
		id               string
		was, frames, max int
	}
	var boxes []brood
	for rows.Next() {
		var b brood
		if err := rows.Scan(&b.id, &b.was, &b.max); err != nil {
			rows.Close()
			return fmt.Errorf("store: brood boxes: %w", err)
		}
		b.frames = b.was
		boxes = append(boxes, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return fmt.Errorf("store: brood boxes: %w", err)
	}
	if len(boxes) == 0 {
		return nil
	}
	remaining := delta
	for i := range boxes {
		b := &boxes[i]
		if remaining > 0 {
			add := min(max(0, b.max-b.frames), remaining)
			b.frames += add
			remaining -= add
		} else if remaining < 0 {
			take := min(b.frames, -remaining)
			b.frames -= take
			remaining += take
		}
	}
	if top := &boxes[0]; remaining > 0 && top.frames < maxBoxFrames {
		top.frames = min(top.frames+remaining, maxBoxFrames)
	}
	for _, b := range boxes {
		if b.frames == b.was {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE boxes SET frame_count = ? WHERE id = ?`, b.frames, b.id); err != nil {
			return fmt.Errorf("store: brood boxes: %w", err)
		}
	}
	return nil
}

// AuthoredAction is an action a subject created at an apiary of someone
// else: only the link, the content belongs to the keeper.
type AuthoredAction struct {
	ID, ApiaryID, HiveID string
	InspectionID         *string
	Date                 time.Time
	Type                 string
}

// authoredActions returns the actions sub created at apiaries of others.
func (s *Store) authoredActions(ctx context.Context, sub string) ([]AuthoredAction, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT ac.id, h.apiary_id, ac.hive_id, ac.inspection_id, ac.date, ac.type FROM actions ac
		JOIN hives h ON h.id = ac.hive_id JOIN apiaries a ON a.id = h.apiary_id
		WHERE ac.created_by_sub = :sub AND a.owner_sub <> :sub ORDER BY ac.date, ac.id`, sql.Named("sub", sub))
	if err != nil {
		return nil, fmt.Errorf("store: authored actions: %w", err)
	}
	defer rows.Close()
	list := []AuthoredAction{}
	for rows.Next() {
		var a AuthoredAction
		var inspection sql.NullString
		var date string
		if err := rows.Scan(&a.ID, &a.ApiaryID, &a.HiveID, &inspection, &date, &a.Type); err != nil {
			return nil, fmt.Errorf("store: authored actions: %w", err)
		}
		a.InspectionID = optString(inspection)
		if a.Date, err = parseTime(date); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: authored actions: %w", err)
	}
	return list, nil
}
