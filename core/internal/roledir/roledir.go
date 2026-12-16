// Package roledir serves the role directory for modules
// (GET /api/v1/module/roles, sdk/kern-erreichen.md#rollenverzeichnis,
// docs/datenschutz/rollenverzeichnis.md): every role the club created,
// with ID, name and the pairwise subjects of its active holders, directly
// and through the groups of their members (part 3 of the club structure;
// modules learn neither the groups nor where a role comes from). Built-in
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
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/moduledir"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Path is where modules read the directory.
const Path = "/api/v1/module/roles"

// Clients authenticates modules with the secret of their OIDC client and
// computes their pairwise subjects (oidc.Provider).
type Clients = moduledir.Clients

// GroupHolders tells who holds a role through a group today
// (roles.Service): per role the account ids.
type GroupHolders interface {
	GroupHolders(ctx context.Context) (map[string][]string, error)
}

// Options configures New. Without Groups only direct holders are listed.
type Options struct {
	Store   *store.Store
	Clients Clients
	Groups  GroupHolders
	Logger  *slog.Logger
}

type handler struct {
	db      *sql.DB
	clients Clients
	groups  GroupHolders
	log     *slog.Logger
}

// New returns the handler of Path.
func New(opts Options) (http.Handler, error) {
	if opts.Store == nil || opts.Clients == nil {
		return nil, errors.New("roledir: store and clients are required")
	}
	h := &handler{db: opts.Store.DB(), clients: opts.Clients, groups: opts.Groups, log: opts.Logger}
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
		moduledir.WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	c, ok := moduledir.Authorize(w, r, h.clients, h.log, "roledir", manifest.RolesRead)
	if !ok {
		return
	}
	body, roles, holders, err := h.list(ctx, c.ID)
	if err != nil {
		h.log.ErrorContext(ctx, "roledir: list failed", "module", c.ID, "err", err)
		moduledir.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	status := moduledir.WriteJSON(w, r, body)
	h.log.DebugContext(ctx, "roledir: served", "module", c.ID, "roles", roles, "holders", holders, "status", status)
}

// list returns the directory for module as JSON, roles sorted by ID and
// members by subject, so the order tells nothing about when a role was
// given, and the numbers of roles and of assignments listed.
func (h *handler) list(ctx context.Context, module string) (body []byte, roles, holders int, err error) {
	// LEFT JOIN: a role without active holders is listed with no members.
	// A guest holds no role (migration 0042); the condition on kind keeps
	// it out all the same.
	rows, err := h.db.QueryContext(ctx, `SELECT r.id, r.name, a.id
		FROM roles r
		LEFT JOIN role_assignments ra ON ra.role_id = r.id
		LEFT JOIN accounts a ON a.id = ra.principal_id AND a.disabled_at IS NULL AND a.kind = 'regular'
		WHERE r.builtin = 0
		ORDER BY r.id`)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("roledir: query: %w", err)
	}
	defer rows.Close()
	d := directory{Roles: []role{}}
	accounts := map[string]map[string]bool{}
	for rows.Next() {
		var id, name string
		var account sql.NullString
		if err := rows.Scan(&id, &name, &account); err != nil {
			return nil, 0, 0, fmt.Errorf("roledir: scan: %w", err)
		}
		if n := len(d.Roles); n == 0 || d.Roles[n-1].ID != id {
			d.Roles = append(d.Roles, role{ID: id, Name: name, Members: []string{}})
			accounts[id] = map[string]bool{}
		}
		if account.Valid {
			accounts[id][account.String] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, 0, fmt.Errorf("roledir: rows: %w", err)
	}
	if h.groups != nil {
		viaGroups, err := h.groups.GroupHolders(ctx)
		if err != nil {
			return nil, 0, 0, fmt.Errorf("roledir: group holders: %w", err)
		}
		for id, ids := range viaGroups {
			// Built-in roles are not listed; admin never comes through a group.
			if accounts[id] == nil {
				continue
			}
			for _, a := range ids {
				accounts[id][a] = true
			}
		}
	}
	for i := range d.Roles {
		for a := range accounts[d.Roles[i].ID] {
			d.Roles[i].Members = append(d.Roles[i].Members, h.clients.Subject(module, a))
			holders++
		}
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
