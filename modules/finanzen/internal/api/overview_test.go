package api

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
	"github.com/vereinos/vereinos/modules/finanzen/internal/limits"
	"github.com/vereinos/vereinos/modules/finanzen/internal/printout"
)

// overviewBooks are newBooks with an income on the cash box, an expense
// on the bank account with the cost centre, a transfer and a WGB
// category named like a script.
type overviewBooks struct {
	books
	script string
}

func newOverviewBooks(t *testing.T) overviewBooks {
	t.Helper()
	b := overviewBooks{books: newBooks(t)}
	w := b.do(b.kasse, "POST", "/api/categories", map[string]any{"key": "theke", "name_de": "<script>alert(1)</script>", "direction": "IN",
		"default_area": "WGB", "taxable_turnover": true})
	mustStatus(t, w, http.StatusCreated)
	b.script = decodeBody[struct {
		ID string `json:"id"`
	}](t, w).ID
	b.book(map[string]any{"kind": "IN", "account_id": b.cash.ID, "booked_on": "2026-03-01", "text": "Max Mustermann Spende",
		"lines": []map[string]any{{"area": "IDEELL", "category_id": b.cat.in, "amount_cents": 734591},
			{"area": "WGB", "category_id": b.script, "amount_cents": 4_000_000}}})
	b.book(map[string]any{"kind": "OUT", "account_id": b.bank.ID, "booked_on": "2026-03-02", "text": "Erika Musterfrau Versicherung",
		"lines": []map[string]any{{"area": "IDEELL", "category_id": b.cat.out, "cost_center_id": b.cat.cc, "amount_cents": 618273}}})
	b.book(b.transfer(b.cash.ID, b.bank.ID, "2026-03-03", 555444))
	return b
}

// overviewJSON is the part of GET /api/years/{year}/overview these tests
// read besides TestOverviewRoute.
type overviewJSON struct {
	Chain struct {
		BrokenAt *int `json:"broken_at"`
	} `json:"chain"`
	Totals struct {
		In  int64 `json:"in_cents"`
		Out int64 `json:"out_cents"`
	} `json:"totals"`
}

func keys(t *testing.T, v any) []string {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("no object: %v", v)
	}
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func sorted(s ...string) []string {
	slices.Sort(s)
	return s
}

// TestOverviewRoute: rights, years and exactly the fields of the
// interface for F2b, areas always four in fixed order (AK 2).
func TestOverviewRoute(t *testing.T) {
	b := newOverviewBooks(t)
	w := b.do(b.kasse, "GET", "/api/years/2026/overview", nil)
	mustStatus(t, w, http.StatusOK)
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	first := func(field string) any {
		list, ok := body[field].([]any)
		if !ok || len(list) == 0 {
			t.Fatalf("%s: %v", field, body[field])
		}
		return list[0]
	}
	for _, tc := range []struct {
		name string
		v    any
		want []string
	}{
		{"top", body, sorted("year", "state", "as_of", "chain", "accounts", "areas", "categories", "cost_centers", "totals", "transfers_cents", "lights", "notes", "audit", "carry_corrections", "budget")},
		{"chain", body["chain"], sorted("head", "count", "broken_at")},
		{"account", first("accounts"), sorted("id", "code", "name", "kind", "opening_cents", "opening_missing", "in_cents", "out_cents", "closing_cents")},
		{"area", first("areas"), sorted("area", "in_cents", "out_cents", "surplus_cents")},
		{"category", first("categories"), sorted("area", "category_id", "key", "name_de", "name_en", "in_cents", "out_cents")},
		{"cost centre", first("cost_centers"), sorted("cost_center_id", "name", "in_cents", "out_cents")},
		{"totals", body["totals"], sorted("in_cents", "out_cents", "surplus_cents")},
		{"light", first("lights"), sorted("key", "state", "reason", "basis_cents", "limit_cents", "law", "limits_year")},
	} {
		if got := keys(t, tc.v); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}

	var o struct {
		Year  int    `json:"year"`
		State string `json:"state"`
		AsOf  string `json:"as_of"`
		Chain struct {
			Head     string `json:"head"`
			Count    int    `json:"count"`
			BrokenAt *int   `json:"broken_at"`
		} `json:"chain"`
		Areas []struct {
			Area string `json:"area"`
			In   int64  `json:"in_cents"`
		} `json:"areas"`
		CostCenters []struct {
			ID  *string `json:"cost_center_id"`
			Out int64   `json:"out_cents"`
		} `json:"cost_centers"`
		Transfers int64 `json:"transfers_cents"`
		Lights    []struct {
			Key    string  `json:"key"`
			State  string  `json:"state"`
			Reason *string `json:"reason"`
			Basis  int64   `json:"basis_cents"`
			Limit  *int64  `json:"limit_cents"`
			Law    string  `json:"law"`
			Year   *int    `json:"limits_year"`
		} `json:"lights"`
		Notes []string `json:"notes"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &o); err != nil {
		t.Fatal(err)
	}
	chain, err := b.store.VerifyChain(t.Context(), 2026)
	if err != nil {
		t.Fatal(err)
	}
	areas := []string{}
	for _, a := range o.Areas {
		areas = append(areas, a.Area)
	}
	if o.Year != 2026 || o.State != "OPEN" || o.AsOf != "2026-11-25" || o.Chain.Head != chain.Head || o.Chain.Count != 4 || o.Chain.BrokenAt != nil ||
		!reflect.DeepEqual(areas, []string{"IDEELL", "VV", "ZB", "WGB"}) || o.Areas[3].In != 4_000_000 || o.Transfers != 555444 ||
		len(o.CostCenters) != 2 || o.CostCenters[0].ID == nil || *o.CostCenters[0].ID != b.cat.cc || o.CostCenters[0].Out != 618273 ||
		!reflect.DeepEqual(o.Notes, []string{"no_tax_advice", "no_depreciation", "vat_not_in_module"}) {
		t.Fatalf("%s", w.Body.String())
	}
	lights := map[string]string{}
	for _, l := range o.Lights {
		lights[l.Key] = l.State
	}
	if !reflect.DeepEqual(lights, map[string]string{"wgb": "yellow", "sport_events": "off", "small_business_prior": "grey",
		"small_business_current": "yellow", "timely_use": "green"}) || o.Lights[0].Law != "§ 64 Abs. 3 AO" || *o.Lights[0].Limit != 5_000_000 ||
		*o.Lights[0].Year != 2026 || o.Lights[0].Basis != 4_000_000 || *o.Lights[2].Reason != "prior_year_missing" {
		t.Fatalf("lights %s", w.Body.String())
	}

	reader := b.signIn("sub-leser", RightRead)
	other := b.signIn("sub-other", RightBook)
	for _, route := range []string{"overview", "report", "overview.csv", "overview.html"} {
		mustStatus(t, b.do(reader, "GET", "/api/years/2026/"+route, nil), http.StatusOK)
		wantError(t, b.do(other, "GET", "/api/years/2026/"+route, nil), http.StatusForbidden, "forbidden")
		wantError(t, b.do(nil, "GET", "/api/years/2026/"+route, nil), http.StatusUnauthorized, "unauthorized")
		wantError(t, b.do(reader, "GET", "/api/years/1999/"+route, nil), http.StatusBadRequest, "invalid")
		wantError(t, b.do(reader, "GET", "/api/years/26/"+route, nil), http.StatusBadRequest, "invalid")
		wantError(t, b.do(reader, "GET", "/api/years/2030/"+route, nil), http.StatusNotFound, "year_not_found")
	}
}

// TestReportRoute: headers, draft, escaped names, no entry texts or
// document numbers, and a broken chain (AK 4, AK 10).
func TestReportRoute(t *testing.T) {
	b := newOverviewBooks(t)
	w := b.do(b.kasse, "GET", "/api/years/2026/report", nil)
	mustStatus(t, w, http.StatusOK)
	h := w.Header()
	for k, v := range map[string]string{"Content-Type": "text/html; charset=utf-8", "Content-Security-Policy": printout.CSP,
		"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer"} {
		if h.Get(k) != v {
			t.Errorf("%s: %q", k, h.Get(k))
		}
	}
	if !strings.HasPrefix(printout.CSP, "default-src 'none'; style-src 'sha256-") {
		t.Fatal(printout.CSP)
	}
	page := w.Body.String()
	for _, want := range []string{"Entwurf", "&lt;script&gt;alert(1)&lt;/script&gt;", printout.NoTaxAdvice, "Kette vollständig", "Kassenbericht 2026"} {
		if !strings.Contains(page, want) {
			t.Errorf("lacks %q", want)
		}
	}
	for _, never := range []string{"<script>", "Mustermann", "Musterfrau", "Spende", "K1-2026", "B1-2026", "Einnahmen 2025"} {
		if strings.Contains(page, never) {
			t.Errorf("holds %q", never)
		}
	}
	b.exec(`DROP TRIGGER entries_immutable`)
	b.exec(`UPDATE entries SET amount_cents = 1 WHERE chain_seq = 2`)
	if page := b.do(b.kasse, "GET", "/api/years/2026/report", nil).Body.String(); !strings.Contains(page, "Kette unterbrochen bei Nr. 2") {
		t.Fatal("broken chain not shown")
	}
	o := decodeBody[overviewJSON](t, b.do(b.kasse, "GET", "/api/years/2026/overview", nil))
	if o.Chain.BrokenAt == nil || *o.Chain.BrokenAt != 2 {
		t.Fatalf("%+v", o)
	}
}

// TestOverviewCSVRoute: headers and the lines of the sums agree with the
// overview, accounts with opening and closing balance (F1d AK 11, F1d-ii
// AK 6).
func TestOverviewCSVRoute(t *testing.T) {
	b := newOverviewBooks(t)
	w := b.do(b.kasse, "GET", "/api/years/2026/overview.csv", nil)
	mustStatus(t, w, http.StatusOK)
	h := w.Header()
	for k, v := range map[string]string{"Content-Type": "text/csv; charset=utf-8", "Content-Disposition": `attachment; filename=jahresuebersicht-2026.csv`,
		"Content-Security-Policy": "default-src 'none'", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff"} {
		if h.Get(k) != v {
			t.Errorf("%s: %q", k, h.Get(k))
		}
	}
	file := w.Body.String()
	// 7.345,91 + 40.000,00 income, 6.182,73 expense.
	for _, line := range []string{
		"\uFEFFAbschnitt;Bereich;Schlüssel;Name;Einnahmen;Ausgaben;Überschuss;Anfangsbestand;Endbestand\r\n",
		"Summe;;;Einnahmen-Überschuss-Rechnung;47345,91;6182,73;41163,18;;\r\n",
		"Bereich;WGB;;Wirtschaftlicher Geschäftsbetrieb;40000,00;0,00;40000,00;;\r\n",
		"Bereich;IDEELL;;Ideeller Bereich;7345,91;6182,73;1163,18;;\r\n",
		"Kategorie;WGB;theke;<script>alert(1)</script>;40000,00;0,00;40000,00;;\r\n",
		"Konto;;K1;Barkasse;47345,91;5554,44;41791,47;100000,00;141791,47\r\n",
		"Konto;;B1;Girokonto;5554,44;6182,73;-628,29;0,00;-628,29\r\n",
	} {
		if !strings.Contains(file, line) {
			t.Errorf("lacks %q in\n%s", line, file)
		}
	}
	o := decodeBody[overviewJSON](t, b.do(b.kasse, "GET", "/api/years/2026/overview", nil))
	if o.Totals.In != 4_734_591 || o.Totals.Out != 618_273 {
		t.Fatalf("%+v", o)
	}
	for _, never := range []string{"Mustermann", "Musterfrau", "K1-2026"} {
		if strings.Contains(file, never) {
			t.Errorf("holds %q", never)
		}
	}
}

// TestOverviewLogs: the log of the four routes holds no amounts, names
// or heads of the chain (F1d AK 12, F1d-ii AK 8).
func TestOverviewLogs(t *testing.T) {
	b := newOverviewBooks(t)
	for _, route := range []string{"overview", "report", "overview.csv", "overview.html"} {
		mustStatus(t, b.do(b.kasse, "GET", "/api/years/2026/"+route, nil), http.StatusOK)
	}
	chain, err := b.store.VerifyChain(t.Context(), 2026)
	if err != nil {
		t.Fatal(err)
	}
	logs := b.logs.String()
	for _, secret := range []string{"7345", "6182", "5554", "4734", "40000", "Mustermann", "Musterfrau", "Barkasse", "Girokonto", "Sommerfest",
		"script", "Kategorie", chain.Head, chain.Head[:12], "sub-kasse"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
	for _, route := range []string{"/api/years/{year}/overview", "/api/years/{year}/report", "/api/years/{year}/overview.csv",
		"/api/years/{year}/overview.html"} {
		if !strings.Contains(logs, `"route":"`+route+`"`) {
			t.Errorf("log lacks %s", route)
		}
	}
}

// TestOverviewPageRoute: headers and style hash, the page is the one of
// the store's overview with the lights of the JSON, escaped names, no
// entry texts or document numbers, and a broken chain (F1d-ii AK 1, 2,
// 4, 5).
func TestOverviewPageRoute(t *testing.T) {
	b := newOverviewBooks(t)
	w := b.do(b.kasse, "POST", "/api/cost-centers", map[string]any{"name": "<script>alert(2)</script>"})
	mustStatus(t, w, http.StatusCreated)
	cc := decodeBody[struct {
		ID string `json:"id"`
	}](t, w).ID
	b.book(map[string]any{"kind": "OUT", "account_id": b.bank.ID, "booked_on": "2026-03-04", "text": "Hans Beispiel Auslage",
		"lines": []map[string]any{{"area": "WGB", "category_id": b.cat.out, "cost_center_id": cc, "amount_cents": 12_345}}})

	w = b.do(b.kasse, "GET", "/api/years/2026/overview.html", nil)
	mustStatus(t, w, http.StatusOK)
	h := w.Header()
	for k, v := range map[string]string{"Content-Type": "text/html; charset=utf-8", "Content-Security-Policy": printout.CSP,
		"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer"} {
		if h.Get(k) != v {
			t.Errorf("%s: %q", k, h.Get(k))
		}
	}
	page := w.Body.String()
	style := page[strings.Index(page, "<style>")+len("<style>") : strings.Index(page, "</style>")]
	sum := sha256.Sum256([]byte(style))
	if printout.CSP != "default-src 'none'; style-src 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'" {
		t.Fatal("style hash")
	}

	var view struct {
		Lights []limits.Light `json:"lights"`
	}
	if err := json.Unmarshal(b.do(b.kasse, "GET", "/api/years/2026/overview", nil).Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	o, err := b.store.Overview(t.Context(), 2026)
	if err != nil {
		t.Fatal(err)
	}
	want, err := printout.OverviewPage(o, view.Lights, fakecore.ClubName)
	if err != nil {
		t.Fatal(err)
	}
	if page != string(want) {
		t.Fatalf("page differs from the overview with the lights of the JSON:\n%s", page)
	}
	if len(view.Lights) != 5 || !strings.Contains(page, `<td class="light light-yellow">Gelb</td><td class="num">40.000,00 €</td>`) {
		t.Fatalf("lights %+v", view.Lights)
	}

	for _, want := range []string{"Arbeitsstand", "Ideeller Bereich", "Vermögensverwaltung", "Zweckbetrieb", "Wirtschaftlicher Geschäftsbetrieb",
		"47.345,91 €", "6.306,18 €", "5.554,44 €", "&lt;script&gt;alert(2)&lt;/script&gt;", "Sommerfest", "ohne Kostenstelle", "Kette vollständig"} {
		if !strings.Contains(page, want) {
			t.Errorf("lacks %q", want)
		}
	}
	if strings.Index(page, "Sommerfest") > strings.Index(page, "ohne Kostenstelle") {
		t.Error("ohne Kostenstelle not last")
	}
	for _, never := range []string{"<script>", "Mustermann", "Musterfrau", "Beispiel", "Spende", "Bareinzahlung", "K1-2026", "B1-2026", "alert(1)"} {
		if strings.Contains(page, never) {
			t.Errorf("holds %q", never)
		}
	}
	b.exec(`DROP TRIGGER entries_immutable`)
	b.exec(`UPDATE entries SET amount_cents = 1 WHERE chain_seq = 2`)
	if page := b.do(b.kasse, "GET", "/api/years/2026/overview.html", nil).Body.String(); !strings.Contains(page, "Kette unterbrochen bei Nr. 2") {
		t.Fatal("broken chain not shown")
	}
}
