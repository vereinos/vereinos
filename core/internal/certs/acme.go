package certs

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/acme"
)

// Limits of the connections to the CA (docs/konfiguration.md#ausgehende-verbindungen).
const (
	acmeDialTimeout    = 10 * time.Second
	acmeRequestTimeout = 30 * time.Second
	userAgent          = "vereinos-core"
)

// defaultHTTPClient talks to the CA: https only, with time limits, without
// HTTPS_PROXY and without following redirects.
func defaultHTTPClient() *http.Client {
	tr := &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: acmeDialTimeout}).DialContext,
		TLSHandshakeTimeout:   acmeDialTimeout,
		ResponseHeaderTimeout: acmeRequestTimeout,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConns:          4,
		ForceAttemptHTTP2:     true,
	}
	return &http.Client{
		Transport:     httpsOnly{tr},
		Timeout:       acmeRequestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

type httpsOnly struct{ next http.RoundTripper }

func (h httpsOnly) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" {
		return nil, errors.New("certs: the CA is only reached over https")
	}
	return h.next.RoundTrip(r)
}

// budgetError means an order was not sent: the budget frees at until.
type budgetError struct{ until time.Time }

func (e *budgetError) Error() string { return "certs: ACME budget used up" }

// storeError is a failure of the own database during an order; it says
// nothing about the host. afterCA is set when the CA was already asked
// (account registered, order created or certificate issued): trying again
// at once would register or order again.
type storeError struct {
	err     error
	afterCA bool
}

func (e *storeError) Error() string { return e.err.Error() }
func (e *storeError) Unwrap() error { return e.err }

// client returns the ACME client of directory dir with its account,
// registering one (without contact; the terms of service count as accepted
// with tls "acme") if there is none or the stored key does not decrypt.
func (m *Manager) client(ctx context.Context, dir string) (*acme.Client, error) {
	if c := m.clients[dir]; c != nil {
		return c, nil
	}
	c := &acme.Client{DirectoryURL: dir, HTTPClient: m.httpClient, UserAgent: userAgent}
	var uri string
	var sealed []byte
	err := m.st.DB().QueryRowContext(ctx, `SELECT account_uri, key_enc FROM acme_accounts WHERE directory_url = ?`, dir).Scan(&uri, &sealed)
	switch {
	case err == nil:
		key, err := openKey(m.accountAEAD, sealed, dir)
		if err == nil {
			c.Key, c.KID = key, acme.KeyID(uri)
			m.clients[dir] = c
			return c, nil
		}
		m.log.WarnContext(ctx, "tls: the ACME account key does not decrypt with core.key; creating a new account")
	case !errors.Is(err, sql.ErrNoRows):
		return nil, &storeError{err: fmt.Errorf("certs: account: %w", err)}
	}
	now := m.now()
	if err := m.budget(ctx, dir, "account", accountBudget, accountBudgetWindow, now); err != nil {
		return nil, err
	}
	if err := m.record(ctx, dir, "account", now); err != nil {
		return nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	c.Key = key
	acct, err := c.Register(ctx, &acme.Account{}, acme.AcceptTOS)
	switch {
	case errors.Is(err, acme.ErrAccountAlreadyExists):
		uri = string(c.KID)
	case err != nil:
		return nil, err
	default:
		uri = acct.URI
	}
	if uri == "" {
		return nil, errors.New("certs: the CA returned no account URL")
	}
	c.KID = acme.KeyID(uri)
	// The account exists at the CA from here on: keep it for this run even
	// if storing fails, so no second one is registered.
	m.clients[dir] = c
	enc, err := sealKey(m.accountAEAD, key, dir)
	if err == nil {
		_, err = m.st.DB().ExecContext(ctx, `INSERT INTO acme_accounts (directory_url, account_uri, key_enc, created_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (directory_url) DO UPDATE SET account_uri = excluded.account_uri, key_enc = excluded.key_enc, created_at = excluded.created_at`,
			dir, uri, enc, formatTime(m.now()))
	}
	if err != nil {
		return nil, &storeError{fmt.Errorf("certs: account: %w", err), true}
	}
	return c, nil
}

// obtain authorizes host at dir over HTTP-01 and, if finalize is set,
// orders a certificate (own P-256 key, one host per certificate) and
// stores it. Without finalize it is the staging trial.
func (m *Manager) obtain(ctx context.Context, dir, host string, finalize bool) error {
	// The budget before the CA is asked at all; with finalize the
	// certificate budget must have room as well, so no order is sent that
	// could not be finalised. The order counts once the account is there.
	now := m.now()
	if err := m.budget(ctx, dir, "order", orderBudget, orderBudgetWindow, now); err != nil {
		return err
	}
	if finalize {
		if err := m.budget(ctx, dir, "cert", certBudget, certBudgetWindow, now); err != nil {
			return err
		}
	}
	c, err := m.client(ctx, dir)
	if err != nil {
		return err
	}
	if err := m.record(ctx, dir, "order", m.now()); err != nil {
		return err
	}
	order, err := c.AuthorizeOrder(ctx, acme.DomainIDs(host))
	if err != nil {
		return err
	}
	for _, u := range order.AuthzURLs {
		if err := m.authorize(ctx, c, u, host); err != nil {
			return err
		}
	}
	if !finalize {
		return nil
	}
	order, err = c.WaitOrder(ctx, order.URI)
	if err != nil {
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: []string{host}}, key)
	if err != nil {
		return err
	}
	if err := m.record(ctx, dir, "cert", m.now()); err != nil {
		var se *storeError
		if errors.As(err, &se) {
			se.afterCA = true // the order is open at the CA
		}
		return err
	}
	chain, _, err := c.CreateOrderCert(ctx, order.FinalizeURL, csr, true)
	if err != nil {
		return err
	}
	cert, err := makeCert(host, chain, key)
	if err != nil {
		return fmt.Errorf("certs: the CA returned an unusable certificate: %w", err)
	}
	// Serve it in any case: it was issued and counts at the CA.
	m.setCert(host, cert)
	if err := m.storeCert(ctx, host, chain, key, cert); err != nil {
		return &storeError{err, true}
	}
	return nil
}

func (m *Manager) authorize(ctx context.Context, c *acme.Client, url, host string) error {
	z, err := c.GetAuthorization(ctx, url)
	if err != nil {
		return err
	}
	if z.Status == acme.StatusValid {
		return nil
	}
	var chal *acme.Challenge
	for _, ch := range z.Challenges {
		if ch.Type == "http-01" {
			chal = ch
		}
	}
	if chal == nil || strings.ContainsAny(chal.Token, "/\x00") {
		return errors.New("certs: the CA offers no usable http-01 challenge")
	}
	ka, err := c.HTTP01ChallengeResponse(chal.Token)
	if err != nil {
		return err
	}
	m.addToken(host, chal.Token, ka)
	defer m.removeToken(host, chal.Token)
	if _, err := c.Accept(ctx, chal); err != nil {
		return err
	}
	_, err = c.WaitAuthorization(ctx, z.URI)
	return err
}

// budget returns a *budgetError if dir has sent limit requests of kind
// within window before now.
func (m *Manager) budget(ctx context.Context, dir, kind string, limit int, window time.Duration, now time.Time) error {
	var n int
	var oldest sql.NullString
	if err := m.st.DB().QueryRowContext(ctx, `SELECT count(*), min(at) FROM acme_orders WHERE directory_url = ? AND kind = ? AND at > ?`,
		dir, kind, formatTime(now.Add(-window))).Scan(&n, &oldest); err != nil {
		return &storeError{err: fmt.Errorf("certs: budget: %w", err)}
	}
	if n < limit {
		return nil
	}
	t, err := fromNull(oldest)
	if err != nil {
		return &storeError{err: fmt.Errorf("certs: budget: %w", err)}
	}
	return &budgetError{until: t.Add(window + time.Second)}
}

func (m *Manager) record(ctx context.Context, dir, kind string, now time.Time) error {
	if _, err := m.st.DB().ExecContext(ctx, `INSERT INTO acme_orders (directory_url, kind, at) VALUES (?, ?, ?)`, dir, kind, formatTime(now)); err != nil {
		return &storeError{err: fmt.Errorf("certs: budget: %w", err)}
	}
	return nil
}

// storeCert replaces the certificate of host. The chain is public and
// stored as PEM, the key only encrypted.
func (m *Manager) storeCert(ctx context.Context, host string, chain [][]byte, key *ecdsa.PrivateKey, cert *tls.Certificate) error {
	enc, err := sealKey(m.certAEAD, key, host)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, der := range chain {
		_ = pem.Encode(&b, &pem.Block{Type: "CERTIFICATE", Bytes: der})
	}
	_, err = m.st.DB().ExecContext(ctx, `INSERT INTO tls_certs (host, chain_pem, key_enc, not_after, issued_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (host) DO UPDATE SET chain_pem = excluded.chain_pem, key_enc = excluded.key_enc, not_after = excluded.not_after, issued_at = excluded.issued_at`,
		host, b.String(), enc, formatTime(cert.Leaf.NotAfter), formatTime(cert.Leaf.NotBefore))
	if err != nil {
		return fmt.Errorf("certs: store certificate: %w", err)
	}
	return nil
}
