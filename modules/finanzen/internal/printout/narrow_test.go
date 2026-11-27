package printout

import (
	"regexp"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
)

// printBlock is the block @media print of report.css before F4a-iv: the
// frames of wide tables must not change the page on A4.
const printBlock = `@media print {
  * { background: transparent !important; color: black !important; }
  body { max-width: none; padding: 0; font-size: 9.5pt; }
  th, td { border-color: black; }
  .draft { border-color: black; }
  section { break-inside: avoid; }
}`

// wideHint is the hint before the frames of a section, shown on a narrow
// screen only.
const wideHint = `<p class="wide-hint">Breite Tabelle: zum Weiterlesen seitlich wischen.</p>`

// mediaBlocks cuts the blocks of css whose head starts with head, each up
// to its closing brace, and returns them and the rest of css.
func mediaBlocks(t *testing.T, css, head string) (blocks []string, rest string) {
	t.Helper()
	for {
		i := strings.Index(css, head)
		if i < 0 {
			return blocks, rest + css
		}
		depth, end := 0, -1
		for j := i; j < len(css) && end < 0; j++ {
			switch css[j] {
			case '{':
				depth++
			case '}':
				if depth--; depth == 0 {
					end = j + 1
				}
			}
		}
		if end < 0 {
			t.Fatalf("report.css: %q has no closing brace", head)
		}
		blocks = append(blocks, css[i:end])
		rest += css[:i]
		css = css[end:]
	}
}

var frameRe = regexp.MustCompile(`<div class="wide" role="region" tabindex="0" aria-label="([^"]*)">\n<table>`)

// frames are the labels of the frames of page, in order; every section
// with a frame has the hint once, before its first frame.
func frames(t *testing.T, name, page string) []string {
	t.Helper()
	var labels []string
	for _, sec := range strings.Split(page, "<section")[1:] {
		found := frameRe.FindAllStringSubmatchIndex(sec, -1)
		hint := strings.Index(sec, wideHint)
		switch {
		case len(found) == 0 && hint >= 0:
			t.Errorf("%s: hint without frame in %.60q", name, sec)
		case len(found) > 0 && (hint < 0 || hint > found[0][0] || strings.Count(sec, wideHint) != 1):
			t.Errorf("%s: the hint is not once before the first frame in %.60q", name, sec)
		}
		for _, m := range found {
			labels = append(labels, sec[m[2]:m[3]])
		}
	}
	if n := strings.Count(page, `class="wide"`); n != len(labels) {
		t.Errorf("%s: %d frames, %d of them as expected", name, n, len(labels))
	}
	return labels
}

// TestPrintoutNarrow: at 360 px the wide tables of the cash report and of
// the overview scroll in a frame of their own with a hint before it (F4a-iv);
// the rules for it work on the screen only, so A4 stays as it was. The
// report of a count and the audit report keep their tables as they are.
func TestPrintoutNarrow(t *testing.T) {
	prints, rest := mediaBlocks(t, css, "@media print")
	if len(prints) != 1 || prints[0] != printBlock {
		t.Errorf("report.css: @media print changed:\n%s", strings.Join(prints, "\n"))
	}
	screens, rest := mediaBlocks(t, rest, "@media screen")
	screen := strings.Join(screens, "\n")
	for _, want := range []string{
		".wide th, .wide td { overflow-wrap: normal; }",
		".wide th.num { white-space: normal; }",
		".wide:focus-visible {",
		".prior { color: #5f5f5f; }",
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("report.css: @media screen lacks %q", want)
		}
	}
	if !regexp.MustCompile(`\.wide \{[^}]*overflow-x: auto;`).MatchString(screen) {
		t.Error("report.css: .wide does not scroll on the screen")
	}
	if !regexp.MustCompile(`@media screen and \(max-width: 40rem\) \{\s*\.wide-hint \{ display: block; font-size: 0\.85rem; color: #5f5f5f; \}\s*\}`).MatchString(screen) {
		t.Error("report.css: the hint does not show on a narrow screen")
	}
	if strings.Count(rest, ".wide-hint { display: none; }") != 1 || strings.Count(rest, "wide") != 1 {
		t.Errorf("report.css: outside @media screen only the hidden hint is new:\n%s", rest)
	}

	areas := []string{"Ideeller Bereich", "Vermögensverwaltung", "Zweckbetrieb", "Wirtschaftlicher Geschäftsbetrieb"}
	report := []string{"Bestände der Konten"}
	for _, a := range areas {
		report = append(report, "Einnahmen und Ausgaben: "+a)
	}
	overviewFrames := []string{"Einnahmen und Ausgaben nach Bereichen", "Kostenstellen", "Ampeln zu steuerlichen Grenzen"}
	for _, prior := range []bool{false, true} {
		page, err := Report(overview(prior), "")
		if err != nil {
			t.Fatal(err)
		}
		if got := frames(t, "report", string(page)); strings.Join(got, "|") != strings.Join(report, "|") {
			t.Errorf("report, prior %v: frames %q, want %q", prior, got, report)
		}
		o := overview(prior)
		o.CarryCorrections = []store.CarryCorrection{{AccountID: "k", DocNo: "K1-2026-0001", AmountCents: 3000}}
		page, err = OverviewPage(o, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := frames(t, "overview", string(page)); strings.Join(got, "|") != strings.Join(overviewFrames, "|") {
			t.Errorf("overview, prior %v: frames %q, want %q", prior, got, overviewFrames)
		}
	}
	for _, mode := range []string{store.CashOpenTill, store.CashLedger} {
		page, err := DayReport(countReport(mode), "")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.Replace(string(page), css, "", 1), "wide") {
			t.Errorf("count report %s has a frame", mode)
		}
	}
	for _, draft := range []bool{false, true} {
		page, err := Audit(auditReport(draft), "")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.Replace(string(page), css, "", 1), "wide") {
			t.Errorf("audit report, draft %v, has a frame", draft)
		}
	}
}
