package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
)

var (
	// ErrFeedTypeLabel means the person has a feed type of that label
	// already.
	ErrFeedTypeLabel = errors.New("store: a feed type of this label exists")
	// ErrUnknownFeedType means a feeding names a feed type that is neither
	// built in nor one of the keeper of the hive.
	ErrUnknownFeedType = errors.New("store: unknown feed type")
)

// FeedForms are the physical forms of a feed (FEED_FORMS of Stockkarte).
var FeedForms = []string{"SYRUP", "INVERT_SYRUP", "FONDANT", "CANDY", "DRY_SUGAR", "HONEY", "PROTEIN", "OTHER"}

// FeedSpec is a built-in feed type (FeedTypeSpec of Stockkarte's
// feeding.ts): density in g/ml at about 20 °C, nil for solid feeds that
// are weighed, and sugar in % by weight.
type FeedSpec struct {
	ID, Label string
	Density   *float64
	Sugar     float64
}

// builtinFeedTypes are BUILTIN_FEED_TYPES of Stockkarte with their
// literature values.
var builtinFeedTypes = []FeedSpec{
	{"SYRUP_1_1", "Syrup 1:1", ref(1.23), 50},
	{"SYRUP_3_2", "Syrup 3:2", ref(1.31), 61.5},
	{"SYRUP_2_1", "Syrup 2:1", ref(1.33), 66.7},
	{"APIINVERT", "Apiinvert", ref(1.28), 72.7},
	{"FONDANT", "Fondant", nil, 88},
	{"CANDY", "Candy", nil, 100},
	{"DRY_SUGAR", "Dry sugar", nil, 100},
	{"HONEY", "Honey", ref(1.42), 80},
	{"POLLEN_PATTY", "Pollen patty", nil, 0},
	{"PROTEIN_CANDY", "Protein candy", nil, 0},
}

// BuiltinFeedType returns the built-in feed type id.
func BuiltinFeedType(id string) (FeedSpec, bool) {
	i := slices.IndexFunc(builtinFeedTypes, func(f FeedSpec) bool { return f.ID == id })
	if i < 0 {
		return FeedSpec{}, false
	}
	return builtinFeedTypes[i], true
}

// FeedUnit is a unit of FEED_ENTRY_UNITS with its grams, or millilitres
// for a volume, which needs the density.
type FeedUnit struct {
	Unit   string
	Factor float64
	Volume bool
}

var feedEntryUnits = []FeedUnit{{"g", 1, false}, {"kg", 1000, false}, {"ml", 1, true}, {"l", 1000, true}}

// FeedEntryUnit returns the entry unit unit (g, kg, ml or l).
func FeedEntryUnit(unit string) (FeedUnit, bool) {
	i := slices.IndexFunc(feedEntryUnits, func(u FeedUnit) bool { return u.Unit == unit })
	if i < 0 {
		return FeedUnit{}, false
	}
	return feedEntryUnits[i], true
}

// toIDForm is "Syrup 2:1" → "SYRUP_2_1": runs of other characters split
// the name.
func toIDForm(name string) string {
	return strings.Join(strings.FieldsFunc(strings.ToUpper(name), func(r rune) bool {
		return (r < 'A' || r > 'Z') && (r < '0' || r > '9')
	}), "_")
}

// legacyFeedType is legacyFeedToBuiltinId of Stockkarte: an old feed
// type with its concentration.
func legacyFeedType(feedType string, concentration *string) string {
	switch strings.ToUpper(feedType) {
	case "SYRUP":
		switch {
		case concentration != nil && *concentration == "2:1":
			return "SYRUP_2_1"
		case concentration != nil && *concentration == "3:2":
			return "SYRUP_3_2"
		}
		return "SYRUP_1_1"
	case "HONEY", "CANDY", "POLLEN_PATTY", "PROTEIN_CANDY":
		return strings.ToUpper(feedType)
	}
	return ""
}

// sameFeedLabel is sameFeedLabel of Stockkarte: trimmed, any case.
func sameFeedLabel(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// BuiltinFeedTypeID is builtinFeedTypeId of Stockkarte: the built-in feed
// type a feeding names by FeedTypeID, by FeedType as an id (SYRUP_2_1) or
// a label ("Syrup 2:1", any case), or as an old type with its
// concentration (SYRUP + 3:2). "" for a feed of free text or of a feed
// type of one's own.
func BuiltinFeedTypeID(f Feeding) string {
	if f.FeedTypeID != nil {
		if spec, ok := BuiltinFeedType(*f.FeedTypeID); ok {
			return spec.ID
		}
		return ""
	}
	if spec, ok := BuiltinFeedType(toIDForm(f.FeedType)); ok {
		return spec.ID
	}
	for _, spec := range builtinFeedTypes {
		if sameFeedLabel(spec.Label, f.FeedType) {
			return spec.ID
		}
	}
	return legacyFeedType(f.FeedType, f.Concentration)
}

// DeriveFeeding is deriveFeeding of Stockkarte: it fills the v2 fields
// from the built-in feed type, unless the client sent density or sugar
// content, and computes AmountG and SugarG. Unlike there, AmountG and
// SugarG always come from the module: values of the client are dropped,
// also where they cannot be derived (a volume without density, a feed of
// free text), so reports add up only what the module computed. A feed
// type of one's own is applied before (resolveFeeding); this is the pure
// part.
func DeriveFeeding(f Feeding) Feeding {
	spec, known := BuiltinFeedType(BuiltinFeedTypeID(f))
	if f.FeedTypeID == nil && known {
		f.FeedTypeID = &spec.ID
	}
	if f.EnteredAmount == nil {
		f.EnteredAmount = ref(f.Amount)
	}
	if f.EnteredUnit == nil {
		if u, ok := FeedEntryUnit(strings.ToLower(strings.TrimSpace(f.Unit))); ok {
			f.EnteredUnit = &u.Unit
		}
	}
	if f.Density == nil && known && spec.Density != nil {
		f.Density = ref(*spec.Density)
	}
	if f.SugarContent == nil && known {
		f.SugarContent = ref(spec.Sugar)
	}
	f.AmountG, f.SugarG = nil, nil
	if f.EnteredUnit != nil {
		u, _ := FeedEntryUnit(*f.EnteredUnit)
		switch {
		case !u.Volume:
			f.AmountG = ref(*f.EnteredAmount * u.Factor)
		case f.Density != nil:
			f.AmountG = ref(*f.EnteredAmount * u.Factor * *f.Density)
		}
	}
	if f.AmountG != nil && f.SugarContent != nil {
		f.SugarG = ref(*f.AmountG * *f.SugarContent / 100)
	}
	return f
}

// sameFeeding reports whether old, as stored, and f, as given, say the
// same. What the module derives does not count. The amount counts as
// entered (EnteredAmount and EnteredUnit, from Amount and Unit where f
// has none): a client that sends back what it entered says the same as
// the amount another client stored next to it. Density and sugar content
// count only where f sends them: left out they are the ones of old, which
// came from its feed type or its client. With the same feed type of one's
// own (a UUID) its label does not count either: it is the feed type's as
// it was when old was written.
func sameFeeding(old, f *Feeding) bool {
	if old == nil || f == nil {
		return old == f
	}
	a, b := *old, DeriveFeeding(*f)
	a.AmountG, b.AmountG, a.SugarG, b.SugarG = nil, nil, nil, nil
	if a.EnteredAmount != nil && a.EnteredUnit != nil && b.EnteredAmount != nil && b.EnteredUnit != nil {
		a.Amount, b.Amount, a.Unit, b.Unit = 0, 0, "", ""
	}
	if f.Density == nil {
		a.Density, b.Density = nil, nil
	}
	if f.SugarContent == nil {
		a.SugarContent, b.SugarContent = nil, nil
	}
	if a.FeedTypeID != nil && b.FeedTypeID != nil && *a.FeedTypeID == *b.FeedTypeID && IsUUID(*a.FeedTypeID) {
		a.FeedType, b.FeedType = "", ""
	}
	return reflect.DeepEqual(a, b)
}

// UserFeedType is a feed type of one person (UserFeedType of Stockkarte):
// personal reference data, not data of an apiary.
type UserFeedType struct {
	ID       string
	OwnerSub string
	Label    string
	Form     string
	// Density is g/ml, nil for solid feeds that are weighed.
	Density *float64
	// SugarContent is % sugar by weight.
	SugarContent         float64
	Archived             bool
	CreatedAt, UpdatedAt time.Time
}

const feedTypeColumns = `t.id, t.owner_sub, t.label, t.form, t.density, t.sugar_content, t.archived, t.created_at, t.updated_at`

func scanFeedType(row scanner) (UserFeedType, error) {
	var t UserFeedType
	var density sql.NullFloat64
	var created, updated string
	if err := row.Scan(&t.ID, &t.OwnerSub, &t.Label, &t.Form, &density, &t.SugarContent, &t.Archived, &created, &updated); err != nil {
		return UserFeedType{}, err
	}
	t.Density = optFloat(density)
	var err error
	if t.CreatedAt, err = parseTime(created); err != nil {
		return UserFeedType{}, err
	}
	if t.UpdatedAt, err = parseTime(updated); err != nil {
		return UserFeedType{}, err
	}
	return t, nil
}

func queryFeedTypes(ctx context.Context, q querier, query string, args ...any) ([]UserFeedType, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: feed types: %w", err)
	}
	defer rows.Close()
	list := []UserFeedType{}
	for rows.Next() {
		t, err := scanFeedType(rows)
		if err != nil {
			return nil, fmt.Errorf("store: feed types: %w", err)
		}
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: feed types: %w", err)
	}
	return list, nil
}

// ownerFeedTypes returns the feed types of owner by label, archived ones
// too.
func ownerFeedTypes(ctx context.Context, q querier, owner string) ([]UserFeedType, error) {
	list, err := queryFeedTypes(ctx, q, `SELECT `+feedTypeColumns+` FROM user_feed_types t WHERE t.owner_sub = ?`, owner)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(list, func(a, b UserFeedType) int {
		return cmp.Or(cmp.Compare(a.Label, b.Label), cmp.Compare(a.ID, b.ID))
	})
	return list, nil
}

// FeedTypes returns the feed types of actor by label, archived ones too
// (getFeedTypes of Stockkarte). With apiary, which actor must reach (else
// ErrNotFound), those of its keeper come instead, since only they can be
// fed there; a viewer, who cannot feed, gets none, and so does an actor
// with SharesOnly without apiary.
func (s *Store) FeedTypes(ctx context.Context, actor Actor, apiary string) ([]UserFeedType, error) {
	owner := actor.Sub
	if actor.SharesOnly && apiary == "" {
		return []UserFeedType{}, nil
	}
	if apiary != "" {
		keeper, _, err := keeperFor(ctx, s.db, actor, apiary, RoleEditor)
		if err != nil {
			return nil, err
		}
		if keeper == "" {
			return []UserFeedType{}, nil
		}
		owner = keeper
	}
	return ownerFeedTypes(ctx, s.db, owner)
}

// ownFeedType returns feed type id of actor, or ErrNotFound.
func ownFeedType(ctx context.Context, q querier, actor Actor, id string) (UserFeedType, error) {
	t, err := scanFeedType(q.QueryRowContext(ctx, `SELECT `+feedTypeColumns+` FROM user_feed_types t WHERE t.id = ? AND t.owner_sub = ?`,
		id, actor.Sub))
	if errors.Is(err, sql.ErrNoRows) {
		return UserFeedType{}, ErrNotFound
	}
	if err != nil {
		return UserFeedType{}, fmt.Errorf("store: feed type: %w", err)
	}
	return t, nil
}

// feedLabelFree returns ErrFeedTypeLabel if owner has a feed type
// labelled label other than except.
func feedLabelFree(ctx context.Context, tx *sql.Tx, owner, label, except string) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM user_feed_types WHERE owner_sub = ? AND label = ? AND id <> ?`, owner, label, except).Scan(&one)
	switch {
	case err == nil:
		return ErrFeedTypeLabel
	case errors.Is(err, sql.ErrNoRows):
		return nil
	default:
		return fmt.Errorf("store: feed type label: %w", err)
	}
}

func validFeedType(t UserFeedType) error {
	if !slices.Contains(FeedForms, t.Form) {
		return fmt.Errorf("store: invalid feed form %q", t.Form)
	}
	return nil
}

// CreateFeedType stores a feed type of actor with the fields of t;
// ErrFeedTypeLabel if it has one of that label.
func (s *Store) CreateFeedType(ctx context.Context, actor Actor, t UserFeedType) (UserFeedType, error) {
	now := s.now().UTC().Truncate(time.Millisecond)
	t.ID, t.OwnerSub, t.Archived, t.CreatedAt, t.UpdatedAt = s.newID(), actor.Sub, false, now, now
	if err := validFeedType(t); err != nil {
		return UserFeedType{}, err
	}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := feedLabelFree(ctx, tx, actor.Sub, t.Label, t.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO user_feed_types (id, owner_sub, label, form, density, sugar_content, archived, created_at,
			updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			t.ID, t.OwnerSub, t.Label, t.Form, t.Density, t.SugarContent, t.Archived, FormatTime(t.CreatedAt), FormatTime(t.UpdatedAt))
		if err != nil {
			return fmt.Errorf("store: create feed type: %w", err)
		}
		return nil
	})
	if err != nil {
		return UserFeedType{}, err
	}
	return t, nil
}

// UpdateFeedType loads feed type id of actor, lets change edit it and
// stores the result: ErrNotFound for one of someone else, ErrFeedTypeLabel
// for a label it has already. Feedings keep what they copied.
func (s *Store) UpdateFeedType(ctx context.Context, actor Actor, id string, change func(*UserFeedType) error) (UserFeedType, error) {
	var t UserFeedType
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		if t, err = ownFeedType(ctx, tx, actor, id); err != nil {
			return err
		}
		if err := change(&t); err != nil {
			return err
		}
		t.ID, t.OwnerSub = id, actor.Sub
		if err := validFeedType(t); err != nil {
			return err
		}
		if err := feedLabelFree(ctx, tx, actor.Sub, t.Label, id); err != nil {
			return err
		}
		t.UpdatedAt = s.now().UTC().Truncate(time.Millisecond)
		_, err = tx.ExecContext(ctx, `UPDATE user_feed_types SET label = ?, form = ?, density = ?, sugar_content = ?, archived = ?, updated_at = ?
			WHERE id = ?`, t.Label, t.Form, t.Density, t.SugarContent, t.Archived, FormatTime(t.UpdatedAt), id)
		if err != nil {
			return fmt.Errorf("store: update feed type: %w", err)
		}
		return nil
	})
	if err != nil {
		return UserFeedType{}, err
	}
	return t, nil
}

// DeleteFeedType deletes feed type id of actor (ErrNotFound for one of
// someone else or none). Feedings lose the link and keep the copy; stock
// items lose the link.
func (s *Store) DeleteFeedType(ctx context.Context, actor Actor, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := ownFeedType(ctx, tx, actor, id); err != nil {
			return err
		}
		return deleteFeedTypes(ctx, tx, `SELECT ?`, id)
	})
}

// deleteFeedTypes deletes the feed types sel selects with args and unlinks
// feedings and stock items from them; the items keep their movements.
func deleteFeedTypes(ctx context.Context, tx *sql.Tx, sel string, args ...any) error {
	for _, q := range []string{
		`UPDATE feeding_actions SET feed_type_id = NULL WHERE feed_type_id IN (` + sel + `)`,
		`UPDATE stock_items SET feed_type_id = NULL WHERE feed_type_id IN (` + sel + `)`,
		`DELETE FROM user_feed_types WHERE id IN (` + sel + `)`,
	} {
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return fmt.Errorf("store: delete feed types: %w", err)
		}
	}
	return nil
}

// applyFeedType copies label, density and sugar content of t onto f,
// unless the client sent density or sugar content itself.
func applyFeedType(f *Feeding, t UserFeedType) {
	f.FeedTypeID, f.FeedType = ref(t.ID), t.Label
	if f.Density == nil {
		f.Density = t.Density
	}
	if f.SugarContent == nil {
		f.SugarContent = ref(t.SugarContent)
	}
}

// resolveFeeding fills the FEEDING a from its feed type and derives
// AmountG and SugarG (findUserFeedType and deriveFeeding of Stockkarte,
// with the copy of the product pattern): a FeedTypeID that is a UUID must
// be a feed type of the keeper of the hive, archived or not, else
// ErrUnknownFeedType; a built-in id is taken as it is. Without FeedTypeID
// and without a built-in match, FeedType is compared with the labels of
// the keeper's feed types that are not archived. Label, density and sugar
// content of the feed type are copied onto the feeding, so a later change
// of the feed type leaves the feeding as it was.
func resolveFeeding(ctx context.Context, q querier, a *Action) error {
	if a.Type != ActionFeeding || a.Feeding == nil {
		return nil
	}
	f := *a.Feeding
	switch {
	case f.FeedTypeID != nil:
		if _, ok := BuiltinFeedType(*f.FeedTypeID); ok {
			break
		}
		if !IsUUID(*f.FeedTypeID) {
			return ErrUnknownFeedType
		}
		owner, err := hiveOwner(ctx, q, a.HiveID)
		if err != nil {
			return err
		}
		t, err := scanFeedType(q.QueryRowContext(ctx, `SELECT `+feedTypeColumns+` FROM user_feed_types t WHERE t.id = ? AND t.owner_sub = ?`,
			*f.FeedTypeID, owner))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnknownFeedType
		}
		if err != nil {
			return fmt.Errorf("store: feed type: %w", err)
		}
		applyFeedType(&f, t)
	case BuiltinFeedTypeID(f) == "":
		owner, err := hiveOwner(ctx, q, a.HiveID)
		if err != nil {
			return err
		}
		list, err := queryFeedTypes(ctx, q, `SELECT `+feedTypeColumns+` FROM user_feed_types t WHERE t.owner_sub = ? AND t.archived = 0
			ORDER BY t.label, t.id`, owner)
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(list, func(t UserFeedType) bool { return sameFeedLabel(t.Label, f.FeedType) }); i >= 0 {
			applyFeedType(&f, list[i])
		}
	}
	d := DeriveFeeding(f)
	a.Feeding = &d
	return nil
}
