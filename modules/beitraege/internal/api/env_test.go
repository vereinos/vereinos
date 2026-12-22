package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"vereinos.org/vereinos/modules/beitraege/internal/coredir"
	"vereinos.org/vereinos/modules/beitraege/internal/crypt"
	"vereinos.org/vereinos/modules/beitraege/internal/fakecore"
	"vereinos.org/vereinos/modules/beitraege/internal/session"
	"vereinos.org/vereinos/modules/beitraege/internal/store"
	"vereinos.org/vereinos/modules/beitraege/internal/store/storetest"
	"vereinos.org/vereinos/modules/beitraege/internal/webui"
	"vereinos.org/vereinos/sdk/vosauth"
)

const (
	issuer    = "https://verein.example"
	moduleURL = "https://beitraege-k7m2qx9a.verein.example"
	moduleID  = "beitraege"
	secret    = "client-secret-for-tests"

	feeA = "e02d6a10-0000-4000-8000-00000000000a"
	feeB = "e02d6a10-0000-4000-8000-00000000000b"

	// Pseudonyms of members in the register of the fake core.
	anna = "AnnaAnnaAnnaAnnaAnnaAnnaAnnaAnnaAnnaAnnaAnn"
	ben  = "BenBenBenBenBenBenBenBenBenBenBenBenBenBenB"
	cleo = "CleoCleoCleoCleoCleoCleoCleoCleoCleoCleoCle"
	dora = "DoraDoraDoraDoraDoraDoraDoraDoraDoraDoraDor"
	// stranger is a pseudonym the register does not have.
	stranger = "StrangerStrangerStrangerStrangerStrangerStr"
)

var allRights = []string{RightRead, RightManage, RightCollect, RightSetup}

// logBuffer collects log output.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type env struct {
	t       *testing.T
	core    *fakecore.Core
	store   *store.Store
	handler http.Handler
	// cfg is what handler was built from.
	cfg  Config
	logs *logBuffer
	// path is the database of the store.
	path string
	db   *sql.DB
}

// dataKey returns the keys of a data key of 32 bytes b.
func dataKey(t *testing.T, b byte) *crypt.Keys {
	t.Helper()
	k, err := crypt.New(bytes.Repeat([]byte{b}, crypt.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// newEnv starts the module with a new database; opts (at most one) go
// to the store, e.g. a clock. Without Keys it gets the data key 1.
func newEnv(t *testing.T, opts ...store.Options) *env {
	t.Helper()
	var o store.Options
	if len(opts) > 0 {
		o = opts[0]
	}
	if o.Keys == nil {
		o.Keys = dataKey(t, 1)
	}
	return newEnvWith(t, filepath.Join(t.TempDir(), "beitraege.db"), o)
}

// newEnvAt starts the module on the database at path with keys (nil: no
// data key).
func newEnvAt(t *testing.T, path string, dataKeys *crypt.Keys) *env {
	t.Helper()
	return newEnvWith(t, path, store.Options{Keys: dataKeys})
}

// newEnvWith starts the module against a fake core on the database at
// path with the store options o.
func newEnvWith(t *testing.T, path string, o store.Options) *env {
	t.Helper()
	core := fakecore.New(t, issuer, moduleID, secret)
	core.SetFeeTypes(feeA, feeB)
	core.SetMembers(2, anna, ben, cleo, dora)
	st, err := store.Open(context.Background(), storetest.Migrated(t, path), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	logs := &logBuffer{}
	// Without the time: its digits could look like an amount the log
	// tests look for.
	log := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug, ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
		if len(groups) == 0 && a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}}))
	client := &http.Client{Timeout: 5 * time.Second}
	keys := vosauth.NewCache(core.URL()+"/oidc/jwks", client, nil, nil)
	cfg := Config{
		Store: st,
		Sessions: session.New(session.Config{
			Issuer: issuer, CoreURL: core.URL(), ModuleURL: moduleURL, ClientID: moduleID, ClientSecret: secret,
			Keys: keys, Client: client, Logger: log,
		}),
		Directory: coredir.New(coredir.Config{CoreURL: core.URL(), ClientID: moduleID, ClientSecret: secret, Client: client, Logger: log}),
		Calls:     vosauth.CallGuard{Keys: keys, Issuer: issuer, ModuleID: moduleID},
		ModuleID:  moduleID, Version: "test", Logger: log,
		CorePublicURL: issuer,
		// Without a build, whatever lies in webui/static on this machine.
		UI: webui.New(fstest.MapFS{".gitkeep": {}}, webui.CSP(issuer)),
	}
	return &env{t: t, core: core, store: st, handler: New(cfg), cfg: cfg, logs: logs, path: path}
}

// withoutDirectory rebuilds the handler without the back channel, as
// when sign-in is not configured; sessions signed in before stay valid.
func (e *env) withoutDirectory() {
	e.cfg.Directory = nil
	e.handler = New(e.cfg)
}

// close closes the store, so that another env can open the database.
func (e *env) close() {
	e.t.Helper()
	if e.db != nil {
		_ = e.db.Close()
		e.db = nil
	}
	if err := e.store.Close(); err != nil {
		e.t.Fatal(err)
	}
}

// exec runs SQL on the database beside the store: for what no route does
// (a collection, a failing audit log).
func (e *env) exec(query string, args ...any) {
	e.t.Helper()
	if e.db == nil {
		db, err := sql.Open("sqlite", e.path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
		if err != nil {
			e.t.Fatal(err)
		}
		e.db = db
		e.t.Cleanup(func() {
			if e.db != nil {
				_ = e.db.Close()
			}
		})
	}
	if _, err := e.db.Exec(query, args...); err != nil {
		e.t.Fatal(err)
	}
}

// count returns the number of rows of table.
func (e *env) count(table string) int {
	e.t.Helper()
	e.exec(`SELECT 1`)
	var n int
	if err := e.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) serve(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	e.handler.ServeHTTP(w, r)
	return w
}

// signIn goes through /login and /callback with the fake core and returns
// the session cookie of sub with rights.
func (e *env) signIn(sub string, rights ...string) *http.Cookie {
	e.t.Helper()
	w := e.serve(httptest.NewRequest("GET", "/login", nil))
	loc, err := url.Parse(w.Header().Get("Location"))
	if err != nil || w.Code != http.StatusFound {
		e.t.Fatalf("/login: %d %v", w.Code, err)
	}
	q := loc.Query()
	var binding *http.Cookie
	for _, c := range w.Result().Cookies() {
		if strings.HasSuffix(c.Name, "-login") {
			binding = c
		}
	}
	code := e.core.IssueCode(q.Get("code_challenge"), q.Get("redirect_uri"), e.core.IDToken(sub, q.Get("nonce"), rights, time.Now()))
	r := httptest.NewRequest("GET", "/callback?"+url.Values{"code": {code}, "state": {q.Get("state")}, "iss": {issuer}}.Encode(), nil)
	r.AddCookie(binding)
	w = e.serve(r)
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-beitraege" && c.Value != "" {
			return c
		}
	}
	e.t.Fatalf("no session: %d %s", w.Code, w.Body.String())
	return nil
}

// do sends a request to /api with the session cookie (nil: none) and, for
// writes, the Origin of the module.
func (e *env) do(cookie *http.Cookie, method, target string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.doOrigin(cookie, moduleURL, method, target, body)
}

func (e *env) doOrigin(cookie *http.Cookie, origin, method, target string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			e.t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	}
	r := httptest.NewRequest(method, target, rd)
	if rd != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet && origin != "" {
		r.Header.Set("Origin", origin)
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	return e.serve(r)
}

// vosCall sends method and target to /vos/* with a valid call token.
func (e *env) vosCall(method, target string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	r.Header.Set("Authorization", "Bearer "+e.core.CallToken(method, target, time.Now()))
	return e.serve(r)
}

func mustStatus(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want {
		t.Fatalf("status %d, want %d: %s", w.Code, want, w.Body.String())
	}
}

// wantError checks status and the code of {"error":"<code>"}.
func wantError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var e struct {
		Error string `json:"error"`
	}
	if w.Code != status || json.Unmarshal(w.Body.Bytes(), &e) != nil || e.Error != code {
		t.Fatalf("status %d %s, want %d %q", w.Code, w.Body.String(), status, code)
	}
}

func decodeBody[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", w.Body.String(), err)
	}
	return v
}

func feeRate(ft, from string, cents int64) map[string]any {
	return map[string]any{"fee_type_id": ft, "valid_from": from, "amount_cents": cents, "period_kind": "YEAR", "due_offset_days": 30}
}
