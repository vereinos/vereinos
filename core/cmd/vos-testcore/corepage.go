package main

import (
	"html/template"
	"net/http"
	"strconv"
	"strings"
)

// corePagePaths are the core pages the top bar links to (home, account,
// sign-in, administration). The test core has none of them; instead of a
// bare 404 it explains that. Other paths on the core host stay 404.
var corePagePaths = []string{"GET /{$}", "GET /konto/", "GET /anmelden", "GET /verwaltung/"}

// corePageCSP allows nothing: the page has no script, style or image.
const corePageCSP = "default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

type corePageText struct {
	Lang, Title, Text, Back string
}

// corePageTexts are the two languages of the page. They live here and not
// in the i18n files, because the page belongs to the test core only.
var corePageTexts = map[string]corePageText{
	"de": {
		Lang:  "de",
		Title: "Testumgebung: Hier wäre der Kern des Vereins",
		Text:  "Im echten Betrieb führt dieser Link zum Kern von VereinOS, etwa zum Konto, zur Anmeldung oder zur Verwaltung; der Testkern prüft nur das Modul und bildet diese Seiten nicht nach.",
		Back:  "Zurück zum Modul",
	},
	"en": {
		Lang:  "en",
		Title: "Test environment: the association's core would be here",
		Text:  "In real operation this link leads to the VereinOS core, for example to the account, the sign-in or the administration; the test core only checks the module and does not imitate these pages.",
		Back:  "Back to the module",
	},
}

var corePageTemplate = template.Must(template.New("core").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
</head>
<body>
<main>
<h1>{{.Title}}</h1>
<p>{{.Text}}</p>
<p><a href="{{.ModuleURL}}">{{.Back}}</a></p>
</main>
</body>
</html>
`))

// corePage serves the hint page in the language of Accept-Language.
func (tc *TestCore) corePage(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", corePageCSP)
	h.Set("Cache-Control", "no-store")
	h.Set("Vary", "Accept-Language")
	data := struct {
		corePageText
		ModuleURL string
	}{corePageTexts[pageLanguage(r.Header.Get("Accept-Language"))], tc.moduleURL + "/"}
	_ = corePageTemplate.Execute(w, data)
}

// pageLanguage picks de or en from an Accept-Language header by weight,
// the first of equal weight; anything else gives de.
func pageLanguage(header string) string {
	best, bestQ := "de", 0.0
	for _, part := range strings.Split(header, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		lang, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(tag)), "-")
		if _, ok := corePageTexts[lang]; !ok {
			continue
		}
		q := 1.0
		for _, p := range strings.Split(params, ";") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(p), "q="); ok {
				if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 && f <= 1 {
					q = f
				} else {
					q = 0
				}
			}
		}
		if q > bestQ {
			best, bestQ = lang, q
		}
	}
	return best
}
