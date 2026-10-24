package supervisor

import (
	"bytes"
	"context"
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

// TestIntegrationPostgres installs a busybox module with database
// "postgres" with the real docker CLI and checks the db service: hardening,
// network isolation, the module role, data across stop, start and remove,
// and that remove --purge leaves nothing behind. It needs a reachable
// Docker daemon and is skipped with -short.
func TestIntegrationPostgres(t *testing.T) {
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
	version := "2026.1.0"
	tag := image + ":" + version
	if _, err := docker(ctx, "FROM busybox\nCMD [\"sleep\", \"3600\"]\n", "build", "-q", "-t", tag, "-"); err != nil {
		t.Skipf("cannot build the test image (busybox unavailable?): %v", err)
	}
	dir := privateDir(t)
	sdir := moduleSecretsDir(dir, id)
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
}`, id, version, image)
	path := filepath.Join(t.TempDir(), "module.json")
	if err := os.WriteFile(path, []byte(manifestJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Main(ctx, append(args, "--dir", dir), Env{Docker: &CLI{}, Stdout: &stdout, Stderr: &stderr, WaitTimeout: 2 * time.Minute})
		t.Logf("%s: exit %d\n%s%s", strings.Join(args, " "), code, stdout.String(), stderr.String())
		return code, stdout.String()
	}
	containers := func() (mod, db string) {
		t.Helper()
		for _, svc := range []string{id, dbService} {
			cid, err := docker(ctx, "", "ps", "-q", "--filter", "label=com.docker.compose.project="+Project(id), "--filter", "label=com.docker.compose.service="+svc)
			if err != nil || cid == "" || strings.Contains(cid, "\n") {
				t.Fatalf("container of %s: %q %v", svc, cid, err)
			}
			if svc == dbService {
				db = cid
			} else {
				mod = cid
			}
		}
		return mod, db
	}
	install := func() (mod, db string) {
		t.Helper()
		if code, _ := run("install", "--manifest", path, "--no-pull", "--allow-rootful"); code != 0 {
			t.Fatal("install failed")
		}
		return containers()
	}
	// psql runs SQL in the db container over TCP as the module role.
	psql := func(dbCID, database, sql string) (string, error) {
		return docker(ctx, "", "exec", dbCID, "sh", "-c",
			`PGPASSWORD="$(cat /run/secrets/db_password)" exec psql -h 127.0.0.1 -U "$VOS_DB_NAME" -d "$1" -v ON_ERROR_STOP=1 -tAc "$2"`,
			"sh", database, sql)
	}

	modCID, dbCID := install()
	passwords := map[string]string{}
	for _, n := range secretFiles {
		data, err := os.ReadFile(filepath.Join(sdir, n))
		if err != nil || !hex64.MatchString(string(data)) {
			t.Fatalf("%s: %v", n, err)
		}
		passwords[n] = string(data)
	}

	type inspected struct {
		Config struct {
			User string
			Env  []string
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
			Privileged     bool
		}
		NetworkSettings struct {
			Ports    map[string]any
			Networks map[string]struct{ IPAddress string }
		}
	}
	inspect := func(cid string) inspected {
		t.Helper()
		out, err := docker(ctx, "", "inspect", "--format", "{{json .}}", cid)
		if err != nil {
			t.Fatal(err)
		}
		var c inspected
		if err := json.Unmarshal([]byte(out), &c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	for _, tc := range []struct {
		cid, user string
		networks  []string
	}{
		{modCID, moduleUser, []string{Network(id), DBNetwork(id)}},
		{dbCID, dbUser, []string{DBNetwork(id)}},
	} {
		c := inspect(tc.cid)
		h := c.HostConfig
		if c.Config.User != tc.user || !h.ReadonlyRootfs || !slices.Contains(h.CapDrop, "ALL") || h.Privileged {
			t.Errorf("%s: user %q, read-only %v, cap_drop %v, privileged %v", tc.user, c.Config.User, h.ReadonlyRootfs, h.CapDrop, h.Privileged)
		}
		if !slices.ContainsFunc(h.SecurityOpt, func(s string) bool { return strings.HasPrefix(s, "no-new-privileges") }) {
			t.Errorf("%s: security_opt %v", tc.user, h.SecurityOpt)
		}
		for _, ports := range []map[string]any{h.PortBindings, c.NetworkSettings.Ports} {
			for p, b := range ports {
				if b != nil {
					t.Errorf("%s: port binding %s: %v", tc.user, p, b)
				}
			}
		}
		var nets []string
		for n := range c.NetworkSettings.Networks {
			nets = append(nets, n)
		}
		slices.Sort(nets)
		slices.Sort(tc.networks)
		if !slices.Equal(nets, tc.networks) {
			t.Errorf("%s: networks %v, want %v", tc.user, nets, tc.networks)
		}
		for _, e := range c.Config.Env {
			for n, p := range passwords {
				if strings.Contains(e, p) {
					t.Errorf("%s: %s in the environment", tc.user, n)
				}
			}
		}
	}
	if h := inspect(dbCID).HostConfig; h.Memory != 256<<20 || h.MemorySwap != 256<<20 || h.NanoCpus != 500_000_000 || h.PidsLimit != 128 {
		t.Errorf("db limits: memory %d swap %d cpus %d pids %d", h.Memory, h.MemorySwap, h.NanoCpus, h.PidsLimit)
	}
	if internal, err := docker(ctx, "", "network", "inspect", "--format", "{{.Internal}}", DBNetwork(id)); err != nil || internal != "true" {
		t.Errorf("db network internal: %q %v", internal, err)
	}

	// The module reaches db:5432 and reads its password, nothing more.
	if _, err := docker(ctx, "", "exec", modCID, "nc", "-z", "-w", "5", "db", "5432"); err != nil {
		t.Errorf("module cannot reach db:5432: %v", err)
	}
	if out, err := docker(ctx, "", "exec", modCID, "sh", "-c", "wc -c < /run/secrets/db_password; ls /run/secrets"); err != nil || strings.Fields(out)[0] != "64" || strings.Contains(out, adminPasswordName) {
		t.Errorf("module secrets: %q %v", out, err)
	}
	if out, err := docker(ctx, "", "exec", modCID, "env"); err != nil ||
		!strings.Contains(out, "VOS_DB_HOST=db\n") || !strings.Contains(out, "VOS_DB_USER="+name+"\n") ||
		!strings.Contains(out, "VOS_DB_PASSWORD_FILE=/run/secrets/db_password") {
		t.Errorf("module environment: %q %v", out, err)
	}
	// A container only in the module network (where the ingress will be)
	// reaches the database neither by name nor by address.
	dbIP := inspect(dbCID).NetworkSettings.Networks[DBNetwork(id)].IPAddress
	for _, target := range []string{"db", dbIP} {
		if out, err := docker(ctx, "", "run", "--rm", "--network", Network(id), "busybox", "nc", "-z", "-w", "3", target, "5432"); err == nil {
			t.Errorf("db reachable from %s via %q: %s", Network(id), target, out)
		}
	}

	// Log-in over TCP as the module role, which is no superuser.
	if out, err := psql(dbCID, name, "SELECT rolsuper, rolcreatedb, rolcreaterole FROM pg_roles WHERE rolname = current_user"); err != nil || out != "f|f|f" {
		t.Fatalf("module role: %q %v", out, err)
	}
	if out, err := psql(dbCID, "postgres", "SELECT 1"); err == nil {
		t.Errorf("module role may connect to the postgres database: %q", out)
	}
	if _, err := docker(ctx, "", "exec", dbCID, "sh", "-c", `PGPASSWORD=wrong psql -h 127.0.0.1 -U "$VOS_DB_NAME" -d "$VOS_DB_NAME" -tAc "SELECT 1"`); err == nil {
		t.Error("log-in with a wrong password succeeded")
	}
	// The init script once more: CREATE ROLE fails (the role exists), and
	// the server logs the error, but not the statement with the password.
	if out, err := docker(ctx, "", "exec", dbCID, "psql", "-U", "postgres", "-d", "postgres", "-f", initScriptTarget); err == nil {
		t.Errorf("init script ran twice without error: %s", out)
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", dbCID).CombinedOutput()
	if err != nil {
		t.Fatalf("docker logs: %v", err)
	}
	if !bytes.Contains(logs, []byte("already exists")) {
		t.Errorf("db log lacks the failed CREATE ROLE:\n%s", logs)
	}
	for n, p := range passwords {
		if bytes.Contains(logs, []byte(p)) {
			t.Errorf("%s in the db log", n)
		}
	}
	if _, err := psql(dbCID, name, "CREATE TABLE probe (v text); INSERT INTO probe VALUES ('kept')"); err != nil {
		t.Fatal(err)
	}
	kept := func(what, dbCID string) {
		t.Helper()
		if out, err := psql(dbCID, name, "SELECT v FROM probe"); err != nil || out != "kept" {
			t.Fatalf("%s: table probe: %q %v", what, out, err)
		}
	}
	if code, out := run("list"); code != 0 || !strings.Contains(out, "running") || strings.Contains(out, "(db:") {
		t.Errorf("list: exit %d\n%s", code, out)
	}

	if code, _ := run("stop", id); code != 0 {
		t.Fatal("stop failed")
	}
	if code, out := run("list"); code != 0 || !strings.Contains(out, "exited (db: exited)") {
		t.Errorf("list after stop: exit %d\n%s", code, out)
	}
	if code, _ := run("start", id); code != 0 {
		t.Fatal("start failed")
	}
	_, dbCID = containers()
	kept("after stop and start", dbCID)

	volumeExists := func(name string) bool {
		t.Helper()
		out, err := docker(ctx, "", "volume", "ls", "-q", "--filter", "name=^"+name+"$")
		if err != nil {
			t.Fatal(err)
		}
		return out == name
	}
	if code, out := run("remove", id); code != 0 || !strings.Contains(out, DBVolume(id)) || !strings.Contains(out, sdir) {
		t.Fatalf("remove: exit %d\n%s", code, out)
	}
	if !volumeExists(DBVolume(id)) || !exists(filepath.Join(sdir, passwordName)) {
		t.Fatal("remove deleted the database or its credentials")
	}
	_, dbCID = install()
	kept("after remove and install", dbCID)
	for _, n := range secretFiles {
		if data, err := os.ReadFile(filepath.Join(sdir, n)); err != nil || string(data) != passwords[n] {
			t.Fatalf("%s changed by the new install: %v", n, err)
		}
	}

	if code, _ := run("remove", id, "--purge", "--yes"); code != 0 {
		t.Fatal("remove --purge failed")
	}
	if out, err := docker(ctx, "", "ps", "-aq", "--filter", "label=com.docker.compose.project="+Project(id)); err != nil || out != "" {
		t.Errorf("containers left: %q %v", out, err)
	}
	for _, n := range []string{Network(id), DBNetwork(id)} {
		if out, err := docker(ctx, "", "network", "ls", "-q", "--filter", "name=^"+n+"$"); err != nil || out != "" {
			t.Errorf("network %s left: %q %v", n, out, err)
		}
	}
	for _, v := range []string{Volume(id), DBVolume(id)} {
		if volumeExists(v) {
			t.Errorf("volume %s left", v)
		}
	}
	for _, p := range []string{sdir, moduleDir(dir, id)} {
		if exists(p) {
			t.Errorf("%s left", p)
		}
	}
}
