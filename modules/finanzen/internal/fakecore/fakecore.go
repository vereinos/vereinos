// Package fakecore is a stand-in for the VereinOS core in tests of the
// module Finanzen: an httptest server with its own ES256 keys
// (sdk/vosauth/vosauthtest) that serves the JWKS, the token endpoint, the
// role directory, the departments, the name of the club, the
// notification endpoint and the routes of booking suggestions, and signs ID and call tokens like the core does. Only tests import it;
// sdk/vosauth/vosauthtest/guard_test.go keeps it out of every program.
package fakecore

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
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
	key      Key

	mu    sync.Mutex
	codes map[string]code
	roles []string
	// members are the holders of a role; a role without an entry has the
	// one holder holder-of-<id>.
	members map[string][]string
	// rolesStatus, if set, is the answer of the role directory.
	rolesStatus int
	roleCalls   int
	// roleNotModified counts the answers 304 of the role directory.
	roleNotModified int
	departments     []string
	// departmentsStatus, if set, is the answer of the departments.
	departmentsStatus int
	departmentCalls   int
	// notifyStatus, if set, is the answer of the notification endpoint.
	notifyStatus  int
	roleStatus    map[string]int
	notifications []Notification
	// clubName is the name of the club (vos-club.v1); clubOff answers 404
	// like a core older than the route, clubStatus, if set, the status,
	// clubBody, if set, the body.
	clubName   string
	clubOff    bool
	clubStatus int
	clubBody   string
	clubCalls  int
	// clubNotModified counts the answers 304 of the club route.
	clubNotModified int
	// clubHold, rolesHold and departmentsHold, if set, make their route
	// hang until they are closed.
	clubHold        chan struct{}
	rolesHold       chan struct{}
	departmentsHold chan struct{}
	// notifyHold makes the notification endpoint hang like clubHold.
	notifyHold chan struct{}
	// dedup makes the notification endpoint keep a key it accepted once
	// only, like the core within 7 days; keys are the keys it accepted.
	dedup bool
	keys  map[string]bool

	// ledger is the state of the routes of booking suggestions
	// (ledger.go).
	ledger     *ledger
	ledgerOnce sync.Once
}

// ClubName is the name of the club the fake core gives by default.
const ClubName = "Kassenverein Musterstadt e. V."

// SetClubName sets the name of the club.
func (c *Core) SetClubName(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clubName = name
}

// SetClubRoute switches GET /api/v1/module/club off (404, an older core)
// or on.
func (c *Core) SetClubRoute(on bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clubOff = !on
}

// SetClubAnswer makes the club route answer status (0 is 200) and, when
// body is not "", body instead of the name.
func (c *Core) SetClubAnswer(status int, body string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clubStatus, c.clubBody = status, body
}

// ClubCalls is the number of requests to the club route so far and how
// many of them were answered 304.
func (c *Core) ClubCalls() (calls, notModified int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.clubCalls, c.clubNotModified
}

// HoldClub makes the club route hang like a core that takes the request
// but does not answer, until release or the end of the request. The
// request is counted at once.
func (c *Core) HoldClub() (release func()) { return c.hold(&c.clubHold) }

// HoldRoles makes the role directory hang like HoldClub.
func (c *Core) HoldRoles() (release func()) { return c.hold(&c.rolesHold) }

// HoldDepartments makes the departments hang like HoldClub.
func (c *Core) HoldDepartments() (release func()) { return c.hold(&c.departmentsHold) }

// HoldNotify makes the notification endpoint hang like HoldClub; the
// notification is not received.
func (c *Core) HoldNotify() (release func()) { return c.hold(&c.notifyHold) }

// DedupNotify makes the notification endpoint store a key it accepted
// once only and answer 202 to the repetition, like the core within its
// 7 days (KeyTTL in core/internal/notify).
func (c *Core) DedupNotify() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dedup = true
}

// hold sets *field to a new channel and returns its release.
func (c *Core) hold(field *chan struct{}) (release func()) {
	hold := make(chan struct{})
	c.mu.Lock()
	*field = hold
	c.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			*field = nil
			c.mu.Unlock()
			close(hold)
		})
	}
}

// wait waits for hold, if not nil, and reports false if the request ended
// first.
func wait(r *http.Request, hold chan struct{}) bool {
	if hold == nil {
		return true
	}
	select {
	case <-hold:
		return true
	case <-r.Context().Done():
		return false
	}
}

func (c *Core) clubHandler(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	c.clubCalls++
	hold := c.clubHold
	c.mu.Unlock()
	if !wait(r, hold) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.clubOff:
		http.NotFound(w, r)
		return
	case !c.client(r):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	case c.clubStatus != 0 && c.clubStatus != http.StatusOK:
		writeJSON(w, c.clubStatus, map[string]string{"error": "internal"})
		return
	}
	body := []byte(c.clubBody)
	if c.clubBody == "" {
		var err error
		if body, err = json.Marshal(map[string]string{"name": c.clubName}); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
			return
		}
	}
	sum := sha256.Sum256(body)
	etag := `"` + b64.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if r.Header.Get("If-None-Match") == etag {
		c.clubNotModified++
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// Notification is a notification the module sent (notification.v1).
type Notification struct {
	To struct {
		Role    string `json:"role"`
		Subject string `json:"subject"`
	} `json:"to"`
	Kind       string            `json:"kind"`
	Importance string            `json:"importance"`
	Title      map[string]string `json:"title"`
	Text       map[string]string `json:"text"`
	URL        string            `json:"url"`
	Key        string            `json:"key"`
}

// SetNotifyStatus makes the notification endpoint answer status; 0 is
// 202.
func (c *Core) SetNotifyStatus(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.notifyStatus = status
}

// SetNotifyStatusFor makes the notification endpoint answer status for
// notifications to role; 0 is 202, -1 removes it.
func (c *Core) SetNotifyStatusFor(role string, status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.roleStatus == nil {
		c.roleStatus = map[string]int{}
	}
	if status < 0 {
		delete(c.roleStatus, role)
		return
	}
	c.roleStatus[role] = status
}

// Notifications returns the notifications received so far, also those
// answered with an error.
func (c *Core) Notifications() []Notification {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Notification(nil), c.notifications...)
}

func (c *Core) notify(w http.ResponseWriter, r *http.Request) {
	if !c.client(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	c.mu.Lock()
	hold := c.notifyHold
	c.mu.Unlock()
	if !wait(r, hold) {
		return
	}
	var n Notification
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&n); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	c.mu.Lock()
	status := c.notifyStatus
	if st, ok := c.roleStatus[n.To.Role]; ok {
		status = st
	}
	if !c.dedup || !c.keys[n.Key] {
		c.notifications = append(c.notifications, n)
	}
	if c.dedup && status == 0 {
		if c.keys == nil {
			c.keys = map[string]bool{}
		}
		c.keys[n.Key] = true
	}
	c.mu.Unlock()
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": "internal"})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{})
}

// New starts a fake core for module moduleID whose client secret is
// secret, with the roles vorstand and kassenwart, the departments
// dep-fussball and dep-chor and the club name ClubName. Its issuer is the public
// address issuer, distinct from the URL of the server like in production.
func New(t testing.TB, issuer, moduleID, secret string) *Core {
	t.Helper()
	c := &Core{t: t, Issuer: issuer, ModuleID: moduleID, Secret: secret, key: vosauthtest.NewKey(t, "k-1"),
		codes: map[string]code{}, roles: []string{"kassenwart", "vorstand"}, members: map[string][]string{},
		departments: []string{"dep-chor", "dep-fussball"}, clubName: ClubName}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /oidc/jwks", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(vosauthtest.JWKS(c.key))
	})
	mux.HandleFunc("POST /oidc/token", c.token)
	mux.HandleFunc("GET /api/v1/module/roles", c.rolesHandler)
	mux.HandleFunc("GET /api/v1/module/departments", c.departmentsHandler)
	mux.HandleFunc("POST /api/v1/module/notifications", c.notify)
	mux.HandleFunc("GET /api/v1/module/club", c.clubHandler)
	mux.HandleFunc("GET /api/v1/module/ledger", c.ledgerSourcesHandler)
	mux.HandleFunc("GET /api/v1/module/ledger/{module}", c.ledgerFeedHandler)
	mux.HandleFunc("GET /api/v1/module/ledger/{module}/ids", c.ledgerIDsHandler)
	c.Server = httptest.NewServer(mux)
	t.Cleanup(c.Server.Close)
	return c
}

// URL is the back channel address, the module's VOS_CORE_URL.
func (c *Core) URL() string { return c.Server.URL }

// Key returns the signing key.
func (c *Core) Key() Key { return c.key }

// SetRoles sets the IDs of the roles of the club.
func (c *Core) SetRoles(ids ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.roles = ids
}

// SetMembers sets the holders (subs) of the role id.
func (c *Core) SetMembers(id string, subs ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.members[id] = subs
}

// RoleCalls is the number of requests to the role directory so far and
// how many of them were answered 304.
func (c *Core) RoleCalls() (calls, notModified int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.roleCalls, c.roleNotModified
}

// SetRolesStatus makes the role directory answer status; 0 is normal.
func (c *Core) SetRolesStatus(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rolesStatus = status
}

// SetDepartmentsStatus makes the departments answer status; 0 is normal.
func (c *Core) SetDepartmentsStatus(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.departmentsStatus = status
}

// DepartmentCalls is the number of requests to the departments so far.
func (c *Core) DepartmentCalls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.departmentCalls
}

// IDToken signs an ID token for sub with rights and nonce, issued at now.
func (c *Core) IDToken(sub, nonce string, rights []string, now time.Time) string {
	c.t.Helper()
	return c.key.Sign(c.t, c.key.IDHeader(), vosauthtest.IDClaims(c.Issuer, c.ModuleID, sub, "Kassenwartin", nonce, rights, now))
}

// CallToken returns a call token for method and target, issued at now.
func (c *Core) CallToken(method, target string, now time.Time) string {
	c.t.Helper()
	return c.key.CallToken(c.t, c.Issuer, c.ModuleID, method, target, now)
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
	if !c.client(r) {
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

func (c *Core) client(r *http.Request) bool {
	id, secret, ok := r.BasicAuth()
	return ok && id == c.ModuleID && secret == c.Secret
}

type role struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Members []string `json:"members"`
}

func (c *Core) rolesHandler(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	c.roleCalls++
	hold := c.rolesHold
	c.mu.Unlock()
	if !wait(r, hold) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.rolesStatus != 0:
		writeJSON(w, c.rolesStatus, map[string]string{"error": "internal"})
		return
	case !c.client(r):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	roles := make([]role, 0, len(c.roles))
	for _, id := range c.roles {
		members, ok := c.members[id]
		if !ok {
			members = []string{"holder-of-" + id}
		}
		if members == nil {
			members = []string{}
		}
		roles = append(roles, role{ID: id, Name: "Rolle " + id, Members: members})
	}
	body, err := json.Marshal(map[string]any{"roles": roles})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + b64.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if r.Header.Get("If-None-Match") == etag {
		c.roleNotModified++
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

type department struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parent_id"`
	Key      string  `json:"key"`
	Name     string  `json:"name"`
}

type feeType struct {
	ID           string `json:"id"`
	DepartmentID string `json:"department_id"`
	Key          string `json:"key"`
	Name         string `json:"name"`
}

func (c *Core) departmentsHandler(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	c.departmentCalls++
	hold := c.departmentsHold
	c.mu.Unlock()
	if !wait(r, hold) {
		return
	}
	c.mu.Lock()
	status, ids := c.departmentsStatus, c.departments
	c.mu.Unlock()
	switch {
	case status != 0:
		writeJSON(w, status, map[string]string{"error": "internal"})
		return
	case !c.client(r):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	deps := make([]department, 0, len(ids))
	fees := make([]feeType, 0, len(ids))
	for _, id := range ids {
		deps = append(deps, department{ID: id, Key: id[len("dep-"):], Name: "Abteilung " + id})
		fees = append(fees, feeType{ID: "fee-" + id, DepartmentID: id, Key: "erwachsene", Name: "Erwachsene"})
	}
	writeJSON(w, http.StatusOK, map[string]any{"departments": deps, "fee_types": fees})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
