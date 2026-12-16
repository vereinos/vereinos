package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/calendar"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

const (
	publicURL   = "https://verein.example"
	resource    = publicURL + "/mcp"
	issuer      = publicURL + "/mcp/oauth"
	accA        = "00000000-0000-4000-8000-00000000000a"
	accB        = "00000000-0000-4000-8000-00000000000b"
	redirectURI = "http://127.0.0.1:9999/callback"
	sessCookie  = "test_session"
	verifier    = "test-verifier-0123456789-abcdefghijklmnopqrstuvwxyz"
)

var testKey = bytes.Repeat([]byte{0x42}, audit.KeySize)

// sessions identifies the account named by the cookie sessCookie; fresh
// lists the accounts whose session counts as freshly confirmed.
type sessions struct {
	mu    sync.Mutex
	fresh map[string]bool
}

func (s *sessions) Identify(r *http.Request) (access.Principal, error) {
	c, err := r.Cookie(sessCookie)
	if err != nil {
		return access.Principal{}, access.ErrUnauthenticated
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return access.Principal{ID: c.Value, Fresh: s.fresh[c.Value]}, nil
}

// accounts knows accA and accB; locked lists locked ones.
type accounts struct {
	mu     sync.Mutex
	locked map[string]bool
}

func (a *accounts) Account(_ context.Context, id string) (Account, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch id {
	case accA:
		return Account{Name: "Anna", Active: !a.locked[id]}, nil
	case accB:
		return Account{Name: "Bert", Active: !a.locked[id]}, nil
	}
	return Account{}, ErrNoAccount
}

// rights holds the rights per account; a change counts at the next call.
type rights struct {
	mu   sync.Mutex
	held map[string][]access.Right
	err  error
}

func (r *rights) HasRight(_ context.Context, id string, right access.Right) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return false, r.err
	}
	return slices.Contains(r.held[id], right), nil
}

func (*rights) Guest(context.Context, string) (bool, error) { return false, nil }

func (*rights) GuestHosts(context.Context, string) ([]string, error) { return []string{}, nil }

func (r *rights) CoreGrants(_ context.Context, id string) (bool, []access.Right, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return false, slices.Clone(r.held[id]), r.err
}

func (r *rights) set(id string, rs ...access.Right) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.held[id] = rs
}

type memberCounts map[members.Status]int

func (m memberCounts) Count(_ context.Context, s members.Status) (int, error) {
	n, ok := m[s]
	if !ok {
		return 0, errors.New("unknown status")
	}
	return n, nil
}

// fakeCalendar serves events and counts the queries.
type fakeCalendar struct {
	mu       sync.Mutex
	calls    int
	from, to time.Time
	events   []calendar.Event
	sources  []calendar.Source
	more     bool
}

var berlin = func() *time.Location {
	loc, err := time.LoadLocation(calendar.DefaultZone)
	if err != nil {
		panic(err)
	}
	return loc
}()

func (f *fakeCalendar) Events(_ context.Context, _ string, from, to time.Time, _ *time.Location, _ string) ([]calendar.Event, bool, []calendar.Source, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.from, f.to = from, to
	return slices.Clone(f.events), f.more, f.sources, nil
}

func (*fakeCalendar) Location(string) *time.Location { return berlin }

func (f *fakeCalendar) queries() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// unread counts per account: notifications, documents.
type unread map[string][2]int

func (u unread) UnreadNotifications(_ context.Context, id string) (int, error) { return u[id][0], nil }
func (u unread) UnopenedDocuments(_ context.Context, id string) (int, error)   { return u[id][1], nil }

// clock is a settable time, based on the real time: the SDK checks the
// expiry of a token against time.Now.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type env struct {
	t        *testing.T
	s        *Service
	log      *audit.Log
	sessions *sessions
	accounts *accounts
	rights   *rights
	clock    *clock
	calendar *fakeCalendar
	cimd     *httptest.Server
	// doc is the metadata document the CIMD server serves.
	doc     func() any
	docMu   sync.Mutex
	h       http.Handler
	address int
	// id replaces the client ID of the test server (see useHost).
	id string
}

// newEnv returns a gateway with accA and accB, accA holding core.mcp.use
// and core.members.read, and a TLS server for metadata documents whose
// client ID is e.clientID().
func newEnv(t *testing.T) *env {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{accA, accB} {
		if _, err := st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'Test', '2026-01-01T00:00:00Z')`, id); err != nil {
			t.Fatal(err)
		}
	}
	e := &env{
		t:        t,
		log:      log,
		sessions: &sessions{fresh: map[string]bool{accA: true, accB: true}},
		accounts: &accounts{locked: map[string]bool{}},
		rights:   &rights{held: map[string][]access.Right{accA: {access.MCPUse, access.MembersRead}}},
		clock:    &clock{t: time.Now().UTC().Truncate(time.Second)},
		calendar: &fakeCalendar{},
	}
	e.cimd = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.docMu.Lock()
		doc := e.doc
		e.docMu.Unlock()
		if r.URL.Path != "/client.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(doc())
	}))
	t.Cleanup(e.cimd.Close)
	e.setDoc(func() any {
		return map[string]any{"client_id": e.clientID(), "client_name": "Test\u202eClient", "redirect_uris": []string{redirectURI}, "token_endpoint_auth_method": "none"}
	})
	e.s, err = New(st, log, Options{
		PublicURL: publicURL,
		Sessions:  e.sessions,
		Accounts:  e.accounts,
		Rights:    e.rights,
		Members:   memberCounts{members.StatusActive: 41, members.StatusLeft: 3},
		ClubName:  func(context.Context) (string, error) { return "Imkerverein", nil },
		Version:   "2026.11.0",
		Now:       e.clock.now,
		Calendar:  e.calendar,
		Unread:    unread{accA: {2, 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	e.s.fetch = testFetcher(e.cimd)
	e.h = e.s.Handler()
	return e
}

// testFetcher reaches srv on its port with its certificate, refusing
// redirects like the fetcher of the core.
func testFetcher(srv *httptest.Server) *fetcher {
	c := *srv.Client()
	c.CheckRedirect = refuseRedirect
	c.Timeout = fetchTimeout
	return &fetcher{client: &c, port: ""}
}

func (e *env) setDoc(doc func() any) {
	e.docMu.Lock()
	defer e.docMu.Unlock()
	e.doc = doc
}

func (e *env) clientID() string {
	if e.id != "" {
		return e.id
	}
	return e.cimd.URL + "/client.json"
}

// useHost makes the client ID https://host/client.json and sends every
// fetch to the test server, whose certificate is not for host.
func (e *env) useHost(host string) {
	e.id = "https://" + host + "/client.json"
	tr := e.cimd.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.InsecureSkipVerify = true
	addr := e.cimd.Listener.Addr().String()
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	f := testFetcher(e.cimd)
	f.client.Transport = tr
	e.s.fetch = f
}

// do serves a request; account "" sends no session.
func (e *env) do(method, target, account string, body string, mods ...func(*http.Request)) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	e.address++
	req.RemoteAddr = "192.0.2." + strconv.Itoa(e.address%250+1) + ":5000"
	if account != "" {
		req.AddCookie(&http.Cookie{Name: sessCookie, Value: account})
	}
	for _, m := range mods {
		m(req)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func form(v url.Values) func(*http.Request) {
	return func(r *http.Request) {
		r.Body = io.NopCloser(strings.NewReader(v.Encode()))
		r.ContentLength = int64(len(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
}

func challenge(v string) string {
	sum := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// authorizeQuery is a valid authorization request of the test client.
func (e *env) authorizeQuery(change func(url.Values)) string {
	q := url.Values{
		"response_type": {"code"}, "client_id": {e.clientID()}, "redirect_uri": {redirectURI},
		"code_challenge": {challenge(verifier)}, "code_challenge_method": {"S256"},
		"resource": {resource}, "scope": {"mcp"}, "state": {"st 1"},
	}
	if change != nil {
		change(q)
	}
	return AuthorizePath + "?" + q.Encode()
}

// requestID runs authorize for account and returns the ID of the consent
// request it redirects to.
func (e *env) requestID(account string) string {
	e.t.Helper()
	rec := e.do("GET", e.authorizeQuery(nil), account, "")
	loc, err := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusFound || err != nil || loc.Path != ConsentPage || loc.Query().Get("anfrage") == "" {
		e.t.Fatalf("authorize: %d, Location %q, body %s", rec.Code, rec.Header().Get("Location"), rec.Body)
	}
	return loc.Query().Get("anfrage")
}

// approve agrees to the request and returns the code.
func (e *env) approve(account, id string) string {
	e.t.Helper()
	rec := e.do("POST", RequestsPrefix+"/"+id+"/approve", account, "")
	var body struct{ Redirect string }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		e.t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}
	u, err := url.Parse(body.Redirect)
	if err != nil || u.Query().Get("code") == "" || u.Query().Get("iss") != issuer || u.Query().Get("state") != "st 1" {
		e.t.Fatalf("approve redirect %q", body.Redirect)
	}
	return u.Query().Get("code")
}

// code runs authorize for account with its connection in place and
// returns the code it redirects with at once.
func (e *env) code(account string) string {
	e.t.Helper()
	rec := e.do("GET", e.authorizeQuery(nil), account, "")
	loc, err := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusFound || err != nil || loc.Query().Get("code") == "" {
		e.t.Fatalf("authorize: %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
	return loc.Query().Get("code")
}

type tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
}

func (e *env) tokenRequest(v url.Values) (int, tokens) {
	e.t.Helper()
	rec := e.do("POST", TokenPath, "", "", form(v))
	var tr tokens
	_ = json.Unmarshal(rec.Body.Bytes(), &tr)
	return rec.Code, tr
}

func (e *env) redeem(code string) tokens {
	e.t.Helper()
	status, tr := e.tokenRequest(url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI},
		"code_verifier": {verifier}, "client_id": {e.clientID()}, "resource": {resource}})
	if status != http.StatusOK || tr.AccessToken == "" || tr.RefreshToken == "" {
		e.t.Fatalf("token: %d %+v", status, tr)
	}
	return tr
}

func (e *env) refresh(rt string) (int, tokens) {
	e.t.Helper()
	return e.tokenRequest(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {rt}, "client_id": {e.clientID()}, "resource": {resource}})
}

// connect runs the whole flow for account and returns its tokens.
func (e *env) connect(account string) tokens {
	e.t.Helper()
	return e.redeem(e.approve(account, e.requestID(account)))
}

// rpc posts one JSON-RPC message to Path with the bearer token.
func (e *env) rpc(token, body string, mods ...func(*http.Request)) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do("POST", Path, "", body, append([]func(*http.Request){func(r *http.Request) {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
	}}, mods...)...)
}

// entries returns the audit entries with actions starting with "mcp.".
func (e *env) entries() []audit.Record {
	e.t.Helper()
	recs, err := e.log.List(context.Background(), audit.Filter{ActionPrefix: "mcp.", Limit: audit.MaxLimit})
	if err != nil {
		e.t.Fatal(err)
	}
	slices.Reverse(recs)
	return recs
}

func (e *env) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.s.db.QueryRow(query, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}
