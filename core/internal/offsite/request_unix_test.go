//go:build unix

package offsite

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testID       = "0123456789abcdef0123456789abcdef"
	testPassword = "Uniq-Pa55-k3ii-never-elsewhere"
)

func setRequest(over func(*Request)) Request {
	r := Request{V: 1, ID: testID, Action: ActionSet, URL: "https://cloud.example.org/remote.php/dav/files/x/b/", User: "verein", Password: testPassword, KeepDays: 30}
	if over != nil {
		over(&r)
	}
	return r
}

func TestParseRequest(t *testing.T) {
	cases := []struct {
		name string
		data string
		ok   bool
	}{
		{"set", `{"v":1,"id":"` + testID + `","action":"set","url":"https://h.example/d/","user":"u","password":"p","keep_days":30,"replace":true}`, true},
		{"off", `{"v":1,"id":"` + testID + `","action":"off"}`, true},
		{"off with target", `{"v":1,"id":"` + testID + `","action":"off","url":"https://h.example/d/"}`, false},
		{"version", `{"v":2,"id":"` + testID + `","action":"off"}`, false},
		{"short id", `{"v":1,"id":"abc","action":"off"}`, false},
		{"upper id", `{"v":1,"id":"` + strings.ToUpper(testID) + `","action":"off"}`, false},
		{"action", `{"v":1,"id":"` + testID + `","action":"rm"}`, false},
		{"unknown field", `{"v":1,"id":"` + testID + `","action":"off","x":1}`, false},
		{"two objects", `{"v":1,"id":"` + testID + `","action":"off"}{}`, false},
		{"http", `{"v":1,"id":"` + testID + `","action":"set","url":"http://h.example/d/","user":"u","password":"p","keep_days":30}`, false},
		{"no password", `{"v":1,"id":"` + testID + `","action":"set","url":"https://h.example/d/","user":"u","keep_days":30}`, false},
		{"too large", `{"v":1,"id":"` + testID + `","action":"off"}` + strings.Repeat(" ", MaxRequest), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseRequest([]byte(tc.data))
			if (err == nil) != tc.ok {
				t.Fatalf("err %v", err)
			}
			if err != nil && (!errors.Is(err, ErrConfig) || strings.Contains(err.Error(), "h.example")) {
				t.Errorf("error %v", err)
			}
		})
	}
}

func TestWriteRequest(t *testing.T) {
	dir := filepath.Join(t.TempDir(), RequestDirName)
	r := setRequest(nil)
	if err := WriteRequest(dir, r); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, RequestFile)
	info, err := os.Stat(p)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
	if di, _ := os.Stat(dir); di.Mode().Perm() != 0o700 {
		t.Errorf("dir mode %v", di.Mode())
	}
	data, _ := os.ReadFile(p)
	if got, err := ParseRequest(data); err != nil || got != r {
		t.Fatalf("%+v %v", got, err)
	}
	if err := WriteRequest(dir, setRequest(func(r *Request) { r.ID = strings.Repeat("a", 32) })); !errors.Is(err, ErrRequestPending) {
		t.Fatalf("second: %v", err)
	}
	// A symlink in place of the request is never followed.
	_ = os.Remove(p)
	target := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Symlink(target, p); err != nil {
		t.Fatal(err)
	}
	if err := WriteRequest(dir, r); !errors.Is(err, ErrRequestPending) {
		t.Fatalf("symlink: %v", err)
	}
	if _, err := os.Lstat(target); !errors.Is(err, fs.ErrNotExist) {
		t.Error("wrote through the symlink")
	}
	// Only the request is left: no temporary files.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("entries %v", entries)
	}
	// A directory that is a symlink is refused.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	if err := WriteRequest(link, r); err == nil {
		t.Error("wrote into a symlinked directory")
	}
	if err := WriteRequest(t.TempDir(), setRequest(func(r *Request) { r.URL = "http://x/" })); !errors.Is(err, ErrConfig) {
		t.Errorf("invalid: %v", err)
	}
}

// Temporary files left by a core that stopped while writing go at the
// next start; a symlink of that name, other files and the request stay.
// WriteRequest removes those older than a minute itself.
func TestCleanStaleRequests(t *testing.T) {
	dir := filepath.Join(t.TempDir(), RequestDirName)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	write := func(name string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(testPassword), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	stale := []string{write(".request.json.123"), write(".request.json.abc")}
	keep := []string{write(RequestFile), write("other.json"), write(".request.jsonx"), filepath.Join(dir, ".request.json.link")}
	if err := os.Symlink(outside, keep[3]); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, ".request.json.dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	keep = append(keep, filepath.Join(dir, ".request.json.dir"))
	if err := CleanStaleRequests(dir); err != nil {
		t.Fatal(err)
	}
	for _, p := range stale {
		if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s stays", filepath.Base(p))
		}
	}
	for _, p := range append(keep, outside) {
		if _, err := os.Lstat(p); err != nil {
			t.Errorf("%s removed: %v", filepath.Base(p), err)
		}
	}
	if err := CleanStaleRequests(filepath.Join(t.TempDir(), "missing")); err != nil {
		t.Errorf("missing dir: %v", err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if err := CleanStaleRequests(link); err == nil {
		t.Error("cleaned a symlinked directory")
	}

	// WriteRequest: an old one goes, a fresh one (of a write going on) stays.
	_ = os.Remove(filepath.Join(dir, RequestFile))
	old, fresh := write(".request.json.old"), write(".request.json.new")
	past := time.Now().Add(-2 * time.Minute)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	if err := WriteRequest(dir, setRequest(nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(old); !errors.Is(err, fs.ErrNotExist) {
		t.Error("WriteRequest left an old temporary file")
	}
	if _, err := os.Lstat(fresh); err != nil {
		t.Errorf("WriteRequest removed a fresh temporary file: %v", err)
	}
}

type installEnv struct {
	paths  InstallPaths
	reqDir string
}

func newInstallEnv(t *testing.T) installEnv {
	t.Helper()
	etc, run, res, state := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	reqDir := filepath.Join(run, RequestDirName)
	if err := os.Mkdir(reqDir, 0o700); err != nil {
		t.Fatal(err)
	}
	return installEnv{paths: InstallPaths{
		Request: filepath.Join(reqDir, RequestFile), Config: filepath.Join(etc, "backup-offsite.json"),
		Lock: filepath.Join(etc, "backup-offsite.lock"), Target: filepath.Join(etc, "backup-offsite.target.json"),
		ResultDir: res, StatusDir: state,
	}, reqDir: reqDir}
}

func TestInstallRequest(t *testing.T) {
	me := os.Getuid()
	// The config as WriteConfig writes it, for the comparison.
	want := filepath.Join(t.TempDir(), "want.json")
	if err := WriteConfig(want, setRequest(nil).Config(), false); err != nil {
		t.Fatal(err)
	}
	wantConfig, _ := os.ReadFile(want)
	const oldConfig = "old config\n"

	write := func(r Request) func(*testing.T, installEnv) {
		return func(t *testing.T, e installEnv) {
			if err := WriteRequest(e.reqDir, r); err != nil {
				t.Fatal(err)
			}
		}
	}
	raw := func(s string) func(*testing.T, installEnv) {
		return func(t *testing.T, e installEnv) {
			if err := os.WriteFile(e.paths.Request, []byte(s), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	cases := []struct {
		name    string
		before  func(*testing.T, installEnv)
		request func(*testing.T, installEnv)
		owner   int
		code    string
		id      string
		config  string // "" missing, "new" wantConfig, else content
		target  string // "" none, "new" or "old"
		status  bool   // status file still there
	}{
		{name: "set", request: write(setRequest(nil)), owner: me, code: SetupOK, id: testID, config: "new", target: "new"},
		{name: "set replaces", before: withConfig(oldConfig), request: write(setRequest(func(r *Request) { r.Replace = true })), owner: me, code: SetupOK, id: testID, config: "new", target: "new"},
		{name: "exists", before: withConfig(oldConfig), request: write(setRequest(nil)), owner: me, code: SetupExists, id: testID, config: oldConfig, target: "old", status: true},
		{name: "locked", before: func(t *testing.T, e installEnv) { withConfig(oldConfig)(t, e); touch(t, e.paths.Lock) },
			request: write(setRequest(func(r *Request) { r.Replace = true })), owner: me, code: SetupLocked, id: testID, config: oldConfig, target: "old", status: true},
		{name: "off locked", before: func(t *testing.T, e installEnv) { withConfig(oldConfig)(t, e); touch(t, e.paths.Lock) },
			request: write(Request{V: 1, ID: testID, Action: ActionOff}), owner: me, code: SetupLocked, id: testID, config: oldConfig, target: "old", status: true},
		{name: "off", before: withConfig(oldConfig), request: write(Request{V: 1, ID: testID, Action: ActionOff}), owner: me, code: SetupOK, id: testID},
		{name: "off without config", request: write(Request{V: 1, ID: testID, Action: ActionOff}), owner: me, code: SetupOK, id: testID},
		{name: "symlink", request: func(t *testing.T, e installEnv) {
			p := filepath.Join(t.TempDir(), "r.json")
			write(setRequest(nil))(t, installEnv{reqDir: filepath.Dir(p)})
			if err := os.Symlink(filepath.Join(filepath.Dir(p), RequestFile), e.paths.Request); err != nil {
				t.Fatal(err)
			}
		}, owner: me, code: SetupInvalid, status: true},
		{name: "too large", request: raw(`{"v":1,"id":"` + testID + `","action":"off"}` + strings.Repeat(" ", MaxRequest)), owner: me, code: SetupInvalid, status: true},
		{name: "unknown field", request: raw(`{"v":1,"id":"` + testID + `","action":"off","x":1}`), owner: me, code: SetupInvalid, id: testID, status: true},
		{name: "invalid url", request: raw(`{"v":1,"id":"` + testID + `","action":"set","url":"https://u:p@h.example/","user":"u","password":"` + testPassword + `","keep_days":30}`),
			owner: me, code: SetupInvalid, id: testID, status: true},
		{name: "missing", request: func(*testing.T, installEnv) {}, owner: me, code: SetupInvalid, status: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newInstallEnv(t)
			if err := os.WriteFile(filepath.Join(e.paths.StatusDir, StatusFile), []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}
			if tc.before != nil {
				tc.before(t, e)
			}
			tc.request(t, e)
			res, err := InstallRequest(e.paths, tc.owner, now)
			if (err == nil) != (tc.code == SetupOK) || res.Code != tc.code || res.ID != tc.id {
				t.Fatalf("result %+v, err %v", res, err)
			}
			if err != nil && strings.Contains(err.Error(), testPassword) {
				t.Errorf("error has the password: %v", err)
			}
			if _, err := os.Lstat(e.paths.Request); !errors.Is(err, fs.ErrNotExist) {
				t.Error("the request is still there")
			}
			got, err := os.ReadFile(e.paths.Config)
			switch tc.config {
			case "":
				if !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("config: %v", err)
				}
			case "new":
				info, _ := os.Stat(e.paths.Config)
				if !bytes.Equal(got, wantConfig) || info.Mode().Perm() != 0o600 {
					t.Errorf("config %q mode %v", got, info.Mode())
				}
			default:
				if string(got) != tc.config {
					t.Errorf("config %q", got)
				}
			}
			tg, ok, err := ReadTarget(e.paths.Target)
			wantHost := map[string]string{"new": "cloud.example.org", "old": "old.example"}[tc.target]
			if err != nil || ok != (tc.target != "") || tg.Host != wantHost {
				t.Errorf("target %+v %v %v", tg, ok, err)
			}
			if tc.target == "new" {
				data, _ := os.ReadFile(e.paths.Target)
				info, _ := os.Stat(e.paths.Target)
				if strings.Contains(string(data), "verein") || strings.Contains(string(data), "remote.php") || info.Mode().Perm() != 0o644 {
					t.Errorf("target %s mode %v", data, info.Mode())
				}
			}
			if _, err := os.Stat(filepath.Join(e.paths.StatusDir, StatusFile)); (err == nil) != tc.status {
				t.Errorf("status file: %v", err)
			}
			r, ok, err := ReadSetupResult(filepath.Join(e.paths.ResultDir, ResultFile))
			if err != nil || !ok || r != res {
				t.Fatalf("result file %+v %v %v", r, ok, err)
			}
			data, _ := os.ReadFile(filepath.Join(e.paths.ResultDir, ResultFile))
			if strings.Contains(string(data), testPassword) {
				t.Error("result has the password")
			}
		})
	}
}

func withConfig(content string) func(*testing.T, installEnv) {
	return func(t *testing.T, e installEnv) {
		if err := os.WriteFile(e.paths.Config, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(e.paths.Target, []byte(`{"host":"old.example","keep_days":7,"at":"2026-01-01T00:00:00Z"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func touch(t *testing.T, p string) {
	t.Helper()
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInstallRequestForeignDir(t *testing.T) {
	e := newInstallEnv(t)
	if err := WriteRequest(e.reqDir, setRequest(nil)); err != nil {
		t.Fatal(err)
	}
	// A directory of another user: nothing in it is touched.
	if _, err := InstallRequest(e.paths, os.Getuid()+1, now); err == nil {
		t.Fatal("no error")
	}
	if _, err := os.Lstat(e.paths.Request); err != nil {
		t.Errorf("request removed: %v", err)
	}
	if Configured(e.paths.Config) {
		t.Error("config written")
	}
	// A request of another user in the right directory is refused and
	// removed; making one needs root.
	if os.Getuid() != 0 {
		return
	}
	if err := os.Chown(e.paths.Request, 1, 1); err != nil {
		t.Fatal(err)
	}
	res, err := InstallRequest(e.paths, 0, now)
	if err == nil || res.Code != SetupInvalid || Configured(e.paths.Config) {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := os.Lstat(e.paths.Request); !errors.Is(err, fs.ErrNotExist) {
		t.Error("request still there")
	}
}

func TestTargetAndResult(t *testing.T) {
	dir := t.TempDir()
	if _, ok, err := ReadTarget(filepath.Join(dir, "none")); ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	tg, err := TargetOf(Config{URL: "https://nas.example:5006/b", KeepDays: 60}, now)
	if err != nil || tg.Host != "nas.example:5006" {
		t.Fatalf("%+v %v", tg, err)
	}
	for _, bad := range []Target{{Host: "", KeepDays: 1, At: now}, {Host: "a b", KeepDays: 1, At: now}, {Host: "u@h", KeepDays: 1, At: now}, {Host: "h", KeepDays: 0, At: now}, {Host: "h/x", KeepDays: 1, At: now}} {
		if err := WriteTarget(filepath.Join(dir, "t.json"), bad); err == nil {
			t.Errorf("wrote %+v", bad)
		}
	}
	for _, bad := range []SetupResult{{At: now, Result: ResultOK, Code: SetupFailed}, {At: now, Result: ResultFailed, Code: "nope"}, {ID: "x", At: now, Result: ResultOK, Code: SetupOK}, {Result: ResultOK, Code: SetupOK}} {
		if err := WriteSetupResult(dir, bad); err == nil {
			t.Errorf("wrote %+v", bad)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ResultFile), []byte(`{"id":"`+testID+`","at":"2026-01-01T00:00:00Z","result":"ok","code":"failed"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadSetupResult(filepath.Join(dir, ResultFile)); err == nil {
		t.Error("read an invalid result")
	}
	if !Locked(dir) || Locked(filepath.Join(dir, "none")) {
		t.Error("Locked")
	}
}

func TestCheckPublicAddress(t *testing.T) {
	for addr, refused := range map[string]bool{
		"127.0.0.1:443": true, "127.1.2.3:443": true, "[::1]:443": true, "169.254.169.254:80": true, "[fe80::1]:443": true,
		"0.0.0.0:443": true, "0.1.2.3:443": true, "[::]:443": true, "224.0.0.1:443": true, "[ff02::1]:443": true, "255.255.255.255:443": true,
		"[::ffff:127.0.0.1]:443": true, "[::ffff:169.254.169.254]:80": true, "[::ffff:0.0.0.0]:443": true, "[::ffff:224.0.0.1]:443": true,
		"[::ffff:192.168.1.10]:443": false,
		"192.168.1.10:5006":         false, "10.0.0.2:443": false, "172.16.0.1:443": false, "[fd00::1]:443": false, "93.184.216.34:443": false, "[2001:db8::1]:443": false,
	} {
		err := CheckPublicAddress(netip.MustParseAddrPort(addr))
		if (err != nil) != refused || (err != nil && !errors.Is(err, ErrAddressRefused)) {
			t.Errorf("%s: %v", addr, err)
		}
	}
}

// The check runs before connect: a listener on loopback never sees a
// connection, for an address or a name that resolves to it.
func TestClientRefusesAddress(t *testing.T) {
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
	for _, host := range []string{"127.0.0.1", "localhost"} {
		cfg := Config{Type: TypeWebDAV, URL: "https://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/d/", User: "u", Password: testPassword, KeepDays: 30}
		c, err := NewClient(cfg, ClientOptions{CheckAddress: CheckPublicAddress})
		if err != nil {
			t.Fatal(err)
		}
		err = c.CheckFolder(context.Background())
		c.Close()
		if CodeOf(err) != CodeAddressRefused {
			t.Errorf("%s: %v", host, err)
		}
	}
	if n := accepted.Load(); n != 0 {
		t.Errorf("%d connections", n)
	}
}
