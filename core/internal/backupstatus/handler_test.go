package backupstatus

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/offsite"
)

// fakeAuth lets the request through by its header X-Test: "admin" has
// both rights with a fresh session, "stale" both without, "viewer" only
// core.system.read, "member" none, anything else is not signed in.
type fakeAuth struct{}

func (fakeAuth) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	switch who := r.Header.Get("X-Test"); who {
	case "admin", "stale":
		return access.Principal{ID: "acc1", Fresh: who == "admin"}, nil
	case "viewer":
		if right == access.SystemRead {
			return access.Principal{ID: "v"}, nil
		}
		return access.Principal{}, access.ErrForbidden
	case "member":
		return access.Principal{}, access.ErrForbidden
	}
	return access.Principal{}, access.ErrUnauthenticated
}

type fakeAudit struct {
	mu      sync.Mutex
	entries []audit.Entry
	err     error
}

func (f *fakeAudit) Append(_ context.Context, e audit.Entry) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return 0, f.err
	}
	f.entries = append(f.entries, e)
	return int64(len(f.entries)), nil
}

type testAPI struct {
	h          http.Handler
	audit      *fakeAudit
	dataDir    string
	recipients string
	logs       *bytes.Buffer
	env        env
}

func newAPI(t *testing.T, withRecipients bool) testAPI {
	t.Helper()
	e := newEnv(t, 0)
	if withRecipients {
		if _, _, err := backup.Keygen(e.recipients, now); err != nil {
			t.Fatal(err)
		}
	}
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	src, err := New(Options{Recipients: e.recipients, CoreDir: e.coreDir, OffsiteConfig: e.offsiteConfig, OffsiteStatus: e.offsiteState, Now: func() time.Time { return now }, Logger: log})
	if err != nil {
		t.Fatal(err)
	}
	a := &fakeAudit{}
	dataDir := t.TempDir()
	h, err := NewHandler(src, HandlerOptions{Audit: a, DataDir: dataDir, Now: func() time.Time { return now }, Logger: log}, fakeAuth{})
	if err != nil {
		t.Fatal(err)
	}
	return testAPI{h, a, dataDir, e.recipients, &logs, e}
}

func (a testAPI) do(t *testing.T, method, path, who, body string, ctx ...context.Context) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if len(ctx) > 0 {
		req = req.WithContext(ctx[0])
	}
	req.Header.Set("X-Test", who)
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("%s %s: Cache-Control %q", method, path, rec.Header().Get("Cache-Control"))
	}
	return rec
}

func errorCode(rec *httptest.ResponseRecorder) string {
	var out struct{ Error string }
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.Error
}

// listDir returns every path below dir with its content.
func listDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		data := ""
		if !d.IsDir() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			data = string(b)
		}
		out[p] = data
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestReportEndpoint(t *testing.T) {
	a := newAPI(t, false)
	for _, tc := range []struct {
		who    string
		status int
	}{{"admin", 200}, {"viewer", 200}, {"stale", 200}, {"member", 403}, {"", 401}} {
		rec := a.do(t, http.MethodGet, Prefix, tc.who, "")
		if rec.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.who, rec.Code, rec.Body)
		}
		if tc.status != 200 {
			continue
		}
		var r Report
		if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil || r.Level != LevelOff || r.Key != backup.RecipientsMissing || len(r.Parts) != 1 {
			t.Fatalf("%s %v", rec.Body, err)
		}
		if strings.Contains(rec.Body.String(), a.recipients) || strings.Contains(rec.Body.String(), "/") {
			t.Errorf("the report names a path: %s", rec.Body)
		}
	}
	if rec := a.do(t, http.MethodGet, Prefix, "member", ""); !strings.Contains(rec.Body.String(), `"any":true`) {
		t.Errorf("forbidden without the rights: %s", rec.Body)
	}
}

// Criterion 10 of K3-i: the report has "offsite"; configured only with
// the config file, last_run null without status file.
func TestReportOffsite(t *testing.T) {
	a := newAPI(t, true)
	get := func() map[string]any {
		t.Helper()
		rec := a.do(t, http.MethodGet, Prefix, "viewer", "")
		var out struct {
			Offsite map[string]any `json:"offsite"`
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Offsite == nil {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "/") {
			t.Errorf("the report names a path: %s", rec.Body)
		}
		return out.Offsite
	}
	o := get()
	if o["configured"] != false || o["last_run"] != nil || o["last_ok"] != nil || o["result"] != "" || o["unreadable"] != false {
		t.Errorf("without config: %v", o)
	}
	// Only looked at, never read: a file nobody may read counts.
	if err := os.WriteFile(a.env.offsiteConfig, []byte("{}"), 0o000); err != nil {
		t.Fatal(err)
	}
	if o := get(); o["configured"] != true || o["last_run"] != nil {
		t.Errorf("with config, without status: %v", o)
	}
	ok := offsite.NewStatus(now.Add(-30*time.Hour), nil, 1, nil)
	failed := offsite.NewStatus(now.Add(-6*time.Hour), &offsite.Error{Op: "put", Code: offsite.CodeAuth}, 0, &ok)
	if err := offsite.WriteStatus(filepath.Dir(a.env.offsiteState), failed); err != nil {
		t.Fatal(err)
	}
	o = get()
	if o["result"] != "failed" || o["code"] != "auth" || o["last_run"] != "2026-11-19T06:00:00Z" || o["last_ok"] != "2026-11-18T06:00:00Z" {
		t.Errorf("after a failure: %v", o)
	}
	if err := os.WriteFile(a.env.offsiteState, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if o := get(); o["unreadable"] != true || o["last_run"] != nil {
		t.Errorf("unreadable: %v", o)
	}
	// The copy off-site never changes the level of the backups.
	var r Report
	_ = json.Unmarshal(a.do(t, http.MethodGet, Prefix, "viewer", "").Body.Bytes(), &r)
	if r.Level != LevelOK && r.Level != LevelWarning {
		t.Errorf("level %s", r.Level)
	}
}

func TestKeygen(t *testing.T) {
	a := newAPI(t, false)
	before := listDir(t, a.dataDir)
	keysBefore := listDir(t, filepath.Dir(a.recipients))
	rec := a.do(t, http.MethodPost, KeygenPath, "stale", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var out struct{ Identity, Recipient, Created string }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.Identity, "AGE-SECRET-KEY-PQ-1") || !strings.HasPrefix(out.Recipient, "age1pq1") || out.Created != "2026-11-19T12:00:00Z" {
		t.Fatalf("%.40s %.20s %s", out.Identity, out.Recipient, out.Created)
	}
	// The pair belongs together.
	ids, err := backup.ReadIdentities(strings.NewReader(out.Identity))
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := ids[0].(*age.HybridIdentity); !ok || id.Recipient().String() != out.Recipient {
		t.Fatal("identity and recipient do not belong together")
	}
	if _, kind, err := backup.ParseRecipient(out.Recipient); err != nil || kind != backup.RecipientPQ {
		t.Fatal(err)
	}
	// Nothing stored, logged or recorded.
	if after := listDir(t, a.dataDir); len(after) != len(before) {
		t.Errorf("data directory changed: %v", after)
	}
	if after := listDir(t, filepath.Dir(a.recipients)); len(after) != len(keysBefore) {
		t.Errorf("key directory changed: %v", after)
	}
	if strings.Contains(a.logs.String(), "AGE-SECRET") || strings.Contains(a.logs.String(), out.Recipient) {
		t.Errorf("the log names the key: %s", a.logs)
	}
	if len(a.audit.entries) != 0 {
		t.Errorf("audit entries %v", a.audit.entries)
	}
	// Two calls, two pairs.
	if rec2 := a.do(t, http.MethodPost, KeygenPath, "admin", ""); rec2.Code != 200 || rec2.Body.String() == rec.Body.String() {
		t.Errorf("second keygen: %d", rec2.Code)
	}

	for _, tc := range []struct {
		name, who string
		status    int
		code      string
		ctx       context.Context
	}{
		{"read only", "viewer", 403, "forbidden", nil},
		{"no right", "member", 403, "forbidden", nil},
		{"not signed in", "", 401, "unauthenticated", nil},
		{"web terminal", "admin", 403, CodeNotInTerminal, auth.WithTerminal(context.Background(), "t1")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ctx []context.Context
			if tc.ctx != nil {
				ctx = append(ctx, tc.ctx)
			}
			rec := a.do(t, http.MethodPost, KeygenPath, tc.who, "", ctx...)
			if rec.Code != tc.status || errorCode(rec) != tc.code || strings.Contains(rec.Body.String(), "AGE-SECRET") {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
		})
	}

	b := newAPI(t, true)
	if rec := b.do(t, http.MethodPost, KeygenPath, "admin", ""); rec.Code != http.StatusConflict || errorCode(rec) != CodeKeyExists {
		t.Fatalf("with recipients file: %d %s", rec.Code, rec.Body)
	}
}

func TestRecipient(t *testing.T) {
	k, err := backup.GenerateKeyPair(now)
	if err != nil {
		t.Fatal(err)
	}
	body := func(s string) string {
		b, _ := json.Marshal(map[string]string{"recipient": s})
		return string(b)
	}
	cases := []struct {
		name, who, body string
		existing        bool
		ctx             context.Context
		status          int
		code            string
	}{
		{"not fresh", "stale", body(k.Recipient), false, nil, 403, CodeReauthRequired},
		{"web terminal", "admin", body(k.Recipient), false, auth.WithTerminal(context.Background(), "t1"), 403, CodeReauthRequired},
		{"read only", "viewer", body(k.Recipient), false, nil, 403, "forbidden"},
		{"not signed in", "", body(k.Recipient), false, nil, 401, "unauthenticated"},
		{"invalid key", "admin", body("age1nonsense"), false, nil, 400, CodeInvalidRecipient},
		{"two keys", "admin", body(k.Recipient + "\n" + k.Recipient), false, nil, 400, CodeInvalidRecipient},
		{"identity", "admin", body(k.Identity), false, nil, 400, CodeInvalidRecipient},
		{"no key", "admin", `{}`, false, nil, 400, "invalid_request"},
		{"unknown field", "admin", `{"recipient":"` + k.Recipient + `","path":"/etc"}`, false, nil, 400, "invalid_request"},
		{"too large", "admin", body(strings.Repeat("a", maxBody)), false, nil, 413, "too_large"},
		{"recipients file exists", "admin", body(k.Recipient), true, nil, 409, CodeKeyExists},
		{"valid", "admin", body(k.Recipient), false, nil, 202, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t, tc.existing)
			var ctx []context.Context
			if tc.ctx != nil {
				ctx = append(ctx, tc.ctx)
			}
			rec := a.do(t, http.MethodPost, RecipientPath, tc.who, tc.body, ctx...)
			if rec.Code != tc.status || errorCode(rec) != tc.code {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			request := filepath.Join(a.dataDir, RequestDir, RequestFile)
			if tc.status != http.StatusAccepted {
				if _, err := os.Stat(request); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("request written: %v", err)
				}
				if len(a.audit.entries) != 0 {
					t.Fatalf("audit %v", a.audit.entries)
				}
				return
			}
			data, err := os.ReadFile(request)
			if err != nil || string(data) != k.Recipient+"\n" {
				t.Fatalf("request %q %v", data, err)
			}
			if runtime.GOOS != "windows" {
				fi, _ := os.Stat(request)
				di, _ := os.Stat(filepath.Dir(request))
				if fi.Mode().Perm() != 0o600 || di.Mode().Perm() != 0o700 {
					t.Errorf("modes %04o %04o", fi.Mode().Perm(), di.Mode().Perm())
				}
			}
			want := audit.Entry{Actor: audit.Actor{Type: audit.ActorUser, ID: "acc1"}, Action: ActionKeyRequested,
				Target: audit.Target{Type: "backup", ID: "recipients"}, Details: map[string]string{"type": backup.RecipientPQ}}
			if len(a.audit.entries) != 1 || !sameEntry(a.audit.entries[0], want) {
				t.Fatalf("audit %+v", a.audit.entries)
			}
			if strings.Contains(a.logs.String(), k.Recipient) {
				t.Errorf("log names the key: %s", a.logs)
			}
		})
	}
}

// A failed audit entry writes no request.
func TestRecipientAuditFails(t *testing.T) {
	a := newAPI(t, false)
	a.audit.err = errors.New("disk full")
	k, _ := backup.GenerateKeyPair(now)
	rec := a.do(t, http.MethodPost, RecipientPath, "admin", `{"recipient":"`+k.Recipient+`"}`)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(a.dataDir, RequestDir, RequestFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("request written: %v", err)
	}
}

// A request that cannot be written answers 500 and gets a second entry,
// so the audit log shows no request that does not exist; neither entry
// nor the log names the key or the path.
func TestRecipientWriteFails(t *testing.T) {
	a := newAPI(t, false)
	// A file where the request directory belongs.
	if err := os.WriteFile(filepath.Join(a.dataDir, RequestDir), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	k, _ := backup.GenerateKeyPair(now)
	rec := a.do(t, http.MethodPost, RecipientPath, "admin", `{"recipient":"`+k.Recipient+`"}`)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	target := audit.Target{Type: "backup", ID: "recipients"}
	actor := audit.Actor{Type: audit.ActorUser, ID: "acc1"}
	want := []audit.Entry{
		{Actor: actor, Action: ActionKeyRequested, Target: target, Details: map[string]string{"type": backup.RecipientPQ}},
		{Actor: actor, Action: ActionKeyRequestFailed, Target: target, Details: map[string]string{"type": backup.RecipientPQ}},
	}
	if len(a.audit.entries) != len(want) {
		t.Fatalf("audit %+v", a.audit.entries)
	}
	for i, e := range a.audit.entries {
		if !sameEntry(e, want[i]) {
			t.Errorf("entry %d %+v, want %+v", i, e, want[i])
		}
		for _, v := range e.Details {
			if strings.Contains(v, k.Recipient) {
				t.Errorf("entry %d names the key", i)
			}
		}
	}
	logs := a.logs.String()
	if strings.Contains(logs, k.Recipient) || strings.Contains(logs, a.dataDir) || !strings.Contains(logs, "kind=failed") {
		t.Errorf("logs %s", logs)
	}
}

func sameEntry(a, b audit.Entry) bool {
	if a.Actor != b.Actor || a.Action != b.Action || a.Target != b.Target || len(a.Details) != len(b.Details) {
		return false
	}
	for k, v := range b.Details {
		if a.Details[k] != v {
			return false
		}
	}
	return true
}
