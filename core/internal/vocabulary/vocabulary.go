// Package vocabulary holds the words the core no longer uses in texts for
// people, with what it uses instead (factory/entwurf-personen/entwurf.md,
// decisions 1 and 2): "Funktion" instead of "Rolle", "Zugang" instead of
// "Konto", "Administration" instead of "Admin" or "Vorstand" as the one who
// hands out rights. English keeps "role" and "account" and only drops
// "admin" and "board". Tests of the packages with texts use it; the
// patterns match docs/hilfe/vocabulary_test.go and
// web/app/src/vocabulary.test.ts.
package vocabulary

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Word is a forbidden word: its name, what to use instead and its pattern.
type Word struct {
	Name, Use string
	re        *regexp.Regexp
}

// Forbidden are the forbidden words per language. "rolle" leaves out
// "Kontrolle".
var Forbidden = map[string][]Word{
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

// Text is a text for people and the key that names it.
type Text struct {
	Key, Text string
}

// Exceptions are texts that keep a word on purpose: key → reason. A key
// ending in ".*" covers every key below it.
type Exceptions map[string]string

// cover returns the exception that covers key, "" for none.
func (e Exceptions) cover(key string) string {
	for _, pattern := range slices.Sorted(maps.Keys(e)) {
		if prefix, ok := strings.CutSuffix(pattern, "*"); ok && strings.HasPrefix(key, prefix) || pattern == key {
			return pattern
		}
	}
	return ""
}

// Problems checks texts in lang: one line for each forbidden word outside
// the exceptions, for each exception without a reason and for each
// exception that covers no text with a forbidden word any more, sorted.
func Problems(lang string, texts []Text, kept Exceptions) []string {
	var problems []string
	used := map[string]bool{}
	for _, t := range texts {
		for _, w := range Forbidden[lang] {
			found := w.re.FindString(t.Text)
			if found == "" {
				continue
			}
			if pattern := kept.cover(t.Key); pattern != "" {
				used[pattern] = true
				continue
			}
			problems = append(problems, t.Key+": "+w.Name+" ("+strings.TrimSpace(found)+"), use "+w.Use)
		}
	}
	for pattern, reason := range kept {
		if reason == "" {
			problems = append(problems, pattern+" kept without a reason")
		}
		if !used[pattern] {
			problems = append(problems, pattern+" is kept but no longer used")
		}
	}
	slices.Sort(problems)
	return problems
}
