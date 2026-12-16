// Package setupdomain serves the setup step "Domain" (docs/tls.md): the
// DNS records the server needs, with its own public addresses, the state
// of the certificates and a self-test of the records on request.
//
// The checked names come from public_url only (the host and a random name
// below it for the wildcard record), never from the request, and with
// tls "acme" only public addresses are probed (certs.CheckPublic). So the
// self-test cannot scan internal networks. Results are not stored, and
// logs hold reason codes only, no addresses or host names.
package setupdomain

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/certs"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Prefix is where the API is mounted.
const Prefix = "/api/v1/setup/domain"

// maxBody limits the body of POST check, which must be {}.
const maxBody = 1 << 10

// Checker probes a host over HTTP-01 like a CA would; *certs.Manager is one.
type Checker interface {
	CheckPublic(ctx context.Context, host string) certs.Result
}

// Options configures NewHandler.
type Options struct {
	// PublicURL is public_url of the configuration; its host is checked.
	PublicURL string
	// TLS is config.TLSACME or config.TLSOff.
	TLS string
	// Checker probes with tls "acme" (the certificate manager); it must be
	// set then and is not used with tls "off".
	Checker Checker
	// Status lists the hosts of the certificate manager (certs.Status).
	Status func(context.Context) ([]certs.HostStatus, error)
	// Resolver looks up the records with tls "off"; nil means
	// net.DefaultResolver.
	Resolver certs.Resolver
	// InterfaceAddrs lists the addresses of the own network interfaces;
	// nil means net.InterfaceAddrs.
	InterfaceAddrs func() ([]net.Addr, error)
	// Now is the clock of the rate limit; nil means time.Now.
	Now func() time.Time
	// Logger gets one line per check, with reason codes only; nil means
	// slog.Default().
	Logger *slog.Logger
}

type handler struct {
	host     string
	hostIsIP bool
	acme     bool
	checker  Checker
	status   func(context.Context) ([]certs.HostStatus, error)
	resolver certs.Resolver
	ifaces   func() ([]net.Addr, error)
	log      *slog.Logger
	auth     access.Authorizer
	limit    *limiter
	mux      *routes.Mux
}

// NewHandler serves the API under Prefix. Both endpoints need
// access.SystemRead, checked before the body is read.
func NewHandler(opts Options, auth access.Authorizer) (http.Handler, error) {
	if auth == nil {
		return nil, errors.New("setupdomain: handler needs an authorizer")
	}
	if opts.Status == nil {
		return nil, errors.New("setupdomain: handler needs the certificate status")
	}
	u, err := url.Parse(opts.PublicURL)
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("setupdomain: public_url %q has no host", opts.PublicURL)
	}
	h := &handler{
		host:     strings.TrimSuffix(strings.ToLower(u.Hostname()), "."),
		status:   opts.Status,
		resolver: opts.Resolver,
		ifaces:   opts.InterfaceAddrs,
		log:      opts.Logger,
		auth:     auth,
		mux:      routes.NewMux(),
	}
	_, ipErr := netip.ParseAddr(h.host)
	h.hostIsIP = ipErr == nil
	switch opts.TLS {
	case config.TLSACME:
		if opts.Checker == nil {
			return nil, errors.New("setupdomain: tls \"acme\" needs a checker")
		}
		h.acme, h.checker = true, opts.Checker
	case config.TLSOff:
	default:
		return nil, fmt.Errorf("setupdomain: unknown tls mode %q", opts.TLS)
	}
	if h.resolver == nil {
		h.resolver = net.DefaultResolver
	}
	if h.ifaces == nil {
		h.ifaces = net.InterfaceAddrs
	}
	if h.log == nil {
		h.log = slog.Default()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	h.limit = newLimiter(now)
	h.mux.HandleFunc("GET "+Prefix, h.authorized(h.get))
	h.mux.HandleFunc("POST "+Prefix+"/check", h.authorized(h.check))
	return h, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Addresses and states change; a cached answer would mislead.
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

// authorized runs next only for a principal with access.SystemRead.
func (h *handler) authorized(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := h.auth.Authorize(r, access.SystemRead)
		switch {
		case err == nil:
			next(w, r, p)
		case errors.Is(err, access.ErrForbidden):
			access.WriteForbidden(w, err)
		case errors.Is(err, access.ErrUnauthenticated):
			writeError(w, http.StatusUnauthorized, "unauthenticated")
		default:
			h.log.ErrorContext(r.Context(), "setup domain api: authorization failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
		}
	}
}

type addrsJSON struct {
	V4 []string `json:"v4"`
	V6 []string `json:"v6"`
}

// Record is a DNS record the server needs.
type Record struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

type hostJSON struct {
	Host        string  `json:"host"`
	State       string  `json:"state"`
	Reason      string  `json:"reason"`
	ValidUntil  *string `json:"valid_until"`
	NextAttempt *string `json:"next_attempt"`
}

type domainJSON struct {
	Host     string     `json:"host"`
	HostIsIP bool       `json:"host_is_ip"`
	TLS      string     `json:"tls"`
	Addrs    addrsJSON  `json:"addrs"`
	Records  []Record   `json:"records"`
	Hosts    []hostJSON `json:"hosts"`
}

// get answers from the own interfaces and the database; it does not touch
// the network.
func (h *handler) get(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	v4, v6, err := PublicAddrs(h.ifaces)
	if err != nil {
		// The page then asks for the address from the provider's menu.
		h.log.WarnContext(r.Context(), "setup domain api: listing the interface addresses failed", "err", err)
	}
	out := domainJSON{
		Host: h.host, HostIsIP: h.hostIsIP, TLS: config.TLSOff,
		Addrs:   addrsJSON{V4: strs(v4), V6: strs(v6)},
		Records: []Record{},
		Hosts:   []hostJSON{},
	}
	if !h.hostIsIP {
		out.Records = Records(h.host, v4, v6)
	}
	if h.acme {
		out.TLS = config.TLSACME
		hosts, err := h.status(r.Context())
		if err != nil {
			h.log.ErrorContext(r.Context(), "setup domain api: reading the certificate state failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
			return
		}
		for _, s := range hosts {
			out.Hosts = append(out.Hosts, hostJSON{
				Host: s.Host, State: s.State, Reason: s.Reason,
				ValidUntil: timeJSON(s.NotAfter), NextAttempt: timeJSON(s.NextAttempt),
			})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// Records returns the DNS records host needs: A for host and *.host per
// IPv4 address, AAAA per IPv6 address. The wildcard record makes the
// module hosts (<id>-<random part>.host) reachable.
func Records(host string, v4, v6 []netip.Addr) []Record {
	out := []Record{}
	for _, name := range []string{host, "*." + host} {
		for _, a := range v4 {
			out = append(out, Record{Type: "A", Name: name, Value: a.String()})
		}
		for _, a := range v6 {
			out = append(out, Record{Type: "AAAA", Name: name, Value: a.String()})
		}
	}
	return out
}

// PublicAddrs returns the public IPv4 and IPv6 addresses (certs.IsPublic)
// of the own network interfaces as list reports them, sorted and unique.
// Behind NAT the public IPv4 address is not among them.
func PublicAddrs(list func() ([]net.Addr, error)) (v4, v6 []netip.Addr, err error) {
	addrs, err := list()
	if err != nil {
		return nil, nil, fmt.Errorf("setupdomain: interface addresses: %w", err)
	}
	for _, a := range addrs {
		var ip net.IP
		switch a := a.(type) {
		case *net.IPNet:
			ip = a.IP
		case *net.IPAddr:
			ip = a.IP
		default:
			continue
		}
		addr, ok := netip.AddrFromSlice(ip)
		if !ok {
			continue
		}
		addr = addr.Unmap()
		switch {
		case !certs.IsPublic(addr):
		case addr.Is4():
			v4 = append(v4, addr)
		default:
			v6 = append(v6, addr)
		}
	}
	for _, l := range []*[]netip.Addr{&v4, &v6} {
		slices.SortFunc(*l, func(a, b netip.Addr) int { return a.Compare(b) })
		*l = slices.Compact(*l)
	}
	return v4, v6, nil
}

type resultJSON struct {
	Reason string   `json:"reason"`
	Addrs  []string `json:"addrs"`
}

type checkJSON struct {
	Mode     string     `json:"mode"`
	Host     resultJSON `json:"host"`
	Wildcard resultJSON `json:"wildcard"`
}

// check tests the record of the host and the wildcard record live, with
// a random name below the host that no one has set up; that name is not
// returned.
func (h *handler) check(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !decodeEmpty(w, r) {
		return
	}
	if h.hostIsIP {
		writeError(w, http.StatusConflict, "host_is_ip")
		return
	}
	release, code, wait := h.limit.begin(p.ID)
	if code != "" {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		writeError(w, http.StatusTooManyRequests, code)
		return
	}
	defer release()

	var mode string
	var run func(host string) certs.Result
	if h.acme {
		mode = "http"
		run = func(host string) certs.Result { return h.checker.CheckPublic(r.Context(), host) }
	} else {
		mode = "dns"
		v4, v6, err := PublicAddrs(h.ifaces)
		if err != nil {
			h.log.WarnContext(r.Context(), "setup domain api: listing the interface addresses failed", "err", err)
		}
		own := slices.Concat(v4, v6)
		run = func(host string) certs.Result { return certs.CheckDNS(r.Context(), h.resolver, host, own) }
	}
	var hostRes, wildRes certs.Result
	var wg sync.WaitGroup
	wg.Go(func() { hostRes = run(h.host) })
	wg.Go(func() { wildRes = run(randomLabel() + "." + h.host) })
	wg.Wait()
	h.log.InfoContext(r.Context(), "setup domain: check", "mode", mode, "host_reason", hostRes.Reason, "wildcard_reason", wildRes.Reason)
	writeJSON(w, http.StatusOK, checkJSON{
		Mode:     mode,
		Host:     resultJSON{Reason: hostRes.Reason, Addrs: strs(hostRes.Addrs)},
		Wildcard: resultJSON{Reason: wildRes.Reason, Addrs: strs(wildRes.Addrs)},
	})
}

// labelChars are the characters of the random name for the wildcard check.
const labelChars = "abcdefghijklmnopqrstuvwxyz0123456789"

// randomLabel returns 12 random characters from labelChars.
func randomLabel() string {
	out := make([]byte, 0, 12)
	var b [1]byte
	for len(out) < cap(out) {
		_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
		// 252 is the largest multiple of 36 below 256: no character is favoured.
		if b[0] < 252 {
			out = append(out, labelChars[int(b[0])%len(labelChars)])
		}
	}
	return string(out)
}

func strs(addrs []netip.Addr) []string {
	out := make([]string, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, a.String())
	}
	return out
}

func timeJSON(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// decodeEmpty reads the body, which must be the JSON object {}. On failure
// it has written the response.
func decodeEmpty(w http.ResponseWriter, r *http.Request) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		// Also keeps HTML forms from other sites out (CSRF), which can only
		// send form or text content types without a preflight.
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	var v struct{}
	err := dec.Decode(&v)
	if err == nil {
		if _, tokErr := dec.Token(); tokErr != io.EOF {
			err = errors.New("data after the JSON object")
		}
	}
	if err == nil {
		return true
	}
	if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large")
		return false
	}
	writeError(w, http.StatusBadRequest, "invalid_body")
	return false
}

type errorJSON struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, errorJSON{Error: code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
