package terminal

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// answer serves one fixed answer on a unix socket and records the
// requests.
func answer(t *testing.T, status int, body string) (*Client, func() []string) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "vc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("no unix sockets: %v", err)
	}
	var mu sync.Mutex
	var reqs []string
	srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		reqs = append(reqs, r.Method+" "+r.Host+r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return NewClient(path), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(reqs)
	}
}

func TestClientCreate(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		id     string
		err    error
	}{
		{"created", 201, `{"id":"0123456789abcdef","socket":"terminal/0123456789abcdef/pty.sock"}`, "0123456789abcdef", nil},
		{"socket is ignored", 201, `{"id":"0123456789abcdef","socket":"../../s.sock"}`, "0123456789abcdef", nil},
		{"short ID", 201, `{"id":"0123"}`, "", ErrInvalid},
		{"ID with a path", 201, `{"id":"../0123456789abc"}`, "", ErrInvalid},
		{"upper case ID", 201, `{"id":"0123456789ABCDEF"}`, "", ErrInvalid},
		{"not JSON", 201, `id`, "", ErrInvalid},
		{"limit", 409, `{"error":"terminal_limit"}`, "", ErrLimit},
		{"other conflict", 409, `{"error":"busy"}`, "", ErrStatus},
		{"unavailable", 503, `{"error":"terminal_unavailable"}`, "", ErrUnavailable},
		{"start timeout", 503, `{"error":"terminal_start_timeout"}`, "", ErrStartTimeout},
		{"internal", 500, `{"error":"internal"}`, "", ErrStatus},
		{"too large", 201, `{"id":"0123456789abcdef","x":"` + strings.Repeat("a", maxAnswer) + `"}`, "", ErrInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, reqs := answer(t, tc.status, tc.body)
			id, err := c.Create(context.Background())
			if id != tc.id || !errors.Is(err, tc.err) || (tc.err == nil) != (err == nil) {
				t.Fatalf("%q %v, want %q %v", id, err, tc.id, tc.err)
			}
			if !slices.Equal(reqs(), []string{"POST supervisor/v1/terminals"}) {
				t.Fatalf("requests %v", reqs())
			}
		})
	}
}

func TestClientList(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		ids    []string
		err    error
	}{
		{"two", 200, `{"terminals":[{"id":"0123456789abcdef","started_at":"2026-11-10T12:00:00Z"},{"id":"fedcba9876543210"}]}`, []string{"0123456789abcdef", "fedcba9876543210"}, nil},
		{"none", 200, `{"terminals":[]}`, []string{}, nil},
		{"invalid IDs left out", 200, `{"terminals":[{"id":"x"},{"id":"0123456789abcdef"}]}`, []string{"0123456789abcdef"}, nil},
		{"no list", 200, `{}`, nil, ErrInvalid},
		{"error", 503, `{"error":"terminal_unavailable"}`, nil, ErrStatus},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, reqs := answer(t, tc.status, tc.body)
			ids, err := c.List(context.Background())
			if !slices.Equal(ids, tc.ids) || !errors.Is(err, tc.err) || (tc.err == nil) != (err == nil) {
				t.Fatalf("%v %v, want %v %v", ids, err, tc.ids, tc.err)
			}
			if !slices.Equal(reqs(), []string{"GET supervisor/v1/terminals"}) {
				t.Fatalf("requests %v", reqs())
			}
		})
	}
}

func TestClientDelete(t *testing.T) {
	cases := []struct {
		name   string
		status int
		err    error
	}{
		{"removed", 204, nil},
		{"gone already", 404, nil},
		{"failed", 500, ErrStatus},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, reqs := answer(t, tc.status, "")
			err := c.Delete(context.Background(), "0123456789abcdef")
			if !errors.Is(err, tc.err) || (tc.err == nil) != (err == nil) {
				t.Fatalf("%v, want %v", err, tc.err)
			}
			if !slices.Equal(reqs(), []string{"DELETE supervisor/v1/terminals/0123456789abcdef"}) {
				t.Fatalf("requests %v", reqs())
			}
		})
	}
	c, reqs := answer(t, 204, "")
	if err := c.Delete(context.Background(), "../modules"); err == nil || len(reqs()) != 0 {
		t.Fatalf("invalid ID: %v, %v", err, reqs())
	}
}

func TestClientUnreachable(t *testing.T) {
	c := NewClient(filepath.Join(t.TempDir(), "missing.sock"))
	if _, err := c.Create(context.Background()); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("Create: %v", err)
	}
	if _, err := c.List(context.Background()); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("List: %v", err)
	}
}
