package ingress

import (
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"net/http"
)

// The texts of the error pages are written here in German and English
// instead of going through the i18n of the web UI, on purpose: the proxy
// answers before and without the core UI (for unknown hosts, a module
// that is down, a broken request), so the pages must not depend on its
// bundle, scripts or language detection. docs/ingress.md lists this as a
// known exception.
type pageText struct {
	TitleDe, De, TitleEn, En string
	// AdminDe and AdminEn are an optional hint for the administrators.
	AdminDe, AdminEn string
}

var (
	pageNoModule = pageText{
		TitleDe: "Seite nicht gefunden",
		De:      "Diese Adresse gehört zu keinem Modul deines Vereins. Prüfe die Schreibweise oder öffne die Startseite des Vereins.",
		AdminDe: "Für die Administration: „vos-core ingress list“ zeigt die eingetragenen Module. Nach „vos-core ingress set“ muss vos-core neu gestartet werden, erst dann ist das Modul hier erreichbar.",
		TitleEn: "Page not found",
		En:      "This address does not belong to any module of your club. Check the spelling or open the start page of the club.",
		AdminEn: "For administrators: \"vos-core ingress list\" shows the registered modules. After \"vos-core ingress set\", restart vos-core; only then the module opens here.",
	}
	pageNotFound = pageText{
		TitleDe: "Seite nicht gefunden", De: "Unter dieser Adresse gibt es keine Seite. Prüfe die Adresse oder öffne die Startseite des Vereins.",
		TitleEn: "Page not found", En: "There is no page at this address. Check the address or open the start page of the club.",
	}
	pageBadRequest = pageText{
		TitleDe: "Ungültige Adresse", De: "Die Adresse enthält Steuerzeichen und wurde nicht an das Modul weitergegeben. Prüfe die Adresse oder öffne die Startseite des Vereins.",
		TitleEn: "Invalid address", En: "The address contains control characters and was not passed to the module. Check the address or open the start page of the club.",
	}
	pageUnreachable = pageText{
		TitleDe: "Modul nicht erreichbar", De: "Das Modul ist gerade nicht erreichbar. Lade die Seite in ein paar Minuten neu. Klappt es dann noch nicht, informiere die Administration deines Vereins.",
		TitleEn: "Module not reachable", En: "The module cannot be reached right now. Reload the page in a few minutes. If it still does not work, tell the administrators of your club.",
	}
	pageTimeout = pageText{
		TitleDe: "Modul antwortet nicht", De: "Das Modul hat nicht rechtzeitig geantwortet. Lade die Seite in ein paar Minuten neu.",
		TitleEn: "Module does not respond", En: "The module did not answer in time. Reload the page in a few minutes.",
	}
	pageOpen = pageText{
		TitleDe: "Modul gestört", De: "Das Modul ist gerade gestört. Lade die Seite in 30 Sekunden neu.",
		TitleEn: "Module unavailable", En: "The module is unavailable right now. Reload the page in 30 seconds.",
	}
	pageTooLarge = pageText{
		TitleDe: "Anfrage zu groß", De: "Die Anfrage ist größer als 10 Megabyte und wurde nicht an das Modul weitergegeben. Verkleinere zum Beispiel eine Datei, bevor du sie hochlädst.",
		TitleEn: "Request too large", En: "The request is larger than 10 megabytes and was not passed to the module. For example, make a file smaller before you upload it.",
	}
	pageUpgrade = pageText{
		TitleDe: "Nicht unterstützt", De: "Module können noch keine dauerhaften Verbindungen (WebSockets) nutzen. Funktioniert das Modul deshalb nicht, informiere die Administration deines Vereins.",
		TitleEn: "Not supported", En: "Modules cannot use persistent connections (WebSockets) yet. If the module does not work because of this, tell the administrators of your club.",
	}
)

// pageStyle only makes the link a touch target of 48 px and keeps lines
// short; colours come from the browser (color-scheme light dark). It is
// allowed by its hash, so the page still needs no script and no other
// source.
const pageStyle = `body{font-family:system-ui,sans-serif;line-height:1.5;max-width:40rem;margin:0 auto;padding:16px}a{display:inline-block;min-height:48px;min-width:48px;line-height:48px}p{overflow-wrap:anywhere}`

var pageCSP = func() string {
	sum := sha256.Sum256([]byte(pageStyle))
	return "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'; frame-ancestors 'none'"
}()

var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<meta name="robots" content="noindex">
<title>{{.TitleDe}} – {{.TitleEn}}</title>
<style>{{.Style}}</style>
</head>
<body>
<main>
<h1>{{.TitleDe}}</h1>
<p>{{.De}}</p>
{{if .AdminDe}}<p>{{.AdminDe}}</p>{{end}}
<section lang="en">
<h2>{{.TitleEn}}</h2>
<p>{{.En}}</p>
{{if .AdminEn}}<p>{{.AdminEn}}</p>{{end}}
</section>
<p><a href="{{.Home}}">Zur Startseite des Vereins</a> · <a href="{{.Home}}" lang="en">To the club's start page</a></p>
</main>
</body>
</html>
`))

// writePage answers with a page of the proxy itself; home is the start
// page of the core.
func writePage(w http.ResponseWriter, r *http.Request, status int, text pageText, home string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", pageCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	_ = pageTemplate.Execute(w, struct {
		pageText
		Style template.CSS
		Home  string
	}{text, template.CSS(pageStyle), home})
}
