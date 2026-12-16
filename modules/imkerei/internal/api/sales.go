package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
	"github.com/vereinos/vereinos/modules/imkerei/internal/ui"
)

// Limits of customers and sales.
const (
	maxCustomerNameLen   = 120
	maxCustomerStreetLen = 120
	maxCustomerPostalLen = 20
	maxCustomerCityLen   = 80
	maxCustomerLandLen   = 60
	maxCustomerEmailLen  = 254
	maxCustomerPhoneLen  = 40
	maxCustomerNotesLen  = 1000
	maxSaleNoteLen       = 500
)

// buyerJSON is the copy of name and address of the customer of a sale.
type buyerJSON struct {
	Name       string  `json:"name"`
	Street     *string `json:"street"`
	PostalCode *string `json:"postalCode"`
	City       *string `json:"city"`
	Country    *string `json:"country"`
}

func buyerOut(b *store.Buyer) *buyerJSON {
	if b == nil {
		return nil
	}
	return &buyerJSON{Name: b.Name, Street: b.Street, PostalCode: b.PostalCode, City: b.City, Country: b.Country}
}

type saleLineJSON struct {
	ID             string  `json:"id"`
	Position       int     `json:"position"`
	ItemID         string  `json:"itemId"`
	Description    string  `json:"description"`
	Unit           string  `json:"unit"`
	Quantity       float64 `json:"quantity"`
	UnitPriceCents int64   `json:"unitPriceCents"`
	VatRateBp      int     `json:"vatRateBp"`
	LotNumber      *string `json:"lotNumber"`
	GrossCents     int64   `json:"grossCents"`
}

type vatTotalJSON struct {
	RateBp     int   `json:"rateBp"`
	GrossCents int64 `json:"grossCents"`
	VatCents   int64 `json:"vatCents"`
}

// saleJSON is a sale or a reversal; the totals are computed from the
// lines.
type saleJSON struct {
	ID                      string         `json:"id"`
	ReceiptNumber           string         `json:"receiptNumber"`
	Date                    string         `json:"date"`
	Channel                 string         `json:"channel"`
	Payment                 string         `json:"payment"`
	Anonymous               bool           `json:"anonymous"`
	Buyer                   *buyerJSON     `json:"buyer"`
	CustomerID              *string        `json:"customerId"`
	Note                    *string        `json:"note"`
	ClientID                *string        `json:"clientId"`
	ReversesSaleID          *string        `json:"reversesSaleId"`
	ReversesReceiptNumber   *string        `json:"reversesReceiptNumber"`
	ReversedBySaleID        *string        `json:"reversedBySaleId"`
	ReversedByReceiptNumber *string        `json:"reversedByReceiptNumber"`
	RetainUntil             string         `json:"retainUntil"`
	TotalGrossCents         int64          `json:"totalGrossCents"`
	Vat                     []vatTotalJSON `json:"vat"`
	Lines                   []saleLineJSON `json:"lines"`
	CreatedAt               string         `json:"createdAt"`
}

func saleOut(x store.Sale) (saleJSON, error) {
	total, vat, err := x.Totals()
	if err != nil {
		return saleJSON{}, err
	}
	out := saleJSON{
		ID: x.ID, ReceiptNumber: x.ReceiptNumber(), Date: store.FormatTime(x.Date), Channel: x.Channel, Payment: x.Payment,
		Anonymous: x.Buyer == nil, Buyer: buyerOut(x.Buyer), CustomerID: x.CustomerID, Note: x.Note, ClientID: x.ClientID,
		ReversesSaleID: x.ReversesSaleID, ReversesReceiptNumber: x.ReversesReceipt, ReversedBySaleID: x.ReversedByID,
		ReversedByReceiptNumber: x.ReversedByReceipt, RetainUntil: x.RetainUntil, TotalGrossCents: total,
		Vat: make([]vatTotalJSON, 0, len(vat)), Lines: make([]saleLineJSON, 0, len(x.Lines)), CreatedAt: store.FormatTime(x.CreatedAt),
	}
	for _, v := range vat {
		out.Vat = append(out.Vat, vatTotalJSON{RateBp: v.RateBp, GrossCents: v.GrossCents, VatCents: v.VatCents})
	}
	for _, l := range x.Lines {
		g, err := l.GrossCents()
		if err != nil {
			return saleJSON{}, err
		}
		out.Lines = append(out.Lines, saleLineJSON{
			ID: l.ID, Position: l.Position, ItemID: l.ItemID, Description: l.Description, Unit: l.Unit, Quantity: l.Quantity,
			UnitPriceCents: l.UnitPriceCents, VatRateBp: l.VatRateBp, LotNumber: l.LotNumber, GrossCents: g,
		})
	}
	return out, nil
}

// saleProductJSON is an item that can be sold.
type saleProductJSON struct {
	ItemID         string         `json:"itemId"`
	Name           string         `json:"name"`
	Category       string         `json:"category"`
	Unit           string         `json:"unit"`
	Quantity       float64        `json:"quantity"`
	SalePriceCents *int64         `json:"salePriceCents"`
	VatRateBp      int            `json:"vatRateBp"`
	VatRateDefault bool           `json:"vatRateDefault"`
	Lots           []stockLotJSON `json:"lots"`
}

func saleProductOut(p store.SaleProduct) saleProductJSON {
	out := saleProductJSON{
		ItemID: p.ID, Name: p.Name, Category: p.Category, Unit: p.Unit, Quantity: p.Quantity, SalePriceCents: p.PriceCents,
		VatRateBp: p.VatRateBp, VatRateDefault: p.VatRateDefault, Lots: make([]stockLotJSON, 0, len(p.Lots)),
	}
	for _, l := range p.Lots {
		out.Lots = append(out.Lots, stockLotJSON{LotNumber: l.LotNumber, ExpiryDate: optTime(l.ExpiryDate), Quantity: l.Quantity})
	}
	return out
}

// listSaleProducts is GET /api/sales/products.
func (s *server) listSaleProducts(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	list, err := s.Store.SaleProducts(r.Context(), s.actor(r, sess))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]saleProductJSON, 0, len(list))
	for _, p := range list {
		out = append(out, saleProductOut(p))
	}
	writeJSON(w, http.StatusOK, out)
}

// putSaleProduct is PUT /api/sales/products/{itemId}: price and tax rate
// of an item; null or missing clears them.
func (s *server) putSaleProduct(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		SalePriceCents *int64 `json:"salePriceCents"`
		VatRateBp      *int   `json:"vatRateBp"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	p, err := s.Store.SetSalePrice(r.Context(), s.actor(r, sess), r.PathValue("itemId"), in.SalePriceCents, in.VatRateBp)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, saleProductOut(p))
}

type salesSettingsJSON struct {
	Commercial bool `json:"commercial"`
}

// getSalesSettings is GET /api/sales/settings.
func (s *server) getSalesSettings(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	c, err := s.Store.SalesSettings(r.Context(), s.actor(r, sess))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, salesSettingsJSON{c})
}

// putSalesSettings is PUT /api/sales/settings.
func (s *server) putSalesSettings(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Commercial *bool `json:"commercial"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Commercial == nil {
		s.fail(w, r, badRequest("commercial is required"))
		return
	}
	c, err := s.Store.PutSalesSettings(r.Context(), s.actor(r, sess), *in.Commercial)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, salesSettingsJSON{c})
}

// saleInput is the body of POST /api/sales.
type saleInput struct {
	Date       *string `json:"date"`
	Channel    string  `json:"channel"`
	Payment    string  `json:"payment"`
	CustomerID *string `json:"customerId"`
	Note       *string `json:"note"`
	ClientID   *string `json:"clientId"`
	Lines      []struct {
		ItemID         string   `json:"itemId"`
		Quantity       *float64 `json:"quantity"`
		UnitPriceCents *int64   `json:"unitPriceCents"`
		LotNumber      *string  `json:"lotNumber"`
	} `json:"lines"`
}

// sale checks the format of the fields; the rules are the store's.
func (in saleInput) sale() (store.SaleInput, error) {
	out := store.SaleInput{Channel: in.Channel, Payment: in.Payment}
	if in.Date != nil {
		t, err := parseDate(*in.Date)
		if err != nil {
			return out, badRequest("date must be an ISO 8601 date-time")
		}
		out.Date = &t
	}
	for _, f := range []struct {
		field string
		src   *string
		dst   **string
	}{{"customerId", in.CustomerID, &out.CustomerID}, {"clientId", in.ClientID, &out.ClientID}} {
		if f.src != nil {
			v, err := uuidField(f.field, *f.src)
			if err != nil {
				return out, err
			}
			*f.dst = &v
		}
	}
	note, err := keeperValue("note", in.Note, maxSaleNoteLen, false)
	if err != nil {
		return out, err
	}
	out.Note = note
	for _, l := range in.Lines {
		item, err := uuidField("itemId", l.ItemID)
		if err != nil {
			return out, err
		}
		if l.Quantity == nil {
			return out, badRequest("quantity is required")
		}
		line := store.SaleLineInput{ItemID: item, Quantity: *l.Quantity, UnitPriceCents: l.UnitPriceCents}
		if l.LotNumber != nil {
			n, err := lotNumber(*l.LotNumber)
			if err != nil {
				return out, err
			}
			line.LotNumber = &n
		}
		out.Lines = append(out.Lines, line)
	}
	return out, nil
}

// createSale is POST /api/sales: 201 with the sale and its stockWarnings;
// a repeat of a clientId with the same content 200 with the same sale.
func (s *server) createSale(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in saleInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	si, err := in.sale()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	x, warnings, created, err := s.Store.CreateSale(r.Context(), s.actor(r, sess), si)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := saleOut(x)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ws := make([]stockWarningJSON, 0, len(warnings))
	for _, w := range warnings {
		ws = append(ws, stockWarningJSON{ItemID: w.ItemID, ItemName: w.ItemName, Unit: w.Unit, Needed: w.Needed, Available: w.Available})
	}
	status := http.StatusCreated
	if !created {
		status = http.StatusOK
	}
	writeJSON(w, status, struct {
		saleJSON
		StockWarnings []stockWarningJSON `json:"stockWarnings"`
	}{out, ws})
}

// Bounds of the list and the CSV of sales.
const (
	// salesDefaultDays is how far back the list and the CSV go without
	// from.
	salesDefaultDays = 365
	// maxSalesList is the most sales the list returns, the newest; the
	// header HeaderTruncated tells there were more.
	maxSalesList = 1000
	// maxSalesCSVDays is the longest period of the CSV in days.
	maxSalesCSVDays = 366
)

// HeaderTruncated is set to 1 on a list that holds only the newest
// entries.
const HeaderTruncated = "X-Imkerei-Truncated"

// salePeriod reads from and to of r: without from salesDefaultDays before
// today, without to the end of today, both in the club time zone.
func (s *server) salePeriod(r *http.Request) (from, to time.Time, err error) {
	q := r.URL.Query()
	loc := s.Store.Location()
	y, m, d := s.Now().In(loc).Date()
	to = time.Date(y, m, d+1, 0, 0, 0, 0, loc).Add(-time.Millisecond)
	from = time.Date(y, m, d-salesDefaultDays, 0, 0, 0, 0, loc)
	for _, b := range []struct {
		name string
		dst  *time.Time
	}{{"from", &from}, {"to", &to}} {
		v := q.Get(b.name)
		if v == "" {
			continue
		}
		t, err := parseDate(v)
		if err != nil {
			return time.Time{}, time.Time{}, badRequest(b.name + " must be an ISO 8601 date-time")
		}
		*b.dst = t
	}
	if from.After(to) {
		return time.Time{}, time.Time{}, badRequest("from must not be after to")
	}
	return from, to, nil
}

// listSales is GET /api/sales?from=&to=: the sales, newest first, at most
// maxSalesList of them.
func (s *server) listSales(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	from, to, err := s.salePeriod(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list, truncated, err := s.Store.Sales(r.Context(), s.actor(r, sess), &from, &to, maxSalesList)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]saleJSON, 0, len(list))
	for _, x := range list {
		j, err := saleOut(x)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		out = append(out, j)
	}
	if truncated {
		w.Header().Set(HeaderTruncated, "1")
	}
	writeJSON(w, http.StatusOK, out)
}

type salesSumJSON struct {
	Count      int   `json:"count"`
	GrossCents int64 `json:"grossCents"`
	VatCents   int64 `json:"vatCents"`
}

// salesSummary is GET /api/sales/summary?year=: per month, channel and
// payment the receipts, gross and tax of the year, reversals negative.
func (s *server) salesSummary(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	year := s.Now().In(s.Store.Location()).Year()
	if v := r.URL.Query().Get("year"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 2000 || n > 2200 {
			s.fail(w, r, badRequest("year must be a year from 2000 to 2200"))
			return
		}
		year = n
	}
	sum, err := s.Store.SalesSummary(r.Context(), s.actor(r, sess), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type monthJSON struct {
		Month int `json:"month"`
		salesSumJSON
	}
	type channelJSON struct {
		Channel string `json:"channel"`
		salesSumJSON
	}
	type paymentJSON struct {
		Payment string `json:"payment"`
		salesSumJSON
	}
	conv := func(x store.SalesSum) salesSumJSON { return salesSumJSON{x.Count, x.GrossCents, x.VatCents} }
	out := struct {
		Year      int           `json:"year"`
		Reversals int           `json:"reversals"`
		Months    []monthJSON   `json:"months"`
		Channels  []channelJSON `json:"channels"`
		Payments  []paymentJSON `json:"payments"`
	}{Year: year, Reversals: sum.Reversals, Months: make([]monthJSON, 0, 12), Channels: []channelJSON{}, Payments: []paymentJSON{}}
	for i, m := range sum.Months {
		out.Months = append(out.Months, monthJSON{i + 1, conv(m)})
	}
	for _, c := range store.SaleChannels {
		if x, ok := sum.Channels[c]; ok {
			out.Channels = append(out.Channels, channelJSON{c, conv(x)})
		}
	}
	for _, p := range store.SalePayments {
		if x, ok := sum.Payments[p]; ok {
			out.Payments = append(out.Payments, paymentJSON{p, conv(x)})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) writeSale(w http.ResponseWriter, r *http.Request, status int, x store.Sale, err error) {
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := saleOut(x)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, status, out)
}

// getSale is GET /api/sales/{id}.
func (s *server) getSale(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	x, err := s.Store.Sale(r.Context(), s.actor(r, sess), r.PathValue("id"))
	s.writeSale(w, r, http.StatusOK, x, err)
}

// reverseSale is POST /api/sales/{id}/reverse: 201 with the reversal.
func (s *server) reverseSale(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	x, err := s.Store.ReverseSale(r.Context(), s.actor(r, sess), r.PathValue("id"))
	s.writeSale(w, r, http.StatusCreated, x, err)
}

// salesImmutable answers PATCH and DELETE on a sale: sales never change;
// a reversal corrects them.
func salesImmutable(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Allow", "GET")
	writeError(w, http.StatusMethodNotAllowed, "Sales cannot be changed or deleted; reverse them instead")
}

type saleTraceJSON struct {
	SaleID                  string     `json:"saleId"`
	ReceiptNumber           string     `json:"receiptNumber"`
	Date                    string     `json:"date"`
	Channel                 string     `json:"channel"`
	ItemID                  string     `json:"itemId"`
	Item                    string     `json:"item"`
	Unit                    string     `json:"unit"`
	Quantity                float64    `json:"quantity"`
	Anonymous               bool       `json:"anonymous"`
	Buyer                   *buyerJSON `json:"buyer"`
	ReversesReceiptNumber   *string    `json:"reversesReceiptNumber"`
	ReversedByReceiptNumber *string    `json:"reversedByReceiptNumber"`
}

// saleTrace is GET /api/sales/trace?lot=: the sales part of the trace of
// a lot; an unknown lot has none.
func (s *server) saleTrace(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	lot, err := lotNumber(r.URL.Query().Get("lot"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list, err := s.Store.SaleTrace(r.Context(), s.actor(r, sess), lot)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := struct {
		Lot   string          `json:"lot"`
		Sales []saleTraceJSON `json:"sales"`
	}{lot, make([]saleTraceJSON, 0, len(list))}
	for _, l := range list {
		out.Sales = append(out.Sales, saleTraceJSON{
			SaleID: l.SaleID, ReceiptNumber: l.Receipt, Date: store.FormatTime(l.Date), Channel: l.Channel, ItemID: l.ItemID, Item: l.Item,
			Unit: l.Unit, Quantity: l.Quantity, Anonymous: l.Buyer == nil, Buyer: buyerOut(l.Buyer), ReversesReceiptNumber: l.ReversesReceipt,
			ReversedByReceiptNumber: l.ReversedByReceipt,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// salesCSV is GET /api/sales/csv?from=&to=: a row per line of a sale,
// for at most maxSalesCSVDays days.
func (s *server) salesCSV(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	from, to, err := s.salePeriod(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	loc := s.Store.Location()
	if days := daysBetween(from.In(loc), to.In(loc)) + 1; days > maxSalesCSVDays {
		s.fail(w, r, badRequest("the period of the CSV must be at most 366 days"))
		return
	}
	list, _, err := s.Store.Sales(r.Context(), s.actor(r, sess), &from, &to, 0)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// The file runs oldest first, like a journal.
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
	if err := ui.WriteSalesCSV(w, r, list, s.Store.Location()); err != nil {
		s.fail(w, r, err)
	}
}

// customerJSON is a customer with the day it goes automatically.
type customerJSON struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Street      *string `json:"street"`
	PostalCode  *string `json:"postalCode"`
	City        *string `json:"city"`
	Country     *string `json:"country"`
	Email       *string `json:"email"`
	Phone       *string `json:"phone"`
	Notes       *string `json:"notes"`
	LastSaleAt  *string `json:"lastSaleAt"`
	DeleteAfter string  `json:"deleteAfter"`
	CreatedAt   string  `json:"createdAt"`
	UpdatedAt   string  `json:"updatedAt"`
}

func customerOut(c store.Customer) customerJSON {
	return customerJSON{
		ID: c.ID, Name: c.Name, Street: c.Street, PostalCode: c.PostalCode, City: c.City, Country: c.Country, Email: c.Email, Phone: c.Phone,
		Notes: c.Notes, LastSaleAt: optTime(c.LastSaleAt), DeleteAfter: store.FormatTime(c.DeleteAfter()),
		CreatedAt: store.FormatTime(c.CreatedAt), UpdatedAt: store.FormatTime(c.UpdatedAt),
	}
}

// customerInput is the body of POST and PATCH /api/customers.
type customerInput struct {
	Name       opt[string] `json:"name"`
	Street     opt[string] `json:"street"`
	PostalCode opt[string] `json:"postalCode"`
	City       opt[string] `json:"city"`
	Country    opt[string] `json:"country"`
	Email      opt[string] `json:"email"`
	Phone      opt[string] `json:"phone"`
	Notes      opt[string] `json:"notes"`
}

// apply writes the fields sent into c; null or blank clears an optional
// one.
func (in customerInput) apply(c *store.Customer) error {
	if in.Name.Set {
		v, err := keeperValue("name", &in.Name.V, maxCustomerNameLen, false)
		if err != nil {
			return err
		}
		if in.Name.Null || v == nil {
			return badRequest("name must hold 1 to 120 characters")
		}
		c.Name = *v
	}
	for _, f := range []struct {
		field     string
		in        opt[string]
		dst       **string
		max       int
		multiline bool
	}{
		{"street", in.Street, &c.Street, maxCustomerStreetLen, false},
		{"postalCode", in.PostalCode, &c.PostalCode, maxCustomerPostalLen, false},
		{"city", in.City, &c.City, maxCustomerCityLen, false},
		{"country", in.Country, &c.Country, maxCustomerLandLen, false},
		{"email", in.Email, &c.Email, maxCustomerEmailLen, false},
		{"phone", in.Phone, &c.Phone, maxCustomerPhoneLen, false},
		{"notes", in.Notes, &c.Notes, maxCustomerNotesLen, true},
	} {
		if !f.in.Set {
			continue
		}
		if f.in.Null {
			*f.dst = nil
			continue
		}
		v, err := keeperValue(f.field, &f.in.V, f.max, f.multiline)
		if err != nil {
			return err
		}
		*f.dst = v
	}
	return nil
}

// listCustomers is GET /api/customers: by name.
func (s *server) listCustomers(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	list, err := s.Store.Customers(r.Context(), s.actor(r, sess))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]customerJSON, 0, len(list))
	for _, c := range list {
		out = append(out, customerOut(c))
	}
	writeJSON(w, http.StatusOK, out)
}

// createCustomer is POST /api/customers: 201 with the customer.
func (s *server) createCustomer(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in customerInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !in.Name.Set {
		s.fail(w, r, badRequest("name is required"))
		return
	}
	var c store.Customer
	if err := in.apply(&c); err != nil {
		s.fail(w, r, err)
		return
	}
	c, err := s.Store.CreateCustomer(r.Context(), s.actor(r, sess), c)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, customerOut(c))
}

// getCustomer is GET /api/customers/{id}.
func (s *server) getCustomer(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	c, err := s.Store.Customer(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, customerOut(c))
}

// updateCustomer is PATCH /api/customers/{id}: the fields sent change;
// the copies in sales stay.
func (s *server) updateCustomer(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in customerInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	c, err := s.Store.UpdateCustomer(r.Context(), s.actor(r, sess), r.PathValue("id"), in.apply)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, customerOut(c))
}

// deleteCustomer is DELETE /api/customers/{id}: the customer and its
// links go; the answer tells how many sales keep the copy of its name and
// address, and until when.
func (s *server) deleteCustomer(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	d, err := s.Store.DeleteCustomer(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		SalesWithBuyerCopy int     `json:"salesWithBuyerCopy"`
		RetainedUntil      *string `json:"retainedUntil"`
	}{d.SalesWithBuyerCopy, d.RetainedUntil})
}

// buyerCopyJSON is a sale as the export of a customer shows it.
type buyerCopyJSON struct {
	SaleID        string     `json:"saleId"`
	ReceiptNumber string     `json:"receiptNumber"`
	Date          string     `json:"date"`
	Buyer         *buyerJSON `json:"buyer"`
	RetainUntil   string     `json:"retainUntil"`
}

// exportCustomer is GET /api/customers/{id}/export: the customer and the
// copies of it in sales (Art. 15 GDPR, for the keeper to hand over).
func (s *server) exportCustomer(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	c, sales, err := s.Store.CustomerExport(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := struct {
		Customer customerJSON    `json:"customer"`
		Sales    []buyerCopyJSON `json:"sales"`
	}{customerOut(c), make([]buyerCopyJSON, 0, len(sales))}
	for _, x := range sales {
		out.Sales = append(out.Sales, buyerCopyJSON{
			SaleID: x.ID, ReceiptNumber: x.ReceiptNumber(), Date: store.FormatTime(x.Date), Buyer: buyerOut(x.Buyer), RetainUntil: x.RetainUntil,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// daysBetween counts the calendar days from the day of a to that of b.
// The dates are taken as they read in the club time zone and compared at
// UTC midnight, so a day with a clock change still counts as one day.
func daysBetween(a, b time.Time) int {
	da := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	db := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(db.Sub(da).Hours() / 24)
}
