// Package fakecore is a stand-in for the VereinOS core in tests: an
// httptest server with its own ES256 keys (sdk/vosauth/vosauthtest) that
// serves the JWKS, the discovery document, the token endpoint, the member
// and the role directory, the notification and the counter endpoint, and signs ID and
// call tokens like the core does.
// Only tests import it; sdk/vosauth/vosauthtest/guard_test.go keeps it
// out of every program.
package fakecore

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/sdk/vosauth/vosauthtest"
)

var b64 = base64.RawURLEncoding

// Key is a signing key of the fake core.
type Key = vosauthtest.Key

type code struct {
	challenge, redirectURI, idToken string
}

// Core is the fake core.
type Core struct {
	t        testing.TB
	Server   *httptest.Server
	Issuer   string
	ModuleID string
	Secret   string

	mu          sync.Mutex
	keys        []Key // served in the JWKS
	jwksFetches int
	codes       map[string]code

	members        []Member // the member directory, nil: 403 (no permission)
	membersStatus  int      // if set, the directory answers with this status
	membersFetches int
	membersDelay   time.Duration
	ifNoneMatch    []string // If-None-Match of each directory request

	roles        []Role // the role directory, nil: 403 (no permission)
	rolesStatus  int    // if set, the role directory answers with this status
	rolesFetches int
	rolesDelay   time.Duration

	notifications []Notification // every call to the notification endpoint
	notifyStatus  []int          // statuses for the next calls, then 202
	notifyGate    chan struct{}  // if set, calls wait until it is closed

	counters       []CounterReport // every call to the counter endpoint
	countersStatus []int           // statuses for the next calls, then 202
}

// CounterReport is one call to POST /api/v1/module/counters.
type CounterReport struct {
	Status int    // what the fake core answered
	Body   string // as sent
	// Decoded from Body.
	Counter string `json:"counter"`
	Counts  []struct {
		Subject string `json:"subject"`
		Unread  int    `json:"unread"`
	} `json:"counts"`
}

// Unread returns the number reported for subject, -1 if absent.
func (r CounterReport) Unread(subject string) int {
	for _, c := range r.Counts {
		if c.Subject == subject {
			return c.Unread
		}
	}
	return -1
}

// Notification is one call to POST /api/v1/module/notifications.
type Notification struct {
	Status int    // what the fake core answered
	Body   string // as sent
	// Decoded from Body.
	To struct {
		Subject string `json:"subject"`
	} `json:"to"`
	Kind       string            `json:"kind"`
	Importance string            `json:"importance"`
	Title      map[string]string `json:"title"`
	Text       map[string]string `json:"text"`
	URL        string            `json:"url"`
	Key        string            `json:"key"`
}

// Member is one entry of the member directory.
type Member struct {
	Sub  string `json:"sub"`
	Name string `json:"name"`
}

// New starts a fake core for module moduleID whose client secret is
// secret. Its issuer is the public address issuer, distinct from the URL
// of the server like in production.
func New(t testing.TB, issuer, moduleID, secret string) *Core {
	t.Helper()
	c := &Core{t: t, Issuer: issuer, ModuleID: moduleID, Secret: secret, codes: map[string]code{}}
	c.keys = []Key{vosauthtest.NewKey(t, "k-1")}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /oidc/jwks", c.jwks)
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"issuer":         c.Issuer,
			"token_endpoint": c.Server.URL + "/oidc/token",
			"jwks_uri":       c.Server.URL + "/oidc/jwks",
		})
	})
	mux.HandleFunc("POST /oidc/token", c.token)
	mux.HandleFunc("GET /api/v1/module/members", c.membersHandler)
	mux.HandleFunc("GET /api/v1/module/roles", c.rolesHandler)
	mux.HandleFunc("POST /api/v1/module/notifications", c.notify)
	mux.HandleFunc("POST /api/v1/module/counters", c.counterReport)
	c.Server = httptest.NewServer(mux)
	t.Cleanup(c.Server.Close)
	return c
}

// URL is the back channel address, the module's VOS_CORE_URL.
func (c *Core) URL() string { return c.Server.URL }

// SetKeys replaces the keys of the JWKS.
func (c *Core) SetKeys(keys ...Key) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.keys = keys
}

// Key returns the first key of the JWKS.
func (c *Core) Key() Key {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.keys[0]
}

// JWKSFetches counts the requests to the JWKS.
func (c *Core) JWKSFetches() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.jwksFetches
}

func (c *Core) jwks(w http.ResponseWriter, _ *http.Request) {
	c.mu.Lock()
	c.jwksFetches++
	keys := append([]Key(nil), c.keys...)
	c.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(vosauthtest.JWKS(keys...))
}

// IDClaims returns the claims of an ID token for sub and nonce, issued at
// now and valid for 5 minutes like the core's.
func (c *Core) IDClaims(sub, nonce string, now time.Time) map[string]any {
	return map[string]any{
		"iss": c.Issuer, "aud": c.ModuleID, "sub": sub, "nonce": nonce,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "auth_time": now.Unix(), "name": "Ada",
	}
}

// IDToken signs claims as ID token with the first key.
func (c *Core) IDToken(claims map[string]any) string {
	c.t.Helper()
	k := c.Key()
	return k.Sign(c.t, k.IDHeader(), claims)
}

// CallToken returns a call token for method and target, issued at now.
func (c *Core) CallToken(method, target string, now time.Time) string {
	c.t.Helper()
	return c.Key().CallToken(c.t, c.Issuer, c.ModuleID, method, target, now)
}

// IssueCode registers a code the token endpoint exchanges for idToken
// when the client sends the verifier of challenge and redirectURI.
func (c *Core) IssueCode(challenge, redirectURI, idToken string) string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	cd := b64.EncodeToString(buf)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.codes[cd] = code{challenge: challenge, redirectURI: redirectURI, idToken: idToken}
	return cd
}

func (c *Core) token(w http.ResponseWriter, r *http.Request) {
	id, secret, ok := r.BasicAuth()
	if !ok || id != c.ModuleID || secret != c.Secret {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	if err := r.ParseForm(); err != nil || r.PostForm.Get("grant_type") != "authorization_code" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	c.mu.Lock()
	cd, found := c.codes[r.PostForm.Get("code")]
	delete(c.codes, r.PostForm.Get("code"))
	c.mu.Unlock()
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if !found || b64.EncodeToString(sum[:]) != cd.challenge || r.PostForm.Get("redirect_uri") != cd.redirectURI {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": "at", "token_type": "Bearer", "expires_in": 600, "id_token": cd.idToken, "scope": "openid",
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// SetMembers sets the member directory; nil answers 403 like a core
// without the permission core.members.read.
func (c *Core) SetMembers(members ...Member) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if members == nil {
		members = []Member{}
	}
	c.members = members
}

// RemoveDirectory makes the directory answer 403 again.
func (c *Core) RemoveDirectory() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.members = nil
}

// SetMembersStatus makes the directory answer status (0: normal).
func (c *Core) SetMembersStatus(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.membersStatus = status
}

// SetMembersDelay delays every answer of the directory.
func (c *Core) SetMembersDelay(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.membersDelay = d
}

// MembersFetches counts the requests to the directory.
func (c *Core) MembersFetches() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.membersFetches
}

// IfNoneMatch returns the If-None-Match header of each directory request.
func (c *Core) IfNoneMatch() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.ifNoneMatch...)
}

func (c *Core) membersHandler(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	c.membersFetches++
	c.ifNoneMatch = append(c.ifNoneMatch, r.Header.Get("If-None-Match"))
	members, status, delay := c.members, c.membersStatus, c.membersDelay
	c.mu.Unlock()
	time.Sleep(delay)
	id, secret, ok := r.BasicAuth()
	if !ok || id != c.ModuleID || secret != c.Secret {
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": "server_error"})
		return
	}
	if members == nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}
	body, err := json.Marshal(map[string]any{"members": members})
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(body)
	etag := `"` + b64.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// Role is one entry of the role directory.
type Role struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Members []string `json:"members"`
}

// SetRoles sets the role directory; with no roles it answers an empty
// list. RemoveRoles makes it answer 403 again, like a core where the
// module lacks core.roles.read (the start state).
func (c *Core) SetRoles(roles ...Role) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Role, 0, len(roles))
	for _, r := range roles {
		if r.Members == nil {
			r.Members = []string{}
		}
		out = append(out, r)
	}
	c.roles = out
}

// RemoveRoles makes the role directory answer 403.
func (c *Core) RemoveRoles() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.roles = nil
}

// SetRolesStatus makes the role directory answer status (0: normal).
func (c *Core) SetRolesStatus(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rolesStatus = status
}

// SetRolesDelay delays every answer of the role directory.
func (c *Core) SetRolesDelay(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rolesDelay = d
}

// RolesFetches counts the requests to the role directory.
func (c *Core) RolesFetches() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rolesFetches
}

func (c *Core) rolesHandler(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	c.rolesFetches++
	roles, status, delay := c.roles, c.rolesStatus, c.rolesDelay
	c.mu.Unlock()
	select {
	case <-time.After(delay):
	case <-r.Context().Done():
		return
	}
	id, secret, ok := r.BasicAuth()
	if !ok || id != c.ModuleID || secret != c.Secret {
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": "server_error"})
		return
	}
	if roles == nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}
	body, err := json.Marshal(map[string]any{"roles": roles})
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(body)
	etag := `"` + b64.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// SetNotifyStatus makes the next calls to the notification endpoint answer
// these statuses, one each (429 with Retry-After: 1); later calls get 202.
func (c *Core) SetNotifyStatus(statuses ...int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.notifyStatus = append([]int(nil), statuses...)
}

// HoldNotifications makes calls to the notification endpoint wait until
// the returned function is called.
func (c *Core) HoldNotifications() (release func()) {
	gate := make(chan struct{})
	c.mu.Lock()
	c.notifyGate = gate
	c.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			c.notifyGate = nil
			c.mu.Unlock()
			close(gate)
		})
	}
}

// Notifications returns the calls to the notification endpoint so far.
func (c *Core) Notifications() []Notification {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Notification(nil), c.notifications...)
}

func (c *Core) notify(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	gate := c.notifyGate
	c.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-r.Context().Done():
			return
		}
	}
	id, secret, ok := r.BasicAuth()
	if !ok || id != c.ModuleID || secret != c.Secret {
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 16<<10))
	n := Notification{Body: string(raw)}
	if err := json.Unmarshal(raw, &n); err != nil || r.Header.Get("Content-Type") != "application/json" {
		n.Status = http.StatusBadRequest
	}
	c.mu.Lock()
	if n.Status == 0 {
		n.Status = http.StatusAccepted
		if len(c.notifyStatus) > 0 {
			n.Status, c.notifyStatus = c.notifyStatus[0], c.notifyStatus[1:]
		}
	}
	c.notifications = append(c.notifications, n)
	c.mu.Unlock()
	if n.Status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "1")
	}
	if n.Status == http.StatusAccepted {
		writeJSON(w, n.Status, map[string]string{})
		return
	}
	writeJSON(w, n.Status, map[string]string{"error": http.StatusText(n.Status)})
}

// SetCountersStatus makes the next calls to the counter endpoint answer
// these statuses, one each (429 with Retry-After: 1); later calls get 202.
func (c *Core) SetCountersStatus(statuses ...int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.countersStatus = append([]int(nil), statuses...)
}

// Counters returns the calls to the counter endpoint so far.
func (c *Core) Counters() []CounterReport {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]CounterReport(nil), c.counters...)
}

func (c *Core) counterReport(w http.ResponseWriter, r *http.Request) {
	id, secret, ok := r.BasicAuth()
	if !ok || id != c.ModuleID || secret != c.Secret {
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	rep := CounterReport{Body: string(raw)}
	if err := json.Unmarshal(raw, &rep); err != nil || r.Header.Get("Content-Type") != "application/json" ||
		rep.Counter != "chat" || len(rep.Counts) == 0 || len(rep.Counts) > 500 {
		rep.Status = http.StatusBadRequest
	}
	c.mu.Lock()
	if rep.Status == 0 {
		rep.Status = http.StatusAccepted
		if len(c.countersStatus) > 0 {
			rep.Status, c.countersStatus = c.countersStatus[0], c.countersStatus[1:]
		}
	}
	c.counters = append(c.counters, rep)
	c.mu.Unlock()
	if rep.Status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "1")
	}
	if rep.Status == http.StatusAccepted {
		writeJSON(w, rep.Status, map[string]string{})
		return
	}
	writeJSON(w, rep.Status, map[string]string{"error": http.StatusText(rep.Status)})
}
