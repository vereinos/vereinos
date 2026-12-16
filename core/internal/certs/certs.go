// Package certs orders and renews the TLS certificates of the core host
// and the module hosts itself, over ACME with HTTP-01 (docs/tls.md).
//
// The Manager never orders during a TLS handshake: GetCertificate serves
// only certificates held in memory for hosts from the host list. A
// self-test (Check), a trial authorization at Let's Encrypt staging, a
// backoff and a budget stored in SQLite keep failed attempts at the CA
// rare, also across restarts. Private keys lie in the database only
// encrypted with a key derived from core.key.
package certs

import (
	"context"
	"crypto"
	"crypto/cipher"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/acme"

	"github.com/vereinos/vereinos/core/internal/store"
)

// Host states.
const (
	statePending = "pending"
	stateValid   = "valid"
	statePaused  = "paused"
)

// Timing of the loop (docs/tls.md).
const (
	tickInterval    = time.Minute
	syncInterval    = 5 * time.Minute
	renewInterval   = 12 * time.Hour
	renewJitter     = time.Hour
	defaultOrderTTL = 3 * time.Minute
	// acmePauseAfter failed attempts at the CA in a row pause a host.
	acmePauseAfter = 3
)

// checkDelays are the waits after 1, 2, 3, … failed self-tests; the last
// repeats. The CA is not asked.
var checkDelays = []time.Duration{5 * time.Minute, 15 * time.Minute, time.Hour}

// acmeDelays are the waits after 1 and 2 failed attempts at the CA; the
// third pauses the host.
var acmeDelays = []time.Duration{time.Hour, 6 * time.Hour}

// Budget of an ACME account, well below the limits of Let's Encrypt
// (300 new orders per 3 hours, 50 certificates per registered domain per
// 7 days, 10 accounts per IP address per 3 hours).
const (
	orderBudget         = 10
	orderBudgetWindow   = time.Hour
	certBudget          = 40
	certBudgetWindow    = 7 * 24 * time.Hour
	accountBudget       = 3
	accountBudgetWindow = 3 * time.Hour
)

// storeHold is the least wait after the own database failed once the CA
// was asked; holdPaused stands in for a pause that could not be stored.
const (
	storeHold  = time.Hour
	holdPaused = 24 * time.Hour
)

// Options configures New.
type Options struct {
	Store *store.Store
	// Key is the core key (core.key); the keys of accounts and
	// certificates are encrypted with keys derived from it.
	Key []byte
	// DirectoryURL is the ACME directory certificates come from.
	DirectoryURL string
	// StagingURL, if set and different from DirectoryURL, is where a
	// trial authorization runs before the first order of a host.
	StagingURL string
	// Hosts returns the host names to serve (ingress.Hosts).
	Hosts func(context.Context) ([]string, error)

	// Resolver looks up hosts in Check; nil means net.DefaultResolver.
	Resolver Resolver
	// Dial connects to <address>:<port> in Check; nil means a net.Dialer.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// CheckPort is the port Check probes; "" means 80, where CAs validate.
	CheckPort string
	// HTTPClient talks to the CA; nil means an https-only client with
	// time limits that ignores HTTPS_PROXY and follows no redirects.
	HTTPClient *http.Client
	// Now is the clock; nil means time.Now.
	Now    func() time.Time
	Logger *slog.Logger
	// CheckTimeout and OrderTimeout bound one Check and one order; zero
	// takes the defaults.
	CheckTimeout time.Duration
	OrderTimeout time.Duration
}

// Manager keeps the certificates of the hosts. GetCertificate and the
// handler of HTTPHandler are safe for concurrent use; Sync, Tick and Run
// belong to one goroutine.
type Manager struct {
	st           *store.Store
	dir, staging string
	hosts        func(context.Context) ([]string, error)
	resolver     Resolver
	dial         func(ctx context.Context, network, addr string) (net.Conn, error)
	port         string
	httpClient   *http.Client
	now          func() time.Time
	log          *slog.Logger
	accountAEAD  cipher.AEAD
	certAEAD     cipher.AEAD
	checkTimeout time.Duration
	orderTimeout time.Duration

	mu     sync.RWMutex
	known  map[string]bool
	certs  map[string]*tls.Certificate
	tokens map[string]string // host + "\x00" + token → content

	// Loop state, only touched by the goroutine of Tick.
	nextSync, nextRenew time.Time
	clients             map[string]*acme.Client
	// hold keeps hosts from being attempted before a time when their row
	// could not be saved, so a broken database does not turn the backoff
	// into an attempt every minute.
	hold map[string]time.Time
}

// New returns a Manager; it does no I/O until Sync or Tick.
func New(opts Options) (*Manager, error) {
	if opts.Store == nil || opts.Hosts == nil || opts.DirectoryURL == "" {
		return nil, errors.New("certs: store, hosts and directory URL are required")
	}
	accountAEAD, err := newCipher(opts.Key, accountKeyInfo)
	if err != nil {
		return nil, err
	}
	certAEAD, err := newCipher(opts.Key, certKeyInfo)
	if err != nil {
		return nil, err
	}
	m := &Manager{
		st: opts.Store, dir: opts.DirectoryURL, hosts: opts.Hosts,
		resolver: opts.Resolver, dial: opts.Dial, port: opts.CheckPort,
		httpClient: opts.HTTPClient, now: opts.Now, log: opts.Logger,
		accountAEAD: accountAEAD, certAEAD: certAEAD,
		checkTimeout: orDefault(opts.CheckTimeout, defaultCheckTimeout),
		orderTimeout: orDefault(opts.OrderTimeout, defaultOrderTTL),
		known:        map[string]bool{}, certs: map[string]*tls.Certificate{}, tokens: map[string]string{},
		clients: map[string]*acme.Client{}, hold: map[string]time.Time{},
	}
	if opts.StagingURL != opts.DirectoryURL {
		m.staging = opts.StagingURL
	}
	if m.resolver == nil {
		m.resolver = net.DefaultResolver
	}
	if m.dial == nil {
		m.dial = (&net.Dialer{Timeout: 5 * time.Second}).DialContext
	}
	if m.port == "" {
		m.port = "80"
	}
	if m.httpClient == nil {
		m.httpClient = defaultHTTPClient()
	}
	if m.now == nil {
		m.now = time.Now
	}
	if m.log == nil {
		m.log = slog.Default()
	}
	return m, nil
}

func orDefault(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

// Run syncs, renews and orders until ctx ends (see Tick).
func (m *Manager) Run(ctx context.Context) {
	t := time.NewTimer(0)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		m.Tick(ctx)
		t.Reset(tickInterval)
	}
}

// Tick does what is due: read the host list (at the first tick and every
// 5 minutes), look for certificates to renew (at the first tick and every
// 12 hours with a random offset of up to an hour) and attempt every host
// whose next attempt has come.
func (m *Manager) Tick(ctx context.Context) {
	now := m.now()
	if !now.Before(m.nextSync) {
		if err := m.Sync(ctx); err != nil && ctx.Err() == nil {
			m.log.ErrorContext(ctx, "tls: reading the hosts failed", "err", err)
		}
		m.nextSync = now.Add(syncInterval)
	}
	if !now.Before(m.nextRenew) {
		if err := m.markRenewals(ctx, now); err != nil && ctx.Err() == nil {
			m.log.ErrorContext(ctx, "tls: renewal check failed", "err", err)
		}
		m.nextRenew = now.Add(renewInterval + rand.N(renewJitter))
	}
	if err := m.processDue(ctx); err != nil && ctx.Err() == nil {
		m.log.ErrorContext(ctx, "tls: attempts failed", "err", err)
	}
}

// Sync reads the host list, adds new hosts as pending, deletes the rows of
// hosts no longer listed (their address never comes back) and loads the
// stored certificates not yet in memory (all of them at the first call;
// later the manager keeps memory up to date itself). A certificate whose
// key does not decrypt (core.key was replaced) is dropped with a warning
// and ordered anew.
func (m *Manager) Sync(ctx context.Context) error {
	list, err := m.hosts(ctx)
	if err != nil {
		return err
	}
	now := m.now()
	known := make(map[string]bool, len(list))
	for _, h := range list {
		known[normalize(h)] = true
	}
	err = m.st.Tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT host FROM tls_hosts`)
		if err != nil {
			return err
		}
		have := map[string]bool{}
		for rows.Next() {
			var h string
			if err := rows.Scan(&h); err != nil {
				rows.Close()
				return err
			}
			have[h] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for h := range have {
			if !known[h] {
				if _, err := tx.ExecContext(ctx, `DELETE FROM tls_hosts WHERE host = ?`, h); err != nil {
					return err
				}
			}
		}
		for h := range known {
			if !have[h] {
				if _, err := tx.ExecContext(ctx, `INSERT INTO tls_hosts (host, state, next_attempt) VALUES (?, ?, ?)`, h, statePending, formatTime(now)); err != nil {
					return err
				}
			}
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM acme_orders WHERE at <= ?`, formatTime(now.Add(-certBudgetWindow)))
		return err
	})
	if err != nil {
		return fmt.Errorf("certs: sync: %w", err)
	}
	for h := range m.hold {
		if !known[h] {
			delete(m.hold, h)
		}
	}
	loaded, err := m.loadCerts(ctx, now, known)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.known, m.certs = known, loaded
	m.mu.Unlock()
	return nil
}

// loadCerts returns the certificates in memory of the hosts in known plus
// the stored ones not yet in memory; only those are decrypted and parsed.
func (m *Manager) loadCerts(ctx context.Context, now time.Time, known map[string]bool) (map[string]*tls.Certificate, error) {
	out := map[string]*tls.Certificate{}
	m.mu.RLock()
	for h, c := range m.certs {
		if known[h] {
			out[h] = c
		}
	}
	m.mu.RUnlock()
	rows, err := m.st.DB().QueryContext(ctx, `SELECT host, chain_pem, key_enc FROM tls_certs`)
	if err != nil {
		return nil, fmt.Errorf("certs: load: %w", err)
	}
	type stored struct {
		host, chain string
		sealed      []byte
	}
	var all []stored
	for rows.Next() {
		var s stored
		if err := rows.Scan(&s.host, &s.chain, &s.sealed); err != nil {
			rows.Close()
			return nil, fmt.Errorf("certs: load: %w", err)
		}
		if out[s.host] == nil {
			all = append(all, s)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("certs: load: %w", err)
	}
	for _, s := range all {
		c, err := m.parseStored(s.host, s.chain, s.sealed)
		if err == nil {
			out[s.host] = c
			continue
		}
		m.log.WarnContext(ctx, "tls: the stored certificate key does not decrypt with core.key (or the certificate is damaged); ordering a new certificate", "host", s.host)
		err = m.st.Tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, `DELETE FROM tls_certs WHERE host = ?`, s.host); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `UPDATE tls_hosts SET state = ?, reason = '', acme_failures = 0, check_failures = 0, next_attempt = ? WHERE host = ?`,
				statePending, formatTime(now), s.host)
			return err
		})
		if err != nil {
			return nil, fmt.Errorf("certs: load: %w", err)
		}
	}
	return out, nil
}

func (m *Manager) parseStored(host, chainPEM string, sealed []byte) (*tls.Certificate, error) {
	key, err := openKey(m.certAEAD, sealed, host)
	if err != nil {
		return nil, err
	}
	var chain [][]byte
	rest := []byte(chainPEM)
	for {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			break
		}
		chain = append(chain, b.Bytes)
	}
	return makeCert(host, chain, key)
}

// makeCert checks that the leaf of chain is for host and fits key.
func makeCert(host string, chain [][]byte, key any) (*tls.Certificate, error) {
	if len(chain) == 0 {
		return nil, errors.New("empty certificate chain")
	}
	leaf, err := x509.ParseCertificate(chain[0])
	if err != nil {
		return nil, err
	}
	if err := leaf.VerifyHostname(host); err != nil {
		return nil, err
	}
	pub, ok := leaf.PublicKey.(interface{ Equal(crypto.PublicKey) bool })
	signer, ok2 := key.(crypto.Signer)
	if !ok || !ok2 || !pub.Equal(signer.Public()) {
		return nil, errors.New("certificate does not fit its key")
	}
	return &tls.Certificate{Certificate: chain, PrivateKey: key, Leaf: leaf}, nil
}

// markRenewals makes every valid host due whose certificate has less than
// a third of its lifetime left. No staging trial runs for them.
func (m *Manager) markRenewals(ctx context.Context, now time.Time) error {
	m.mu.RLock()
	var due []string
	for h, c := range m.certs {
		if m.known[h] && renewalDue(c.Leaf.NotBefore, c.Leaf.NotAfter, now) {
			due = append(due, h)
		}
	}
	m.mu.RUnlock()
	for _, h := range due {
		if _, err := m.st.DB().ExecContext(ctx, `UPDATE tls_hosts SET next_attempt = ? WHERE host = ? AND state = ? AND next_attempt IS NULL`,
			formatTime(now), h, stateValid); err != nil {
			return fmt.Errorf("certs: renewal: %w", err)
		}
	}
	return nil
}

// processDue attempts every host that is not paused and whose next attempt
// has come, oldest first.
func (m *Manager) processDue(ctx context.Context) error {
	now := m.now()
	rows, err := m.st.DB().QueryContext(ctx, `SELECT `+hostColumns+` FROM tls_hosts
		WHERE state != ? AND next_attempt IS NOT NULL AND next_attempt <= ? ORDER BY next_attempt, host`, statePaused, formatTime(now))
	if err != nil {
		return fmt.Errorf("certs: due hosts: %w", err)
	}
	var due []hostRow
	for rows.Next() {
		h, err := scanHost(rows)
		if err != nil {
			rows.Close()
			return fmt.Errorf("certs: due hosts: %w", err)
		}
		due = append(due, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("certs: due hosts: %w", err)
	}
	for _, h := range due {
		if ctx.Err() != nil {
			return nil
		}
		m.mu.RLock()
		known := m.known[h.host]
		m.mu.RUnlock()
		if !known || now.Before(m.hold[h.host]) {
			continue
		}
		if err := m.attempt(ctx, h); err != nil {
			return err
		}
	}
	return nil
}

// attempt runs the self-test and, if it passes, the staging trial (only
// for a host without a valid certificate) and the order. Only a store
// error is returned; the outcome lands in the row of the host.
func (m *Manager) attempt(ctx context.Context, h hostRow) error {
	now := m.now()
	m.mu.RLock()
	c := m.certs[h.host]
	m.mu.RUnlock()
	hasCert := c != nil && now.Before(c.Leaf.NotAfter)
	if hasCert && !renewalDue(c.Leaf.NotBefore, c.Leaf.NotAfter, now) {
		// The certificate in memory is good (e.g. its row could not be
		// saved before): ordering again would only spend the limits of
		// the CA. The row catches up.
		h.state, h.reason, h.checkFailures, h.acmeFailures, h.next = stateValid, ReasonOK, 0, 0, time.Time{}
		return m.finish(ctx, h, slog.LevelInfo, "tls: certificate in memory is valid, nothing ordered")
	}
	h.last = now
	if r := m.Check(ctx, h.host); !r.OK() {
		if ctx.Err() != nil {
			return nil
		}
		h.checkFailures++
		h.reason = r.Reason
		h.next = now.Add(checkDelays[min(h.checkFailures, len(checkDelays))-1])
		return m.finish(ctx, h, slog.LevelWarn, "tls: self-test failed, the CA is not asked")
	}
	h.checkFailures = 0
	octx, cancel := context.WithTimeout(ctx, m.orderTimeout)
	defer cancel()
	if m.staging != "" && !hasCert {
		if err := m.obtain(octx, m.staging, h.host, false); err != nil {
			return m.failed(ctx, h, err, ReasonStagingFailed)
		}
	}
	if err := m.obtain(octx, m.dir, h.host, true); err != nil {
		return m.failed(ctx, h, err, ReasonACMEFailed)
	}
	h.state, h.reason, h.acmeFailures, h.next = stateValid, ReasonOK, 0, time.Time{}
	return m.finish(ctx, h, slog.LevelInfo, "tls: certificate issued")
}

// failed records a failed order: a used up budget waits until it frees,
// anything else counts as failure at the CA (backoff, pause after the
// third in a row).
func (m *Manager) failed(ctx context.Context, h hostRow, err error, reason string) error {
	if ctx.Err() != nil {
		return nil // shutting down: no verdict on the host
	}
	now := m.now()
	var be *budgetError
	if errors.As(err, &be) {
		h.reason, h.next = ReasonBudget, be.until
		return m.finish(ctx, h, slog.LevelWarn, "tls: budget of the ACME account used up, order not sent")
	}
	var se *storeError
	if errors.As(err, &se) && !se.afterCA {
		return se.err
	}
	if se != nil {
		// The CA has registered or issued, but core.db could not keep it.
		// Count it like a failure at the CA (1 h, 6 h, then paused), so
		// the core does not register or order again every minute.
		m.log.ErrorContext(ctx, "tls: storing after ordering failed", "host", h.host, "err", se.err)
		reason = ReasonStoreFailed
	}
	h.reason = reason
	h.acmeFailures++
	if h.acmeFailures >= acmePauseAfter {
		h.state, h.next = statePaused, time.Time{}
		return m.finish(ctx, h, slog.LevelWarn, "tls: ordering failed three times in a row; paused until `vos-core tls retry`")
	}
	h.next = now.Add(acmeDelays[h.acmeFailures-1])
	if d, ok := acme.RateLimit(err); ok && now.Add(d).After(h.next) {
		h.next = now.Add(d)
	}
	return m.finish(ctx, h, slog.LevelWarn, "tls: ordering failed")
}

// finish stores h and logs host, state and reason only: no addresses,
// paths, tokens or error texts of the CA (they can carry addresses).
// If the row cannot be saved, the host is held in memory until its next
// attempt, at least storeHold (holdPaused for a pause).
func (m *Manager) finish(ctx context.Context, h hostRow, level slog.Level, msg string) error {
	m.log.Log(ctx, level, msg, "host", h.host, "state", h.state, "reason", h.reason)
	if err := saveHost(ctx, m.st.DB(), h); err != nil {
		now := m.now()
		until := now.Add(storeHold)
		if h.next.After(until) {
			until = h.next
		}
		if h.state == statePaused {
			until = now.Add(holdPaused)
		}
		m.hold[h.host] = until
		return fmt.Errorf("certs: save host: %w", err)
	}
	delete(m.hold, h.host)
	return nil
}

func (m *Manager) setCert(host string, c *tls.Certificate) {
	m.mu.Lock()
	m.certs[host] = c
	m.mu.Unlock()
}

// errNoCertificate fails the handshake for an unknown name or a host
// without certificate yet.
var errNoCertificate = errors.New("certs: no certificate for this server name")

// GetCertificate serves the certificate of the SNI name from memory, for
// tls.Config. It never orders: for unknown names and hosts whose
// certificate is still pending the handshake fails.
func (m *Manager) GetCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	name := normalize(hello.ServerName)
	m.mu.RLock()
	known, c := m.known[name], m.certs[name]
	m.mu.RUnlock()
	if !known || c == nil || !m.now().Before(c.Leaf.NotAfter) {
		return nil, errNoCertificate
	}
	return c, nil
}

func (m *Manager) addToken(host, token, content string) {
	m.mu.Lock()
	m.tokens[host+"\x00"+token] = content
	m.mu.Unlock()
}

func (m *Manager) removeToken(host, token string) {
	m.mu.Lock()
	delete(m.tokens, host+"\x00"+token)
	m.mu.Unlock()
}

// HTTPHandler is the handler of the port 80 listener. Under
// /.well-known/acme-challenge/ it answers only open tokens (of the CA or
// of the self-test) of their host; everything else on a known host gets a
// 308 to https://<host><request URI>, an unknown host a plain 404. It
// serves no content.
func (m *Manager) HTTPHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := hostOnly(r.Host)
		if token, ok := strings.CutPrefix(r.URL.Path, challengePath); ok {
			m.mu.RLock()
			content, open := m.tokens[host+"\x00"+token]
			m.mu.RUnlock()
			if !open || token == "" {
				notFound(w)
				return
			}
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(content))
			return
		}
		m.mu.RLock()
		known := m.known[host]
		m.mu.RUnlock()
		if !known {
			notFound(w)
			return
		}
		w.Header().Set("Location", "https://"+host+r.URL.RequestURI())
		w.WriteHeader(http.StatusPermanentRedirect)
	})
}

func notFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte("404 not found\n"))
}

// hostOnly returns the normalised host of a Host header, without port.
func hostOnly(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		hostport = h
	}
	return normalize(hostport)
}
