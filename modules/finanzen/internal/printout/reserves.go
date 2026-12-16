package printout

import (
	"fmt"
	"slices"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// The German words of the section Rücklagen of the cash report (F6-i).
const (
	reservesTitle      = "Rücklagen (§ 62 AO)"
	ReservesNote       = "Rücklagen sind Beschlüsse, keine Buchungen; sie ändern Bestände und Überschuss nicht."
	reservesNotAudited = "Die Rücklagen sind nicht Gegenstand der Kassenprüfung."
	// reservesAfterAudit takes the day of the audit (audited_on), the one on
	// the audit note; late is still recorded_at after the note was written.
	reservesAfterAudit = "Nach dem Prüfvermerk vom %s wurden Bewegungen eingetragen."
	reservesExceeds    = "Die Rücklagen zum 31.12. (%s) sind höher als die Endbestände aller Konten zusammen (%s)."
	reservesTable      = "Rücklagen"
)

// reserveKindNames are the German names of the kinds of a reserve.
var reserveKindNames = map[string]string{
	store.ReservePurpose:     "Zweckgebunden (§ 62 Abs. 1 Nr. 1 AO)",
	store.ReserveReplacement: "Wiederbeschaffung (§ 62 Abs. 1 Nr. 2 AO)",
	store.ReserveFree:        "Frei (§ 62 Abs. 1 Nr. 3 AO)",
}

// reserveRow is a reserve, or the sum, as text.
type reserveRow struct {
	Name, Kind                          string
	Opening, Allocated, Released, Close string
}

// reservesSection is the section Rücklagen of the cash report.
type reservesSection struct {
	Lines []string
	Rows  []reserveRow
	Total reserveRow
}

func figureRow(name, kind string, f store.ReserveFigures) reserveRow {
	return reserveRow{Name: name, Kind: kind, Opening: Money(f.OpeningCents), Allocated: Money(f.AllocatedCents),
		Released: Money(f.ReleasedCents), Close: Money(f.ClosingCents)}
}

// reservesOf is the section of o, nil when no reserve of the year has a
// move: a reserve without one is no decision yet. A move recorded after
// the audit note of the year adds a sentence with the day of the audit,
// never the move itself.
func reservesOf(o store.Overview) *reservesSection {
	r := o.Reserves
	p := &reservesSection{Lines: []string{ReservesNote, reservesNotAudited}}
	late := false
	for _, v := range r.Reserves {
		if v.HasMoves {
			p.Rows = append(p.Rows, figureRow(v.Name, reserveKindNames[v.Kind], v.ReserveFigures))
		}
		late = late || slices.ContainsFunc(v.Moves, func(m store.ReserveMove) bool { return m.AfterAudit })
	}
	if len(p.Rows) == 0 {
		return nil
	}
	if late && o.Audit != nil {
		p.Lines = append(p.Lines, fmt.Sprintf(reservesAfterAudit, germanDay(o.Audit.AuditedOn)))
	}
	p.Total = figureRow("Summe", "", r.Totals)
	if slices.Contains(r.Hints, store.HintExceedsFunds) {
		p.Lines = append(p.Lines, fmt.Sprintf(reservesExceeds, Money(r.Totals.ClosingCents), Money(r.FundsCents)))
	}
	return p
}

// reportReservesHTML is the section Rücklagen of the cash report and of
// the overview page, after Soll und Ist; without a reserve with a move it writes nothing. The
// table stacks its cells below 37.5rem like Soll und Ist.
var reportReservesHTML = `{{with .Reserves}}<section>
<h2>` + reservesTitle + `</h2>
{{range .Lines}}<p>{{.}}</p>
{{end}}<table class="stack" aria-label="` + reservesTable + `">
<thead><tr><th scope="col">Rücklage</th><th scope="col">Art</th><th scope="col" class="num">Stand 1.1.</th><th scope="col" class="num">Zuführungen</th><th scope="col" class="num">Auflösungen</th><th scope="col" class="num">Stand 31.12.</th></tr></thead>
<tbody>
{{range .Rows}}<tr><td data-label="Rücklage">{{.Name}}</td><td data-label="Art">{{.Kind}}</td><td class="num" data-label="Stand 1.1.">{{.Opening}}</td><td class="num" data-label="Zuführungen">{{.Allocated}}</td><td class="num" data-label="Auflösungen">{{.Released}}</td><td class="num" data-label="Stand 31.12.">{{.Close}}</td></tr>
{{end}}{{with .Total}}<tr class="sum"><th scope="row" data-label="Rücklage">{{.Name}}</th><td></td><td class="num" data-label="Stand 1.1.">{{.Opening}}</td><td class="num" data-label="Zuführungen">{{.Allocated}}</td><td class="num" data-label="Auflösungen">{{.Released}}</td><td class="num" data-label="Stand 31.12.">{{.Close}}</td></tr>
{{end}}</tbody>
</table>
</section>
{{end}}`
