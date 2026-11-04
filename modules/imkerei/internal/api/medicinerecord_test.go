package api_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// bom starts the CSV.
const bom = string(rune(0xFEFF))

// goldenRaw compares got with testdata/name byte by byte.
func goldenRaw(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs:\n%s", path, got)
	}
}

// getLang is GET path in the session c with Accept-Language lang.
func (e *env) getLang(c *http.Cookie, path, lang string) *httptest.ResponseRecorder {
	e.t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	if c != nil {
		r.AddCookie(c)
	}
	if lang != "" {
		r.Header.Set("Accept-Language", lang)
	}
	return e.do(r)
}

const (
	print2026 = "/api/inventory/medicine-records/2026/print"
	csv2026   = "/api/inventory/medicine-records/2026/csv"
)

// recordYear is Anna's record of 2026: a purchase from a supplier that
// looks like a formula, a correction, a treatment of the helper Bernd
// with withdrawal period, one of Anna without product, quantity and
// duration, and a held one of a deleted hive.
func recordYear(t *testing.T) (*env, *http.Cookie, *http.Cookie) {
	t.Helper()
	e := newEnv(t)
	ca, cb := e.signIn(withRecords(anna)), e.signIn(withRecords(bernd))
	a := e.create(ca, "/api/apiaries", map[string]any{"name": "Garten am Bach"})
	h1 := e.create(ca, "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a})
	h2 := e.create(ca, "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": a})
	mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+a+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), http.StatusCreated)
	p := e.create(ca, "/api/treatment-products", map[string]any{"name": "Oxalsäure 3,5 %", "physicalForm": "LIQUID", "withdrawalPeriodDays": 3})
	item := e.create(ca, "/api/inventory/items", map[string]any{"name": "Oxalsäure 3,5 %", "category": "TREATMENT", "unit": "ml",
		"treatmentProductId": p})
	moves := "/api/inventory/items/" + item + "/movements"
	mustStatus(t, e.call(ca, "POST", moves, map[string]any{"type": "PURCHASE", "quantity": 500, "date": "2026-03-01T10:00:00.000Z",
		"supplier": `=HYPERLINK("https://x.example","Apotheke")`, "lotNumber": "OX-1", "expiryDate": "2027-03-31T00:00:00.000Z",
		"note": "Rechnung 17"}), http.StatusCreated)
	mustStatus(t, e.call(ca, "POST", moves, map[string]any{"type": "ADJUSTMENT", "quantity": -5, "date": "2026-04-01T10:00:00.000Z",
		"lotNumber": "OX-1", "note": "verschüttet"}), http.StatusCreated)
	e.create(ca, "/api/actions", treatmentBody(h2, "2026-07-01T10:00:00.000Z", map[string]any{"product": "Oxalsäure", "productId": p,
		"quantity": 30, "unit": "ml", "lotNumber": "OX-1", "duration": "3 Tage"}))
	mustStatus(t, e.call(ca, "DELETE", "/api/hives/"+h2+"/permanent", nil), http.StatusNoContent)
	e.create(cb, "/api/actions", treatmentBody(h1, "2026-08-01T10:00:00.000Z", map[string]any{"product": "Oxalsäure", "productId": p,
		"quantity": 12.5, "unit": "ml", "lotNumber": "OX-1", "duration": "einmalig"}))
	e.create(ca, "/api/actions", treatmentBody(h1, "2026-09-01T10:00:00.000Z", map[string]any{"product": "Thymol <frei>", "unit": "g"}))
	return e, ca, cb
}

// TestGoldenMedicineRecord: the page and the CSV of a year in German and
// English, with their headers.
func TestGoldenMedicineRecord(t *testing.T) {
	e, ca, _ := recordYear(t)
	mustStatus(t, e.call(ca, "PUT", keeperPath, map[string]any{"name": "Anna Imkerin"}), http.StatusOK)
	style := regexp.MustCompile(`(?s)<style>(.*?)</style>`)
	for _, lang := range []string{"de", "en"} {
		w := e.getLang(ca, print2026, lang)
		mustStatus(t, w, http.StatusOK)
		goldenRaw(t, "medicine-record-print-"+lang+".html", w.Body.Bytes())
		h := w.Header()
		m := style.FindAllSubmatch(w.Body.Bytes(), -1)
		if len(m) != 1 {
			t.Fatalf("%d style elements", len(m))
		}
		sum := sha256.Sum256(m[0][1])
		csp := "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		if h.Get("Content-Security-Policy") != csp || h.Get("Content-Type") != "text/html; charset=utf-8" ||
			h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" {
			t.Errorf("print headers %v, want CSP %q", h, csp)
		}
		body := w.Body.String()
		for _, bad := range []string{"<script", "<img", "url(", "unsafe-inline", "<link", "Rechnung 17", "verschüttet"} {
			if strings.Contains(body, bad) {
				t.Errorf("%s: the page holds %q", lang, bad)
			}
		}
		if !strings.Contains(body, "Thymol &lt;frei&gt;") {
			t.Errorf("%s: product not escaped", lang)
		}

		w = e.getLang(ca, csv2026, lang)
		mustStatus(t, w, http.StatusOK)
		goldenRaw(t, "medicine-record-"+lang+".csv", w.Body.Bytes())
		h = w.Header()
		if h.Get("Content-Type") != "text/csv; charset=utf-8" || h.Get("Content-Disposition") != `attachment; filename="bestandsbuch-2026.csv"` ||
			h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" ||
			h.Get("Content-Security-Policy") != "default-src 'none'" {
			t.Errorf("CSV headers %v", h)
		}
	}
}

// TestMedicineRecordPage: what the page shows, in both languages.
func TestMedicineRecordPage(t *testing.T) {
	e, ca, _ := recordYear(t)
	header := func(lang string) string {
		w := e.getLang(ca, print2026, lang)
		mustStatus(t, w, http.StatusOK)
		head, _, _ := strings.Cut(w.Body.String(), "</header>")
		return head
	}
	const line = `<span class="fill"><span class="sr-only">zum Ausfüllen von Hand</span></span>`
	const printHint, keeperHint = "Zum Drucken oder Speichern als PDF", "unter „Betriebsdaten“"
	if head := header(""); strings.Count(head, line) != 3 || !strings.Contains(head, printHint) || !strings.Contains(head, keeperHint) {
		t.Errorf("head without keeper data: %s", head)
	}
	// One value missing is enough for the hint on the keeper data.
	mustStatus(t, e.call(ca, "PUT", keeperPath, map[string]any{"name": "Anna Imkerin", "address": "Bienenweg 4"}), http.StatusOK)
	if head := header("de"); strings.Count(head, line) != 1 || !strings.Contains(head, keeperHint) {
		t.Errorf("head without registration number: %s", head)
	}
	mustStatus(t, e.call(ca, "PUT", keeperPath, map[string]any{"name": "Anna Imkerin", "address": "Bienenweg 4\n09111 Chemnitz",
		"registrationNumber": "276 14 000 0001"}), http.StatusOK)
	for _, lang := range []string{"de", "en"} {
		head := header(lang)
		if n := strings.Count(head, `class="fill"`); n != 0 || !strings.Contains(head, "Bienenweg 4<br>09111 Chemnitz") ||
			strings.Contains(head, keeperHint) || strings.Contains(head, "“Keeper data”") || !strings.Contains(head, `<div class="hint" role="note">`) {
			t.Errorf("%s: %d lines in the head with keeper data: %s", lang, n, head)
		}
	}
	if head := header("en"); !strings.Contains(head, "To print or save as PDF") {
		t.Errorf("en: no print hint: %s", head)
	}
	w := e.getLang(ca, print2026, "de")
	body := w.Body.String()
	for _, want := range []string{
		"<title>Bestandsbuch über Tierarzneimittel 2026</title>",
		"<td>01.03.2026</td><td>Erwerb</td><td>Oxalsäure 3,5 %</td><td class=\"num\">500 ml</td>",
		"<td>01.04.2026</td><td>Korrektur</td>", `<td class="num">-5 ml</td>`, "<td>31.03.2027</td>",
		// The helper's treatment with withdrawal period and the end of it.
		`<td>01.08.2026</td><td>Oxalsäure 3,5 %</td><td class="num">12,5 ml</td><td>OX-1</td><td>Garten am Bach / Volk 1</td><td>einmalig</td><td class="num">3</td><td>04.08.2026</td><td>Bernd Bienenfreund</td><td>` + line + `</td>`,
		// Without quantity, duration and withdrawal period: lines.
		`<td>01.09.2026</td><td>Thymol &lt;frei&gt;</td><td>` + line + `</td><td></td><td>Garten am Bach / Volk 1</td><td>` + line + `</td><td>` + line + `</td><td>` + line + `</td><td>Anna Imkerin</td><td>` + line + `</td>`,
		// The held one: a star and the footnote.
		`<td>01.07.2026 *</td><td>Oxalsäure 3,5 %</td><td class="num">30 ml</td>`, "<td>3 Tage</td>",
		"* Quelle gelöscht, aufbewahrt nach Art. 108 Abs. 4",
		"Erstellt am 26.10.2026", "Erwerbsbelege",
		// Wide tables scroll on small screens; regions reachable by keyboard,
		// with a caption and column headers.
		`<div class="scroll" tabindex="0" role="region" aria-label="Erwerb">` + "\n<table>\n" + `<caption class="sr-only">Erwerb</caption>`,
		`<div class="scroll" tabindex="0" role="region" aria-label="Anwendung">` + "\n<table>\n" + `<caption class="sr-only">Anwendung</caption>`,
		`<th scope="col">Tierärztin/Tierarzt</th>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("de lacks %q", want)
		}
	}
	w = e.getLang(ca, print2026, "en-GB,en;q=0.9")
	body = w.Body.String()
	for _, want := range []string{`lang="en"`, "<td>2026-08-01</td>", `<td class="num">12.5 ml</td>`, "<td>2026-08-04</td>",
		"<td>2026-07-01 *</td>", "Created on 2026-10-26", "Correction", `<span class="sr-only">to fill in by hand</span>`,
		`aria-label="Administration"`} {
		if !strings.Contains(body, want) {
			t.Errorf("en lacks %q", want)
		}
	}
}

// TestMedicineRecordCSV: BOM, separator, decimal sign, CRLF, formulas
// guarded and numbers as they are.
func TestMedicineRecordCSV(t *testing.T) {
	e, ca, _ := recordYear(t)
	w := e.getLang(ca, csv2026, "de")
	body := w.Body.String()
	if !strings.HasPrefix(body, bom+"Art;Datum;Mittel;Menge;Einheit;") || !strings.HasSuffix(body, "\r\n") ||
		strings.Count(body, "\r\n") != strings.Count(body, "\n") {
		t.Fatalf("de: %q", body)
	}
	lines := strings.Split(strings.TrimSuffix(body, "\r\n"), "\r\n")
	if len(lines) != 6 {
		t.Fatalf("%d lines: %q", len(lines), body)
	}
	for _, want := range []string{
		`Erwerb;2026-03-01;Oxalsäure 3,5 %;500;ml;"'=HYPERLINK(""https://x.example"",""Apotheke"")";OX-1;2027-03-31;;;;;;;;nein`,
		"Korrektur;2026-04-01;Oxalsäure 3,5 %;-5;ml;;OX-1;;;;;;;;;nein",
		"Anwendung;2026-07-01;Oxalsäure 3,5 %;30;ml;;OX-1;;Garten am Bach;Volk 2;3 Tage;3;2026-07-04;;;ja",
		"Anwendung;2026-08-01;Oxalsäure 3,5 %;12,5;ml;;OX-1;;Garten am Bach;Volk 1;einmalig;3;2026-08-04;Bernd Bienenfreund;;nein",
		"Anwendung;2026-09-01;Thymol <frei>;;g;;;;Garten am Bach;Volk 1;;;;Anna Imkerin;;nein",
	} {
		if !strings.Contains(body, want+"\r\n") {
			t.Errorf("de lacks %q", want)
		}
	}
	body = e.getLang(ca, csv2026, "en").Body.String()
	if !strings.HasPrefix(body, bom+"Type,Date,Product,Quantity,Unit,") ||
		!strings.Contains(body, `Purchase,2026-03-01,"Oxalsäure 3,5 %",500,ml,"'=HYPERLINK(""https://x.example"",""Apotheke"")",OX-1`) ||
		!strings.Contains(body, "Administration,2026-08-01,\"Oxalsäure 3,5 %\",12.5,ml,,OX-1,,Garten am Bach,Volk 1,einmalig,3,2026-08-04,Bernd Bienenfreund,,no\r\n") ||
		!strings.Contains(body, `Correction,2026-04-01,"Oxalsäure 3,5 %",-5,ml`) {
		t.Errorf("en: %q", body)
	}
	// Neither the notes nor the keeper data are in the CSV.
	mustStatus(t, e.call(ca, "PUT", keeperPath, map[string]any{"name": "Anna Imkerin", "address": "Bienenweg 4"}), http.StatusOK)
	body = e.getLang(ca, csv2026, "de").Body.String()
	for _, bad := range []string{"Bienenweg", "Rechnung 17", "verschüttet"} {
		if strings.Contains(body, bad) {
			t.Errorf("CSV holds %q", bad)
		}
	}
}

// TestMedicineRecordYear: the year is four digits from 2000 to the
// current year; the bounds of a year are those of the club time zone
// (Europe/Berlin by default).
func TestMedicineRecordYear(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(withRecords(anna))
	for _, y := range []string{"26", "abcd", "1999", "2027", "+202", "02026", "-2026"} {
		for _, kind := range []string{"print", "csv"} {
			mustFail(t, e.call(c, "GET", "/api/inventory/medicine-records/"+y+"/"+kind, nil), http.StatusBadRequest,
				"year must be four digits from 2000 to 2026")
		}
	}
	for _, y := range []string{"2000", "2026"} {
		mustStatus(t, e.call(c, "GET", "/api/inventory/medicine-records/"+y+"/print", nil), http.StatusOK)
	}
	e.now = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	c = e.signIn(withRecords(anna))
	mustStatus(t, e.call(c, "GET", "/api/inventory/medicine-records/2027/csv", nil), http.StatusOK)

	item := e.create(c, "/api/inventory/items", map[string]any{"name": "Apivar", "category": "TREATMENT", "unit": "pcs"})
	for _, b := range []map[string]any{
		{"type": "PURCHASE", "quantity": 10, "date": "2025-12-31T22:59:59.999Z", "supplier": "Apotheke", "lotNumber": "ALT"},
		{"type": "PURCHASE", "quantity": 10, "date": "2025-12-31T23:00:00.000Z", "supplier": "Apotheke", "lotNumber": "NEU"},
		{"type": "PURCHASE", "quantity": 10, "date": "2026-12-31T22:59:00.000Z", "supplier": "Apotheke", "lotNumber": "SPÄT"},
	} {
		mustStatus(t, e.call(c, "POST", "/api/inventory/items/"+item+"/movements", b), http.StatusCreated)
	}
	for _, tc := range []struct {
		year      string
		want, not []string
	}{
		{"2025", []string{";ALT;"}, []string{"NEU", "SPÄT"}},
		{"2026", []string{";NEU;", ";SPÄT;"}, []string{"ALT"}},
	} {
		body := e.call(c, "GET", "/api/inventory/medicine-records/"+tc.year+"/csv", nil).Body.String()
		for _, w := range tc.want {
			if !strings.Contains(body, w) {
				t.Errorf("%s lacks %s: %q", tc.year, w, body)
			}
		}
		for _, n := range tc.not {
			if strings.Contains(body, n) {
				t.Errorf("%s holds %s: %q", tc.year, n, body)
			}
		}
	}
}

// TestMedicineRecordNewYearsEve: at 00:30 on 1 January in Berlin (23:30
// UTC on 31 December) the new year can be printed, and a treatment of
// that moment is in it with its local date.
func TestMedicineRecordNewYearsEve(t *testing.T) {
	e := newEnv(t)
	e.now = time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)
	c := e.signIn(withRecords(anna))
	a := e.create(c, "/api/apiaries", map[string]any{"name": "Garten"})
	h := e.create(c, "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a})
	e.create(c, "/api/actions", treatmentBody(h, "2026-12-31T23:30:00.000Z", map[string]any{"product": "Oxalsäure", "unit": "ml"}))
	for _, kind := range []string{"csv", "print"} {
		mustStatus(t, e.call(c, "GET", "/api/inventory/medicine-records/2027/"+kind, nil), http.StatusOK)
	}
	body := e.getLang(c, "/api/inventory/medicine-records/2027/csv", "en").Body.String()
	if !strings.Contains(body, ",2027-01-01,Oxalsäure,") {
		t.Errorf("2027 lacks the treatment of 1 January: %q", body)
	}
	if body := e.getLang(c, "/api/inventory/medicine-records/2027/print", "de").Body.String(); !strings.Contains(body, "01.01.2027") {
		t.Errorf("the page of 2027 lacks 01.01.2027: %q", body)
	}
	if body := e.getLang(c, csv2026, "en").Body.String(); strings.Contains(body, "Oxalsäure") {
		t.Errorf("2026 holds the treatment of 1 January: %q", body)
	}
}

// failingStore has no time zone to give.
func (f failingStore) Location() *time.Location { _ = f.touched(); return time.UTC }

// TestMedicineRecordRights: the right "drucken" is needed, and a helper
// sees nothing of the apiaries of others in his own record.
func TestMedicineRecordRights(t *testing.T) {
	e, _, cb := recordYear(t)
	for _, path := range []string{print2026, csv2026} {
		mustFail(t, e.call(e.signIn(bernd), "GET", path, nil), http.StatusForbidden, "Forbidden resource")
		mustFail(t, e.call(nil, "GET", path, nil), http.StatusUnauthorized, "Unauthorized")
	}
	body := e.getLang(cb, print2026, "de").Body.String()
	if strings.Count(body, "Keine Einträge") != 2 || strings.Contains(body, "Volk 1") || strings.Contains(body, "Oxalsäure") {
		t.Errorf("Bernd's page: %s", body)
	}
	body = e.getLang(cb, csv2026, "de").Body.String()
	if strings.Count(body, "\r\n") != 1 || strings.Contains(body, "Volk 1") {
		t.Errorf("Bernd's CSV: %q", body)
	}
}

// TestMedicineRecordDuration: the JSON of the record has the duration of
// live and held treatments.
func TestMedicineRecordDuration(t *testing.T) {
	e, ca, _ := recordYear(t)
	r := e.records(ca, year2026From, year2026To)
	if len(r.Administrations) != 3 {
		t.Fatalf("administrations: %+v", r.Administrations)
	}
	for i, want := range []string{"3 Tage", "einmalig", ""} {
		got := "(null)"
		if d := r.Administrations[i]; d.Duration != nil {
			got = *d.Duration
		}
		if want == "" {
			want = "(null)"
		}
		if got != want {
			t.Errorf("%d: duration %q, want %q", i, got, want)
		}
	}
	if !r.Administrations[0].Held || r.Administrations[1].Held {
		t.Errorf("held: %+v", r.Administrations)
	}
}
