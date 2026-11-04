package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Categories, units and movement types of stock (inventory.schema.ts of
// Stockkarte). The module keeps veterinary medicines only so far.
const (
	CategoryTreatment = "TREATMENT"

	MovementPurchase    = "PURCHASE"
	MovementConsumption = "CONSUMPTION"
	MovementAdjustment  = "ADJUSTMENT"
)

// StockCategories are the categories a person can create items in.
var StockCategories = []string{"FEED", CategoryTreatment, "SUPPLIES", "PACKAGING", "OTHER"}

// StockUnits are the units stock is counted in.
var StockUnits = []string{"g", "ml", "pcs"}

var (
	// ErrStockItemTaken means the person has an item of that name or
	// product already.
	ErrStockItemTaken = errors.New("store: a stock item of this name or product exists")
	// ErrStockItemUsed means an item with movements would be deleted.
	ErrStockItemUsed = errors.New("store: the stock item has movements")
	// ErrStockItemArchived means a movement for an archived item.
	ErrStockItemArchived = errors.New("store: the stock item is archived")
	// ErrUnknownMedicine means a catalog ID that is not in the catalog.
	ErrUnknownMedicine = errors.New("store: unknown veterinary medicine")
)

// StockItem is an item of the stock of one person (StockItem of
// Stockkarte).
type StockItem struct {
	ID       string
	Name     string
	Category string
	Unit     string
	// TreatmentProductID is the product whose treatments consume the
	// item; an archived item has none.
	TreatmentProductID *string
	// CatalogID is the medicine of the catalog the item was created from.
	CatalogID   *string
	MinQuantity *float64
	Notes       *string
	Archived    bool
	// WithdrawalPeriodDays is that of the product (read only).
	WithdrawalPeriodDays *int
	// Quantity sums the movements, LastMovementAt is the date of the
	// latest (read only).
	Quantity       float64
	LastMovementAt *time.Time
	CreatedAt      time.Time
}

// NewStockItem is an item to create.
type NewStockItem struct {
	StockItem
	// WithdrawalSet: WithdrawalPeriodDays goes to the product of the
	// catalog medicine (also nil).
	WithdrawalSet bool
}

// StockMovement is a change of the stock of an item (StockMovement of
// Stockkarte).
type StockMovement struct {
	ID         string
	ItemID     string
	Type       string
	Quantity   float64
	Date       time.Time
	Supplier   *string
	LotNumber  *string
	ExpiryDate *time.Time
	TotalPrice *float64
	Note       *string
	// ActionID is the treatment a CONSUMPTION comes from; HiveID and
	// HiveName are those of its hive (read only).
	ActionID  *string
	HiveID    *string
	HiveName  *string
	CreatedAt time.Time
}

// StockLot is a lot of an item with stock left.
type StockLot struct {
	LotNumber  string
	ExpiryDate *time.Time
	Quantity   float64
}

// lotEpsilon: a lot with less left is used up (noise of conversions).
const lotEpsilon = 1e-6

const itemColumns = `i.id, i.name, i.category, i.unit, i.treatment_product_id, i.catalog_id, i.min_quantity, i.notes, i.archived,
	tp.withdrawal_period_days, i.created_at,
	(SELECT COALESCE(sum(m.quantity), 0) FROM stock_movements m WHERE m.item_id = i.id),
	(SELECT max(m.date) FROM stock_movements m WHERE m.item_id = i.id)`

// itemsFrom joins an item with its own product; built-in products get
// their withdrawal period in Go.
const itemsFrom = ` FROM stock_items i LEFT JOIN treatment_products tp ON tp.id = i.treatment_product_id `

func scanItem(row scanner) (StockItem, error) {
	var it StockItem
	var product, catalog, notes, last sql.NullString
	var minQ sql.NullFloat64
	var days sql.NullInt64
	var created string
	if err := row.Scan(&it.ID, &it.Name, &it.Category, &it.Unit, &product, &catalog, &minQ, &notes, &it.Archived, &days, &created,
		&it.Quantity, &last); err != nil {
		return StockItem{}, err
	}
	it.TreatmentProductID, it.CatalogID, it.MinQuantity, it.Notes = optString(product), optString(catalog), optFloat(minQ), optString(notes)
	it.WithdrawalPeriodDays = optInt(days)
	if it.TreatmentProductID != nil {
		if p, ok := BuiltinTreatmentProduct(*it.TreatmentProductID); ok {
			it.WithdrawalPeriodDays = p.WithdrawalPeriodDays
		}
	}
	var err error
	if it.CreatedAt, err = parseTime(created); err != nil {
		return StockItem{}, err
	}
	if it.LastMovementAt, err = optParseTime(last); err != nil {
		return StockItem{}, err
	}
	return it, nil
}

func queryItems(ctx context.Context, q querier, query string, args ...any) ([]StockItem, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: stock items: %w", err)
	}
	defer rows.Close()
	list := []StockItem{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, fmt.Errorf("store: stock items: %w", err)
		}
		list = append(list, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: stock items: %w", err)
	}
	return list, nil
}

// StockItems returns the items of actor by category and name, archived
// ones only with includeArchived.
func (s *Store) StockItems(ctx context.Context, actor Actor, includeArchived bool) ([]StockItem, error) {
	return queryItems(ctx, s.db, `SELECT `+itemColumns+itemsFrom+`WHERE i.owner_sub = ? AND (? OR i.archived = 0)
		ORDER BY i.category, i.name, i.id`, actor.Sub, includeArchived)
}

// ownItem returns item id of actor, or ErrNotFound.
func ownItem(ctx context.Context, q querier, actor Actor, id string) (StockItem, error) {
	it, err := scanItem(q.QueryRowContext(ctx, `SELECT `+itemColumns+itemsFrom+`WHERE i.id = ? AND i.owner_sub = ?`, id, actor.Sub))
	if errors.Is(err, sql.ErrNoRows) {
		return StockItem{}, ErrNotFound
	}
	if err != nil {
		return StockItem{}, fmt.Errorf("store: stock item: %w", err)
	}
	return it, nil
}

// itemFree returns ErrStockItemTaken if owner has another item than except
// with name or product.
func itemFree(ctx context.Context, tx *sql.Tx, owner, except, name string, product *string) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM stock_items WHERE owner_sub = ? AND id <> ? AND (name = ? OR treatment_product_id = ?)`,
		owner, except, name, product).Scan(&one)
	switch {
	case err == nil:
		return ErrStockItemTaken
	case errors.Is(err, sql.ErrNoRows):
		return nil
	default:
		return fmt.Errorf("store: stock item: %w", err)
	}
}

// CreateStockItem stores an item of actor (createItem of Stockkarte).
// With a CatalogID the item takes the unit of the medicine and the
// product of actor named after it, created on first use with form,
// method and unit of the catalog (resolveCatalogProduct); with
// WithdrawalSet the product gets WithdrawalPeriodDays. Else
// TreatmentProductID must be built in or of actor (ErrUnknownProduct).
// ErrStockItemTaken for a second item of a name or product.
func (s *Store) CreateStockItem(ctx context.Context, actor Actor, in NewStockItem) (StockItem, error) {
	it := in.StockItem
	it.ID, it.Archived = s.newID(), false
	now := s.now()
	var medicine VeterinaryMedicine
	if it.CatalogID != nil {
		var ok bool
		if medicine, ok = VeterinaryMedicineByID(*it.CatalogID); !ok || it.Category != CategoryTreatment {
			return StockItem{}, ErrUnknownMedicine
		}
		it.Unit = medicine.Unit
	}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if it.CatalogID != nil {
			id, err := s.catalogProduct(ctx, tx, actor, medicine, in.WithdrawalPeriodDays, in.WithdrawalSet)
			if err != nil {
				return err
			}
			it.TreatmentProductID = &id
		} else if it.TreatmentProductID != nil {
			if _, err := usableProduct(ctx, tx, actor.Sub, *it.TreatmentProductID); err != nil {
				return err
			}
		}
		if err := itemFree(ctx, tx, actor.Sub, it.ID, it.Name, it.TreatmentProductID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO stock_items (id, owner_sub, name, category, unit, treatment_product_id, catalog_id,
			min_quantity, notes, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			it.ID, actor.Sub, it.Name, it.Category, it.Unit, it.TreatmentProductID, it.CatalogID, it.MinQuantity, it.Notes,
			FormatTime(now), FormatTime(now))
		if err != nil {
			return fmt.Errorf("store: create stock item: %w", err)
		}
		return nil
	})
	if err != nil {
		return StockItem{}, err
	}
	return ownItem(ctx, s.db, actor, it.ID)
}

// catalogProduct returns the product of actor named after medicine,
// created on first use (resolveCatalogProduct of Stockkarte); with set
// its withdrawal period becomes days.
func (s *Store) catalogProduct(ctx context.Context, tx *sql.Tx, actor Actor, medicine VeterinaryMedicine, days *int, set bool) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM treatment_products WHERE owner_sub = ? AND name = ?`, actor.Sub, medicine.Name).Scan(&id)
	switch {
	case err == nil:
		if set {
			if _, err := tx.ExecContext(ctx, `UPDATE treatment_products SET withdrawal_period_days = ?, updated_at = ? WHERE id = ?`,
				days, FormatTime(s.now()), id); err != nil {
				return "", fmt.Errorf("store: catalog product: %w", err)
			}
		}
		return id, nil
	case !errors.Is(err, sql.ErrNoRows):
		return "", fmt.Errorf("store: catalog product: %w", err)
	}
	now := s.now().UTC().Truncate(time.Millisecond)
	p := TreatmentProduct{
		ID: s.newID(), OwnerSub: actor.Sub, Name: medicine.Name, PhysicalForm: medicine.PhysicalForm,
		ApplicationMethod: &medicine.ApplicationMethod, DefaultUnit: &medicine.Unit, WithdrawalPeriodDays: days,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := insertProduct(ctx, tx, p); err != nil {
		return "", err
	}
	return p.ID, nil
}

// StockItemChange is a change of an item (updateStockItemSchema of
// Stockkarte); nil fields stay, the Set ones change, also to nil.
type StockItemChange struct {
	Name, Category       *string
	TreatmentProductID   *string
	TreatmentProductSet  bool
	WithdrawalPeriodDays *int
	WithdrawalSet        bool
	MinQuantity          *float64
	MinQuantitySet       bool
	Notes                *string
	NotesSet             bool
	Archived             *bool
}

// UpdateStockItem changes item id of actor (updateItem of Stockkarte):
// ErrNotFound for an item of someone else. An item of the catalog keeps
// its product; a withdrawal period goes to that product and needs one
// (else ErrNotCatalog). Archiving unlinks the product; restoring a catalog
// item links the product of actor named after its medicine again, its
// withdrawal period unchanged. ErrStockItemTaken for a name or product of
// another item.
func (s *Store) UpdateStockItem(ctx context.Context, actor Actor, id string, c StockItemChange) (StockItem, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		it, err := ownItem(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if it.CatalogID != nil && (c.Category != nil && *c.Category != CategoryTreatment ||
			c.TreatmentProductSet && !equalPtr(c.TreatmentProductID, it.TreatmentProductID)) {
			return ErrCatalogProduct
		}
		if c.WithdrawalSet && (it.CatalogID == nil || it.TreatmentProductID == nil) {
			return ErrNotCatalog
		}
		if c.Name != nil {
			it.Name = *c.Name
		}
		if c.Category != nil {
			it.Category = *c.Category
		}
		if c.TreatmentProductSet {
			if c.TreatmentProductID != nil && !equalPtr(c.TreatmentProductID, it.TreatmentProductID) {
				if _, err := usableProduct(ctx, tx, actor.Sub, *c.TreatmentProductID); err != nil {
					return err
				}
			}
			it.TreatmentProductID = c.TreatmentProductID
		}
		if c.MinQuantitySet {
			it.MinQuantity = c.MinQuantity
		}
		if c.NotesSet {
			it.Notes = c.Notes
		}
		product := it.TreatmentProductID
		if c.Archived != nil {
			restored := it.Archived && !*c.Archived
			it.Archived = *c.Archived
			if it.Archived {
				it.TreatmentProductID = nil
			} else if restored && it.CatalogID != nil && it.TreatmentProductID == nil {
				// Without its product a restored catalog item would never
				// book consumption, and the client may not set one.
				if medicine, ok := VeterinaryMedicineByID(*it.CatalogID); ok {
					productID, err := s.catalogProduct(ctx, tx, actor, medicine, nil, false)
					if err != nil {
						return err
					}
					it.TreatmentProductID = &productID
				}
			}
		}
		if err := itemFree(ctx, tx, actor.Sub, id, it.Name, it.TreatmentProductID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE stock_items SET name = ?, category = ?, treatment_product_id = ?, min_quantity = ?, notes = ?,
			archived = ?, updated_at = ? WHERE id = ?`,
			it.Name, it.Category, it.TreatmentProductID, it.MinQuantity, it.Notes, it.Archived, FormatTime(s.now()), id)
		if err != nil {
			return fmt.Errorf("store: update stock item: %w", err)
		}
		if c.WithdrawalSet && product != nil {
			// The product of a catalog medicine is the person's own.
			if _, err := tx.ExecContext(ctx, `UPDATE treatment_products SET withdrawal_period_days = ?, updated_at = ?
				WHERE id = ? AND owner_sub = ?`, c.WithdrawalPeriodDays, FormatTime(s.now()), *product, actor.Sub); err != nil {
				return fmt.Errorf("store: update stock item: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return StockItem{}, err
	}
	return ownItem(ctx, s.db, actor, id)
}

var (
	// ErrCatalogProduct means the product of a catalog item would change.
	ErrCatalogProduct = errors.New("store: the product of a catalog medicine cannot change")
	// ErrNotCatalog means a withdrawal period for an item not of the
	// catalog.
	ErrNotCatalog = errors.New("store: a withdrawal period needs a catalog medicine")
)

func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// DeleteStockItem deletes item id of actor; ErrStockItemUsed once it has
// movements.
func (s *Store) DeleteStockItem(ctx context.Context, actor Actor, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := ownItem(ctx, tx, actor, id); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM stock_movements WHERE item_id = ?`, id).Scan(&n); err != nil {
			return fmt.Errorf("store: delete stock item: %w", err)
		}
		if n > 0 {
			return ErrStockItemUsed
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM stock_items WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete stock item: %w", err)
		}
		return nil
	})
}

const movementColumns = `m.id, m.item_id, m.type, m.quantity, m.date, m.supplier, m.lot_number, m.expiry_date, m.total_price, m.note,
	m.action_id, h.id, h.name, m.created_at`

// movementsFrom joins a movement with the hive of its treatment.
const movementsFrom = ` FROM stock_movements m LEFT JOIN actions ac ON ac.id = m.action_id LEFT JOIN hives h ON h.id = ac.hive_id `

func scanMovement(row scanner) (StockMovement, error) {
	var m StockMovement
	var supplier, lot, expiry, note, action, hive, hiveName sql.NullString
	var price sql.NullFloat64
	var date, created string
	if err := row.Scan(&m.ID, &m.ItemID, &m.Type, &m.Quantity, &date, &supplier, &lot, &expiry, &price, &note, &action, &hive, &hiveName,
		&created); err != nil {
		return StockMovement{}, err
	}
	m.Supplier, m.LotNumber, m.Note, m.TotalPrice = optString(supplier), optString(lot), optString(note), optFloat(price)
	m.ActionID, m.HiveID, m.HiveName = optString(action), optString(hive), optString(hiveName)
	var err error
	if m.Date, err = parseTime(date); err != nil {
		return StockMovement{}, err
	}
	if m.ExpiryDate, err = optParseTime(expiry); err != nil {
		return StockMovement{}, err
	}
	if m.CreatedAt, err = parseTime(created); err != nil {
		return StockMovement{}, err
	}
	return m, nil
}

func queryMovements(ctx context.Context, q querier, query string, args ...any) ([]StockMovement, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: stock movements: %w", err)
	}
	defer rows.Close()
	list := []StockMovement{}
	for rows.Next() {
		m, err := scanMovement(rows)
		if err != nil {
			return nil, fmt.Errorf("store: stock movements: %w", err)
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: stock movements: %w", err)
	}
	return list, nil
}

// StockMovements returns the movements of item id of actor, newest first
// (else ErrNotFound).
func (s *Store) StockMovements(ctx context.Context, actor Actor, id string) ([]StockMovement, error) {
	if _, err := ownItem(ctx, s.db, actor, id); err != nil {
		return nil, err
	}
	return queryMovements(ctx, s.db, `SELECT `+movementColumns+movementsFrom+`WHERE m.item_id = ?
		ORDER BY m.date DESC, m.created_at DESC, m.id`, id)
}

// CreateStockMovement books m (a PURCHASE or ADJUSTMENT the caller
// validated) on item id of actor: ErrNotFound for an item of someone
// else, ErrStockItemArchived for an archived one.
func (s *Store) CreateStockMovement(ctx context.Context, actor Actor, id string, m StockMovement) (StockMovement, error) {
	m.ID, m.ItemID, m.ActionID = s.newID(), id, nil
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		it, err := ownItem(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if it.Archived {
			return ErrStockItemArchived
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO stock_movements (id, item_id, type, quantity, date, supplier, lot_number, expiry_date,
			total_price, note, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			m.ID, id, m.Type, m.Quantity, FormatTime(m.Date), m.Supplier, m.LotNumber, optTime(m.ExpiryDate), m.TotalPrice, m.Note,
			FormatTime(s.now()))
		if err != nil {
			return fmt.Errorf("store: create stock movement: %w", err)
		}
		return nil
	})
	if err != nil {
		return StockMovement{}, err
	}
	list, err := queryMovements(ctx, s.db, `SELECT `+movementColumns+movementsFrom+`WHERE m.id = ?`, m.ID)
	if err != nil {
		return StockMovement{}, err
	}
	return list[0], nil
}

// StockLots returns the lots of item id of actor with stock left, the one
// to expire first first (listLots of Stockkarte).
func (s *Store) StockLots(ctx context.Context, actor Actor, id string) ([]StockLot, error) {
	if _, err := ownItem(ctx, s.db, actor, id); err != nil {
		return nil, err
	}
	return openLots(ctx, s.db, id)
}

// KeeperTreatmentLots returns the unit and the open lots (as StockLots)
// of the item of the keeper of apiary apiaryID that counts product
// productID: the item a treatment there books on (syncConsumption). A
// helper needs the role EDITOR (a *ForbiddenError below it, ErrNotFound
// without access); without such an item unit is "" and there are no lots.
func (s *Store) KeeperTreatmentLots(ctx context.Context, actor Actor, apiaryID, productID string) (unit string, lots []StockLot, err error) {
	keeper, err := keeperFor(ctx, s.db, actor, apiaryID, RoleEditor)
	if err != nil {
		return "", nil, err
	}
	if keeper == "" {
		return "", nil, &ForbiddenError{Role: RoleViewer}
	}
	item, unit, _, err := treatmentItem(ctx, s.db, keeper, productID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", []StockLot{}, nil
	}
	if err != nil {
		return "", nil, fmt.Errorf("store: keeper lots: %w", err)
	}
	if lots, err = openLots(ctx, s.db, item); err != nil {
		return "", nil, err
	}
	return unit, lots, nil
}

// treatmentItem returns ID, unit and density of the item of owner that is
// not archived and counts product, or sql.ErrNoRows.
func treatmentItem(ctx context.Context, q querier, owner, product string) (id, unit string, density *float64, err error) {
	var d sql.NullFloat64
	err = q.QueryRowContext(ctx, `SELECT i.id, i.unit, tp.density FROM stock_items i LEFT JOIN treatment_products tp ON tp.id = i.treatment_product_id
		WHERE i.owner_sub = ? AND i.archived = 0 AND i.treatment_product_id = ?`, owner, product).Scan(&id, &unit, &d)
	if err != nil {
		return "", "", nil, err
	}
	return id, unit, optFloat(d), nil
}

// openLots returns the lots of item id with stock left, the one to expire
// first first.
func openLots(ctx context.Context, q querier, id string) ([]StockLot, error) {
	rows, err := q.QueryContext(ctx, `SELECT lot_number, max(expiry_date), sum(quantity) FROM stock_movements
		WHERE item_id = ? AND lot_number IS NOT NULL GROUP BY lot_number HAVING sum(quantity) > ?
		ORDER BY max(expiry_date) IS NULL, max(expiry_date), lot_number`, id, lotEpsilon)
	if err != nil {
		return nil, fmt.Errorf("store: stock lots: %w", err)
	}
	defer rows.Close()
	list := []StockLot{}
	for rows.Next() {
		var l StockLot
		var expiry sql.NullString
		if err := rows.Scan(&l.LotNumber, &expiry, &l.Quantity); err != nil {
			return nil, fmt.Errorf("store: stock lots: %w", err)
		}
		if l.ExpiryDate, err = optParseTime(expiry); err != nil {
			return nil, err
		}
		list = append(list, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: stock lots: %w", err)
	}
	return list, nil
}

// stockUnits converts units of treatments to the unit of stock they count
// in, with the factor.
var stockUnits = map[string]struct {
	unit   string
	factor float64
}{"g": {"g", 1}, "kg": {"g", 1000}, "ml": {"ml", 1}, "l": {"ml", 1000}, "pcs": {"pcs", 1}}

// toStockQuantity is toStockQuantity of Stockkarte's consumption.ts: amount
// in unit as an amount in the unit of the item, mass and volume bridged by
// the density (g/ml). False when it cannot be expressed there.
func toStockQuantity(amount *float64, unit, itemUnit string, density *float64) (float64, bool) {
	src, ok := stockUnits[strings.ToLower(unit)]
	if !ok || amount == nil || !(*amount > 0) {
		return 0, false
	}
	base := *amount * src.factor
	switch {
	case src.unit == itemUnit:
		return base, true
	case density == nil || *density <= 0 || math.IsNaN(*density):
		return 0, false
	case src.unit == "g" && itemUnit == "ml":
		return base / *density, true
	case src.unit == "ml" && itemUnit == "g":
		return base * *density, true
	}
	return 0, false
}

// bookConsumption books the consumption of the new action a; only a
// treatment with a product has one.
func (s *Store) bookConsumption(ctx context.Context, tx *sql.Tx, a Action) error {
	if a.Type != ActionTreatment || a.Treatment == nil || a.Treatment.ProductID == nil {
		return nil
	}
	return s.syncConsumption(ctx, tx, a.ID)
}

// syncConsumption replaces the CONSUMPTION of action id
// (syncActionConsumption of Stockkarte): a TREATMENT with a product books
// its quantity, with its lot, on the item of the keeper of the hive that
// is not archived and counts that product, whoever treated. Without such
// an item, or a quantity in its unit, nothing is booked.
func (s *Store) syncConsumption(ctx context.Context, tx *sql.Tx, id string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM stock_movements WHERE action_id = ?`, id); err != nil {
		return fmt.Errorf("store: consumption: %w", err)
	}
	var date, owner, unit string
	var product, lot sql.NullString
	var quantity sql.NullFloat64
	err := tx.QueryRowContext(ctx, `SELECT ac.date, a.owner_sub, t.product_id, t.quantity, t.unit, t.lot_number
		FROM actions ac JOIN treatment_actions t ON t.action_id = ac.id JOIN hives h ON h.id = ac.hive_id
		JOIN apiaries a ON a.id = h.apiary_id WHERE ac.id = ? AND ac.type = 'TREATMENT'`, id).
		Scan(&date, &owner, &product, &quantity, &unit, &lot)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !product.Valid {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: consumption: %w", err)
	}
	item, itemUnit, d, err := treatmentItem(ctx, tx, owner, product.String)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: consumption: %w", err)
	}
	if p, ok := BuiltinTreatmentProduct(product.String); ok {
		d = p.Density
	}
	q, ok := toStockQuantity(optFloat(quantity), unit, itemUnit, d)
	if !ok {
		return nil
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO stock_movements (id, item_id, type, quantity, date, lot_number, action_id, created_at)
		VALUES (?, ?, 'CONSUMPTION', ?, ?, ?, ?, ?)`, s.newID(), item, -q, date, lot, id, FormatTime(s.now()))
	if err != nil {
		return fmt.Errorf("store: consumption: %w", err)
	}
	return nil
}
