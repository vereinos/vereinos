package certs

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/certs/acmetest"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

var (
	testKey  = bytes.Repeat([]byte{7}, keySize)
	otherKey = bytes.Repeat([]byte{9}, keySize)

	// Documentation addresses (RFC 5737, RFC 3849): the fixture's dialer
	// maps them to local test servers, nothing leaves the machine.
	ourIP      = netip.MustParseAddr("5.9.10.10")
	ourIP6     = netip.MustParseAddr("2a01:4f8:10::10")
	foreignIP  = netip.MustParseAddr("151.101.0.7")
	foreignIP6 = netip.MustParseAddr("2a01:4f8:10::99")
	deadIP     = netip.MustParseAddr("5.9.11.1")
	slowIP     = netip.MustParseAddr("5.9.11.2")
)

const coreHost = "verein.example"

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

// syncBuffer is a log sink safe for the handler goroutines.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// fixture wires a Manager to a fake production and staging CA, a port 80
// server with the handler of the manager, a stranger's web server and a
// replaceable resolver.
type fixture struct {
	t       *testing.T
	st      *store.Store
	clock   *clock
	prod    *acmetest.Server
	staging *acmetest.Server
	port80  *httptest.Server
	other   *httptest.Server
	logs    *syncBuffer
	m       atomic.Pointer[Manager]

	mu    sync.Mutex
	hosts []string
	dns   map[string][]netip.Addr
}

type fixtureOpts struct {
	noStaging bool
	key       []byte
	hosts     func(context.Context) ([]string, error)
}

func newFixture(t *testing.T, o fixtureOpts) *fixture {
	t.Helper()
	f := &fixture{t: t, st: storetest.New(t), clock: &clock{t: time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)}, logs: &syncBuffer{},
		hosts: []string{coreHost}, dns: map[string][]netip.Addr{coreHost: {ourIP}}}
	f.port80 = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.m.Load().HTTPHandler().ServeHTTP(w, r)
	}))
	t.Cleanup(f.port80.Close)
	f.other = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "some other site", http.StatusNotFound)
	}))
	t.Cleanup(f.other.Close)
	addr := f.port80.Listener.Addr().String()
	f.prod = acmetest.New(t, acmetest.Options{ValidationAddr: addr, Now: f.clock.Now})
	if !o.noStaging {
		f.staging = acmetest.New(t, acmetest.Options{ValidationAddr: addr, Now: f.clock.Now})
	}
	f.restart(o)
	return f
}

// restart builds a new Manager on the same database, like a restart of
// the core.
func (f *fixture) restart(o fixtureOpts) *Manager {
	f.t.Helper()
	key := o.key
	if key == nil {
		key = testKey
	}
	hosts := o.hosts
	if hosts == nil {
		hosts = func(context.Context) ([]string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return slices.Clone(f.hosts), nil
		}
	}
	opts := Options{
		Store: f.st, Key: key, DirectoryURL: f.prod.DirectoryURL(), Hosts: hosts,
		Resolver: f, Dial: f.dial, HTTPClient: f.prod.Client(), Now: f.clock.Now,
		Logger:       slog.New(slog.NewJSONHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		CheckTimeout: 2 * time.Second, OrderTimeout: 20 * time.Second,
	}
	if f.staging != nil && !o.noStaging {
		opts.StagingURL = f.staging.DirectoryURL()
	}
	m, err := New(opts)
	if err != nil {
		f.t.Fatal(err)
	}
	f.m.Store(m)
	return m
}

func (f *fixture) manager() *Manager { return f.m.Load() }

func (f *fixture) tick() { f.t.Helper(); f.manager().Tick(context.Background()) }

func (f *fixture) setHosts(hosts ...string) {
	f.mu.Lock()
	f.hosts = hosts
	f.mu.Unlock()
}

func (f *fixture) setDNS(host string, addrs ...netip.Addr) {
	f.mu.Lock()
	f.dns[host] = addrs
	f.mu.Unlock()
}

// LookupNetIP is the resolver of the fixture.
func (f *fixture) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	addrs, ok := f.dns[host]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	return slices.Clone(addrs), nil
}

// dial maps the addresses of this core to the port 80 server, foreign
// addresses to another web server; deadIP refuses, slowIP hangs.
func (f *fixture) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	ap, err := netip.ParseAddrPort(addr)
	if err != nil {
		return nil, err
	}
	var d net.Dialer
	switch ap.Addr() {
	case ourIP, ourIP6:
		return d.DialContext(ctx, "tcp", f.port80.Listener.Addr().String())
	case foreignIP, foreignIP6:
		return d.DialContext(ctx, "tcp", f.other.Listener.Addr().String())
	case slowIP:
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return nil, errors.New("connection refused")
}

// status returns the status row of host.
func (f *fixture) status(host string) HostStatus {
	f.t.Helper()
	all, err := Status(context.Background(), f.st)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, s := range all {
		if s.Host == host {
			return s
		}
	}
	f.t.Fatalf("no status for %s in %+v", host, all)
	return HostStatus{}
}

func (f *fixture) rows(table, host string) int {
	f.t.Helper()
	var n int
	if err := f.st.DB().QueryRow(`SELECT count(*) FROM `+table+` WHERE host = ?`, host).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func hello(name string) *tls.ClientHelloInfo { return &tls.ClientHelloInfo{ServerName: name} }
