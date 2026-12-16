// Package counters keeps the unread counters of the top bar that modules
// report for their accounts (sdk/counters.md, contract counter.v1): per
// account, module and key one number. A module pushes the numbers of
// many accounts in one call to POST /api/v1/module/counters
// (Service.ModuleHandler); the core stores those greater than 0 with an
// end time and the bar reads them locally (Service.Counter), so no page
// load ever calls a module.
//
// A report of 0 deletes the row; expired rows read as 0 and the daily
// purge deletes them (Purge). Logs name the module, a reason and counts
// only, never subjects, account IDs or numbers of an account.
package counters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/pace"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/topbar"
)

// Limits of a call (sdk/counters.md).
const (
	// MaxEntries is how many accounts one call may report.
	MaxEntries = 500
	// MaxUnread is the largest number a module may report.
	MaxUnread = 1_000_000
	// TTL is how long a number lasts after its report.
	TTL = 7 * 24 * time.Hour
)

// Clients authenticates modules with the secret of their OIDC client and
// computes their pairwise subjects (oidc.Provider).
type Clients interface {
	// VerifyClient returns oidc.ErrInvalidClient (possibly wrapped) for an
	// unknown client or a wrong secret.
	VerifyClient(ctx context.Context, id, secret string) (oidc.Client, error)
	Subject(clientID, accountID string) string
}

// Rights tells whether an account holds a right and whether it is a
// guest (roles.Service).
type Rights interface {
	access.ModuleViewer
}

// Options configures New.
type Options struct {
	Store   *store.Store
	Rights  Rights
	Clients Clients
	// Modules returns the manifests of the registered modules (OIDC
	// clients) in the order of their registration, read at every request
	// of the bar: the first one that provides a key is its module.
	Modules func(ctx context.Context) ([]*manifest.Manifest, error)
	// ModuleURLs returns the addresses of the module surfaces by module ID
	// (ingress.ModuleURL), read at every call: where the button of the
	// bar leads. A module without an absolute http(s) address gets no
	// button; nil means none.
	ModuleURLs func() map[string]string
	// Now replaces time.Now; tests fix the clock.
	Now    func() time.Time
	Logger *slog.Logger
}

// Service stores, reads and purges the counters. It is safe for
// concurrent use.
type Service struct {
	st      *store.Store
	db      *sql.DB
	rights  Rights
	clients Clients
	modules func(ctx context.Context) ([]*manifest.Manifest, error)
	urls    func() map[string]string
	now     func() time.Time
	log     *slog.Logger
	// floor gives every authenticated module call the same minimum
	// duration, so the time says nothing about the accounts.
	floor *pace.Floor
}

// New builds the service.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Rights == nil || opts.Clients == nil || opts.Modules == nil {
		return nil, errors.New("counters: store, rights, clients and modules are required")
	}
	s := &Service{st: opts.Store, db: opts.Store.DB(), rights: opts.Rights, clients: opts.Clients, modules: opts.Modules,
		urls: opts.ModuleURLs, now: opts.Now, log: opts.Logger}
	if s.urls == nil {
		s.urls = func() map[string]string { return nil }
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	s.floor = pace.New(pace.Module, pace.WithLogger(s.log))
	return s, nil
}

// entry is one account of a report: the account ID ("" for a miss) and
// the number.
type entry struct {
	accountID string
	unread    int
}

// store writes the entries of module for key in one transaction, one
// statement each: an upsert for a number greater than 0, a delete for
// 0. A miss runs the same statement with the account ID "", which no
// account has: it changes nothing, but takes the same path, so a busy
// database does not tell hits and misses apart.
func (s *Service) store(ctx context.Context, module, key string, entries []entry) error {
	now := s.now()
	ts, exp := formatTime(now), formatTime(now.Add(TTL))
	return s.st.Tx(ctx, func(tx *sql.Tx) error {
		for _, e := range entries {
			var err error
			if e.unread > 0 {
				_, err = tx.ExecContext(ctx, `INSERT INTO module_counters (account_id, module_id, counter, unread, updated_at, expires_at)
					SELECT a.id, ?, ?, ?, ?, ? FROM accounts a WHERE a.id = ? AND a.disabled_at IS NULL
					ON CONFLICT (account_id, module_id, counter) DO UPDATE SET
						unread = excluded.unread, updated_at = excluded.updated_at, expires_at = excluded.expires_at`,
					module, key, e.unread, ts, exp, e.accountID)
			} else {
				_, err = tx.ExecContext(ctx, `DELETE FROM module_counters WHERE account_id = ? AND module_id = ? AND counter = ?`,
					e.accountID, module, key)
			}
			if err != nil {
				return fmt.Errorf("counters: store: %w", err)
			}
		}
		return nil
	})
}

// Purge deletes the numbers that ended before now. It returns how many
// rows went.
func Purge(ctx context.Context, st *store.Store, now time.Time) (int, error) {
	res, err := st.DB().ExecContext(ctx, `DELETE FROM module_counters WHERE expires_at <= ?`, formatTime(now))
	if err != nil {
		return 0, fmt.Errorf("counters: purge: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// Purge deletes the expired numbers, with the clock of the service.
func (s *Service) Purge(ctx context.Context) (int, error) { return Purge(ctx, s.st, s.now()) }

// subjects returns the active accounts by the pairwise subject of module
// m, computed anew for every account: the subject is never stored
// (docs/module-anmeldung.md).
func (s *Service) subjects(ctx context.Context, m *manifest.Manifest) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM accounts WHERE disabled_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[s.clients.Subject(m.ID, id)] = id
	}
	return out, rows.Err()
}

// visible reports whether accountID may see module m
// (access.ModuleVisible).
func (s *Service) visible(ctx context.Context, accountID string, m *manifest.Manifest) (bool, error) {
	// No GuestRights on purpose: guests have no desk, calendar or bell
	// (docs/konzept-gastkonten.md, section 5), so a guest sees no module
	// here.
	ok, err := access.ModuleVisible(ctx, s.rights, accountID, access.Module{ID: m.ID, Rights: m.Provides.Rights})
	if err != nil {
		return false, fmt.Errorf("counters: rights: %w", err)
	}
	return ok, nil
}

// provider returns the module of key: the first registered one that may
// write counters, provides key and has an address the ingress serves;
// false if there is none.
func (s *Service) provider(ctx context.Context, key string) (*manifest.Manifest, string, bool, error) {
	mods, err := s.modules(ctx)
	if err != nil {
		return nil, "", false, fmt.Errorf("counters: modules: %w", err)
	}
	urls := s.urls()
	for _, m := range mods {
		if !slices.Contains(m.Permissions, manifest.CountersWrite) || !m.HasCounter(key) {
			continue
		}
		if u := urls[m.ID]; validURL(u) {
			return m, u, true, nil
		}
	}
	return nil, "", false, nil
}

// validURL reports whether raw is an absolute http(s) URL without user
// info, as the bar needs it.
func validURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.Opaque == "" &&
		!strings.ContainsAny(raw, " \t\r\n\\")
}

// Counter returns the chat counter of the top bar: the number the chat
// module reported for the account, leading to the module.
func (s *Service) Counter() topbar.Counter { return counter{s: s, key: topbar.KeyChat} }

type counter struct {
	s   *Service
	key string
}

func (c counter) Key() string { return c.key }

// Count reads the stored number of the account for the module that
// provides the key. Without such a module, without its address or
// without sight of it the account gets no button (topbar.ErrHidden).
func (c counter) Count(ctx context.Context, accountID string) (topbar.Count, error) {
	s := c.s
	m, u, ok, err := s.provider(ctx, c.key)
	if err != nil {
		return topbar.Count{}, err
	}
	if !ok {
		return topbar.Count{}, topbar.ErrHidden
	}
	if ok, err := s.visible(ctx, accountID, m); err != nil {
		return topbar.Count{}, fmt.Errorf("counters: rights: %w", err)
	} else if !ok {
		return topbar.Count{}, topbar.ErrHidden
	}
	var n int
	err = s.db.QueryRowContext(ctx, `SELECT unread FROM module_counters WHERE account_id = ? AND module_id = ? AND counter = ? AND expires_at > ?`,
		accountID, m.ID, c.key, formatTime(s.now())).Scan(&n)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return topbar.Count{}, fmt.Errorf("counters: read: %w", err)
	}
	return topbar.Count{Unread: n, URL: u}, nil
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }
