package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// The methods of a varroa count.
const (
	VarroaNaturalFall = "NATURAL_FALL"
	VarroaSugarRoll   = "SUGAR_ROLL"
	VarroaAlcoholWash = "ALCOHOL_WASH"
)

// VarroaMethods are the methods in the order of the surface.
var VarroaMethods = []string{VarroaNaturalFall, VarroaSugarRoll, VarroaAlcoholWash}

// The bounds of a count, as the CHECKs of migration 0019.
const (
	MaxVarroaMites    = 100000
	MinVarroaBoardDay = 1
	MaxVarroaBoardDay = 30
	MinVarroaGrams    = 1
	MaxVarroaGrams    = 500
	MaxVarroaNote     = 1000
	MaxVarroaValue    = 1000.0
)

// VarroaRecent is how far back the latest count of a hive counts for
// VarroaStatus.
const VarroaRecent = 45

// VarroaCount is a count of mites at a hive, as one actor sees it.
type VarroaCount struct {
	ID, ApiaryID, HiveID string
	Method               string
	// Date is the day of the count, BoardInsertedAt the day the board went
	// in (natural fall only); both civil days as time.DateOnly.
	Date            string
	BoardInsertedAt *string
	Mites           int
	// BeeGrams is the weight of the sample (sugar roll, alcohol wash).
	BeeGrams *int
	Note     *string
	// CreatedBy is the subject that created it, nil once it was erased or
	// went missing (read only).
	CreatedBy *string
	// OwnerSub is the owner of the apiary, Role that of the actor there
	// (read only).
	OwnerSub  string
	Role      Role
	CreatedAt time.Time
	UpdatedAt time.Time
}

// VarroaDays returns the days between the board going in and the count,
// 0 if that is no natural fall or the days are no valid dates.
func VarroaDays(date string, boardInsertedAt *string) int {
	if boardInsertedAt == nil {
		return 0
	}
	to, err1 := time.Parse(time.DateOnly, date)
	from, err2 := time.Parse(time.DateOnly, *boardInsertedAt)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(to.Sub(from).Hours() / 24)
}

// VarroaValue is the figure of a count that the thresholds compare: mites
// per day for the natural fall (mites / days), mites per 10 g of bees for
// a sample (mites × 10 / grams). False when the count gives none (no days,
// no grams). The surface has the same function (lib/varroa.ts) with the
// same cases.
func VarroaValue(method string, mites, days, beeGrams int) (float64, bool) {
	switch method {
	case VarroaNaturalFall:
		if days < MinVarroaBoardDay {
			return 0, false
		}
		return float64(mites) / float64(days), true
	case VarroaSugarRoll, VarroaAlcoholWash:
		if beeGrams < MinVarroaGrams {
			return 0, false
		}
		return float64(mites) * 10 / float64(beeGrams), true
	}
	return 0, false
}

// Value is VarroaValue of c.
func (c VarroaCount) Value() (float64, bool) {
	grams := 0
	if c.BeeGrams != nil {
		grams = *c.BeeGrams
	}
	return VarroaValue(c.Method, c.Mites, VarroaDays(c.Date, c.BoardInsertedAt), grams)
}

// VarroaCountFilter selects counts an actor reaches.
type VarroaCountFilter struct {
	// ApiaryID limits the list to one apiary the actor must reach, else
	// ErrNotFound; empty means all.
	ApiaryID string
	// HiveID limits the list to one hive; empty means all.
	HiveID string
	// From and To limit the day, both inclusive (time.DateOnly); empty
	// means open.
	From, To string
}

const varroaColumns = `c.id, c.apiary_id, c.hive_id, c.method, c.date, c.board_inserted_at, c.mites, c.bee_grams, c.note,
	c.created_by_sub, (SELECT ow.owner_sub FROM apiaries ow WHERE ow.id = c.apiary_id), x.role, c.created_at, c.updated_at`

const varroaFrom = ` FROM varroa_counts c JOIN access x ON x.apiary_id = c.apiary_id `

func queryVarroaCounts(ctx context.Context, q querier, query string, args ...any) ([]VarroaCount, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: varroa counts: %w", err)
	}
	defer rows.Close()
	list := []VarroaCount{}
	for rows.Next() {
		var c VarroaCount
		var board, note, by sql.NullString
		var grams sql.NullInt64
		var created, updated string
		if err := rows.Scan(&c.ID, &c.ApiaryID, &c.HiveID, &c.Method, &c.Date, &board, &c.Mites, &grams, &note,
			&by, &c.OwnerSub, &c.Role, &created, &updated); err != nil {
			return nil, fmt.Errorf("store: varroa counts: %w", err)
		}
		c.BoardInsertedAt, c.Note, c.CreatedBy = optString(board), optString(note), optString(by)
		if grams.Valid {
			g := int(grams.Int64)
			c.BeeGrams = &g
		}
		if c.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		if c.UpdatedAt, err = parseTime(updated); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: varroa counts: %w", err)
	}
	return list, nil
}

// VarroaCounts returns the counts at the apiaries actor reaches that match
// f, newest first.
func (s *Store) VarroaCounts(ctx context.Context, actor Actor, f VarroaCountFilter) ([]VarroaCount, error) {
	q := accessCTE + `SELECT ` + varroaColumns + varroaFrom + `WHERE 1 = 1`
	args := actor.args()
	if f.ApiaryID != "" {
		if _, err := requireRole(ctx, s.db, actor, f.ApiaryID, RoleViewer); err != nil {
			return nil, err
		}
		q += ` AND c.apiary_id = :apiary`
		args = append(args, sql.Named("apiary", f.ApiaryID))
	}
	if f.HiveID != "" {
		q += ` AND c.hive_id = :hive`
		args = append(args, sql.Named("hive", f.HiveID))
	}
	if f.From != "" {
		q += ` AND c.date >= :from`
		args = append(args, sql.Named("from", f.From))
	}
	if f.To != "" {
		q += ` AND c.date <= :to`
		args = append(args, sql.Named("to", f.To))
	}
	return queryVarroaCounts(ctx, s.db, q+` ORDER BY c.date DESC, c.created_at DESC, c.id`, args...)
}

func getVarroaCount(ctx context.Context, q querier, actor Actor, id string) (VarroaCount, error) {
	list, err := queryVarroaCounts(ctx, q, accessCTE+`SELECT `+varroaColumns+varroaFrom+`WHERE c.id = :id`, actor.args(sql.Named("id", id))...)
	if err != nil {
		return VarroaCount{}, err
	}
	if len(list) == 0 {
		return VarroaCount{}, ErrNotFound
	}
	return list[0], nil
}

// VarroaCount returns count id if actor reaches its apiary, or
// ErrNotFound.
func (s *Store) VarroaCount(ctx context.Context, actor Actor, id string) (VarroaCount, error) {
	return getVarroaCount(ctx, s.db, actor, id)
}

// CanDelete reports whether the actor of c may delete it: the owner of
// the apiary always, an editor only its own count.
func (c VarroaCount) CanDelete(actor Actor) bool {
	return c.Role == RoleOwner || (c.Role.allows(RoleEditor) && c.CreatedBy != nil && *c.CreatedBy == actor.Sub)
}

// CreateVarroaCount stores a new count with the fields of c at the hive
// c.HiveID, where actor must be owner or editor (ErrNotFound if it does
// not reach it, else a *ForbiddenError); the apiary is that of the hive.
// The caller validates the fields; the CHECKs of the table hold them too.
// An empty ID gets a new one; a taken one is ErrIDTaken, unless the actor
// created it for the same hive: then nothing changes and the stored count
// comes back with ErrReplay.
func (s *Store) CreateVarroaCount(ctx context.Context, actor Actor, c VarroaCount) (VarroaCount, error) {
	if c.ID == "" {
		c.ID = s.newID()
	}
	now := FormatTime(s.now())
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		h, err := writableHive(ctx, tx, actor, c.HiveID, RoleEditor)
		if err != nil {
			return err
		}
		c.ApiaryID = h.ApiaryID
		var hive string
		var by sql.NullString
		err = tx.QueryRowContext(ctx, `SELECT hive_id, created_by_sub FROM varroa_counts WHERE id = ?`, c.ID).Scan(&hive, &by)
		if err == nil {
			if hive != c.HiveID || !by.Valid || by.String != actor.Sub {
				return ErrIDTaken
			}
			return ErrReplay
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("store: create varroa count: %w", err)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO varroa_counts (id, apiary_id, hive_id, method, date, board_inserted_at, mites, bee_grams,
			note, created_by_sub, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.ID, c.ApiaryID, c.HiveID, c.Method, c.Date, c.BoardInsertedAt, c.Mites, c.BeeGrams, c.Note, actor.Sub, now, now)
		if err != nil {
			return fmt.Errorf("store: create varroa count: %w", err)
		}
		return nil
	})
	if err != nil && !errors.Is(err, ErrReplay) {
		return VarroaCount{}, err
	}
	stored, gerr := s.VarroaCount(ctx, actor, c.ID)
	if gerr != nil {
		return VarroaCount{}, gerr
	}
	return stored, err
}

// DeleteVarroaCount removes count id: the owner of the apiary may delete
// every count, an editor only its own (else a *ForbiddenError).
func (s *Store) DeleteVarroaCount(ctx context.Context, actor Actor, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		c, err := getVarroaCount(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if !c.CanDelete(actor) {
			return &ForbiddenError{Role: c.Role}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM varroa_counts WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete varroa count: %w", err)
		}
		return nil
	})
}

// VarroaMonth is the threshold of one month (1 to 12): the default of the
// module and what holds, nil for no assessment.
type VarroaMonth struct {
	Month                            int
	FallPerDay, Per10g               *float64
	DefaultFallPerDay, DefaultPer10g *float64
	// Custom is true when the keeper stored the month.
	Custom bool
}

// VarroaThresholds are the thresholds of a keeper.
type VarroaThresholds struct {
	Months [12]VarroaMonth
	// ConfirmedAt is when the keeper last saved them, nil if never (or
	// since a reset).
	ConfirmedAt *time.Time
}

// For returns the threshold of method in month (1 to 12), nil without.
func (t VarroaThresholds) For(method string, month int) *float64 {
	if month < 1 || month > 12 {
		return nil
	}
	m := t.Months[month-1]
	if method == VarroaNaturalFall {
		return m.FallPerDay
	}
	return m.Per10g
}

func varroaThresholds(ctx context.Context, q querier, owner string) (VarroaThresholds, error) {
	var t VarroaThresholds
	for i := range t.Months {
		t.Months[i] = VarroaMonth{Month: i + 1, FallPerDay: defaultFallPerDay[i], Per10g: defaultPer10g[i],
			DefaultFallPerDay: defaultFallPerDay[i], DefaultPer10g: defaultPer10g[i]}
	}
	rows, err := q.QueryContext(ctx, `SELECT month, fall_per_day, per_10g FROM varroa_thresholds WHERE owner_sub = ?`, owner)
	if err != nil {
		return t, fmt.Errorf("store: varroa thresholds: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var month int
		var fall, per sql.NullFloat64
		if err := rows.Scan(&month, &fall, &per); err != nil {
			return t, fmt.Errorf("store: varroa thresholds: %w", err)
		}
		m := &t.Months[month-1]
		m.FallPerDay, m.Per10g, m.Custom = optFloat(fall), optFloat(per), true
	}
	if err := rows.Err(); err != nil {
		return t, fmt.Errorf("store: varroa thresholds: %w", err)
	}
	var at string
	err = q.QueryRowContext(ctx, `SELECT confirmed_at FROM varroa_threshold_reviews WHERE owner_sub = ?`, owner).Scan(&at)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return t, fmt.Errorf("store: varroa thresholds: %w", err)
	default:
		c, err := parseTime(at)
		if err != nil {
			return t, err
		}
		t.ConfirmedAt = &c
	}
	return t, nil
}

// VarroaThresholds returns the thresholds of keeper sub.
func (s *Store) VarroaThresholds(ctx context.Context, sub string) (VarroaThresholds, error) {
	return varroaThresholds(ctx, s.db, sub)
}

// ApiaryVarroaThresholds returns the thresholds of the keeper of apiary id
// if actor reaches it (ErrNotFound else), without ConfirmedAt: that is the
// keeper's own business.
func (s *Store) ApiaryVarroaThresholds(ctx context.Context, actor Actor, id string) (VarroaThresholds, error) {
	owner, _, err := keeperFor(ctx, s.db, actor, id, RoleViewer)
	if err != nil {
		return VarroaThresholds{}, err
	}
	t, err := varroaThresholds(ctx, s.db, owner)
	t.ConfirmedAt = nil
	return t, err
}

// SetVarroaThresholds stores the twelve months of keeper sub as given
// (nil: no assessment) and notes now as the time they were confirmed. The
// caller validates the values (0 to MaxVarroaValue).
func (s *Store) SetVarroaThresholds(ctx context.Context, sub string, months [12]VarroaMonth) (VarroaThresholds, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		for i, m := range months {
			if _, err := tx.ExecContext(ctx, `INSERT INTO varroa_thresholds (owner_sub, month, fall_per_day, per_10g) VALUES (?, ?, ?, ?)
				ON CONFLICT (owner_sub, month) DO UPDATE SET fall_per_day = excluded.fall_per_day, per_10g = excluded.per_10g`,
				sub, i+1, m.FallPerDay, m.Per10g); err != nil {
				return fmt.Errorf("store: set varroa thresholds: %w", err)
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO varroa_threshold_reviews (owner_sub, confirmed_at) VALUES (?, ?)
			ON CONFLICT (owner_sub) DO UPDATE SET confirmed_at = excluded.confirmed_at`, sub, FormatTime(s.now())); err != nil {
			return fmt.Errorf("store: set varroa thresholds: %w", err)
		}
		return nil
	})
	if err != nil {
		return VarroaThresholds{}, err
	}
	return s.VarroaThresholds(ctx, sub)
}

// ResetVarroaThresholds drops the own values and the confirmation of
// keeper sub: the defaults hold again and wait to be checked.
func (s *Store) ResetVarroaThresholds(ctx context.Context, sub string) (VarroaThresholds, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		return eraseVarroaThresholds(ctx, tx, sub)
	})
	if err != nil {
		return VarroaThresholds{}, err
	}
	return s.VarroaThresholds(ctx, sub)
}

func eraseVarroaThresholds(ctx context.Context, tx *sql.Tx, sub string) error {
	for _, table := range []string{"varroa_thresholds", "varroa_threshold_reviews"} {
		// The table names are constants of this package.
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE owner_sub = ?`, sub); err != nil {
			return fmt.Errorf("store: varroa thresholds: %w", err)
		}
	}
	return nil
}

// VarroaHiveStatus is the assessment of the latest recent count of an
// active hive.
type VarroaHiveStatus struct {
	HiveID, ApiaryID, CountID string
	// Date is the day of the count (time.DateOnly).
	Date   string
	Method string
	Value  float64
	// Threshold is that of the keeper of the apiary for the month of Date
	// and the method, nil without one.
	Threshold *float64
	// TreatmentNeeded: Value is above Threshold and no TREATMENT action
	// at the hive is on Date or later.
	TreatmentNeeded bool
}

// VarroaStatus assesses, for every active hive actor may see, its latest
// count of the last VarroaRecent days before now (in the time zone of the
// club), oldest first by hive: hives without such a count are left out.
// It reads only; reminders build on it (W3).
func (s *Store) VarroaStatus(ctx context.Context, actor Actor, now time.Time) ([]VarroaHiveStatus, error) {
	today := civilDay(now, s.loc)
	since := today.AddDate(0, 0, -VarroaRecent).Format(time.DateOnly)
	counts, err := queryVarroaCounts(ctx, s.db, accessCTE+`SELECT `+varroaColumns+varroaFrom+`JOIN hives h ON h.id = c.hive_id
		WHERE h.status = 'ACTIVE' AND c.date >= :since AND c.date <= :today ORDER BY c.hive_id, c.date DESC, c.created_at DESC, c.id`,
		actor.args(sql.Named("since", since), sql.Named("today", today.Format(time.DateOnly)))...)
	if err != nil {
		return nil, err
	}
	treated, err := s.lastTreatments(ctx, actor)
	if err != nil {
		return nil, err
	}
	thresholds := map[string]VarroaThresholds{}
	out := []VarroaHiveStatus{}
	for i, c := range counts {
		if i > 0 && counts[i-1].HiveID == c.HiveID {
			continue
		}
		value, ok := c.Value()
		if !ok {
			continue
		}
		t, seen := thresholds[c.OwnerSub]
		if !seen {
			if t, err = varroaThresholds(ctx, s.db, c.OwnerSub); err != nil {
				return nil, err
			}
			thresholds[c.OwnerSub] = t
		}
		day, err := time.Parse(time.DateOnly, c.Date)
		if err != nil {
			return nil, fmt.Errorf("store: varroa status: %w", err)
		}
		st := VarroaHiveStatus{HiveID: c.HiveID, ApiaryID: c.ApiaryID, CountID: c.ID, Date: c.Date, Method: c.Method, Value: value,
			Threshold: t.For(c.Method, int(day.Month()))}
		last, has := treated[c.HiveID]
		st.TreatmentNeeded = st.Threshold != nil && value > *st.Threshold && (!has || civilDay(last, s.loc).Before(day))
		out = append(out, st)
	}
	return out, nil
}

// lastTreatments returns the time of the latest TREATMENT action per hive
// actor reaches.
func (s *Store) lastTreatments(ctx context.Context, actor Actor) (map[string]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, accessCTE+`SELECT ac.hive_id, MAX(ac.date) FROM actions ac JOIN hives h ON h.id = ac.hive_id
		JOIN access x ON x.apiary_id = h.apiary_id WHERE ac.type = 'TREATMENT' GROUP BY ac.hive_id`, actor.args()...)
	if err != nil {
		return nil, fmt.Errorf("store: varroa status: %w", err)
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var hive, date string
		if err := rows.Scan(&hive, &date); err != nil {
			return nil, fmt.Errorf("store: varroa status: %w", err)
		}
		t, err := parseTime(date)
		if err != nil {
			return nil, err
		}
		out[hive] = t
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: varroa status: %w", err)
	}
	return out, nil
}

// ownVarroaCounts returns the counts at the apiaries sub owns, oldest
// first.
func (s *Store) ownVarroaCounts(ctx context.Context, sub string) ([]VarroaCount, error) {
	return queryVarroaCounts(ctx, s.db, `SELECT `+varroaColumns+` FROM varroa_counts c JOIN apiaries a ON a.id = c.apiary_id
		JOIN (SELECT 'OWNER' AS role) x WHERE a.owner_sub = ? ORDER BY c.date, c.created_at, c.id`, sub)
}

// AuthoredVarroaCount is a count a subject made at an apiary of someone
// else: only the link, the content belongs to the keeper.
type AuthoredVarroaCount struct {
	ID, ApiaryID, HiveID, Date string
}

func (s *Store) authoredVarroaCounts(ctx context.Context, sub string) ([]AuthoredVarroaCount, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.id, c.apiary_id, c.hive_id, c.date FROM varroa_counts c JOIN apiaries a ON a.id = c.apiary_id
		WHERE c.created_by_sub = :sub AND a.owner_sub <> :sub ORDER BY c.date, c.id`, sql.Named("sub", sub))
	if err != nil {
		return nil, fmt.Errorf("store: authored varroa counts: %w", err)
	}
	defer rows.Close()
	list := []AuthoredVarroaCount{}
	for rows.Next() {
		var a AuthoredVarroaCount
		if err := rows.Scan(&a.ID, &a.ApiaryID, &a.HiveID, &a.Date); err != nil {
			return nil, fmt.Errorf("store: authored varroa counts: %w", err)
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: authored varroa counts: %w", err)
	}
	return list, nil
}

// ownVarroaThresholds returns the stored thresholds of sub for the
// export, nil without a row and without a confirmation.
func (s *Store) ownVarroaThresholds(ctx context.Context, sub string) (*VarroaThresholds, error) {
	t, err := varroaThresholds(ctx, s.db, sub)
	if err != nil {
		return nil, err
	}
	if t.ConfirmedAt == nil && !slices.ContainsFunc(t.Months[:], func(m VarroaMonth) bool { return m.Custom }) {
		return nil, nil
	}
	return &t, nil
}
