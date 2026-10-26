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
// to, with further flags extra; stop cancels it and returns the exit code.
func startRelay(t *testing.T, to string, extra ...string) (socket string, stderr *lockedBuffer, stop func() int) {
	t.Helper()
	socket = filepath.Join(relaySocketDir(t), "http.sock")
	ctx, cancel := context.WithCancel(context.Background())
	stderr = &lockedBuffer{}
	done := make(chan int, 1)
	go func() {
		done <- Main(ctx, append([]string{"relay", "--listen", socket, "--to", to}, extra...), Env{Stdout: io.Discard, Stderr: stderr})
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
		"regular file":      {"--listen", file, "--to", "imkerei:3000"},
		"relative path":     {"--listen", "http.sock", "--to", "imkerei:3000"},
		"unclean path":      {"--listen", dir + "/../http.sock", "--to", "imkerei:3000"},
		"no port":           {"--listen", filepath.Join(dir, "a.sock"), "--to", "imkerei"},
		"port 0":            {"--listen", filepath.Join(dir, "a.sock"), "--to", "imkerei:0"},
		"no host":           {"--listen", filepath.Join(dir, "a.sock"), "--to", ":3000"},
		"too long":          {"--listen", "/" + strings.Repeat("a", 110), "--to", "imkerei:3000"},
		"core-listen alone": {"--listen", filepath.Join(dir, "a.sock"), "--to", "imkerei:3000", "--core-listen", ":8080"},
		"core-to alone":     {"--listen", filepath.Join(dir, "a.sock"), "--to", "imkerei:3000", "--core-to", filepath.Join(dir, "core.sock")},
		"core-listen port":  {"--listen", filepath.Join(dir, "a.sock"), "--to", "imkerei:3000", "--core-listen", ":0", "--core-to", filepath.Join(dir, "core.sock")},
		"core-listen form":  {"--listen", filepath.Join(dir, "a.sock"), "--to", "imkerei:3000", "--core-listen", "8080", "--core-to", filepath.Join(dir, "core.sock")},
		"core-to relative":  {"--listen", filepath.Join(dir, "a.sock"), "--to", "imkerei:3000", "--core-listen", ":8080", "--core-to", "core.sock"},
		"core-to unclean":   {"--listen", filepath.Join(dir, "a.sock"), "--to", "imkerei:3000", "--core-listen", ":8080", "--core-to", dir + "/../core.sock"},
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

// freeAddr returns a TCP address on the loopback that was free a moment ago.
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

// startRelayCore runs the relay with the way back to the core: it listens
// on the returned TCP address and passes on to coreSock, which the test
// creates or not.
func startRelayCore(t *testing.T) (addr, coreSock string, stderr *lockedBuffer, stop func() int) {
	t.Helper()
	to, _ := upstream(t)
	coreSock = filepath.Join(relaySocketDir(t), "core.sock")
	addr = freeAddr(t)
	_, stderr, stop = startRelay(t, to, "--core-listen", addr, "--core-to", coreSock)
	return addr, coreSock, stderr, stop
}

// dialCore connects to the TCP side of the relay, waiting for it to listen.
func dialCore(t *testing.T, addr string) net.Conn {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			t.Cleanup(func() { _ = c.Close() })
			return c
		}
		if time.Now().After(deadline) {
			t.Fatalf("relay does not listen for the core: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// coreServer listens on path as the core would and hands every accepted
// connection to the test.
func coreServer(t *testing.T, path string) chan net.Conn {
	t.Helper()
	ln, err := net.Listen("unix", path)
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
	return conns
}

func TestRelayCorePassesBytesAndHalfClose(t *testing.T) {
	addr, coreSock, stderr, stop := startRelayCore(t)
	conns := coreServer(t, coreSock)
	c := dialCore(t, addr)
	if _, err := c.Write([]byte("GET /oidc/jwks HTTP/1.0\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	if err := c.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	core := accepted(t, conns)
	defer core.Close()
	_ = core.SetDeadline(time.Now().Add(5 * time.Second))
	got, err := io.ReadAll(core)
	if err != nil || string(got) != "GET /oidc/jwks HTTP/1.0\r\n\r\n" {
		t.Fatalf("core read %q %v", got, err)
	}
	if _, err := core.Write([]byte("HTTP/1.0 200 OK\r\n\r\nkeys")); err != nil {
		t.Fatal(err)
	}
	_ = core.(*net.UnixConn).CloseWrite()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	answer, err := io.ReadAll(c)
	if err != nil || string(answer) != "HTTP/1.0 200 OK\r\n\r\nkeys" {
		t.Fatalf("module read %q %v", answer, err)
	}
	if code := stop(); code != 0 {
		t.Fatalf("relay exit %d: %s", code, stderr.String())
	}
	// SIGTERM ends the way back as well.
	if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		_ = c.Close()
		t.Fatal("still listening for the core after SIGTERM")
	}
	for _, s := range []string{coreSock, "jwks", "keys", "127.0.0.1"} {
		if strings.Contains(stderr.String(), s) {
			t.Errorf("log shows %q:\n%s", s, stderr.String())
		}
	}
}

// Without the socket of the core the connection is closed and the relay
// goes on; the next connection after the core came up goes through.
func TestRelayCoreMissingSocket(t *testing.T) {
	addr, coreSock, stderr, _ := startRelayCore(t)
	c := dialCore(t, addr)
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadAll(c); err != nil {
		t.Fatalf("connection not closed: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(stderr.String(), "the core did not accept") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if log := stderr.String(); !strings.Contains(log, "no such file or directory") || strings.Contains(log, coreSock) {
		t.Fatalf("log: %s", log)
	}
	conns := coreServer(t, coreSock)
	c = dialCore(t, addr)
	if _, err := c.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	accepted(t, conns).Close()
}

func TestRelayCoreLimitsConnections(t *testing.T) {
	addr, coreSock, _, stop := startRelayCore(t)
	conns := coreServer(t, coreSock)
	var clients []net.Conn
	dial := func(i int) {
		c := dialCore(t, addr)
		clients = append(clients, c)
		if _, err := fmt.Fprintf(c, "%03d", i); err != nil {
			t.Fatal(err)
		}
	}
	read := func(c net.Conn) string {
		t.Helper()
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		b := make([]byte, 3)
		if _, err := io.ReadFull(c, b); err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	cores := map[string]net.Conn{}
	for i := range relayCoreMaxConns {
		dial(i)
		c := accepted(t, conns)
		cores[read(c)] = c
	}
	if relayCoreMaxConns != 16 || len(cores) != 16 {
		t.Fatalf("%d connections, limit %d", len(cores), relayCoreMaxConns)
	}
	// The 17th waits: the core sees nothing of it.
	dial(relayCoreMaxConns)
	select {
	case c := <-conns:
		_ = c.Close()
		t.Fatal("a 17th connection reached the core")
	case <-time.After(300 * time.Millisecond):
	}
	_ = clients[0].Close()
	_ = cores["000"].Close()
	if got := read(accepted(t, conns)); got != fmt.Sprintf("%03d", relayCoreMaxConns) {
		t.Fatalf("waiting connection sent %q", got)
	}
	start := time.Now()
	if code := stop(); code != 0 || time.Since(start) > relayDrain+3*time.Second {
		t.Fatalf("stop: exit %d after %s", code, time.Since(start))
	}
}

// startRelayTCP runs the relay over TCP (development): it listens on the
// returned address for the core and on coreListen for the module, which
// it passes on to coreTo. stop cancels it and returns the exit code.
func startRelayTCP(t *testing.T, to, coreListen, coreTo string) (listen string, stderr *lockedBuffer, stop func() int) {
	t.Helper()
	listen = freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	stderr = &lockedBuffer{}
	done := make(chan int, 1)
	go func() {
		done <- Main(ctx, []string{"relay", "--listen-tcp", listen, "--to", to, "--core-listen", coreListen, "--core-to-tcp", coreTo},
			Env{Stdout: io.Discard, Stderr: stderr})
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		// Not by dialing: that would reach module and core.
		if strings.Contains(stderr.String(), "relay ready") {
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
			t.Fatalf("relay not listening: %s", stderr.String())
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
	return listen, stderr, stop
}

// tcpServer listens on addr and hands every accepted connection to the test.
func tcpServer(t *testing.T, addr string) chan net.Conn {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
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
	return conns
}

// exchange sends req from client, half-closes, expects it at server,
// answers resp, half-closes and expects that at the client.
func exchange(t *testing.T, client net.Conn, conns chan net.Conn, req, resp string) {
	t.Helper()
	if _, err := client.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	if err := client.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	server := accepted(t, conns)
	defer server.Close()
	_ = server.SetDeadline(time.Now().Add(5 * time.Second))
	got, err := io.ReadAll(server)
	if err != nil || string(got) != req {
		t.Fatalf("server read %q %v", got, err)
	}
	if _, err := server.Write([]byte(resp)); err != nil {
		t.Fatal(err)
	}
	_ = server.(*net.TCPConn).CloseWrite()
	_ = client.SetDeadline(time.Now().Add(5 * time.Second))
	answer, err := io.ReadAll(client)
	if err != nil || string(answer) != resp {
		t.Fatalf("client read %q %v", answer, err)
	}
}

// Acceptance 3: over TCP both ways pass bytes with half-close; nothing
// of addresses or content in the log.
func TestRelayTCPPassesBytesAndHalfClose(t *testing.T) {
	to, modConns := upstream(t)
	coreAddr := freeAddr(t)
	coreConns := tcpServer(t, coreAddr)
	coreListen := freeAddr(t)
	listen, stderr, stop := startRelayTCP(t, to, coreListen, coreAddr)

	c, err := net.Dial("tcp", listen)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	exchange(t, c, modConns, "GET / HTTP/1.0\r\n\r\n", "HTTP/1.0 200 OK\r\n\r\nhello")
	m := dialCore(t, coreListen)
	exchange(t, m, coreConns, "GET /oidc/jwks HTTP/1.0\r\n\r\n", "HTTP/1.0 200 OK\r\n\r\nkeys")

	if code := stop(); code != 0 {
		t.Fatalf("relay exit %d: %s", code, stderr.String())
	}
	for _, addr := range []string{listen, coreListen} {
		if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			_ = c.Close()
			t.Fatalf("still listening on %s after SIGTERM", addr)
		}
	}
	for _, s := range []string{to, coreAddr, "127.0.0.1", "hello", "keys", "jwks", "GET"} {
		if strings.Contains(stderr.String(), s) {
			t.Errorf("log shows %q:\n%s", s, stderr.String())
		}
	}
}

// Acceptance 3: without the core the connection is closed and the relay
// goes on; once the core is there the next one goes through. The 17th
// connection to the core waits.
func TestRelayTCPCoreMissingAndLimit(t *testing.T) {
	to, _ := upstream(t)
	coreAddr, coreListen := freeAddr(t), freeAddr(t)
	_, stderr, stop := startRelayTCP(t, to, coreListen, coreAddr)
	c := dialCore(t, coreListen)
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadAll(c); err != nil {
		t.Fatalf("connection not closed: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(stderr.String(), "the core did not accept") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if log := stderr.String(); !strings.Contains(log, "connection refused") || strings.Contains(log, coreAddr) {
		t.Fatalf("log: %s", log)
	}

	conns := tcpServer(t, coreAddr)
	var clients []net.Conn
	read := func(c net.Conn) string {
		t.Helper()
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		b := make([]byte, 3)
		if _, err := io.ReadFull(c, b); err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	cores := map[string]net.Conn{}
	for i := range relayCoreMaxConns + 1 {
		c := dialCore(t, coreListen)
		clients = append(clients, c)
		if _, err := fmt.Fprintf(c, "%03d", i); err != nil {
			t.Fatal(err)
		}
		if i < relayCoreMaxConns {
			core := accepted(t, conns)
			cores[read(core)] = core
		}
	}
	select {
	case c := <-conns:
		_ = c.Close()
		t.Fatal("a 17th connection reached the core")
	case <-time.After(300 * time.Millisecond):
	}
	_ = clients[0].Close()
	_ = cores["000"].Close()
	if got := read(accepted(t, conns)); got != fmt.Sprintf("%03d", relayCoreMaxConns) {
		t.Fatalf("waiting connection sent %q", got)
	}
	if code := stop(); code != 0 {
		t.Fatalf("stop: exit %d", code)
	}
}

// Acceptance 3: each way takes a socket or TCP, never both.
func TestRelayTCPRefuses(t *testing.T) {
	dir := relaySocketDir(t)
	sock, coreSock := filepath.Join(dir, "http.sock"), filepath.Join(dir, "core.sock")
	for name, args := range map[string][]string{
		"listen and listen-tcp":   {"--listen", sock, "--listen-tcp", "127.0.0.1:18400", "--to", "imkerei:3000"},
		"neither listen":          {"--to", "imkerei:3000"},
		"listen-tcp without port": {"--listen-tcp", "127.0.0.1", "--to", "imkerei:3000"},
		"listen-tcp port 0":       {"--listen-tcp", ":0", "--to", "imkerei:3000"},
		"core-to and core-to-tcp": {"--listen-tcp", ":8081", "--to", "imkerei:3000", "--core-listen", ":8080", "--core-to", coreSock, "--core-to-tcp", "host.docker.internal:18401"},
		"core-to-tcp alone":       {"--listen-tcp", ":8081", "--to", "imkerei:3000", "--core-to-tcp", "host.docker.internal:18401"},
		"core-to-tcp no host":     {"--listen-tcp", ":8081", "--to", "imkerei:3000", "--core-listen", ":8080", "--core-to-tcp", ":18401"},
		"core-to-tcp no port":     {"--listen-tcp", ":8081", "--to", "imkerei:3000", "--core-listen", ":8080", "--core-to-tcp", "host.docker.internal"},
	} {
		var stderr bytes.Buffer
		if code := Main(context.Background(), append([]string{"relay"}, args...), Env{Stdout: io.Discard, Stderr: &stderr}); code != 2 {
			t.Errorf("%s: exit %d: %s", name, code, stderr.String())
		}
	}
	if _, err := os.Lstat(sock); !os.IsNotExist(err) {
		t.Fatalf("socket made: %v", err)
	}
}
