package oidc

import (
	"html/template"
	"mime"
	"net/http"
	"strings"
)

// authorizeError answers an authorize request that cannot go back to the
// module (client or redirect URI unknown). A browser gets a short page in
// German and English, everything else the OAuth error as JSON.
func authorizeError(w http.ResponseWriter, r *http.Request, status int, code string) {
	if !wantsHTML(r) {
		writeJSON(w, status, oauthError{Error: code})
		return
	}
	text, ok := errorTexts[code]
	if !ok {
		text = errorTexts["server_error"]
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_ = errorPage.Execute(w, struct {
		Code string
		errorText
	}{code, text})
}

// wantsHTML reports whether the Accept header names text/html, as
// browsers send it for a navigation.
func wantsHTML(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept"), ",") {
		if t, _, err := mime.ParseMediaType(strings.TrimSpace(part)); err == nil && t == "text/html" {
			return true
		}
	}
	return false
}

type errorText struct{ De, En string }

var (
	notSetUp = errorText{
		De: "Dieses Modul ist nicht richtig eingerichtet. Bitte informiere die Administration deines Vereins.",
		En: "This module is not set up correctly. Please tell the administrators of your club.",
	}
	errorTexts = map[string]errorText{
		"invalid_request": {
			De: "Die Anmeldung beim Modul ist fehlerhaft. Bitte geh zurück zum Modul und versuche es noch einmal.",
			En: "The sign-in request of the module is invalid. Please go back to the module and try again.",
		},
		"invalid_client":       notSetUp,
		"invalid_redirect_uri": notSetUp,
		"server_error": {
			De: "Etwas ist schiefgegangen. Bitte versuche es später noch einmal.",
			En: "Something went wrong. Please try again later.",
		},
	}
)

// errorPage has no styles and no scripts, so the CSP default-src 'self'
// needs no exception.
var errorPage = template.Must(template.New("error").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>Anmeldung nicht möglich – Sign-in not possible</title>
</head>
<body>
<main>
<h1>Anmeldung nicht möglich</h1>
<p>{{.De}}</p>
<p><a href="/">Zur Startseite</a></p>
<section lang="en">
<h2>Sign-in not possible</h2>
<p>{{.En}}</p>
<p><a href="/">Go to the start page</a></p>
</section>
<p><small>Fehlercode / error code: <code>{{.Code}}</code></small></p>
</main>
</body>
</html>
`))
