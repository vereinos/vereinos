package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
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
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.bin(), args...)
	cmd.WaitDelay = 5 * time.Second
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
