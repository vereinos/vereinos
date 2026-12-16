package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// runHealth runs `vos-core module-health args…` as the owner of core.db;
// the client logs into logs.
func (f *recoverFixture) runHealth(logs *bytes.Buffer, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runModuleHealth(context.Background(), args, recoverEnv{
		environ: f.environ,
		stdout:  &out,
		stderr:  &errOut,
		euid:    os.Geteuid,
		now:     func() time.Time { return f.now },
	}, modcall.Options{Logger: slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))})
	return code, out.String(), errOut.String()
}

// healthModule is a module that checks the call token with modcall.Verify
// against the JWKS of the core.
type healthModule struct {
	keys    modcall.KeySet
	now     time.Time
	refuse  atomic.Bool
	mu      sync.Mutex
	tokens  []string
	refused int
}

func (m *healthModule) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens = append(m.tokens, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if _, err := modcall.Verify(r, m.keys, "http://localhost:8300", "imkerei", m.now); err != nil || m.refuse.Load() {
		m.refused++
		modcall.Reject(w)
		return
	}
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func TestModuleHealth(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.registerSurface()
	// The core makes the signing key at its start.
	c := newTestCore(t, f.st, nil)
	rec := httptest.NewRecorder()
	c.oidc.Handler().ServeHTTP(rec, httptest.NewRequest("GET", oidc.JWKSPath, nil))
	keys, err := modcall.ParseJWKS(rec.Body.Bytes())
	if err != nil || len(keys) != 1 {
		t.Fatalf("jwks: %v %v", keys, err)
	}
	m := &healthModule{keys: keys, now: f.now}
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	if code, _, stderr := f.runIngressCmd("set", "imkerei", "--upstream", srv.URL); code != 0 {
		t.Fatalf("ingress set: %s", stderr)
	}
	auditBefore := len(f.auditActions(""))

	var logs bytes.Buffer
	code, stdout, stderr := f.runHealth(&logs, "imkerei")
	if code != 0 || !strings.HasPrefix(stdout, "imkerei: 200 OK in ") || m.refused != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q, refused %d", code, stdout, stderr, m.refused)
	}

	m.refuse.Store(true)
	code, stdout, stderr = f.runHealth(&logs, "imkerei")
	if code != exitRuntime || !strings.HasPrefix(stdout, "imkerei: 401 Unauthorized") ||
		!strings.Contains(stderr, "clocks") || !strings.Contains(stderr, "http://localhost:8300/oidc/jwks") {
		t.Fatalf("401: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	// Neither the tokens nor anything else of the calls reaches log,
	// output or audit log.
	if len(m.tokens) != 2 || m.tokens[0] == m.tokens[1] {
		t.Fatalf("tokens = %d", len(m.tokens))
	}
	for _, tok := range m.tokens {
		if strings.Contains(logs.String(), tok) || strings.Contains(stdout+stderr, tok) {
			t.Fatal("a token reached the log or the output")
		}
	}
	if !strings.Contains(logs.String(), "module=imkerei") {
		t.Fatalf("log:\n%s", logs.String())
	}
	if n := len(f.auditActions("")); n != auditBefore {
		t.Fatalf("module-health wrote %d audit entries", n-auditBefore)
	}

	// An unreachable module is exit code 1.
	srv.Close()
	if code, _, stderr := f.runHealth(&logs, "imkerei"); code != exitRuntime || stderr == "" {
		t.Fatalf("unreachable: exit %d, stderr %q", code, stderr)
	}
}

func TestModuleHealthRefuses(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.registerSurface()
	var logs bytes.Buffer
	for name, args := range map[string][]string{
		"no argument":      {},
		"two arguments":    {"imkerei", "kasse"},
		"option":           {"--all"},
		"unknown module":   {"kasse"},
		"without upstream": {"imkerei"},
	} {
		t.Run(name, func(t *testing.T) {
			if code, stdout, _ := f.runHealth(&logs, args...); code != exitConfig || stdout != "" {
				t.Fatalf("exit %d, stdout %q; want 2", code, stdout)
			}
		})
	}
	if code, _, stderr := f.runHealth(&logs, "--help"); code != 0 || !strings.Contains(stderr, "usage: vos-core module-health") {
		t.Fatalf("help: exit %d, %q", code, stderr)
	}

	// Before the first start of the core there is no signing key.
	if code, _, stderr := f.runIngressCmd("set", "imkerei", "--upstream", "http://127.0.0.1:1"); code != 0 {
		t.Fatalf("ingress set: %s", stderr)
	}
	if code, _, stderr := f.runHealth(&logs, "imkerei"); code != exitRuntime || !strings.Contains(stderr, "Start vos-core once") {
		t.Fatalf("no signing key: exit %d, %q", code, stderr)
	}
	var n int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM oidc_signing_keys`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("signing keys = %d, %v; module-health must not make one", n, err)
	}

	// Without core.key: exit code 2, and no key is made.
	keyPath := filepath.Join(f.dir, auth.KeyFile)
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := f.runHealth(&logs, "imkerei"); code != exitConfig || !strings.Contains(stderr, auth.KeyFile) {
		t.Fatalf("no core.key: exit %d, %q", code, stderr)
	}
	if _, err := os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatalf("core.key was made: %v", err)
	}
	if strings.Contains(logs.String(), "Bearer") {
		t.Fatal("log holds a token")
	}
}
