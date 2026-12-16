package ui

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"html/template"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// The trace of a honey lot (harvests, hives, treatments, fillings) as a
// page to print and as CSV; the page has one inline style and nothing
// else, like the medicine record.

//go:embed honeytrace.css
var traceCSS string

var traceCSP = styleCSP(traceCSS)

// HoneyTrace is the trace of a lot as the page and the CSV show it.
type HoneyTrace struct {
	store.LotTrace
	// WindowDays is how far back treatments count.
	WindowDays int
	// Created is when the page was made.
	Created time.Time
	// Location is the time zone of the club; nil means UTC.
	Location *time.Location
}

func (tr HoneyTrace) loc() *time.Location {
	if tr.Location == nil {
		return time.UTC
	}
	return tr.Location
}

type traceTexts struct {
	Title, Lot, HoneyType, Quantity, Created, Ack, Harvests, Fillings, None string
	Kind, Harvest, Filling, Date, Apiary, Hive, Deleted, Frames, Honey      string
	Unit, TreatmentDate, Product, WithdrawalDays, WithdrawalUntil           string
	Conflict, JarType, FillWeight, Jars, HoneyKg, BestBefore, StockLeft     string
	Note, Yes, No, ZoneNote, HowToPrint, Unconfirmed                        string
	// Window tells how far treatments count back; %d is the number of
	// days.
	Window      string
	HiveDeleted string
	// dateFormat and timeFormat are layouts of the page; comma tells
	// whether decimals take a comma; sep separates CSV cells.
	dateFormat, timeFormat string
	comma                  bool
	sep                    rune
	file                   string
}

var traceCatalog = map[string]traceTexts{
	"de": {
		Title: "Rückverfolgung", Lot: "Losnummer", HoneyType: "Sorte", Quantity: "Menge", Created: "Erstellt am",
		Ack: "Wartezeit geprüft", Harvests: "Ernten, Völker und Behandlungen", Fillings: "Abfüllungen", None: "Keine Einträge",
		Kind: "Art", Harvest: "Ernte", Filling: "Abfüllung", Date: "Datum", Apiary: "Stand", Hive: "Volk", Deleted: "gelöscht",
		Frames: "Waben", Honey: "Honig", Unit: "Einheit", TreatmentDate: "Behandlung am", Product: "Mittel",
		WithdrawalDays: "Wartezeit (Tage)", WithdrawalUntil: "Wartezeit bis", Conflict: "Konflikt", JarType: "Gebinde",
		FillWeight: "Füllgewicht (g)", Jars: "Stück", HoneyKg: "Honig (kg)", BestBefore: "Mindestens haltbar bis",
		StockLeft: "Bestand", Note: "Notiz", Yes: "ja", No: "nein",
		ZoneNote: "Datumsangaben gelten in der Zeitzone des Vereins",
		HowToPrint: "Zum Drucken oder Speichern als PDF wählen Sie im Menü des Browsers „Drucken“ (am Computer Strg+P). " +
			"Dieser Hinweis steht nicht auf dem Ausdruck.",
		Unconfirmed: "Die Honigcharge enthält Honig aus einer Ernte in einer Wartezeit, und das ist noch nicht bestätigt.",
		Window:      "Behandlungen der Völker in den %d Tagen bis zum Erntetag.", HiveDeleted: "Volk gelöscht",
		dateFormat: "02.01.2006", timeFormat: "02.01.2006 15:04", comma: true, sep: ';', file: "rueckverfolgung",
	},
	"en": {
		Title: "Trace", Lot: "Lot number", HoneyType: "Honey type", Quantity: "Quantity", Created: "Created on",
		Ack: "Withdrawal checked", Harvests: "Harvests, hives and treatments", Fillings: "Fillings", None: "No entries",
		Kind: "Type", Harvest: "Harvest", Filling: "Filling", Date: "Date", Apiary: "Apiary", Hive: "Hive", Deleted: "deleted",
		Frames: "Frames", Honey: "Honey", Unit: "Unit", TreatmentDate: "Treated on", Product: "Product",
		WithdrawalDays: "Withdrawal period (days)", WithdrawalUntil: "Withdrawal until", Conflict: "Conflict", JarType: "Container",
		FillWeight: "Fill weight (g)", Jars: "Items", HoneyKg: "Honey (kg)", BestBefore: "Best before",
		StockLeft: "In stock", Note: "Note", Yes: "yes", No: "no",
		ZoneNote: "Dates are in the time zone of the club",
		HowToPrint: "To print or save as PDF, choose “Print” in the browser menu (Ctrl+P on a computer). " +
			"This note is not part of the printout.",
		Unconfirmed: "The honey batch contains honey of a harvest in a withdrawal period, and nobody confirmed that yet.",
		Window:      "Treatments of the hives in the %d days up to the day of the harvest.", HiveDeleted: "Hive deleted",
		dateFormat: "2006-01-02", timeFormat: "2006-01-02 15:04", comma: false, sep: ',', file: "trace",
	},
}

func (t traceTexts) yesNo(b bool) string {
	if b {
		return t.Yes
	}
	return t.No
}

// traceRow is a hive of a harvest with one of its treatments (or none).
type traceRow struct {
	Harvest   store.TraceHarvest
	Hive      store.TraceHive
	Treatment *store.TraceTreatment
}

func (tr HoneyTrace) rows() []traceRow {
	var out []traceRow
	for _, h := range tr.Harvests {
		for _, hv := range h.Hives {
			if len(hv.Treatments) == 0 {
				out = append(out, traceRow{Harvest: h, Hive: hv})
			}
			for i := range hv.Treatments {
				out = append(out, traceRow{Harvest: h, Hive: hv, Treatment: &hv.Treatments[i]})
			}
		}
	}
	return out
}

func (t traceTexts) hiveName(h store.TraceHive) string {
	if h.HiveID == nil {
		return h.HiveName + " (" + t.Deleted + ")"
	}
	return h.HiveName
}

func optNumber(q *float64, comma bool) string {
	if q == nil {
		return ""
	}
	return FormatQuantity(*q, comma)
}

func optDays(d *int) string {
	if d == nil {
		return ""
	}
	return strconv.Itoa(*d)
}

type tracePage struct {
	Lang, Title                    string
	T                              traceTexts
	Lot, HoneyType, Quantity       string
	Created, Zone                  string
	AckDate, AckNote               string
	Unconfirmed                    bool
	Window                         string
	Harvests, Fillings             [][]cell
	ConflictRows                   []bool
	HarvestColumns, FillingColumns []string
}

func (tr HoneyTrace) page(lang string) tracePage {
	t := traceCatalog[lang]
	loc := tr.loc()
	date := func(d time.Time) string { return d.In(loc).Format(t.dateFormat) }
	l := tr.Lot
	p := tracePage{
		Lang: lang, Title: t.Title + " " + l.LotNumber, T: t, Lot: l.LotNumber, HoneyType: l.HoneyType,
		Quantity: FormatQuantity(l.QuantityKg, t.comma) + " kg", Created: tr.Created.In(loc).Format(t.timeFormat), Zone: loc.String(),
		Unconfirmed: l.NeedsAck(), Window: strings.Replace(t.Window, "%d", strconv.Itoa(tr.WindowDays), 1),
		HarvestColumns: []string{t.Date, t.Apiary, t.Hive, t.Frames, t.Honey, t.TreatmentDate, t.Product, t.WithdrawalUntil, t.Conflict},
		FillingColumns: []string{t.Date, t.JarType, t.Jars, t.HoneyKg, t.BestBefore, t.StockLeft, t.Note},
	}
	if l.Ack != nil {
		p.AckDate, p.AckNote = date(l.Ack.At), l.Ack.Note
	}
	for _, r := range tr.rows() {
		honey := cell{Num: true}
		if r.Hive.HoneyAmount != nil {
			honey.Text = FormatQuantity(*r.Hive.HoneyAmount, t.comma) + " " + r.Hive.HoneyAmountUnit
		}
		row := []cell{{Text: date(r.Harvest.Date)}, {Text: r.Harvest.ApiaryName}, {Text: t.hiveName(r.Hive)},
			{Text: strconv.Itoa(r.Hive.FramesTaken), Num: true}, honey}
		conflict := false
		if tt := r.Treatment; tt != nil {
			var until string
			if tt.WithdrawalUntil != nil {
				until = date(*tt.WithdrawalUntil)
			}
			row = append(row, cell{Text: date(tt.Date)}, cell{Text: tt.Product}, cell{Text: until}, cell{Text: t.yesNo(tt.Conflict)})
			conflict = tt.Conflict
		} else {
			row = append(row, cell{}, cell{}, cell{}, cell{})
		}
		p.Harvests = append(p.Harvests, row)
		p.ConflictRows = append(p.ConflictRows, conflict)
	}
	for _, f := range tr.Fillings {
		p.Fillings = append(p.Fillings, []cell{
			{Text: date(f.Date)}, {Text: f.JarTypeName + " (" + strconv.Itoa(f.FillWeightG) + " g)"},
			{Text: strconv.Itoa(f.JarCount), Num: true}, {Text: FormatQuantity(f.HoneyKg, t.comma), Num: true},
			{Text: date(f.BestBefore)}, {Text: FormatQuantity(f.StockLeft, t.comma), Num: true}, text(f.Note),
		})
	}
	return p
}

var traceTemplate = template.Must(template.New("trace").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.Title}}</title>
<style>` + traceCSS + `</style>
</head>
<body>
<div class="hint" role="note">
<p>{{.T.HowToPrint}}</p>
{{if .Unconfirmed}}<p class="conflict">{{.T.Unconfirmed}}</p>
{{end}}</div>
<header>
<h1>{{.Title}}</h1>
<dl>
<dt>{{.T.Lot}}</dt><dd>{{.Lot}}</dd>
<dt>{{.T.HoneyType}}</dt><dd>{{.HoneyType}}</dd>
<dt>{{.T.Quantity}}</dt><dd>{{.Quantity}}</dd>
<dt>{{.T.Created}}</dt><dd>{{.Created}}</dd>
{{if .AckDate}}<dt>{{.T.Ack}}</dt><dd>{{.AckDate}}: {{.AckNote}}</dd>
{{end}}</dl>
</header>
<main>
<h2>{{.T.Harvests}}</h2>
<p class="note">{{.Window}}</p>
<div class="scroll" tabindex="0" role="region" aria-label="{{.T.Harvests}}">
<table>
<caption class="sr-only">{{.T.Harvests}}</caption>
<thead><tr>{{range .HarvestColumns}}<th scope="col">{{.}}</th>{{end}}</tr></thead>
<tbody>
{{range $i, $r := .Harvests}}<tr{{if index $.ConflictRows $i}} class="conflict"{{end}}>{{range $r}}<td{{if .Num}} class="num"{{end}}>{{.Text}}</td>{{end}}</tr>
{{else}}<tr><td class="none" colspan="9">{{.T.None}}</td></tr>
{{end}}</tbody>
</table>
</div>
<h2>{{.T.Fillings}}</h2>
<div class="scroll" tabindex="0" role="region" aria-label="{{.T.Fillings}}">
<table>
<caption class="sr-only">{{.T.Fillings}}</caption>
<thead><tr>{{range .FillingColumns}}<th scope="col">{{.}}</th>{{end}}</tr></thead>
<tbody>
{{range .Fillings}}<tr>{{range .}}<td{{if .Num}} class="num"{{end}}>{{.Text}}</td>{{end}}</tr>
{{else}}<tr><td class="none" colspan="7">{{.T.None}}</td></tr>
{{end}}</tbody>
</table>
</div>
</main>
<footer>
<p>{{.T.ZoneNote}} ({{.Zone}}).</p>
</footer>
</body>
</html>
`))

// RenderHoneyTrace writes the trace as a page to print, in the language
// of r.
func RenderHoneyTrace(w http.ResponseWriter, r *http.Request, tr HoneyTrace) error {
	return renderStyled(w, traceTemplate, traceCSP, tr.page(Lang(r)))
}

// WriteHoneyTraceCSV writes the trace as CSV in the language of r, as
// WriteMedicineRecordCSV does: a row per hive and treatment of a harvest
// (a hive without treatment has one row), per filling and for the
// confirmation of the withdrawal conflicts; the column Type tells which.
func WriteHoneyTraceCSV(w http.ResponseWriter, r *http.Request, tr HoneyTrace) error {
	t := traceCatalog[Lang(r)]
	loc := tr.loc()
	l := tr.Lot
	var buf bytes.Buffer
	buf.WriteRune(0xFEFF) // BOM
	cw := csv.NewWriter(&buf)
	cw.Comma, cw.UseCRLF = t.sep, true
	rows := [][]string{{t.Kind, t.Lot, t.HoneyType, t.Date, t.Apiary, t.Hive, t.HiveDeleted, t.Frames, t.Honey, t.Unit, t.TreatmentDate,
		t.Product, t.WithdrawalDays, t.WithdrawalUntil, t.Conflict, t.JarType, t.FillWeight, t.Jars, t.HoneyKg, t.BestBefore,
		t.StockLeft, t.Note}}
	head := []string{csvText(l.LotNumber), csvText(l.HoneyType)}
	row := func(kind string, cells ...string) []string {
		return append(append([]string{csvText(kind)}, head...), cells...)
	}
	for _, x := range tr.rows() {
		treatment := make([]string, 5)
		if tt := x.Treatment; tt != nil {
			treatment = []string{isoDate(&tt.Date, loc), csvText(tt.Product), optDays(tt.WithdrawalPeriodDays), isoDate(tt.WithdrawalUntil, loc),
				t.yesNo(tt.Conflict)}
		}
		cells := []string{isoDate(&x.Harvest.Date, loc), csvText(x.Harvest.ApiaryName), csvText(x.Hive.HiveName), t.yesNo(x.Hive.HiveID == nil),
			strconv.Itoa(x.Hive.FramesTaken), optNumber(x.Hive.HoneyAmount, t.comma), csvText(x.Hive.HoneyAmountUnit)}
		cells = append(append(cells, treatment...), "", "", "", "", "", "", "")
		rows = append(rows, row(t.Harvest, cells...))
	}
	if l.Ack != nil {
		cells := append([]string{isoDate(&l.Ack.At, loc)}, make([]string, 17)...)
		rows = append(rows, row(t.Ack, append(cells, csvText(l.Ack.Note))...))
	}
	for _, f := range tr.Fillings {
		cells := append([]string{isoDate(&f.Date, loc)}, make([]string, 11)...)
		cells = append(cells, csvText(f.JarTypeName), strconv.Itoa(f.FillWeightG), strconv.Itoa(f.JarCount), csvNumber(f.HoneyKg, t.comma),
			isoDate(&f.BestBefore, loc), csvNumber(f.StockLeft, t.comma), csvText(deref(f.Note)))
		rows = append(rows, row(t.Filling, cells...))
	}
	if err := cw.WriteAll(rows); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": t.file + "-" + fileSafe(l.LotNumber) + ".csv"}))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
	return nil
}

// fileSafe keeps ASCII letters, digits, "-", "." and "_" of s and makes
// everything else "-".
func fileSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' {
			return r
		}
		return '-'
	}, s)
}
