package supervisor

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const otherDigest = "sha256:fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"

type fakeDocker struct {
	mu         sync.Mutex
	info       Info
	infoErr    error
	pullErr    error
	image      Image
	inspectErr error
	// inspectErrs and pullErrs fail image inspect and pull for single
	// references.
	inspectErrs map[string]error
	pullErrs    map[string]error
	upErr       error
	psState     string // state of the module's container; "" means none
	// serviceStates overrides psState for single services.
	serviceStates map[string]string
	psErr         error
	// dbState and dbHealth describe the db container, if the compose file
	// has one; "" means running and healthy.
	dbState, dbHealth string
	// dbStates overrides dbState per Compose project.
	dbStates  map[string]string
	stopErr   error
	downErr   error
	volumeErr error
	// volumeErrs fails volume rm for single volumes.
	volumeErrs map[string]error
	// volumes are volumes Compose created for their module's project.
	volumes map[string]bool
	// objects are other networks and volumes, as "<kind> <name>", with
	// their Compose project label.
	objects map[string]string
	// objectErr fails ComposeProject.
	objectErr error
	// objectCalls records the ComposeProject calls as "<kind> <name>".
	objectCalls []string

	pulls, inspects []string
	ups             int
	upFiles         []string
	// calls records stop, down and volume calls as "stop <project> <file>",
	// "down <project> <file>" and "volume rm <name>".
	calls []string
	// downFiles holds the content of each file ComposeDown got, read during
	// the call.
	downFiles []string
	// afterDown, if set, runs at the end of ComposeDown with its file.
	afterDown func(file string)

	// psCalls counts ComposePS; statsCalls holds the names of each Stats call.
	psCalls    int
	statsCalls [][]string
	// stats answers Stats per container name; without an entry a container
	// gets 64 MiB and 1.5 %. statsErr fails Stats.
	stats    map[string]Usage
	statsErr error
	// psDelay makes ComposePS slow, to let parallel requests meet.
	psDelay time.Duration

	// execs records Exec calls as "<container> <args…>"; exec answers them
	// (nil: pg_dump writes fakeDump, a command with stdin reads it all).
	execs []string
	// execEnv records the environment of each Exec call, in the order of execs.
	execEnv [][]string
	exec    func(container string, stdin io.Reader, stdout io.Writer, args []string) error
	// restored holds what the last pg_restore read from stdin.
	restored []byte

	// relayImages are the relay images by tag; imports records the
	// ImageImport calls as "<ref> <changes…>", imported holds the last
	// archive. importErr fails ImageImport.
	relayImages map[string]string
	imports     []string
	imported    []byte
	importErr   error

	// pullStarted, if set, gets a value when Pull is called; Pull then
	// waits for pullRelease or the end of its context.
	pullStarted chan struct{}
	pullRelease chan struct{}

	// seq records the calls that change something, in order: "stop"
	// (the whole project), "stop <service>", "up", "up <service>", "create", "down", "volume rm
	// <name>", "cp from <container> <path>" and "cp to <container> <path>".
	seq []string
	// stopped are services ComposeStopService stopped; ComposePS reports
	// them as exited until the next ComposeUp. With stopIgnored a stop
	// leaves them as they are. With stopLag ComposePS still reports a
	// stopped service as running that many times after its first stop.
	stopped     map[string]bool
	stopIgnored bool
	stopLag     int
	lag         map[string]int
	// volumeTar is what CopyFrom writes; copyFrom, if set, answers instead.
	volumeTar []byte
	copyFrom  func(ctx context.Context, w io.Writer) error
	// copied holds what the last CopyTo read; copyTo, if set, answers instead.
	copied []byte
	copyTo func(ctx context.Context, r io.Reader) error
	// createErr fails ComposeCreate.
	createErr error
	// afterVolumeRemove, if set, runs at the end of VolumeRemove.
	afterVolumeRemove func()
	// afterUp, if set, runs at the end of ComposeUp and ComposeUpService.
	afterUp func()
	// imageStates overrides the state of a module's container by the
	// image its compose file names, e.g. a new version that does not start.
	imageStates map[string]string
	// restarts answers RestartCount, one value per call in order; the last
	// one stays. Empty means 0. restartCalls counts the calls.
	restarts     []int
	restartCalls int
}

// fakeDump is what pg_dump of the fake writes.
const fakeDump = "PGDMP fake dump of the module database"

func newFake() *fakeDocker {
	return &fakeDocker{
		info:        Info{SecurityOptions: []string{"name=seccomp,profile=builtin", "name=rootless", "name=cgroupns"}},
		image:       Image{ID: otherDigest, RepoDigests: []string{"ghcr.io/vereinos/vereinos-imkerei@" + testDigest}},
		psState:     "running",
		volumes:     map[string]bool{},
		relayImages: map[string]string{},
		volumeTar:   defaultVolumeTar,
	}
}

func (f *fakeDocker) Info(context.Context) (Info, error) { return f.info, f.infoErr }

func (f *fakeDocker) Pull(ctx context.Context, ref string) error {
	f.mu.Lock()
	f.pulls = append(f.pulls, ref)
	started, release, err := f.pullStarted, f.pullRelease, f.pullErr
	if e, ok := f.pullErrs[ref]; ok {
		err = e
	}
	f.mu.Unlock()
	if started != nil {
		started <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
			return fmt.Errorf("docker pull %s: %w", ref, ctx.Err())
		}
	}
	return err
}

func (f *fakeDocker) ImageInspect(_ context.Context, ref string) (Image, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inspects = append(f.inspects, ref)
	if strings.HasPrefix(ref, relayRepo+":") {
		id, ok := f.relayImages[ref]
		if !ok {
			return Image{}, errors.New("Error: No such image: " + ref)
		}
		return Image{ID: id}, nil
	}
	return f.image, cmp.Or(f.inspectErrs[ref], f.inspectErr)
}

// ImageInspect of a relay image answers from relayImages; ImageImport
// adds the image there, with an ID made from the archive.
func (f *fakeDocker) ImageImport(_ context.Context, r io.Reader, ref string, changes []string) error {
	data, err := io.ReadAll(r)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.imports = append(f.imports, ref+" "+strings.Join(changes, " "))
	if err != nil {
		return err
	}
	if f.importErr != nil {
		return f.importErr
	}
	f.imported = data
	sum := sha256.Sum256(data)
	f.relayImages[ref] = "sha256:" + hex.EncodeToString(sum[:])
	return nil
}

func (f *fakeDocker) ComposeUp(_ context.Context, project, file string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ups++
	f.upFiles = append(f.upFiles, project+" "+file)
	f.seq = append(f.seq, "up")
	if f.upErr == nil {
		clear(f.stopped)
	}
	if f.afterUp != nil {
		f.afterUp()
	}
	return f.upErr
}

// ComposePS reports a container for each service of file: the module's
// with psState, db with dbState and dbHealth.
func (f *fakeDocker) ComposePS(_ context.Context, project, file string) ([]Container, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.psCalls++
	time.Sleep(f.psDelay)
	if f.psErr != nil {
		return nil, f.psErr
	}
	var cf struct {
		Services map[string]struct {
			Image string `json:"image"`
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("fake ps: %w", err)
	}
	if err := json.Unmarshal(data, &cf); err != nil {
		return nil, fmt.Errorf("fake ps: %w", err)
	}
	var cs []Container
	for s := range cf.Services {
		c := Container{Name: project + "-" + s + "-1", Service: s, State: f.psState}
		if st, ok := f.serviceStates[s]; ok {
			c.State = st
		}
		if st, ok := f.imageStates[cf.Services[s].Image]; ok && s != dbService && s != relayService {
			c.State = st
		}
		if f.stopped[s] {
			c.State = "exited"
			if f.lag[s] > 0 {
				f.lag[s]--
				c.State = "running"
			}
		}
		if s == dbService {
			c.State, c.Health = cmp.Or(f.dbStates[project], f.dbState, "running"), cmp.Or(f.dbHealth, "healthy")
		}
		if c.State != "" {
			cs = append(cs, c)
		}
	}
	return cs, nil
}

func (f *fakeDocker) RestartCount(context.Context, string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.restartCalls++
	if len(f.restarts) == 0 {
		return 0, nil
	}
	n := f.restarts[0]
	if len(f.restarts) > 1 {
		f.restarts = f.restarts[1:]
	}
	return n, nil
}

func (f *fakeDocker) ComposeStop(_ context.Context, project, file string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "stop "+project+" "+file)
	f.seq = append(f.seq, "stop")
	return f.stopErr
}

func (f *fakeDocker) ComposeDown(_ context.Context, project, file string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "down "+project+" "+file)
	f.seq = append(f.seq, "down")
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("fake down: %w", err)
	}
	f.downFiles = append(f.downFiles, string(data))
	if f.afterDown != nil {
		f.afterDown(file)
	}
	return f.downErr
}

func (f *fakeDocker) VolumeRemove(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "volume rm "+name)
	f.seq = append(f.seq, "volume rm "+name)
	if err := cmp.Or(f.volumeErrs[name], f.volumeErr); err != nil {
		return err
	}
	delete(f.volumes, name)
	if f.afterVolumeRemove != nil {
		f.afterVolumeRemove()
	}
	return nil
}

func (f *fakeDocker) ComposeProject(_ context.Context, kind, name string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objectCalls = append(f.objectCalls, kind+" "+name)
	if f.objectErr != nil {
		return "", false, f.objectErr
	}
	if p, ok := f.objects[kind+" "+name]; ok {
		return p, true, nil
	}
	if kind == kindVolume && f.volumes[name] {
		id, ok := strings.CutPrefix(name, "vos-db-")
		if !ok {
			id = strings.TrimSuffix(strings.TrimPrefix(name, "vos-mod-"), "-data")
		}
		return Project(id), true, nil
	}
	return "", false, nil
}

func (f *fakeDocker) Exec(_ context.Context, container string, env []string, stdin io.Reader, stdout io.Writer, _ time.Duration, args ...string) error {
	f.mu.Lock()
	f.execs = append(f.execs, container+" "+strings.Join(args, " "))
	f.execEnv = append(f.execEnv, env)
	fn := f.exec
	f.mu.Unlock()
	if fn != nil {
		return fn(container, stdin, stdout, args)
	}
	switch {
	case args[0] == "pg_dump":
		_, err := io.WriteString(stdout, fakeDump)
		return err
	case stdin != nil:
		data, err := io.ReadAll(stdin)
		f.mu.Lock()
		f.restored = data
		f.mu.Unlock()
		return err
	}
	return nil
}

func (f *fakeDocker) ComposeStopService(_ context.Context, project, file, service string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "stop "+project+" "+file+" "+service)
	f.seq = append(f.seq, "stop "+service)
	if f.stopErr == nil && !f.stopIgnored {
		if f.stopped == nil {
			f.stopped = map[string]bool{}
		}
		if f.lag == nil {
			f.lag = map[string]int{}
		}
		if !f.stopped[service] {
			f.lag[service] = f.stopLag
		}
		f.stopped[service] = true
	}
	return f.stopErr
}

// ComposeCreate turns services without a container into created ones.
func (f *fakeDocker) ComposeCreate(_ context.Context, _, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq = append(f.seq, "create")
	if f.createErr != nil {
		return f.createErr
	}
	if f.psState == "" {
		f.psState = "created"
	}
	for s, st := range f.serviceStates {
		if st == "" {
			f.serviceStates[s] = "created"
		}
	}
	return nil
}

func (f *fakeDocker) CopyFrom(ctx context.Context, container, path string, w io.Writer, _ time.Duration) error {
	f.mu.Lock()
	f.seq = append(f.seq, "cp from "+container+" "+path)
	fn, data := f.copyFrom, f.volumeTar
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, w)
	}
	_, err := w.Write(data)
	return err
}

func (f *fakeDocker) CopyTo(ctx context.Context, container, path string, r io.Reader, _ time.Duration) error {
	f.mu.Lock()
	f.seq = append(f.seq, "cp to "+container+" "+path)
	fn := f.copyTo
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, r)
	}
	data, err := io.ReadAll(r)
	f.mu.Lock()
	f.copied = data
	f.mu.Unlock()
	return err
}

func (f *fakeDocker) ComposeUpService(_ context.Context, project, file, service string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "up "+project+" "+file+" "+service)
	f.seq = append(f.seq, "up "+service)
	if f.upErr == nil {
		delete(f.stopped, service)
	}
	if f.afterUp != nil {
		f.afterUp()
	}
	return f.upErr
}

func (f *fakeDocker) Stats(_ context.Context, names []string) (map[string]Usage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statsCalls = append(f.statsCalls, slices.Clone(names))
	if f.statsErr != nil {
		return nil, f.statsErr
	}
	out := map[string]Usage{}
	for _, n := range names {
		u, ok := f.stats[n]
		if !ok {
			mem, cpu := int64(64<<20), 1.5
			u = Usage{MemoryBytes: &mem, CPUPercent: &cpu}
		}
		out[n] = u
	}
	return out, nil
}

type result struct {
	code           int
	stdout, stderr string
}

func runMain(t *testing.T, d Docker, args ...string) result {
	t.Helper()
	return runMainWithInput(t, d, "", false, args...)
}

// runMainWithInput runs Main with stdin and, if interactive, as if stdin were a terminal.
func runMainWithInput(t *testing.T, d Docker, stdin string, interactive bool, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Main(context.Background(), args, Env{
		Docker:       d,
		Stdout:       &stdout,
		Stderr:       &stderr,
		Stdin:        strings.NewReader(stdin),
		Interactive:  interactive,
		Getenv:       func(string) string { return "" },
		Now:          func() time.Time { return time.Date(2026, 10, 23, 12, 0, 0, 0, time.FixedZone("CEST", 2*3600)) },
		WaitTimeout:  200 * time.Millisecond,
		PollInterval: 10 * time.Millisecond,
		SettleTime:   20 * time.Millisecond,
		Executable:   fakeExecutable(t),
	})
	return result{code, stdout.String(), stderr.String()}
}

// privateDir is a state directory that passes the checks of
// ensurePrivateDir; t.TempDir alone is created with mode 0777 minus umask.
func privateDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeManifest(t *testing.T, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "module.json")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func withVersion(raw []byte, v string) []byte {
	return []byte(strings.Replace(string(raw), `"2026.10.0"`, `"`+v+`"`, 1))
}

func TestInstallSuccess(t *testing.T) {
	dir := privateDir(t)
	path := writeManifest(t, imkerei(t))
	d := newFake()
	r := runMain(t, d, "install", "--manifest", path, "--dir", dir)
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if len(d.pulls) != 1 || d.pulls[0] != "ghcr.io/vereinos/vereinos-imkerei:2026.10.0" {
		t.Fatalf("pulls: %v", d.pulls)
	}
	mdir := filepath.Join(dir, "modules", "imkerei")
	if want := "vos-imkerei " + filepath.Join(mdir, "compose.json"); d.ups != 1 || d.upFiles[0] != want {
		t.Fatalf("compose up: %d %v, want %q", d.ups, d.upFiles, want)
	}
	var st State
	data, err := os.ReadFile(filepath.Join(mdir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	want := State{ID: "imkerei", Version: "2026.10.0", Image: "ghcr.io/vereinos/vereinos-imkerei@" + testDigest,
		Digest: testDigest, InstalledAt: time.Date(2026, 10, 23, 10, 0, 0, 0, time.UTC), Origin: OriginManual}
	if st != want {
		t.Fatalf("state: %+v", st)
	}
	if !strings.Contains(string(data), `"installed_at": "2026-10-23T10:00:00Z"`) {
		t.Fatalf("installed_at not RFC 3339 UTC: %s", data)
	}
	compose, err := os.ReadFile(filepath.Join(mdir, "compose.json"))
	if err != nil || !strings.Contains(string(compose), "@"+testDigest) {
		t.Fatalf("compose.json: %v %s", err, compose)
	}
	stored, err := os.ReadFile(filepath.Join(mdir, "module.json"))
	if err != nil || !bytes.Equal(stored, imkerei(t)) {
		t.Fatalf("module.json not copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock left behind: %v", err)
	}
	if r.stdout != "Module imkerei 2026.10.0 is running.\n" {
		t.Fatalf("stdout: %q", r.stdout)
	}
	if strings.Contains(r.stderr, "oidc-client") {
		t.Fatalf("OIDC hint for a module without ingress: %s", r.stderr)
	}
	if runtime.GOOS != "windows" {
		for _, name := range []string{"state.json", "compose.json", "module.json"} {
			fi, err := os.Stat(filepath.Join(mdir, name))
			if err != nil || fi.Mode().Perm() != 0o600 {
				t.Errorf("%s: mode %v, %v; want 0600", name, fi.Mode().Perm(), err)
			}
		}
		for _, p := range []string{mdir, filepath.Join(dir, "modules")} {
			fi, err := os.Stat(p)
			if err != nil || fi.Mode().Perm() != 0o700 {
				t.Errorf("%s: mode %v, %v; want 0700", p, fi.Mode().Perm(), err)
			}
		}
	}
}

func TestInstallFailures(t *testing.T) {
	timeout := fmt.Errorf("docker compose up: no answer within 2m0s: %w", context.DeadlineExceeded)
	cases := []struct {
		name     string
		manifest []byte
		args     []string
		setup    func(*fakeDocker)
		code     int
		wantUp   bool
		wantErr  string
	}{
		{name: "rootful without allow", setup: func(d *fakeDocker) { d.info.SecurityOptions = []string{"name=seccomp,profile=builtin"} },
			code: 2, wantErr: "rootless"},
		{name: "digest mismatch", args: []string{"--digest", otherDigest}, code: 2, wantErr: "expected " + otherDigest},
		{name: "malformed digest", args: []string{"--digest", "sha256:xyz"}, code: 2, wantErr: "--digest"},
		{name: "postgres, reserved name", manifest: []byte(strings.ReplaceAll(string(imkereiPG(t)), "imkerei", "pg-x")), code: 2, wantErr: "cannot be the name of a PostgreSQL role"},
		{name: "invalid manifest", manifest: []byte(`{"id": "X"}`), code: 2, wantErr: "manifest"},
		{name: "image with tag", manifest: []byte(strings.Replace(string(imkerei(t)), `vereinos-imkerei"`, `vereinos-imkerei:latest"`, 1)), code: 2, wantErr: "tag"},
		{name: "image looks like an option", manifest: []byte(strings.Replace(string(imkerei(t)), `"ghcr.io/vereinos/vereinos-imkerei"`, `"--format={{.}}"`, 1)), code: 2, wantErr: "image \"--format"},
		{name: "docker info fails", setup: func(d *fakeDocker) { d.infoErr = errors.New("docker info: exit status 1: cannot connect") }, code: 1, wantErr: "cannot connect"},
		{name: "docker missing", setup: func(d *fakeDocker) {
			d.infoErr = errors.New(`docker info: exec: "docker": executable file not found in $PATH`)
		}, code: 1, wantErr: "Is Docker installed and running? DOCKER_HOST"},
		{name: "pull fails", setup: func(d *fakeDocker) { d.pullErr = errors.New("docker pull: manifest unknown") }, code: 1, wantErr: "manifest unknown"},
		{name: "compose up times out", setup: func(d *fakeDocker) { d.upErr = timeout }, code: 1, wantUp: true, wantErr: "no answer"},
		{name: "container not running", setup: func(d *fakeDocker) { d.psState = "restarting" }, code: 1, wantUp: true, wantErr: "docker compose -p vos-imkerei -f "},
		{name: "compose ps fails", setup: func(d *fakeDocker) { d.psErr = errors.New("docker compose ps: boom") }, code: 1, wantUp: true, wantErr: "boom"},
		{name: "unknown flag", args: []string{"--privileged"}, code: 2, wantErr: "flag"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := privateDir(t)
			raw := tc.manifest
			if raw == nil {
				raw = imkerei(t)
			}
			d := newFake()
			if tc.setup != nil {
				tc.setup(d)
			}
			args := append([]string{"install", "--manifest", writeManifest(t, raw), "--dir", dir}, tc.args...)
			r := runMain(t, d, args...)
			if r.code != tc.code || !strings.Contains(r.stderr, tc.wantErr) {
				t.Fatalf("exit %d (want %d), stderr %q (want %q)", r.code, tc.code, r.stderr, tc.wantErr)
			}
			if (d.ups > 0) != tc.wantUp {
				t.Fatalf("compose up called %d times", d.ups)
			}
			if _, err := os.Stat(filepath.Join(dir, "modules", "imkerei", "state.json")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("state.json written: %v", err)
			}
			if _, err := os.Stat(filepath.Join(dir, "lock")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("lock left behind: %v", err)
			}
		})
	}
}

func TestInstallRootfulAllowed(t *testing.T) {
	d := newFake()
	d.info.SecurityOptions = nil
	r := runMain(t, d, "install", "--manifest", writeManifest(t, imkerei(t)), "--dir", privateDir(t), "--allow-rootful")
	if r.code != 0 || d.ups != 1 || !strings.Contains(r.stderr, "level=WARN") || !strings.Contains(r.stderr, "root") {
		t.Fatalf("exit %d, ups %d, stderr %s", r.code, d.ups, r.stderr)
	}
}

func TestInstallNoPullUsesImageID(t *testing.T) {
	dir := privateDir(t)
	d := newFake()
	d.image = Image{ID: otherDigest}
	r := runMain(t, d, "install", "--manifest", writeManifest(t, imkerei(t)), "--dir", dir, "--no-pull", "--digest", otherDigest)
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if len(d.pulls) != 0 {
		t.Fatalf("pulled despite --no-pull: %v", d.pulls)
	}
	st, err := readState(filepath.Join(dir, "modules", "imkerei"))
	if err != nil || st.Image != otherDigest || st.Digest != otherDigest {
		t.Fatalf("state %+v, %v", st, err)
	}
}

func TestInstallEgressWarns(t *testing.T) {
	raw := []byte(strings.Replace(string(imkerei(t)), `"egress": false`, `"egress": true`, 1))
	r := runMain(t, newFake(), "install", "--manifest", writeManifest(t, raw), "--dir", privateDir(t))
	if r.code != 0 || !strings.Contains(r.stderr, "egress") {
		t.Fatalf("exit %d, stderr %s", r.code, r.stderr)
	}
}

func TestInstallTwice(t *testing.T) {
	dir := privateDir(t)
	path := writeManifest(t, imkerei(t))
	d := newFake()
	if r := runMain(t, d, "install", "--manifest", path, "--dir", dir); r.code != 0 {
		t.Fatalf("first: %d %s", r.code, r.stderr)
	}
	statePath := filepath.Join(dir, "modules", "imkerei", "state.json")
	before, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}

	r := runMain(t, d, "install", "--manifest", path, "--dir", dir)
	if r.code != 0 || d.ups != 2 {
		t.Fatalf("same version: exit %d, ups %d, %s", r.code, d.ups, r.stderr)
	}
	after, _ := os.ReadFile(statePath)
	if !bytes.Equal(before, after) {
		t.Fatalf("state changed on reinstall:\n%s\n%s", before, after)
	}

	r = runMain(t, d, "install", "--manifest", writeManifest(t, withVersion(imkerei(t), "2026.11.0")), "--dir", dir)
	if r.code != 2 || d.ups != 2 || !strings.Contains(r.stderr, "would be an update, which install does not do: vos-supervisor update imkerei") {
		t.Fatalf("other version: exit %d, ups %d, %s", r.code, d.ups, r.stderr)
	}
	after, _ = os.ReadFile(statePath)
	if !bytes.Equal(before, after) {
		t.Fatal("state changed by refused update")
	}

	d.image.RepoDigests = []string{"ghcr.io/vereinos/vereinos-imkerei@" + otherDigest}
	r = runMain(t, d, "install", "--manifest", path, "--dir", dir)
	if r.code != 2 || d.ups != 2 || !strings.Contains(r.stderr, "changed image") {
		t.Fatalf("moved tag: exit %d, ups %d, %s", r.code, d.ups, r.stderr)
	}
}

func TestInstallLocked(t *testing.T) {
	dir := privateDir(t)
	lockFile := filepath.Join(dir, "lock")
	if err := os.WriteFile(lockFile, []byte("123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := newFake()
	r := runMain(t, d, "install", "--manifest", writeManifest(t, imkerei(t)), "--dir", dir)
	if r.code != 1 || !strings.Contains(r.stderr, lockFile) || d.ups != 0 {
		t.Fatalf("exit %d, ups %d, stderr %s", r.code, d.ups, r.stderr)
	}
	if data, err := os.ReadFile(lockFile); err != nil || string(data) != "123\n" {
		t.Fatalf("lock file touched: %q %v", data, err)
	}
}

func TestList(t *testing.T) {
	dir := privateDir(t)
	d := newFake()
	if r := runMain(t, d, "list", "--dir", dir); r.code != 0 || !strings.Contains(r.stdout, "no modules installed; install one with: vos-supervisor install --manifest") {
		t.Fatalf("empty: %d %q %s", r.code, r.stdout, r.stderr)
	}
	if r := runMain(t, d, "install", "--manifest", writeManifest(t, imkerei(t)), "--dir", dir); r.code != 0 {
		t.Fatalf("install: %d %s", r.code, r.stderr)
	}
	// A module directory without state.json (failed first install) is not listed.
	if err := os.MkdirAll(filepath.Join(dir, "modules", "kaputt"), 0o700); err != nil {
		t.Fatal(err)
	}
	d.psState = "exited"
	r := runMain(t, d, "list", "--dir", dir)
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if len(lines) != 2 || strings.Fields(lines[0])[0] != "ID" {
		t.Fatalf("output:\n%s", r.stdout)
	}
	if got := strings.Fields(lines[1]); len(got) != 4 || got[0] != "imkerei" || got[1] != "2026.10.0" || got[2] != testDigest || got[3] != "exited" {
		t.Fatalf("row: %v", got)
	}

	d.psErr = errors.New("cannot connect")
	r = runMain(t, d, "list", "--dir", dir)
	if r.code != 1 || !strings.Contains(r.stdout, "unknown") || !strings.Contains(r.stderr, "cannot connect") {
		t.Fatalf("docker down: %d %q %s", r.code, r.stdout, r.stderr)
	}
}

func TestListUsesEnvDir(t *testing.T) {
	dir := privateDir(t)
	d := newFake()
	if r := runMain(t, d, "install", "--manifest", writeManifest(t, imkerei(t)), "--dir", dir); r.code != 0 {
		t.Fatal(r.stderr)
	}
	var stdout bytes.Buffer
	code := Main(context.Background(), []string{"list"}, Env{Docker: d, Stdout: &stdout, Stderr: &bytes.Buffer{},
		Getenv: func(k string) string {
			if k == "VOS_SUPERVISOR_DIR" {
				return dir
			}
			return ""
		}})
	if code != 0 || !strings.Contains(stdout.String(), "imkerei") {
		t.Fatalf("exit %d: %s", code, stdout.String())
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"remove"}, {"install"}, {"list", "extra"}} {
		if r := runMain(t, newFake(), args...); r.code != 2 {
			t.Errorf("%v: exit %d", args, r.code)
		}
	}
	r := runMain(t, newFake(), "install", "-h")
	if r.code != 0 || !strings.Contains(r.stderr, "vos-supervisor install") {
		t.Errorf("help: %d %s", r.code, r.stderr)
	}
	for _, f := range []string{"--manifest <file>  the", "--digest sha256:…  refuse", "--no-pull  ", "--allow-rootful    accept", "--dir <dir>  "} {
		if !strings.Contains(r.stderr, f) {
			t.Errorf("help lacks the description of %q:\n%s", f, r.stderr)
		}
	}
}

// The help and unknown-command rule shared with vos-core and vos.
func TestHelpAndUnknownCommands(t *testing.T) {
	cases := []struct {
		args []string
		code int
		want string
	}{
		{[]string{"--help"}, 0, "vos-supervisor – runs"},
		{[]string{"-h"}, 0, "vos-supervisor – runs"},
		{[]string{"help"}, 0, "vos-supervisor – runs"},
		{[]string{"bakup"}, 2, "vos-supervisor: unknown command \"bakup\"\n\nvos-supervisor – runs"},
		{[]string{"help", "install"}, 2, "unknown command \"help\""},
		// A bare help after a command is its argument, not a help request.
		{[]string{"list", "help"}, 2, "list: unexpected argument \"help\""},
		{nil, 2, "vos-supervisor – runs"},
	}
	for _, cmd := range commands {
		for _, h := range []string{"--help", "-h"} {
			cases = append(cases, struct {
				args []string
				code int
				want string
			}{[]string{cmd, h}, 0, "vos-supervisor"})
		}
	}
	for _, tc := range cases {
		r := runMain(t, newFake(), tc.args...)
		if r.code != tc.code || !strings.Contains(r.stderr, tc.want) || r.stdout != "" {
			t.Errorf("%v = %+v, want exit %d with %q on stderr", tc.args, r, tc.code, tc.want)
		}
		if strings.Contains(r.stderr, "unknown command") != strings.Contains(tc.want, "unknown command") {
			t.Errorf("%v: stderr %q", tc.args, r.stderr)
		}
	}
}

// A module may have the ID help: stop, start and remove act on it instead of
// showing the usage.
func TestModuleNamedHelp(t *testing.T) {
	dir := privateDir(t)
	d := newFake()
	manifest := strings.NewReplacer(`"id": "imkerei"`, `"id": "help"`, `"imkerei.`, `"help.`).Replace(string(imkerei(t)))
	if r := runMain(t, d, "install", "--manifest", writeManifest(t, []byte(manifest)), "--dir", dir); r.code != 0 {
		t.Fatalf("install: %d %s", r.code, r.stderr)
	}
	run := func(args ...string) result {
		var stdout, stderr bytes.Buffer
		code := Main(context.Background(), args, Env{Docker: d, Stdout: &stdout, Stderr: &stderr,
			Getenv: func(k string) string {
				if k == "VOS_SUPERVISOR_DIR" {
					return dir
				}
				return ""
			},
			WaitTimeout: 200 * time.Millisecond, PollInterval: 10 * time.Millisecond, Executable: fakeExecutable(t)})
		return result{code, stdout.String(), stderr.String()}
	}
	compose := filepath.Join(dir, "modules", "help", "compose.json")
	for _, tc := range []struct {
		cmd, stdout, call string
	}{
		{"stop", "Module help is stopped.\n", "stop vos-help " + compose},
		{"start", "Module help 2026.10.0 is running.\n", ""},
		{"remove", "Module help removed;", "down "},
	} {
		d.calls, d.ups = nil, 0
		r := run(tc.cmd, "help")
		if r.code != 0 || !strings.HasPrefix(r.stdout, tc.stdout) || strings.Contains(r.stderr, "vos-supervisor – runs") {
			t.Fatalf("%s help: exit %d, stdout %q, stderr %q", tc.cmd, r.code, r.stdout, r.stderr)
		}
		if tc.call == "" && d.ups != 1 || tc.call != "" && (len(d.calls) != 1 || !strings.HasPrefix(d.calls[0], tc.call)) {
			t.Fatalf("%s help: calls %v, ups %d", tc.cmd, d.calls, d.ups)
		}
	}
	if exists(filepath.Join(dir, "modules", "help", "state.json")) {
		t.Fatal("remove help kept the module")
	}
}

func TestStateDirRefused(t *testing.T) {
	install := func(t *testing.T, dir string) result {
		t.Helper()
		d := newFake()
		r := runMain(t, d, "install", "--manifest", writeManifest(t, imkerei(t)), "--dir", dir)
		if d.ups != 0 {
			t.Fatalf("compose up called despite refused state directory")
		}
		return r
	}
	t.Run("file", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "state")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if r := install(t, file); r.code != 2 || !strings.Contains(r.stderr, "must be a directory") {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
	})
	t.Run("symlink", func(t *testing.T) {
		base := t.TempDir()
		target := filepath.Join(base, "real")
		if err := os.Mkdir(target, 0o700); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(base, "link")
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("cannot create a symlink here: %v", err)
		}
		if r := install(t, link); r.code != 2 || !strings.Contains(r.stderr, "not a symlink") {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
	})
	t.Run("planted module directory", func(t *testing.T) {
		dir := privateDir(t)
		target := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "modules"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, "modules", "imkerei")); err != nil {
			t.Skipf("cannot create a symlink here: %v", err)
		}
		if r := install(t, dir); r.code != 2 || !strings.Contains(r.stderr, "not a symlink") {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
		if _, err := os.Stat(filepath.Join(dir, "lock")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("lock left behind: %v", err)
		}
	})
	if runtime.GOOS == "windows" {
		return
	}
	t.Run("group writable", func(t *testing.T) {
		dir := privateDir(t)
		if err := os.Chmod(dir, 0o770); err != nil {
			t.Fatal(err)
		}
		if r := install(t, dir); r.code != 2 || !strings.Contains(r.stderr, "chmod 700") {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
	})
	t.Run("other owner", func(t *testing.T) {
		err := checkPrivateDir(t.TempDir(), os.Getuid()+1)
		var ue *usageError
		if !errors.As(err, &ue) || !strings.Contains(err.Error(), "belongs to user") {
			t.Fatalf("err: %v", err)
		}
	})
}

func TestPin(t *testing.T) {
	cases := []struct {
		repo    string
		img     Image
		ref, dg string
	}{
		{"codeberg.org/x/y", Image{ID: otherDigest, RepoDigests: []string{"other.org/z@" + otherDigest, "codeberg.org/x/y@" + testDigest}}, "codeberg.org/x/y@" + testDigest, testDigest},
		{"busybox", Image{ID: otherDigest, RepoDigests: []string{"docker.io/library/busybox@" + testDigest}}, "busybox@" + testDigest, testDigest},
		{"codeberg.org/x/y", Image{ID: otherDigest, RepoDigests: []string{"other.org/z@" + testDigest}}, otherDigest, otherDigest},
		{"local/y", Image{ID: otherDigest}, otherDigest, otherDigest},
	}
	for _, tc := range cases {
		ref, dg, err := pin(tc.repo, tc.img)
		if err != nil || ref != tc.ref || dg != tc.dg {
			t.Errorf("pin(%q): %q %q %v; want %q %q", tc.repo, ref, dg, err, tc.ref, tc.dg)
		}
	}
	if _, _, err := pin("x", Image{ID: "abc"}); err == nil {
		t.Error("want error without digest and ID")
	}
}

func TestRootless(t *testing.T) {
	cases := map[string]bool{
		"name=seccomp,profile=builtin|name=rootless|name=cgroupns": true,
		"name=seccomp,profile=default,name=rootless":               true,
		"name=seccomp,profile=builtin|name=cgroupns":               false,
		"": false,
	}
	for opts, want := range cases {
		info := Info{SecurityOptions: strings.Split(opts, "|")}
		if info.Rootless() != want {
			t.Errorf("%q: rootless %v", opts, !want)
		}
	}
}

func TestParseComposePS(t *testing.T) {
	ndjson := `{"Name":"a","Service":"s","State":"running"}
{"Name":"b","Service":"s","State":"exited"}
`
	array := `[{"Name":"a","Service":"s","State":"running"},{"Name":"b","Service":"s","State":"exited"}]`
	for _, in := range []string{ndjson, array} {
		cs, err := parseComposePS([]byte(in))
		if err != nil || len(cs) != 2 || cs[0].State != "running" || cs[1].Name != "b" {
			t.Errorf("%q: %+v %v", in, cs, err)
		}
	}
	if cs, err := parseComposePS([]byte("\n")); err != nil || len(cs) != 0 {
		t.Errorf("empty: %+v %v", cs, err)
	}
	if _, err := parseComposePS([]byte("{")); err == nil {
		t.Error("want error for broken output")
	}
}

// fakeELF writes a minimal ELF file: without program headers (static) or
// with a PT_INTERP header (dynamically linked).
func fakeELF(t *testing.T, interp bool) string {
	t.Helper()
	var buf bytes.Buffer
	h := elf.Header64{Type: uint16(elf.ET_EXEC), Machine: uint16(elf.EM_X86_64), Version: uint32(elf.EV_CURRENT), Ehsize: 64}
	copy(h.Ident[:], elf.ELFMAG)
	h.Ident[elf.EI_CLASS], h.Ident[elf.EI_DATA], h.Ident[elf.EI_VERSION] = byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB), byte(elf.EV_CURRENT)
	if interp {
		h.Phoff, h.Phentsize, h.Phnum = 64, 56, 1
	}
	if err := binary.Write(&buf, binary.LittleEndian, h); err != nil {
		t.Fatal(err)
	}
	if interp {
		if err := binary.Write(&buf, binary.LittleEndian, elf.Prog64{Type: uint32(elf.PT_INTERP), Off: 120}); err != nil {
			t.Fatal(err)
		}
	}
	buf.WriteString("the relay binary of the test")
	path := filepath.Join(t.TempDir(), "vos-supervisor")
	if err := os.WriteFile(path, buf.Bytes(), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// fakeExecutable returns an Env.Executable with a static fakeELF.
func fakeExecutable(t *testing.T) func() (string, error) {
	path := fakeELF(t, false)
	return func() (string, error) { return path, nil }
}
