package hilfe

import (
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// word is a word the help for clubs no longer uses, with what it uses
// instead (factory/entwurf-personen/entwurf.md, decisions 1 and 2). The
// patterns match those of web/app/src/vocabulary.test.ts; "rolle" leaves
// out "Kontrolle", which the help uses in its own sense.
type word struct {
	name, use string
	re        *regexp.Regexp
}

var forbiddenWords = map[string][]word{
	"de": {
		{"rolle", "Funktion", regexp.MustCompile(`(?i)(?:^|[^t])rolle`)},
		{"konto", "Zugang (oder Person)", regexp.MustCompile(`\bKont(?:o|os|en)\b`)},
		{"zugang-zur-verwaltung", "Zugang", regexp.MustCompile(`Zugang zur Verwaltung`)},
		{"admin", "Administration", regexp.MustCompile(`\bAdmins?\b`)},
		{"rolle-admin", "die Funktion Administration", regexp.MustCompile(`Rolle admin`)},
		{"vorstand", "Administration (wer Funktionen vergibt) oder Vorsitz", regexp.MustCompile(`Vorstand`)},
		{"funktionen-fuer-euren", "Module für euren", regexp.MustCompile(`Funktionen für euren`)},
		{"menuepfad", "Verwaltung → Funktionen bzw. Verwaltung → Zugänge", regexp.MustCompile(`Verwaltung → (?:Rollen|Konten)`)},
	},
	"en": {
		{"access-administration", "account", regexp.MustCompile(`(?i)access to the administration`)},
		{"admin", "the administration (role)", regexp.MustCompile(`(?i)\badmin(?:istrator)?s?\b`)},
		{"role-admin", "the administration role", regexp.MustCompile(`(?i)\brole admin\b`)},
		{"board", "a person with administration", regexp.MustCompile(`(?i)\bboard\b`)},
	},
}

// coreRightID is the ID of a core right; the help names rights by their
// names as the surface shows them.
var coreRightID = regexp.MustCompile(`\bcore\.[a-z]+\.[a-z_]+`)

// keptPhrases are labels the modules still show with an old word, quoted
// word for word in the help, and the administrator of the server: lang → phrase
// → reason. They are cut out of a page before its check, so the rest of
// the page is still checked. They go once the modules use the new words
// (spec, "Später").
var keptPhrases = map[string]map[string]string{
	"de": {
		"Rolle für Benachrichtigungen":    "Beschriftung der Vereinskasse",
		"Rollen zuordnen":                 "Schaltfläche der Vereinskasse",
		"Speichern und Rolle beantragen":  "Schaltfläche der Vereinskasse",
		"Rolle für Hinweise zum Bescheid": "Beschriftung der Spenden",
	},
	"en": {
		"administrator of the server": "root on the server, not a function in the club",
		"server's administrator":      "root on the server, not a function in the club",
	},
}

// Reasons why a page keeps a word in another meaning: "lang/page" → word
// → reason, e.g. a bank account or the real board. Labels of modules are
// keptPhrases instead.
var keptWords = map[string]map[string]string{
	"de/backup":                            {"vorstand": "echter Vorstand verwahrt den Schlüssel auf Papier"},
	"de/backup-ausser-haus":                {"konto": "Speicherkonto beim Anbieter"},
	"de/beitraege":                         {"konto": "Bankkonto des Zahlers", "vorstand": "vorgeschlagene Funktion „Vorstand“ des Moduls"},
	"de/beitraege-abrechnung":              {"konto": "Bankkonto"},
	"de/beitraege-einzug":                  {"konto": "Bankkonto des Zahlers"},
	"de/domain":                            {"konto": "Konto bei Let's Encrypt"},
	"de/e-mail":                            {"konto": "Konto beim E-Mail-Anbieter"},
	"de/finanzen":                          {"konto": "Kassen- und Bankkonto"},
	"de/finanzen-abschluss":                {"konto": "Kassen- und Bankkonto"},
	"de/finanzen-auswertung":               {"konto": "Kassen- und Bankkonto", "vorstand": "echter Vorstand"},
	"de/finanzen-eingangskorb-entscheiden": {"konto": "Kassen- und Bankkonto"},
	"de/finanzen-eingangskorb-verknuepfen": {"konto": "Kassen- und Bankkonto"},
	"de/finanzen-einrichten":               {"konto": "Kassen- und Bankkonto"},
	"de/finanzen-festkasse":                {"konto": "Kassen- und Bankkonto"},
	"de/finanzen-freigaben":                {"konto": "Kassen- und Bankkonto", "vorstand": "Vorgabe der Vereinskasse: Funktion „Vorstand“"},
	"de/finanzen-haushalt":                 {"vorstand": "echter Vorstand als Gremium"},
	"de/finanzen-import":                   {"konto": "Kassen- und Bankkonto"},
	"de/finanzen-import-zuordnen":          {"konto": "Kassen- und Bankkonto"},
	"de/finanzen-pruefhinweise":            {"konto": "Kassen- und Bankkonto"},
	"de/finanzen-pruefung":                 {"konto": "Kassen- und Bankkonto", "vorstand": "Entlastung des echten Vorstands"},
	"de/finanzen-ruecklagen":               {"konto": "Kassen- und Bankkonto", "vorstand": "echter Vorstand als Gremium"},
	"de/finanzen-ruecklagen-verlauf":       {"vorstand": "echter Vorstand beschließt"},
	"de/finanzen-teilkasse":                {"konto": "Kassen- und Bankkonto", "vorstand": "echter Vorstand"},
	"de/finanzen-uebertragskorrektur":      {"konto": "Kassen- und Bankkonto"},
	"de/finanzen-vier-augen":               {"konto": "Kassen- und Bankkonto"},
	"de/finanzen-zaehlen":                  {"konto": "Kassen- und Bankkonto"},
	"de/gruppen":                           {"vorstand": "echter Vorstand als Beispiel einer Gruppe"},
	"de/spenden":                           {"vorstand": "vorgeschlagene Funktion „Vorstand“ des Moduls"},
	"de/verarbeitungsverzeichnis":          {"vorstand": "echter Vorstand nach § 26 BGB"},
	"en/backup":                            {"board": "the real board keeps the key on paper"},
	"en/beitraege":                         {"board": "the module's suggested role “Board” and the real board"},
	"en/finanzen-auswertung":               {"board": "the real board"},
	"en/finanzen-freigaben":                {"board": "default of the club treasury: the role “Board”"},
	"en/finanzen-haushalt":                 {"board": "the real board as a body"},
	"en/finanzen-pruefung":                 {"board": "discharge of the real board"},
	"en/finanzen-ruecklagen":               {"board": "the real board as a body"},
	"en/finanzen-ruecklagen-verlauf":       {"board": "the real board decides"},
	"en/finanzen-teilkasse":                {"board": "the real board"},
	"en/gruppen":                           {"board": "the real board as an example of a group"},
	"en/imkerei-varroa":                    {"board": "the mite board under the hive"},
	"en/spenden":                           {"board": "the module's suggested role “Board”"},
	"en/verarbeitungsverzeichnis":          {"board": "the real board as the club's representation"},
}

// pageText is the text of a help page as the reader sees it: title and
// body without link targets and section IDs, with inline code.
func pageText(src []byte) string {
	r := render(src)
	return r.title + "\n" + plainText(r.doc, r.source)
}

// vocabularyProblems checks every page of the source languages in fsys.
func vocabularyProblems(fsys fs.FS, phrases, kept map[string]map[string]string) []string {
	var problems []string
	used := map[string]bool{}
	for lang, words := range forbiddenWords {
		files, _ := fs.Glob(fsys, lang+"/*.md")
		for _, f := range files {
			src, err := fs.ReadFile(fsys, f)
			if err != nil {
				problems = append(problems, err.Error())
				continue
			}
			page := strings.TrimSuffix(f, ".md")
			text := pageText(src)
			for phrase := range phrases[lang] {
				if strings.Contains(text, phrase) {
					used[lang+" "+phrase] = true
					text = strings.ReplaceAll(text, phrase, " ")
				}
			}
			for _, w := range words {
				if !w.re.MatchString(text) {
					continue
				}
				if _, ok := kept[page][w.name]; ok {
					used[page+" "+w.name] = true
					continue
				}
				problems = append(problems, page+": "+w.name+" ("+strings.TrimSpace(w.re.FindString(text))+"), use "+w.use)
			}
			if id := coreRightID.FindString(text); id != "" {
				problems = append(problems, page+": "+id+", name the right as the surface does")
			}
		}
	}
	for _, lang := range slices.Sorted(maps.Keys(phrases)) {
		for _, phrase := range slices.Sorted(maps.Keys(phrases[lang])) {
			if phrases[lang][phrase] == "" {
				problems = append(problems, lang+": "+phrase+" kept without a reason")
			}
			if !used[lang+" "+phrase] {
				problems = append(problems, lang+": "+phrase+" is kept but no longer used")
			}
		}
	}
	for _, page := range slices.Sorted(maps.Keys(kept)) {
		for _, name := range slices.Sorted(maps.Keys(kept[page])) {
			if kept[page][name] == "" {
				problems = append(problems, page+": "+name+" kept without a reason")
			}
			if !used[page+" "+name] {
				problems = append(problems, page+": "+name+" is kept but no longer used")
			}
		}
	}
	slices.Sort(problems)
	return problems
}

func TestVocabularyOfTheRepository(t *testing.T) {
	for _, p := range vocabularyProblems(content, keptPhrases, keptWords) {
		t.Error(p)
	}
}

func TestVocabularyProblems(t *testing.T) {
	fsys := fstest.MapFS{
		"de/a.md": {Data: []byte("# Rollen\n\nDie Kontrolle bleibt. Siehe [Hilfe](/hilfe/rollen).\n\n## Titel {#rollen}\n")},
		"de/e.md": {Data: []byte("# E\n\nTippe **Rollen zuordnen** unter **Verwaltung → Konten**.\n")},
		"de/f.md": {Data: []byte("# F\n\nTippe **Rollen zuordnen**, dann wähle die Rolle.\n")},
		"de/b.md": {Data: []byte("# B\n\nDein Konto beim Vorstand, Recht `core.members.read`.\n")},
		"de/c.md": {Data: []byte("# C\n\nDein Zugang.\n")},
		"en/d.md": {Data: []byte("# D\n\nAsk the board or the administrators.\n")},
	}
	got := vocabularyProblems(fsys, map[string]map[string]string{
		"de": {"Rollen zuordnen": "Schaltfläche", "Rolle für Benachrichtigungen": "Beschriftung"},
	}, map[string]map[string]string{
		"de/b": {"konto": "Bankkonto"},
		"de/c": {"vorstand": "gone"},
	})
	want := []string{
		"de/a: rolle (Rolle), use Funktion",
		"de/b: core.members.read, name the right as the surface does",
		"de/b: vorstand (Vorstand), use Administration (wer Funktionen vergibt) oder Vorsitz",
		"de/c: vorstand is kept but no longer used",
		"de/e: konto (Konten), use Zugang (oder Person)",
		"de/e: menuepfad (Verwaltung → Konten), use Verwaltung → Funktionen bzw. Verwaltung → Zugänge",
		"de/f: rolle (Rolle), use Funktion",
		"de: Rolle für Benachrichtigungen is kept but no longer used",
		"en/d: admin (administrators), use the administration (role)",
		"en/d: board (board), use a person with administration",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
