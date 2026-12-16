package i18n

import (
	"maps"
	"slices"
	"testing"

	"github.com/vereinos/vereinos/core/internal/vocabulary"
)

// keptWords are texts of the core that keep a forbidden word on purpose,
// like the exceptions in web/app/src/vocabulary.test.ts.
var keptWords = map[string]vocabulary.Exceptions{
	"de": {
		"dataexport.contactText":   "echter Vorstand als Ansprechpartner für Auskunft und Anträge",
		"dataexport.sstatus.error": "echter Vorstand gibt fehlende Daten auf Anfrage heraus",
		"ropa.representation":      "echter Vorstand nach § 26 BGB als Vertretung des Vereins",
	},
	"en": {
		"dataexport.contactText":       "the real board as contact for the report and requests",
		"dataexport.sstatus.error":     "the real board provides missing data on request",
		"ropa.representation":          "the real board as the club's representation",
		"ingress.page.no_module.admin": "whoever runs the server and its command line, not a function in the club",
	},
}

// TestVocabularyOfTheCore checks the source languages; the others come
// from Weblate.
func TestVocabularyOfTheCore(t *testing.T) {
	for _, lang := range []string{"de", "en"} {
		flat := texts[lang]
		if len(flat) < 200 {
			t.Fatalf("%s: only %d texts", lang, len(flat))
		}
		var list []vocabulary.Text
		for _, key := range slices.Sorted(maps.Keys(flat)) {
			list = append(list, vocabulary.Text{Key: key, Text: flat[key]})
		}
		for _, p := range vocabulary.Problems(lang, list, keptWords[lang]) {
			t.Error(lang + ": " + p)
		}
	}
}
