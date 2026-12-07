package modules

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// Results of a fetch of the catalog of a publisher, the only thing the
// core keeps of it (module_publishers.last_fetch_result).
const (
	FetchOK               = "ok"
	FetchUnchanged        = "unchanged"
	FetchUnreachable      = "unreachable"
	FetchTooLarge         = "too_large"
	FetchInvalidSignature = "invalid_signature"
	FetchInvalidCatalog   = "invalid_catalog"
)

const (
	// FetchUserAgent names the core to the publisher: no club, no version.
	FetchUserAgent = "VereinOS-Katalog/1"
	// fetchTimeout bounds one request, connecting and the body included.
	fetchTimeout = 30 * time.Second
	// maxRedirects is how many redirects a fetch follows, only to https.
	maxRedirects = 3
	// maxCatalogFetch and maxSignatureFetch are the limits of the
	// supervisor for a catalog and its signature.
	maxCatalogFetch   = 1 << 20
	maxSignatureFetch = 16 << 10
	// MaxPublisherURL bounds the address of a catalog.
	MaxPublisherURL = 512
)

// errRefusedAddress is a connection to loopback, link-local or another
// address that is no destination on the network.
var errRefusedAddress = errors.New("modules: the address of the catalog is not allowed")

// CheckCatalogURL reports whether raw may be the address of a catalog:
// https only, with a host, without user data, query or fragment (the
// signature is at raw + ".sig"), at most MaxPublisherURL characters.
func CheckCatalogURL(raw string) bool {
	if len(raw) > MaxPublisherURL || strings.ContainsAny(raw, " \t\r\n") {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.Hostname() != "" && u.User == nil &&
		u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && !strings.Contains(raw, "#") && u.Opaque == ""
}

// Networks a catalog is never fetched from besides those netip names:
// shared address space of carriers (CGNAT) and NAT64, which may translate
// to any IPv4 address, loopback and link-local as well.
var (
	cgnat = netip.MustParsePrefix("100.64.0.0/10")
	nat64 = netip.MustParsePrefix("64:ff9b::/96")
)

// refusedIP reports whether the core never connects to ip for a catalog:
// loopback, link-local (also the cloud metadata address), private networks
// (RFC 1918, IPv6 ULA), CGNAT, NAT64, unspecified and multicast. A catalog
// is public; this keeps the fetch from probing the network of the server.
func refusedIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsPrivate() || cgnat.Contains(ip) || nat64.Contains(ip)
}

// catalogFetcher fetches catalogs of publishers over https.
type catalogFetcher struct {
	hc *http.Client
}

// newCatalogFetcher returns a fetcher with its own client: no proxy from
// the environment, no cookie jar, TLS 1.2 or newer with roots (nil: those
// of the system), at most maxRedirects redirects to https. allowLoopback
// is for tests against httptest only.
func newCatalogFetcher(roots *x509.CertPool, allowLoopback bool) *catalogFetcher {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		// Checked on the address resolved, for every connection: a name
		// that points to loopback is refused as well.
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil {
				return errRefusedAddress
			}
			if refusedIP(ap.Addr()) && !(allowLoopback && ap.Addr().Unmap().IsLoopback()) {
				return errRefusedAddress
			}
			return nil
		},
	}
	tr := &http.Transport{
		Proxy:                  nil,
		DialContext:            dialer.DialContext,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots},
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  fetchTimeout,
		MaxResponseHeaderBytes: 16 << 10,
		MaxIdleConns:           2,
		IdleConnTimeout:        30 * time.Second,
	}
	return &catalogFetcher{hc: &http.Client{
		Transport: tr,
		Timeout:   fetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return errors.New("modules: too many redirects")
			}
			if req.URL.Scheme != "https" || req.URL.User != nil {
				return errors.New("modules: redirect away from https")
			}
			return nil
		},
	}}
}

// fetch gets the catalog at u and its signature at u + ".sig". code is ""
// when both arrived within the limits, else FetchUnreachable or
// FetchTooLarge. Nothing of the content goes into an error.
func (f *catalogFetcher) fetch(ctx context.Context, u string) (raw, sig []byte, code string) {
	if !CheckCatalogURL(u) {
		return nil, nil, FetchUnreachable
	}
	raw, code = f.get(ctx, u, maxCatalogFetch)
	if code != "" {
		return nil, nil, code
	}
	sig, code = f.get(ctx, u+".sig", maxSignatureFetch)
	if code != "" {
		return nil, nil, code
	}
	return raw, sig, ""
}

func (f *catalogFetcher) get(ctx context.Context, u string, limit int64) ([]byte, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, FetchUnreachable
	}
	req.Header.Set("User-Agent", FetchUserAgent)
	resp, err := f.hc.Do(req)
	if err != nil {
		return nil, FetchUnreachable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, FetchUnreachable
	}
	if resp.ContentLength > limit {
		return nil, FetchTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, FetchUnreachable
	}
	if int64(len(data)) > limit {
		return nil, FetchTooLarge
	}
	return data, ""
}

// importResult is the result code of a catalog the supervisor answered
// err for; ok is false when the supervisor did not answer at all.
func importResult(err error) (code string, ok bool) {
	var refused *CatalogRefused
	switch {
	case err == nil:
		return FetchOK, true
	case errors.As(err, &refused):
		switch refused.Code {
		case "not_newer":
			return FetchUnchanged, true
		case "invalid_signature":
			return FetchInvalidSignature, true
		case "too_large":
			return FetchTooLarge, true
		}
		return FetchInvalidCatalog, true
	case errors.Is(err, ErrInvalidPublisher):
		return FetchInvalidCatalog, true
	}
	return "", false
}

// hostOf is the host of a catalog address for the audit log.
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
