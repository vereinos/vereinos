package ui

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Honey labels of a filling on A4 label sheets, as a page to print.
//
// The content of a label is a template after assumptions nobody has
// checked yet (R1 and R3 of docs/konzept-imkerei-etappe3.md): the name
// with "Honig" in front, the best-before date, the lot as
// "L <number>", the country of origin, name and address of the keeper and
// an optional extra line. Change it here, in labelsTemplate and
// labelCatalog, once it is checked. The net quantity with figures as high
// as the Fertigpackungsverordnung asks for follows the approved rule R2.

//go:embed honeylabels.css
var labelsCSS string

var labelsCSP = styleCSP(labelsCSS)

// styleCSP is the CSP of a page with the one inline style css and nothing
// else.
func styleCSP(css string) string {
	sum := sha256.Sum256([]byte(css))
	return "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// LabelFormat is an A4 sheet of labels (label-formats.ts of Stockkarte);
// its measures are in honeylabels.css under the class "f" + ID.
type LabelFormat struct {
	ID            string
	Columns, Rows int
	// Large labels get larger type.
	Large bool
}

// PerSheet is the number of labels on a sheet.
func (f LabelFormat) PerSheet() int { return f.Columns * f.Rows }

// LabelFormats are the sheets the page knows, the first is the default.
var LabelFormats = []LabelFormat{
	{ID: "70x37", Columns: 3, Rows: 8},
	{ID: "70x42", Columns: 3, Rows: 7},
	{ID: "63x38", Columns: 3, Rows: 7},
	{ID: "105x74", Columns: 2, Rows: 4, Large: true},
}

// FindLabelFormat returns the format of id.
func FindLabelFormat(id string) (LabelFormat, bool) {
	for _, f := range LabelFormats {
		if f.ID == id {
			return f, true
		}
	}
	return LabelFormat{}, false
}

// LabelSheets lays out skip empty fields and then count labels on sheets
// of perSheet fields: true is a label, false an empty field.
func LabelSheets(count, skip, perSheet int) [][]bool {
	var sheets [][]bool
	for i := 0; i < skip+count; i++ {
		if i%perSheet == 0 {
			sheets = append(sheets, make([]bool, 0, perSheet))
		}
		last := len(sheets) - 1
		sheets[last] = append(sheets[last], i >= skip)
	}
	return sheets
}

// HoneyLabels is what the label page prints.
type HoneyLabels struct {
	Format      LabelFormat
	Count, Skip int
	HoneyType   string
	LotNumber   string
	FillWeightG int
	BestBefore  time.Time
	// Origin is the country of origin; nil is the default of the
	// language, empty prints no line.
	Origin *string
	Extra  string
	// Keeper gives name and address; RegistrationNumber is not printed.
	Keeper Keeper
	// Unconfirmed: the lot has withdrawal conflicts nobody confirmed.
	Unconfirmed bool
	// Location is the time zone of the club for the best-before date; nil
	// means UTC.
	Location *time.Location
}

type labelTexts struct {
	Title, Honey, BestBefore, Origin, DefaultOrigin string
	// HowToPrint, Template, KeeperMissing and Unconfirmed are hints on the
	// screen only.
	HowToPrint, Template, KeeperMissing, Unconfirmed string
	Sheet                                            string
	dateFormat                                       string
	comma                                            bool
}

var labelCatalog = map[string]labelTexts{
	"de": {
		Title: "Honigetiketten", Honey: "Honig", BestBefore: "mindestens haltbar bis", Origin: "Ursprungsland:",
		DefaultOrigin: "Deutschland",
		HowToPrint: "Zum Drucken im Menü des Browsers „Drucken“ wählen (am Computer Strg+P), dort „Ränder: keine“ und " +
			"„Tatsächliche Größe“ (100 %). Dieser Hinweis steht nicht auf dem Ausdruck.",
		Template: "Der Inhalt der Etiketten ist eine Vorlage nach nicht geprüften Annahmen. Lassen Sie das Etikett vor dem ersten Druck " +
			"von Ihrem Imkerverein oder der Lebensmittelüberwachung prüfen.",
		KeeperMissing: "Name oder Anschrift fehlen in den Betriebsdaten; sie gehören aufs Etikett. Ergänzen Sie sie im Modul unter „Betriebsdaten“.",
		Unconfirmed:   "Die Honigcharge enthält Honig aus einer Ernte in einer Wartezeit, und das ist noch nicht bestätigt.",
		Sheet:         "Bogen",
		dateFormat:    "02.01.2006",
		comma:         true,
	},
	"en": {
		Title: "Honey labels", Honey: "Honey", BestBefore: "best before", Origin: "Country of origin:",
		DefaultOrigin: "Germany",
		HowToPrint: "To print, choose “Print” in the browser menu (Ctrl+P on a computer), then “Margins: none” and " +
			"“Actual size” (100 %). This note is not part of the printout.",
		Template: "The content of the labels is a template after unchecked assumptions. Have the label checked by your beekeeping " +
			"association or the food authority before printing it the first time.",
		KeeperMissing: "Name or address are missing in the keeper data; they belong on the label. Add them in the module under “Keeper data”.",
		Unconfirmed:   "The honey batch contains honey of a harvest in a withdrawal period, and nobody confirmed that yet.",
		Sheet:         "Sheet",
		dateFormat:    "2006-01-02",
	},
}

// fillWeightClass is the class of the net quantity: figures at least 2,
// 3, 4 or 6 mm high by quantity (Fertigpackungsverordnung § 7).
func fillWeightClass(g int) string {
	switch {
	case g <= 50:
		return "w2"
	case g <= 200:
		return "w3"
	case g <= 1000:
		return "w4"
	}
	return "w6"
}

// netQuantity is a fill weight of g grams as printed: below 1000 g in g,
// else in kg with at most three decimals and no trailing zeros, with a
// decimal comma if comma.
func netQuantity(g int, comma bool) string {
	if g < 1000 {
		return strconv.Itoa(g) + " g"
	}
	kg := strconv.Itoa(g / 1000)
	if frac := strings.TrimRight(fmt.Sprintf("%03d", g%1000), "0"); frac != "" {
		sep := "."
		if comma {
			sep = ","
		}
		kg += sep + frac
	}
	return kg + " kg"
}

type labelSheet struct {
	N      int
	Fields []bool
}

type labelPage struct {
	Lang, Title                string
	T                          labelTexts
	FormatClass                string
	Large                      bool
	Sheets                     []labelSheet
	Prefix                     bool
	HoneyType, Quantity, Class string
	BestBefore, Lot, Origin    string
	Extra, Address             string
	KeeperMissing, Unconfirmed bool
}

func (l HoneyLabels) page(lang string) labelPage {
	t := labelCatalog[lang]
	loc := l.Location
	if loc == nil {
		loc = time.UTC
	}
	origin := t.DefaultOrigin
	if l.Origin != nil {
		origin = strings.TrimSpace(*l.Origin)
	}
	var address []string
	for _, s := range []*string{l.Keeper.Name, l.Keeper.Address} {
		for _, line := range strings.Split(deref(s), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				address = append(address, line)
			}
		}
	}
	lot := "L " + l.LotNumber
	var sheets []labelSheet
	for i, f := range LabelSheets(l.Count, l.Skip, l.Format.PerSheet()) {
		sheets = append(sheets, labelSheet{N: i + 1, Fields: f})
	}
	return labelPage{
		Lang: lang, Title: t.Title + " " + lot, T: t, FormatClass: "f" + l.Format.ID, Large: l.Format.Large,
		Sheets: sheets,
		Prefix: !strings.Contains(strings.ToLower(l.HoneyType), strings.ToLower(t.Honey)), HoneyType: l.HoneyType,
		Quantity: netQuantity(l.FillWeightG, t.comma), Class: fillWeightClass(l.FillWeightG),
		BestBefore: l.BestBefore.In(loc).Format(t.dateFormat), Lot: lot, Origin: origin, Extra: strings.TrimSpace(l.Extra),
		Address:       strings.Join(address, " · "),
		KeeperMissing: strings.TrimSpace(deref(l.Keeper.Name)) == "" || strings.TrimSpace(deref(l.Keeper.Address)) == "",
		Unconfirmed:   l.Unconfirmed,
	}
}

// The style is part of the source of the template, not a value: the CSP
// allows exactly these bytes.
var labelsTemplate = template.Must(template.New("labels").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.Title}}</title>
<style>` + labelsCSS + `</style>
</head>
<body>
<div class="hint" role="note">
<h1>{{.Title}}</h1>
{{if .Unconfirmed}}<p class="warn">{{.T.Unconfirmed}}</p>
{{end}}{{if .KeeperMissing}}<p class="warn">{{.T.KeeperMissing}}</p>
{{end}}<p>{{.T.HowToPrint}}</p>
<p>{{.T.Template}}</p>
</div>
<main class="sheets">
{{range .Sheets}}<div class="sheet {{$.FormatClass}}{{if $.Large}} large{{end}}" role="region" aria-label="{{$.T.Sheet}} {{.N}}">
{{range .Fields}}{{if .}}{{template "label" $}}{{else}}<div class="empty"></div>
{{end}}{{end}}</div>
{{end}}</main>
</body>
</html>
{{define "label"}}<div class="label">
<div>{{if .Prefix}}<p class="prefix">{{.T.Honey}}</p>{{end}}<p class="name">{{.HoneyType}}</p>{{if .Origin}}<p>{{.T.Origin}} {{.Origin}}</p>{{end}}</div>
<div class="middle"><p class="qty {{.Class}}">{{.Quantity}}</p><div class="right"><p>{{.T.BestBefore}} {{.BestBefore}}</p><p class="lot">{{.Lot}}</p></div></div>
<div>{{if .Extra}}<p>{{.Extra}}</p>{{end}}<p class="address">{{.Address}}</p></div>
</div>
{{end}}`))

// RenderHoneyLabels writes the label sheets as a page to print, in the
// language of r.
func RenderHoneyLabels(w http.ResponseWriter, r *http.Request, l HoneyLabels) error {
	return renderStyled(w, labelsTemplate, labelsCSP, l.page(Lang(r)))
}

// renderStyled executes tmpl with data into a buffer and writes it with
// the HTML headers and csp.
func renderStyled(w http.ResponseWriter, tmpl *template.Template, csp string, data any) error {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return err
	}
	h := w.Header()
	SetHTMLHeaders(h)
	h.Set("Content-Security-Policy", csp)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
	return nil
}
