package calendar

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
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/pace/pacetest"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

const (
	moduleURL = "https://imkerei-k7m2qx9a.verein.example/"
	publicURL = "https://verein.example"
)

// rightsMap grants each account the rights listed for it.
type rightsMap map[string][]access.Right

func (r rightsMap) HasRight(_ context.Context, id string, right access.Right) (bool, error) {
	return slices.Contains(r[id], right), nil
}

// Guest: an account whose ID starts with "guest" is a guest.
func (r rightsMap) Guest(_ context.Context, id string) (bool, error) {
	return strings.HasPrefix(id, "guest"), nil
}

// GuestHosts: every guest has the host "host-hans".
func (r rightsMap) GuestHosts(_ context.Context, id string) ([]string, error) {
	if strings.HasPrefix(id, "guest") {
		return []string{"host-hans"}, nil
	}
	return []string{}, nil
}

// headerID identifies the account named in X-Test-Account; its session is
// fresh unless X-Test-Stale is set.
type headerID struct{}

func (headerID) Identify(r *http.Request) (access.Principal, error) {
	if id := r.Header.Get("X-Test-Account"); id != "" {
		return access.Principal{ID: id, Fresh: r.Header.Get("X-Test-Stale") == ""}, nil
	}
	return access.Principal{}, access.ErrUnauthenticated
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
	rights  rightsMap
	modules map[string]*manifest.Manifest
	logs    *bytes.Buffer
	audit   *audit.Log
	n       int
}

func imkerei() *manifest.Manifest {
	return &manifest.Manifest{
		ID: "imkerei", Version: "2026.10.0", Name: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, Image: "ghcr.io/vereinos/vereinos-imkerei",
		Permissions: []string{manifest.CalendarWrite},
		Provides: manifest.Provides{Rights: []string{"imkerei.staende.lesen"},
			Calendar: &manifest.CalendarSource{Name: map[string]string{"de": "Imkertermine", "en": "Beekeeping dates"}}},
		Resources: manifest.Resources{MemoryMB: 64, CPU: 0.5},
	}
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: bytes.Repeat([]byte{0x5a}, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, st: st, audit: log, now: time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC), rights: rightsMap{}, logs: &bytes.Buffer{}}
	brett := imkerei()
	brett.ID, brett.Name, brett.Provides.Rights, brett.Provides.Calendar = "brett", map[string]string{"de": "Aushang", "en": "Notice board"}, nil, nil
	quiet := imkerei()
	quiet.ID, quiet.Permissions, quiet.Provides.Calendar = "still", nil, nil
	e.modules = map[string]*manifest.Manifest{"imkerei": imkerei(), "brett": brett, "still": quiet}
	s, err := New(Options{
		Store: e.st, Rights: e.rights, Audit: log,
		Clients: func(context.Context) ([]oidc.Client, error) {
			out := []oidc.Client{}
			for _, id := range []string{"brett", "imkerei", "still"} {
				if m, ok := e.modules[id]; ok {
					out = append(out, oidc.Client{ID: id, Manifest: m})
				}
			}
			return out, nil
		},
		ModuleURLs: func() map[string]string { return map[string]string{"imkerei": moduleURL} },
		PublicURL:  publicURL,
		Now:        func() time.Time { return e.now },
		Logger:     slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	if err != nil {
		t.Fatal(err)
	}
	e.s = s
	return e
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().Exec(q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

// account creates an account and returns its ID.
func (e *env) account() string {
	e.t.Helper()
	e.n++
	id := fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
	e.exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'Erika Mustermann', '2026-01-01T00:00:00Z')`, id)
	return id
}

func (e *env) role(id string, accounts ...string) {
	e.t.Helper()
	e.exec(`INSERT INTO roles (id, name, created_at, updated_at) VALUES (?, ?, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') ON CONFLICT (id) DO NOTHING`, id, id)
	for _, a := range accounts {
		e.exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, ?, '2026-01-01T00:00:00Z')`, a, id)
	}
}

// lock locks an account the way auth does: roles first.
func (e *env) lock(accountID string) {
	e.t.Helper()
	e.exec(`DELETE FROM role_assignments WHERE principal_id = ?`, accountID)
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, accountID)
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.st.DB().QueryRow(q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) events() int { return e.count(`SELECT count(*) FROM calendar_events`) }

func (e *env) moduleHandler() http.Handler {
	e.t.Helper()
	h, err := NewModuleHandler(e.s, fakeClients{e})
	if err != nil {
		e.t.Fatal(err)
	}
	h.floor = pacetest.None()
	return h
}

func (e *env) handler() http.Handler {
	e.t.Helper()
	h, err := NewHandler(e.s, headerID{})
	if err != nil {
		e.t.Fatal(err)
	}
	return h
}

type resp struct {
	status int
	header http.Header
	raw    []byte
	body   map[string]any
}

func serve(t *testing.T, h http.Handler, method, path, account string, body any, mods ...func(*http.Request)) resp {
	t.Helper()
	var data []byte
	switch b := body.(type) {
	case nil:
	case string:
		data = []byte(b)
	default:
		var err error
		if data, err = json.Marshal(b); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if account != "" {
		req.Header.Set("X-Test-Account", account)
	}
	for _, m := range mods {
		m(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	r := resp{status: rec.Code, header: rec.Header(), raw: rec.Body.Bytes()}
	_ = json.Unmarshal(rec.Body.Bytes(), &r.body)
	return r
}

func basic(id, secret string) func(*http.Request) {
	return func(r *http.Request) { r.SetBasicAuth(url.QueryEscape(id), url.QueryEscape(secret)) }
}

var imkerAuth = basic("imkerei", "secret-imkerei")

// eventBody returns a valid timed event for role imker; over replaces or,
// with nil, removes fields.
func eventBody(over map[string]any) map[string]any {
	b := map[string]any{
		"to":       map[string]any{"role": "imker"},
		"title":    map[string]any{"de": "Völker durchsehen", "en": "Hive check"},
		"text":     map[string]any{"de": "Stand 3"},
		"location": "Lehrbienenstand",
		"url":      moduleURL + "termine/3",
		"start":    "2026-10-27T15:00:00+01:00",
		"end":      "2026-10-27T17:00:00+01:00",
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

// put sends eventBody(over) under key as imkerei and wants 200.
func (e *env) put(key string, over map[string]any) {
	e.t.Helper()
	r := serve(e.t, e.moduleHandler(), "PUT", EventsPath+"/"+key, "", eventBody(over), imkerAuth)
	if r.status != http.StatusOK {
		e.t.Fatalf("PUT %s: %d %s", key, r.status, r.raw)
	}
}

// titles returns the German titles of the events accountID sees from
// GET /api/v1/calendar with query q.
func (e *env) titles(accountID, q string) []string {
	e.t.Helper()
	r := serve(e.t, e.handler(), "GET", Prefix+"?"+q, accountID, nil)
	if r.status != http.StatusOK {
		e.t.Fatalf("GET %s: %d %s", q, r.status, r.raw)
	}
	out := []string{}
	list, _ := r.body["events"].([]any)
	for _, ev := range list {
		m, _ := ev.(map[string]any)
		title, _ := m["title"].(map[string]any)
		s, _ := title["de"].(string)
		out = append(out, s)
	}
	return out
}
