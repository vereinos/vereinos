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

	"github.com/vereinos/vereinos/core/internal/backup"
)

// TestIntegrationUpdate updates a busybox module with database "sqlite"
// with the real docker CLI from one locally built version to the next,
// then to a third one that writes into /data and does not start: that one
// is rolled back with the snapshot, and the second version runs with its
// data again; the backup made before the update brings back the same. It needs a reachable Docker
// daemon and is skipped with -short. It touches only the containers,
// networks, volumes and images of its own random module ID.
func TestIntegrationUpdate(t *testing.T) {
	docker := dockerRun
	ctx := requireDocker(t)
	id := testID()
	image := "vos-test-" + id
	versions := []string{"2026.1.0", "2026.1.1", "2026.1.2"}
	dockerfiles := []string{
		"FROM busybox\nRUN mkdir /data && echo seed > /data/seed && chown -R 65532:65532 /data\nCMD [\"sleep\", \"3600\"]\n",
		"FROM busybox\nRUN mkdir /data && echo seed > /data/seed && chown -R 65532:65532 /data\nCMD [\"sh\", \"-c\", \"echo 2 > /data/version && exec sleep 3600\"]\n",
		// Exits at once: Docker restarts it again and again.
		"FROM busybox\nRUN mkdir /data && chown -R 65532:65532 /data\nCMD [\"sh\", \"-c\", \"echo 3 > /data/version; exit 1\"]\n",
	}
	for i, v := range versions {
		if _, err := docker(ctx, dockerfiles[i], "build", "-q", "-t", image+":"+v, "-"); err != nil {
			t.Skipf("cannot build the test image (busybox unavailable?): %v", err)
		}
	}
	dir := privateDir(t)
	out := privateDir(t)
	composeFile := composePath(dir, id)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		args := []string{"compose", "-p", Project(id)}
		if _, err := os.Stat(composeFile); err == nil {
			args = append(args, "-f", composeFile)
		}
		if _, err := docker(ctx, "", append(args, "down", "--volumes", "--timeout", "1")...); err != nil {
			t.Logf("cleanup: %v", err)
		}
		_, _ = docker(ctx, "", "network", "rm", Network(id))
		_, _ = docker(ctx, "", "volume", "rm", Volume(id))
		for _, v := range versions {
			if _, err := docker(ctx, "", "image", "rm", "--force", image+":"+v); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})

	manifestFor := func(v string) []byte {
		return []byte(fmt.Sprintf(`{
  "id": %q, "version": %q, "name": {"en": "Integration test"}, "image": %q,
  "permissions": [], "provides": {"rights": []}, "database": "sqlite",
  "resources": {"memory_mb": 64, "cpu": 0.5}, "egress": false
}`, id, v, image))
	}
	// A catalog without image.json: locally built images have no digest
	// of a registry, so update runs with --no-pull like a development
	// catalog.
	catalogWith := func(v string) string {
		t.Helper()
		c := filepath.Join(t.TempDir(), "catalog")
		mkdir(t, c)
		addCatalogEntry(t, c, id, manifestFor(v))
		return c
	}
	path := filepath.Join(t.TempDir(), "module.json")
	if err := os.WriteFile(path, manifestFor(versions[0]), 0o600); err != nil {
		t.Fatal(err)
	}
	keys := t.TempDir()
	recipients := filepath.Join(keys, "recipients.txt")
	identity, _, err := backup.Keygen(recipients, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	idFile := filepath.Join(keys, "identity.txt")
	if err := os.WriteFile(idFile, []byte(identity), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) (int, string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args = append(args, "--dir", dir)
		code := Main(ctx, args, Env{Docker: &CLI{}, Stdout: &stdout, Stderr: &stderr, WaitTimeout: time.Minute, SettleTime: 5 * time.Second})
		t.Logf("%s: exit %d\n%s%s", strings.Join(args, " "), code, stdout.String(), stderr.String())
		return code, stdout.String(), stderr.String()
	}
	update := func(v string) (int, string, string) {
		t.Helper()
		return run("update", id, "--catalog", catalogWith(v), "--no-pull", "--allow-rootful", "--out-dir", out, "--recipients", recipients)
	}
	running := func() string {
		t.Helper()
		cid, err := docker(ctx, "", "ps", "-q", "--filter", "label=com.docker.compose.project="+Project(id), "--filter", "label=com.docker.compose.service="+id, "--filter", "status=running")
		if err != nil {
			t.Fatal(err)
		}
		return cid
	}
	sh := func(script string) string {
		t.Helper()
		cid := running()
		if cid == "" {
			t.Fatal("module not running")
		}
		out, err := docker(ctx, "", "exec", cid, "sh", "-c", script)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	state := func() *State {
		t.Helper()
		st, err := readState(moduleDir(dir, id))
		if err != nil || st == nil {
			t.Fatalf("state: %+v %v", st, err)
		}
		return st
	}

	if code, _, _ := run("install", "--manifest", path, "--no-pull", "--allow-rootful"); code != 0 {
		t.Fatal("install failed")
	}
	sh("echo kept > /data/kept")
	first := state()

	// Same version: up to date, nothing happens.
	if code, stdout, _ := update(versions[0]); code != 0 || !strings.Contains(stdout, "is up to date") {
		t.Fatal("update to the same version")
	}

	code, stdout, _ := update(versions[1])
	if code != 0 || !strings.Contains(stdout, "updated from 2026.1.0 to 2026.1.1") {
		t.Fatal("update to the second version failed")
	}
	if got := sh("cat /data/kept /data/version"); got != "kept\n2" {
		t.Fatalf("data after the update: %q", got)
	}
	second := state()
	if second.Version != versions[1] || second.Digest == first.Digest || !second.InstalledAt.Equal(first.InstalledAt) || second.UpdatedAt.IsZero() {
		t.Fatalf("state after the update: %+v", second)
	}
	sh("echo second > /data/kept")

	// One second later, so the backup gets its own name.
	time.Sleep(1100 * time.Millisecond)
	code, stdout, _ = update(versions[2])
	if code != 1 || !strings.Contains(stdout, "rolled back to 2026.1.1 with its data from before the update; it is running") {
		t.Fatal("the update to the third version was not rolled back with its data")
	}
	if !strings.Contains(stdout, "Delete again what was deleted since then") {
		t.Fatal("no request to erase again")
	}
	// Version 3 wrote "3" before it exited; the snapshot brought back
	// what version 2 left.
	if got := sh("cat /data/kept /data/version"); got != "second\n2" {
		t.Fatalf("data after the rollback: %q", got)
	}
	if st := state(); st.Version != versions[1] || st.Digest != second.Digest {
		t.Fatalf("state after the rollback: %+v", st)
	}
	for _, p := range []string{updateMarkerPath(dir, id), snapshotDir(dir, id)} {
		if _, err := os.Lstat(p); err == nil {
			t.Fatalf("%s stays after the rollback", p)
		}
	}
	// The backup from before the update is still there and fits.
	var archive string
	for _, line := range strings.Split(stdout, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "Backup before the update: "); ok {
			archive = rest
		}
	}
	if archive == "" {
		t.Fatalf("no backup named:\n%s", stdout)
	}
	sh("echo third > /data/kept")
	if code, _, _ := run("backup", "restore", archive, "--identity", idFile, "--yes", "--out-dir", out, "--recipients", recipients); code != 0 {
		t.Fatal("restore of the backup before the update failed")
	}
	if got := sh("cat /data/kept /data/version"); got != "second\n2" {
		t.Fatalf("data after the restore: %q", got)
	}
	if code, _, _ := run("remove", id, "--purge", "--yes"); code != 0 {
		t.Fatal("remove --purge failed")
	}
}
