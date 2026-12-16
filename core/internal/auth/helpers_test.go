package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth/authtest"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

const testOrigin = "http://localhost:8300"

var testKey = bytes.Repeat([]byte{0x42}, KeySize)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// env is a sign-in service with a fixed clock, its handler and a virtual
// authenticator. The handler's rate limits are lifted unless a test sets
// them; every request comes from its own address.
type env struct {
	t      *testing.T
	st     *store.Store
	log    *audit.Log
	svc    *Service
	h      http.Handler
	clock  *clock
	code   string
	logs   *bytes.Buffer
	auth   *authtest.Authenticator
	origin string
	addrs  atomic.Int32
}

var codePattern = regexp.MustCompile(`code=([A-Z2-7]{5}-[A-Z2-7]{5}-[A-Z2-7]{5}-[A-Z2-7]{5})`)

func newEnv(t *testing.T, mods ...func(*Options)) *env {
	t.Helper()
	st := storetest.New(t)
	return newEnvOn(t, st, mods...)
}

func newEnvOn(t *testing.T, st *store.Store, mods ...func(*Options)) *env {
	t.Helper()
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, st: st, log: log, clock: &clock{t: time.Date(2026, 10, 22, 9, 0, 0, 0, time.UTC)}, logs: &bytes.Buffer{}, origin: testOrigin}
	opts := Options{PublicURL: testOrigin, Key: testKey, Now: e.clock.now, Logger: slog.New(slog.NewTextHandler(e.logs, nil))}
	for _, m := range mods {
		m(&opts)
	}
	e.origin = strings.TrimSuffix(opts.PublicURL, "/")
	e.svc, err = New(st, log, opts)
	if err != nil {
		t.Fatal(err)
	}
	if m := codePattern.FindStringSubmatch(e.logs.String()); m != nil {
		e.code = m[1]
	}
	e.h = NewHandler(e.svc)
	e.h.(*handler).limiter.host = limit{perSec: 1000, burst: math.MaxInt32}
	e.h.(*handler).limiter.all = limit{perSec: 1000, burst: math.MaxInt32}
	e.h.(*handler).limiter.global.tokens = math.MaxInt32
	e.auth = authtest.New(e.origin)
	return e
}

type response struct {
	*httptest.ResponseRecorder
	body map[string]any
}

func (r response) cookie(name string) *http.Cookie {
	for _, c := range r.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (r response) str(key string) string {
	s, _ := r.body[key].(string)
	return s
}

// request sends a request to the sign-in API with the env's origin and
// JSON content type.
func (e *env) request(method, path string, body any, mods ...func(*http.Request)) response {
	e.t.Helper()
	return e.send(e.h, method, Prefix+path, body, mods...)
}

// send sends a request to h like request does; path is the full path.
func (e *env) send(h http.Handler, method, path string, body any, mods ...func(*http.Request)) response {
	e.t.Helper()
	var rd *bytes.Reader
	switch b := body.(type) {
	case nil:
		rd = bytes.NewReader(nil)
	case string:
		rd = bytes.NewReader([]byte(b))
	default:
		data, err := json.Marshal(b)
		if err != nil {
			e.t.Fatal(err)
		}
		rd = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, rd)
	req.RemoteAddr = fmt.Sprintf("192.0.2.%d:40000", e.addrs.Add(1)%250+1)
	req.Header.Set("Origin", e.origin)
	if method == http.MethodPost || method == http.MethodPatch {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, m := range mods {
		m(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	res := response{ResponseRecorder: rec}
	_ = json.Unmarshal(rec.Body.Bytes(), &res.body)
	return res
}

func withCookie(c *http.Cookie) func(*http.Request) {
	return func(r *http.Request) {
		if c != nil {
			r.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		}
	}
}

func wantStatus(t *testing.T, r response, status int, code string) {
	t.Helper()
	if r.Code != status {
		t.Fatalf("status %d, want %d: %s", r.Code, status, r.Body)
	}
	if code != "" && r.str("error") != code {
		t.Fatalf("error %q, want %q", r.str("error"), code)
	}
}

// options returns the "options" member of a begin response as JSON.
func options(t *testing.T, r response) []byte {
	t.Helper()
	b, err := json.Marshal(r.body["options"])
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// setupBegin starts the setup with the env's code.
func (e *env) setupBegin(name string) response {
	e.t.Helper()
	r := e.request("POST", "/setup/begin", map[string]string{"code": e.code, "display_name": name})
	wantStatus(e.t, r, http.StatusOK, "")
	return r
}

// finish answers a begin response with the authenticator.
func (e *env) finish(path string, begin response, create bool) response {
	e.t.Helper()
	var cred []byte
	var err error
	if create {
		cred, err = e.auth.Create(options(e.t, begin))
	} else {
		cred, err = e.auth.Get(options(e.t, begin))
	}
	if err != nil {
		e.t.Fatal(err)
	}
	return e.request("POST", path, map[string]any{"ceremony": begin.str("ceremony"), "credential": json.RawMessage(cred)})
}

// setup runs the whole setup and returns the session cookie and account ID.
func (e *env) setup() (*http.Cookie, string) {
	e.t.Helper()
	r := e.finish("/setup/finish", e.setupBegin("Erika"), true)
	wantStatus(e.t, r, http.StatusOK, "")
	acc, _ := r.body["account"].(map[string]any)
	id, _ := acc["id"].(string)
	return r.cookie(sessionCookie), id
}

// login signs in with the authenticator and returns the session cookie.
func (e *env) login() *http.Cookie {
	e.t.Helper()
	begin := e.request("POST", "/login/begin", nil)
	wantStatus(e.t, begin, http.StatusOK, "")
	r := e.finish("/login/finish", begin, false)
	wantStatus(e.t, r, http.StatusOK, "")
	return r.cookie(sessionCookie)
}

// identify calls Identify with the cookie.
func (e *env) identify(c *http.Cookie, mods ...func(*http.Request)) (string, error) {
	req := httptest.NewRequest("GET", "/api/v1/members", nil)
	withCookie(c)(req)
	for _, m := range mods {
		m(req)
	}
	p, err := e.svc.Identify(req)
	return p.ID, err
}

// actions returns the audit log as "actor_type/actor_id action target_type/target_id", oldest first.
func (e *env) actions() []string {
	e.t.Helper()
	recs, err := e.log.List(context.Background(), audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for i := len(recs) - 1; i >= 0; i-- {
		r := recs[i]
		s := r.Actor.Type + "/" + r.Actor.ID + " " + r.Action
		if r.Target.ID != "" {
			s += " " + r.Target.Type + "/" + r.Target.ID
		}
		keys := make([]string, 0, len(r.Details))
		for k := range r.Details {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			s += " " + k + "=" + r.Details[k]
		}
		out = append(out, s)
	}
	return out
}

// failures flushes the failed sign-ins and returns the sum of the count
// details of all auth.login_failed entries per reason.
func (e *env) failures() map[string]int {
	e.t.Helper()
	e.svc.FlushFailures(context.Background())
	sums := map[string]int{}
	for _, en := range e.entries(actionLoginFailed) {
		n, err := strconv.Atoi(en.Details["count"])
		if err != nil {
			e.t.Fatalf("login_failed entry %v: count %v", en.Details, err)
		}
		sums[en.Details["reason"]] += n
	}
	return sums
}

func (e *env) count(table string) int {
	e.t.Helper()
	var n int
	if err := e.st.DB().QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}
