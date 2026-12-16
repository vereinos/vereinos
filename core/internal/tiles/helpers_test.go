package tiles

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/pace/pacetest"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

const moduleURL = "https://imkerei-k7m2qx9a.verein.example/"

// rightsMap grants each account the rights listed for it.
type rightsMap struct {
	mu sync.Mutex
	m  map[string][]access.Right
}

func (r *rightsMap) HasRight(_ context.Context, id string, right access.Right) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Contains(r.m[id], right), nil
}

// Guest: an account whose ID starts with "guest" is a guest.
func (r *rightsMap) Guest(_ context.Context, id string) (bool, error) {
	return strings.HasPrefix(id, "guest"), nil
}

// GuestHosts: every guest has the host "host-hans".
func (r *rightsMap) GuestHosts(_ context.Context, id string) ([]string, error) {
	if strings.HasPrefix(id, "guest") {
		return []string{"host-hans"}, nil
	}
	return []string{}, nil
}

func (r *rightsMap) set(id string, rights ...access.Right) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.m[id] = rights
}

// fakeClients knows the modules of env by ID, each with secret "secret-<id>".
type fakeClients struct{ e *env }

func (f fakeClients) VerifyClient(_ context.Context, id, secret string) (oidc.Client, error) {
	m, ok := f.e.modules[id]
	if !ok || secret != "secret-"+id {
		return oidc.Client{}, oidc.ErrInvalidClient
	}
	return oidc.Client{ID: id, Manifest: m}, nil
}

func (fakeClients) Subject(clientID, accountID string) string { return subject(clientID, accountID) }

func subject(clientID, accountID string) string {
	sum := sha256.Sum256([]byte(clientID + "\x00" + accountID))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type env struct {
	t       *testing.T
	st      *store.Store
	s       *Service
	now     time.Time
	rights  *rightsMap
	modules map[string]*manifest.Manifest
	// order is the registration order of the modules.
	order []string
	logs  *bytes.Buffer
	n     int
}

func imkerei() *manifest.Manifest {
	return &manifest.Manifest{
		ID: "imkerei", Version: "2026.10.0", Name: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, Image: "ghcr.io/vereinos/vereinos-imkerei",
		Permissions: []string{manifest.TilesWrite},
		Provides:    manifest.Provides{Rights: []string{"imkerei.staende.lesen"}, Tiles: &manifest.TilesProvides{Types: []string{"count", "list", "event"}}},
		Resources:   manifest.Resources{MemoryMB: 64, CPU: 0.5},
	}
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, st: storetest.New(t), now: time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC), rights: &rightsMap{m: map[string][]access.Right{}}, logs: &bytes.Buffer{}}
	// brett: visible to all, only count; still: registered without the permission.
	brett := imkerei()
	brett.ID, brett.Provides.Rights, brett.Provides.Tiles = "brett", nil, &manifest.TilesProvides{Types: []string{"count"}}
	still := imkerei()
	still.ID, still.Permissions, still.Provides.Tiles = "still", nil, nil
	e.modules = map[string]*manifest.Manifest{"imkerei": imkerei(), "brett": brett, "still": still}
	e.order = []string{"imkerei", "brett", "still"}
	s, err := New(Options{
		Store: e.st, Rights: e.rights, Clients: fakeClients{e},
		Modules: func(context.Context) ([]*manifest.Manifest, error) {
			out := []*manifest.Manifest{}
			for _, id := range e.order {
				if m, ok := e.modules[id]; ok {
					out = append(out, m)
				}
			}
			return out, nil
		},
		ModuleURLs: func() map[string]string {
			return map[string]string{"imkerei": moduleURL, "brett": "https://brett-a1b2c3d4.verein.example/", "kaputt": "nicht da"}
		},
		Now:    func() time.Time { return e.now },
		Logger: slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	if err != nil {
		t.Fatal(err)
	}
	s.floor = pacetest.None()
	e.s = s
	return e
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().Exec(q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

// account creates an active account and returns its ID.
func (e *env) account() string {
	e.t.Helper()
	e.n++
	id := fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
	e.exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'A', '2026-01-01T00:00:00Z')`, id)
	return id
}

// beekeeper creates an account that may see imkerei.
func (e *env) beekeeper() string {
	e.t.Helper()
	id := e.account()
	e.rights.set(id, "imkerei.staende.lesen")
	return id
}

func (e *env) lock(accountID string) {
	e.t.Helper()
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, accountID)
}

// rows returns the number of stored tiles of accountID ("" for all).
func (e *env) rows(accountID string) int {
	e.t.Helper()
	var n int
	if err := e.st.DB().QueryRow(`SELECT count(*) FROM module_tiles WHERE ? = '' OR account_id = ?`, accountID, accountID).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// items asks the desk source for accountID.
func (e *env) items(accountID string) []desk.Item {
	e.t.Helper()
	items, err := e.s.Source().Items(context.Background(), desk.Request{AccountID: accountID, Now: e.now, Location: time.UTC})
	if err != nil {
		e.t.Fatal(err)
	}
	return items
}

type reply struct {
	status int
	header http.Header
	raw    string
	body   map[string]any
}

func basic(id, secret string) func(*http.Request) {
	return func(r *http.Request) { r.SetBasicAuth(url.QueryEscape(id), url.QueryEscape(secret)) }
}

var auth = basic("imkerei", "secret-imkerei")

// post sends body (JSON unless a string) to the module endpoint.
func (e *env) post(body any, mods ...func(*http.Request)) reply {
	e.t.Helper()
	return e.serve("POST", body, mods...)
}

func (e *env) serve(method string, body any, mods ...func(*http.Request)) reply {
	e.t.Helper()
	var data []byte
	switch b := body.(type) {
	case nil:
	case string:
		data = []byte(b)
	default:
		var err error
		if data, err = json.Marshal(b); err != nil {
			e.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, ModulePath, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	for _, m := range mods {
		m(req)
	}
	rec := httptest.NewRecorder()
	e.s.ModuleHandler().ServeHTTP(rec, req)
	r := reply{status: rec.Code, header: rec.Header(), raw: rec.Body.String()}
	_ = json.Unmarshal(rec.Body.Bytes(), &r.body)
	return r
}

// countBody is a valid count tile for accountID of module imkerei.
func countBody(accountID string, over map[string]any) map[string]any {
	b := map[string]any{
		"to":  map[string]any{"subject": subject("imkerei", accountID)},
		"ttl": 3600,
		"tile": map[string]any{
			"type": "count", "title": map[string]any{"de": "Offene Kontrollen", "en": "Open checks"}, "count": 3,
			"url": moduleURL + "kontrollen",
		},
	}
	for k, v := range over {
		if v == nil {
			delete(b, k)
		} else {
			b[k] = v
		}
	}
	return b
}

// tile returns a count tile of imkerei with over applied to the tile.
func tileWith(accountID string, over map[string]any) map[string]any {
	b := countBody(accountID, nil)
	t := b["tile"].(map[string]any)
	for k, v := range over {
		if v == nil {
			delete(t, k)
		} else {
			t[k] = v
		}
	}
	return b
}
