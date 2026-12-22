package api_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/imkerei/internal/api"
	"vereinos.org/vereinos/modules/imkerei/internal/directory"
	"vereinos.org/vereinos/modules/imkerei/internal/files"
	"vereinos.org/vereinos/modules/imkerei/internal/session"
	"vereinos.org/vereinos/modules/imkerei/internal/store"
	"vereinos.org/vereinos/modules/imkerei/internal/store/storetest"
	"vereinos.org/vereinos/sdk/vosauth"
	"vereinos.org/vereinos/sdk/vosauth/vosauthtest"
	"vereinos.org/vereinos/sdk/vosconform"
)

const (
	issuer    = "https://verein.example"
	moduleURL = "https://imkerei-k7m2qx9a.verein.example"
	clientID  = "imkerei"
	secret    = "c2VjcmV0LW9mLXRoZS1tb2R1bGUtZm9yLXRlc3RzLW9ubHk"
)

// user is an account of the fake core.
type user struct {
	sub, name string
	rights    []string
}

var (
	readWrite = []string{api.RightRead, api.RightWrite}
	anna      = user{"sub-anna-Xy3", "Anna Imkerin", readWrite}
	bernd     = user{"sub-bernd-Q9z", "Bernd Bienenfreund", readWrite}
	clara     = user{"sub-clara-K2w", "Clara Wabenfee", readWrite}
	dieter    = user{"sub-dieter-P7r", "Dieter Drohne", readWrite}
	erika     = user{"sub-erika-M4t", "Erika Schwarmfang", readWrite}
	// tom and gina are guests: no members, only the right to help.
	tom  = user{"sub-tom-G5h", "Tom Gartenfreund", []string{api.RightHelp}}
	gina = user{"sub-gina-R8c", "Gina Gast", []string{api.RightHelp}}
)

// helperPair is a pair of the helper directory of the fake core.
type helperPair struct {
	host   string
	helper user
	guest  bool
}

// defaultHelpers: Anna is the host of the member Bernd and the guest Tom,
// Clara of the guest Gina; sorted by host, then sub, like the core.
var defaultHelpers = []helperPair{{anna.sub, bernd, false}, {anna.sub, tom, true}, {clara.sub, gina, true}}

// grant is a code the fake core handed out.
type grant struct {
	user             user
	nonce, challenge string
}

// env is the module wired to a fake core and a real database.
type env struct {
	t      *testing.T
	key    vosauthtest.Key
	core   *httptest.Server
	h      http.Handler
	st     *store.Store
	dbPath string
	// files is the storage of receipts under dataDir.
	files    *files.Dir
	dataDir  string
	sessions *session.Manager
	dir      *directory.Client
	now      time.Time
	logs     *bytes.Buffer

	mu     sync.Mutex
	codes  map[string]grant
	nextID int
	// mutate changes header and claims of the next ID tokens.
	mutate func(header, claims map[string]any)
	// tokenCalls counts calls of the token endpoint with the right Basic
	// credentials.
	tokenCalls int
	// issued holds every ID token the fake core signed.
	issued []string
	// directory is what the fake core lists in its member directory;
	// dirStatus, if set, is its answer instead; dirCalls counts the
	// calls with the right credentials.
	directory []user
	dirStatus int
	dirCalls  int
	// helpers is the helper directory of the fake core; helperStatus, if
	// set, its answer instead.
	helpers      []helperPair
	helperStatus int
}

func newEnv(t *testing.T, opts ...func(*api.Config)) *env {
	t.Helper()
	e := &env{
		t:         t,
		key:       vosauthtest.NewKey(t, "k-core"),
		now:       time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC),
		codes:     map[string]grant{},
		logs:      &bytes.Buffer{},
		directory: []user{anna, bernd, clara, dieter, erika},
		helpers:   defaultHelpers,
	}
	e.core = httptest.NewServer(http.HandlerFunc(e.serveCore))
	t.Cleanup(e.core.Close)
	clock := func() time.Time { return e.now }
	e.dataDir = t.TempDir()
	e.dbPath = filepath.Join(e.dataDir, "imkerei.db")
	st, err := store.Open(t.Context(), storetest.Migrated(t, e.dbPath), store.Options{
		Now: clock,
		NewID: func() string {
			e.mu.Lock()
			defer e.mu.Unlock()
			e.nextID++
			return fmt.Sprintf("00000000-0000-4000-8000-%012d", e.nextID)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	e.st = st
	if e.files, err = files.Open(e.dataDir); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(&lockedWriter{w: e.logs}, logOptions))
	keys := vosauth.NewCache(e.core.URL+"/oidc/jwks", e.core.Client(), clock, nil)
	e.sessions = session.New(session.Config{
		Issuer: issuer, CoreURL: e.core.URL, ModuleURL: moduleURL, ClientID: clientID, ClientSecret: secret,
		Keys: keys, Client: e.core.Client(), Now: clock, Logger: log,
	})
	e.dir = directory.New(directory.Config{
		CoreURL: e.core.URL, ClientID: clientID, ClientSecret: secret, Client: e.core.Client(),
		Reconcile: api.ReconcileShares(st, log), Now: clock, Logger: log,
	})
	cfg := api.Config{
		Store: st, Sessions: e.sessions, Directory: e.dir, ModuleID: clientID, Version: "2026.10.0", Logger: log, Now: clock,
		CorePublicURL: issuer, Files: e.files,
		Calls: vosauth.CallGuard{Keys: keys, Issuer: issuer, ModuleID: clientID, Now: clock},
	}
	for _, opt := range opts {
		opt(&cfg)
	}
	e.h = api.New(cfg)
	return e
}

// logOptions leave out the time of the wall clock and fix the duration of
// a request: their digits would now and then match a number the log tests
// look for ("913", "4711").
var logOptions = &slog.HandlerOptions{
	Level: slog.LevelDebug,
	ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
		if len(groups) > 0 {
			return a
		}
		switch a.Key {
		case slog.TimeKey:
			return slog.Attr{}
		case "duration_ms":
			return slog.Int("duration_ms", 0)
		}
		return a
	},
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// serveCore is the fake core: JWKS, token endpoint and member directory.
func (e *env) serveCore(w http.ResponseWriter, r *http.Request) {
	switch r.Method + " " + r.URL.Path {
	case "GET /api/v1/module/members":
		id, sec, ok := r.BasicAuth()
		id, _ = url.QueryUnescape(id)
		sec, _ = url.QueryUnescape(sec)
		if !ok || id != clientID || sec != secret || r.URL.RawQuery != "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		e.dirCalls++
		if e.dirStatus != 0 {
			w.WriteHeader(e.dirStatus)
			_, _ = io.WriteString(w, `{"error":"forbidden"}`)
			return
		}
		type entry struct {
			Sub  string `json:"sub"`
			Name string `json:"name"`
		}
		list := []entry{}
		for _, u := range e.directory {
			list = append(list, entry{u.sub, u.name})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"members": list})
	case "GET /api/v1/module/helpers":
		id, sec, ok := r.BasicAuth()
		id, _ = url.QueryUnescape(id)
		sec, _ = url.QueryUnescape(sec)
		if !ok || id != clientID || sec != secret || r.URL.RawQuery != "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.helperStatus != 0 {
			w.WriteHeader(e.helperStatus)
			_, _ = io.WriteString(w, `{"error":"forbidden"}`)
			return
		}
		type entry struct {
			Host  string `json:"host"`
			Sub   string `json:"sub"`
			Name  string `json:"name"`
			Guest bool   `json:"guest"`
		}
		list := []entry{}
		for _, h := range e.helpers {
			list = append(list, entry{h.host, h.helper.sub, h.helper.name, h.guest})
		}
		body, err := json.Marshal(map[string]any{"helpers": list})
		if err == nil {
			err = vosconform.ValidateHelpers(body)
		}
		if err != nil {
			e.t.Errorf("helper directory of the fake core: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	case "GET /oidc/jwks":
		_, _ = w.Write(vosauthtest.JWKS(e.key))
	case "POST /oidc/token":
		id, sec, ok := r.BasicAuth()
		id, _ = url.QueryUnescape(id)
		sec, _ = url.QueryUnescape(sec)
		if !ok || id != clientID || sec != secret {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"invalid_client"}`)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		e.tokenCalls++
		g, ok := e.codes[r.PostForm.Get("code")]
		delete(e.codes, r.PostForm.Get("code"))
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if !ok || r.PostForm.Get("grant_type") != "authorization_code" || r.PostForm.Get("redirect_uri") != moduleURL+"/callback" ||
			base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		header := e.key.IDHeader()
		claims := vosauthtest.IDClaims(issuer, clientID, g.user.sub, g.user.name, g.nonce, g.user.rights, e.now)
		if e.mutate != nil {
			e.mutate(header, claims)
		}
		tok := e.key.Sign(e.t, header, claims)
		e.issued = append(e.issued, tok)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 600, "id_token": tok, "scope": "openid"})
	default:
		http.NotFound(w, r)
	}
}

// do sends a request to the module.
func (e *env) do(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

// startLogin calls /login and returns the authorize URL and the cookie of
// the started sign-in.
func (e *env) startLogin() (*url.URL, *http.Cookie) {
	e.t.Helper()
	w := e.do(httptest.NewRequest("GET", "/login", nil))
	if w.Code != http.StatusFound {
		e.t.Fatalf("/login: %d", w.Code)
	}
	loc, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		e.t.Fatal(err)
	}
	var login *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-imkerei-login" {
			login = c
		}
	}
	if login == nil {
		e.t.Fatalf("/login set no sign-in cookie: %v", w.Result().Cookies())
	}
	return loc, login
}

// authorize plays the core: it hands out a code for u.
func (e *env) authorize(loc *url.URL, u user) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	code := fmt.Sprintf("code-%d", len(e.codes)+e.tokenCalls+1)
	q := loc.Query()
	e.codes[code] = grant{user: u, nonce: q.Get("nonce"), challenge: q.Get("code_challenge")}
	return code
}

// callback calls /callback with code and state and the sign-in cookie.
func (e *env) callback(login *http.Cookie, code, state, iss string) *httptest.ResponseRecorder {
	q := url.Values{"code": {code}, "state": {state}}
	if iss != "" {
		q.Set("iss", iss)
	}
	r := httptest.NewRequest("GET", "/callback?"+q.Encode(), nil)
	if login != nil {
		r.AddCookie(login)
	}
	return e.do(r)
}

// sessionCookie returns the session cookie set by w, or nil.
func sessionCookie(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-imkerei" && c.Value != "" {
			return c
		}
	}
	return nil
}

// signIn runs the whole sign-in for u and returns the session cookie.
func (e *env) signIn(u user) *http.Cookie {
	e.t.Helper()
	loc, login := e.startLogin()
	w := e.callback(login, e.authorize(loc, u), loc.Query().Get("state"), issuer)
	c := sessionCookie(w)
	if w.Code != http.StatusSeeOther || c == nil {
		e.t.Fatalf("callback: %d, cookie %v, body %s", w.Code, c, w.Body.String())
	}
	return c
}

// call sends method and path with a JSON body to /api as the browser of
// the session would: cookie, Origin and Content-Type.
func (e *env) call(c *http.Cookie, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		data, ok := body.(string)
		if !ok {
			b, err := json.Marshal(body)
			if err != nil {
				e.t.Fatal(err)
			}
			data = string(b)
		}
		rd = strings.NewReader(data)
	}
	r := httptest.NewRequest(method, path, rd)
	if c != nil {
		r.AddCookie(c)
	}
	if method != "GET" {
		r.Header.Set("Origin", moduleURL)
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	return e.do(r)
}

// decodeBody decodes the JSON body of w into v.
func decodeBody(t *testing.T, w *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		t.Fatalf("body %q: %v", w.Body.String(), err)
	}
}

// vosCall sends method and target to /vos/* with a valid call token.
func (e *env) vosCall(method, target string) *httptest.ResponseRecorder {
	e.t.Helper()
	r := httptest.NewRequest(method, target, nil)
	r.Header.Set("Authorization", "Bearer "+e.key.CallToken(e.t, issuer, clientID, method, target, e.now))
	return e.do(r)
}

// vosExport calls GET /vos/export for subject, checks the envelope of
// vos-export.v1 and returns the answer with data alone as its body.
func (e *env) vosExport(subject string) *httptest.ResponseRecorder {
	e.t.Helper()
	w := e.vosCall("GET", "/vos/export?subject="+url.QueryEscape(subject))
	mustStatus(e.t, w, http.StatusOK)
	var env struct {
		Contract string          `json:"contract"`
		Module   string          `json:"module"`
		Data     json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil || env.Contract != "vos-export.v1" || env.Module != clientID || len(env.Data) == 0 {
		e.t.Fatalf("export envelope: %v %s", err, w.Body.String())
	}
	w.Body = bytes.NewBuffer(append(env.Data, '\n'))
	return w
}

// mustStatus fails unless w has status.
func mustStatus(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d, want %d; body %s", w.Code, status, w.Body.String())
	}
}

// setDirectory changes what the fake core lists in its directory. Like
// the core, it drops the pairs of the helper directory whose host or
// member helper is gone.
func (e *env) setDirectory(users ...user) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.directory = users
	in := func(sub string) bool { return slices.ContainsFunc(users, func(u user) bool { return u.sub == sub }) }
	e.helpers = slices.DeleteFunc(slices.Clone(e.helpers), func(p helperPair) bool {
		return !in(p.host) || !p.guest && !in(p.helper.sub)
	})
}

// setHelpers changes the helper directory of the fake core.
func (e *env) setHelpers(pairs ...helperPair) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.helpers = pairs
}

// setHelperStatus makes the helper directory of the fake core answer
// status (0: the list again).
func (e *env) setHelperStatus(status int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.helperStatus = status
}

// setDirStatus makes the directory of the fake core answer status (0: the
// directory again).
func (e *env) setDirStatus(status int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.dirStatus = status
}
