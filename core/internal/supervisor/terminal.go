package supervisor

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// TerminalsPath is the endpoint of the terminals of serve: a throwaway
// container per session with a BusyBox shell and vos, without network,
// Docker or data of the host (docs/supervisor.md, "Terminal").
const TerminalsPath = "/v1/terminals"

const (
	terminalRepo = "vos-terminal"
	// DefaultBusybox is the static BusyBox of the Debian package
	// busybox-static; the image gets a copy.
	DefaultBusybox = "/bin/busybox"
	// terminalAgentPath is the supervisor in the image, outside PATH.
	terminalAgentPath = "/vos-supervisor"
	terminalVosPath   = "/usr/bin/vos"
	// terminalVosSupervisor links to vos, which then offers the commands
	// of vos-supervisor that only read, through the core.
	terminalVosSupervisor = "/usr/bin/vos-supervisor"
	terminalNamePre       = "vos-term-"
	terminalUser          = "65532:65532"

	labelRole     = "org.vereinos.role"
	roleTerminal  = "terminal"
	labelTerminal = "org.vereinos.terminal"
	// labelScope marks the terminals of one test on a shared daemon.
	labelScope = "org.vereinos.terminal-scope"

	maxTerminals = 2
	// terminalStartWait is how long POST waits for pty.sock.
	terminalStartWait = 10 * time.Second
	// terminalCreateTimeout bounds POST as a whole, the import of the
	// image included.
	terminalCreateTimeout = 60 * time.Second
	// terminalMaxAge is when the sweep removes a container whose agent did
	// not end it (terminalMaxLife plus a minute).
	terminalMaxAge = terminalMaxLife + time.Minute
	terminalSweep  = time.Minute
	// terminalReadyMode takes the write permission of others (the
	// container) once pty.sock is there: the shell cannot fill /run of
	// the host or replace sockets. The group (vos-core) still creates
	// core.sock.
	terminalReadyMode = os.ModeSticky | 0o731
)

var (
	errTerminalLimit       = errors.New("too many open terminals")
	errTerminalUnavailable = errors.New("the terminal is not available")
	errTerminalTimeout     = errors.New("the terminal did not start in time")
	errTerminalNotFound    = errors.New("no such terminal")

	tidPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)
)

// TerminalContainer is one line of `docker ps` for a terminal.
type TerminalContainer struct {
	Name string
	// ID is the value of the label org.vereinos.terminal.
	ID      string
	Created time.Time
}

// terminalDocker is what the terminals need from Docker; CLI has it.
type terminalDocker interface {
	ImageInspect(ctx context.Context, ref string) (Image, error)
	ImageImport(ctx context.Context, r io.Reader, ref string, changes []string) error
	// RunContainer runs `docker run` with args.
	RunContainer(ctx context.Context, args []string) error
	// RemoveContainer runs `docker rm --force`; a missing container is
	// no error.
	RemoveContainer(ctx context.Context, name string) error
	// TerminalContainers lists all containers with every label of
	// filters (key=value).
	TerminalContainers(ctx context.Context, filters []string) ([]TerminalContainer, error)
}

// terminalSources are the files the image is made of.
type terminalSources struct{ busybox, vos, agent string }

type terminalEntry struct {
	started  time.Time
	starting bool
}

// terminalManager starts, lists and removes the terminals of serve. It
// remembers them in memory only: a new serve removes all it finds.
type terminalManager struct {
	docker terminalDocker
	// root is <run>/terminal; each terminal has <root>/<tid>.
	root       string
	busybox    string
	executable func() (string, error)
	now        func() time.Time
	log        *slog.Logger
	startWait  time.Duration
	poll       time.Duration
	// scope is an extra label value of org.vereinos.terminal-scope, for
	// tests that share a Docker daemon; empty in serve.
	scope string
	// group returns the group of a path, -1 if the system has none.
	group func(string) (int, error)

	imgMu  sync.Mutex
	imgKey string
	imgTag string
	imgID  string

	mu   sync.Mutex
	open map[string]*terminalEntry
}

func newTerminalManager(d terminalDocker, root string, env Env, log *slog.Logger) *terminalManager {
	exe := env.Executable
	if exe == nil {
		exe = os.Executable
	}
	return &terminalManager{docker: d, root: root, busybox: DefaultBusybox, executable: exe, now: env.Now, log: log,
		startWait: terminalStartWait, poll: 100 * time.Millisecond, group: pathGroup, open: map[string]*terminalEntry{}}
}

// serveTerminalRoot is <run>/terminal of serve: next to its socket.
func serveTerminalRoot(socket string) string { return filepath.Join(filepath.Dir(socket), "terminal") }

func terminalName(tid string) string { return terminalNamePre + tid }

// terminalRunArgs are the arguments of `docker run` for terminal tid:
// fixed hardening, exactly one mount, no option from a request.
func terminalRunArgs(tid, image, dir, scope string) []string {
	args := []string{
		"--rm", "-d", "--name", terminalName(tid),
		"--label", labelRole + "=" + roleTerminal, "--label", labelTerminal + "=" + tid,
	}
	if scope != "" {
		args = append(args, "--label", labelScope+"="+scope)
	}
	return append(args,
		"--network", "none",
		"--user", terminalUser,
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
		"--mount", "type=bind,source="+dir+",target="+terminalMount,
		"--", image,
	)
}

func (m *terminalManager) filters() []string {
	f := []string{labelRole + "=" + roleTerminal}
	if m.scope != "" {
		f = append(f, labelScope+"="+m.scope)
	}
	return f
}

// run removes the terminals a former serve left, prepares the image and
// then sweeps every minute until ctx ends.
func (m *terminalManager) run(ctx context.Context) {
	// Docker may not answer yet when serve starts: until a sweep at the
	// start succeeded, every minute tries it again.
	started := m.sweep(ctx, true)
	if _, err := m.ensureImage(ctx); err != nil {
		if errors.Is(err, errTerminalUnavailable) {
			m.log.Info("the terminal is not available", "err", err)
		} else if ctx.Err() == nil {
			m.log.Warn("preparing the terminal image failed", "err", err)
		}
	}
	t := time.NewTicker(terminalSweep)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			started = m.sweep(ctx, !started) || started
		}
	}
}

// sweep removes the containers older than terminalMaxAge, or at the start
// of serve all it does not know, and the directories without a container.
// Terminals that are starting stay. It reports whether Docker answered.
func (m *terminalManager) sweep(ctx context.Context, startup bool) bool {
	cs, err := m.docker.TerminalContainers(ctx, m.filters())
	if err != nil {
		if ctx.Err() == nil {
			m.log.Warn("listing the terminals failed", "err", err)
		}
		return false
	}
	alive := map[string]bool{}
	for _, c := range cs {
		if c.Name != terminalName(c.ID) || !tidPattern.MatchString(c.ID) {
			continue
		}
		reason := ""
		switch {
		case startup && !m.known(c.ID):
			reason = "startup"
		case m.now().Sub(c.Created) > terminalMaxAge:
			reason = "max_age"
		default:
			alive[c.ID] = true
			continue
		}
		if err := m.docker.RemoveContainer(ctx, c.Name); err != nil {
			m.log.Warn("removing a terminal failed", "terminal", c.ID, "err", err)
			alive[c.ID] = true
			continue
		}
		m.log.Info("terminal removed", "terminal", c.ID, "reason", reason)
		m.forget(c.ID)
	}
	m.mu.Lock()
	for tid, e := range m.open {
		if !e.starting && !alive[tid] {
			delete(m.open, tid)
		}
	}
	m.mu.Unlock()
	entries, err := os.ReadDir(m.root)
	if err != nil {
		return true
	}
	for _, e := range entries {
		if alive[e.Name()] || m.known(e.Name()) {
			continue
		}
		if err := m.removeDir(e.Name()); err != nil {
			m.log.Warn("removing a terminal directory failed", "err", err)
		}
	}
	return true
}

func (m *terminalManager) known(tid string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.open[tid]
	return ok
}

func (m *terminalManager) forget(tid string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.open, tid)
}

// refresh forgets the terminals whose container is gone (the agent ended
// the session and --rm removed it) and removes their directories.
func (m *terminalManager) refresh(ctx context.Context) {
	cs, err := m.docker.TerminalContainers(ctx, m.filters())
	if err != nil {
		m.log.Warn("listing the terminals failed", "err", err)
		return
	}
	alive := map[string]bool{}
	for _, c := range cs {
		alive[c.ID] = true
	}
	var gone []string
	m.mu.Lock()
	for tid, e := range m.open {
		if !e.starting && !alive[tid] {
			delete(m.open, tid)
			gone = append(gone, tid)
		}
	}
	m.mu.Unlock()
	for _, tid := range gone {
		m.log.Info("terminal ended", "terminal", tid)
		if err := m.removeDir(tid); err != nil {
			m.log.Warn("removing a terminal directory failed", "err", err)
		}
	}
}

// create starts a terminal and returns its ID once its agent listens.
func (m *terminalManager) create(ctx context.Context) (_ string, err error) {
	m.refresh(ctx)
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tid := hex.EncodeToString(b)
	m.mu.Lock()
	if len(m.open) >= maxTerminals {
		m.mu.Unlock()
		return "", errTerminalLimit
	}
	m.open[tid] = &terminalEntry{started: m.now().UTC().Truncate(time.Second), starting: true}
	m.mu.Unlock()
	defer func() {
		if err == nil {
			return
		}
		m.forget(tid)
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if rerr := m.discard(cctx, tid); rerr != nil {
			m.log.Warn("removing a terminal that did not start failed", "terminal", tid, "err", rerr)
		}
	}()

	image, err := m.ensureImage(ctx)
	if err != nil {
		return "", err
	}
	dir, err := ensureIngressDir(m.root, tid)
	if err != nil {
		return "", fmt.Errorf("terminal directory: %w", err)
	}
	if strings.ContainsAny(dir, ",=\"") {
		return "", fmt.Errorf("%w: the path %s cannot be mounted", errTerminalUnavailable, dir)
	}
	if err := m.checkGroup(dir); err != nil {
		return "", err
	}
	if err := m.docker.RunContainer(ctx, terminalRunArgs(tid, image, dir, m.scope)); err != nil {
		return "", err
	}
	if err := m.waitReady(ctx, filepath.Join(dir, PTYSocketName)); err != nil {
		return "", err
	}
	if err := os.Chmod(dir, terminalReadyMode); err != nil {
		return "", fmt.Errorf("terminal directory: %w", err)
	}
	m.mu.Lock()
	e, ok := m.open[tid]
	if ok {
		e.starting = false
	}
	m.mu.Unlock()
	if !ok {
		return "", errors.New("the terminal was removed while it started")
	}
	m.log.Info("terminal started", "terminal", tid)
	return tid, nil
}

// checkGroup requires that dir has the group of the root: vos-core creates
// core.sock in it through that group, and once the terminal runs it is
// "others" there with x only.
func (m *terminalManager) checkGroup(dir string) error {
	want, err := m.group(m.root)
	if err != nil {
		return fmt.Errorf("terminal directory: %w", err)
	}
	got, err := m.group(dir)
	if err != nil {
		return fmt.Errorf("terminal directory: %w", err)
	}
	if got != want {
		return fmt.Errorf("%w: terminal directory %s has group %d, not the group %d of %s; %s needs the setgid bit (systemd-tmpfiles --create vereinos.conf)",
			errTerminalUnavailable, dir, got, want, m.root, m.root)
	}
	return nil
}

// waitReady waits until the agent listens on path.
func (m *terminalManager) waitReady(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, m.startWait)
	defer cancel()
	for {
		if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSocket != 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return errTerminalTimeout
		case <-time.After(m.poll):
		}
	}
}

// remove ends terminal tid: its container and its directory.
func (m *terminalManager) remove(ctx context.Context, tid string) error {
	if !tidPattern.MatchString(tid) || !m.known(tid) {
		return errTerminalNotFound
	}
	if err := m.discard(ctx, tid); err != nil {
		return err
	}
	m.forget(tid)
	m.log.Info("terminal removed", "terminal", tid, "reason", "request")
	return nil
}

func (m *terminalManager) discard(ctx context.Context, tid string) error {
	if err := m.docker.RemoveContainer(ctx, terminalName(tid)); err != nil {
		return err
	}
	return m.removeDir(tid)
}

// removeDir deletes <root>/<tid> with what is in it; a missing directory
// is no error.
func (m *terminalManager) removeDir(tid string) error {
	if !tidPattern.MatchString(tid) {
		return fmt.Errorf("terminal directory %s: not a terminal", filepath.Join(m.root, tid))
	}
	path := filepath.Join(m.root, tid)
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := checkModuleIngressDir(path, fi); err != nil {
		return err
	}
	return os.RemoveAll(path)
}

// TerminalInfo is one entry of GET /v1/terminals.
type TerminalInfo struct {
	ID        string    `json:"id"`
	StartedAt time.Time `json:"started_at"`
}

func (m *terminalManager) list(ctx context.Context) []TerminalInfo {
	m.refresh(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []TerminalInfo{}
	for tid, e := range m.open {
		if !e.starting {
			out = append(out, TerminalInfo{ID: tid, StartedAt: e.started})
		}
	}
	slices.SortFunc(out, func(a, b TerminalInfo) int { return a.StartedAt.Compare(b.StartedAt) })
	return out
}

// sources finds the files of the image: BusyBox, vos next to the own
// binary, and the own binary as the agent. Each must be a static Linux
// program; otherwise the terminal is unavailable.
func (m *terminalManager) sources() (terminalSources, error) {
	agent, err := m.executable()
	if err != nil {
		return terminalSources{}, fmt.Errorf("%w: own binary: %v", errTerminalUnavailable, err)
	}
	src := terminalSources{busybox: m.busybox, vos: filepath.Join(filepath.Dir(agent), "vos"), agent: agent}
	for _, p := range []string{src.busybox, src.vos, src.agent} {
		if err := staticELF(p); err != nil {
			return terminalSources{}, fmt.Errorf("%w: %v", errTerminalUnavailable, err)
		}
	}
	return src, nil
}

// staticELF checks that path is a Linux program without a program
// interpreter, so it runs alone in the image.
func staticELF(path string) error {
	f, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf("%s is missing or not a Linux program (install busybox-static for /bin/busybox)", path)
	}
	defer f.Close()
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP {
			return fmt.Errorf("%s is linked dynamically", path)
		}
	}
	return nil
}

// sourcesKey changes whenever one of the files changes.
func sourcesKey(src terminalSources) (string, error) {
	var b strings.Builder
	for _, p := range []string{src.busybox, src.vos, src.agent} {
		fi, err := os.Stat(p)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "%s %d %d\n", p, fi.Size(), fi.ModTime().UnixNano())
	}
	return b.String(), nil
}

// ensureImage returns the ID of vos-terminal:<hash>, importing it first
// unless it exists. The hash is the SHA-256 of the archive.
func (m *terminalManager) ensureImage(ctx context.Context) (string, error) {
	src, err := m.sources()
	if err != nil {
		return "", err
	}
	key, err := sourcesKey(src)
	if err != nil {
		return "", fmt.Errorf("%w: %v", errTerminalUnavailable, err)
	}
	m.imgMu.Lock()
	defer m.imgMu.Unlock()
	if key == m.imgKey {
		if img, err := m.docker.ImageInspect(ctx, m.imgTag); err == nil && img.ID == m.imgID {
			return m.imgID, nil
		}
	}
	h := sha256.New()
	if err := writeTerminalTar(h, src); err != nil {
		return "", fmt.Errorf("terminal image: %w", err)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	tag := terminalRepo + ":" + sum[:12]
	img, err := m.docker.ImageInspect(ctx, tag)
	if err != nil || !digestPattern.MatchString(img.ID) {
		var buf bytes.Buffer
		if err := writeTerminalTar(&buf, src); err != nil {
			return "", fmt.Errorf("terminal image: %w", err)
		}
		if again := sha256.Sum256(buf.Bytes()); hex.EncodeToString(again[:]) != sum {
			return "", errors.New("terminal image: a file changed while it was read; try again")
		}
		m.log.Info("importing the terminal image", "image", tag)
		if err := m.docker.ImageImport(ctx, &buf, tag, []string{`ENTRYPOINT ["` + terminalAgentPath + `", "terminal-agent"]`}); err != nil {
			return "", fmt.Errorf("import the terminal image: %w", err)
		}
		if img, err = m.docker.ImageInspect(ctx, tag); err != nil {
			return "", err
		}
		if !digestPattern.MatchString(img.ID) {
			return "", fmt.Errorf("terminal image %s: unexpected image ID %q", tag, img.ID)
		}
	}
	m.imgKey, m.imgTag, m.imgID = key, tag, img.ID
	return img.ID, nil
}

// writeTerminalTar writes the archive of the image: the directories the
// mounts need, BusyBox with one symlink per applet of terminalApplets,
// vos with the link vos-supervisor and the agent; owned by root, with a fixed time, so the same files
// give the same bytes.
func writeTerminalTar(w io.Writer, src terminalSources) error {
	tw := tar.NewWriter(w)
	epoch := time.Unix(0, 0)
	for _, d := range []string{"bin/", "dev/", "etc/", "home/", "proc/", "run/", "run/vos-terminal/", "sys/", "tmp/", "usr/", "usr/bin/"} {
		mode := int64(0o755)
		if d == "tmp/" {
			mode = 0o1777
		}
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: d, Mode: mode, ModTime: epoch, Format: tar.FormatUSTAR}); err != nil {
			return err
		}
	}
	if err := tarFile(tw, "bin/busybox", src.busybox, epoch); err != nil {
		return err
	}
	for _, a := range terminalApplets {
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeSymlink, Name: "bin/" + a, Linkname: "busybox", Mode: 0o777, ModTime: epoch, Format: tar.FormatUSTAR}); err != nil {
			return err
		}
	}
	if err := tarFile(tw, strings.TrimPrefix(terminalVosPath, "/"), src.vos, epoch); err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeSymlink, Name: strings.TrimPrefix(terminalVosSupervisor, "/"), Linkname: filepath.Base(terminalVosPath), Mode: 0o777, ModTime: epoch, Format: tar.FormatUSTAR}); err != nil {
		return err
	}
	if err := tarFile(tw, strings.TrimPrefix(terminalAgentPath, "/"), src.agent, epoch); err != nil {
		return err
	}
	return tw.Close()
}

func tarFile(tw *tar.Writer, name, path string, at time.Time) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o755, Size: fi.Size(), ModTime: at, Format: tar.FormatUSTAR}); err != nil {
		return err
	}
	_, err = io.CopyN(tw, f, fi.Size())
	return err
}

// terminalsHandler answers /v1/terminals; m is nil when the Docker client
// cannot run terminals.
type terminalsHandler struct {
	m   *terminalManager
	log *slog.Logger
}

func (h *terminalsHandler) list(w http.ResponseWriter, r *http.Request) {
	if h.m == nil {
		writeStatusError(w, http.StatusServiceUnavailable, "terminal_unavailable")
		return
	}
	writeStatusJSON(w, http.StatusOK, struct {
		Terminals []TerminalInfo `json:"terminals"`
	}{h.m.list(r.Context())})
}

// create answers POST /v1/terminals; the body must be empty.
func (h *terminalsHandler) create(w http.ResponseWriter, r *http.Request) {
	if n, _ := io.Copy(io.Discard, io.LimitReader(r.Body, 1)); n > 0 {
		writeStatusError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if h.m == nil {
		writeStatusError(w, http.StatusServiceUnavailable, "terminal_unavailable")
		return
	}
	// Importing the image may take longer than the WriteTimeout of serve.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(terminalCreateTimeout + 5*time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), terminalCreateTimeout)
	defer cancel()
	tid, err := h.m.create(ctx)
	switch {
	case errors.Is(err, errTerminalLimit):
		writeStatusError(w, http.StatusConflict, "terminal_limit")
	case errors.Is(err, errTerminalUnavailable):
		h.log.Warn("the terminal is not available", "err", err)
		writeStatusError(w, http.StatusServiceUnavailable, "terminal_unavailable")
	case errors.Is(err, errTerminalTimeout):
		h.log.Warn("the terminal did not start in time")
		writeStatusError(w, http.StatusServiceUnavailable, "terminal_start_timeout")
	case err != nil:
		h.log.Error("starting a terminal failed", "err", err)
		writeStatusError(w, http.StatusInternalServerError, "internal")
	default:
		writeStatusJSON(w, http.StatusCreated, struct {
			ID     string `json:"id"`
			Socket string `json:"socket"`
		}{tid, "terminal/" + tid + "/" + PTYSocketName})
	}
}

// remove answers DELETE /v1/terminals/{id}.
func (h *terminalsHandler) remove(w http.ResponseWriter, r *http.Request, tid string) {
	if h.m == nil {
		writeStatusError(w, http.StatusNotFound, "not_found")
		return
	}
	err := h.m.remove(r.Context(), tid)
	switch {
	case errors.Is(err, errTerminalNotFound):
		writeStatusError(w, http.StatusNotFound, "not_found")
	case err != nil:
		h.log.Error("removing a terminal failed", "terminal", tid, "err", err)
		writeStatusError(w, http.StatusInternalServerError, "internal")
	default:
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	}
}
