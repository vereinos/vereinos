// Package memberdir serves the member directory for modules
// (GET /api/v1/module/members, sdk/kern-erreichen.md#mitgliederverzeichnis,
// docs/datenschutz/mitgliederverzeichnis.md): the pairwise subject and the
// display name of every active account, the same a module gets at
// sign-in, and nothing else.
//
// The handler belongs on the back channel only (package backchannel): it
// answers 404 to a request that did not come in over a module's socket.
// It stores nothing and writes no audit entry; the grant is the stored
// manifest of the OIDC client, recorded with its permissions in
// oidc.client_set. Logs name the module, a
// reason, the count and the status, never a subject, a name or an
// account ID.
package memberdir

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/store"
)

// Path is where modules read the directory.
const Path = "/api/v1/module/members"

// Clients authenticates modules with the secret of their OIDC client and
// computes their pairwise subjects (oidc.Provider).
type Clients interface {
	// VerifyClient returns oidc.ErrInvalidClient (possibly wrapped) for an
	// unknown client, a wrong secret or, over the back channel, the client
	// of another module.
	VerifyClient(ctx context.Context, id, secret string) (oidc.Client, error)
	Subject(clientID, accountID string) string
}

// Options configures New.
type Options struct {
	Store   *store.Store
	Clients Clients
	Logger  *slog.Logger
}

type handler struct {
	db      *sql.DB
	clients Clients
	log     *slog.Logger
}

// New returns the handler of Path.
func New(opts Options) (http.Handler, error) {
	if opts.Store == nil || opts.Clients == nil {
		return nil, errors.New("memberdir: store and clients are required")
	}
	h := &handler{db: opts.Store.DB(), clients: opts.Clients, log: opts.Logger}
	if h.log == nil {
		h.log = slog.Default()
	}
	return h, nil
}

// entry is one account in the directory; adding a field is a decision
// about personal data (docs/datenschutz/mitgliederverzeichnis.md).
type entry struct {
	Sub  string `json:"sub"`
	Name string `json:"name"`
}

type directory struct {
	Members []entry `json:"members"`
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path != Path {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	mod, ok := oidc.ModuleFrom(ctx)
	if !ok {
		h.log.WarnContext(ctx, "memberdir: refused", "reason", "not_backchannel")
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.log.WarnContext(ctx, "memberdir: refused", "module", mod, "reason", "method")
		w.Header().Set("Allow", "GET, HEAD")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	id, secret, ok := oidc.BasicCredentials(r)
	var c oidc.Client
	err := oidc.ErrInvalidClient
	if ok {
		c, err = h.clients.VerifyClient(ctx, id, secret)
	}
	if err != nil {
		if !errors.Is(err, oidc.ErrInvalidClient) {
			h.log.ErrorContext(ctx, "memberdir: client check failed", "module", mod, "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
			return
		}
		h.log.WarnContext(ctx, "memberdir: refused", "module", mod, "client", clientForLog(id), "reason", "invalid_client")
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	if c.Manifest == nil || !slices.Contains(c.Manifest.Permissions, manifest.MembersRead) {
		h.log.WarnContext(ctx, "memberdir: refused", "module", c.ID, "reason", "no_permission")
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	// A later parameter such as "since" must not be ignored silently by
	// an older core.
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		h.log.WarnContext(ctx, "memberdir: refused", "module", c.ID, "reason", "query")
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	body, n, err := h.list(ctx, c.ID)
	if err != nil {
		h.log.ErrorContext(ctx, "memberdir: list failed", "module", c.ID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + base64.RawURLEncoding.EncodeToString(sum[:16]) + `"`
	hdr := w.Header()
	hdr.Set("Cache-Control", "private, no-cache")
	hdr.Set("ETag", etag)
	if noneMatch(r.Header.Get("If-None-Match"), etag) {
		h.log.DebugContext(ctx, "memberdir: served", "module", c.ID, "count", n, "status", http.StatusNotModified)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	hdr.Set("Content-Type", "application/json")
	hdr.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	h.log.DebugContext(ctx, "memberdir: served", "module", c.ID, "count", n, "status", http.StatusOK)
}

// list returns the directory for module as JSON, sorted by subject, so
// the order tells neither creation time nor name, and the number of
// entries.
func (h *handler) list(ctx context.Context, module string) ([]byte, int, error) {
	rows, err := h.db.QueryContext(ctx, `SELECT id, display_name FROM accounts WHERE disabled_at IS NULL`)
	if err != nil {
		return nil, 0, fmt.Errorf("memberdir: query: %w", err)
	}
	defer rows.Close()
	d := directory{Members: []entry{}}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, 0, fmt.Errorf("memberdir: scan: %w", err)
		}
		d.Members = append(d.Members, entry{Sub: h.clients.Subject(module, id), Name: name})
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("memberdir: rows: %w", err)
	}
	slices.SortFunc(d.Members, func(a, b entry) int { return strings.Compare(a.Sub, b.Sub) })
	data, err := json.Marshal(d)
	if err != nil {
		return nil, 0, fmt.Errorf("memberdir: encode: %w", err)
	}
	return append(data, '\n'), len(d.Members), nil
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

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}
