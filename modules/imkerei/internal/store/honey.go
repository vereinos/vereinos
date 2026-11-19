package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Rules of honey lots (honey-rules.ts and honey.service.ts of Stockkarte).
const (
	// FillTolerance: jars are filled a little over their nominal weight and
	// a bucket is rarely weighed exactly, so a lot may give this share more
	// honey than it holds.
	FillTolerance = 0.03
	// MaxLotHarvests bounds the harvests of a lot.
	MaxLotHarvests = 50
	// MaxJarTypeParts bounds the parts of a jar type.
	MaxJarTypeParts = 10
	// MaxFillingLines bounds the lines of one filling.
	MaxFillingLines = 10
	// TraceWindowDays is how far Trace looks back for treatments of a
	// hive: the days up to and including the day of the harvest.
	TraceWindowDays = 365
	// BestBeforeYears is the default best-before date after filling.
	BestBeforeYears = 2
)

// honeyEpsilon is the noise of summing kilograms and pieces.
const honeyEpsilon = 1e-6

// HoneyError is a lot, jar type or filling that breaks a rule: Msg goes to
// the caller (400, or 409 with Conflict). It never names a value.
type HoneyError struct {
	Msg      string
	Conflict bool
}

func (e *HoneyError) Error() string { return "store: " + e.Msg }

// The refusals of honey, with the texts of Stockkarte where it has one.
var (
	errLotHarvests       = &HoneyError{Msg: "Harvests must be completed, from your own apiaries and in no other lot"}
	errLotNumberTaken    = &HoneyError{Msg: "A lot with this number already exists", Conflict: true}
	errLotNumberFixed    = &HoneyError{Msg: "The lot number cannot be changed once jars were filled"}
	errHoneyTypeFixed    = &HoneyError{Msg: "The honey type cannot be changed once jars were filled"}
	errLotQuantity       = &HoneyError{Msg: "The quantity is less than the honey already filled into jars"}
	errLotFilled         = &HoneyError{Msg: "Jars were filled from this lot; close it instead of deleting it", Conflict: true}
	errNoConflicts       = &HoneyError{Msg: "The lot has no withdrawal conflicts to confirm"}
	errLotClosed         = &HoneyError{Msg: "The lot is closed"}
	errBestBefore        = &HoneyError{Msg: "The best-before date must follow the filling"}
	errUnknownJarType    = &HoneyError{Msg: "Unknown or archived container"}
	errJarTypeTwice      = &HoneyError{Msg: "lines: each container at most once"}
	errNotEnoughHoney    = &HoneyError{Msg: "Not enough honey left in the lot"}
	errFillingOutOfStock = &HoneyError{Msg: "Jars of this filling are no longer in stock", Conflict: true}
	errJarTypeTaken      = &HoneyError{Msg: "A container with this name already exists", Conflict: true}
	errJarTypeParts      = &HoneyError{Msg: "components: each must be an own item of PACKAGING, SUPPLIES or OTHER that is not archived"}
	errPartTwice         = &HoneyError{Msg: "components: each item at most once"}
	errFillWeightFixed   = &HoneyError{Msg: "The fill weight cannot be changed once honey was filled into the container"}
	errJarTypeUsed       = &HoneyError{Msg: "Honey was filled into this container; archive it instead of deleting it", Conflict: true}
	// ErrWithdrawalUnconfirmed: honey of a lot with withdrawal conflicts
	// is filled only after the keeper confirmed it (E1).
	ErrWithdrawalUnconfirmed = &HoneyError{Msg: "withdrawal_unconfirmed", Conflict: true}
)

// PartCategories are the categories the parts of a jar type come from.
var PartCategories = []string{"PACKAGING", "SUPPLIES", "OTHER"}

// lotNumberPattern is the form of a lot number; it goes on the label after
// "L" (LMIV), so it is short and plain.
var lotNumberPattern = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}\-/._ ]*$`)

// MaxLotNumberLen bounds a lot number in characters.
const MaxLotNumberLen = 40

// ValidLotNumber reports whether n, trimmed, is a lot number.
func ValidLotNumber(n string) bool {
	c := utf8.RuneCountInString(n)
	return c >= 1 && c <= MaxLotNumberLen && lotNumberPattern.MatchString(n)
}

// HoneyTypePreset is a common honey type with the code of its lot numbers.
type HoneyTypePreset struct{ Code, Name string }

// HoneyTypePresets are HONEY_TYPE_PRESETS of Stockkarte.
var HoneyTypePresets = []HoneyTypePreset{
	{"FT", "Frühtracht"}, {"ST", "Sommertracht"}, {"BL", "Blütenhonig"}, {"RA", "Rapshonig"}, {"OB", "Obstblütenhonig"},
	{"LZ", "Löwenzahnhonig"}, {"RO", "Robinienhonig"}, {"LI", "Lindenhonig"}, {"KA", "Kastanienhonig"}, {"PH", "Phaceliahonig"},
	{"SB", "Sonnenblumenhonig"}, {"WA", "Waldhonig"}, {"HE", "Heidehonig"},
}

// foldMarks takes the marks off common Latin letters, as normalize('NFD')
// and dropping \p{M} does in Stockkarte.
var foldMarks = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "ā", "a", "ą", "a", "ă", "a",
	"ç", "c", "ć", "c", "č", "c", "ď", "d",
	"è", "e", "é", "e", "ê", "e", "ë", "e", "ē", "e", "ė", "e", "ę", "e", "ě", "e",
	"ì", "i", "í", "i", "î", "i", "ï", "i", "ī", "i", "į", "i",
	"ñ", "n", "ń", "n", "ň", "n",
	"ò", "o", "ó", "o", "ô", "o", "õ", "o", "ö", "o", "ō", "o", "ő", "o",
	"ŕ", "r", "ř", "r", "ś", "s", "š", "s", "ş", "s", "ș", "s", "ť", "t", "ţ", "t", "ț", "t",
	"ù", "u", "ú", "u", "û", "u", "ü", "u", "ū", "u", "ů", "u", "ű", "u", "ų", "u",
	"ý", "y", "ÿ", "y", "ź", "z", "ż", "z", "ž", "z",
)

func normalizeHoneyType(s string) string {
	return foldMarks.Replace(strings.ToLower(strings.TrimSpace(s)))
}

// HoneyTypeCode is the code of honeyType in lot numbers (honeyTypeCode of
// Stockkarte): that of a preset of the same name, else its first two
// letters, else HO.
func HoneyTypeCode(honeyType string) string {
	key := normalizeHoneyType(honeyType)
	for _, p := range HoneyTypePresets {
		if normalizeHoneyType(p.Name) == key {
			return p.Code
		}
	}
	var letters []byte
	for i := 0; i < len(key) && len(letters) < 2; i++ {
		if c := key[i]; c >= 'a' && c <= 'z' {
			letters = append(letters, c-'a'+'A')
		}
	}
	if len(letters) == 0 {
		return "HO"
	}
	return string(letters)
}

// nextLotNumber is suggestLotNumber of Stockkarte: prefix and the next
// running number after those of existing that start with prefix (ignoring
// case), at least two digits.
func nextLotNumber(prefix string, existing []string) string {
	next := 1
	for _, n := range existing {
		if len(n) < len(prefix) || !strings.EqualFold(n[:len(prefix)], prefix) {
			continue
		}
		rest := n[len(prefix):]
		end := 0
		for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
			end++
		}
		if v, err := strconv.Atoi(rest[:end]); err == nil && v+1 > next {
			next = v + 1
		}
	}
	return fmt.Sprintf("%s%02d", prefix, next)
}

// SuggestLotNumber returns the next free lot number YYYY-CODE-NN of actor
// for honeyType harvested at harvestDate: the year in the time zone of the
// club, the code of HoneyTypeCode and the running number per year and code.
func (s *Store) SuggestLotNumber(ctx context.Context, actor Actor, honeyType string, harvestDate time.Time) (string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT lot_number FROM honey_lots WHERE owner_sub = ?`, actor.Sub)
	if err != nil {
		return "", fmt.Errorf("store: lot numbers: %w", err)
	}
	defer rows.Close()
	var existing []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return "", fmt.Errorf("store: lot numbers: %w", err)
		}
		existing = append(existing, n)
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("store: lot numbers: %w", err)
	}
	prefix := fmt.Sprintf("%d-%s-", harvestDate.In(s.loc).Year(), HoneyTypeCode(honeyType))
	return nextLotNumber(prefix, existing), nil
}

// DefaultBestBefore is defaultBestBefore of Stockkarte: BestBeforeYears
// after fillDate.
func DefaultBestBefore(fillDate time.Time) time.Time { return fillDate.AddDate(BestBeforeYears, 0, 0) }

// FillingHoneyKg is the honey jarCount jars of fillWeightG take, in kg.
func FillingHoneyKg(jarCount, fillWeightG int) float64 { return float64(jarCount*fillWeightG) / 1000 }

// WithdrawalAck is the confirmation of the keeper that honey of a lot with
// withdrawal conflicts may be filled.
type WithdrawalAck struct {
	At    time.Time
	Note  string
	BySub *string
}

// LotHarvest is a harvest of a lot with the name of its apiary.
type LotHarvest struct {
	Harvest
	ApiaryName string
}

// HoneyFilling is a filling of jars from a lot (HoneyFilling of
// Stockkarte).
type HoneyFilling struct {
	ID, LotID, JarTypeID, JarTypeName string
	FillWeightG                       int
	ProductItemID                     string
	Date                              time.Time
	JarCount                          int
	HoneyKg                           float64
	BestBefore                        time.Time
	Note                              *string
	CreatedBySub                      *string
	CreatedAt                         time.Time
}

// HoneyLot is bulk honey of one honey type (HoneyLot of Stockkarte).
type HoneyLot struct {
	ID           string
	LotNumber    string
	HoneyType    string
	HarvestDate  time.Time
	QuantityKg   float64
	Container    *string
	WaterContent *float64
	Notes        *string
	Closed       bool
	// Ack is nil until the keeper confirmed the withdrawal conflicts.
	Ack *WithdrawalAck
	// Harvests, Conflicts and Fillings are read only: the conflicts are
	// those of all its harvests.
	Harvests  []LotHarvest
	Conflicts []WithdrawalConflict
	Fillings  []HoneyFilling
	CreatedAt time.Time
	UpdatedAt time.Time
}

// FilledKg is the honey filled into jars so far.
func (l HoneyLot) FilledKg() float64 {
	sum := 0.0
	for _, f := range l.Fillings {
		sum += f.HoneyKg
	}
	return sum
}

// NeedsAck reports whether jars are filled from l only after a
// confirmation of its withdrawal conflicts.
func (l HoneyLot) NeedsAck() bool { return len(l.Conflicts) > 0 && l.Ack == nil }

// HoneyLotFilter selects lots of a person.
type HoneyLotFilter struct {
	// IncludeClosed lists closed lots too.
	IncludeClosed bool
	// LotNumber, if set, lists the lot of that number only, closed or not.
	LotNumber string
}

const lotColumns = `l.id, l.lot_number, l.honey_type, l.harvest_date, l.quantity_kg, l.container, l.water_content, l.notes, l.closed,
	l.withdrawal_ack_at, l.withdrawal_ack_note, l.withdrawal_ack_by_sub, l.created_at, l.updated_at`

func scanLot(row scanner) (HoneyLot, error) {
	var l HoneyLot
	var container, notes, ackAt, ackNote, ackBy sql.NullString
	var water sql.NullFloat64
	var date, created, updated string
	if err := row.Scan(&l.ID, &l.LotNumber, &l.HoneyType, &date, &l.QuantityKg, &container, &water, &notes, &l.Closed,
		&ackAt, &ackNote, &ackBy, &created, &updated); err != nil {
		return HoneyLot{}, err
	}
	l.Container, l.WaterContent, l.Notes = optString(container), optFloat(water), optString(notes)
	var err error
	if l.HarvestDate, err = parseTime(date); err != nil {
		return HoneyLot{}, err
	}
	if l.CreatedAt, err = parseTime(created); err != nil {
		return HoneyLot{}, err
	}
	if l.UpdatedAt, err = parseTime(updated); err != nil {
		return HoneyLot{}, err
	}
	if ackAt.Valid {
		at, err := parseTime(ackAt.String)
		if err != nil {
			return HoneyLot{}, err
		}
		l.Ack = &WithdrawalAck{At: at, Note: ackNote.String, BySub: optString(ackBy)}
	}
	l.Harvests, l.Conflicts, l.Fillings = []LotHarvest{}, []WithdrawalConflict{}, []HoneyFilling{}
	return l, nil
}

// queryLots runs query, which selects lotColumns, and loads harvests,
// conflicts and fillings of the lots.
func queryLots(ctx context.Context, q querier, loc *time.Location, query string, args ...any) ([]HoneyLot, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: honey lots: %w", err)
	}
	list := []HoneyLot{}
	for rows.Next() {
		l, err := scanLot(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: honey lots: %w", err)
		}
		list = append(list, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("store: honey lots: %w", err)
	}
	if err := loadLotDetails(ctx, q, loc, list); err != nil {
		return nil, err
	}
	return list, nil
}

// loadLotDetails fills harvests, conflicts and fillings of the lots of
// list.
func loadLotDetails(ctx context.Context, q querier, loc *time.Location, list []HoneyLot) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]string, len(list))
	index := make(map[string]int, len(list))
	for i, l := range list {
		ids[i], index[l.ID] = l.ID, i
	}
	harvests, err := queryHarvests(ctx, q, `SELECT `+harvestColumns+` FROM harvests hv JOIN (SELECT 'OWNER' AS role) x
		WHERE hv.honey_lot_id IN (SELECT value FROM json_each(?)) ORDER BY hv.date, hv.id`, idList(ids))
	if err != nil {
		return err
	}
	if err := loadConflicts(ctx, q, loc, harvests); err != nil {
		return err
	}
	names, err := apiaryNames(ctx, q, harvests)
	if err != nil {
		return err
	}
	for _, h := range harvests {
		l := &list[index[*h.HoneyLotID]]
		l.Harvests = append(l.Harvests, LotHarvest{Harvest: h, ApiaryName: names[h.ApiaryID]})
		l.Conflicts = append(l.Conflicts, h.Conflicts...)
	}
	fillings, err := queryFillings(ctx, q, `WHERE f.lot_id IN (SELECT value FROM json_each(?))`, idList(ids))
	if err != nil {
		return err
	}
	for _, f := range fillings {
		l := &list[index[f.LotID]]
		l.Fillings = append(l.Fillings, f)
	}
	return nil
}

// apiaryNames returns the names of the apiaries of harvests by ID.
func apiaryNames(ctx context.Context, q querier, harvests []Harvest) (map[string]string, error) {
	names := map[string]string{}
	if len(harvests) == 0 {
		return names, nil
	}
	ids := make([]string, 0, len(harvests))
	for _, h := range harvests {
		ids = append(ids, h.ApiaryID)
	}
	rows, err := q.QueryContext(ctx, `SELECT id, name FROM apiaries WHERE id IN (SELECT value FROM json_each(?))`, idList(ids))
	if err != nil {
		return nil, fmt.Errorf("store: apiary names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("store: apiary names: %w", err)
		}
		names[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: apiary names: %w", err)
	}
	return names, nil
}

// queryFillings returns the fillings where matches, with their jar
// types, oldest first.
func queryFillings(ctx context.Context, q querier, where string, args ...any) ([]HoneyFilling, error) {
	rows, err := q.QueryContext(ctx, `SELECT f.id, f.lot_id, f.jar_type_id, j.name, j.fill_weight_g, f.product_item_id, f.date, f.jar_count,
		f.honey_kg, f.best_before, f.note, f.created_by_sub, f.created_at
		FROM honey_fillings f JOIN jar_types j ON j.id = f.jar_type_id `+where+` ORDER BY f.date, f.created_at, f.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: honey fillings: %w", err)
	}
	defer rows.Close()
	list := []HoneyFilling{}
	for rows.Next() {
		var f HoneyFilling
		var note, by sql.NullString
		var date, best, created string
		if err := rows.Scan(&f.ID, &f.LotID, &f.JarTypeID, &f.JarTypeName, &f.FillWeightG, &f.ProductItemID, &date, &f.JarCount,
			&f.HoneyKg, &best, &note, &by, &created); err != nil {
			return nil, fmt.Errorf("store: honey fillings: %w", err)
		}
		f.Note, f.CreatedBySub = optString(note), optString(by)
		if f.Date, err = parseTime(date); err != nil {
			return nil, err
		}
		if f.BestBefore, err = parseTime(best); err != nil {
			return nil, err
		}
		if f.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		list = append(list, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: honey fillings: %w", err)
	}
	return list, nil
}

// HoneyLots returns the lots of actor that match f, newest harvest first.
func (s *Store) HoneyLots(ctx context.Context, actor Actor, f HoneyLotFilter) ([]HoneyLot, error) {
	q := `SELECT ` + lotColumns + ` FROM honey_lots l WHERE l.owner_sub = ?`
	args := []any{actor.Sub}
	switch {
	case f.LotNumber != "":
		q += ` AND l.lot_number = ?`
		args = append(args, f.LotNumber)
	case !f.IncludeClosed:
		q += ` AND l.closed = 0`
	}
	return queryLots(ctx, s.db, s.loc, q+` ORDER BY l.harvest_date DESC, l.lot_number DESC, l.id`, args...)
}

// ownLot returns lot id of actor with its details, or ErrNotFound.
func ownLot(ctx context.Context, q querier, loc *time.Location, actor Actor, id string) (HoneyLot, error) {
	list, err := queryLots(ctx, q, loc, `SELECT `+lotColumns+` FROM honey_lots l WHERE l.id = ? AND l.owner_sub = ?`, id, actor.Sub)
	if err != nil {
		return HoneyLot{}, err
	}
	if len(list) == 0 {
		return HoneyLot{}, ErrNotFound
	}
	return list[0], nil
}

// HoneyLot returns lot id of actor, or ErrNotFound.
func (s *Store) HoneyLot(ctx context.Context, actor Actor, id string) (HoneyLot, error) {
	return ownLot(ctx, s.db, s.loc, actor, id)
}

// lotNumberFree returns errLotNumberTaken if owner has a lot other than
// except with number.
func lotNumberFree(ctx context.Context, tx *sql.Tx, owner, except, number string) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM honey_lots WHERE owner_sub = ? AND lot_number = ? AND id <> ?`, owner, number, except).Scan(&one)
	switch {
	case err == nil:
		return errLotNumberTaken
	case errors.Is(err, sql.ErrNoRows):
		return nil
	default:
		return fmt.Errorf("store: lot number: %w", err)
	}
}

// assignHarvests makes harvests ids those of lot: each must be completed,
// at an apiary of actor and in no other lot (else errLotHarvests, the one
// answer that tells none of them apart). It reports whether the set of
// harvests changed.
func assignHarvests(ctx context.Context, tx *sql.Tx, actor Actor, lot string, ids []string) (bool, error) {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) > 0 {
		var n int
		err := tx.QueryRowContext(ctx, `SELECT count(*) FROM harvests hv JOIN apiaries a ON a.id = hv.apiary_id
			WHERE hv.id IN (SELECT value FROM json_each(?)) AND hv.status = ? AND a.owner_sub = ?
			AND (hv.honey_lot_id IS NULL OR hv.honey_lot_id = ?)`, idList(ids), HarvestCompleted, actor.Sub, lot).Scan(&n)
		if err != nil {
			return false, fmt.Errorf("store: lot harvests: %w", err)
		}
		if n != len(ids) {
			return false, errLotHarvests
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM harvests WHERE honey_lot_id = ? ORDER BY id`, lot)
	if err != nil {
		return false, fmt.Errorf("store: lot harvests: %w", err)
	}
	var old []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return false, fmt.Errorf("store: lot harvests: %w", err)
		}
		old = append(old, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return false, fmt.Errorf("store: lot harvests: %w", err)
	}
	if slices.Equal(old, ids) {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE harvests SET honey_lot_id = NULL WHERE honey_lot_id = ?`, lot); err != nil {
		return false, fmt.Errorf("store: lot harvests: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE harvests SET honey_lot_id = ? WHERE id IN (SELECT value FROM json_each(?))`, lot, idList(ids)); err != nil {
		return false, fmt.Errorf("store: lot harvests: %w", err)
	}
	return true, nil
}

// CreateHoneyLot stores lot l of actor from the harvests harvestIDs
// (createLot of Stockkarte; assignHarvests). The caller validates the
// fields. A lot number actor has already is a *HoneyError with Conflict.
func (s *Store) CreateHoneyLot(ctx context.Context, actor Actor, l HoneyLot, harvestIDs []string) (HoneyLot, error) {
	l.ID = s.newID()
	now := FormatTime(s.now())
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := lotNumberFree(ctx, tx, actor.Sub, l.ID, l.LotNumber); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO honey_lots (id, owner_sub, lot_number, honey_type, harvest_date, quantity_kg, container,
			water_content, notes, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			l.ID, actor.Sub, l.LotNumber, l.HoneyType, FormatTime(l.HarvestDate), l.QuantityKg, l.Container, l.WaterContent, l.Notes, now, now)
		if err != nil {
			return fmt.Errorf("store: create honey lot: %w", err)
		}
		_, err = assignHarvests(ctx, tx, actor, l.ID, harvestIDs)
		return err
	})
	if err != nil {
		return HoneyLot{}, err
	}
	return s.HoneyLot(ctx, actor, l.ID)
}

// UpdateHoneyLot loads lot id of actor, lets change edit its fields and
// stores the result (updateLot of Stockkarte); harvestIDs, if not nil,
// replace its harvests as in CreateHoneyLot, and a changed set takes back
// the confirmation of the withdrawal conflicts. Once jars were filled,
// lot number and honey type stay; the quantity never falls below the
// honey filled less the tolerance.
func (s *Store) UpdateHoneyLot(ctx context.Context, actor Actor, id string, harvestIDs []string, change func(*HoneyLot) error) (HoneyLot, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		old, err := ownLot(ctx, tx, s.loc, actor, id)
		if err != nil {
			return err
		}
		l := old
		if err := change(&l); err != nil {
			return err
		}
		if len(old.Fillings) > 0 {
			switch {
			case l.LotNumber != old.LotNumber:
				return errLotNumberFixed
			case l.HoneyType != old.HoneyType:
				return errHoneyTypeFixed
			}
		}
		if l.QuantityKg*(1+FillTolerance) < old.FilledKg()-honeyEpsilon {
			return errLotQuantity
		}
		if l.LotNumber != old.LotNumber {
			if err := lotNumberFree(ctx, tx, actor.Sub, id, l.LotNumber); err != nil {
				return err
			}
		}
		if harvestIDs != nil {
			changed, err := assignHarvests(ctx, tx, actor, id, harvestIDs)
			if err != nil {
				return err
			}
			if changed {
				l.Ack = nil
			}
		}
		var ackAt, ackNote, ackBy any
		if l.Ack != nil {
			ackAt, ackNote, ackBy = FormatTime(l.Ack.At), l.Ack.Note, l.Ack.BySub
		}
		_, err = tx.ExecContext(ctx, `UPDATE honey_lots SET lot_number = ?, honey_type = ?, harvest_date = ?, quantity_kg = ?, container = ?,
			water_content = ?, notes = ?, closed = ?, withdrawal_ack_at = ?, withdrawal_ack_note = ?, withdrawal_ack_by_sub = ?, updated_at = ?
			WHERE id = ?`, l.LotNumber, l.HoneyType, FormatTime(l.HarvestDate), l.QuantityKg, l.Container, l.WaterContent, l.Notes, l.Closed,
			ackAt, ackNote, ackBy, FormatTime(s.now()), id)
		if err != nil {
			return fmt.Errorf("store: update honey lot: %w", err)
		}
		return nil
	})
	if err != nil {
		return HoneyLot{}, err
	}
	return s.HoneyLot(ctx, actor, id)
}

// DeleteHoneyLot deletes lot id of actor; its harvests leave it. A lot
// with fillings is closed instead (a *HoneyError with Conflict).
func (s *Store) DeleteHoneyLot(ctx context.Context, actor Actor, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		l, err := ownLot(ctx, tx, s.loc, actor, id)
		if err != nil {
			return err
		}
		if len(l.Fillings) > 0 {
			return errLotFilled
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM honey_lots WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete honey lot: %w", err)
		}
		return nil
	})
}

// ConfirmWithdrawal records that actor checked the withdrawal conflicts
// of lot id (E1): when, with note, by whom. A lot without conflicts has
// nothing to confirm.
func (s *Store) ConfirmWithdrawal(ctx context.Context, actor Actor, id, note string) (HoneyLot, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		l, err := ownLot(ctx, tx, s.loc, actor, id)
		if err != nil {
			return err
		}
		if len(l.Conflicts) == 0 {
			return errNoConflicts
		}
		now := FormatTime(s.now())
		_, err = tx.ExecContext(ctx, `UPDATE honey_lots SET withdrawal_ack_at = ?, withdrawal_ack_note = ?, withdrawal_ack_by_sub = ?,
			updated_at = ? WHERE id = ?`, now, note, actor.Sub, now, id)
		if err != nil {
			return fmt.Errorf("store: confirm withdrawal: %w", err)
		}
		return nil
	})
	if err != nil {
		return HoneyLot{}, err
	}
	return s.HoneyLot(ctx, actor, id)
}

// JarTypePart is what one jar of a jar type takes of an item, in its
// unit.
type JarTypePart struct {
	ItemID   string
	Quantity float64
	// ItemName, Unit and ItemArchived are those of the item (read only).
	ItemName     string
	Unit         string
	ItemArchived bool
}

// Kinds of container.
const (
	KindJar     = "jar"
	KindBucket  = "bucket"
	KindHobbock = "hobbock"
	KindBottle  = "bottle"
	KindOther   = "other"
)

// Kinds are the kinds of container, in the order of the form.
var Kinds = []string{KindJar, KindBucket, KindHobbock, KindBottle, KindOther}

// JarType is a container (Gebinde: jar, bucket, hobbock, bottle) of a
// fill weight and its parts (JarType of Stockkarte). jar type = container;
// the name stays as in Stockkarte, the tables, routes and the export.
type JarType struct {
	ID          string
	Kind        string
	Name        string
	FillWeightG int
	Archived    bool
	Parts       []JarTypePart
	// InUse: honey was filled into it; its fill weight is fixed then,
	// its kind is not (read only).
	InUse     bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

const jarTypeColumns = `j.id, j.kind, j.name, j.fill_weight_g, j.archived, EXISTS (SELECT 1 FROM honey_fillings f WHERE f.jar_type_id = j.id),
	j.created_at, j.updated_at`

// queryJarTypes runs query, which selects jarTypeColumns, and loads the
// parts of the jar types by item name.
func queryJarTypes(ctx context.Context, q querier, query string, args ...any) ([]JarType, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: jar types: %w", err)
	}
	list := []JarType{}
	for rows.Next() {
		var j JarType
		var created, updated string
		if err := rows.Scan(&j.ID, &j.Kind, &j.Name, &j.FillWeightG, &j.Archived, &j.InUse, &created, &updated); err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: jar types: %w", err)
		}
		if j.CreatedAt, err = parseTime(created); err == nil {
			j.UpdatedAt, err = parseTime(updated)
		}
		if err != nil {
			rows.Close()
			return nil, err
		}
		j.Parts = []JarTypePart{}
		list = append(list, j)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("store: jar types: %w", err)
	}
	if len(list) == 0 {
		return list, nil
	}
	ids := make([]string, len(list))
	index := make(map[string]int, len(list))
	for i, j := range list {
		ids[i], index[j.ID] = j.ID, i
	}
	rows, err = q.QueryContext(ctx, `SELECT p.jar_type_id, p.item_id, p.quantity, i.name, i.unit, i.archived
		FROM jar_type_parts p JOIN stock_items i ON i.id = p.item_id
		WHERE p.jar_type_id IN (SELECT value FROM json_each(?)) ORDER BY i.name, i.id`, idList(ids))
	if err != nil {
		return nil, fmt.Errorf("store: jar type parts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var jar string
		var p JarTypePart
		if err := rows.Scan(&jar, &p.ItemID, &p.Quantity, &p.ItemName, &p.Unit, &p.ItemArchived); err != nil {
			return nil, fmt.Errorf("store: jar type parts: %w", err)
		}
		j := &list[index[jar]]
		j.Parts = append(j.Parts, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: jar type parts: %w", err)
	}
	return list, nil
}

// JarTypes returns the jar types of actor: archived last, the largest
// first, then by name.
func (s *Store) JarTypes(ctx context.Context, actor Actor) ([]JarType, error) {
	return queryJarTypes(ctx, s.db, `SELECT `+jarTypeColumns+` FROM jar_types j WHERE j.owner_sub = ?
		ORDER BY j.archived, j.fill_weight_g DESC, j.name, j.id`, actor.Sub)
}

// ownJarType returns jar type id of actor, or ErrNotFound.
func ownJarType(ctx context.Context, q querier, actor Actor, id string) (JarType, error) {
	list, err := queryJarTypes(ctx, q, `SELECT `+jarTypeColumns+` FROM jar_types j WHERE j.id = ? AND j.owner_sub = ?`, id, actor.Sub)
	if err != nil {
		return JarType{}, err
	}
	if len(list) == 0 {
		return JarType{}, ErrNotFound
	}
	return list[0], nil
}

// jarTypeNameFree returns errJarTypeTaken if owner has a jar type other
// than except named name.
func jarTypeNameFree(ctx context.Context, tx *sql.Tx, owner, except, name string) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM jar_types WHERE owner_sub = ? AND name = ? AND id <> ?`, owner, name, except).Scan(&one)
	switch {
	case err == nil:
		return errJarTypeTaken
	case errors.Is(err, sql.ErrNoRows):
		return nil
	default:
		return fmt.Errorf("store: jar type name: %w", err)
	}
}

// writeParts replaces the parts of jar type id by parts: each an item of
// actor of PartCategories that is not archived, each once.
func writeParts(ctx context.Context, tx *sql.Tx, actor Actor, id string, parts []JarTypePart) error {
	ids := make([]string, 0, len(parts))
	for _, p := range parts {
		if slices.Contains(ids, p.ItemID) {
			return errPartTwice
		}
		ids = append(ids, p.ItemID)
	}
	if len(ids) > 0 {
		var n int
		err := tx.QueryRowContext(ctx, `SELECT count(*) FROM stock_items WHERE id IN (SELECT value FROM json_each(?)) AND owner_sub = ?
			AND archived = 0 AND category IN (SELECT value FROM json_each(?))`, idList(ids), actor.Sub, idList(PartCategories)).Scan(&n)
		if err != nil {
			return fmt.Errorf("store: jar type parts: %w", err)
		}
		if n != len(ids) {
			return errJarTypeParts
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM jar_type_parts WHERE jar_type_id = ?`, id); err != nil {
		return fmt.Errorf("store: jar type parts: %w", err)
	}
	for _, p := range parts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO jar_type_parts (jar_type_id, item_id, quantity) VALUES (?, ?, ?)`,
			id, p.ItemID, p.Quantity); err != nil {
			return fmt.Errorf("store: jar type parts: %w", err)
		}
	}
	return nil
}

// CreateJarType stores jar type j of actor with its parts (createJarType
// of Stockkarte). The caller validates the fields; a name actor has
// already is a *HoneyError with Conflict.
func (s *Store) CreateJarType(ctx context.Context, actor Actor, j JarType) (JarType, error) {
	j.ID = s.newID()
	if j.Kind == "" {
		j.Kind = KindJar
	}
	now := FormatTime(s.now())
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := jarTypeNameFree(ctx, tx, actor.Sub, j.ID, j.Name); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO jar_types (id, owner_sub, kind, name, fill_weight_g, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			j.ID, actor.Sub, j.Kind, j.Name, j.FillWeightG, now, now)
		if err != nil {
			return fmt.Errorf("store: create jar type: %w", err)
		}
		return writeParts(ctx, tx, actor, j.ID, j.Parts)
	})
	if err != nil {
		return JarType{}, err
	}
	return ownJarType(ctx, s.db, actor, j.ID)
}

// productName is the name of the finished goods of honeyType in jar type
// jarType.
func productName(honeyType, jarType string) string { return honeyType + " · " + jarType }

// UpdateJarType loads jar type id of actor, lets change edit kind, name,
// fill weight and archived, and stores the result (updateJarType of
// Stockkarte); parts, if not nil, replace its parts. The fill weight of a
// jar type in use stays. A new name renames its finished goods
// (ErrStockItemTaken if another item has that name).
func (s *Store) UpdateJarType(ctx context.Context, actor Actor, id string, parts []JarTypePart, change func(*JarType) error) (JarType, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		old, err := ownJarType(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		j := old
		if err := change(&j); err != nil {
			return err
		}
		if j.FillWeightG != old.FillWeightG && old.InUse {
			return errFillWeightFixed
		}
		if j.Name != old.Name {
			if err := jarTypeNameFree(ctx, tx, actor.Sub, id, j.Name); err != nil {
				return err
			}
			if err := renameProducts(ctx, tx, actor, id, j.Name); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE jar_types SET kind = ?, name = ?, fill_weight_g = ?, archived = ?, updated_at = ? WHERE id = ?`,
			j.Kind, j.Name, j.FillWeightG, j.Archived, FormatTime(s.now()), id)
		if err != nil {
			return fmt.Errorf("store: update jar type: %w", err)
		}
		if parts != nil {
			return writeParts(ctx, tx, actor, id, parts)
		}
		return nil
	})
	if err != nil {
		return JarType{}, err
	}
	return ownJarType(ctx, s.db, actor, id)
}

// renameProducts names the finished goods of jar type id after name.
func renameProducts(ctx context.Context, tx *sql.Tx, actor Actor, id, name string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, honey_type FROM stock_items WHERE owner_sub = ? AND jar_type_id = ?`, actor.Sub, id)
	if err != nil {
		return fmt.Errorf("store: rename finished goods: %w", err)
	}
	type product struct{ id, honeyType string }
	var list []product
	for rows.Next() {
		var p product
		var honeyType sql.NullString
		if err := rows.Scan(&p.id, &honeyType); err != nil {
			rows.Close()
			return fmt.Errorf("store: rename finished goods: %w", err)
		}
		p.honeyType = honeyType.String
		list = append(list, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return fmt.Errorf("store: rename finished goods: %w", err)
	}
	for _, p := range list {
		n := productName(p.honeyType, name)
		if err := itemNameFree(ctx, tx, actor.Sub, p.id, n); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE stock_items SET name = ? WHERE id = ?`, n, p.id); err != nil {
			return fmt.Errorf("store: rename finished goods: %w", err)
		}
	}
	return nil
}

// itemNameFree returns ErrStockItemTaken if owner has an item other than
// except named name.
func itemNameFree(ctx context.Context, tx *sql.Tx, owner, except, name string) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM stock_items WHERE owner_sub = ? AND name = ? AND id <> ?`, owner, name, except).Scan(&one)
	switch {
	case err == nil:
		return ErrStockItemTaken
	case errors.Is(err, sql.ErrNoRows):
		return nil
	default:
		return fmt.Errorf("store: stock item name: %w", err)
	}
}

// DeleteJarType deletes jar type id of actor with its parts and its
// finished goods without movements (deleteJarType of Stockkarte). A jar
// type in use is archived instead (a *HoneyError with Conflict).
func (s *Store) DeleteJarType(ctx context.Context, actor Actor, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		j, err := ownJarType(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if j.InUse {
			return errJarTypeUsed
		}
		// Finished goods left from fillings undone; those with movements
		// by hand stay without their jar type.
		if _, err := tx.ExecContext(ctx, `DELETE FROM stock_items WHERE owner_sub = ? AND jar_type_id = ?
			AND NOT EXISTS (SELECT 1 FROM stock_movements m WHERE m.item_id = stock_items.id)`, actor.Sub, id); err != nil {
			return fmt.Errorf("store: delete jar type: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM jar_types WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete jar type: %w", err)
		}
		return nil
	})
}

// FillingLine is a jar type and the number of jars filled in it.
type FillingLine struct {
	JarTypeID string
	JarCount  int
}

// FillingInput is a filling of jars from a lot (createHoneyFillingSchema
// of Stockkarte); the caller validates the fields.
type FillingInput struct {
	Date       time.Time
	BestBefore time.Time
	Note       *string
	Lines      []FillingLine
}

// StockWarning is an item a filling took more of than was in stock: the
// filling is booked anyway.
type StockWarning struct {
	ItemID, ItemName, Unit string
	Needed, Available      float64
}

// CreateFillings fills jars from lot id of actor in one transaction
// (createFillings of Stockkarte): per line a filling, the finished goods
// of honey type and jar type (created, or restored if archived) with a
// PRODUCTION of the jars under the lot number and best-before date, and a
// CONSUMPTION of each part not archived. The lot must be open, the
// best-before date after the filling, the jar types own and not archived,
// and the honey at most the quantity of the lot plus FillTolerance; a lot
// with withdrawal conflicts needs their confirmation
// (ErrWithdrawalUnconfirmed). Parts short of stock are warnings, not
// refusals.
func (s *Store) CreateFillings(ctx context.Context, actor Actor, id string, in FillingInput) (HoneyLot, []StockWarning, error) {
	var warnings []StockWarning
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		lot, err := ownLot(ctx, tx, s.loc, actor, id)
		if err != nil {
			return err
		}
		switch {
		case lot.Closed:
			return errLotClosed
		case !in.BestBefore.After(in.Date):
			return errBestBefore
		case lot.NeedsAck():
			return ErrWithdrawalUnconfirmed
		}
		jarIDs := make([]string, 0, len(in.Lines))
		for _, line := range in.Lines {
			if slices.Contains(jarIDs, line.JarTypeID) {
				return errJarTypeTwice
			}
			jarIDs = append(jarIDs, line.JarTypeID)
		}
		jars, err := queryJarTypes(ctx, tx, `SELECT `+jarTypeColumns+` FROM jar_types j WHERE j.owner_sub = ? AND j.archived = 0
			AND j.id IN (SELECT value FROM json_each(?))`, actor.Sub, idList(jarIDs))
		if err != nil {
			return err
		}
		if len(jars) != len(jarIDs) {
			return errUnknownJarType
		}
		byID := map[string]JarType{}
		for _, j := range jars {
			byID[j.ID] = j
		}
		needed := lot.FilledKg()
		need := map[string]float64{}
		var items []string
		for _, line := range in.Lines {
			j := byID[line.JarTypeID]
			needed += FillingHoneyKg(line.JarCount, j.FillWeightG)
			for _, p := range j.Parts {
				if p.ItemArchived {
					continue
				}
				if _, ok := need[p.ItemID]; !ok {
					items = append(items, p.ItemID)
				}
				need[p.ItemID] += p.Quantity * float64(line.JarCount)
			}
		}
		if needed > lot.QuantityKg*(1+FillTolerance)+honeyEpsilon {
			return errNotEnoughHoney
		}
		for _, item := range items {
			it, err := ownItem(ctx, tx, actor, item)
			if err != nil {
				return err
			}
			if it.Quantity < need[item]-honeyEpsilon {
				warnings = append(warnings, StockWarning{ItemID: it.ID, ItemName: it.Name, Unit: it.Unit, Needed: need[item], Available: it.Quantity})
			}
		}
		now := FormatTime(s.now())
		for _, line := range in.Lines {
			j := byID[line.JarTypeID]
			product, err := s.resolveProduct(ctx, tx, actor, lot.HoneyType, j)
			if err != nil {
				return err
			}
			filling := s.newID()
			_, err = tx.ExecContext(ctx, `INSERT INTO honey_fillings (id, lot_id, jar_type_id, product_item_id, date, jar_count, honey_kg,
				best_before, note, created_by_sub, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				filling, id, j.ID, product, FormatTime(in.Date), line.JarCount, FillingHoneyKg(line.JarCount, j.FillWeightG),
				FormatTime(in.BestBefore), in.Note, actor.Sub, now)
			if err != nil {
				return fmt.Errorf("store: create filling: %w", err)
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO stock_movements (id, item_id, type, quantity, date, lot_number, expiry_date, filling_id,
				created_by_sub, created_at) VALUES (?, ?, 'PRODUCTION', ?, ?, ?, ?, ?, ?, ?)`,
				s.newID(), product, float64(line.JarCount), FormatTime(in.Date), lot.LotNumber, FormatTime(in.BestBefore), filling, actor.Sub, now)
			if err != nil {
				return fmt.Errorf("store: create filling: %w", err)
			}
			for _, p := range j.Parts {
				if p.ItemArchived {
					continue
				}
				_, err = tx.ExecContext(ctx, `INSERT INTO stock_movements (id, item_id, type, quantity, date, filling_id, created_by_sub, created_at)
					VALUES (?, ?, 'CONSUMPTION', ?, ?, ?, ?, ?)`,
					s.newID(), p.ItemID, -p.Quantity*float64(line.JarCount), FormatTime(in.Date), filling, actor.Sub, now)
				if err != nil {
					return fmt.Errorf("store: create filling: %w", err)
				}
			}
		}
		return nil
	})
	if err != nil {
		return HoneyLot{}, nil, err
	}
	lot, err := s.HoneyLot(ctx, actor, id)
	if err != nil {
		return HoneyLot{}, nil, err
	}
	if warnings == nil {
		warnings = []StockWarning{}
	}
	return lot, warnings, nil
}

// resolveProduct returns the finished goods item of actor for honeyType
// in jar type j (resolveProduct of Stockkarte): restored if archived,
// created on first use, named productName (ErrStockItemTaken if another
// item has that name).
func (s *Store) resolveProduct(ctx context.Context, tx *sql.Tx, actor Actor, honeyType string, j JarType) (string, error) {
	var id string
	var archived bool
	err := tx.QueryRowContext(ctx, `SELECT id, archived FROM stock_items WHERE owner_sub = ? AND honey_type = ? AND jar_type_id = ?`,
		actor.Sub, honeyType, j.ID).Scan(&id, &archived)
	switch {
	case err == nil:
		if archived {
			if _, err := tx.ExecContext(ctx, `UPDATE stock_items SET archived = 0, updated_at = ? WHERE id = ?`, FormatTime(s.now()), id); err != nil {
				return "", fmt.Errorf("store: finished goods: %w", err)
			}
		}
		return id, nil
	case !errors.Is(err, sql.ErrNoRows):
		return "", fmt.Errorf("store: finished goods: %w", err)
	}
	id, name := s.newID(), productName(honeyType, j.Name)
	if err := itemNameFree(ctx, tx, actor.Sub, id, name); err != nil {
		return "", err
	}
	now := FormatTime(s.now())
	_, err = tx.ExecContext(ctx, `INSERT INTO stock_items (id, owner_sub, name, category, unit, honey_type, jar_type_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'pcs', ?, ?, ?, ?)`, id, actor.Sub, name, CategoryHoney, honeyType, j.ID, now, now)
	if err != nil {
		return "", fmt.Errorf("store: finished goods: %w", err)
	}
	return id, nil
}

// lotStock is the stock of item under lotNumber.
func lotStock(ctx context.Context, q querier, item, lotNumber string) (float64, error) {
	var n float64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(sum(quantity), 0) FROM stock_movements WHERE item_id = ? AND lot_number = ?`,
		item, lotNumber).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("store: lot stock: %w", err)
	}
	return n, nil
}

// DeleteFilling undoes filling id of a lot of actor with all its
// movements (deleteFilling of Stockkarte), while all of its jars of the
// lot are still in stock (else a *HoneyError with Conflict). It returns
// the lot.
func (s *Store) DeleteFilling(ctx context.Context, actor Actor, id string) (HoneyLot, error) {
	var lotID string
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var product, lotNumber string
		var jars int
		err := tx.QueryRowContext(ctx, `SELECT f.lot_id, f.product_item_id, f.jar_count, l.lot_number FROM honey_fillings f
			JOIN honey_lots l ON l.id = f.lot_id WHERE f.id = ? AND l.owner_sub = ?`, id, actor.Sub).Scan(&lotID, &product, &jars, &lotNumber)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: delete filling: %w", err)
		}
		stock, err := lotStock(ctx, tx, product, lotNumber)
		if err != nil {
			return err
		}
		if stock-float64(jars) < -honeyEpsilon {
			return errFillingOutOfStock
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM honey_fillings WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete filling: %w", err)
		}
		return nil
	})
	if err != nil {
		return HoneyLot{}, err
	}
	return s.HoneyLot(ctx, actor, lotID)
}

// TraceTreatment is a treatment of a hive of a harvest in the window of
// Trace.
type TraceTreatment struct {
	ActionID             string
	Date                 time.Time
	Product              string
	WithdrawalPeriodDays *int
	// WithdrawalUntil is the start of the first day without withdrawal
	// period, nil without one.
	WithdrawalUntil *time.Time
	// Conflict: the harvest fell into the withdrawal period.
	Conflict bool
}

// TraceHive is a hive of a harvest; a hive deleted for good has no ID and
// no treatments, only the copy of its name.
type TraceHive struct {
	HarvestHive
	Treatments []TraceTreatment
}

// TraceHarvest is a harvest of a lot with its hives.
type TraceHarvest struct {
	ID, ApiaryID, ApiaryName string
	Date                     time.Time
	TotalWeight              *float64
	TotalWeightUnit          string
	Hives                    []TraceHive
}

// TraceFilling is a filling with the stock of its finished goods left
// under the lot number.
type TraceFilling struct {
	HoneyFilling
	StockLeft float64
}

// LotTrace traces a lot back to harvests, hives and treatments and
// forward to its fillings.
type LotTrace struct {
	Lot      HoneyLot
	Harvests []TraceHarvest
	Fillings []TraceFilling
}

// Trace returns the trace of lot id of actor: its harvests with date and
// apiary, their hives with the copy of their names, frames and honey, the
// treatments of those hives in the TraceWindowDays up to the day of the
// harvest (in the time zone of the club) with withdrawal period and
// conflict, and its fillings with the stock left. Only treatments of hives
// at apiaries of actor count. Sales are in SaleTrace.
func (s *Store) Trace(ctx context.Context, actor Actor, id string) (LotTrace, error) {
	lot, err := ownLot(ctx, s.db, s.loc, actor, id)
	if err != nil {
		return LotTrace{}, err
	}
	var hiveIDs []string
	for _, h := range lot.Harvests {
		for _, hh := range h.Hives {
			if hh.HiveID != nil {
				hiveIDs = append(hiveIDs, *hh.HiveID)
			}
		}
	}
	type fact struct {
		TreatmentFact
		actionID string
	}
	byHive := map[string][]fact{}
	if len(hiveIDs) > 0 {
		rows, err := s.db.QueryContext(ctx, `SELECT ac.id, ac.hive_id, ac.date, t.product, t.withdrawal_period_days
			FROM actions ac JOIN treatment_actions t ON t.action_id = ac.id JOIN hives h ON h.id = ac.hive_id
			JOIN apiaries a ON a.id = h.apiary_id
			WHERE a.owner_sub = ? AND ac.hive_id IN (SELECT value FROM json_each(?)) ORDER BY ac.date, ac.id`, actor.Sub, idList(hiveIDs))
		if err != nil {
			return LotTrace{}, fmt.Errorf("store: trace treatments: %w", err)
		}
		for rows.Next() {
			var f fact
			var date string
			var days sql.NullInt64
			if err := rows.Scan(&f.actionID, &f.HiveID, &date, &f.Product, &days); err != nil {
				rows.Close()
				return LotTrace{}, fmt.Errorf("store: trace treatments: %w", err)
			}
			if f.Date, err = parseTime(date); err != nil {
				rows.Close()
				return LotTrace{}, err
			}
			f.WithdrawalPeriodDays = optInt(days)
			byHive[f.HiveID] = append(byHive[f.HiveID], f)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return LotTrace{}, fmt.Errorf("store: trace treatments: %w", err)
		}
	}
	out := LotTrace{Lot: lot, Harvests: make([]TraceHarvest, 0, len(lot.Harvests)), Fillings: make([]TraceFilling, 0, len(lot.Fillings))}
	for _, h := range lot.Harvests {
		th := TraceHarvest{
			ID: h.ID, ApiaryID: h.ApiaryID, ApiaryName: h.ApiaryName, Date: h.Date, TotalWeight: h.TotalWeight,
			TotalWeightUnit: h.TotalWeightUnit, Hives: make([]TraceHive, 0, len(h.Hives)),
		}
		harvestDay := civilDay(h.Date, s.loc)
		from := harvestDay.AddDate(0, 0, -TraceWindowDays)
		for _, hh := range h.Hives {
			hive := TraceHive{HarvestHive: hh, Treatments: []TraceTreatment{}}
			if hh.HiveID != nil {
				for _, f := range byHive[*hh.HiveID] {
					day := civilDay(f.Date, s.loc)
					if day.Before(from) || day.After(harvestDay) {
						continue
					}
					tt := TraceTreatment{ActionID: f.actionID, Date: f.Date, Product: f.Product, WithdrawalPeriodDays: f.WithdrawalPeriodDays}
					if until, ok := withdrawalEnd(day, f.WithdrawalPeriodDays, s.loc); ok {
						tt.WithdrawalUntil = &until
						tt.Conflict = harvestDay.Before(civilDay(until, s.loc))
					}
					hive.Treatments = append(hive.Treatments, tt)
				}
			}
			th.Hives = append(th.Hives, hive)
		}
		out.Harvests = append(out.Harvests, th)
	}
	for _, f := range lot.Fillings {
		left, err := lotStock(ctx, s.db, f.ProductItemID, lot.LotNumber)
		if err != nil {
			return LotTrace{}, err
		}
		out.Fillings = append(out.Fillings, TraceFilling{HoneyFilling: f, StockLeft: left})
	}
	return out, nil
}

// ownLotsAndJarTypes returns the lots of sub, oldest first, and its jar
// types for the export.
func (s *Store) ownLotsAndJarTypes(ctx context.Context, sub string) ([]HoneyLot, []JarType, error) {
	lots, err := queryLots(ctx, s.db, s.loc, `SELECT `+lotColumns+` FROM honey_lots l WHERE l.owner_sub = ? ORDER BY l.created_at, l.id`, sub)
	if err != nil {
		return nil, nil, err
	}
	jars, err := queryJarTypes(ctx, s.db, `SELECT `+jarTypeColumns+` FROM jar_types j WHERE j.owner_sub = ? ORDER BY j.created_at, j.id`, sub)
	if err != nil {
		return nil, nil, err
	}
	return lots, jars, nil
}
