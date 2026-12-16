package ingress

import (
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/i18n"
)

// The texts of the error pages come from the locale files of the core
// (core/internal/i18n, Weblate component core), not from the i18n of the
// web UI, on purpose: the proxy answers before and without the core UI
// (for unknown hosts, a module that is down, a broken request), so the
// pages must not depend on its bundle, scripts or language detection. The
// locale files are embedded; docs/ingress.md lists this as a known
// exception.
type pageText struct {
	TitleDe, De, TitleEn, En string
	// AdminDe and AdminEn are an optional hint for the administrators.
	AdminDe, AdminEn string
}

// newPageText builds the texts of a page from ingress.page.<name> in the
// locale files; admin adds its hint for the administrators.
func newPageText(name string, admin bool) pageText {
	key := "ingress.page." + name + "."
	t := pageText{
		TitleDe: i18n.T("de", key+"title", nil), De: i18n.T("de", key+"text", nil),
		TitleEn: i18n.T("en", key+"title", nil), En: i18n.T("en", key+"text", nil),
	}
	if admin {
		t.AdminDe, t.AdminEn = i18n.T("de", key+"admin", nil), i18n.T("en", key+"admin", nil)
	}
	return t
}

var (
	pageNoModule    = newPageText("no_module", true)
	pageNotFound    = newPageText("not_found", false)
	pageBadRequest  = newPageText("bad_request", false)
	pageUnreachable = newPageText("unreachable", false)
	pageTimeout     = newPageText("timeout", false)
	pageOpen        = newPageText("open", false)
	pageTooLarge    = newPageText("too_large", false)
	pageUpgrade     = newPageText("upgrade", false)
	pageBusy        = newPageText("busy", false)

	// pageHomeDe and pageHomeEn are the texts of the link to the start
	// page of the club.
	pageHomeDe = i18n.T("de", "ingress.page.home", nil)
	pageHomeEn = i18n.T("en", "ingress.page.home", nil)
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
<p><a href="{{.Home}}">{{.HomeDe}}</a> · <a href="{{.Home}}" lang="en">{{.HomeEn}}</a></p>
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
		Style          template.CSS
		Home           string
		HomeDe, HomeEn string
	}{text, template.CSS(pageStyle), home, pageHomeDe, pageHomeEn})
}
