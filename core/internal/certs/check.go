package certs

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"
)

// Reason codes of Check and of the host status (docs/tls.md).
const (
	ReasonOK                = "ok"
	ReasonDNSMissing        = "dns_missing"
	ReasonDNSOtherHost      = "dns_other_host"
	ReasonPort80Unreachable = "port80_unreachable"
	ReasonTimeout           = "timeout"
	// ReasonBudget: the order was not sent, the budget of the account is
	// used up (10 orders per hour, 40 certificates per 7 days).
	ReasonBudget = "budget"
	// ReasonStagingFailed: the trial authorization at Let's Encrypt
	// staging failed.
	ReasonStagingFailed = "staging_failed"
	// ReasonACMEFailed: the order at the CA failed.
	ReasonACMEFailed = "acme_failed"
)

// challengePath is where HTTP-01 tokens are served (RFC 8555 §8.3).
const challengePath = "/.well-known/acme-challenge/"

// maxProbeBody bounds the answer read from port 80 during the self-test.
const maxProbeBody = 512

// Resolver looks up the addresses of a host; *net.Resolver is one.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Result is the outcome of Check.
type Result struct {
	// Reason is ReasonOK or the first problem found: ReasonDNSMissing,
	// ReasonDNSOtherHost, ReasonPort80Unreachable or ReasonTimeout.
	Reason string
}

// OK reports whether the check passed.
func (r Result) OK() bool { return r.Reason == ReasonOK }

// rank orders failures: the more telling one wins when several addresses
// fail differently.
var rank = map[string]int{ReasonOK: 0, ReasonTimeout: 1, ReasonPort80Unreachable: 2, ReasonDNSOtherHost: 3}

// Check tests whether a CA would reach this core for host over HTTP-01,
// without asking a CA: host must have A and/or AAAA records, and for every
// address GET http://<address>:80/.well-known/acme-challenge/<token> with
// Host: host must return the token the core just made up. That shows DNS
// points at this core and its port 80 listener answers. Redirects are not
// followed; the whole check is bounded by a time limit.
func (m *Manager) Check(ctx context.Context, host string) Result {
	host = normalize(host)
	ctx, cancel := context.WithTimeout(ctx, m.checkTimeout)
	defer cancel()
	addrs, err := m.resolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		if isTimeout(ctx, err) {
			return Result{ReasonTimeout}
		}
		return Result{ReasonDNSMissing}
	}
	for i, a := range addrs {
		addrs[i] = a.Unmap()
	}
	slices.SortFunc(addrs, func(a, b netip.Addr) int { return a.Compare(b) })
	addrs = slices.Compact(addrs)
	if len(addrs) == 0 {
		return Result{ReasonDNSMissing}
	}
	token, content := randomToken(), randomToken()
	m.addToken(host, token, content)
	defer m.removeToken(host, token)
	worst := ReasonOK
	for _, a := range addrs {
		if r := m.probe(ctx, a, host, token, content); rank[r] > rank[worst] {
			worst = r
		}
	}
	return Result{worst}
}

func (m *Manager) probe(ctx context.Context, addr netip.Addr, host, token, content string) string {
	target := net.JoinHostPort(addr.String(), m.port)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return m.dial(ctx, network, target)
			},
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+target+challengePath+token, nil)
	if err != nil {
		return ReasonPort80Unreachable
	}
	req.Host = host
	resp, err := client.Do(req)
	if err != nil {
		if isTimeout(ctx, err) {
			return ReasonTimeout
		}
		return ReasonPort80Unreachable
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProbeBody))
	if err != nil {
		if isTimeout(ctx, err) {
			return ReasonTimeout
		}
		return ReasonPort80Unreachable
	}
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != content {
		// Something answers on port 80 of that address, but not this core.
		return ReasonDNSOtherHost
	}
	return ReasonOK
}

func isTimeout(ctx context.Context, err error) bool {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails; crashes the program if the OS has no randomness
	return base64.RawURLEncoding.EncodeToString(b)
}

// normalize lowercases a host name and drops a trailing dot.
func normalize(host string) string {
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

// defaultCheckTimeout bounds one Check.
const defaultCheckTimeout = 15 * time.Second
