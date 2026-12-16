package terminal

import (
	"net/http"
	"path"
	"strings"

	"github.com/vereinos/vereinos/core/internal/auth"
)

// CoreHost is the only Host the shell may send on core.sock: the default
// address of vos, which the agent passes on to core.sock.
const CoreHost = "127.0.0.1:8300"

// CoreSockHandler serves next on core.sock of terminal tid: only Host
// CoreHost without X-Forwarded-* or Forwarded (else 403 not_for_terminal),
// only clean paths under /api/v1/ and of the sign-in API only GET
// /api/v1/auth/status (else 404). The request is marked for tid, so the
// sign-in accepts only the token of that terminal (auth.WithTerminal).
func CoreSockHandler(next http.Handler, tid string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Host != CoreHost || forwarded(r.Header) {
			writeError(w, http.StatusForbidden, "not_for_terminal")
			return
		}
		if !terminalPath(r) {
			writeError(w, http.StatusNotFound, "not_found")
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.WithTerminal(r.Context(), tid)))
	})
}

func forwarded(h http.Header) bool {
	for k := range h {
		if k == "Forwarded" || strings.HasPrefix(k, "X-Forwarded-") {
			return true
		}
	}
	return false
}

// terminalPath reports whether the shell may reach the path of r: the
// API, but not signing out, confirming, the CLI sign-in or another
// terminal; no web UI, OIDC or module ingress. Of the terminal API only
// GET and DELETE of a confirmation (confirm.go).
func terminalPath(r *http.Request) bool {
	p := r.URL.Path
	if r.URL.RawPath != "" || path.Clean(p) != p || !strings.HasPrefix(p, "/api/v1/") {
		return false
	}
	if p == Path || strings.HasPrefix(p, Path+"/") {
		id, ok := strings.CutPrefix(p, ConfirmPath)
		return ok && validConfirmID(id) && (r.Method == http.MethodGet || r.Method == http.MethodDelete)
	}
	const authAPI = "/api/v1/auth"
	if p == authAPI || strings.HasPrefix(p, authAPI+"/") {
		return r.Method == http.MethodGet && p == authAPI+"/status"
	}
	return true
}
