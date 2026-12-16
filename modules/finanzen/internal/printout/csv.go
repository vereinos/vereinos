package printout

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// The sections of the CSV of the overview.
const (
	sectionAccount    = "Konto"
	sectionArea       = "Bereich"
	sectionCategory   = "Kategorie"
	sectionCostCenter = "Kostenstelle"
	sectionTotal      = "Summe"
)

// CSVName is the file name of the CSV of year.
func CSVName(year int) string {
	return "jahresuebersicht-" + strconv.Itoa(year) + ".csv"
}

// OverviewCSV writes o as CSV for a spreadsheet: UTF-8 with BOM, ";",
// CRLF, decimal comma without thousands separator. One line per account
// (in and out of the account; only these lines fill the last two
// columns, opening and closing balance), area, category in its area,
// cost centre and the total of the Einnahmen-Überschuss-Rechnung.
func OverviewCSV(o store.Overview) ([]byte, error) {
	var c calc
	rows := [][]string{{"Abschnitt", "Bereich", "Schlüssel", "Name", "Einnahmen", "Ausgaben", "Überschuss", "Anfangsbestand", "Endbestand"}}
	line := func(section, area, key, name string, in, out int64) []string {
		rows = append(rows, []string{section, csvText(area), csvText(key), csvText(name), csvAmount(in), csvAmount(out), csvAmount(c.surplus(in, out)), "", ""})
		return rows[len(rows)-1]
	}
	for _, a := range o.Accounts {
		row := line(sectionAccount, "", a.Code, a.Name, a.InCents, a.OutCents)
		row[7], row[8] = csvAmount(a.OpeningCents), csvAmount(a.ClosingCents)
	}
	for _, a := range o.Areas {
		line(sectionArea, a.Area, "", AreaNames[a.Area], a.InCents, a.OutCents)
	}
	for _, cs := range o.Categories {
		line(sectionCategory, cs.Area, cs.Key, cs.NameDe, cs.InCents, cs.OutCents)
	}
	for _, cc := range o.CostCenters {
		name := "ohne Kostenstelle"
		if cc.Name != nil {
			name = *cc.Name
		}
		line(sectionCostCenter, "", "", name, cc.InCents, cc.OutCents)
	}
	line(sectionTotal, "", "", "Einnahmen-Überschuss-Rechnung", o.Totals.InCents, o.Totals.OutCents)
	if c.err != nil {
		return nil, c.err
	}
	var buf bytes.Buffer
	buf.WriteRune(0xFEFF) // BOM
	w := csv.NewWriter(&buf)
	w.Comma, w.UseCRLF = ';', true
	if err := w.WriteAll(rows); err != nil {
		return nil, fmt.Errorf("printout: csv: %w", err)
	}
	return buf.Bytes(), nil
}

// csvText guards a text cell against formulas in spreadsheets: a cell
// that starts like one, also after leading spaces, gets a leading
// apostrophe. Copied from beitraege/internal/printout/lists.go, since
// modules do not import each other.
func csvText(s string) string {
	if t := strings.TrimLeft(s, " "); t != "" && strings.ContainsRune("=+-@\t\r", rune(t[0])) {
		return "'" + s
	}
	return s
}

// csvAmount writes cents as a plain number with decimal comma, without
// thousands separator or currency.
func csvAmount(cents int64) string {
	return amount(cents, false)
}
