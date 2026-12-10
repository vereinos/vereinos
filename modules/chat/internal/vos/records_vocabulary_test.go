package vos

import (
	"encoding/json"
	"regexp"
	"testing"
)

// The record of processing activities speaks the words of the surface, as
// the core does (core/internal/records/vocabulary_test.go): "Funktion"
// instead of "Rolle", "Zugang" instead of "Konto". The chat knows no cash or
// bank account, so every "Konto" is forbidden; "Vorstand" only as an example
// in brackets.
var recordsForbiddenDe = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(?:^|[^t])rolle`),
	regexp.MustCompile(`\bKont(?:o|os|en)\b`),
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
	raw, err := json.Marshal(Records(30))
	if err != nil {
		t.Fatal(err)
	}
	var body any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	var texts []string
	germanTexts(body, &texts)
	if len(texts) < 30 {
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
		{"Gruppen an eine Rolle des Vereins binden", true},
		{"Mitglieder einer Rollengruppe", true},
		{"Alle aktiven Konten des Vereins", true},
		{"je Konto die Summe", true},
		{"Merkmale der Schnellkontrolle", false},
		{"Alle aktiven Zugänge des Vereins mit einer Funktion", false},
		{"Frag den Vorstand", true},
	} {
		if got := len(recordsVocabularyProblems([]string{tt.text})) > 0; got != tt.bad {
			t.Errorf("%q: problem %v, want %v", tt.text, got, tt.bad)
		}
	}
}
