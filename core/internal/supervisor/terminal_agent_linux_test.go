package supervisor

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/termframe"
)

// agentRun is an agent of a test with its log and its client connection.
type agentRun struct {
	cfg  agentConfig
	log  *lockedBuffer
	done chan error
	conn net.Conn
	out  bytes.Buffer
	// code is the exit code of the end frame, nil before it came.
	code *int
}

// startAgent runs an agent with short limits in temporary directories,
// connects to it and sends the init frame with token.
func startAgent(t *testing.T, token string, change func(*agentConfig)) *agentRun {
	t.Helper()
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	if _, err := os.Stat("/dev/ptmx"); err != nil {
		t.Skip("no /dev/ptmx")
	}
	cfg := agentConfig{dir: socketDir(t), coreAddr: "127.0.0.1:0", shell: "/bin/sh", home: t.TempDir(),
		idle: time.Minute, maxLife: time.Minute, grace: 500 * time.Millisecond, initTimeout: 5 * time.Second}
	if change != nil {
		change(&cfg)
	}
	a := &agentRun{cfg: cfg, log: &lockedBuffer{}, done: make(chan error, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { a.done <- runAgent(ctx, cfg, slog.New(slog.NewTextHandler(a.log, nil))) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-a.done:
		case <-time.After(10 * time.Second):
			t.Errorf("agent did not stop%s", a.diag())
		}
	})
	sock := filepath.Join(cfg.dir, PTYSocketName)
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, err := net.Dial("unix", sock)
		if err == nil {
			a.conn = c
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("agent does not listen: %v%s", err, a.diag())
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Cleanup(func() { _ = a.conn.Close() })
	// The socket accepts as soon as it listens, before listenPTY sets its
	// mode: under load the test saw it with 0777 (umask 0) in 1 of 200
	// runs, so it waits for 0666 rather than reading the mode once.
	for {
		fi, err := os.Lstat(sock)
		if err == nil && fi.Mode().Perm() == 0o666 {
			break
		}
		if time.Now().After(deadline) {
			t.Errorf("pty.sock: %v %v%s", fi, err, a.diag())
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.send(t, termframe.Init, []byte(`{"token":"`+token+`"}`))
	return a
}

// diag is the agent's log and the output so far, for failure messages: a
// failure under load is rare, and both show where the agent stood.
func (a *agentRun) diag() string {
	return fmt.Sprintf("\nagent log:\n%s\noutput so far: %q", a.log.String(), a.out.String())
}

func (a *agentRun) send(t *testing.T, typ byte, p []byte) {
	t.Helper()
	if _, err := a.conn.Write(termframe.Append(nil, typ, p)); err != nil {
		t.Fatalf("send %#x: %v", typ, err)
	}
}

func (a *agentRun) input(t *testing.T, s string) { t.Helper(); a.send(t, termframe.Input, []byte(s)) }

// printed reports whether the shell printed line: the terminal echoes the
// command as well, so it appears twice (echo <line>, then <line>).
func printed(line string) func(string) bool {
	return func(out string) bool { return strings.Count(out, line+"\r\n") >= 2 }
}

// until reads output frames until cond holds for all output so far or
// the end frame came; it fails after timeout.
func (a *agentRun) until(t *testing.T, timeout time.Duration, cond func(out string) bool) {
	t.Helper()
	start := time.Now()
	deadline := start.Add(timeout)
	for !cond(a.out.String()) && a.code == nil {
		_ = a.conn.SetReadDeadline(deadline)
		typ, p, err := termframe.Read(a.conn)
		if err != nil {
			t.Fatalf("read after %v: %v%s", time.Since(start).Round(time.Millisecond), err, a.diag())
		}
		switch typ {
		case termframe.Output:
			a.out.Write(p)
		case termframe.End:
			if len(p) != 4 {
				t.Fatalf("end frame with %d bytes%s", len(p), a.diag())
			}
			code := int(int32(binary.BigEndian.Uint32(p)))
			a.code = &code
		default:
			t.Fatalf("frame %#x from the agent%s", typ, a.diag())
		}
	}
}

// end waits for the end frame and for the agent to return.
func (a *agentRun) end(t *testing.T, timeout time.Duration) int {
	t.Helper()
	a.until(t, timeout, func(string) bool { return false })
	select {
	case err := <-a.done:
		if err != nil {
			t.Errorf("agent: %v", err)
		}
		a.done <- nil
	case <-time.After(timeout):
		t.Fatalf("agent did not return after the end frame%s", a.diag())
	}
	return *a.code
}

func TestAgentEchoAndExit(t *testing.T) {
	a := startAgent(t, "SECRET-TEST", nil)
	a.send(t, termframe.Resize, termframe.ResizePayload(30, 100))
	a.input(t, "echo hi\n")
	a.until(t, 10*time.Second, printed("hi"))
	a.input(t, "stty size\n")
	a.until(t, 10*time.Second, func(out string) bool { return strings.Contains(out, "30 100") })
	a.input(t, "echo GEHEIM\n")
	a.until(t, 10*time.Second, printed("GEHEIM"))
	a.input(t, "exit 3\n")
	if code := a.end(t, 10*time.Second); code != 3 {
		t.Errorf("exit code %d, want 3", code)
	}
	log := a.log.String()
	for _, secret := range []string{"SECRET-TEST", "GEHEIM", "echo", "stty"} {
		if strings.Contains(log, secret) {
			t.Errorf("log names %q:\n%s", secret, log)
		}
	}
	if !strings.Contains(log, "reason=exit") || !strings.Contains(log, "exit_code=3") || !strings.Contains(log, "bytes_in=") {
		t.Errorf("log: %s", log)
	}
}

func TestAgentSessionFileAndCore(t *testing.T) {
	a := startAgent(t, "SECRET-TEST", nil)
	// The core's socket answers every request with "core".
	cln, err := net.Listen("unix", filepath.Join(a.cfg.dir, CoreSocketName))
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "core:"+r.Header.Get("Authorization"))
	}), ReadHeaderTimeout: time.Second}
	go func() { _ = srv.Serve(cln) }()
	t.Cleanup(func() { _ = srv.Close() })

	a.input(t, "echo ready\n")
	a.until(t, 10*time.Second, printed("ready"))
	path := filepath.Join(a.cfg.home, ".config", "vereinos", "session.json")
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("session file: %v %v", fi, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		URL       string    `json:"url"`
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(raw, &s); err != nil || s.Token != "SECRET-TEST" || !strings.HasPrefix(s.URL, "http://127.0.0.1:") ||
		s.ExpiresAt.Before(time.Now()) || s.ExpiresAt.After(time.Now().Add(time.Minute)) {
		t.Fatalf("session: %+v %v", s, err)
	}
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Get(s.URL + "/api/v1/x")
	if err != nil {
		t.Fatalf("core through the agent: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "core:" {
		t.Errorf("core answered %q", body)
	}
}

func TestAgentConnectionClosedEndsShell(t *testing.T) {
	a := startAgent(t, "tok", nil)
	a.input(t, "echo pid=$$\n")
	pidLine := regexp.MustCompile(`pid=([0-9]+)\r\n`)
	a.until(t, 10*time.Second, func(out string) bool { return pidLine.MatchString(out) })
	pid, err := strconv.Atoi(pidLine.FindStringSubmatch(a.out.String())[1])
	if err != nil {
		t.Fatal(err)
	}
	_ = a.conn.Close()
	select {
	case err := <-a.done:
		if err != nil {
			t.Errorf("agent: %v", err)
		}
		a.done <- nil
	case <-time.After(10 * time.Second):
		t.Fatal("agent did not end after the connection closed")
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("shell %d still there: %v", pid, err)
	}
	if !strings.Contains(a.log.String(), "reason=closed") {
		t.Errorf("log: %s", a.log.String())
	}
}

func TestAgentEnds(t *testing.T) {
	cases := []struct {
		name   string
		change func(*agentConfig)
		// act runs after the shell is ready.
		act    func(t *testing.T, a *agentRun)
		reason string
	}{
		{"idle", func(c *agentConfig) { c.idle = 300 * time.Millisecond }, nil, endIdle},
		{"maximum duration despite input", func(c *agentConfig) { c.maxLife = 1500 * time.Millisecond }, func(t *testing.T, a *agentRun) {
			go func() {
				for range 40 {
					if _, err := a.conn.Write(termframe.Append(nil, termframe.Input, []byte(":\n"))); err != nil {
						return
					}
					time.Sleep(100 * time.Millisecond)
				}
			}()
		}, endMaxLife},
		{"invalid frame", nil, func(t *testing.T, a *agentRun) { a.send(t, 0x09, nil) }, endInvalid},
		{"second init", nil, func(t *testing.T, a *agentRun) { a.send(t, termframe.Init, []byte(`{"token":"x"}`)) }, endInvalid},
		{"size 0", nil, func(t *testing.T, a *agentRun) { a.send(t, termframe.Resize, termframe.ResizePayload(0, 80)) }, endInvalid},
		{"shell ignores SIGHUP", nil, func(t *testing.T, a *agentRun) {
			a.input(t, "trap '' HUP\n")
			a.send(t, 0x09, nil)
		}, endInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := startAgent(t, "tok", tc.change)
			a.input(t, "echo ready\n")
			a.until(t, 10*time.Second, printed("ready"))
			if tc.act != nil {
				tc.act(t, a)
			}
			code := a.end(t, 15*time.Second)
			if !strings.Contains(a.log.String(), "reason="+tc.reason) {
				t.Errorf("log: %s", a.log.String())
			}
			if code == 0 {
				t.Errorf("exit code 0 after %s", tc.reason)
			}
		})
	}
}

func TestAgentRefusesBadStart(t *testing.T) {
	for _, tc := range []struct {
		name  string
		first []byte
	}{
		{"input first", termframe.Append(nil, termframe.Input, []byte("id\n"))},
		{"broken init", termframe.Append(nil, termframe.Init, []byte(`{"token":1}`))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := socketDir(t)
			cfg := agentConfig{dir: dir, coreAddr: "127.0.0.1:0", shell: "/bin/sh", home: t.TempDir(),
				idle: time.Minute, maxLife: time.Minute, grace: time.Second, initTimeout: 5 * time.Second}
			done := make(chan error, 1)
			go func() { done <- runAgent(context.Background(), cfg, slog.New(slog.DiscardHandler)) }()
			var c net.Conn
			var err error
			for range 500 {
				if c, err = net.Dial("unix", filepath.Join(dir, PTYSocketName)); err == nil {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if _, err := c.Write(tc.first); err != nil {
				t.Fatal(err)
			}
			_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
			typ, p, err := termframe.Read(c)
			if err != nil || typ != termframe.End || int32(binary.BigEndian.Uint32(p)) != -1 {
				t.Fatalf("answer %#x %v %v", typ, p, err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(cfg.home, ".config")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("session file written without a valid init: %v", err)
			}
			// A second agent in the same directory does not start.
			if err := runAgent(context.Background(), cfg, slog.New(slog.DiscardHandler)); err == nil {
				t.Error("second agent started")
			}
		})
	}
}

func TestAgentCommandTakesNoFlags(t *testing.T) {
	var stderr bytes.Buffer
	code := Main(context.Background(), []string{"terminal-agent", "--dir", "/tmp"}, Env{Stdout: io.Discard, Stderr: &stderr})
	if code != exitUsage {
		t.Errorf("exit %d: %s", code, stderr.String())
	}
}
