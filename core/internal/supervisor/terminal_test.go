//go:build unix

package supervisor

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeTerminalDocker keeps images and containers in memory. RunContainer
// creates pty.sock in the mounted directory unless noAgent is set, as the
// agent would.
type fakeTerminalDocker struct {
	mu         sync.Mutex
	images     map[string]string
	imports    []string
	runs       [][]string
	removed    []string
	containers []TerminalContainer
	noAgent    bool
	listErr    error
	now        func() time.Time
}

func newFakeTerminalDocker() *fakeTerminalDocker {
	return &fakeTerminalDocker{images: map[string]string{}, now: time.Now}
}

func (f *fakeTerminalDocker) ImageInspect(_ context.Context, ref string) (Image, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.images[ref]
	if !ok {
		return Image{}, errors.New("Error: No such image: " + ref)
	}
	return Image{ID: id}, nil
}

func (f *fakeTerminalDocker) ImageImport(_ context.Context, r io.Reader, ref string, changes []string) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.imports = append(f.imports, ref+" "+strings.Join(changes, " "))
	sum := sha256.Sum256(data)
	f.images[ref] = "sha256:" + hex.EncodeToString(sum[:])
	return nil
}

func (f *fakeTerminalDocker) RunContainer(_ context.Context, args []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.runs = append(f.runs, args)
	var name, tid, dir string
	for i, a := range args {
		switch {
		case a == "--name":
			name = args[i+1]
		case strings.HasPrefix(a, labelTerminal+"="):
			tid = strings.TrimPrefix(a, labelTerminal+"=")
		case strings.HasPrefix(a, "type=bind,source="):
			dir = strings.TrimSuffix(strings.TrimPrefix(a, "type=bind,source="), ",target="+terminalMount)
		}
	}
	f.containers = append(f.containers, TerminalContainer{Name: name, ID: tid, Created: f.now()})
	if f.noAgent {
		return nil
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, PTYSocketName), Net: "unix"})
	if err != nil {
		return err
	}
	ln.SetUnlinkOnClose(false)
	return ln.Close()
}

func (f *fakeTerminalDocker) RemoveContainer(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, name)
	f.containers = slices.DeleteFunc(f.containers, func(c TerminalContainer) bool { return c.Name == name })
	return nil
}

func (f *fakeTerminalDocker) TerminalContainers(_ context.Context, filters []string) ([]TerminalContainer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(filters, []string{labelRole + "=" + roleTerminal}) {
		return nil, errors.New("unexpected filters " + strings.Join(filters, " "))
	}
	return slices.Clone(f.containers), f.listErr
}

// vanish drops the container of tid, as --rm does when the agent ends.
func (f *fakeTerminalDocker) vanish(tid string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.containers = slices.DeleteFunc(f.containers, func(c TerminalContainer) bool { return c.ID == tid })
}

// writeELF writes a minimal ELF file for x86-64, with a program
// interpreter (dynamically linked) or without (static).
func writeELF(t *testing.T, path string, dynamic bool) {
	t.Helper()
	var b []byte
	b = append(b, 0x7f, 'E', 'L', 'F', 2, 1, 1)
	b = append(b, make([]byte, 9)...)
	le := binary.LittleEndian
	b = le.AppendUint16(b, 2)  // ET_EXEC
	b = le.AppendUint16(b, 62) // EM_X86_64
	b = le.AppendUint32(b, 1)
	b = le.AppendUint64(b, 0) // entry
	phoff, phnum := uint64(0), uint16(0)
	if dynamic {
		phoff, phnum = 64, 1
	}
	b = le.AppendUint64(b, phoff)
	b = le.AppendUint64(b, 0) // shoff
	b = le.AppendUint32(b, 0)
	b = le.AppendUint16(b, 64)
	b = le.AppendUint16(b, 56)
	b = le.AppendUint16(b, phnum)
	b = le.AppendUint16(b, 64)
	b = le.AppendUint16(b, 0)
	b = le.AppendUint16(b, 0)
	if dynamic {
		b = le.AppendUint32(b, 3) // PT_INTERP
		b = le.AppendUint32(b, 4)
		b = append(b, make([]byte, 48)...)
	}
	if err := os.WriteFile(path, b, 0o755); err != nil {
		t.Fatal(err)
	}
}

// terminalFixture is a manager with fake programs, a fake Docker and the
// serve API around it.
type terminalFixture struct {
	d    *fakeTerminalDocker
	m    *terminalManager
	api  *serveAPI
	log  *lockedBuffer
	root string
}

func newTerminalFixture(t *testing.T) *terminalFixture {
	t.Helper()
	bin := t.TempDir()
	for _, p := range []string{"busybox", "vos", "vos-supervisor"} {
		writeELF(t, filepath.Join(bin, p), false)
	}
	run := socketDir(t)
	d := newFakeTerminalDocker()
	logBuf := &lockedBuffer{}
	log := slog.New(slog.NewTextHandler(logBuf, nil))
	m := newTerminalManager(d, filepath.Join(run, "terminal"), Env{Now: time.Now,
		Executable: func() (string, error) { return filepath.Join(bin, "vos-supervisor"), nil }}, log)
	m.busybox = filepath.Join(bin, "busybox")
	m.startWait, m.poll = 300*time.Millisecond, 5*time.Millisecond
	api := &serveAPI{terminals: &terminalsHandler{m: m, log: log}, peers: peerPolicy{allowUnverified: true}, log: log}
	return &terminalFixture{d: d, m: m, api: api, log: logBuf, root: m.root}
}

func (f *terminalFixture) do(t *testing.T, method, path, body string) (int, http.Header, []byte) {
	t.Helper()
	req := httptest.NewRequest(method, "http://supervisor"+path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	return rec.Code, rec.Header(), rec.Body.Bytes()
}

func (f *terminalFixture) create(t *testing.T) string {
	t.Helper()
	code, _, body := f.do(t, http.MethodPost, TerminalsPath, "")
	if code != http.StatusCreated {
		t.Fatalf("POST: %d %s", code, body)
	}
	var out struct{ ID, Socket string }
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil || !tidPattern.MatchString(out.ID) || out.Socket != "terminal/"+out.ID+"/pty.sock" {
		t.Fatalf("POST answer %s: %v", body, err)
	}
	return out.ID
}

func errorCode(body []byte) string {
	var e struct{ Error string }
	_ = json.Unmarshal(body, &e)
	return e.Error
}

func TestTerminalRunArgs(t *testing.T) {
	got := terminalRunArgs("0123456789abcdef", "sha256:abc", "/run/vereinos-supervisor/terminal/0123456789abcdef", "")
	want := []string{
		"--rm", "-d", "--name", "vos-term-0123456789abcdef",
		"--label", "org.vereinos.role=terminal", "--label", "org.vereinos.terminal=0123456789abcdef",
		"--network", "none",
		"--user", "65532:65532",
		"--read-only",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges:true",
		"--init",
		"--pids-limit", "64",
		"--memory", "64m", "--memory-swap", "64m",
		"--cpus", "0.5",
		"--tmpfs", "/tmp:size=16m,noexec,nosuid,nodev",
		"--tmpfs", "/home:size=8m,noexec,nosuid,nodev,uid=65532",
		"--log-driver", "none",
		"--mount", "type=bind,source=/run/vereinos-supervisor/terminal/0123456789abcdef,target=/run/vos-terminal",
		"--", "sha256:abc",
	}
	if !slices.Equal(got, want) {
		t.Errorf("args:\n%q\nwant\n%q", got, want)
	}
	mounts := 0
	for _, a := range got {
		if a == "--mount" || a == "-v" || a == "--volume" {
			mounts++
		}
	}
	if mounts != 1 {
		t.Errorf("%d mounts", mounts)
	}
}

func TestTerminalTar(t *testing.T) {
	bin := t.TempDir()
	src := terminalSources{busybox: filepath.Join(bin, "busybox"), vos: filepath.Join(bin, "vos"), agent: filepath.Join(bin, "vos-supervisor")}
	for _, p := range []string{src.busybox, src.vos, src.agent} {
		if err := os.WriteFile(p, []byte("content of "+filepath.Base(p)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	var a, b bytes.Buffer
	if err := writeTerminalTar(&a, src); err != nil {
		t.Fatal(err)
	}
	if err := writeTerminalTar(&b, src); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("the archive differs between two runs")
	}
	files := map[string]string{}
	var links []string
	vosLink := false
	tr := tar.NewReader(&a)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Uid != 0 || h.Gid != 0 || !h.ModTime.Equal(time.Unix(0, 0)) {
			t.Errorf("%s: owner %d:%d, time %v", h.Name, h.Uid, h.Gid, h.ModTime)
		}
		switch h.Typeflag {
		case tar.TypeReg:
			data, _ := io.ReadAll(tr)
			files[h.Name] = string(data)
			if h.Mode != 0o755 {
				t.Errorf("%s: mode %o", h.Name, h.Mode)
			}
		case tar.TypeSymlink:
			if h.Name == "usr/bin/vos-supervisor" && h.Linkname == "vos" {
				vosLink = true
				continue
			}
			if !strings.HasPrefix(h.Name, "bin/") || h.Linkname != "busybox" {
				t.Errorf("symlink %s -> %s", h.Name, h.Linkname)
			}
			links = append(links, strings.TrimPrefix(h.Name, "bin/"))
		case tar.TypeDir:
		default:
			t.Errorf("%s: type %c", h.Name, h.Typeflag)
		}
	}
	want := map[string]string{"bin/busybox": "content of busybox", "usr/bin/vos": "content of vos", "vos-supervisor": "content of vos-supervisor"}
	if len(files) != len(want) {
		t.Errorf("files: %v", files)
	}
	for k, v := range want {
		if files[k] != v {
			t.Errorf("%s: %q", k, files[k])
		}
	}
	if !slices.Equal(links, terminalApplets) {
		t.Errorf("applets %v", links)
	}
	if !vosLink {
		t.Error("no symlink usr/bin/vos-supervisor -> vos")
	}
}

func TestTerminalsLifecycle(t *testing.T) {
	f := newTerminalFixture(t)
	a := f.create(t)
	b := f.create(t)
	if a == b {
		t.Fatal("same ID twice")
	}
	if code, _, body := f.do(t, http.MethodPost, TerminalsPath, ""); code != http.StatusConflict || errorCode(body) != "terminal_limit" {
		t.Errorf("third POST: %d %s", code, body)
	}
	// One image, imported once, by the hash of its content.
	if len(f.d.imports) != 1 || !strings.HasPrefix(f.d.imports[0], "vos-terminal:") ||
		!strings.HasSuffix(f.d.imports[0], ` ENTRYPOINT ["/vos-supervisor", "terminal-agent"]`) {
		t.Errorf("imports: %q", f.d.imports)
	}
	tag := strings.Fields(f.d.imports[0])[0]
	if len(strings.TrimPrefix(tag, "vos-terminal:")) != 12 {
		t.Errorf("tag %s", tag)
	}
	for _, args := range f.d.runs {
		if args[len(args)-1] != f.d.images[tag] {
			t.Errorf("runs image %s, want the ID %s", args[len(args)-1], f.d.images[tag])
		}
	}
	for _, tid := range []string{a, b} {
		fi, err := os.Lstat(filepath.Join(f.root, tid))
		if err != nil || fi.Mode()&(os.ModeSticky|os.ModePerm) != os.ModeSticky|0o731 {
			t.Errorf("directory of %s: %v %v", tid, fi, err)
		}
	}
	if fi, err := os.Lstat(f.root); err != nil || fi.Mode().Perm() != 0o750 {
		t.Errorf("terminal root: %v %v", fi, err)
	}

	code, _, body := f.do(t, http.MethodGet, TerminalsPath, "")
	var list struct {
		Terminals []struct {
			ID        string    `json:"id"`
			StartedAt time.Time `json:"started_at"`
		} `json:"terminals"`
	}
	if err := json.Unmarshal(body, &list); code != http.StatusOK || err != nil || len(list.Terminals) != 2 {
		t.Fatalf("GET: %d %s %v", code, body, err)
	}

	for _, tc := range []struct {
		method, path string
		status       int
		code         string
	}{
		{http.MethodDelete, TerminalsPath + "/0000000000000000", http.StatusNotFound, "not_found"},
		{http.MethodDelete, TerminalsPath + "/" + strings.ToUpper(a), http.StatusNotFound, "not_found"},
		{http.MethodDelete, TerminalsPath + "/x", http.StatusNotFound, "not_found"},
		{http.MethodDelete, TerminalsPath + "/", http.StatusNotFound, "not_found"},
		{http.MethodGet, TerminalsPath + "/" + a, http.StatusMethodNotAllowed, "method_not_allowed"},
		{http.MethodDelete, TerminalsPath, http.StatusMethodNotAllowed, "method_not_allowed"},
		{http.MethodPost, "/v1/x/../terminals", http.StatusNotFound, "not_found"},
	} {
		code, h, body := f.do(t, tc.method, tc.path, "")
		if code != tc.status || errorCode(body) != tc.code {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, code, body)
		}
		if code == http.StatusMethodNotAllowed && h.Get("Allow") == "" {
			t.Errorf("%s %s: no Allow", tc.method, tc.path)
		}
	}

	if code, _, body := f.do(t, http.MethodDelete, TerminalsPath+"/"+a, ""); code != http.StatusNoContent || len(body) != 0 {
		t.Fatalf("DELETE: %d %s", code, body)
	}
	if !slices.Contains(f.d.removed, "vos-term-"+a) {
		t.Errorf("removed: %v", f.d.removed)
	}
	if _, err := os.Lstat(filepath.Join(f.root, a)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("directory left: %v", err)
	}
	if code, _, _ := f.do(t, http.MethodDelete, TerminalsPath+"/"+a, ""); code != http.StatusNotFound {
		t.Errorf("second DELETE: %d", code)
	}

	// The agent of b ends the session; --rm removes its container.
	f.d.vanish(b)
	c := f.create(t)
	if _, err := os.Lstat(filepath.Join(f.root, b)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("directory of the ended terminal left: %v", err)
	}
	_, _, body = f.do(t, http.MethodGet, TerminalsPath, "")
	if err := json.Unmarshal(body, &list); err != nil || len(list.Terminals) != 1 || list.Terminals[0].ID != c {
		t.Errorf("GET after the end: %s", body)
	}
	if len(f.d.imports) != 1 {
		t.Errorf("image imported again: %q", f.d.imports)
	}
}

func TestTerminalsRefused(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, f *terminalFixture)
		body   string
		status int
		code   string
	}{
		{"body", nil, "{}", http.StatusBadRequest, "invalid_request"},
		{"busybox missing", func(t *testing.T, f *terminalFixture) { f.m.busybox = filepath.Join(t.TempDir(), "busybox") }, "", http.StatusServiceUnavailable, "terminal_unavailable"},
		{"busybox dynamic", func(t *testing.T, f *terminalFixture) { writeELF(t, f.m.busybox, true) }, "", http.StatusServiceUnavailable, "terminal_unavailable"},
		{"busybox no program", func(t *testing.T, f *terminalFixture) {
			if err := os.WriteFile(f.m.busybox, []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "", http.StatusServiceUnavailable, "terminal_unavailable"},
		{"vos missing", func(t *testing.T, f *terminalFixture) {
			exe, _ := f.m.executable()
			if err := os.Remove(filepath.Join(filepath.Dir(exe), "vos")); err != nil {
				t.Fatal(err)
			}
		}, "", http.StatusServiceUnavailable, "terminal_unavailable"},
		{"Docker without terminals", func(t *testing.T, f *terminalFixture) { f.api.terminals.m = nil }, "", http.StatusServiceUnavailable, "terminal_unavailable"},
		{"peer unknown", func(t *testing.T, f *terminalFixture) { f.api.peers = peerPolicy{} }, "", http.StatusForbidden, "peer_unverified"},
		{"agent does not start", func(t *testing.T, f *terminalFixture) { f.d.noAgent = true }, "", http.StatusServiceUnavailable, "terminal_start_timeout"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newTerminalFixture(t)
			if tc.change != nil {
				tc.change(t, f)
			}
			code, _, body := f.do(t, http.MethodPost, TerminalsPath, tc.body)
			if code != tc.status || errorCode(body) != tc.code {
				t.Fatalf("POST: %d %s", code, body)
			}
			// Nothing is left behind and nothing counts against the limit.
			if len(f.d.containers) != 0 {
				t.Errorf("containers left: %v", f.d.containers)
			}
			if entries, _ := os.ReadDir(f.root); len(entries) != 0 {
				t.Errorf("directories left: %v", entries)
			}
			if len(f.m.open) != 0 {
				t.Errorf("still open: %v", f.m.open)
			}
		})
	}
}

func TestTerminalSweep(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	const (
		withDir    = "1111111111111111"
		withoutDir = "2222222222222222"
		young      = "3333333333333333"
		old        = "4444444444444444"
		orphanDir  = "5555555555555555"
	)
	t.Run("startup removes all", func(t *testing.T) {
		f := newTerminalFixture(t)
		f.m.now = func() time.Time { return now }
		f.d.containers = []TerminalContainer{
			{Name: "vos-term-" + withDir, ID: withDir, Created: now.Add(-time.Minute)},
			{Name: "vos-term-" + withoutDir, ID: withoutDir, Created: now.Add(-time.Minute)},
			{Name: "other", ID: "x", Created: now.Add(-time.Hour * 5)},
		}
		for _, tid := range []string{withDir, orphanDir} {
			if _, err := ensureIngressDir(f.root, tid); err != nil {
				t.Fatal(err)
			}
		}
		f.m.sweep(context.Background(), true)
		if !slices.Equal(f.d.removed, []string{"vos-term-" + withDir, "vos-term-" + withoutDir}) {
			t.Errorf("removed %v", f.d.removed)
		}
		if entries, _ := os.ReadDir(f.root); len(entries) != 0 {
			t.Errorf("directories left: %v", entries)
		}
	})
	t.Run("every minute", func(t *testing.T) {
		f := newTerminalFixture(t)
		f.m.now = func() time.Time { return now }
		f.d.containers = []TerminalContainer{
			{Name: "vos-term-" + young, ID: young, Created: now.Add(-60 * time.Minute)},
			{Name: "vos-term-" + old, ID: old, Created: now.Add(-62 * time.Minute)},
		}
		f.m.open[young] = &terminalEntry{started: now.Add(-60 * time.Minute)}
		f.m.open[old] = &terminalEntry{started: now.Add(-62 * time.Minute)}
		for _, tid := range []string{young, old, orphanDir} {
			if _, err := ensureIngressDir(f.root, tid); err != nil {
				t.Fatal(err)
			}
		}
		f.m.sweep(context.Background(), false)
		if !slices.Equal(f.d.removed, []string{"vos-term-" + old}) {
			t.Errorf("removed %v", f.d.removed)
		}
		var left []string
		entries, _ := os.ReadDir(f.root)
		for _, e := range entries {
			left = append(left, e.Name())
		}
		if !slices.Equal(left, []string{young}) {
			t.Errorf("directories left: %v", left)
		}
		if !f.m.known(young) || f.m.known(old) {
			t.Errorf("open: %v", f.m.open)
		}
	})
	t.Run("Docker fails", func(t *testing.T) {
		f := newTerminalFixture(t)
		f.d.listErr = errors.New("daemon down")
		if _, err := ensureIngressDir(f.root, orphanDir); err != nil {
			t.Fatal(err)
		}
		if f.m.sweep(context.Background(), true) {
			t.Error("sweep reports success")
		}
		if entries, _ := os.ReadDir(f.root); len(entries) != 1 {
			t.Errorf("a directory was removed without knowing the containers: %v", entries)
		}
	})
}

// Without the setgid bit on <root>, <tid> gets the supervisor's own group
// and vos-core cannot create core.sock in it: POST refuses before docker
// run. group stands in for the file system, which only root could give
// a foreign group.
func TestTerminalGroup(t *testing.T) {
	t.Run("foreign group without setgid", func(t *testing.T) {
		f := newTerminalFixture(t)
		f.m.group = func(path string) (int, error) {
			if path == f.root {
				return 2001, nil
			}
			return 2002, nil
		}
		code, _, body := f.do(t, http.MethodPost, TerminalsPath, "")
		if code != http.StatusServiceUnavailable || errorCode(body) != "terminal_unavailable" {
			t.Fatalf("POST: %d %s", code, body)
		}
		if len(f.d.runs) != 0 {
			t.Errorf("docker run: %q", f.d.runs)
		}
		if entries, _ := os.ReadDir(f.root); len(entries) != 0 {
			t.Errorf("directories left: %v", entries)
		}
		if len(f.m.open) != 0 {
			t.Errorf("still open: %v", f.m.open)
		}
		if log := f.log.String(); !strings.Contains(log, "has group 2002, not the group 2001 of "+f.root) || !strings.Contains(log, "setgid") {
			t.Errorf("log: %s", log)
		}
	})
	t.Run("group fails", func(t *testing.T) {
		f := newTerminalFixture(t)
		f.m.group = func(string) (int, error) { return 0, errors.New("stat failed") }
		if code, _, body := f.do(t, http.MethodPost, TerminalsPath, ""); code != http.StatusInternalServerError || len(f.d.runs) != 0 {
			t.Fatalf("POST: %d %s, runs %q", code, body, f.d.runs)
		}
	})
	t.Run("setgid", func(t *testing.T) {
		f := newTerminalFixture(t)
		mkdirMode(t, f.root, os.ModeSetgid|0o750)
		tid := f.create(t)
		fi, err := os.Lstat(f.root)
		if err != nil || fi.Mode() != os.ModeDir|os.ModeSetgid|0o750 {
			t.Fatalf("terminal root: %v %v", fi.Mode(), err)
		}
		want, _ := pathGroup(f.root)
		if got, err := pathGroup(filepath.Join(f.root, tid)); err != nil || got != want {
			t.Errorf("group of the terminal directory: %d %v, want %d", got, err, want)
		}
	})
}
