package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Categories, units and movement types of stock (inventory.schema.ts of
// Stockkarte). The module keeps veterinary medicines, working material and
// finished honey; HONEY items come from fillings only.
const (
	CategoryTreatment = "TREATMENT"
	CategoryFeed      = "FEED"
	CategoryHoney     = "HONEY"

	MovementPurchase    = "PURCHASE"
	MovementConsumption = "CONSUMPTION"
	MovementAdjustment  = "ADJUSTMENT"
	MovementProduction  = "PRODUCTION"
)

// StockCategories are the categories a person can create items in.
var StockCategories = []string{CategoryFeed, CategoryTreatment, "SUPPLIES", "PACKAGING", "OTHER"}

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
	// ErrStockItemLinked means an item that is part of a jar type or was
	// filled would be deleted.
	ErrStockItemLinked = errors.New("store: the stock item is part of a container or was filled")
)

// StockError is an item or movement that breaks a rule of its category:
// Msg goes to the caller (400). It never names a value.
type StockError struct{ Msg string }

func (e *StockError) Error() string { return "store: " + e.Msg }

// The refusals of the categories.
var (
	errHoneyItem         = &StockError{Msg: "HONEY items come from fillings only"}
	errHoneyCategory     = &StockError{Msg: "The category cannot change from or to HONEY"}
	errHoneyPurchase     = &StockError{Msg: "Jars of honey come from fillings; book an ADJUSTMENT or CONSUMPTION instead"}
	errHoneyLot          = &StockError{Msg: "A movement of jars of honey needs the lot number of a lot of the item in stock"}
	errUnknownCategory   = &StockError{Msg: "category must be one of FEED, TREATMENT, SUPPLIES, PACKAGING, OTHER"}
	errTreatmentFields   = &StockError{Msg: "treatmentProductId, catalogId and withdrawalPeriodDays need the category TREATMENT"}
	errFeedTypeCategory  = &StockError{Msg: "feedTypeId needs the category FEED"}
	errTreatmentCategory = &StockError{Msg: "The category cannot change from or to TREATMENT"}
	errTreatmentUse      = &StockError{Msg: "Consumption of a veterinary medicine comes from treatments only"}
	errTreatmentPurchase = &StockError{Msg: "A treatment purchase needs a supplier and a lot number"}
	errMovementQuantity  = &StockError{Msg: "A purchase or consumption needs a positive quantity, an adjustment a non-zero one"}
	errMovementType      = &StockError{Msg: "type must be one of PURCHASE, CONSUMPTION, ADJUSTMENT"}
)

// checkCategory refuses category unless a person can keep items in it.
func checkCategory(category string) error {
	switch {
	case category == CategoryHoney:
		return errHoneyItem
	case !slices.Contains(StockCategories, category):
		return errUnknownCategory
	}
	return nil
}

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
	CatalogID *string
	// FeedTypeID is the feed type (built in or of the person) whose
	// feedings consume a FEED item; an archived item has none.
	FeedTypeID *string
	// HoneyType and JarTypeID are those finished goods were filled as;
	// set by fillings only.
	HoneyType   *string
	JarTypeID   *string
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
	// ActionID is the treatment or feeding a CONSUMPTION comes from, nil
	// for one booked by hand; HiveID and HiveName are those of its hive
	// (read only).
	ActionID *string
	HiveID   *string
	HiveName *string
	// FillingID is the filling that booked the movement; CreatedBySub
	// who booked it, set for fillings only (read only).
	FillingID    *string
	CreatedBySub *string
	// SaleID is the sale (or reversal) that booked a SALE (read only).
	SaleID    *string
	CreatedAt time.Time
	// Attachments is the number of its receipts (read only).
	Attachments int
}

// StockLot is a lot of an item with stock left.
type StockLot struct {
	LotNumber  string
	ExpiryDate *time.Time
	Quantity   float64
}

// lotEpsilon: a lot with less left is used up (noise of conversions).
const lotEpsilon = 1e-6

const itemColumns = `i.id, i.name, i.category, i.unit, i.treatment_product_id, i.catalog_id, i.feed_type_id, i.honey_type, i.jar_type_id,
	i.min_quantity, i.notes, i.archived,
	tp.withdrawal_period_days, i.created_at,
	(SELECT COALESCE(sum(m.quantity), 0) FROM stock_movements m WHERE m.item_id = i.id),
	(SELECT max(m.date) FROM stock_movements m WHERE m.item_id = i.id)`

// itemsFrom joins an item with its own product; built-in products get
// their withdrawal period in Go.
const itemsFrom = ` FROM stock_items i LEFT JOIN treatment_products tp ON tp.id = i.treatment_product_id `

func scanItem(row scanner) (StockItem, error) {
	var it StockItem
	var product, catalog, feed, honeyType, jarType, notes, last sql.NullString
	var minQ sql.NullFloat64
	var days sql.NullInt64
	var created string
	if err := row.Scan(&it.ID, &it.Name, &it.Category, &it.Unit, &product, &catalog, &feed, &honeyType, &jarType, &minQ, &notes, &it.Archived,
		&days, &created, &it.Quantity, &last); err != nil {
		return StockItem{}, err
	}
	it.TreatmentProductID, it.CatalogID, it.MinQuantity, it.Notes = optString(product), optString(catalog), optFloat(minQ), optString(notes)
	it.WithdrawalPeriodDays, it.FeedTypeID = optInt(days), optString(feed)
	it.HoneyType, it.JarTypeID = optString(honeyType), optString(jarType)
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
// ones only with includeArchived, only those of category unless it is "".
func (s *Store) StockItems(ctx context.Context, actor Actor, includeArchived bool, category string) ([]StockItem, error) {
	return queryItems(ctx, s.db, `SELECT `+itemColumns+itemsFrom+`WHERE i.owner_sub = ? AND (? OR i.archived = 0) AND (? = '' OR i.category = ?)
		ORDER BY i.category, i.name, i.id`, actor.Sub, includeArchived, category, category)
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
// with the name, product or feed type of it.
func itemFree(ctx context.Context, tx *sql.Tx, owner, except string, it StockItem) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM stock_items WHERE owner_sub = ? AND id <> ?
		AND (name = ? OR treatment_product_id = ? OR feed_type_id = ?)`,
		owner, except, it.Name, it.TreatmentProductID, it.FeedTypeID).Scan(&one)
	switch {
	case err == nil:
		return ErrStockItemTaken
	case errors.Is(err, sql.ErrNoRows):
		return nil
	default:
		return fmt.Errorf("store: stock item: %w", err)
	}
}

// checkNewItem refuses fields that do not belong to the category of in
// (a *StockError): product, catalog medicine and withdrawal period are for
// TREATMENT only, a feed type for FEED only.
func checkNewItem(in NewStockItem) error {
	it := in.StockItem
	if err := checkCategory(it.Category); err != nil {
		return err
	}
	switch {
	case it.Category != CategoryTreatment && (it.TreatmentProductID != nil || it.CatalogID != nil || in.WithdrawalSet):
		return errTreatmentFields
	case it.Category != CategoryFeed && it.FeedTypeID != nil:
		return errFeedTypeCategory
	}
	return nil
}

// usableFeedType returns ErrUnknownFeedType unless id is a built-in feed
// type or one of owner that is not archived.
func usableFeedType(ctx context.Context, q querier, owner, id string) error {
	if _, ok := BuiltinFeedType(id); ok {
		return nil
	}
	if !IsUUID(id) {
		return ErrUnknownFeedType
	}
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM user_feed_types WHERE id = ? AND owner_sub = ? AND archived = 0`, id, owner).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrUnknownFeedType
	case err != nil:
		return fmt.Errorf("store: feed type: %w", err)
	}
	return nil
}

// CreateStockItem stores an item of actor (createItem of Stockkarte) in
// one of StockCategories (else a *StockError, see checkNewItem). With a
// CatalogID the item takes the unit of the medicine and the product of
// actor named after it, created on first use with form, method and unit
// of the catalog (resolveCatalogProduct); with WithdrawalSet the product
// gets WithdrawalPeriodDays. Else TreatmentProductID must be built in or
// of actor (ErrUnknownProduct). A FeedTypeID must be built in or a feed
// type of actor that is not archived (ErrUnknownFeedType).
// ErrStockItemTaken for a second item of a name, product or feed type.
func (s *Store) CreateStockItem(ctx context.Context, actor Actor, in NewStockItem) (StockItem, error) {
	if err := checkNewItem(in); err != nil {
		return StockItem{}, err
	}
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
		if it.FeedTypeID != nil {
			if err := usableFeedType(ctx, tx, actor.Sub, *it.FeedTypeID); err != nil {
				return err
			}
		}
		if err := itemFree(ctx, tx, actor.Sub, it.ID, it); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO stock_items (id, owner_sub, name, category, unit, treatment_product_id, catalog_id,
			feed_type_id, min_quantity, notes, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			it.ID, actor.Sub, it.Name, it.Category, it.Unit, it.TreatmentProductID, it.CatalogID, it.FeedTypeID, it.MinQuantity, it.Notes,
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
	FeedTypeID           *string
	FeedTypeSet          bool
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
// (else ErrNotCatalog). The category changes among the categories of
// working material only (else a *StockError): the medicine record goes by
// TREATMENT. A product is for TREATMENT, a feed type for FEED only; an
// item that leaves FEED loses its feed type. Archiving unlinks product and
// feed type; restoring a catalog item links the product of actor named
// after its medicine again, its withdrawal period unchanged, and a feed
// type sent along links that. ErrStockItemTaken for a name, product or
// feed type of another item.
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
		if c.Category != nil && *c.Category != it.Category {
			switch {
			case it.Category == CategoryHoney:
				return errHoneyCategory
			case *c.Category == CategoryHoney:
				return errHoneyItem
			}
			if err := checkCategory(*c.Category); err != nil {
				return err
			}
			if (*c.Category == CategoryTreatment) != (it.Category == CategoryTreatment) {
				return errTreatmentCategory
			}
			it.Category = *c.Category
		}
		if c.TreatmentProductSet && c.TreatmentProductID != nil && it.Category != CategoryTreatment {
			return errTreatmentFields
		}
		if c.FeedTypeSet && c.FeedTypeID != nil && it.Category != CategoryFeed {
			return errFeedTypeCategory
		}
		if c.FeedTypeSet {
			if c.FeedTypeID != nil && !equalPtr(c.FeedTypeID, it.FeedTypeID) {
				if err := usableFeedType(ctx, tx, actor.Sub, *c.FeedTypeID); err != nil {
					return err
				}
			}
			it.FeedTypeID = c.FeedTypeID
		}
		if it.Category != CategoryFeed {
			it.FeedTypeID = nil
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
		if it.Archived {
			// Also when a feed type comes with an item that stays archived.
			it.FeedTypeID = nil
		}
		if err := itemFree(ctx, tx, actor.Sub, id, it); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE stock_items SET name = ?, category = ?, treatment_product_id = ?, feed_type_id = ?, min_quantity = ?,
			notes = ?, archived = ?, updated_at = ? WHERE id = ?`,
			it.Name, it.Category, it.TreatmentProductID, it.FeedTypeID, it.MinQuantity, it.Notes, it.Archived, FormatTime(s.now()), id)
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
// movements, ErrStockItemLinked while it is part of a jar type or a
// filling names it.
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
		var linked bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM jar_type_parts WHERE item_id = ?)
			OR EXISTS (SELECT 1 FROM honey_fillings WHERE product_item_id = ?)`, id, id).Scan(&linked); err != nil {
			return fmt.Errorf("store: delete stock item: %w", err)
		}
		if linked {
			return ErrStockItemLinked
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM stock_items WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete stock item: %w", err)
		}
		return nil
	})
}

const movementColumns = `m.id, m.item_id, m.type, m.quantity, m.date, m.supplier, m.lot_number, m.expiry_date, m.total_price, m.note,
	m.action_id, h.id, h.name, m.filling_id, m.created_by_sub, (SELECT sl.sale_id FROM sale_lines sl WHERE sl.id = m.sale_line_id), m.created_at,
	(SELECT count(*) FROM attachments x WHERE x.target_kind = 'movement' AND x.target_id = m.id)`

// movementsFrom joins a movement with the hive of its treatment.
const movementsFrom = ` FROM stock_movements m LEFT JOIN actions ac ON ac.id = m.action_id LEFT JOIN hives h ON h.id = ac.hive_id `

func scanMovement(row scanner) (StockMovement, error) {
	var m StockMovement
	var supplier, lot, expiry, note, action, hive, hiveName, filling, by, sale sql.NullString
	var price sql.NullFloat64
	var date, created string
	if err := row.Scan(&m.ID, &m.ItemID, &m.Type, &m.Quantity, &date, &supplier, &lot, &expiry, &price, &note, &action, &hive, &hiveName,
		&filling, &by, &sale, &created, &m.Attachments); err != nil {
		return StockMovement{}, err
	}
	m.Supplier, m.LotNumber, m.Note, m.TotalPrice = optString(supplier), optString(lot), optString(note), optFloat(price)
	m.ActionID, m.HiveID, m.HiveName = optString(action), optString(hive), optString(hiveName)
	m.FillingID, m.CreatedBySub, m.SaleID = optString(filling), optString(by), optString(sale)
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

// checkMovement refuses m on an item of category (a *StockError): a
// PURCHASE or CONSUMPTION has a positive quantity, an ADJUSTMENT one that
// is not zero. A veterinary medicine is bought with supplier and lot (Art.
// 108(2) Regulation (EU) 2019/6) and consumed by treatments only. Jars of
// honey come from fillings, so by hand only with a lot number.
func checkMovement(category string, m StockMovement) error {
	switch m.Type {
	case MovementPurchase, MovementConsumption:
		if !(m.Quantity > 0) {
			return errMovementQuantity
		}
	case MovementAdjustment:
		if m.Quantity == 0 || math.IsNaN(m.Quantity) {
			return errMovementQuantity
		}
	default:
		return errMovementType
	}
	if category == CategoryHoney {
		switch {
		case m.Type == MovementPurchase:
			return errHoneyPurchase
		case m.LotNumber == nil:
			return errHoneyLot
		}
		return nil
	}
	if category != CategoryTreatment {
		return nil
	}
	switch {
	case m.Type == MovementConsumption:
		return errTreatmentUse
	case m.Type == MovementPurchase && (m.Supplier == nil || m.LotNumber == nil):
		return errTreatmentPurchase
	}
	return nil
}

// CreateStockMovement books m by hand on item id of actor: a PURCHASE, an
// ADJUSTMENT or, for working material and finished honey, a CONSUMPTION,
// whose positive quantity is stored negative (checkMovement, else a
// *StockError). On finished honey only an ADJUSTMENT or CONSUMPTION under
// the number of a lot of the item still in stock.
// ErrNotFound for an item of someone else, ErrStockItemArchived for an
// archived one.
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
		if err := checkMovement(it.Category, m); err != nil {
			return err
		}
		if it.Category == CategoryHoney {
			lots, err := openLots(ctx, tx, id)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(lots, func(l StockLot) bool { return l.LotNumber == *m.LotNumber }) {
				return errHoneyLot
			}
		}
		if m.Type == MovementConsumption {
			m.Quantity = -m.Quantity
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
	keeper, role, err := keeperFor(ctx, s.db, actor, apiaryID, RoleEditor)
	if err != nil {
		return "", nil, err
	}
	if keeper == "" {
		return "", nil, &ForbiddenError{Role: role}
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

// consumes tells whether actions of type book consumption.
func consumes(typ string) bool { return typ == ActionTreatment || typ == ActionFeeding }

// bookConsumption books the consumption of the new action a; only a
// treatment with a product and a feeding of a feed type have one.
func (s *Store) bookConsumption(ctx context.Context, tx *sql.Tx, a Action) error {
	switch {
	case a.Type == ActionTreatment && a.Treatment != nil && a.Treatment.ProductID != nil,
		a.Type == ActionFeeding && a.Feeding != nil && a.Feeding.FeedTypeID != nil:
		return s.syncConsumption(ctx, tx, a.ID)
	}
	return nil
}

// syncConsumption replaces the CONSUMPTION of action id
// (syncActionConsumption of Stockkarte), whoever treated or fed, on an
// item of the keeper of the hive that is not archived: a TREATMENT with a
// product books its quantity, with its lot, on the item that counts that
// product; a FEEDING of a feed type books its amount in grams on the FEED
// item of that feed type, bridged to millilitres by the density of the
// feeding. Without such an item, or a quantity in its unit, nothing is
// booked.
func (s *Store) syncConsumption(ctx context.Context, tx *sql.Tx, id string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM stock_movements WHERE action_id = ?`, id); err != nil {
		return fmt.Errorf("store: consumption: %w", err)
	}
	var feedType sql.NullString
	var amountG, density sql.NullFloat64
	var date, owner string
	err := tx.QueryRowContext(ctx, `SELECT ac.date, a.owner_sub, f.feed_type_id, f.amount_g, f.density
		FROM actions ac JOIN feeding_actions f ON f.action_id = ac.id JOIN hives h ON h.id = ac.hive_id
		JOIN apiaries a ON a.id = h.apiary_id WHERE ac.id = ? AND ac.type = 'FEEDING'`, id).
		Scan(&date, &owner, &feedType, &amountG, &density)
	switch {
	case err == nil && !feedType.Valid:
		return nil
	case err == nil:
		return s.bookFeedConsumption(ctx, tx, id, date, owner, feedType.String, optFloat(amountG), optFloat(density))
	case !errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("store: consumption: %w", err)
	}
	var unit string
	var product, lot sql.NullString
	var quantity sql.NullFloat64
	err = tx.QueryRowContext(ctx, `SELECT ac.date, a.owner_sub, t.product_id, t.quantity, t.unit, t.lot_number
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
	return s.insertConsumption(ctx, tx, item, -q, date, optString(lot), id)
}

// bookFeedConsumption books amountG of the feeding id on the FEED item of
// owner for feedType.
func (s *Store) bookFeedConsumption(ctx context.Context, tx *sql.Tx, id, date, owner, feedType string, amountG, density *float64) error {
	var item, itemUnit string
	err := tx.QueryRowContext(ctx, `SELECT id, unit FROM stock_items WHERE owner_sub = ? AND archived = 0 AND category = 'FEED'
		AND feed_type_id = ?`, owner, feedType).Scan(&item, &itemUnit)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: consumption: %w", err)
	}
	q, ok := toStockQuantity(amountG, "g", itemUnit, density)
	if !ok {
		return nil
	}
	return s.insertConsumption(ctx, tx, item, -q, date, nil, id)
}

// insertConsumption books quantity (negative) on item for action.
func (s *Store) insertConsumption(ctx context.Context, tx *sql.Tx, item string, quantity float64, date string, lot *string, action string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO stock_movements (id, item_id, type, quantity, date, lot_number, action_id, created_at)
		VALUES (?, ?, 'CONSUMPTION', ?, ?, ?, ?, ?)`, s.newID(), item, quantity, date, lot, action, FormatTime(s.now()))
	if err != nil {
		return fmt.Errorf("store: consumption: %w", err)
	}
	return nil
}
