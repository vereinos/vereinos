package printout

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// moveKindNames are the German names of the kinds of a move in the CSV
// of a reserve; a reversal is "Gegeneintrag" and the kind of its original.
var moveKindNames = map[string]string{
	store.MoveAllocate: "Zuführung",
	store.MoveRelease:  "Auflösung",
}

// ReserveMovesCSVName is the file name of the CSV of the moves of the
// reserve id: its first eight characters, never the name, which is free
// text. A character outside [0-9a-f-] becomes "x".
func ReserveMovesCSVName(id string) string {
	short := []rune(id)
	if len(short) > 8 {
		short = short[:8]
	}
	for i, r := range short {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && r != '-' {
			short[i] = 'x'
		}
	}
	return "ruecklage-" + string(short) + ".csv"
}

// ReserveMovesCSV writes the moves of d as CSV in the format of
// OverviewCSV, one line per move in the order of d.Moves: year, kind,
// amount as recorded, day and body of the decision (empty for a
// reversal) and "ja" when recorded after the audit note, then the state
// after every move. Name, purpose, reference, reason and the time of
// recording stay out: files are passed on. Without a move only the head.
func ReserveMovesCSV(d store.ReserveDetail) ([]byte, error) {
	rows := [][]string{{"Jahr", "Art", "Betrag", "Beschlossen am", "Gremium", "Nach Prüfvermerk eingetragen"}}
	for _, m := range d.Moves {
		kind, on, body, late := moveKindNames[m.Kind], "", "", ""
		if m.ReversesID != nil {
			kind = "Gegeneintrag " + kind
		} else {
			if m.DecidedOn != nil {
				on = germanDay(*m.DecidedOn)
			}
			if m.DecidedBody != nil {
				body = bodyName(*m.DecidedBody)
			}
		}
		if m.AfterAudit {
			late = "ja"
		}
		rows = append(rows, []string{strconv.Itoa(m.Year), kind, csvAmount(m.AmountCents), csvText(on), csvText(body), late})
	}
	if len(d.Moves) > 0 {
		rows = append(rows, []string{"", "Stand", csvAmount(d.BalanceCents), "", "", ""})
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
