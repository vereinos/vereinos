package counters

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
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/pace/pacetest"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/core/internal/topbar"
)

const chatURL = "https://chat-k7m2qx9a.verein.example/"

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
	// urls are the addresses the ingress serves.
	urls map[string]string
	logs *bytes.Buffer
	n    int
}

// chat is the chat module: visible to accounts with chat.nutzen.
func chat() *manifest.Manifest {
	return &manifest.Manifest{
		ID: "chat", Version: "2026.10.4", Name: map[string]string{"de": "Chat", "en": "Chat"}, Image: "ghcr.io/vereinos/vereinos-chat",
		Permissions: []string{manifest.CountersWrite},
		Provides:    manifest.Provides{Rights: []string{"chat.nutzen"}, Counters: []string{"chat"}},
		Resources:   manifest.Resources{MemoryMB: 96, CPU: 0.5},
	}
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, st: storetest.New(t), now: time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC), rights: &rightsMap{m: map[string][]access.Right{}}, logs: &bytes.Buffer{}}
	// still: registered without the permission; brett: another module
	// with the permission but without a key.
	still := chat()
	still.ID, still.Permissions, still.Provides = "still", nil, manifest.Provides{}
	brett := chat()
	brett.ID, brett.Provides = "brett", manifest.Provides{}
	e.modules = map[string]*manifest.Manifest{"chat": chat(), "still": still, "brett": brett}
	e.order = []string{"still", "brett", "chat"}
	e.urls = map[string]string{"chat": chatURL, "brett": "https://brett-a1b2c3d4.verein.example/", "kaputt": "nicht da"}
	for id, m := range e.modules {
		e.registerClient(id, m)
	}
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
		ModuleURLs: func() map[string]string { return e.urls },
		Now:        func() time.Time { return e.now },
		Logger:     slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	if err != nil {
		t.Fatal(err)
	}
	s.floor = pacetest.None()
	e.s = s
	return e
}

// registerClient stores an OIDC client row for m, which the foreign key
// of module_counters needs.
func (e *env) registerClient(id string, m *manifest.Manifest) {
	e.t.Helper()
	data, err := json.Marshal(m)
	if err != nil {
		e.t.Fatal(err)
	}
	e.exec(`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
		VALUES (?, ?, '["https://x.example/cb"]', zeroblob(32), '2026-10-01T00:00:00Z', '2026-10-01T00:00:00Z')`, id, string(data))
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

// chatter creates an account that may see chat.
func (e *env) chatter() string {
	e.t.Helper()
	id := e.account()
	e.rights.set(id, "chat.nutzen")
	return id
}

func (e *env) lock(accountID string) {
	e.t.Helper()
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, accountID)
}

// rows returns the number of stored counters of accountID ("" for all).
func (e *env) rows(accountID string) int {
	e.t.Helper()
	var n int
	if err := e.st.DB().QueryRow(`SELECT count(*) FROM module_counters WHERE ? = '' OR account_id = ?`, accountID, accountID).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// stored returns the stored number and end of accountID for chat, 0 and
// "" without a row.
func (e *env) stored(accountID string) (int, string) {
	e.t.Helper()
	var n int
	var exp string
	err := e.st.DB().QueryRow(`SELECT unread, expires_at FROM module_counters WHERE account_id = ? AND module_id = 'chat' AND counter = 'chat'`, accountID).Scan(&n, &exp)
	if err != nil && err.Error() != "sql: no rows in result set" {
		e.t.Fatal(err)
	}
	return n, exp
}

// count asks the bar counter for accountID.
func (e *env) count(accountID string) (topbar.Count, error) {
	e.t.Helper()
	return e.s.Counter().Count(context.Background(), accountID)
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

var auth = basic("chat", "secret-chat")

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

// report is a valid report of module chat: unread for each account ID.
func report(counts ...any) map[string]any {
	list := []any{}
	for i := 0; i+1 < len(counts); i += 2 {
		list = append(list, map[string]any{"subject": subject("chat", counts[i].(string)), "unread": counts[i+1]})
	}
	return map[string]any{"counter": "chat", "counts": list}
}

// with returns report with over applied to the body.
func with(body map[string]any, over map[string]any) map[string]any {
	for k, v := range over {
		if v == nil {
			delete(body, k)
		} else {
			body[k] = v
		}
	}
	return body
}
