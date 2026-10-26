//go:build unix

package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestIntegrationRelayTCP installs a busybox module with a surface and no
// internet with its relay over TCP (development, --dev-relay-port),
// reaches it on 127.0.0.1:h of the host and removes it. Like
// TestIntegrationRelay it needs Docker and the go command and is skipped
// with -short; run in a container, it needs the network of the host for
// 127.0.0.1:h. The way back over host.docker.internal is Docker Desktop's
// and is not tested here (on Linux it does not reach 127.0.0.1).
func TestIntegrationRelayTCP(t *testing.T) {
	ctx := requireDocker(t)
	bin := buildSupervisor(t, ctx)

	id := testID()
	image := "vos-test-" + id
	version := "2026.1.0"
	tag := image + ":" + version
	dockerfile := "FROM busybox\nRUN mkdir /www && echo 'hello from " + id + "' > /www/index.html\n" +
		"CMD [\"httpd\", \"-f\", \"-p\", \"3000\", \"-h\", \"/www\"]\n"
	if _, err := dockerRun(ctx, dockerfile, "build", "-q", "-t", tag, "-"); err != nil {
		t.Skipf("cannot build the test image (busybox unavailable?): %v", err)
	}
	dir := privateDir(t)
	idir := filepath.Join(privateDir(t), "ingress")
	relayTag := ""
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_, _ = dockerRun(ctx, "", "compose", "-p", Project(id), "-f", composePath(dir, id), "down", "--timeout", "1")
		_, _ = dockerRun(ctx, "", "network", "rm", Network(id))
		_, _ = dockerRun(ctx, "", "network", "rm", RelayNetwork(id))
		_, _ = dockerRun(ctx, "", "image", "rm", "--force", tag)
		if relayTag != "" {
			_, _ = dockerRun(ctx, "", "image", "rm", "--force", relayTag)
		}
	})
	h := freeRelayPair(t)

	manifestJSON := fmt.Sprintf(`{
  "id": %q, "version": %q, "name": {"en": "Relay test"}, "image": %q,
  "ingress": {"port": 3000, "path": "/"},
  "permissions": [], "provides": {"rights": []}, "database": "",
  "resources": {"memory_mb": 64, "cpu": 0.5}, "egress": false
}`, id, version, image)
	path := filepath.Join(t.TempDir(), "module.json")
	if err := os.WriteFile(path, []byte(manifestJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) int {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Main(ctx, append(args, "--dir", dir, "--ingress-dir", idir), Env{Docker: &CLI{}, Stdout: &stdout, Stderr: &stderr,
			Executable: func() (string, error) { return "/nonexistent/vos-supervisor.exe", nil }})
		t.Logf("%s: exit %d\n%s%s", strings.Join(args, " "), code, stdout.String(), stderr.String())
		return code
	}
	// The own binary is not usable (as vos-supervisor.exe on Windows); the
	// relay comes from --relay-binary.
	if code := run("install", "--manifest", path, "--no-pull", "--allow-rootful", "--dev-relay-port", strconv.Itoa(h), "--relay-binary", bin); code != 0 {
		t.Fatalf("install: exit %d", code)
	}
	b, err := checkRelayBinary(Env{Executable: func() (string, error) { return bin, nil }})
	if err != nil {
		t.Fatal(err)
	}
	relayTag = b.tag
	if _, err := os.Lstat(idir); !os.IsNotExist(err) {
		t.Errorf("socket directory made over TCP: %v", err)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	var body []byte
	deadline := time.Now().Add(30 * time.Second)
	for {
		resp, err := client.Get("http://127.0.0.1:" + strconv.Itoa(h) + "/")
		if err == nil {
			body, err = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if err == nil && resp.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("module not reachable on 127.0.0.1:%d: %v", h, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if strings.TrimSpace(string(body)) != "hello from "+id {
		t.Fatalf("answer: %q", body)
	}

	type container struct {
		HostConfig struct {
			PortBindings map[string][]struct{ HostIP, HostPort string }
			ExtraHosts   []string
		}
		NetworkSettings struct{ Networks map[string]any }
		Mounts          []struct{ Source, Destination string }
	}
	inspect := func(service string) container {
		t.Helper()
		cid, err := dockerRun(ctx, "", "ps", "-q", "--filter", "label=com.docker.compose.project="+Project(id), "--filter", "label=com.docker.compose.service="+service)
		if err != nil || cid == "" || strings.Contains(cid, "\n") {
			t.Fatalf("container of %s: %q %v", service, cid, err)
		}
		out, err := dockerRun(ctx, "", "inspect", "--format", "{{json .}}", cid)
		if err != nil {
			t.Fatal(err)
		}
		var c container
		if err := json.Unmarshal([]byte(out), &c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	rel := inspect(relayService)
	wantPorts := map[string][]struct{ HostIP, HostPort string }{"8081/tcp": {{HostIP: "127.0.0.1", HostPort: strconv.Itoa(h)}}}
	if fmt.Sprint(rel.HostConfig.PortBindings) != fmt.Sprint(wantPorts) {
		t.Errorf("relay ports: %v", rel.HostConfig.PortBindings)
	}
	nets := slices.Sorted(func(yield func(string) bool) {
		for n := range rel.NetworkSettings.Networks {
			if !yield(n) {
				return
			}
		}
	})
	if !slices.Equal(nets, []string{Network(id), RelayNetwork(id)}) || len(rel.Mounts) != 0 {
		t.Errorf("relay: networks %v, mounts %v", nets, rel.Mounts)
	}
	if !slices.Contains(rel.HostConfig.ExtraHosts, "host.docker.internal:host-gateway") {
		t.Errorf("relay extra hosts: %v", rel.HostConfig.ExtraHosts)
	}
	mod := inspect(id)
	if len(mod.NetworkSettings.Networks) != 1 || mod.NetworkSettings.Networks[Network(id)] == nil || len(mod.HostConfig.PortBindings) != 0 || len(mod.Mounts) != 0 {
		t.Errorf("module: networks %v, ports %v, mounts %v", mod.NetworkSettings.Networks, mod.HostConfig.PortBindings, mod.Mounts)
	}
	if internal, err := dockerRun(ctx, "", "network", "inspect", "--format", "{{.Internal}}", Network(id)); err != nil || internal != "true" {
		t.Errorf("module network internal: %q %v", internal, err)
	}

	if code := run("remove", id); code != 0 {
		t.Fatalf("remove: exit %d", code)
	}
	if out, err := dockerRun(ctx, "", "network", "ls", "-q", "--filter", "name=^"+RelayNetwork(id)+"$"); err != nil || out != "" {
		t.Errorf("relay network left: %q %v", out, err)
	}
	if c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(h), time.Second); err == nil {
		_ = c.Close()
		t.Error("port still open after remove")
	}
}

// freeRelayPair returns an even port h with h and h+1 free on 127.0.0.1.
func freeRelayPair(t *testing.T) int {
	t.Helper()
	for range 100 {
		h := 20000 + 2*rand.IntN(10000)
		ok := true
		for _, p := range []int{h, h + 1} {
			ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p))
			if err != nil {
				ok = false
				break
			}
			_ = ln.Close()
		}
		if ok {
			return h
		}
	}
	t.Fatal("no free pair of ports")
	return 0
}
