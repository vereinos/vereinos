// Package moduledir holds what the directories for modules share
// (packages memberdir, roledir, helperdir, structdir and addressdir): the checks
// before a module may read, and the answer with ETag. It writes no log
// line that names a subject, a name, an account or a role ID.
package moduledir

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// Clients authenticates modules with the secret of their OIDC client and
// computes their pairwise subjects (oidc.Provider).
type Clients interface {
	// VerifyClient returns oidc.ErrInvalidClient (possibly wrapped) for an
	// unknown client, a wrong secret or, over the back channel, the client
	// of another module.
	VerifyClient(ctx context.Context, id, secret string) (oidc.Client, error)
	Subject(clientID, accountID string) string
}

// Authorize checks a request to a directory in this order: back channel
// (404, so others do not see the endpoint), method GET or HEAD (405),
// client secret (401, or 500 when the check fails), the permission perm
// (403) and the query (400): without params no query at all, with params
// each of them at most once and nothing else. It returns the client of
// the module, or false when it has written the answer already. name
// ("memberdir", "roledir") starts the log messages.
func Authorize(w http.ResponseWriter, r *http.Request, clients Clients, log *slog.Logger, name, perm string, params ...string) (oidc.Client, bool) {
	return authorize(w, r, clients, log, name, perm, []string{http.MethodGet, http.MethodHead}, params)
}

// AuthorizeGet is Authorize with GET only (405 for HEAD): for an endpoint
// whose answer the core has to fetch from a module and record, where a
// HEAD would cost a call and an audit entry for nothing.
func AuthorizeGet(w http.ResponseWriter, r *http.Request, clients Clients, log *slog.Logger, name, perm string, params ...string) (oidc.Client, bool) {
	return authorize(w, r, clients, log, name, perm, []string{http.MethodGet}, params)
}

func authorize(w http.ResponseWriter, r *http.Request, clients Clients, log *slog.Logger, name, perm string, methods, params []string) (oidc.Client, bool) {
	ctx := r.Context()
	c, ok := Authenticate(w, r, clients, log, name, methods...)
	if !ok {
		return oidc.Client{}, false
	}
	if c.Manifest == nil || !slices.Contains(c.Manifest.Permissions, perm) {
		log.WarnContext(ctx, name+": refused", "module", c.ID, "reason", "no_permission")
		WriteError(w, http.StatusForbidden, "forbidden")
		return oidc.Client{}, false
	}
	// A later parameter such as "since" must not be ignored silently by
	// an older core.
	if !queryAllowed(r.URL, params) {
		log.WarnContext(ctx, name+": refused", "module", c.ID, "reason", "query")
		WriteError(w, http.StatusBadRequest, "invalid_request")
		return oidc.Client{}, false
	}
	return c, true
}

// Authenticate does the first checks of Authorize: back channel (404),
// one of the methods allow (405 with an Allow header) and the client
// secret (401, or 500 when the check fails). It returns the client of the
// module, or false when it has written the answer already. Permissions
// are the caller's to check.
func Authenticate(w http.ResponseWriter, r *http.Request, clients Clients, log *slog.Logger, name string, allow ...string) (oidc.Client, bool) {
	ctx := r.Context()
	mod, ok := oidc.ModuleFrom(ctx)
	if !ok {
		log.WarnContext(ctx, name+": refused", "reason", "not_backchannel")
		WriteError(w, http.StatusNotFound, "not_found")
		return oidc.Client{}, false
	}
	if !slices.Contains(allow, r.Method) {
		log.WarnContext(ctx, name+": refused", "module", mod, "reason", "method")
		w.Header().Set("Allow", strings.Join(allow, ", "))
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return oidc.Client{}, false
	}
	id, secret, ok := oidc.BasicCredentials(r)
	var c oidc.Client
	err := oidc.ErrInvalidClient
	if ok {
		c, err = clients.VerifyClient(ctx, id, secret)
	}
	if err != nil {
		if !errors.Is(err, oidc.ErrInvalidClient) {
			log.ErrorContext(ctx, name+": client check failed", "module", mod, "err", err)
			WriteError(w, http.StatusInternalServerError, "internal")
			return oidc.Client{}, false
		}
		log.WarnContext(ctx, name+": refused", "module", mod, "client", clientForLog(id), "reason", "invalid_client")
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		WriteError(w, http.StatusUnauthorized, "invalid_client")
		return oidc.Client{}, false
	}
	return c, true
}

// queryAllowed reports whether u has no query or, with params, only
// parameters of params, each once.
func queryAllowed(u *url.URL, params []string) bool {
	if len(params) == 0 {
		return u.RawQuery == "" && !u.ForceQuery
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for k, v := range q {
		if !slices.Contains(params, k) || len(v) != 1 {
			return false
		}
	}
	return true
}

// WriteJSON answers with body, a JSON document, and its ETag; a matching
// If-None-Match gets 304, HEAD gets no body. It returns the status.
func WriteJSON(w http.ResponseWriter, r *http.Request, body []byte) int {
	sum := sha256.Sum256(body)
	etag := `"` + base64.RawURLEncoding.EncodeToString(sum[:16]) + `"`
	hdr := w.Header()
	hdr.Set("Cache-Control", "private, no-cache")
	hdr.Set("ETag", etag)
	if noneMatch(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return http.StatusNotModified
	}
	hdr.Set("Content-Type", "application/json")
	hdr.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	return http.StatusOK
}

// WriteError answers {"error": code} with status.
func WriteError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

// noneMatch reports whether the If-None-Match header lists etag or "*"
// (weak comparison, RFC 9110 §13.1.2).
func noneMatch(header, etag string) bool {
	if header == "" {
		return false
	}
	for _, t := range strings.Split(header, ",") {
		t = strings.TrimSpace(t)
		if t == "*" || strings.TrimPrefix(t, "W/") == etag {
			return true
		}
	}
	return false
}

// clientForLog returns the claimed client ID if it could be a module ID,
// so the log never carries what someone typed.
func clientForLog(id string) string {
	if manifest.ValidID(id) {
		return id
	}
	return "invalid"
}
