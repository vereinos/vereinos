package ui

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// The year report of a keeper as a page to print and as CSV: numbers and
// the names of hives and apiaries only, never notes. Like the medicine
// record, the page has one inline style allowed by its hash and no
// script.

//go:embed yearreport.css
var yearCSS string

var yearCSP = styleCSP(yearCSS)

// YearReport is a year report as the page and the CSV show it.
type YearReport struct {
	store.YearReport
	// Created is when the page was made, shown as a day of Location.
	Created  time.Time
	Location *time.Location
}

type yearTexts struct {
	Calendar, BeeYear, Period, Total, ByHive, HoneyByApiary, ActiveByApiary string
	Hive, Apiary, Honey, Feed, FeedUnweighed, Treatments, Inspections       string
	Wintered, Overwintered, Losses, Active, Kg, Count, None, Created, Kind  string
	KindHive, KindTotal, KindHoney, KindActive                              string
	// Winter explains the winter days, with the day of wintering and the
	// day the winter ends; Cutoff the day hives are counted.
	Winter, Cutoff, ZoneNote, HowToPrint string
	dateFormat                           string
	comma                                bool
	sep                                  rune
	file                                 string
}

var yearCatalog = map[string]yearTexts{
	"de": {
		Calendar: "Jahresübersicht %d", BeeYear: "Jahresübersicht Bienenjahr %d/%02d", Period: "Zeitraum %s bis %s",
		Total: "Insgesamt", ByHive: "Je Volk", HoneyByApiary: "Honig je Stand der Ernte", ActiveByApiary: "Völker am Stichtag je Stand",
		Hive: "Volk", Apiary: "Stand", Honey: "Honig (kg)", Feed: "Futter (kg)", FeedUnweighed: "Fütterungen ohne Gewicht",
		Treatments: "Behandlungen", Inspections: "Durchsichten", Wintered: "Eingewintert", Overwintered: "Ausgewintert",
		Losses: "Winterverluste", Active: "Völker am Stichtag", Kg: "kg", Count: "Völker", None: "Keine Einträge", Created: "Erstellt am",
		Kind: "Art", KindHive: "Volk", KindTotal: "Insgesamt", KindHoney: "Honig je Stand", KindActive: "Völker je Stand",
		Winter:   "Eingewintert zählt die aktiven Völker am %s, ausgewintert die am %s, Verluste die Völker, die dazwischen eingegangen sind.",
		Cutoff:   "Stichtag der Völkerzahl: %s. Gezählt werden aktive Völker.",
		ZoneNote: "Datumsangaben gelten in der Zeitzone des Vereins",
		HowToPrint: "Zum Drucken oder Speichern als PDF wählen Sie im Menü des Browsers „Drucken“ (am Computer Strg+P). " +
			"Dieser Hinweis steht nicht auf dem Ausdruck.",
		dateFormat: "02.01.2006", comma: true, sep: ';', file: "jahresuebersicht",
	},
	"en": {
		Calendar: "Year report %d", BeeYear: "Year report bee year %d/%02d", Period: "Period %s to %s",
		Total: "Total", ByHive: "By hive", HoneyByApiary: "Honey by apiary of the harvest", ActiveByApiary: "Hives on the cutoff day by apiary",
		Hive: "Hive", Apiary: "Apiary", Honey: "Honey (kg)", Feed: "Feed (kg)", FeedUnweighed: "Feedings without weight",
		Treatments: "Treatments", Inspections: "Inspections", Wintered: "Wintered", Overwintered: "Overwintered",
		Losses: "Winter losses", Active: "Hives on the cutoff day", Kg: "kg", Count: "Hives", None: "No entries", Created: "Created on",
		Kind: "Type", KindHive: "Hive", KindTotal: "Total", KindHoney: "Honey by apiary", KindActive: "Hives by apiary",
		Winter:   "Wintered counts the active hives on %s, overwintered those on %s, losses the hives that died in between.",
		Cutoff:   "Cutoff day of the hive count: %s. Active hives are counted.",
		ZoneNote: "Dates are in the time zone of the club",
		HowToPrint: "To print or save as PDF, choose “Print” in the browser menu (Ctrl+P on a computer). " +
			"This note is not part of the printout.",
		dateFormat: "2006-01-02", comma: false, sep: ',', file: "year-report",
	},
}

func (rep YearReport) loc() *time.Location {
	if rep.Location == nil {
		return time.UTC
	}
	return rep.Location
}

func (t yearTexts) title(rep YearReport) string {
	if rep.Basis == store.BasisBeeYear {
		return fmt.Sprintf(t.BeeYear, rep.Year, (rep.Year+1)%100)
	}
	return fmt.Sprintf(t.Calendar, rep.Year)
}

func (t yearTexts) day(d time.Time, loc *time.Location) string { return d.In(loc).Format(t.dateFormat) }

// yearRow is a row of the page: a name, maybe an apiary, and numbers.
type yearRow struct {
	Name, Apiary string
	Cells        []string
}

type yearPage struct {
	Lang, CSS, Title, Period, Winter, Cutoff string
	T                                        yearTexts
	Total                                    []string
	Hives                                    []yearRow
	Honey, Active                            []yearRow
	Created, Zone                            string
}

func (t yearTexts) figures(f store.YearFigures) []string {
	return []string{FormatQuantity(f.HoneyKg, t.comma), FormatQuantity(f.FeedKg, t.comma), strconv.Itoa(f.FeedUnweighed), strconv.Itoa(f.Treatments),
		strconv.Itoa(f.Inspections), strconv.Itoa(f.Wintered), strconv.Itoa(f.Overwintered), strconv.Itoa(f.Losses), strconv.Itoa(f.Active)}
}

func (rep YearReport) page(lang string) yearPage {
	t := yearCatalog[lang]
	loc := rep.loc()
	p := yearPage{
		Lang: lang, Title: t.title(rep), T: t, Total: t.figures(rep.Total),
		Period:  fmt.Sprintf(t.Period, t.day(rep.From, loc), t.day(rep.To, loc)),
		Winter:  fmt.Sprintf(t.Winter, t.day(rep.WinterStart, loc), t.day(rep.WinterEnd, loc)),
		Cutoff:  fmt.Sprintf(t.Cutoff, t.day(rep.Cutoff, loc)),
		Created: t.day(rep.Created, loc), Zone: loc.String(),
	}
	for _, h := range rep.Hives {
		p.Hives = append(p.Hives, yearRow{Name: h.Name, Apiary: h.ApiaryName, Cells: t.figures(h.YearFigures)})
	}
	for _, a := range rep.HoneyByApiary {
		p.Honey = append(p.Honey, yearRow{Name: a.Name, Cells: []string{FormatQuantity(a.Kg, t.comma)}})
	}
	for _, a := range rep.ActiveByApiary {
		p.Active = append(p.Active, yearRow{Name: a.Name, Cells: []string{strconv.Itoa(a.Count)}})
	}
	return p
}

var yearTemplate = template.Must(template.New("year").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.Title}}</title>
<style>` + yearCSS + `</style>
</head>
<body>
<div class="hint" role="note"><p>{{.T.HowToPrint}}</p></div>
<header>
<h1>{{.Title}}</h1>
<p class="period">{{.Period}}</p>
</header>
<main>
<h2>{{.T.Total}}</h2>
<div class="scroll" tabindex="0" role="region" aria-label="{{.T.Total}}">
<table class="wide">
<caption class="sr-only">{{.T.Total}}</caption>
<thead><tr>{{template "head" .T}}</tr></thead>
<tbody><tr>{{range .Total}}<td class="num">{{.}}</td>{{end}}</tr></tbody>
</table>
</div>
<h2>{{.T.HoneyByApiary}}</h2>
<table>
<caption class="sr-only">{{.T.HoneyByApiary}}</caption>
<thead><tr><th scope="col">{{.T.Apiary}}</th><th scope="col" class="num">{{.T.Honey}}</th></tr></thead>
<tbody>
{{range .Honey}}<tr><th scope="row">{{.Name}}</th>{{range .Cells}}<td class="num">{{.}}</td>{{end}}</tr>
{{else}}<tr><td class="none" colspan="2">{{.T.None}}</td></tr>
{{end}}</tbody>
</table>
<h2>{{.T.ActiveByApiary}}</h2>
<table>
<caption class="sr-only">{{.T.ActiveByApiary}}</caption>
<thead><tr><th scope="col">{{.T.Apiary}}</th><th scope="col" class="num">{{.T.Count}}</th></tr></thead>
<tbody>
{{range .Active}}<tr><th scope="row">{{.Name}}</th>{{range .Cells}}<td class="num">{{.}}</td>{{end}}</tr>
{{else}}<tr><td class="none" colspan="2">{{.T.None}}</td></tr>
{{end}}</tbody>
</table>
<h2>{{.T.ByHive}}</h2>
<div class="scroll" tabindex="0" role="region" aria-label="{{.T.ByHive}}">
<table class="wide">
<caption class="sr-only">{{.T.ByHive}}</caption>
<thead><tr><th scope="col">{{.T.Hive}}</th><th scope="col">{{.T.Apiary}}</th>{{template "head" .T}}</tr></thead>
<tbody>
{{range .Hives}}<tr><th scope="row">{{.Name}}</th><td>{{.Apiary}}</td>{{range .Cells}}<td class="num">{{.}}</td>{{end}}</tr>
{{else}}<tr><td class="none" colspan="11">{{.T.None}}</td></tr>
{{end}}</tbody>
</table>
</div>
</main>
<footer>
<p>{{.Winter}}</p>
<p>{{.Cutoff}}</p>
<p>{{.T.Created}} {{.Created}}. {{.T.ZoneNote}} ({{.Zone}}).</p>
</footer>
</body>
</html>
{{define "head"}}<th scope="col" class="num">{{.Honey}}</th><th scope="col" class="num">{{.Feed}}</th><th scope="col" class="num">{{.FeedUnweighed}}</th><th scope="col" class="num">{{.Treatments}}</th><th scope="col" class="num">{{.Inspections}}</th><th scope="col" class="num">{{.Wintered}}</th><th scope="col" class="num">{{.Overwintered}}</th><th scope="col" class="num">{{.Losses}}</th><th scope="col" class="num">{{.Active}}</th>{{end}}`))

// RenderYearReport writes the year report as a page to print, in the
// language of r.
func RenderYearReport(w http.ResponseWriter, r *http.Request, rep YearReport) error {
	return renderStyled(w, yearTemplate, yearCSP, rep.page(Lang(r)))
}

// WriteYearReportCSV writes the year report as CSV in the language of r,
// as WriteMedicineRecordCSV does, but numbers always with a point: a row
// per hive, the total, and the honey and the hives on the cutoff day by
// apiary. Names are guarded against formulas.
func WriteYearReportCSV(w http.ResponseWriter, r *http.Request, rep YearReport) error {
	t := yearCatalog[Lang(r)]
	var buf bytes.Buffer
	buf.WriteRune(0xFEFF) // BOM
	cw := csv.NewWriter(&buf)
	cw.Comma, cw.UseCRLF = t.sep, true
	figures := func(f store.YearFigures) []string {
		return []string{csvNumber(round3(f.HoneyKg), false), csvNumber(round3(f.FeedKg), false), strconv.Itoa(f.FeedUnweighed),
			strconv.Itoa(f.Treatments), strconv.Itoa(f.Inspections), strconv.Itoa(f.Wintered), strconv.Itoa(f.Overwintered),
			strconv.Itoa(f.Losses), strconv.Itoa(f.Active)}
	}
	rows := [][]string{{t.Kind, t.Hive, t.Apiary, t.Honey, t.Feed, t.FeedUnweighed, t.Treatments, t.Inspections, t.Wintered, t.Overwintered,
		t.Losses, t.Active}}
	for _, h := range rep.Hives {
		rows = append(rows, append([]string{csvText(t.KindHive), csvText(h.Name), csvText(h.ApiaryName)}, figures(h.YearFigures)...))
	}
	rows = append(rows, append([]string{csvText(t.KindTotal), "", ""}, figures(rep.Total)...))
	for _, a := range rep.HoneyByApiary {
		rows = append(rows, []string{csvText(t.KindHoney), "", csvText(a.Name), csvNumber(round3(a.Kg), false), "", "", "", "", "", "", "", ""})
	}
	for _, a := range rep.ActiveByApiary {
		rows = append(rows, []string{csvText(t.KindActive), "", csvText(a.Name), "", "", "", "", "", "", "", "", strconv.Itoa(a.Count)})
	}
	if err := cw.WriteAll(rows); err != nil {
		return err
	}
	name := t.file + "-" + strconv.Itoa(rep.Year)
	if rep.Basis == store.BasisBeeYear {
		name += fmt.Sprintf("-%02d", (rep.Year+1)%100)
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+name+`.csv"`)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
	return nil
}

// round3 rounds to three decimals, grams of a kg.
func round3(v float64) float64 {
	f, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'f', 3, 64), 64)
	return f
}
