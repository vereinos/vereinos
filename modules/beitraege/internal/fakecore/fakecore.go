// Package fakecore is a stand-in for the VereinOS core in tests of the
// module Beiträge: an httptest server with its own ES256 keys
// (sdk/vosauth/vosauthtest) that serves the JWKS, the token endpoint, the
// departments with their fee types, the member register, the
// memberships and the name of the club (vos-club.v1), and signs ID and
// call tokens like the core does.
// Only tests import it; sdk/vosauth/vosauthtest/guard_test.go keeps it
// out of every program.
package fakecore

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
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

	mu       sync.Mutex
	codes    map[string]code
	feeTypes []string
	members  []string
	// pageSize of the register.
	pageSize    int
	memberships []Membership
	// status, if set, is the answer of departments, register and
	// memberships.
	status int
	// fetches counts the requests per path; ifNoneMatch collects the
	// If-None-Match sent.
	fetches     map[string]int
	ifNoneMatch []string
	// clubName is the name of the club (vos-club.v1); clubOff answers 404
	// like a core older than the route, clubStatus, if set, the status,
	// clubBody, if set, the body; clubCalls counts the requests,
	// clubNotModified the answers 304; clubHold, if set, makes the route
	// hang until it is closed.
	clubName        string
	clubOff         bool
	clubStatus      int
	clubBody        string
	clubCalls       int
	clubNotModified int
	clubHold        chan struct{}
}

// ClubName is the name of the club the fake core gives by default.
const ClubName = "Sportfreunde Musterhausen e. V."

// New starts a fake core for module moduleID whose client secret is
// secret. Its issuer is the public address issuer, distinct from the URL
// of the server like in production.
func New(t testing.TB, issuer, moduleID, secret string) *Core {
	t.Helper()
	c := &Core{t: t, Issuer: issuer, ModuleID: moduleID, Secret: secret, key: vosauthtest.NewKey(t, "k-1"),
		codes: map[string]code{}, pageSize: 1000, fetches: map[string]int{}, clubName: ClubName}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /oidc/jwks", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(vosauthtest.JWKS(c.key))
	})
	mux.HandleFunc("POST /oidc/token", c.token)
	mux.HandleFunc("GET /api/v1/module/departments", c.departments)
	mux.HandleFunc("GET /api/v1/module/register", c.register)
	mux.HandleFunc("GET /api/v1/module/memberships", c.membershipsPage)
	mux.HandleFunc("GET /api/v1/module/club", c.clubHandler)
	c.Server = httptest.NewServer(mux)
	t.Cleanup(c.Server.Close)
	return c
}

// URL is the back channel address, the module's VOS_CORE_URL.
func (c *Core) URL() string { return c.Server.URL }

// Key returns the signing key.
func (c *Core) Key() Key { return c.key }

// SetFeeTypes sets the IDs of the fee types the core knows.
func (c *Core) SetFeeTypes(ids ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.feeTypes = ids
}

// SetMembers sets the pseudonyms in the register, served pageSize per
// page.
func (c *Core) SetMembers(pageSize int, pseudonyms ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.members, c.pageSize = pseudonyms, pageSize
}

// Membership is an entry of vos-memberships.v1.
type Membership struct {
	Member       string  `json:"member"`
	DepartmentID string  `json:"department_id"`
	FeeTypeID    *string `json:"fee_type_id"`
	StartedOn    string  `json:"started_on"`
	EndedOn      *string `json:"ended_on"`
}

// SetMemberships sets the memberships, served pageSize per page like
// the register.
func (c *Core) SetMemberships(ms ...Membership) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.memberships = ms
}

// SetStatus makes departments, register and memberships answer status; 0
// is normal.
func (c *Core) SetStatus(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.status = status
}

// SetClubName sets the name of the club.
func (c *Core) SetClubName(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clubName = name
}

// SetClubRoute switches GET /api/v1/module/club off (404, a core older
// than the route) or on.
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
func (c *Core) HoldClub() (release func()) {
	hold := make(chan struct{})
	c.mu.Lock()
	c.clubHold = hold
	c.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			c.clubHold = nil
			c.mu.Unlock()
			close(hold)
		})
	}
}

func (c *Core) clubHandler(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	c.clubCalls++
	hold := c.clubHold
	c.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-r.Context().Done():
			return
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.clubOff:
		http.NotFound(w, r)
		return
	case !c.client(r):
		writeJSON(w, http.StatusUnauthorized, "", map[string]string{"error": "invalid_client"})
		return
	case c.clubStatus != 0 && c.clubStatus != http.StatusOK:
		writeJSON(w, c.clubStatus, "", map[string]string{"error": "internal"})
		return
	}
	body := []byte(c.clubBody)
	if c.clubBody == "" {
		var err error
		if body, err = json.Marshal(map[string]string{"name": c.clubName}); err != nil {
			writeJSON(w, http.StatusInternalServerError, "", map[string]string{"error": "internal"})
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

// Fetches returns how often path was asked for.
func (c *Core) Fetches(path string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fetches[path]
}

// IfNoneMatch returns the If-None-Match headers sent so far.
func (c *Core) IfNoneMatch() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.ifNoneMatch...)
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
		writeJSON(w, http.StatusUnauthorized, "", map[string]string{"error": "invalid_client"})
		return
	}
	if err := r.ParseForm(); err != nil || r.PostForm.Get("grant_type") != "authorization_code" {
		writeJSON(w, http.StatusBadRequest, "", map[string]string{"error": "invalid_request"})
		return
	}
	c.mu.Lock()
	cd, found := c.codes[r.PostForm.Get("code")]
	delete(c.codes, r.PostForm.Get("code"))
	c.mu.Unlock()
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if !found || b64.EncodeToString(sum[:]) != cd.challenge || r.PostForm.Get("redirect_uri") != cd.redirectURI {
		writeJSON(w, http.StatusBadRequest, "", map[string]string{"error": "invalid_grant"})
		return
	}
	writeJSON(w, http.StatusOK, "", map[string]any{
		"access_token": "at", "token_type": "Bearer", "expires_in": 600, "id_token": cd.idToken, "scope": "openid",
	})
}

func (c *Core) client(r *http.Request) bool {
	id, secret, ok := r.BasicAuth()
	return ok && id == c.ModuleID && secret == c.Secret
}

// begin counts the request and answers it when the core is set to fail
// or the client is wrong; false means done.
func (c *Core) begin(w http.ResponseWriter, r *http.Request) bool {
	c.mu.Lock()
	c.fetches[r.URL.Path]++
	if v := r.Header.Get("If-None-Match"); v != "" {
		c.ifNoneMatch = append(c.ifNoneMatch, v)
	}
	status := c.status
	c.mu.Unlock()
	switch {
	case status != 0:
		writeJSON(w, status, "", map[string]string{"error": "internal"})
		return false
	case !c.client(r):
		writeJSON(w, http.StatusUnauthorized, "", map[string]string{"error": "invalid_client"})
		return false
	}
	return true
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

func (c *Core) departments(w http.ResponseWriter, r *http.Request) {
	if !c.begin(w, r) {
		return
	}
	c.mu.Lock()
	fts := make([]feeType, 0, len(c.feeTypes))
	for i, id := range c.feeTypes {
		fts = append(fts, feeType{ID: id, DepartmentID: "dep-1", Key: "ft-" + strconv.Itoa(i), Name: "Beitragsart " + strconv.Itoa(i)})
	}
	c.mu.Unlock()
	answer(w, r, map[string]any{"departments": []department{{ID: "dep-1", Key: "fussball", Name: "Fußball"}}, "fee_types": fts})
}

type registerEntry struct {
	Member       string  `json:"member"`
	GivenName    string  `json:"given_name"`
	FamilyName   string  `json:"family_name"`
	JoinedOn     string  `json:"joined_on"`
	LeftOn       *string `json:"left_on"`
	MemberNumber *string `json:"member_number"`
	Sub          *string `json:"sub"`
}

// register serves the members pageSize per page; the cursor is the index
// of the first member of the page.
func (c *Core) register(w http.ResponseWriter, r *http.Request) {
	if !c.begin(w, r) {
		return
	}
	start, ok := cursorStart(w, r)
	if !ok {
		return
	}
	c.mu.Lock()
	all, size := c.members, c.pageSize
	c.mu.Unlock()
	end := min(start+size, len(all))
	start = min(start, end)
	entries := make([]registerEntry, 0, end-start)
	for i, m := range all[start:end] {
		number, sub := strconv.Itoa(start+i+1), "sub-member-"+strconv.Itoa(start+i)
		entries = append(entries, registerEntry{Member: m, GivenName: "Vorname" + strconv.Itoa(start+i), FamilyName: "Nachname", JoinedOn: "2020-01-01",
			MemberNumber: &number, Sub: &sub})
	}
	var next *string
	if end < len(all) {
		n := strconv.Itoa(end)
		next = &n
	}
	answer(w, r, map[string]any{"members": entries, "next": next})
}

// cursorStart reads the cursor, the index of the first entry of a page.
func cursorStart(w http.ResponseWriter, r *http.Request) (int, bool) {
	cur := r.URL.Query().Get("cursor")
	if cur == "" {
		return 0, true
	}
	n, err := strconv.Atoi(cur)
	if err != nil || n < 0 {
		writeJSON(w, http.StatusBadRequest, "", map[string]string{"error": "invalid_request"})
		return 0, false
	}
	return n, true
}

// membershipsPage serves the memberships pageSize per page.
func (c *Core) membershipsPage(w http.ResponseWriter, r *http.Request) {
	if !c.begin(w, r) {
		return
	}
	start, ok := cursorStart(w, r)
	if !ok {
		return
	}
	c.mu.Lock()
	all, size := c.memberships, c.pageSize
	c.mu.Unlock()
	end := min(start+size, len(all))
	start = min(start, end)
	var next *string
	if end < len(all) {
		n := strconv.Itoa(end)
		next = &n
	}
	answer(w, r, map[string]any{"memberships": append([]Membership{}, all[start:end]...), "next": next})
}

// answer writes v with a strong ETag of its bytes, or 304 for a matching
// If-None-Match.
func answer(w http.ResponseWriter, r *http.Request, v any) {
	body, _ := json.Marshal(v)
	sum := sha256.Sum256(body)
	etag := fmt.Sprintf("%q", b64.EncodeToString(sum[:12]))
	w.Header().Set("Cache-Control", "private, no-cache")
	if r.Header.Get("If-None-Match") == etag {
		w.Header().Set("ETag", etag)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	writeJSON(w, http.StatusOK, etag, v)
}

func writeJSON(w http.ResponseWriter, status int, etag string, v any) {
	w.Header().Set("Content-Type", "application/json")
	if etag != "" {
		w.Header().Set("ETag", etag)
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
