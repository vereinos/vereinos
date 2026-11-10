package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Docker is everything the supervisor needs from Docker. The real
// implementation calls the docker CLI; tests use a fake.
type Docker interface {
	Info(ctx context.Context) (Info, error)
	Pull(ctx context.Context, ref string) error
	ImageInspect(ctx context.Context, ref string) (Image, error)
	// ImageImport makes the image ref from the tar archive r (docker
	// import), with Dockerfile instructions such as ENTRYPOINT in changes.
	ImageImport(ctx context.Context, r io.Reader, ref string, changes []string) error
	ComposeUp(ctx context.Context, project, file string) error
	ComposePS(ctx context.Context, project, file string) ([]Container, error)
	// RestartCount is how often Docker restarted the container (restart
	// policy) since it was created.
	RestartCount(ctx context.Context, container string) (int, error)
	ComposeStop(ctx context.Context, project, file string) error
	// ComposeDown removes all containers of project (by label, also those
	// file does not name) and the networks file uses. file is required.
	ComposeDown(ctx context.Context, project, file string) error
	// VolumeRemove deletes a volume; a volume that does not exist is no error.
	VolumeRemove(ctx context.Context, name string) error
	// ComposeProject reports whether the network or volume (kind) name
	// exists and, if so, its Compose project label ("" if it has none).
	ComposeProject(ctx context.Context, kind, name string) (project string, exists bool, err error)
	// Stats samples memory and CPU of the named running containers once,
	// keyed by container name. A container missing in the answer has no
	// usage; a value docker cannot tell is nil.
	Stats(ctx context.Context, names []string) (map[string]Usage, error)
	// Exec runs args in the running container (docker exec, with -i when
	// stdin is not nil) and writes its standard output to stdout; timeout
	// limits the call. env holds NAME=value pairs for the command: only the
	// names go into docker's arguments, the values travel in the
	// environment of the docker CLI. A failed command gives an *ExecError.
	Exec(ctx context.Context, container string, env []string, stdin io.Reader, stdout io.Writer, timeout time.Duration, args ...string) error
	// ComposeStopService stops one service of project; the others keep running.
	ComposeStopService(ctx context.Context, project, file, service string) error
	// ComposeUpService starts one service of project without its
	// dependencies (compose up -d --no-deps).
	ComposeUpService(ctx context.Context, project, file, service string) error
	// ComposeCreate creates the containers, networks and volumes of
	// project without starting them (compose up --no-start --no-build).
	ComposeCreate(ctx context.Context, project, file string) error
	// CopyFrom writes path of container as a tar stream to w (docker cp
	// <container>:<path> -); the container may be stopped. A failure gives
	// an *ExecError: docker's messages may name files inside the container.
	CopyFrom(ctx context.Context, container, path string, w io.Writer, timeout time.Duration) error
	// CopyTo unpacks the tar stream r into the directory path of container
	// (docker cp -a - <container>:<path>), owned by the container's user.
	// The container may be created but not started. Errors as CopyFrom.
	CopyTo(ctx context.Context, container, path string, r io.Reader, timeout time.Duration) error
}

// ExecError is a command of Exec that failed. Error leaves out what the
// command wrote to stderr, since tools such as pg_restore may quote data
// there; Stderr holds its end for callers that know it is safe to show.
type ExecError struct {
	Name   string
	Err    error
	Stderr string
}

func (e *ExecError) Error() string { return e.Name + ": " + e.Err.Error() }
func (e *ExecError) Unwrap() error { return e.Err }

// Usage is what `docker stats` reports for one container; nil means unknown.
type Usage struct {
	MemoryBytes *int64
	// CPUPercent is relative to one CPU core, as docker reports it.
	CPUPercent *float64
}

// Info is the part of `docker info` the supervisor checks.
type Info struct {
	SecurityOptions []string
}

// Rootless reports whether the daemon runs without root (rootless mode).
func (i Info) Rootless() bool {
	for _, o := range i.SecurityOptions {
		for _, part := range strings.Split(o, ",") {
			if part == "name=rootless" {
				return true
			}
		}
	}
	return false
}

// Image is the part of `docker image inspect` the supervisor uses.
type Image struct {
	ID          string   `json:"Id"`
	RepoDigests []string `json:"RepoDigests"`
}

// Container is one line of `docker compose ps`.
type Container struct {
	Name    string `json:"Name"`
	Service string `json:"Service"`
	State   string `json:"State"`
	// Health is "healthy", "unhealthy" or "starting" for a service with a
	// healthcheck, empty otherwise.
	Health string `json:"Health"`
}

// CLI runs the docker command line without a shell. The process inherits
// the environment, so DOCKER_HOST (e.g. the rootless socket) applies.
type CLI struct {
	// Bin is the docker binary; empty means "docker" from PATH.
	Bin string
	// Timeout limits each call except pulls; zero means 30 seconds.
	Timeout time.Duration
	// PullTimeout limits a pull; zero means 10 minutes.
	PullTimeout time.Duration
	// UpTimeout limits `compose up`; zero means 2 minutes.
	UpTimeout time.Duration
	// StopTimeout limits `compose stop` and `compose down`; zero means 2 minutes.
	StopTimeout time.Duration
	// StatsTimeout limits `docker stats`; zero means 10 seconds.
	StatsTimeout time.Duration
}

func (c *CLI) bin() string {
	if c.Bin == "" {
		return "docker"
	}
	return c.Bin
}

func orDefault(d, def time.Duration) time.Duration {
	if d <= 0 {
		return def
	}
	return d
}

// maxStderr limits how much of docker's error output ends up in a message.
const maxStderr = 1000

func (c *CLI) run(ctx context.Context, timeout time.Duration, args ...string) ([]byte, error) {
	return c.runIn(ctx, timeout, nil, args...)
}

// runIn runs docker with setup applied to the command first (working
// directory, environment); nil means none.
func (c *CLI) runIn(ctx context.Context, timeout time.Duration, setup func(*exec.Cmd), args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.bin(), args...)
	cmd.WaitDelay = 5 * time.Second
	if setup != nil {
		setup(cmd)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	name := "docker " + strings.Join(args[:min(2, len(args))], " ")
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("%s: no answer within %s: %w", name, timeout, context.DeadlineExceeded)
	}
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > maxStderr {
			msg = "…" + msg[len(msg)-maxStderr:]
		}
		if msg != "" {
			return nil, fmt.Errorf("%s: %w: %s", name, err, msg)
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return stdout.Bytes(), nil
}

func (c *CLI) Info(ctx context.Context) (Info, error) {
	out, err := c.run(ctx, orDefault(c.Timeout, 30*time.Second), "info", "--format", "{{json .SecurityOptions}}")
	if err != nil {
		return Info{}, err
	}
	var info Info
	if err := json.Unmarshal(bytes.TrimSpace(out), &info.SecurityOptions); err != nil {
		return Info{}, fmt.Errorf("docker info: unexpected output: %w", err)
	}
	return info, nil
}

func (c *CLI) Pull(ctx context.Context, ref string) error {
	_, err := c.run(ctx, orDefault(c.PullTimeout, 10*time.Minute), "pull", "--quiet", "--", ref)
	return err
}

func (c *CLI) ImageInspect(ctx context.Context, ref string) (Image, error) {
	out, err := c.run(ctx, orDefault(c.Timeout, 30*time.Second), "image", "inspect", "--format", "{{json .}}", "--", ref)
	if err != nil {
		return Image{}, err
	}
	var img Image
	if err := json.Unmarshal(bytes.TrimSpace(out), &img); err != nil {
		return Image{}, fmt.Errorf("docker image inspect: unexpected output: %w", err)
	}
	return img, nil
}

func (c *CLI) ImageImport(ctx context.Context, r io.Reader, ref string, changes []string) error {
	args := []string{"import"}
	for _, ch := range changes {
		args = append(args, "--change", ch)
	}
	args = append(args, "--", "-", ref)
	_, err := c.runIn(ctx, orDefault(c.UpTimeout, 2*time.Minute), func(cmd *exec.Cmd) { cmd.Stdin = r }, args...)
	return err
}

// RunContainer runs `docker run` with args; it is for containers outside
// Compose, such as the terminals.
func (c *CLI) RunContainer(ctx context.Context, args []string) error {
	_, err := c.run(ctx, orDefault(c.Timeout, 30*time.Second), append([]string{"run"}, args...)...)
	return err
}

// RemoveContainer removes a container, running or not; docker rm --force
// reports success for a container that does not exist.
func (c *CLI) RemoveContainer(ctx context.Context, name string) error {
	_, err := c.run(ctx, orDefault(c.Timeout, 30*time.Second), "rm", "--force", "--", name)
	return err
}

// terminalCreatedLayout is the format of CreatedAt in `docker ps`.
const terminalCreatedLayout = "2006-01-02 15:04:05 -0700 MST"

func (c *CLI) TerminalContainers(ctx context.Context, filters []string) ([]TerminalContainer, error) {
	args := []string{"ps", "--all", "--no-trunc"}
	for _, f := range filters {
		args = append(args, "--filter", "label="+f)
	}
	args = append(args, "--format", `{{.Names}}\t{{.Label "`+labelTerminal+`"}}\t{{.CreatedAt}}`)
	out, err := c.run(ctx, orDefault(c.Timeout, 30*time.Second), args...)
	if err != nil {
		return nil, err
	}
	return parseTerminalPS(out)
}

// parseTerminalPS reads the lines of TerminalContainers.
func parseTerminalPS(out []byte) ([]TerminalContainer, error) {
	var cs []TerminalContainer
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			return nil, fmt.Errorf("docker ps: unexpected line %q", line)
		}
		at, err := time.Parse(terminalCreatedLayout, f[2])
		if err != nil {
			return nil, fmt.Errorf("docker ps: unexpected time %q", f[2])
		}
		cs = append(cs, TerminalContainer{Name: f[0], ID: f[1], Created: at})
	}
	return cs, nil
}

func (c *CLI) ComposeUp(ctx context.Context, project, file string) error {
	_, err := c.run(ctx, orDefault(c.UpTimeout, 2*time.Minute), "compose", "-p", project, "-f", file, "up", "-d", "--no-build")
	return err
}

func (c *CLI) ComposePS(ctx context.Context, project, file string) ([]Container, error) {
	out, err := c.run(ctx, orDefault(c.Timeout, 30*time.Second), "compose", "-p", project, "-f", file, "ps", "--all", "--format", "json")
	if err != nil {
		return nil, err
	}
	cs, err := parseComposePS(out)
	if err != nil {
		return nil, fmt.Errorf("docker compose ps: unexpected output: %w", err)
	}
	return cs, nil
}

func (c *CLI) RestartCount(ctx context.Context, container string) (int, error) {
	out, err := c.run(ctx, orDefault(c.Timeout, 30*time.Second), "container", "inspect", "--format", "{{.RestartCount}}", "--", container)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("docker container inspect: unexpected restart count %q", strings.TrimSpace(string(out)))
	}
	return n, nil
}

func (c *CLI) ComposeStop(ctx context.Context, project, file string) error {
	_, err := c.run(ctx, orDefault(c.StopTimeout, 2*time.Minute), "compose", "-p", project, "-f", file, "stop")
	return err
}

func (c *CLI) ComposeDown(ctx context.Context, project, file string) error {
	if file == "" {
		return errors.New("docker compose down: no compose file given")
	}
	// Always with -f, so Compose looks for no other compose file (it would
	// search the working directory and its parents). It runs in the file's
	// own private directory without COMPOSE_FILE, so no compose file or .env
	// from the caller's working directory or $TMPDIR is read.
	_, err := c.runIn(ctx, orDefault(c.StopTimeout, 2*time.Minute), func(cmd *exec.Cmd) {
		cmd.Dir = filepath.Dir(file)
		cmd.Env = withoutEnv(os.Environ(), "COMPOSE_FILE")
	}, "compose", "-p", project, "-f", file, "down", "--remove-orphans")
	return err
}

func (c *CLI) VolumeRemove(ctx context.Context, name string) error {
	_, err := c.run(ctx, orDefault(c.Timeout, 30*time.Second), "volume", "rm", "--", name)
	if err != nil && !errors.Is(err, context.DeadlineExceeded) && strings.Contains(strings.ToLower(err.Error()), "no such volume") {
		return nil
	}
	return err
}

func (c *CLI) ComposeStopService(ctx context.Context, project, file, service string) error {
	_, err := c.run(ctx, orDefault(c.StopTimeout, 2*time.Minute), "compose", "-p", project, "-f", file, "stop", service)
	return err
}

func (c *CLI) ComposeUpService(ctx context.Context, project, file, service string) error {
	_, err := c.run(ctx, orDefault(c.UpTimeout, 2*time.Minute), "compose", "-p", project, "-f", file, "up", "-d", "--no-build", "--no-deps", service)
	return err
}

func (c *CLI) ComposeCreate(ctx context.Context, project, file string) error {
	_, err := c.run(ctx, orDefault(c.UpTimeout, 2*time.Minute), "compose", "-p", project, "-f", file, "up", "--no-start", "--no-build")
	return err
}

func (c *CLI) CopyFrom(ctx context.Context, container, path string, w io.Writer, timeout time.Duration) error {
	return c.stream(ctx, timeout, nil, w, "cp", "--", container+":"+path, "-")
}

func (c *CLI) CopyTo(ctx context.Context, container, path string, r io.Reader, timeout time.Duration) error {
	return c.stream(ctx, timeout, r, nil, "cp", "-a", "--", "-", container+":"+path)
}

// stream runs docker with stdin and stdout connected to r and w. Like
// Exec it keeps docker's stderr out of the error message.
func (c *CLI) stream(ctx context.Context, timeout time.Duration, r io.Reader, w io.Writer, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.bin(), args...)
	cmd.WaitDelay = 5 * time.Second
	cmd.Stdin, cmd.Stdout = r, w
	stderr := &tailBuffer{max: maxStderr}
	cmd.Stderr = stderr
	err := cmd.Run()
	name := "docker " + args[0]
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%s: no answer within %s: %w", name, timeout, context.DeadlineExceeded)
	}
	if err != nil {
		return &ExecError{Name: name, Err: err, Stderr: strings.TrimSpace(stderr.String())}
	}
	return nil
}

func (c *CLI) Exec(ctx context.Context, container string, env []string, stdin io.Reader, stdout io.Writer, timeout time.Duration, args ...string) error {
	if len(args) == 0 {
		return errors.New("docker exec: no command")
	}
	full := []string{"exec"}
	if stdin != nil {
		full = append(full, "-i")
	}
	for _, kv := range env {
		name, _, ok := strings.Cut(kv, "=")
		if !ok || name == "" {
			return errors.New("docker exec: environment entry without NAME=")
		}
		// "-e NAME" without a value: docker takes it from its own environment.
		full = append(full, "-e", name)
	}
	full = append(append(full, container), args...)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.bin(), full...)
	cmd.WaitDelay = 5 * time.Second
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	cmd.Stdin, cmd.Stdout = stdin, stdout
	stderr := &tailBuffer{max: maxStderr}
	cmd.Stderr = stderr
	err := cmd.Run()
	name := "docker exec " + args[0]
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%s: no answer within %s: %w", name, timeout, context.DeadlineExceeded)
	}
	if err != nil {
		return &ExecError{Name: name, Err: err, Stderr: strings.TrimSpace(stderr.String())}
	}
	return nil
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	max int
	b   []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if over := len(t.b) - t.max; over > 0 {
		t.b = append(t.b[:0], t.b[over:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string { return string(t.b) }

// Kinds of Docker objects for ComposeProject.
const (
	kindNetwork = "network"
	kindVolume  = "volume"
)

// composeProjectLabel is the label Compose puts on what it creates.
const composeProjectLabel = "com.docker.compose.project"

func (c *CLI) ComposeProject(ctx context.Context, kind, name string) (string, bool, error) {
	if kind != kindNetwork && kind != kindVolume {
		return "", false, fmt.Errorf("docker inspect: unknown kind %q", kind)
	}
	out, err := c.run(ctx, orDefault(c.Timeout, 30*time.Second), kind, "inspect", "--format", "{{json .Labels}}", "--", name)
	if err != nil {
		msg := strings.ToLower(err.Error())
		gone := strings.Contains(msg, "no such "+kind) || kind == kindNetwork && strings.Contains(msg, "network "+name+" not found")
		if gone && !errors.Is(err, context.DeadlineExceeded) {
			return "", false, nil
		}
		return "", false, err
	}
	var labels map[string]string
	if err := json.Unmarshal(bytes.TrimSpace(out), &labels); err != nil {
		return "", false, fmt.Errorf("docker %s inspect: unexpected output: %w", kind, err)
	}
	return labels[composeProjectLabel], true, nil
}

func (c *CLI) Stats(ctx context.Context, names []string) (map[string]Usage, error) {
	if len(names) == 0 {
		return map[string]Usage{}, nil
	}
	args := append([]string{"stats", "--no-stream", "--format", "{{json .}}", "--"}, names...)
	out, err := c.run(ctx, orDefault(c.StatsTimeout, 10*time.Second), args...)
	if err != nil {
		return nil, err
	}
	return parseStats(out), nil
}

// parseStats reads one JSON object per line of `docker stats --format
// '{{json .}}'`. A line that is no JSON object or has no name is skipped; a
// value that does not parse (e.g. "--") becomes nil. It never fails.
func parseStats(out []byte) map[string]Usage {
	usage := map[string]Usage{}
	for _, line := range bytes.Split(out, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var row struct {
			Name, Container, MemUsage, CPUPerc string
		}
		if err := json.Unmarshal(line, &row); err != nil {
			continue
		}
		name := row.Name
		if name == "" {
			name = row.Container
		}
		if name == "" {
			continue
		}
		used, _, _ := strings.Cut(row.MemUsage, "/")
		usage[name] = Usage{MemoryBytes: parseSize(used), CPUPercent: parsePercent(row.CPUPerc)}
	}
	return usage
}

// sizeUnits are the units docker prints for sizes: binary for memory,
// decimal for some other columns and older versions.
var sizeUnits = []struct {
	suffix string
	factor float64
}{
	// Longer suffixes first, so "MiB" is not read as "B".
	{"KiB", 1 << 10}, {"MiB", 1 << 20}, {"GiB", 1 << 30}, {"TiB", 1 << 40},
	{"kB", 1e3}, {"KB", 1e3}, {"MB", 1e6}, {"GB", 1e9}, {"TB", 1e12},
	{"B", 1},
}

// parseSize reads a size such as "1.5MiB" or "512B" as bytes; nil if it
// is not one.
func parseSize(s string) *int64 {
	s = strings.TrimSpace(s)
	for _, u := range sizeUnits {
		num, ok := strings.CutSuffix(s, u.suffix)
		if !ok {
			continue
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
		// 1<<62 bytes is far beyond any real container; it keeps int64 safe.
		if err != nil || math.IsNaN(f) || f < 0 || f*u.factor > 1<<62 {
			return nil
		}
		n := int64(math.Round(f * u.factor))
		return &n
	}
	return nil
}

// parsePercent reads a percentage such as "3.25%"; nil if it is not one.
func parsePercent(s string) *float64 {
	num, ok := strings.CutSuffix(strings.TrimSpace(s), "%")
	if !ok {
		return nil
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		return nil
	}
	return &f
}

// withoutEnv returns env without the variable key.
func withoutEnv(env []string, key string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); !strings.EqualFold(k, key) {
			out = append(out, kv)
		}
	}
	return out
}

// parseComposePS reads both formats Compose has used: one JSON object per
// line (current) and a single JSON array (before v2.21).
func parseComposePS(out []byte) ([]Container, error) {
	out = bytes.TrimSpace(out)
	var cs []Container
	if len(out) == 0 {
		return cs, nil
	}
	if out[0] == '[' {
		err := json.Unmarshal(out, &cs)
		return cs, err
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var c Container
		if err := dec.Decode(&c); err != nil {
			return nil, err
		}
		cs = append(cs, c)
	}
	return cs, nil
}
