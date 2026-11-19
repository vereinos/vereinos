package api

import (
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/session"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// Limits of stock (inventory.schema.ts of Stockkarte; the bound of
// quantities is the module's).
const (
	maxItemNameLen   = 100
	maxItemNotesLen  = 1000
	maxSupplierLen   = 200
	maxStockQuantity = 1e9
)

// stockItemJSON is stockItemResponseSchema of Stockkarte. Sale fields come
// with a later stage and are null.
type stockItemJSON struct {
	ID                   string   `json:"id"`
	Name                 string   `json:"name"`
	Category             string   `json:"category"`
	Unit                 string   `json:"unit"`
	FeedTypeID           *string  `json:"feedTypeId"`
	TreatmentProductID   *string  `json:"treatmentProductId"`
	CatalogID            *string  `json:"catalogId"`
	WithdrawalPeriodDays *int     `json:"withdrawalPeriodDays"`
	MinQuantity          *float64 `json:"minQuantity"`
	Notes                *string  `json:"notes"`
	Archived             bool     `json:"archived"`
	HoneyType            *string  `json:"honeyType"`
	JarTypeID            *string  `json:"jarTypeId"`
	SalePriceGross       *float64 `json:"salePriceGross"`
	VatRate              *float64 `json:"vatRate"`
	Quantity             float64  `json:"quantity"`
	LastMovementAt       *string  `json:"lastMovementAt"`
	CreatedAt            string   `json:"createdAt"`
}

func optTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := store.FormatTime(*t)
	return &s
}

func stockItemOut(it store.StockItem) stockItemJSON {
	return stockItemJSON{
		ID: it.ID, Name: it.Name, Category: it.Category, Unit: it.Unit, FeedTypeID: it.FeedTypeID, TreatmentProductID: it.TreatmentProductID,
		CatalogID:            it.CatalogID,
		WithdrawalPeriodDays: it.WithdrawalPeriodDays, MinQuantity: it.MinQuantity, Notes: it.Notes, Archived: it.Archived,
		HoneyType: it.HoneyType, JarTypeID: it.JarTypeID,
		Quantity: it.Quantity, LastMovementAt: optTime(it.LastMovementAt), CreatedAt: store.FormatTime(it.CreatedAt),
	}
}

// stockMovementJSON is stockMovementResponseSchema of Stockkarte; there
// are no sales yet.
type stockMovementJSON struct {
	ID         string   `json:"id"`
	ItemID     string   `json:"itemId"`
	Type       string   `json:"type"`
	Quantity   float64  `json:"quantity"`
	Date       string   `json:"date"`
	Supplier   *string  `json:"supplier"`
	LotNumber  *string  `json:"lotNumber"`
	ExpiryDate *string  `json:"expiryDate"`
	TotalPrice *float64 `json:"totalPrice"`
	Note       *string  `json:"note"`
	ActionID   *string  `json:"actionId"`
	FillingID  *string  `json:"fillingId"`
	SaleID     *string  `json:"saleId"`
	HiveID     *string  `json:"hiveId"`
	HiveName   *string  `json:"hiveName"`
	CreatedAt  string   `json:"createdAt"`
}

// movementListJSON is a movement in the history of an item, with the
// number of its receipts (3d).
type movementListJSON struct {
	stockMovementJSON
	Attachments int `json:"attachments"`
}

func stockMovementOut(m store.StockMovement) stockMovementJSON {
	return stockMovementJSON{
		ID: m.ID, ItemID: m.ItemID, Type: m.Type, Quantity: m.Quantity, Date: store.FormatTime(m.Date), Supplier: m.Supplier,
		LotNumber: m.LotNumber, ExpiryDate: optTime(m.ExpiryDate), TotalPrice: m.TotalPrice, Note: m.Note, ActionID: m.ActionID,
		FillingID: m.FillingID, HiveID: m.HiveID, HiveName: m.HiveName, CreatedAt: store.FormatTime(m.CreatedAt),
	}
}

// itemInput holds the fields of createStockItemSchema and
// updateStockItemSchema of Stockkarte.
type itemInput struct {
	Name                 opt[string]  `json:"name"`
	Category             opt[string]  `json:"category"`
	FeedTypeID           opt[string]  `json:"feedTypeId"`
	TreatmentProductID   opt[string]  `json:"treatmentProductId"`
	WithdrawalPeriodDays opt[float64] `json:"withdrawalPeriodDays"`
	MinQuantity          opt[float64] `json:"minQuantity"`
	Notes                opt[string]  `json:"notes"`
	SalePriceGross       opt[float64] `json:"salePriceGross"`
	VatRate              opt[float64] `json:"vatRate"`
}

// itemCreateInput is createStockItemSchema (POST).
type itemCreateInput struct {
	itemInput
	Unit      opt[string] `json:"unit"`
	CatalogID opt[string] `json:"catalogId"`
}

// itemUpdateInput is updateStockItemSchema (PATCH): unit and catalogId
// stay.
type itemUpdateInput struct {
	itemInput
	Archived opt[bool] `json:"archived"`
}

// check validates the common fields and returns name and category if
// given. Prices come later; which fields and categories fit an item the
// store decides (HONEY items come from fillings only).
func (in itemInput) check() (name, category *string, err error) {
	for _, f := range []struct {
		field string
		set   bool
	}{
		{"salePriceGross", in.SalePriceGross.Set && !in.SalePriceGross.Null},
		{"vatRate", in.VatRate.Set && !in.VatRate.Null},
	} {
		if f.set {
			return nil, nil, badRequest(f.field + " is not supported yet")
		}
	}
	if in.Name.Set {
		v, err := in.Name.value("name")
		if err != nil {
			return nil, nil, err
		}
		v = strings.TrimSpace(v)
		if n := utf8.RuneCountInString(v); n < 1 || n > maxItemNameLen {
			return nil, nil, badRequest("name must have 1 to 100 characters")
		}
		name = &v
	}
	if in.Category.Set {
		v, err := in.Category.value("category")
		if err != nil {
			return nil, nil, err
		}
		if err := checkCategory(v); err != nil {
			return nil, nil, err
		}
		category = &v
	}
	if in.MinQuantity.Set && !in.MinQuantity.Null {
		if q := in.MinQuantity.V; q < 0 || q > maxStockQuantity {
			return nil, nil, badRequest("minQuantity is out of range")
		}
	}
	if in.Notes.Set && !in.Notes.Null && utf8.RuneCountInString(in.Notes.V) > maxItemNotesLen {
		return nil, nil, badRequest("notes is too long")
	}
	return name, category, nil
}

// checkCategory refuses a category that is not one of stock; the error
// names those items can be created in.
func checkCategory(v string) error {
	if v != store.CategoryHoney && !slices.Contains(store.StockCategories, v) {
		return badRequest("category must be one of " + strings.Join(store.StockCategories, ", "))
	}
	return nil
}

// feedTypeID reads feedTypeId: nil for null, a built-in ID as it is, else
// the UUID of a feed type of one's own in lower case.
func (in itemInput) feedTypeID() (*string, error) {
	if in.FeedTypeID.Null {
		return nil, nil
	}
	id := in.FeedTypeID.V
	if _, ok := store.BuiltinFeedType(id); !ok {
		id = strings.ToLower(id)
		if !store.IsUUID(id) {
			return nil, store.ErrUnknownFeedType
		}
	}
	return &id, nil
}

// productID reads treatmentProductId: nil for null.
func (in itemInput) productID() (*string, error) {
	if in.TreatmentProductID.Null {
		return nil, nil
	}
	id := strings.ToLower(in.TreatmentProductID.V)
	if !store.IsUUID(id) {
		return nil, badRequest("treatmentProductId must be a UUID")
	}
	return &id, nil
}

func optValue[T any](o opt[T]) *T {
	if o.Null {
		return nil
	}
	v := o.V
	return &v
}

// listItems is GET /api/inventory/items, archived ones with
// ?includeArchived=true, only those of one category (HONEY too) with
// ?category=.
func (s *server) listItems(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	archived := false
	switch r.URL.Query().Get("includeArchived") {
	case "", "false":
	case "true":
		archived = true
	default:
		s.fail(w, r, badRequest("includeArchived must be true or false"))
		return
	}
	category := r.URL.Query().Get("category")
	if category != "" {
		if err := checkCategory(category); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	list, err := s.Store.StockItems(r.Context(), s.actor(r, sess), archived, category)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]stockItemJSON, 0, len(list))
	for _, it := range list {
		out = append(out, stockItemOut(it))
	}
	writeJSON(w, http.StatusOK, out)
}

// createItem is POST /api/inventory/items (createItem of Stockkarte).
func (s *server) createItem(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in itemCreateInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	switch {
	case !in.Name.Set:
		s.fail(w, r, badRequest("name is required"))
		return
	case !in.Category.Set:
		s.fail(w, r, badRequest("category is required"))
		return
	case !in.Unit.Set:
		s.fail(w, r, badRequest("unit is required"))
		return
	}
	name, category, err := in.check()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	unit, err := in.Unit.value("unit")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !slices.Contains(store.StockUnits, unit) {
		s.fail(w, r, badRequest("unit must be one of "+strings.Join(store.StockUnits, ", ")))
		return
	}
	item := store.NewStockItem{StockItem: store.StockItem{Name: *name, Category: *category, Unit: unit,
		MinQuantity: optValue(in.MinQuantity), Notes: optValue(in.Notes)}}
	if in.CatalogID.Set && !in.CatalogID.Null {
		if in.CatalogID.V == "" {
			s.fail(w, r, badRequest("catalogId must not be empty"))
			return
		}
		item.CatalogID = &in.CatalogID.V
	}
	if in.TreatmentProductID.Set && item.CatalogID == nil {
		if item.TreatmentProductID, err = in.productID(); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if in.FeedTypeID.Set {
		if item.FeedTypeID, err = in.feedTypeID(); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if in.WithdrawalPeriodDays.Set {
		if item.WithdrawalPeriodDays, err = withdrawalDays(in.WithdrawalPeriodDays); err != nil {
			s.fail(w, r, err)
			return
		}
		if item.CatalogID == nil && item.WithdrawalPeriodDays != nil {
			s.fail(w, r, store.ErrNotCatalog)
			return
		}
		item.WithdrawalSet = item.CatalogID != nil
	}
	it, err := s.Store.CreateStockItem(r.Context(), s.actor(r, sess), item)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, stockItemOut(it))
}

// updateItem is PATCH /api/inventory/items/{id} (updateItem of
// Stockkarte); archived:true unlinks product and feed type.
func (s *server) updateItem(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in itemUpdateInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	var c store.StockItemChange
	var err error
	if c.Name, c.Category, err = in.check(); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.TreatmentProductID.Set {
		c.TreatmentProductSet = true
		if c.TreatmentProductID, err = in.productID(); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if in.FeedTypeID.Set {
		c.FeedTypeSet = true
		if c.FeedTypeID, err = in.feedTypeID(); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if in.WithdrawalPeriodDays.Set {
		c.WithdrawalSet = true
		if c.WithdrawalPeriodDays, err = withdrawalDays(in.WithdrawalPeriodDays); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	c.MinQuantitySet, c.MinQuantity = in.MinQuantity.Set, optValue(in.MinQuantity)
	c.NotesSet, c.Notes = in.Notes.Set, optValue(in.Notes)
	if in.Archived.Set {
		archived, err := in.Archived.value("archived")
		if err != nil {
			s.fail(w, r, err)
			return
		}
		c.Archived = &archived
	}
	it, err := s.Store.UpdateStockItem(r.Context(), s.actor(r, sess), r.PathValue("id"), c)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, stockItemOut(it))
}

// deleteItem is DELETE /api/inventory/items/{id}: 204, or 409 once it has
// movements.
func (s *server) deleteItem(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeleteStockItem(r.Context(), s.actor(r, sess), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// listMovements is GET /api/inventory/items/{id}/movements, newest first.
func (s *server) listMovements(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	list, err := s.Store.StockMovements(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]movementListJSON, 0, len(list))
	for _, m := range list {
		out = append(out, movementListJSON{stockMovementOut(m), m.Attachments})
	}
	writeJSON(w, http.StatusOK, out)
}

// movementInput is createStockMovementSchema of Stockkarte.
type movementInput struct {
	Type       *string      `json:"type"`
	Quantity   *float64     `json:"quantity"`
	Date       *string      `json:"date"`
	Supplier   opt[string]  `json:"supplier"`
	LotNumber  opt[string]  `json:"lotNumber"`
	ExpiryDate opt[string]  `json:"expiryDate"`
	TotalPrice opt[float64] `json:"totalPrice"`
	Note       opt[string]  `json:"note"`
}

// trimmed returns the trimmed text of o, nil for null or empty, and an
// error if it is longer than limit.
func trimmed(field string, o opt[string], limit int) (*string, error) {
	if !o.Set || o.Null {
		return nil, nil
	}
	v := strings.TrimSpace(o.V)
	if utf8.RuneCountInString(v) > limit {
		return nil, badRequest(field + " is too long")
	}
	if v == "" {
		return nil, nil
	}
	return &v, nil
}

// movement validates the fields of in; what fits the category of the item
// the store decides (supplier and lot of a medicine, consumption by hand
// of working material only). A consumption comes with a positive quantity.
func (in movementInput) movement() (store.StockMovement, error) {
	var m store.StockMovement
	if in.Type == nil || !slices.Contains([]string{store.MovementPurchase, store.MovementConsumption, store.MovementAdjustment}, *in.Type) {
		return m, badRequest("type must be one of PURCHASE, CONSUMPTION, ADJUSTMENT")
	}
	m.Type = *in.Type
	if in.Quantity == nil {
		return m, badRequest("quantity is required")
	}
	m.Quantity = *in.Quantity
	if m.Quantity > maxStockQuantity || m.Quantity < -maxStockQuantity {
		return m, badRequest("quantity is out of range")
	}
	if in.Date == nil {
		return m, badRequest("date is required")
	}
	var err error
	if m.Date, err = parseDate(*in.Date); err != nil {
		return m, badRequest("date must be an ISO 8601 date-time")
	}
	if m.Supplier, err = trimmed("supplier", in.Supplier, maxSupplierLen); err != nil {
		return m, err
	}
	if m.LotNumber, err = trimmed("lotNumber", in.LotNumber, maxLotLen); err != nil {
		return m, err
	}
	if in.ExpiryDate.Set && !in.ExpiryDate.Null {
		t, err := parseDate(in.ExpiryDate.V)
		if err != nil {
			return m, badRequest("expiryDate must be an ISO 8601 date-time")
		}
		m.ExpiryDate = &t
	}
	if in.TotalPrice.Set && !in.TotalPrice.Null {
		if p := in.TotalPrice.V; p < 0 || p > maxStockQuantity {
			return m, badRequest("totalPrice is out of range")
		}
		m.TotalPrice = &in.TotalPrice.V
	}
	if in.Note.Set && !in.Note.Null {
		if utf8.RuneCountInString(in.Note.V) > maxItemNotesLen {
			return m, badRequest("note is too long")
		}
		m.Note = &in.Note.V
	}
	return m, nil
}

// createMovement is POST /api/inventory/items/{id}/movements: a purchase,
// a correction or the consumption of working material. Consumption of a
// medicine comes from treatments only.
func (s *server) createMovement(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in movementInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	m, err := in.movement()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if m, err = s.Store.CreateStockMovement(r.Context(), s.actor(r, sess), r.PathValue("id"), m); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, stockMovementOut(m))
}

// stockLotJSON is stockLotSchema of Stockkarte.
type stockLotJSON struct {
	LotNumber  string  `json:"lotNumber"`
	ExpiryDate *string `json:"expiryDate"`
	Quantity   float64 `json:"quantity"`
}

// listLots is GET /api/inventory/items/{id}/lots: the lots with stock
// left, the one to expire first first.
func (s *server) listLots(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	list, err := s.Store.StockLots(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]stockLotJSON, 0, len(list))
	for _, l := range list {
		out = append(out, stockLotJSON{LotNumber: l.LotNumber, ExpiryDate: optTime(l.ExpiryDate), Quantity: l.Quantity})
	}
	writeJSON(w, http.StatusOK, out)
}

// keeperLots is GET /api/apiaries/{id}/treatment-lots?productId=: the
// open lots of the keeper's item that a treatment with the product at the
// apiary books on, for the keeper and helpers with the role EDITOR. Only
// lot, expiry and what is left go out, with the unit of the item; no
// item, supplier, price or stock (new, not in Stockkarte).
func (s *server) keeperLots(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	product := r.URL.Query().Get("productId")
	if product == "" || len(product) > maxSubLen {
		s.fail(w, r, badRequest("productId is required"))
		return
	}
	unit, list, err := s.Store.KeeperTreatmentLots(r.Context(), s.actor(r, sess), r.PathValue("id"), product)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := struct {
		Unit *string        `json:"unit"`
		Lots []stockLotJSON `json:"lots"`
	}{Lots: make([]stockLotJSON, 0, len(list))}
	if unit != "" {
		out.Unit = &unit
	}
	for _, l := range list {
		out.Lots = append(out.Lots, stockLotJSON{LotNumber: l.LotNumber, ExpiryDate: optTime(l.ExpiryDate), Quantity: l.Quantity})
	}
	writeJSON(w, http.StatusOK, out)
}

// acquisitionJSON is medicineAcquisitionSchema of Stockkarte; held marks
// an entry kept after its source was deleted.
type acquisitionJSON struct {
	ID         string  `json:"id"`
	Date       string  `json:"date"`
	Type       string  `json:"type"`
	ItemName   string  `json:"itemName"`
	Quantity   float64 `json:"quantity"`
	Unit       string  `json:"unit"`
	Supplier   *string `json:"supplier"`
	LotNumber  *string `json:"lotNumber"`
	ExpiryDate *string `json:"expiryDate"`
	Note       *string `json:"note"`
	Held       bool    `json:"held,omitempty"`
}

// administrationJSON is medicineAdministrationSchema of Stockkarte, with
// held as for acquisitions and the duration of the treatment (Art.
// 108(2)(i) Regulation (EU) 2019/6).
type administrationJSON struct {
	ActionID             string   `json:"actionId"`
	Date                 string   `json:"date"`
	Product              string   `json:"product"`
	Quantity             *float64 `json:"quantity"`
	Unit                 string   `json:"unit"`
	LotNumber            *string  `json:"lotNumber"`
	ApiaryName           *string  `json:"apiaryName"`
	HiveID               string   `json:"hiveId"`
	HiveName             string   `json:"hiveName"`
	WithdrawalPeriodDays *int     `json:"withdrawalPeriodDays"`
	WithdrawalUntil      *string  `json:"withdrawalUntil"`
	Duration             *string  `json:"duration"`
	AdministeredBy       *string  `json:"administeredBy"`
	Held                 bool     `json:"held,omitempty"`
}

// medicineRecords is GET /api/inventory/medicine-records?from&to
// (medicineRecords of Stockkarte): the data of the medicine record of the
// period, both ends inclusive, by date. Quantities are as stored.
func (s *server) medicineRecords(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	q := r.URL.Query()
	var bounds [2]time.Time
	for i, name := range []string{"from", "to"} {
		v := q.Get(name)
		if v == "" {
			s.fail(w, r, badRequest(name+" is required"))
			return
		}
		t, err := parseDate(v)
		if err != nil {
			s.fail(w, r, badRequest(name+" must be an ISO 8601 date-time"))
			return
		}
		bounds[i] = t
	}
	if bounds[0].After(bounds[1]) {
		s.fail(w, r, badRequest("from must not be after to"))
		return
	}
	actor, au := s.reader(r, sess)
	rec, err := s.Store.MedicineRecords(r.Context(), actor, bounds[0], bounds[1])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := struct {
		Acquisitions    []acquisitionJSON    `json:"acquisitions"`
		Administrations []administrationJSON `json:"administrations"`
	}{make([]acquisitionJSON, 0, len(rec.Acquisitions)), make([]administrationJSON, 0, len(rec.Administrations))}
	for _, a := range rec.Acquisitions {
		out.Acquisitions = append(out.Acquisitions, acquisitionJSON{
			ID: a.ID, Date: store.FormatTime(a.Date), Type: a.Type, ItemName: a.ItemName, Quantity: a.Quantity, Unit: a.Unit,
			Supplier: a.Supplier, LotNumber: a.LotNumber, ExpiryDate: optTime(a.ExpiryDate), Note: a.Note, Held: a.Held,
		})
	}
	for _, d := range rec.Administrations {
		j := administrationJSON{
			ActionID: d.ActionID, Date: store.FormatTime(d.Date), Product: d.Product, Quantity: d.Quantity, Unit: d.Unit,
			LotNumber: d.LotNumber, ApiaryName: d.ApiaryName, HiveID: d.HiveID, HiveName: d.HiveName,
			WithdrawalPeriodDays: d.WithdrawalPeriodDays, Duration: d.Duration, AdministeredBy: au.name(sess.Sub, d.AdministeredBy), Held: d.Held,
		}
		if d.WithdrawalPeriodDays != nil {
			until := d.Date.Add(time.Duration(*d.WithdrawalPeriodDays) * 24 * time.Hour)
			j.WithdrawalUntil = optTime(&until)
		}
		out.Administrations = append(out.Administrations, j)
	}
	writeJSON(w, http.StatusOK, out)
}
