package api

import (
	"encoding/json"
	"net/http"
	"regexp"
	"testing"
)

// The record of processing activities speaks the words of the surface, as
// the core does (core/internal/records/vocabulary_test.go): "Funktion"
// instead of "Rolle", "Zugang" for a person's access to VereinOS. "Konto"
// stays for cash boxes and bank accounts, so only the phrases that meant
// the access are forbidden. "Vorstand" only names the real board as an
// example of who holds a right (Kassenwart, Vorstand, Kassenprüfung).
var recordsForbiddenDe = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(?:^|[^t])rolle`),
	regexp.MustCompile(`Konten mit de[mn] Recht|Konten, die eine Freigabe|welches Konto|Kennung des Kontos \(sub\)|der Kern das Konto|(?:beantragenden|entscheidenden|abschließenden|anlegenden|beschließenden|eintragenden) Kontos|(?:buchendes|importierendes|zählendes|abschließendes|erstellendes|beantragende|zweites|anderes|neue) Konto`),
	regexp.MustCompile(`Vorstand[^,)]|Vorstand$|[^ ]Vorstand`),
}

// germanTexts collects every "de" text below v.
func germanTexts(v any, out *[]string) {
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			if s, ok := x.(string); ok && k == "de" {
				*out = append(*out, s)
				continue
			}
			germanTexts(x, out)
		}
	case []any:
		for _, x := range v {
			germanTexts(x, out)
		}
	}
}

func recordsVocabularyProblems(texts []string) []string {
	var problems []string
	for _, s := range texts {
		for _, re := range recordsForbiddenDe {
			if m := re.FindString(s); m != "" {
				problems = append(problems, m+" in: "+s)
			}
		}
	}
	return problems
}

func TestRecordsVocabulary(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	w := e.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	var body any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	var texts []string
	germanTexts(body, &texts)
	if len(texts) < 50 {
		t.Fatalf("only %d German texts", len(texts))
	}
	for _, p := range recordsVocabularyProblems(texts) {
		t.Error(p)
	}
}

func TestRecordsVocabularyProblems(t *testing.T) {
	for _, tt := range []struct {
		text string
		bad  bool
	}{
		{"Inhaber von Rollen im Verein", true},
		{"Vier-Augen-Kontrolle", false},
		{"Nachvollziehen, welches Konto eine Kategorie angelegt hat", true},
		{"Pseudonyme Kennung des Kontos (sub), Zeitpunkt", true},
		{"Kürzel und Kennung des Kontos, Feld", false},
		{"Kontoauszugsbeträge der Bankkonten des Vereins und je Übertragskorrektur Konto", false},
		{"Zugänge mit dem Recht finanzen.lesen (Kassenwart, Vorstand, Kassenprüfung)", false},
		{"Frag den Vorstand", true},
	} {
		if got := len(recordsVocabularyProblems([]string{tt.text})) > 0; got != tt.bad {
			t.Errorf("%q: problem %v, want %v", tt.text, got, tt.bad)
		}
	}
}
