// Package acmetest is a small ACME server (RFC 8555) for tests only. It
// runs on httptest, issues certificates from its own test CA and validates
// HTTP-01 by asking a given address with the Host header of the domain,
// like a real CA asks port 80. It talks to nothing else.
//
// It knows only what the core uses: one account per key, orders for DNS
// names, http-01 challenges, finalize and certificate download. JWS
// signatures (ES256) are verified; nonces are handed out but not checked.
package acmetest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Options configures New.
type Options struct {
	// ValidationAddr is host:port of the port 80 handler of the core; the
	// server sends its HTTP-01 requests there.
	ValidationAddr string
	// Lifetime of issued certificates; zero means 90 days.
	Lifetime time.Duration
	// Now is the clock for issued certificates; nil means time.Now.
	Now func() time.Time
}

// Server is the fake CA.
type Server struct {
	srv    *httptest.Server
	caKey  *ecdsa.PrivateKey
	caCert *x509.Certificate
	now    func() time.Time

	mu             sync.Mutex
	validationAddr string
	lifetime       time.Duration
	failValidation bool
	next           int
	accounts       map[string]*account // by URL
	byThumb        map[string]string   // JWK thumbprint → account URL
	orders         map[string]*order
	authzs         map[string]*authz
	certs          map[string]string // URL → PEM chain
	requests       int
	newOrders      int
	validations    int
	issued         int
}

type account struct {
	url     string
	key     *ecdsa.PublicKey
	thumb   string
	contact []string
}

type order struct {
	url, finalize, cert string
	acct                string
	domain              string
	status              string
	authz               string
}

type authz struct {
	url, chal, token string
	acct             string
	domain           string
	status           string
	order            *order
}

// New starts the server; it stops when the test ends.
func New(t testing.TB, opts Options) *Server {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "acmetest CA"},
		NotBefore: now().Add(-24 * time.Hour), NotAfter: now().Add(10 * 365 * 24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{caKey: caKey, caCert: caCert, now: now, validationAddr: opts.ValidationAddr, lifetime: opts.Lifetime,
		accounts: map[string]*account{}, byThumb: map[string]string{}, orders: map[string]*order{}, authzs: map[string]*authz{}, certs: map[string]string{}}
	if s.lifetime == 0 {
		s.lifetime = 90 * 24 * time.Hour
	}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	return s
}

// DirectoryURL is the ACME directory of the server.
func (s *Server) DirectoryURL() string { return s.srv.URL + "/dir" }

// Client is an HTTP client for the server.
func (s *Server) Client() *http.Client { return s.srv.Client() }

// Roots holds the test CA, to verify issued certificates.
func (s *Server) Roots() *x509.CertPool {
	p := x509.NewCertPool()
	p.AddCert(s.caCert)
	return p
}

// SetValidationAddr changes where HTTP-01 requests go.
func (s *Server) SetValidationAddr(addr string) {
	s.mu.Lock()
	s.validationAddr = addr
	s.mu.Unlock()
}

// SetFailValidation makes every following validation fail (true) or be
// checked again (false).
func (s *Server) SetFailValidation(fail bool) {
	s.mu.Lock()
	s.failValidation = fail
	s.mu.Unlock()
}

// SetLifetime changes the lifetime of certificates issued from now on.
func (s *Server) SetLifetime(d time.Duration) {
	s.mu.Lock()
	s.lifetime = d
	s.mu.Unlock()
}

// Requests counts all requests the server got.
func (s *Server) Requests() int { s.mu.Lock(); defer s.mu.Unlock(); return s.requests }

// Orders counts newOrder requests.
func (s *Server) Orders() int { s.mu.Lock(); defer s.mu.Unlock(); return s.newOrders }

// Validations counts HTTP-01 validations that were attempted.
func (s *Server) Validations() int { s.mu.Lock(); defer s.mu.Unlock(); return s.validations }

// Issued counts issued certificates.
func (s *Server) Issued() int { s.mu.Lock(); defer s.mu.Unlock(); return s.issued }

// Contacts returns the contact addresses of all accounts.
func (s *Server) Contacts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, a := range s.accounts {
		out = append(out, a.contact...)
	}
	return out
}

// Accounts counts registered accounts.
func (s *Server) Accounts() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.accounts) }

func (s *Server) id(kind string) string {
	s.next++
	return s.srv.URL + "/" + kind + "/" + strconv.Itoa(s.next)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests++
	s.mu.Unlock()
	w.Header().Set("Replay-Nonce", base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(time.Now().UnixNano(), 10))))
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case r.URL.Path == "/dir" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"newNonce": s.srv.URL + "/nonce", "newAccount": s.srv.URL + "/new-acct", "newOrder": s.srv.URL + "/new-order",
			"revokeCert": s.srv.URL + "/revoke", "keyChange": s.srv.URL + "/key-change",
			"meta": map[string]any{"termsOfService": s.srv.URL + "/terms"},
		})
		return
	case r.URL.Path == "/nonce":
		w.WriteHeader(http.StatusOK)
		return
	case r.Method != http.MethodPost:
		problem(w, http.StatusMethodNotAllowed, "malformed", "POST only")
		return
	}
	req, err := s.parseJWS(r)
	if err != nil {
		problem(w, http.StatusBadRequest, "malformed", err.Error())
		return
	}
	if req.url != s.srv.URL+r.URL.Path {
		problem(w, http.StatusBadRequest, "unauthorized", "url in JWS does not match")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.URL.Path == "/new-acct" {
		s.newAccount(w, req)
		return
	}
	acct := s.accounts[req.kid]
	if acct == nil || !acct.verify(req) {
		problem(w, http.StatusUnauthorized, "accountDoesNotExist", "unknown account or bad signature")
		return
	}
	full := s.srv.URL + r.URL.Path
	switch {
	case r.URL.Path == "/new-order":
		s.newOrder(w, acct, req)
	case strings.HasPrefix(r.URL.Path, "/chal/"):
		s.accept(w, acct, full)
	case strings.HasPrefix(r.URL.Path, "/finalize/"):
		s.finalizeOrder(w, acct, full, req)
	case s.orders[full] != nil && s.orders[full].acct == acct.url:
		o := s.orders[full]
		w.Header().Set("Location", o.url)
		writeJSON(w, http.StatusOK, o.json())
	case s.authzs[full] != nil && s.authzs[full].acct == acct.url:
		writeJSON(w, http.StatusOK, s.authzs[full].json())
	case s.certs[full] != "":
		w.Header().Set("Content-Type", "application/pem-certificate-chain")
		_, _ = io.WriteString(w, s.certs[full])
	default:
		problem(w, http.StatusNotFound, "malformed", "not found")
	}
}

func (s *Server) newAccount(w http.ResponseWriter, req *jwsRequest) {
	if req.jwk == nil || !verifySig(req.jwk, req) {
		problem(w, http.StatusBadRequest, "malformed", "newAccount needs a jwk and a valid signature")
		return
	}
	var p struct {
		Terms    bool     `json:"termsOfServiceAgreed"`
		Contact  []string `json:"contact"`
		Existing bool     `json:"onlyReturnExisting"`
	}
	if err := json.Unmarshal(req.payload, &p); err != nil {
		problem(w, http.StatusBadRequest, "malformed", "payload")
		return
	}
	if u, ok := s.byThumb[req.thumb]; ok {
		w.Header().Set("Location", u)
		writeJSON(w, http.StatusOK, map[string]any{"status": "valid"})
		return
	}
	if p.Existing {
		problem(w, http.StatusBadRequest, "accountDoesNotExist", "no account for this key")
		return
	}
	if !p.Terms {
		problem(w, http.StatusBadRequest, "userActionRequired", "terms of service not agreed")
		return
	}
	a := &account{url: s.id("acct"), key: req.jwk, thumb: req.thumb, contact: p.Contact}
	s.accounts[a.url], s.byThumb[a.thumb] = a, a.url
	w.Header().Set("Location", a.url)
	writeJSON(w, http.StatusCreated, map[string]any{"status": "valid", "contact": p.Contact})
}

func (s *Server) newOrder(w http.ResponseWriter, acct *account, req *jwsRequest) {
	s.newOrders++
	var p struct {
		Identifiers []struct{ Type, Value string } `json:"identifiers"`
	}
	if err := json.Unmarshal(req.payload, &p); err != nil || len(p.Identifiers) != 1 || p.Identifiers[0].Type != "dns" {
		problem(w, http.StatusBadRequest, "rejectedIdentifier", "one dns identifier per order")
		return
	}
	o := &order{url: s.id("order"), finalize: s.id("finalize"), acct: acct.url, domain: p.Identifiers[0].Value, status: "pending"}
	z := &authz{url: s.id("authz"), chal: s.id("chal"), token: randToken(), acct: acct.url, domain: o.domain, status: "pending", order: o}
	o.authz = z.url
	s.orders[o.url], s.orders[o.finalize], s.authzs[z.url], s.authzs[z.chal] = o, o, z, z
	w.Header().Set("Location", o.url)
	writeJSON(w, http.StatusCreated, o.json())
}

// accept validates the challenge at once, so a poll sees the result.
func (s *Server) accept(w http.ResponseWriter, acct *account, chalURL string) {
	z := s.authzs[chalURL]
	if z == nil || z.acct != acct.url {
		problem(w, http.StatusNotFound, "malformed", "no such challenge")
		return
	}
	if z.status == "pending" {
		s.validations++
		ok := !s.failValidation && s.fetch(z.domain, z.token) == z.token+"."+acct.thumb
		if ok {
			z.status, z.order.status = "valid", "ready"
		} else {
			z.status, z.order.status = "invalid", "invalid"
		}
	}
	writeJSON(w, http.StatusOK, z.challengeJSON())
}

// fetch does the HTTP-01 request; the lock is held, which is fine for a
// test CA.
func (s *Server) fetch(domain, token string) string {
	if s.validationAddr == "" {
		return ""
	}
	req, err := http.NewRequest(http.MethodGet, "http://"+s.validationAddr+"/.well-known/acme-challenge/"+token, nil)
	if err != nil {
		return ""
	}
	req.Host = domain
	c := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	return strings.TrimSpace(string(b))
}

func (s *Server) finalizeOrder(w http.ResponseWriter, acct *account, url string, req *jwsRequest) {
	o := s.orders[url]
	if o == nil || o.acct != acct.url || o.finalize != url {
		problem(w, http.StatusNotFound, "malformed", "no such order")
		return
	}
	if o.status != "ready" {
		problem(w, http.StatusForbidden, "orderNotReady", "order is "+o.status)
		return
	}
	var p struct {
		CSR string `json:"csr"`
	}
	if err := json.Unmarshal(req.payload, &p); err != nil {
		problem(w, http.StatusBadRequest, "malformed", "payload")
		return
	}
	der, err := base64.RawURLEncoding.DecodeString(p.CSR)
	if err != nil {
		problem(w, http.StatusBadRequest, "badCSR", "csr")
		return
	}
	csr, err := x509.ParseCertificateRequest(der)
	if err != nil || csr.CheckSignature() != nil || !slices.Equal(csr.DNSNames, []string{o.domain}) {
		problem(w, http.StatusBadRequest, "badCSR", "csr must name exactly the order domain")
		return
	}
	nb := s.now().Truncate(time.Second)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(int64(s.next + 100)), Subject: pkix.Name{CommonName: o.domain}, DNSNames: []string{o.domain},
		NotBefore: nb, NotAfter: nb.Add(s.lifetime),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leaf, err := x509.CreateCertificate(rand.Reader, tmpl, s.caCert, csr.PublicKey, s.caKey)
	if err != nil {
		problem(w, http.StatusInternalServerError, "serverInternal", err.Error())
		return
	}
	var b strings.Builder
	_ = pem.Encode(&b, &pem.Block{Type: "CERTIFICATE", Bytes: leaf})
	_ = pem.Encode(&b, &pem.Block{Type: "CERTIFICATE", Bytes: s.caCert.Raw})
	o.cert = s.id("cert")
	s.certs[o.cert] = b.String()
	o.status = "valid"
	s.issued++
	w.Header().Set("Location", o.url)
	writeJSON(w, http.StatusOK, o.json())
}

func (o *order) json() map[string]any {
	m := map[string]any{
		"status":         o.status,
		"identifiers":    []map[string]string{{"type": "dns", "value": o.domain}},
		"authorizations": []string{o.authz},
		"finalize":       o.finalize,
	}
	if o.cert != "" {
		m["certificate"] = o.cert
	}
	if o.status == "invalid" {
		m["error"] = map[string]any{"type": "urn:ietf:params:acme:error:unauthorized", "detail": "authorization failed"}
	}
	return m
}

func (z *authz) json() map[string]any {
	return map[string]any{
		"status":     z.status,
		"identifier": map[string]string{"type": "dns", "value": z.domain},
		"challenges": []any{z.challengeJSON()},
	}
}

func (z *authz) challengeJSON() map[string]any {
	m := map[string]any{"type": "http-01", "url": z.chal, "token": z.token, "status": z.status}
	if z.status == "invalid" {
		m["error"] = map[string]any{"type": "urn:ietf:params:acme:error:unauthorized", "detail": "the token did not match"}
	}
	return m
}

type jwsRequest struct {
	url, kid     string
	jwk          *ecdsa.PublicKey
	thumb        string
	payload      []byte
	signingInput []byte
	signature    []byte
}

func (s *Server) parseJWS(r *http.Request) (*jwsRequest, error) {
	var env struct {
		Protected string `json:"protected"`
		Payload   string `json:"payload"`
		Signature string `json:"signature"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&env); err != nil {
		return nil, fmt.Errorf("body is no JWS: %w", err)
	}
	ph, err := base64.RawURLEncoding.DecodeString(env.Protected)
	if err != nil {
		return nil, err
	}
	var h struct {
		Alg string          `json:"alg"`
		URL string          `json:"url"`
		KID string          `json:"kid"`
		JWK json.RawMessage `json:"jwk"`
	}
	if err := json.Unmarshal(ph, &h); err != nil {
		return nil, err
	}
	if h.Alg != "ES256" {
		return nil, fmt.Errorf("alg %q, want ES256", h.Alg)
	}
	payload, err := base64.RawURLEncoding.DecodeString(env.Payload)
	if err != nil {
		return nil, err
	}
	sig, err := base64.RawURLEncoding.DecodeString(env.Signature)
	if err != nil {
		return nil, err
	}
	req := &jwsRequest{url: h.URL, kid: h.KID, payload: payload, signature: sig, signingInput: []byte(env.Protected + "." + env.Payload)}
	if len(h.JWK) > 0 {
		var k struct{ Crv, Kty, X, Y string }
		if err := json.Unmarshal(h.JWK, &k); err != nil || k.Kty != "EC" || k.Crv != "P-256" {
			return nil, fmt.Errorf("jwk must be an EC P-256 key")
		}
		x, err1 := base64.RawURLEncoding.DecodeString(k.X)
		y, err2 := base64.RawURLEncoding.DecodeString(k.Y)
		if err1 != nil || err2 != nil || len(x) != 32 || len(y) != 32 {
			return nil, fmt.Errorf("jwk coordinates")
		}
		pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
		if err != nil {
			return nil, err
		}
		req.jwk = pub
		sum := sha256.Sum256([]byte(`{"crv":"P-256","kty":"EC","x":"` + k.X + `","y":"` + k.Y + `"}`))
		req.thumb = base64.RawURLEncoding.EncodeToString(sum[:])
	}
	return req, nil
}

func (a *account) verify(req *jwsRequest) bool { return verifySig(a.key, req) }

func verifySig(pub *ecdsa.PublicKey, req *jwsRequest) bool {
	if len(req.signature) != 64 {
		return false
	}
	sum := sha256.Sum256(req.signingInput)
	r, s := new(big.Int).SetBytes(req.signature[:32]), new(big.Int).SetBytes(req.signature[32:])
	return ecdsa.Verify(pub, sum[:], r, s)
}

func randToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, status int, typ, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "urn:ietf:params:acme:error:" + typ, "detail": detail, "status": status})
}
