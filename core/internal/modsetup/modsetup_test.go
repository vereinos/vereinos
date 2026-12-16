package modsetup

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/jws"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modcall"
)

const testIssuer = "https://verein.test"

// testSigner issues call tokens like oidc.CallSigner.
type testSigner struct{ priv *ecdsa.PrivateKey }

func (s testSigner) CallToken(moduleID, method, target string) (string, error) {
	jti := make([]byte, 16)
	_, _ = rand.Read(jti)
	now := time.Now().Unix()
	return jws.SignES256Typed(s.priv, modcall.TokenType, "k1", map[string]any{
		"iss": testIssuer, "aud": moduleID, "iat": now, "exp": now + 60,
		"jti": base64.RawURLEncoding.EncodeToString(jti), "htm": method, "vos_path": target,
	})
}

// fakeModule is a module "beitraege" that checks every call token and
// answers GET /vos/setup with body after delay.
type fakeModule struct {
	keys    modcall.KeySet
	srv     *httptest.Server
	calls   atomic.Int32
	refused atomic.Int32

	mu     sync.Mutex
	status int
	body   string
	delay  time.Duration
	// gate, if set, holds every answer until it is closed.
	gate chan struct{}
}

func (f *fakeModule) set(status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.body = status, body
}

func (f *fakeModule) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	claims, err := modcall.Verify(r, f.keys, testIssuer, "beitraege", time.Now())
	if err != nil || claims.VosPath != modcall.SetupPath || claims.Htm != http.MethodGet || r.URL.RequestURI() != modcall.SetupPath {
		f.refused.Add(1)
		modcall.Reject(w)
		return
	}
	f.calls.Add(1)
	f.mu.Lock()
	status, body, delay, gate := f.status, f.body, f.delay, f.gate
	f.mu.Unlock()
	if gate != nil {
		<-gate
	}
	select {
	case <-time.After(delay):
	case <-r.Context().Done():
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

const openBody = `{"contract":"vos-setup.v1","module":"beitraege","state":"open","steps":{"done":1,"total":3}}`

type env struct {
	mod       *fakeModule
	cache     *Cache
	now       time.Time
	nowMu     sync.Mutex
	disturbed atomic.Bool
	listed    atomic.Bool
	// listings counts the calls of Modules.
	listings atomic.Int32
	logs     *bytes.Buffer
}

func newEnv(t *testing.T) *env {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{mod: &fakeModule{keys: modcall.KeySet{"k1": &priv.PublicKey}, status: http.StatusOK, body: openBody}, now: time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC), logs: &bytes.Buffer{}}
	e.mod.srv = httptest.NewServer(e.mod)
	t.Cleanup(e.mod.srv.Close)
	e.listed.Store(true)
	var logMu sync.Mutex
	e.cache = New(Options{
		Caller: modcall.New(testSigner{priv}, modcall.Options{}),
		Modules: func(context.Context) ([]Module, error) {
			e.listings.Add(1)
			if !e.listed.Load() {
				return nil, nil
			}
			return []Module{{ID: "beitraege", Name: map[string]string{"de": "Beiträge", "en": "Fees"},
				Setup: manifest.Setup{Path: "/einrichten", Right: "beitraege.verwalten"}, Upstream: e.mod.srv.URL}}, nil
		},
		Disturbed: func(string) bool { return e.disturbed.Load() },
		Timeout:   300 * time.Millisecond,
		Now: func() time.Time {
			e.nowMu.Lock()
			defer e.nowMu.Unlock()
			return e.now
		},
		Logger: slog.New(slog.NewTextHandler(lockedWriter{&logMu, e.logs}, nil)),
	})
	t.Cleanup(e.cache.Wait)
	return e
}

type lockedWriter struct {
	mu *sync.Mutex
	b  *bytes.Buffer
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func (e *env) advance(d time.Duration) {
	e.nowMu.Lock()
	defer e.nowMu.Unlock()
	e.now = e.now.Add(d)
}

// settled reads the state, waits for the call it started and reads again.
func (e *env) settled() Status {
	e.cache.Status("beitraege")
	e.cache.Wait()
	return e.cache.Status("beitraege")
}

func TestFetch(t *testing.T) {
	e := newEnv(t)
	if st := e.cache.Status("beitraege"); st.State != StateUnknown || !st.At.IsZero() {
		t.Fatalf("before the first answer: %+v", st)
	}
	e.cache.Wait()
	st := e.cache.Status("beitraege")
	if st.State != StateOpen || st.Steps == nil || *st.Steps != (Steps{Done: 1, Total: 3}) || !st.At.Equal(e.now) {
		t.Fatalf("status = %+v", st)
	}
	if e.mod.calls.Load() != 1 || e.mod.refused.Load() != 0 {
		t.Fatalf("calls %d, refused %d", e.mod.calls.Load(), e.mod.refused.Load())
	}
	// Within MaxAge nobody asks again.
	e.advance(MaxAge - time.Second)
	e.cache.Status("beitraege")
	e.cache.Wait()
	if e.mod.calls.Load() != 1 {
		t.Fatalf("asked again within MaxAge: %d calls", e.mod.calls.Load())
	}
}

func TestUnknown(t *testing.T) {
	secret := "Geheimnis-im-Body"
	for _, tc := range []struct {
		name   string
		status int
		body   string
		delay  time.Duration
	}{
		{"invalid", http.StatusOK, `{"contract":"vos-setup.v1","module":"beitraege","state":"` + secret + `"}`, 0},
		{"with url", http.StatusOK, `{"contract":"vos-setup.v1","module":"beitraege","state":"open","url":"https://` + secret + `.example"}`, 0},
		{"other module", http.StatusOK, `{"contract":"vos-setup.v1","module":"chat","state":"open"}`, 0},
		{"done over total", http.StatusOK, `{"contract":"vos-setup.v1","module":"beitraege","state":"open","steps":{"done":4,"total":3}}`, 0},
		{"too large", http.StatusOK, `{"contract":"vos-setup.v1","module":"beitraege","state":"open"` + strings.Repeat(" ", 5000) + `}`, 0},
		{"server error", http.StatusInternalServerError, `{"error":"` + secret + `"}`, 0},
		{"not found", http.StatusNotFound, `{"error":"not_found"}`, 0},
		{"timeout", http.StatusOK, openBody, 2 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.mod.set(tc.status, tc.body)
			e.mod.delay = tc.delay
			if st := e.settled(); st.State != StateUnknown || st.Steps != nil || st.At.IsZero() {
				t.Fatalf("status = %+v", st)
			}
			if e.mod.calls.Load() != 1 {
				t.Fatalf("calls = %d", e.mod.calls.Load())
			}
			if strings.Contains(e.logs.String(), secret) {
				t.Fatalf("the log holds the answer: %s", e.logs)
			}
		})
	}
}

// A module whose circuit breaker is open is not asked.
func TestDisturbed(t *testing.T) {
	e := newEnv(t)
	e.disturbed.Store(true)
	if st := e.settled(); st.State != StateUnknown {
		t.Fatalf("status = %+v", st)
	}
	if e.mod.calls.Load() != 0 {
		t.Fatalf("a disturbed module was called %d times", e.mod.calls.Load())
	}
}

// Ten readers of a stale entry start one call.
func TestOneCallForStaleEntry(t *testing.T) {
	e := newEnv(t)
	e.settled()
	e.advance(MaxAge)
	gate := make(chan struct{})
	e.mod.mu.Lock()
	e.mod.gate = gate
	e.mod.mu.Unlock()
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if st := e.cache.Status("beitraege"); st.State != StateOpen {
				t.Errorf("stale entry read as %+v", st)
			}
		}()
	}
	wg.Wait()
	close(gate)
	e.cache.Wait()
	if n := e.mod.calls.Load(); n != 2 {
		t.Fatalf("calls = %d, want 2 (first answer and one refresh)", n)
	}
}

// After an install or update the module is asked again, also while a
// call runs; a removed module loses its entry.
func TestRefreshAndRemove(t *testing.T) {
	e := newEnv(t)
	e.settled()
	e.mod.set(http.StatusOK, `{"contract":"vos-setup.v1","module":"beitraege","state":"done"}`)
	e.cache.Refresh("beitraege")
	e.cache.Wait()
	if st := e.cache.Status("beitraege"); st.State != StateDone || st.Steps != nil {
		t.Fatalf("after Refresh: %+v", st)
	}

	// A Refresh during a call asks once more after it.
	gate := make(chan struct{})
	e.mod.mu.Lock()
	e.mod.gate = gate
	e.mod.mu.Unlock()
	e.cache.Refresh("beitraege")
	e.cache.Refresh("beitraege")
	e.mod.set(http.StatusOK, `{"contract":"vos-setup.v1","module":"beitraege","state":"later"}`)
	close(gate)
	e.cache.Wait()
	if n := e.mod.calls.Load(); n != 4 {
		t.Fatalf("calls = %d, want 4", n)
	}
	if st := e.cache.Status("beitraege"); st.State != StateLater {
		t.Fatalf("after the second call: %+v", st)
	}

	e.cache.Remove("beitraege")
	e.cache.mu.Lock()
	_, ok := e.cache.entries["beitraege"]
	e.cache.mu.Unlock()
	if ok {
		t.Fatal("the entry stays after Remove")
	}

	// A module no longer listed loses its entry with RefreshAll.
	e.settled()
	e.listed.Store(false)
	if err := e.cache.RefreshAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.cache.Wait()
	e.cache.mu.Lock()
	n := len(e.cache.entries)
	e.cache.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d entries after RefreshAll without modules", n)
	}
}

func TestRefreshAll(t *testing.T) {
	e := newEnv(t)
	if err := e.cache.RefreshAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.cache.Wait()
	if st := e.cache.Status("beitraege"); st.State != StateOpen {
		t.Fatalf("after RefreshAll: %+v", st)
	}
}

// After Close no call starts: the store behind Modules may be closed.
func TestNoCallAfterClose(t *testing.T) {
	e := newEnv(t)
	e.settled()
	e.cache.Close()
	before := e.mod.calls.Load()
	e.advance(MaxAge)
	e.cache.Status("beitraege")
	e.cache.Refresh("beitraege")
	if err := e.cache.RefreshAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.cache.Wait()
	if n := e.mod.calls.Load(); n != before {
		t.Fatalf("calls = %d after Close, want %d", n, before)
	}
	e.cache.mu.Lock()
	fetching := e.cache.entries["beitraege"].fetching
	e.cache.mu.Unlock()
	if fetching {
		t.Fatal("entry marked as fetching after Close")
	}
}

// A call for a module the cache saw listed does not list the modules
// again; only a module it has not seen listed yet costs one listing.
func TestCallUsesListedModule(t *testing.T) {
	e := newEnv(t)
	if err := e.cache.RefreshAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.cache.Wait()
	if n := e.listings.Load(); n != 1 {
		t.Fatalf("RefreshAll listed %d times, want 1", n)
	}
	e.advance(MaxAge)
	if st := e.cache.Status("beitraege"); st.State != StateOpen {
		t.Fatalf("status = %+v", st)
	}
	e.cache.Wait()
	e.cache.Refresh("beitraege")
	e.cache.Wait()
	if n := e.listings.Load(); n != 1 {
		t.Fatalf("Status and Refresh listed: %d listings, want 1", n)
	}
	if n := e.mod.calls.Load(); n != 3 {
		t.Fatalf("calls = %d, want 3", n)
	}

	// A module just installed is not known yet: one listing.
	f := newEnv(t)
	f.cache.Refresh("beitraege")
	f.cache.Wait()
	if st := f.cache.Status("beitraege"); st.State != StateOpen {
		t.Fatalf("after Refresh of a new module: %+v", st)
	}
	f.cache.Refresh("beitraege")
	f.cache.Wait()
	if n := f.listings.Load(); n != 1 {
		t.Fatalf("listings = %d, want 1", n)
	}
}
