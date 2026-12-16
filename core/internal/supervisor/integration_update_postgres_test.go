package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
)

// TestIntegrationUpdatePostgres updates a module with database "postgres"
// with the real docker CLI to a version that writes into its database and
// then does not start; it also tries to drop the snapshot
// <name>_preupdate, which its role does not own. The rollback puts the
// snapshot back, and the old version runs with exactly the data from
// before, its database owned by its role again. It
// needs a reachable Docker daemon and is skipped with -short.
func TestIntegrationUpdatePostgres(t *testing.T) {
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
	image := "vos-test-" + id
	versions := []string{"2026.1.0", "2026.1.1"}
	// Writes into the database of the module and tries to drop the
	// snapshot, then exits: Docker restarts it again and again.
	failing, err := json.Marshal([]string{"sh", "-c", `export PGPASSWORD="$(cat "$VOS_DB_PASSWORD_FILE")"; ` +
		`psql -h "$VOS_DB_HOST" -U "$VOS_DB_USER" -d "$VOS_DB_NAME" -c 'INSERT INTO t VALUES (2)'; ` +
		`psql -h "$VOS_DB_HOST" -U "$VOS_DB_USER" -d "$VOS_DB_NAME" -c "DROP DATABASE ${VOS_DB_NAME}_preupdate"; exit 1`})
	if err != nil {
		t.Fatal(err)
	}
	dockerfiles := []string{
		"FROM busybox\nCMD [\"sleep\", \"3600\"]\n",
		"FROM " + postgresPullRef + "\nENTRYPOINT []\nCMD " + string(failing) + "\n",
	}
	for i, v := range versions {
		if _, err := docker(ctx, dockerfiles[i], "build", "-q", "-t", image+":"+v, "-"); err != nil {
			t.Skipf("cannot build the test image: %v", err)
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
		for _, n := range []string{Network(id), DBNetwork(id)} {
			_, _ = docker(ctx, "", "network", "rm", n)
		}
		_, _ = docker(ctx, "", "volume", "rm", DBVolume(id))
		for _, v := range versions {
			if _, err := docker(ctx, "", "image", "rm", "--force", image+":"+v); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})

	manifestFor := func(v string) []byte {
		return []byte(fmt.Sprintf(`{
  "id": %q, "version": %q, "name": {"en": "Integration test"}, "image": %q,
  "permissions": [], "provides": {"rights": []}, "database": "postgres",
  "resources": {"memory_mb": 64, "cpu": 0.5}, "egress": false
}`, id, v, image))
	}
	path := filepath.Join(t.TempDir(), "module.json")
	if err := os.WriteFile(path, manifestFor(versions[0]), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog := filepath.Join(t.TempDir(), "catalog")
	mkdir(t, catalog)
	addCatalogEntry(t, catalog, id, manifestFor(versions[1]))
	recipients := filepath.Join(t.TempDir(), "recipients.txt")
	if _, _, err := backup.Keygen(recipients, time.Now()); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Main(ctx, append(args, "--dir", dir), Env{Docker: &CLI{}, Stdout: &stdout, Stderr: &stderr, WaitTimeout: 2 * time.Minute, SettleTime: 5 * time.Second})
		t.Logf("%s: exit %d\n%s%s", strings.Join(args, " "), code, stdout.String(), stderr.String())
		return code, stdout.String()
	}
	// sql runs statements in the db container, as the module role in its
	// database (over TCP) or as postgres.
	sql := func(asModule bool, statement string) string {
		t.Helper()
		script := `exec psql -U postgres -d postgres -X -tAc "$1"`
		if asModule {
			script = `PGPASSWORD="$(cat /run/secrets/db_password)" exec psql -h 127.0.0.1 -U "$VOS_DB_NAME" -d "$VOS_DB_NAME" -X -v ON_ERROR_STOP=1 -tAc "$1"`
		}
		got, err := docker(ctx, "", "exec", DBContainer(id), "sh", "-c", script, "sh", statement)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	if code, _ := run("install", "--manifest", path, "--no-pull", "--allow-rootful"); code != 0 {
		t.Fatal("install failed")
	}
	sql(true, "CREATE TABLE t (v int); INSERT INTO t VALUES (1)")

	code, stdout := run("update", id, "--catalog", catalog, "--no-pull", "--allow-rootful", "--out-dir", out, "--recipients", recipients)
	if code != 1 || !strings.Contains(stdout, "rolled back to 2026.1.0 with its data from before the update; it is running") {
		t.Fatal("the update was not rolled back with its data")
	}
	if !strings.Contains(stdout, "Delete again what was deleted since then") {
		t.Fatal("no request to erase again")
	}
	if got := sql(false, "SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname = '"+name+"'"); got != name {
		t.Fatalf("owner of the database after the rollback: %q", got)
	}
	if got := sql(true, "SELECT string_agg(v::text, ',' ORDER BY v) FROM t"); got != "1" {
		t.Fatalf("data after the rollback: %q", got)
	}
	if got := sql(false, "SELECT string_agg(datname, ',' ORDER BY datname) FROM pg_database WHERE datname LIKE '"+name+"%'"); got != name {
		t.Fatalf("databases after the rollback: %q", got)
	}
	if st, err := readState(moduleDir(dir, id)); err != nil || st == nil || st.Version != versions[0] {
		t.Fatalf("state after the rollback: %+v %v", st, err)
	}
	if _, err := os.Lstat(updateMarkerPath(dir, id)); err == nil {
		t.Fatal("update mark stays after the rollback")
	}
	cid, err := docker(ctx, "", "ps", "-q", "--filter", "label=com.docker.compose.project="+Project(id), "--filter", "label=com.docker.compose.service="+id, "--filter", "status=running")
	if err != nil || cid == "" {
		t.Fatalf("module not running after the rollback: %v", err)
	}
	if code, _ := run("remove", id, "--purge", "--yes"); code != 0 {
		t.Fatal("remove --purge failed")
	}
}
