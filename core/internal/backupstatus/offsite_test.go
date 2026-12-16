package backupstatus

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/offsite"
	"github.com/vereinos/vereinos/core/internal/offsite/offsitetest"
)

// clock is a settable time for the tests of the setup.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type offsiteAPI struct {
	testAPI
	dav       *offsitetest.Server
	clock     *clock
	runDir    string
	resultDir string
	target    string
	lock      string
}

// newOffsiteAPI is the handler with a fake WebDAV target it trusts and
// may reach on loopback; every other address goes through
// offsite.CheckPublicAddress.
func newOffsiteAPI(t *testing.T) offsiteAPI {
	t.Helper()
	e := newEnv(t, 0)
	dav := offsitetest.New(t)
	davAddr := netip.MustParseAddrPort(dav.Srv.Listener.Addr().String())
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	c := &clock{t: now}
	etc := filepath.Dir(e.offsiteConfig)
	target, lock := filepath.Join(etc, "backup-offsite.target.json"), filepath.Join(etc, "backup-offsite.lock")
	src, err := New(Options{Recipients: e.recipients, CoreDir: e.coreDir, OffsiteConfig: e.offsiteConfig, OffsiteStatus: e.offsiteState,
		OffsiteTarget: target, OffsiteLock: lock, Now: c.Now, Logger: log})
	if err != nil {
		t.Fatal(err)
	}
	a := &fakeAudit{}
	dataDir, runDir, resultDir := t.TempDir(), t.TempDir(), t.TempDir()
	h, err := NewHandler(src, HandlerOptions{
		Audit: a, DataDir: dataDir, RunDir: runDir, SetupResult: filepath.Join(resultDir, offsite.ResultFile), Now: c.Now, Logger: log,
		Offsite: offsite.ClientOptions{RootCAs: dav.RootCAs(), CheckAddress: func(ap netip.AddrPort) error {
			if ap == davAddr {
				return nil
			}
			return offsite.CheckPublicAddress(ap)
		}},
	}, fakeAuth{})
	if err != nil {
		t.Fatal(err)
	}
	return offsiteAPI{testAPI{h, a, dataDir, e.recipients, &logs, e}, dav, c, runDir, resultDir, target, lock}
}

func (a offsiteAPI) body(url, password string, extra string) string {
	b, _ := json.Marshal(map[string]string{"url": url, "user": a.dav.User, "password": password})
	if extra != "" {
		return strings.TrimSuffix(string(b), "}") + "," + extra + "}"
	}
	return string(b)
}

func (a offsiteAPI) requestFile() string {
	return filepath.Join(a.runDir, offsite.RequestDirName, offsite.RequestFile)
}

func code(rec interface{ Bytes() []byte }) string {
	var out struct{ Code string }
	_ = json.Unmarshal(rec.Bytes(), &out)
	return out.Code
}

// Criterion 1: the codes of the connection test.
func TestOffsiteTestCodes(t *testing.T) {
	a := newOffsiteAPI(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var accepted atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			accepted.Add(1)
			_ = c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	host := strings.TrimPrefix(a.dav.Srv.URL, "https://")
	cases := []struct {
		name, url, password string
		fail                int
		want                string
	}{
		{"ok", a.dav.URL(), a.dav.Password, 0, "ok"},
		{"auth", a.dav.URL(), "wrong-" + a.dav.Password, 0, offsite.CodeAuth},
		{"forbidden", a.dav.URL(), a.dav.Password, http.StatusForbidden, offsite.CodeAuth},
		{"not found", a.dav.Srv.URL + "/elsewhere/x/", a.dav.Password, 0, offsite.CodeNotFound},
		{"redirect", a.dav.URL(), a.dav.Password, http.StatusMovedPermanently, offsite.CodeRedirect},
		{"http", "http://" + host + a.dav.Dir, a.dav.Password, 0, offsite.CodeConfigInvalid},
		{"user in url", "https://verein@" + host + a.dav.Dir, a.dav.Password, 0, offsite.CodeConfigInvalid},
		{"loopback", fmt.Sprintf("https://127.0.0.1:%d/d/", port), a.dav.Password, 0, offsite.CodeAddressRefused},
		{"loopback v6", fmt.Sprintf("https://[::1]:%d/d/", port), a.dav.Password, 0, offsite.CodeAddressRefused},
		{"metadata", "https://169.254.169.254/latest/", a.dav.Password, 0, offsite.CodeAddressRefused},
		{"name to loopback", fmt.Sprintf("https://localhost:%d/d/", port), a.dav.Password, 0, offsite.CodeAddressRefused},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.fail != 0 {
				a.dav.Fail["PROPFIND"] = tc.fail
			}
			// Each test a minute later: the limit is not what is tested here.
			a.clock.Add(time.Duration(i+1) * time.Minute)
			rec := a.do(t, http.MethodPost, OffsiteTestPath, "stale", a.body(tc.url, tc.password, ""))
			if rec.Code != http.StatusOK || code(rec.Body) != tc.want {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if strings.Contains(rec.Body.String(), a.dav.Password) || strings.Contains(a.logs.String(), a.dav.Password) {
				t.Error("the password is in the answer or the log")
			}
		})
	}
	if n := accepted.Load(); n != 0 {
		t.Errorf("%d connections to loopback", n)
	}
	// A TLS certificate nobody trusts.
	b := newOffsiteAPI(t)
	h, err := NewHandler(b.h.(*handler).src, HandlerOptions{Audit: b.audit, DataDir: b.dataDir, Now: b.clock.Now, Offsite: offsite.ClientOptions{CheckAddress: func(netip.AddrPort) error { return nil }}}, fakeAuth{})
	if err != nil {
		t.Fatal(err)
	}
	b.h = h
	if rec := b.do(t, http.MethodPost, OffsiteTestPath, "admin", b.body(b.dav.URL(), b.dav.Password, "")); code(rec.Body) != offsite.CodeTLS {
		t.Errorf("tls: %s", rec.Body)
	}
	if len(a.audit.entries) != 0 || len(listDir(t, a.runDir)) != 1 {
		t.Error("a test recorded or wrote something")
	}
}

// Criterion 1: the 11th test of an account in a minute is refused.
func TestOffsiteTestRateLimit(t *testing.T) {
	a := newOffsiteAPI(t)
	body := a.body(a.dav.URL(), a.dav.Password, "")
	for i := range 10 {
		if rec := a.do(t, http.MethodPost, OffsiteTestPath, "admin", body); rec.Code != http.StatusOK {
			t.Fatalf("test %d: %d", i+1, rec.Code)
		}
	}
	rec := a.do(t, http.MethodPost, OffsiteTestPath, "admin", body)
	if rec.Code != http.StatusTooManyRequests || errorCode(rec) != CodeRateLimited {
		t.Fatalf("11th: %d %s", rec.Code, rec.Body)
	}
	if ops := a.dav.TakeOps(); len(ops) != 10 {
		t.Errorf("%d requests to the target", len(ops))
	}
	a.clock.Add(time.Minute)
	if rec := a.do(t, http.MethodPost, OffsiteTestPath, "admin", body); rec.Code != http.StatusOK {
		t.Errorf("a minute later: %d", rec.Code)
	}
}

// Criterion 2: rights, fresh confirmation, no web terminal; nothing written.
func TestOffsiteRights(t *testing.T) {
	a := newOffsiteAPI(t)
	set := a.body(a.dav.URL(), a.dav.Password, `"keep_days":30,"replace":false`)
	for _, tc := range []struct {
		path, who, body string
		terminal        bool
		status          int
		code            string
	}{
		{OffsiteTestPath, "viewer", set, false, 403, ""},
		{OffsiteTestPath, "", set, false, 401, "unauthenticated"},
		{OffsitePath, "viewer", set, false, 403, ""},
		{OffsitePath, "stale", set, false, 403, CodeReauthRequired},
		{OffsitePath, "admin", set, true, 403, CodeReauthRequired},
		{OffsiteOffPath, "member", "", false, 403, ""},
		{OffsiteOffPath, "stale", "", false, 403, CodeReauthRequired},
		{OffsiteOffPath, "admin", "", true, 403, CodeReauthRequired},
	} {
		ctx := t.Context()
		if tc.terminal {
			ctx = auth.WithTerminal(ctx, "t1")
		}
		r := a.do(t, http.MethodPost, tc.path, tc.who, tc.body, ctx)
		if r.Code != tc.status || (tc.code != "" && errorCode(r) != tc.code) {
			t.Errorf("%s %s terminal=%v: %d %s", tc.path, tc.who, tc.terminal, r.Code, r.Body)
		}
	}
	if len(listDir(t, a.runDir)) != 1 || len(a.audit.entries) != 0 || len(a.dav.TakeOps()) != 0 {
		t.Error("something was written, recorded or tested")
	}
}

// Criteria 3, 4, 6 and 7: saving tests again and writes the request; the
// state follows the result file with the same id, or ends as not_taken.
func TestOffsiteSetupFlow(t *testing.T) {
	a := newOffsiteAPI(t)
	set := func(replace bool, password string) *bytes.Buffer {
		rec := a.do(t, http.MethodPost, OffsitePath, "admin", a.body(a.dav.URL(), password, fmt.Sprintf(`"keep_days":45,"replace":%v`, replace)))
		rec.Body.WriteString(fmt.Sprintf(" [%d]", rec.Code))
		return rec.Body
	}
	report := func() Offsite {
		t.Helper()
		rec := a.do(t, http.MethodGet, Prefix, "viewer", "")
		if strings.Contains(rec.Body.String(), a.dav.Password) || strings.Contains(rec.Body.String(), a.dav.User) || strings.Contains(rec.Body.String(), "/") {
			t.Errorf("report: %s", rec.Body)
		}
		var r Report
		if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r.Offsite
	}
	if o := report(); o.Setup != nil || o.Target != nil || o.Locked {
		t.Fatalf("before: %+v", o)
	}

	// A failed test before saving writes nothing.
	if b := set(false, "wrong-"+a.dav.Password); !strings.Contains(b.String(), `"error":"auth"`) || !strings.HasSuffix(b.String(), "[422]") {
		t.Fatalf("wrong password: %s", b)
	}
	if _, err := os.Lstat(a.requestFile()); !errors.Is(err, fs.ErrNotExist) || len(a.audit.entries) != 0 {
		t.Fatal("request written after a failed test")
	}

	b := set(false, a.dav.Password)
	if !strings.HasSuffix(b.String(), "[202]") {
		t.Fatalf("set: %s", b)
	}
	var out struct{ ID string }
	_ = json.Unmarshal(bytes.TrimSuffix(b.Bytes(), []byte(" [202]")), &out)
	info, err := os.Stat(a.requestFile())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("request %v %v", info, err)
	}
	data, _ := os.ReadFile(a.requestFile())
	req, err := offsite.ParseRequest(data)
	if err != nil || req.ID != out.ID || req.Action != offsite.ActionSet || string(req.Password) != a.dav.Password || req.KeepDays != 45 || req.Replace {
		t.Fatalf("request %v", err)
	}
	// The wrong password is refused before the fake records it.
	if ops := a.dav.TakeOps(); len(ops) != 1 || ops[0] != "PROPFIND " {
		t.Errorf("tested again: %q", ops)
	}
	if e := a.audit.entries; len(e) != 1 || e[0].Action != ActionOffsiteRequested || e[0].Details["action"] != "set" || e[0].Details["replace"] != "false" || e[0].Actor.ID != "acc1" {
		t.Errorf("audit %+v", e)
	}
	if o := report(); o.Setup == nil || o.Setup.ID != out.ID || o.Setup.State != SetupPending {
		t.Fatalf("pending: %+v", o.Setup)
	}
	// A second request waits.
	if b := set(true, a.dav.Password); !strings.Contains(b.String(), CodePending) || !strings.HasSuffix(b.String(), "[409]") {
		t.Errorf("second: %s", b)
	}
	if rec := a.do(t, http.MethodPost, OffsiteOffPath, "admin", ""); rec.Code != 409 || errorCode(rec) != CodePending {
		t.Errorf("off while pending: %d %s", rec.Code, rec.Body)
	}

	// The root service takes it (as offsite.InstallRequest would).
	me := os.Getuid()
	paths := offsite.InstallPaths{Request: a.requestFile(), Config: a.env.offsiteConfig, Lock: a.lock, Target: a.target, ResultDir: a.resultDir, StatusDir: filepath.Dir(a.env.offsiteState)}
	// A result of another request does not count.
	if err := offsite.WriteSetupResult(a.resultDir, offsite.SetupResult{ID: strings.Repeat("c", 32), At: now, Action: "set", Result: "ok", Code: "ok"}); err != nil {
		t.Fatal(err)
	}
	if o := report(); o.Setup.State != SetupPending {
		t.Fatalf("other id: %+v", o.Setup)
	}
	if _, err := offsite.InstallRequest(paths, me, now); err != nil {
		t.Fatal(err)
	}
	o := report()
	if o.Setup.State != SetupOK || o.Setup.Code != offsite.SetupOK || o.Target == nil || o.Target.KeepDays != 45 || !o.Configured {
		t.Fatalf("ok: %+v %+v", o.Setup, o.Target)
	}
	if e := a.audit.entries; len(e) != 2 || e[1].Action != ActionOffsiteResult || e[1].Details["code"] != "ok" {
		t.Errorf("audit %+v", e)
	}
	report() // recorded once
	if len(a.audit.entries) != 2 {
		t.Errorf("result recorded twice")
	}

	// Set up: without replace 409 exists, nothing tested.
	if b := set(false, a.dav.Password); !strings.Contains(b.String(), CodeExists) || !strings.HasSuffix(b.String(), "[409]") {
		t.Errorf("exists: %s", b)
	}
	if len(a.dav.TakeOps()) != 0 {
		t.Error("tested although the target exists")
	}

	// Off, never taken: after 60 s the request is gone.
	rec := a.do(t, http.MethodPost, OffsiteOffPath, "admin", "{}")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("off: %d %s", rec.Code, rec.Body)
	}
	a.clock.Add(59 * time.Second)
	if o := report(); o.Setup.State != SetupPending || !offsite.Configured(a.requestFile()) {
		t.Fatalf("59 s: %+v", o.Setup)
	}
	a.clock.Add(time.Second)
	if o := report(); o.Setup.State != SetupNotTaken || o.Setup.Code != SetupNotTaken {
		t.Fatalf("60 s: %+v", o.Setup)
	}
	if _, err := os.Lstat(a.requestFile()); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the request is still there")
	}
	if e := a.audit.entries; e[len(e)-1].Details["code"] != SetupNotTaken || e[len(e)-2].Details["action"] != "off" {
		t.Errorf("audit %+v", e)
	}

	// Off again, refused by the root service: failed with its code.
	if err := os.WriteFile(a.lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if o := report(); !o.Locked {
		t.Error("not locked")
	}
	if rec := a.do(t, http.MethodPost, OffsiteOffPath, "admin", ""); rec.Code != 409 || errorCode(rec) != CodeLocked {
		t.Errorf("locked: %d %s", rec.Code, rec.Body)
	}
	if b := set(true, a.dav.Password); !strings.Contains(b.String(), CodeLocked) {
		t.Errorf("set locked: %s", b)
	}
	_ = os.Remove(a.lock)
	if rec := a.do(t, http.MethodPost, OffsiteOffPath, "admin", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("off: %d %s", rec.Code, rec.Body)
	}
	if err := os.WriteFile(a.lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := offsite.InstallRequest(paths, me, now); err == nil {
		t.Fatal("no error with the lock")
	}
	if o := report(); o.Setup.State != SetupFailed || o.Setup.Code != offsite.SetupLocked || !o.Configured {
		t.Fatalf("locked: %+v", o.Setup)
	}
	_ = os.Remove(a.lock)

	// Off, taken.
	if rec := a.do(t, http.MethodPost, OffsiteOffPath, "admin", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("off: %d %s", rec.Code, rec.Body)
	}
	if _, err := offsite.InstallRequest(paths, me, now); err != nil {
		t.Fatal(err)
	}
	if o := report(); o.Setup.State != SetupOK || o.Configured || o.Target != nil {
		t.Fatalf("off: %+v", o)
	}
	if rec := a.do(t, http.MethodPost, OffsiteOffPath, "admin", ""); rec.Code != 409 || errorCode(rec) != CodeNotConfigured {
		t.Errorf("off without target: %d %s", rec.Code, rec.Body)
	}

	// Criterion 7: the password is only in the root config, never elsewhere.
	if strings.Contains(a.logs.String(), a.dav.Password) {
		t.Error("the log has the password")
	}
	for _, e := range a.audit.entries {
		if s := fmt.Sprint(e); strings.Contains(s, a.dav.Password) || strings.Contains(s, a.dav.User) {
			t.Errorf("audit entry %s", s)
		}
	}
	for _, dir := range []string{a.runDir, a.resultDir, filepath.Dir(a.env.offsiteState), a.dataDir, filepath.Dir(a.target)} {
		for p, content := range listDir(t, dir) {
			if strings.Contains(content, a.dav.Password) {
				t.Errorf("%s has the password", p)
			}
		}
	}
}

// A request left from before a restart is replaced after SetupTimeout.
func TestOffsiteStaleRequest(t *testing.T) {
	a := newOffsiteAPI(t)
	dir := filepath.Join(a.runDir, offsite.RequestDirName)
	if err := offsite.WriteRequest(dir, offsite.Request{V: 1, ID: strings.Repeat("d", 32), Action: offsite.ActionOff}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.env.offsiteConfig, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := now.Add(-30 * time.Second)
	_ = os.Chtimes(a.requestFile(), old, old)
	if rec := a.do(t, http.MethodPost, OffsiteOffPath, "admin", ""); rec.Code != 409 || errorCode(rec) != CodePending {
		t.Fatalf("young: %d %s", rec.Code, rec.Body)
	}
	if e := a.audit.entries; len(e) != 2 || e[0].Action != ActionOffsiteRequested || e[1].Action != ActionOffsiteRequestFailed {
		t.Errorf("audit after a pending request %+v", e)
	}
	old = now.Add(-2 * time.Minute)
	_ = os.Chtimes(a.requestFile(), old, old)
	if rec := a.do(t, http.MethodPost, OffsiteOffPath, "admin", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("old: %d %s", rec.Code, rec.Body)
	}
}

// A request that cannot be written leaves a second entry with the same
// actor, target and details, and no setup run.
func TestOffsiteRequestWriteFails(t *testing.T) {
	a := newOffsiteAPI(t)
	if err := os.WriteFile(filepath.Join(a.runDir, offsite.RequestDirName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.env.offsiteConfig, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if rec := a.do(t, http.MethodPost, OffsiteOffPath, "admin", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	target := audit.Target{Type: "backup", ID: "offsite"}
	actor := audit.Actor{Type: audit.ActorUser, ID: "acc1"}
	details := map[string]string{"action": offsite.ActionOff}
	want := []audit.Entry{
		{Actor: actor, Action: ActionOffsiteRequested, Target: target, Details: details},
		{Actor: actor, Action: ActionOffsiteRequestFailed, Target: target, Details: details},
	}
	if len(a.audit.entries) != len(want) {
		t.Fatalf("audit %+v", a.audit.entries)
	}
	for i, e := range a.audit.entries {
		if !sameEntry(e, want[i]) {
			t.Errorf("entry %d %+v, want %+v", i, e, want[i])
		}
	}
	if rec := a.do(t, http.MethodGet, Prefix, "viewer", ""); strings.Contains(rec.Body.String(), SetupPending) {
		t.Errorf("a failed request shows as pending: %s", rec.Body)
	}
}

func TestOffsiteBadBodies(t *testing.T) {
	a := newOffsiteAPI(t)
	for _, tc := range []struct{ path, body string }{
		{OffsiteTestPath, "not json"},
		{OffsiteTestPath, `{"url":"x","extra":1}`},
		{OffsiteTestPath, `{"url":"x","keep_days":3}`},
		{OffsitePath, `{"url":"x"} {}`},
		{OffsiteOffPath, `{"url":"x"}`},
	} {
		if rec := a.do(t, http.MethodPost, tc.path, "admin", tc.body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s: %d", tc.path, tc.body, rec.Code)
		}
	}
	if rec := a.do(t, http.MethodPost, OffsitePath, "admin", a.body("http://x/", "p", `"keep_days":30`)); rec.Code != 422 || errorCode(rec) != offsite.CodeConfigInvalid {
		t.Errorf("invalid url: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(t, http.MethodPost, OffsiteTestPath, "admin", a.body("https://h.example/", "", "")); code(rec.Body) != offsite.CodeConfigInvalid {
		t.Errorf("no password: %s", rec.Body)
	}
}
