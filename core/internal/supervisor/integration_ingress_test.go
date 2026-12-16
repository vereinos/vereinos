//go:build unix

package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestIntegrationRelay installs a busybox module with a surface and no
// internet, reaches it through the socket of its relay and removes it. It
// needs a reachable Docker daemon and the go command (it builds a static
// vos-supervisor as the relay); it is skipped with -short. Paths must be
// the same for the daemon: run it on the host, or with TMPDIR mounted at
// the same path.
func TestIntegrationRelay(t *testing.T) {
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
		_, _ = dockerRun(ctx, "", "image", "rm", "--force", tag)
		if relayTag != "" {
			_, _ = dockerRun(ctx, "", "image", "rm", "--force", relayTag)
		}
		// The relay's socket belongs to its user; the test may delete it.
		_ = os.RemoveAll(filepath.Join(idir, id))
	})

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
			Executable: func() (string, error) { return bin, nil }})
		t.Logf("%s: exit %d\n%s%s", strings.Join(args, " "), code, stdout.String(), stderr.String())
		return code
	}
	if code := run("install", "--manifest", path, "--no-pull", "--allow-rootful"); code != 0 {
		t.Fatalf("install: exit %d", code)
	}
	b, err := checkRelayBinary(Env{Executable: func() (string, error) { return bin, nil }})
	if err != nil {
		t.Fatal(err)
	}
	relayTag = b.tag

	socket := filepath.Join(idir, id, RelaySocketName)
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
	var body []byte
	deadline := time.Now().Add(30 * time.Second)
	for {
		resp, err := client.Get("http://" + id + "/")
		if err == nil {
			body, err = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if err == nil && resp.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("module not reachable through %s: %v", socket, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if strings.TrimSpace(string(body)) != "hello from "+id {
		t.Fatalf("answer: %q", body)
	}
	if fi, err := os.Lstat(socket); err != nil || fi.Mode().Perm() != 0o666 {
		t.Errorf("socket: %v %v", fi, err)
	}

	inspect := func(service string) (mounts []string, networks map[string]any, ports map[string]any, dns []string) {
		t.Helper()
		cid, err := dockerRun(ctx, "", "ps", "-q", "--filter", "label=com.docker.compose.project="+Project(id), "--filter", "label=com.docker.compose.service="+service)
		if err != nil || cid == "" || strings.Contains(cid, "\n") {
			t.Fatalf("container of %s: %q %v", service, cid, err)
		}
		out, err := dockerRun(ctx, "", "inspect", "--format", "{{json .}}", cid)
		if err != nil {
			t.Fatal(err)
		}
		var c struct {
			HostConfig struct {
				PortBindings map[string]any
				DNSSearch    []string `json:"DnsSearch"`
				DNSOptions   []string `json:"DnsOptions"`
			}
			NetworkSettings struct{ Networks map[string]any }
			Mounts          []struct{ Source, Destination string }
		}
		if err := json.Unmarshal([]byte(out), &c); err != nil {
			t.Fatal(err)
		}
		for _, m := range c.Mounts {
			mounts = append(mounts, m.Source+":"+m.Destination)
		}
		return mounts, c.NetworkSettings.Networks, c.HostConfig.PortBindings, append(c.HostConfig.DNSSearch, c.HostConfig.DNSOptions...)
	}
	// The module has no mount and only its internal network.
	mounts, nets, ports, dns := inspect(id)
	if len(mounts) != 0 || len(nets) != 1 || nets[Network(id)] == nil || len(ports) != 0 {
		t.Errorf("module: mounts %v, networks %v, ports %v", mounts, nets, ports)
	}
	if internal, err := dockerRun(ctx, "", "network", "inspect", "--format", "{{.Internal}}", Network(id)); err != nil || internal != "true" {
		t.Errorf("network internal: %q %v", internal, err)
	}
	// Module and relay resolve names only in their network (search ".", ndots).
	if !slices.Equal(dns, []string{".", "ndots:1"}) {
		t.Errorf("module DNS: %v", dns)
	}
	// The relay has exactly its socket directory and no port either.
	mounts, nets, ports, dns = inspect(relayService)
	if !slices.Equal(dns, []string{".", "ndots:1"}) {
		t.Errorf("relay DNS: %v", dns)
	}
	if len(mounts) != 1 || mounts[0] != filepath.Join(idir, id)+":"+relayMount || len(nets) != 1 || len(ports) != 0 {
		t.Errorf("relay: mounts %v, networks %v, ports %v", mounts, nets, ports)
	}
	// The module reaches the core under the alias of the relay.
	if n, _ := nets[Network(id)].(map[string]any); !containsAny(n["Aliases"], relayCoreAlias) {
		t.Errorf("relay aliases: %v", nets[Network(id)])
	}
	// No internet for the module.
	if out, err := dockerRun(ctx, "", "compose", "-p", Project(id), "-f", composePath(dir, id), "exec", "-T", id,
		"wget", "-q", "-T", "3", "-O", "-", "http://1.1.1.1/"); err == nil {
		t.Errorf("module reached the internet: %q", out)
	}

	// The way back: a server on core.sock, as vos-core would listen, is
	// what the module reaches under VOS_CORE_URL.
	coreSock := filepath.Join(idir, id, CoreSocketName)
	ln, err := net.Listen("unix", coreSock)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(coreSock, 0o666); err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "core answers "+r.URL.Path)
	})}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()
	if env, err := dockerRun(ctx, "", "compose", "-p", Project(id), "-f", composePath(dir, id), "exec", "-T", id, "printenv", "VOS_CORE_URL"); err != nil || env != "http://core:8080" {
		t.Errorf("VOS_CORE_URL in the module: %q %v", env, err)
	}
	// No search domain of the host, and Docker's resolver keeps "core".
	if rc, err := dockerRun(ctx, "", "compose", "-p", Project(id), "-f", composePath(dir, id), "exec", "-T", id, "cat", "/etc/resolv.conf"); err != nil ||
		regexp.MustCompile(`(?m)^\s*(search|domain)\s`).MatchString(rc) || !regexp.MustCompile(`(?m)^options .*\bndots:1\b`).MatchString(rc) {
		t.Errorf("resolv.conf of the module: %v\n%s", err, rc)
	}
	var out string
	deadline = time.Now().Add(30 * time.Second)
	for {
		out, err = dockerRun(ctx, "", "compose", "-p", Project(id), "-f", composePath(dir, id), "exec", "-T", id,
			"wget", "-q", "-T", "3", "-O", "-", "http://core:8080/x")
		if err == nil || time.Now().After(deadline) {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if err != nil || out != "core answers /x" {
		t.Fatalf("module to core: %q %v", out, err)
	}
	_ = srv.Close()

	if code := run("remove", id); code != 0 {
		t.Fatalf("remove: exit %d", code)
	}
	if _, err := os.Lstat(filepath.Join(idir, id)); !os.IsNotExist(err) {
		t.Fatalf("socket directory left after remove: %v", err)
	}
	if out, err := dockerRun(ctx, "", "ps", "-aq", "--filter", "label=com.docker.compose.project="+Project(id)); err != nil || out != "" {
		t.Errorf("containers left: %q %v", out, err)
	}
}

// containsAny reports whether v, a JSON array, holds s.
func containsAny(v any, s string) bool {
	list, _ := v.([]any)
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// buildSupervisor builds vos-supervisor without cgo, as the release does.
func buildSupervisor(t *testing.T, ctx context.Context) string {
	t.Helper()
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go command is needed to build the relay")
	}
	out := filepath.Join(t.TempDir(), "vos-supervisor")
	cmd := exec.CommandContext(ctx, gobin, "build", "-o", out, "github.com/vereinos/vereinos/core/cmd/vos-supervisor")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build vos-supervisor: %v\n%s", err, msg)
	}
	return out
}
