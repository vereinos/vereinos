package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/config"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

// Until login exists, every member endpoint answers 401, whatever the id
// or body, so nobody learns whether an id exists.
func TestNewHandlerDeniesAllMemberRequests(t *testing.T) {
	cfg := config.Defaults()
	st := storetest.New(t)
	svc, err := members.New(st, cfg.MemberRetentionYears)
	if err != nil {
		t.Fatal(err)
	}
	m, err := svc.Create(context.Background(), members.NewMember{GivenName: "Erika", FamilyName: "Mustermann", JoinedOn: "2020-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	h, err := newHandler(svc)
	if err != nil {
		t.Fatal(err)
	}

	p := members.Prefix
	known := p + "/" + m.ID
	unknown := p + "/00000000-0000-4000-8000-000000000000"
	for _, r := range []struct{ method, path, body, ctype string }{
		{"GET", p, "", ""},
		{"GET", p + "?status=all&limit=500", "", ""},
		{"GET", p + "?status=bogus&limit=-1", "", ""},
		{"GET", p + "/", "", ""},
		{"GET", known, "", ""},
		{"GET", unknown, "", ""},
		{"GET", p + "/not-an-id", "", ""},
		{"HEAD", known, "", ""},
		{"POST", p, `{"given_name":"E","family_name":"M","joined_on":"2020-01-01"}`, "application/json"},
		{"POST", p, `{"unknown":1}`, "application/json"},
		{"POST", p, `kaputt`, "text/plain"},
		{"POST", p, `{"given_name":"` + strings.Repeat("x", 20<<10) + `"}`, "application/json"},
		{"PATCH", known, `{"given_name":"X"}`, "application/json"},
		{"PATCH", unknown, `{"given_name":"X"}`, "application/json"},
		{"PATCH", known, `[`, "application/json"},
		{"POST", known + "/leave", `{"left_on":"2026-01-01"}`, "application/json"},
		{"POST", unknown + "/leave", `{"left_on":"2026-01-01"}`, "application/json"},
		{"POST", known + "/leave", `{"left_on":"kaputt"}`, "application/json"},
		{"DELETE", known, "", ""},
		{"PUT", p, "", ""},
		{"GET", known + "/deeper/path", "", ""},
	} {
		req := httptest.NewRequest(r.method, r.path, strings.NewReader(r.body))
		if r.ctype != "" {
			req.Header.Set("Content-Type", r.ctype)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status %d, want 401", r.method, r.path, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "Erika") || strings.Contains(rec.Body.String(), m.ID) {
			t.Errorf("%s %s: body leaks data: %s", r.method, r.path, rec.Body)
		}
	}
	if got, _ := svc.Get(context.Background(), m.ID); got != m {
		t.Fatalf("denied requests changed the member: %+v", got)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/vos/health", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("health: %d %s", rec.Code, rec.Body)
	}
	// Other /api paths stay 404 and do not fall back to the UI.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/unknown", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /api/v1/unknown: status %d, want 404", rec.Code)
	}
}

type countingPurger struct {
	calls atomic.Int32
	err   error
}

func (p *countingPurger) PurgeExpired(context.Context) (int, error) {
	p.calls.Add(1)
	return 0, p.err
}

func TestPurgeLoop(t *testing.T) {
	t.Run("runs at once and then per interval until cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		p := &countingPurger{err: errors.New("busy")}
		done := make(chan struct{})
		go func() { purgeLoop(ctx, p, time.Millisecond); close(done) }()
		deadline := time.Now().Add(5 * time.Second)
		for p.calls.Load() < 3 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if p.calls.Load() < 3 {
			t.Fatalf("purge ran %d times, want at least 3 despite errors", p.calls.Load())
		}
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("purgeLoop did not end with its context")
		}
	})
	t.Run("first run before the first tick", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		p := &countingPurger{}
		purgeLoop(ctx, p, time.Hour)
		if p.calls.Load() != 1 {
			t.Fatalf("purge ran %d times, want 1", p.calls.Load())
		}
	})
}

// freeAddr returns a loopback address with a port that was free a moment ago.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func TestRun(t *testing.T) {
	t.Run("opens the store and stops with the context", func(t *testing.T) {
		cfg := config.Defaults()
		cfg.Addr = freeAddr(t)
		cfg.DataDir = filepath.Join(t.TempDir(), "data")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		errc := make(chan error, 1)
		go func() { errc <- run(ctx, cfg) }()
		deadline := time.Now().Add(10 * time.Second)
		for {
			resp, err := http.Get("http://" + cfg.Addr + members.Prefix)
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode != http.StatusUnauthorized {
					t.Fatalf("member API: status %d, want 401", resp.StatusCode)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("server not reachable: %v", err)
			}
			time.Sleep(10 * time.Millisecond)
		}
		if _, err := os.Stat(filepath.Join(cfg.DataDir, "core.db")); err != nil {
			t.Fatalf("database not created: %v", err)
		}
		cancel()
		select {
		case err := <-errc:
			if err != nil {
				t.Fatalf("run: %v", err)
			}
		case <-time.After(15 * time.Second):
			t.Fatal("run did not return after cancel")
		}
	})
	t.Run("rejects an invalid retention before serving", func(t *testing.T) {
		cfg := config.Defaults()
		cfg.Addr = "127.0.0.1:0"
		cfg.DataDir = t.TempDir()
		cfg.MemberRetentionYears = 11
		if err := run(context.Background(), cfg); err == nil {
			t.Fatal("run accepted retention 11")
		}
	})
	t.Run("fails when the database cannot be opened", func(t *testing.T) {
		cfg := config.Defaults()
		cfg.Addr = "127.0.0.1:0"
		blocker := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(blocker, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		cfg.DataDir = blocker // a file, not a directory
		if err := run(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "open database") {
			t.Fatalf("run = %v, want open database error", err)
		}
	})
}
