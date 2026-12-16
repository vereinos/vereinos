package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
)

// TestMeRights: GET /api/me answers a session with any of the rights of
// the module that open a part of the UI, and 403 without one.
func TestMeRights(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		name   string
		rights []string
		status int
	}{
		{"sales only", []string{api.RightSales}, http.StatusOK},
		{"help only", []string{api.RightHelp}, http.StatusOK},
		{"read only", []string{api.RightRead}, http.StatusOK},
		{"records only", []string{api.RightRecords}, http.StatusForbidden},
		{"none", []string{}, http.StatusForbidden},
	} {
		c := e.signIn(user{"sub-me-" + tc.name, "Me", tc.rights})
		if w := e.call(c, "GET", "/api/me", nil); w.Code != tc.status {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
	}
	if w := e.call(nil, "GET", "/api/me", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("without session: %d", w.Code)
	}
	c := e.signIn(user{"sub-me-acc", "Me", []string{api.RightSales}})
	r := httptest.NewRequest("GET", "/api/me", nil)
	r.AddCookie(c)
	r.Header.Set(api.HeaderAccount, "someone-else")
	if w := e.do(r); w.Code != http.StatusPreconditionFailed {
		t.Errorf("other account: %d", w.Code)
	}
}

// TestSaleClientIDLate: a sale of the offline queue sent again 20 days
// later finds the sale written then; other content under its clientId is
// 409; a new sale dated 15 days back is still refused.
func TestSaleClientIDLate(t *testing.T) {
	s := newSalesEnv(t)
	const client = "0b6c3c1e-2f3a-4d5e-8f9a-0b1c2d3e4f5a"
	body := market(line(s.honey, 1))
	body["clientId"] = client
	body["date"] = "2026-10-26T09:00:00.000Z"
	first := s.sale(s.seller, body, http.StatusCreated)

	s.now = s.now.AddDate(0, 0, 20)
	s.seller = s.signIn(user{anna.sub, anna.name, sellerRights})
	again := s.sale(s.seller, body, http.StatusOK)
	if again.ID != first.ID || again.ReceiptNumber != first.ReceiptNumber {
		t.Errorf("repeat %+v, first %+v", again, first)
	}
	body["lines"] = []map[string]any{line(s.honey, 2)}
	mustStatus(t, s.call(s.seller, "POST", "/api/sales", body), http.StatusConflict)

	fresh := market(line(s.honey, 1))
	fresh["date"] = s.now.AddDate(0, 0, -15).Format(time.RFC3339)
	mustStatus(t, s.call(s.seller, "POST", "/api/sales", fresh), http.StatusBadRequest)
	if left := s.lotLeft(); left != 9 {
		t.Errorf("lot left %v", left)
	}
}

// TestSalesListPeriod: without from the list goes back 365 days; it holds
// at most 1000 sales and says so; the CSV covers at most 366 days.
func TestSalesListPeriod(t *testing.T) {
	s := newSalesEnv(t)
	first := s.sale(s.seller, market(line(s.candle, 1)), http.StatusCreated)
	count := func() (int, string) {
		t.Helper()
		w := s.call(s.seller, "GET", "/api/sales", nil)
		mustStatus(t, w, http.StatusOK)
		var list []saleT
		decodeBody(t, w, &list)
		return len(list), w.Header().Get(api.HeaderTruncated)
	}
	start := s.now
	s.now = start.AddDate(0, 0, 365)
	s.seller = s.signIn(user{anna.sub, anna.name, sellerRights})
	if n, _ := count(); n != 1 {
		t.Errorf("after 365 days: %d", n)
	}
	s.now = start.AddDate(0, 0, 366)
	s.seller = s.signIn(user{anna.sub, anna.name, sellerRights})
	if n, _ := count(); n != 0 {
		t.Errorf("after 366 days: %d", n)
	}
	// A period sent still reaches it.
	var list []saleT
	s.get("/api/sales?from=2026-10-01T00:00:00.000Z&to=2026-10-31T00:00:00.000Z", &list)
	if len(list) != 1 || list[0].ID != first.ID {
		t.Errorf("period: %+v", list)
	}

	for range 1000 {
		s.sale(s.seller, market(line(s.candle, 1)), http.StatusCreated)
	}
	if n, trunc := count(); n != 1000 || trunc != "" {
		t.Errorf("1000 sales: %d, truncated %q", n, trunc)
	}
	newest := s.sale(s.seller, market(line(s.candle, 1)), http.StatusCreated)
	w := s.call(s.seller, "GET", "/api/sales", nil)
	mustStatus(t, w, http.StatusOK)
	decodeBody(t, w, &list)
	if len(list) != 1000 || w.Header().Get(api.HeaderTruncated) != "1" || list[0].ID != newest.ID {
		t.Errorf("1001 sales: %d, truncated %q", len(list), w.Header().Get(api.HeaderTruncated))
	}

	for _, tc := range []struct {
		query  string
		status int
	}{
		{"", http.StatusOK},
		{"?from=2026-01-01T00:00:00.000Z&to=2027-01-01T12:00:00.000Z", http.StatusOK},
		{"?from=2026-01-01T00:00:00.000Z&to=2027-01-02T12:00:00.000Z", http.StatusBadRequest},
		{"?from=2020-01-01T00:00:00.000Z", http.StatusBadRequest},
	} {
		if w := s.call(s.seller, "GET", "/api/sales/csv"+tc.query, nil); w.Code != tc.status {
			t.Errorf("csv%s: %d %s", tc.query, w.Code, w.Body.String())
		}
	}
}

type salesSumT struct {
	Count      int   `json:"count"`
	GrossCents int64 `json:"grossCents"`
	VatCents   int64 `json:"vatCents"`
}

type summaryT struct {
	Year      int `json:"year"`
	Reversals int `json:"reversals"`
	Months    []struct {
		Month int `json:"month"`
		salesSumT
	} `json:"months"`
	Channels []struct {
		Channel string `json:"channel"`
		salesSumT
	} `json:"channels"`
	Payments []struct {
		Payment string `json:"payment"`
		salesSumT
	} `json:"payments"`
}

// TestSalesSummary: per month, channel and payment the receipts, gross and
// tax of a year in the club time zone; a reversal counts negative; the
// sales of someone else never.
func TestSalesSummary(t *testing.T) {
	s := newSalesEnv(t)
	cust := s.create(s.seller, "/api/customers", map[string]any{"name": "Laden"})
	// 2 jars of honey at 7 %: 1300, tax 85.
	x := s.sale(s.seller, market(line(s.honey, 2)), http.StatusCreated)
	// A jar at 7 % and a candle at 19 % to a reseller: 650 + 400, tax 43 + 64.
	r := market(line(s.honey, 1), line(s.candle, 1))
	r["channel"], r["payment"], r["customerId"], r["date"] = "RESELLER", "TRANSFER", cust, "2026-10-20T10:00:00.000Z"
	s.sale(s.seller, r, http.StatusCreated)
	// Reversed: -1300, tax -85.
	mustStatus(t, s.call(s.seller, "POST", "/api/sales/"+x.ID+"/reverse", nil), http.StatusCreated)
	// Of the evening of December 31st in Berlin, 2027 counts.
	s.now = time.Date(2027, 1, 1, 0, 10, 0, 0, time.UTC)
	s.seller = s.signIn(user{anna.sub, anna.name, sellerRights})
	s.dieterSeller = s.signIn(user{dieter.sub, dieter.name, sellerRights})
	late := market(line(s.candle, 1))
	late["date"] = "2026-12-31T23:30:00.000Z"
	s.sale(s.seller, late, http.StatusCreated)
	s.sale(s.dieterSeller, market(line(s.dieterItemWithPrice(), 1)), http.StatusCreated)

	var got summaryT
	s.get("/api/sales/summary?year=2026", &got)
	if got.Year != 2026 || got.Reversals != 1 || len(got.Months) != 12 {
		t.Fatalf("summary %+v", got)
	}
	for _, m := range got.Months {
		want := salesSumT{}
		if m.Month == 10 {
			want = salesSumT{1, 1050, 107}
		}
		if m.salesSumT != want {
			t.Errorf("month %d: %+v, want %+v", m.Month, m.salesSumT, want)
		}
	}
	type keyed struct {
		key string
		sum salesSumT
	}
	var channels, payments []keyed
	for _, c := range got.Channels {
		channels = append(channels, keyed{c.Channel, c.salesSumT})
	}
	for _, p := range got.Payments {
		payments = append(payments, keyed{p.Payment, p.salesSumT})
	}
	wantChannels := []keyed{{"MARKET", salesSumT{0, 0, 0}}, {"RESELLER", salesSumT{1, 1050, 107}}}
	wantPayments := []keyed{{"CASH", salesSumT{0, 0, 0}}, {"TRANSFER", salesSumT{1, 1050, 107}}}
	if !equalKeyed(channels, wantChannels) || !equalKeyed(payments, wantPayments) {
		t.Errorf("channels %+v\npayments %+v", channels, payments)
	}

	s.get("/api/sales/summary?year=2027", &got)
	if got.Months[0].salesSumT != (salesSumT{1, 400, 64}) || got.Reversals != 0 {
		t.Errorf("2027: %+v", got)
	}
	// Dieter sees only his own sale.
	w := s.call(s.dieterSeller, "GET", "/api/sales/summary?year=2026", nil)
	mustStatus(t, w, http.StatusOK)
	decodeBody(t, w, &got)
	if len(got.Channels) != 0 {
		t.Errorf("summary of someone else: %+v", got)
	}
	for _, q := range []string{"?year=abc", "?year=1999", "?year=99999"} {
		mustStatus(t, s.call(s.seller, "GET", "/api/sales/summary"+q, nil), http.StatusBadRequest)
	}
	for _, c := range []*http.Cookie{s.signIn(anna), s.signIn(tom)} {
		mustStatus(t, s.call(c, "GET", "/api/sales/summary?year=2026", nil), http.StatusForbidden)
	}
}

func equalKeyed[T comparable](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// dieterItemWithPrice is an item of Dieter with a price, sold in 2027.
func (s *salesEnv) dieterItemWithPrice() string {
	s.t.Helper()
	id := s.create(s.dieterSeller, "/api/inventory/items", map[string]any{"name": "Dieters Kerze", "category": "OTHER", "unit": "pcs"})
	mustStatus(s.t, s.call(s.dieterSeller, "PUT", "/api/sales/products/"+id, map[string]any{"salePriceCents": 300}), http.StatusOK)
	return id
}
