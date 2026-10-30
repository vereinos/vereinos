// Package ui renders the few HTML pages of the module until the real
// surface comes (Etappe 2): the placeholder start page and the pages of
// the sign-in, and the medicine record to print and as CSV. Texts are in
// German and English; the language follows Accept-Language. The pages
// have no scripts; only the medicine record has a style.
package ui

import (
	"html/template"
	"net/http"
	"strconv"
	"strings"
)

// Page names a page and its texts.
type Page string

// The pages.
const (
	PageHome          Page = "home"
	PageSignedOut     Page = "signed_out"
	PageSignInFailed  Page = "sign_in_failed"
	PageNotConfigured Page = "not_configured"
)

type texts struct {
	Title      string
	SignedInAs string // only on PageHome, before the name
	Body       string
	SignOut    string
	SignIn     string
}

var catalog = map[string]map[Page]texts{
	"de": {
		PageHome:          {Title: "Imkerei", SignedInAs: "Angemeldet als", Body: "Die Oberfläche folgt bald. Bis dahin ist hier noch nichts zu tun.", SignOut: "Abmelden"},
		PageSignedOut:     {Title: "Abgemeldet", Body: "Du bist von der Imkerei abgemeldet.", SignIn: "Wieder anmelden"},
		PageSignInFailed:  {Title: "Anmeldung nicht möglich", Body: "Die Anmeldung hat nicht geklappt. Bitte versuche es noch einmal.", SignIn: "Noch einmal anmelden"},
		PageNotConfigured: {Title: "Anmeldung nicht eingerichtet", Body: "Für dieses Modul ist die Anmeldung noch nicht eingerichtet. Bitte informiere die Administration deines Vereins."},
	},
	"en": {
		PageHome:          {Title: "Beekeeping", SignedInAs: "Signed in as", Body: "The user interface is coming soon. Until then there is nothing to do here.", SignOut: "Sign out"},
		PageSignedOut:     {Title: "Signed out", Body: "You are signed out of Beekeeping.", SignIn: "Sign in again"},
		PageSignInFailed:  {Title: "Sign-in not possible", Body: "Signing in did not work. Please try again.", SignIn: "Sign in again"},
		PageNotConfigured: {Title: "Sign-in not set up", Body: "Sign-in is not set up for this module yet. Please tell the administrators of your club."},
	},
}

// Languages are the languages of the texts, the first is the default.
var Languages = []string{"de", "en"}

// Lang picks the language for r from Accept-Language (RFC 9110 §12.5.4):
// the supported language with the highest weight, else the default.
func Lang(r *http.Request) string {
	best, bestQ := Languages[0], -1.0
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		q := 1.0
		if v, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				continue
			}
			q = f
		}
		primary, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(tag)), "-")
		for _, l := range Languages {
			if primary == l && q > 0 && q > bestQ {
				best, bestQ = l, q
			}
		}
	}
	return best
}

var page = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.T.Title}}</title>
</head>
<body>
<main>
<h1>{{.T.Title}}</h1>
{{if .Name}}<p>{{.T.SignedInAs}} <strong>{{.Name}}</strong></p>
{{end}}<p>{{.T.Body}}</p>
{{if .T.SignOut}}<form method="post" action="/logout"><button type="submit">{{.T.SignOut}}</button></form>
{{end}}{{if .T.SignIn}}<p><a href="/login">{{.T.SignIn}}</a></p>
{{end}}{{if .Code}}<p><small><code>{{.Code}}</code></small></p>
{{end}}</main>
</body>
</html>
`))

// Render writes page p with status. name is the display name on PageHome,
// code an error code shown under the text.
func Render(w http.ResponseWriter, r *http.Request, status int, p Page, name, code string) {
	lang := Lang(r)
	SetHTMLHeaders(w.Header())
	w.WriteHeader(status)
	_ = page.Execute(w, struct {
		Lang, Name, Code string
		T                texts
	}{lang, name, code, catalog[lang][p]})
}

// SetHTMLHeaders sets the headers of every HTML answer: no sniffing, a CSP
// that allows nothing but the own origin, and no caching (the page shows
// the name of the account).
func SetHTMLHeaders(h http.Header) {
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'self'")
	h.Set("Cache-Control", "no-store")
}
