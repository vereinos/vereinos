package supervisor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMain lets the test binary stand in for the docker CLI: with
// VOS_FAKE_DOCKER set it prints its arguments or misbehaves and exits.
func TestMain(m *testing.M) {
	switch os.Getenv("VOS_FAKE_DOCKER") {
	case "":
		os.Exit(m.Run())
	case "echo":
		args := os.Args[1:]
		// An image reference must follow "--", so it is never read as an option.
		if len(args) > 0 && (args[0] == "pull" || args[0] == "image" || args[0] == "volume") && (len(args) < 2 || args[len(args)-2] != "--") {
			fmt.Fprintln(os.Stderr, "image reference without --:", strings.Join(args, " "))
			os.Exit(1)
		}
		switch {
		case len(args) > 0 && args[0] == "info":
			fmt.Println(`["name=seccomp,profile=builtin","name=rootless"]`)
		case len(args) > 1 && args[0] == "image":
			fmt.Println(`{"Id":"sha256:1","RepoDigests":["a@sha256:2"],"Size":1}`)
		case len(args) > 0 && args[0] == "compose" && strings.Contains(strings.Join(args, " "), " ps "):
			fmt.Println(`{"Name":"n","Service":"s","State":"running"}`)
		}
		fmt.Fprintln(os.Stderr, strings.Join(args, " "))
		os.Exit(0)
	case "argv":
		wd, _ := os.Getwd()
		out := strings.Join(os.Args[1:], " ") + "\n" + wd + "\nCOMPOSE_FILE=" + os.Getenv("COMPOSE_FILE") + "\n"
		if err := os.WriteFile(os.Getenv("VOS_FAKE_DOCKER_OUT"), []byte(out), 0o600); err != nil {
			os.Exit(4)
		}
		os.Exit(0)
	case "novolume":
		fmt.Fprintln(os.Stderr, "Error response from daemon: get vos-mod-a-data: no such volume")
		os.Exit(1)
	case "fail":
		fmt.Fprintln(os.Stderr, "Cannot connect to the Docker daemon")
		os.Exit(1)
	case "hang":
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(3)
}

func fakeCLI(t *testing.T, mode string) *CLI {
	t.Setenv("VOS_FAKE_DOCKER", mode)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return &CLI{Bin: exe, Timeout: 10 * time.Second, PullTimeout: 10 * time.Second, UpTimeout: 300 * time.Millisecond}
}

func TestCLIParsesOutput(t *testing.T) {
	c := fakeCLI(t, "echo")
	c.UpTimeout = 10 * time.Second
	ctx := context.Background()
	info, err := c.Info(ctx)
	if err != nil || !info.Rootless() {
		t.Fatalf("info: %+v %v", info, err)
	}
	img, err := c.ImageInspect(ctx, "a:1")
	if err != nil || img.ID != "sha256:1" || len(img.RepoDigests) != 1 {
		t.Fatalf("inspect: %+v %v", img, err)
	}
	cs, err := c.ComposePS(ctx, "vos-a", "/x/compose.json")
	if err != nil || len(cs) != 1 || cs[0].State != "running" {
		t.Fatalf("ps: %+v %v", cs, err)
	}
	if err := c.ComposeUp(ctx, "vos-a", "/x/compose.json"); err != nil {
		t.Fatal(err)
	}
	if err := c.Pull(ctx, "a:1"); err != nil {
		t.Fatal(err)
	}
}

func TestCLIReportsStderr(t *testing.T) {
	c := fakeCLI(t, "fail")
	_, err := c.Info(context.Background())
	if err == nil || !strings.Contains(err.Error(), "docker info") || !strings.Contains(err.Error(), "Cannot connect") {
		t.Fatalf("err: %v", err)
	}
}

func TestCLITimeout(t *testing.T) {
	c := fakeCLI(t, "hang")
	start := time.Now()
	err := c.ComposeUp(context.Background(), "vos-a", "f")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err: %v", err)
	}
	if time.Since(start) > 20*time.Second {
		t.Fatalf("took %s", time.Since(start))
	}
	c.UpTimeout = 200 * time.Millisecond
	if err := c.ComposeUp(context.Background(), "vos-a", "f"); !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "200ms") {
		t.Fatalf("err: %v", err)
	}
}

func TestCLIStopDownVolume(t *testing.T) {
	ctx := context.Background()
	c := fakeCLI(t, "echo")
	if err := c.ComposeStop(ctx, "vos-a", "/x/compose.json"); err != nil {
		t.Fatal(err)
	}
	if err := c.ComposeDown(ctx, "vos-a", "/x/compose.json"); err != nil {
		t.Fatal(err)
	}
	if err := c.VolumeRemove(ctx, "vos-mod-a-data"); err != nil {
		t.Fatal(err)
	}
	if err := fakeCLI(t, "novolume").VolumeRemove(ctx, "vos-mod-a-data"); err != nil {
		t.Fatalf("missing volume: %v", err)
	}
	if err := fakeCLI(t, "fail").VolumeRemove(ctx, "vos-mod-a-data"); err == nil || !strings.Contains(err.Error(), "Cannot connect") {
		t.Fatalf("daemon down: %v", err)
	}
	if err := fakeCLI(t, "fail").ComposeDown(ctx, "vos-a", ""); err == nil {
		t.Fatal("want error")
	}
}

func TestCLIArguments(t *testing.T) {
	ctx := context.Background()
	out := filepath.Join(t.TempDir(), "argv")
	t.Setenv("VOS_FAKE_DOCKER_OUT", out)
	t.Setenv("COMPOSE_FILE", "/elsewhere/compose.yaml")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		call func(c *CLI) error
		args string
		// inWD: the call runs in the working directory with the environment as is.
		inWD bool
	}{
		{"stop", func(c *CLI) error { return c.ComposeStop(ctx, "vos-a", "/x/compose.json") }, "compose -p vos-a -f /x/compose.json stop", true},
		{"down with file", func(c *CLI) error { return c.ComposeDown(ctx, "vos-a", "/x/compose.json") }, "compose -p vos-a -f /x/compose.json down --remove-orphans", true},
		{"down by project", func(c *CLI) error { return c.ComposeDown(ctx, "vos-a", "") }, "compose -p vos-a down --remove-orphans", false},
		{"volume rm", func(c *CLI) error { return c.VolumeRemove(ctx, "vos-mod-a-data") }, "volume rm -- vos-mod-a-data", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(fakeCLI(t, "argv")); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(lines) != 3 || lines[0] != tc.args {
				t.Fatalf("args %q, want %q", lines, tc.args)
			}
			if tc.inWD {
				if lines[1] != wd || lines[2] != "COMPOSE_FILE=/elsewhere/compose.yaml" {
					t.Fatalf("dir/env changed: %q", lines[1:])
				}
				return
			}
			if lines[1] == wd || lines[2] != "COMPOSE_FILE=" {
				t.Fatalf("down without -f must run in an empty directory without COMPOSE_FILE: %q", lines[1:])
			}
			if exists(lines[1]) {
				t.Fatalf("temporary directory %s left behind", lines[1])
			}
		})
	}
}
