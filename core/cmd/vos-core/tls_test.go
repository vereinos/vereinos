package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/certs"
	"github.com/vereinos/vereinos/core/internal/certs/acmetest"
	"github.com/vereinos/vereinos/core/internal/config"
)

// runTLSCmd runs `vos-core tls args…` as the owner of core.db.
func (f *recoverFixture) runTLSCmd(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runTLS(context.Background(), args, recoverEnv{
		environ: f.environ, stdout: &out, stderr: &errOut, euid: os.Geteuid,
		now: func() time.Time { return f.now },
	})
	return code, out.String(), errOut.String()
}

func TestTLSStatusRetry(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.environ = append(f.environ, "VOS_TLS=acme", "VOS_PUBLIC_URL=https://verein.example")
	db := f.st.DB()
	for _, q := range []string{
		`INSERT INTO tls_hosts (host, state, reason, acme_failures) VALUES ('verein.example', 'paused', 'acme_failed', 3)`,
		`INSERT INTO tls_hosts (host, state, reason, check_failures, next_attempt) VALUES ('imkerei-k7m2qx9a.verein.example', 'pending', 'dns_missing', 2, '2026-10-22T10:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	code, out, stderr := f.runTLSCmd("status")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || len(lines) != 3 || !strings.HasPrefix(lines[0], "HOST") ||
		!strings.Contains(lines[1], "imkerei-k7m2qx9a.verein.example  pending  dns_missing  -") || !strings.Contains(lines[1], "2026-10-22T10:00:00Z (in 60 min)") ||
		!strings.Contains(lines[2], "verein.example") || !strings.Contains(lines[2], "paused   acme_failed") {
		t.Fatalf("status: exit %d, stderr %q:\n%s", code, stderr, out)
	}
	// Under the table: a hint per problem, from the central table.
	for _, want := range []string{
		"imkerei-k7m2qx9a.verein.example: " + strings.ReplaceAll(certs.Hints[certs.ReasonDNSMissing], "<host>", "imkerei-k7m2qx9a.verein.example"),
		"verein.example: " + certs.Hints[certs.ReasonACMEFailed],
		"verein.example: Paused: no automatic attempt any more. Fix the cause first, then run: sudo -u vereinos vos-core tls retry verein.example",
		"docs/tls.md#fehlersuche",
		"state stored in the database",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("status hints lack %q:\n%s", want, stderr)
		}
	}
	if code, _, stderr := f.runTLSCmd("retry", "nope.example"); code != exitConfig || !strings.Contains(stderr, "not known") {
		t.Fatalf("retry unknown: exit %d, %s", code, stderr)
	}
	if code, stdout, stderr := f.runTLSCmd("retry", "Verein.Example."); code != 0 || stdout != "" || !strings.Contains(stderr, "Reset 1 host(s): verein.example.") {
		t.Fatalf("retry: exit %d, %s", code, stderr)
	}
	recs := f.auditActions(certs.ActionRetry)
	if len(recs) != 1 || recs[0].Actor != cliActor || recs[0].Details["host"] != "verein.example" {
		t.Fatalf("audit = %+v", recs)
	}
	var state, next string
	if err := db.QueryRow(`SELECT state, next_attempt FROM tls_hosts WHERE host = 'verein.example'`).Scan(&state, &next); err != nil || state != "pending" || next != "2026-10-22T09:00:00Z" {
		t.Fatalf("after retry: %s %s %v", state, next, err)
	}
	if code, _, stderr := f.runTLSCmd("retry"); code != 0 || !strings.Contains(stderr, "Reset 2 host") {
		t.Fatalf("retry all: exit %d, %s", code, stderr)
	}
	// A host with a fresh certificate is named apart: nothing is ordered.
	if _, err := db.Exec(`INSERT INTO tls_certs (host, chain_pem, key_enc, not_after, issued_at) VALUES ('verein.example', '', X'00', '2027-01-20T09:00:00Z', '2026-10-22T09:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	code, _, stderr = f.runTLSCmd("retry")
	if code != 0 || !strings.Contains(stderr, "Reset 1 host(s): imkerei-k7m2qx9a.verein.example.") ||
		!strings.Contains(stderr, "Valid certificate, not due for renewal: verein.example. Nothing is ordered now") {
		t.Fatalf("retry with a valid host: exit %d, %s", code, stderr)
	}
	// Without hosts there is nothing to reset.
	if _, err := db.Exec(`DELETE FROM tls_hosts`); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := f.runTLSCmd("retry"); code != 0 || !strings.Contains(stderr, "No hosts yet, nothing to reset") || strings.Contains(stderr, "Reset") {
		t.Fatalf("retry without hosts: exit %d, %s", code, stderr)
	}
}

func TestTLSRejects(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	for name, args := range map[string][]string{
		"no subcommand":       nil,
		"unknown subcommand":  {"renew"},
		"status with args":    {"status", "x"},
		"retry with two args": {"retry", "a.example", "b.example"},
		"retry with option":   {"retry", "--all"},
	} {
		t.Run(name, func(t *testing.T) {
			if code, stdout, stderr := f.runTLSCmd(args...); code != exitConfig || stdout != "" || !strings.Contains(stderr, "usage: vos-core tls") {
				t.Fatalf("exit %d, stdout %q, stderr %s", code, stdout, stderr)
			}
		})
	}
	if code, _, stderr := f.runTLSCmd("--help"); code != 0 || !strings.Contains(stderr, "Example:") {
		t.Fatalf("--help: exit %d, %s", code, stderr)
	}
	// With tls "off" status says so; retry needs core.key.
	if code, _, stderr := f.runTLSCmd("status"); code != 0 || !strings.Contains(stderr, `tls is "off"`) {
		t.Fatalf("status with off: exit %d, %s", code, stderr)
	}
	if err := os.Remove(filepath.Join(f.dir, auth.KeyFile)); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := f.runTLSCmd("retry"); code != exitConfig || !strings.Contains(stderr, "core.key") {
		t.Fatalf("retry without key: exit %d, %s", code, stderr)
	}
}

// Every answer of the https server carries HSTS, the core's and the
// module's (whose own header the ingress drops).
func TestHSTSOnCoreAndModuleHosts(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.registerSurface()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Strict-Transport-Security", "max-age=1; includeSubDomains")
		io.WriteString(w, "module")
	}))
	t.Cleanup(up.Close)
	if code, _, stderr := f.runIngressCmd("set", "imkerei", "--upstream", up.URL); code != 0 {
		t.Fatalf("set: %s", stderr)
	}
	cfg := testConfig(t)
	cfg.PublicURL, cfg.TLS = "https://verein.example", config.TLSACME
	c, err := newCore(f.st, cfg, testKey, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.ingress.Close)
	// As in run: with tls "acme" the setup step "Domain" checks through the manager (no I/O here).
	if c.certMgr, err = newCertManager(f.st, cfg, testKey); err != nil {
		t.Fatal(err)
	}
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	h = hsts(h)
	for url, status := range map[string]int{
		"https://verein.example/vos/health":                       http.StatusOK,
		"https://verein.example/api/v1/members":                   http.StatusUnauthorized,
		"https://" + f.label("imkerei") + ".verein.example/stock": http.StatusOK,
		"https://unknown-k7m2qx9a.verein.example/":                http.StatusNotFound,
		"https://" + f.label("imkerei") + ".verein.example/vos/x": http.StatusNotFound,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		if rec.Code != status || !slicesEqual(rec.Header().Values("Strict-Transport-Security"), []string{"max-age=31536000"}) {
			t.Errorf("%s: %d, HSTS %q; want %d and one max-age=31536000", url, rec.Code, rec.Header().Values("Strict-Transport-Security"), status)
		}
	}
}

func slicesEqual(a, b []string) bool { return strings.Join(a, "\x00") == strings.Join(b, "\x00") }

func TestListenError(t *testing.T) {
	bindErr := func(errno syscall.Errno) error {
		return &net.OpError{Op: "listen", Net: "tcp", Err: os.NewSyscallError("bind", errno)}
	}
	for _, tc := range []struct {
		name, key, addr string
		err             error
		want            []string
		not             []string
	}{
		{"no capability", "tls_https_addr", ":443", bindErr(syscall.EACCES),
			[]string{"(tls_https_addr)", "may not open port 443", "only root", "CAP_NET_BIND_SERVICE", "not root", "AmbientCapabilities"}, []string{"in use"}},
		{"port in use", "tls_http_addr", ":80", bindErr(syscall.EADDRINUSE),
			[]string{"(tls_http_addr)", "port 80 is already in use", "Apache or nginx", "ss -ltnp 'sport = :80'", "systemctl disable --now", "another tls_http_addr"}, []string{"CAP_NET_BIND_SERVICE"}},
		{"other", "addr", "127.0.0.1:8300", errors.New("no such device"),
			[]string{"listen on 127.0.0.1:8300 (addr): no such device"}, []string{"CAP_NET_BIND_SERVICE", "in use"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := listenError(tc.key, tc.addr, tc.err)
			if !errors.Is(got, tc.err) {
				t.Errorf("%v does not wrap %v", got, tc.err)
			}
			for _, w := range tc.want {
				if !strings.Contains(got.Error(), w) {
					t.Errorf("lacks %q: %v", w, got)
				}
			}
			for _, n := range tc.not {
				if strings.Contains(got.Error(), n) {
					t.Errorf("has %q: %v", n, got)
				}
			}
		})
	}
}

// Lines as net/http and its HTTP/2 server write them to ErrorLog: no
// client address and no bytes of a request reach the log.
func TestConnErrorLogHidesClients(t *testing.T) {
	for _, tc := range []struct {
		line string
		want string // "" means dropped
	}{
		{"http: TLS handshake error from 198.51.100.7:4711: remote error: tls: unknown certificate", ""},
		{"http: TLS handshake error from [2001:db8::7]:4711: EOF", ""},
		{`http2: server: error reading preface from client 198.51.100.7:4711: bogus greeting "GET /mitglieder?name=x HTT"`, ""},
		{`http2: server: error reading preface from client [2001:db8::7]:4711: bogus greeting "GET / HTTP/1.1\r\nHost: v"`, ""},
		{"http2: server: error reading preface from client [2001:db8::7]:4711: timeout waiting for client preface", ""},
		{"http2: timeout waiting for SETTINGS frames from 198.51.100.7:4711", "http2: timeout waiting for SETTINGS frames from <client>"},
		{"http2: server connection error from [2001:db8::7]:4711: connection error: PROTOCOL_ERROR", "http2: server connection error from <client>: connection error: PROTOCOL_ERROR"},
		{"http2: server: client [fe80::1%eth0]:4711 said hello", "http2: server: client <client> said hello"},
		{"http: panic serving 198.51.100.7:4711: boom\ngoroutine 7 [running]:", "http: panic serving <client>: boom\ngoroutine 7 [running]:"},
		{"http: panic serving 2001:db8::7: boom", "http: panic serving <client>: boom"},
		{"http: Accept error: accept tcp [::]:443: accept4: too many open files; retrying in 5ms", "http: Accept error: accept tcp <client>: accept4: too many open files; retrying in 5ms"},
		{"proxy said 198.51.100.7 and ::ffff:198.51.100.8 were there", "proxy said <client> and <client> were there"},
		{"http: superfluous response.WriteHeader call from main.handler (main.go:12)", "http: superfluous response.WriteHeader call from main.handler (main.go:12)"},
		{"http2: Framer 0xc000123: wrote SETTINGS len=18, settings: MAX_FRAME_SIZE=1048576", "http2: Framer 0xc000123: wrote SETTINGS len=18, settings: MAX_FRAME_SIZE=1048576"},
	} {
		var b bytes.Buffer
		l := connErrorLog(slog.New(slog.NewJSONHandler(&b, nil)))
		l.Print(tc.line)
		if tc.want == "" {
			if b.Len() != 0 {
				t.Errorf("%q not dropped: %s", tc.line, b.String())
			}
			continue
		}
		var rec struct{ Line string }
		if err := json.Unmarshal(b.Bytes(), &rec); err != nil {
			t.Fatalf("%q: %v (%s)", tc.line, err, b.String())
		}
		if rec.Line != tc.want {
			t.Errorf("%q\n got %q\nwant %q", tc.line, rec.Line, tc.want)
		}
	}
}

func TestLogStartupACME(t *testing.T) {
	cfg := config.Defaults()
	cfg.TLS, cfg.PublicURL, cfg.TLSHTTPAddr = config.TLSACME, "https://verein.example", ":80"
	var b strings.Builder
	logStartup(slog.New(slog.NewTextHandler(&b, nil)), func(slog.Level) {}, cfg)
	out := b.String()
	if strings.Contains(out, "reachable from the network") || !strings.Contains(out, "tls=acme") || !strings.Contains(out, "tls_https_addr=:443") || strings.Contains(out, " addr=") {
		t.Fatalf("log:\n%s", out)
	}
}

func TestMainRejectsACMEConfig(t *testing.T) {
	cfgFile := filepath.Join(t.TempDir(), "core.json")
	if err := os.WriteFile(cfgFile, []byte(`{"tls": "acme", "addr": "0.0.0.0:8300"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = []string{"VOS_CORE_TEST_RUN_MAIN=1", "VOS_CONFIG=" + cfgFile, "VOS_DATA_DIR=" + t.TempDir(), "VOS_PUBLIC_URL=http://localhost"}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != exitConfig {
		t.Fatalf("exit = %v, want %d; stderr:\n%s", err, exitConfig, stderr.String())
	}
	for _, want := range []string{`addr: "0.0.0.0:8300" must not be set`, `public_url: "http://localhost" must be https://`, `public_url: "http://localhost" must not be localhost`} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr.String())
		}
	}
	if n := strings.Count(stderr.String(), "\n  - "); n != 3 {
		t.Errorf("%d problems listed, want 3:\n%s", n, stderr.String())
	}
}

// run with tls "acme": the manager orders at a fake CA, port 80
// redirects, port 443 serves the certificate with HSTS, and both stop
// with the context.
func TestRunACME(t *testing.T) {
	httpAddr, httpsAddr := freeAddr(t), freeAddr(t)
	ca := acmetest.New(t, acmetest.Options{ValidationAddr: httpAddr})
	certTestOptions = func(o *certs.Options) {
		o.HTTPClient = ca.Client()
		o.Resolver = staticResolver{netip.MustParseAddr("203.0.113.10")}
		o.Dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, httpAddr)
		}
	}
	t.Cleanup(func() { certTestOptions = nil })
	cfg := config.Defaults()
	cfg.TLS, cfg.PublicURL, cfg.TLSHTTPAddr, cfg.TLSHTTPSAddr, cfg.ACMEDirectoryURL = config.TLSACME, "https://verein.example", httpAddr, httpsAddr, ca.DirectoryURL()
	cfg.DataDir = filepath.Join(t.TempDir(), "data")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errc := make(chan error, 1)
	go func() { errc <- run(ctx, cfg, testKey) }()

	client := &http.Client{
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{RootCAs: ca.Roots(), ServerName: "verein.example"}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       5 * time.Second,
	}
	get := func(url string) (*http.Response, error) {
		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return nil, err
		}
		req.Host = "verein.example"
		resp, err := client.Do(req)
		if err == nil {
			resp.Body.Close()
		}
		return resp, err
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		resp, err := get("https://" + httpsAddr + "/vos/health")
		if err == nil {
			if resp.StatusCode != http.StatusOK || resp.Header.Get("Strict-Transport-Security") != hstsValue {
				t.Fatalf("https: %d, HSTS %q", resp.StatusCode, resp.Header.Get("Strict-Transport-Security"))
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("https not served: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	resp, err := get("http://" + httpAddr + "/x?y")
	if err != nil || resp.StatusCode != http.StatusPermanentRedirect || resp.Header.Get("Location") != "https://verein.example/x?y" {
		t.Fatalf("http: %v %v", resp, err)
	}
	cancel()
	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("run: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("run did not stop")
	}
}

type staticResolver []netip.Addr

func (s staticResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return s, nil
}
