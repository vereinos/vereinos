package modules

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
)

// fakeAuth lets the request through by its header X-Test: "admin" has
// core.system.read, "member" has not, anything else is not signed in.
type fakeAuth struct{}

func (fakeAuth) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	switch r.Header.Get("X-Test") {
	case "admin":
		if right != access.SystemRead {
			return access.Principal{}, errors.New("unexpected right " + string(right))
		}
		return access.Principal{ID: "a"}, nil
	case "member":
		return access.Principal{}, access.ErrForbidden
	case "broken":
		return access.Principal{}, errors.New("database locked")
	}
	return access.Principal{}, access.ErrUnauthenticated
}

type fakeSup struct {
	mods  []Status
	err   error
	calls int
}

func (f *fakeSup) Modules(context.Context) ([]Status, error) {
	f.calls++
	return f.mods, f.err
}

func ptr[T any](v T) *T { return &v }

func registered(context.Context) ([]Registered, error) {
	return []Registered{
		{ID: "imkerei", Name: map[string]string{"de": "Imkerei (Kern)", "en": "Beekeeping"}, Version: "2026.10.0"},
		{ID: "termine", Name: map[string]string{"de": "Termine", "en": "Dates"}, Version: "2026.9.1"},
		{ID: "alt"},
	}, nil
}

func newTestHandler(t *testing.T, opts Options) http.Handler {
	t.Helper()
	if opts.Registered == nil {
		opts.Registered = registered
	}
	logger, _ := newLogger()
	opts.Logger = logger
	h, err := NewHandler(opts, fakeAuth{})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

type listAnswer struct {
	Supervisor string
	Modules    []map[string]any
}

func get(t *testing.T, h http.Handler, who string) (*httptest.ResponseRecorder, listAnswer) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, Prefix, nil)
	req.Header.Set("X-Test", who)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out listAnswer
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("answer: %v: %s", err, rec.Body)
		}
	}
	return rec, out
}

func byID(t *testing.T, a listAnswer, id string) map[string]any {
	t.Helper()
	for _, m := range a.Modules {
		if m["id"] == id {
			return m
		}
	}
	t.Fatalf("module %s missing: %v", id, a.Modules)
	return nil
}

func TestHandlerRights(t *testing.T) {
	sup := &fakeSup{}
	h := newTestHandler(t, Options{Supervisor: sup})
	for _, tc := range []struct {
		who    string
		status int
		code   string
	}{
		{"", http.StatusUnauthorized, `"unauthenticated"`},
		{"member", http.StatusForbidden, `"forbidden"`},
		{"broken", http.StatusInternalServerError, `"internal"`},
	} {
		rec, _ := get(t, h, tc.who)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.code) || strings.Contains(rec.Body.String(), "imkerei") {
			t.Errorf("%q: %d %s", tc.who, rec.Code, rec.Body)
		}
	}
	if sup.calls != 0 {
		t.Fatalf("supervisor asked %d times without the right", sup.calls)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		req := httptest.NewRequest(method, Prefix, nil)
		req.Header.Set("X-Test", "admin")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d", method, rec.Code)
		}
	}
	rec, _ := get(t, h, "admin")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("admin: %d %v", rec.Code, rec.Header())
	}
}

func TestHandlerWithoutSupervisor(t *testing.T) {
	h := newTestHandler(t, Options{URLs: map[string]string{"termine": "https://termine-x.verein.example/"}})
	rec, out := get(t, h, "admin")
	if rec.Code != http.StatusOK || out.Supervisor != SupervisorOff || len(out.Modules) != 3 {
		t.Fatalf("%d %+v", rec.Code, out)
	}
	if ids := []any{out.Modules[0]["id"], out.Modules[1]["id"], out.Modules[2]["id"]}; ids[0] != "alt" || ids[1] != "imkerei" || ids[2] != "termine" {
		t.Fatalf("order: %v", ids)
	}
	m := byID(t, out, "termine")
	if m["managed"] != false || m["state"] != StateUnknown || m["sign_in"] != true || m["resources"] != nil || m["installed_at"] != nil ||
		m["version"] != "2026.9.1" || m["url"] != "https://termine-x.verein.example/" || m["disturbed"] != false {
		t.Fatalf("termine: %v", m)
	}
	if a := byID(t, out, "alt"); len(a["name"].(map[string]any)) != 0 || a["version"] != "" || a["url"] != nil {
		t.Fatalf("alt: %v", a)
	}
}

func TestHandlerSupervisorUnavailable(t *testing.T) {
	sup := &fakeSup{err: ErrTooLarge}
	rec, out := get(t, newTestHandler(t, Options{Supervisor: sup}), "admin")
	if rec.Code != http.StatusOK || out.Supervisor != SupervisorUnavailable || len(out.Modules) != 3 || byID(t, out, "imkerei")["managed"] != false {
		t.Fatalf("%d %+v", rec.Code, out)
	}
}

func TestHandlerMerges(t *testing.T) {
	sup := &fakeSup{mods: []Status{
		{ID: "imkerei", Name: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, Version: "2026.10.0", Database: "postgres",
			InstalledAt: time.Date(2026, 10, 23, 12, 0, 0, 0, time.FixedZone("CEST", 2*3600)),
			State:       "running", DBState: "running", DBHealth: "healthy",
			MemoryLimitMB: 640, CPULimit: 1.5, MemoryUsedBytes: ptr(int64(125829120)), CPUPercent: ptr(3.25)},
		{ID: "kasse", Version: "2026.10.2", State: "exited", MemoryLimitMB: 128, CPULimit: 0.25, MemoryUsedBytes: ptr(int64(0)), CPUPercent: ptr(0.0)},
	}}
	disturbed := map[string]bool{"imkerei": true}
	h := newTestHandler(t, Options{
		Supervisor: sup,
		URLs:       map[string]string{"imkerei": "https://imkerei-k7m2qx9a.verein.example/"},
		Disturbed:  func(id string) bool { return disturbed[id] },
	})
	rec, out := get(t, h, "admin")
	if rec.Code != http.StatusOK || out.Supervisor != SupervisorOK || len(out.Modules) != 4 {
		t.Fatalf("%d %+v", rec.Code, out)
	}
	m := byID(t, out, "imkerei")
	name := m["name"].(map[string]any)
	res := m["resources"].(map[string]any)
	if m["managed"] != true || m["sign_in"] != true || m["url"] != "https://imkerei-k7m2qx9a.verein.example/" || m["disturbed"] != true ||
		m["state"] != StateRunning || name["de"] != "Imkerei" || m["installed_at"] != "2026-10-23T10:00:00Z" ||
		res["memory_limit_mb"] != 640.0 || res["cpu_limit"] != 1.5 || res["memory_used_bytes"] != 125829120.0 || res["cpu_percent"] != 3.25 {
		t.Fatalf("imkerei: %v", m)
	}
	k := byID(t, out, "kasse")
	if k["managed"] != true || k["sign_in"] != false || k["url"] != nil || k["disturbed"] != false || k["state"] != StateStopped || k["version"] != "2026.10.2" {
		t.Fatalf("kasse: %v", k)
	}
	if tm := byID(t, out, "termine"); tm["managed"] != false || tm["state"] != StateUnknown {
		t.Fatalf("termine: %v", tm)
	}
	if strings.Contains(rec.Body.String(), "digest") || strings.Contains(rec.Body.String(), "db_state") {
		t.Fatalf("answer passes on supervisor details: %s", rec.Body)
	}
}

func TestHandlerRegisteredFails(t *testing.T) {
	h := newTestHandler(t, Options{Registered: func(context.Context) ([]Registered, error) { return nil, errors.New("disk I/O error") }})
	if rec, _ := get(t, h, "admin"); rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "disk") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestNewHandlerNeedsDependencies(t *testing.T) {
	if _, err := NewHandler(Options{Registered: registered}, nil); err == nil {
		t.Error("no authorizer accepted")
	}
	if _, err := NewHandler(Options{}, fakeAuth{}); err == nil {
		t.Error("no registered modules accepted")
	}
}

// Through the real client: a hanging, oversized or broken supervisor
// gives "unavailable" within the timeout, never an error status.
func TestHandlerWithRealClient(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	cases := map[string]http.HandlerFunc{
		"hangs":     func(http.ResponseWriter, *http.Request) { <-release },
		"too large": answer(`{"modules":[` + strings.Repeat(`{"id":"x"},`, MaxAnswer/10) + `{}]}`),
		"invalid":   answer(`{"modules":[{"id":`),
		"panicky":   answer(`{"modules":[null, 1, "x", {"resources":{"cpu_limit":"a"}}]}`),
	}
	for name, sup := range cases {
		t.Run(name, func(t *testing.T) {
			logger, _ := newLogger()
			h := newTestHandler(t, Options{Supervisor: NewClient(fakeSupervisor(t, sup), logger)})
			start := time.Now()
			rec, out := get(t, h, "admin")
			if rec.Code != http.StatusOK || time.Since(start) > Timeout+time.Second {
				t.Fatalf("%d after %s: %s", rec.Code, time.Since(start), rec.Body)
			}
			want := SupervisorUnavailable
			if name == "panicky" {
				want = SupervisorOK // every entry left out, the answer itself is fine
			}
			if out.Supervisor != want || len(out.Modules) != 3 {
				t.Fatalf("%+v", out)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	for _, tc := range []struct {
		s    Status
		want string
	}{
		{Status{State: "running"}, StateRunning},
		{Status{State: "running", Health: "healthy"}, StateRunning},
		{Status{State: "running", Health: "starting"}, StateStarting},
		{Status{State: "running", Health: "unhealthy"}, StateFailing},
		{Status{State: "created"}, StateStarting},
		{Status{State: "restarting"}, StateFailing},
		{Status{State: "dead"}, StateFailing},
		{Status{State: "exited"}, StateStopped},
		{Status{State: "paused"}, StateStopped},
		{Status{State: "removing"}, StateStopped},
		{Status{State: "not created"}, StateStopped},
		{Status{State: "unknown"}, StateUnknown},
		{Status{State: "something new"}, StateUnknown},
		{Status{Database: "postgres", State: "running", DBState: "running", DBHealth: "healthy"}, StateRunning},
		{Status{Database: "postgres", State: "running", DBState: "running", DBHealth: "starting"}, StateStarting},
		{Status{Database: "postgres", State: "running", DBState: "running", DBHealth: "unhealthy"}, StateFailing},
		{Status{Database: "postgres", State: "running", DBState: "exited"}, StateFailing},
		{Status{Database: "postgres", State: "running", DBState: "unknown"}, StateUnknown},
		{Status{Database: "postgres", State: "exited", DBState: "exited"}, StateStopped},
		{Status{Database: "postgres", State: "exited", DBState: "running", DBHealth: "healthy"}, StateStopped},
		{Status{Database: "postgres", State: "unknown", DBState: "unknown"}, StateUnknown},
		{Status{Database: "postgres", State: "restarting", DBState: "running", DBHealth: "healthy"}, StateFailing},
		{Status{Database: "postgres", State: "created", DBState: "running", DBHealth: "healthy"}, StateStarting},
	} {
		if got := Normalize(tc.s); got != tc.want {
			t.Errorf("Normalize(%+v) = %s, want %s", tc.s, got, tc.want)
		}
	}
}
