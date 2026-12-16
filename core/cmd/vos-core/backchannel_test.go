//go:build unix

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backchannel"
	"github.com/vereinos/vereinos/core/internal/inbox"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modules"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// Acceptance 7.
func TestBackchannelDiscovery(t *testing.T) {
	f := newBackFixture(t)
	var back, public map[string]any
	if err := json.Unmarshal([]byte(f.over("imkerei", "GET", oidc.DiscoveryPath, nil).body), &back); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(f.main("GET", oidc.DiscoveryPath, nil).body), &public); err != nil {
		t.Fatal(err)
	}
	const pub = "http://localhost:8300"
	for k, want := range map[string]string{
		"issuer": pub, "authorization_endpoint": pub + "/oidc/authorize",
		"token_endpoint": "http://core:8080/oidc/token", "userinfo_endpoint": "http://core:8080/oidc/userinfo", "jwks_uri": "http://core:8080/oidc/jwks",
	} {
		if back[k] != want {
			t.Errorf("back %s = %v, want %s", k, back[k], want)
		}
	}
	for k, want := range map[string]string{"issuer": pub, "token_endpoint": pub + "/oidc/token", "jwks_uri": pub + "/oidc/jwks"} {
		if public[k] != want {
			t.Errorf("public %s = %v, want %s", k, public[k], want)
		}
	}
}

// Acceptance 8: body limit and rate limit per module; nothing of the
// requests in the log.
func TestBackchannelLimits(t *testing.T) {
	f := newBackFixture(t)
	// More than 12 MiB announced: 413 before the body.
	c, err := net.Dial("unix", f.socket("imkerei"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprintf(c, "POST %s HTTP/1.1\r\nHost: core:8080\r\nContent-Type: application/pdf\r\nContent-Length: %d\r\n\r\n", inbox.DocumentsPath, backchannel.MaxBody+1)
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	res, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil || res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("large body: %v %v", res, err)
	}

	secretQuery := "?access_token=geheim-token"
	var limited backReply
	for i := range backchannel.Burst + 1 {
		r := f.over("imkerei", "GET", oidc.JWKSPath+secretQuery, nil, header("Authorization", "Bearer geheim-bearer"))
		if r.status == http.StatusTooManyRequests {
			if i < backchannel.Burst-1 {
				t.Fatalf("429 after %d requests", i)
			}
			limited = r
			break
		}
	}
	if limited.status != http.StatusTooManyRequests || limited.header.Get("Retry-After") != "1" {
		t.Fatalf("no 429 after the burst: %+v", limited)
	}
	if r := f.over("kasse", "GET", oidc.JWKSPath, nil); r.status != http.StatusOK {
		t.Fatalf("kasse during the limit of imkerei: %d", r.status)
	}
	// A second later 20 more.
	f.clock.mu.Lock()
	f.clock.t = f.clock.t.Add(time.Second)
	f.clock.mu.Unlock()
	if r := f.over("imkerei", "GET", oidc.JWKSPath, nil); r.status != http.StatusOK {
		t.Fatalf("after a second: %d", r.status)
	}
	log := f.logs.String()
	if !strings.Contains(log, "rate limit") || !strings.Contains(log, "module=imkerei") {
		t.Fatalf("no warning: %s", log)
	}
	for _, s := range []string{"geheim", "jwks", "access_token", "Bearer", f.idir, "Content-Length"} {
		if strings.Contains(log, s) {
			t.Errorf("log holds %q:\n%s", s, log)
		}
	}
}

// Acceptance 9: install through the core serves core.sock without a
// restart, remove takes it away; requests during reloads go on.
func TestBackchannelFollowsInstall(t *testing.T) {
	f := newProvisionFixture(t)
	h, back, err := newHandler(f.c)
	if err != nil {
		t.Fatal(err)
	}
	f.admin.h = h
	if err := f.c.startBackchannel(back, func(o *backchannel.Options) { o.Tick = make(chan time.Time) }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.c.stopBackchannel)
	dir := filepath.Join(f.sup.dir, "ingress", "imkerei")
	sock := filepath.Join(dir, "core.sock")
	// The supervisor makes the directory during the job.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(sock); !os.IsNotExist(err) {
		t.Fatalf("socket before install: %v", err)
	}
	f.admin.want(f.install(), http.StatusAccepted)
	fi, err := os.Lstat(sock)
	if err != nil || fi.Mode()&os.ModeSocket == 0 {
		t.Fatalf("no socket after install: %v", err)
	}
	cl := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		},
	}}
	get := func() int {
		res, err := cl.Get(manifest.CoreURL + oidc.JWKSPath)
		if err != nil {
			return 0
		}
		_, _ = io.Copy(io.Discard, res.Body)
		res.Body.Close()
		return res.StatusCode
	}
	if code := get(); code != http.StatusOK {
		t.Fatalf("jwks over the back channel: %d", code)
	}

	// Reloads while requests run: the socket stays, the requests succeed.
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
				switch get() {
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
	if fi2, err := os.Lstat(sock); err != nil || !os.SameFile(fi, fi2) {
		t.Fatalf("socket made anew by a reload: %v", err)
	}

	f.admin.want(f.admin.do("POST", modules.Prefix+"/imkerei/remove", map[string]any{"purge": false}), http.StatusAccepted)
	if _, err := os.Lstat(sock); !os.IsNotExist(err) {
		t.Fatalf("socket after remove: %v", err)
	}
}

// Without supervisor_socket there is no relay and no back channel.
func TestBackchannelNeedsSupervisor(t *testing.T) {
	c, _, _ := newWiredCore(t, storetest.New(t))
	t.Cleanup(c.ingress.Close)
	_, back, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.startBackchannel(back, nil); err != nil || c.back != nil {
		t.Fatalf("back channel without supervisor: %v %v", c.back, err)
	}
	c.stopBackchannel()
	if err := c.reloadModules(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// Only modules whose upstream is the socket of their relay as the core
// derives it get a back channel.
func TestRelayedModules(t *testing.T) {
	c := &core{supervisorSocket: "/run/vereinos-supervisor/supervisor.sock"}
	snap := &moduleSnapshot{upstreams: map[string]string{
		"imkerei": "unix:/run/vereinos-supervisor/ingress/imkerei/http.sock",
		"kasse":   "http://127.0.0.1:3001",
		"lager":   "unix:/run/vereinos-supervisor/ingress/imkerei/http.sock",
		"halle":   "unix:/tmp/halle/http.sock",
		"chor":    "unix:/run/vereinos-supervisor/ingress/chor/http.sock",
	}}
	got := c.relayedModules(snap)
	if strings.Join(got, ",") != "chor,imkerei" {
		t.Fatalf("relayed: %v", got)
	}
}
