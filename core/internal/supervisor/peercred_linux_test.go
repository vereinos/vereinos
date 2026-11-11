//go:build linux

package supervisor

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The kernel tells serve who connected: the test's own process.
func TestPeerOfOwnProcess(t *testing.T) {
	path := filepath.Join(socketDir(t), "p.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			accepted <- c
		}
		close(accepted)
	}()
	client, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server := <-accepted
	if server == nil {
		t.Fatal("no connection")
	}
	defer server.Close()
	p, ok := peerOf(server)
	if !ok || p.UID != os.Getuid() || p.GID != os.Getegid() || p.PID != os.Getpid() {
		t.Fatalf("peer %+v, %v; want uid %d gid %d pid %d", p, ok, os.Getuid(), os.Getegid(), os.Getpid())
	}
	if !peerAllowed(p, os.Getuid(), -1) || !peerAllowed(p, os.Getuid()+1, os.Getegid()) || peerAllowed(p, os.Getuid()+1, -1) {
		t.Fatal("decision with the real credentials is wrong")
	}
}

// A second user cannot be simulated without root; instead serve runs as
// if it were another user, so the test process is the stranger: every
// request is refused, POST included, and logged with UID and PID.
func TestServeRefusesForeignPeer(t *testing.T) {
	for _, tc := range []struct {
		name      string
		ownUID    int
		socketGID int
		status    int
	}{
		{"stranger", os.Getuid() + 1, -1, http.StatusForbidden},
		{"stranger in another group", os.Getuid() + 1, os.Getegid() + 1, http.StatusForbidden},
		{"in the socket group", os.Getuid() + 1, os.Getegid(), http.StatusOK},
		{"own user", os.Getuid(), -1, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newFake()
			var logs lockedBuffer
			log := slog.New(slog.NewTextHandler(&logs, nil))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			runner := &jobRunner{base: ctx, timeout: time.Minute, now: time.Now, log: log}
			api := &serveAPI{
				status: &statusHandler{ttl: time.Second, now: time.Now, log: log, load: func(context.Context) ([]byte, error) { return []byte(`{"modules":[]}`), nil }},
				jobs:   &jobsHandler{runner: runner, catalog: catalogSource{dir: catalogDir(t, imkerei(t))}, dir: privateDir(t), env: Env{Docker: d, Stdout: io.Discard, Now: time.Now}, log: log},
				peers:  peerPolicy{verify: true, ownUID: tc.ownUID, socketGID: tc.socketGID},
				log:    log,
			}
			path := filepath.Join(socketDir(t), "s.sock")
			ln, err := net.Listen("unix", path)
			if err != nil {
				t.Fatal(err)
			}
			srv := newServer(api, log)
			go func() { _ = srv.Serve(ln) }()
			defer srv.Close()
			client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", path)
			}}}
			for _, req := range []struct{ method, path, body string }{
				{http.MethodGet, ModulesPath, ""},
				{http.MethodGet, JobsPath, ""},
				{http.MethodPost, JobsPath, `{"action":"remove","module":"imkerei","purge":false}`},
			} {
				r, _ := http.NewRequest(req.method, "http://supervisor"+req.path, strings.NewReader(req.body))
				resp, err := client.Do(r)
				if err != nil {
					t.Fatal(err)
				}
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				want := tc.status
				if want == http.StatusOK && req.method == http.MethodPost {
					want = http.StatusAccepted
				}
				if resp.StatusCode != want {
					t.Fatalf("%s %s: %d %s, want %d", req.method, req.path, resp.StatusCode, body, want)
				}
				if want == http.StatusForbidden && !strings.Contains(string(body), "peer_not_allowed") {
					t.Fatalf("%s %s: %s", req.method, req.path, body)
				}
			}
			runner.wait()
			if tc.status == http.StatusForbidden {
				if want := "pid=" + strconv.Itoa(os.Getpid()); !strings.Contains(logs.String(), want) || !strings.Contains(logs.String(), "uid="+strconv.Itoa(os.Getuid())) {
					t.Fatalf("log lacks uid and pid: %s", logs.String())
				}
				d.mu.Lock()
				defer d.mu.Unlock()
				if len(d.calls) != 0 {
					t.Fatalf("Docker was asked: %v", d.calls)
				}
			}
		})
	}
}
