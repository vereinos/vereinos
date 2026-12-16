// Package fakecore is a stand-in for the VereinOS core in tests of the
// module Spenden: an httptest server with its own ES256 keys
// (sdk/vosauth/vosauthtest) that serves the JWKS, the token endpoint, the
// role directory, the member register, the addresses of members
// (vos-address.v1), the name of the club (vos-club.v1), the notification
// endpoint and the mail endpoint (mail-message.v1), and signs ID and call
// tokens like the core does. Only tests import it;
// sdk/vosauth/vosauthtest/guard_test.go keeps it out of every program.
package fakecore

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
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

// Mail is a mail the module sent (mail-message.v1).
type Mail struct {
	To struct {
		Member string `json:"member"`
	} `json:"to"`
	Subject map[string]string `json:"subject"`
	Text    map[string]string `json:"text"`
	Key     string            `json:"key"`
	Kind    string            `json:"kind"`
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
	// registerHold and rolesHold, if set, make the register and the role
	// directory hang until they are closed; roleCalls counts the requests
	// to the role directory.
	registerHold, rolesHold chan struct{}
	roleCalls               int
	// rawNotifications are the bodies as sent.
	rawNotifications []string
	// addresses are the addresses of members with status ok; every other
	// pseudonym is unavailable. addressStatus, if set, is the answer of
	// the endpoint; addressRequests are the members of each request.
	addresses       map[string]Address
	addressStatus   int
	addressRequests [][]string
	// noAccount are members of the register without an account.
	noAccount map[string]bool
	// mails are the mails received, mailIDs the id per key; mailStatus,
	// if set, is the answer of the mail endpoint.
	mails      []Mail
	mailIDs    map[string]string
	mailStatus int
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
const ClubName = "Förderverein Musterstadt e. V."

// Address is an address of vos-address.v1.
type Address struct {
	Street     string  `json:"street"`
	PostalCode string  `json:"postal_code"`
	City       string  `json:"city"`
	Country    *string `json:"country"`
}

// New starts a fake core for module moduleID whose client secret is
// secret, with the roles vorstand and kassenwart. Its issuer is the public
// address issuer, distinct from the URL of the server like in production.
func New(t testing.TB, issuer, moduleID, secret string) *Core {
	t.Helper()
	c := &Core{t: t, Issuer: issuer, ModuleID: moduleID, Secret: secret, key: vosauthtest.NewKey(t, "k-1"),
		codes: map[string]code{}, roles: []string{"kassenwart", "vorstand"}, pageSize: 1000, clubName: ClubName}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /oidc/jwks", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(vosauthtest.JWKS(c.key))
	})
	mux.HandleFunc("POST /oidc/token", c.token)
	mux.HandleFunc("GET /api/v1/module/roles", c.rolesHandler)
	mux.HandleFunc("POST /api/v1/module/notifications", c.notify)
	mux.HandleFunc("GET /api/v1/module/register", c.register)
	mux.HandleFunc("POST /api/v1/module/addresses", c.addressesHandler)
	mux.HandleFunc("POST /api/v1/module/mail", c.mail)
	mux.HandleFunc("GET /api/v1/module/club", c.clubHandler)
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
func (c *Core) HoldClub() (release func()) { return c.hold(&c.clubHold) }

// HoldRegister makes the register hang like HoldClub. Every request is
// counted at once (RegisterFetches).
func (c *Core) HoldRegister() (release func()) { return c.hold(&c.registerHold) }

// HoldRoles makes the role directory hang like HoldClub. Every request is
// counted at once (RoleCalls).
func (c *Core) HoldRoles() (release func()) { return c.hold(&c.rolesHold) }

// hold sets *field to a channel that release closes.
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

// wait blocks until hold is closed or the request ends; false is the
// latter.
func wait(hold chan struct{}, r *http.Request) bool {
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

// RoleCalls returns how often the role directory was asked for.
func (c *Core) RoleCalls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.roleCalls
}

func (c *Core) clubHandler(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	c.clubCalls++
	hold := c.clubHold
	c.mu.Unlock()
	if !wait(hold, r) {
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

// SetNoAccount makes members the only members of the register without
// an account (sub null); every other has sub-member-<i>.
func (c *Core) SetNoAccount(members ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.noAccount = map[string]bool{}
	for _, m := range members {
		c.noAccount[m] = true
	}
}

// SetMailStatus makes the mail endpoint answer status; 0 is 202.
func (c *Core) SetMailStatus(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mailStatus = status
}

// Mails returns the mails received so far, also those answered with an
// error.
func (c *Core) Mails() []Mail {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.mails)
}

// MailKeys counts the calls of the mail endpoint per key.
func (c *Core) MailKeys() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]int{}
	for _, m := range c.mails {
		out[m.Key]++
	}
	return out
}

// SetRegisterStatus makes the register answer status; 0 is normal.
func (c *Core) SetRegisterStatus(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.registerStatus = status
}

// SetAddress gives member the address a (status ok); nil makes it
// unavailable.
func (c *Core) SetAddress(member string, a *Address) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.addresses == nil {
		c.addresses = map[string]Address{}
	}
	if a == nil {
		delete(c.addresses, member)
		return
	}
	c.addresses[member] = *a
}

// SetAddressStatus makes the address endpoint answer status; 0 is normal.
func (c *Core) SetAddressStatus(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.addressStatus = status
}

// AddressRequests returns the members of every request for addresses.
func (c *Core) AddressRequests() [][]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.addressRequests)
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
	c.roleCalls++
	hold := c.rolesHold
	c.mu.Unlock()
	if !wait(hold, r) {
		return
	}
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
	hold := c.registerHold
	c.mu.Unlock()
	if !wait(hold, r) {
		return
	}
	c.mu.Lock()
	status, all, size, noAccount := c.registerStatus, c.members, c.pageSize, maps.Clone(c.noAccount)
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
		e := registerEntry{Member: m, GivenName: "Vorname" + n, FamilyName: "Nachname" + n, JoinedOn: "2020-01-01", MemberNumber: &number, Sub: &sub}
		if noAccount[m] {
			e.Sub = nil
		}
		entries = append(entries, e)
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

var pseudonymPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// addressesHandler answers like the core (vos-address.v1): 1–100 unique
// pseudonyms, an entry per pseudonym in their order.
func (c *Core) addressesHandler(w http.ResponseWriter, r *http.Request) {
	if !c.client(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	var in struct {
		Members []string `json:"members"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	field := ""
	switch {
	case len(in.Members) == 0:
		field = "required"
	case len(in.Members) > 100:
		field = "too_many"
	case len(slices.Compact(slices.Sorted(slices.Values(in.Members)))) != len(in.Members):
		field = "duplicate"
	}
	for _, m := range in.Members {
		if !pseudonymPattern.MatchString(m) {
			field = "invalid"
		}
	}
	if field != "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid", "fields": map[string]string{"members": field}})
		return
	}
	c.mu.Lock()
	c.addressRequests = append(c.addressRequests, in.Members)
	status, known := c.addressStatus, maps.Clone(c.addresses)
	c.mu.Unlock()
	if status == http.StatusForbidden {
		writeJSON(w, status, map[string]any{"error": "forbidden", "rights": []string{"core.register.address"}})
		return
	}
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": "internal"})
		return
	}
	type entry struct {
		Member  string   `json:"member"`
		Status  string   `json:"status"`
		Address *Address `json:"address"`
	}
	entries := make([]entry, 0, len(in.Members))
	for _, m := range in.Members {
		e := entry{Member: m, Status: "unavailable"}
		if a, ok := known[m]; ok {
			e.Status, e.Address = "ok", &a
		}
		entries = append(entries, e)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"address_enabled": true, "addresses": entries})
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

// mail answers like the core (sdk/mail.md): unknown fields are refused,
// the same key gives the same id.
func (c *Core) mail(w http.ResponseWriter, r *http.Request) {
	if !c.client(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	if r.Header.Get("Content-Type") != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "unsupported_media_type"})
		return
	}
	var m Mail
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	c.mu.Lock()
	c.mails = append(c.mails, m)
	status := c.mailStatus
	if c.mailIDs == nil {
		c.mailIDs = map[string]string{}
	}
	id, ok := c.mailIDs[m.Key]
	if !ok && status == 0 {
		id = fmt.Sprintf("00000000-0000-4000-8000-%012d", len(c.mailIDs)+1)
		c.mailIDs[m.Key] = id
	}
	c.mu.Unlock()
	switch {
	case status == http.StatusForbidden:
		writeJSON(w, status, map[string]any{"error": "forbidden", "rights": []string{"core.mail.send"}})
	case status != 0:
		writeJSON(w, status, map[string]string{"error": "internal"})
	default:
		writeJSON(w, http.StatusAccepted, map[string]string{"id": id})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
