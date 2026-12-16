package oidc

import (
	"html/template"
	"mime"
	"net/http"
	"strings"

	"github.com/vereinos/vereinos/core/internal/i18n"
)

// AuthorizeError answers an authorize request that cannot go back to the
// module or AI application (client or redirect URI unknown). A browser gets a short page in
// German and English, everything else the OAuth error as JSON.
func AuthorizeError(w http.ResponseWriter, r *http.Request, status int, code string) {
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
		errorLabels
		Code string
		Text errorText
	}{errorPageLabels, code, text})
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

// bilingual returns the German and the English text of key.
func bilingual(key string) errorText {
	return errorText{De: i18n.T("de", key, nil), En: i18n.T("en", key, nil)}
}

// errorKeys name the text of each OAuth error code under oidc.error in the
// locale files.
var errorKeys = map[string]string{
	"invalid_request":      "oidc.error.invalid_request",
	"invalid_client":       "oidc.error.not_set_up",
	"invalid_redirect_uri": "oidc.error.not_set_up",
	"server_error":         "oidc.error.server_error",
	// A guest has no module to sign in to (yet).
	"guest_not_allowed": "oidc.error.guest_not_allowed",
	// The MCP gateway: the metadata document of an AI application could
	// not be fetched or does not fit the request.
	"invalid_client_metadata": "oidc.error.client_unverified",
}

var errorTexts = func() map[string]errorText {
	out := make(map[string]errorText, len(errorKeys))
	for code, key := range errorKeys {
		out[code] = bilingual(key)
	}
	return out
}()

// errorLabels are the fixed texts of the error page.
type errorLabels struct {
	Title, CodeLabel string
	Heading, Home    errorText
}

var errorPageLabels = func() errorLabels {
	heading, code := bilingual("oidc.error_page.heading"), bilingual("oidc.error_page.code")
	return errorLabels{
		Title:     heading.De + " – " + heading.En,
		CodeLabel: code.De + " / " + code.En,
		Heading:   heading,
		Home:      bilingual("oidc.error_page.home"),
	}
}()

// errorPage has no styles and no scripts, so the CSP default-src 'self'
// needs no exception.
var errorPage = template.Must(template.New("error").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.Title}}</title>
</head>
<body>
<main>
<h1>{{.Heading.De}}</h1>
<p>{{.Text.De}}</p>
<p><a href="/">{{.Home.De}}</a></p>
<section lang="en">
<h2>{{.Heading.En}}</h2>
<p>{{.Text.En}}</p>
<p><a href="/">{{.Home.En}}</a></p>
</section>
<p><small>{{.CodeLabel}}: <code>{{.Code}}</code></small></p>
</main>
</body>
</html>
`))
