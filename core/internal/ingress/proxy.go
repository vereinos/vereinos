package ingress

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"path"
	"strings"
	"sync/atomic"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/clientaddr"
)

// Limits of the proxy (docs/ingress.md).
const (
	MaxBody               = 10 << 20
	DialTimeout           = 2 * time.Second
	ResponseHeaderTimeout = 15 * time.Second
	// TotalTimeout matches the WriteTimeout of the core's server: after it
	// the answer could not reach the browser anyway.
	TotalTimeout   = 30 * time.Second
	idleTimeout    = 90 * time.Second
	maxIdlePerHost = 8
	retryAfter     = "30"
	// defaultCSP applies to module answers without a CSP of their own.
	defaultCSP = "default-src 'self'; frame-ancestors 'none'"
)

// Cookie name prefixes the proxy strips from requests to modules (compared
// without regard to case).
var corePrefixes = []string{"vos_", "__host-", "__secure-"}

// Options configures New. Zero durations take the package defaults; tests
// shorten them.
type Options struct {
	// PublicURL is the address of the core (config public_url). Module
	// surfaces live under <id>.<its host>, with the same scheme and port.
	PublicURL string
	Logger    *slog.Logger
	// Now is the clock of the circuit breakers; nil means time.Now.
	Now func() time.Time

	DialTimeout           time.Duration
	ResponseHeaderTimeout time.Duration
	TotalTimeout          time.Duration
}

// Proxy serves the surfaces of the modules it was built with, each under
// its own subdomain of the core host.
type Proxy struct {
	// modules by module ID, the leftmost label of the module host.
	modules map[string]*module
	// host is the lowercased host name of the core, empty when it is an IP
	// address (no subdomains then); port is its effective port and
	// defaultPort the port of its scheme, meant by a Host without port.
	host        string
	port        string
	defaultPort string
	total       time.Duration
}

type module struct {
	id    string
	path  string
	proxy *httputil.ReverseProxy
	tr    *http.Transport
	br    *breaker
	log   *slog.Logger
}

// New builds the proxy for mods (see Load).
func New(mods []Module, opts Options) (*Proxy, error) {
	core, err := parsePublicURL(opts.PublicURL)
	if err != nil {
		return nil, err
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	p := &Proxy{modules: make(map[string]*module, len(mods)), port: core.port, defaultPort: core.defaultPort, total: orDefault(opts.TotalTimeout, TotalTimeout)}
	if core.ip {
		if len(mods) > 0 {
			logger.Warn("ingress: public_url uses an IP address, which has no subdomains; module surfaces are not served")
		}
		return p, nil
	}
	p.host = core.host
	for _, md := range mods {
		if !ValidLabel(md.ID) {
			return nil, fmt.Errorf("ingress: module ID %q is not a DNS label", md.ID)
		}
		up, err := ParseUpstream(md.Upstream)
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(md.Path, "/") {
			return nil, fmt.Errorf("ingress: module %s: path %q must start with /", md.ID, md.Path)
		}
		m := &module{
			id:   md.ID,
			path: md.Path,
			tr:   newTransport(up, orDefault(opts.DialTimeout, DialTimeout), orDefault(opts.ResponseHeaderTimeout, ResponseHeaderTimeout)),
			br:   &breaker{module: md.ID, now: now, log: logger},
			log:  logger,
		}
		scheme := core.scheme
		m.proxy = &httputil.ReverseProxy{
			Rewrite:        func(pr *httputil.ProxyRequest) { rewrite(pr, up, scheme) },
			Transport:      m.tr,
			ModifyResponse: m.modifyResponse,
			ErrorHandler:   m.errorHandler,
			// Transport errors carry the request URL with its query; they
			// must not reach the log.
			ErrorLog: log.New(io.Discard, "", 0),
		}
		p.modules[md.ID] = m
	}
	return p, nil
}

func orDefault(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

func newTransport(up Upstream, dial, header time.Duration) *http.Transport {
	d := &net.Dialer{Timeout: dial}
	return &http.Transport{
		// Never an HTTP proxy from the environment: modules are internal.
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if up.Socket != "" {
				return d.DialContext(ctx, "unix", up.Socket)
			}
			return d.DialContext(ctx, network, addr)
		},
		ResponseHeaderTimeout:  header,
		IdleConnTimeout:        idleTimeout,
		MaxIdleConns:           maxIdlePerHost,
		MaxIdleConnsPerHost:    maxIdlePerHost,
		MaxResponseHeaderBytes: 64 << 10,
		ExpectContinueTimeout:  time.Second,
		// The browser negotiates compression with the module.
		DisableCompression: true,
	}
}

// Close closes idle connections to the modules.
func (p *Proxy) Close() {
	for _, m := range p.modules {
		m.tr.CloseIdleConnections()
	}
}

// Wrap sends requests for <id>.<core host> to the module and answers
// other subdomains of the core host with 404; all other hosts go to next.
// It decides by r.Host alone, never by X-Forwarded-Host. It belongs
// outside server.NewHandler, so the security headers of the core UI do not
// land on module answers.
func (p *Proxy) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, sub := p.subdomain(r.Host)
		if !sub {
			next.ServeHTTP(w, r)
			return
		}
		m := p.modules[strings.TrimSuffix(host, "."+p.host)]
		if m == nil {
			writePage(w, r, http.StatusNotFound, pageNotFound)
			return
		}
		p.serve(w, r, m)
	})
}

// subdomain reports whether hostport names a subdomain of the core host on
// the port of the core, and returns the host lowercased, without port and
// trailing dot.
func (p *Proxy) subdomain(hostport string) (string, bool) {
	if p.host == "" {
		return "", false
	}
	host, port := hostport, ""
	if h, pt, err := net.SplitHostPort(hostport); err == nil {
		host, port = h, pt
	}
	if port == "" {
		port = p.defaultPort
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if port != p.port || !strings.HasSuffix(host, "."+p.host) || len(host) == len(p.host)+1 {
		return "", false
	}
	return host, true
}

func (p *Proxy) serve(w http.ResponseWriter, r *http.Request, m *module) {
	if r.URL.Path == "/" && m.path != "/" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		redirect(w, m.path, http.StatusFound)
		return
	}
	clean := cleanPath(r.URL.Path)
	if blocked(clean) {
		writePage(w, r, http.StatusNotFound, pageNotFound)
		return
	}
	if wantsUpgrade(r) {
		writePage(w, r, http.StatusNotImplemented, pageUpgrade)
		return
	}
	if r.ContentLength > MaxBody {
		writePage(w, r, http.StatusRequestEntityTooLarge, pageTooLarge)
		return
	}
	if !m.br.allow() {
		w.Header().Set("Retry-After", retryAfter)
		writePage(w, r, http.StatusServiceUnavailable, pageOpen)
		return
	}
	st := &reqState{path: clean, host: strings.ToLower(r.Host), inbound: r.Context(), outcome: outcomeNeutral}
	defer func() { m.br.done(st.outcome) }()
	ctx, cancel := context.WithTimeout(r.Context(), p.total)
	defer cancel()
	out := r.WithContext(context.WithValue(ctx, stateKey{}, st))
	if r.Body != nil && r.Body != http.NoBody {
		st.body = &limitedBody{rc: r.Body, left: MaxBody}
		out.Body = st.body
	}
	m.proxy.ServeHTTP(w, out)
}

// cleanPath cleans p like path.Clean, with backslashes read as slashes
// (some servers do), and keeps a trailing slash.
func cleanPath(p string) string {
	c := path.Clean("/" + strings.ReplaceAll(p, `\`, "/"))
	if strings.HasSuffix(p, "/") && c != "/" {
		c += "/"
	}
	return c
}

// blocked reports the mandatory endpoints of modules (/vos/*): they are for
// the core only and never reachable from the browser.
func blocked(clean string) bool {
	l := strings.ToLower(clean)
	return l == "/vos" || strings.HasPrefix(l, "/vos/")
}

func wantsUpgrade(r *http.Request) bool {
	if r.Header.Get("Upgrade") != "" {
		return true
	}
	for _, v := range r.Header.Values("Connection") {
		for _, t := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(t), "upgrade") {
				return true
			}
		}
	}
	return false
}

func redirect(w http.ResponseWriter, target string, status int) {
	h := w.Header()
	h.Set("Location", target)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	w.WriteHeader(status)
}

type stateKey struct{}

// reqState carries what the hooks of the reverse proxy need about one
// request. outcome is written by ModifyResponse or ErrorHandler, which run
// on the goroutine of the handler before ServeHTTP returns.
type reqState struct {
	path string
	// host is the module host as the browser sent it, lowercased.
	host    string
	inbound context.Context
	body    *limitedBody
	outcome outcome
}

func stateOf(ctx context.Context) *reqState {
	st, _ := ctx.Value(stateKey{}).(*reqState)
	if st == nil {
		return &reqState{inbound: context.Background()}
	}
	return st
}

func rewrite(pr *httputil.ProxyRequest, up Upstream, scheme string) {
	st := stateOf(pr.In.Context())
	out := pr.Out
	out.URL.Scheme = up.URL.Scheme
	out.URL.Host = up.URL.Host
	out.URL.Path = st.path
	out.URL.RawPath = ""
	out.Host = st.host
	// Rewrite already dropped Forwarded and X-Forwarded-For/-Host/-Proto.
	for k := range out.Header {
		if strings.HasPrefix(http.CanonicalHeaderKey(k), "X-Forwarded-") {
			delete(out.Header, k)
		}
	}
	out.Header.Del("Forwarded")
	out.Header.Del("X-Real-Ip")
	stripCoreCookies(out.Header)
	if a := clientaddr.From(pr.In); a.IsValid() {
		out.Header.Set("X-Forwarded-For", a.String())
	}
	out.Header.Set("X-Forwarded-Proto", scheme)
	out.Header.Set("X-Forwarded-Host", st.host)
}

func coreCookie(name string) bool {
	l := strings.ToLower(strings.TrimSpace(name))
	for _, p := range corePrefixes {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	return false
}

// stripCoreCookies removes the cookies of the core from the Cookie header
// and drops the header when nothing is left.
func stripCoreCookies(h http.Header) {
	var keep []string
	for _, line := range h.Values("Cookie") {
		for _, pair := range strings.Split(line, ";") {
			pair = strings.TrimSpace(pair)
			if pair == "" {
				continue
			}
			name, _, _ := strings.Cut(pair, "=")
			if !coreCookie(name) {
				keep = append(keep, pair)
			}
		}
	}
	h.Del("Cookie")
	if len(keep) > 0 {
		h.Set("Cookie", strings.Join(keep, "; "))
	}
}

// reservedCookie reports names in the namespace of the core, which a
// module must not set.
func reservedCookie(name string) bool {
	l := strings.ToLower(strings.TrimSpace(name))
	for _, p := range []string{"vos_", "__host-vos_", "__secure-vos_"} {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	return false
}

// moduleCookie rewrites one Set-Cookie line of a module: names of the core
// are refused, and Domain goes, so the cookie stays on the module host and
// cannot be tossed onto the parent domain. Path stays as the module sets it.
func moduleCookie(line string) (string, bool) {
	parts := strings.Split(line, ";")
	name, _, ok := strings.Cut(parts[0], "=")
	if !ok || strings.TrimSpace(name) == "" || reservedCookie(name) {
		return "", false
	}
	out := []string{strings.TrimSpace(parts[0])}
	for _, a := range parts[1:] {
		a = strings.TrimSpace(a)
		key, _, _ := strings.Cut(a, "=")
		if a == "" || strings.EqualFold(strings.TrimSpace(key), "domain") {
			continue
		}
		out = append(out, a)
	}
	return strings.Join(out, "; "), true
}

func (m *module) modifyResponse(resp *http.Response) error {
	st := stateOf(resp.Request.Context())
	if st.body != nil && st.body.exceeded.Load() {
		return errTooLarge
	}
	switch resp.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		st.outcome = outcomeFailure
	default:
		st.outcome = outcomeOK
	}
	h := resp.Header
	// Clear-Site-Data "cookies" would clear the cookies of the whole site,
	// the session of the core included; TLS policy belongs to the operator.
	h.Del("Clear-Site-Data")
	h.Del("Strict-Transport-Security")
	if lines := h.Values("Set-Cookie"); len(lines) > 0 {
		h.Del("Set-Cookie")
		for _, l := range lines {
			if c, ok := moduleCookie(l); ok {
				h.Add("Set-Cookie", c)
			}
		}
	}
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	if h.Get("Content-Security-Policy") == "" {
		h.Set("Content-Security-Policy", defaultCSP)
	}
	if h.Get("Referrer-Policy") == "" {
		h.Set("Referrer-Policy", "no-referrer")
	}
	return nil
}

func (m *module) errorHandler(w http.ResponseWriter, r *http.Request, err error) {
	st := stateOf(r.Context())
	switch {
	case errors.Is(err, errTooLarge) || (st.body != nil && st.body.exceeded.Load()):
		st.outcome = outcomeNeutral
		writePage(w, r, http.StatusRequestEntityTooLarge, pageTooLarge)
		return
	case st.inbound.Err() != nil:
		// The browser went away; that says nothing about the module.
		st.outcome = outcomeNeutral
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	st.outcome = outcomeFailure
	status, page := http.StatusBadGateway, pageUnreachable
	if isTimeout(err) {
		status, page = http.StatusGatewayTimeout, pageTimeout
	}
	// Only module and status: err holds the URL with path and query.
	m.log.Warn("ingress: request to a module failed", "module", m.id, "status", status)
	writePage(w, r, status, page)
}

// isTimeout tells a module that is too slow (504) from one that cannot
// be reached (502); a dial timeout counts as not reachable.
func isTimeout(err error) bool {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

var errTooLarge = errors.New("ingress: request body too large")

// limitedBody passes at most left bytes of a request body and remembers
// when the body was longer.
type limitedBody struct {
	rc       io.ReadCloser
	left     int64
	exceeded atomic.Bool
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.exceeded.Load() {
		return 0, errTooLarge
	}
	if int64(len(p)) > b.left+1 {
		p = p[:b.left+1]
	}
	n, err := b.rc.Read(p)
	if int64(n) <= b.left {
		b.left -= int64(n)
		return n, err
	}
	b.exceeded.Store(true)
	n, b.left = int(b.left), 0
	return n, errTooLarge
}

func (b *limitedBody) Close() error { return b.rc.Close() }
