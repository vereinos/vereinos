// Package helperdir serves the helper directory for modules
// (GET /api/v1/module/helpers, sdk/kern-erreichen.md#helferverzeichnis,
// docs/datenschutz/gaeste.md): the pairs "host – helper" from the lists
// "Meine Helfer" of the members, with pairwise subjects, the display name
// of the helper and whether the helper is a guest, and nothing else.
//
// A module sees only the pairs of hosts who hold a right of the module
// club-wide that is no guest right, so a module does not learn the
// relations of the whole club. Guests are in it only when the stored
// manifest of the module, the one the administration agreed to, has
// guest rights (docs/konzept-gastkonten.md, E3 and E10).
//
// Like package memberdir the handler belongs on the back channel only and
// answers 404 to a request that did not come in over a module's socket.
// It stores nothing and writes no audit entry; the grant is the stored
// manifest of the OIDC client, recorded with its permissions in
// oidc.client_set. Logs name the module, a reason, the count and the
// status, never a subject, a name or an account ID.
package helperdir

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
	"codeberg.org/oerm/vereinos/core/internal/moduledir"
	"codeberg.org/oerm/vereinos/core/internal/store"
)

// Path is where modules read the directory.
const Path = "/api/v1/module/helpers"

// Clients authenticates modules with the secret of their OIDC client and
// computes their pairwise subjects (oidc.Provider).
type Clients = moduledir.Clients

// Rights tells whether an account holds a right club-wide
// (roles.Service).
type Rights interface {
	HasRight(ctx context.Context, principalID string, right access.Right) (bool, error)
}

// Options configures New.
type Options struct {
	Store   *store.Store
	Clients Clients
	Rights  Rights
	Logger  *slog.Logger
}

type handler struct {
	db      *sql.DB
	clients Clients
	rights  Rights
	log     *slog.Logger
}

// New returns the handler of Path.
func New(opts Options) (http.Handler, error) {
	if opts.Store == nil || opts.Clients == nil || opts.Rights == nil {
		return nil, errors.New("helperdir: store, clients and rights are required")
	}
	h := &handler{db: opts.Store.DB(), clients: opts.Clients, rights: opts.Rights, log: opts.Logger}
	if h.log == nil {
		h.log = slog.Default()
	}
	return h, nil
}

// entry is one pair in the directory; adding a field is a decision about
// personal data (docs/datenschutz/gaeste.md).
type entry struct {
	Host  string `json:"host"`
	Sub   string `json:"sub"`
	Name  string `json:"name"`
	Guest bool   `json:"guest"`
}

type directory struct {
	Helpers []entry `json:"helpers"`
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path != Path {
		moduledir.WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	c, ok := moduledir.Authorize(w, r, h.clients, h.log, "helperdir", manifest.HelpersRead)
	if !ok {
		return
	}
	body, n, err := h.list(ctx, c.ID, c.Manifest)
	if err != nil {
		h.log.ErrorContext(ctx, "helperdir: list failed", "module", c.ID, "err", err)
		moduledir.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	status := moduledir.WriteJSON(w, r, body)
	h.log.DebugContext(ctx, "helperdir: served", "module", c.ID, "count", n, "status", status)
}

// pair is a relation as read from the database.
type pair struct {
	host, helper, name string
	guest              bool
}

// list returns the directory for module, whose stored manifest is m, as
// JSON, sorted by host and helper subject, and the number of entries.
func (h *handler) list(ctx context.Context, module string, m *manifest.Manifest) ([]byte, int, error) {
	var hostRights []access.Right
	for _, r := range m.Provides.Rights {
		if !m.IsGuestRight(r) {
			hostRights = append(hostRights, access.Right(r))
		}
	}
	d := directory{Helpers: []entry{}}
	if len(hostRights) > 0 {
		pairs, err := h.pairs(ctx, len(m.Provides.GuestRights) > 0)
		if err != nil {
			return nil, 0, err
		}
		hosts := map[string]bool{}
		for _, p := range pairs {
			ok, known := hosts[p.host]
			if !known {
				if ok, err = h.hostsIn(ctx, p.host, hostRights); err != nil {
					return nil, 0, err
				}
				hosts[p.host] = ok
			}
			if ok {
				d.Helpers = append(d.Helpers, entry{
					Host: h.clients.Subject(module, p.host), Sub: h.clients.Subject(module, p.helper), Name: p.name, Guest: p.guest,
				})
			}
		}
	}
	slices.SortFunc(d.Helpers, func(a, b entry) int { return cmp.Or(cmp.Compare(a.Host, b.Host), cmp.Compare(a.Sub, b.Sub)) })
	data, err := json.Marshal(d)
	if err != nil {
		return nil, 0, fmt.Errorf("helperdir: encode: %w", err)
	}
	return append(data, '\n'), len(d.Helpers), nil
}

// pairs reads every relation whose host account and helper account are
// active, the host account being that of the member; guests only with
// guests. All rows are read before the rights are checked, which query
// the database again.
func (h *handler) pairs(ctx context.Context, guests bool) ([]pair, error) {
	q := `SELECT ha.id, a.id, a.display_name, a.kind = 'guest'
		FROM helper_relations r
		JOIN accounts ha ON ha.member_id = r.host_member_id AND ha.kind = 'regular' AND ha.disabled_at IS NULL
		JOIN accounts a ON a.id = r.helper_account_id AND a.disabled_at IS NULL`
	if !guests {
		q += ` WHERE a.kind = 'regular'`
	}
	rows, err := h.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("helperdir: query: %w", err)
	}
	defer rows.Close()
	var out []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.host, &p.helper, &p.name, &p.guest); err != nil {
			return nil, fmt.Errorf("helperdir: scan: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("helperdir: rows: %w", err)
	}
	return out, nil
}

// hostsIn reports whether account holds one of rights club-wide. An
// error fails the whole answer, never lets a pair through.
func (h *handler) hostsIn(ctx context.Context, account string, rights []access.Right) (bool, error) {
	for _, r := range rights {
		ok, err := h.rights.HasRight(ctx, account, r)
		if err != nil {
			return false, fmt.Errorf("helperdir: right of host: %w", err)
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}
