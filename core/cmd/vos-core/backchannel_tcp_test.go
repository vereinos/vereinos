package main

import (
	"context"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backchannel"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modules"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// freeRelayBase returns a base for dev_relay_ports whose first 8 ports
// were free a moment ago, far from 8300 and the ephemeral ports.
func freeRelayBase(t *testing.T) int {
	t.Helper()
	for range 100 {
		base := 20000 + 2*rand.IntN(10000)
		free := true
		for p := base; p < base+8 && free; p++ {
			free = bindable(p)
		}
		if free {
			return base
		}
	}
	t.Fatal("no free ports for dev_relay_ports")
	return 0
}

// tcpProvisionFixture is newProvisionFixture with dev_relay_ports.
func tcpProvisionFixture(t *testing.T) (*provisionFixture, int) {
	t.Helper()
	f := newProvisionFixture(t)
	base := freeRelayBase(t)
	f.c.devRelayPorts = base
	return f, base
}

// relayPortOfJob returns relay_port of the last job, 0 without.
func (f *provisionFixture) relayPortOfJob() int {
	n, _ := f.sup.lastBody()["relay_port"].(float64)
	return int(n)
}

func (f *provisionFixture) upstreamOf(id string) string {
	f.t.Helper()
	routes, err := ingress.List(context.Background(), f.c.st)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, r := range routes {
		if r.ModuleID == id {
			return r.Upstream
		}
	}
	return ""
}

// Acceptance 7: the core gives the ports, the first free pair, keeps a
// module's port on a new installation and stores only its upstream.
func TestRelayPortsAssigned(t *testing.T) {
	ctx := context.Background()
	f, base := tcpProvisionFixture(t)
	f.admin.want(f.install(), http.StatusAccepted)
	if got := f.relayPortOfJob(); got != base {
		t.Fatalf("first module: relay_port %d, want %d (%v)", got, base, f.sup.lastBody())
	}
	if up := f.upstreamOf("imkerei"); up != "http://127.0.0.1:"+strconv.Itoa(base) {
		t.Fatalf("upstream %q", up)
	}
	// A second module gets the next pair.
	p := provisioner{c: f.c, ingressDir: ingressDirOf(f.c.supervisorSocket)}
	kasse := moduleManifest("kasse")
	s, err := p.Prepare(ctx, kasse)
	if err != nil || s == nil || s.RelayPort != base+2 {
		t.Fatalf("second module: %+v %v", s, err)
	}
	if err := p.Register(ctx, cliActor, kasse, *s); err != nil {
		t.Fatal(err)
	}
	if up := f.upstreamOf("kasse"); up != relayUpstream(base+2) {
		t.Fatalf("upstream of kasse %q", up)
	}
	// A new installation keeps the port, even while it is in use (by the
	// back channel of the module itself).
	busy, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(base))
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	f.admin.want(f.install(), http.StatusAccepted)
	if got := f.relayPortOfJob(); got != base || f.upstreamOf("imkerei") != relayUpstream(base) {
		t.Fatalf("new installation: relay_port %d, upstream %q", got, f.upstreamOf("imkerei"))
	}
	// A port out of range never becomes an upstream.
	s.RelayPort = base + 1
	if err := p.Register(ctx, cliActor, kasse, *s); err == nil {
		t.Fatal("odd relay port registered")
	}
}

// Acceptance 7: a pair whose port of the way back is in use is skipped.
func TestRelayPortsSkipBusy(t *testing.T) {
	f, base := tcpProvisionFixture(t)
	busy, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(base+1))
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	f.admin.want(f.install(), http.StatusAccepted)
	if got := f.relayPortOfJob(); got != base+2 || f.upstreamOf("imkerei") != relayUpstream(base+2) {
		t.Fatalf("relay_port %d, upstream %q", got, f.upstreamOf("imkerei"))
	}
}

// Acceptance 7: without free pair no job; without dev_relay_ports job and
// upstream are as before.
func TestRelayPortsNoneFreeAndOff(t *testing.T) {
	ctx := context.Background()
	f, base := tcpProvisionFixture(t)
	for k := range config.DevRelayPairs {
		if k == 0 {
			continue
		}
		if _, err := oidc.SetClient(ctx, f.c.st, f.c.audit, cliActor, moduleManifest("m"+strconv.Itoa(k)), []string{redirectOf("m" + strconv.Itoa(k))}, time.Now()); err != nil {
			t.Fatal(err)
		}
		if _, err := ingress.Set(ctx, f.c.st, f.c.audit, cliActor, "m"+strconv.Itoa(k), relayUpstream(base+2*k), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	busy, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(base))
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	jobs := len(f.sup.bodies)
	if r := f.install(); r.status != http.StatusInternalServerError || len(f.sup.bodies) != jobs {
		t.Fatalf("no free pair: %d, jobs %d", r.status, len(f.sup.bodies))
	}

	off := newProvisionFixture(t)
	off.admin.want(off.install(), http.StatusAccepted)
	if _, ok := off.sup.lastBody()["relay_port"]; ok || !strings.HasPrefix(off.upstreamOf("imkerei"), "unix:") {
		t.Fatalf("without dev_relay_ports: %v %q", off.sup.lastBody(), off.upstreamOf("imkerei"))
	}
}

// Acceptance 8: install through the core serves 127.0.0.1:h+1 without a
// restart, remove closes it; requests during reloads go on (-race).
func TestBackchannelTCPFollowsInstall(t *testing.T) {
	f, base := tcpProvisionFixture(t)
	h, back, err := newHandler(f.c)
	if err != nil {
		t.Fatal(err)
	}
	f.admin.h = h
	if err := f.c.startBackchannel(back, func(o *backchannel.Options) { o.Tick = make(chan time.Time) }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.c.stopBackchannel)
	if f.c.back != nil || f.c.backTCP == nil {
		t.Fatal("TCP back channel not started")
	}
	addr := "127.0.0.1:" + strconv.Itoa(base+1)
	if listeningAt(addr) {
		t.Fatal("listening before install")
	}
	f.admin.want(f.install(), http.StatusAccepted)
	a, ok := f.c.backTCP.Addr("imkerei").(*net.TCPAddr)
	if !ok || a.IP.String() != "127.0.0.1" || a.Port != base+1 {
		t.Fatalf("address: %v", f.c.backTCP.Addr("imkerei"))
	}
	cl := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", addr)
		},
	}}
	t.Cleanup(cl.CloseIdleConnections)
	get := func(path string) int {
		res, err := cl.Get(manifest.CoreURL + path)
		if err != nil {
			return 0
		}
		_, _ = io.Copy(io.Discard, res.Body)
		res.Body.Close()
		return res.StatusCode
	}
	if code := get(oidc.JWKSPath); code != http.StatusOK {
		t.Fatalf("jwks over TCP: %d", code)
	}
	if code := get("/api/v1/members"); code != http.StatusNotFound {
		t.Fatalf("members over TCP: %d", code)
	}

	var wg sync.WaitGroup
	var bad atomic.Int32
	stop := make(chan struct{})
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				switch get(oidc.JWKSPath) {
				case http.StatusOK, http.StatusTooManyRequests:
				default:
					bad.Add(1)
				}
			}
		})
	}
	for range 20 {
		if err := f.c.reloadModules(context.Background()); err != nil {
			t.Error(err)
		}
	}
	close(stop)
	wg.Wait()
	if bad.Load() != 0 {
		t.Fatalf("%d failed requests during the reloads", bad.Load())
	}

	f.admin.want(f.admin.do("POST", modules.Prefix+"/imkerei/remove", map[string]any{"purge": false}), http.StatusAccepted)
	cl.CloseIdleConnections()
	if listeningAt(addr) || f.c.backTCP.Addr("imkerei") != nil {
		t.Fatal("still listening after remove")
	}
}

func listeningAt(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// Only upstreams of a relay over TCP in the range get a back channel,
// and a port two modules share none.
func TestRelayedPorts(t *testing.T) {
	c := &core{supervisorSocket: "/run/vereinos-supervisor/supervisor.sock", devRelayPorts: 18400}
	snap := &moduleSnapshot{upstreams: map[string]string{
		"imkerei": "http://127.0.0.1:18400",
		"kasse":   "http://127.0.0.1:18402",
		"chor":    "http://127.0.0.1:18598",
		"lager":   "http://127.0.0.1:18401",
		"halle":   "http://127.0.0.1:18600",
		"verein":  "http://127.0.0.1:018404",
		"turnen":  "http://localhost:18406",
		"tennis":  "http://127.0.0.1:18408/",
		"segeln":  "unix:/run/vereinos-supervisor/ingress/segeln/http.sock",
		"rudern":  "http://127.0.0.1:18410",
		"kanu":    "http://127.0.0.1:18410",
	}}
	got := c.relayedPorts(snap)
	want := map[string]int{"imkerei": 18401, "kasse": 18403, "chor": 18599}
	if len(got) != len(want) {
		t.Fatalf("relayed: %v", got)
	}
	for id, p := range want {
		if got[id] != p {
			t.Fatalf("relayed: %v", got)
		}
	}
	if ids := c.relayedModules(snap); !slices.Equal(ids, []string{"chor", "imkerei", "kasse"}) {
		t.Fatalf("relayedModules: %v", ids)
	}
}

// Acceptance 1 (core): the warning at start.
func TestLogDevRelay(t *testing.T) {
	for _, base := range []int{0, 18400} {
		cfg := config.Defaults()
		cfg.DevRelayPorts = base
		var b strings.Builder
		logStartup(slog.New(slog.NewTextHandler(&b, nil)), func(slog.Level) {}, cfg)
		n := strings.Count(b.String(), "level=WARN msg=\"development only")
		if base == 0 && n != 0 || base != 0 && (n != 1 || !strings.Contains(b.String(), "ports=18400-18599")) {
			t.Errorf("dev_relay_ports %d: %d warnings\n%s", base, n, b.String())
		}
	}
}
