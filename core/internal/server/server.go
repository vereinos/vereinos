// Package server holds the HTTP surface of vos-core.
package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"codeberg.org/oerm/vereinos/core/internal/routes"
	"codeberg.org/oerm/vereinos/core/internal/webui"
)

// Option adds routes to the handler built by NewHandler.
type Option func(*http.ServeMux)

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
	return func(mux *http.ServeMux) {
		routes.Record(prefix)
		routes.Record(prefix + "/")
		mux.Handle(prefix, h)
		mux.Handle(prefix+"/", h)
	}
}

func NewHandler(version string, opts ...Option) http.Handler {
	mux := http.NewServeMux()
	routes.Record("GET /vos/health")
	routes.Record("/")
	mux.HandleFunc("GET /vos/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
	})
	for _, opt := range opts {
		opt(mux)
	}
	// Not "GET /": ServeMux rejects that next to the method-less API mounts
	// as a conflicting pattern. The more specific API and /vos patterns win.
	mux.Handle("/", getOnly(webui.Handler()))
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
