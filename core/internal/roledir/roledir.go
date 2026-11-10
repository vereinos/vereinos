// Package roledir serves the role directory for modules
// (GET /api/v1/module/roles, sdk/kern-erreichen.md#rollenverzeichnis,
// docs/datenschutz/rollenverzeichnis.md): every role the club created,
// with ID, name and the pairwise subjects of its active holders. Built-in
// roles (admin) are left out: who administers the installation stays
// hidden from modules.
//
// Like package memberdir the handler belongs on the back channel only and
// answers 404 to a request that did not come in over a module's socket.
// It stores nothing and writes no audit entry; the grant is the stored
// manifest of the OIDC client, recorded with its permissions in
// oidc.client_set. Logs name the module, a reason, the counts and the
// status, never a subject, a name, an account or a role ID.
package roledir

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
const Path = "/api/v1/module/roles"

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
		return nil, errors.New("roledir: store and clients are required")
	}
	h := &handler{db: opts.Store.DB(), clients: opts.Clients, log: opts.Logger}
	if h.log == nil {
		h.log = slog.Default()
	}
	return h, nil
}

// role is one role in the directory; adding a field is a decision about
// personal data (docs/datenschutz/rollenverzeichnis.md).
type role struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Members []string `json:"members"`
}

type directory struct {
	Roles []role `json:"roles"`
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
		h.log.WarnContext(ctx, "roledir: refused", "reason", "not_backchannel")
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.log.WarnContext(ctx, "roledir: refused", "module", mod, "reason", "method")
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
			h.log.ErrorContext(ctx, "roledir: client check failed", "module", mod, "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
			return
		}
		h.log.WarnContext(ctx, "roledir: refused", "module", mod, "client", clientForLog(id), "reason", "invalid_client")
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	if c.Manifest == nil || !slices.Contains(c.Manifest.Permissions, manifest.RolesRead) {
		h.log.WarnContext(ctx, "roledir: refused", "module", c.ID, "reason", "no_permission")
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	// A later parameter such as "since" must not be ignored silently by
	// an older core.
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		h.log.WarnContext(ctx, "roledir: refused", "module", c.ID, "reason", "query")
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	body, roles, holders, err := h.list(ctx, c.ID)
	if err != nil {
		h.log.ErrorContext(ctx, "roledir: list failed", "module", c.ID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + base64.RawURLEncoding.EncodeToString(sum[:16]) + `"`
	hdr := w.Header()
	hdr.Set("Cache-Control", "private, no-cache")
	hdr.Set("ETag", etag)
	if noneMatch(r.Header.Get("If-None-Match"), etag) {
		h.log.DebugContext(ctx, "roledir: served", "module", c.ID, "roles", roles, "holders", holders, "status", http.StatusNotModified)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	hdr.Set("Content-Type", "application/json")
	hdr.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	h.log.DebugContext(ctx, "roledir: served", "module", c.ID, "roles", roles, "holders", holders, "status", http.StatusOK)
}

// list returns the directory for module as JSON, roles sorted by ID and
// members by subject, so the order tells nothing about when a role was
// given, and the numbers of roles and of assignments listed.
func (h *handler) list(ctx context.Context, module string) (body []byte, roles, holders int, err error) {
	// LEFT JOIN: a role without active holders is listed with no members.
	rows, err := h.db.QueryContext(ctx, `SELECT r.id, r.name, a.id
		FROM roles r
		LEFT JOIN role_assignments ra ON ra.role_id = r.id
		LEFT JOIN accounts a ON a.id = ra.principal_id AND a.disabled_at IS NULL
		WHERE r.builtin = 0
		ORDER BY r.id`)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("roledir: query: %w", err)
	}
	defer rows.Close()
	d := directory{Roles: []role{}}
	for rows.Next() {
		var id, name string
		var account sql.NullString
		if err := rows.Scan(&id, &name, &account); err != nil {
			return nil, 0, 0, fmt.Errorf("roledir: scan: %w", err)
		}
		if n := len(d.Roles); n == 0 || d.Roles[n-1].ID != id {
			d.Roles = append(d.Roles, role{ID: id, Name: name, Members: []string{}})
		}
		if account.Valid {
			cur := &d.Roles[len(d.Roles)-1]
			cur.Members = append(cur.Members, h.clients.Subject(module, account.String))
			holders++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, 0, fmt.Errorf("roledir: rows: %w", err)
	}
	for _, r := range d.Roles {
		slices.Sort(r.Members)
	}
	data, err := json.Marshal(d)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("roledir: encode: %w", err)
	}
	return append(data, '\n'), len(d.Roles), holders, nil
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
