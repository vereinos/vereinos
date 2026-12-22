// Package ingress makes the user interfaces of modules reachable under a
// subdomain of the core, <label>.<host of public_url> with label =
// <id>-<random part>, new for every installation (issue #15,
// docs/ingress.md). The module gets its own origin on the same site as
// the core: sign-in with prompt=none works, while the host-only session
// cookie and the API of the core stay out of its reach. The proxy keeps
// core cookies and forged headers away from the module, keeps module
// cookies off the parent domain and keeps a hanging module from slowing
// the core (timeouts, circuit breaker).
package ingress

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/capability"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/store"
)

// Audit actions and target type of the ingress entries.
const (
	ActionSet    = "ingress.set"
	ActionRemove = "ingress.remove"
	TargetModule = "module"
)

var (
	// ErrUnknownClient means the module is not registered as OIDC client.
	ErrUnknownClient = errors.New("ingress: the module is not registered as OIDC client")
	// ErrNoIngress means the manifest of the module declares no surface.
	ErrNoIngress = errors.New("ingress: the manifest of the module has no ingress")
	// ErrInvalidUpstream wraps every problem with an upstream address.
	ErrInvalidUpstream = errors.New("ingress: invalid upstream")
	// ErrNotSet means the module has no ingress entry.
	ErrNotSet = errors.New("ingress: no entry for the module")
	// ErrNotDNSLabel means the module ID cannot be the leftmost label of a
	// host name.
	ErrNotDNSLabel = errors.New("ingress: the module ID is not a DNS label")
)

// maxSocketPath is the longest unix socket path that fits sun_path on
// Linux and macOS.
const maxSocketPath = 103

// Upstream is where the core reaches a module.
type Upstream struct {
	// URL is the base URL of requests; for a unix socket http://localhost.
	URL *url.URL
	// Socket is the path of a unix socket, or empty for TCP.
	Socket string
}

// ParseUpstream accepts http://<host>:<port> without path, query, fragment
// or user info, and unix:<absolute path>.
func ParseUpstream(raw string) (Upstream, error) {
	fail := func(problem string) (Upstream, error) {
		return Upstream{}, fmt.Errorf("%w %q: %s", ErrInvalidUpstream, raw, problem)
	}
	if len(raw) > 512 {
		return fail("too long")
	}
	if p, ok := strings.CutPrefix(raw, "unix:"); ok {
		if !path.IsAbs(p) || path.Clean(p) != p || len(p) > maxSocketPath || strings.ContainsAny(p, "\x00") {
			return fail(fmt.Sprintf("unix: needs an absolute, clean socket path of at most %d bytes", maxSocketPath))
		}
		return Upstream{URL: &url.URL{Scheme: "http", Host: "localhost"}, Socket: p}, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Opaque != "" || u.Host == "" {
		return fail("expected http://<host>:<port> or unix:<absolute path>")
	}
	if u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") {
		return fail("must be only http://<host>:<port>, without path, query, fragment or user info")
	}
	if u.Hostname() == "" {
		return fail("has no host")
	}
	if n, err := strconv.ParseUint(u.Port(), 10, 16); err != nil || n == 0 {
		return fail("needs a port 1–65535")
	}
	return Upstream{URL: &url.URL{Scheme: "http", Host: u.Host}}, nil
}

// Route is a stored ingress entry.
type Route struct {
	ModuleID string
	// Label is the address of the module (see EnsureAddress), empty if it
	// has none yet.
	Label     string
	Upstream  string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Module is what the proxy needs to know about one module.
type Module struct {
	ID string
	// Label is the leftmost label of the module host, <id>-<random part>.
	Label    string
	Upstream string
	// Path is ingress.path of the manifest: where GET / on the module host
	// leads.
	Path string
	// Name, Rights and GuestRights are name, provides.rights and
	// provides.guest_rights of the stored manifest, the one the
	// administration agreed to, for the app grid of the top bar (package
	// topbar).
	Name        map[string]string
	Rights      []string
	GuestRights []string
	// Group is provides.group of the stored manifest, for the menu groups
	// of the top bar, or nil.
	Group *manifest.GroupProvides
	// SelfService is provides.self_service of the stored manifest, for
	// "For me" in the top bar, or nil.
	SelfService *manifest.SelfService
	// BrowserOrigins is browser_origins of the stored manifest: what the
	// ceiling CSP allows for images and requests besides the module and
	// the core (ceilingCSP).
	BrowserOrigins []string
	// Offline and Wasm are the effective capabilities of the module:
	// requested by its stored manifest and allowed by the administration
	// (docs/modul-faehigkeiten.md). Offline lets it run a service worker,
	// Wasm adds 'wasm-unsafe-eval' to its ceiling.
	Offline, Wasm bool
}

// Set stores the upstream of a registered module whose manifest declares
// ingress, or replaces it, makes the address of the module if it has none
// (entries from before migration 0016) and writes ingress.set to the audit
// log with the label as detail host. The upstream is not in the details.
// It returns the label.
func Set(ctx context.Context, st *store.Store, log *audit.Log, by audit.Actor, id, upstream string, now time.Time) (string, error) {
	return set(ctx, st, log, by, id, upstream, now, randomSuffix)
}

func set(ctx context.Context, st *store.Store, log *audit.Log, by audit.Actor, id, upstream string, now time.Time, suffix func() (string, error)) (string, error) {
	var label string
	err := st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		label, err = setTx(ctx, tx, log, by, id, upstream, now, suffix)
		return err
	})
	if errors.Is(err, ErrNotDNSLabel) || errors.Is(err, ErrInvalidUpstream) || errors.Is(err, ErrUnknownClient) ||
		errors.Is(err, ErrNoIngress) || errors.Is(err, ErrAddressCollision) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("ingress: set: %w", err)
	}
	return label, nil
}

// SetTx is Set in the transaction tx, which may have stored the OIDC
// client of the module just before.
func SetTx(ctx context.Context, tx *sql.Tx, log *audit.Log, by audit.Actor, id, upstream string, now time.Time) (string, error) {
	return setTx(ctx, tx, log, by, id, upstream, now, randomSuffix)
}

func setTx(ctx context.Context, tx *sql.Tx, log *audit.Log, by audit.Actor, id, upstream string, now time.Time, suffix func() (string, error)) (string, error) {
	if !ValidLabel(id) {
		return "", ErrNotDNSLabel
	}
	if _, err := ParseUpstream(upstream); err != nil {
		return "", err
	}
	ts := now.UTC().Format(time.RFC3339)
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT manifest FROM oidc_clients WHERE id = ?`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrUnknownClient
	}
	if err != nil {
		return "", err
	}
	m, _, err := manifest.ParseInstalled([]byte(raw))
	if err != nil || m.ID != id {
		return "", fmt.Errorf("%w (the stored manifest is invalid; run `vos-core oidc-client set` again)", ErrNoIngress)
	}
	if m.Ingress == nil {
		return "", ErrNoIngress
	}
	label, err := ensureAddressTx(ctx, tx, id, suffix, now)
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO module_ingress (module_id, upstream, created_at, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (module_id) DO UPDATE SET upstream = excluded.upstream, updated_at = excluded.updated_at`,
		id, upstream, ts, ts); err != nil {
		return "", err
	}
	_, err = log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionSet, Target: audit.Target{Type: TargetModule, ID: id},
		Details: map[string]string{"host": label}})
	return label, err
}

// Remove deletes the entry of a module and writes ingress.remove to the
// audit log.
func Remove(ctx context.Context, st *store.Store, log *audit.Log, by audit.Actor, id string) error {
	err := st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM module_ingress WHERE module_id = ?`, id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNotSet
		}
		_, err = log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionRemove, Target: audit.Target{Type: TargetModule, ID: id}})
		return err
	})
	if errors.Is(err, ErrNotSet) {
		return err
	}
	if err != nil {
		return fmt.Errorf("ingress: remove: %w", err)
	}
	return nil
}

// List returns all entries, ordered by module ID.
func List(ctx context.Context, st *store.Store) ([]Route, error) {
	return list(ctx, st.DB())
}

// ListTx is List inside tx, for a decision that must hold with the rest
// of the transaction (package erasure).
func ListTx(ctx context.Context, tx *sql.Tx) ([]Route, error) {
	return list(ctx, tx)
}

func list(ctx context.Context, q interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}) ([]Route, error) {
	rows, err := q.QueryContext(ctx, `SELECT i.module_id, coalesce(a.label, ''), i.upstream, i.created_at, i.updated_at
		FROM module_ingress i LEFT JOIN module_addresses a ON a.module_id = i.module_id ORDER BY i.module_id`)
	if err != nil {
		return nil, fmt.Errorf("ingress: list: %w", err)
	}
	defer rows.Close()
	var out []Route
	for rows.Next() {
		var r Route
		var created, updated string
		if err := rows.Scan(&r.ModuleID, &r.Label, &r.Upstream, &created, &updated); err != nil {
			return nil, fmt.Errorf("ingress: list: %w", err)
		}
		if r.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
			return nil, fmt.Errorf("ingress: list: %s: created_at: %w", r.ModuleID, err)
		}
		if r.UpdatedAt, err = time.Parse(time.RFC3339, updated); err != nil {
			return nil, fmt.Errorf("ingress: list: %s: updated_at: %w", r.ModuleID, err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ingress: list: %w", err)
	}
	return out, nil
}

// Load returns the modules the proxy serves: entries whose client has a
// valid manifest with ingress, whose module has an address and whose
// upstream is valid. Others are left out with a warning, so one bad entry
// does not stop the core.
func Load(ctx context.Context, st *store.Store, logger *slog.Logger) ([]Module, error) {
	return LoadAt(ctx, st, logger, time.Now())
}

// LoadAt is Load with the time that decides whether the grace period of
// the takeover runs (package capability).
func LoadAt(ctx context.Context, st *store.Store, logger *slog.Logger, now time.Time) ([]Module, error) {
	grants, err := capability.Grants(ctx, st.DB())
	if err != nil {
		return nil, fmt.Errorf("ingress: load: %w", err)
	}
	grace, err := capability.ReadGrace(ctx, st.DB())
	if err != nil {
		return nil, fmt.Errorf("ingress: load: %w", err)
	}
	rows, err := st.DB().QueryContext(ctx, `SELECT i.module_id, coalesce(a.label, ''), i.upstream, c.manifest
		FROM module_ingress i JOIN oidc_clients c ON c.id = i.module_id
		LEFT JOIN module_addresses a ON a.module_id = i.module_id ORDER BY i.module_id`)
	if err != nil {
		return nil, fmt.Errorf("ingress: load: %w", err)
	}
	defer rows.Close()
	var out []Module
	for rows.Next() {
		var id, label, upstream, raw string
		if err := rows.Scan(&id, &label, &upstream, &raw); err != nil {
			return nil, fmt.Errorf("ingress: load: %w", err)
		}
		m, _, err := manifest.ParseInstalled([]byte(raw))
		if err != nil || m.ID != id || m.Ingress == nil {
			logger.WarnContext(ctx, "ingress: the manifest of a module is invalid or has no ingress; its surface is not served. Run `vos-core oidc-client set` again or `vos-core ingress remove`.", "module", id)
			continue
		}
		if !ValidLabel(id) {
			logger.WarnContext(ctx, "ingress: a module ID is not a DNS label; its surface is not served. Run `vos-core ingress remove`.", "module", id)
			continue
		}
		if !ValidAddress(id, label) {
			logger.WarnContext(ctx, "ingress: a module has no address yet; its surface is not served. Run `vos-core ingress set` again.", "module", id)
			continue
		}
		if _, err := ParseUpstream(upstream); err != nil {
			logger.WarnContext(ctx, "ingress: the stored upstream of a module is invalid; its surface is not served. Run `vos-core ingress set` again.", "module", id)
			continue
		}
		out = append(out, Module{ID: id, Label: label, Upstream: upstream, Path: m.Ingress.Path, Name: m.Name, Rights: m.Provides.Rights, GuestRights: m.Provides.GuestRights, Group: m.Provides.Group, SelfService: m.Provides.SelfService,
			BrowserOrigins: m.BrowserOrigins})
		eff := capability.Effective(m, grants[id], grace, now)
		out[len(out)-1].Offline = capability.Has(eff, manifest.CapabilityOffline)
		out[len(out)-1].Wasm = capability.Has(eff, manifest.CapabilityWasm)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ingress: load: %w", err)
	}
	return out, nil
}
