package supervisor

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
)

// TestIntegrationBackup installs a busybox module with database "postgres"
// with the real docker CLI, backs up its database, deletes a row and
// restores it. A damaged backup, a failing pg_restore and a crafted dump
// that tries RESET ROLE and CREATE ROLE leave the database as it is, and
// the module keeps running. It needs a reachable
// Docker daemon and is skipped with -short.
func TestIntegrationBackup(t *testing.T) {
	docker := dockerRun
	ctx := requireDocker(t)
	if _, err := docker(ctx, "", "pull", "-q", "--", postgresPullRef); err != nil {
		t.Skipf("cannot pull %s: %v", postgresPullRef, err)
	}
	id := testID()
	name, err := dbName(id)
	if err != nil {
		t.Fatal(err)
	}
	version := "2026.1.0"
	tag := "vos-test-" + id + ":" + version
	if _, err := docker(ctx, "FROM busybox\nCMD [\"sleep\", \"3600\"]\n", "build", "-q", "-t", tag, "-"); err != nil {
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
		for _, n := range []string{Network(id), DBNetwork(id)} {
			_, _ = docker(ctx, "", "network", "rm", n)
		}
		_, _ = docker(ctx, "", "volume", "rm", DBVolume(id))
		if _, err := docker(ctx, "", "image", "rm", "--force", tag); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	manifestJSON := fmt.Sprintf(`{
  "id": %q, "version": %q, "name": {"en": "Integration test"}, "image": %q,
  "permissions": [], "provides": {"rights": []}, "database": "postgres",
  "resources": {"memory_mb": 64, "cpu": 0.5}, "egress": false
}`, id, version, "vos-test-"+id)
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

	run := func(args ...string) (int, string) {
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
		if strings.Contains(stderr.String(), "AGE-SECRET-KEY") {
			t.Fatal("identity in the log")
		}
		return code, stdout.String()
	}
	dbContainer := func() string {
		t.Helper()
		cid, err := docker(ctx, "", "ps", "-q", "--filter", "label=com.docker.compose.project="+Project(id), "--filter", "label=com.docker.compose.service="+dbService)
		if err != nil || cid == "" {
			t.Fatalf("db container: %q %v", cid, err)
		}
		return cid
	}
	moduleRunning := func(what string) {
		t.Helper()
		cid, err := docker(ctx, "", "ps", "-q", "--filter", "label=com.docker.compose.project="+Project(id), "--filter", "label=com.docker.compose.service="+id, "--filter", "status=running")
		if err != nil || cid == "" {
			t.Fatalf("%s: module not running: %q %v", what, cid, err)
		}
	}
	// psql logs in over TCP as the module role, like the module does.
	psql := func(sql string) (string, error) {
		return docker(ctx, "", "exec", dbContainer(), "sh", "-c",
			`PGPASSWORD="$(cat /run/secrets/db_password)" exec psql -h 127.0.0.1 -U "$VOS_DB_NAME" -d "$VOS_DB_NAME" -v ON_ERROR_STOP=1 -tAc "$1"`, "sh", sql)
	}
	rows := func(what string) string {
		t.Helper()
		out, err := psql("SELECT string_agg(v, ',' ORDER BY v) FROM probe")
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		return out
	}
	databases := func() string {
		t.Helper()
		out, err := docker(ctx, "", "exec", dbContainer(), "psql", "-U", "postgres", "-d", "postgres", "-tAc",
			"SELECT string_agg(datname, ',' ORDER BY datname) FROM pg_database WHERE datname LIKE '"+name+"%'")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	if code, _ := run("install", "--manifest", path, "--no-pull", "--allow-rootful"); code != 0 {
		t.Fatal("install failed")
	}
	if _, err := psql("CREATE TABLE probe (v text PRIMARY KEY); INSERT INTO probe VALUES ('kept'), ('deleted'); CREATE INDEX probe_v ON probe (lower(v)); CREATE VIEW probe_view AS SELECT v FROM probe; CREATE SEQUENCE probe_seq; COMMENT ON TABLE probe IS 'test'"); err != nil {
		t.Fatal(err)
	}
	code, stdout := run("backup", "create", id, "--out-dir", out, "--recipients", recipients)
	if code != 0 {
		t.Fatal("backup create failed")
	}
	archive := strings.TrimSpace(stdout)
	if code, _ := run("backup", "verify", archive, "--identity", idFile); code != 0 {
		t.Fatal("backup verify failed")
	}

	if _, err := psql("DELETE FROM probe WHERE v = 'deleted'; INSERT INTO probe VALUES ('later')"); err != nil {
		t.Fatal(err)
	}
	if code, _ := run("backup", "restore", archive, "--identity", idFile, "--yes"); code != 0 {
		t.Fatal("backup restore failed")
	}
	moduleRunning("after restore")
	if got := rows("after restore"); got != "deleted,kept" {
		t.Fatalf("rows after restore: %q, want deleted,kept", got)
	}
	if got := databases(); got != name {
		t.Fatalf("databases after restore: %q, want only %s", got, name)
	}
	// The restored database belongs to the module role and stays closed to others.
	if out, err := psql("SELECT pg_get_userbyid(datdba) = current_user, has_database_privilege('public', current_database(), 'CONNECT') FROM pg_database WHERE datname = current_database()"); err != nil || out != "t|f" {
		t.Fatalf("owner and CONNECT of the restored database: %q %v", out, err)
	}
	if _, err := psql("INSERT INTO probe VALUES ('after')"); err != nil {
		t.Fatalf("module role cannot write the restored table: %v", err)
	}

	// A damaged backup: exit 3, nothing changes.
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 1
	damaged := filepath.Join(t.TempDir(), filepath.Base(archive))
	if err := os.WriteFile(damaged, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _ := run("backup", "restore", damaged, "--identity", idFile, "--yes"); code != exitCorrupt {
		t.Fatalf("damaged backup: exit %d, want %d", code, exitCorrupt)
	}
	if got := rows("after the damaged backup"); got != "after,deleted,kept" {
		t.Fatalf("rows after the damaged backup: %q", got)
	}
	moduleRunning("after the damaged backup")

	// pg_restore fails on a dump that is none: the old data stays, the
	// module runs again, no _restore database is left.
	rs, err := backup.ReadRecipients(recipients)
	if err != nil {
		t.Fatal(err)
	}
	junk := filepath.Join(t.TempDir(), "dump")
	if err := os.WriteFile(junk, []byte("PGDMP this is not a dump"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := backup.Create(t.TempDir(), rs, backup.Manifest{Kind: backup.ModuleKind(id), ID: id, Version: version, CreatedAt: time.Now()},
		[]backup.Entry{{Name: dumpEntry, Path: junk}})
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := run("backup", "restore", res.Path, "--identity", idFile, "--yes"); code != exitRuntime {
		t.Fatalf("broken dump: exit %d, want %d", code, exitRuntime)
	}
	moduleRunning("after the failed pg_restore")
	if got := rows("after the failed pg_restore"); got != "after,deleted,kept" {
		t.Fatalf("rows after the failed pg_restore: %q", got)
	}
	if got := databases(); got != name {
		t.Fatalf("databases after the failed pg_restore: %q, want only %s", got, name)
	}

	// A crafted dump that leaves the module role on restore: the
	// definition of a comment in the table of contents of a real dump is
	// replaced by RESET ROLE and CREATE ROLE of the same length. pg_restore
	// logs in as the module role, so RESET ROLE stays the module role,
	// CREATE ROLE is refused, and the restore ends with exit code 1.
	evilRole := name + "_evil"
	filler := "vos-probe-" + strings.Repeat("x", 80)
	if _, err := psql("COMMENT ON TABLE probe IS '" + filler + "'"); err != nil {
		t.Fatal(err)
	}
	var dump bytes.Buffer
	pgDump := exec.CommandContext(ctx, "docker", "exec", dbContainer(), "pg_dump", "--format=custom", "-U", "postgres", "-d", name)
	pgDump.Stdout = &dump
	if err := pgDump.Run(); err != nil {
		t.Fatal(err)
	}
	comment := []byte("COMMENT ON TABLE public.probe IS '" + filler + "';")
	attack := []byte("RESET ROLE; CREATE ROLE " + evilRole + " SUPERUSER LOGIN;")
	if n := bytes.Count(dump.Bytes(), comment); n != 1 || len(attack) > len(comment) {
		t.Fatalf("comment %d times in the dump, attack %d of %d bytes", n, len(attack), len(comment))
	}
	attack = append(attack, bytes.Repeat([]byte(" "), len(comment)-len(attack))...)
	crafted := filepath.Join(t.TempDir(), "dump")
	if err := os.WriteFile(crafted, bytes.Replace(dump.Bytes(), comment, attack, 1), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err = backup.Create(t.TempDir(), rs, backup.Manifest{Kind: backup.ModuleKind(id), ID: id, Version: version, CreatedAt: time.Now()},
		[]backup.Entry{{Name: dumpEntry, Path: crafted}})
	if err != nil {
		t.Fatal(err)
	}
	since := time.Now().Add(-time.Second).UTC().Format(time.RFC3339)
	if code, _ := run("backup", "restore", res.Path, "--identity", idFile, "--yes"); code != exitRuntime {
		t.Fatalf("crafted dump: exit %d, want %d", code, exitRuntime)
	}
	// It failed at CREATE ROLE, not at the format of the dump (PostgreSQL
	// logs to stderr).
	if logs, err := exec.CommandContext(ctx, "docker", "logs", "--since", since, dbContainer()).CombinedOutput(); err != nil ||
		!bytes.Contains(logs, []byte("permission denied to create role")) {
		t.Fatalf("log of db after the crafted dump: %v\n%s", err, logs)
	}
	if out, err := docker(ctx, "", "exec", dbContainer(), "psql", "-U", "postgres", "-d", "postgres", "-tAc",
		"SELECT count(*) FROM pg_roles WHERE rolname = '"+evilRole+"'"); err != nil || out != "0" {
		t.Fatalf("role %s after the crafted dump: %q %v", evilRole, out, err)
	}
	moduleRunning("after the crafted dump")
	if got := rows("after the crafted dump"); got != "after,deleted,kept" {
		t.Fatalf("rows after the crafted dump: %q", got)
	}
	if got := databases(); got != name {
		t.Fatalf("databases after the crafted dump: %q, want only %s", got, name)
	}

	if code, _ := run("remove", id, "--purge", "--yes"); code != 0 {
		t.Fatal("remove --purge failed")
	}
}
