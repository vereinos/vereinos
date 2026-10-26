//go:build unix

package supervisor

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCheckRelayBinary(t *testing.T) {
	static := fakeELF(t, false)
	b, err := checkRelayBinary(Env{Executable: func() (string, error) { return static, nil }})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(static)
	sum := sha256.Sum256(data)
	if b.path != static || b.tag != "vos-relay:"+hex.EncodeToString(sum[:])[:12] {
		t.Fatalf("binary: %+v", b)
	}

	notELF := filepath.Join(t.TempDir(), "script")
	if err := os.WriteFile(notELF, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct{ path, want string }{
		"dynamic": {fakeELF(t, true), "CGO_ENABLED=0"},
		"not ELF": {notELF, "not a Linux (ELF) program"},
	} {
		_, err := checkRelayBinary(Env{Executable: func() (string, error) { return tc.path, nil }})
		var ue *usageError
		if !errors.As(err, &ue) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A dynamically linked supervisor cannot install a module with ingress:
// exit 2 before Docker is asked.
func TestInstallRefusesDynamicBinary(t *testing.T) {
	d := newFake()
	dynamic := fakeELF(t, true)
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), []string{"install", "--manifest", writeManifest(t, imkereiIngress(t)), "--dir", privateDir(t),
		"--ingress-dir", filepath.Join(privateDir(t), "ingress")},
		Env{Docker: d, Stdout: &stdout, Stderr: &stderr, Getenv: func(string) string { return "" },
			Executable: func() (string, error) { return dynamic, nil }})
	if code != 2 || !strings.Contains(stderr.String(), "CGO_ENABLED=0") || len(d.pulls) != 0 || d.ups != 0 {
		t.Fatalf("exit %d, pulls %v, ups %d: %s", code, d.pulls, d.ups, stderr.String())
	}
}

func TestRelayImage(t *testing.T) {
	d := newFake()
	bin := fakeELF(t, false)
	b, err := checkRelayBinary(Env{Executable: func() (string, error) { return bin, nil }})
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	id, err := relayImage(context.Background(), d, b, log)
	if err != nil || !digestPattern.MatchString(id) {
		t.Fatalf("image %q: %v", id, err)
	}
	if len(d.imports) != 1 || d.imports[0] != b.tag+` ENTRYPOINT ["/vos-supervisor"]` || len(d.pulls) != 0 {
		t.Fatalf("imports %v, pulls %v", d.imports, d.pulls)
	}
	// Exactly one file: the binary, executable, owned by root.
	tr := tar.NewReader(bytes.NewReader(d.imported))
	hdr, err := tr.Next()
	if err != nil {
		t.Fatal(err)
	}
	content, _ := io.ReadAll(tr)
	want, _ := os.ReadFile(bin)
	if hdr.Name != "vos-supervisor" || hdr.Mode != 0o755 || hdr.Uid != 0 || hdr.Gid != 0 || hdr.Typeflag != tar.TypeReg || !bytes.Equal(content, want) {
		t.Fatalf("archive entry %+v", hdr)
	}
	if _, err := tr.Next(); err != io.EOF {
		t.Fatalf("more than one file: %v", err)
	}
	// An existing image is used again.
	again, err := relayImage(context.Background(), d, b, log)
	if err != nil || again != id || len(d.imports) != 1 {
		t.Fatalf("second call: %q %v, imports %v", again, err, d.imports)
	}
}

// relaySocketDir returns a short private directory for relay sockets.
func relaySocketDir(t *testing.T) string { return socketDir(t) }

// startRelay runs the relay command on a new socket to the TCP address
// to; stop cancels it and returns the exit code.
func startRelay(t *testing.T, to string) (socket string, stderr *lockedBuffer, stop func() int) {
	t.Helper()
	socket = filepath.Join(relaySocketDir(t), "http.sock")
	ctx, cancel := context.WithCancel(context.Background())
	stderr = &lockedBuffer{}
	done := make(chan int, 1)
	go func() {
		done <- Main(ctx, []string{"relay", "--listen", socket, "--to", to}, Env{Stdout: io.Discard, Stderr: stderr})
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if fi, err := os.Lstat(socket); err == nil && fi.Mode()&os.ModeSocket != 0 {
			break
		}
		select {
		case code := <-done:
			cancel()
			t.Fatalf("relay ended with %d: %s", code, stderr.String())
		default:
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("no socket: %s", stderr.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
	var once sync.Once
	code := -1
	stop = func() int {
		once.Do(func() {
			cancel()
			select {
			case code = <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("relay did not stop")
			}
		})
		return code
	}
	t.Cleanup(func() { stop() })
	return socket, stderr, stop
}

// upstream is a TCP server that hands every accepted connection to the test.
func upstream(t *testing.T) (string, chan net.Conn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	conns := make(chan net.Conn, 100)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns <- c
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		for {
			select {
			case c := <-conns:
				_ = c.Close()
			default:
				return
			}
		}
	})
	return ln.Addr().String(), conns
}

func accepted(t *testing.T, conns chan net.Conn) net.Conn {
	t.Helper()
	select {
	case c := <-conns:
		return c
	case <-time.After(5 * time.Second):
		t.Fatal("the relay did not connect upstream")
		return nil
	}
}

func TestRelayPassesBytesAndHalfClose(t *testing.T) {
	to, conns := upstream(t)
	socket, stderr, stop := startRelay(t, to)
	if fi, err := os.Lstat(socket); err != nil || fi.Mode().Perm() != 0o666 {
		t.Fatalf("socket mode: %v %v", fi.Mode(), err)
	}

	c, err := net.Dial("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write([]byte("GET / HTTP/1.0\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	// The client is done sending: the module must see the end, not wait.
	if err := c.(*net.UnixConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	up := accepted(t, conns)
	defer up.Close()
	_ = up.SetDeadline(time.Now().Add(5 * time.Second))
	got, err := io.ReadAll(up)
	if err != nil || string(got) != "GET / HTTP/1.0\r\n\r\n" {
		t.Fatalf("upstream read %q %v", got, err)
	}
	// The answer still flows after the half-close, then the end.
	if _, err := up.Write([]byte("HTTP/1.0 200 OK\r\n\r\nhello")); err != nil {
		t.Fatal(err)
	}
	_ = up.(*net.TCPConn).CloseWrite()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	answer, err := io.ReadAll(c)
	if err != nil || string(answer) != "HTTP/1.0 200 OK\r\n\r\nhello" {
		t.Fatalf("client read %q %v", answer, err)
	}

	if code := stop(); code != 0 {
		t.Fatalf("relay exit %d: %s", code, stderr.String())
	}
	if _, err := os.Lstat(socket); !os.IsNotExist(err) {
		t.Fatalf("socket left after SIGTERM: %v", err)
	}
	// Neither the address of the module nor content in the log.
	for _, s := range []string{to, "127.0.0.1", "hello", "GET", socket} {
		if strings.Contains(stderr.String(), s) {
			t.Errorf("log shows %q:\n%s", s, stderr.String())
		}
	}
}

func TestRelayLimitsConnections(t *testing.T) {
	to, conns := upstream(t)
	socket, _, stop := startRelay(t, to)
	var clients []net.Conn
	t.Cleanup(func() {
		for _, c := range clients {
			_ = c.Close()
		}
	})
	// Each client sends its number, so the test knows which module
	// connection belongs to it.
	dial := func(i int) net.Conn {
		c, err := net.Dial("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		clients = append(clients, c)
		if _, err := fmt.Fprintf(c, "%03d", i); err != nil {
			t.Fatal(err)
		}
		return c
	}
	read := func(up net.Conn) string {
		t.Helper()
		_ = up.SetReadDeadline(time.Now().Add(5 * time.Second))
		b := make([]byte, 3)
		if _, err := io.ReadFull(up, b); err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for i := range relayMaxConns {
		dial(i)
	}
	ups := map[string]net.Conn{}
	for range relayMaxConns {
		up := accepted(t, conns)
		ups[read(up)] = up
	}
	if len(ups) != relayMaxConns {
		t.Fatalf("%d distinct connections", len(ups))
	}
	// The 65th connection waits: the module sees nothing of it.
	dial(relayMaxConns)
	select {
	case c := <-conns:
		_ = c.Close()
		t.Fatal("a 65th connection reached the module")
	case <-time.After(300 * time.Millisecond):
	}
	// Once one ends on both sides, it goes through.
	_ = clients[0].Close()
	_ = ups["000"].Close()
	if got := read(accepted(t, conns)); got != fmt.Sprintf("%03d", relayMaxConns) {
		t.Fatalf("waiting connection sent %q", got)
	}
	// SIGTERM with connections the module holds open: they end after the drain.
	start := time.Now()
	if code := stop(); code != 0 || time.Since(start) > relayDrain+3*time.Second {
		t.Fatalf("stop: exit %d after %s", code, time.Since(start))
	}
}

func TestRelayModuleDown(t *testing.T) {
	// A port nobody listens on.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	to := ln.Addr().String()
	_ = ln.Close()
	socket, stderr, _ := startRelay(t, to)
	c, err := net.Dial("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadAll(c); err != nil {
		t.Fatalf("connection not closed: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(stderr.String(), "did not accept") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(stderr.String(), "connection refused") || strings.Contains(stderr.String(), to) {
		t.Fatalf("log: %s", stderr.String())
	}
}

func TestRelayRefuses(t *testing.T) {
	dir := relaySocketDir(t)
	file := filepath.Join(dir, "http.sock")
	if err := os.WriteFile(file, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{
		"regular file":  {"--listen", file, "--to", "imkerei:3000"},
		"relative path": {"--listen", "http.sock", "--to", "imkerei:3000"},
		"unclean path":  {"--listen", dir + "/../http.sock", "--to", "imkerei:3000"},
		"no port":       {"--listen", filepath.Join(dir, "a.sock"), "--to", "imkerei"},
		"port 0":        {"--listen", filepath.Join(dir, "a.sock"), "--to", "imkerei:0"},
		"no host":       {"--listen", filepath.Join(dir, "a.sock"), "--to", ":3000"},
		"too long":      {"--listen", "/" + strings.Repeat("a", 110), "--to", "imkerei:3000"},
	} {
		var stderr bytes.Buffer
		if code := Main(context.Background(), append([]string{"relay"}, args...), Env{Stdout: io.Discard, Stderr: &stderr}); code != 2 {
			t.Errorf("%s: exit %d: %s", name, code, stderr.String())
		}
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "keep me" {
		t.Fatalf("regular file changed: %q %v", data, err)
	}
}

// A socket left behind by an earlier relay is replaced.
func TestRelayReplacesOldSocket(t *testing.T) {
	dir := relaySocketDir(t)
	socket := filepath.Join(dir, "http.sock")
	old, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	old.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = old.Close()
	to, conns := upstream(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan int, 1)
	go func() {
		done <- Main(ctx, []string{"relay", "--listen", socket, "--to", to}, Env{Stdout: io.Discard, Stderr: io.Discard})
	}()
	var c net.Conn
	deadline := time.Now().Add(5 * time.Second)
	for {
		if c, err = net.Dial("unix", socket); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("relay not listening: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer c.Close()
	accepted(t, conns).Close()
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("exit %d", code)
	}
}
