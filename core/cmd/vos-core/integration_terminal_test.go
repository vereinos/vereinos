//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/core/internal/supervisor"
	"github.com/vereinos/vereinos/core/internal/terminal"
)

// terminalScope is the label the supervisor of the tests sets on its
// terminal containers (supervisor.labelScope).
const terminalScope = "org.vereinos.terminal-scope"

// scopedDocker is the Docker CLI of the supervisor, limited to the
// containers of one test: every terminal it runs carries the scope
// label, and it lists only those. So the sweeps of serve never touch a
// terminal of somebody else on the same daemon.
type scopedDocker struct {
	*supervisor.CLI
	scope string
}

func (d scopedDocker) RunContainer(ctx context.Context, args []string) error {
	return d.CLI.RunContainer(ctx, append([]string{"--label", terminalScope + "=" + d.scope}, args...))
}

func (d scopedDocker) TerminalContainers(ctx context.Context, filters []string) ([]supervisor.TerminalContainer, error) {
	return d.CLI.TerminalContainers(ctx, append(slices.Clone(filters), terminalScope+"="+d.scope))
}

type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func docker(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "docker", args...).Output()
	return strings.TrimSpace(string(out)), err
}

// TestIntegrationTerminalCore runs the real supervisor (serve with the
// docker CLI, limited to its own containers) and the real core: a
// WebSocket of a signed-in admin runs `vos members list` in the shell,
// and after the WebSocket closes the container is gone. It needs a
// reachable Docker daemon, the go command and a static /bin/busybox; it
// is skipped with -short. Paths must be the same for the daemon: run it
// on the host.
func TestIntegrationTerminalCore(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test, skipped with -short")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if _, err := docker(ctx, "info", "--format", "{{.ServerVersion}}"); err != nil {
		t.Skipf("no Docker daemon: %v", err)
	}
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go command is needed to build vos-supervisor and vos")
	}
	if elf, err := os.ReadFile(supervisor.DefaultBusybox); err != nil || !bytes.HasPrefix(elf, []byte("\x7fELF")) {
		t.Skip("no BusyBox (busybox-static)")
	}
	bin := t.TempDir()
	for _, p := range []string{"vos-supervisor", "vos"} {
		cmd := exec.CommandContext(ctx, gobin, "build", "-o", filepath.Join(bin, p), "github.com/vereinos/vereinos/core/cmd/"+p)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if msg, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", p, err, msg)
		}
	}
	imagesBefore, _ := docker(ctx, "images", "--format", "{{.Repository}}:{{.Tag}}", "vos-terminal")

	var b [4]byte
	_, _ = rand.Read(b[:])
	scope := "it-" + hex.EncodeToString(b[:])
	run, err := os.MkdirTemp("/tmp", "vi")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(run, 0o750); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(run, "s.sock")
	var supLog lockedBuf
	serveCtx, stopServe := context.WithCancel(context.Background())
	served := make(chan int, 1)
	go func() {
		served <- supervisor.Main(serveCtx, []string{"serve", "--socket", socket, "--dir", filepath.Join(run, "state")}, supervisor.Env{
			Docker: scopedDocker{CLI: &supervisor.CLI{}, scope: scope}, Stdout: &supLog, Stderr: &supLog,
			Executable: func() (string, error) { return filepath.Join(bin, "vos-supervisor"), nil },
		})
	}()
	t.Cleanup(func() {
		stopServe()
		select {
		case <-served:
		case <-time.After(30 * time.Second):
			t.Error("serve did not stop")
		}
		cctx, ccancel := context.WithTimeout(context.Background(), time.Minute)
		defer ccancel()
		ids, _ := docker(cctx, "ps", "-aq", "--filter", "label="+terminalScope+"="+scope)
		for _, id := range strings.Fields(ids) {
			_, _ = docker(cctx, "rm", "--force", id)
		}
		after, _ := docker(cctx, "images", "--format", "{{.Repository}}:{{.Tag}}", "vos-terminal")
		for _, img := range strings.Fields(after) {
			if !slices.Contains(strings.Fields(imagesBefore), img) {
				_, _ = docker(cctx, "image", "rm", img)
			}
		}
		_ = os.RemoveAll(run)
		if t.Failed() {
			t.Logf("log of the supervisor:\n%s", supLog.String())
		}
	})
	deadline := time.Now().Add(20 * time.Second)
	for {
		if fi, err := os.Stat(socket); err == nil && fi.Mode().Type() == os.ModeSocket {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("serve did not start:\n%s", supLog.String())
		}
		time.Sleep(50 * time.Millisecond)
	}

	var logs bytes.Buffer
	c := newTestCore(t, storetest.New(t), &logs)
	code := setupCodePattern.FindStringSubmatch(logs.String())
	if code == nil {
		t.Fatal("no setup code")
	}
	c.supervisorSocket = socket
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(func() {
		stopTerminals(c.terminal)
		srv.Close()
	})
	admin := newBrowser(t, h)
	admin.setup(code[1])
	admin.want(admin.do("POST", members.Prefix, map[string]string{"given_name": "Erika", "family_name": "Muster", "joined_on": "2020-01-01"}), http.StatusCreated)

	tc := &terminalCore{t: t, c: c, h: h, url: srv.URL, admin: admin}
	ws, resp, err := tc.dial(admin)
	if err != nil {
		t.Fatalf("dial: %v %v\n%s", err, resp, supLog.String())
	}
	ws.SetReadLimit(1 << 20)
	var out bytes.Buffer
	defer func() {
		if t.Failed() {
			t.Logf("terminal:\n%s", out.String())
		}
	}()
	rctx, rcancel := context.WithTimeout(ctx, time.Minute)
	defer rcancel()
	if err := ws.Write(rctx, websocket.MessageBinary, []byte("vos members list; echo END=$?\n")); err != nil {
		t.Fatal(err)
	}
	marker := regexp.MustCompile(`END=([0-9]+)\r\n`)
	for !marker.Match(out.Bytes()) {
		typ, p, err := ws.Read(rctx)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if typ != websocket.MessageBinary {
			t.Fatalf("message %q", p)
		}
		out.Write(p)
	}
	if m := marker.FindSubmatch(out.Bytes()); string(m[1]) != "0" || !strings.Contains(out.String(), "Muster") {
		t.Fatalf("vos members list: exit %s", m[1])
	}

	tid := ""
	if ids, err := terminal.NewClient(socket).List(ctx); err == nil && len(ids) == 1 {
		tid = ids[0]
	} else {
		t.Fatalf("terminals: %v %v", ids, err)
	}
	_ = ws.Close(websocket.StatusNormalClosure, "")
	deadline = time.Now().Add(30 * time.Second)
	for {
		names, err := docker(ctx, "ps", "-a", "--filter", "label="+terminalScope+"="+scope, "--format", "{{.Names}}")
		if err == nil && names == "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("container of terminal %s still there: %q %v", tid, names, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
