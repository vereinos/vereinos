package mcp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/oidc"
)

// Limits of the client ID metadata documents (CIMD).
const (
	fetchTimeout    = 5 * time.Second
	maxDocument     = 5 << 10
	maxClientIDLen  = 2048
	maxClientName   = 100
	maxRedirectURIs = 10
	cimdPort        = "443"
)

var (
	// errClient wraps every reason a client ID or its document is refused.
	errClient = errors.New("mcp: client metadata refused")
	// errBlockedAddress: the dialer refused the resolved address.
	errBlockedAddress = errors.New("mcp: address not allowed")
)

// client is a client as its metadata document describes it.
type client struct {
	ID           string
	Name         string
	RedirectURIs []string
}

// fetcher fetches metadata documents. Tests swap its HTTP client and the
// port for an httptest server; the core always uses newFetcher.
type fetcher struct {
	client *http.Client
	// port the client ID URL must have; "" allows any (tests only).
	port string
}

// newFetcher returns the fetcher of the core: https on port 443 only, no
// proxy, no redirects, and a dialer that connects to public addresses
// only. The address is checked after name resolution, at the moment of
// connecting, so DNS rebinding cannot lead it into the local network.
func newFetcher() *fetcher {
	d := &net.Dialer{Timeout: fetchTimeout, Control: checkDial}
	tr := &http.Transport{
		Proxy:                  nil,
		DialContext:            d.DialContext,
		TLSHandshakeTimeout:    fetchTimeout,
		ResponseHeaderTimeout:  fetchTimeout,
		MaxResponseHeaderBytes: 16 << 10,
		DisableKeepAlives:      true,
		ForceAttemptHTTP2:      true,
	}
	return &fetcher{client: &http.Client{Transport: tr, Timeout: fetchTimeout, CheckRedirect: refuseRedirect}, port: cimdPort}
}

func refuseRedirect(*http.Request, []*http.Request) error {
	return fmt.Errorf("%w: redirect", errClient)
}

// checkDial is the Control of the dialer: TCP to port 443 of a public
// unicast address only.
func checkDial(network, address string, _ syscall.RawConn) error {
	if network != "tcp4" && network != "tcp6" {
		return fmt.Errorf("%w: network %s", errBlockedAddress, network)
	}
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %w", errBlockedAddress, err)
	}
	if ap.Port() != 443 || !publicAddr(ap.Addr()) {
		return errBlockedAddress
	}
	return nil
}

// nonPublic are the ranges beside private, loopback and link-local that
// are no address on the internet (RFC 6890 and successors).
var nonPublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
}

// publicAddr reports whether a is a global unicast address outside the
// private and special ranges.
func publicAddr(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range nonPublic {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// checkClientID accepts an https URL with a path, without user info,
// query or fragment, on port (empty: any). The host must be ASCII: the
// consent page shows it as the proof of who asks, and a Unicode host could
// imitate another one (IDN homograph, a Cyrillic "а" for a Latin "a").
// Punycode (xn--) is ASCII and stays allowed; it looks nothing like the
// name it encodes. The host must also fit DNS (at most 253 bytes, labels
// of at most 63), so the consent page can show it in full.
func checkClientID(raw, port string) (*url.URL, error) {
	if raw == "" || len(raw) > maxClientIDLen {
		return nil, fmt.Errorf("%w: client_id length", errClient)
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return nil, fmt.Errorf("%w: client_id is no URL", errClient)
	case u.Scheme != "https" || u.Host == "" || u.Opaque != "":
		return nil, fmt.Errorf("%w: client_id must be an https URL", errClient)
	case u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Contains(raw, "#"):
		return nil, fmt.Errorf("%w: client_id with user info, query or fragment", errClient)
	case u.Path == "" || u.Path == "/":
		return nil, fmt.Errorf("%w: client_id without path", errClient)
	case port != "" && u.Port() != "" && u.Port() != port:
		return nil, fmt.Errorf("%w: client_id port", errClient)
	case !asciiHost(u.Hostname()):
		return nil, fmt.Errorf("%w: client_id host not ASCII", errClient)
	case !dnsLength(u.Hostname()):
		return nil, fmt.Errorf("%w: client_id host too long", errClient)
	}
	return u, nil
}

func asciiHost(h string) bool {
	for i := range len(h) {
		if h[i] <= ' ' || h[i] >= 0x7f {
			return false
		}
	}
	return h != ""
}

func dnsLength(h string) bool {
	if len(h) > 253 {
		return false
	}
	for label := range strings.SplitSeq(h, ".") {
		if len(label) > 63 {
			return false
		}
	}
	return true
}

// document is what the gateway reads of a metadata document.
type document struct {
	ClientID                string   `json:"client_id"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// get fetches and checks the document of clientID.
func (f *fetcher) get(ctx context.Context, clientID string) (client, error) {
	u, err := checkClientID(clientID, f.port)
	if err != nil {
		return client{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return client{}, fmt.Errorf("%w: %w", errClient, err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := f.client.Do(req)
	if err != nil {
		return client{}, fmt.Errorf("%w: fetch: %w", errClient, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return client{}, fmt.Errorf("%w: status %d", errClient, resp.StatusCode)
	}
	if mt, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type")); err != nil || (mt != "application/json" && !strings.HasSuffix(mt, "+json")) {
		return client{}, fmt.Errorf("%w: content type", errClient)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDocument+1))
	if err != nil {
		return client{}, fmt.Errorf("%w: read: %w", errClient, err)
	}
	if len(body) > maxDocument {
		return client{}, fmt.Errorf("%w: document larger than %d bytes", errClient, maxDocument)
	}
	var doc document
	if err := json.Unmarshal(body, &doc); err != nil {
		return client{}, fmt.Errorf("%w: document is no JSON object", errClient)
	}
	return checkDocument(clientID, doc)
}

// checkDocument applies the rules of CIMD: the document names exactly the
// URL it came from, a public client, and redirect URIs the core accepts.
func checkDocument(clientID string, doc document) (client, error) {
	if doc.ClientID != clientID {
		return client{}, fmt.Errorf("%w: client_id in the document differs", errClient)
	}
	if m := doc.TokenEndpointAuthMethod; m != "" && m != "none" {
		return client{}, fmt.Errorf("%w: only public clients (token_endpoint_auth_method none)", errClient)
	}
	if len(doc.RedirectURIs) == 0 || len(doc.RedirectURIs) > maxRedirectURIs {
		return client{}, fmt.Errorf("%w: 1–%d redirect_uris", errClient, maxRedirectURIs)
	}
	for _, r := range doc.RedirectURIs {
		if err := oidc.CheckRedirectURI(r); err != nil {
			return client{}, fmt.Errorf("%w: %w", errClient, err)
		}
	}
	return client{ID: clientID, Name: cleanName(doc.ClientName), RedirectURIs: doc.RedirectURIs}, nil
}

// cleanName drops control and format characters (no bidi tricks on the
// consent page) and cuts the name to maxClientName characters.
func cleanName(s string) string {
	if !utf8.ValidString(s) {
		return ""
	}
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			continue
		}
		if n == maxClientName {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// client returns the client of clientID from the cache or, if it has none
// that is still valid, fetches the document and caches it for 24 hours.
func (s *Service) client(ctx context.Context, clientID string) (client, error) {
	if _, err := checkClientID(clientID, s.fetch.port); err != nil {
		return client{}, err
	}
	now := s.now()
	var c client
	var uris string
	err := s.db.QueryRowContext(ctx, `SELECT name, redirect_uris FROM mcp_clients WHERE client_id = ? AND expires_at > ?`,
		clientID, formatTime(now)).Scan(&c.Name, &uris)
	if err == nil {
		c.ID = clientID
		if err := json.Unmarshal([]byte(uris), &c.RedirectURIs); err != nil {
			return client{}, fmt.Errorf("mcp: cached client: %w", err)
		}
		return c, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return client{}, fmt.Errorf("mcp: cached client: %w", err)
	}
	c, err = s.fetch.get(ctx, clientID)
	if err != nil {
		return client{}, err
	}
	b, err := json.Marshal(c.RedirectURIs)
	if err != nil {
		return client{}, err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO mcp_clients (client_id, name, redirect_uris, fetched_at, expires_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (client_id) DO UPDATE SET name = excluded.name, redirect_uris = excluded.redirect_uris,
			fetched_at = excluded.fetched_at, expires_at = excluded.expires_at`,
		clientID, c.Name, string(b), formatTime(now), formatTime(now.Add(ClientCacheTTL))); err != nil {
		return client{}, fmt.Errorf("mcp: cache client: %w", err)
	}
	return c, nil
}
