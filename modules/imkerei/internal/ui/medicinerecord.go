package ui

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/csv"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// The medicine record (Art. 108 Regulation (EU) 2019/6) of one calendar
// year as a page to print and as CSV. The page has one inline style and
// no script, no image and nothing from outside; its CSP allows that style
// by its hash only.

//go:embed medicinerecord.css
var recordCSS string

// recordCSP is the CSP of the printed record, with the hash of its style.
var recordCSP = func() string {
	sum := sha256.Sum256([]byte(recordCSS))
	return "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}()

// Keeper is the keeper data in the head of the record; nil values get a
// line to fill in.
type Keeper struct {
	Name, Address, RegistrationNumber *string
}

// Administration is a treatment of the record with the display name of
// the person who administered it (nil if not known).
type Administration struct {
	store.Administration
	By *string
}

// MedicineRecord is the record of a year as the page and the CSV show it.
type MedicineRecord struct {
	Year            int
	Keeper          Keeper
	Acquisitions    []store.Acquisition
	Administrations []Administration
	// Created is when the page was made.
	Created time.Time
}

type recordTexts struct {
	Title, Keeper, Name, Address, Registration         string
	Acquisitions, Administrations, None                string
	Date, Type, Product, Quantity, Supplier, Lot       string
	Expiry, Unit, Apiary, Hive, ApiaryHive, Duration   string
	WithdrawalDays, WithdrawalUntil, By, Vet, HeldHead string
	Purchase, Adjustment, Administration               string
	Held, Created, Receipts, Yes, No                   string
	// dateFormat is the layout of dates on the page; comma tells whether
	// decimals take a comma.
	dateFormat string
	comma      bool
	sep        rune
}

var recordCatalog = map[string]recordTexts{
	"de": {
		Title: "Bestandsbuch über Tierarzneimittel", Keeper: "Betrieb", Name: "Name", Address: "Anschrift",
		Registration: "Registriernummer", Acquisitions: "Erwerb", Administrations: "Anwendung", None: "Keine Einträge",
		Date: "Datum", Type: "Art", Product: "Mittel", Quantity: "Menge", Supplier: "Lieferant", Lot: "Charge",
		Expiry: "Ablaufdatum", Unit: "Einheit", Apiary: "Stand", Hive: "Volk", ApiaryHive: "Stand und Volk", Duration: "Dauer",
		WithdrawalDays: "Wartezeit (Tage)", WithdrawalUntil: "Wartezeit bis", By: "angewendet von", Vet: "Tierärztin/Tierarzt",
		HeldHead: "aufbewahrt", Purchase: "Erwerb", Adjustment: "Korrektur", Administration: "Anwendung",
		Held:     "* Quelle gelöscht, aufbewahrt nach Art. 108 Abs. 4 VO (EU) 2019/6",
		Created:  "Erstellt am",
		Receipts: "Erwerbsbelege (Rechnungen, Lieferscheine) sind getrennt aufzubewahren, mindestens fünf Jahre (Art. 108 Abs. 4 VO (EU) 2019/6).",
		Yes:      "ja", No: "nein",
		dateFormat: "02.01.2006", comma: true, sep: ';',
	},
	"en": {
		Title: "Record of veterinary medicinal products", Keeper: "Holding", Name: "Name", Address: "Address",
		Registration: "Registration number", Acquisitions: "Acquisition", Administrations: "Administration", None: "No entries",
		Date: "Date", Type: "Type", Product: "Product", Quantity: "Quantity", Supplier: "Supplier", Lot: "Batch",
		Expiry: "Expiry date", Unit: "Unit", Apiary: "Apiary", Hive: "Hive", ApiaryHive: "Apiary and hive", Duration: "Duration",
		WithdrawalDays: "Withdrawal period (days)", WithdrawalUntil: "Withdrawal until", By: "Administered by", Vet: "Veterinarian",
		HeldHead: "Held", Purchase: "Purchase", Adjustment: "Correction", Administration: "Administration",
		Held:     "* Source deleted, kept under Art. 108(4) Regulation (EU) 2019/6",
		Created:  "Created on",
		Receipts: "Keep the proofs of acquisition (invoices, delivery notes) separately, for at least five years (Art. 108(4) Regulation (EU) 2019/6).",
		Yes:      "yes", No: "no",
		dateFormat: "2006-01-02", comma: false, sep: ',',
	},
}

// cell is a cell of the page: text, lines of text, or a line to fill in.
type cell struct {
	Text  string
	Lines []string
	Fill  bool
	Num   bool
	Held  bool
}

func fill() cell { return cell{Fill: true} }

func text(s *string) cell {
	if s == nil {
		return cell{}
	}
	return cell{Text: *s}
}

// required is s, or a line when s is missing or blank.
func required(s *string) cell {
	if s == nil || strings.TrimSpace(*s) == "" {
		return fill()
	}
	return cell{Text: *s}
}

// FormatQuantity formats q for the page: at most three decimals, no
// trailing zeros, with a decimal comma if comma.
func FormatQuantity(q float64, comma bool) string {
	s := strings.TrimSuffix(strings.TrimRight(strconv.FormatFloat(q, 'f', 3, 64), "0"), ".")
	if s == "-0" {
		s = "0"
	}
	if comma {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

func (t recordTexts) date(d time.Time) string { return d.UTC().Format(t.dateFormat) }

func (t recordTexts) movementType(typ string) string {
	if typ == store.MovementAdjustment {
		return t.Adjustment
	}
	return t.Purchase
}

func withdrawalUntil(d Administration) *time.Time {
	if d.WithdrawalPeriodDays == nil {
		return nil
	}
	until := d.Date.Add(time.Duration(*d.WithdrawalPeriodDays) * 24 * time.Hour)
	return &until
}

type recordPage struct {
	Lang, CSS                     string
	Year                          int
	T                             recordTexts
	Name, Address, Registration   cell
	Acquisitions, Administrations [][]cell
	AnyHeld                       bool
	Created                       string
}

func (rec MedicineRecord) page(lang string) recordPage {
	t := recordCatalog[lang]
	p := recordPage{
		Lang: lang, Year: rec.Year, T: t, Created: t.date(rec.Created),
		Name: required(rec.Keeper.Name), Registration: required(rec.Keeper.RegistrationNumber), Address: required(rec.Keeper.Address),
	}
	if !p.Address.Fill {
		p.Address = cell{Lines: strings.Split(p.Address.Text, "\n")}
	}
	for _, a := range rec.Acquisitions {
		var expiry cell
		if a.ExpiryDate != nil {
			expiry.Text = t.date(*a.ExpiryDate)
		}
		p.Acquisitions = append(p.Acquisitions, []cell{
			{Text: t.date(a.Date), Held: a.Held}, {Text: t.movementType(a.Type)}, {Text: a.ItemName},
			{Text: FormatQuantity(a.Quantity, t.comma) + " " + a.Unit, Num: true}, text(a.Supplier), text(a.LotNumber), expiry,
		})
		p.AnyHeld = p.AnyHeld || a.Held
	}
	for _, d := range rec.Administrations {
		quantity, days, until := fill(), fill(), fill()
		if d.Quantity != nil {
			quantity = cell{Text: FormatQuantity(*d.Quantity, t.comma) + " " + d.Unit, Num: true}
		}
		if d.WithdrawalPeriodDays != nil {
			days = cell{Text: strconv.Itoa(*d.WithdrawalPeriodDays), Num: true}
			until = cell{Text: t.date(*withdrawalUntil(d))}
		}
		var place []string
		for _, s := range []string{deref(d.ApiaryName), d.HiveName} {
			if strings.TrimSpace(s) != "" {
				place = append(place, s)
			}
		}
		where := fill()
		if len(place) > 0 {
			where = cell{Text: strings.Join(place, " / ")}
		}
		p.Administrations = append(p.Administrations, []cell{
			{Text: t.date(d.Date), Held: d.Held}, {Text: d.Product}, quantity, text(d.LotNumber), where, required(d.Duration),
			days, until, text(d.By), fill(),
		})
		p.AnyHeld = p.AnyHeld || d.Held
	}
	return p
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// The style is part of the source of the template, not a value: the CSP
// allows exactly these bytes.
var recordTemplate = template.Must(template.New("record").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.T.Title}} {{.Year}}</title>
<style>` + recordCSS + `</style>
</head>
<body>
<header>
<h1>{{.T.Title}} {{.Year}}</h1>
<dl>
<dt>{{.T.Name}}</dt><dd>{{template "cell" .Name}}</dd>
<dt>{{.T.Address}}</dt><dd>{{template "cell" .Address}}</dd>
<dt>{{.T.Registration}}</dt><dd>{{template "cell" .Registration}}</dd>
</dl>
</header>
<main>
<h2>{{.T.Acquisitions}}</h2>
<table>
<thead><tr><th>{{.T.Date}}</th><th>{{.T.Type}}</th><th>{{.T.Product}}</th><th>{{.T.Quantity}}</th><th>{{.T.Supplier}}</th><th>{{.T.Lot}}</th><th>{{.T.Expiry}}</th></tr></thead>
<tbody>
{{range .Acquisitions}}<tr>{{range .}}<td{{if .Num}} class="num"{{end}}>{{template "cell" .}}</td>{{end}}</tr>
{{else}}<tr><td class="none" colspan="7">{{.T.None}}</td></tr>
{{end}}</tbody>
</table>
<h2>{{.T.Administrations}}</h2>
<table>
<thead><tr><th>{{.T.Date}}</th><th>{{.T.Product}}</th><th>{{.T.Quantity}}</th><th>{{.T.Lot}}</th><th>{{.T.ApiaryHive}}</th><th>{{.T.Duration}}</th><th>{{.T.WithdrawalDays}}</th><th>{{.T.WithdrawalUntil}}</th><th>{{.T.By}}</th><th>{{.T.Vet}}</th></tr></thead>
<tbody>
{{range .Administrations}}<tr>{{range .}}<td{{if .Num}} class="num"{{end}}>{{template "cell" .}}</td>{{end}}</tr>
{{else}}<tr><td class="none" colspan="10">{{.T.None}}</td></tr>
{{end}}</tbody>
</table>
{{if .AnyHeld}}<p class="note">{{.T.Held}}</p>
{{end}}</main>
<footer>
<p>{{.T.Created}} {{.Created}}</p>
<p>{{.T.Receipts}}</p>
</footer>
</body>
</html>
{{define "cell"}}{{if .Fill}}<span class="fill"></span>{{else if .Lines}}{{range $i, $l := .Lines}}{{if $i}}<br>{{end}}{{$l}}{{end}}{{else}}{{.Text}}{{end}}{{if .Held}} *{{end}}{{end}}`))

// RenderMedicineRecord writes the record as a page to print, in the
// language of r.
func RenderMedicineRecord(w http.ResponseWriter, r *http.Request, rec MedicineRecord) error {
	var buf bytes.Buffer
	if err := recordTemplate.Execute(&buf, rec.page(Lang(r))); err != nil {
		return err
	}
	h := w.Header()
	SetHTMLHeaders(h)
	h.Set("Content-Security-Policy", recordCSP)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
	return nil
}

// csvText guards a text cell against formulas in spreadsheets: a cell
// that starts like one gets a leading apostrophe.
func csvText(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func csvNumber(q float64, comma bool) string {
	s := strconv.FormatFloat(q, 'f', -1, 64)
	if comma {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

func isoDate(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format("2006-01-02")
}

// WriteMedicineRecordCSV writes the entries of the record (not the keeper
// data) as CSV in the language of r: UTF-8 with BOM, CRLF, quoting by RFC
// 4180, ISO dates; German with ";" and decimal comma, English with ","
// and point. Quantities are as stored.
func WriteMedicineRecordCSV(w http.ResponseWriter, r *http.Request, rec MedicineRecord) error {
	t := recordCatalog[Lang(r)]
	var buf bytes.Buffer
	buf.WriteRune(0xFEFF) // BOM
	cw := csv.NewWriter(&buf)
	cw.Comma, cw.UseCRLF = t.sep, true
	yesNo := func(b bool) string {
		if b {
			return t.Yes
		}
		return t.No
	}
	rows := [][]string{{t.Type, t.Date, t.Product, t.Quantity, t.Unit, t.Supplier, t.Lot, t.Expiry, t.Apiary, t.Hive, t.Duration,
		t.WithdrawalDays, t.WithdrawalUntil, t.By, t.Vet, t.HeldHead}}
	for _, a := range rec.Acquisitions {
		rows = append(rows, []string{csvText(t.movementType(a.Type)), isoDate(&a.Date), csvText(a.ItemName), csvNumber(a.Quantity, t.comma),
			csvText(a.Unit), csvText(deref(a.Supplier)), csvText(deref(a.LotNumber)), isoDate(a.ExpiryDate), "", "", "", "", "", "", "",
			yesNo(a.Held)})
	}
	for _, d := range rec.Administrations {
		var quantity, days string
		if d.Quantity != nil {
			quantity = csvNumber(*d.Quantity, t.comma)
		}
		if d.WithdrawalPeriodDays != nil {
			days = strconv.Itoa(*d.WithdrawalPeriodDays)
		}
		rows = append(rows, []string{csvText(t.Administration), isoDate(&d.Date), csvText(d.Product), quantity, csvText(d.Unit), "",
			csvText(deref(d.LotNumber)), "", csvText(deref(d.ApiaryName)), csvText(d.HiveName), csvText(deref(d.Duration)), days,
			isoDate(withdrawalUntil(d)), csvText(deref(d.By)), "", yesNo(d.Held)})
	}
	if err := cw.WriteAll(rows); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="bestandsbuch-`+strconv.Itoa(rec.Year)+`.csv"`)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
	return nil
}
