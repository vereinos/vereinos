package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// socketDir returns a new private directory with a short path: sun_path
// holds about 100 bytes, and t.TempDir is longer than that on macOS.
func socketDir(t *testing.T) string {
	t.Helper()
	base := ""
	if runtime.GOOS != "windows" {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, "vs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// clock is a settable Now for the cache.
type clock struct{ ns atomic.Int64 }

func newClock() *clock {
	c := &clock{}
	c.ns.Store(time.Date(2026, 10, 26, 9, 0, 0, 0, time.UTC).UnixNano())
	return c
}
func (c *clock) now() time.Time          { return time.Unix(0, c.ns.Load()) }
func (c *clock) advance(d time.Duration) { c.ns.Add(int64(d)) }

type served struct {
	socket string
	client *http.Client
	stop   func() result
}

// startServe runs vos-supervisor serve in the background until stop.
func startServe(t *testing.T, d Docker, dir string, now func() time.Time, extra ...string) served {
	t.Helper()
	return startServeEnv(t, d, dir, Env{Now: now}, extra...)
}

// lockedBuffer is a bytes.Buffer that jobs and the test may use at once.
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

// startServeEnv is startServe with env as the base (Now, WaitTimeout, …).
func startServeEnv(t *testing.T, d Docker, dir string, env Env, extra ...string) served {
	t.Helper()
	socket := filepath.Join(socketDir(t), "s.sock")
	ctx, cancel := context.WithCancel(context.Background())
	var stdout, stderr lockedBuffer
	done := make(chan int, 1)
	args := append([]string{"serve", "--socket", socket, "--dir", dir}, extra...)
	env.Docker, env.Stdout, env.Stderr = d, &stdout, &stderr
	if env.Getenv == nil {
		env.Getenv = func(string) string { return "" }
	}
	if env.Executable == nil {
		env.Executable = fakeExecutable(t)
	}
	go func() {
		done <- Main(ctx, args, env)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if fi, err := os.Lstat(socket); err == nil && fi.Mode()&os.ModeSocket != 0 {
			break
		}
		select {
		case code := <-done:
			cancel()
			t.Fatalf("serve ended with %d: %s", code, stderr.String())
		default:
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("no socket after 5s: %s", stderr.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	var once sync.Once
	var res result
	stop := func() result {
		once.Do(func() {
			cancel()
			select {
			case res.code = <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("serve did not stop")
			}
			res.stdout, res.stderr = stdout.String(), stderr.String()
		})
		return res
	}
	t.Cleanup(func() { stop() })
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		}},
	}
	return served{socket: socket, client: client, stop: stop}
}

func (s served) do(t *testing.T, method, path string) (int, http.Header, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, "http://supervisor"+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, body
}

func (s served) modules(t *testing.T) []ModuleStatus {
	t.Helper()
	code, h, body := s.do(t, http.MethodGet, ModulesPath)
	if code != http.StatusOK || h.Get("Content-Type") != "application/json" || h.Get("Cache-Control") != "no-store" {
		t.Fatalf("GET: %d %v %s", code, h, body)
	}
	var out struct{ Modules []ModuleStatus }
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("answer: %v: %s", err, body)
	}
	return out.Modules
}

func (f *fakeDocker) counts() (ps, stats int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.psCalls, len(f.statsCalls)
}

func TestServeModules(t *testing.T) {
	dir, d := installed(t)
	clk := newClock()
	s := startServe(t, d, dir, clk.now)
	if runtime.GOOS != "windows" {
		fi, err := os.Lstat(s.socket)
		if err != nil || fi.Mode().Perm() != 0o660 {
			t.Fatalf("socket mode %v, %v; want 0660", fi.Mode().Perm(), err)
		}
	}
	d.mu.Lock()
	d.psCalls, d.statsCalls = 0, nil
	d.mu.Unlock()

	mods := s.modules(t)
	if len(mods) != 1 {
		t.Fatalf("modules: %+v", mods)
	}
	m := mods[0]
	if m.ID != "imkerei" || m.Name["de"] != "Imkerei" || m.Name["en"] != "Beekeeping" || m.Version != "2026.10.0" ||
		m.Digest != testDigest || !m.InstalledAt.Equal(time.Date(2026, 10, 23, 10, 0, 0, 0, time.UTC)) || m.Database != "" {
		t.Fatalf("module: %+v", m)
	}
	if m.State != "running" || m.Health != "" || m.DBState != "" || m.DBHealth != "" {
		t.Fatalf("state: %+v", m)
	}
	r := m.Resources
	if r.MemoryLimitMB != 384 || r.CPULimit != 1 || r.MemoryUsedBytes == nil || *r.MemoryUsedBytes != 64<<20 || r.CPUPercent == nil || *r.CPUPercent != 1.5 {
		t.Fatalf("resources: %+v", r)
	}
	d.mu.Lock()
	calls := d.statsCalls
	d.mu.Unlock()
	if len(calls) != 1 || len(calls[0]) != 1 || calls[0][0] != "vos-imkerei-imkerei-1" {
		t.Fatalf("stats calls: %v", calls)
	}

	// Within 10 seconds the answer comes from the cache; then Docker again.
	clk.advance(9 * time.Second)
	s.modules(t)
	if ps, stats := d.counts(); ps != 1 || stats != 1 {
		t.Fatalf("second request within 10s asked Docker: ps %d, stats %d", ps, stats)
	}
	d.mu.Lock()
	d.psState = "exited"
	d.mu.Unlock()
	clk.advance(2 * time.Second)
	mods = s.modules(t)
	if ps, stats := d.counts(); ps != 2 || stats != 1 {
		t.Fatalf("after 11s: ps %d, stats %d (no stats without a running container)", ps, stats)
	}
	if m := mods[0]; m.State != "exited" || *m.Resources.MemoryUsedBytes != 0 || *m.Resources.CPUPercent != 0 {
		t.Fatalf("stopped module: %+v %+v", m, m.Resources)
	}

	res := s.stop()
	if res.code != 0 {
		t.Fatalf("stop: exit %d: %s", res.code, res.stderr)
	}
	if _, err := os.Lstat(s.socket); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("socket left behind: %v", err)
	}
	assertNoLock(t, dir)
}

func TestServeRefusesOtherRequests(t *testing.T) {
	dir, d := installed(t)
	s := startServe(t, d, dir, time.Now, "--catalog", filepath.Join(t.TempDir(), "none"))
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{http.MethodPost, ModulesPath, http.StatusMethodNotAllowed},
		{http.MethodDelete, ModulesPath, http.StatusMethodNotAllowed},
		{http.MethodPut, ModulesPath, http.StatusMethodNotAllowed},
		{http.MethodGet, "/", http.StatusNotFound},
		{http.MethodGet, "/v1", http.StatusNotFound},
		{http.MethodGet, ModulesPath + "/", http.StatusNotFound},
		{http.MethodGet, ModulesPath + "/imkerei", http.StatusNotFound},
		{http.MethodGet, "/v1/../v1/modules", http.StatusNotFound},
		{http.MethodGet, "/v1/x/../modules", http.StatusNotFound},
		{http.MethodGet, "/v1/%2e%2e/v1/modules", http.StatusNotFound},
		{http.MethodGet, "/v1/%6dodules", http.StatusNotFound},
		{http.MethodGet, "//v1/modules", http.StatusNotFound},
		{http.MethodPost, "/v1/../v1/modules", http.StatusNotFound},
		{http.MethodGet, ModulesPath + "?x=1", http.StatusOK},
		{http.MethodGet, JobsPath, http.StatusOK},
		{http.MethodGet, CatalogPath, http.StatusOK},
		{http.MethodPost, CatalogPath, http.StatusMethodNotAllowed},
		{http.MethodPut, JobsPath, http.StatusMethodNotAllowed},
		{http.MethodDelete, JobsPath, http.StatusMethodNotAllowed},
		{http.MethodGet, JobsPath + "/", http.StatusNotFound},
		{http.MethodPost, "/v1/x/../jobs", http.StatusNotFound},
		{http.MethodPost, "/v1/%6aobs", http.StatusNotFound},
		{http.MethodPost, BackupsPath, http.StatusMethodNotAllowed},
		{http.MethodDelete, BackupsPath, http.StatusMethodNotAllowed},
		{http.MethodGet, BackupsPath + "/", http.StatusNotFound},
		{http.MethodGet, "/v1/x/../backups", http.StatusNotFound},
	} {
		code, h, body := s.do(t, tc.method, tc.path)
		if code != tc.status {
			t.Errorf("%s %s: %d, want %d: %s", tc.method, tc.path, code, tc.status, body)
		}
		allow := http.MethodGet
		if tc.path == JobsPath {
			allow = "GET, POST"
		}
		if code == http.StatusMethodNotAllowed && h.Get("Allow") != allow {
			t.Errorf("%s %s: Allow %q", tc.method, tc.path, h.Get("Allow"))
		}
		if code >= 300 && !json.Valid(body) {
			t.Errorf("%s %s: error is no JSON: %s", tc.method, tc.path, body)
		}
	}
	// A header beyond the limit is refused before the handler.
	req, _ := http.NewRequest(http.MethodGet, "http://supervisor"+ModulesPath, nil)
	req.Header.Set("X-Big", strings.Repeat("a", 64<<10))
	if resp, err := s.client.Do(req); err == nil {
		resp.Body.Close()
		if resp.StatusCode != http.StatusRequestHeaderFieldsTooLarge {
			t.Errorf("big header: %d", resp.StatusCode)
		}
	}
}

func TestServeParallelRequestsAskDockerOnce(t *testing.T) {
	dir, d := installed(t)
	clk := newClock()
	s := startServe(t, d, dir, clk.now)
	d.mu.Lock()
	d.psCalls, d.statsCalls, d.psDelay = 0, nil, 200*time.Millisecond
	d.mu.Unlock()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if code, _, body := s.do(t, http.MethodGet, ModulesPath); code != http.StatusOK {
				t.Errorf("GET: %d %s", code, body)
			}
		})
	}
	wg.Wait()
	if ps, stats := d.counts(); ps != 1 || stats != 1 {
		t.Fatalf("8 parallel requests: ps %d, stats %d; want one Docker run", ps, stats)
	}
}

func TestServePostgresAndFailures(t *testing.T) {
	dir, d := installedPG(t)
	clk := newClock()
	s := startServe(t, d, dir, clk.now)
	m := s.modules(t)[0]
	if m.Database != "postgres" || m.State != "running" || m.DBState != "running" || m.DBHealth != "healthy" {
		t.Fatalf("state: %+v", m)
	}
	// Module and db service added up.
	if r := m.Resources; r.MemoryLimitMB != 384+256 || r.CPULimit != 1.5 || *r.MemoryUsedBytes != 128<<20 || *r.CPUPercent != 3 {
		t.Fatalf("resources: %+v", r)
	}

	// A value docker cannot tell makes the sum unknown.
	d.mu.Lock()
	half := 2.0
	d.stats = map[string]Usage{"vos-imkerei-db-1": {CPUPercent: &half}}
	d.dbHealth = "unhealthy"
	d.mu.Unlock()
	clk.advance(cacheFor)
	m = s.modules(t)[0]
	if m.DBHealth != "unhealthy" || m.Resources.MemoryUsedBytes != nil || m.Resources.CPUPercent == nil || *m.Resources.CPUPercent != 3.5 {
		t.Fatalf("partial stats: %+v %+v", m, m.Resources)
	}

	// docker stats fails: usage unknown, state still there.
	d.mu.Lock()
	d.statsErr = errors.New("docker stats: Cannot connect to the Docker daemon")
	d.mu.Unlock()
	clk.advance(cacheFor)
	m = s.modules(t)[0]
	if m.State != "running" || m.Resources.MemoryUsedBytes != nil || m.Resources.CPUPercent != nil || m.Resources.MemoryLimitMB != 640 {
		t.Fatalf("stats failed: %+v %+v", m, m.Resources)
	}

	// Docker down: state unknown, still 200.
	d.mu.Lock()
	d.psErr = errors.New("cannot connect")
	d.mu.Unlock()
	clk.advance(cacheFor)
	m = s.modules(t)[0]
	if m.State != stateUnknown || m.DBState != stateUnknown || m.Resources.MemoryUsedBytes != nil || m.Version != "2026.10.0" {
		t.Fatalf("docker down: %+v", m)
	}
	if res := s.stop(); res.code != 0 || !strings.Contains(res.stderr, "container state unknown") || !strings.Contains(res.stderr, "module=imkerei") {
		t.Fatalf("stop: %d %s", res.code, res.stderr)
	}
}

func TestServeWithoutModules(t *testing.T) {
	dir := filepath.Join(privateDir(t), "not-yet")
	s := startServe(t, newFake(), dir, time.Now)
	if mods := s.modules(t); mods == nil || len(mods) != 0 {
		t.Fatalf("modules: %#v", mods)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("serve created the state directory: %v", err)
	}
}

// runServe runs serve and expects it to end by itself.
func runServe(t *testing.T, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	code := Main(ctx, append([]string{"serve"}, args...), Env{Docker: newFake(), Stdout: &stdout, Stderr: &stderr, Getenv: func(string) string { return "" }})
	if ctx.Err() != nil {
		t.Fatalf("serve %v ran until the timeout: %s", args, stderr.String())
	}
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func TestServeRefusesUnsafeSocket(t *testing.T) {
	state := privateDir(t)
	cases := []struct {
		name  string
		setup func(t *testing.T) []string
		want  string
		unix  bool
	}{
		{name: "no socket", setup: func(*testing.T) []string { return nil }, want: "--socket is required"},
		{name: "relative", setup: func(*testing.T) []string { return []string{"--socket", "run/s.sock"} }, want: "absolute"},
		{name: "unclean", setup: func(t *testing.T) []string {
			return []string{"--socket", socketDir(t) + "/x/../s.sock"}
		}, want: "absolute, clean"},
		{name: "too long", setup: func(t *testing.T) []string {
			return []string{"--socket", filepath.Join(socketDir(t), strings.Repeat("s", 120))}
		}, want: "longer than"},
		{name: "missing directory", setup: func(t *testing.T) []string {
			return []string{"--socket", filepath.Join(socketDir(t), "gibtsnicht", "s.sock")}
		}, want: "socket directory"},
		{name: "directory writable by others", unix: true, setup: func(t *testing.T) []string {
			d := socketDir(t)
			if err := os.Chmod(d, 0o777); err != nil {
				t.Fatal(err)
			}
			return []string{"--socket", filepath.Join(d, "s.sock")}
		}, want: "chmod go-w"},
		{name: "directory writable by the group", unix: true, setup: func(t *testing.T) []string {
			d := socketDir(t)
			if err := os.Chmod(d, 0o770); err != nil {
				t.Fatal(err)
			}
			return []string{"--socket", filepath.Join(d, "s.sock")}
		}, want: "others may replace the socket"},
		{name: "directory is a symlink", setup: func(t *testing.T) []string {
			d := socketDir(t)
			real := filepath.Join(d, "real")
			if err := os.Mkdir(real, 0o700); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(d, "l")
			if err := os.Symlink(real, link); err != nil {
				t.Skipf("cannot create a symlink here: %v", err)
			}
			return []string{"--socket", filepath.Join(link, "s.sock")}
		}, want: "not a symlink"},
		{name: "unknown group", setup: func(t *testing.T) []string {
			return []string{"--socket", filepath.Join(socketDir(t), "s.sock"), "--socket-group", "vos-gibt-es-nicht"}
		}, want: "--socket-group"},
		{name: "state directory group writable", unix: true, setup: func(t *testing.T) []string {
			d := privateDir(t)
			if err := os.Chmod(d, 0o770); err != nil {
				t.Fatal(err)
			}
			return []string{"--socket", filepath.Join(socketDir(t), "s.sock"), "--dir", d}
		}, want: "chmod 700"},
		{name: "extra argument", setup: func(t *testing.T) []string {
			return []string{"--socket", filepath.Join(socketDir(t), "s.sock"), "extra"}
		}, want: "unexpected argument"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.unix && runtime.GOOS == "windows" {
				t.Skip("no mode bits")
			}
			args := append([]string{"--dir", state}, tc.setup(t)...)
			r := runServe(t, args...)
			if r.code != 2 || !strings.Contains(r.stderr, tc.want) {
				t.Fatalf("exit %d, want 2 with %q: %s", r.code, tc.want, r.stderr)
			}
		})
	}
}

func TestServeKeepsOtherFiles(t *testing.T) {
	socket := filepath.Join(socketDir(t), "s.sock")
	if err := os.WriteFile(socket, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := runServe(t, "--socket", socket, "--dir", privateDir(t))
	if r.code != 2 || !strings.Contains(r.stderr, "is not a socket; it was left alone") {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if data, err := os.ReadFile(socket); err != nil || string(data) != "keep me" {
		t.Fatalf("placeholder changed: %q %v", data, err)
	}
}

func TestServeReplacesLeftoverSocket(t *testing.T) {
	dir, d := installed(t)
	socket := filepath.Join(socketDir(t), "s.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Skipf("no unix sockets here: %v", err)
	}
	// A live socket belongs to someone: refused, left alone.
	r := runServe(t, "--socket", socket, "--dir", dir)
	if r.code != 2 || !strings.Contains(r.stderr, "another process listens") {
		t.Fatalf("live socket: exit %d: %s", r.code, r.stderr)
	}
	// A dead one (crashed serve) is replaced.
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	ln.Close()
	if fi, err := os.Lstat(socket); err != nil || fi.Mode()&os.ModeSocket == 0 {
		t.Fatalf("leftover socket missing: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	var stderr bytes.Buffer
	go func() {
		done <- Main(ctx, []string{"serve", "--socket", socket, "--dir", dir}, Env{Docker: d, Stdout: io.Discard, Stderr: &stderr, Getenv: func(string) string { return "" }})
	}()
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}}
	var resp *http.Response
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if resp, err = client.Get("http://supervisor" + ModulesPath); err == nil {
			break
		}
	}
	if err != nil {
		cancel()
		t.Fatalf("no answer on the replaced socket: %v: %s", err, stderr.String())
	}
	resp.Body.Close()
	cancel()
	if code := <-done; code != 0 || resp.StatusCode != http.StatusOK {
		t.Fatalf("exit %d, status %d: %s", code, resp.StatusCode, stderr.String())
	}
}
