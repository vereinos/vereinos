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

// TestIntegrationNeighbours installs a module <id>-db (egress, so its
// network is not internal) and then a "postgres" module <id> with the real
// docker CLI: their networks and volumes must be separate, and <id>-db must
// not reach the database of <id>. Removing one leaves the other running.
// Then install refuses a database network that Compose did not create for
// the module. Needs a reachable Docker daemon; skipped with -short.
func TestIntegrationNeighbours(t *testing.T) {
	docker := dockerRun
	ctx := requireDocker(t)
	if _, err := docker(ctx, "", "pull", "-q", "--", postgresPullRef); err != nil {
		t.Skipf("cannot pull %s: %v", postgresPullRef, err)
	}
	id := testID()
	neighbour := id + "-db"
	foreign := testID()
	image := "vos-test-" + id
	version := "2026.1.0"
	tag := image + ":" + version
	if _, err := docker(ctx, "FROM busybox\nCMD [\"sleep\", \"3600\"]\n", "build", "-q", "-t", tag, "-"); err != nil {
		t.Skipf("cannot build the test image (busybox unavailable?): %v", err)
	}
	dir := privateDir(t)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		for _, m := range []string{id, neighbour, foreign} {
			args := []string{"compose", "-p", Project(m)}
			if f := composePath(dir, m); exists(f) {
				args = append(args, "-f", f)
			}
			if _, err := docker(ctx, "", append(args, "down", "--volumes", "--timeout", "1")...); err != nil {
				t.Logf("cleanup: %v", err)
			}
			for _, n := range []string{Network(m), DBNetwork(m)} {
				_, _ = docker(ctx, "", "network", "rm", n)
			}
			_, _ = docker(ctx, "", "volume", "rm", DBVolume(m))
		}
		if _, err := docker(ctx, "", "image", "rm", "--force", tag); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	manifestFile := func(id, database string, egress bool) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "module.json")
		data := fmt.Sprintf(`{
  "id": %q, "version": %q, "name": {"en": "Integration test"}, "image": %q,
  "permissions": [], "provides": {"rights": []}, "database": %q,
  "resources": {"memory_mb": 64, "cpu": 0.5}, "egress": %v
}`, id, version, image, database, egress)
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	run := func(args ...string) (int, string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Main(ctx, append(args, "--dir", dir), Env{Docker: &CLI{}, Stdout: &stdout, Stderr: &stderr, WaitTimeout: 2 * time.Minute})
		t.Logf("%s: exit %d\n%s%s", strings.Join(args, " "), code, stdout.String(), stderr.String())
		return code, stdout.String(), stderr.String()
	}
	install := func(path string) {
		t.Helper()
		if code, _, _ := run("install", "--manifest", path, "--no-pull", "--allow-rootful"); code != 0 {
			t.Fatal("install failed")
		}
	}
	container := func(m, service string) string {
		t.Helper()
		cid, err := docker(ctx, "", "ps", "-q", "--filter", "label=com.docker.compose.project="+Project(m), "--filter", "label=com.docker.compose.service="+service)
		if err != nil || cid == "" || strings.Contains(cid, "\n") {
			t.Fatalf("container of %s/%s: %q %v", m, service, cid, err)
		}
		return cid
	}
	networks := func(cid string) string {
		t.Helper()
		out, err := docker(ctx, "", "inspect", "--format", "{{range $n, $_ := .NetworkSettings.Networks}}{{$n}} {{end}}", cid)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}

	install(manifestFile(neighbour, "", true))
	install(manifestFile(id, "postgres", false))

	nCID, dbCID := container(neighbour, neighbour), container(id, dbService)
	if got := networks(nCID); got != Network(neighbour) {
		t.Errorf("%s: networks %q, want only %s", neighbour, got, Network(neighbour))
	}
	if got := networks(dbCID); got != DBNetwork(id) {
		t.Errorf("db of %s: networks %q, want only %s", id, got, DBNetwork(id))
	}
	if name, err := docker(ctx, "", "inspect", "--format", "{{.Name}}", dbCID); err != nil || name != "/"+DBContainer(id) {
		t.Errorf("db container name %q %v, want %s", name, err, DBContainer(id))
	}
	dbIP, err := docker(ctx, "", "inspect", "--format", "{{(index .NetworkSettings.Networks \""+DBNetwork(id)+"\").IPAddress}}", dbCID)
	if err != nil || dbIP == "" {
		t.Fatalf("db address: %q %v", dbIP, err)
	}
	for _, target := range []string{"db", DBContainer(id), dbIP} {
		if out, err := docker(ctx, "", "exec", nCID, "nc", "-z", "-w", "3", target, "5432"); err == nil {
			t.Errorf("%s reaches the db of %s via %q: %s", neighbour, id, target, out)
		}
	}

	// Removing the neighbour with its data leaves the database alone.
	if code, _, _ := run("remove", neighbour, "--purge", "--yes"); code != 0 {
		t.Fatal("remove --purge failed")
	}
	if code, out, _ := run("list"); code != 0 || !strings.Contains(out, id+" ") || strings.Contains(out, "(db:") || strings.Contains(out, neighbour) {
		t.Errorf("list after removing %s: exit %d\n%s", neighbour, code, out)
	}
	if internal, err := docker(ctx, "", "network", "inspect", "--format", "{{.Internal}}", DBNetwork(id)); err != nil || internal != "true" {
		t.Errorf("db network after removing %s: %q %v", neighbour, internal, err)
	}

	// A network with the name of the database network, made by someone else.
	if _, err := docker(ctx, "", "network", "create", DBNetwork(foreign)); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := run("install", "--manifest", manifestFile(foreign, "postgres", false), "--no-pull", "--allow-rootful")
	if code != 2 || !strings.Contains(stderr, "network "+DBNetwork(foreign)+" already exists") {
		t.Errorf("install with a foreign network: exit %d", code)
	}
	if out, err := docker(ctx, "", "ps", "-aq", "--filter", "label=com.docker.compose.project="+Project(foreign)); err != nil || out != "" {
		t.Errorf("containers of %s: %q %v", foreign, out, err)
	}
	if exists(filepath.Join(moduleSecretsDir(dir, foreign), passwordName)) {
		t.Errorf("credentials of %s created", foreign)
	}

	if code, _, _ := run("remove", id, "--purge", "--yes"); code != 0 {
		t.Fatal("remove --purge failed")
	}
}
