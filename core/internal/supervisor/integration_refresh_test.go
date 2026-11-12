package supervisor

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestIntegrationComposeRefresh runs a busybox module with database
// "sqlite" on a compose.json of an older supervisor (without pids_limit)
// with the real docker CLI, then compose refresh: the container gets the
// limit, its data in /data stays. It needs a reachable Docker daemon and is
// skipped with -short. It touches only the containers, networks, volumes
// and images of its own random module ID.
func TestIntegrationComposeRefresh(t *testing.T) {
	docker := dockerRun
	ctx := requireDocker(t)
	id := testID()
	tag := "vos-test-" + id + ":2026.1.0"
	if _, err := docker(ctx, "FROM busybox\nRUN mkdir /data && chown 65532:65532 /data\nCMD [\"sleep\", \"3600\"]\n", "build", "-q", "-t", tag, "-"); err != nil {
		t.Skipf("cannot build the test image (busybox unavailable?): %v", err)
	}
	dir := privateDir(t)
	file := composePath(dir, id)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		args := []string{"compose", "-p", Project(id)}
		if _, err := os.Stat(file); err == nil {
			args = append(args, "-f", file)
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
	path := filepath.Join(t.TempDir(), "module.json")
	manifestJSON := fmt.Sprintf(`{
  "id": %q, "version": "2026.1.0", "name": {"en": "Integration test"}, "image": %q,
  "permissions": [], "provides": {"rights": []}, "database": "sqlite",
  "resources": {"memory_mb": 64, "cpu": 0.5}, "egress": false
}`, id, strings.TrimSuffix(tag, ":2026.1.0"))
	if err := os.WriteFile(path, []byte(manifestJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Main(ctx, append(args, "--dir", dir), Env{Docker: &CLI{}, Stdout: &stdout, Stderr: &stderr, WaitTimeout: time.Minute, SettleTime: 3 * time.Second})
		t.Logf("%s: exit %d\n%s%s", strings.Join(args, " "), code, stdout.String(), stderr.String())
		return code, stdout.String()
	}
	container := func() string {
		t.Helper()
		cid, err := docker(ctx, "", "ps", "-q", "--filter", "label=com.docker.compose.project="+Project(id), "--filter", "label=com.docker.compose.service="+id, "--filter", "status=running")
		if err != nil || cid == "" || strings.Contains(cid, "\n") {
			t.Fatalf("container: %q %v", cid, err)
		}
		return cid
	}
	pids := func() string {
		t.Helper()
		out, err := docker(ctx, "", "inspect", "--format", "{{.HostConfig.PidsLimit}}", container())
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	if code, _ := run("install", "--manifest", path, "--no-pull", "--allow-rootful"); code != 0 {
		t.Fatal("install failed")
	}
	if _, err := docker(ctx, "", "exec", container(), "sh", "-c", "echo kept > /data/kept"); err != nil {
		t.Fatal(err)
	}
	current, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := run("stop", id); code != 0 {
		t.Fatal("stop failed")
	}
	writeCompose(t, file, editCompose(t, current, func(f map[string]any) {
		delete(f["services"].(map[string]any)[id].(map[string]any), "pids_limit")
	}))
	if code, _ := run("start", id); code != 0 {
		t.Fatal("start with the older compose.json failed")
	}
	if got := pids(); got == "256" {
		t.Fatalf("the older compose.json still has pids_limit %s", got)
	}

	if code, stdout := run("compose", "refresh", id); code != 0 || !strings.Contains(stdout, "refreshed; it is running") {
		t.Fatal("compose refresh failed")
	}
	if got := pids(); got != "256" {
		t.Fatalf("pids_limit after the refresh: %s", got)
	}
	if got, _ := os.ReadFile(file); !bytes.Equal(got, current) {
		t.Fatalf("compose.json after the refresh is not the one install wrote:\n%s", got)
	}
	out, err := docker(ctx, "", "exec", container(), "cat", "/data/kept")
	if err != nil || out != "kept" {
		t.Fatalf("data after the refresh: %q %v", out, err)
	}
	if code, stdout := run("compose", "refresh", id); code != 0 || !strings.Contains(stdout, "is up to date") {
		t.Fatal("second compose refresh")
	}
}
