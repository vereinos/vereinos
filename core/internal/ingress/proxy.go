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
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"vereinos.org/vereinos/core/internal/clientaddr"
	"vereinos.org/vereinos/core/internal/manifest"
)

// Limits of the proxy (docs/ingress.md).
const (
	MaxBody               = 10 << 20
	DialTimeout           = 2 * time.Second
	ResponseHeaderTimeout = 15 * time.Second
	// IdleTimeout ends a request when no byte flows for so long, neither
	// body from the browser nor answer from the module; MaxDuration ends
	// it in any case (10 MiB need about 140 kbit/s).
	IdleTimeout = 30 * time.Second
	MaxDuration = 10 * time.Minute
	// From the response headers on, answers with Content-Type
	// text/event-stream have these limits instead.
	StreamIdleTimeout = 60 * time.Second
	StreamMaxDuration = 30 * time.Minute
	// Open event streams, per module and in all.
	MaxStreamsPerModule = 256
	MaxStreams          = 1024
	// Running requests, event streams included, per module and in all.
	// Each holds a goroutine, two connections and some 50 KiB of buffers
	// in the core, so MaxActive costs at most about 100 MiB. Per module it
	// is also the limit of connections to the module.
	MaxActivePerModule = 512
	MaxActive          = 2048

	idleConnTimeout = 90 * time.Second
	maxIdlePerHost  = 8
	retryAfter      = "30"
	busyRetryAfter  = "5"
)

// coreCookiePrefixes are the namespace of the core's cookies, lowercased:
// modules neither get nor set them. Other __Host- and __Secure- cookies
// belong to the module; they are its protection against cookies tossed
// onto the parent domain by another module.
var coreCookiePrefixes = []string{"vos_", "__host-vos_", "__secure-vos_"}

// Options configures New. Zero durations take the package defaults; tests
// shorten them.
type Options struct {
	// PublicURL is the address of the core (config public_url). Module
	// surfaces live under <label>.<its host>, with the same scheme and port.
	PublicURL string
	Logger    *slog.Logger
	// Now is the clock of the circuit breakers and of the refusal logs;
	// nil means time.Now.
	Now func() time.Time

	DialTimeout           time.Duration
	ResponseHeaderTimeout time.Duration
	IdleTimeout           time.Duration
	MaxDuration           time.Duration
	StreamIdleTimeout     time.Duration
	StreamMaxDuration     time.Duration
	MaxStreamsPerModule   int
	MaxStreams            int
	MaxActivePerModule    int
	MaxActive             int
}

// Proxy serves the surfaces of the modules, each under its own subdomain
// of the core host. The modules are a Routes table: the one New built, or
// the one the function given to Use returns at every request.
type Proxy struct {
	// host is the lowercased host name of the core, empty when it is an IP
	// address (no subdomains then); port is its effective port and
	// defaultPort the port of its scheme, meant by a Host without port.
	host        string
	port        string
	defaultPort string
	scheme      string
	normal      limits
	stream      limits
	dial        time.Duration
	header      time.Duration
	streams     *streamCount
	requests    *slots
	// home is the start page of the core, the way back on error pages.
	home    string
	now     func() time.Time
	log     *slog.Logger
	current func() *Routes
}

// Routes are the modules the proxy serves, by address label, the leftmost
// label of the module host. A table never changes; Build makes a new one.
type Routes struct {
	byLabel map[string]*module
}

type module struct {
	id       string
	path     string
	upstream string
	home     string
	csp      string
	// ceiling is the CSP the core adds to every answer (ceilingCSP);
	// origins are the browser_origins in it, wasm whether it allows
	// WebAssembly.
	ceiling string
	origins []string
	wasm    bool
	// offline: the module may run a service worker (Module.Offline).
	offline bool
	proxy   *httputil.ReverseProxy
	tr      *http.Transport
	br      *breaker
	log     *slog.Logger
	// stream holds the limits of event streams; streamCount and streams
	// count them in all and for this module.
	stream      limits
	streamCount *streamCount
	streams     atomic.Int64
	// requestSlots and requests count the running requests in all and for
	// this module.
	requestSlots *slots
	requests     atomic.Int64
	// opened runs after a stream took its place; tests use it.
	opened func()
	// now is the clock of the refusal logs, which throttle the warnings
	// for refused requests.
	now            func() time.Time
	activeRefusals refusalLog
	streamRefusals refusalLog

	mu      sync.Mutex
	active  map[*watch]struct{}
	retired bool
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
	p := &Proxy{port: core.port, defaultPort: core.defaultPort, scheme: core.scheme,
		normal: limits{idle: orDefault(opts.IdleTimeout, IdleTimeout), max: orDefault(opts.MaxDuration, MaxDuration)},
		stream: limits{idle: orDefault(opts.StreamIdleTimeout, StreamIdleTimeout), max: orDefault(opts.StreamMaxDuration, StreamMaxDuration)},
		dial:   orDefault(opts.DialTimeout, DialTimeout), header: orDefault(opts.ResponseHeaderTimeout, ResponseHeaderTimeout),
		streams:  &streamCount{slots: slots{max: int64(orDefault(opts.MaxStreams, MaxStreams)), perModule: int64(orDefault(opts.MaxStreamsPerModule, MaxStreamsPerModule))}},
		requests: &slots{max: int64(orDefault(opts.MaxActive, MaxActive)), perModule: int64(orDefault(opts.MaxActivePerModule, MaxActivePerModule))},
		home:     core.home, now: now, log: logger}
	if !core.ip {
		p.host = core.host
	}
	r, err := p.Build(mods, nil)
	if err != nil {
		return nil, err
	}
	p.current = func() *Routes { return r }
	return p, nil
}

// Use makes the proxy take its table from current at every request
// instead of the one New built. Call it before the proxy serves.
func (p *Proxy) Use(current func() *Routes) { p.current = current }

func (p *Proxy) routes() *Routes { return p.current() }

// Build returns the table for mods. A module of prev with the same ID,
// address, upstream and path is taken over with its transport and
// circuit breaker; all others are new. prev may be nil.
func (p *Proxy) Build(mods []Module, prev *Routes) (*Routes, error) {
	r := &Routes{byLabel: make(map[string]*module, len(mods))}
	if p.host == "" {
		if len(mods) > 0 {
			p.log.Warn("ingress: public_url uses an IP address, which has no subdomains; module surfaces are not served")
		}
		return r, nil
	}
	for _, md := range mods {
		if !ValidAddress(md.ID, md.Label) {
			return nil, fmt.Errorf("ingress: module %q: %q is not an address of the module", md.ID, md.Label)
		}
		up, err := ParseUpstream(md.Upstream)
		if err != nil {
			return nil, err
		}
		if !manifest.ValidIngressPath(md.Path) {
			return nil, fmt.Errorf("ingress: module %s: path %q must start with a single / and contain no control characters", md.ID, md.Path)
		}
		for _, o := range md.BrowserOrigins {
			if !validCSPOrigin(o) {
				return nil, fmt.Errorf("ingress: module %s: browser origin %q is not an origin", md.ID, o)
			}
		}
		if old := prev.module(md.Label); old != nil && old.id == md.ID && old.upstream == md.Upstream && old.path == md.Path &&
			slices.Equal(old.origins, md.BrowserOrigins) && old.offline == md.Offline && old.wasm == md.Wasm {
			r.byLabel[md.Label] = old
			continue
		}
		m := &module{
			id:       md.ID,
			path:     md.Path,
			upstream: md.Upstream,
			home:     p.home,
			csp:      defaultCSP(strings.TrimSuffix(p.home, "/"), md.Wasm),
			ceiling:  ceilingCSP(strings.TrimSuffix(p.home, "/"), md.BrowserOrigins, md.Wasm),
			origins:  slices.Clone(md.BrowserOrigins),
			wasm:     md.Wasm,
			offline:  md.Offline,
			tr:       newTransport(up, p.dial, p.header, int(p.requests.perModule)),
			br:       &breaker{module: md.ID, now: p.now, log: p.log},
			log:      p.log,
			now:      p.now,
			stream:   p.stream,

			streamCount:  p.streams,
			requestSlots: p.requests,
		}
		base := p.now()
		m.activeRefusals.base, m.streamRefusals.base = base, base
		scheme := p.scheme
		m.proxy = &httputil.ReverseProxy{
			Rewrite:        func(pr *httputil.ProxyRequest) { rewrite(pr, up, scheme) },
			Transport:      m.tr,
			ModifyResponse: m.modifyResponse,
			ErrorHandler:   m.errorHandler,
			// Transport errors carry the request URL with its query; they
			// must not reach the log.
			ErrorLog: log.New(io.Discard, "", 0),
		}
		r.byLabel[md.Label] = m
	}
	return r, nil
}

func (r *Routes) module(label string) *module {
	if r == nil {
		return nil
	}
	return r.byLabel[label]
}

// Retire ends the running requests of the modules of r that next does not
// serve any more, event streams included, and closes their idle
// connections.
func (r *Routes) Retire(next *Routes) {
	if r == nil {
		return
	}
	for label, m := range r.byLabel {
		if next.module(label) != m {
			m.retire()
			m.tr.CloseIdleConnections()
		}
	}
}

func orDefault[T time.Duration | int](d, def T) T {
	if d > 0 {
		return d
	}
	return def
}

func newTransport(up Upstream, dial, header time.Duration, maxConns int) *http.Transport {
	d := &net.Dialer{Timeout: dial}
	return &http.Transport{
		// Never an HTTP proxy from the environment: modules are internal.
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if up.Socket != "" {
				// The directory of a relay socket is writable for the relay:
				// a symlink there must not lead the core to another socket,
				// such as the supervisor's.
				if fi, err := os.Lstat(up.Socket); err != nil {
					return nil, err
				} else if fi.Mode()&os.ModeSocket == 0 {
					return nil, errNotSocket
				}
				return d.DialContext(ctx, "unix", up.Socket)
			}
			return d.DialContext(ctx, network, addr)
		},
		ResponseHeaderTimeout:  header,
		IdleConnTimeout:        idleConnTimeout,
		MaxIdleConns:           maxIdlePerHost,
		MaxIdleConnsPerHost:    maxIdlePerHost,
		MaxConnsPerHost:        maxConns,
		MaxResponseHeaderBytes: 64 << 10,
		ExpectContinueTimeout:  time.Second,
		// The browser negotiates compression with the module.
		DisableCompression: true,
	}
}

// Close ends all running event streams, refuses new ones and closes idle
// connections to the modules. vos-core calls it when the server shuts
// down (RegisterOnShutdown), so Shutdown does not wait for streams.
func (p *Proxy) Close() {
	p.streams.closed.Store(true)
	for _, m := range p.routes().byLabel {
		m.endStreams()
		m.tr.CloseIdleConnections()
	}
}

// Disturbed reports whether the circuit breaker of module id is open or
// half-open: the module failed several times in a row and has not
// answered well since. A module the proxy does not serve is not disturbed.
func (p *Proxy) Disturbed(id string) bool {
	for _, m := range p.routes().byLabel {
		if m.id == id {
			return m.br.tripped()
		}
	}
	return false
}

// Wrap sends requests for <label>.<core host> to the module and answers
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
		m := p.routes().module(strings.TrimSuffix(host, "."+p.host))
		if m == nil {
			writePage(w, r, http.StatusNotFound, pageNoModule, p.home)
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
	// First of all: every answer, the pages of the core included, carries
	// it, whatever its status (varyServiceWorker).
	varyServiceWorker(w.Header())
	if r.URL.Path == "/" && m.path != "/" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		redirect(w, m.path, http.StatusFound)
		return
	}
	switch bad, vos := inspectPath(r.URL.Path); {
	case bad:
		writePage(w, r, http.StatusBadRequest, pageBadRequest, p.home)
		return
	case vos:
		writePage(w, r, http.StatusNotFound, pageNotFound, p.home)
		return
	}
	if isServiceWorkerScript(r) && !m.offline {
		serveUnregisterWorker(w)
		return
	}
	clean := cleanPath(r.URL.Path)
	if wantsUpgrade(r) {
		writePage(w, r, http.StatusNotImplemented, pageUpgrade, p.home)
		return
	}
	if r.ContentLength > MaxBody {
		writePage(w, r, http.StatusRequestEntityTooLarge, pageTooLarge, p.home)
		return
	}
	// Before the breaker: a full module says nothing about its health.
	if !m.requestSlots.take(&m.requests) {
		m.refused(&m.activeRefusals, reasonActiveLimit)
		w.Header().Set("Retry-After", busyRetryAfter)
		writePage(w, r, http.StatusServiceUnavailable, pageBusy, p.home)
		return
	}
	defer m.requestSlots.give(&m.requests)
	if !m.br.allow() {
		w.Header().Set("Retry-After", retryAfter)
		writePage(w, r, http.StatusServiceUnavailable, pageOpen, p.home)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	wt := newWatch(http.NewResponseController(w), cancel, p.normal)
	st := &reqState{path: clean, host: strings.ToLower(r.Host), inbound: r.Context(), outcome: outcomeNeutral, watch: wt}
	// Runs also when the reverse proxy aborts the handler with a panic
	// (http.ErrAbortHandler) because the copy of the answer failed.
	defer func() {
		wt.done()
		m.untrack(wt)
		if st.stream {
			m.closeStream()
		}
		if reason, _ := wt.result(); reason != "" && st.status != 0 {
			// The module had answered; the browser, the line or the
			// operator ended the request, not the module.
			st.outcome = outcomeNeutral
			m.log.Info("ingress: request to a module ended early", "module", m.id, "reason", reason, "status", st.status)
		}
		m.br.done(st.outcome)
	}()
	if !m.track(wt) {
		wt.stop(reasonRetired)
	}
	out := r.WithContext(context.WithValue(ctx, stateKey{}, st))
	if r.Body != nil && r.Body != http.NoBody {
		st.body = &limitedBody{rc: r.Body, left: MaxBody, w: wt}
		out.Body = st.body
	}
	m.proxy.ServeHTTP(&progressWriter{ResponseWriter: w, w: wt}, out)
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

// maxDecode is how often inspectPath percent-decodes a path beyond the
// decoding of net/http, against servers that decode twice.
const maxDecode = 3

// inspectPath checks the decoded path p of a request to a module. bad
// reports control characters (NUL included), also when encoded once more:
// no module needs them, and servers read them differently. vos reports the
// mandatory endpoints /vos and /vos/*, which are for the core only, the
// way a lenient module server might read p: decoded again, "\" as "/",
// path parameters (";…") cut off each segment, trailing dots and white
// space trimmed, dot segments resolved, case ignored. The module still
// gets cleanPath(p); the check only has to be stricter than any reading.
func inspectPath(p string) (bad, vos bool) {
	for i := 0; ; i++ {
		if hasControl(p) {
			return true, false
		}
		d := lenientUnescape(p)
		if i == maxDecode || d == p {
			break
		}
		p = d
	}
	segs := strings.Split(strings.ReplaceAll(p, `\`, "/"), "/")
	for i, s := range segs {
		s, _, _ = strings.Cut(s, ";")
		s = strings.TrimLeftFunc(s, unicode.IsSpace)
		if s != "." && s != ".." {
			s = strings.TrimRightFunc(s, func(r rune) bool { return r == '.' || unicode.IsSpace(r) })
		}
		segs[i] = s
	}
	first, _, _ := strings.Cut(strings.TrimPrefix(path.Clean("/"+strings.Join(segs, "/")), "/"), "/")
	return false, strings.EqualFold(first, "vos")
}

func hasControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

// lenientUnescape decodes every valid %XX in s and keeps the rest as it
// is, unlike url.PathUnescape, which gives up on the first bad escape.
func lenientUnescape(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			b.WriteByte(unhex(s[i+1])<<4 | unhex(s[i+2]))
			i += 2
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case c <= '9':
		return c - '0'
	case c <= 'F':
		return c - 'A' + 10
	default:
		return c - 'a' + 10
	}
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
	watch   *watch
	outcome outcome
	// status is the status code of the module, 0 before its headers.
	status int
	stream bool
}

func stateOf(ctx context.Context) *reqState {
	st, _ := ctx.Value(stateKey{}).(*reqState)
	if st == nil {
		return &reqState{inbound: context.Background(), watch: &watch{stopped: true}}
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

// coreCookie reports names in the namespace of the core (compared without
// regard to case).
func coreCookie(name string) bool {
	l := strings.ToLower(strings.TrimSpace(name))
	for _, p := range coreCookiePrefixes {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	return false
}

// stripCoreCookies removes the cookies of the core from the Cookie header,
// should a browser send them, and drops the header when nothing is left.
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

// moduleCookie rewrites one Set-Cookie line of a module: names of the core
// are refused, and Domain goes, so the cookie stays on the module host and
// cannot be tossed onto the parent domain. Path stays as the module sets it.
func moduleCookie(line string) (string, bool) {
	parts := strings.Split(line, ";")
	name, _, ok := strings.Cut(parts[0], "=")
	if !ok || strings.TrimSpace(name) == "" || coreCookie(name) {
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
	if isEventStream(resp.Header.Get("Content-Type")) {
		if !m.openStream() {
			return errStreamLimit
		}
		st.stream = true
		if m.opened != nil {
			m.opened()
		}
		st.watch.toStream(m.stream)
		// Close may have run between openStream and toStream and then
		// missed this stream; it is refused like one after Close.
		if m.streamCount.closed.Load() {
			return errStreamLimit
		}
	}
	st.status = resp.StatusCode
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
	if isServiceWorkerScript(resp.Request) {
		// Only a module with offline gets here (serve). A worker script
		// never lands in the HTTP cache, so once offline is switched off
		// the next update check of the browser reaches the server and gets
		// unregisterWorker (varyServiceWorker).
		h.Set("Cache-Control", "no-store")
	}
	limitCSP(h, m.csp, m.ceiling)
	if h.Get("Referrer-Policy") == "" {
		h.Set("Referrer-Policy", "no-referrer")
	}
	return nil
}

func (m *module) errorHandler(w http.ResponseWriter, r *http.Request, err error) {
	st := stateOf(r.Context())
	reason, stall := st.watch.result()
	if reason != "" {
		st.watch.grace()
	}
	switch {
	case errors.Is(err, errTooLarge) || (st.body != nil && st.body.exceeded.Load()):
		st.outcome = outcomeNeutral
		writePage(w, r, http.StatusRequestEntityTooLarge, pageTooLarge, m.home)
		return
	case errors.Is(err, errStreamLimit):
		st.outcome = outcomeNeutral
		m.refused(&m.streamRefusals, reasonStreamLimit)
		// No page: event streams are opened by scripts (EventSource), which
		// only look at the status and try again later. st.status stays 0:
		// the headers of the module never reach the browser.
		w.Header().Set("Retry-After", busyRetryAfter)
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	case stall || (reason == "" && st.body != nil && st.body.failed.Load()):
		// The browser held back the body (slowloris or a broken line).
		st.outcome = outcomeNeutral
		m.log.Info("ingress: request to a module ended early", "module", m.id, "reason", reasonIdle, "status", http.StatusRequestTimeout)
		w.Header().Set("Connection", "close")
		w.WriteHeader(http.StatusRequestTimeout)
		return
	case reason == reasonRetired || reason == reasonShutdown:
		st.outcome = outcomeNeutral
		m.log.Info("ingress: request to a module ended early", "module", m.id, "reason", reason, "status", http.StatusBadGateway)
		writePage(w, r, http.StatusBadGateway, pageUnreachable, m.home)
		return
	case reason == "" && st.inbound.Err() != nil:
		// The browser went away; that says nothing about the module.
		st.outcome = outcomeNeutral
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	st.outcome = outcomeFailure
	status, page := http.StatusBadGateway, pageUnreachable
	if reason != "" || isTimeout(err) {
		status, page = http.StatusGatewayTimeout, pageTimeout
	}
	// Only module and status: err holds the URL with path and query.
	m.log.Warn("ingress: request to a module failed", "module", m.id, "status", status)
	writePage(w, r, status, page, m.home)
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

var (
	errTooLarge    = errors.New("ingress: request body too large")
	errNotSocket   = errors.New("ingress: the upstream is not a socket")
	errStreamLimit = errors.New("ingress: too many open event streams")
)

// limitedBody passes at most left bytes of a request body, remembers when
// the body was longer or reading it failed, and reports progress to w.
type limitedBody struct {
	rc       io.ReadCloser
	left     int64
	w        *watch
	exceeded atomic.Bool
	failed   atomic.Bool
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.exceeded.Load() {
		return 0, errTooLarge
	}
	if int64(len(p)) > b.left+1 {
		p = p[:b.left+1]
	}
	b.w.setReading(true)
	n, err := b.rc.Read(p)
	b.w.setReading(false)
	if n > 0 {
		b.w.touch()
	}
	if err != nil && err != io.EOF {
		b.failed.Store(true)
	}
	if int64(n) <= b.left {
		b.left -= int64(n)
		return n, err
	}
	b.exceeded.Store(true)
	n, b.left = int(b.left), 0
	return n, errTooLarge
}

func (b *limitedBody) Close() error { return b.rc.Close() }
