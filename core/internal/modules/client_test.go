package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// socketPath returns a socket path in a new directory with a short path:
// sun_path holds about 100 bytes, and t.TempDir is longer on macOS.
func socketPath(t *testing.T) string {
	t.Helper()
	base := ""
	if runtime.GOOS != "windows" {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, "vm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "s.sock")
}

// fakeSupervisor serves h on a unix socket and returns its path.
func fakeSupervisor(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	path := socketPath(t)
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("no unix sockets here: %v", err)
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: time.Second}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return path
}

func answer(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/modules" {
			http.Error(w, "unexpected request", http.StatusTeapot)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, body)
	}
}

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func newLogger() (*slog.Logger, *logBuffer) {
	var b logBuffer
	return slog.New(slog.NewTextHandler(&b, nil)), &b
}

const testDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// entry is a valid module of the supervisor's answer; with changes applied.
func entry(changes map[string]any) string {
	m := map[string]any{
		"id": "imkerei", "name": map[string]string{"de": "Imkerei", "en": "Beekeeping"}, "version": "2026.10.0",
		"digest": testDigest, "installed_at": "2026-10-23T10:00:00Z", "database": "postgres",
		"state": "running", "health": "", "db_state": "running", "db_health": "healthy",
		"resources":     map[string]any{"memory_limit_mb": 640, "cpu_limit": 1.5, "memory_used_bytes": 125829120, "cpu_percent": 3.25},
		"something_new": true,
	}
	for k, v := range changes {
		if v == nil {
			delete(m, k)
			continue
		}
		m[k] = v
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func TestClientReadsModules(t *testing.T) {
	path := fakeSupervisor(t, answer(`{"modules":[`+entry(map[string]any{"publisher": "acme"})+`,`+entry(map[string]any{
		"id": "kasse", "name": nil, "digest": nil, "database": "", "db_state": "", "db_health": "", "state": "exited",
		"resources": map[string]any{"memory_limit_mb": 128, "cpu_limit": 0.25, "memory_used_bytes": nil, "cpu_percent": nil},
	})+`]}`))
	got, err := NewClient(path, nil).Modules(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("modules: %+v", got)
	}
	m := got[0]
	if m.ID != "imkerei" || m.Name["de"] != "Imkerei" || m.Version != "2026.10.0" || m.Digest != testDigest || m.Publisher != "acme" || !m.InstalledAt.Equal(time.Date(2026, 10, 23, 10, 0, 0, 0, time.UTC)) ||
		m.Database != "postgres" || m.State != "running" || m.DBHealth != "healthy" || m.MemoryLimitMB != 640 || m.CPULimit != 1.5 ||
		*m.MemoryUsedBytes != 125829120 || *m.CPUPercent != 3.25 {
		t.Fatalf("imkerei: %+v", m)
	}
	// Without publisher (an older supervisor) the module counts as vereinos.
	if k := got[1]; k.ID != "kasse" || k.Digest != "" || k.Publisher != PublisherVereinOS || k.Name != nil || k.State != "exited" || k.MemoryUsedBytes != nil || k.CPUPercent != nil {
		t.Fatalf("kasse: %+v", k)
	}
}

// The phase of an unfinished update passes through; one the core does not
// know blocks like an unfinished update.
func TestClientReadsUpdate(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
		want  string
	}{
		{"missing", nil, UpdateNone},
		{"none", "", UpdateNone},
		{"interrupted", "updating", UpdateRunning},
		{"restore pending", "restore_pending", UpdateRestorePending},
		{"unknown phase", "migrating", UpdateRunning},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := fakeSupervisor(t, answer(`{"modules":[`+entry(map[string]any{"update": tc.value})+`]}`))
			got, err := NewClient(path, nil).Modules(context.Background())
			if err != nil || len(got) != 1 {
				t.Fatalf("%+v, %v", got, err)
			}
			if got[0].Update != tc.want {
				t.Fatalf("update %q, want %q", got[0].Update, tc.want)
			}
		})
	}
}

func TestClientDropsInvalidEntries(t *testing.T) {
	cases := []struct {
		name    string
		changes map[string]any
		problem string
		logID   string
	}{
		{"id with capitals", map[string]any{"id": "Imkerei"}, "id", ""},
		{"reserved id", map[string]any{"id": "core"}, "id", ""},
		{"id as number", map[string]any{"id": 7}, "malformed", ""},
		{"version", map[string]any{"version": "1.0"}, "version", "imkerei"},
		{"short digest", map[string]any{"digest": "sha256:0123"}, "digest", "imkerei"},
		{"digest of another algorithm", map[string]any{"digest": "md5:0123456789abcdef0123456789abcdef"}, "digest", "imkerei"},
		{"publisher with capitals", map[string]any{"publisher": "Acme"}, "publisher", "imkerei"},
		{"publisher like vereinos", map[string]any{"publisher": "vereinos-fake"}, "publisher", "imkerei"},
		{"name with control character", map[string]any{"name": map[string]string{"de": "Imk\u0007erei"}}, "name", "imkerei"},
		{"name too long", map[string]any{"name": map[string]string{"de": strings.Repeat("x", 101)}}, "name", "imkerei"},
		{"empty name", map[string]any{"name": map[string]string{"de": ""}}, "name", "imkerei"},
		{"name language", map[string]any{"name": map[string]string{"deutsch": "Imkerei"}}, "name", "imkerei"},
		{"database", map[string]any{"database": "mysql"}, "database", "imkerei"},
		{"state", map[string]any{"state": "<script>"}, "state", "imkerei"},
		{"health", map[string]any{"health": "fine"}, "state", "imkerei"},
		{"db state", map[string]any{"db_state": "melting"}, "db_state", "imkerei"},
		{"db state without database", map[string]any{"database": "", "db_state": "running"}, "db_state", "imkerei"},
		{"no resources", map[string]any{"resources": nil}, "resources", "imkerei"},
		{"negative memory limit", map[string]any{"resources": map[string]any{"memory_limit_mb": -1, "cpu_limit": 1}}, "resources", "imkerei"},
		{"negative cpu limit", map[string]any{"resources": map[string]any{"memory_limit_mb": 1, "cpu_limit": -0.5}}, "resources", "imkerei"},
		{"huge cpu limit", map[string]any{"resources": map[string]any{"memory_limit_mb": 1, "cpu_limit": 1e9}}, "resources", "imkerei"},
		{"negative usage", map[string]any{"resources": map[string]any{"memory_limit_mb": 1, "cpu_limit": 1, "memory_used_bytes": -5}}, "resources", "imkerei"},
		{"negative cpu", map[string]any{"resources": map[string]any{"memory_limit_mb": 1, "cpu_limit": 1, "cpu_percent": -1}}, "resources", "imkerei"},
		{"fractional bytes", map[string]any{"resources": map[string]any{"memory_limit_mb": 1, "cpu_limit": 1, "memory_used_bytes": 1.5}}, "malformed", "imkerei"},
		{"time", map[string]any{"installed_at": "yesterday"}, "malformed", "imkerei"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok := entry(map[string]any{"id": "kasse"})
			path := fakeSupervisor(t, answer(`{"modules":[`+entry(tc.changes)+`,`+ok+`]}`))
			logger, logs := newLogger()
			got, err := NewClient(path, logger).Modules(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].ID != "kasse" {
				t.Fatalf("modules: %+v", got)
			}
			out := logs.String()
			wantID := "module=" + tc.logID + " "
			if tc.logID == "" {
				wantID = `module=""`
			}
			if !strings.Contains(out, "problem="+tc.problem) || !strings.Contains(out, wantID) {
				t.Fatalf("log: %s", out)
			}
			for _, leak := range []string{"script", "Imk", "mysql", "melting", "yesterday", "xxxx", "deutsch"} {
				if strings.Contains(out, leak) {
					t.Fatalf("log holds content %q: %s", leak, out)
				}
			}
		})
	}
	t.Run("duplicate", func(t *testing.T) {
		path := fakeSupervisor(t, answer(`{"modules":[`+entry(nil)+`,`+entry(map[string]any{"version": "2026.11.0"})+`]}`))
		logger, logs := newLogger()
		got, err := NewClient(path, logger).Modules(context.Background())
		if err != nil || len(got) != 1 || got[0].Version != "2026.10.0" || !strings.Contains(logs.String(), "problem=duplicate") {
			t.Fatalf("%+v %v %s", got, err, logs.String())
		}
	})
}

func TestClientRefusesAnswers(t *testing.T) {
	big := `{"modules":[` + strings.Repeat(entry(nil)+",", MaxAnswer/len(entry(nil))+1) + entry(nil) + `]}`
	cases := []struct {
		name string
		h    http.HandlerFunc
		want error
	}{
		{"not json", answer("<html>"), ErrInvalid},
		{"no modules", answer(`{}`), ErrInvalid},
		{"modules null", answer(`{"modules":null}`), ErrInvalid},
		{"modules no list", answer(`{"modules":{"id":"imkerei"}}`), ErrInvalid},
		{"array", answer(`[]`), ErrInvalid},
		{"too large", answer(big), ErrTooLarge},
		{"error status", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "x", http.StatusInternalServerError) }, ErrStatus},
		{"redirect", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://example.org/", http.StatusFound)
		}, ErrStatus},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := fakeSupervisor(t, tc.h)
			got, err := NewClient(path, nil).Modules(context.Background())
			if !errors.Is(err, tc.want) || got != nil {
				t.Fatalf("got %v, %v; want %v", got, err, tc.want)
			}
		})
	}
	t.Run("no socket", func(t *testing.T) {
		_, err := NewClient(socketPath(t), nil).Modules(context.Background())
		if !errors.Is(err, ErrUnreachable) {
			t.Fatalf("err: %v", err)
		}
	})
	t.Run("empty list", func(t *testing.T) {
		got, err := NewClient(fakeSupervisor(t, answer(`{"modules":[]}`)), nil).Modules(context.Background())
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("%#v %v", got, err)
		}
	})
}

// A supervisor that does not answer costs at most Timeout.
func TestClientTimeout(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	path := fakeSupervisor(t, func(http.ResponseWriter, *http.Request) { <-release })
	start := time.Now()
	_, err := NewClient(path, nil).Modules(context.Background())
	if !errors.Is(err, ErrUnreachable) {
		t.Fatalf("err: %v", err)
	}
	if d := time.Since(start); d < Timeout-100*time.Millisecond || d > Timeout+time.Second {
		t.Fatalf("took %s, want about %s", d, Timeout)
	}
}
