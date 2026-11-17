package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"time"
)

var (
	// ErrBuiltinProduct means a built-in treatment product would change.
	ErrBuiltinProduct = errors.New("store: built-in treatment products cannot change")
	// ErrProductName means the person has a product of that name already.
	ErrProductName = errors.New("store: a treatment product of this name exists")
	// ErrUnknownProduct means a treatment or a stock item names a product
	// that is neither built in nor one it may use.
	ErrUnknownProduct = errors.New("store: unknown treatment product")
)

// TreatmentProduct is a medicine to treat with (TreatmentProduct of
// Stockkarte): built in, or of one person. Ingredients come later.
type TreatmentProduct struct {
	ID string
	// OwnerSub is the subject of its owner, "" for a built-in one.
	OwnerSub             string
	Name                 string
	PhysicalForm         string
	ApplicationMethod    *string
	DefaultUnit          *string
	Density              *float64
	WithdrawalPeriodDays *int
	BuiltIn              bool
	CreatedAt, UpdatedAt time.Time
}

// Treatment is what a TREATMENT action applied (TreatmentAction of
// Stockkarte).
type Treatment struct {
	// Product is the name of the medicine. With a ProductID it is copied
	// from the product when the treatment is written.
	Product   string
	ProductID *string
	Quantity  *float64
	Unit      string
	LotNumber *string
	Duration  *string
	// WithdrawalPeriodDays is copied from the product when the treatment
	// is written, nil without one; it is not taken from the caller.
	WithdrawalPeriodDays *int
	MiteCountMethod      *string
	MiteCountBefore      *float64
	MiteCountAfter       *float64
	MiteSampleSize       *int
	// Entered says that Quantity and Unit are as entered (enteredQuantity
	// of an answer), never the quantity as an answer shows it. It is not
	// stored.
	Entered bool
}

// sameTreatment reports whether old, as stored, and t, as given, say the
// same. The copies taken from a product do not count: they are the
// product's as it was when old was written. The quantity of old as an
// answer shows it (ShownTreatmentQuantity) counts as the stored one, so a
// client that sends back what it read keeps the treatment with its exact
// quantity, its id and its author. A quantity t has as entered counts
// only as itself.
func sameTreatment(old, t *Treatment) bool {
	if old == nil || t == nil {
		return old == t
	}
	a, b := *old, *keepStoredQuantity(old, t)
	a.WithdrawalPeriodDays, b.WithdrawalPeriodDays = nil, nil
	a.Entered, b.Entered = false, false
	if a.ProductID != nil && b.ProductID != nil {
		a.Product, b.Product = "", ""
	}
	return reflect.DeepEqual(a, b)
}

// keepStoredQuantity returns t, with the quantity and unit of old as
// stored where t has them as an answer shows old's (ShownTreatmentQuantity)
// and not as entered. A client that knows only the shown quantity and
// changes, say, the lot number thus keeps 2.5 ml instead of writing the
// 3 ml it read: the medicine record (Art. 108 of Regulation (EU) 2019/6)
// keeps what was recorded. Such a client cannot set the shown quantity
// itself; one that sends enteredQuantity can. With another product the
// quantity is the one sent: 3 ml of another product are not the 2.5 ml
// recorded for this one.
func keepStoredQuantity(old, t *Treatment) *Treatment {
	if old == nil || t == nil || old.Quantity == nil || t.Quantity == nil || t.Entered || !sameProduct(old, t) {
		return t
	}
	if q, unit := ShownTreatmentQuantity(*old.Quantity, old.Unit); q != *t.Quantity || unit != t.Unit {
		return t
	}
	c := *t
	c.Quantity, c.Unit = old.Quantity, old.Unit
	return &c
}

// sameProduct reports whether old and t name the same product: the same
// ProductID, or without one on both the same name.
func sameProduct(old, t *Treatment) bool {
	if old.ProductID != nil || t.ProductID != nil {
		return old.ProductID != nil && t.ProductID != nil && *old.ProductID == *t.ProductID
	}
	return old.Product == t.Product
}

// keepStoredQuantities applies keepStoredQuantity to the treatments among
// added (new actions of an inspection) against the old treatments not
// kept, where a product has exactly one of each: that is the treatment
// changed. A client that knows only the shown quantity and changes the
// lot thus keeps the exact quantity there too.
func keepStoredQuantities(olds []Action, kept []bool, added []Action) {
	type pair struct{ old, added []int }
	pairs := map[string]*pair{}
	key := func(t *Treatment) string {
		if t.ProductID != nil {
			return "id:" + *t.ProductID
		}
		return "name:" + t.Product
	}
	at := func(t *Treatment) *pair {
		k := key(t)
		if pairs[k] == nil {
			pairs[k] = &pair{}
		}
		return pairs[k]
	}
	for i, old := range olds {
		if !kept[i] && old.Type == ActionTreatment && old.Treatment != nil {
			p := at(old.Treatment)
			p.old = append(p.old, i)
		}
	}
	for i, a := range added {
		if a.Type == ActionTreatment && a.Treatment != nil {
			p := at(a.Treatment)
			p.added = append(p.added, i)
		}
	}
	for _, p := range pairs {
		if len(p.old) == 1 && len(p.added) == 1 {
			a := &added[p.added[0]]
			a.Treatment = keepStoredQuantity(olds[p.old[0]].Treatment, a.Treatment)
		}
	}
}

// ShownTreatmentQuantity is quantity q in unit as an answer shows it
// (convertVolumeForUser and convertMassForUser of Stockkarte, metric): L,
// l and ml from 1 L in L to a hundredth, below in whole ml; g to a tenth;
// other units as stored. Unlike there, a quantity above 0 that would show
// as 0 stays as stored: a dose never shows as nothing, and sent back it
// is still above 0.
func ShownTreatmentQuantity(q float64, unit string) (float64, string) {
	shown, shownUnit := q, unit
	switch unit {
	case "L", "l", "ml":
		liters := q
		if unit == "ml" {
			liters = q / 1000
		}
		if liters < 1 {
			shown, shownUnit = math.Round(liters*1000), "ml"
		} else {
			shown, shownUnit = math.Round(liters*100)/100, "L"
		}
	case "g":
		shown = math.Round(q*10) / 10
	}
	if shown == 0 && q > 0 {
		return q, unit
	}
	return shown, shownUnit
}

const productColumns = `p.id, p.owner_sub, p.name, p.physical_form, p.application_method, p.default_unit, p.density,
	p.withdrawal_period_days, p.created_at, p.updated_at`

func scanProduct(row scanner) (TreatmentProduct, error) {
	var p TreatmentProduct
	var method, unit sql.NullString
	var density sql.NullFloat64
	var days sql.NullInt64
	var created, updated string
	if err := row.Scan(&p.ID, &p.OwnerSub, &p.Name, &p.PhysicalForm, &method, &unit, &density, &days, &created, &updated); err != nil {
		return TreatmentProduct{}, err
	}
	p.ApplicationMethod, p.DefaultUnit, p.Density, p.WithdrawalPeriodDays = optString(method), optString(unit), optFloat(density), optInt(days)
	var err error
	if p.CreatedAt, err = parseTime(created); err != nil {
		return TreatmentProduct{}, err
	}
	if p.UpdatedAt, err = parseTime(updated); err != nil {
		return TreatmentProduct{}, err
	}
	return p, nil
}

func optInt(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

func queryProducts(ctx context.Context, q querier, query string, args ...any) ([]TreatmentProduct, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: treatment products: %w", err)
	}
	defer rows.Close()
	list := []TreatmentProduct{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, fmt.Errorf("store: treatment products: %w", err)
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: treatment products: %w", err)
	}
	return list, nil
}

// TreatmentProducts returns the built-in products and those of actor, by
// built in first, then name (findAll of Stockkarte). With apiary, which
// actor must reach (else ErrNotFound), those of its keeper come too, so
// helpers who may write there can treat with the keeper's medicines; a
// viewer gets only the built-in ones and its own. An actor with
// SharesOnly gets none of its own: only the keeper's at a shared apiary.
func (s *Store) TreatmentProducts(ctx context.Context, actor Actor, apiary string) ([]TreatmentProduct, error) {
	owners := []string{}
	if !actor.SharesOnly {
		owners = append(owners, actor.Sub)
	}
	if apiary != "" {
		keeper, _, err := keeperFor(ctx, s.db, actor, apiary, RoleEditor)
		if err != nil {
			return nil, err
		}
		if keeper != "" {
			owners = append(owners, keeper)
		}
	}
	own, err := queryProducts(ctx, s.db, `SELECT `+productColumns+` FROM treatment_products p
		WHERE p.owner_sub IN (SELECT value FROM json_each(?))`, idList(owners))
	if err != nil {
		return nil, err
	}
	list := append(slices.Clone(BuiltinTreatmentProducts), own...)
	slices.SortStableFunc(list, func(a, b TreatmentProduct) int {
		if a.BuiltIn != b.BuiltIn {
			if a.BuiltIn {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return list, nil
}

// ownProduct returns product id of actor: ErrBuiltinProduct for a
// built-in one, ErrNotFound for one of someone else or none.
func ownProduct(ctx context.Context, q querier, actor Actor, id string) (TreatmentProduct, error) {
	if _, ok := BuiltinTreatmentProduct(id); ok {
		return TreatmentProduct{}, ErrBuiltinProduct
	}
	p, err := scanProduct(q.QueryRowContext(ctx, `SELECT `+productColumns+` FROM treatment_products p WHERE p.id = ? AND p.owner_sub = ?`,
		id, actor.Sub))
	if errors.Is(err, sql.ErrNoRows) {
		return TreatmentProduct{}, ErrNotFound
	}
	if err != nil {
		return TreatmentProduct{}, fmt.Errorf("store: treatment product: %w", err)
	}
	return p, nil
}

// productNameFree returns ErrProductName if owner has a product named
// name other than except.
func productNameFree(ctx context.Context, tx *sql.Tx, owner, name, except string) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM treatment_products WHERE owner_sub = ? AND name = ? AND id <> ?`, owner, name, except).Scan(&one)
	switch {
	case err == nil:
		return ErrProductName
	case errors.Is(err, sql.ErrNoRows):
		return nil
	default:
		return fmt.Errorf("store: treatment product name: %w", err)
	}
}

func validProduct(p TreatmentProduct) error {
	if !slices.Contains(PhysicalForms, p.PhysicalForm) {
		return fmt.Errorf("store: invalid physical form %q", p.PhysicalForm)
	}
	if p.ApplicationMethod != nil && !slices.Contains(ApplicationMethods, *p.ApplicationMethod) {
		return fmt.Errorf("store: invalid application method %q", *p.ApplicationMethod)
	}
	return nil
}

func insertProduct(ctx context.Context, tx *sql.Tx, p TreatmentProduct) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO treatment_products (id, owner_sub, name, physical_form, application_method, default_unit,
		density, withdrawal_period_days, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.OwnerSub, p.Name, p.PhysicalForm, p.ApplicationMethod, p.DefaultUnit, p.Density, p.WithdrawalPeriodDays,
		FormatTime(p.CreatedAt), FormatTime(p.UpdatedAt))
	if err != nil {
		return fmt.Errorf("store: create treatment product: %w", err)
	}
	return nil
}

// CreateTreatmentProduct stores a product of actor with the fields of p;
// ErrProductName if it has one of that name.
func (s *Store) CreateTreatmentProduct(ctx context.Context, actor Actor, p TreatmentProduct) (TreatmentProduct, error) {
	now := s.now().UTC().Truncate(time.Millisecond)
	p.ID, p.OwnerSub, p.BuiltIn, p.CreatedAt, p.UpdatedAt = s.newID(), actor.Sub, false, now, now
	if err := validProduct(p); err != nil {
		return TreatmentProduct{}, err
	}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := productNameFree(ctx, tx, actor.Sub, p.Name, p.ID); err != nil {
			return err
		}
		return insertProduct(ctx, tx, p)
	})
	if err != nil {
		return TreatmentProduct{}, err
	}
	return p, nil
}

// UpdateTreatmentProduct loads product id of actor, lets change edit it
// and stores the result: ErrBuiltinProduct for a built-in one, ErrNotFound
// for one of someone else, ErrProductName for a name it has already.
// Treatments keep the name and withdrawal period they were written with.
func (s *Store) UpdateTreatmentProduct(ctx context.Context, actor Actor, id string, change func(*TreatmentProduct) error) (TreatmentProduct, error) {
	var p TreatmentProduct
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		if p, err = ownProduct(ctx, tx, actor, id); err != nil {
			return err
		}
		if err := change(&p); err != nil {
			return err
		}
		p.ID, p.OwnerSub, p.BuiltIn = id, actor.Sub, false
		if err := validProduct(p); err != nil {
			return err
		}
		if err := productNameFree(ctx, tx, actor.Sub, p.Name, id); err != nil {
			return err
		}
		p.UpdatedAt = s.now().UTC().Truncate(time.Millisecond)
		_, err = tx.ExecContext(ctx, `UPDATE treatment_products SET name = ?, physical_form = ?, application_method = ?, default_unit = ?,
			density = ?, withdrawal_period_days = ?, updated_at = ? WHERE id = ?`,
			p.Name, p.PhysicalForm, p.ApplicationMethod, p.DefaultUnit, p.Density, p.WithdrawalPeriodDays, FormatTime(p.UpdatedAt), id)
		if err != nil {
			return fmt.Errorf("store: update treatment product: %w", err)
		}
		return nil
	})
	if err != nil {
		return TreatmentProduct{}, err
	}
	return p, nil
}

// DeleteTreatmentProduct deletes product id of actor (ErrBuiltinProduct,
// ErrNotFound as for UpdateTreatmentProduct). Treatments and stock items
// lose the link and keep the rest.
func (s *Store) DeleteTreatmentProduct(ctx context.Context, actor Actor, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := ownProduct(ctx, tx, actor, id); err != nil {
			return err
		}
		return deleteProducts(ctx, tx, `SELECT ?`, id)
	})
}

// deleteProducts deletes the own products sel selects with args and
// unlinks treatments and stock items from them.
func deleteProducts(ctx context.Context, tx *sql.Tx, sel string, args ...any) error {
	for _, q := range []string{
		`UPDATE treatment_actions SET product_id = NULL WHERE product_id IN (` + sel + `)`,
		`UPDATE stock_items SET treatment_product_id = NULL WHERE treatment_product_id IN (` + sel + `)`,
		`DELETE FROM treatment_products WHERE id IN (` + sel + `)`,
	} {
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return fmt.Errorf("store: delete treatment products: %w", err)
		}
	}
	return nil
}

// usableProduct returns product id if owner may use it: a built-in one or
// one of owner, else ErrUnknownProduct.
func usableProduct(ctx context.Context, q querier, owner, id string) (TreatmentProduct, error) {
	if p, ok := BuiltinTreatmentProduct(id); ok {
		return p, nil
	}
	p, err := scanProduct(q.QueryRowContext(ctx, `SELECT `+productColumns+` FROM treatment_products p WHERE p.id = ? AND p.owner_sub = ?`,
		id, owner))
	if errors.Is(err, sql.ErrNoRows) {
		return TreatmentProduct{}, ErrUnknownProduct
	}
	if err != nil {
		return TreatmentProduct{}, fmt.Errorf("store: treatment product: %w", err)
	}
	return p, nil
}

// hiveOwner returns the owner of the apiary of hive.
func hiveOwner(ctx context.Context, q querier, hive string) (string, error) {
	var owner string
	err := q.QueryRowContext(ctx, `SELECT a.owner_sub FROM hives h JOIN apiaries a ON a.id = h.apiary_id WHERE h.id = ?`, hive).Scan(&owner)
	if err != nil {
		return "", fmt.Errorf("store: owner of hive: %w", err)
	}
	return owner, nil
}

// resolveTreatment copies name and withdrawal period of the product of
// the TREATMENT a onto it (assertTreatmentProductUsable of Stockkarte,
// stricter): the product must be built in or one of the keeper of the
// hive, else ErrUnknownProduct. A helper thus brings no product of its own
// into the hive record of someone else.
func resolveTreatment(ctx context.Context, q querier, a *Action) error {
	if a.Type != ActionTreatment || a.Treatment == nil {
		return nil
	}
	t := *a.Treatment
	a.Treatment = &t
	t.WithdrawalPeriodDays = nil
	if t.ProductID == nil {
		return nil
	}
	owner, err := hiveOwner(ctx, q, a.HiveID)
	if err != nil {
		return err
	}
	p, err := usableProduct(ctx, q, owner, *t.ProductID)
	if err != nil {
		return err
	}
	t.Product, t.WithdrawalPeriodDays = p.Name, p.WithdrawalPeriodDays
	return nil
}
