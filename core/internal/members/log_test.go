package members

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/store"
	"vereinos.org/vereinos/core/internal/store/storetest"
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
	// Without the time: the log tests look for digits like "4711".
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug, ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
		if len(groups) == 0 && a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return buf
}

// Not parallel: it replaces the default logger.
func TestLogsHoldNoPersonalData(t *testing.T) {
	logs := captureLogs(t)
	ctx := context.Background()
	st, err := store.Open(ctx, storetest.Migrated(t, filepath.Join(t.TempDir(), "core.db")))
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceOn(t, st, 0)
	c := &clock{}
	c.set(t, "2026-05-01")
	svc.now = c.now
	a := &apiTest{t: t, svc: svc, clk: c, auth: &fakeAuth{principal: access.Principal{ID: "test-admin"}}}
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
		if strings.Contains(line, "members purge") && strings.Count(line, "=") != 3 { // level, msg, erased
			t.Errorf("purge logs more than the count: %s", line)
		}
	}
}

// The audit log holds field names, never names or dates of a member: it is
// append-only and outlives the member, so it must not become a second copy
// of the register.
func TestAuditHoldsNoPersonalData(t *testing.T) {
	a := newAPI(t)
	rec := a.do("POST", Prefix, `{"given_name":"Erika","family_name":"Musterfrau","joined_on":"2019-01-01"}`)
	if rec.Code != 201 {
		t.Fatalf("create: %d", rec.Code)
	}
	id := decodeBody[map[string]any](t, rec)["id"].(string)
	self := Prefix + "/" + id
	for _, s := range []struct{ method, path, body string }{
		{"PATCH", self, `{"family_name":"Mustermann","joined_on":"2020-01-01"}`},
		{"PATCH", self, `{"given_name":"Erika"}`},
		{"POST", self + "/leave", `{"left_on":"2024-06-30"}`},
		{"POST", self + "/leave", `{"left_on":"2024-06-30"}`},
		{"POST", Prefix, `{"given_name":"Erika","family_name":"Mustermann","joined_on":"2024-06-30"}`},
	} {
		if rec := a.do(s.method, s.path, s.body); rec.Code >= 300 {
			t.Fatalf("%s %s: %d %s", s.method, s.path, rec.Code, rec.Body)
		}
	}
	a.clk.set(t, "2028-01-01")
	if n, err := a.svc.PurgeExpired(t.Context()); err != nil || n != 1 {
		t.Fatalf("PurgeExpired = %d, %v", n, err)
	}

	rows, err := a.svc.st.DB().Query(`SELECT * FROM audit_log`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var entries int
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		entries++
		for i, v := range vals {
			text := fmt.Sprint(v)
			if b, ok := v.([]byte); ok {
				text = string(b)
			}
			for _, secret := range []string{"Erika", "Mustermann", "Musterfrau", "2019-01-01", "2020-01-01", "2024-06-30"} {
				if strings.Contains(text, secret) {
					t.Errorf("audit_log.%s holds %q: %s", cols[i], secret, text)
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	// create, update, leave, leave (replaced), create, erase; the second
	// PATCH changes no value.
	if entries != 6 {
		t.Fatalf("%d entries, want 6", entries)
	}
}
