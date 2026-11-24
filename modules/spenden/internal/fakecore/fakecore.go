// Package fakecore is a stand-in for the VereinOS core in tests of the
// module Spenden: an httptest server with its own ES256 keys
// (sdk/vosauth/vosauthtest) that serves the JWKS, the token endpoint, the
// role directory, the member register and the notification endpoint, and
// signs ID and call
// tokens like the core does. Only tests import it;
// sdk/vosauth/vosauthtest/guard_test.go keeps it out of every program.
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

	"codeberg.org/oerm/vereinos/sdk/vosauth/vosauthtest"
)

var b64 = base64.RawURLEncoding

// Key is a signing key of the fake core.
type Key = vosauthtest.Key

type code struct {
	challenge, redirectURI, idToken string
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
	// rolesStatus and notifyStatus, if set, are the answers of the role
	// directory and the notification endpoint.
	rolesStatus, notifyStatus int
	notifications             []Notification
	// members are the pseudonyms of the register, served pageSize per
	// page; registerStatus, if set, is its answer; fetches counts its
	// requests.
	members                 []string
	pageSize                int
	registerStatus, fetches int
	// rawNotifications are the bodies as sent.
	rawNotifications []string
}

// New starts a fake core for module moduleID whose client secret is
// secret, with the roles vorstand and kassenwart. Its issuer is the public
// address issuer, distinct from the URL of the server like in production.
func New(t testing.TB, issuer, moduleID, secret string) *Core {
	t.Helper()
	c := &Core{t: t, Issuer: issuer, ModuleID: moduleID, Secret: secret, key: vosauthtest.NewKey(t, "k-1"),
		codes: map[string]code{}, roles: []string{"kassenwart", "vorstand"}, pageSize: 1000}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /oidc/jwks", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(vosauthtest.JWKS(c.key))
	})
	mux.HandleFunc("POST /oidc/token", c.token)
	mux.HandleFunc("GET /api/v1/module/roles", c.rolesHandler)
	mux.HandleFunc("POST /api/v1/module/notifications", c.notify)
	mux.HandleFunc("GET /api/v1/module/register", c.register)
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

// SetRolesStatus makes the role directory answer status; 0 is normal.
func (c *Core) SetRolesStatus(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rolesStatus = status
}

// SetMembers sets the pseudonyms of the register, served pageSize per
// page. Member i (from 0) has the given name Vorname<i>, the family name
// Nachname<i> and the member number M-4711-<i>.
func (c *Core) SetMembers(pageSize int, pseudonyms ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.members, c.pageSize = pseudonyms, pageSize
}

// SetRegisterStatus makes the register answer status; 0 is normal.
func (c *Core) SetRegisterStatus(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.registerStatus = status
}

// RegisterFetches returns how often the register was asked for.
func (c *Core) RegisterFetches() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fetches
}

// SetNotifyStatus makes the notification endpoint answer status; 0 is
// 202.
func (c *Core) SetNotifyStatus(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.notifyStatus = status
}

// Notifications returns the notifications received so far, also those
// answered with an error.
func (c *Core) Notifications() []Notification {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Notification(nil), c.notifications...)
}

// RawNotifications returns the bodies of the notifications as sent.
func (c *Core) RawNotifications() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.rawNotifications...)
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
	status, ids := c.rolesStatus, c.roles
	c.mu.Unlock()
	switch {
	case status != 0:
		writeJSON(w, status, map[string]string{"error": "internal"})
		return
	case !c.client(r):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	roles := make([]role, 0, len(ids))
	for _, id := range ids {
		roles = append(roles, role{ID: id, Name: "Rolle " + id, Members: []string{"holder-of-" + id}})
	}
	writeJSON(w, http.StatusOK, map[string]any{"roles": roles})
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

// register serves the members pageSize per page with a strong ETag; the
// cursor is the index of the first member of the page.
func (c *Core) register(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	c.fetches++
	status, all, size := c.registerStatus, c.members, c.pageSize
	c.mu.Unlock()
	switch {
	case status != 0:
		writeJSON(w, status, map[string]string{"error": "internal"})
		return
	case !c.client(r):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	start := 0
	if cur := r.URL.Query().Get("cursor"); cur != "" {
		n, err := strconv.Atoi(cur)
		if err != nil || n < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
			return
		}
		start = n
	}
	end := min(start+size, len(all))
	start = min(start, end)
	entries := make([]registerEntry, 0, end-start)
	for i, m := range all[start:end] {
		n := strconv.Itoa(start + i)
		number, sub := "M-4711-"+n, "sub-member-"+n
		entries = append(entries, registerEntry{Member: m, GivenName: "Vorname" + n, FamilyName: "Nachname" + n, JoinedOn: "2020-01-01",
			MemberNumber: &number, Sub: &sub})
	}
	var next *string
	if end < len(all) {
		n := strconv.Itoa(end)
		next = &n
	}
	body, _ := json.Marshal(map[string]any{"members": entries, "next": next})
	sum := sha256.Sum256(body)
	etag := fmt.Sprintf("%q", b64.EncodeToString(sum[:12]))
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

func (c *Core) notify(w http.ResponseWriter, r *http.Request) {
	if !c.client(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	var raw json.RawMessage
	var n Notification
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&raw); err != nil || json.Unmarshal(raw, &n) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	c.mu.Lock()
	c.notifications = append(c.notifications, n)
	c.rawNotifications = append(c.rawNotifications, string(raw))
	status := c.notifyStatus
	c.mu.Unlock()
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": "internal"})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
