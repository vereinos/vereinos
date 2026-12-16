// Package server holds the HTTP surface of vos-core.
package server

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"path"
	"strings"

	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/routes"
	"github.com/vereinos/vereinos/core/internal/webui"
)

// Option adds routes to the handler built by NewHandler or changes how it
// serves the UI.
type Option func(*handler)

// handler collects what the options set up.
type handler struct {
	mux *http.ServeMux
	// ui wraps the UI fallback, nil leaves it as is.
	ui func(http.Handler) http.Handler
}

// WithAPI mounts h at prefix and everything below it, e.g. "/api/v1/members"
// and "/api/v1/members/{id}". h sees the full path and is responsible for
// authorizing every request. prefix must start with "/api/" or
// "/.well-known/" or be "/oidc" (the OIDC provider for modules) or "/mcp"
// (the MCP gateway) and must not end with "/"; anything else is a
// programming error and panics.
func WithAPI(prefix string, h http.Handler) Option {
	root := strings.HasPrefix(prefix, "/api/") || strings.HasPrefix(prefix, "/.well-known/") || prefix == "/oidc" || prefix == "/mcp"
	if !root || strings.HasSuffix(prefix, "/") || h == nil {
		panic(fmt.Sprintf("server: invalid API mount %q", prefix))
	}
	return func(hd *handler) {
		routes.Record(prefix)
		routes.Record(prefix + "/")
		hd.mux.Handle(prefix, h)
		hd.mux.Handle(prefix+"/", h)
	}
}

// WithCanonicalHost sends a browser that opens a UI page under another host
// than publicURL there with 302: passkeys only work at the public origin.
// The target comes only from publicURL, never from the request. Requests
// without Host and those whose direct sender trustedPeer accepts (a reverse
// proxy that rewrites Host) stay where they are, so a proxy cannot cause a
// loop; the sign-in page shows a hint instead. APIs, /vos/health and the
// hosts of modules (ingress.Wrap) are not affected. publicURL must pass
// config.ParsePublicURL; anything else is a programming error and panics.
func WithCanonicalHost(publicURL string, trustedPeer func(*http.Request) bool) Option {
	u, err := config.ParsePublicURL(publicURL)
	if err != nil {
		panic(fmt.Sprintf("server: invalid public URL %q: %v", publicURL, err))
	}
	want := canonicalHostPort(u.Host, u.Scheme)
	origin := u.Scheme + "://" + u.Host
	return func(hd *handler) {
		hd.ui = func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.Host != "" &&
					!reservedPath(r.URL.Path) && canonicalHostPort(r.Host, u.Scheme) != want &&
					(trustedPeer == nil || !trustedPeer(r)) {
					w.Header().Set("Cache-Control", "no-store")
					http.Redirect(w, r, origin+r.URL.RequestURI(), http.StatusFound)
					return
				}
				next.ServeHTTP(w, r)
			})
		}
	}
}

// canonicalHostPort lowercases host, drops a trailing dot and adds the
// default port of scheme if hostport has none.
func canonicalHostPort(hostport, scheme string) string {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		host, port = hostport, ""
	}
	if port == "" {
		port = "80"
		if scheme == "https" {
			port = "443"
		}
	}
	return net.JoinHostPort(strings.TrimSuffix(strings.ToLower(host), "."), port)
}

// reservedPath reports paths of APIs and the core itself, which never
// redirect, even where nothing is mounted.
func reservedPath(p string) bool {
	p = path.Clean("/" + p)
	for _, prefix := range []string{"/vos", "/api", "/mcp", "/oidc", "/.well-known"} {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return false
}

func NewHandler(version string, opts ...Option) http.Handler {
	mux := http.NewServeMux()
	hd := &handler{mux: mux}
	routes.Record("GET /vos/health")
	routes.Record("/")
	mux.HandleFunc("GET /vos/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
	})
	for _, opt := range opts {
		opt(hd)
	}
	ui := webui.Handler()
	if hd.ui != nil {
		ui = hd.ui(ui)
	}
	// Not "GET /": ServeMux rejects that next to the method-less API mounts
	// as a conflicting pattern. The more specific API and /vos patterns win.
	mux.Handle("/", getOnly(ui))
	return securityHeaders(mux)
}

// getOnly answers every method except GET and HEAD with 405, as ServeMux
// does for a method-bound pattern.
func getOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
