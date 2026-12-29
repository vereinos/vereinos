package modcall

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/ingress"
	"vereinos.org/vereinos/core/internal/jws"
)

// signer issues call tokens like oidc.CallSigner and remembers them.
type signer struct {
	key    testKey
	mu     sync.Mutex
	tokens []string
}

func (s *signer) CallToken(moduleID, method, target string, body []byte) (string, error) {
	jti := make([]byte, 16)
	_, _ = rand.Read(jti)
	now := time.Now().Unix()
	claims := map[string]any{
		"iss": vecIssuer, "aud": moduleID, "iat": now, "exp": now + 60, "jti": b64.EncodeToString(jti), "htm": method, "vos_path": target,
	}
	if body != nil {
		claims["vos_body_sha256"] = bodyHash(body)
	}
	tok, err := jws.SignES256Typed(s.key.priv, TokenType, s.key.kid, claims)
	s.mu.Lock()
	s.tokens = append(s.tokens, tok)
	s.mu.Unlock()
	return tok, err
}

// module is a test module server that checks every request with Verify.
type module struct {
	keys      KeySet
	mu        sync.Mutex
	cookies   int
	redirects atomic.Int32
	// hang closes when the test is done with hanging handlers.
	hang chan struct{}
}

func newModule(t *testing.T, s *signer) *module {
	t.Helper()
	keys, err := ParseJWKS(jwksJSON(t, s.key))
	if err != nil {
		t.Fatal(err)
	}
	m := &module{keys: keys, hang: make(chan struct{})}
	t.Cleanup(func() { close(m.hang) })
	return m
}

func (m *module) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	m.cookies += len(r.Header.Values("Cookie"))
	m.mu.Unlock()
	if r.URL.Path == "/vos/elsewhere" {
		m.redirects.Add(1)
	}
	if _, err := Verify(r, m.keys, vecIssuer, vecModule, time.Now()); err != nil {
		Reject(w)
		return
	}
	switch r.URL.Path {
	case "/vos/health":
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	case "/vos/redirect":
		http.Redirect(w, r, "/vos/elsewhere", http.StatusFound)
	case "/vos/hang-header":
		select {
		case <-m.hang:
		case <-r.Context().Done():
		}
	case "/vos/hang-body":
		_, _ = w.Write([]byte("{"))
		w.(http.Flusher).Flush()
		select {
		case <-m.hang:
		case <-r.Context().Done():
		}
	case "/vos/big":
		_, _ = w.Write(bytes.Repeat([]byte("x"), MaxHealthBody+1))
	case "/vos/export":
		_, _ = w.Write(bytes.Repeat([]byte("x"), 10))
	default:
		http.NotFound(w, r)
	}
}

// upstreams starts m over TCP and over a unix socket and returns both
// upstreams.
func upstreams(t *testing.T, m *module) map[string]string {
	t.Helper()
	tcp := httptest.NewServer(m)
	t.Cleanup(tcp.Close)
	// A short directory: sun_path holds about 104 bytes.
	dir, err := os.MkdirTemp("", "mc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "m.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	unix := httptest.NewUnstartedServer(m)
	unix.Listener = l
	unix.Start()
	t.Cleanup(unix.Close)
	return map[string]string{"tcp": tcp.URL, "unix": "unix:" + sock}
}

func TestClient(t *testing.T) {
	s := &signer{key: newTestKey(t, "k1")}
	m := newModule(t, s)
	var logs bytes.Buffer
	c := New(s, Options{
		ResponseHeaderTimeout: 200 * time.Millisecond,
		TotalTimeout:          time.Second,
		Logger:                slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	ctx := context.Background()
	for name, up := range upstreams(t, m) {
		t.Run(name, func(t *testing.T) {
			res, err := c.Health(ctx, vecModule, up)
			if err != nil || res.Status != http.StatusOK || string(res.Body) != `{"status":"ok"}` {
				t.Fatalf("health: %+v, %v", res, err)
			}

			// A token for another module is refused by the module.
			res, err = c.Health(ctx, "kasse", up)
			if err != nil || res.Status != http.StatusUnauthorized || string(res.Body) != RejectBody {
				t.Fatalf("other module: %+v, %v", res, err)
			}

			res, err = c.Do(ctx, Request{Module: vecModule, Upstream: up, Method: "GET", Target: "/vos/redirect", MaxBody: 1 << 10})
			if err != nil || res.Status != http.StatusFound || m.redirects.Load() != 0 {
				t.Fatalf("redirect: %+v, %v, %d requests to the target", res, err, m.redirects.Load())
			}

			start := time.Now()
			_, err = c.Do(ctx, Request{Module: vecModule, Upstream: up, Method: "GET", Target: "/vos/hang-header", MaxBody: 1 << 10})
			if err == nil || time.Since(start) > 900*time.Millisecond {
				t.Fatalf("hanging header: %v after %v", err, time.Since(start))
			}
			start = time.Now()
			_, err = c.Do(ctx, Request{Module: vecModule, Upstream: up, Method: "GET", Target: "/vos/hang-body", MaxBody: 1 << 10})
			if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
				t.Fatalf("hanging body: %v after %v", err, time.Since(start))
			}

			if _, err := c.Do(ctx, Request{Module: vecModule, Upstream: up, Method: "GET", Target: "/vos/big", MaxBody: MaxHealthBody}); !errors.Is(err, ErrTooLarge) {
				t.Fatalf("big answer: %v", err)
			}
			if _, err := c.Do(ctx, Request{Module: vecModule, Upstream: up, Method: "GET", Target: "/vos/export?subject=s-secret", MaxBody: 9}); !errors.Is(err, ErrTooLarge) {
				t.Fatalf("answer over the limit: %v", err)
			}
			res, err = c.Do(ctx, Request{Module: vecModule, Upstream: up, Method: "GET", Target: "/vos/export?subject=s-secret", MaxBody: 10})
			if err != nil || res.Status != http.StatusOK {
				t.Fatalf("answer at the limit: %+v, %v", res, err)
			}
		})
	}
	m.mu.Lock()
	cookies := m.cookies
	m.mu.Unlock()
	if cookies != 0 {
		t.Fatalf("the module saw %d cookie headers", cookies)
	}
	s.mu.Lock()
	tokens := s.tokens
	s.mu.Unlock()
	seen := map[string]bool{}
	for _, tok := range tokens {
		if seen[tok] {
			t.Fatal("a token was used twice")
		}
		seen[tok] = true
		if strings.Contains(logs.String(), tok) {
			t.Fatal("a token reached the log")
		}
	}
	if strings.Contains(logs.String(), "s-secret") || !strings.Contains(logs.String(), "module="+vecModule) {
		t.Fatalf("log:\n%s", logs.String())
	}
}

// Errors carry neither the request target nor the token.
func TestClientErrorsHideTarget(t *testing.T) {
	s := &signer{key: newTestKey(t, "k1")}
	var logs bytes.Buffer
	c := New(s, Options{DialTimeout: 200 * time.Millisecond, Logger: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close() // nothing listens there now
	_, err = c.Do(context.Background(), Request{Module: vecModule, Upstream: "http://" + addr, Method: "GET", Target: "/vos/export?subject=s-secret", MaxBody: 10})
	if err == nil {
		t.Fatal("no error without a module")
	}
	for _, out := range []string{err.Error(), logs.String()} {
		if strings.Contains(out, "s-secret") || strings.Contains(out, "/vos/export") || (len(s.tokens) > 0 && strings.Contains(out, s.tokens[0])) {
			t.Fatalf("output leaks the target or the token: %s", out)
		}
	}
}

func TestClientRefusesTargets(t *testing.T) {
	s := &signer{key: newTestKey(t, "k1")}
	c := New(s, Options{})
	for _, target := range []string{"", "/", "/vos", "/admin", "vos/health", "/vos/a b", "/vos/a#b", "/vos/a\x00", "//evil.example/vos/x", "/vos/%zz"} {
		if _, err := c.Do(context.Background(), Request{Module: vecModule, Upstream: "http://127.0.0.1:1", Method: "GET", Target: target, MaxBody: 1}); !errors.Is(err, ErrInvalidTarget) {
			t.Errorf("target %q: %v", target, err)
		}
	}
	if _, err := c.Health(context.Background(), vecModule, "http://x:1/path"); err == nil {
		t.Error("invalid upstream accepted")
	}
	if len(s.tokens) != 0 {
		t.Fatalf("%d tokens issued for refused requests", len(s.tokens))
	}
}

func TestExportTargets(t *testing.T) {
	tests := []struct {
		name, got, want string
	}{
		{"export plain", ExportTarget("abc", SubjectAccount), "/vos/export?subject=abc"},
		{"export escaped", ExportTarget("a b&c=d/é+", SubjectAccount), "/vos/export?subject=a+b%26c%3Dd%2F%C3%A9%2B"},
		{"export member", ExportTarget("a b", SubjectMember), "/vos/export?subject=a+b&subject_kind=member"},
		{"export unknown kind as account", ExportTarget("abc", ""), "/vos/export?subject=abc"},
		{"file plain", ExportFileTarget("f-1.pdf", "abc", SubjectAccount), "/vos/export/files/f-1.pdf?subject=abc"},
		{"file escaped", ExportFileTarget("a b/c?d", "x&y", SubjectAccount), "/vos/export/files/a%20b%2Fc%3Fd?subject=x%26y"},
		{"file member", ExportFileTarget("f-1.pdf", "x&y", SubjectMember), "/vos/export/files/f-1.pdf?subject=x%26y&subject_kind=member"},
		{"erase account", EraseTarget("a+b/c", SubjectAccount), "/vos/erase?subject=a%2Bb%2Fc"},
		{"erase member", EraseTarget("a+b/c", SubjectMember), "/vos/erase?subject=a%2Bb%2Fc&subject_kind=member"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("got %q, want %q", tt.got, tt.want)
			}
			// Every target goes out byte for byte (the token is bound to it).
			up, err := ingress.ParseUpstream("http://127.0.0.1:1")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := targetURL(up, tt.got); err != nil {
				t.Fatalf("targetURL(%q): %v", tt.got, err)
			}
		})
	}
}

func TestKindReported(t *testing.T) {
	for _, tc := range []struct {
		kind, reported string
		want           bool
	}{
		{SubjectAccount, "", true},
		{SubjectAccount, SubjectAccount, true},
		{SubjectAccount, SubjectMember, false},
		{SubjectMember, SubjectMember, true},
		{SubjectMember, "", false},
		{SubjectMember, SubjectAccount, false},
		{SubjectMember, "Member", false},
	} {
		if got := KindReported(tc.kind, tc.reported); got != tc.want {
			t.Errorf("KindReported(%q, %q) = %v", tc.kind, tc.reported, got)
		}
	}
}
