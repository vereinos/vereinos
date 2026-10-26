//go:build unix

package backchannel

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// shortDir returns a private directory short enough for socket paths.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "vb")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type testManager struct {
	*Manager
	dir  string
	tick chan time.Time
	logs *lockedBuffer
}

func newTestManager(t *testing.T, h http.Handler) *testManager {
	t.Helper()
	tm := &testManager{dir: shortDir(t), tick: make(chan time.Time), logs: &lockedBuffer{}}
	if h == nil {
		h = echo
	}
	m, err := New(Options{Dir: tm.dir, Handler: h, Tick: tm.tick, Logger: slog.New(slog.NewTextHandler(tm.logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	tm.Manager = m
	t.Cleanup(func() { _ = m.Close() })
	return tm
}

// mkdir makes the socket directory of id as the supervisor does.
func (tm *testManager) mkdir(t *testing.T, id string) string {
	t.Helper()
	dir := filepath.Join(tm.dir, id)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, os.ModeSticky|0o733); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, SocketName)
}

// check runs the regular check now, as a tick would.
func (tm *testManager) check() {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.Manager.check()
}

func client(socket string) *http.Client {
	return &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
	}}
}

// get asks the core over socket and returns status and the module the
// handler saw.
func get(t *testing.T, socket string) (int, string) {
	t.Helper()
	res, err := client(socket).Get("http://core:8080/oidc/jwks")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode, res.Header.Get("X-Module")
}

func isSocket(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.Mode()&os.ModeSocket != 0
}

func TestManagerServesModule(t *testing.T) {
	tm := newTestManager(t, nil)
	sock := tm.mkdir(t, "imkerei")
	tm.Sync([]string{"imkerei", "kasse"})
	fi, err := os.Lstat(sock)
	if err != nil || fi.Mode() != os.ModeSocket|0o666 {
		t.Fatalf("socket: %v %v", fi, err)
	}
	if code, mod := get(t, sock); code != http.StatusOK || mod != "imkerei" {
		t.Fatalf("request: %d %q", code, mod)
	}
	// kasse has no directory yet: nothing is created for it.
	if _, err := os.Lstat(filepath.Join(tm.dir, "kasse")); !os.IsNotExist(err) {
		t.Fatalf("directory of kasse: %v", err)
	}
	// It is served from the next tick after the supervisor made it.
	ksock := tm.mkdir(t, "kasse")
	tm.tick <- time.Now()
	deadline := time.Now().Add(5 * time.Second)
	for !isSocket(ksock) {
		if time.Now().After(deadline) {
			t.Fatal("kasse not served after the tick")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if code, mod := get(t, ksock); code != http.StatusOK || mod != "kasse" {
		t.Fatalf("kasse: %d %q", code, mod)
	}
	// A Sync again changes nothing for a module still served.
	tm.Sync([]string{"imkerei", "kasse"})
	if fi2, err := os.Lstat(sock); err != nil || !os.SameFile(fi, fi2) {
		t.Fatal("socket made anew")
	}
	if err := tm.Close(); err != nil {
		t.Fatal(err)
	}
	if isSocket(sock) || isSocket(ksock) {
		t.Fatal("sockets left after Close")
	}
	for _, s := range []string{tm.dir, "/oidc"} {
		if strings.Contains(tm.logs.String(), s) {
			t.Errorf("log shows %q: %s", s, tm.logs.String())
		}
	}
}

func TestManagerRemovesModule(t *testing.T) {
	// The handler holds the request until the test lets it go.
	release := make(chan struct{})
	entered := make(chan struct{}, 1)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			entered <- struct{}{}
			select {
			case <-release:
			case <-r.Context().Done():
			}
		}
	})
	tm := newTestManager(t, h)
	sock := tm.mkdir(t, "imkerei")
	tm.Sync([]string{"imkerei"})
	// An idle connection without a complete request.
	idle, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()
	slow := make(chan error, 1)
	go func() {
		res, err := client(sock).Get("http://core:8080/slow")
		if err == nil {
			res.Body.Close()
		}
		slow <- err
	}()
	<-entered
	start := time.Now()
	tm.Sync(nil)
	if time.Since(start) > time.Second {
		t.Fatalf("Sync waited %s for open requests", time.Since(start))
	}
	if _, err := os.Lstat(sock); !os.IsNotExist(err) {
		t.Fatalf("socket still there: %v", err)
	}
	if _, err := net.Dial("unix", sock); err == nil {
		t.Fatal("new connection accepted")
	}
	// The open request ends after at most 5 seconds.
	select {
	case <-slow:
	case <-time.After(shutdownTimeout + 2*time.Second):
		t.Fatal("open request still running")
	}
	_ = idle.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := idle.Read(make([]byte, 1)); err == nil {
		t.Fatal("idle connection still open")
	}
	close(release)
	if time.Since(start) > shutdownTimeout+2*time.Second {
		t.Fatalf("took %s", time.Since(start))
	}
	// The directory stays: it belongs to the supervisor.
	if _, err := os.Lstat(filepath.Dir(sock)); err != nil {
		t.Fatal(err)
	}
}

func TestManagerLeavesForeignFiles(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T, sock string){
		"regular file": func(t *testing.T, sock string) {
			if err := os.WriteFile(sock, []byte("keep me"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"symlink": func(t *testing.T, sock string) {
			target := filepath.Join(shortDir(t), "target")
			if err := os.WriteFile(target, []byte("keep me"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, sock); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			tm := newTestManager(t, nil)
			sock := tm.mkdir(t, "imkerei")
			setup(t, sock)
			before, _ := os.Lstat(sock)
			tm.Sync([]string{"imkerei"})
			tm.check()
			_ = tm.Close()
			after, err := os.Lstat(sock)
			if err != nil || !os.SameFile(before, after) || after.Mode() != before.Mode() {
				t.Fatalf("changed: %v %v", after, err)
			}
			if data, err := os.ReadFile(sock); err != nil || string(data) != "keep me" {
				t.Fatalf("content: %q %v", data, err)
			}
			// Warned once, with the module, without the path.
			log := tm.logs.String()
			if strings.Count(log, "did not create") != 1 || !strings.Contains(log, "module=imkerei") || strings.Contains(log, tm.dir) {
				t.Fatalf("log: %s", log)
			}
		})
	}
	t.Run("directory is a symlink", func(t *testing.T) {
		tm := newTestManager(t, nil)
		target := shortDir(t)
		if err := os.Symlink(target, filepath.Join(tm.dir, "imkerei")); err != nil {
			t.Fatal(err)
		}
		tm.Sync([]string{"imkerei"})
		if entries, _ := os.ReadDir(target); len(entries) != 0 {
			t.Fatalf("followed the symlink: %v", entries)
		}
	})
	t.Run("directory is a file", func(t *testing.T) {
		tm := newTestManager(t, nil)
		if err := os.WriteFile(filepath.Join(tm.dir, "imkerei"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		tm.Sync([]string{"imkerei"})
		tm.check()
	})
}

// A socket an earlier vos-core left behind is replaced.
func TestManagerReplacesOwnOldSocket(t *testing.T) {
	tm := newTestManager(t, nil)
	sock := tm.mkdir(t, "imkerei")
	old, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	old.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = old.Close()
	tm.Sync([]string{"imkerei"})
	if code, mod := get(t, sock); code != http.StatusOK || mod != "imkerei" {
		t.Fatalf("request: %d %q", code, mod)
	}
}

// The socket is removed or replaced while the Manager serves it: it
// listens anew, and a socket someone else put there is not removed when
// the Manager stops.
func TestManagerSocketGoneOrReplaced(t *testing.T) {
	tm := newTestManager(t, nil)
	sock := tm.mkdir(t, "imkerei")
	tm.Sync([]string{"imkerei"})
	if err := os.Remove(sock); err != nil {
		t.Fatal(err)
	}
	tm.check()
	if code, _ := get(t, sock); code != http.StatusOK {
		t.Fatalf("after removal: %d", code)
	}
	// Someone else puts a socket there.
	if err := os.Remove(sock); err != nil {
		t.Fatal(err)
	}
	other, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	other.(*net.UnixListener).SetUnlinkOnClose(false)
	defer other.Close()
	theirs, _ := os.Lstat(sock)
	tm.Sync(nil)
	if err := tm.Close(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(sock); err != nil || !os.SameFile(fi, theirs) {
		t.Fatalf("the foreign socket went: %v", err)
	}
}

// Who sends no header is cut off after 5 seconds; at most MaxConns
// connections are served at once.
func TestManagerConnectionLimits(t *testing.T) {
	tm := newTestManager(t, nil)
	sock := tm.mkdir(t, "imkerei")
	tm.Sync([]string{"imkerei"})
	var conns []net.Conn
	defer func() {
		for _, c := range conns {
			_ = c.Close()
		}
	}()
	for range MaxConns {
		c, err := net.Dial("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
		// Half a request line, never finished.
		if _, err := c.Write([]byte("GET /oidc/jwks HTTP/1.1\r\n")); err != nil {
			t.Fatal(err)
		}
	}
	// The 17th connects (backlog) but gets no answer while the others
	// hold their slots.
	extra, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer extra.Close()
	if _, err := extra.Write([]byte("GET /oidc/jwks HTTP/1.1\r\nHost: core\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	_ = extra.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	if n, _ := extra.Read(make([]byte, 1)); n != 0 {
		t.Fatal("a 17th connection was served")
	}
	start := time.Now()
	for _, c := range conns {
		_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, _ = io.Copy(io.Discard, c)
	}
	if d := time.Since(start); d < 3*time.Second || d > 8*time.Second {
		t.Fatalf("connections without headers closed after %s, want about 5 s", d)
	}
	// Now the waiting one is served.
	_ = extra.SetReadDeadline(time.Now().Add(5 * time.Second))
	res, err := http.ReadResponse(bufio.NewReader(extra), nil)
	if err != nil || res.StatusCode != http.StatusOK || res.Header.Get("X-Module") != "imkerei" {
		t.Fatalf("waiting connection: %v %v", res, err)
	}
}

func TestManagerOnlyValidIDs(t *testing.T) {
	tm := newTestManager(t, nil)
	tm.mkdir(t, "core")
	tm.Sync([]string{"core", "../x", "Imkerei"})
	if isSocket(filepath.Join(tm.dir, "core", SocketName)) {
		t.Error("socket for the reserved ID core")
	}
	// A socket path over 103 bytes.
	deep := filepath.Join(shortDir(t), strings.Repeat("d", 70))
	if err := os.Mkdir(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("a", 32)
	if err := os.Mkdir(filepath.Join(deep, id), 0o700); err != nil {
		t.Fatal(err)
	}
	m, err := New(Options{Dir: deep, Handler: echo, Tick: make(chan time.Time), Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Sync([]string{id})
	if entries, _ := os.ReadDir(filepath.Join(deep, id)); len(entries) != 0 {
		t.Fatalf("socket with a path too long: %v", entries)
	}
}

func TestNewRefuses(t *testing.T) {
	for name, o := range map[string]Options{
		"relative dir": {Dir: "ingress", Handler: echo},
		"no handler":   {Dir: "/run/x"},
	} {
		if _, err := New(o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
