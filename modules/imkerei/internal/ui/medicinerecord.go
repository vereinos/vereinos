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
	// Location is the time zone of the club; dates of entries and Created
	// show the day there. Nil means UTC.
	Location *time.Location
}

func (rec MedicineRecord) loc() *time.Location {
	if rec.Location == nil {
		return time.UTC
	}
	return rec.Location
}

type recordTexts struct {
	Title, Keeper, Name, Address, Registration         string
	Acquisitions, Administrations, None                string
	Date, Type, Product, Quantity, Supplier, Lot       string
	Expiry, Unit, Apiary, Hive, ApiaryHive, Duration   string
	WithdrawalDays, WithdrawalUntil, By, Vet, HeldHead string
	Purchase, Adjustment, Administration               string
	Held, Created, Receipts, Yes, No                   string
	// ZoneNote precedes the name of the club time zone; ExpiryNote says
	// that expiry dates are not converted to it.
	ZoneNote, ExpiryNote string
	// HowToPrint and KeeperMissing are the hint on the screen only;
	// FillIn is the text alternative of a line to fill in.
	HowToPrint, KeeperMissing, FillIn string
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
		ZoneNote:   "Datumsangaben gelten in der Zeitzone des Vereins",
		ExpiryNote: "Das Ablaufdatum der Charge ist ein Kalenderdatum (UTC) und wird nicht umgerechnet.",
		HowToPrint: "Zum Drucken oder Speichern als PDF wählen Sie im Menü des Browsers „Drucken“ (am Computer Strg+P). " +
			"Dieser Hinweis steht nicht auf dem Ausdruck. Fehlende Angaben tragen Sie auf dem Ausdruck von Hand ein.",
		KeeperMissing: "Name, Anschrift oder Registriernummer des Betriebs fehlen. Hinterlegen lassen sie sich künftig im Modul unter " +
			"„Betriebsdaten“; die Eingabe dafür kommt mit der nächsten Version der Oberfläche. Bis dahin füllen Sie die Linien oben von Hand aus.",
		FillIn:     "zum Ausfüllen von Hand",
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
		ZoneNote:   "Dates are in the time zone of the club",
		ExpiryNote: "The expiry date of a batch is a calendar date (UTC) and is not converted.",
		HowToPrint: "To print or save as PDF, choose “Print” in the browser menu (Ctrl+P on a computer). " +
			"This note is not part of the printout. Fill in missing details by hand on the printout.",
		KeeperMissing: "The name, address or registration number of the holding is missing. You will be able to store them in the module " +
			"under “Keeper data”; the form for that comes with the next version of the interface. Until then, fill in the lines above by hand.",
		FillIn:     "to fill in by hand",
		dateFormat: "2006-01-02", comma: false, sep: ',',
	},
}

// cell is a cell of the page: text, lines of text, or a line to fill in
// with Label as its text alternative.
type cell struct {
	Text  string
	Lines []string
	Fill  bool
	Label string
	Num   bool
	Held  bool
}

func (t recordTexts) fill() cell { return cell{Fill: true, Label: t.FillIn} }

func text(s *string) cell {
	if s == nil {
		return cell{}
	}
	return cell{Text: *s}
}

// required is s, or a line when s is missing or blank.
func (t recordTexts) required(s *string) cell {
	if s == nil || strings.TrimSpace(*s) == "" {
		return t.fill()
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

func (t recordTexts) date(d time.Time, loc *time.Location) string {
	return d.In(loc).Format(t.dateFormat)
}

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
	AnyHeld, KeeperMissing        bool
	Created, Zone                 string
}

func (rec MedicineRecord) page(lang string) recordPage {
	t := recordCatalog[lang]
	loc := rec.loc()
	p := recordPage{
		Lang: lang, Year: rec.Year, T: t, Created: t.date(rec.Created, loc), Zone: loc.String(),
		Name: t.required(rec.Keeper.Name), Registration: t.required(rec.Keeper.RegistrationNumber), Address: t.required(rec.Keeper.Address),
	}
	p.KeeperMissing = p.Name.Fill || p.Address.Fill || p.Registration.Fill
	if !p.Address.Fill {
		p.Address = cell{Lines: strings.Split(p.Address.Text, "\n")}
	}
	for _, a := range rec.Acquisitions {
		var expiry cell
		if a.ExpiryDate != nil {
			expiry.Text = t.date(*a.ExpiryDate, time.UTC) // a calendar day stored as midnight UTC
		}
		p.Acquisitions = append(p.Acquisitions, []cell{
			{Text: t.date(a.Date, loc), Held: a.Held}, {Text: t.movementType(a.Type)}, {Text: a.ItemName},
			{Text: FormatQuantity(a.Quantity, t.comma) + " " + a.Unit, Num: true}, text(a.Supplier), text(a.LotNumber), expiry,
		})
		p.AnyHeld = p.AnyHeld || a.Held
	}
	for _, d := range rec.Administrations {
		quantity, days, until := t.fill(), t.fill(), t.fill()
		if d.Quantity != nil {
			quantity = cell{Text: FormatQuantity(*d.Quantity, t.comma) + " " + d.Unit, Num: true}
		}
		if d.WithdrawalPeriodDays != nil {
			days = cell{Text: strconv.Itoa(*d.WithdrawalPeriodDays), Num: true}
			until = cell{Text: t.date(*withdrawalUntil(d), loc)}
		}
		var place []string
		for _, s := range []string{deref(d.ApiaryName), d.HiveName} {
			if strings.TrimSpace(s) != "" {
				place = append(place, s)
			}
		}
		where := t.fill()
		if len(place) > 0 {
			where = cell{Text: strings.Join(place, " / ")}
		}
		p.Administrations = append(p.Administrations, []cell{
			{Text: t.date(d.Date, loc), Held: d.Held}, {Text: d.Product}, quantity, text(d.LotNumber), where, t.required(d.Duration),
			days, until, text(d.By), t.fill(),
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
<div class="hint" role="note">
<p>{{.T.HowToPrint}}</p>
{{if .KeeperMissing}}<p>{{.T.KeeperMissing}}</p>
{{end}}</div>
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
<div class="scroll" tabindex="0" role="region" aria-label="{{.T.Acquisitions}}">
<table>
<caption class="sr-only">{{.T.Acquisitions}}</caption>
<thead><tr><th scope="col">{{.T.Date}}</th><th scope="col">{{.T.Type}}</th><th scope="col">{{.T.Product}}</th><th scope="col">{{.T.Quantity}}</th><th scope="col">{{.T.Supplier}}</th><th scope="col">{{.T.Lot}}</th><th scope="col">{{.T.Expiry}}</th></tr></thead>
<tbody>
{{range .Acquisitions}}<tr>{{range .}}<td{{if .Num}} class="num"{{end}}>{{template "cell" .}}</td>{{end}}</tr>
{{else}}<tr><td class="none" colspan="7">{{.T.None}}</td></tr>
{{end}}</tbody>
</table>
</div>
<h2>{{.T.Administrations}}</h2>
<div class="scroll" tabindex="0" role="region" aria-label="{{.T.Administrations}}">
<table>
<caption class="sr-only">{{.T.Administrations}}</caption>
<thead><tr><th scope="col">{{.T.Date}}</th><th scope="col">{{.T.Product}}</th><th scope="col">{{.T.Quantity}}</th><th scope="col">{{.T.Lot}}</th><th scope="col">{{.T.ApiaryHive}}</th><th scope="col">{{.T.Duration}}</th><th scope="col">{{.T.WithdrawalDays}}</th><th scope="col">{{.T.WithdrawalUntil}}</th><th scope="col">{{.T.By}}</th><th scope="col">{{.T.Vet}}</th></tr></thead>
<tbody>
{{range .Administrations}}<tr>{{range .}}<td{{if .Num}} class="num"{{end}}>{{template "cell" .}}</td>{{end}}</tr>
{{else}}<tr><td class="none" colspan="10">{{.T.None}}</td></tr>
{{end}}</tbody>
</table>
</div>
{{if .AnyHeld}}<p class="note">{{.T.Held}}</p>
{{end}}</main>
<footer>
<p>{{.T.Created}} {{.Created}}</p>
<p>{{.T.ZoneNote}} ({{.Zone}}). {{.T.ExpiryNote}}</p>
<p>{{.T.Receipts}}</p>
</footer>
</body>
</html>
{{define "cell"}}{{if .Fill}}<span class="fill"><span class="sr-only">{{.Label}}</span></span>{{else if .Lines}}{{range $i, $l := .Lines}}{{if $i}}<br>{{end}}{{$l}}{{end}}{{else}}{{.Text}}{{end}}{{if .Held}} *{{end}}{{end}}`))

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
// that starts like one, also after leading spaces, gets a leading
// apostrophe.
func csvText(s string) string {
	if t := strings.TrimLeft(s, " "); t != "" && strings.ContainsRune("=+-@\t\r", rune(t[0])) {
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

func isoDate(t *time.Time, loc *time.Location) string {
	if t == nil {
		return ""
	}
	return t.In(loc).Format("2006-01-02")
}

// WriteMedicineRecordCSV writes the entries of the record (not the keeper
// data) as CSV in the language of r: UTF-8 with BOM, CRLF, quoting by RFC
// 4180, ISO dates; German with ";" and decimal comma, English with ","
// and point. Quantities are as stored.
func WriteMedicineRecordCSV(w http.ResponseWriter, r *http.Request, rec MedicineRecord) error {
	t := recordCatalog[Lang(r)]
	loc := rec.loc()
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
		rows = append(rows, []string{csvText(t.movementType(a.Type)), isoDate(&a.Date, loc), csvText(a.ItemName), csvNumber(a.Quantity, t.comma),
			csvText(a.Unit), csvText(deref(a.Supplier)), csvText(deref(a.LotNumber)), isoDate(a.ExpiryDate, time.UTC), "", "", "", "", "", "", "",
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
		rows = append(rows, []string{csvText(t.Administration), isoDate(&d.Date, loc), csvText(d.Product), quantity, csvText(d.Unit), "",
			csvText(deref(d.LotNumber)), "", csvText(deref(d.ApiaryName)), csvText(d.HiveName), csvText(deref(d.Duration)), days,
			isoDate(withdrawalUntil(d), loc), csvText(deref(d.By)), "", yesNo(d.Held)})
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
