// Package webui serves the administration UI that is built from web/app into static/.
package webui

import (
	"bytes"
	"embed"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// static holds the Vite build output. Only .gitkeep is in Git; "all:" makes the
// pattern match it, so the package compiles before the UI has been built.
//
//go:embed all:static
var static embed.FS

const indexFile = "index.html"

// indexCache keeps the app shell out of every cache, including the
// back/forward cache, so "Back" after signing out cannot show a page that
// was signed in.
const indexCache = "no-store"

// Handler serves the embedded UI with an SPA fallback to index.html.
func Handler() http.Handler {
	sub, err := fs.Sub(static, "static")
	if err != nil {
		panic(err) // the directory is embedded at compile time
	}
	return newHandler(sub)
}

func newHandler(files fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		urlPath := path.Clean("/" + r.URL.Path)
		name := strings.TrimPrefix(urlPath, "/")

		if reserved(urlPath) || hidden(name) {
			http.NotFound(w, r)
			return
		}
		if guestPage(urlPath) {
			// A guest link holds its token in the fragment; the page
			// itself must not land in a search index either.
			w.Header().Set("X-Robots-Tag", "noindex")
		}
		if name != "" && isFile(files, name) {
			switch {
			case name == indexFile:
				w.Header().Set("Cache-Control", indexCache)
			case strings.HasPrefix(name, "assets/"):
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			default:
				// Among them sw.js: browsers check the service worker for
				// updates anyway, no-cache keeps every cache in step.
				w.Header().Set("Cache-Control", "no-cache")
			}
			if path.Ext(name) == ".webmanifest" {
				// Not in every mime table; browsers need it for the manifest.
				w.Header().Set("Content-Type", "application/manifest+json")
			}
			serveFile(w, r, files, name)
			return
		}
		if name == "assets" || strings.HasPrefix(name, "assets/") || path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		if !isFile(files, indexFile) {
			serveNotBuilt(w)
			return
		}
		w.Header().Set("Cache-Control", indexCache)
		serveFile(w, r, files, indexFile)
	})
}

// reserved reports paths that belong to APIs and must never fall back to the UI.
func reserved(urlPath string) bool {
	for _, prefix := range []string{"/vos", "/api", "/mcp"} {
		if urlPath == prefix || strings.HasPrefix(urlPath, prefix+"/") {
			return true
		}
	}
	return false
}

// guestPage reports the pages of guests (/gast and below).
func guestPage(urlPath string) bool {
	return urlPath == "/gast" || strings.HasPrefix(urlPath, "/gast/")
}

// hidden reports dot files such as .gitkeep, which are not part of the UI.
func hidden(name string) bool {
	for _, seg := range strings.Split(name, "/") {
		if strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
}

func isFile(files fs.FS, name string) bool {
	info, err := fs.Stat(files, name)
	return err == nil && info.Mode().IsRegular()
}

func serveFile(w http.ResponseWriter, r *http.Request, files fs.FS, name string) {
	f, err := files.Open(name)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	defer f.Close()

	content, ok := f.(io.ReadSeeker)
	if !ok {
		data, err := io.ReadAll(f)
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		content = bytes.NewReader(data)
	}
	// Embedded files carry no modification time; ServeContent then omits Last-Modified.
	http.ServeContent(w, r, name, time.Time{}, content)
}

// notBuiltPage is shown when the binary was compiled without a UI build. It must
// not reveal server paths or versions and contains no inline scripts or styles (CSP).
const notBuiltPage = `<!doctype html>
<html lang="de">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>VereinOS</title></head>
<body>
<h1>Oberfläche nicht gebaut</h1>
<p>Bitte im Repository ausführen: <code>cd web &amp;&amp; pnpm install &amp;&amp; pnpm build</code></p>
<h1 lang="en">User interface not built</h1>
<p lang="en">Run in the repository: <code>cd web &amp;&amp; pnpm install &amp;&amp; pnpm build</code></p>
</body>
</html>
`

func serveNotBuilt(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = io.WriteString(w, notBuiltPage)
}
