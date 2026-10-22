package members

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/store"
)

// syncBuffer is a bytes.Buffer safe for the concurrent writes of a logger.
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

// captureLogs sends everything logged through slog's default logger, at
// every level, to the returned buffer until the test ends.
func captureLogs(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return buf
}

// Not parallel: it replaces the default logger.
func TestLogsHoldNoPersonalData(t *testing.T) {
	logs := captureLogs(t)
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := New(st, 0)
	c := &clock{}
	c.set(t, "2026-05-01")
	svc.now = c.now
	a := &apiTest{t: t, svc: svc, clk: c, auth: &fakeAuth{}}
	if a.h, err = NewHandler(svc, a.auth); err != nil {
		t.Fatal(err)
	}

	names := []string{"Zebulon", "Quirinius", "Xanthippe", "Ottokar"}
	rec := a.do("POST", Prefix, `{"given_name":"Zebulon","family_name":"Quirinius","joined_on":"2001-02-03"}`)
	if rec.Code != 201 {
		t.Fatalf("create: %d", rec.Code)
	}
	id := decodeBody[map[string]any](t, rec)["id"].(string)
	self := Prefix + "/" + id
	steps := []struct{ method, path, body string }{
		{"PATCH", self, `{"given_name":"Xanthippe"}`},
		{"POST", self + "/leave", `{"left_on":"2024-12-24"}`},
		{"GET", self, ""},
		{"GET", Prefix + "?status=all", ""},
		// Errors
		{"POST", Prefix, `{"given_name":"Ottokar` + strings.Repeat("x", 100) + `","family_name":"Ottokar\u0000","joined_on":"Ottokar"}`},
		{"POST", Prefix, `{"given_name":"Ottokar","Ottokar":1}`},
		{"POST", Prefix, `{"given_name":"Ottokar` + strings.Repeat("x", 17<<10) + `"}`},
		{"PATCH", self, `{"joined_on":"2025-01-01"}`},
		{"POST", self + "/leave", `{"left_on":"1999-01-01"}`},
		{"GET", Prefix + "/Ottokar", ""},
	}
	for _, s := range steps {
		a.do(s.method, s.path, s.body)
	}
	if n, err := svc.PurgeExpired(ctx); err != nil || n != 1 {
		t.Fatalf("PurgeExpired = %d, %v", n, err)
	}
	// An internal error is logged with the id; names must still stay out.
	m := mustCreate(t, svc, "Ottokar", "Xanthippe", "2001-01-01")
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if rec := a.do("PATCH", Prefix+"/"+m.ID, `{"family_name":"Zebulon"}`); rec.Code != 500 {
		t.Fatalf("patch on closed store: %d", rec.Code)
	}

	out := logs.String()
	for _, n := range names {
		if strings.Contains(out, n) {
			t.Errorf("log contains %q:\n%s", n, out)
		}
	}
	for _, d := range []string{"2001-02-03", "2024-12-24"} {
		if strings.Contains(out, d) {
			t.Errorf("log contains date %s:\n%s", d, out)
		}
	}
	if !strings.Contains(out, `msg="members purge" erased=1`) {
		t.Errorf("purge count not logged:\n%s", out)
	}
	if !strings.Contains(out, m.ID) {
		t.Errorf("internal error not logged with the id:\n%s", out)
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.Contains(line, "members purge") && strings.Count(line, "=") != 4 { // time, level, msg, erased
			t.Errorf("purge logs more than the count: %s", line)
		}
	}
}
