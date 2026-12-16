package printout

import (
	"regexp"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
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
const wideHint = `<p class="wide-hint">Breite Tabelle: zum Weiterlesen seitlich scrollen oder wischen.</p>`

// outsideScreen is report.css without its blocks @media print and
// @media screen, verbatim: the rules for the screen must not leak into
// the printout, and a rule changed by mistake shows here.
const outsideScreen = `:root { color-scheme: light; }
body {
  margin: 0 auto;
  padding: 1rem;
  max-width: 60rem;
  font: 0.95rem/1.4 system-ui, sans-serif;
  background: Canvas;
  color: CanvasText;
}
h1 { font-size: 1.4rem; margin: 0.25rem 0; }
h2 { font-size: 1.1rem; margin: 1.5rem 0 0.4rem; }
h3 { font-size: 1rem; margin: 1rem 0 0.3rem; }
p { margin: 0.4rem 0; }
.club { font-weight: 600; overflow-wrap: anywhere; }
.draft { display: inline-block; border: 2px solid CanvasText; padding: 0.1rem 0.6rem; font-weight: bold; letter-spacing: 0.1em; text-transform: uppercase; }
table { width: 100%; border-collapse: collapse; margin: 0.4rem 0 0.8rem; }
th, td { border-bottom: 1px solid GrayText; padding: 0.25rem 0.4rem; text-align: left; vertical-align: top; overflow-wrap: anywhere; }
th { font-weight: 600; }
.facts th { overflow-wrap: normal; hyphens: auto; }
.num { text-align: right; white-space: nowrap; font-variant-numeric: tabular-nums; }
.val { text-align: right; font-variant-numeric: tabular-nums; overflow-wrap: break-word; }
tr.sum td, tr.sum th { font-weight: 600; border-top: 1px solid CanvasText; }
.prior { color: GrayText; }
.head { font-family: ui-monospace, monospace; overflow-wrap: anywhere; }
.notes { margin-top: 1.5rem; font-size: 0.85rem; }
.notes p { margin: 0.3rem 0; }
@page { size: A4; margin: 15mm; }

.light::before { content: ""; display: inline-block; width: 0.7em; height: 0.7em; margin-right: 0.35em; border: 1px solid CanvasText; border-radius: 50%; vertical-align: -0.05em; }
.light-green::before { background: #2e7d32; }
.light-yellow::before { background: #f9a825; }
.light-red::before { background: #c62828; }
.light-grey::before { background: GrayText; }
.light-off::before { background: transparent; }
.sign { display: flex; gap: 2rem; margin-top: 3rem; }
.sign p { flex: 1; border-top: 1px solid CanvasText; padding-top: 0.2rem; }
.fixed { font-weight: 600; }
.wide-hint { display: none; }


`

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

// kindColumn checks that the column Art of the accounts of page hides on
// a narrow screen as a whole: its head and every cell carry the class
// kind, and no other column does.
func kindColumn(t *testing.T, page string) {
	t.Helper()
	_, table, ok := strings.Cut(page, `aria-label="Bestände der Konten"`)
	table, _, ok2 := strings.Cut(table, "</table>")
	if !ok || !ok2 {
		t.Fatal("report: no table of the accounts")
	}
	rows := strings.Count(table, "<tr>")
	if !strings.Contains(table, `<th scope="col" class="kind">Art</th>`) || rows < 2 ||
		strings.Count(table, `<td class="kind">`) != rows-1 || strings.Count(page, `class="kind"`) != rows {
		t.Errorf("report: the column Art is not marked as a whole:\n%s", table)
	}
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
		".wide { margin: 0.4rem 0 0.8rem; }",
		".wide > table { margin: 0; }",
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("report.css: @media screen lacks %q", want)
		}
	}
	if !regexp.MustCompile(`\.wide \{[^}]*overflow-x: auto;`).MatchString(screen) {
		t.Error("report.css: .wide does not scroll on the screen")
	}
	if !regexp.MustCompile(`@media screen and \(max-width: 40rem\) \{\s*\.wide-hint \{ display: block; font-size: 0\.85rem; color: #5f5f5f; \}\s*\.kind \{ display: none; \}\s*\}`).MatchString(screen) {
		t.Error("report.css: on a narrow screen the hint does not show or the column Art does not hide")
	}
	// Soll und Ist (F5-iii-b): its rules are the last block and only
	// there; report.css ends with that block without a newline, so rest
	// stays outsideScreen byte for byte.
	var stack string
	for _, b := range screens {
		if strings.HasPrefix(b, "@media screen and (max-width: 37.5rem) {") {
			stack = b
		} else if strings.Contains(b, ".stack") || strings.Contains(b, "data-label") {
			t.Errorf("report.css: a rule of .stack outside the block for 37.5rem:\n%s", b)
		}
	}
	if len(screens) != 3 || screens[2] != stack {
		t.Errorf("report.css: the block for 37.5rem is not the last of %d blocks @media screen", len(screens))
	}
	if !strings.HasSuffix(css, stack) {
		t.Error("report.css must end with the block for 37.5rem and without a final newline (an editor may have added one): outsideScreen compares the rest byte for byte")
	}
	for _, want := range []string{
		".stack thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }",
		".stack, .stack tbody, .stack tr, .stack th, .stack td { display: block; }",
		`.stack [data-label]::before { content: attr(data-label) ": "; font-weight: 600; }`,
	} {
		if !strings.Contains(stack, want) {
			t.Errorf("report.css: the block for 37.5rem lacks %q", want)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(stack), "\n")[1:] {
		if line = strings.TrimSpace(line); line != "}" && !strings.HasPrefix(line, ".stack") {
			t.Errorf("report.css: the block for 37.5rem has a rule beyond .stack: %q", line)
		}
	}
	if rest != outsideScreen {
		t.Errorf("report.css: outside @media screen and @media print changed:\n%s", rest)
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
		kindColumn(t, string(page))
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
	// The reserves on the overview page (F6-iii) stack at 360 px like in
	// the cash report: no frame of their own, the frames as before.
	page, err := OverviewPage(lateOverview(true), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := frames(t, "overview reserves", string(page)); strings.Join(got, "|") != strings.Join(overviewFrames, "|") {
		t.Errorf("overview with reserves: frames %q, want %q", got, overviewFrames)
	}
	if !strings.Contains(string(page), `<table class="stack" aria-label="Rücklagen">`) {
		t.Error("overview: the reserves do not stack")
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
