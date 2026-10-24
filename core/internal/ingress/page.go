package ingress

import (
	"html/template"
	"net/http"
)

type pageText struct {
	TitleDe, De, TitleEn, En string
}

var (
	pageNotFound = pageText{
		TitleDe: "Seite nicht gefunden", De: "Unter dieser Adresse gibt es keine Seite.",
		TitleEn: "Page not found", En: "There is no page at this address.",
	}
	pageUnreachable = pageText{
		TitleDe: "Modul nicht erreichbar", De: "Das Modul ist gerade nicht erreichbar. Bitte versuche es später noch einmal oder informiere die Administration deines Vereins.",
		TitleEn: "Module not reachable", En: "The module cannot be reached right now. Please try again later or tell the administrators of your club.",
	}
	pageTimeout = pageText{
		TitleDe: "Modul antwortet nicht", De: "Das Modul hat nicht rechtzeitig geantwortet. Bitte versuche es später noch einmal.",
		TitleEn: "Module does not respond", En: "The module did not answer in time. Please try again later.",
	}
	pageOpen = pageText{
		TitleDe: "Modul gestört", De: "Das Modul ist gerade gestört. Bitte versuche es in 30 Sekunden noch einmal.",
		TitleEn: "Module unavailable", En: "The module is unavailable right now. Please try again in 30 seconds.",
	}
	pageTooLarge = pageText{
		TitleDe: "Anfrage zu groß", De: "Die Anfrage ist größer als 10 MiB und wurde nicht an das Modul weitergegeben.",
		TitleEn: "Request too large", En: "The request is larger than 10 MiB and was not passed to the module.",
	}
	pageUpgrade = pageText{
		TitleDe: "Nicht unterstützt", De: "Module können noch keine dauerhaften Verbindungen (WebSockets) nutzen.",
		TitleEn: "Not supported", En: "Modules cannot use persistent connections (WebSockets) yet.",
	}
)

// pageTemplate has no styles and no scripts, so CSP default-src 'none'
// needs no exception.
var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.TitleDe}} – {{.TitleEn}}</title>
</head>
<body>
<main>
<h1>{{.TitleDe}}</h1>
<p>{{.De}}</p>
<p><a href="/">Zur Startseite</a></p>
<section lang="en">
<h2>{{.TitleEn}}</h2>
<p>{{.En}}</p>
<p><a href="/">To the start page</a></p>
</section>
</main>
</body>
</html>
`))

// writePage answers with a page of the proxy itself.
func writePage(w http.ResponseWriter, r *http.Request, status int, text pageText) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	_ = pageTemplate.Execute(w, text)
}
