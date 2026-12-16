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
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/moduledir"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Path is where modules read the directory.
const Path = "/api/v1/module/members"

// Clients authenticates modules with the secret of their OIDC client and
// computes their pairwise subjects (oidc.Provider).
type Clients = moduledir.Clients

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
		moduledir.WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	c, ok := moduledir.Authorize(w, r, h.clients, h.log, "memberdir", manifest.MembersRead)
	if !ok {
		return
	}
	body, n, err := h.list(ctx, c.ID)
	if err != nil {
		h.log.ErrorContext(ctx, "memberdir: list failed", "module", c.ID, "err", err)
		moduledir.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	status := moduledir.WriteJSON(w, r, body)
	h.log.DebugContext(ctx, "memberdir: served", "module", c.ID, "count", n, "status", status)
}

// list returns the directory for module as JSON, sorted by subject, so
// the order tells neither creation time nor name, and the number of
// entries. Guests are never in it (docs/konzept-gastkonten.md).
func (h *handler) list(ctx context.Context, module string) ([]byte, int, error) {
	rows, err := h.db.QueryContext(ctx, `SELECT id, display_name FROM accounts WHERE disabled_at IS NULL AND kind = 'regular'`)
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
