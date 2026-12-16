package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// Test values only; never real secrets.
const testAPIKey = "test-only-ai-key-not-a-secret-4K"

var testActor = audit.Actor{Type: audit.ActorUser, ID: "00000000-0000-4000-8000-0000000000a1"}

func testKey(b byte) []byte { return bytes.Repeat([]byte{b}, KeySize) }

type fixture struct {
	t     *testing.T
	st    *store.Store
	log   *audit.Log
	svc   *Service
	dials atomic.Int32
	logs  *syncBuffer
}

// syncBuffer is a log sink the service may write to from any goroutine.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func newFixture(t *testing.T, opts Options) *fixture {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey(1)})
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, st: st, log: log, logs: &syncBuffer{}}
	f.svc = f.service(opts, testKey(1))
	return f
}

// service returns a Service on the fixture's store with the core key key;
// its connections count in f.dials and its warnings land in f.logs.
func (f *fixture) service(opts Options, key []byte) *Service {
	f.t.Helper()
	opts.Key = key
	opts.Logger = slog.New(slog.NewTextHandler(f.logs, nil))
	s, err := New(f.st, f.log, opts)
	if err != nil {
		f.t.Fatal(err)
	}
	s.dialHook = func(string, string) { f.dials.Add(1) }
	// No test resolves names over the network. Like DNS, the fake ignores
	// case and a trailing dot.
	s.lookup = func(_ context.Context, _, host string) ([]netip.Addr, error) {
		switch host = strings.TrimSuffix(strings.ToLower(host), "."); {
		case host == "localhost":
			return []netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("::1")}, nil
		case host == "llm.lan", host == "ki.lan", host == "xn--bcher-kva.lan":
			return []netip.Addr{netip.MustParseAddr("192.168.1.20")}, nil
		case host == "mixed.example":
			return []netip.Addr{netip.MustParseAddr("192.168.1.20"), netip.MustParseAddr("203.0.113.9")}, nil
		}
		return nil, &netError{}
	}
	return s
}

type netError struct{}

func (*netError) Error() string { return "no such host" }

// set sets up the provider at baseURL with the task import.mapping.
func (f *fixture) set(baseURL, apiKey string) {
	f.t.Helper()
	if _, err := f.svc.Set(context.Background(), testActor, Input{BaseURL: baseURL, Model: "test-model", APIKey: apiKey,
		Tasks: []string{TaskImportMapping}, Country: CountryLocal}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) calls() []audit.Record {
	f.t.Helper()
	recs, err := f.log.List(context.Background(), audit.Filter{Action: ActionCall})
	if err != nil {
		f.t.Fatal(err)
	}
	return recs
}

// fake is an OpenAI-compatible server. answer gives the content of the
// reply to the request body; check sees every request first.
type fake struct {
	*httptest.Server
	mu       sync.Mutex
	bodies   []string
	auth     []string
	requests atomic.Int32
}

func newFake(t *testing.T, answer func(body string) string) *fake {
	t.Helper()
	fk := &fake{}
	fk.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fk.requests.Add(1)
		b, _ := io.ReadAll(r.Body)
		fk.mu.Lock()
		fk.bodies = append(fk.bodies, string(b))
		fk.auth = append(fk.auth, r.Header.Get("Authorization"))
		fk.mu.Unlock()
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model":   "fake-model-1",
			"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": answer(string(b))}}},
		})
	}))
	t.Cleanup(fk.Close)
	return fk
}

func (fk *fake) lastBody() string {
	fk.mu.Lock()
	defer fk.mu.Unlock()
	if len(fk.bodies) == 0 {
		return ""
	}
	return fk.bodies[len(fk.bodies)-1]
}

func (fk *fake) lastAuth() string {
	fk.mu.Lock()
	defer fk.mu.Unlock()
	return fk.auth[len(fk.auth)-1]
}

func fixed(content string) func(string) string { return func(string) string { return content } }
