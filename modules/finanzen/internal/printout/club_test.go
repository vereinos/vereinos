package printout

import (
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestClubLine (K-S2): every page puts the name of the club, escaped, as
// the first line of its header, above the heading; without a name the
// page is the same byte for byte as before (the golden files).
func TestClubLine(t *testing.T) {
	const club = `TSV <Muster> & "Co"`
	const line = `<header>` + "\n" + `<p class="club">TSV &lt;Muster&gt; &amp; &#34;Co&#34;</p>` + "\n"
	pages := map[string]func(string) ([]byte, error){
		"report":      func(c string) ([]byte, error) { return Report(overview(true), c) },
		"overview":    func(c string) ([]byte, error) { return OverviewPage(overview(false), nil, c) },
		"audit":       func(c string) ([]byte, error) { return Audit(auditReport(false), c) },
		"audit draft": func(c string) ([]byte, error) { return Audit(auditReport(true), c) },
		"open till":   func(c string) ([]byte, error) { return DayReport(countReport(store.CashOpenTill), c) },
		"ledger":      func(c string) ([]byte, error) { return DayReport(countReport(store.CashLedger), c) },
	}
	for name, render := range pages {
		t.Run(name, func(t *testing.T) {
			with, err := render(club)
			if err != nil {
				t.Fatal(err)
			}
			without, err := render("")
			if err != nil {
				t.Fatal(err)
			}
			s := string(with)
			i := strings.Index(s, line)
			if i < 0 || strings.Index(s, "<h1>") < i || strings.Count(s, `class="club"`) != 1 {
				t.Fatalf("no club line above the heading:\n%s", s[strings.Index(s, "<body>"):strings.Index(s, "</header>")])
			}
			for _, bad := range []string{"<Muster>", `"Co"`, "& "} {
				if strings.Contains(s, bad) {
					t.Errorf("holds %q unescaped", bad)
				}
			}
			if strings.Replace(s, `<p class="club">TSV &lt;Muster&gt; &amp; &#34;Co&#34;</p>`+"\n", "", 1) != string(without) {
				t.Error("the page differs from the one without a name beyond the line")
			}
			if strings.Contains(string(without), `class="club"`) {
				t.Error("an empty name leaves an element")
			}
		})
	}
	page, err := Report(overview(false), "TSV <Muster> & Co")
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "report_club.html", string(page))
}
