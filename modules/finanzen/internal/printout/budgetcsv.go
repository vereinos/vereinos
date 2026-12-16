package printout

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// The sections of the CSV of Soll und Ist besides sectionCategory,
// sectionArea and sectionTotal.
const sectionBudget = "Haushaltsplan"

// The notes of a category without a planned line in a direction that has
// actual figures.
const (
	noteInNotPlanned  = "Einnahmen nicht geplant"
	noteOutNotPlanned = "Ausgaben nicht geplant"
)

// ErrNoBudget means the year has no adopted budget to compare.
var ErrNoBudget = errors.New("printout: no adopted budget")

// BudgetCSVName is the file name of the CSV of Soll und Ist of year.
func BudgetCSVName(year int) string {
	return "soll-ist-" + strconv.Itoa(year) + ".csv"
}

// BudgetCSV writes the comparison of o.Budget as CSV in the format of
// OverviewCSV: the version, one line per category, per area and the
// total, each with planned, actual and difference (actual − planned) of
// income, expense and surplus. No sub, no reference of the decision.
// Without an adopted budget it is ErrNoBudget.
func BudgetCSV(o store.Overview) ([]byte, error) {
	b := o.Budget
	if b == nil {
		return nil, ErrNoBudget
	}
	adopted, err := day(b.AdoptedOn)
	if err != nil {
		return nil, err
	}
	var c calc
	rows := [][]string{{"Abschnitt", "Bereich", "Schlüssel", "Name",
		"Soll Einnahmen", "Ist Einnahmen", "Abweichung Einnahmen (Ist − Soll)",
		"Soll Ausgaben", "Ist Ausgaben", "Abweichung Ausgaben (Ist − Soll)",
		"Soll Überschuss", "Ist Überschuss", "Abweichung Überschuss (Ist − Soll)", "Hinweis"}}
	figures := func(section, area, key, name string, f store.BudgetFigures, note string) {
		rows = append(rows, []string{section, csvText(area), csvText(key), csvText(name),
			csvAmount(f.PlannedInCents), csvAmount(f.InCents), csvAmount(f.DiffInCents),
			csvAmount(f.PlannedOutCents), csvAmount(f.OutCents), csvAmount(f.DiffOutCents),
			csvAmount(f.PlannedSurplusCents), csvAmount(f.SurplusCents), csvAmount(f.DiffSurplusCents), note})
	}
	rows = append(rows, []string{sectionBudget, "", "", csvText(fmt.Sprintf("Version %d, beschlossen am %s (%s)", b.Version, adopted, bodyName(b.AdoptedBody))),
		"", "", "", "", "", "", "", "", "", ""})
	for _, l := range b.Lines {
		f := store.BudgetFigures{PlannedInCents: l.PlannedInCents, PlannedOutCents: l.PlannedOutCents, InCents: l.InCents, OutCents: l.OutCents,
			DiffInCents: l.DiffInCents, DiffOutCents: l.DiffOutCents}
		f.PlannedSurplusCents = c.surplus(l.PlannedInCents, l.PlannedOutCents)
		f.SurplusCents = c.surplus(l.InCents, l.OutCents)
		f.DiffSurplusCents = c.surplus(f.SurplusCents, f.PlannedSurplusCents)
		var notes []string
		if !l.PlannedIn && l.InCents != 0 {
			notes = append(notes, noteInNotPlanned)
		}
		if !l.PlannedOut && l.OutCents != 0 {
			notes = append(notes, noteOutNotPlanned)
		}
		figures(sectionCategory, l.Area, l.Key, l.NameDe, f, strings.Join(notes, ", "))
	}
	for _, a := range b.Areas {
		figures(sectionArea, a.Area, "", AreaNames[a.Area], a.BudgetFigures, "")
	}
	figures(sectionTotal, "", "", planTotal, b.Totals, "")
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
