package api_test

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// TestHarvestLotOwnerOnly: the number and ID of the lot of a harvest are
// for the keeper; helpers of the apiary and a guest see only inLot, in
// the list and in one harvest. The answers of weight and finish carry the
// fields too.
func TestHarvestLotOwnerOnly(t *testing.T) {
	h := newHoneyEnv(t)
	h.share(h.a.ID, tom, "VIEWER")
	ct := h.signIn(tom)
	type lotFields struct {
		ID             string  `json:"id"`
		HoneyLotID     *string `json:"honeyLotId"`
		HoneyLotNumber *string `json:"honeyLotNumber"`
		InLot          *bool   `json:"inLot"`
	}
	open := h.create(h.anna, "/api/harvests", harvestBody(h.a.ID, map[string]int{h.h.ID: 3}))
	for _, u := range []struct {
		name  string
		c     *http.Cookie
		owner bool
	}{{"keeper", h.anna, true}, {"editor", h.bernd, false}, {"viewer", h.clara, false}, {"guest", ct, false}} {
		t.Run(u.name, func(t *testing.T) {
			var one lotFields
			w := h.call(u.c, "GET", "/api/harvests/"+h.first, nil)
			mustStatus(t, w, http.StatusOK)
			decodeBody(t, w, &one)
			var list []lotFields
			w = h.call(u.c, "GET", "/api/harvests", nil)
			mustStatus(t, w, http.StatusOK)
			decodeBody(t, w, &list)
			seen := 0
			for _, got := range append(list, one) {
				if got.InLot == nil {
					t.Fatalf("no inLot: %+v", got)
				}
				switch got.ID {
				case h.first, h.second:
					seen++
					if !*got.InLot {
						t.Errorf("%s not in a lot", got.ID)
					}
					if u.owner && (got.HoneyLotID == nil || *got.HoneyLotID != h.lot || got.HoneyLotNumber == nil || *got.HoneyLotNumber != "2026-FT-01") {
						t.Errorf("keeper: %+v", got)
					}
					if !u.owner && (got.HoneyLotID != nil || got.HoneyLotNumber != nil) {
						t.Errorf("helper sees the lot: %+v", got)
					}
				case open:
					if *got.InLot || got.HoneyLotID != nil {
						t.Errorf("open harvest: %+v", got)
					}
				}
			}
			if seen != 3 {
				t.Errorf("saw %d harvests of the lot", seen)
			}
			if body := w.Body.String(); !u.owner && strings.Contains(body, "2026-FT-01") {
				t.Errorf("helper list holds the lot number: %s", body)
			}
		})
	}
	for _, step := range []struct{ method, path string }{
		{"PUT", "/api/harvests/" + open + "/weight"},
		{"POST", "/api/harvests/" + open + "/finalize"},
	} {
		var body any
		if step.method == "PUT" {
			body = map[string]any{"totalWeight": 12}
		}
		w := h.call(h.anna, step.method, step.path, body)
		mustStatus(t, w, http.StatusOK)
		if !strings.Contains(w.Body.String(), `"honeyLotId":null,"honeyLotNumber":null,"inLot":false`) {
			t.Errorf("%s: %s", step.path, w.Body.String())
		}
	}
}

// keeperData stores name and address of Anna.
func (h *honeyEnv) keeperData() {
	h.t.Helper()
	c := h.signIn(withRecords(anna))
	mustStatus(h.t, h.call(c, "PUT", keeperPath, map[string]any{"name": "Anna Imkerin", "address": "Bienenweg 4\n09111 Chemnitz",
		"registrationNumber": "276 14 000 0001"}), http.StatusOK)
}

func (h *honeyEnv) labels(c *http.Cookie, lot string, q url.Values, lang string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.getLang(c, "/api/honey/lots/"+lot+"/labels?"+q.Encode(), lang)
}

func mustPrintHeaders(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	hd := w.Header()
	if !strings.HasPrefix(hd.Get("Content-Type"), "text/html") || hd.Get("Cache-Control") != "no-store" ||
		hd.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(hd.Get("Content-Security-Policy"), "default-src 'none'; style-src 'sha256-") {
		t.Errorf("headers %v", hd)
	}
	if strings.Contains(w.Body.String(), "<script") {
		t.Errorf("page has a script")
	}
}

// TestHoneyLabels: each format gives count labels after skip empty
// fields, a sheet per page, with name, quantity, best-before date, lot,
// origin and the keeper's name and address; the hints are for the screen.
func TestHoneyLabels(t *testing.T) {
	h := newHoneyEnv(t)
	h.keeperData()
	mustStatus(t, h.fill(30, nil), http.StatusCreated)
	filling := h.lotOf(h.anna, h.lot).Fillings[0].ID
	for _, tc := range []struct {
		format              string
		count, skip, sheets int
	}{
		{"70x37", 30, 0, 2},
		{"70x37", 24, 0, 1},
		{"70x37", 24, 1, 2},
		{"70x42", 5, 20, 2},
		{"63x38", 21, 0, 1},
		{"105x74", 9, 7, 2},
		{"105x74", 0, 0, 0},
	} {
		t.Run(tc.format+" "+strconv.Itoa(tc.count)+"/"+strconv.Itoa(tc.skip), func(t *testing.T) {
			w := h.labels(h.anna, h.lot, url.Values{"filling": {filling}, "format": {tc.format}, "count": {strconv.Itoa(tc.count)},
				"skip": {strconv.Itoa(tc.skip)}}, "de")
			mustStatus(t, w, http.StatusOK)
			mustPrintHeaders(t, w)
			body := w.Body.String()
			if n := strings.Count(body, `<div class="label">`); n != tc.count {
				t.Errorf("%d labels", n)
			}
			if n := strings.Count(body, `<div class="empty">`); n != tc.skip {
				t.Errorf("%d empty fields", n)
			}
			if n := strings.Count(body, `<div class="sheet f`+tc.format); n != tc.sheets {
				t.Errorf("%d sheets", n)
			}
			if tc.count > 0 && tc.skip > 0 && strings.LastIndex(body, `<div class="empty">`) > strings.Index(body, `<div class="label">`) {
				t.Errorf("empty fields after labels")
			}
		})
	}
	w := h.labels(h.anna, h.lot, url.Values{"filling": {filling}}, "de")
	mustStatus(t, w, http.StatusOK)
	body := w.Body.String()
	for _, want := range []string{`<p class="prefix">Honig</p><p class="name">Frühtracht</p>`, "Ursprungsland: Deutschland",
		`<p class="qty w4">500 g</p>`, "mindestens haltbar bis 01.08.2028", `<p class="lot">L 2026-FT-01</p>`,
		"Anna Imkerin · Bienenweg 4 · 09111 Chemnitz", `<div class="sheet f70x37"`} {
		if !strings.Contains(body, want) {
			t.Errorf("labels lack %q", want)
		}
	}
	if strings.Count(body, `<div class="label">`) != 30 || strings.Contains(body, "276 14") || strings.Contains(body, "Betriebsdaten;") {
		t.Errorf("default labels: %s", body)
	}
	w = h.labels(h.anna, h.lot, url.Values{"filling": {filling}, "count": {"1"}, "origin": {"EU-Länder"}, "extra": {"Kühl lagern"}}, "en")
	body = w.Body.String()
	for _, want := range []string{"Honey</p>", "Country of origin: EU-Länder", "<p>Kühl lagern</p>", "best before 2028-08-01"} {
		if !strings.Contains(body, want) {
			t.Errorf("en labels lack %q", want)
		}
	}
	if w := h.labels(h.anna, h.lot, url.Values{"filling": {filling}, "origin": {""}}, "de"); strings.Contains(w.Body.String(), "Ursprungsland") {
		t.Errorf("empty origin printed")
	}

	// A lot with conflicts nobody confirmed, a name with markup, no keeper data.
	h2 := newHoneyEnv(t)
	product := h2.create(h2.anna, "/api/treatment-products", map[string]any{"name": "Mittel 7", "physicalForm": "LIQUID", "withdrawalPeriodDays": 7})
	mustStatus(t, h2.call(h2.anna, "POST", "/api/actions", treatmentBody(h2.h.ID, "2026-07-12T10:00:00.000Z",
		map[string]any{"product": "M7", "unit": "ml", "quantity": 20, "productId": product})), http.StatusCreated)
	mustStatus(t, h2.call(h2.anna, "PATCH", "/api/honey/lots/"+h2.lot, map[string]any{"honeyType": "<script>alert(1)</script>Honig"}), http.StatusOK)
	mustStatus(t, h2.call(h2.anna, "POST", "/api/honey/lots/"+h2.lot+"/withdrawal-ack", map[string]any{"note": "Analyse liegt vor"}), http.StatusOK)
	mustStatus(t, h2.fill(2, nil), http.StatusCreated)
	f2 := h2.lotOf(h2.anna, h2.lot).Fillings[0].ID
	body = h2.labels(h2.anna, h2.lot, url.Values{"filling": {f2}}, "de").Body.String()
	if strings.Contains(body, "<script>") || !strings.Contains(body, "&lt;script&gt;alert(1)&lt;/script&gt;Honig") ||
		strings.Contains(body, `class="prefix"`) {
		t.Errorf("markup in the honey type: %s", body)
	}
	if !strings.Contains(body, "Name oder Anschrift fehlen") || strings.Contains(body, "noch nicht bestätigt") {
		t.Errorf("hints: %s", body)
	}
	// A new harvest in conflict takes back the confirmation.
	third := h2.completedHarvest(h2.anna, h2.a.ID, h2.h.ID, "2026-07-13T08:00:00.000Z")
	lot := h2.lotOf(h2.anna, h2.lot)
	ids := []string{third}
	for _, hv := range lot.Harvests {
		ids = append(ids, hv.ID)
	}
	mustStatus(t, h2.call(h2.anna, "PATCH", "/api/honey/lots/"+h2.lot, map[string]any{"harvestIds": ids}), http.StatusOK)
	body = h2.labels(h2.anna, h2.lot, url.Values{"filling": {f2}}, "de").Body.String()
	if !strings.Contains(body, "noch nicht bestätigt") {
		t.Errorf("no hint on conflicts: %s", body)
	}
	if !strings.Contains(labelsCSS(t, body), "@media print") || !strings.Contains(labelsCSS(t, body), ".hint { display: none; }") {
		t.Errorf("hints are printed")
	}
}

// labelsCSS is the style of a page.
func labelsCSS(t *testing.T, body string) string {
	t.Helper()
	_, css, ok := strings.Cut(body, "<style>")
	css, _, ok2 := strings.Cut(css, "</style>")
	if !ok || !ok2 {
		t.Fatalf("no style")
	}
	return css
}

// TestHoneyLabelsRefused: wrong parameters 400, a lot of someone else or
// a filling of another lot 404.
func TestHoneyLabelsRefused(t *testing.T) {
	h := newHoneyEnv(t)
	mustStatus(t, h.fill(3, nil), http.StatusCreated)
	filling := h.lotOf(h.anna, h.lot).Fillings[0].ID
	other := h.create(h.anna, "/api/honey/lots", map[string]any{"lotNumber": "2026-X-01", "honeyType": "Linde",
		"harvestDate": fillDate, "quantityKg": 5})
	theirs := h.create(h.dieter, "/api/honey/lots", map[string]any{"lotNumber": "D-1", "honeyType": "Linde", "harvestDate": fillDate, "quantityKg": 5})
	for _, tc := range []struct {
		name   string
		lot    string
		q      url.Values
		status int
	}{
		{"unknown format", h.lot, url.Values{"filling": {filling}, "format": {"99x99"}}, 400},
		{"count 1001", h.lot, url.Values{"filling": {filling}, "count": {"1001"}}, 400},
		{"count negative", h.lot, url.Values{"filling": {filling}, "count": {"-1"}}, 400},
		{"count plus", h.lot, url.Values{"filling": {filling}, "count": {"+3"}}, 400},
		{"count 1000", h.lot, url.Values{"filling": {filling}, "count": {"1000"}}, 200},
		{"skip a full sheet", h.lot, url.Values{"filling": {filling}, "skip": {"24"}}, 400},
		{"skip last field", h.lot, url.Values{"filling": {filling}, "skip": {"23"}}, 200},
		{"skip of a small sheet", h.lot, url.Values{"filling": {filling}, "format": {"105x74"}, "skip": {"8"}}, 400},
		{"bidi in origin", h.lot, url.Values{"filling": {filling}, "origin": {"Deutsch\u202eland"}}, 400},
		{"control in extra", h.lot, url.Values{"filling": {filling}, "extra": {"a\nb"}}, 400},
		{"origin too long", h.lot, url.Values{"filling": {filling}, "origin": {strings.Repeat("x", 61)}}, 400},
		{"extra too long", h.lot, url.Values{"filling": {filling}, "extra": {strings.Repeat("x", 81)}}, 400},
		{"no filling", h.lot, url.Values{}, 400},
		{"filling no UUID", h.lot, url.Values{"filling": {"x"}}, 400},
		{"filling of another lot", other, url.Values{"filling": {filling}}, 404},
		{"lot of someone else", theirs, url.Values{"filling": {filling}}, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mustStatus(t, h.labels(h.anna, tc.lot, tc.q, ""), tc.status)
		})
	}
}

// TestHoneyTracePrintCSV: the trace of a lot of two harvests, a treatment
// in conflict and a hive deleted for good, as a page and as CSV in de and
// en with BOM, CRLF and formulas guarded.
func TestHoneyTracePrintCSV(t *testing.T) {
	h := newHoneyEnv(t)
	gone := h.create(h.anna, "/api/hives", map[string]any{"name": "Volk weg", "apiaryId": h.a.ID})
	third := h.completedHarvest(h.anna, h.a.ID, gone, "2026-07-21T08:00:00.000Z")
	mustStatus(t, h.call(h.anna, "PATCH", "/api/honey/lots/"+h.lot, map[string]any{"harvestIds": []string{h.first, h.second, third},
		"honeyType": "=Frühtracht"}), http.StatusOK)
	product := h.create(h.anna, "/api/treatment-products", map[string]any{"name": "Mittel 7", "physicalForm": "LIQUID", "withdrawalPeriodDays": 7})
	mustStatus(t, h.call(h.anna, "POST", "/api/actions", treatmentBody(h.h.ID, "2026-07-12T10:00:00.000Z",
		map[string]any{"product": "Ameisensäure", "unit": "ml", "quantity": 20, "productId": product})), http.StatusCreated)
	mustStatus(t, h.call(h.anna, "DELETE", "/api/hives/"+gone+"/permanent", nil), http.StatusNoContent)
	mustStatus(t, h.call(h.anna, "POST", "/api/honey/lots/"+h.lot+"/withdrawal-ack", map[string]any{"note": "+Analyse liegt vor"}), http.StatusOK)
	mustStatus(t, h.fill(4, map[string]any{"note": "=SUMME(A1)"}), http.StatusCreated)

	w := h.getLang(h.anna, "/api/honey/lots/"+h.lot+"/trace/print", "de")
	mustStatus(t, w, http.StatusOK)
	mustPrintHeaders(t, w)
	page := w.Body.String()
	for _, want := range []string{"<title>Rückverfolgung 2026-FT-01</title>", "<dd>=Frühtracht</dd>", "<dd>40 kg</dd>",
		"<dd>26.10.2026 13:00</dd>", "Garten am Bach", "Volk weg (gelöscht)", "Mittel 7", `<tr class="conflict">`,
		"Analyse liegt vor", "DIB 500 g (500 g)", "SUMME(A1)", "Europe/Berlin", "365 Tagen"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "noch nicht bestätigt") || strings.Contains(page, anna.sub) {
		t.Errorf("page: %s", page)
	}

	for _, tc := range []struct {
		lang, sep, file, yes, no string
		head                     []string
		kinds                    []string
	}{
		{"de", ";", "rueckverfolgung-2026-FT-01.csv", "ja", "nein", []string{"Art", "Losnummer", "Sorte", "Datum", "Stand", "Volk", "Volk gelöscht"},
			[]string{"Ernte", "Ernte", "Ernte", "Wartezeit geprüft", "Abfüllung"}},
		{"en", ",", "trace-2026-FT-01.csv", "yes", "no", []string{"Type", "Lot number", "Honey type", "Date", "Apiary", "Hive", "Hive deleted"},
			[]string{"Harvest", "Harvest", "Harvest", "Withdrawal checked", "Filling"}},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			w := h.getLang(h.anna, "/api/honey/lots/"+h.lot+"/trace/csv", tc.lang)
			mustStatus(t, w, http.StatusOK)
			hd := w.Header()
			if hd.Get("Content-Type") != "text/csv; charset=utf-8" || hd.Get("Cache-Control") != "no-store" || hd.Get("X-Content-Type-Options") != "nosniff" ||
				hd.Get("Content-Disposition") != `attachment; filename=`+tc.file {
				t.Errorf("headers %v", hd)
			}
			body := w.Body.String()
			if !strings.HasPrefix(body, "\uFEFF") || !strings.Contains(body, "\r\n") || strings.Count(body, "\n") != strings.Count(body, "\r\n") {
				t.Fatalf("BOM or CRLF: %q", body)
			}
			r := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, "\uFEFF")))
			r.Comma = rune(tc.sep[0])
			rows, err := r.ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 1+len(tc.kinds) || strings.Join(rows[0][:7], "|") != strings.Join(tc.head, "|") {
				t.Fatalf("rows %q", rows)
			}
			for i, kind := range tc.kinds {
				row := rows[i+1]
				if row[0] != kind || row[1] != "2026-FT-01" || row[2] != "'=Frühtracht" {
					t.Errorf("row %d: %q", i+1, row)
				}
			}
			// Volk 1 in the first harvest: the treatment in conflict; eight
			// days later the period of 7 days is over.
			if r := rows[1]; r[3] != "2026-07-15" || r[4] != "Garten am Bach" || r[5] != "Volk 1" || r[6] != tc.no || r[7] != "4" ||
				r[10] != "2026-07-12" || r[11] != "Mittel 7" || r[12] != "7" || r[13] != "2026-07-19" || r[14] != tc.yes {
				t.Errorf("first harvest: %q", r)
			}
			if r := rows[2]; r[3] != "2026-07-20" || r[14] != tc.no {
				t.Errorf("second harvest: %q", r)
			}
			if r := rows[3]; r[5] != "Volk weg" || r[6] != tc.yes || r[10] != "" || r[11] != "" {
				t.Errorf("deleted hive: %q", r)
			}
			if r := rows[4]; r[3] != "2026-10-26" || r[21] != "'+Analyse liegt vor" {
				t.Errorf("confirmation: %q", r)
			}
			if r := rows[5]; r[3] != "2026-08-01" || r[15] != "DIB 500 g" || r[16] != "500" || r[17] != "4" || r[18] != "2" ||
				r[19] != "2028-08-01" || r[20] != "4" || r[21] != "'=SUMME(A1)" {
				t.Errorf("filling: %q", r)
			}
		})
	}
}
