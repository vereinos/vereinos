package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
)

// Rules of sales (sales.schema.ts of Stockkarte, bounds of the module).
const (
	// SaleRetainYears is how long a sale is kept after the end of its
	// calendar year for a keeper who does not sell commercially;
	// SaleRetainYearsCommercial while she does (R8, decision of the
	// maintainer 2026-11-19).
	SaleRetainYears           = 3
	SaleRetainYearsCommercial = 10
	// MaxSaleLines bounds the lines of a request, MaxSaleQuantity the
	// quantity of one, MaxPriceCents a gross price, MaxVatRateBp a tax
	// rate in basis points.
	MaxSaleLines    = 100
	MaxSaleQuantity = 10000
	MaxPriceCents   = 10_000_000
	MaxVatRateBp    = 2700
	// SaleBackdateDays is how many days before today a sale may be dated.
	SaleBackdateDays = 14
	// DefaultVatHoneyBp and DefaultVatOtherBp are the tax rates of an item
	// without its own (please check: § 12 UStG, R9).
	DefaultVatHoneyBp = 700
	DefaultVatOtherBp = 1900
	// maxReceiptSeq is the last number of a year (B<year>-99999).
	maxReceiptSeq = 99999
)

// The channels and payments of a sale (Stockkarte).
var (
	SaleChannels = []string{"FARM_GATE", "MARKET", "RESELLER", "ONLINE", "GIFT", "OWN_USE", "OTHER"}
	SalePayments = []string{"CASH", "CARD", "TRANSFER", "NONE"}
)

// SaleError is a sale that breaks a rule: Msg goes to the caller, 409
// with Conflict, else 400. It never names a value.
type SaleError struct {
	Msg      string
	Conflict bool
}

func (e *SaleError) Error() string { return "store: " + e.Msg }

var (
	errSaleLines       = &SaleError{Msg: fmt.Sprintf("lines must hold 1 to %d entries", MaxSaleLines)}
	errSaleChannel     = &SaleError{Msg: "channel must be one of FARM_GATE, MARKET, RESELLER, ONLINE, GIFT, OWN_USE, OTHER"}
	errSalePayment     = &SaleError{Msg: "payment must be one of CASH, CARD, TRANSFER, NONE"}
	errSaleNone        = &SaleError{Msg: "payment NONE goes with the channels GIFT and OWN_USE only, and they take it"}
	errSaleReseller    = &SaleError{Msg: "A sale to a RESELLER needs a customer"}
	errSaleFuture      = &SaleError{Msg: "date must not be in the future"}
	errSalePast        = &SaleError{Msg: fmt.Sprintf("date must be at most %d days ago", SaleBackdateDays)}
	errSaleQuantity    = &SaleError{Msg: fmt.Sprintf("quantity must be above 0 and at most %d", MaxSaleQuantity)}
	errSalePieces      = &SaleError{Msg: "quantity of an item counted in pcs must be whole"}
	errSaleItem        = &SaleError{Msg: "Only items of the categories HONEY and OTHER can be sold"}
	errSaleArchived    = &SaleError{Msg: "Item is archived"}
	errSaleNoPrice     = &SaleError{Msg: "The item has no price; send unitPriceCents"}
	errSalePrice       = &SaleError{Msg: fmt.Sprintf("unitPriceCents must be a whole number from 0 to %d", MaxPriceCents)}
	errSaleVat         = &SaleError{Msg: fmt.Sprintf("vatRateBp must be a whole number from 0 to %d", MaxVatRateBp)}
	errSaleLot         = &SaleError{Msg: "lotNumber is not a lot of the item"}
	errSaleNumbers     = &SaleError{Msg: "No receipt number is left for this year"}
	errSaleClientID    = &SaleError{Msg: "clientId was used for another sale", Conflict: true}
	errSaleReversed    = &SaleError{Msg: "The sale is reversed already", Conflict: true}
	errSaleIsReversal  = &SaleError{Msg: "A reversal cannot be reversed", Conflict: true}
	errSaleOverflow    = errors.New("store: sale totals overflow")
	errSalePriceTarget = &SaleError{Msg: "Prices are for items of the categories HONEY and OTHER only"}
)

// Buyer is the copy of name and address of the customer of a sale, kept
// with the sale (never e-mail, phone or notes).
type Buyer struct {
	Name       string  `json:"name"`
	Street     *string `json:"street"`
	PostalCode *string `json:"postalCode"`
	City       *string `json:"city"`
	Country    *string `json:"country"`
}

// SaleLine is a line of a sale: one item under one lot.
type SaleLine struct {
	ID             string
	Position       int
	ItemID         string
	Description    string
	Unit           string
	Quantity       float64
	UnitPriceCents int64
	VatRateBp      int
	LotNumber      *string
}

// GrossCents is quantity times unit price, rounded half away from zero.
func (l SaleLine) GrossCents() (int64, error) {
	g := math.Round(l.Quantity * float64(l.UnitPriceCents))
	if math.IsNaN(g) || math.Abs(g) > 1<<53 {
		return 0, errSaleOverflow
	}
	return int64(g), nil
}

// Sale is a sale or the reversal of one.
type Sale struct {
	ID          string
	ReceiptYear int
	ReceiptSeq  int
	Date        time.Time
	Channel     string
	Payment     string
	Buyer       *Buyer
	Note        *string
	// ReversesSaleID is the sale a reversal reverses, ReversesReceipt its
	// number (nil once that sale is gone); ReversedByID and
	// ReversedByReceipt are the reversal of a sale.
	ReversesSaleID    *string
	ReversesReceipt   *string
	ReversedByID      *string
	ReversedByReceipt *string
	// CustomerID is the customer linked to the sale, nil without one or
	// once the customer is deleted.
	CustomerID *string
	ClientID   *string
	// RetainUntil is the last day (YYYY-MM-DD) the sale is kept.
	RetainUntil string
	CreatedAt   time.Time
	Lines       []SaleLine
}

// ReceiptNumber formats the number of a receipt: B<year>-<NNNNN>.
func ReceiptNumber(year, seq int) string { return fmt.Sprintf("B%04d-%05d", year, seq) }

// ReceiptNumber is the number of the receipt of s.
func (s Sale) ReceiptNumber() string { return ReceiptNumber(s.ReceiptYear, s.ReceiptSeq) }

// VatTotal is the gross of the lines of one tax rate and the tax in it.
type VatTotal struct {
	RateBp     int
	GrossCents int64
	VatCents   int64
}

// Totals sums the gross of the lines of s and the tax in it per rate, by
// rate; an overflow of int64 is an error.
func (s Sale) Totals() (int64, []VatTotal, error) {
	var total int64
	byRate := map[int]int64{}
	var rates []int
	for _, l := range s.Lines {
		g, err := l.GrossCents()
		if err != nil {
			return 0, nil, err
		}
		if total, err = addChecked(total, g); err != nil {
			return 0, nil, err
		}
		if _, ok := byRate[l.VatRateBp]; !ok {
			rates = append(rates, l.VatRateBp)
		}
		if byRate[l.VatRateBp], err = addChecked(byRate[l.VatRateBp], g); err != nil {
			return 0, nil, err
		}
	}
	slices.Sort(rates)
	out := make([]VatTotal, 0, len(rates))
	for _, r := range rates {
		vat, err := VatIn(byRate[r], r)
		if err != nil {
			return 0, nil, err
		}
		out = append(out, VatTotal{RateBp: r, GrossCents: byRate[r], VatCents: vat})
	}
	return total, out, nil
}

// VatIn is the tax in gross at rateBp, rounded half away from zero.
func VatIn(gross int64, rateBp int) (int64, error) {
	if rateBp < 0 || rateBp > MaxVatRateBp {
		return 0, errSaleOverflow
	}
	neg := gross < 0
	if neg {
		if gross == math.MinInt64 {
			return 0, errSaleOverflow
		}
		gross = -gross
	}
	// gross * rate * 2 must fit: rate*2 < 2^13.
	if gross > math.MaxInt64/(2*MaxVatRateBp+1) {
		return 0, errSaleOverflow
	}
	den := int64(10000 + rateBp)
	vat := (gross*int64(rateBp)*2 + den) / (2 * den)
	if neg {
		vat = -vat
	}
	return vat, nil
}

func addChecked(a, b int64) (int64, error) {
	c := a + b
	if (c > a) != (b > 0) {
		return 0, errSaleOverflow
	}
	return c, nil
}

// SaleLineInput is a line of a sale to write; the caller checks the
// format of the fields.
type SaleLineInput struct {
	ItemID   string  `json:"itemId"`
	Quantity float64 `json:"quantity"`
	// UnitPriceCents is the gross price of one unit; nil takes the price
	// of the item.
	UnitPriceCents *int64 `json:"unitPriceCents"`
	// LotNumber books the line on that lot; nil spreads it over the lots
	// with stock, the one to expire first first.
	LotNumber *string `json:"lotNumber"`
}

// SaleInput is a sale to write.
type SaleInput struct {
	// Date is the date of the receipt; nil is now.
	Date       *time.Time      `json:"date"`
	Channel    string          `json:"channel"`
	Payment    string          `json:"payment"`
	CustomerID *string         `json:"customerId"`
	Note       *string         `json:"note"`
	ClientID   *string         `json:"clientId"`
	Lines      []SaleLineInput `json:"lines"`
}

// fingerprint tells a repeat of in from another request.
func (in SaleInput) fingerprint() string {
	b, _ := json.Marshal(in) // only strings, numbers and times
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// retainUntil is December 31st of year plus the years of the keeper.
func retainUntil(year int, commercial bool) string {
	n := SaleRetainYears
	if commercial {
		n = SaleRetainYearsCommercial
	}
	return fmt.Sprintf("%04d-12-31", year+n)
}

func commercialOf(ctx context.Context, q querier, sub string) (bool, error) {
	var c bool
	err := q.QueryRowContext(ctx, `SELECT commercial FROM sales_settings WHERE owner_sub = ?`, sub).Scan(&c)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: sales settings: %w", err)
	}
	return c, nil
}

// SalesSettings is whether actor sells commercially (false without a
// row).
func (s *Store) SalesSettings(ctx context.Context, actor Actor) (bool, error) {
	return commercialOf(ctx, s.db, actor.Sub)
}

// PutSalesSettings stores whether actor sells commercially. Sales already
// written keep their retain_until.
func (s *Store) PutSalesSettings(ctx context.Context, actor Actor, commercial bool) (bool, error) {
	_, err := s.db.ExecContext(ctx, `INSERT INTO sales_settings (owner_sub, commercial, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (owner_sub) DO UPDATE SET commercial = excluded.commercial, updated_at = excluded.updated_at`,
		actor.Sub, commercial, FormatTime(s.now()))
	if err != nil {
		return false, fmt.Errorf("store: put sales settings: %w", err)
	}
	return commercial, nil
}

// SaleProduct is an item that can be sold, with its open lots.
type SaleProduct struct {
	StockItem
	// PriceCents is the gross price of one unit, nil without one.
	PriceCents *int64
	// VatRateBp is the tax rate of the item, or the default of its
	// category when VatRateDefault.
	VatRateBp      int
	VatRateDefault bool
	Lots           []StockLot
}

func defaultVat(category string) int {
	if category == CategoryHoney {
		return DefaultVatHoneyBp
	}
	return DefaultVatOtherBp
}

func saleProduct(ctx context.Context, q querier, it StockItem) (SaleProduct, error) {
	p := SaleProduct{StockItem: it}
	var price, vat sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT sale_price_cents, vat_rate_bp FROM stock_items WHERE id = ?`, it.ID).Scan(&price, &vat); err != nil {
		return SaleProduct{}, fmt.Errorf("store: sale product: %w", err)
	}
	if price.Valid {
		p.PriceCents = &price.Int64
	}
	p.VatRateBp, p.VatRateDefault = int(vat.Int64), !vat.Valid
	if !vat.Valid {
		p.VatRateBp = defaultVat(it.Category)
	}
	lots, err := openLots(ctx, q, it.ID)
	if err != nil {
		return SaleProduct{}, err
	}
	p.Lots = lots
	return p, nil
}

func sellable(category string) bool { return category == CategoryHoney || category == "OTHER" }

// SaleProducts returns the items of actor that can be sold (HONEY and
// OTHER, not archived) with price, tax rate and open lots.
func (s *Store) SaleProducts(ctx context.Context, actor Actor) ([]SaleProduct, error) {
	items, err := queryItems(ctx, s.db, `SELECT `+itemColumns+itemsFrom+`WHERE i.owner_sub = ? AND i.archived = 0
		AND i.category IN ('HONEY', 'OTHER') ORDER BY i.category, i.name, i.id`, actor.Sub)
	if err != nil {
		return nil, err
	}
	out := make([]SaleProduct, 0, len(items))
	for _, it := range items {
		p, err := saleProduct(ctx, s.db, it)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// SetSalePrice sets price and tax rate of item id of actor (nil clears
// them; without a rate the default of the category counts). ErrNotFound
// for an item of someone else, a *SaleError for an item that cannot be
// sold or values out of bounds.
func (s *Store) SetSalePrice(ctx context.Context, actor Actor, id string, price *int64, vat *int) (SaleProduct, error) {
	if price != nil && (*price < 0 || *price > MaxPriceCents) {
		return SaleProduct{}, errSalePrice
	}
	if vat != nil && (*vat < 0 || *vat > MaxVatRateBp) {
		return SaleProduct{}, errSaleVat
	}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		it, err := ownItem(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if !sellable(it.Category) {
			return errSalePriceTarget
		}
		if _, err := tx.ExecContext(ctx, `UPDATE stock_items SET sale_price_cents = ?, vat_rate_bp = ?, updated_at = ? WHERE id = ?`,
			price, vat, FormatTime(s.now()), id); err != nil {
			return fmt.Errorf("store: set sale price: %w", err)
		}
		return nil
	})
	if err != nil {
		return SaleProduct{}, err
	}
	it, err := ownItem(ctx, s.db, actor, id)
	if err != nil {
		return SaleProduct{}, err
	}
	return saleProduct(ctx, s.db, it)
}

// checkSale checks the rules of in that need no database.
func (s *Store) checkSale(in SaleInput, date time.Time) error {
	switch {
	case len(in.Lines) < 1 || len(in.Lines) > MaxSaleLines:
		return errSaleLines
	case !slices.Contains(SaleChannels, in.Channel):
		return errSaleChannel
	case !slices.Contains(SalePayments, in.Payment):
		return errSalePayment
	case (in.Payment == "NONE") != (in.Channel == "GIFT" || in.Channel == "OWN_USE"):
		return errSaleNone
	case in.Channel == "RESELLER" && in.CustomerID == nil:
		return errSaleReseller
	}
	day, today := civilDay(date, s.loc), civilDay(s.now(), s.loc)
	switch {
	case day.After(today):
		return errSaleFuture
	case day.Before(today.AddDate(0, 0, -SaleBackdateDays)):
		return errSalePast
	}
	for _, l := range in.Lines {
		if !(l.Quantity > 0) || l.Quantity > MaxSaleQuantity {
			return errSaleQuantity
		}
		if l.UnitPriceCents != nil && (*l.UnitPriceCents < 0 || *l.UnitPriceCents > MaxPriceCents) {
			return errSalePrice
		}
	}
	return nil
}

// allocation is a part of a line of a request on one lot (nil: none).
type allocation struct {
	lot      *string
	quantity float64
}

// allocate spreads quantity of item over its lots (allocateLots of
// Stockkarte): with lot only that one, else the open lots, the one to
// expire first first, then stock without a lot. What is missing goes on
// the last part, or on one without a lot, with a warning.
func allocate(ctx context.Context, tx *sql.Tx, it StockItem, quantity float64, lot *string) ([]allocation, *StockWarning, error) {
	warn := func(available float64) *StockWarning {
		return &StockWarning{ItemID: it.ID, ItemName: it.Name, Unit: it.Unit, Needed: quantity, Available: max(available, 0)}
	}
	if lot != nil {
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM stock_movements WHERE item_id = ? AND lot_number = ? LIMIT 1`, it.ID, *lot).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, errSaleLot
		}
		if err != nil {
			return nil, nil, fmt.Errorf("store: sale lot: %w", err)
		}
		stock, err := lotStock(ctx, tx, it.ID, *lot)
		if err != nil {
			return nil, nil, err
		}
		var w *StockWarning
		if stock < quantity-lotEpsilon {
			w = warn(stock)
		}
		return []allocation{{lot, quantity}}, w, nil
	}
	lots, err := openLots(ctx, tx, it.ID)
	if err != nil {
		return nil, nil, err
	}
	var loose float64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(quantity), 0) FROM stock_movements WHERE item_id = ? AND lot_number IS NULL`,
		it.ID).Scan(&loose); err != nil {
		return nil, nil, fmt.Errorf("store: sale stock: %w", err)
	}
	var out []allocation
	left, available := quantity, max(loose, 0)
	for _, l := range lots {
		available += l.Quantity
		if left <= lotEpsilon {
			continue
		}
		take := min(left, l.Quantity)
		out = append(out, allocation{&l.LotNumber, take})
		left -= take
	}
	if left > lotEpsilon && loose > lotEpsilon {
		take := min(left, loose)
		out = append(out, allocation{nil, take})
		left -= take
	}
	if left <= lotEpsilon {
		return out, nil, nil
	}
	if len(out) == 0 {
		return []allocation{{nil, quantity}}, warn(available), nil
	}
	out[len(out)-1].quantity += left
	return out, warn(available), nil
}

// nextReceipt returns the next number of owner in year, without gaps.
func nextReceipt(ctx context.Context, tx *sql.Tx, owner string, year int) (int, error) {
	var seq int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(max(receipt_seq), 0) + 1 FROM sales WHERE owner_sub = ? AND receipt_year = ?`,
		owner, year).Scan(&seq); err != nil {
		return 0, fmt.Errorf("store: receipt number: %w", err)
	}
	if seq > maxReceiptSeq {
		return 0, errSaleNumbers
	}
	return seq, nil
}

func buyerJSON(b *Buyer) (*string, error) {
	if b == nil {
		return nil, nil
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return nil, fmt.Errorf("store: buyer: %w", err)
	}
	v := string(raw)
	return &v, nil
}

// CreateSale writes sale in of actor with its lines and SALE movements in
// one transaction (createSale of Stockkarte, immutable): the next receipt
// number of the year of the date in the club time zone, retain_until by
// the settings of actor, a line per item and lot (allocate), the price
// from the request or the item, the tax rate from the item. A customer
// leaves the copy of name and address. Stock short of a line is a warning,
// not a refusal (E13). A repeat of a clientId with the same content gives
// the sale written then and created false, even once its date is out of
// the bounds of a new sale; with other content a *SaleError with
// Conflict. ErrNotFound for an item or customer of
// someone else, a *SaleError for the other rules.
func (s *Store) CreateSale(ctx context.Context, actor Actor, in SaleInput) (Sale, []StockWarning, bool, error) {
	now := s.now()
	date := now
	if in.Date != nil {
		date = *in.Date
	}
	id := s.newID()
	warnings := []StockWarning{}
	created := true
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var hash *string
		if in.ClientID != nil {
			h := in.fingerprint()
			hash = &h
			var existing, existingHash string
			err := tx.QueryRowContext(ctx, `SELECT id, client_hash FROM sales WHERE owner_sub = ? AND client_id = ?`, actor.Sub, *in.ClientID).
				Scan(&existing, &existingHash)
			switch {
			case err == nil && existingHash == h:
				id, created = existing, false
				return nil
			case err == nil:
				return errSaleClientID
			case !errors.Is(err, sql.ErrNoRows):
				return fmt.Errorf("store: create sale: %w", err)
			}
		}
		// The rules hold for new sales only: a repeat sent late from the
		// offline queue still finds the sale written then.
		if err := s.checkSale(in, date); err != nil {
			return err
		}
		var buyer *Buyer
		if in.CustomerID != nil {
			c, err := ownCustomer(ctx, tx, actor, *in.CustomerID)
			if err != nil {
				return err
			}
			buyer = &Buyer{Name: c.Name, Street: c.Street, PostalCode: c.PostalCode, City: c.City, Country: c.Country}
		}
		commercial, err := commercialOf(ctx, tx, actor.Sub)
		if err != nil {
			return err
		}
		year := date.In(s.loc).Year()
		seq, err := nextReceipt(ctx, tx, actor.Sub, year)
		if err != nil {
			return err
		}
		b, err := buyerJSON(buyer)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO sales (id, owner_sub, receipt_year, receipt_seq, date, channel, payment, buyer, note,
			client_id, client_hash, retain_until, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, actor.Sub, year, seq, FormatTime(date), in.Channel, in.Payment, b, in.Note, in.ClientID, hash, retainUntil(year, commercial),
			FormatTime(now))
		if err != nil {
			return fmt.Errorf("store: create sale: %w", err)
		}
		position := 0
		for _, line := range in.Lines {
			it, err := ownItem(ctx, tx, actor, line.ItemID)
			if err != nil {
				return err
			}
			switch {
			case !sellable(it.Category):
				return errSaleItem
			case it.Archived:
				return errSaleArchived
			case it.Unit == "pcs" && line.Quantity != math.Trunc(line.Quantity):
				return errSalePieces
			}
			p, err := saleProduct(ctx, tx, it)
			if err != nil {
				return err
			}
			price := line.UnitPriceCents
			if price == nil {
				price = p.PriceCents
			}
			if price == nil {
				return errSaleNoPrice
			}
			parts, warning, err := allocate(ctx, tx, it, line.Quantity, line.LotNumber)
			if err != nil {
				return err
			}
			if warning != nil {
				warnings = append(warnings, *warning)
			}
			for _, part := range parts {
				position++
				lineID := s.newID()
				if _, err := tx.ExecContext(ctx, `INSERT INTO sale_lines (id, sale_id, position, item_id, description, unit, quantity,
					unit_price_cents, vat_rate_bp, lot_number) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					lineID, id, position, it.ID, it.Name, it.Unit, part.quantity, *price, p.VatRateBp, part.lot); err != nil {
					return fmt.Errorf("store: create sale line: %w", err)
				}
				if err := s.insertSaleMovement(ctx, tx, actor, it.ID, -part.quantity, date, part.lot, lineID); err != nil {
					return err
				}
			}
		}
		if in.CustomerID != nil {
			if _, err := tx.ExecContext(ctx, `INSERT INTO sale_customers (sale_id, customer_id) VALUES (?, ?)`, id, *in.CustomerID); err != nil {
				return fmt.Errorf("store: create sale: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE customers SET last_sale_at = max(COALESCE(last_sale_at, ''), ?) WHERE id = ?`,
				FormatTime(date), *in.CustomerID); err != nil {
				return fmt.Errorf("store: create sale: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return Sale{}, nil, false, err
	}
	sale, err := s.Sale(ctx, actor, id)
	if err != nil {
		return Sale{}, nil, false, err
	}
	return sale, warnings, created, nil
}

func (s *Store) insertSaleMovement(ctx context.Context, tx *sql.Tx, actor Actor, item string, quantity float64, date time.Time, lot *string,
	line string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO stock_movements (id, item_id, type, quantity, date, lot_number, sale_line_id, created_by_sub,
		created_at) VALUES (?, ?, 'SALE', ?, ?, ?, ?, ?, ?)`, s.newID(), item, quantity, FormatTime(date), lot, line, actor.Sub, FormatTime(s.now()))
	if err != nil {
		return fmt.Errorf("store: sale movement: %w", err)
	}
	return nil
}

// ReverseSale writes the reversal of sale id of actor as a new sale with
// its own number, dated now: the lines negated, the copy of the buyer and
// the link to the customer kept, the goods booked back per lot on items
// that still exist. Its retain_until follows the settings now but is at
// least that of the sale. A reversal or a sale reversed already gives a
// *SaleError with Conflict, a sale of someone else ErrNotFound.
func (s *Store) ReverseSale(ctx context.Context, actor Actor, id string) (Sale, error) {
	now := s.now()
	rid := s.newID()
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		orig, err := ownSale(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		switch {
		case orig.ReversesSaleID != nil:
			return errSaleIsReversal
		case orig.ReversedByID != nil:
			return errSaleReversed
		}
		commercial, err := commercialOf(ctx, tx, actor.Sub)
		if err != nil {
			return err
		}
		year := now.In(s.loc).Year()
		seq, err := nextReceipt(ctx, tx, actor.Sub, year)
		if err != nil {
			return err
		}
		retain := max(retainUntil(year, commercial), orig.RetainUntil)
		b, err := buyerJSON(orig.Buyer)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO sales (id, owner_sub, receipt_year, receipt_seq, date, channel, payment, buyer,
			reverses_sale_id, retain_until, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			rid, actor.Sub, year, seq, FormatTime(now), orig.Channel, orig.Payment, b, id, retain, FormatTime(now))
		if err != nil {
			return fmt.Errorf("store: reverse sale: %w", err)
		}
		for _, l := range orig.Lines {
			lineID := s.newID()
			if _, err := tx.ExecContext(ctx, `INSERT INTO sale_lines (id, sale_id, position, item_id, description, unit, quantity,
				unit_price_cents, vat_rate_bp, lot_number) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				lineID, rid, l.Position, l.ItemID, l.Description, l.Unit, -l.Quantity, l.UnitPriceCents, l.VatRateBp, l.LotNumber); err != nil {
				return fmt.Errorf("store: reverse sale: %w", err)
			}
			var one int
			err := tx.QueryRowContext(ctx, `SELECT 1 FROM stock_items WHERE id = ? AND owner_sub = ?`, l.ItemID, actor.Sub).Scan(&one)
			switch {
			case errors.Is(err, sql.ErrNoRows):
				continue
			case err != nil:
				return fmt.Errorf("store: reverse sale: %w", err)
			}
			if err := s.insertSaleMovement(ctx, tx, actor, l.ItemID, l.Quantity, now, l.LotNumber, lineID); err != nil {
				return err
			}
		}
		if orig.CustomerID != nil {
			if _, err := tx.ExecContext(ctx, `INSERT INTO sale_customers (sale_id, customer_id) VALUES (?, ?)`, rid, *orig.CustomerID); err != nil {
				return fmt.Errorf("store: reverse sale: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return Sale{}, err
	}
	return s.Sale(ctx, actor, rid)
}

const saleColumns = `s.id, s.receipt_year, s.receipt_seq, s.date, s.channel, s.payment, s.buyer, s.note, s.reverses_sale_id,
	o.receipt_year, o.receipt_seq, r.id, r.receipt_year, r.receipt_seq, sc.customer_id, s.client_id, s.retain_until, s.created_at`

const salesFrom = ` FROM sales s LEFT JOIN sales o ON o.id = s.reverses_sale_id LEFT JOIN sales r ON r.reverses_sale_id = s.id
	LEFT JOIN sale_customers sc ON sc.sale_id = s.id `

func scanSale(row scanner) (Sale, error) {
	var x Sale
	var buyer, note, reverses, reversedBy, customer, client sql.NullString
	var oYear, oSeq, rYear, rSeq sql.NullInt64
	var date, created string
	if err := row.Scan(&x.ID, &x.ReceiptYear, &x.ReceiptSeq, &date, &x.Channel, &x.Payment, &buyer, &note, &reverses, &oYear, &oSeq,
		&reversedBy, &rYear, &rSeq, &customer, &client, &x.RetainUntil, &created); err != nil {
		return Sale{}, err
	}
	x.Note, x.ReversesSaleID, x.ReversedByID, x.CustomerID, x.ClientID = optString(note), optString(reverses), optString(reversedBy),
		optString(customer), optString(client)
	if oYear.Valid {
		n := ReceiptNumber(int(oYear.Int64), int(oSeq.Int64))
		x.ReversesReceipt = &n
	}
	if rYear.Valid {
		n := ReceiptNumber(int(rYear.Int64), int(rSeq.Int64))
		x.ReversedByReceipt = &n
	}
	if buyer.Valid {
		x.Buyer = &Buyer{}
		if err := json.Unmarshal([]byte(buyer.String), x.Buyer); err != nil {
			return Sale{}, fmt.Errorf("store: stored buyer: %w", err)
		}
	}
	var err error
	if x.Date, err = parseTime(date); err != nil {
		return Sale{}, err
	}
	if x.CreatedAt, err = parseTime(created); err != nil {
		return Sale{}, err
	}
	return x, nil
}

// querySales returns the sales query selects, with their lines.
func querySales(ctx context.Context, q querier, query string, args ...any) ([]Sale, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: sales: %w", err)
	}
	list := []Sale{}
	byID := map[string]int{}
	var ids []string
	for rows.Next() {
		x, err := scanSale(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: sales: %w", err)
		}
		x.Lines = []SaleLine{}
		byID[x.ID] = len(list)
		ids = append(ids, x.ID)
		list = append(list, x)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("store: sales: %w", err)
	}
	if len(ids) == 0 {
		return list, nil
	}
	rows, err = q.QueryContext(ctx, `SELECT sale_id, id, position, item_id, description, unit, quantity, unit_price_cents, vat_rate_bp,
		lot_number FROM sale_lines WHERE sale_id IN (SELECT value FROM json_each(?)) ORDER BY sale_id, position`, idList(ids))
	if err != nil {
		return nil, fmt.Errorf("store: sale lines: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var saleID string
		var l SaleLine
		var lot sql.NullString
		if err := rows.Scan(&saleID, &l.ID, &l.Position, &l.ItemID, &l.Description, &l.Unit, &l.Quantity, &l.UnitPriceCents, &l.VatRateBp,
			&lot); err != nil {
			return nil, fmt.Errorf("store: sale lines: %w", err)
		}
		l.LotNumber = optString(lot)
		i := byID[saleID]
		list[i].Lines = append(list[i].Lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: sale lines: %w", err)
	}
	return list, nil
}

func ownSale(ctx context.Context, q querier, actor Actor, id string) (Sale, error) {
	list, err := querySales(ctx, q, `SELECT `+saleColumns+salesFrom+`WHERE s.id = ? AND s.owner_sub = ?`, id, actor.Sub)
	if err != nil {
		return Sale{}, err
	}
	if len(list) == 0 {
		return Sale{}, ErrNotFound
	}
	return list[0], nil
}

// Sale returns sale id of actor, or ErrNotFound.
func (s *Store) Sale(ctx context.Context, actor Actor, id string) (Sale, error) {
	return ownSale(ctx, s.db, actor, id)
}

// Sales returns the sales of actor dated from from to to (nil: open),
// newest first; with limit above 0 at most the newest limit of them and
// whether there were more.
func (s *Store) Sales(ctx context.Context, actor Actor, from, to *time.Time, limit int) ([]Sale, bool, error) {
	query := `SELECT ` + saleColumns + salesFrom + `WHERE s.owner_sub = :sub`
	args := []any{sql.Named("sub", actor.Sub)}
	if from != nil {
		query += ` AND s.date >= :from`
		args = append(args, sql.Named("from", FormatTime(*from)))
	}
	if to != nil {
		query += ` AND s.date <= :to`
		args = append(args, sql.Named("to", FormatTime(*to)))
	}
	query += ` ORDER BY s.date DESC, s.receipt_year DESC, s.receipt_seq DESC`
	if limit > 0 {
		query += ` LIMIT :limit`
		args = append(args, sql.Named("limit", limit+1))
	}
	list, err := querySales(ctx, s.db, query, args...)
	if err != nil {
		return nil, false, err
	}
	if limit > 0 && len(list) > limit {
		return list[:limit], true, nil
	}
	return list, false, nil
}

// SalesSum is the count of receipts, gross and tax of a group of sales;
// a reversal counts minus one with its negative amounts.
type SalesSum struct {
	Count      int
	GrossCents int64
	VatCents   int64
}

func (a *SalesSum) add(count int, gross, vat int64) error {
	var err error
	a.Count += count
	if a.GrossCents, err = addChecked(a.GrossCents, gross); err != nil {
		return err
	}
	a.VatCents, err = addChecked(a.VatCents, vat)
	return err
}

// SalesSummary is the sales of a year by month (1 to 12), channel and
// payment.
type SalesSummary struct {
	Year      int
	Months    [12]SalesSum
	Channels  map[string]SalesSum
	Payments  map[string]SalesSum
	Reversals int
}

// SalesSummary sums the sales of actor dated in year in the club time
// zone: per month, channel and payment the receipts, gross and tax, the
// reversals with negative amounts. An overflow is an error. It reads the
// year's sales and sums them in Go: enough for a hobby or small business;
// with thousands of receipts a year an SQL aggregation would be the step.
func (s *Store) SalesSummary(ctx context.Context, actor Actor, year int) (SalesSummary, error) {
	out := SalesSummary{Year: year, Channels: map[string]SalesSum{}, Payments: map[string]SalesSum{}}
	from := time.Date(year, 1, 1, 0, 0, 0, 0, s.loc)
	to := time.Date(year+1, 1, 1, 0, 0, 0, 0, s.loc)
	list, err := querySales(ctx, s.db, `SELECT `+saleColumns+salesFrom+`WHERE s.owner_sub = ? AND s.date >= ? AND s.date < ?
		ORDER BY s.date, s.receipt_year, s.receipt_seq`, actor.Sub, FormatTime(from), FormatTime(to))
	if err != nil {
		return SalesSummary{}, err
	}
	for _, x := range list {
		gross, rates, err := x.Totals()
		if err != nil {
			return SalesSummary{}, err
		}
		var vat int64
		for _, r := range rates {
			if vat, err = addChecked(vat, r.VatCents); err != nil {
				return SalesSummary{}, err
			}
		}
		count := 1
		if x.ReversesSaleID != nil {
			count = -1
			out.Reversals++
		}
		if err := out.Months[x.Date.In(s.loc).Month()-1].add(count, gross, vat); err != nil {
			return SalesSummary{}, err
		}
		for _, g := range []struct {
			m   map[string]SalesSum
			key string
		}{{out.Channels, x.Channel}, {out.Payments, x.Payment}} {
			sum := g.m[g.key]
			if err := sum.add(count, gross, vat); err != nil {
				return SalesSummary{}, err
			}
			g.m[g.key] = sum
		}
	}
	return out, nil
}

// SaleTraceLine is a line of a sale of a lot, for its trace.
type SaleTraceLine struct {
	SaleID   string
	Receipt  string
	Date     time.Time
	Channel  string
	ItemID   string
	Item     string
	Unit     string
	Quantity float64
	// Buyer is the copy of the customer, nil for an anonymous sale.
	Buyer             *Buyer
	ReversesReceipt   *string
	ReversedByReceipt *string
}

// SaleTrace returns the lines of the sales of actor under lot number lot,
// by date: those with a buyer, anonymous ones and reversals.
func (s *Store) SaleTrace(ctx context.Context, actor Actor, lot string) ([]SaleTraceLine, error) {
	sales, err := querySales(ctx, s.db, `SELECT `+saleColumns+salesFrom+`WHERE s.owner_sub = ?
		AND EXISTS (SELECT 1 FROM sale_lines l WHERE l.sale_id = s.id AND l.lot_number = ?) ORDER BY s.date, s.receipt_year, s.receipt_seq`,
		actor.Sub, lot)
	if err != nil {
		return nil, err
	}
	out := []SaleTraceLine{}
	for _, x := range sales {
		for _, l := range x.Lines {
			if l.LotNumber == nil || *l.LotNumber != lot {
				continue
			}
			out = append(out, SaleTraceLine{
				SaleID: x.ID, Receipt: x.ReceiptNumber(), Date: x.Date, Channel: x.Channel, ItemID: l.ItemID, Item: l.Description, Unit: l.Unit,
				Quantity: l.Quantity, Buyer: x.Buyer, ReversesReceipt: x.ReversesReceipt, ReversedByReceipt: x.ReversedByReceipt,
			})
		}
	}
	return out, nil
}

// PurgeSales deletes the sales past retain_until with their lines and the
// customers CustomerKeepYears after their last sale (or their creation),
// and returns how many of each. A clock ahead of the database never
// deletes a sale the database still retains.
func (s *Store) PurgeSales(ctx context.Context) (sales, customers int, err error) {
	now := s.now()
	today := civilDay(now, s.loc).Format(time.DateOnly)
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		const expired = `SELECT id FROM sales WHERE retain_until < :today AND retain_until < date('now')`
		if _, err := tx.ExecContext(ctx, `DELETE FROM sale_lines WHERE sale_id IN (`+expired+`)`, sql.Named("today", today)); err != nil {
			return fmt.Errorf("store: purge sales: %w", err)
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM sales WHERE id IN (`+expired+`)`, sql.Named("today", today))
		if err != nil {
			return fmt.Errorf("store: purge sales: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("store: purge sales: %w", err)
		}
		sales = int(n)
		res, err = tx.ExecContext(ctx, `DELETE FROM customers WHERE COALESCE(last_sale_at, created_at) < ?`,
			FormatTime(now.AddDate(-CustomerKeepYears, 0, 0)))
		if err != nil {
			return fmt.Errorf("store: purge customers: %w", err)
		}
		if n, err = res.RowsAffected(); err != nil {
			return fmt.Errorf("store: purge customers: %w", err)
		}
		customers = int(n)
		return nil
	})
	return sales, customers, err
}

// SalesSettingsExport is the setting of a keeper as the export shows it.
type SalesSettingsExport struct {
	Commercial bool
	UpdatedAt  time.Time
}

// salesExport returns setting, sales (oldest first) and customers of sub.
func (s *Store) salesExport(ctx context.Context, sub string) (*SalesSettingsExport, []Sale, []Customer, error) {
	var settings *SalesSettingsExport
	var commercial bool
	var updated string
	err := s.db.QueryRowContext(ctx, `SELECT commercial, updated_at FROM sales_settings WHERE owner_sub = ?`, sub).Scan(&commercial, &updated)
	switch {
	case err == nil:
		t, err := parseTime(updated)
		if err != nil {
			return nil, nil, nil, err
		}
		settings = &SalesSettingsExport{Commercial: commercial, UpdatedAt: t}
	case !errors.Is(err, sql.ErrNoRows):
		return nil, nil, nil, fmt.Errorf("store: export sales settings: %w", err)
	}
	sales, err := querySales(ctx, s.db, `SELECT `+saleColumns+salesFrom+`WHERE s.owner_sub = ? ORDER BY s.date, s.receipt_year, s.receipt_seq`, sub)
	if err != nil {
		return nil, nil, nil, err
	}
	customers, err := queryCustomers(ctx, s.db, `SELECT `+customerColumns+` FROM customers WHERE owner_sub = ? ORDER BY created_at, id`, sub)
	if err != nil {
		return nil, nil, nil, err
	}
	return settings, sales, customers, nil
}
