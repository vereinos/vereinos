package vosauth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/sdk/vosauth"
	"github.com/vereinos/vereinos/sdk/vosauth/vosauthtest"
)

// clock is a settable time for the tests.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func newClock() *clock { return &clock{now: time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)} }

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// TestCacheRetryAfterError: after a failed load the next one comes after
// RetryAfterError, after one that worked only after Refetch.
func TestCacheRetryAfterError(t *testing.T) {
	k1 := vosauthtest.NewKey(t, "k1")
	k2 := vosauthtest.NewKey(t, "k2")
	var loads atomic.Int32
	var answer atomic.Int32 // 0: 503, 1: not JSON, 2: k1, 3: k1 and k2
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		loads.Add(1)
		switch answer.Load() {
		case 0:
			http.Error(w, "down", http.StatusServiceUnavailable)
		case 1:
			_, _ = w.Write([]byte("<html>"))
		case 2:
			_, _ = w.Write(vosauthtest.JWKS(k1))
		default:
			_, _ = w.Write(vosauthtest.JWKS(k1, k2))
		}
	}))
	defer srv.Close()
	clk := newClock()
	var failures atomic.Int32
	c := vosauth.NewCacheWith(srv.URL, srv.Client(), vosauth.CacheOptions{
		Now: clk.Now, OnError: func(error) { failures.Add(1) },
		Refetch: time.Minute, RetryAfterError: 5 * time.Second, Timeout: 5 * time.Second,
	})
	ctx := context.Background()
	expect := func(kid string, found bool, wantLoads, wantFailures int32) {
		t.Helper()
		if got := c.Key(ctx, kid) != nil; got != found {
			t.Fatalf("%s found = %v, want %v", kid, got, found)
		}
		if loads.Load() != wantLoads || failures.Load() != wantFailures {
			t.Fatalf("loads = %d, failures = %d, want %d and %d", loads.Load(), failures.Load(), wantLoads, wantFailures)
		}
	}

	expect("k1", false, 1, 1)
	clk.advance(5*time.Second - time.Nanosecond)
	expect("k1", false, 1, 1)
	answer.Store(1) // a broken answer is a failure too
	clk.advance(time.Nanosecond)
	expect("k1", false, 2, 2)
	answer.Store(2)
	clk.advance(5 * time.Second)
	expect("k1", true, 3, 2)

	// Now the last load worked: an unknown kid waits for Refetch.
	answer.Store(3)
	clk.advance(5 * time.Second)
	expect("k2", false, 3, 2)
	clk.advance(time.Minute - 5*time.Second - time.Nanosecond)
	expect("k2", false, 3, 2)
	clk.advance(time.Nanosecond)
	expect("k2", true, 4, 2)
}

// TestCacheDefaults: NewCacheWith without options waits RefetchInterval
// after a failed load too, like NewCache.
func TestCacheDefaults(t *testing.T) {
	var loads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		loads.Add(1)
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	clk := newClock()
	c := vosauth.NewCacheWith(srv.URL, nil, vosauth.CacheOptions{Now: clk.Now})
	c.Key(context.Background(), "k1")
	clk.advance(vosauth.RefetchInterval - time.Nanosecond)
	c.Key(context.Background(), "k1")
	if loads.Load() != 1 {
		t.Fatalf("loads = %d within the interval, want 1", loads.Load())
	}
	clk.advance(time.Nanosecond)
	c.Key(context.Background(), "k1")
	if loads.Load() != 2 {
		t.Fatalf("loads = %d after the interval, want 2", loads.Load())
	}
}

// TestCacheTimeout: a load that takes longer than Timeout fails.
func TestCacheTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer srv.Close()
	defer close(release)
	errs := make(chan error, 1)
	c := vosauth.NewCacheWith(srv.URL, srv.Client(), vosauth.CacheOptions{
		Timeout: 50 * time.Millisecond, OnError: func(err error) { errs <- err },
	})
	start := time.Now()
	if c.Key(context.Background(), "k1") != nil {
		t.Fatal("key from a load that timed out")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("load took %v despite a timeout of 50 ms", d)
	}
	select {
	case err := <-errs:
		if !strings.HasPrefix(err.Error(), "vosauth: jwks: ") {
			t.Fatalf("error %v", err)
		}
	default:
		t.Fatal("no error reported")
	}
}

func TestIssuerStatic(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1) }))
	defer srv.Close()
	for _, url := range []string{srv.URL, ""} {
		i := vosauth.NewIssuer(url, srv.Client(), vosauth.IssuerOptions{Static: "https://verein.example"})
		if iss, err := i.Get(context.Background()); err != nil || iss != "https://verein.example" {
			t.Fatalf("issuer = %q, %v", iss, err)
		}
	}
	if requests.Load() != 0 {
		t.Fatalf("%d requests with a static issuer", requests.Load())
	}
}

// TestIssuerDiscovery: the issuer comes from the discovery document; a
// failed load is retried after RetryAfterError, the first success holds.
func TestIssuerDiscovery(t *testing.T) {
	var requests atomic.Int32
	var status atomic.Int32
	status.Store(http.StatusServiceUnavailable)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/.well-known/openid-configuration" || r.Header.Get("Accept") != "application/json" {
			t.Errorf("request %s, Accept %q", r.URL.Path, r.Header.Get("Accept"))
		}
		w.WriteHeader(int(status.Load()))
		_, _ = w.Write([]byte(`{"issuer":"https://verein.example","jwks_uri":"x"}`))
	}))
	defer srv.Close()
	clk := newClock()
	i := vosauth.NewIssuer(srv.URL+"/.well-known/openid-configuration", srv.Client(), vosauth.IssuerOptions{
		Now: clk.Now, RetryAfterError: 5 * time.Second, Timeout: 5 * time.Second,
	})
	ctx := context.Background()
	expect := func(want string, wantRequests int32) {
		t.Helper()
		iss, err := i.Get(ctx)
		if iss != want || (err == nil) != (want != "") || requests.Load() != wantRequests {
			t.Fatalf("issuer = %q, %v, requests %d; want %q, %d", iss, err, requests.Load(), want, wantRequests)
		}
	}
	expect("", 1)
	status.Store(http.StatusOK)
	clk.advance(5*time.Second - time.Nanosecond)
	expect("", 1)
	clk.advance(time.Nanosecond)
	expect("https://verein.example", 2)
	status.Store(http.StatusServiceUnavailable)
	clk.advance(time.Hour)
	expect("https://verein.example", 2)
}

func TestIssuerRefused(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"not found", http.StatusNotFound, `{"issuer":"https://verein.example"}`},
		{"empty issuer", http.StatusOK, `{"issuer":""}`},
		{"no issuer", http.StatusOK, `{"jwks_uri":"https://verein.example/oidc/jwks"}`},
		{"issuer not a string", http.StatusOK, `{"issuer":42}`},
		{"not JSON", http.StatusOK, `<html>`},
		{"too large", http.StatusOK, `{"issuer":"https://verein.example","pad":"` + strings.Repeat("x", 64<<10) + `"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			i := vosauth.NewIssuer(srv.URL, srv.Client(), vosauth.IssuerOptions{})
			if iss, err := i.Get(context.Background()); err == nil || iss != "" {
				t.Fatalf("issuer = %q, %v", iss, err)
			}
		})
	}
	// No discovery URL and nothing configured: unknown, no panic.
	if iss, err := vosauth.NewIssuer("", nil, vosauth.IssuerOptions{}).Get(context.Background()); err == nil || iss != "" {
		t.Fatalf("issuer = %q, %v", iss, err)
	}
}

func TestIssuerTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer srv.Close()
	defer close(release)
	i := vosauth.NewIssuer(srv.URL, srv.Client(), vosauth.IssuerOptions{Timeout: 50 * time.Millisecond})
	start := time.Now()
	if _, err := i.Get(context.Background()); err == nil {
		t.Fatal("issuer from a load that timed out")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("load took %v despite a timeout of 50 ms", d)
	}
}
