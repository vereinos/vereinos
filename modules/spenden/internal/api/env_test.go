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

	"vereinos.org/vereinos/modules/spenden/internal/coredir"
	"vereinos.org/vereinos/modules/spenden/internal/fakecore"
	"vereinos.org/vereinos/modules/spenden/internal/session"
	"vereinos.org/vereinos/modules/spenden/internal/store"
	"vereinos.org/vereinos/modules/spenden/internal/store/storetest"
	"vereinos.org/vereinos/modules/spenden/internal/webui"
	"vereinos.org/vereinos/sdk/vosauth"
	"vereinos.org/vereinos/sdk/vosdatakey"
)

const (
	issuer    = "https://verein.example"
	moduleURL = "https://spenden-k7m2qx9a.verein.example"
	moduleID  = "spenden"
	secret    = "client-secret-for-tests"
)

var allRights = []string{RightRead, RightManage, RightConfirm, RightSetup}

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
	cfg     Config
	core    *fakecore.Core
	store   *store.Store
	handler http.Handler
	logs    *logBuffer
	log     *slog.Logger
	path    string
	// now is the clock of the store.
	now time.Time
}

// dataKey is the data key 32 × b.
func dataKey(t *testing.T, b byte) *vosdatakey.Key {
	t.Helper()
	k, err := vosdatakey.New(bytes.Repeat([]byte{b}, vosdatakey.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// newEnv starts the module against a fake core with a new database, the
// data key 1 and the clock at noon of today (YYYY-MM-DD, Berlin).
func newEnv(t *testing.T, today string) *env {
	t.Helper()
	return newEnvAt(t, filepath.Join(t.TempDir(), "spenden.db"), today, store.Options{Key: dataKey(t, 1)})
}

// newEnvAt starts the module on the database at path with the store
// options o; their clock is the env's.
func newEnvAt(t *testing.T, path, today string, o store.Options) *env {
	t.Helper()
	e := &env{t: t, core: fakecore.New(t, issuer, moduleID, secret), path: path}
	e.setToday(today)
	o.Now = func() time.Time { return e.now }
	st, err := store.Open(context.Background(), storetest.Migrated(t, e.path), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	e.store = st
	e.logs = &logBuffer{}
	// Without the time: its digits could look like a day the tests look for.
	e.log = slog.New(slog.NewJSONHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug, ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
		if len(groups) == 0 && a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}}))
	client := &http.Client{Timeout: 5 * time.Second}
	keys := vosauth.NewCache(e.core.URL()+"/oidc/jwks", client, nil, nil)
	e.cfg = Config{
		Store: st,
		Sessions: session.New(session.Config{
			Issuer: issuer, CoreURL: e.core.URL(), ModuleURL: moduleURL, ClientID: moduleID, ClientSecret: secret,
			Keys: keys, Client: client, Logger: e.log,
		}),
		Directory: coredir.New(coredir.Config{CoreURL: e.core.URL(), ClientID: moduleID, ClientSecret: secret, Client: client, Logger: e.log}),
		Calls:     vosauth.CallGuard{Keys: keys, Issuer: issuer, ModuleID: moduleID},
		ModuleID:  moduleID, Version: "test", Logger: e.log,
		CorePublicURL: issuer,
		// Without a build, whatever lies in webui/static on this machine.
		UI: webui.New(fstest.MapFS{".gitkeep": {}}, webui.CSP(issuer)),
	}
	e.handler = New(e.cfg)
	return e
}

// withDirectory rebuilds the handler with d as directory; sessions stay.
func (e *env) withDirectory(d Directory) {
	e.cfg.Directory = d
	e.handler = New(e.cfg)
}

func (e *env) setToday(day string) {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		e.t.Fatal(err)
	}
	e.now = d.Add(11 * time.Hour)
}

// query runs SQL beside the store and returns the first column of the
// first row.
func (e *env) query(q string, args ...any) any {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	var v any
	if err := db.QueryRow(q, args...).Scan(&v); err != nil {
		e.t.Fatal(err)
	}
	return v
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
		if c.Name == "__Host-spenden" && c.Value != "" {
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

// validSettings is a PUT /api/settings that passes.
func validSettings() map[string]any {
	return map[string]any{
		"club_name":    "SV Grün-Weiß Chemnitz e. V.",
		"club_address": map[string]any{"street": "Sportweg 1", "postcode": "09111", "city": "Chemnitz"},
		"tax_office":   "Finanzamt Chemnitz-Süd",
		"tax_number":   "214/123/45678",
		"signer_name":  "Erika Mustermann",
		"notify_role":  "kassenwart",
	}
}

// validExemption is a POST /api/exemptions that passes.
func validExemption() map[string]any {
	return map[string]any{
		"kind": "FREISTELLUNG", "office": "Finanzamt Chemnitz-Süd", "issued_on": "2021-03-15", "period_to": 2019,
		"purposes": []string{"Förderung des Sports"},
	}
}
