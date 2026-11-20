package store

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"time"
)

// Statuses of a harvest (HarvestStatus of Stockkarte).
const (
	HarvestDraft      = "DRAFT"
	HarvestInProgress = "IN_PROGRESS"
	HarvestCompleted  = "COMPLETED"
)

// HarvestStatuses lists the statuses of a harvest in their order.
var HarvestStatuses = []string{HarvestDraft, HarvestInProgress, HarvestCompleted}

// HarvestError is a harvest that cannot change as asked: Msg goes to the
// caller (400, or 409 with Conflict). It never names a value.
type HarvestError struct {
	Msg      string
	Conflict bool
}

func (e *HarvestError) Error() string { return "store: " + e.Msg }

// The refusals of harvests, with the texts of Stockkarte where it has
// one.
var (
	errHarvestCompleted    = &HarvestError{Msg: "Cannot edit completed harvest. Reopen it first."}
	errHarvestFinished     = &HarvestError{Msg: "Harvest is already completed"}
	errHarvestNoWeight     = &HarvestError{Msg: "Cannot finalize harvest without total weight"}
	errHarvestNotCompleted = &HarvestError{Msg: "Only completed harvests can be reopened"}
	errHarvestDelete       = &HarvestError{Msg: "Cannot delete completed harvest. Reopen it first.", Conflict: true}
	errHarvestInLot        = &HarvestError{Msg: "harvest_in_lot", Conflict: true}
	// ErrUnknownHarvestHive is the one answer for a hive that does not
	// exist, belongs to someone else or to another apiary: it must not
	// tell them apart.
	ErrUnknownHarvestHive = &HarvestError{Msg: "harvestHives: unknown hive"}
	errHarvestHiveTwice   = &HarvestError{Msg: "harvestHives: each hive at most once"}
)

// HarvestHive is a hive of a harvest (HarvestHive of Stockkarte).
type HarvestHive struct {
	ID string
	// HiveID is nil once the hive was deleted for good; HiveName is the
	// copy of its name from the last write of the harvest.
	HiveID      *string
	HiveName    string
	FramesTaken int
	// HoneyAmount and HoneyPercentage are its share of the total weight
	// by frames, nil until a weight is set; HoneyAmountUnit is that of
	// the total.
	HoneyAmount     *float64
	HoneyAmountUnit string
	HoneyPercentage *float64
}

// Harvest is the honey taken at an apiary on one day (Harvest of
// Stockkarte), as one actor sees it.
type Harvest struct {
	ID       string
	ApiaryID string
	Date     time.Time
	Status   string
	// TotalWeight is nil until it is set; TotalWeightUnit is kg or g.
	TotalWeight     *float64
	TotalWeightUnit string
	HoneyType       *string
	WaterContent    *float64
	Notes           *string
	// HoneyLotID is the lot the completed harvest went into;
	// HoneyLotNumber is its number (read only).
	HoneyLotID     *string
	HoneyLotNumber *string
	Hives          []HarvestHive
	// Conflicts are the withdrawal conflicts of its hives, computed when
	// read; nil in the export.
	Conflicts []WithdrawalConflict
	// Role is that of the actor at the apiary (read only).
	Role      Role
	CreatedAt time.Time
	UpdatedAt time.Time
}

// HarvestHiveInput is a hive to harvest: its ID and the frames taken.
type HarvestHiveInput struct {
	HiveID      string
	FramesTaken int
}

// HarvestInput is a new harvest; the caller validates the fields.
type HarvestInput struct {
	ApiaryID     string
	Date         time.Time
	Notes        *string
	HoneyType    *string
	WaterContent *float64
	Hives        []HarvestHiveInput
	// ClientID is the id the offline queue gave the draft: a repeat finds
	// the harvest written then.
	ClientID *string
}

// HarvestFilter selects harvests an actor reaches.
type HarvestFilter struct {
	// ApiaryID limits the list to one apiary; the actor must reach it,
	// else Harvests fails with ErrNotFound. Empty means all.
	ApiaryID string
	// Status limits the list; empty means all.
	Status string
	// From and To limit the date, both inclusive; nil means open.
	From, To *time.Time
}

// harvestColumns need the aliases hv (harvests) and x (access, or a
// constant role).
const harvestColumns = `hv.id, hv.apiary_id, hv.date, hv.status, hv.total_weight, hv.total_weight_unit, hv.honey_type, hv.water_content,
	hv.notes, hv.honey_lot_id, (SELECT l.lot_number FROM honey_lots l WHERE l.id = hv.honey_lot_id), x.role, hv.created_at, hv.updated_at`

const harvestsFrom = ` FROM harvests hv JOIN access x ON x.apiary_id = hv.apiary_id `

func scanHarvest(row scanner) (Harvest, error) {
	var h Harvest
	var weight, water sql.NullFloat64
	var honeyType, notes, lot, lotNumber sql.NullString
	var date, created, updated string
	if err := row.Scan(&h.ID, &h.ApiaryID, &date, &h.Status, &weight, &h.TotalWeightUnit, &honeyType, &water, &notes, &lot, &lotNumber,
		&h.Role, &created, &updated); err != nil {
		return Harvest{}, err
	}
	h.TotalWeight, h.WaterContent, h.HoneyType, h.Notes = optFloat(weight), optFloat(water), optString(honeyType), optString(notes)
	h.HoneyLotID, h.HoneyLotNumber = optString(lot), optString(lotNumber)
	var err error
	if h.Date, err = parseTime(date); err != nil {
		return Harvest{}, err
	}
	if h.CreatedAt, err = parseTime(created); err != nil {
		return Harvest{}, err
	}
	if h.UpdatedAt, err = parseTime(updated); err != nil {
		return Harvest{}, err
	}
	h.Hives = []HarvestHive{}
	return h, nil
}

// queryHarvests runs query, which selects harvestColumns, and loads the
// hives of the harvests with one more query.
func queryHarvests(ctx context.Context, q querier, query string, args ...any) ([]Harvest, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: harvests: %w", err)
	}
	list := []Harvest{}
	for rows.Next() {
		h, err := scanHarvest(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: harvests: %w", err)
		}
		list = append(list, h)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("store: harvests: %w", err)
	}
	if err := loadHarvestHives(ctx, q, list); err != nil {
		return nil, err
	}
	return list, nil
}

// loadHarvestHives fills the hives of the harvests of list, by name.
func loadHarvestHives(ctx context.Context, q querier, list []Harvest) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]string, len(list))
	index := make(map[string]int, len(list))
	for i, h := range list {
		ids[i], index[h.ID] = h.ID, i
	}
	rows, err := q.QueryContext(ctx, `SELECT harvest_id, id, hive_id, hive_name, frames_taken, honey_amount, honey_amount_unit, honey_percentage
		FROM harvest_hives WHERE harvest_id IN (SELECT value FROM json_each(?)) ORDER BY hive_name, id`, idList(ids))
	if err != nil {
		return fmt.Errorf("store: harvest hives: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var harvest string
		var hh HarvestHive
		var hive sql.NullString
		var amount, percentage sql.NullFloat64
		if err := rows.Scan(&harvest, &hh.ID, &hive, &hh.HiveName, &hh.FramesTaken, &amount, &hh.HoneyAmountUnit, &percentage); err != nil {
			return fmt.Errorf("store: harvest hives: %w", err)
		}
		hh.HiveID, hh.HoneyAmount, hh.HoneyPercentage = optString(hive), optFloat(amount), optFloat(percentage)
		h := &list[index[harvest]]
		h.Hives = append(h.Hives, hh)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: harvest hives: %w", err)
	}
	return nil
}

// loadConflicts computes the withdrawal conflicts of the harvests of
// list from the treatments of their hives, with one query.
func loadConflicts(ctx context.Context, q querier, loc *time.Location, list []Harvest) error {
	var ids []string
	for _, h := range list {
		for _, hh := range h.Hives {
			if hh.HiveID != nil {
				ids = append(ids, *hh.HiveID)
			}
		}
	}
	var treatments []TreatmentFact
	if len(ids) > 0 {
		rows, err := q.QueryContext(ctx, `SELECT ac.hive_id, ac.date, t.product, t.withdrawal_period_days
			FROM actions ac JOIN treatment_actions t ON t.action_id = ac.id
			WHERE ac.hive_id IN (SELECT value FROM json_each(?)) AND t.withdrawal_period_days > 0 ORDER BY ac.date, ac.id`, idList(ids))
		if err != nil {
			return fmt.Errorf("store: treatments of harvest hives: %w", err)
		}
		for rows.Next() {
			var t TreatmentFact
			var date string
			var days sql.NullInt64
			if err := rows.Scan(&t.HiveID, &date, &t.Product, &days); err != nil {
				rows.Close()
				return fmt.Errorf("store: treatments of harvest hives: %w", err)
			}
			if t.Date, err = parseTime(date); err != nil {
				rows.Close()
				return err
			}
			t.WithdrawalPeriodDays = optInt(days)
			treatments = append(treatments, t)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return fmt.Errorf("store: treatments of harvest hives: %w", err)
		}
	}
	for i := range list {
		hives := map[string]string{}
		for _, hh := range list[i].Hives {
			if hh.HiveID != nil {
				hives[*hh.HiveID] = hh.HiveName
			}
		}
		list[i].Conflicts = WithdrawalConflicts(list[i].Date, hives, treatments, loc)
	}
	return nil
}

// Harvests returns the harvests at the apiaries actor reaches that match
// f, newest first, with their hives and withdrawal conflicts.
func (s *Store) Harvests(ctx context.Context, actor Actor, f HarvestFilter) ([]Harvest, error) {
	q := accessCTE + `SELECT ` + harvestColumns + harvestsFrom + `WHERE 1 = 1`
	args := actor.args()
	if f.ApiaryID != "" {
		if _, err := requireRole(ctx, s.db, actor, f.ApiaryID, RoleViewer); err != nil {
			return nil, err
		}
		q += ` AND hv.apiary_id = :apiary`
		args = append(args, sql.Named("apiary", f.ApiaryID))
	}
	if f.Status != "" {
		q += ` AND hv.status = :status`
		args = append(args, sql.Named("status", f.Status))
	}
	if f.From != nil {
		q += ` AND hv.date >= :from`
		args = append(args, sql.Named("from", FormatTime(*f.From)))
	}
	if f.To != nil {
		q += ` AND hv.date <= :to`
		args = append(args, sql.Named("to", FormatTime(*f.To)))
	}
	list, err := queryHarvests(ctx, s.db, q+` ORDER BY hv.date DESC, hv.id`, args...)
	if err != nil {
		return nil, err
	}
	if err := loadConflicts(ctx, s.db, s.loc, list); err != nil {
		return nil, err
	}
	return list, nil
}

// getHarvest returns harvest id if actor's role at its apiary is at least
// need: ErrNotFound if the actor does not reach it, else a
// *ForbiddenError. Its conflicts are not loaded.
func getHarvest(ctx context.Context, q querier, actor Actor, id string, need Role) (Harvest, error) {
	list, err := queryHarvests(ctx, q, accessCTE+`SELECT `+harvestColumns+harvestsFrom+`WHERE hv.id = :id`, actor.args(sql.Named("id", id))...)
	if err != nil {
		return Harvest{}, err
	}
	if len(list) == 0 {
		return Harvest{}, ErrNotFound
	}
	if !list[0].Role.allows(need) {
		return Harvest{}, &ForbiddenError{Role: list[0].Role}
	}
	return list[0], nil
}

// Harvest returns harvest id with its withdrawal conflicts if actor
// reaches its apiary, or ErrNotFound.
func (s *Store) Harvest(ctx context.Context, actor Actor, id string) (Harvest, error) {
	h, err := getHarvest(ctx, s.db, actor, id, RoleViewer)
	if err != nil {
		return Harvest{}, err
	}
	list := []Harvest{h}
	if err := loadConflicts(ctx, s.db, s.loc, list); err != nil {
		return Harvest{}, err
	}
	return list[0], nil
}

// writeHarvestHives replaces the hives of harvest id by hives, which must
// all be hives of apiary, each once (else ErrUnknownHarvestHive or
// errHarvestHiveTwice), with a copy of their names.
func (s *Store) writeHarvestHives(ctx context.Context, tx *sql.Tx, id, apiary string, hives []HarvestHiveInput) error {
	ids := make([]string, 0, len(hives))
	seen := map[string]bool{}
	for _, hh := range hives {
		if seen[hh.HiveID] {
			return errHarvestHiveTwice
		}
		seen[hh.HiveID] = true
		ids = append(ids, hh.HiveID)
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, name FROM hives WHERE apiary_id = ? AND id IN (SELECT value FROM json_each(?))`,
		apiary, idList(ids))
	if err != nil {
		return fmt.Errorf("store: harvest hives: %w", err)
	}
	names := map[string]string{}
	for rows.Next() {
		var hive, name string
		if err := rows.Scan(&hive, &name); err != nil {
			rows.Close()
			return fmt.Errorf("store: harvest hives: %w", err)
		}
		names[hive] = name
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return fmt.Errorf("store: harvest hives: %w", err)
	}
	if len(names) != len(ids) {
		return ErrUnknownHarvestHive
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM harvest_hives WHERE harvest_id = ?`, id); err != nil {
		return fmt.Errorf("store: harvest hives: %w", err)
	}
	for _, hh := range hives {
		_, err := tx.ExecContext(ctx, `INSERT INTO harvest_hives (id, harvest_id, hive_id, hive_name, frames_taken) VALUES (?, ?, ?, ?, ?)`,
			s.newID(), id, hh.HiveID, names[hh.HiveID], hh.FramesTaken)
		if err != nil {
			return fmt.Errorf("store: harvest hives: %w", err)
		}
	}
	return nil
}

// round1 rounds to one decimal, as Stockkarte rounds weights.
func round1(v float64) float64 { return math.Round(v*10) / 10 }

// Distribute shares total among hives by their frames taken
// (calculateHoneyDistribution of Stockkarte): each gets its share of
// total and its percentage, both rounded to 0.1, in unit.
func Distribute(hives []HarvestHive, total float64, unit string) {
	frames := 0
	for _, hh := range hives {
		frames += hh.FramesTaken
	}
	if frames == 0 {
		return
	}
	for i := range hives {
		share := float64(hives[i].FramesTaken) / float64(frames)
		amount, percentage := round1(total*share), round1(share*100)
		hives[i].HoneyAmount, hives[i].HoneyPercentage, hives[i].HoneyAmountUnit = &amount, &percentage, unit
	}
}

// writeDistribution distributes the total weight of h, if it has one,
// among its stored hives.
func writeDistribution(ctx context.Context, tx *sql.Tx, h Harvest) error {
	if h.TotalWeight == nil {
		return nil
	}
	hives, err := queryHarvests(ctx, tx, `SELECT `+harvestColumns+` FROM harvests hv JOIN (SELECT '' AS role) x WHERE hv.id = ?`, h.ID)
	if err != nil {
		return err
	}
	if len(hives) == 0 {
		return ErrNotFound
	}
	list := hives[0].Hives
	Distribute(list, *h.TotalWeight, h.TotalWeightUnit)
	for _, hh := range list {
		_, err := tx.ExecContext(ctx, `UPDATE harvest_hives SET honey_amount = ?, honey_amount_unit = ?, honey_percentage = ? WHERE id = ?`,
			hh.HoneyAmount, hh.HoneyAmountUnit, hh.HoneyPercentage, hh.ID)
		if err != nil {
			return fmt.Errorf("store: harvest distribution: %w", err)
		}
	}
	return nil
}

// CreateHarvest stores a new DRAFT harvest at apiary in.ApiaryID, where
// actor must be owner or editor (ErrNotFound if it does not reach it,
// else a *ForbiddenError), with the hives of in, which must be hives of
// that apiary (ErrUnknownHarvestHive).
func (s *Store) CreateHarvest(ctx context.Context, actor Actor, in HarvestInput) (Harvest, error) {
	h, _, err := s.CreateHarvestOnce(ctx, actor, in)
	return h, err
}

// CreateHarvestOnce is CreateHarvest that reports whether it wrote the
// harvest. With in.ClientID, after the rights at the apiary, a harvest of
// the apiary under the same client id comes back with created false if
// the request is the same, else ErrClientIDReused.
func (s *Store) CreateHarvestOnce(ctx context.Context, actor Actor, in HarvestInput) (Harvest, bool, error) {
	id, now := s.newID(), FormatTime(s.now())
	var hash *string
	if in.ClientID != nil {
		h := fingerprintOf(in)
		hash = &h
	}
	created := true
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := requireRole(ctx, tx, actor, in.ApiaryID, RoleEditor); err != nil {
			return err
		}
		if hash != nil {
			found, err := repeatOf(ctx, tx, "harvests", "apiary_id", in.ApiaryID, *in.ClientID, *hash)
			if err != nil {
				return err
			}
			if found != "" {
				id, created = found, false
				return nil
			}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO harvests (id, apiary_id, date, status, honey_type, water_content, notes, client_id, client_hash,
			created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, in.ApiaryID, FormatTime(in.Date), HarvestDraft, in.HoneyType, in.WaterContent, in.Notes, in.ClientID, hash, now, now)
		if err != nil {
			return fmt.Errorf("store: create harvest: %w", err)
		}
		return s.writeHarvestHives(ctx, tx, id, in.ApiaryID, in.Hives)
	})
	if err != nil {
		return Harvest{}, false, err
	}
	h, err := s.Harvest(ctx, actor, id)
	return h, created, err
}

// UpdateHarvest loads harvest id, where actor must be owner or editor,
// lets change edit date, notes, honey type, water content and total
// weight, and stores the result; hives, if not nil, replace its hives as
// in CreateHarvest. Apiary and status stay. A completed harvest does not
// change (reopen it first). With a total weight the honey is distributed
// anew among the hives.
func (s *Store) UpdateHarvest(ctx context.Context, actor Actor, id string, hives []HarvestHiveInput, change func(*Harvest) error) (Harvest, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		h, err := getHarvest(ctx, tx, actor, id, RoleEditor)
		if err != nil {
			return err
		}
		if h.Status == HarvestCompleted {
			return errHarvestCompleted
		}
		if err := change(&h); err != nil {
			return err
		}
		return s.saveHarvest(ctx, tx, h, hives)
	})
	if err != nil {
		return Harvest{}, err
	}
	return s.Harvest(ctx, actor, id)
}

// SetHarvestWeight sets the total weight of harvest id in unit and
// distributes it among its hives; the harvest is IN_PROGRESS then. A
// completed harvest does not change.
func (s *Store) SetHarvestWeight(ctx context.Context, actor Actor, id string, weight float64, unit string) (Harvest, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		h, err := getHarvest(ctx, tx, actor, id, RoleEditor)
		if err != nil {
			return err
		}
		if h.Status == HarvestCompleted {
			return errHarvestCompleted
		}
		h.TotalWeight, h.TotalWeightUnit, h.Status = &weight, unit, HarvestInProgress
		return s.saveHarvest(ctx, tx, h, nil)
	})
	if err != nil {
		return Harvest{}, err
	}
	return s.Harvest(ctx, actor, id)
}

// saveHarvest writes the fields of h, replaces its hives if hives is not
// nil and distributes its weight.
func (s *Store) saveHarvest(ctx context.Context, tx *sql.Tx, h Harvest, hives []HarvestHiveInput) error {
	_, err := tx.ExecContext(ctx, `UPDATE harvests SET date = ?, status = ?, total_weight = ?, total_weight_unit = ?, honey_type = ?,
		water_content = ?, notes = ?, updated_at = ? WHERE id = ?`,
		FormatTime(h.Date), h.Status, h.TotalWeight, h.TotalWeightUnit, h.HoneyType, h.WaterContent, h.Notes, FormatTime(s.now()), h.ID)
	if err != nil {
		return fmt.Errorf("store: update harvest: %w", err)
	}
	if hives != nil {
		if err := s.writeHarvestHives(ctx, tx, h.ID, h.ApiaryID, hives); err != nil {
			return err
		}
	}
	return writeDistribution(ctx, tx, h)
}

// FinalizeHarvest completes harvest id, where actor must be owner or
// editor: each of its hives that still exists and got honey gets a
// HARVEST action on the date of the harvest with its amount, and actor as
// its creator. The names of the hives are copied anew. Without a total
// weight, or completed already, it fails, and with a hive that has moved
// to another apiary since (ErrUnknownHarvestHive, as when saving it): an
// editor of this apiary must not write at another one.
func (s *Store) FinalizeHarvest(ctx context.Context, actor Actor, id string) (Harvest, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		h, err := getHarvest(ctx, tx, actor, id, RoleEditor)
		if err != nil {
			return err
		}
		switch {
		case h.Status == HarvestCompleted:
			return errHarvestFinished
		case h.TotalWeight == nil:
			return errHarvestNoWeight
		}
		var moved bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM harvest_hives hh JOIN hives hi ON hi.id = hh.hive_id
			WHERE hh.harvest_id = ? AND hi.apiary_id <> ?)`, id, h.ApiaryID).Scan(&moved)
		if err != nil {
			return fmt.Errorf("store: finalize harvest: %w", err)
		}
		if moved {
			return ErrUnknownHarvestHive
		}
		// A hive that moved away while the harvest was completed keeps its
		// action on reopening; should it be back, that one is replaced.
		if _, err := tx.ExecContext(ctx, `DELETE FROM actions WHERE harvest_id = ? AND type = ?
			AND hive_id IN (SELECT id FROM hives WHERE apiary_id = ?)`, id, ActionHarvest, h.ApiaryID); err != nil {
			return fmt.Errorf("store: finalize harvest: %w", err)
		}
		now := s.now()
		for _, hh := range h.Hives {
			if hh.HiveID == nil || hh.HoneyAmount == nil || *hh.HoneyAmount <= 0 {
				continue
			}
			a := Action{
				ID: s.newID(), HiveID: *hh.HiveID, HarvestID: &h.ID, Type: ActionHarvest, Date: h.Date, CreatedBy: &actor.Sub,
				Harvest: &HarvestDetails{Amount: *hh.HoneyAmount, Unit: hh.HoneyAmountUnit},
			}
			if err := insertAction(ctx, tx, a, now); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE harvest_hives SET hive_name = (SELECT name FROM hives WHERE hives.id = harvest_hives.hive_id)
			WHERE harvest_id = ? AND hive_id IN (SELECT id FROM hives WHERE apiary_id = ?)`, id, h.ApiaryID)
		if err != nil {
			return fmt.Errorf("store: finalize harvest: %w", err)
		}
		_, err = tx.ExecContext(ctx, `UPDATE harvests SET status = ?, updated_at = ? WHERE id = ?`, HarvestCompleted, FormatTime(now), id)
		if err != nil {
			return fmt.Errorf("store: finalize harvest: %w", err)
		}
		return nil
	})
	if err != nil {
		return Harvest{}, err
	}
	return s.Harvest(ctx, actor, id)
}

// ReopenHarvest takes completed harvest id back to IN_PROGRESS, where
// actor must be owner or editor, and deletes the HARVEST actions its
// finish made at hives still at its apiary. Those of hives that moved
// since stay as history of their new apiary, which actor may not reach.
// A harvest in a honey lot stays completed (a *HarvestError with
// Conflict): the lot traces back to it.
func (s *Store) ReopenHarvest(ctx context.Context, actor Actor, id string) (Harvest, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		h, err := getHarvest(ctx, tx, actor, id, RoleEditor)
		if err != nil {
			return err
		}
		switch {
		case h.Status != HarvestCompleted:
			return errHarvestNotCompleted
		case h.HoneyLotID != nil:
			return errHarvestInLot
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM actions WHERE harvest_id = ? AND type = ?
			AND hive_id IN (SELECT id FROM hives WHERE apiary_id = ?)`, id, ActionHarvest, h.ApiaryID); err != nil {
			return fmt.Errorf("store: reopen harvest: %w", err)
		}
		_, err = tx.ExecContext(ctx, `UPDATE harvests SET status = ?, updated_at = ? WHERE id = ?`, HarvestInProgress, FormatTime(s.now()), id)
		if err != nil {
			return fmt.Errorf("store: reopen harvest: %w", err)
		}
		return nil
	})
	if err != nil {
		return Harvest{}, err
	}
	return s.Harvest(ctx, actor, id)
}

// DeleteHarvest removes harvest id with its hives, where actor must be
// owner or editor; a completed harvest must be reopened first (a
// *HarvestError with Conflict).
func (s *Store) DeleteHarvest(ctx context.Context, actor Actor, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		h, err := getHarvest(ctx, tx, actor, id, RoleEditor)
		if err != nil {
			return err
		}
		if h.Status == HarvestCompleted {
			return errHarvestDelete
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM harvests WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete harvest: %w", err)
		}
		return nil
	})
}

// ownHarvests returns the harvests at the apiaries sub owns with their
// hives, oldest first, without conflicts.
func (s *Store) ownHarvests(ctx context.Context, sub string) ([]Harvest, error) {
	return queryHarvests(ctx, s.db, `SELECT `+harvestColumns+` FROM harvests hv JOIN apiaries a ON a.id = hv.apiary_id
		JOIN (SELECT 'OWNER' AS role) x WHERE a.owner_sub = ? ORDER BY hv.date, hv.id`, sub)
}
