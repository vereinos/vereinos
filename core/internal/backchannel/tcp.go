package backchannel

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
)

// TCP is the back channel for development with Docker Desktop
// (dev_relay_ports), where unix sockets do not cross into its VM: for each
// module the core listens on 127.0.0.1:<port>, the relay reaches it under
// host.docker.internal. The port a request comes in on is the identity
// of the module; guard, limits and handler are those of the sockets. It
// runs on every system. It is safe for concurrent use.
type TCP struct {
	handler http.Handler
	log     *slog.Logger
	now     func() time.Time

	mu     sync.Mutex
	want   map[string]int
	mods   map[string]*tcpModule
	closed bool
	stop   chan struct{}
	// loop is the goroutine of the regular check, ends the shutdowns of
	// servers.
	loop, ends sync.WaitGroup
}

// tcpModule is the state of one module; srv is nil while the TCP does
// not listen for it.
type tcpModule struct {
	guard *guard
	port  int
	srv   *http.Server
	ln    net.Listener
	// problem is what was logged last, so the regular check does not
	// repeat it every 5 seconds.
	problem string
}

// NewTCP returns a TCP back channel that serves no module until Sync.
// opts.Dir is not used.
func NewTCP(opts Options) (*TCP, error) {
	if opts.Handler == nil {
		return nil, errors.New("backchannel: a handler is required")
	}
	m := &TCP{handler: opts.Handler, log: opts.Logger, now: opts.Now,
		want: map[string]int{}, mods: map[string]*tcpModule{}, stop: make(chan struct{})}
	if m.log == nil {
		m.log = slog.Default()
	}
	if m.now == nil {
		m.now = time.Now
	}
	tick := opts.Tick
	var ticker *time.Ticker
	if tick == nil {
		ticker = time.NewTicker(CheckInterval)
		tick = ticker.C
	}
	m.loop.Go(func() {
		if ticker != nil {
			defer ticker.Stop()
		}
		for {
			select {
			case <-m.stop:
				return
			case <-tick:
				m.mu.Lock()
				if !m.closed {
					m.check()
				}
				m.mu.Unlock()
			}
		}
	})
	return m, nil
}

// Sync makes the TCP serve exactly the modules of ports, each on
// 127.0.0.1:<its port>, and listens at once where it can. A module that
// went or got another port stops at once; open requests get 5 seconds.
// A port in use is logged and tried again with every check.
func (m *TCP) Sync(ports map[string]int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.want = maps.Clone(ports)
	m.check()
}

// Addr returns the address module id is served on, nil while it is not.
func (m *TCP) Addr(id string) net.Addr {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mod := m.mods[id]; mod != nil && mod.ln != nil {
		return mod.ln.Addr()
	}
	return nil
}

// Close stops all servers and returns when open requests are done (5
// seconds at most).
func (m *TCP) Close() error {
	m.mu.Lock()
	if !m.closed {
		m.closed = true
		close(m.stop)
		for _, mod := range m.mods {
			m.stopServer(mod)
		}
		m.mods = nil
	}
	m.mu.Unlock()
	m.loop.Wait()
	m.ends.Wait()
	return nil
}

// check runs with m.mu held.
func (m *TCP) check() {
	for id, mod := range m.mods {
		if port, ok := m.want[id]; !ok || port != mod.port {
			m.stopServer(mod)
			delete(m.mods, id)
			m.log.Info("backchannel: stopped", "module", id, "port", mod.port)
		}
	}
	for id, port := range m.want {
		mod := m.mods[id]
		if mod == nil {
			mod = &tcpModule{guard: newGuard(id, m.handler, m.log, m.now), port: port}
			m.mods[id] = mod
		}
		if mod.srv == nil {
			m.listen(id, mod)
		}
	}
}

// listen serves module id on 127.0.0.1:<its port>, never another address.
func (m *TCP) listen(id string, mod *tcpModule) {
	if !manifest.ValidID(id) || mod.port < 1 || mod.port > 65535 {
		m.problem(mod, "backchannel: no port for a module whose ID or port does not fit", id, nil)
		return
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(mod.port)))
	if err != nil {
		m.problem(mod, "backchannel: cannot listen for a module; its port may be in use, trying again", id, err)
		return
	}
	srv := newServer(m.log, id, mod.guard)
	mod.srv, mod.ln, mod.problem = srv, ln, ""
	m.ends.Go(func() { _ = srv.Serve(limitListener(ln, MaxConns)) })
	m.log.Info("backchannel: listening", "module", id, "port", mod.port)
}

// stopServer stops serving mod: no new connections, open requests get
// shutdownTimeout in the background.
func (m *TCP) stopServer(mod *tcpModule) {
	if mod.srv == nil {
		return
	}
	srv, ln := mod.srv, mod.ln
	mod.srv, mod.ln = nil, nil
	_ = ln.Close()
	m.ends.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			_ = srv.Close()
		}
	})
}

// problem logs msg for module id once until another problem comes up or
// the module is served. Only ID, port and the kind of error, never more.
func (m *TCP) problem(mod *tcpModule, msg, id string, err error) {
	key := msg
	if err != nil {
		key += ": " + errKind(err)
	}
	if mod.problem == key {
		return
	}
	mod.problem = key
	attrs := []any{"module", id, "port", mod.port}
	if err != nil {
		attrs = append(attrs, "err", errKind(err))
	}
	m.log.Warn(msg, attrs...)
}
