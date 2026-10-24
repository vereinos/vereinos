package supervisor

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestIntegrationDocker installs a tiny local image with the real docker
// CLI and checks the hardening on the running container. It needs a
// reachable Docker daemon and is skipped with -short.
func TestIntegrationDocker(t *testing.T) {
	docker := dockerRun
	ctx := requireDocker(t)

	id := testID()
	image := "vos-test-" + id
	version := "2026.1.0"
	tag := image + ":" + version
	if _, err := docker(ctx, "FROM busybox\nRUN mkdir /data && chown 65532:65532 /data\nCMD [\"sleep\", \"3600\"]\n", "build", "-q", "-t", tag, "-"); err != nil {
		t.Skipf("cannot build the test image (busybox unavailable?): %v", err)
	}
	dir := privateDir(t)
	composeFile := filepath.Join(dir, "modules", id, "compose.json")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		args := []string{"compose", "-p", Project(id)}
		if _, err := os.Stat(composeFile); err == nil {
			args = append(args, "-f", composeFile)
		}
		if _, err := docker(ctx, "", append(args, "down", "--volumes", "--timeout", "1")...); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		_, _ = docker(ctx, "", "network", "rm", Network(id))
		_, _ = docker(ctx, "", "volume", "rm", Volume(id))
		if _, err := docker(ctx, "", "image", "rm", "--force", tag); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	manifestJSON := fmt.Sprintf(`{
  "id": %q, "version": %q, "name": {"en": "Integration test"}, "image": %q,
  "permissions": [], "provides": {"rights": []}, "database": "sqlite",
  "resources": {"memory_mb": 64, "cpu": 0.5}, "egress": false
}`, id, version, image)
	path := filepath.Join(t.TempDir(), "module.json")
	if err := os.WriteFile(path, []byte(manifestJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Main(ctx, []string{"install", "--manifest", path, "--dir", dir, "--no-pull", "--allow-rootful"},
		Env{Docker: &CLI{}, Stdout: &stdout, Stderr: &stderr})
	t.Logf("install output:\n%s", stderr.String())
	if code != 0 {
		t.Fatalf("install: exit %d", code)
	}
	st, err := readState(moduleDir(dir, id))
	if err != nil || st == nil || !digestPattern.MatchString(st.Digest) {
		t.Fatalf("state: %+v %v", st, err)
	}
	t.Logf("image reference: %s", st.Image)

	cid, err := docker(ctx, "", "ps", "-q", "--filter", "label=org.vereinos.module="+id)
	if err != nil || cid == "" || strings.Contains(cid, "\n") {
		t.Fatalf("container: %q %v", cid, err)
	}
	out, err := docker(ctx, "", "inspect", "--format", "{{json .}}", cid)
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Config struct {
			User string
		}
		HostConfig struct {
			ReadonlyRootfs bool
			CapDrop        []string
			SecurityOpt    []string
			Memory         int64
			MemorySwap     int64
			NanoCpus       int64
			PidsLimit      int64
			PortBindings   map[string]any
			Tmpfs          map[string]string
			Privileged     bool
		}
		NetworkSettings struct {
			Ports    map[string]any
			Networks map[string]any
		}
		Mounts []struct {
			Type, Name, Destination string
		}
	}
	if err := json.Unmarshal([]byte(out), &c); err != nil {
		t.Fatal(err)
	}
	h := c.HostConfig
	if !h.ReadonlyRootfs || !slices.Contains(h.CapDrop, "ALL") || h.Privileged {
		t.Errorf("rootfs/caps: %+v", h)
	}
	if !slices.ContainsFunc(h.SecurityOpt, func(s string) bool { return strings.HasPrefix(s, "no-new-privileges") }) {
		t.Errorf("security_opt: %v", h.SecurityOpt)
	}
	if h.Memory != 64<<20 || h.MemorySwap != 64<<20 || h.NanoCpus != 500_000_000 || h.PidsLimit != 256 {
		t.Errorf("limits: memory %d swap %d cpus %d pids %d", h.Memory, h.MemorySwap, h.NanoCpus, h.PidsLimit)
	}
	if c.Config.User != moduleUser {
		t.Errorf("user: %q", c.Config.User)
	}
	if h.Tmpfs["/tmp"] == "" {
		t.Errorf("tmpfs: %v", h.Tmpfs)
	}
	for _, ports := range []map[string]any{h.PortBindings, c.NetworkSettings.Ports} {
		for p, b := range ports {
			if b != nil {
				t.Errorf("port binding %s: %v", p, b)
			}
		}
	}
	if _, ok := c.NetworkSettings.Networks[Network(id)]; !ok || len(c.NetworkSettings.Networks) != 1 {
		t.Errorf("networks: %v", c.NetworkSettings.Networks)
	}
	if len(c.Mounts) != 1 || c.Mounts[0].Name != Volume(id) || c.Mounts[0].Destination != "/data" {
		t.Errorf("mounts: %+v", c.Mounts)
	}
	internal, err := docker(ctx, "", "network", "inspect", "--format", "{{.Internal}}", Network(id))
	if err != nil || internal != "true" {
		t.Errorf("network internal: %q %v", internal, err)
	}

	run := func(args ...string) (int, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Main(ctx, append(args, "--dir", dir), Env{Docker: &CLI{}, Stdout: &stdout, Stderr: &stderr})
		t.Logf("%s: exit %d\n%s%s", strings.Join(args, " "), code, stdout.String(), stderr.String())
		return code, stdout.String()
	}
	if code, out := run("list"); code != 0 || !strings.Contains(out, "running") {
		t.Errorf("list: exit %d\n%s", code, out)
	}

	// Data written to /data must survive remove and a new install.
	if _, err := docker(ctx, "", "exec", cid, "sh", "-c", "echo kept > /data/probe"); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(moduleDir(dir, id), stateFile)
	before, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := run("stop", id); code != 0 {
		t.Fatal("stop failed")
	}
	if code, out := run("list"); code != 0 || !strings.Contains(out, "exited") {
		t.Errorf("list after stop: exit %d\n%s", code, out)
	}
	if after, err := os.ReadFile(statePath); err != nil || !bytes.Equal(before, after) {
		t.Errorf("stop changed state.json: %v", err)
	}
	if code, _ := run("start", id); code != 0 {
		t.Fatal("start failed")
	}
	if code, out := run("list"); code != 0 || !strings.Contains(out, "running") {
		t.Errorf("list after start: exit %d\n%s", code, out)
	}

	gone := func(what string) {
		t.Helper()
		if out, err := docker(ctx, "", "ps", "-aq", "--filter", "label=com.docker.compose.project="+Project(id)); err != nil || out != "" {
			t.Errorf("%s: containers left: %q %v", what, out, err)
		}
		if out, err := docker(ctx, "", "network", "ls", "-q", "--filter", "name=^"+Network(id)+"$"); err != nil || out != "" {
			t.Errorf("%s: network left: %q %v", what, out, err)
		}
		if _, err := os.Lstat(moduleDir(dir, id)); !os.IsNotExist(err) {
			t.Errorf("%s: module directory left: %v", what, err)
		}
	}
	volumeExists := func() bool {
		out, err := docker(ctx, "", "volume", "ls", "-q", "--filter", "name=^"+Volume(id)+"$")
		if err != nil {
			t.Fatal(err)
		}
		return out == Volume(id)
	}

	if code, _ := run("remove", id); code != 0 {
		t.Fatal("remove failed")
	}
	gone("remove")
	if !volumeExists() {
		t.Fatal("remove deleted the data volume")
	}
	if code, out := run("list"); code != 0 || strings.Contains(out, id) {
		t.Errorf("list after remove: exit %d\n%s", code, out)
	}

	install := func() string {
		t.Helper()
		if code, _ := run("install", "--manifest", path, "--no-pull", "--allow-rootful"); code != 0 {
			t.Fatal("install again failed")
		}
		cid, err := docker(ctx, "", "ps", "-q", "--filter", "label=org.vereinos.module="+id)
		if err != nil || cid == "" {
			t.Fatalf("container: %q %v", cid, err)
		}
		return cid
	}
	cid = install()
	if out, err := docker(ctx, "", "exec", cid, "cat", "/data/probe"); err != nil || out != "kept" {
		t.Fatalf("data after reinstall: %q %v", out, err)
	}

	// The supervisor-written compose.json is gone (as after an interrupted
	// first install): remove finds the containers by the project name alone.
	// Broken Compose files and .env files in the working directory, in
	// $TMPDIR and above the state directory must not be read: Compose would
	// fail on them.
	if err := os.Remove(composeFile); err != nil {
		t.Fatal(err)
	}
	tmp, cwd := t.TempDir(), t.TempDir()
	for _, d := range []string{tmp, cwd, filepath.Dir(dir)} {
		for name, content := range map[string]string{
			"compose.yaml":       "services: [not, a, compose, file\n",
			"docker-compose.yml": "services: [not, a, compose, file\n",
			".env":               "COMPOSE_PROJECT_NAME=\x00broken\nnot an env line\n",
		} {
			if err := os.WriteFile(filepath.Join(d, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	t.Chdir(cwd)
	if code, _ := run("remove", id); code != 0 {
		t.Fatal("remove without compose.json failed")
	}
	if _, err := os.Lstat(downStubPath(dir, id)); !os.IsNotExist(err) {
		t.Errorf("stub left behind: %v", err)
	}
	gone("remove without compose.json")
	if !volumeExists() {
		t.Fatal("remove deleted the data volume")
	}

	// Already removed, data still there: --purge deletes the volume.
	if code, _ := run("remove", id, "--purge", "--yes"); code != 0 {
		t.Fatal("remove --purge of a removed module failed")
	}
	if volumeExists() {
		t.Fatal("remove --purge kept the data volume")
	}

	install()
	if code, _ := run("remove", id, "--purge", "--yes"); code != 0 {
		t.Fatal("remove --purge failed")
	}
	gone("remove --purge")
	if volumeExists() {
		t.Fatal("remove --purge kept the data volume")
	}
}

// dockerRun runs the real docker CLI and returns its trimmed stdout.
func dockerRun(ctx context.Context, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("docker %s: %w: %s", strings.Join(args, " "), err, stderr.String())
	}
	return strings.TrimSpace(stdout.String()), nil
}

// requireDocker skips the test with -short or without a reachable Docker
// daemon and returns a context for it (5 minutes).
func requireDocker(t *testing.T) context.Context {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test, skipped with -short")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	t.Cleanup(cancel)
	infoCtx, infoCancel := context.WithTimeout(ctx, 20*time.Second)
	defer infoCancel()
	if _, err := dockerRun(infoCtx, "", "info", "--format", "{{.ServerVersion}}"); err != nil {
		t.Skipf("no Docker daemon: %v", err)
	}
	return ctx
}

// testID returns a random module ID for an integration test.
func testID() string {
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	return "it-" + hex.EncodeToString(suffix)
}
