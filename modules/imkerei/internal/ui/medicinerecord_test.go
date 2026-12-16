package ui

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

func TestFormatQuantity(t *testing.T) {
	for _, tc := range []struct {
		q     float64
		comma bool
		want  string
	}{
		{30, true, "30"},
		{1000, false, "1000"},
		{0.025, true, "0,025"},
		{0.025, false, "0.025"},
		{12.5, true, "12,5"},
		{1.23456, true, "1,235"},
		{-5, true, "-5"},
		{-0.0001, true, "0"},
		{0, false, "0"},
		{6543.21, false, "6543.21"},
	} {
		if got := FormatQuantity(tc.q, tc.comma); got != tc.want {
			t.Errorf("FormatQuantity(%v, %v) = %q, want %q", tc.q, tc.comma, got, tc.want)
		}
	}
}

func TestCSVText(t *testing.T) {
	for in, want := range map[string]string{
		"=HYPERLINK(\"x\")": "'=HYPERLINK(\"x\")",
		"+49 371":           "'+49 371",
		"-5":                "'-5",
		"@SUM(A1)":          "'@SUM(A1)",
		"\tTab":             "'\tTab",
		"\rCR":              "'\rCR",
		"Apotheke":          "Apotheke",
		"":                  "",
		" =Leerzeichen":     "' =Leerzeichen",
		"  +49":             "'  +49",
		" \t-1":             "' \t-1",
		" Apotheke -":       " Apotheke -",
		"   ":               "   ",
	} {
		if got := csvText(in); got != want {
			t.Errorf("csvText(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every language has every text.
func TestRecordCatalog(t *testing.T) {
	for _, lang := range Languages {
		tx, ok := recordCatalog[lang]
		if !ok {
			t.Fatalf("%s: no texts", lang)
		}
		v := reflect.ValueOf(tx)
		for i := range v.NumField() {
			if f := v.Field(i); f.Kind() == reflect.String && v.Type().Field(i).IsExported() && f.String() == "" {
				t.Errorf("%s: %s is empty", lang, v.Type().Field(i).Name)
			}
		}
	}
	if len(recordCatalog) != len(Languages) {
		t.Errorf("%d languages in the catalog", len(recordCatalog))
	}
}

// The style prints black on white, also from dark mode, with nothing
// from outside, and the CSP names its hash.
func TestRecordCSS(t *testing.T) {
	_, print, ok := strings.Cut(recordCSS, "@media print")
	if !ok || !strings.Contains(print, "color-scheme: light;") || !strings.Contains(print, "color: black") ||
		!strings.Contains(print, "background: transparent") {
		t.Errorf("@media print: %q", print)
	}
	// The hint is for the screen; in print the tables do not scroll.
	for _, want := range []string{".hint { display: none; }", ".scroll { overflow: visible; }", ".scroll table { min-width: 0; }"} {
		if !strings.Contains(print, want) {
			t.Errorf("@media print lacks %q", want)
		}
	}
	for _, want := range []string{"color-scheme: light dark", "Canvas", "CanvasText", "size: A4 landscape", "margin: 12mm",
		"thead { display: table-header-group; }", "tr { break-inside: avoid; }", ".scroll { overflow-x: auto; }",
		"th, td { overflow-wrap: anywhere; }", ".scroll:focus-visible"} {
		if !strings.Contains(recordCSS, want) {
			t.Errorf("CSS lacks %q", want)
		}
	}
	for _, bad := range []string{"url(", "@import", "@font-face", "expression("} {
		if strings.Contains(recordCSS, bad) {
			t.Errorf("CSS holds %q", bad)
		}
	}
	sum := sha256.Sum256([]byte(recordCSS))
	if want := "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"; recordCSP != want {
		t.Errorf("CSP %q, want %q", recordCSP, want)
	}
}

// Values are escaped, an address keeps its lines, and blank or missing
// required values are lines, never "0".
func TestRenderMedicineRecord(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	evil := `<script>alert(1)</script>`
	zero := 0.0
	err := RenderMedicineRecord(w, r, MedicineRecord{
		Year:    2026,
		Keeper:  Keeper{Name: &evil, Address: ref("Weg 1\n09111 Chemnitz")},
		Created: time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC),
		Administrations: []Administration{
			{Administration: store.Administration{Date: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), Product: evil, Unit: "ml",
				HiveName: "Volk", Duration: ref("  ")}},
			{Administration: store.Administration{Date: time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC), Product: "Oxybee", Unit: "ml",
				Quantity: &zero, HiveName: "Volk", Duration: ref("einmalig"), WithdrawalPeriodDays: new(int)}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	body := w.Body.String()
	if strings.Contains(body, "<script") || !strings.Contains(body, "&lt;script&gt;") {
		t.Errorf("not escaped: %s", body)
	}
	if !strings.Contains(body, "Weg 1<br>09111 Chemnitz") {
		t.Errorf("address lines: %s", body)
	}
	_, row, _ := strings.Cut(body, "<td>01.08.2026</td>")
	row, _, _ = strings.Cut(row, "</tr>")
	// Quantity, duration, withdrawal days and until, veterinarian.
	if n := strings.Count(row, `<span class="fill"><span class="sr-only">zum Ausfüllen von Hand</span></span>`); n != 5 || strings.Contains(row, ">0<") {
		t.Errorf("%d lines in the row: %s", n, row)
	}
	// A withdrawal period of 0 days and a quantity of 0 are values.
	if want := `<td>02.08.2026</td><td>Oxybee</td><td class="num">0 ml</td><td></td><td>Volk</td><td>einmalig</td><td class="num">0</td><td>02.08.2026</td>`; !strings.Contains(body, want) {
		t.Errorf("no withdrawal period: %s", body)
	}
	if !strings.Contains(body, "Keine Einträge") || !strings.Contains(body, `lang="de"`) {
		t.Errorf("empty acquisitions: %s", body)
	}
}

func ref(s string) *string { return &s }

// TestMedicineRecordLocation: dates of entries, the end of the withdrawal
// period and Created show the day in Location; an expiry date is a
// calendar day stored as midnight UTC and stays as it is. The footer of
// the page names the zone and says so.
func TestMedicineRecordLocation(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	night := time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)
	expiry := time.Date(2027, 3, 31, 0, 0, 0, 0, time.UTC)
	days := 3
	rec := MedicineRecord{
		Year: 2027, Created: night,
		Acquisitions: []store.Acquisition{{Date: night, Type: store.MovementPurchase, ItemName: "Apivar", Quantity: 1, Unit: "pcs",
			ExpiryDate: &expiry}},
		Administrations: []Administration{{Administration: store.Administration{Date: night, Product: "Oxalsäure", Unit: "ml",
			HiveName: "Volk", WithdrawalPeriodDays: &days}}},
	}
	for _, tc := range []struct {
		name               string
		loc                *time.Location
		page, csv, notPage []string
	}{
		{"Berlin", loc, []string{"Erstellt am 01.01.2027", "<td>01.01.2027</td>", "<td>04.01.2027</td>", "<td>31.03.2027</td>",
			"Zeitzone des Vereins (Europe/Berlin). Das Ablaufdatum"},
			[]string{",2027-01-01,Apivar,", ",2027-01-01,Oxalsäure,", ",2027-01-04,", ",2027-03-31,"}, []string{"31.12.2026"}},
		{"nil is UTC", nil, []string{"Erstellt am 31.12.2026", "<td>31.12.2026</td>", "<td>03.01.2027</td>", "<td>31.03.2027</td>",
			"Zeitzone des Vereins (UTC). Das Ablaufdatum"},
			[]string{",2026-12-31,Apivar,", ",2026-12-31,Oxalsäure,", ",2027-01-03,", ",2027-03-31,"}, []string{"01.01.2027"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec.Location = tc.loc
			r := httptest.NewRequest("GET", "/", nil)
			w := httptest.NewRecorder()
			if err := RenderMedicineRecord(w, r, rec); err != nil {
				t.Fatal(err)
			}
			for _, s := range tc.page {
				if !strings.Contains(w.Body.String(), s) {
					t.Errorf("page lacks %q", s)
				}
			}
			for _, s := range tc.notPage {
				if strings.Contains(w.Body.String(), s) {
					t.Errorf("page holds %q", s)
				}
			}
			r.Header.Set("Accept-Language", "en")
			w = httptest.NewRecorder()
			if err := WriteMedicineRecordCSV(w, r, rec); err != nil {
				t.Fatal(err)
			}
			for _, s := range tc.csv {
				if !strings.Contains(w.Body.String(), s) {
					t.Errorf("CSV lacks %q: %s", s, w.Body.String())
				}
			}
		})
	}
}
