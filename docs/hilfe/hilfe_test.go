package hilfe

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/yuin/goldmark/ast"
)

// Section IDs every page must have; the UI links to them.
var required = map[string][]string{
	"am-computer":                       {"gesperrt", "handy", "trotzdem", "protokoll", "grenzen"},
	"angemeldet-bleiben":                {"einschalten", "eigene-geraete", "fristen", "geraete", "daten"},
	"beitraege":                         {"einrichtung", "sollstellung", "saetze", "ermaessigungen", "zahler"},
	"beitraege-abrechnung":              {"abrechnung", "zeitraum", "spalten", "weitergabe"},
	"beitraege-einzug":                  {"mandate", "einzug", "buchen", "zurueckweisen", "ruecklastschrift", "wiedereinzug", "wiederherstellung", "kassenpruefung"},
	"backup":                            {"schluessel", "aufbewahren", "zeitplan", "jetzt-sichern", "stand", "wiederherstellen"},
	"domain":                            {"dns", "warten", "zertifikat", "pausiert"},
	"e-mail":                            {"verschluesselung", "anbieter", "test", "fehler"},
	"finanzen":                          {"kassenbuch", "einrichten", "buchen", "bereich", "storno", "entwuerfe", "wiederherstellung"},
	"finanzen-abstimmung":               {"abstimmung", "gruppen", "stoerungen"},
	"finanzen-abstimmung-festhalten":    {"festhalten", "ersetzen", "bericht", "abgelaufen"},
	"finanzen-abschluss":                {"abschluss", "pruefliste", "bankbestand", "nachweis", "wiederoeffnen", "uebernommen"},
	"finanzen-auswertung":               {"uebersicht", "ampeln", "bericht", "bestand"},
	"finanzen-festkasse":                {"schritte", "schliessen", "storno", "naechstes-fest", "rechte"},
	"finanzen-freigaben":                {"beantragen", "entscheiden", "zustaende"},
	"finanzen-haushalt":                 {"aufstellen", "beschluss", "nachtrag", "drucken", "soll-ist"},
	"finanzen-import":                   {"rechte", "vorbereiten", "ablauf", "endbestand", "aufbewahren", "korrigieren"},
	"finanzen-import-zuordnen":          {"spalten", "konten", "kategorien", "textmuster", "markieren", "umbuchungen", "fehler"},
	"finanzen-eingangskorb":             {"quellen", "stichtag", "abholen", "stoerungen"},
	"finanzen-eingangskorb-entscheiden": {"buchen", "doppelbuchung", "ignorieren", "zuruecknehmen", "konflikt"},
	"finanzen-eingangskorb-verknuepfen": {"verknuepfen", "suche", "geaendert", "storno", "freigabe"},
	"finanzen-eingangskorb-trennen":     {"trennen", "nicht-moeglich", "wieder-anschliessen", "abstimmung"},
	"finanzen-einrichten":               {"geschaeftsjahr", "einstellungen", "vier-augen", "konten", "anfangsbestand", "kategorien", "kostenstellen", "teilkassen"},
	"finanzen-pruefhinweise":            {"regeln", "harmlos", "grenzen"},
	"finanzen-pruefung":                 {"pruefseite", "befangen", "entwurf", "stichprobe", "unterschreiben", "bericht"},
	"finanzen-ruecklagen":               {"anlegen", "beschluss", "gegeneintrag", "hinweise", "drucken"},
	"finanzen-ruecklagen-verlauf":       {"verlauf", "nach-pruefung"},
	"finanzen-teilkasse":                {"kassenbuch", "buchen", "zaehlen", "was-fehlt", "zuordnung", "mit-lesen", "umbuchung"},
	"finanzen-uebertragskorrektur":      {"worum", "beispiel", "vormerken", "grund", "danach", "geht-nicht"},
	"finanzen-zaehlen":                  {"zaehlen", "tageslosung", "differenz", "bericht", "festkasse", "erinnerung"},
	"gaeste":                            {"einladen", "erlauben", "teilen", "annehmen", "neuer-link", "zuruecksetzen", "messenger", "gastzugang", "verwaltung", "datenschutz"},
	"gruppen":                           {"einrichten", "von-hand", "regel", "filter", "datenschutz"},
	"person-einrichten":                 {"wer", "wohin", "funktion", "zugang", "pruefen", "teilfehler", "aendern"},
	"personenseite":                     {"zugehoerigkeit", "funktion-und-zugang", "was-darf", "angaben"},
	"imkerei":                           {"aufgaben", "benachrichtigung"},
	"imkerei-helfer":                    {"verwaltung", "einladen", "freigeben", "entfernen", "rechte"},
	"imkerei-wanderung":                 {"umsetzen", "mehrere", "verlauf", "rueckgaengig", "jahresbilanz", "bienenjahr", "drucken", "rechte"},
	"import":                            {"datei", "rueckfragen", "vorschau", "nachtragen", "listen", "erlaubnis"},
	"kalender":                          {"ansichten", "anlegen", "zielgruppe", "aendern", "abo", "datenschutz"},
	"ki":                                {"dienst", "ort", "drittland", "auftragsverarbeitung", "schluessel", "test", "import"},
	"kern-update":                       {"einzelner-server", "ablauf", "rueckweg"},
	"ki-anwendungen":                    {"einrichten", "werkzeuge", "trennen"},
	"konfiguration":                     {"config-set", "public-url", "umgebung", "neustart"},
	"mitglieder-angaben":                {"einschalten", "mitgliedsnummer", "geburtsdatum", "ausschalten", "datenschutz"},
	"mitteilungen":                      {"einschalten", "verweigert", "blockiert", "iphone"},
	"module":                            {"verbinden", "zustaende", "verbrauch", "anmeldung", "installieren", "nach-dem-installieren", "entfernen"},
	"module-faehigkeiten":               {"erlauben", "ausschalten", "uebernahme", "einlesen"},
	"module-anbieter":                   {"herausgeber", "nicht-von-vereinos", "vertrauen", "wechsel", "anbieten"},
	"rollen":                            {"anlegen", "rechte", "ausweitung", "loeschen"},
	"spenden":                           {"einstellungen", "mitgliedsbeitrag", "bescheide", "spender", "zuwendungen", "import", "import-spalten"},
	"spenden-bestaetigungen":            {"ausstellen", "zweitschrift", "widerruf", "wiederherstellung"},
	"spenden-mail":                      {"wer", "voraussetzung", "stand", "widerruf", "widerspruch", "zustimmung"},
	"spenden-sachspende":                {"erfassen", "betriebsvermoegen", "wert", "unterlagen", "bestaetigung"},
	"supervisor":                        {"pruefen", "von-hand"},
	"system":                            {"ampel", "benachrichtigungen", "backup", "zertifikate", "speicher", "module", "fehlerliste"},
	"terminal":                          {"wofuer", "verlassen", "befehle", "alle"},
	"transport":                         {"vorbereiten", "plan", "freigeben", "fortschritt", "fehler", "kern-update"},
	"transport-struktur":                {"abteilungen", "schritte", "hinweise", "reichweite", "nie"},
	"verarbeitungsverzeichnis":          {"inhalt", "fehlende-module", "verantwortlicher", "herunterladen", "ergaenzen"},
}

func ids(hs []Heading) []string {
	out := make([]string, 0, len(hs))
	for _, h := range hs {
		out = append(out, h.ID)
	}
	return out
}

func get(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, target, nil))
	return w
}

// sources are the languages every page is written in.
var sources = []string{"de", "en"}

func TestPageAPI(t *testing.T) {
	h := Handler()
	for _, lang := range sources {
		t.Run(lang, func(t *testing.T) {
			w := get(t, h, http.MethodGet, Prefix+"/domain?lang="+lang)
			if w.Code != http.StatusOK {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
			if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
				t.Errorf("Cache-Control = %q", cc)
			}
			var p Page
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			wantTitle := map[string]string{"de": "Domain und Zertifikate", "en": "Domain and certificates"}[lang]
			if p.ID != "domain" || p.Lang != lang || p.Title != wantTitle {
				t.Errorf("page = %q %q %q", p.ID, p.Lang, p.Title)
			}
			for _, id := range required["domain"] {
				if !slices.Contains(ids(p.Headings), id) || !strings.Contains(p.HTML, `id="`+id+`"`) {
					t.Errorf("section %q missing: %v", id, p.Headings)
				}
			}
			if strings.Contains(p.HTML, "<h1") {
				t.Error("title is in the HTML")
			}
		})
	}

	// Without lang: German.
	var p Page
	w := get(t, h, http.MethodGet, Prefix+"/konfiguration")
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || p.Lang != "de" || p.Title != "Konfiguration ändern" {
		t.Fatalf("default language: %v %+v", err, p)
	}

	var list struct{ Pages []Summary }
	w = get(t, h, http.MethodGet, Prefix+"?lang=en")
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	want := []Summary{{"abteilungen", "Departments"}, {"am-computer", "Only on a computer"}, {"angemeldet-bleiben", "Staying signed in"}, {"backup", "Backups"}, {"backup-ausser-haus", "Off-site copy"}, {"backup-wiederherstellen", "Restore a backup"}, {"beitraege", "Membership fees"}, {"beitraege-abrechnung", "Fees: account by department"}, {"beitraege-einzug", "Direct debit: mandates and collections"}, {"domain", "Domain and certificates"}, {"e-mail", "Email mailbox"}, {"finanzen", "Club treasury"}, {"finanzen-abschluss", "Year-end closing"}, {"finanzen-abstimmung", "Reconciliation with the sources"}, {"finanzen-abstimmung-festhalten", "Recording the reconciliation"}, {"finanzen-auswertung", "Reports of the club treasury"}, {"finanzen-eingangskorb", "Ledger inbox"}, {"finanzen-eingangskorb-entscheiden", "Deciding suggestions"}, {"finanzen-eingangskorb-trennen", "Disconnecting a source"}, {"finanzen-eingangskorb-verknuepfen", "Linking and guided reversal"}, {"finanzen-einrichten", "Setting up the treasury"}, {"finanzen-festkasse", "Event cash box"}, {"finanzen-freigaben", "Approvals"}, {"finanzen-haushalt", "Budget"}, {"finanzen-import", "Take over old records from Excel"}, {"finanzen-import-zuordnen", "Import: mapping"}, {"finanzen-pruefhinweise", "For review"}, {"finanzen-pruefung", "Cash audit"}, {"finanzen-ruecklagen", "Reserves"}, {"finanzen-ruecklagen-verlauf", "History of a reserve"}, {"finanzen-teilkasse", "Keeping a sub cash box"}, {"finanzen-uebertragskorrektur", "Carry correction"}, {"finanzen-vier-augen", "What is under four eyes?"}, {"finanzen-zaehlen", "Counting the cash"}, {"gaeste", "Helpers and guests"}, {"gruppen", "Groups"}, {"imkerei", "Beekeeping"}, {"imkerei-helfer", "Helpers in beekeeping, step by step"}, {"imkerei-varroa", "Counting varroa"}, {"imkerei-wanderung", "Moving hives and annual summary"}, {"import", "Importing members"}, {"kalender", "Calendar"}, {"kern-update", "Updating the core"}, {"ki", "Setting up the AI"}, {"ki-anwendungen", "Connecting AI applications"}, {"konfiguration", "Changing the configuration"}, {"mitglieder-angaben", "Member details"}, {"mitteilungen", "Alerts on the device"}, {"module", "Modules"}, {"module-anbieter", "Modules of other publishers"}, {"module-faehigkeiten", "What a module may do in addition"}, {"person-einrichten", "Set up a person"}, {"personen", "People"}, {"personenseite", "Person page"}, {"rollen", "Roles and rights"}, {"rundmail", "Club mail"}, {"spenden", "Donations"}, {"spenden-bestaetigungen", "Donation receipts"}, {"spenden-mail", "Email to members"}, {"spenden-sachspende", "Gifts in kind"}, {"supervisor", "Connecting the supervisor"}, {"system", "System state"}, {"terminal", "Terminal"}, {"transport", "Transport"}, {"transport-struktur", "Transporting the club structure"}, {"verarbeitungsverzeichnis", "Record of processing activities"}, {"wer-darf-was", "Who may do what?"}}
	if !slices.Equal(list.Pages, want) {
		t.Errorf("list = %v, want %v", list.Pages, want)
	}
	w = get(t, h, http.MethodGet, Prefix+"/?lang=de")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"pages":[`) {
		t.Errorf("list with slash: %d %s", w.Code, w.Body)
	}
}

func TestPageAPIErrors(t *testing.T) {
	h := Handler()
	for _, tc := range []struct {
		name, method, target string
		status               int
	}{
		{"unknown page", http.MethodGet, Prefix + "/gibtsnicht", http.StatusNotFound},
		{"traversal", http.MethodGet, Prefix + "/..%2Fx", http.StatusNotFound},
		{"upper case", http.MethodGet, Prefix + "/Domain", http.StatusNotFound},
		{"nested", http.MethodGet, Prefix + "/domain/dns", http.StatusNotFound},
		{"file name", http.MethodGet, Prefix + "/domain.md", http.StatusNotFound},
		{"unknown language", http.MethodGet, Prefix + "/domain?lang=xx", http.StatusBadRequest},
		{"unknown language list", http.MethodGet, Prefix + "?lang=xx", http.StatusBadRequest},
		{"language not as in the codes", http.MethodGet, Prefix + "/domain?lang=zh-hans", http.StatusBadRequest},
		{"region", http.MethodGet, Prefix + "/domain?lang=de-DE", http.StatusBadRequest},
		{"post", http.MethodPost, Prefix + "/domain", http.StatusMethodNotAllowed},
		{"delete list", http.MethodDelete, Prefix, http.StatusMethodNotAllowed},
		{"head", http.MethodHead, Prefix + "/domain", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := get(t, h, tc.method, tc.target)
			if w.Code != tc.status {
				t.Fatalf("status %d, want %d: %s", w.Code, tc.status, w.Body)
			}
			if tc.status == http.StatusMethodNotAllowed && w.Header().Get("Allow") != "GET, HEAD" {
				t.Errorf("Allow = %q", w.Header().Get("Allow"))
			}
		})
	}
}

func TestRenderIsSafe(t *testing.T) {
	src := "# T\n\n" +
		"<script>alert(1)</script>\n\n" +
		"Text <img src=x onerror=alert(1)> inline <b onclick=\"x()\">b</b>.\n\n" +
		"<img src=x onerror=alert(2)>\n\n" +
		"[x](javascript:alert(1)) [y](JavaScript:alert(1)) [z](vbscript:x) [d](data:text/html;base64,PHNjcmlwdD4=)\n\n" +
		"[ext](https://example.org/a) [int](/hilfe/domain#dns)\n\n" +
		"## Abschnitt {#ab onclick=\"alert(1)\"}\n"
	r := render([]byte(src))
	html := strings.ToLower(r.html)
	for _, bad := range []string{"<script", "<img", "onerror", "onclick", "<b ", "javascript:", "vbscript:", "data:text"} {
		if strings.Contains(html, bad) {
			t.Errorf("rendered HTML contains %q:\n%s", bad, r.html)
		}
	}
	if !strings.Contains(r.html, `<a href="https://example.org/a" target="_blank" rel="noopener noreferrer">ext</a>`) {
		t.Errorf("external link without target/rel:\n%s", r.html)
	}
	if !strings.Contains(r.html, `<a href="/hilfe/domain#dns">int</a>`) {
		t.Errorf("internal link changed:\n%s", r.html)
	}
	if r.title != "T" || len(r.headings) != 1 || r.headings[0].ID != "ab" {
		t.Errorf("title %q, headings %v", r.title, r.headings)
	}
}

// Headings keep only their id, at every level and also inside a list.
func TestRenderDropsHeadingAttributes(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"class", "## A {#a .fixed .inset-0}\n", `<h2 id="a">A</h2>`},
		{"style", "## A {#a style=\"position:fixed;top:0\"}\n", `<h2 id="a">A</h2>`},
		{"hidden", "## A {#a hidden=true}\n", `<h2 id="a">A</h2>`},
		{"contenteditable", "### A {contenteditable=true #a}\n", `<h3 id="a">A</h3>`},
		{"without id", "### A {.x hidden=true}\n", `<h3>A</h3>`},
		{"setext", "A {#a .x}\n---\n", `<h2 id="a">A</h2>`},
		{"in a list", "- ## A {#a .x}\n", `<h2 id="a">A</h2>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := render([]byte("# T\n\n" + tc.src))
			if !strings.Contains(r.html, tc.want) {
				t.Errorf("got %s, want %s", r.html, tc.want)
			}
		})
	}
}

var internalLink = regexp.MustCompile(`^/hilfe/([a-z0-9-]+)(?:#([a-z0-9-]+))?$`)
var sectionLink = regexp.MustCompile(`^#([a-z0-9-]+)$`)

// maxLines is how long a page may be; a longer one is split.
const maxLines = 60

// TestContent checks every source page: in de and en with the same
// sections, one title, no raw HTML, no images, only allowed link targets.
func TestContent(t *testing.T) {
	type src struct {
		lang, id string
		r        rendered
	}
	var all []src
	for _, lang := range sources {
		files, err := fs.Glob(content, lang+"/*.md")
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			b, err := content.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(string(b), "\n"); n > maxLines {
				t.Errorf("%s: %d lines, keep it short", f, n)
			}
			all = append(all, src{lang, strings.TrimSuffix(path.Base(f), ".md"), render(b)})
		}
	}
	sections := map[string]map[string][]string{} // id → lang → section IDs
	for _, s := range all {
		if sections[s.id] == nil {
			sections[s.id] = map[string][]string{}
		}
		sections[s.id][s.lang] = ids(s.r.headings)
	}
	for id, want := range required {
		if _, ok := sections[id]; !ok {
			t.Errorf("page %q missing", id)
		}
		for _, lang := range sources {
			for _, s := range want {
				if !slices.Contains(sections[id][lang], s) {
					t.Errorf("%s/%s: section %q missing", lang, id, s)
				}
			}
		}
	}
	for id, byLang := range sections {
		de := slices.Sorted(slices.Values(byLang["de"]))
		for _, lang := range sources {
			got, ok := byLang[lang]
			if !ok {
				t.Errorf("%s/%s missing", lang, id)
				continue
			}
			if !slices.Equal(slices.Sorted(slices.Values(got)), de) {
				t.Errorf("%s/%s sections %v, de has %v", lang, id, got, de)
			}
		}
	}

	exists := func(page, section string) bool {
		for _, lang := range sources {
			got, ok := sections[page][lang]
			if !ok || (section != "" && !slices.Contains(got, section)) {
				return false
			}
		}
		return true
	}

	for _, s := range all {
		name := s.lang + "/" + s.id
		titles := 0
		_ = ast.Walk(s.r.doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering {
				return ast.WalkContinue, nil
			}
			switch n := n.(type) {
			case *ast.Heading:
				if n.Level == 1 {
					titles++
				}
				if n.Level == 2 {
					if _, ok := n.AttributeString("id"); !ok {
						t.Errorf("%s: section %q without {#id}", name, plainText(n, s.r.source))
					}
				}
			case *ast.HTMLBlock, *ast.RawHTML:
				t.Errorf("%s: raw HTML (%s)", name, n.Kind())
			case *ast.Image:
				t.Errorf("%s: image %q", name, n.Destination)
			case *ast.AutoLink:
				t.Errorf("%s: autolink %q, write [text](https://…)", name, n.URL(s.r.source))
			case *ast.Link:
				dest := string(n.Destination)
				switch {
				case strings.HasPrefix(dest, "https://"):
				case internalLink.MatchString(dest):
					m := internalLink.FindStringSubmatch(dest)
					if !exists(m[1], m[2]) {
						t.Errorf("%s: link %q has no target in every language", name, dest)
					}
				case sectionLink.MatchString(dest):
					if !exists(s.id, dest[1:]) {
						t.Errorf("%s: link %q has no target", name, dest)
					}
				default:
					t.Errorf("%s: link target %q not allowed (only https://, /hilfe/<id>[#section], #section)", name, dest)
				}
			}
			return ast.WalkContinue, nil
		})
		// The title was taken out of the document; one more is an error.
		if s.r.title == "" || titles != 0 {
			t.Errorf("%s: want exactly one title, got %q and %d more", name, s.r.title, titles)
		}
	}
}

// Links to help pages in the UI: /hilfe/<id>[#section] and
// helpHref('<id>'[, '<section>']).
// Known gap: only literals are found. Built targets such as
// `${HELP_PATH}/${p.id}` or helpHref(variable) are not checked here; today
// they only use page IDs from the core or the typed HelpPageId.
var (
	// Not inside another URL (e.g. https://www.ionos.de/hilfe/domains/…).
	pathLink = regexp.MustCompile(`(?:^|[^\w./:-])/hilfe/([a-z0-9-]+)(?:#([a-z0-9-]+))?(?:[^\w/#-]|$)`)
	hrefCall = regexp.MustCompile(`helpHref\(\s*['"]([a-z0-9-]+)['"]\s*(?:,\s*['"]([a-z0-9-]+)['"]\s*)?\)`)
)

// uiLinks finds every link to a help page in the UI sources below src
// (*.ts, *.tsx without tests) and in locales/*.json. It returns
// "file: target" per link.
func uiLinks(src fs.FS) (map[string][2]string, error) {
	out := map[string][2]string{}
	err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		ext := path.Ext(p)
		isCode := (ext == ".ts" || ext == ".tsx") && !strings.Contains(path.Base(p), ".test.")
		isLocale := path.Dir(p) == "locales" && ext == ".json"
		if !isCode && !isLocale {
			return nil
		}
		b, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		for _, re := range []*regexp.Regexp{pathLink, hrefCall} {
			for _, m := range re.FindAllStringSubmatch(string(b), -1) {
				target := m[1]
				if m[2] != "" {
					target += "#" + m[2]
				}
				out[p+": "+target] = [2]string{m[1], m[2]}
			}
		}
		return nil
	})
	return out, err
}

// brokenLinks lists the links whose page or section is missing in a language.
func brokenLinks(links map[string][2]string) []string {
	var bad []string
	for where, l := range links {
		for _, lang := range sources {
			p, ok := embedded()[lang][l[0]]
			if !ok || (l[1] != "" && !slices.Contains(ids(p.Headings), l[1])) {
				bad = append(bad, fmt.Sprintf("%s (missing in %s)", where, lang))
			}
		}
	}
	slices.Sort(bad)
	return bad
}

func TestUILinks(t *testing.T) {
	// The fewest links each UI has: the domain step of the core links five
	// sections, every page of the fees its own (four sections), the
	// donations all six, the treasury its six; fewer means the patterns
	// rotted.
	for src, least := range map[string]int{"../../web/app/src": 5, "../../modules/beitraege/web/src": 4, "../../modules/spenden/web/src": 6, "../../modules/finanzen/web/src": 6} {
		if _, err := os.Stat(src); err != nil {
			t.Fatalf("UI sources not found: %v", err)
		}
		links, err := uiLinks(os.DirFS(src))
		if err != nil {
			t.Fatal(err)
		}
		if len(links) < least {
			t.Fatalf("%s: found only %d help links: %v", src, len(links), links)
		}
		for _, b := range brokenLinks(links) {
			t.Errorf("%s: help link without target: %s", src, b)
		}
	}
}

func TestUILinksCatchBrokenTargets(t *testing.T) {
	src := fstest.MapFS{
		"components/x.tsx":      {Data: []byte(`<a href="/hilfe/domain#gibtsnicht">x</a> {helpHref('domain', 'dns')}`)},
		"components/y.tsx":      {Data: []byte(`helpHref("fehlt")`)},
		"components/x.test.tsx": {Data: []byte(`'/hilfe/kaputt#x'`)},
		"locales/de.json":       {Data: []byte(`{"a": "siehe /hilfe/konfiguration#nein"}`)},
		"lib/help.ts":           {Data: []byte(`export const HELP_PATH = '/hilfe';`)},
		"lib/domain.ts":         {Data: []byte(`'https://www.ionos.de/hilfe/domains/x', "https://x.example/a/hilfe/domain#nein"`)},
	}
	links, err := uiLinks(src)
	if err != nil {
		t.Fatal(err)
	}
	got := brokenLinks(links)
	want := []string{
		"components/x.tsx: domain#gibtsnicht (missing in de)",
		"components/x.tsx: domain#gibtsnicht (missing in en)",
		"components/y.tsx: fehlt (missing in de)",
		"components/y.tsx: fehlt (missing in en)",
		"locales/de.json: konfiguration#nein (missing in de)",
		"locales/de.json: konfiguration#nein (missing in en)",
	}
	if !slices.Equal(got, want) {
		t.Errorf("broken = %q\nwant %q", got, want)
	}
	if _, ok := links["components/x.tsx: domain#dns"]; !ok {
		t.Errorf("helpHref with section not found: %v", links)
	}
}

// Pages for whoever sets up use the words of the interface: no internal
// names, no English messages quoted in the German text; commands stay.
func TestWording(t *testing.T) {
	for _, tc := range []struct {
		file          string
		without, with []string
	}{
		{"de/backup.md", []string{"Supervisor", "Journal"}, []string{"journalctl", "Modulverwaltung", "Protokoll"}},
		{"de/backup-ausser-haus.md", []string{"the connection works"}, []string{"--password-stdin --replace"}},
		{"en/backup-ausser-haus.md", []string{`"the connection works"`}, []string{"--password-stdin --replace"}},
		{"de/finanzen.md", []string{"Oberfläche dafür folgt", "F2a-ii"}, []string{"{#einrichten}", "Kasse einrichten"}},
		{"en/finanzen.md", []string{"will follow", "F2a-ii"}, []string{"{#einrichten}", "Set up the treasury"}},
		{"de/finanzen-auswertung.md", []string{"folgt", "F2b"}, []string{"**keine Steuerberatung**", "Gelb** ab 80 % der Grenze ist eine Wahl des Moduls", "Reihenfolge der Belegnummern", "**kein Tagesbestand**"}},
		{"de/finanzen-pruefhinweise.md", []string{"cash_difference", "CASH_DIFFERENCE", "TRANSFER_BEFORE_COUNT", "LEDGER", "verdächtig", "F4d"}, []string{"kein Befund", "{#grenzen}", "Eigene Kategorien", "Gewöhnliche Ausgaben"}},
		{"en/finanzen-pruefhinweise.md", []string{"cash_difference", "CASH_DIFFERENCE", "TRANSFER_BEFORE_COUNT", "LEDGER", "suspicious", "F4d"}, []string{"not a finding", "{#grenzen}", "Own categories", "Ordinary expenses"}},
		{"en/finanzen-auswertung.md", []string{"will follow", "F2b"}, []string{"**no tax advice**", "Yellow** from 80% of the limit is a choice of the module", "order of the receipt numbers", "**not the balance of a single day**"}},
	} {
		b, err := content.ReadFile(tc.file)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range tc.without {
			if strings.Contains(string(b), s) {
				t.Errorf("%s contains %q", tc.file, s)
			}
		}
		for _, s := range tc.with {
			if !strings.Contains(string(b), s) {
				t.Errorf("%s lacks %q", tc.file, s)
			}
		}
	}
}
