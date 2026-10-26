// Package tiles keeps what modules want their desk tile to show for one
// account (sdk/tiles.md, docs/schreibtisch.md#kacheln): a number, a short
// list or the next appointment. Modules push the data with an end time
// through POST /api/v1/module/tiles (Service.ModuleHandler); the core
// stores it and the desk reads it locally through the source core.tiles
// (Service.Source), so opening the desk never calls a module.
//
// There is one tile per account and module; a new call replaces it.
// Expired rows are no longer read; the daily purge deletes them (Purge).
// Logs name the module, a reason and counts only, never subjects, account
// IDs, titles or links.
package tiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/desk"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/pace"
	"codeberg.org/oerm/vereinos/core/internal/store"
)

// SourceKey is the key of the desk source.
const SourceKey = "core.tiles"

// Limits of a call (sdk/tiles.md).
const (
	// DefaultTTL, MinTTL and MaxTTL bound "ttl", in seconds.
	DefaultTTL = 86400
	MinTTL     = 300
	MaxTTL     = 7 * 86400
	// MaxCount is the largest number of a count tile.
	MaxCount = 1_000_000
	// MaxContent is the size limit of the stored data (JSON) of one tile.
	MaxContent = 8 << 10
)

// Type is the kind of tile data; the values are manifest.TileTypes.
type Type = desk.TileKind

// Clients authenticates modules with the secret of their OIDC client and
// computes their pairwise subjects (oidc.Provider).
type Clients interface {
	// VerifyClient returns oidc.ErrInvalidClient (possibly wrapped) for an
	// unknown client or a wrong secret.
	VerifyClient(ctx context.Context, id, secret string) (oidc.Client, error)
	Subject(clientID, accountID string) string
}

// Rights tells whether an account holds a right (roles.Service).
type Rights interface {
	HasRight(ctx context.Context, principalID string, right access.Right) (bool, error)
}

// Options configures New.
type Options struct {
	Store   *store.Store
	Rights  Rights
	Clients Clients
	// Modules returns the manifests of the registered modules (OIDC
	// clients) in the order of their registration, read at every desk
	// request: a module removed since no longer shows its data.
	Modules func(ctx context.Context) ([]*manifest.Manifest, error)
	// ModuleURLs returns the addresses of the module surfaces by module ID
	// (ingress.ModuleURL), read at every call: where a tile without its
	// own link leads, and the only host a module may link to besides the
	// core. A value that is no absolute http(s) URL is left out; nil means
	// none.
	ModuleURLs func() map[string]string
	// Now replaces time.Now; tests fix the clock.
	Now    func() time.Time
	Logger *slog.Logger
}

// Service stores, reads and purges tile data. It is safe for concurrent use.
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
	// duration, so the time says nothing about the recipient.
	floor *pace.Floor
}

// New builds the service.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Rights == nil || opts.Clients == nil || opts.Modules == nil {
		return nil, errors.New("tiles: store, rights, clients and modules are required")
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

// content is what module_tiles.content holds.
type content struct {
	Title map[string]string `json:"title"`
	Count *int              `json:"count,omitempty"`
	Rows  []row             `json:"rows,omitempty"`
	// At is RFC 3339 in UTC.
	At  string `json:"at,omitempty"`
	URL string `json:"url,omitempty"`
}

type row struct {
	Title map[string]string `json:"title"`
	URL   string            `json:"url,omitempty"`
}

// put stores c as the tile of module on the desk of accountID until
// expires, if the account is still active.
func (s *Service) put(ctx context.Context, accountID, module string, typ Type, data []byte, expires time.Time) error {
	now := s.now()
	_, err := s.db.ExecContext(ctx, `INSERT INTO module_tiles (account_id, module_id, type, content, updated_at, expires_at)
		SELECT a.id, ?, ?, ?, ?, ? FROM accounts a WHERE a.id = ? AND a.disabled_at IS NULL
		ON CONFLICT (account_id, module_id) DO UPDATE SET
			type = excluded.type, content = excluded.content, updated_at = excluded.updated_at, expires_at = excluded.expires_at`,
		module, string(typ), string(data), formatTime(now), formatTime(expires), accountID)
	if err != nil {
		return fmt.Errorf("tiles: store: %w", err)
	}
	return nil
}

// remove deletes the tile of module on the desk of accountID.
func (s *Service) remove(ctx context.Context, accountID, module string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM module_tiles WHERE account_id = ? AND module_id = ?`, accountID, module); err != nil {
		return fmt.Errorf("tiles: remove: %w", err)
	}
	return nil
}

// Purge deletes the tile data that ended before now. It returns how many
// rows went.
func Purge(ctx context.Context, st *store.Store, now time.Time) (int, error) {
	res, err := st.DB().ExecContext(ctx, `DELETE FROM module_tiles WHERE expires_at <= ?`, formatTime(now))
	if err != nil {
		return 0, fmt.Errorf("tiles: purge: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// Purge deletes the expired tile data, with the clock of the service.
func (s *Service) Purge(ctx context.Context) (int, error) { return Purge(ctx, s.st, s.now()) }

// visible reports whether accountID may see module m (sdk/topbar.md): a
// module without provides.rights is visible to every account, else the
// account needs one of those rights.
func (s *Service) visible(ctx context.Context, accountID string, m *manifest.Manifest) (bool, error) {
	if len(m.Provides.Rights) == 0 {
		return true, nil
	}
	for _, r := range m.Provides.Rights {
		ok, err := s.rights.HasRight(ctx, accountID, access.Right(r))
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// validURL applies the rules of a desk entry; besides a core path a
// module may link only to its own address.
func (s *Service) validURL(module, raw string) bool {
	if !desk.ValidURL(raw) {
		return false
	}
	if strings.HasPrefix(raw, "/") {
		return true
	}
	_, own, ok := s.moduleURL(module)
	if !ok {
		return false
	}
	o, ok := origin(raw)
	return ok && o == own
}

// moduleURL returns the address of module and its scheme://host[:port],
// if it has a valid one.
func (s *Service) moduleURL(module string) (u, o string, ok bool) {
	u, ok = s.urls()[module]
	if !ok || !desk.ValidURL(u) {
		return "", "", false
	}
	if o, ok = origin(u); !ok {
		return "", "", false
	}
	return u, o, true
}

// origin returns scheme://host[:port] of an absolute http(s) URL,
// lowercased, without a trailing dot and without the default port.
func origin(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" {
		host += ":" + port
	}
	return scheme + "://" + host, true
}

// Source returns the desk source core.tiles.
func (s *Service) Source() desk.Source { return source{s} }

// source puts the stored, unexpired tile data of the account into the
// section tiles: one entry per module, ID = module ID, in the order of
// registration. It reads only the own database.
type source struct{ s *Service }

func (source) Key() string           { return SourceKey }
func (source) Section() desk.Section { return desk.SectionTiles }

type stored struct {
	typ  Type
	data content
}

func (src source) Items(ctx context.Context, req desk.Request) ([]desk.Item, error) {
	s := src.s
	rows, err := s.db.QueryContext(ctx, `SELECT module_id, type, content FROM module_tiles WHERE account_id = ? AND expires_at > ?`,
		req.AccountID, formatTime(req.Now))
	if err != nil {
		return nil, fmt.Errorf("tiles: read: %w", err)
	}
	defer rows.Close()
	byModule := map[string]stored{}
	for rows.Next() {
		var id, typ, raw string
		if err := rows.Scan(&id, &typ, &raw); err != nil {
			return nil, fmt.Errorf("tiles: read: %w", err)
		}
		var c content
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return nil, fmt.Errorf("tiles: read %s: %w", id, err)
		}
		byModule[id] = stored{typ: Type(typ), data: c}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("tiles: read: %w", err)
	}
	if len(byModule) == 0 {
		return nil, nil
	}
	mods, err := s.modules(ctx)
	if err != nil {
		return nil, fmt.Errorf("tiles: modules: %w", err)
	}
	items := []desk.Item{}
	for _, m := range mods {
		if len(items) == desk.MaxItemsPerSource {
			break
		}
		t, ok := byModule[m.ID]
		if !ok || !slices.Contains(m.Permissions, manifest.TilesWrite) || !m.HasTileType(string(t.typ)) {
			continue
		}
		if ok, err := s.visible(ctx, req.AccountID, m); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		if it, ok := s.item(m.ID, t, req.Now); ok {
			items = append(items, it)
		}
	}
	return items, nil
}

// item turns stored data into a desk entry; false if there is nothing to
// show (an appointment that has begun) or nowhere to lead.
func (s *Service) item(module string, t stored, now time.Time) (desk.Item, bool) {
	c := t.data
	u := c.URL
	// The address of a module can change with a restart; a link to an old
	// one falls back to the current address.
	if u == "" || !s.validURL(module, u) {
		u, _, _ = s.moduleURL(module)
	}
	if u == "" {
		return desk.Item{}, false
	}
	it := desk.Item{ID: module, Kind: t.typ, Title: desk.Text{ByLang: c.Title}, URL: u}
	switch t.typ {
	case desk.KindCount:
		it.Count = c.Count
	case desk.KindList:
		for _, r := range c.Rows {
			dr := desk.Row{Title: desk.Text{ByLang: r.Title}}
			if r.URL != "" && s.validURL(module, r.URL) {
				dr.URL = r.URL
			}
			it.Rows = append(it.Rows, dr)
		}
	case desk.KindEvent:
		at, err := time.Parse(time.RFC3339, c.At)
		if err != nil || !at.After(now) {
			return desk.Item{}, false
		}
		it.At = &at
	}
	return it, true
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }
