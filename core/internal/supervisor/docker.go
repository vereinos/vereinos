package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Docker is everything the supervisor needs from Docker. The real
// implementation calls the docker CLI; tests use a fake.
type Docker interface {
	Info(ctx context.Context) (Info, error)
	Pull(ctx context.Context, ref string) error
	ImageInspect(ctx context.Context, ref string) (Image, error)
	ComposeUp(ctx context.Context, project, file string) error
	ComposePS(ctx context.Context, project, file string) ([]Container, error)
	ComposeStop(ctx context.Context, project, file string) error
	// ComposeDown removes all containers of project (by label, also those
	// file does not name) and the networks file uses. file is required.
	ComposeDown(ctx context.Context, project, file string) error
	// VolumeRemove deletes a volume; a volume that does not exist is no error.
	VolumeRemove(ctx context.Context, name string) error
	// ComposeProject reports whether the network or volume (kind) name
	// exists and, if so, its Compose project label ("" if it has none).
	ComposeProject(ctx context.Context, kind, name string) (project string, exists bool, err error)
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
