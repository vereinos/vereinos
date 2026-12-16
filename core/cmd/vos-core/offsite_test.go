package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/offsite"
	"github.com/vereinos/vereinos/core/internal/offsite/offsitetest"
)

// offsiteWorld points the commands at temporary folders and trusts the
// fake WebDAV server.
type offsiteWorld struct {
	dav                          *offsitetest.Server
	etc, state, core, mods, cred string
}

func newOffsiteWorld(t *testing.T) offsiteWorld {
	t.Helper()
	w := offsiteWorld{dav: offsitetest.New(t), etc: t.TempDir(), state: t.TempDir(), core: t.TempDir(), mods: t.TempDir(), cred: t.TempDir()}
	oldEnv, oldOpts := offsiteEnv, offsiteClientOptions
	offsiteEnv.config = filepath.Join(w.etc, "backup-offsite.json")
	offsiteEnv.statusDir, offsiteEnv.coreDir, offsiteEnv.modulesDir = w.state, w.core, w.mods
	offsiteEnv.target, offsiteEnv.lock = filepath.Join(w.etc, "backup-offsite.target.json"), filepath.Join(w.etc, "backup-offsite.lock")
	offsiteEnv.resultDir = t.TempDir()
	offsiteClientOptions = offsite.ClientOptions{RootCAs: w.dav.RootCAs()}
	t.Cleanup(func() { offsiteEnv, offsiteClientOptions = oldEnv, oldOpts })
	return w
}

// run runs `vos-core backup offsite <args>` as euid with stdin.
func (w offsiteWorld) run(t *testing.T, euid int, stdin string, environ []string, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	env := recoverEnv{environ: environ, stdout: &out, stderr: &out, euid: func() int { return euid }, now: time.Now, stdin: strings.NewReader(stdin)}
	code := runBackup(context.Background(), append([]string{"offsite"}, args...), env)
	return code, out.String()
}

// noSecret fails if the password of the fake is anywhere in s.
func (w offsiteWorld) noSecret(t *testing.T, where, s string) {
	t.Helper()
	if strings.Contains(s, w.dav.Password) {
		t.Errorf("%s shows the password: %s", where, s)
	}
}

// Criterion 1 and 8: setup refuses everything wrong with exit 2 and
// writes nothing; the password is never printed.
func TestOffsiteSetupRefuses(t *testing.T) {
	w := newOffsiteWorld(t)
	url := w.dav.URL()
	pw := w.dav.Password + "\n"
	for _, tc := range []struct {
		name  string
		euid  int
		stdin string
		args  []string
	}{
		{"not root", 1000, pw, []string{"--url", url, "--user", "verein", "--password-stdin"}},
		{"http", 0, pw, []string{"--url", strings.Replace(url, "https://", "http://", 1), "--user", "verein", "--password-stdin"}},
		{"user in url", 0, pw, []string{"--url", strings.Replace(url, "https://", "https://verein@", 1), "--user", "verein", "--password-stdin"}},
		{"password in url", 0, pw, []string{"--url", strings.Replace(url, "https://", "https://verein:"+w.dav.Password+"@", 1), "--user", "verein", "--password-stdin"}},
		{"query", 0, pw, []string{"--url", url + "?a=b", "--user", "verein", "--password-stdin"}},
		{"fragment", 0, pw, []string{"--url", url + "#x", "--user", "verein", "--password-stdin"}},
		{"no user", 0, pw, []string{"--url", url, "--password-stdin"}},
		{"no password-stdin", 0, pw, []string{"--url", url, "--user", "verein"}},
		{"password as argument", 0, pw, []string{"--url", url, "--user", "verein", "--password", w.dav.Password}},
		{"empty stdin", 0, "", []string{"--url", url, "--user", "verein", "--password-stdin"}},
		{"empty line", 0, "\n", []string{"--url", url, "--user", "verein", "--password-stdin"}},
		{"keep-days 0", 0, pw, []string{"--url", url, "--user", "verein", "--password-stdin", "--keep-days", "0"}},
		{"keep-days 3651", 0, pw, []string{"--url", url, "--user", "verein", "--password-stdin", "--keep-days", "3651"}},
		{"extra argument", 0, pw, []string{"--url", url, "--user", "verein", "--password-stdin", "x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, out := w.run(t, tc.euid, tc.stdin, nil, append([]string{"setup"}, tc.args...)...)
			if code != exitConfig {
				t.Errorf("exit %d: %s", code, out)
			}
			if _, err := os.Lstat(offsiteEnv.config); err == nil {
				t.Error("config written")
			}
			w.noSecret(t, "output", out)
		})
	}
	if ops := w.dav.TakeOps(); len(ops) != 0 {
		t.Errorf("a refused setup connected: %q", ops)
	}
}

// Criterion 1: a valid setup checks the connection (207) and writes the
// file at once with 0600; an existing one stays byte for byte without
// --replace; a failed connection writes nothing (exit 1 with the code).
func TestOffsiteSetup(t *testing.T) {
	w := newOffsiteWorld(t)
	args := []string{"setup", "--url", w.dav.URL(), "--user", w.dav.User, "--password-stdin", "--keep-days", "45"}

	w.dav.Fail["PROPFIND"] = http.StatusUnauthorized
	code, out := w.run(t, 0, w.dav.Password+"\n", nil, args...)
	if code != exitRuntime || !strings.Contains(out, "auth") {
		t.Fatalf("failed connection: exit %d: %s", code, out)
	}
	w.noSecret(t, "output", out)
	if _, err := os.Lstat(offsiteEnv.config); err == nil {
		t.Fatal("config written after a failed connection")
	}

	code, out = w.run(t, 0, w.dav.Password+"\r\n", nil, args...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	w.noSecret(t, "output", out)
	if ops := w.dav.TakeOps(); len(ops) != 2 || ops[1] != "PROPFIND " {
		t.Errorf("connection test: %q", ops)
	}
	cfg, err := offsite.ReadConfig(offsiteEnv.config)
	if err != nil || string(cfg.Password) != w.dav.Password || cfg.KeepDays != 45 || cfg.URL != w.dav.URL() || cfg.Type != offsite.TypeWebDAV {
		t.Fatalf("config %v %v", cfg.URL, err)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(offsiteEnv.config); info.Mode().Perm() != 0o600 {
			t.Errorf("mode %v", info.Mode())
		}
	}
	before, _ := os.ReadFile(offsiteEnv.config)

	code, out = w.run(t, 0, "other-password\n", nil, args...)
	if code != exitConfig || !strings.Contains(out, "--replace") {
		t.Errorf("without --replace: exit %d: %s", code, out)
	}
	if after, _ := os.ReadFile(offsiteEnv.config); !bytes.Equal(before, after) {
		t.Error("the config changed without --replace")
	}
	if ops := w.dav.TakeOps(); len(ops) != 0 {
		t.Errorf("connected without --replace: %q", ops)
	}

	code, out = w.run(t, 0, w.dav.Password+"\n", nil, append(args, "--replace", "--keep-days", "7")...)
	if code != 0 {
		t.Fatalf("--replace: exit %d: %s", code, out)
	}
	if cfg, _ := offsite.ReadConfig(offsiteEnv.config); cfg.KeepDays != 7 {
		t.Errorf("not replaced: %d", cfg.KeepDays)
	}
	if entries, _ := os.ReadDir(w.etc); len(entries) != 2 {
		t.Errorf("files left in the folder: %v", entries)
	}
	// The overview for the web UI: host and retention only.
	tg, ok, err := offsite.ReadTarget(offsiteEnv.target)
	data, _ := os.ReadFile(offsiteEnv.target)
	if err != nil || !ok || tg.KeepDays != 7 || !strings.HasPrefix(w.dav.URL(), "https://"+tg.Host+"/") || strings.Contains(string(data), w.dav.User) {
		t.Errorf("target %s %v", data, err)
	}
	w.noSecret(t, "target", string(data))
}

func (w offsiteWorld) writeCredential(t *testing.T, cfg offsite.Config) []string {
	t.Helper()
	data, _ := json.Marshal(cfg)
	if err := os.WriteFile(filepath.Join(w.cred, offsite.CredentialName), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return []string{"CREDENTIALS_DIRECTORY=" + w.cred}
}

func (w offsiteWorld) backup(t *testing.T, dir, kind string, at time.Time) string {
	t.Helper()
	name := backup.FileName(kind, at)
	for _, n := range []string{name, name + backup.SumSuffix} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return name
}

func (w offsiteWorld) status(t *testing.T) offsite.Status {
	t.Helper()
	st, ok, err := offsite.ReadStatus(filepath.Join(w.state, offsite.StatusFile))
	if err != nil || !ok {
		t.Fatalf("status: %v %v", ok, err)
	}
	return st
}

// With the production options, setup and push refuse a target on
// loopback before connecting (address_refused); the unit no longer denies
// loopback, so this check is what keeps the service off local ports.
func TestOffsiteRefusesLocalTarget(t *testing.T) {
	prod := offsiteClientOptions
	w := newOffsiteWorld(t)
	offsiteClientOptions = prod
	offsiteClientOptions.RootCAs = w.dav.RootCAs()

	code, out := w.run(t, 0, w.dav.Password+"\n", nil, "setup", "--url", w.dav.URL(), "--user", w.dav.User, "--password-stdin")
	if code != exitRuntime || !strings.Contains(out, offsite.CodeAddressRefused) {
		t.Errorf("setup: exit %d: %s", code, out)
	}
	if _, err := os.Lstat(offsiteEnv.config); err == nil {
		t.Error("config written")
	}

	cfg := offsite.Config{Type: offsite.TypeWebDAV, URL: w.dav.URL(), User: w.dav.User, Password: offsite.Secret(w.dav.Password), KeepDays: 30}
	environ := w.writeCredential(t, cfg)
	w.backup(t, w.core, "core", time.Now().UTC().Add(-time.Hour))
	code, out = w.run(t, 1000, "", environ, "push")
	if code != exitRuntime || w.status(t).Code != offsite.CodeAddressRefused {
		t.Errorf("push: exit %d: %s", code, out)
	}
	if ops := w.dav.TakeOps(); len(ops) != 0 {
		t.Errorf("connected to a local target: %q", ops)
	}
}

// The hint for address_refused speaks of this server and internal
// addresses, not of network jargon, and names the alternative.
func TestOffsiteHintAddressRefused(t *testing.T) {
	hint := offsiteHint(offsite.CodeAddressRefused)
	for _, word := range []string{"link-local", "multicast"} {
		if strings.Contains(hint, word) {
			t.Errorf("hint %q contains %q", hint, word)
		}
	}
	for _, word := range []string{"this server", "internal address", "storage"} {
		if !strings.Contains(hint, word) {
			t.Errorf("hint %q lacks %q", hint, word)
		}
	}
}

// Criteria 2, 7 and 8 through the command: push copies, writes the
// status, keeps last_ok after a failure and never prints the password.
func TestOffsitePush(t *testing.T) {
	w := newOffsiteWorld(t)
	cfg := offsite.Config{Type: offsite.TypeWebDAV, URL: w.dav.URL(), User: w.dav.User, Password: offsite.Secret(w.dav.Password), KeepDays: 30}
	environ := w.writeCredential(t, cfg)
	now := time.Now().UTC()
	w.backup(t, w.core, "core", now.Add(-time.Hour))
	w.backup(t, w.mods, "module-imkerei", now.Add(-time.Hour))

	code, out := w.run(t, 1000, "", environ, "push")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	w.noSecret(t, "log", out)
	if strings.Contains(out, w.dav.URL()) || strings.Contains(out, w.core) {
		t.Errorf("the log names the target or a path: %s", out)
	}
	st := w.status(t)
	if st.Result != offsite.ResultOK || st.Uploaded != 2 || st.LastOK == nil || len(w.dav.Names()) != 4 {
		t.Fatalf("status %+v, target %v", st, w.dav.Names())
	}
	lastOK := *st.LastOK

	w.backup(t, w.core, "core", now)
	w.dav.Fail[http.MethodPut] = http.StatusInsufficientStorage
	code, out = w.run(t, 1000, "", environ, "push")
	if code != exitRuntime || !strings.Contains(out, "quota") {
		t.Fatalf("exit %d: %s", code, out)
	}
	w.noSecret(t, "log", out)
	st = w.status(t)
	if st.Result != offsite.ResultFailed || st.Code != offsite.CodeQuota || st.LastOK == nil || !st.LastOK.Equal(lastOK) {
		t.Errorf("status after a failure %+v", st)
	}
	data, _ := os.ReadFile(filepath.Join(w.state, offsite.StatusFile))
	for _, secret := range []string{w.dav.Password, w.dav.User, w.dav.URL(), w.dav.Srv.URL, w.core, w.mods} {
		if strings.Contains(string(data), secret) {
			t.Errorf("the status file contains %q: %s", secret, data)
		}
	}

	// A wrong password: auth, again without the password anywhere.
	bad := cfg
	bad.Password = offsite.Secret(w.dav.Password + "-wrong")
	environ = w.writeCredential(t, bad)
	code, out = w.run(t, 1000, "", environ, "push")
	if code != exitRuntime || w.status(t).Code != offsite.CodeAuth {
		t.Errorf("wrong password: exit %d: %s", code, out)
	}
	if strings.Contains(out, string(bad.Password)) {
		t.Errorf("the log shows the password: %s", out)
	}

	// status prints the last run.
	code, out = w.run(t, 1000, "", nil, "status")
	if code != 0 || !strings.Contains(out, "failed (auth") || !strings.Contains(out, "last success: ") || strings.Contains(out, "never") {
		t.Errorf("status: exit %d: %s", code, out)
	}
}

func TestOffsitePushConfig(t *testing.T) {
	w := newOffsiteWorld(t)
	if code, out := w.run(t, 1000, "", nil, "push"); code != exitConfig || !strings.Contains(out, "CREDENTIALS_DIRECTORY") {
		t.Errorf("without credentials: exit %d: %s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(w.state, offsite.StatusFile)); err == nil {
		t.Error("status written without credentials")
	}
	// An invalid config (here: http) is config_invalid; the content is never printed.
	environ := w.writeCredential(t, offsite.Config{Type: offsite.TypeWebDAV, URL: "http://x/", User: "u", Password: offsite.Secret(w.dav.Password), KeepDays: 30})
	code, out := w.run(t, 1000, "", environ, "push")
	if code != exitConfig || w.status(t).Code != offsite.CodeConfigInvalid {
		t.Errorf("invalid config: exit %d: %s", code, out)
	}
	w.noSecret(t, "log", out)
}

func TestOffsiteStatusCommand(t *testing.T) {
	w := newOffsiteWorld(t)
	code, out := w.run(t, 1000, "", nil, "status")
	if code != 0 || !strings.Contains(out, "configured:   no") || !strings.Contains(out, "none yet") {
		t.Errorf("exit %d: %s", code, out)
	}
	if err := os.WriteFile(offsiteEnv.config, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := offsite.WriteStatus(w.state, offsite.NewStatus(time.Now(), nil, 3, nil)); err != nil {
		t.Fatal(err)
	}
	code, out = w.run(t, 1000, "", nil, "status")
	if code != 0 || !strings.Contains(out, "configured:   yes") || !strings.Contains(out, ", ok\n") || !strings.Contains(out, "uploaded:     3") {
		t.Errorf("exit %d: %s", code, out)
	}
	if code, _ := w.run(t, 1000, "", nil); code != exitConfig {
		t.Errorf("without subcommand: %d", code)
	}
	if code, out := w.run(t, 1000, "", nil, "--help"); code != 0 || !strings.Contains(out, "--password-stdin") {
		t.Errorf("help: %d %s", code, out)
	}
}

// install-request runs as root only and carries out a request of the web
// UI; the result file has its id, never the password.
func TestOffsiteInstallRequest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("owners of files")
	}
	w := newOffsiteWorld(t)
	reqDir := filepath.Join(t.TempDir(), offsite.RequestDirName)
	id, err := offsite.NewRequestID()
	if err != nil {
		t.Fatal(err)
	}
	req := offsite.Request{V: 1, ID: id, Action: offsite.ActionSet, URL: w.dav.URL(), User: w.dav.User, Password: offsite.Secret(w.dav.Password), KeepDays: 30}
	if err := offsite.WriteRequest(reqDir, req); err != nil {
		t.Fatal(err)
	}
	reqFile := filepath.Join(reqDir, offsite.RequestFile)
	me := strconv.Itoa(os.Getuid())
	if code, out := w.run(t, 1000, "", nil, "install-request", "--request", reqFile, "--owner", me); code != exitConfig || !strings.Contains(out, "root") {
		t.Fatalf("not root: exit %d: %s", code, out)
	}
	if !offsite.Configured(reqFile) {
		t.Fatal("the request went without root")
	}
	resultDir := t.TempDir()
	code, out := w.run(t, 0, "", []string{"RUNTIME_DIRECTORY=" + resultDir}, "install-request", "--request", reqFile, "--owner", me)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	w.noSecret(t, "output", out)
	if cfg, err := offsite.ReadConfig(offsiteEnv.config); err != nil || string(cfg.Password) != w.dav.Password {
		t.Fatalf("config: %v", err)
	}
	res, ok, err := offsite.ReadSetupResult(filepath.Join(resultDir, offsite.ResultFile))
	if err != nil || !ok || res.ID != id || res.Code != offsite.SetupOK {
		t.Fatalf("result %+v %v", res, err)
	}
	data, _ := os.ReadFile(filepath.Join(resultDir, offsite.ResultFile))
	w.noSecret(t, "result", string(data))

	// Again without replace: exists, exit 2.
	req.ID = strings.Repeat("b", 32)
	if err := offsite.WriteRequest(reqDir, req); err != nil {
		t.Fatal(err)
	}
	code, out = w.run(t, 0, "", []string{"RUNTIME_DIRECTORY=" + resultDir}, "install-request", "--request", reqFile, "--owner", me)
	if code != exitConfig || !strings.Contains(out, "exists") {
		t.Fatalf("exists: exit %d: %s", code, out)
	}
	w.noSecret(t, "output", out)
	if offsite.Configured(reqFile) {
		t.Error("the request is still there")
	}
}
