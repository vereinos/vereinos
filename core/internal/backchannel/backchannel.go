// Package backchannel is the way from a module back to the core: for each
// module with ingress the core listens on <ingress_dir>/<id>/core.sock,
// and the relay of the module passes every connection to
// manifest.CoreURL ("http://core:8080" in the module's network) on to
// that socket. The socket a request comes in on is the identity of the
// module; nothing the module sends counts for it. See docs/ingress.md
// ("Rückweg") and sdk/kern-erreichen.md.
//
// In development with Docker Desktop (dev_relay_ports) sockets do not
// cross into its VM: there TCP listens on 127.0.0.1:<port> instead, one
// port per module, and the port is the identity.
//
// The Manager keeps one listener with its own HTTP server per module. A
// guard in front of the handler of the core removes headers that could
// pass for a browser or a proxy, bounds the body, limits the rate per
// module and marks the request with oidc.WithModule. Which paths a module
// reaches is up to that handler (an allowlist in vos-core).
package backchannel

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/oidc"
)

// Limits of the back channel.
const (
	// SocketName is the socket of the core in <ingress_dir>/<id>; the
	// supervisor knows it as supervisor.CoreSocketName.
	SocketName = "core.sock"
	// CheckInterval is how often the Manager checks the sockets besides
	// every Sync: a directory made after a reboot, a socket removed.
	CheckInterval = 5 * time.Second
	// MaxBody bounds the body of every request; each route keeps its own,
	// narrower limit.
	MaxBody = 12 << 20
	// MaxConns is how many connections the core serves per module at once.
	MaxConns = 16
	// Rate and Burst are the token bucket per module: requests per second
	// and how many may come at once.
	Rate  = 20
	Burst = 100
	// shutdownTimeout is how long open requests of a module that goes
	// may still run.
	shutdownTimeout = 5 * time.Second
	// warnEvery is how often the rate limit of one module is logged.
	warnEvery = time.Minute
)

// guard serves the requests of one module: rate limit, headers, body
// limit, then next with the module in the context.
type guard struct {
	id   string
	next http.Handler
	log  *slog.Logger
	now  func() time.Time

	mu     sync.Mutex
	tokens float64
	last   time.Time
	warned time.Time
}

func newGuard(id string, next http.Handler, log *slog.Logger, now func() time.Time) *guard {
	return &guard{id: id, next: next, log: log, now: now, tokens: Burst, last: now()}
}

func (g *guard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !g.allow() {
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	// Nothing of a browser or a proxy: no session, no client address.
	h := r.Header
	h.Del("Cookie")
	h.Del("Forwarded")
	h.Del("X-Real-Ip")
	for k := range h {
		if strings.HasPrefix(k, "X-Forwarded-") {
			delete(h, k)
		}
	}
	if r.ContentLength > MaxBody {
		w.Header().Set("Connection", "close")
		writeError(w, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxBody)
	g.next.ServeHTTP(w, r.WithContext(oidc.WithModule(r.Context(), g.id)))
}

// allow takes a token of the bucket; the first refusal of a minute is
// logged.
func (g *guard) allow() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	if d := now.Sub(g.last); d > 0 {
		g.tokens = min(Burst, g.tokens+d.Seconds()*Rate)
		g.last = now
	}
	if g.tokens >= 1 {
		g.tokens--
		return true
	}
	if now.Sub(g.warned) >= warnEvery {
		g.warned = now
		g.log.Warn("backchannel: a module exceeds the rate limit; requests are refused with 429", "module", g.id, "rate", Rate, "burst", Burst)
	}
	return false
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

// NotFound answers every path a module may not reach.
func NotFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "not_found")
}

// Options configures a Manager.
type Options struct {
	// Dir is <ingress_dir>; the socket of module id is Dir/<id>/core.sock.
	// The Manager never creates Dir/<id>; the supervisor does. TCP does
	// not use it.
	Dir string
	// Handler serves the requests of every module (the allowlist).
	Handler http.Handler
	// Logger receives what happens to the sockets; nil means slog.Default().
	Logger *slog.Logger
	// Tick triggers a check besides Sync; nil means every CheckInterval.
	Tick <-chan time.Time
	// Now is the clock of the rate limit; nil means time.Now.
	Now func() time.Time
}
