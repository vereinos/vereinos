package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/config"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

// newHandler wraps everything in the clientaddr middleware, so the sign-in
// rate limit counts each client behind a trusted proxy on its own.
func TestNewHandlerResolvesClientsBehindTrustedProxy(t *testing.T) {
	for _, tc := range []struct {
		name    string
		proxies []string
		shared  bool
	}{
		{"trusted proxy", []string{"10.0.0.0/8"}, false},
		{"no trusted proxies", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Defaults()
			cfg.TrustedProxies = tc.proxies
			c, err := newCore(storetest.New(t), cfg, testKey, slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err != nil {
				t.Fatal(err)
			}
			h, _, err := newHandler(c)
			if err != nil {
				t.Fatal(err)
			}
			post := func(client string) int {
				req := httptest.NewRequest("POST", auth.Prefix+"/login/begin", strings.NewReader("{}"))
				req.RemoteAddr = "10.0.0.5:4000"
				req.Header.Set("X-Forwarded-For", client+", 10.0.0.9")
				req.Header.Set("Origin", cfg.PublicURL)
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				return rec.Code
			}
			for i := 0; post("198.51.100.1") != http.StatusTooManyRequests; i++ {
				if i > 10 {
					t.Fatal("client A: no 429 after 10 requests")
				}
			}
			if got := post("198.51.100.2") == http.StatusTooManyRequests; got != tc.shared {
				t.Fatalf("client B limited = %v, want %v", got, tc.shared)
			}
		})
	}
}

func TestNewCoreRejectsBadTrustedProxies(t *testing.T) {
	cfg := config.Defaults()
	cfg.TrustedProxies = []string{"0.0.0.0/0"}
	if _, err := newCore(storetest.New(t), cfg, testKey, slog.New(slog.NewTextHandler(io.Discard, nil))); err == nil || !strings.Contains(err.Error(), "trusted_proxies") {
		t.Fatalf("newCore = %v, want a trusted_proxies error", err)
	}
}
