package supervisor

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
)

// TestIntegrationBackupSQLite installs a busybox module with database
// "sqlite" with the real docker CLI, backs up its data volume, changes and
// deletes files and restores it. It checks the two assumptions the cold
// backup rests on: docker cp -a writes into the volume of a container that
// is only created and has a read-only root, and Compose fills the new
// volume from the image (so /data belongs to the module's user again). It
// needs a reachable Docker daemon and is skipped with -short.
func TestIntegrationBackupSQLite(t *testing.T) {
	docker := dockerRun
	ctx := requireDocker(t)
	id := testID()
	version := "2026.1.0"
	image := "vos-test-" + id
	tag := image + ":" + version
	if _, err := docker(ctx, "FROM busybox\nRUN mkdir /data && echo seed > /data/seed && chown -R 65532:65532 /data\nCMD [\"sleep\", \"3600\"]\n", "build", "-q", "-t", tag, "-"); err != nil {
		t.Skipf("cannot build the test image (busybox unavailable?): %v", err)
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
		if args[1] != "verify" {
			args = append(args, "--dir", dir)
		}
		code := Main(ctx, args, Env{Docker: &CLI{}, Stdout: &stdout, Stderr: &stderr, WaitTimeout: 2 * time.Minute})
		t.Logf("%s: exit %d\n%s%s", strings.Join(args, " "), code, stdout.String(), stderr.String())
		if left, _ := filepath.Glob(filepath.Join(dir, backupTmpName, "*")); len(left) > 0 {
			t.Fatalf("backup-tmp not empty after %s: %v", args[1], left)
		}
		if strings.Contains(stderr.String(), personalName) || strings.Contains(stdout.String(), personalName) {
			t.Fatalf("a name from the volume in the output of %s", args[1])
		}
		return code, stdout.String(), stderr.String()
	}
	container := func(what string) string {
		t.Helper()
		cid, err := docker(ctx, "", "ps", "-q", "--filter", "label=com.docker.compose.project="+Project(id), "--filter", "label=com.docker.compose.service="+id, "--filter", "status=running")
		if err != nil || cid == "" {
			t.Fatalf("%s: module not running: %q %v", what, cid, err)
		}
		return cid
	}
	sh := func(script string) string {
		t.Helper()
		out, err := docker(ctx, "", "exec", container("exec"), "sh", "-c", script)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	if code, _, _ := run("install", "--manifest", path, "--no-pull", "--allow-rootful"); code != 0 {
		t.Fatal("install failed")
	}
	if got := sh("cat /data/seed"); got != "seed" {
		t.Fatalf("volume not filled from the image at install: %q", got)
	}
	sh("echo kept > /data/kept && chmod 4755 /data/kept && echo old > /data/changed && echo old > /data/deleted && " +
		"mkdir -p /data/files/deep && echo attachment > /data/files/deep/" + personalName + " && ln -s /etc/passwd /data/link && rm /data/seed")

	// The backups of the module in out, oldest first: the names end with
	// the time. Not from stdout, whose lines may change.
	backups := func() []string {
		t.Helper()
		files, err := filepath.Glob(filepath.Join(out, "vereinos-module-"+id+"-*.tar.age"))
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(files)
		return files
	}
	code, _, stderr := run("backup", "create", id, "--out-dir", out, "--recipients", recipients)
	if code != 0 {
		t.Fatal("backup create failed")
	}
	if !strings.Contains(stderr, "skipped=1") {
		t.Errorf("the symlink was not reported as skipped:\n%s", stderr)
	}
	created := backups()
	if len(created) != 1 {
		t.Fatalf("backups in %s after create: %v", out, created)
	}
	archive := created[0]
	container("after backup create")
	if code, _, _ := run("backup", "verify", archive, "--identity", idFile); code != 0 {
		t.Fatal("backup verify failed")
	}

	sh("echo new > /data/changed && rm /data/deleted && echo later > /data/added")
	// One second later, so the backup of the data before gets its own name.
	time.Sleep(1100 * time.Millisecond)
	code, _, _ = run("backup", "restore", archive, "--identity", idFile, "--yes", "--out-dir", out, "--recipients", recipients)
	if code != 0 {
		t.Fatal("backup restore failed")
	}
	container("after restore")
	got := sh("cd /data && for f in kept changed deleted files/deep/" + personalName + "; do echo \"$f=$(cat $f)\"; done; ls -A")
	// seed is back: Compose fills the new volume from the image first.
	want := "kept=kept\nchanged=old\ndeleted=old\nfiles/deep/" + personalName + "=attachment\nchanged\ndeleted\nfiles\nkept\nseed"
	if got != want {
		t.Fatalf("/data after restore:\n%s\nwant:\n%s", got, want)
	}
	if owners := sh("find /data -exec stat -c %u:%g {} \\; | sort -u"); owners != "65532:65532" {
		t.Fatalf("owners in /data after restore: %q", owners)
	}
	if mode := sh("stat -c %a /data/kept"); mode != "755" {
		t.Fatalf("mode of a setuid file after restore: %s", mode)
	}
	// The module can write again: /data itself belongs to it.
	sh("echo after > /data/after")

	all := backups()
	if len(all) != 2 || all[0] != archive {
		t.Fatalf("backups in %s: %v, want the backup and the one of the data before", out, all)
	}
	before := all[1]
	if code, _, _ := run("backup", "verify", before, "--identity", idFile); code != 0 {
		t.Fatalf("backup of the data before %q not intact", before)
	}

	// A damaged backup: exit 3, the data stays.
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 1
	damaged := filepath.Join(t.TempDir(), filepath.Base(archive))
	if err := os.WriteFile(damaged, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := run("backup", "restore", damaged, "--identity", idFile, "--yes", "--out-dir", out, "--recipients", recipients); code != exitCorrupt {
		t.Fatalf("damaged backup: exit %d, want %d", code, exitCorrupt)
	}
	if got := sh("cat /data/after"); got != "after" {
		t.Fatalf("data after the damaged backup: %q", got)
	}

	// A stopped module is backed up and stays stopped.
	if code, _, _ := run("stop", id); code != 0 {
		t.Fatal("stop failed")
	}
	time.Sleep(1100 * time.Millisecond)
	if code, _, _ := run("backup", "create", id, "--out-dir", out, "--recipients", recipients); code != 0 {
		t.Fatal("backup of the stopped module failed")
	}
	if cid, err := docker(ctx, "", "ps", "-q", "--filter", "label=com.docker.compose.project="+Project(id), "--filter", "status=running"); err != nil || cid != "" {
		t.Fatalf("stopped module runs after the backup: %q %v", cid, err)
	}

	if code, _, _ := run("remove", id, "--purge", "--yes"); code != 0 {
		t.Fatal("remove --purge failed")
	}
}
