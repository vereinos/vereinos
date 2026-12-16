package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/sshsig/sshsigtest"
	"github.com/vereinos/vereinos/core/internal/updateproto"
)

const (
	oldVersion = "2026.11.0"
	newVersion = "2026.12.0"
	testArch   = "amd64"
	testID     = "0123456789abcdef"
	testGID    = 4242
	// memberName is in core.db of the tests and in what the fake core
	// prints: it must never reach the log.
	memberName = "Erika Mustermann"
)

// coreBehaviour is how the fake vos-core behaves after systemctl start.
type coreBehaviour int

const (
	coreHealthy      coreBehaviour = iota
	coreFails                      // the unit ends up failed
	coreSilent                     // active, but no started.json
	coreWrongVersion               // started.json names another version
	coreRestarts                   // started, then restarts
)

// fakeHost plays dpkg, apt-get, systemctl and runuser with vos-core.
type fakeHost struct {
	t         *testing.T
	s         *system
	installed string
	status    string
	arch      string
	// newCore is how the new version behaves, oldCore the old one.
	newCore, oldCore coreBehaviour
	// aptFails makes apt-get install of the new package fail; preinst
	// says it was the backup, before anything changed.
	aptFails, preinst bool
	// rollbackAptFails, restoreFails and snapshotFails break those steps.
	rollbackAptFails, restoreFails, snapshotFails bool
	// fields replaces what dpkg-deb -f says of a package.
	fields map[string]string
	// free is the free space of data_dir, freeState that of the state
	// directory on a file system of its own (0: the same as data_dir).
	free, freeState uint64
	// failWrite makes writing that file of the state directory fail.
	failWrite string
	// afterSpace runs once the free space was checked.
	afterSpace func()

	// failed is a unit in state failed, resetFailed whether reset-failed
	// ran since.
	failed, resetFailed bool

	now      time.Time
	calls    []command
	running  bool
	activeAt time.Time
	restarts int
	chowns   map[string]int
}

func newFakeHost(t *testing.T) *fakeHost {
	t.Helper()
	h := &fakeHost{t: t, installed: oldVersion, status: "install ok installed", arch: testArch, free: 1 << 40,
		now: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), running: true, chowns: map[string]int{}}
	data, state := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(data, updateproto.RequestDir), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(data, "core.db"), []byte("SQLite format 3\x00 members: "+memberName))
	h.s = &system{
		dataDir: data, stateDir: filepath.Join(state, "vos-core-upgrade"), lockPath: filepath.Join(state, "lock"),
		signers:   filepath.Join(state, "allowed_signers"),
		exec:      h.exec,
		now:       func() time.Time { return h.now },
		sleep:     func(d time.Duration) { h.now = h.now.Add(d) },
		freeSpace: h.freeSpace,
		lock:      func(string) (func(), error) { return func() {}, nil },
		group:     func() (int, error) { return testGID, nil },
		chown: func(path string, uid, gid int) error {
			if uid != 0 {
				t.Errorf("chown %s to uid %d", path, uid)
			}
			if h.failWrite != "" && strings.HasPrefix(filepath.Base(path), "."+h.failWrite+".") {
				return errors.New("disk full")
			}
			h.chowns[path] = gid
			return nil
		},
		bootID: func() string { return "boot-1" },
		stderr: &bytes.Buffer{},
		health: 120 * time.Second, stable: 30 * time.Second, poll: time.Second,
	}
	return h
}

// freeSpace is checked before anything is copied.
func (h *fakeHost) freeSpace(dir string) (uint64, uint64, error) {
	for _, v := range []string{oldVersion, newVersion} {
		if exists(filepath.Join(h.s.stateDir, updateproto.WorkDir, testID, v, updateproto.DebName(v, testArch))) {
			h.t.Errorf("free space checked after copying %s", v)
		}
	}
	if h.afterSpace != nil {
		defer h.afterSpace()
	}
	if h.freeState != 0 && dir == h.s.stateDir {
		return h.freeState, 2, nil
	}
	return h.free, 1, nil
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (h *fakeHost) core(version string) coreBehaviour {
	if version == newVersion {
		return h.newCore
	}
	return h.oldCore
}

func (h *fakeHost) exec(_ context.Context, c command) outcome {
	h.calls = append(h.calls, c)
	if !slices.Equal(c.env[:len(baseEnv)], baseEnv) {
		h.t.Errorf("%s runs with environment %q", c.prog, c.env)
	}
	args := strings.Join(c.args, " ")
	switch {
	case c.prog == progDpkgQuery:
		return outcome{stdout: []byte(h.status + "\t" + h.installed)}
	case c.prog == progDpkg && args == "--print-architecture":
		return outcome{stdout: []byte(h.arch + "\n")}
	case c.prog == progDpkgDeb:
		deb := filepath.Base(c.args[1])
		parts := strings.Split(strings.TrimSuffix(deb, ".deb"), "_")
		f := map[string]string{"Package": parts[0], "Version": parts[1], "Architecture": parts[2]}
		for k, v := range h.fields {
			if strings.HasPrefix(k, parts[1]+":") {
				f[strings.TrimPrefix(k, parts[1]+":")] = v
			}
		}
		return outcome{stdout: fmt.Appendf(nil, "Package: %s\nVersion: %s\nArchitecture: %s\n", f["Package"], f["Version"], f["Architecture"])}
	case c.prog == progSystemctl && args == "stop vos-core":
		h.running = false
		return outcome{}
	case c.prog == progSystemctl && args == "reset-failed vos-core":
		h.resetFailed = true
		return outcome{}
	case c.prog == progSystemctl && args == "start vos-core":
		// Like systemd: a unit that failed starts again only after
		// reset-failed (start limit).
		if h.failed && !h.resetFailed {
			return outcome{code: 1}
		}
		h.failed, h.resetFailed = false, false
		h.running, h.activeAt = true, h.now
		switch h.core(h.installed) {
		case coreHealthy, coreRestarts:
			h.started(h.installed)
		case coreWrongVersion:
			h.started("2026.1.0")
		}
		return outcome{}
	case c.prog == progSystemctl && args == "show -p ActiveState -p NRestarts vos-core":
		state := "inactive"
		if h.running {
			state = "active"
			if h.core(h.installed) == coreFails {
				state, h.failed = "failed", true
			}
			if h.core(h.installed) == coreRestarts && h.now.Sub(h.activeAt) > 5*time.Second {
				h.restarts++
			}
		}
		return outcome{stdout: fmt.Appendf(nil, "ActiveState=%s\nNRestarts=%d\n", state, h.restarts)}
	case c.prog == progAptGet:
		deb := c.args[len(c.args)-1]
		downgrade := slices.Contains(c.args, "--allow-downgrades")
		if downgrade != slices.Contains(c.env, withoutBackup) {
			h.t.Errorf("apt-get %s with environment %q", args, c.env)
		}
		switch {
		case !downgrade && h.aptFails && h.preinst:
			return outcome{code: 100, stdout: []byte("Preparing to unpack " + deb + " ...\n"),
				stderr: []byte("vereinos: the backup before the update failed (vos-core-backup.service), so the update stops.\n" +
					"dpkg: error processing archive " + deb + " (--unpack):\n new vereinos package pre-installation script subprocess returned error exit status 1\n")}
		case !downgrade && h.aptFails:
			h.installed, h.status = newVersion, "install ok half-configured"
			return outcome{code: 100, stderr: []byte("dpkg: error processing package vereinos (--configure)\n")}
		case downgrade && h.rollbackAptFails:
			return outcome{code: 100, stderr: []byte("E: something broke\n")}
		}
		h.installed, h.status = strings.Split(filepath.Base(deb), "_")[1], "install ok installed"
		return outcome{stdout: []byte("Setting up vereinos (" + h.installed + ") ...\n")}
	case c.prog == progRunuser && slices.Contains(c.args, "snapshot"):
		if h.running {
			h.t.Error("snapshot while vos-core runs")
		}
		if h.snapshotFails {
			return outcome{code: 1, stderr: []byte("vos-core update snapshot: disk full near " + memberName + "\n")}
		}
		data, err := os.ReadFile(filepath.Join(h.s.dataDir, "core.db"))
		if err != nil {
			h.t.Fatal(err)
		}
		writeFile(h.t, filepath.Join(h.s.dataDir, updateproto.SnapshotDir, "core.db"), data)
		sum := sha256.Sum256(data)
		return outcome{stdout: []byte(hex.EncodeToString(sum[:]) + "\n"), stderr: []byte("snapshot of " + memberName + "\n")}
	case c.prog == progRunuser && slices.Contains(c.args, "restore-snapshot"):
		if h.running {
			h.t.Error("restore while vos-core runs")
		}
		if h.restoreFails {
			return outcome{code: 1, stderr: []byte("restore failed for " + memberName + "\n")}
		}
		_ = os.RemoveAll(filepath.Join(h.s.dataDir, updateproto.SnapshotDir))
		return outcome{stdout: []byte("2\n")}
	}
	h.t.Errorf("unexpected program %s %s", c.prog, args)
	return outcome{code: 127}
}

func (h *fakeHost) started(version string) {
	b, _ := json.Marshal(updateproto.Started{Version: version, StartedAt: h.now.Format(time.RFC3339)})
	writeFile(h.t, filepath.Join(h.s.dataDir, updateproto.RequestDir, updateproto.StartedFile), b)
}

// putRelease writes SHA256SUMS, its signature and the package of version
// below core-update/<version>/.
func (h *fakeHost) putRelease(priv ed25519.PrivateKey, version, namespace string) {
	h.t.Helper()
	dir := filepath.Join(h.s.dataDir, updateproto.RequestDir, version)
	deb := []byte("debian package " + version)
	name := updateproto.DebName(version, testArch)
	sum := sha256.Sum256(deb)
	sums := []byte(hex.EncodeToString(sum[:]) + "  " + name + "\n" + strings.Repeat("0", 64) + "  install.sh\n")
	writeFile(h.t, filepath.Join(dir, name), deb)
	writeFile(h.t, filepath.Join(dir, updateproto.SumsFile), sums)
	writeFile(h.t, filepath.Join(dir, updateproto.SigFile), sshsigtest.Sign(h.t, priv, namespace, "sha512", sums))
}

func (h *fakeHost) request(r updateproto.Request) {
	h.t.Helper()
	b, _ := json.Marshal(r)
	writeFile(h.t, filepath.Join(h.s.dataDir, updateproto.RequestDir, updateproto.RequestFile), b)
}

func goodRequest() updateproto.Request {
	return updateproto.Request{ID: testID, From: oldVersion, To: newVersion, Arch: testArch}
}

// setup writes allowed_signers with key and both releases signed by it.
func (h *fakeHost) setup() ed25519.PrivateKey {
	h.t.Helper()
	priv, line := sshsigtest.NewKeyFor(h.t, updateproto.Principal, "vereinos-release,vereinos-catalog")
	writeFile(h.t, h.s.signers, []byte(line))
	h.putRelease(priv, oldVersion, updateproto.Namespace)
	h.putRelease(priv, newVersion, updateproto.Namespace)
	h.request(goodRequest())
	return priv
}

func (h *fakeHost) result() updateproto.Result {
	h.t.Helper()
	data, err := os.ReadFile(filepath.Join(h.s.stateDir, updateproto.ResultFile))
	if err != nil {
		h.t.Fatalf("result.json: %v", err)
	}
	var r updateproto.Result
	if err := json.Unmarshal(data, &r); err != nil {
		h.t.Fatal(err)
	}
	return r
}

func (h *fakeHost) logText() string {
	h.t.Helper()
	data, err := os.ReadFile(filepath.Join(h.s.stateDir, updateproto.LogDir, testID+".log"))
	if err != nil {
		h.t.Fatalf("log: %v", err)
	}
	return string(data)
}

func (h *fakeHost) run() {
	h.t.Helper()
	if code := h.s.run(context.Background()); code != 0 {
		h.t.Fatalf("run: exit %d\n%s", code, h.s.stderr)
	}
}

// changing are the calls that change something: systemctl other than
// show, apt-get and runuser.
func (h *fakeHost) changing() []string {
	var out []string
	for _, c := range h.calls {
		if c.prog == progAptGet || c.prog == progRunuser || (c.prog == progSystemctl && c.args[0] != "show" && c.args[0] != "reset-failed") {
			out = append(out, c.prog+" "+strings.Join(c.args, " "))
		}
	}
	return out
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// Every refusal of steps 1 and 2 has its code, and nothing changes: no
// program but the read-only dpkg queries runs, the core keeps running,
// request.json is gone and there is no inflight.
func TestRefusals(t *testing.T) {
	foreign, _ := sshsigtest.NewKeyFor(t, updateproto.Principal, "vereinos-release")
	cases := []struct {
		name  string
		setup func(h *fakeHost, priv ed25519.PrivateKey)
		code  string
	}{
		{"to equals from", func(h *fakeHost, _ ed25519.PrivateKey) {
			r := goodRequest()
			r.To = r.From
			h.request(r)
		}, updateproto.CodeNotNewer},
		{"to older than from", func(h *fakeHost, _ ed25519.PrivateKey) {
			r := goodRequest()
			r.To = "2026.10.3"
			h.request(r)
		}, updateproto.CodeNotNewer},
		{"version with a leading zero", func(h *fakeHost, _ ed25519.PrivateKey) {
			r := goodRequest()
			r.To = "2026.12.01"
			h.request(r)
		}, updateproto.CodeBadRequest},
		{"version with a path", func(h *fakeHost, _ ed25519.PrivateKey) {
			r := goodRequest()
			r.To = "../../etc"
			h.request(r)
		}, updateproto.CodeBadRequest},
		{"unknown field", func(h *fakeHost, _ ed25519.PrivateKey) {
			writeFile(t, filepath.Join(h.s.dataDir, updateproto.RequestDir, updateproto.RequestFile),
				[]byte(`{"id":"`+testID+`","from":"`+oldVersion+`","to":"`+newVersion+`","arch":"amd64","deb":"/tmp/x.deb"}`))
		}, updateproto.CodeBadRequest},
		{"request too large", func(h *fakeHost, _ ed25519.PrivateKey) {
			writeFile(t, filepath.Join(h.s.dataDir, updateproto.RequestDir, updateproto.RequestFile), bytes.Repeat([]byte(" "), updateproto.MaxRequest+1))
		}, updateproto.CodeBadRequest},
		{"request is a symbolic link", func(h *fakeHost, _ ed25519.PrivateKey) {
			p := filepath.Join(h.s.dataDir, updateproto.RequestDir, updateproto.RequestFile)
			b, _ := json.Marshal(goodRequest())
			writeFile(t, p+".real", b)
			_ = os.Remove(p)
			symlink(t, p+".real", p)
		}, updateproto.CodeBadRequest},
		{"installed version differs", func(h *fakeHost, _ ed25519.PrivateKey) { h.installed = "2026.10.0" }, updateproto.CodeVersionMismatch},
		{"package not configured", func(h *fakeHost, _ ed25519.PrivateKey) { h.status = "install ok half-configured" }, updateproto.CodeVersionMismatch},
		{"other architecture", func(h *fakeHost, _ ed25519.PrivateKey) { h.arch = "arm64" }, updateproto.CodeBadRequest},
		{"signature by a foreign key", func(h *fakeHost, _ ed25519.PrivateKey) {
			h.putRelease(foreign, newVersion, updateproto.Namespace)
		}, updateproto.CodeSignatureInvalid},
		{"signature over other content", func(h *fakeHost, priv ed25519.PrivateKey) {
			dir := filepath.Join(h.s.dataDir, updateproto.RequestDir, newVersion)
			writeFile(t, filepath.Join(dir, updateproto.SigFile), sshsigtest.Sign(t, priv, updateproto.Namespace, "sha512", []byte("other\n")))
		}, updateproto.CodeSignatureInvalid},
		{"signature with namespace vereinos-catalog", func(h *fakeHost, priv ed25519.PrivateKey) {
			h.putRelease(priv, newVersion, "vereinos-catalog")
		}, updateproto.CodeSignatureInvalid},
		{"rollback package with a foreign signature", func(h *fakeHost, _ ed25519.PrivateKey) {
			h.putRelease(foreign, oldVersion, updateproto.Namespace)
		}, updateproto.CodeSignatureInvalid},
		{"no line in SHA256SUMS", func(h *fakeHost, priv ed25519.PrivateKey) {
			dir := filepath.Join(h.s.dataDir, updateproto.RequestDir, newVersion)
			sums := []byte(strings.Repeat("0", 64) + "  install.sh\n")
			writeFile(t, filepath.Join(dir, updateproto.SumsFile), sums)
			writeFile(t, filepath.Join(dir, updateproto.SigFile), sshsigtest.Sign(t, priv, updateproto.Namespace, "sha512", sums))
		}, updateproto.CodeChecksumMismatch},
		{"package changed after signing", func(h *fakeHost, _ ed25519.PrivateKey) {
			writeFile(t, filepath.Join(h.s.dataDir, updateproto.RequestDir, newVersion, updateproto.DebName(newVersion, testArch)), []byte("evil"))
		}, updateproto.CodeChecksumMismatch},
		{"package is a symbolic link", func(h *fakeHost, _ ed25519.PrivateKey) {
			p := filepath.Join(h.s.dataDir, updateproto.RequestDir, newVersion, updateproto.DebName(newVersion, testArch))
			_ = os.Rename(p, p+".real")
			symlink(t, p+".real", p)
		}, updateproto.CodeBadRequest},
		{"version directory is a symbolic link", func(h *fakeHost, _ ed25519.PrivateKey) {
			p := filepath.Join(h.s.dataDir, updateproto.RequestDir, newVersion)
			_ = os.Rename(p, p+".real")
			symlink(t, p+".real", p)
		}, updateproto.CodeBadRequest},
		{"package too large", func(h *fakeHost, _ ed25519.PrivateKey) {
			p := filepath.Join(h.s.dataDir, updateproto.RequestDir, newVersion, updateproto.DebName(newVersion, testArch))
			if err := os.Truncate(p, updateproto.MaxDeb+1); err != nil {
				t.Fatal(err)
			}
		}, updateproto.CodeBadRequest},
		// A running core enlarges the package after the space check: only
		// the counted bytes may be copied.
		{"package grew after the space check", func(h *fakeHost, _ ed25519.PrivateKey) {
			p := filepath.Join(h.s.dataDir, updateproto.RequestDir, newVersion, updateproto.DebName(newVersion, testArch))
			h.afterSpace = func() {
				f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0)
				if err != nil {
					t.Fatal(err)
				}
				_, err = f.WriteString("more")
				if cerr := f.Close(); err == nil {
					err = cerr
				}
				if err != nil {
					t.Fatal(err)
				}
				h.afterSpace = nil
			}
		}, updateproto.CodeBadRequest},
		{"no rollback package", func(h *fakeHost, _ ed25519.PrivateKey) {
			_ = os.Remove(filepath.Join(h.s.dataDir, updateproto.RequestDir, oldVersion, updateproto.DebName(oldVersion, testArch)))
		}, updateproto.CodeFilesMissing},
		{"no signature", func(h *fakeHost, _ ed25519.PrivateKey) {
			_ = os.Remove(filepath.Join(h.s.dataDir, updateproto.RequestDir, newVersion, updateproto.SigFile))
		}, updateproto.CodeFilesMissing},
		{"wrong Package", func(h *fakeHost, _ ed25519.PrivateKey) { h.fields = map[string]string{newVersion + ":Package": "evil"} }, updateproto.CodePackageMismatch},
		{"wrong Version", func(h *fakeHost, _ ed25519.PrivateKey) {
			h.fields = map[string]string{newVersion + ":Version": "2027.1.0"}
		}, updateproto.CodePackageMismatch},
		{"wrong Architecture", func(h *fakeHost, _ ed25519.PrivateKey) {
			h.fields = map[string]string{oldVersion + ":Architecture": "arm64"}
		}, updateproto.CodePackageMismatch},
		{"request is a directory", func(h *fakeHost, _ ed25519.PrivateKey) {
			p := filepath.Join(h.s.dataDir, updateproto.RequestDir, updateproto.RequestFile)
			_ = os.Remove(p)
			writeFile(t, filepath.Join(p, "sub", "x"), []byte("x"))
		}, updateproto.CodeBadRequest},
		{"no space", func(h *fakeHost, _ ed25519.PrivateKey) { h.free = 10 }, updateproto.CodeNoSpace},
		// Both packages and core.db fit on data_dir, but the copies do
		// not fit into the state directory on its own file system.
		{"no space for the copies", func(h *fakeHost, _ ed25519.PrivateKey) { h.freeState = 40 }, updateproto.CodeNoSpace},
		// On one file system the copies, the snapshot and the unpacked
		// package must fit together.
		{"no space for all on one file system", func(h *fakeHost, _ ed25519.PrivateKey) {
			fi, err := os.Stat(filepath.Join(h.s.dataDir, "core.db"))
			if err != nil {
				t.Fatal(err)
			}
			h.free = uint64(2*fi.Size() + 2*int64(len("debian package "+newVersion)))
		}, updateproto.CodeNoSpace},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if strings.Contains(tc.name, "symbolic link") && runtime.GOOS == "windows" {
				t.Skip("symbolic links")
			}
			h := newFakeHost(t)
			priv := h.setup()
			tc.setup(h, priv)
			h.run()
			r := h.result()
			if r.Outcome != updateproto.OutcomeRefused || r.Code != tc.code {
				t.Fatalf("result %+v, want refused %s\n%s", r, tc.code, h.s.stderr)
			}
			if got := h.changing(); len(got) != 0 || !h.running || h.installed != oldVersion && tc.code != updateproto.CodeVersionMismatch {
				t.Fatalf("changed: %q, running %v, installed %s", got, h.running, h.installed)
			}
			for _, p := range []string{
				filepath.Join(h.s.dataDir, updateproto.RequestDir, updateproto.RequestFile),
				filepath.Join(h.s.stateDir, updateproto.InflightFile),
				filepath.Join(h.s.stateDir, updateproto.StateFile),
				filepath.Join(h.s.stateDir, updateproto.WorkDir, testID),
				filepath.Join(h.s.dataDir, updateproto.SnapshotDir),
			} {
				if exists(p) {
					t.Errorf("%s exists", p)
				}
			}
		})
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symbolic link:", err)
	}
}

// A healthy core: stop, snapshot, install, start, in this order, and
// nothing of the update stays behind.
func TestUpdated(t *testing.T) {
	h := newFakeHost(t)
	h.setup()
	h.run()
	if r := h.result(); r.Outcome != updateproto.OutcomeUpdated || r.Code != "" || r.ID != testID || r.Replays != -1 {
		t.Fatalf("result %+v", r)
	}
	want := []string{
		progSystemctl + " stop vos-core",
		progRunuser + " -u vereinos -- " + progVosCore + " update snapshot --id " + testID,
		progAptGet + " install -y -o Acquire::Retries=0 -o Dpkg::Options::=--force-confold " + filepath.Join(h.s.stateDir, "work", testID, newVersion, updateproto.DebName(newVersion, testArch)),
		progSystemctl + " start vos-core",
	}
	if got := h.changing(); !slices.Equal(got, want) {
		t.Fatalf("calls\n%q\nwant\n%q", got, want)
	}
	for _, c := range h.calls {
		if c.prog == progAptGet && slices.Contains(c.env, withoutBackup) {
			t.Error("the update skips the backup")
		}
	}
	if h.installed != newVersion || !h.running {
		t.Fatalf("installed %s, running %v", h.installed, h.running)
	}
	for _, p := range []string{
		filepath.Join(h.s.dataDir, updateproto.SnapshotDir),
		filepath.Join(h.s.stateDir, updateproto.WorkDir, testID),
		filepath.Join(h.s.stateDir, updateproto.InflightFile),
		filepath.Join(h.s.stateDir, updateproto.StateFile),
		filepath.Join(h.s.dataDir, updateproto.RequestDir, updateproto.RequestFile),
	} {
		if exists(p) {
			t.Errorf("%s stayed", p)
		}
	}
	if !strings.Contains(h.logText(), "good signature") {
		t.Errorf("log:\n%s", h.logText())
	}
}

// A core that does not become healthy, or a package that does not install,
// leads back: the old package without backup, the snapshot, the old core.
func TestRolledBack(t *testing.T) {
	cases := []struct {
		name  string
		setup func(h *fakeHost)
		code  string
	}{
		{"unit failed", func(h *fakeHost) { h.newCore = coreFails }, updateproto.CodeCoreFailed},
		{"no started.json", func(h *fakeHost) { h.newCore = coreSilent }, updateproto.CodeHealthTimeout},
		{"started.json names another version", func(h *fakeHost) { h.newCore = coreWrongVersion }, updateproto.CodeHealthTimeout},
		{"restarts", func(h *fakeHost) { h.newCore = coreRestarts }, updateproto.CodeCoreFailed},
		{"install fails", func(h *fakeHost) { h.aptFails = true }, updateproto.CodeInstallFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newFakeHost(t)
			h.setup()
			tc.setup(h)
			h.run()
			r := h.result()
			if r.Outcome != updateproto.OutcomeRolledBack || r.Code != tc.code || r.Replays != 2 {
				t.Fatalf("result %+v\n%s", r, h.logText())
			}
			calls := h.changing()
			install := slices.IndexFunc(calls, func(c string) bool { return strings.Contains(c, "--allow-downgrades") })
			restore := slices.IndexFunc(calls, func(c string) bool { return strings.Contains(c, "restore-snapshot") })
			if install < 0 || restore < install || calls[len(calls)-1] != progSystemctl+" start vos-core" {
				t.Fatalf("calls %q", calls)
			}
			if !strings.HasSuffix(calls[install], updateproto.DebName(oldVersion, testArch)) {
				t.Errorf("rollback installs %s", calls[install])
			}
			if h.installed != oldVersion || !h.running {
				t.Fatalf("installed %s, running %v", h.installed, h.running)
			}
			if exists(filepath.Join(h.s.stateDir, updateproto.InflightFile)) || exists(filepath.Join(h.s.stateDir, updateproto.WorkDir, testID)) {
				t.Error("inflight or the work directory stayed")
			}
		})
	}
}

// When preinst fails (the backup before the update), nothing changed: no
// rollback, the old core runs again.
func TestBackupFailed(t *testing.T) {
	h := newFakeHost(t)
	h.setup()
	h.aptFails, h.preinst = true, true
	h.run()
	if r := h.result(); r.Outcome != updateproto.OutcomeRefused || r.Code != updateproto.CodeBackupFailed {
		t.Fatalf("result %+v", r)
	}
	for _, c := range h.changing() {
		if strings.Contains(c, "--allow-downgrades") || strings.Contains(c, "restore-snapshot") {
			t.Errorf("rollback: %s", c)
		}
	}
	if h.installed != oldVersion || !h.running || h.changing()[len(h.changing())-1] != progSystemctl+" start vos-core" {
		t.Fatalf("installed %s, running %v, calls %q", h.installed, h.running, h.changing())
	}
	if exists(filepath.Join(h.s.dataDir, updateproto.SnapshotDir)) || exists(filepath.Join(h.s.stateDir, updateproto.InflightFile)) {
		t.Error("snapshot or inflight stayed")
	}
}

// A failed snapshot changes nothing either.
func TestSnapshotFailed(t *testing.T) {
	h := newFakeHost(t)
	h.setup()
	h.snapshotFails = true
	h.run()
	if r := h.result(); r.Outcome != updateproto.OutcomeRefused || r.Code != updateproto.CodeSnapshotFailed {
		t.Fatalf("result %+v", r)
	}
	if !h.running || slices.ContainsFunc(h.changing(), func(c string) bool { return strings.HasPrefix(c, progAptGet) }) {
		t.Fatalf("running %v, calls %q", h.running, h.changing())
	}
}

// Without inflight a restart of the server would not lead back: if it
// cannot be written, the update stops before anything changes.
func TestInflightFailed(t *testing.T) {
	h := newFakeHost(t)
	h.setup()
	h.failWrite = updateproto.InflightFile
	h.run()
	if r := h.result(); r.Outcome != updateproto.OutcomeRefused || r.Code != updateproto.CodeSnapshotFailed {
		t.Fatalf("result %+v", r)
	}
	if !h.running || h.installed != oldVersion || slices.ContainsFunc(h.changing(), func(c string) bool { return strings.HasPrefix(c, progAptGet) }) {
		t.Fatalf("running %v, installed %s, calls %q", h.running, h.installed, h.changing())
	}
	for _, p := range []string{
		filepath.Join(h.s.dataDir, updateproto.SnapshotDir),
		filepath.Join(h.s.stateDir, updateproto.InflightFile),
		filepath.Join(h.s.stateDir, updateproto.StateFile),
		filepath.Join(h.s.stateDir, updateproto.WorkDir, testID),
	} {
		if exists(p) {
			t.Errorf("%s stayed", p)
		}
	}
}

// inflight at the start of a run means the server or vos-upgrade stopped
// during an update: back to the old version (interrupted).
func TestInterrupted(t *testing.T) {
	h := newFakeHost(t)
	h.setup()
	h.newCore = coreSilent
	// The run stops (reboot) during the health check.
	h.s.sleep = func(d time.Duration) {
		h.now = h.now.Add(d)
		if h.now.Sub(h.activeAt) > 10*time.Second {
			panic(errReboot)
		}
	}
	func() {
		defer func() {
			if r := recover(); r != errReboot {
				panic(r)
			}
		}()
		h.s.run(context.Background())
	}()
	if exists(filepath.Join(h.s.stateDir, updateproto.ResultFile)) || !exists(filepath.Join(h.s.stateDir, updateproto.InflightFile)) {
		t.Fatal("the run ended instead of stopping")
	}
	// After the reboot the unit of the new version runs again.
	h.s.sleep = func(d time.Duration) { h.now = h.now.Add(d) }
	h.calls = nil
	h.run()
	r := h.result()
	if r.Outcome != updateproto.OutcomeRolledBack || r.Code != updateproto.CodeInterrupted || r.Step != stepHealth {
		t.Fatalf("result %+v", r)
	}
	if h.installed != oldVersion || !h.running || !slices.ContainsFunc(h.changing(), func(c string) bool { return strings.Contains(c, "restore-snapshot") }) {
		t.Fatalf("installed %s, running %v, calls %q", h.installed, h.running, h.changing())
	}
	if exists(filepath.Join(h.s.stateDir, updateproto.InflightFile)) {
		t.Error("inflight stayed")
	}
}

var errReboot = errors.New("reboot")

// A rollback that fails leaves vos-core stopped and the snapshot in place,
// and the log names the commands for the work by hand.
func TestRollbackFailed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(h *fakeHost)
		code  string
	}{
		{"install", func(h *fakeHost) { h.rollbackAptFails = true }, "rollback_install"},
		{"restore", func(h *fakeHost) { h.restoreFails = true }, "rollback_restore"},
		{"old core fails too", func(h *fakeHost) { h.oldCore = coreFails }, "rollback_start"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newFakeHost(t)
			h.setup()
			h.newCore = coreFails
			tc.setup(h)
			h.run()
			r := h.result()
			if r.Outcome != updateproto.OutcomeRollbackFailed || r.Code != tc.code || r.Step != stepHealth {
				t.Fatalf("result %+v", r)
			}
			calls := h.changing()
			if h.running || calls[len(calls)-1] != progSystemctl+" stop vos-core" {
				t.Fatalf("running %v, calls %q", h.running, calls)
			}
			log := h.logText()
			for _, want := range []string{"VOS_UPGRADE_WITHOUT_BACKUP=1 apt-get install -y --allow-downgrades", "vos-core update restore-snapshot --sha256 ", "journalctl -u vos-core", "documents"} {
				if !strings.Contains(log, want) {
					t.Errorf("log lacks %q:\n%s", want, log)
				}
			}
			if tc.code != "rollback_start" && !exists(filepath.Join(h.s.dataDir, updateproto.SnapshotDir, "core.db")) {
				t.Error("the snapshot is gone")
			}
			if !strings.Contains(log, "the core deletes it after 7 days") {
				t.Errorf("log lacks the deadline of the snapshot:\n%s", log)
			}
			// A run without a request (the path unit, by hand) keeps the
			// snapshot for the work by hand.
			h.calls = nil
			h.run()
			if tc.code != "rollback_start" && !exists(filepath.Join(h.s.dataDir, updateproto.SnapshotDir, "core.db")) {
				t.Error("a later run removed the snapshot")
			}
			if exists(filepath.Join(h.s.stateDir, updateproto.InflightFile)) {
				t.Error("inflight stayed: the path unit would start the service again and again")
			}
		})
	}
}

// The log holds the output of apt and dpkg, but nothing of core.db and
// nothing the core printed; it is 0640 root:vereinos and 10 stay.
func TestLog(t *testing.T) {
	h := newFakeHost(t)
	h.setup()
	h.newCore = coreFails
	dir := filepath.Join(h.s.stateDir, updateproto.LogDir)
	for i := range 12 {
		p := filepath.Join(dir, fmt.Sprintf("%016x.log", i))
		writeFile(t, p, []byte("old\n"))
		at := time.Now().Add(-time.Duration(20-i) * time.Hour)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	h.run()
	log := h.logText()
	if strings.Contains(log, memberName) || strings.Contains(log, "SQLite") {
		t.Errorf("the log holds data of the core:\n%s", log)
	}
	if !strings.Contains(log, "Setting up vereinos ("+newVersion+")") || !strings.Contains(log, "journalctl -u vos-core") {
		t.Errorf("log:\n%s", log)
	}
	for _, c := range log {
		if c != '\n' && (c < 0x20 || c > 0x7e) {
			t.Fatalf("log has %q", c)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != updateproto.KeepLogs || !slices.Contains(names, testID+".log") || slices.Contains(names, fmt.Sprintf("%016x.log", 0)) {
		t.Fatalf("logs %q", names)
	}
	for _, p := range []string{filepath.Join(dir, testID+".log"), filepath.Join(h.s.stateDir, updateproto.ResultFile)} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
			t.Errorf("%s has mode %v", p, fi.Mode().Perm())
		}
	}
	if h.chowns[h.s.stateDir] != testGID || h.chowns[dir] != testGID {
		t.Errorf("chowns %v", h.chowns)
	}
	for p, gid := range h.chowns {
		if gid != testGID {
			t.Errorf("%s got group %d", p, gid)
		}
	}
}

// printable keeps only what a terminal shows as it is.
func TestPrintable(t *testing.T) {
	if got := printable("a\tb\x1b[31mc\r\nä\x00"); got != "a b?[31mc\n???" {
		t.Fatalf("printable = %q", got)
	}
	l := &runLog{now: time.Now}
	l.write(strings.Repeat("x", updateproto.MaxLog*2))
	if l.b.Len() > updateproto.MaxLog || !strings.HasSuffix(l.b.String(), truncated) {
		t.Fatalf("log of %d bytes", l.b.Len())
	}
}

// Without request.json there is nothing to do; a state.json and a
// snapshot left over without inflight (power cut between the snapshot and
// inflight) go.
func TestNothingToDo(t *testing.T) {
	h := newFakeHost(t)
	writeFile(t, filepath.Join(h.s.stateDir, updateproto.StateFile), []byte(`{"id":"`+testID+`","phase":"snapshot"}`))
	writeFile(t, filepath.Join(h.s.dataDir, updateproto.SnapshotDir, "core.db"), []byte("SQLite format 3\x00 members: "+memberName))
	h.run()
	if len(h.calls) != 0 || exists(filepath.Join(h.s.stateDir, updateproto.StateFile)) || exists(filepath.Join(h.s.stateDir, updateproto.ResultFile)) {
		t.Fatalf("calls %q", h.changing())
	}
	if exists(filepath.Join(h.s.dataDir, updateproto.SnapshotDir)) {
		t.Error("the snapshot stayed")
	}
}

// systemd gives the state directory to root:root at every start; the
// files the core reads get the group back.
func TestStateDirGroup(t *testing.T) {
	h := newFakeHost(t)
	for _, name := range []string{updateproto.ResultFile, filepath.Join(updateproto.LogDir, testID+".log")} {
		writeFile(t, filepath.Join(h.s.stateDir, name), []byte("{}"))
	}
	symlink(t, "/etc/shadow", filepath.Join(h.s.stateDir, updateproto.StateFile))
	h.run()
	for _, name := range []string{"", updateproto.ResultFile, updateproto.LogDir, filepath.Join(updateproto.LogDir, testID+".log")} {
		if h.chowns[filepath.Join(h.s.stateDir, name)] != testGID {
			t.Errorf("%s keeps its group: %v", name, h.chowns)
		}
	}
	if _, ok := h.chowns[filepath.Join(h.s.stateDir, updateproto.StateFile)]; ok {
		t.Error("a symbolic link was changed")
	}
}

func TestStatus(t *testing.T) {
	h := newFakeHost(t)
	var out bytes.Buffer
	if code := h.s.status(&out); code != 0 || !strings.Contains(out.String(), "no update") {
		t.Fatalf("status: %d %s", code, out.String())
	}
	h.setup()
	h.newCore = coreFails
	h.run()
	out.Reset()
	if code := h.s.status(&out); code != 0 {
		t.Fatal(code)
	}
	for _, want := range []string{"result:      rolled_back", "code:        core_failed (step health)", "erasures queued again: 2", filepath.Join(h.s.stateDir, "log", testID+".log")} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("status lacks %q:\n%s", want, out.String())
		}
	}
}

func TestDispatch(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := dispatch(context.Background(), []string{"install", "/tmp/x.deb"}, newFakeHost(t).s, &out, &errOut); code != 2 {
		t.Fatalf("exit %d", code)
	}
	if code := dispatch(context.Background(), []string{"help"}, newFakeHost(t).s, &out, &errOut); code != 0 || !strings.Contains(out.String(), "vos-upgrade run") || !strings.Contains(out.String(), "vos-upgrade restore") {
		t.Fatalf("help: %d %s", code, out.String())
	}
}

// The fake releases in the tests stay what the files say.
func TestFakeReleaseLayout(t *testing.T) {
	h := newFakeHost(t)
	h.setup()
	for _, v := range []string{oldVersion, newVersion} {
		for _, f := range []string{updateproto.SumsFile, updateproto.SigFile, updateproto.DebName(v, testArch)} {
			if _, err := os.Stat(filepath.Join(h.s.dataDir, updateproto.RequestDir, v, f)); errors.Is(err, fs.ErrNotExist) {
				t.Fatal(err)
			}
		}
	}
}
