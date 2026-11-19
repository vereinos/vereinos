package api_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

type datevAccountsT struct {
	Cash      string `json:"cash"`
	Bank      string `json:"bank"`
	Revenue0  string `json:"revenue0"`
	Revenue7  string `json:"revenue7"`
	Revenue19 string `json:"revenue19"`
}

type datevSettingsT struct {
	Chart         string         `json:"chart"`
	Accounts      datevAccountsT `json:"accounts"`
	Defaults      datevAccountsT `json:"defaults"`
	AdvisorNumber *int           `json:"advisorNumber"`
	ClientNumber  *int           `json:"clientNumber"`
	Confirmed     bool           `json:"confirmed"`
	UpdatedAt     *string        `json:"updatedAt"`
}

var (
	skr03 = datevAccountsT{"1000", "1200", "8192", "8300", "8400"}
	skr04 = datevAccountsT{"1600", "1800", "4184", "4300", "4400"}
)

func (s *salesEnv) putDatev(body map[string]any, status int) datevSettingsT {
	s.t.Helper()
	w := s.call(s.seller, "PUT", "/api/sales/datev/settings", body)
	mustStatus(s.t, w, status)
	var x datevSettingsT
	if status == http.StatusOK {
		decodeBody(s.t, w, &x)
	}
	return x
}

// TestDatevSettings: without own settings SKR03 with its defaults,
// unconfirmed; own accounts are kept, a new chart puts them back to its
// defaults and takes back the confirmation; wrong values are 400.
func TestDatevSettings(t *testing.T) {
	s := newSalesEnv(t)
	var x datevSettingsT
	s.get("/api/sales/datev/settings", &x)
	if x.Chart != "SKR03" || x.Accounts != skr03 || x.Defaults != skr03 || x.Confirmed || x.UpdatedAt != nil || x.AdvisorNumber != nil {
		t.Fatalf("defaults %+v", x)
	}
	own := map[string]any{"cash": "1001", "bank": "1210", "revenue0": "8195", "revenue7": "8300", "revenue19": "8400"}
	x = s.putDatev(map[string]any{"chart": "SKR03", "accounts": own, "advisorNumber": 1001, "clientNumber": 99999, "confirmed": true},
		http.StatusOK)
	if x.Accounts != (datevAccountsT{"1001", "1210", "8195", "8300", "8400"}) || x.Defaults != skr03 || !x.Confirmed ||
		*x.AdvisorNumber != 1001 || *x.ClientNumber != 99999 || x.UpdatedAt == nil {
		t.Fatalf("own %+v", x)
	}
	// Accounts missing keep theirs; numbers missing are cleared.
	x = s.putDatev(map[string]any{"chart": "SKR03", "confirmed": true}, http.StatusOK)
	if x.Accounts.Cash != "1001" || x.AdvisorNumber != nil || x.ClientNumber != nil {
		t.Fatalf("partial %+v", x)
	}
	x = s.putDatev(map[string]any{"chart": "SKR04", "accounts": own, "clientNumber": 7, "confirmed": true}, http.StatusOK)
	if x.Chart != "SKR04" || x.Accounts != skr04 || x.Defaults != skr04 || x.Confirmed || *x.ClientNumber != 7 {
		t.Fatalf("chart change %+v", x)
	}
	for name, body := range map[string]map[string]any{
		"no chart":         {"confirmed": true},
		"no confirmed":     {"chart": "SKR04"},
		"unknown chart":    {"chart": "SKR49", "confirmed": false},
		"three digits":     {"chart": "SKR04", "confirmed": true, "accounts": map[string]any{"cash": "160"}},
		"five digits":      {"chart": "SKR04", "confirmed": true, "accounts": map[string]any{"bank": "18000"}},
		"letters":          {"chart": "SKR04", "confirmed": true, "accounts": map[string]any{"revenue7": "43a0"}},
		"same as cash":     {"chart": "SKR04", "confirmed": true, "accounts": map[string]any{"revenue19": "1600"}},
		"advisor too low":  {"chart": "SKR04", "confirmed": true, "advisorNumber": 1000},
		"advisor too high": {"chart": "SKR04", "confirmed": true, "advisorNumber": 10000000},
		"client 0":         {"chart": "SKR04", "confirmed": true, "clientNumber": 0},
		"client too high":  {"chart": "SKR04", "confirmed": true, "clientNumber": 100000},
		"client fraction":  {"chart": "SKR04", "confirmed": true, "clientNumber": 1.5},
	} {
		if w := s.call(s.seller, "PUT", "/api/sales/datev/settings", body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	// Dieter has his own settings.
	var d datevSettingsT
	w := s.call(s.dieterSeller, "GET", "/api/sales/datev/settings", nil)
	mustStatus(t, w, http.StatusOK)
	decodeBody(t, w, &d)
	if d.Chart != "SKR03" || d.UpdatedAt != nil {
		t.Errorf("Dieter %+v", d)
	}
}

const datevPeriod = "?from=2026-01-01T00:00:00.000Z&to=2026-10-31T22:59:59.999Z"

// datevLines returns the lines of the file, checking its headers.
func (s *salesEnv) datevLines(query string, skipped string) []string {
	s.t.Helper()
	w := s.call(s.seller, "GET", "/api/sales/datev"+query, nil)
	mustStatus(s.t, w, http.StatusOK)
	h := w.Header()
	if h.Get("Content-Type") != "text/csv; charset=windows-1252" || h.Get("X-Imkerei-Skipped") != skipped ||
		h.Get("Content-Disposition") != `attachment; filename="EXTF_Buchungsstapel_2026-01-01_2026-10-31.csv"` ||
		h.Get("Cache-Control") != "no-store" {
		s.t.Fatalf("headers %v", h)
	}
	return strings.Split(strings.TrimSuffix(w.Body.String(), "\r\n"), "\r\n")
}

// TestSalesDatev: a sale per payment, a mixed one, a gift and a reversal
// give a file with a booking per sale and rate, the reversal as credit,
// without the gift (counted in the header) and without the sales of
// someone else.
func TestSalesDatev(t *testing.T) {
	s := newSalesEnv(t)
	cust := s.create(s.seller, "/api/customers", map[string]any{"name": "Laden Linde"})
	cash := s.sale(s.seller, market(line(s.honey, 2)), http.StatusCreated)
	card := market(line(s.candle, 1))
	card["payment"] = "CARD"
	s.sale(s.seller, card, http.StatusCreated)
	mixed := market(line(s.honey, 1), line(s.candle, 2))
	mixed["channel"], mixed["payment"], mixed["customerId"] = "RESELLER", "TRANSFER", cust
	s.sale(s.seller, mixed, http.StatusCreated)
	gift := market(line(s.honey, 1))
	gift["channel"], gift["payment"] = "GIFT", "NONE"
	s.sale(s.seller, gift, http.StatusCreated)
	mustStatus(t, s.call(s.seller, "POST", "/api/sales/"+cash.ID+"/reverse", nil), http.StatusCreated)
	dieterItem := s.create(s.dieterSeller, "/api/inventory/items", map[string]any{"name": "Wachs", "category": "OTHER", "unit": "pcs"})
	mustStatus(t, s.call(s.dieterSeller, "PUT", "/api/sales/products/"+dieterItem, map[string]any{"salePriceCents": 999, "vatRateBp": 1900}),
		http.StatusOK)
	s.sale(s.dieterSeller, market(line(dieterItem, 1)), http.StatusCreated)

	lines := s.datevLines(datevPeriod, "1")
	if !strings.HasPrefix(lines[0], `"EXTF";700;21;"Buchungsstapel";13;20261026`) {
		t.Errorf("header %s", lines[0])
	}
	h := strings.Split(lines[0], ";")
	if len(h) != 31 || h[10] != "" || h[11] != "" || h[12] != "20260101" || h[14] != "20260101" || h[15] != "20261031" || h[26] != `"03"` {
		t.Errorf("header fields %q", h)
	}
	var got []string
	for _, l := range lines[2:] {
		f := strings.Split(l, ";")
		if len(f) != 125 {
			t.Errorf("%d fields: %s", len(f), l)
		}
		got = append(got, strings.Join([]string{f[0], f[1], f[6], f[7], f[9], f[10], f[13]}, " "))
	}
	want := []string{
		`13,00 "S" 1000 8300 2610 "B2026-00001" "Verkauf B2026-00001"`,
		`4,00 "S" 1200 8400 2610 "B2026-00002" "Verkauf B2026-00002"`,
		`6,50 "S" 1200 8300 2610 "B2026-00003" "Verkauf B2026-00003"`,
		`8,00 "S" 1200 8400 2610 "B2026-00003" "Verkauf B2026-00003"`,
		`13,00 "H" 1000 8300 2610 "B2026-00005" "Storno B2026-00005 zu B2026-00001"`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("bookings\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	body := strings.Join(lines, "\n")
	if strings.Contains(body, "Linde") || strings.Contains(body, "B2026-00004") || strings.Contains(body, "9,99") {
		t.Error("file holds a buyer, the gift or a sale of Dieter")
	}
	if utf8.ValidString(body) {
		t.Error("file is UTF-8, not Windows-1252")
	}

	// SKR04 and the numbers of the tax office.
	s.putDatev(map[string]any{"chart": "SKR04", "advisorNumber": 4711, "clientNumber": 12, "confirmed": true}, http.StatusOK)
	lines = s.datevLines(datevPeriod, "1")
	h = strings.Split(lines[0], ";")
	if h[10] != "4711" || h[11] != "12" || h[26] != `"04"` {
		t.Errorf("header %q", h)
	}
	if f := strings.Split(lines[2], ";"); f[6] != "1600" || f[7] != "4300" {
		t.Errorf("SKR04 booking %s", lines[2])
	}

	for name, query := range map[string]string{
		"over a new year":    "?from=2025-12-31T00:00:00.000Z&to=2026-01-02T00:00:00.000Z",
		"from after to":      "?from=2026-10-26T00:00:00.000Z&to=2026-10-01T00:00:00.000Z",
		"without a period":   "",
		"not a date":         "?from=gestern&to=2026-10-01T00:00:00.000Z",
		"local new year eve": "?from=2026-06-01T00:00:00.000Z&to=2026-12-31T23:30:00.000Z",
	} {
		if w := s.call(s.seller, "GET", "/api/sales/datev"+query, nil); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
}

// TestSalesDatevRates: a tax rate without account is 400 with its
// receipt number.
func TestSalesDatevRates(t *testing.T) {
	s := newSalesEnv(t)
	mustStatus(t, s.call(s.seller, "PUT", "/api/sales/products/"+s.candle, map[string]any{"salePriceCents": 400, "vatRateBp": 1000}),
		http.StatusOK)
	s.sale(s.seller, market(line(s.honey, 1)), http.StatusCreated)
	s.sale(s.seller, market(line(s.candle, 1)), http.StatusCreated)
	w := s.call(s.seller, "GET", "/api/sales/datev"+datevPeriod, nil)
	mustStatus(t, w, http.StatusBadRequest)
	var out struct {
		Message  string   `json:"message"`
		Receipts []string `json:"receipts"`
	}
	decodeBody(t, w, &out)
	if !slices.Equal(out.Receipts, []string{"B2026-00002"}) || !strings.Contains(out.Message, "B2026-00002") {
		t.Errorf("body %s", w.Body.String())
	}
}

// TestDatevExportErase: /vos/export holds the DATEV settings (the new
// chart took back the confirmation), /vos/erase
// deletes them, /vos/records names them.
func TestDatevExportErase(t *testing.T) {
	s := newSalesEnv(t)
	s.putDatev(map[string]any{"chart": "SKR04", "advisorNumber": 4711, "clientNumber": 12, "confirmed": true}, http.StatusOK)
	type exportT struct {
		Data struct {
			DatevSettings *datevSettingsT `json:"datevSettings"`
		} `json:"data"`
	}
	var ex exportT
	decodeBody(t, s.vosCall("GET", "/vos/export?subject="+anna.sub), &ex)
	if d := ex.Data.DatevSettings; d == nil || d.Chart != "SKR04" || d.Accounts != skr04 || *d.AdvisorNumber != 4711 || *d.ClientNumber != 12 ||
		d.Confirmed {
		t.Fatalf("export %+v", ex.Data.DatevSettings)
	}
	var other exportT
	decodeBody(t, s.vosCall("GET", "/vos/export?subject="+dieter.sub), &other)
	if other.Data.DatevSettings != nil {
		t.Errorf("Dieter's export %+v", other.Data.DatevSettings)
	}
	mustStatus(t, s.vosCall("POST", "/vos/erase?subject="+anna.sub), http.StatusOK)
	ex = exportT{}
	decodeBody(t, s.vosCall("GET", "/vos/export?subject="+anna.sub), &ex)
	if ex.Data.DatevSettings != nil {
		t.Errorf("after erase %+v", ex.Data.DatevSettings)
	}
	var rec struct {
		Records []struct {
			ID string `json:"id"`
		} `json:"records"`
	}
	decodeBody(t, s.vosCall("GET", "/vos/records"), &rec)
	if !slices.ContainsFunc(rec.Records, func(r struct {
		ID string `json:"id"`
	}) bool {
		return r.ID == "datev_settings"
	}) {
		t.Error("record datev_settings missing")
	}
}
