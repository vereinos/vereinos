// Package supervisor installs and starts modules as hardened containers,
// one Docker Compose project per module. It is the only part of VereinOS
// that talks to Docker (docs/architektur.md, section 2) and keeps its state
// in its own directory, never in the core database.
package supervisor

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

const (
	exitOK      = 0
	exitRuntime = 1
	exitUsage   = 2

	// DefaultDir is the state directory unless --dir or VOS_SUPERVISOR_DIR say otherwise.
	DefaultDir = "/var/lib/vereinos-supervisor"

	defaultWait = 30 * time.Second
	defaultPoll = 500 * time.Millisecond
)

const usage = `vos-supervisor – runs VereinOS modules as containers

  vos-supervisor install --manifest <module.json> [--digest sha256:…]
                         [--no-pull] [--allow-rootful] [--dir <dir>]
      Pulls the module's image, pins it to its digest, writes a hardened
      Compose file and starts the container.
  vos-supervisor list [--dir <dir>]
      Shows the installed modules and the state of their containers.

Flags:
  --manifest <file>  the module manifest (module.json) to install
  --digest sha256:…  refuse the image unless it has exactly this digest
  --no-pull          use the image already present locally, do not pull
  --allow-rootful    accept a Docker daemon running as root (development only)
  --dir <dir>        state directory (or VOS_SUPERVISOR_DIR), default
                     /var/lib/vereinos-supervisor; must belong to you, mode 0700

Docker is called through the docker CLI; DOCKER_HOST selects the daemon
(e.g. the rootless socket). See docs/supervisor.md.

Exit codes: 0 success, 1 Docker or runtime error, 2 wrong usage, invalid
manifest or configuration.
`

// Env is what a command needs from its surroundings.
type Env struct {
	Docker Docker
	Stdout io.Writer
	Stderr io.Writer
	Getenv func(string) string
	Now    func() time.Time
	// WaitTimeout is how long install waits for the container to run;
	// zero means 30 seconds. PollInterval is the pause between checks.
	WaitTimeout  time.Duration
	PollInterval time.Duration
}

// usageError marks a wrong call, an invalid manifest or configuration (exit 2).
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usagef(format string, args ...any) error {
	return &usageError{msg: fmt.Sprintf(format, args...)}
}

// Main runs one vos-supervisor command and returns the exit code.
func Main(ctx context.Context, args []string, env Env) int {
	if env.Getenv == nil {
		env.Getenv = os.Getenv
	}
	if env.Now == nil {
		env.Now = time.Now
	}
	log := slog.New(slog.NewTextHandler(env.Stderr, nil))
	var err error
	switch {
	case len(args) >= 1 && args[0] == "install":
		err = install(ctx, args[1:], env, log)
	case len(args) >= 1 && args[0] == "list":
		err = list(ctx, args[1:], env, log)
	default:
		fmt.Fprint(env.Stderr, usage)
		return exitUsage
	}
	var ue *usageError
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(env.Stderr, usage)
		return exitOK
	case errors.As(err, &ue):
		fmt.Fprintf(env.Stderr, "vos-supervisor: %s\n", err)
		return exitUsage
	default:
		fmt.Fprintf(env.Stderr, "vos-supervisor: %s\n", err)
		return exitRuntime
	}
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return usagef("%s: %v", fs.Name(), err)
	}
	if fs.NArg() > 0 {
		return usagef("%s: unexpected argument %q", fs.Name(), fs.Arg(0))
	}
	return nil
}

func stateDir(flagDir string, env Env) (string, error) {
	dir := flagDir
	if dir == "" {
		dir = env.Getenv("VOS_SUPERVISOR_DIR")
	}
	if dir == "" {
		dir = DefaultDir
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", usagef("--dir %q: %v", dir, err)
	}
	return abs, nil
}

type installOptions struct {
	manifest     string
	digest       string
	noPull       bool
	allowRootful bool
	dir          string
}

func install(ctx context.Context, args []string, env Env, log *slog.Logger) (err error) {
	var o installOptions
	fs := newFlags("install")
	fs.StringVar(&o.manifest, "manifest", "", "path of the module manifest (module.json)")
	fs.StringVar(&o.digest, "digest", "", "expected image digest (sha256:…)")
	fs.BoolVar(&o.noPull, "no-pull", false, "use the local image, do not pull")
	fs.BoolVar(&o.allowRootful, "allow-rootful", false, "accept a Docker daemon running as root (development only)")
	fs.StringVar(&o.dir, "dir", "", "state directory")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if o.manifest == "" {
		return usagef("install: --manifest is required")
	}
	if o.digest != "" && !digestPattern.MatchString(o.digest) {
		return usagef("install: --digest %q: sha256:<64 hex digits> expected", o.digest)
	}
	dir, err := stateDir(o.dir, env)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(o.manifest)
	if err != nil {
		return usagef("manifest %s: %v", o.manifest, err)
	}
	m, err := manifest.Parse(raw)
	if err != nil {
		return usagef("manifest %s: %v", o.manifest, err)
	}
	// Checked here, before the lock and Docker, and again in Compose.
	if err := checkDatabase(m); err != nil {
		return err
	}

	if err := ensurePrivateDir(dir); err != nil {
		return err
	}
	unlock, err := lock(dir)
	if err != nil {
		return err
	}
	defer func() {
		if uerr := unlock(); uerr != nil {
			err = errors.Join(err, fmt.Errorf("remove lock: %w", uerr))
		}
	}()

	mdir := moduleDir(dir, m.ID)
	for _, d := range []string{modulesDir(dir), mdir} {
		if err := ensurePrivateDir(d); err != nil {
			return err
		}
	}
	prev, err := readState(mdir)
	if err != nil {
		return err
	}
	if prev != nil && prev.Version != m.Version {
		return usagef("module %s: version %s is installed; installing %s would be an update, and updating modules is not supported yet (planned in #20)", m.ID, prev.Version, m.Version)
	}

	info, err := env.Docker.Info(ctx)
	if err != nil {
		return fmt.Errorf("%w\nIs Docker installed and running? DOCKER_HOST selects the daemon, e.g. the rootless socket (docs/supervisor.md)", err)
	}
	if !info.Rootless() {
		if !o.allowRootful {
			return usagef("the Docker daemon runs as root; the supervisor needs rootless Docker (docs/supervisor.md). For development only: --allow-rootful")
		}
		log.Warn("Docker daemon runs as root; allowed by --allow-rootful, use this only for development")
	}

	ref := m.Image + ":" + m.Version
	if !o.noPull {
		log.Info("pulling image", "image", ref)
		if err := env.Docker.Pull(ctx, ref); err != nil {
			return err
		}
	}
	img, err := env.Docker.ImageInspect(ctx, ref)
	if err != nil {
		return err
	}
	pinnedRef, digest, err := pin(m.Image, img)
	if err != nil {
		return err
	}
	if o.digest != "" && o.digest != digest {
		return usagef("image %s has digest %s, expected %s", ref, digest, o.digest)
	}
	if prev != nil && prev.Digest != digest {
		return usagef("module %s %s is installed with image %s, but %s now has digest %s; a changed image is an update, and updating modules is not supported yet (planned in #20)", m.ID, m.Version, prev.Digest, ref, digest)
	}

	compose, err := Compose(m, pinnedRef)
	if err != nil {
		return err
	}
	if err := writeFileAtomic(manifestPath(dir, m.ID), raw); err != nil {
		return err
	}
	file := composePath(dir, m.ID)
	if err := writeFileAtomic(file, compose); err != nil {
		return err
	}
	if m.Egress {
		log.Warn("module may connect to the internet (egress: true)", "module", m.ID)
	}

	project := Project(m.ID)
	log.Info("starting module", "module", m.ID, "version", m.Version, "image", pinnedRef)
	if err := env.Docker.ComposeUp(ctx, project, file); err != nil {
		return err
	}
	if err := waitRunning(ctx, env, project, file); err != nil {
		return fmt.Errorf("%w; see docker compose -p %s -f %s logs", err, project, file)
	}

	st := State{ID: m.ID, Version: m.Version, Image: pinnedRef, Digest: digest, InstalledAt: env.Now().UTC().Truncate(time.Second)}
	if prev != nil {
		st.InstalledAt = prev.InstalledAt
	}
	if err := writeState(mdir, st); err != nil {
		return err
	}
	log.Info("module running", "module", m.ID, "version", m.Version, "digest", digest)
	fmt.Fprintf(env.Stdout, "Module %s %s is running.\n", m.ID, m.Version)
	if m.Ingress != nil {
		log.Info("next step: register the module for sign-in once its address is known",
			"command", "vos-core oidc-client set --manifest "+o.manifest+" --redirect-uri <url>")
	}
	return nil
}

// pin returns the reference to start (repo@sha256:… or, for an image built
// locally without a repo digest, its ID) and its digest.
func pin(repo string, img Image) (ref, digest string, err error) {
	want := normalizeRepo(repo)
	for _, rd := range img.RepoDigests {
		name, d, ok := strings.Cut(rd, "@")
		if ok && normalizeRepo(name) == want && digestPattern.MatchString(d) {
			return repo + "@" + d, d, nil
		}
	}
	if digestPattern.MatchString(img.ID) {
		return img.ID, img.ID, nil
	}
	return "", "", fmt.Errorf("image %s: neither a repo digest nor an image ID found", repo)
}

// normalizeRepo makes "busybox" and "docker.io/library/busybox" compare equal.
func normalizeRepo(name string) string {
	first, rest, ok := strings.Cut(name, "/")
	if !ok {
		return "docker.io/library/" + name
	}
	if !strings.ContainsAny(first, ".:") && first != "localhost" {
		return "docker.io/" + name
	}
	if first == "index.docker.io" {
		return "docker.io/" + rest
	}
	return name
}

func waitRunning(ctx context.Context, env Env, project, file string) error {
	timeout := orDefault(env.WaitTimeout, defaultWait)
	poll := orDefault(env.PollInterval, defaultPoll)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	last := "not created"
	for {
		cs, err := env.Docker.ComposePS(ctx, project, file)
		if err != nil && ctx.Err() == nil {
			return err
		}
		if len(cs) > 0 {
			last = cs[0].State
			if last == "running" {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("container not running after %s (state: %s)", timeout, last)
		case <-time.After(poll):
		}
	}
}

func list(ctx context.Context, args []string, env Env, log *slog.Logger) error {
	fs := newFlags("list")
	dirFlag := fs.String("dir", "", "state directory")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	dir, err := stateDir(*dirFlag, env)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(modulesDir(dir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var states []State
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		s, err := readState(filepath.Join(modulesDir(dir), e.Name()))
		if err != nil {
			return err
		}
		if s != nil {
			states = append(states, *s)
		}
	}
	if len(states) == 0 {
		fmt.Fprintln(env.Stdout, "no modules installed; install one with: vos-supervisor install --manifest <module.json>")
		return nil
	}
	var failed error
	tw := tabwriter.NewWriter(env.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tVERSION\tDIGEST\tSTATE")
	for _, s := range states {
		state := "not created"
		cs, err := env.Docker.ComposePS(ctx, Project(s.ID), composePath(dir, s.ID))
		switch {
		case err != nil:
			state = "unknown"
			log.Error("container state unknown", "module", s.ID, "err", err)
			failed = errors.New("could not read the state of every module")
		case len(cs) > 0:
			state = cs[0].State
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", s.ID, s.Version, s.Digest, state)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	return failed
}
