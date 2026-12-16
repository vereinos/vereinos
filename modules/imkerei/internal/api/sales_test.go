package api_test

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
	"github.com/vereinos/vereinos/sdk/vosconform"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

// sellerRights are those of a keeper who sells.
var sellerRights = []string{api.RightRead, api.RightWrite, api.RightSales}

// saleT is what the tests read of a sale.
type saleT struct {
	ID            string `json:"id"`
	ReceiptNumber string `json:"receiptNumber"`
	Date          string `json:"date"`
	Anonymous     bool   `json:"anonymous"`
	Buyer         *struct {
		Name       string  `json:"name"`
		City       *string `json:"city"`
		PostalCode *string `json:"postalCode"`
	} `json:"buyer"`
	CustomerID              *string `json:"customerId"`
	ReversesSaleID          *string `json:"reversesSaleId"`
	ReversesReceiptNumber   *string `json:"reversesReceiptNumber"`
	ReversedByReceiptNumber *string `json:"reversedByReceiptNumber"`
	RetainUntil             string  `json:"retainUntil"`
	TotalGrossCents         int64   `json:"totalGrossCents"`
	Vat                     []struct {
		RateBp     int   `json:"rateBp"`
		GrossCents int64 `json:"grossCents"`
		VatCents   int64 `json:"vatCents"`
	} `json:"vat"`
	Lines []struct {
		ItemID         string  `json:"itemId"`
		Description    string  `json:"description"`
		Quantity       float64 `json:"quantity"`
		UnitPriceCents int64   `json:"unitPriceCents"`
		VatRateBp      int     `json:"vatRateBp"`
		LotNumber      *string `json:"lotNumber"`
		GrossCents     int64   `json:"grossCents"`
	} `json:"lines"`
	StockWarnings []struct {
		ItemID    string  `json:"itemId"`
		Needed    float64 `json:"needed"`
		Available float64 `json:"available"`
	} `json:"stockWarnings"`
}

// salesEnv is the honey fixture with 10 jars filled from lot 2026-FT-01,
// Anna signed in with the right to sell, a candle (OTHER, 20 in stock
// without lot) and prices.
type salesEnv struct {
	*honeyEnv
	seller         *http.Cookie
	honey, candle  string
	lotNumber      string
	dieterSeller   *http.Cookie
	dieterCustomer string
}

func newSalesEnv(t *testing.T) *salesEnv {
	t.Helper()
	h := newHoneyEnv(t)
	mustStatus(t, h.fill(10, nil), http.StatusCreated)
	s := &salesEnv{honeyEnv: h, lotNumber: "2026-FT-01"}
	s.honey = h.lotOf(h.anna, h.lot).Fillings[0].ProductItemID
	s.seller = h.signIn(user{anna.sub, anna.name, sellerRights})
	s.candle = h.create(h.anna, "/api/inventory/items", map[string]any{"name": "Kerze", "category": "OTHER", "unit": "pcs"})
	mustStatus(t, h.call(h.anna, "POST", "/api/inventory/items/"+s.candle+"/movements", map[string]any{"type": "PURCHASE", "quantity": 20,
		"date": "2026-10-01T10:00:00.000Z"}), http.StatusCreated)
	mustStatus(t, h.call(s.seller, "PUT", "/api/sales/products/"+s.honey, map[string]any{"salePriceCents": 650}), http.StatusOK)
	mustStatus(t, h.call(s.seller, "PUT", "/api/sales/products/"+s.candle, map[string]any{"salePriceCents": 400, "vatRateBp": 1900}),
		http.StatusOK)
	s.dieterSeller = h.signIn(user{dieter.sub, dieter.name, sellerRights})
	s.dieterCustomer = h.create(s.dieterSeller, "/api/customers", map[string]any{"name": "Dieters Kunde"})
	return s
}

func (s *salesEnv) sale(c *http.Cookie, body map[string]any, status int) saleT {
	s.t.Helper()
	w := s.call(c, "POST", "/api/sales", body)
	mustStatus(s.t, w, status)
	var x saleT
	decodeBody(s.t, w, &x)
	return x
}

func (s *salesEnv) get(path string, v any) {
	s.t.Helper()
	w := s.call(s.seller, "GET", path, nil)
	mustStatus(s.t, w, http.StatusOK)
	decodeBody(s.t, w, v)
}

func line(item string, quantity float64) map[string]any {
	return map[string]any{"itemId": item, "quantity": quantity}
}

func market(lines ...map[string]any) map[string]any {
	return map[string]any{"channel": "MARKET", "payment": "CASH", "lines": lines}
}

// lotLeft is the stock of the honey under its lot number.
func (s *salesEnv) lotLeft() float64 {
	s.t.Helper()
	var lots []struct {
		LotNumber string  `json:"lotNumber"`
		Quantity  float64 `json:"quantity"`
	}
	s.get("/api/inventory/items/"+s.honey+"/lots", &lots)
	for _, l := range lots {
		if l.LotNumber == s.lotNumber {
			return l.Quantity
		}
	}
	return 0
}

// TestSaleAnonymous: an anonymous sale of two lines gets the first number
// of the year, books the honey off its lot with SALE movements, takes the
// prices of the items and sums gross and tax; numbers go on without gaps
// per year of the receipt date.
func TestSaleAnonymous(t *testing.T) {
	s := newSalesEnv(t)
	x := s.sale(s.seller, market(line(s.honey, 2), line(s.candle, 1)), http.StatusCreated)
	if x.ReceiptNumber != "B2026-00001" || !x.Anonymous || x.Buyer != nil || x.RetainUntil != "2029-12-31" || len(x.StockWarnings) != 0 {
		t.Fatalf("sale %+v", x)
	}
	if len(x.Lines) != 2 || *x.Lines[0].LotNumber != s.lotNumber || x.Lines[0].UnitPriceCents != 650 || x.Lines[0].VatRateBp != 700 ||
		x.Lines[0].GrossCents != 1300 || x.Lines[1].LotNumber != nil || x.Lines[1].UnitPriceCents != 400 || x.Lines[1].VatRateBp != 1900 {
		t.Fatalf("lines %+v", x.Lines)
	}
	if x.TotalGrossCents != 1700 || len(x.Vat) != 2 || x.Vat[0].RateBp != 700 || x.Vat[0].GrossCents != 1300 || x.Vat[0].VatCents != 85 ||
		x.Vat[1].VatCents != 64 {
		t.Fatalf("totals %d %+v", x.TotalGrossCents, x.Vat)
	}
	if left := s.lotLeft(); left != 8 {
		t.Errorf("lot left %v", left)
	}
	var movements []struct {
		Type      string  `json:"type"`
		Quantity  float64 `json:"quantity"`
		LotNumber *string `json:"lotNumber"`
		SaleID    *string `json:"saleId"`
	}
	s.get("/api/inventory/items/"+s.honey+"/movements", &movements)
	if m := movements[0]; m.Type != "SALE" || m.Quantity != -2 || m.LotNumber == nil || *m.LotNumber != s.lotNumber || m.SaleID == nil ||
		*m.SaleID != x.ID {
		t.Errorf("movement %+v", m)
	}
	// A price sent wins over that of the item.
	body := market(line(s.honey, 1))
	body["lines"].([]map[string]any)[0]["unitPriceCents"] = 700
	if y := s.sale(s.seller, body, http.StatusCreated); y.ReceiptNumber != "B2026-00002" || y.TotalGrossCents != 700 {
		t.Fatalf("second sale %+v", y)
	}
	var got saleT
	s.get("/api/sales/"+x.ID, &got)
	if got.ReceiptNumber != x.ReceiptNumber || got.TotalGrossCents != 1700 {
		t.Errorf("GET %+v", got)
	}

	// In January a sale dated back into December counts in the old year.
	s.now = time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC)
	s.seller = s.signIn(user{anna.sub, anna.name, sellerRights})
	old := market(line(s.candle, 1))
	old["date"] = "2026-12-30T10:00:00.000Z"
	if y := s.sale(s.seller, old, http.StatusCreated); y.ReceiptNumber != "B2026-00003" || y.RetainUntil != "2029-12-31" {
		t.Errorf("sale of the old year %+v", y)
	}
	if y := s.sale(s.seller, market(line(s.candle, 1)), http.StatusCreated); y.ReceiptNumber != "B2027-00001" || y.RetainUntil != "2030-12-31" {
		t.Errorf("first sale of the new year %+v", y)
	}
	var list []saleT
	s.get("/api/sales?from=2027-01-01T00:00:00.000Z", &list)
	if len(list) != 1 || list[0].ReceiptNumber != "B2027-00001" {
		t.Errorf("list from 2027: %+v", list)
	}
	s.get("/api/sales", &list)
	if len(list) != 4 || list[0].ReceiptNumber != "B2027-00001" {
		t.Errorf("list: %d", len(list))
	}
}

// TestSaleValidation: broken requests are 400, items and customers of
// someone else 404; a repeat of a clientId gives the same sale, another
// sale under it 409.
func TestSaleValidation(t *testing.T) {
	s := newSalesEnv(t)
	archived := s.create(s.anna, "/api/inventory/items", map[string]any{"name": "Alt", "category": "OTHER", "unit": "pcs"})
	mustStatus(t, s.call(s.anna, "PATCH", "/api/inventory/items/"+archived, map[string]any{"archived": true}), http.StatusOK)
	treatment := s.create(s.anna, "/api/inventory/items", map[string]any{"name": "Oxalsäure", "category": "TREATMENT", "unit": "ml"})
	gram := s.create(s.anna, "/api/inventory/items", map[string]any{"name": "Wachs", "category": "OTHER", "unit": "g"})
	mustStatus(t, s.call(s.seller, "PUT", "/api/sales/products/"+gram, map[string]any{"salePriceCents": 3}), http.StatusOK)
	noPrice := s.create(s.anna, "/api/inventory/items", map[string]any{"name": "Ohne Preis", "category": "OTHER", "unit": "pcs"})
	dieterItem := s.create(s.dieterSeller, "/api/inventory/items", map[string]any{"name": "Fremd", "category": "OTHER", "unit": "pcs"})
	many := make([]map[string]any, 101)
	for i := range many {
		many[i] = line(s.candle, 1)
	}
	with := func(f func(map[string]any)) map[string]any {
		b := market(line(s.honey, 1))
		f(b)
		return b
	}
	for _, tc := range []struct {
		name   string
		body   map[string]any
		status int
	}{
		{"no lines", market(), http.StatusBadRequest},
		{"101 lines", market(many...), http.StatusBadRequest},
		{"quantity 0", market(line(s.honey, 0)), http.StatusBadRequest},
		{"negative quantity", market(line(s.honey, -1)), http.StatusBadRequest},
		{"quantity too large", market(line(s.honey, 10001)), http.StatusBadRequest},
		{"fraction of pcs", market(line(s.honey, 1.5)), http.StatusBadRequest},
		{"fraction of grams", market(line(gram, 12.5)), http.StatusCreated},
		{"treatment", market(line(treatment, 1)), http.StatusBadRequest},
		{"archived", market(line(archived, 1)), http.StatusBadRequest},
		{"no price", market(line(noPrice, 1)), http.StatusBadRequest},
		{"price too high", with(func(b map[string]any) { b["lines"].([]map[string]any)[0]["unitPriceCents"] = 10000001 }), http.StatusBadRequest},
		{"not a UUID", market(line("item-1", 1)), http.StatusBadRequest},
		{"unknown lot", with(func(b map[string]any) { b["lines"].([]map[string]any)[0]["lotNumber"] = "2099-XX-01" }), http.StatusBadRequest},
		{"future", with(func(b map[string]any) { b["date"] = "2026-10-27T12:00:00.000Z" }), http.StatusBadRequest},
		{"15 days ago", with(func(b map[string]any) { b["date"] = "2026-10-11T12:00:00.000Z" }), http.StatusBadRequest},
		{"14 days ago", with(func(b map[string]any) { b["date"] = "2026-10-12T08:00:00.000Z" }), http.StatusCreated},
		{"reseller without customer", with(func(b map[string]any) { b["channel"] = "RESELLER"; b["payment"] = "TRANSFER" }), http.StatusBadRequest},
		{"NONE at the market", with(func(b map[string]any) { b["payment"] = "NONE" }), http.StatusBadRequest},
		{"gift paid", with(func(b map[string]any) { b["channel"] = "GIFT" }), http.StatusBadRequest},
		{"gift", with(func(b map[string]any) { b["channel"] = "GIFT"; b["payment"] = "NONE" }), http.StatusCreated},
		{"unknown channel", with(func(b map[string]any) { b["channel"] = "BAZAAR" }), http.StatusBadRequest},
		{"bidi in note", with(func(b map[string]any) { b["note"] = "Markt\u202eTag" }), http.StatusBadRequest},
		{"newline in note", with(func(b map[string]any) { b["note"] = "Markt\nTag" }), http.StatusBadRequest},
		{"note too long", with(func(b map[string]any) { b["note"] = strings.Repeat("x", 501) }), http.StatusBadRequest},
		{"unknown field", with(func(b map[string]any) { b["total"] = 1 }), http.StatusBadRequest},
		{"item of someone else", market(line(dieterItem, 1)), http.StatusNotFound},
		{"customer of someone else", with(func(b map[string]any) { b["customerId"] = s.dieterCustomer }), http.StatusNotFound},
	} {
		if w := s.call(s.seller, "POST", "/api/sales", tc.body); w.Code != tc.status {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
	}
	// Refused requests booked nothing: 10 jars, less the two sold above.
	if left := s.lotLeft(); left != 8 {
		t.Errorf("lot left %v", left)
	}

	const client = "6b1c1a2e-6a4f-4f63-9a43-5b1a0b6c7d8e"
	body := market(line(s.honey, 1))
	body["clientId"] = client
	body["date"] = "2026-10-26T09:00:00.000Z"
	first := s.sale(s.seller, body, http.StatusCreated)
	again := s.sale(s.seller, body, http.StatusOK)
	if again.ID != first.ID || again.ReceiptNumber != first.ReceiptNumber {
		t.Errorf("repeat %+v, first %+v", again, first)
	}
	body["lines"] = []map[string]any{line(s.honey, 2)}
	mustStatus(t, s.call(s.seller, "POST", "/api/sales", body), http.StatusConflict)
	if left := s.lotLeft(); left != 7 {
		t.Errorf("lot left after the repeat %v", left)
	}
	// Another keeper may use the same clientId.
	other := market(line(dieterItem, 1))
	other["clientId"] = client
	other["lines"].([]map[string]any)[0]["unitPriceCents"] = 100
	s.sale(s.dieterSeller, other, http.StatusCreated)
}

// TestSaleReverse: a reversal is a new receipt with negated lines that
// books the goods back; it happens once and cannot be reversed itself.
// Sales cannot be changed or deleted.
func TestSaleReverse(t *testing.T) {
	s := newSalesEnv(t)
	x := s.sale(s.seller, market(line(s.honey, 3), line(s.candle, 2)), http.StatusCreated)
	if left := s.lotLeft(); left != 7 {
		t.Fatalf("lot left %v", left)
	}
	w := s.call(s.seller, "POST", "/api/sales/"+x.ID+"/reverse", nil)
	mustStatus(t, w, http.StatusCreated)
	var r saleT
	decodeBody(t, w, &r)
	if r.ReceiptNumber != "B2026-00002" || r.ReversesSaleID == nil || *r.ReversesSaleID != x.ID || *r.ReversesReceiptNumber != "B2026-00001" ||
		r.TotalGrossCents != -2750 || len(r.Lines) != 2 || r.Lines[0].Quantity != -3 || *r.Lines[0].LotNumber != s.lotNumber {
		t.Fatalf("reversal %+v", r)
	}
	if left := s.lotLeft(); left != 10 {
		t.Errorf("lot left after the reversal %v", left)
	}
	var orig saleT
	s.get("/api/sales/"+x.ID, &orig)
	if orig.ReversedByReceiptNumber == nil || *orig.ReversedByReceiptNumber != "B2026-00002" {
		t.Errorf("original %+v", orig)
	}
	mustStatus(t, s.call(s.seller, "POST", "/api/sales/"+x.ID+"/reverse", nil), http.StatusConflict)
	mustStatus(t, s.call(s.seller, "POST", "/api/sales/"+r.ID+"/reverse", nil), http.StatusConflict)
	mustStatus(t, s.call(s.dieterSeller, "POST", "/api/sales/"+x.ID+"/reverse", nil), http.StatusNotFound)
	for _, method := range []string{"PATCH", "DELETE"} {
		w := s.call(s.seller, method, "/api/sales/"+x.ID, map[string]any{"note": "x"})
		if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET" {
			t.Errorf("%s: %d %v", method, w.Code, w.Header())
		}
	}
	if left := s.lotLeft(); left != 10 {
		t.Errorf("lot left at the end %v", left)
	}
}

type customerT struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	City        *string `json:"city"`
	Email       *string `json:"email"`
	LastSaleAt  *string `json:"lastSaleAt"`
	DeleteAfter string  `json:"deleteAfter"`
}

// TestCustomers: customers are created, changed and deleted; a sale to a
// customer keeps the copy of name and address after the customer is gone;
// the export of a customer holds it and the copies; the setting decides
// the period of a sale.
func TestCustomers(t *testing.T) {
	s := newSalesEnv(t)
	w := s.call(s.seller, "POST", "/api/customers", map[string]any{"name": "Hofladen Sonnenschein", "street": "Honigweg 1",
		"postalCode": "09111", "city": "Chemnitz", "country": "DE", "email": "laden@example.org", "phone": "0371 123", "notes": "liefert\nmontags"})
	mustStatus(t, w, http.StatusCreated)
	var c customerT
	decodeBody(t, w, &c)
	if c.DeleteAfter != "2029-10-26T12:00:00.000Z" || c.LastSaleAt != nil {
		t.Fatalf("customer %+v", c)
	}
	for _, tc := range []struct {
		body   map[string]any
		status int
	}{
		{map[string]any{"city": "Leipzig"}, http.StatusOK},
		{map[string]any{"name": ""}, http.StatusBadRequest},
		{map[string]any{"name": nil}, http.StatusBadRequest},
		{map[string]any{"name": strings.Repeat("n", 121)}, http.StatusBadRequest},
		{map[string]any{"phone": "0371\u202e1"}, http.StatusBadRequest},
		{map[string]any{"email": nil}, http.StatusOK},
	} {
		mustStatus(t, s.call(s.seller, "PATCH", "/api/customers/"+c.ID, tc.body), tc.status)
	}
	mustStatus(t, s.call(s.seller, "POST", "/api/customers", map[string]any{"city": "Leipzig"}), http.StatusBadRequest)
	s.get("/api/customers/"+c.ID, &c)
	if *c.City != "Leipzig" || c.Email != nil {
		t.Fatalf("after PATCH %+v", c)
	}
	mustStatus(t, s.call(s.seller, "PATCH", "/api/customers/"+c.ID, map[string]any{"email": "laden@example.org"}), http.StatusOK)

	body := market(line(s.honey, 2))
	body["channel"], body["payment"], body["customerId"] = "RESELLER", "TRANSFER", c.ID
	x := s.sale(s.seller, body, http.StatusCreated)
	if x.Anonymous || x.Buyer == nil || x.Buyer.Name != "Hofladen Sonnenschein" || *x.Buyer.City != "Leipzig" || *x.CustomerID != c.ID {
		t.Fatalf("sale %+v", x)
	}
	w = s.call(s.seller, "GET", "/api/sales/"+x.ID, nil)
	for _, word := range []string{"laden@example.org", "0371", "montags"} {
		if strings.Contains(w.Body.String(), word) {
			t.Errorf("the sale holds %q: %s", word, w.Body.String())
		}
	}
	s.get("/api/customers/"+c.ID, &c)
	if c.LastSaleAt == nil || c.DeleteAfter != "2029-10-26T12:00:00.000Z" {
		t.Errorf("after the sale %+v", c)
	}
	var export struct {
		Customer customerT `json:"customer"`
		Sales    []struct {
			ReceiptNumber string `json:"receiptNumber"`
			Buyer         struct {
				Name string `json:"name"`
			} `json:"buyer"`
			RetainUntil string `json:"retainUntil"`
		} `json:"sales"`
	}
	s.get("/api/customers/"+c.ID+"/export", &export)
	if export.Customer.ID != c.ID || len(export.Sales) != 1 || export.Sales[0].Buyer.Name != "Hofladen Sonnenschein" {
		t.Fatalf("export %+v", export)
	}
	var list []customerT
	s.get("/api/customers", &list)
	if len(list) != 1 {
		t.Errorf("list %+v", list)
	}
	for _, path := range []string{"/api/customers/" + c.ID, "/api/customers/" + c.ID + "/export"} {
		mustStatus(t, s.call(s.dieterSeller, "GET", path, nil), http.StatusNotFound)
	}
	mustStatus(t, s.call(s.dieterSeller, "PATCH", "/api/customers/"+c.ID, map[string]any{"city": "x"}), http.StatusNotFound)
	mustStatus(t, s.call(s.dieterSeller, "DELETE", "/api/customers/"+c.ID, nil), http.StatusNotFound)

	w = s.call(s.seller, "DELETE", "/api/customers/"+c.ID, nil)
	mustStatus(t, w, http.StatusOK)
	if got := strings.TrimSpace(w.Body.String()); got != `{"salesWithBuyerCopy":1,"retainedUntil":"2029-12-31"}` {
		t.Errorf("delete: %s", got)
	}
	mustStatus(t, s.call(s.seller, "GET", "/api/customers/"+c.ID, nil), http.StatusNotFound)
	var after saleT
	s.get("/api/sales/"+x.ID, &after)
	if after.Buyer == nil || after.Buyer.Name != "Hofladen Sonnenschein" || after.CustomerID != nil {
		t.Errorf("sale after deleting the customer %+v", after)
	}
	if n := s.foreignKeyCheck(); n != 0 {
		t.Errorf("foreign_key_check: %d", n)
	}
}

// TestSalesSettingsAPI: the switch "commercial" decides the period of the
// sales written while it holds; switching changes none written.
func TestSalesSettingsAPI(t *testing.T) {
	s := newSalesEnv(t)
	var set struct {
		Commercial bool `json:"commercial"`
	}
	s.get("/api/sales/settings", &set)
	if set.Commercial {
		t.Fatal("commercial without a row")
	}
	for _, body := range []map[string]any{{}, {"commercial": "yes"}, {"commercial": true, "taxNumber": "1"}} {
		mustStatus(t, s.call(s.seller, "PUT", "/api/sales/settings", body), http.StatusBadRequest)
	}
	hobby := s.sale(s.seller, market(line(s.candle, 1)), http.StatusCreated)
	mustStatus(t, s.call(s.seller, "PUT", "/api/sales/settings", map[string]any{"commercial": true}), http.StatusOK)
	s.get("/api/sales/settings", &set)
	if !set.Commercial {
		t.Fatal("not commercial after PUT")
	}
	commercial := s.sale(s.seller, market(line(s.candle, 1)), http.StatusCreated)
	mustStatus(t, s.call(s.seller, "PUT", "/api/sales/settings", map[string]any{"commercial": false}), http.StatusOK)
	for _, tc := range []struct {
		id, want string
	}{{hobby.ID, "2029-12-31"}, {commercial.ID, "2036-12-31"}} {
		var x saleT
		s.get("/api/sales/"+tc.id, &x)
		if x.RetainUntil != tc.want {
			t.Errorf("%s: %s, want %s", x.ReceiptNumber, x.RetainUntil, tc.want)
		}
	}
	w := s.call(s.seller, "POST", "/api/sales/"+commercial.ID+"/reverse", nil)
	mustStatus(t, w, http.StatusCreated)
	var r saleT
	decodeBody(t, w, &r)
	if r.RetainUntil != "2036-12-31" {
		t.Errorf("reversal %s", r.RetainUntil)
	}
}

// TestSaleProducts: the items for sale with lots, price and tax rate; a
// rate not set is the default of the category; prices only for HONEY and
// OTHER of one's own.
func TestSaleProducts(t *testing.T) {
	s := newSalesEnv(t)
	var list []struct {
		ItemID         string `json:"itemId"`
		Category       string `json:"category"`
		SalePriceCents *int64 `json:"salePriceCents"`
		VatRateBp      int    `json:"vatRateBp"`
		VatRateDefault bool   `json:"vatRateDefault"`
		Lots           []struct {
			LotNumber  string  `json:"lotNumber"`
			ExpiryDate string  `json:"expiryDate"`
			Quantity   float64 `json:"quantity"`
		} `json:"lots"`
	}
	s.get("/api/sales/products", &list)
	if len(list) != 2 {
		t.Fatalf("products %+v", list)
	}
	honey, candle := list[0], list[1]
	if honey.ItemID != s.honey || *honey.SalePriceCents != 650 || honey.VatRateBp != 700 || !honey.VatRateDefault || len(honey.Lots) != 1 ||
		honey.Lots[0].Quantity != 10 || honey.Lots[0].ExpiryDate != bestBefore {
		t.Errorf("honey %+v", honey)
	}
	if candle.ItemID != s.candle || candle.VatRateBp != 1900 || candle.VatRateDefault {
		t.Errorf("candle %+v", candle)
	}
	for _, tc := range []struct {
		item   string
		body   map[string]any
		status int
	}{
		{s.glass, map[string]any{"salePriceCents": 1}, http.StatusBadRequest},
		{s.honey, map[string]any{"salePriceCents": -1}, http.StatusBadRequest},
		{s.honey, map[string]any{"salePriceCents": 1.5}, http.StatusBadRequest},
		{s.honey, map[string]any{"vatRateBp": 2701}, http.StatusBadRequest},
		{s.honey, map[string]any{}, http.StatusOK},
	} {
		mustStatus(t, s.call(s.seller, "PUT", "/api/sales/products/"+tc.item, tc.body), tc.status)
	}
	mustStatus(t, s.call(s.dieterSeller, "PUT", "/api/sales/products/"+s.honey, map[string]any{"salePriceCents": 1}), http.StatusNotFound)
	// Without a price the honey sells only with one in the request.
	mustStatus(t, s.call(s.seller, "POST", "/api/sales", market(line(s.honey, 1))), http.StatusBadRequest)
}

// TestSaleTrace: the sales part of the trace of a lot lists sales with
// buyer, anonymous ones and reversals; an unknown lot or one of someone
// else has none.
func TestSaleTrace(t *testing.T) {
	s := newSalesEnv(t)
	cust := s.create(s.seller, "/api/customers", map[string]any{"name": "Laden Linde", "city": "Chemnitz"})
	anon := s.sale(s.seller, market(line(s.honey, 1)), http.StatusCreated)
	body := market(line(s.honey, 2))
	body["channel"], body["payment"], body["customerId"] = "RESELLER", "TRANSFER", cust
	s.sale(s.seller, body, http.StatusCreated)
	s.sale(s.seller, market(line(s.candle, 1)), http.StatusCreated)
	mustStatus(t, s.call(s.seller, "POST", "/api/sales/"+anon.ID+"/reverse", nil), http.StatusCreated)
	var tr struct {
		Lot   string `json:"lot"`
		Sales []struct {
			ReceiptNumber string  `json:"receiptNumber"`
			Quantity      float64 `json:"quantity"`
			Anonymous     bool    `json:"anonymous"`
			Buyer         *struct {
				Name string `json:"name"`
			} `json:"buyer"`
			ReversesReceiptNumber   *string `json:"reversesReceiptNumber"`
			ReversedByReceiptNumber *string `json:"reversedByReceiptNumber"`
		} `json:"sales"`
	}
	s.get("/api/sales/trace?lot="+s.lotNumber, &tr)
	if tr.Lot != s.lotNumber || len(tr.Sales) != 3 {
		t.Fatalf("trace %+v", tr)
	}
	a, b, r := tr.Sales[0], tr.Sales[1], tr.Sales[2]
	if !a.Anonymous || a.Quantity != 1 || a.ReversedByReceiptNumber == nil || *a.ReversedByReceiptNumber != "B2026-00004" {
		t.Errorf("anonymous %+v", a)
	}
	if b.Anonymous || b.Buyer == nil || b.Buyer.Name != "Laden Linde" || b.Quantity != 2 {
		t.Errorf("with buyer %+v", b)
	}
	if r.Quantity != -1 || r.ReversesReceiptNumber == nil || *r.ReversesReceiptNumber != "B2026-00001" {
		t.Errorf("reversal %+v", r)
	}
	for _, c := range []*http.Cookie{s.seller, s.dieterSeller} {
		w := s.call(c, "GET", "/api/sales/trace?lot=2099-XX-01", nil)
		mustStatus(t, w, http.StatusOK)
		if !strings.Contains(w.Body.String(), `"sales":[]`) {
			t.Errorf("unknown lot: %s", w.Body.String())
		}
	}
	w := s.call(s.dieterSeller, "GET", "/api/sales/trace?lot="+s.lotNumber, nil)
	if !strings.Contains(w.Body.String(), `"sales":[]`) {
		t.Errorf("lot of someone else: %s", w.Body.String())
	}
	mustStatus(t, s.call(s.seller, "GET", "/api/sales/trace", nil), http.StatusBadRequest)
}

// TestSalesCSV: a row per line with the columns and separators of the
// language, formulas guarded, from and to filtering.
func TestSalesCSV(t *testing.T) {
	s := newSalesEnv(t)
	cust := s.create(s.seller, "/api/customers", map[string]any{"name": "=SUM(A1)", "city": "Chemnitz", "postalCode": "09111"})
	early := market(line(s.honey, 1))
	early["date"] = "2026-10-20T10:00:00.000Z"
	first := s.sale(s.seller, early, http.StatusCreated)
	body := market(line(s.candle, 2))
	body["channel"], body["payment"], body["customerId"] = "RESELLER", "TRANSFER", cust
	s.sale(s.seller, body, http.StatusCreated)
	mustStatus(t, s.call(s.seller, "POST", "/api/sales/"+first.ID+"/reverse", nil), http.StatusCreated)

	csvOf := func(lang, query string) []string {
		t.Helper()
		w := s.getLang(s.seller, "/api/sales/csv"+query, lang)
		mustStatus(t, w, http.StatusOK)
		if w.Header().Get("Content-Type") != "text/csv; charset=utf-8" || !strings.HasPrefix(w.Body.String(), "\ufeff") {
			t.Fatalf("headers %v", w.Header())
		}
		return strings.Split(strings.TrimSuffix(strings.TrimPrefix(w.Body.String(), "\ufeff"), "\r\n"), "\r\n")
	}
	de := csvOf("de", "")
	want := []string{
		"Belegnummer;Datum;Kanal;Zahlart;Käufer;Artikel;Los;Menge;Einheit;Einzelpreis (EUR);USt-Satz (%);Brutto (EUR);USt (EUR);Storno",
		"B2026-00001;2026-10-20;Markt;bar;anonym;Frühtracht · DIB 500 g;2026-FT-01;1;pcs;6,50;7;6,50;0,43;storniert durch B2026-00003",
		"B2026-00002;2026-10-26;Wiederverkäufer;Überweisung;'=SUM(A1), 09111 Chemnitz;Kerze;;2;pcs;4,00;19;8,00;1,28;",
		"B2026-00003;2026-10-26;Markt;bar;anonym;Frühtracht · DIB 500 g;2026-FT-01;-1;pcs;6,50;7;-6,50;-0,43;Storno von B2026-00001",
	}
	if !slices.Equal(de, want) {
		t.Errorf("de:\n%s\nwant\n%s", strings.Join(de, "\n"), strings.Join(want, "\n"))
	}
	en := csvOf("en", "?from=2026-10-25T00:00:00.000Z")
	if len(en) != 3 || en[0] != "Receipt number,Date,Channel,Payment,Buyer,Item,Lot,Quantity,Unit,Unit price (EUR),VAT rate (%),Gross (EUR),VAT (EUR),Reversal" ||
		en[1] != `B2026-00002,2026-10-26,Reseller,transfer,"'=SUM(A1), 09111 Chemnitz",Kerze,,2,pcs,4.00,19,8.00,1.28,` {
		t.Errorf("en:\n%s", strings.Join(en, "\n"))
	}
	if to := csvOf("de", "?to=2026-10-21T00:00:00.000Z"); len(to) != 2 {
		t.Errorf("to: %v", to)
	}
	mustStatus(t, s.call(s.seller, "GET", "/api/sales/csv?from=2026-10-26T00:00:00.000Z&to=2026-10-01T00:00:00.000Z", nil), http.StatusBadRequest)
}

// TestSalesRoles: every route of sales needs imkerei.verkauf, also GET:
// the rights of apiaries or of helping are not enough; IDs of someone
// else are 404.
func TestSalesRoles(t *testing.T) {
	s := newSalesEnv(t)
	cust := s.create(s.seller, "/api/customers", map[string]any{"name": "Kundin"})
	x := s.sale(s.seller, market(line(s.honey, 1)), http.StatusCreated)
	routes := []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/sales/products", nil},
		{"PUT", "/api/sales/products/" + s.candle, map[string]any{"salePriceCents": 400, "vatRateBp": 1900}},
		{"GET", "/api/sales/settings", nil},
		{"PUT", "/api/sales/settings", map[string]any{"commercial": false}},
		{"GET", "/api/sales", nil},
		{"POST", "/api/sales", market(line(s.candle, 1))},
		{"GET", "/api/sales/" + x.ID, nil},
		{"GET", "/api/sales/trace?lot=" + s.lotNumber, nil},
		{"GET", "/api/sales/csv", nil},
		{"GET", "/api/sales/summary?year=2026", nil},
		{"GET", "/api/sales/datev/settings", nil},
		{"PUT", "/api/sales/datev/settings", map[string]any{"chart": "SKR03", "confirmed": false}},
		{"GET", "/api/sales/datev?from=2026-10-01T00:00:00.000Z&to=2026-10-26T00:00:00.000Z", nil},
		{"GET", "/api/customers", nil},
		{"POST", "/api/customers", map[string]any{"name": "Neu"}},
		{"GET", "/api/customers/" + cust, nil},
		{"PATCH", "/api/customers/" + cust, map[string]any{"city": "Chemnitz"}},
		{"GET", "/api/customers/" + cust + "/export", nil},
		{"POST", "/api/sales/" + x.ID + "/reverse", nil},
		{"DELETE", "/api/customers/" + cust, nil},
	}
	stands := s.signIn(user{anna.sub, anna.name, []string{api.RightRead, api.RightWrite, api.RightRecords}})
	helper := s.signIn(tom)
	only := s.signIn(user{anna.sub, anna.name, []string{api.RightSales}})
	for _, rt := range routes {
		for _, c := range []*http.Cookie{stands, helper} {
			if w := s.call(c, rt.method, rt.path, rt.body); w.Code != http.StatusForbidden {
				t.Errorf("%s %s without the right: %d", rt.method, rt.path, w.Code)
			}
		}
	}
	for _, rt := range routes {
		if w := s.call(only, rt.method, rt.path, rt.body); w.Code >= 300 {
			t.Errorf("%s %s with imkerei.verkauf alone: %d %s", rt.method, rt.path, w.Code, w.Body.String())
		}
	}
	// IDs of someone else: 404 for the keeper Dieter with the right.
	other := s.sale(s.seller, market(line(s.honey, 1)), http.StatusCreated)
	cust = s.create(s.seller, "/api/customers", map[string]any{"name": "Kundin 2"})
	for _, rt := range []struct{ method, path string }{
		{"GET", "/api/sales/" + other.ID}, {"POST", "/api/sales/" + other.ID + "/reverse"}, {"GET", "/api/customers/" + cust},
		{"GET", "/api/customers/" + cust + "/export"}, {"DELETE", "/api/customers/" + cust}, {"PUT", "/api/sales/products/" + s.honey},
	} {
		var body any
		if rt.method == "PUT" {
			body = map[string]any{"salePriceCents": 1}
		}
		if w := s.call(s.dieterSeller, rt.method, rt.path, body); w.Code != http.StatusNotFound {
			t.Errorf("%s %s of someone else: %d", rt.method, rt.path, w.Code)
		}
	}
	// Writing from another origin is refused.
	if w := s.foreignOrigin(s.seller, "POST", "/api/sales", `{"channel":"MARKET","payment":"CASH","lines":[]}`); w.Code != http.StatusForbidden {
		t.Errorf("cross origin: %d", w.Code)
	}
}

// TestManifestSalesRight: imkerei.verkauf is a right of the module with
// names in de and en, in the role hint imker, never a guest right.
func TestManifestSalesRight(t *testing.T) {
	b, err := os.ReadFile("../../module.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Provides struct {
			Rights      []string                     `json:"rights"`
			GuestRights []string                     `json:"guest_rights"`
			RightNames  map[string]map[string]string `json:"right_names"`
			RoleHints   []struct {
				Role   string   `json:"role"`
				Rights []string `json:"rights"`
			} `json:"role_hints"`
		} `json:"provides"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	p := m.Provides
	if !slices.Contains(p.Rights, api.RightSales) || slices.Contains(p.GuestRights, api.RightSales) {
		t.Errorf("rights %v, guest rights %v", p.Rights, p.GuestRights)
	}
	if n := p.RightNames[api.RightSales]; n["de"] != "Honig verkaufen und Kunden pflegen" || n["en"] != "Sell honey and manage customers" {
		t.Errorf("names %v", n)
	}
	for _, h := range p.RoleHints {
		if (h.Role == "imker") != slices.Contains(h.Rights, api.RightSales) {
			t.Errorf("role hint %s: %v", h.Role, h.Rights)
		}
	}
}

// TestSalesExportErase: the export holds setting, sales and customers;
// /vos/erase takes customers and setting, sales stay with the copy of
// the buyer and are named in retained; /vos/records names the four kinds
// with both periods.
func TestSalesExportErase(t *testing.T) {
	s := newSalesEnv(t)
	mustStatus(t, s.call(s.seller, "PUT", "/api/sales/settings", map[string]any{"commercial": true}), http.StatusOK)
	cust := s.create(s.seller, "/api/customers", map[string]any{"name": "Laden Linde", "email": "linde@example.org"})
	body := market(line(s.honey, 2))
	body["channel"], body["payment"], body["customerId"] = "RESELLER", "TRANSFER", cust
	x := s.sale(s.seller, body, http.StatusCreated)
	mustStatus(t, s.call(s.seller, "POST", "/api/sales/"+x.ID+"/reverse", nil), http.StatusCreated)
	type exportT struct {
		Data struct {
			SalesSettings *struct {
				Commercial bool   `json:"commercial"`
				UpdatedAt  string `json:"updatedAt"`
			} `json:"salesSettings"`
			Sales     []saleT     `json:"sales"`
			Customers []customerT `json:"customers"`
		} `json:"data"`
	}
	w := s.vosCall("GET", "/vos/export?subject="+anna.sub)
	if err := vosconform.Validate(vosconform.Export, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	var ex exportT
	decodeBody(t, w, &ex)
	if ex.Data.SalesSettings == nil || !ex.Data.SalesSettings.Commercial || len(ex.Data.Sales) != 2 || len(ex.Data.Customers) != 1 ||
		ex.Data.Sales[0].RetainUntil != "2036-12-31" || ex.Data.Sales[0].Buyer == nil || len(ex.Data.Sales[0].Lines) != 1 ||
		*ex.Data.Customers[0].Email != "linde@example.org" {
		t.Fatalf("export %s", w.Body.String())
	}

	w = s.vosCall("POST", "/vos/erase?subject="+anna.sub)
	mustStatus(t, w, http.StatusOK)
	if err := vosconform.Validate(vosconform.Erase, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	var erased struct {
		Retained []string `json:"retained"`
	}
	decodeBody(t, w, &erased)
	if !slices.Contains(erased.Retained, "sales") {
		t.Errorf("retained %v", erased.Retained)
	}
	decodeBody(t, s.vosCall("GET", "/vos/export?subject="+anna.sub), &ex)
	if ex.Data.SalesSettings != nil || len(ex.Data.Customers) != 0 || len(ex.Data.Sales) != 2 || ex.Data.Sales[0].Buyer == nil ||
		ex.Data.Sales[0].Buyer.Name != "Laden Linde" || ex.Data.Sales[0].CustomerID != nil {
		t.Fatalf("after erase %+v", ex.Data)
	}
	if n := s.foreignKeyCheck(); n != 0 {
		t.Errorf("foreign_key_check: %d", n)
	}
	// A second erase answers the same.
	w = s.vosCall("POST", "/vos/erase?subject="+anna.sub)
	mustStatus(t, w, http.StatusOK)

	w = s.vosCall("GET", "/vos/records")
	if err := vosconform.Validate(vosconform.RecordsV2, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Records []struct {
			ID        string `json:"id"`
			Retention struct {
				De string `json:"de"`
				En string `json:"en"`
			} `json:"retention"`
		} `json:"records"`
	}
	decodeBody(t, w, &rec)
	kinds := map[string]bool{}
	for _, r := range rec.Records {
		kinds[r.ID] = true
		if r.ID == "sales" || r.ID == "sales.buyer" {
			if !strings.Contains(r.Retention.De, "3 Jahre") || !strings.Contains(r.Retention.De, "10 Jahre") ||
				!strings.Contains(r.Retention.En, "3 years") || !strings.Contains(r.Retention.En, "10 years") {
				t.Errorf("%s: retention %+v", r.ID, r.Retention)
			}
		}
	}
	for _, id := range []string{"sales", "sales.buyer", "customers", "sales_settings"} {
		if !kinds[id] {
			t.Errorf("record %s missing", id)
		}
	}
}

// TestSalesConformance: with sales kept after /vos/erase the module
// passes the checks of the contract, retained naming sales.
func TestSalesConformance(t *testing.T) {
	s := newSalesEnv(t)
	cust := s.create(s.seller, "/api/customers", map[string]any{"name": "Laden Linde"})
	body := market(line(s.honey, 1))
	body["channel"], body["payment"], body["customerId"] = "RESELLER", "TRANSFER", cust
	s.sale(s.seller, body, http.StatusCreated)
	opts := s.conformOptions()
	opts.Retained = []string{"sales"}
	opts.RetainedData = map[string][]string{"sales": {"sales"}}
	conformtest.Run(t, s.conformCall(), opts)
}

// TestSalesLogs: the log holds no names, amounts, receipt or lot numbers.
func TestSalesLogs(t *testing.T) {
	s := newSalesEnv(t)
	cust := s.create(s.seller, "/api/customers", map[string]any{"name": "Kundin Wabenglück", "street": "Bienenpfad 9", "email": "wg@example.org",
		"notes": "Stammkundin"})
	body := market(line(s.honey, 3))
	body["channel"], body["payment"], body["customerId"], body["note"] = "RESELLER", "TRANSFER", cust, "Notiz Lindenblüte"
	body["lines"].([]map[string]any)[0]["unitPriceCents"] = 4321
	x := s.sale(s.seller, body, http.StatusCreated)
	s.sale(s.seller, market(line(s.honey, 99)), http.StatusCreated)
	mustStatus(t, s.call(s.seller, "POST", "/api/sales/"+x.ID+"/reverse", nil), http.StatusCreated)
	mustStatus(t, s.call(s.seller, "POST", "/api/sales/"+x.ID+"/reverse", nil), http.StatusConflict)
	mustStatus(t, s.call(s.seller, "PUT", "/api/sales/products/"+s.honey, map[string]any{"salePriceCents": 8765}), http.StatusOK)
	for _, path := range []string{"/api/sales", "/api/sales/" + x.ID, "/api/sales/trace?lot=" + s.lotNumber, "/api/sales/csv",
		"/api/customers/" + cust + "/export", "/api/sales/products"} {
		mustStatus(t, s.call(s.seller, "GET", path, nil), http.StatusOK)
	}
	mustStatus(t, s.call(s.seller, "PATCH", "/api/customers/"+cust, map[string]any{"name": "Kundin\u202eWabenglück"}), http.StatusBadRequest)
	mustStatus(t, s.call(s.seller, "DELETE", "/api/customers/"+cust, nil), http.StatusOK)
	s.vosExport(anna.sub)
	s.vosCall("POST", "/vos/erase?subject="+anna.sub)
	logs := s.logs.String()
	if !strings.Contains(logs, "/api/sales/{id}/reverse") {
		t.Fatalf("no log lines: %s", logs)
	}
	for _, word := range []string{"Wabenglück", "Bienenpfad", "wg@example.org", "Stammkundin", "Lindenblüte", "4321", "8765", "B2026",
		s.lotNumber, "Anna Imkerin", anna.sub, x.ID, cust} {
		if strings.Contains(logs, word) {
			t.Errorf("the log holds %q", word)
		}
	}
}
