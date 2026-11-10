package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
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
		if len(args) > 0 && (args[0] == "pull" || args[0] == "image" || args[0] == "volume" || args[0] == "network" || args[0] == "container") && (len(args) < 2 || args[len(args)-2] != "--") {
			fmt.Fprintln(os.Stderr, "image reference without --:", strings.Join(args, " "))
			os.Exit(1)
		}
		// Container names must follow "--" as well.
		if len(args) > 0 && args[0] == "stats" && (len(args) < 6 || args[4] != "--") {
			fmt.Fprintln(os.Stderr, "container names without --:", strings.Join(args, " "))
			os.Exit(1)
		}
		switch {
		case len(args) > 0 && args[0] == "info":
			fmt.Println(`["name=seccomp,profile=builtin","name=rootless"]`)
		case len(args) > 1 && (args[0] == "volume" || args[0] == "network") && args[1] == "inspect":
			fmt.Println(`{"com.docker.compose.project":"vos-a","com.docker.compose.network":"x"}`)
		case len(args) > 1 && args[0] == "container" && args[1] == "inspect":
			fmt.Println("2")
		case len(args) > 1 && args[0] == "image":
			fmt.Println(`{"Id":"sha256:1","RepoDigests":["a@sha256:2"],"Size":1}`)
		case len(args) > 0 && args[0] == "stats":
			fmt.Println(`{"BlockIO":"0B / 0B","CPUPerc":"0.25%","Container":"vos-a-a-1","ID":"abc","MemPerc":"0.59%","MemUsage":"1.5MiB / 256MiB","Name":"vos-a-a-1","NetIO":"0B / 0B","PIDs":"3"}`)
			fmt.Println(`{"CPUPerc":"--","Container":"vos-db-a-postgres","MemUsage":"-- / --","Name":"vos-db-a-postgres"}`)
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
		fmt.Println("{}") // labels for inspect; the other calls ignore stdout
		os.Exit(0)
	case "execenv":
		out := strings.Join(os.Args[1:], " ") + "\nPGPASSWORD=" + os.Getenv("PGPASSWORD") + "\n"
		if err := os.WriteFile(os.Getenv("VOS_FAKE_DOCKER_OUT"), []byte(out), 0o600); err != nil {
			os.Exit(4)
		}
		os.Exit(0)
	case "novolume":
		fmt.Fprintln(os.Stderr, "Error response from daemon: get vos-mod-a-data: no such volume")
		os.Exit(1)
	case "nonetwork":
		fmt.Fprintln(os.Stderr, "Error response from daemon: network vos-db-a not found")
		os.Exit(1)
	case "nolabels":
		fmt.Println("null")
		os.Exit(0)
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
	if n, err := c.RestartCount(ctx, "vos-a-a-1"); err != nil || n != 2 {
		t.Fatalf("restart count: %d %v", n, err)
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
	file := filepath.Join(t.TempDir(), "compose.json")
	if err := c.ComposeStop(ctx, "vos-a", "/x/compose.json"); err != nil {
		t.Fatal(err)
	}
	if err := c.ComposeDown(ctx, "vos-a", file); err != nil {
		t.Fatal(err)
	}
	if err := c.VolumeRemove(ctx, "vos-mod-a-data"); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{kindNetwork, kindVolume} {
		if p, ok, err := fakeCLI(t, "echo").ComposeProject(ctx, kind, "vos-db-a"); err != nil || !ok || p != "vos-a" {
			t.Fatalf("%s exists: %q %v %v", kind, p, ok, err)
		}
		if p, ok, err := fakeCLI(t, "nolabels").ComposeProject(ctx, kind, "vos-db-a"); err != nil || !ok || p != "" {
			t.Fatalf("%s without labels: %q %v %v", kind, p, ok, err)
		}
		if _, _, err := fakeCLI(t, "fail").ComposeProject(ctx, kind, "vos-db-a"); err == nil || !strings.Contains(err.Error(), "Cannot connect") {
			t.Fatalf("daemon down: %v", err)
		}
	}
	if _, ok, err := fakeCLI(t, "novolume").ComposeProject(ctx, kindVolume, "vos-db-a"); err != nil || ok {
		t.Fatalf("missing volume: %v %v", ok, err)
	}
	if _, ok, err := fakeCLI(t, "nonetwork").ComposeProject(ctx, kindNetwork, "vos-db-a"); err != nil || ok {
		t.Fatalf("missing network: %v %v", ok, err)
	}
	// Another network being missing says nothing about this one.
	if _, _, err := fakeCLI(t, "nonetwork").ComposeProject(ctx, kindNetwork, "vos-db-b"); err == nil {
		t.Fatal("error about another network taken as missing")
	}
	if _, _, err := c.ComposeProject(ctx, "container", "x"); err == nil {
		t.Fatal("unknown kind accepted")
	}
	if err := fakeCLI(t, "novolume").VolumeRemove(ctx, "vos-mod-a-data"); err != nil {
		t.Fatalf("missing volume: %v", err)
	}
	if err := fakeCLI(t, "fail").VolumeRemove(ctx, "vos-mod-a-data"); err == nil || !strings.Contains(err.Error(), "Cannot connect") {
		t.Fatalf("daemon down: %v", err)
	}
	if err := fakeCLI(t, "fail").ComposeDown(ctx, "vos-a", file); err == nil || !strings.Contains(err.Error(), "Cannot connect") {
		t.Fatalf("daemon down: %v", err)
	}
}

// TestCLIComposeDownNeedsFile: without -f, Compose would search the working
// directory and its parents for a compose file; ComposeDown refuses that
// without running docker.
func TestCLIComposeDownNeedsFile(t *testing.T) {
	out := filepath.Join(t.TempDir(), "argv")
	t.Setenv("VOS_FAKE_DOCKER_OUT", out)
	if err := fakeCLI(t, "argv").ComposeDown(context.Background(), "vos-a", ""); err == nil || !strings.Contains(err.Error(), "no compose file") {
		t.Fatalf("err: %v", err)
	}
	if exists(out) {
		t.Fatal("docker was called")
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
	private := t.TempDir()
	file := filepath.Join(private, ".down-a.json")
	cases := []struct {
		name string
		call func(c *CLI) error
		args string
		// dir: the call runs there without COMPOSE_FILE; "" means in the
		// working directory with the environment as is.
		dir string
	}{
		{"stop", func(c *CLI) error { return c.ComposeStop(ctx, "vos-a", "/x/compose.json") }, "compose -p vos-a -f /x/compose.json stop", ""},
		{"down", func(c *CLI) error { return c.ComposeDown(ctx, "vos-a", file) }, "compose -p vos-a -f " + file + " down --remove-orphans", private},
		{"volume rm", func(c *CLI) error { return c.VolumeRemove(ctx, "vos-mod-a-data") }, "volume rm -- vos-mod-a-data", ""},
		{"volume inspect", func(c *CLI) error { _, _, err := c.ComposeProject(ctx, kindVolume, "vos-db-a"); return err }, "volume inspect --format {{json .Labels}} -- vos-db-a", ""},
		{"network inspect", func(c *CLI) error { _, _, err := c.ComposeProject(ctx, kindNetwork, "vos-db-a"); return err }, "network inspect --format {{json .Labels}} -- vos-db-a", ""},
		{"pull postgres", func(c *CLI) error { return c.Pull(ctx, postgresPullRef) }, "pull --quiet -- " + postgresPullRef, ""},
		{"stats", func(c *CLI) error { _, err := c.Stats(ctx, []string{"vos-a-a-1", "vos-db-a-postgres"}); return err },
			"stats --no-stream --format {{json .}} -- vos-a-a-1 vos-db-a-postgres", ""},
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
			if tc.dir == "" {
				if lines[1] != wd || lines[2] != "COMPOSE_FILE=/elsewhere/compose.yaml" {
					t.Fatalf("dir/env changed: %q", lines[1:])
				}
				return
			}
			if !sameDir(t, lines[1], tc.dir) || lines[2] != "COMPOSE_FILE=" {
				t.Fatalf("compose down must run in the compose file's directory without COMPOSE_FILE: %q", lines[1:])
			}
		})
	}
}

func sameDir(t *testing.T, a, b string) bool {
	t.Helper()
	fa, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}
	fb, err := os.Stat(b)
	if err != nil {
		t.Fatal(err)
	}
	return os.SameFile(fa, fb)
}

// Exec hands values of env to docker through its environment; the
// arguments carry only the names.
func TestCLIExecEnv(t *testing.T) {
	out := filepath.Join(t.TempDir(), "argv")
	t.Setenv("VOS_FAKE_DOCKER_OUT", out)
	t.Setenv("PGPASSWORD", "from the parent")
	c := fakeCLI(t, "execenv")
	err := c.Exec(context.Background(), "vos-db-a-postgres", []string{"PGPASSWORD=s3cret"}, strings.NewReader(""), io.Discard, 10*time.Second, "pg_restore", "-U", "a")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "exec -i -e PGPASSWORD vos-db-a-postgres pg_restore -U a\nPGPASSWORD=s3cret\n"
	if string(data) != want {
		t.Fatalf("got %q, want %q", data, want)
	}
	if err := c.Exec(context.Background(), "c", []string{"novalue"}, nil, io.Discard, time.Second, "true"); err == nil {
		t.Fatal("entry without = accepted")
	}
}

func TestParseTerminalPS(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want []TerminalContainer
		err  bool
	}{
		{"empty", "", nil, false},
		{"two", "vos-term-0123456789abcdef\t0123456789abcdef\t2026-11-10 13:57:46 +0100 CET\n" +
			"vos-term-fedcba9876543210\tfedcba9876543210\t2026-11-10 12:00:00 +0000 UTC\n",
			[]TerminalContainer{
				{Name: "vos-term-0123456789abcdef", ID: "0123456789abcdef", Created: time.Date(2026, 11, 10, 12, 57, 46, 0, time.UTC)},
				{Name: "vos-term-fedcba9876543210", ID: "fedcba9876543210", Created: time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)},
			}, false},
		{"without label", "x\t\t2026-11-10 13:57:46 +0100 CET", []TerminalContainer{{Name: "x", Created: time.Date(2026, 11, 10, 12, 57, 46, 0, time.UTC)}}, false},
		{"missing field", "x\t2026-11-10 13:57:46 +0100 CET", nil, true},
		{"bad time", "x\ty\tyesterday", nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseTerminalPS([]byte(tc.out))
			if (err != nil) != tc.err {
				t.Fatalf("err %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("%+v", got)
			}
			for i := range got {
				if got[i].Name != tc.want[i].Name || got[i].ID != tc.want[i].ID || !got[i].Created.Equal(tc.want[i].Created) {
					t.Errorf("%d: %+v, want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}
