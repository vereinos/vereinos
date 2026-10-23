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
	if testing.Short() {
		t.Skip("integration test, skipped with -short")
	}
	docker := func(ctx context.Context, stdin string, args ...string) (string, error) {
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	infoCtx, infoCancel := context.WithTimeout(ctx, 20*time.Second)
	_, err := docker(infoCtx, "", "info", "--format", "{{.ServerVersion}}")
	infoCancel()
	if err != nil {
		t.Skipf("no Docker daemon: %v", err)
	}

	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	id := "it-" + hex.EncodeToString(suffix)
	image := "vos-test-" + id
	version := "2026.1.0"
	tag := image + ":" + version
	if _, err := docker(ctx, "FROM busybox\nCMD [\"sleep\", \"3600\"]\n", "build", "-q", "-t", tag, "-"); err != nil {
		t.Skipf("cannot build the test image (busybox unavailable?): %v", err)
	}
	dir := privateDir(t)
	composeFile := filepath.Join(dir, "modules", id, "compose.json")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if _, err := os.Stat(composeFile); err == nil {
			if _, err := docker(ctx, "", "compose", "-p", Project(id), "-f", composeFile, "down", "--volumes", "--timeout", "1"); err != nil {
				t.Errorf("cleanup: %v", err)
			}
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

	stdout.Reset()
	if code := Main(ctx, []string{"list", "--dir", dir}, Env{Docker: &CLI{}, Stdout: &stdout, Stderr: &stderr}); code != 0 || !strings.Contains(stdout.String(), "running") {
		t.Errorf("list: exit %d\n%s", code, stdout.String())
	}
}
