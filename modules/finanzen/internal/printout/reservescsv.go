package printout

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"slices"
	"strconv"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// ReservesCSVName is the file name of the CSV of the reserves of year.
func ReservesCSVName(year int) string {
	return "ruecklagen-" + strconv.Itoa(year) + ".csv"
}

// ReservesCSV writes the reserves of y with a move as CSV in the format
// of OverviewCSV: one line per reserve with kind, name, planned year,
// the figures of the year and "ja" when a move of the year was recorded
// after the audit note, then the sum. Purpose, reference and reason stay
// out: files are passed on. Without a reserve with a move only the head.
func ReservesCSV(y store.ReserveYear) ([]byte, error) {
	rows := [][]string{{"Art", "Name", "Geplantes Jahr", "Stand 1.1.", "Zuführungen", "Auflösungen", "Stand 31.12.", "Bewegungen nach Prüfvermerk"}}
	var c calc
	var total store.ReserveFigures
	for _, r := range y.Reserves {
		if !r.HasMoves {
			continue
		}
		planned, late := "", ""
		if r.PlannedYear != nil {
			planned = strconv.Itoa(*r.PlannedYear)
		}
		if slices.ContainsFunc(r.Moves, func(m store.ReserveMove) bool { return m.AfterAudit }) {
			late = "ja"
		}
		rows = append(rows, append([]string{reserveKindNames[r.Kind], csvText(r.Name), planned}, figureCells(r.ReserveFigures, late)...))
		total.OpeningCents = c.add(total.OpeningCents, r.OpeningCents)
		total.AllocatedCents = c.add(total.AllocatedCents, r.AllocatedCents)
		total.ReleasedCents = c.add(total.ReleasedCents, r.ReleasedCents)
		total.ClosingCents = c.add(total.ClosingCents, r.ClosingCents)
	}
	if len(rows) > 1 {
		rows = append(rows, append([]string{"", sectionTotal, ""}, figureCells(total, "")...))
	}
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

func figureCells(f store.ReserveFigures, late string) []string {
	return []string{csvAmount(f.OpeningCents), csvAmount(f.AllocatedCents), csvAmount(f.ReleasedCents), csvAmount(f.ClosingCents), late}
}
