package oidc

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

const (
	issuer = "http://localhost:8300"

	accAdmin  = "00000000-0000-4000-8000-0000000000a1"
	accMember = "00000000-0000-4000-8000-0000000000a2"
	accNone   = "00000000-0000-4000-8000-0000000000a3"
	accGuest  = "00000000-0000-4000-8000-0000000000a4"

	imkereiRedirect = "https://imkerei.verein.example/callback"
	kasseRedirect   = "http://localhost:3001/cb"

	// verifier is a valid PKCE code_verifier (43 characters).
	verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
)

var (
	testKey  = bytes.Repeat([]byte{0x42}, keySize)
	signedIn = time.Date(2026, 10, 23, 8, 0, 0, 0, time.UTC)
)

// sessions identifies the account named in the header X-Test-Account.
type sessions struct{}

func (sessions) Identify(r *http.Request) (access.Principal, error) {
	id := r.Header.Get("X-Test-Account")
	if id == "" {
		return access.Principal{}, access.ErrUnauthenticated
	}
	return access.Principal{ID: id, SignedInAt: signedIn}, nil
}

// guestSessions identifies accGuest for the header X-Test-Guest, as
// auth.Service.GuestIdentifier would; sessions never does.
type guestSessions struct{}

func (guestSessions) Identify(r *http.Request) (access.Principal, error) {
	if r.Header.Get("X-Test-Guest") == "" {
		return access.Principal{}, access.ErrUnauthenticated
	}
	return access.Principal{ID: accGuest, SignedInAt: signedIn, Guest: true}, nil
}

// dbAccounts reads display name, language and lock state from the accounts table.
type dbAccounts struct{ st *store.Store }

func (a dbAccounts) Account(ctx context.Context, id string) (Account, error) {
	var acc Account
	err := a.st.DB().QueryRowContext(ctx, `SELECT display_name, COALESCE(language, ''), disabled_at IS NULL FROM accounts WHERE id = ?`, id).Scan(&acc.Name, &acc.Language, &acc.Active)
	if err != nil {
		return Account{}, fmt.Errorf("%w: %v", ErrNoAccount, err)
	}
	return acc, nil
}

// rights grants accAdmin every right and the others what the map says.
// The map hands out core rights and rights of other modules on purpose:
// they must never reach a module.
type rights map[string][]access.Right

func (r rights) HasRight(_ context.Context, id string, right access.Right) (bool, error) {
	if id == accAdmin {
		return true, nil
	}
	return slices.Contains(r[id], right), nil
}

// Guest: accGuest is a guest.
func (r rights) Guest(_ context.Context, id string) (bool, error) { return id == accGuest, nil }

// GuestHosts: accMember hosts accGuest.
func (r rights) GuestHosts(_ context.Context, id string) ([]string, error) {
	if id == accGuest {
		return []string{accMember}, nil
	}
	return []string{}, nil
}

var testRights = rights{
	accMember: {"imkerei.staende.lesen", access.MembersRead, "kasse.buchen"},
}

func testManifest(id string, rights ...string) *manifest.Manifest {
	return &manifest.Manifest{
		ID:        id,
		Version:   "2026.10.0",
		Name:      map[string]string{"en": id},
		Image:     "ghcr.io/vereinos/vereinos-" + id,
		Provides:  manifest.Provides{Rights: rights},
		Resources: manifest.Resources{MemoryMB: 64, CPU: 0.5},
	}
}

var cliActor = audit.Actor{Type: audit.ActorSystem, ID: "cli"}

type env struct {
	t       *testing.T
	st      *store.Store
	log     *audit.Log
	p       *Provider
	h       http.Handler
	now     time.Time
	secrets map[string]string
	logs    *bytes.Buffer
	// rights replaces testRights at the next restart.
	rights Rights
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, st: st, log: log, now: time.Date(2026, 10, 23, 9, 0, 0, 0, time.UTC), secrets: map[string]string{}, logs: &bytes.Buffer{}}
	for _, a := range []struct{ id, name string }{{accAdmin, "Vorstand"}, {accMember, "Erika"}, {accNone, "Max"}} {
		if _, err := st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, ?, '2026-10-01T08:00:00Z')`, a.id, a.name); err != nil {
			t.Fatal(err)
		}
	}
	e.setClient(testManifest("imkerei", "imkerei.staende.lesen", "imkerei.staende.schreiben"), imkereiRedirect)
	e.setClient(testManifest("kasse", "kasse.buchen"), kasseRedirect)
	e.restart(testKey)
	return e
}

// restart builds a new provider on the same store, as after a restart.
func (e *env) restart(key []byte) {
	e.t.Helper()
	var r Rights = testRights
	if e.rights != nil {
		r = e.rights
	}
	p, err := New(context.Background(), e.st, e.log, Options{
		Issuer:   issuer,
		Key:      key,
		Sessions: sessions{},
		Guests:   guestSessions{},
		Accounts: dbAccounts{e.st},
		Rights:   r,
		Now:      func() time.Time { return e.now },
		Logger:   slog.New(slog.NewTextHandler(e.logs, nil)),
	})
	if err != nil {
		e.t.Fatal(err)
	}
	e.p, e.h = p, p.Handler()
}

func (e *env) setClient(m *manifest.Manifest, uris ...string) {
	e.t.Helper()
	secret, err := SetClient(context.Background(), e.st, e.log, cliActor, m, uris, e.now)
	if err != nil {
		e.t.Fatal(err)
	}
	e.secrets[m.ID] = secret
}

func (e *env) serve(r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	return rec
}

// authParams are valid authorize parameters for client.
func authParams(client string) url.Values {
	redirect := imkereiRedirect
	if client == "kasse" {
		redirect = kasseRedirect
	}
	return url.Values{
		"response_type":         {"code"},
		"client_id":             {client},
		"redirect_uri":          {redirect},
		"scope":                 {"openid"},
		"state":                 {"st-1"},
		"nonce":                 {"n-1"},
		"code_challenge":        {S256(verifier)},
		"code_challenge_method": {"S256"},
	}
}

// authorize calls the authorize endpoint as account ("" = no session).
func (e *env) authorize(account string, q url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", AuthorizePath+"?"+q.Encode(), nil)
	if account != "" {
		r.Header.Set("X-Test-Account", account)
	}
	return e.serve(r)
}

// redirected returns the query of the redirect to the client.
func (e *env) redirected(rec *httptest.ResponseRecorder, redirectURI string) url.Values {
	e.t.Helper()
	loc := rec.Header().Get("Location")
	if rec.Code != http.StatusFound || !strings.HasPrefix(loc, redirectURI+"?") {
		e.t.Fatalf("authorize: %d, Location %q; want 302 to %s", rec.Code, loc, redirectURI)
	}
	u, err := url.Parse(loc)
	if err != nil {
		e.t.Fatal(err)
	}
	return u.Query()
}

// code runs authorize for account and client and returns the code.
func (e *env) code(account, client string) string {
	e.t.Helper()
	q := authParams(client)
	got := e.redirected(e.authorize(account, q), q.Get("redirect_uri"))
	if got.Get("state") != "st-1" || got.Get("iss") != issuer || got.Get("code") == "" || got.Has("error") {
		e.t.Fatalf("redirect query = %v", got)
	}
	return got.Get("code")
}

// tokenForm is a valid token request for code of client (without
// client authentication).
func tokenForm(client, code string) url.Values {
	return url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {authParams(client).Get("redirect_uri")},
		"code_verifier": {verifier},
	}
}

// postToken sends form to the token endpoint, with HTTP Basic if user is set.
func (e *env) postToken(form url.Values, user, pass string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", TokenPath, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if user != "" {
		r.SetBasicAuth(url.QueryEscape(user), url.QueryEscape(pass))
	}
	return e.serve(r)
}

// exchange redeems a fresh code of account at client with Basic auth.
func (e *env) exchange(account, client string) tokenResponse {
	e.t.Helper()
	rec := e.postToken(tokenForm(client, e.code(account, client)), client, e.secrets[client])
	if rec.Code != http.StatusOK {
		e.t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}
	var tr tokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
		e.t.Fatal(err)
	}
	return tr
}

func (e *env) userinfo(method, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, UserInfoPath, nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	return e.serve(r)
}

// verifyIDToken checks the ES256 signature against the JWKS of the
// provider and returns header and claims.
func (e *env) verifyIDToken(token string) (map[string]any, map[string]any) {
	e.t.Helper()
	rec := e.serve(httptest.NewRequest("GET", JWKSPath, nil))
	var set jwks
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &set) != nil {
		e.t.Fatalf("jwks: %d %s", rec.Code, rec.Body)
	}
	header, payload, err := verifyES256(token, set)
	if err != nil {
		e.t.Fatal(err)
	}
	return header, payload
}

func verifyES256(token string, set jwks) (map[string]any, map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, nil, errors.New("not a compact JWS")
	}
	var header, payload map[string]any
	for i, dst := range []*map[string]any{&header, &payload} {
		raw, err := b64.DecodeString(parts[i])
		if err != nil {
			return nil, nil, err
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			return nil, nil, err
		}
	}
	if header["alg"] != "ES256" {
		return nil, nil, fmt.Errorf("alg = %v", header["alg"])
	}
	i := slices.IndexFunc(set.Keys, func(k jwk) bool { return k.Kid == header["kid"] })
	if i < 0 {
		return nil, nil, fmt.Errorf("kid %v not in JWKS", header["kid"])
	}
	k := set.Keys[i]
	if k.Kty != "EC" || k.Crv != "P-256" || k.Alg != "ES256" || k.Use != "sig" {
		return nil, nil, fmt.Errorf("jwk = %+v", k)
	}
	x, err1 := b64.DecodeString(k.X)
	y, err2 := b64.DecodeString(k.Y)
	if err1 != nil || err2 != nil {
		return nil, nil, errors.New("bad jwk coordinates")
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
	if err != nil {
		return nil, nil, err
	}
	sig, err := b64.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return nil, nil, errors.New("signature is not R ‖ S")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		return nil, nil, errors.New("signature does not verify")
	}
	return header, payload, nil
}

func decodeJSON(t *testing.T, r io.Reader) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.NewDecoder(r).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// count returns the rows of table.
func (e *env) count(table string) int {
	e.t.Helper()
	var n int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}
