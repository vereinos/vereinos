package supervisor

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

const testDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// ingressLine is the surface of the frozen imkerei manifest.
const ingressLine = `  "ingress": { "port": 3000, "path": "/" },` + "\n"

// imkereiPGIngress returns the imkerei manifest as it was before the
// module moved to SQLite (testdata/imkerei-postgres.json; database
// postgres, with a surface).
func imkereiPGIngress(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/imkerei-postgres.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"database": "postgres"`)) || !bytes.Contains(raw, []byte(ingressLine)) {
		t.Fatal("imkerei manifest: database postgres or ingress not found")
	}
	return raw
}

// imkereiPG returns that manifest without its surface:
// most tests are about everything else, and a module with ingress also
// needs a relay (relay_test.go).
func imkereiPG(t *testing.T) []byte {
	t.Helper()
	return bytes.Replace(imkereiPGIngress(t), []byte(ingressLine), nil, 1)
}

// imkerei returns imkereiPG with database set to sqlite.
func imkerei(t *testing.T) []byte {
	t.Helper()
	return []byte(strings.Replace(string(imkereiPG(t)), `"database": "postgres"`, `"database": "sqlite"`, 1))
}

// imkereiIngress returns imkerei with its surface.
func imkereiIngress(t *testing.T) []byte {
	t.Helper()
	return []byte(strings.Replace(string(imkereiPGIngress(t)), `"database": "postgres"`, `"database": "sqlite"`, 1))
}

// noDatabase returns the imkerei manifest without database and with egress.
func noDatabase(t *testing.T) []byte {
	t.Helper()
	return []byte(strings.Replace(strings.Replace(string(imkerei(t)), `"egress": false`, `"egress": true`, 1),
		`"database": "sqlite"`, `"database": ""`, 1))
}

func parseManifest(t *testing.T, raw []byte) *manifest.Manifest {
	t.Helper()
	m, err := manifest.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// testDBFiles are absolute paths on every system.
func testDBFiles(t *testing.T) DBFiles {
	base := t.TempDir()
	return DBFiles{
		AdminPassword: filepath.Join(base, "secrets", "imkerei", "db_admin_password"),
		Password:      filepath.Join(base, "secrets", "imkerei", "db_password"),
		InitScript:    filepath.Join(base, "modules", "imkerei", "initdb.sql"),
	}
}

func TestComposeHardening(t *testing.T) {
	cases := []struct {
		name         string
		manifest     []byte
		wantInternal bool
		wantVolume   bool
	}{
		{"imkerei sqlite", imkerei(t), true, true},
		{"egress without database", noDatabase(t), false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := parseManifest(t, tc.manifest)
			image := m.Image + "@" + testDigest
			out, err := Compose(m, image, DBFiles{}, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			var f map[string]any
			if err := json.Unmarshal(out, &f); err != nil {
				t.Fatal(err)
			}
			svc := f["services"].(map[string]any)["imkerei"].(map[string]any)
			want := map[string]any{
				"image":         "codeberg.org/oerm/vereinos-imkerei@" + testDigest,
				"user":          "65532:65532",
				"read_only":     true,
				"cap_drop":      []any{"ALL"},
				"security_opt":  []any{"no-new-privileges:true"},
				"pids_limit":    float64(256),
				"init":          true,
				"mem_limit":     float64(384 * 1024 * 1024),
				"memswap_limit": float64(384 * 1024 * 1024),
				"cpus":          float64(1),
				"tmpfs":         []any{"/tmp:size=16m,noexec,nosuid,nodev"},
				"networks":      []any{"vos-mod-imkerei"},
				"restart":       "unless-stopped",
				"logging": map[string]any{"driver": "json-file",
					"options": map[string]any{"max-size": "10m", "max-file": "3"}},
				"labels":      map[string]any{"org.vereinos.module": "imkerei", "org.vereinos.version": "2026.10.0"},
				"environment": map[string]any{"VOS_MODULE_ID": "imkerei", "VOS_MODULE_VERSION": "2026.10.0"},
			}
			if tc.wantVolume {
				want["volumes"] = []any{map[string]any{"type": "volume", "source": "data", "target": "/data"}}
			}
			// Exactly these keys: in particular no ports, privileged, devices or extra volumes.
			if !reflect.DeepEqual(svc, want) {
				gotJSON, _ := json.MarshalIndent(svc, "", " ")
				t.Fatalf("service:\n%s", gotJSON)
			}
			nets := f["networks"].(map[string]any)
			wantNets := map[string]any{"vos-mod-imkerei": map[string]any{"name": "vos-mod-imkerei", "internal": tc.wantInternal}}
			if !reflect.DeepEqual(nets, wantNets) {
				t.Fatalf("networks: %v", nets)
			}
			vols, hasVols := f["volumes"]
			if hasVols != tc.wantVolume {
				t.Fatalf("volumes: %v", vols)
			}
			if tc.wantVolume && !reflect.DeepEqual(vols, map[string]any{"data": map[string]any{"name": "vos-mod-imkerei-data"}}) {
				t.Fatalf("volumes: %v", vols)
			}
			if f["name"] != "vos-imkerei" {
				t.Fatalf("name: %v", f["name"])
			}
		})
	}
}

// TestComposeGolden: modules without PostgreSQL get the same compose.json
// as before the db service existed (testdata written by that version).
func TestComposeGolden(t *testing.T) {
	cases := map[string][]byte{
		"testdata/compose-sqlite.golden.json": imkerei(t),
		"testdata/compose-none.golden.json":   noDatabase(t),
	}
	for golden, raw := range cases {
		m := parseManifest(t, raw)
		out, err := Compose(m, m.Image+"@"+testDigest, testDBFiles(t), nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out, want) {
			t.Errorf("%s differs:\n%s", golden, out)
		}
	}
}

func TestComposePostgres(t *testing.T) {
	db := testDBFiles(t)
	m := parseManifest(t, imkereiPG(t))
	out, err := Compose(m, m.Image+"@"+testDigest, db, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var f map[string]any
	if err := json.Unmarshal(out, &f); err != nil {
		t.Fatal(err)
	}
	services := f["services"].(map[string]any)
	if len(services) != 2 {
		t.Fatalf("services: %v", services)
	}
	mod := services["imkerei"].(map[string]any)
	dbSvc := services["db"].(map[string]any)
	labels := map[string]any{"org.vereinos.module": "imkerei", "org.vereinos.version": "2026.10.0", "org.vereinos.role": "db"}
	logging := map[string]any{"driver": "json-file", "options": map[string]any{"max-size": "10m", "max-file": "3"}}

	cases := []struct {
		name string
		got  any
		want any
	}{
		{"db image", dbSvc["image"], "docker.io/library/postgres:18-alpine@" + postgresDigest},
		{"db user", dbSvc["user"], "70:70"},
		{"db read_only", dbSvc["read_only"], true},
		{"db cap_drop", dbSvc["cap_drop"], []any{"ALL"}},
		{"db security_opt", dbSvc["security_opt"], []any{"no-new-privileges:true"}},
		{"db init", dbSvc["init"], true},
		{"db pids_limit", dbSvc["pids_limit"], float64(128)},
		{"db mem_limit", dbSvc["mem_limit"], float64(256 << 20)},
		{"db memswap_limit", dbSvc["memswap_limit"], float64(256 << 20)},
		{"db cpus", dbSvc["cpus"], 0.5},
		{"db tmpfs", dbSvc["tmpfs"], []any{"/tmp:size=16m,noexec,nosuid,nodev", "/var/run/postgresql:size=1m,noexec,nosuid,nodev"}},
		{"db networks", dbSvc["networks"], []any{"vos-db-imkerei"}},
		{"db volumes", dbSvc["volumes"], []any{map[string]any{"type": "volume", "source": "pg", "target": "/var/lib/postgresql"}}},
		{"db restart", dbSvc["restart"], "unless-stopped"},
		{"db logging", dbSvc["logging"], logging},
		{"db labels", dbSvc["labels"], labels},
		{"db command", dbSvc["command"], []any{"postgres", "-c", "shared_buffers=32MB", "-c", "max_connections=20"}},
		{"db secrets", dbSvc["secrets"], []any{"db_admin_password", "db_password"}},
		{"db configs", dbSvc["configs"], []any{map[string]any{"source": "initdb", "target": "/docker-entrypoint-initdb.d/vos-init.sql"}}},
		{"db environment", dbSvc["environment"], map[string]any{
			"POSTGRES_PASSWORD_FILE":    "/run/secrets/db_admin_password",
			"POSTGRES_HOST_AUTH_METHOD": "scram-sha-256",
			"POSTGRES_INITDB_ARGS":      "--auth-local=peer --auth-host=scram-sha-256",
			"VOS_DB_NAME":               "imkerei",
		}},
		{"db healthcheck", dbSvc["healthcheck"].(map[string]any)["test"],
			[]any{"CMD", "pg_isready", "-q", "-h", "127.0.0.1", "-p", "5432", "-U", "postgres", "-d", "postgres"}},
		{"db ports", dbSvc["ports"], nil},
		{"db depends_on", dbSvc["depends_on"], nil},
		{"module user", mod["user"], "65532:65532"},
		{"module networks", mod["networks"], []any{"vos-mod-imkerei", "vos-db-imkerei"}},
		{"module secrets", mod["secrets"], []any{"db_password"}},
		{"module depends_on", mod["depends_on"], map[string]any{"db": map[string]any{"condition": "service_healthy"}}},
		{"module volumes", mod["volumes"], nil},
		{"module configs", mod["configs"], nil},
		{"module environment", mod["environment"], map[string]any{
			"VOS_MODULE_ID":        "imkerei",
			"VOS_MODULE_VERSION":   "2026.10.0",
			"VOS_DB_HOST":          "db",
			"VOS_DB_PORT":          "5432",
			"VOS_DB_NAME":          "imkerei",
			"VOS_DB_USER":          "imkerei",
			"VOS_DB_PASSWORD_FILE": "/run/secrets/db_password",
		}},
		{"networks", f["networks"], map[string]any{
			"vos-mod-imkerei": map[string]any{"name": "vos-mod-imkerei", "internal": true},
			"vos-db-imkerei":  map[string]any{"name": "vos-db-imkerei", "internal": true},
		}},
		{"volumes", f["volumes"], map[string]any{"pg": map[string]any{"name": "vos-db-imkerei"}}},
		{"secrets", f["secrets"], map[string]any{
			"db_admin_password": map[string]any{"file": db.AdminPassword},
			"db_password":       map[string]any{"file": db.Password},
		}},
		{"configs", f["configs"], map[string]any{"initdb": map[string]any{"file": db.InitScript}}},
	}
	for _, tc := range cases {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s: %#v, want %#v", tc.name, tc.got, tc.want)
		}
	}
	if !pinned(dbSvc["image"].(string)) {
		t.Error("db image not pinned")
	}
	for _, k := range []string{"privileged", "ports", "devices", "cap_add", "network_mode", "pid", "ipc"} {
		if _, ok := dbSvc[k]; ok {
			t.Errorf("db service has %s", k)
		}
	}
	// No password value in environment variables, only file paths.
	for _, svc := range []map[string]any{mod, dbSvc} {
		for k := range svc["environment"].(map[string]any) {
			if strings.Contains(k, "PASSWORD") && !strings.HasSuffix(k, "_FILE") {
				t.Errorf("password in environment: %s", k)
			}
		}
	}

	// Egress opens only the module network; the database stays internal.
	m.Egress = true
	out, err = Compose(m, m.Image+"@"+testDigest, db, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var eg composeFile
	if err := json.Unmarshal(out, &eg); err != nil {
		t.Fatal(err)
	}
	if eg.Networks["vos-mod-imkerei"].Internal || !eg.Networks["vos-db-imkerei"].Internal {
		t.Fatalf("egress networks: %+v", eg.Networks)
	}
}

func TestComposeEscapesDollar(t *testing.T) {
	db := testDBFiles(t)
	db.Password = filepath.Join(filepath.Dir(db.Password), "a$b", "db_password")
	m := parseManifest(t, imkereiPG(t))
	out, err := Compose(m, m.Image+"@"+testDigest, db, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var f composeFile
	if err := json.Unmarshal(out, &f); err != nil {
		t.Fatal(err)
	}
	if got := f.Secrets["db_password"].File; !strings.Contains(got, "a$$b") {
		t.Fatalf("secret path not escaped for Compose: %s", got)
	}
}

func TestComposeRefuses(t *testing.T) {
	m := parseManifest(t, imkerei(t))
	for _, image := range []string{"codeberg.org/oerm/vereinos-imkerei", "codeberg.org/oerm/vereinos-imkerei:2026.10.0", "x@sha256:abc"} {
		if _, err := Compose(m, image, DBFiles{}, nil, nil); err == nil {
			t.Errorf("Compose(%q): want error for an image without digest", image)
		}
	}
	if _, err := Compose(m, testDigest, DBFiles{}, nil, nil); err != nil {
		t.Errorf("image ID: %v", err)
	}
	m.Database = "postgres"
	if _, err := Compose(m, "x@"+testDigest, DBFiles{}, nil, nil); err == nil {
		t.Error("postgres without database files: want error")
	}
	db := testDBFiles(t)
	db.Password = "secrets/imkerei/db_password"
	if _, err := Compose(m, "x@"+testDigest, db, nil, nil); err == nil {
		t.Error("postgres with a relative path: want error")
	}
	m.ID = "pg-stat"
	if _, err := Compose(m, "x@"+testDigest, testDBFiles(t), nil, nil); err == nil {
		t.Error("reserved name: want error")
	}
}

func TestDBName(t *testing.T) {
	cases := map[string]string{
		"imkerei":                           "imkerei",
		"kasse-2":                           "kasse_2",
		"a-b-c":                             "a_b_c",
		"pg-stat":                           "",
		"postgres":                          "",
		"public":                            "",
		"none":                              "",
		"template1":                         "",
		"template0":                         "",
		"Imkerei":                           "",
		"x":                                 "",
		"a;drop":                            "",
		"a\"b":                              "",
		"postgresql":                        "postgresql",
		"pgx":                               "pgx",
		"abcdefghijklmnopqrstuvwxyz012345":  "abcdefghijklmnopqrstuvwxyz012345",
		"abcdefghijklmnopqrstuvwxyz0123456": "",
	}
	for id, want := range cases {
		got, err := dbName(id)
		var ue *usageError
		if want == "" {
			if err == nil || !errors.As(err, &ue) {
				t.Errorf("dbName(%q) = %q, %v; want usage error", id, got, err)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("dbName(%q) = %q, %v; want %q", id, got, err, want)
		}
	}
}

func TestDownStubNamesBothNetworks(t *testing.T) {
	out, err := downStub("imkerei")
	if err != nil {
		t.Fatal(err)
	}
	assertDownStub(t, string(out))
}

// A failing CREATE ROLE must not log the statement with the password.
func TestInitScriptHidesPassword(t *testing.T) {
	set := strings.Index(initScript, "SET log_min_error_statement = panic;")
	create := strings.Index(initScript, "CREATE ROLE")
	reset := strings.Index(initScript, "RESET log_min_error_statement;")
	unset := strings.Index(initScript, `\unset pw`)
	if set < 0 || create < set || unset < create || reset < unset {
		t.Fatalf("init script: SET %d, CREATE ROLE %d, unset %d, RESET %d", set, create, unset, reset)
	}
}
