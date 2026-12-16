// Package webui serves the treasury UI, built from modules/finanzen/web into
// static/ (cd web && pnpm build). Only .gitkeep is in Git, so the module
// compiles without a build; then / answers 404 {"error":"ui_not_built"}.
// Copied from modules/spenden/internal/webui (a shared package under sdk/
// is a follow-up).
//
// The shell index.html holds no data, so it is served without a session
// too, never cached (no-store). Files under assets/ carry a hash in their
// name and are immutable. The paths of the API, the mandatory endpoints
// and the sign-in never fall back to the shell. The shell and every app
// route carry a Content-Security-Policy of their own (CSP), which the
// ingress keeps: its default plus the core for the top bar and the module
// menu. Every other file gets the default of the ingress.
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

//go:embed all:static
var static embed.FS

const indexFile = "index.html"

// CSP is the policy of the shell: the default CSP of the ingress
// (core/internal/ingress/proxy.go) with scripts and requests to the core
// (top bar and module menu, sdk/topbar.md). core is the origin of the
// core or "" without one. styles are hash sources ('sha256-…') of inline
// styles allowed besides the files of the UI: the printouts open as blob:
// URL and keep this policy. No other host, no 'unsafe-inline'.
func CSP(core string, styles ...string) string {
	src := "'self'"
	if core != "" {
		src += " " + core
	}
	style := ""
	if len(styles) > 0 {
		style = "; style-src 'self' " + strings.Join(styles, " ")
	}
	return "default-src 'self'; script-src " + src + "; connect-src " + src + style + "; img-src 'self'; frame-ancestors 'none'"
}

// Handler serves the embedded UI with csp on the shell.
func Handler(csp string) http.Handler {
	sub, err := fs.Sub(static, "static")
	if err != nil {
		panic(err) // the directory is embedded at compile time
	}
	return New(sub, csp)
}

// New serves files as UI with a fallback to index.html for app routes.
// Only GET and HEAD; anything else gets 404 like an unknown path. csp goes
// on the shell, by name or as an app route.
func New(files fs.FS, csp string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The address of a page holds IDs of accounts and drafts
		// (/?account=…, /book?draft=…): they never leave the origin as a
		// referrer.
		w.Header().Set("Referrer-Policy", "same-origin")
		urlPath := path.Clean("/" + r.URL.Path)
		name := strings.TrimPrefix(urlPath, "/")
		if (r.Method != http.MethodGet && r.Method != http.MethodHead) || reserved(urlPath) || hidden(name) {
			writeError(w, http.StatusNotFound, "not_found")
			return
		}
		if name != "" && isFile(files, name) {
			h := w.Header()
			switch {
			case name == indexFile:
				h.Set("Cache-Control", "no-store")
				h.Set("Content-Security-Policy", csp)
			case strings.HasPrefix(name, "assets/"):
				h.Set("Cache-Control", "public, max-age=31536000, immutable")
			default:
				h.Set("Cache-Control", "no-cache")
			}
			if path.Ext(name) == ".webmanifest" {
				// Not in every mime table; browsers need it for the manifest.
				h.Set("Content-Type", "application/manifest+json")
			}
			serveFile(w, r, files, name)
			return
		}
		// A missing file is no app route.
		if name == "assets" || strings.HasPrefix(name, "assets/") || path.Ext(name) != "" {
			writeError(w, http.StatusNotFound, "not_found")
			return
		}
		if !isFile(files, indexFile) {
			writeError(w, http.StatusNotFound, "ui_not_built")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", csp)
		serveFile(w, r, files, indexFile)
	})
}

// reserved reports paths that belong to the server, never to the UI.
func reserved(urlPath string) bool {
	for _, prefix := range []string{"/api", "/vos", "/login", "/callback", "/logout"} {
		if urlPath == prefix || strings.HasPrefix(urlPath, prefix+"/") {
			return true
		}
	}
	return false
}

// hidden reports dot files such as .gitkeep.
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
	data, err := fs.ReadFile(files, name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Embedded files carry no modification time; ServeContent then omits
	// Last-Modified and answers Range requests.
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func writeError(w http.ResponseWriter, status int, code string) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `{"error":"`+code+`"}`+"\n")
}
