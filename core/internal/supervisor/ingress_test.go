//go:build unix

package supervisor

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
)

const (
	testSecret    = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJ0123-_x"
	testModuleURL = "https://imkerei-k7m2qx9a.verein.example"
	testIssuer    = "https://verein.example"
)

func testIngress(t *testing.T) *Ingress {
	return &Ingress{RelayImage: otherDigest, Dir: filepath.Join(t.TempDir(), "ingress", "imkerei")}
}

func TestComposeRelay(t *testing.T) {
	m := parseManifest(t, imkereiIngress(t))
	ing := testIngress(t)
	out, err := Compose(m, m.Image+"@"+testDigest, DBFiles{}, ing, nil)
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
	relay := services["vos_relay"].(map[string]any)
	want := map[string]any{
		"image":         otherDigest,
		"user":          "65532:65532",
		"read_only":     true,
		"cap_drop":      []any{"ALL"},
		"security_opt":  []any{"no-new-privileges:true"},
		"pids_limit":    float64(32),
		"init":          true,
		"mem_limit":     float64(32 << 20),
		"memswap_limit": float64(32 << 20),
		"cpus":          0.25,
		// The alias "core" only in the module's network.
		"networks": map[string]any{"vos-mod-imkerei": map[string]any{"aliases": []any{"core"}}},
		// The module's name never goes to the host's DNS.
		"dns_search": []any{"."},
		"dns_opt":    []any{"ndots:1"},
		// Exactly one bind mount: the module's own socket directory.
		"volumes": []any{map[string]any{"type": "bind", "source": ing.Dir, "target": "/run/vos-ingress"}},
		"restart": "unless-stopped",
		"logging": map[string]any{"driver": "json-file", "options": map[string]any{"max-size": "10m", "max-file": "3"}},
		"labels": map[string]any{"org.vereinos.module": "imkerei", "org.vereinos.version": "2026.10.0",
			"org.vereinos.role": "ingress"},
		"command": []any{"relay", "--listen", "/run/vos-ingress/http.sock", "--to", "imkerei:3000",
			"--core-listen", ":8080", "--core-to", "/run/vos-ingress/core.sock"},
	}
	// Exactly these keys: no ports, environment, secrets or other mounts.
	if !reflect.DeepEqual(relay, want) {
		got, _ := json.MarshalIndent(relay, "", " ")
		t.Fatalf("relay service:\n%s", got)
	}
	mod := services["imkerei"].(map[string]any)
	for _, k := range []string{"ports", "secrets"} {
		if _, ok := mod[k]; ok {
			t.Errorf("module service has %s", k)
		}
	}
	if !reflect.DeepEqual(mod["networks"], []any{"vos-mod-imkerei"}) || mod["volumes"] == nil {
		t.Errorf("module service: %v", mod)
	}
	// The core under manifest.CoreURL, without sign-in as well.
	if env := mod["environment"].(map[string]any); env["VOS_CORE_URL"] != "http://core:8080" {
		t.Errorf("module environment: %v", env)
	}
	// "core" never goes to the host's DNS, and the relay starts first.
	if !reflect.DeepEqual(mod["dns_search"], []any{"."}) || !reflect.DeepEqual(mod["dns_opt"], []any{"ndots:1"}) ||
		!reflect.DeepEqual(mod["depends_on"], map[string]any{"vos_relay": map[string]any{"condition": "service_started"}}) {
		t.Errorf("module DNS and order: %v %v %v", mod["dns_search"], mod["dns_opt"], mod["depends_on"])
	}
	// The relay reads its own file back (relayDirOf).
	var cf composeFile
	if err := json.Unmarshal(out, &cf); err != nil {
		t.Fatal(err)
	}
	if rel := cf.Services["vos_relay"]; !slices.Equal(rel.Networks.Names, []string{"vos-mod-imkerei"}) ||
		!reflect.DeepEqual(rel.Networks.Aliases, map[string][]string{"vos-mod-imkerei": {"core"}}) {
		t.Errorf("relay networks read back: %+v", rel.Networks)
	}
	again, err := json.MarshalIndent(cf, "", "  ")
	if err != nil || string(append(again, '\n')) != string(out) {
		t.Errorf("compose.json does not survive a round trip: %v\n%s", err, again)
	}
	if _, ok := f["secrets"]; ok {
		t.Error("secrets without sign-in")
	}
	// Neither a missing relay nor one for a module without surface.
	if _, err := Compose(m, m.Image+"@"+testDigest, DBFiles{}, nil, nil); err == nil {
		t.Error("module with ingress without relay: want error")
	}
	plain := parseManifest(t, imkerei(t))
	if _, err := Compose(plain, plain.Image+"@"+testDigest, DBFiles{}, ing, nil); err == nil {
		t.Error("relay for a module without ingress: want error")
	}
	if _, err := Compose(m, m.Image+"@"+testDigest, DBFiles{}, &Ingress{RelayImage: "vos-relay:abc", Dir: ing.Dir}, nil); err == nil {
		t.Error("relay image without ID: want error")
	}
}

// The back channel does not depend on egress or sign-in: every module
// with ingress gets VOS_CORE_URL, and its relay the way to the core.
func TestComposeCoreURL(t *testing.T) {
	for name, raw := range map[string][]byte{
		"egress":   []byte(strings.Replace(string(imkereiIngress(t)), `"egress": false`, `"egress": true`, 1)),
		"postgres": imkereiPGIngress(t),
	} {
		m := parseManifest(t, raw)
		out, err := Compose(m, m.Image+"@"+testDigest, testDBFiles(t), testIngress(t), nil)
		if err != nil {
			t.Fatal(err)
		}
		var f composeFile
		if err := json.Unmarshal(out, &f); err != nil {
			t.Fatal(err)
		}
		mod, rel := f.Services["imkerei"], f.Services["vos_relay"]
		if mod.Environment["VOS_CORE_URL"] != manifest.CoreURL || len(mod.Networks.Aliases) != 0 {
			t.Errorf("%s: module %v %+v", name, mod.Environment, mod.Networks)
		}
		if !slices.Contains(rel.Command, "--core-listen") || len(rel.Volumes) != 1 || len(rel.Networks.Names) != 1 {
			t.Errorf("%s: relay %+v", name, rel)
		}
		if db, ok := f.Services["db"]; ok && (len(db.Networks.Aliases) != 0 || slices.Contains(db.Networks.Names, Network(m.ID))) {
			t.Errorf("%s: db networks %+v", name, db.Networks)
		}
		// Egress is where the host's DNS would get the name; postgres
		// keeps waiting for db.
		if !slices.Equal(mod.DNSSearch, []string{"."}) || !slices.Equal(mod.DNSOpt, []string{"ndots:1"}) ||
			mod.DependsOn[relayService].Condition != "service_started" {
			t.Errorf("%s: module DNS and order %v %v %v", name, mod.DNSSearch, mod.DNSOpt, mod.DependsOn)
		}
		if _, pg := f.Services["db"]; pg && mod.DependsOn[dbService].Condition != "service_healthy" {
			t.Errorf("%s: module no longer waits for db: %v", name, mod.DependsOn)
		}
		if !slices.Equal(rel.DNSSearch, []string{"."}) || !slices.Equal(rel.DNSOpt, []string{"ndots:1"}) || len(rel.DependsOn) != 0 {
			t.Errorf("%s: relay DNS and order %+v", name, rel)
		}
		if db, ok := f.Services["db"]; ok && len(db.DNSSearch)+len(db.DNSOpt) != 0 {
			t.Errorf("%s: db DNS %+v", name, db)
		}
		if !strings.Contains(string(out), `"core"`) || strings.Count(string(out), `"aliases"`) != 1 {
			t.Errorf("%s: alias core not exactly once", name)
		}
	}
	// Without ingress nothing of it.
	plain := parseManifest(t, imkerei(t))
	out, err := Compose(plain, plain.Image+"@"+testDigest, DBFiles{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"VOS_CORE_URL", "aliases", "dns_search", "dns_opt", "depends_on"} {
		if strings.Contains(string(out), k) {
			t.Errorf("module without ingress has %s:\n%s", k, out)
		}
	}
}

func TestComposeSignIn(t *testing.T) {
	m := parseManifest(t, imkereiPGIngress(t))
	db := testDBFiles(t)
	ing := testIngress(t)
	secretFile := filepath.Join(filepath.Dir(db.Password), "oidc_client_secret")
	ing.SignIn = &SignInFiles{ModuleURL: testModuleURL, Issuer: testIssuer, SecretFile: secretFile, Rev: "0123456789abcdef"}
	out, err := Compose(m, m.Image+"@"+testDigest, db, ing, nil)
	if err != nil {
		t.Fatal(err)
	}
	var f composeFile
	if err := json.Unmarshal(out, &f); err != nil {
		t.Fatal(err)
	}
	mod := f.Services["imkerei"]
	wantEnv := map[string]string{
		"VOS_MODULE_URL":              testModuleURL,
		"VOS_OIDC_ISSUER":             testIssuer,
		"VOS_OIDC_CLIENT_ID":          "imkerei",
		"VOS_OIDC_CLIENT_SECRET_FILE": "/run/secrets/oidc_client_secret",
	}
	for k, v := range wantEnv {
		if mod.Environment[k] != v {
			t.Errorf("%s = %q, want %q", k, mod.Environment[k], v)
		}
	}
	if !slices.Equal(mod.Secrets, []string{"db_password", "oidc_client_secret"}) || f.Secrets["oidc_client_secret"].File != secretFile {
		t.Errorf("secrets: %v %v", mod.Secrets, f.Secrets)
	}
	if mod.Labels["org.vereinos.sign-in"] != "0123456789abcdef" {
		t.Errorf("labels: %v", mod.Labels)
	}
	if rel := f.Services["vos_relay"]; len(rel.Secrets) != 0 || len(rel.Environment) != 0 {
		t.Errorf("relay gets sign-in: %+v", rel)
	}
	if db := f.Services["db"]; slices.Contains(db.Secrets, "oidc_client_secret") {
		t.Errorf("db gets the client secret: %v", db.Secrets)
	}
}

func TestCheckSignIn(t *testing.T) {
	ok := SignIn{ModuleURL: testModuleURL, Issuer: testIssuer, ClientSecret: testSecret}
	if !checkSignIn("imkerei", ok) {
		t.Fatal("valid sign-in refused")
	}
	local := SignIn{ModuleURL: "http://imkerei-k7m2qx9a.localhost:8377", Issuer: "http://localhost:8377", ClientSecret: testSecret}
	if !checkSignIn("imkerei", local) {
		t.Fatal("local sign-in refused")
	}
	bad := map[string]func(*SignIn){
		"secret too short":   func(s *SignIn) { s.ClientSecret = testSecret[1:] },
		"secret with space":  func(s *SignIn) { s.ClientSecret = testSecret[1:] + " " },
		"secret with +":      func(s *SignIn) { s.ClientSecret = testSecret[1:] + "+" },
		"foreign host":       func(s *SignIn) { s.ModuleURL = "https://imkerei-k7m2qx9a.evil.example" },
		"other module":       func(s *SignIn) { s.ModuleURL = "https://kasse-k7m2qx9a.verein.example" },
		"no random part":     func(s *SignIn) { s.ModuleURL = "https://imkerei.verein.example" },
		"short random part":  func(s *SignIn) { s.ModuleURL = "https://imkerei-k7m2qx9.verein.example" },
		"deeper host":        func(s *SignIn) { s.ModuleURL = "https://x.imkerei-k7m2qx9a.verein.example" },
		"other port":         func(s *SignIn) { s.ModuleURL = testModuleURL + ":8443" },
		"other scheme":       func(s *SignIn) { s.ModuleURL = "http://imkerei-k7m2qx9a.verein.example" },
		"path":               func(s *SignIn) { s.ModuleURL = testModuleURL + "/x" },
		"slash":              func(s *SignIn) { s.ModuleURL = testModuleURL + "/" },
		"query":              func(s *SignIn) { s.ModuleURL = testModuleURL + "?a=b" },
		"user info":          func(s *SignIn) { s.ModuleURL = "https://u:p@imkerei-k7m2qx9a.verein.example" },
		"upper case":         func(s *SignIn) { s.ModuleURL = "https://Imkerei-k7m2qx9a.verein.example" },
		"issuer with path":   func(s *SignIn) { s.Issuer = testIssuer + "/oidc" },
		"issuer not http":    func(s *SignIn) { s.Issuer = "ftp://verein.example" },
		"issuer empty":       func(s *SignIn) { s.Issuer = "" },
		"module URL missing": func(s *SignIn) { s.ModuleURL = "" },
	}
	for name, change := range bad {
		s := ok
		change(&s)
		if checkSignIn("imkerei", s) {
			t.Errorf("%s: accepted %+v", name, s)
		}
	}
}

// ingressDirFor returns <ingress_dir> below a new private parent.
func ingressDirFor(t *testing.T) string { return filepath.Join(privateDir(t), "ingress") }

func TestInstallIngress(t *testing.T) {
	dir, idir := privateDir(t), ingressDirFor(t)
	d := newFake()
	path := writeManifest(t, imkereiIngress(t))
	r := runMain(t, d, "install", "--manifest", path, "--dir", dir, "--ingress-dir", idir)
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	modes := func() {
		t.Helper()
		for p, mode := range map[string]os.FileMode{idir: os.ModeDir | 0o750, filepath.Join(idir, "imkerei"): os.ModeDir | os.ModeSticky | 0o733} {
			if fi, err := os.Lstat(p); err != nil || fi.Mode() != mode {
				t.Errorf("%s: %v %v, want %v", p, fi.Mode(), err, mode)
			}
		}
	}
	modes()
	compose, err := os.ReadFile(composePath(dir, "imkerei"))
	if err != nil {
		t.Fatal(err)
	}
	var f composeFile
	if err := json.Unmarshal(compose, &f); err != nil {
		t.Fatal(err)
	}
	rel, ok := f.Services["vos_relay"]
	if !ok || len(d.relayImages) != 1 || len(rel.Volumes) != 1 || rel.Volumes[0].Source != filepath.Join(idir, "imkerei") {
		t.Fatalf("relay: %+v", rel)
	}
	for _, id := range d.relayImages {
		if rel.Image != id {
			t.Fatalf("relay image %s, imported %s", rel.Image, id)
		}
	}
	if len(d.imports) != 1 {
		t.Fatalf("imports: %v", d.imports)
	}
	// Without the core no sign-in: nothing in the environment, no secret.
	if _, ok := f.Services["imkerei"].Environment["VOS_MODULE_URL"]; ok || f.Secrets != nil {
		t.Fatalf("sign-in without the core: %+v", f.Services["imkerei"])
	}
	st, err := readState(moduleDir(dir, "imkerei"))
	if err != nil || st == nil || !st.Ingress {
		t.Fatalf("state: %+v %v", st, err)
	}
	for _, want := range []string{"--redirect-uri /callback", "vos-core ingress set imkerei --upstream unix:" + filepath.Join(idir, "imkerei", "http.sock")} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("hint lacks %q: %s", want, r.stderr)
		}
	}
	// install waits for the relay as well.
	d.psState = "restarting"
	if r := runMain(t, d, "start", "imkerei", "--dir", dir); r.code == 0 || !strings.Contains(r.stderr, "relay: restarting") {
		t.Fatalf("start with a failing relay: exit %d %s", r.code, r.stderr)
	}
	// A second install uses the imported image and lets the group in
	// again, as after an aborted run; the module directory of an older
	// supervisor (0713) gets the sticky bit.
	d.psState = "running"
	if err := os.Chmod(idir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(idir, "imkerei"), 0o713); err != nil {
		t.Fatal(err)
	}
	if r := runMain(t, d, "install", "--manifest", path, "--dir", dir, "--ingress-dir", idir); r.code != 0 || len(d.imports) != 1 {
		t.Fatalf("again: exit %d, imports %v: %s", r.code, d.imports, r.stderr)
	}
	modes()
}

func TestIngressDirRefused(t *testing.T) {
	cases := map[string]func(t *testing.T, idir string){
		"group may write": func(t *testing.T, idir string) { mkdirMode(t, idir, 0o770) },
		"others may read": func(t *testing.T, idir string) { mkdirMode(t, idir, 0o754) },
		"others may pass": func(t *testing.T, idir string) { mkdirMode(t, idir, 0o751) },
		"symlink": func(t *testing.T, idir string) {
			target := privateDir(t)
			if err := os.Symlink(target, idir); err != nil {
				t.Fatal(err)
			}
		},
		"file": func(t *testing.T, idir string) {
			if err := os.WriteFile(idir, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"module directory is a symlink": func(t *testing.T, idir string) {
			mkdirMode(t, idir, 0o750)
			if err := os.Symlink(privateDir(t), filepath.Join(idir, "imkerei")); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			idir := ingressDirFor(t)
			setup(t, idir)
			d := newFake()
			r := runMain(t, d, "install", "--manifest", writeManifest(t, imkereiIngress(t)), "--dir", privateDir(t), "--ingress-dir", idir)
			if r.code != 2 || d.ups != 0 || len(d.pulls) != 0 {
				t.Fatalf("exit %d, ups %d: %s", r.code, d.ups, r.stderr)
			}
		})
	}
	t.Run("parent missing", func(t *testing.T) {
		idir := filepath.Join(privateDir(t), "missing", "ingress")
		if r := runMain(t, newFake(), "install", "--manifest", writeManifest(t, imkereiIngress(t)), "--dir", privateDir(t), "--ingress-dir", idir); r.code != 2 || !strings.Contains(r.stderr, "--ingress-dir") {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
	})
	// A module without surface does not need the directory at all.
	t.Run("no ingress", func(t *testing.T) {
		idir := ingressDirFor(t)
		mkdirMode(t, idir, 0o777)
		if r := runMain(t, newFake(), "install", "--manifest", writeManifest(t, imkerei(t)), "--dir", privateDir(t), "--ingress-dir", idir); r.code != 0 {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
	})
}

func mkdirMode(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Mkdir(path, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// installWithSignIn installs manifest raw as serve does with sign-in and
// returns state and ingress directory.
func installWithSignIn(t *testing.T, d *fakeDocker, raw []byte) (dir, idir string) {
	t.Helper()
	dir, idir = privateDir(t), ingressDirFor(t)
	o := installOptions{manifest: "catalog", dir: dir, ingressDir: idir,
		signIn: &SignIn{ModuleURL: testModuleURL, Issuer: testIssuer, ClientSecret: testSecret}}
	env := Env{Docker: d, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Getenv: func(string) string { return "" },
		Now: newClock().now, Executable: fakeExecutable(t)}
	if err := installFromManifest(t.Context(), env, slog.New(slog.DiscardHandler), raw, o); err != nil {
		t.Fatal(err)
	}
	return dir, idir
}

func TestRemoveIngress(t *testing.T) {
	cases := []struct {
		name     string
		manifest func(*testing.T) []byte
		args     []string
		keepDB   bool
	}{
		{"sqlite", imkereiIngress, nil, false},
		{"sqlite purge", imkereiIngress, []string{"--purge", "--yes"}, false},
		{"postgres", imkereiPGIngress, nil, true},
		{"postgres purge", imkereiPGIngress, []string{"--purge", "--yes"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newFake()
			dir, idir := installWithSignIn(t, d, tc.manifest(t))
			sdir := moduleSecretsDir(dir, "imkerei")
			secret := filepath.Join(sdir, "oidc_client_secret")
			if fi, err := os.Stat(secret); err != nil || fi.Mode().Perm() != 0o644 {
				t.Fatalf("secret: %v %v", fi, err)
			}
			// The sockets of relay and core, as they would leave them.
			for _, name := range []string{"http.sock", "core.sock"} {
				if err := os.WriteFile(filepath.Join(idir, "imkerei", name), nil, 0o666); err != nil {
					t.Fatal(err)
				}
			}
			r := runMain(t, d, append([]string{"remove", "imkerei", "--dir", dir, "--ingress-dir", idir}, tc.args...)...)
			if r.code != 0 || strings.Contains(r.stderr, "did not write") || strings.Contains(r.stdout, "did not write") {
				t.Fatalf("exit %d: %s", r.code, r.stderr)
			}
			if exists(filepath.Join(idir, "imkerei")) || exists(secret) {
				t.Fatal("socket directory or client secret left")
			}
			if !exists(idir) {
				t.Fatal("ingress directory deleted")
			}
			if got := exists(filepath.Join(sdir, "db_password")); got != tc.keepDB {
				t.Fatalf("db_password kept: %v, want %v", got, tc.keepDB)
			}
			// Without --purge only the publisher mark stays next to the kept
			// data; with it, secrets/<id> goes.
			purged := len(tc.args) > 0
			if got := exists(filepath.Join(sdir, publisherMarkName)); got == purged {
				t.Fatalf("publisher mark kept: %v", got)
			}
			if purged && exists(sdir) {
				t.Fatal("secrets directory left after --purge")
			}
			if tc.name == "sqlite" && !strings.Contains(r.stdout, "its data was kept (volume vos-mod-imkerei-data)") {
				t.Fatalf("stdout: %s", r.stdout)
			}
		})
	}
}

func TestServeJobSignIn(t *testing.T) {
	d := newFake()
	state := filepath.Join(privateDir(t), "state")
	s := startServeEnv(t, d, state, Env{Now: newClock().now}, "--catalog", pinnedCatalogDir(t, imkereiIngress(t), withID(t, "kasse")))
	body := func(module string, fields map[string]any) string {
		req := map[string]any{"action": "install", "module": module, "module_url": testModuleURL, "issuer": testIssuer, "client_secret": testSecret}
		for k, v := range fields {
			if v == nil {
				delete(req, k)
			} else {
				req[k] = v
			}
		}
		out, _ := json.Marshal(req)
		return s.bind(t, string(out))
	}
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"module_url alone", body("imkerei", map[string]any{"issuer": nil, "client_secret": nil}), http.StatusBadRequest},
		{"issuer alone", body("imkerei", map[string]any{"module_url": nil, "client_secret": nil}), http.StatusBadRequest},
		{"secret alone", body("imkerei", map[string]any{"module_url": nil, "issuer": nil}), http.StatusBadRequest},
		{"without secret", body("imkerei", map[string]any{"client_secret": nil}), http.StatusBadRequest},
		{"invalid secret", body("imkerei", map[string]any{"client_secret": "short"}), http.StatusBadRequest},
		{"foreign host", body("imkerei", map[string]any{"module_url": "https://imkerei-k7m2qx9a.evil.example"}), http.StatusBadRequest},
		{"foreign port", body("imkerei", map[string]any{"module_url": testModuleURL + ":8443"}), http.StatusBadRequest},
		{"module without ingress", body("kasse", map[string]any{"module_url": "https://kasse-k7m2qx9a.verein.example"}), http.StatusBadRequest},
		{"for remove", `{"action":"remove","module":"imkerei","purge":false,"module_url":"` + testModuleURL + `","issuer":"` + testIssuer + `","client_secret":"` + testSecret + `"}`, http.StatusBadRequest},
		{"too large", body("imkerei", map[string]any{"issuer": strings.Repeat("a", 2100)}), http.StatusRequestEntityTooLarge},
	} {
		code, out := s.post(t, JobsPath, tc.body)
		if code != tc.status || bytes.Contains(out, []byte(testSecret)) {
			t.Errorf("%s: %d %s", tc.name, code, out)
		}
	}
	if d.ups != 0 || len(d.pulls) != 0 {
		t.Fatalf("refused requests started work: ups %d pulls %v", d.ups, d.pulls)
	}

	code, out := s.post(t, JobsPath, body("imkerei", nil))
	if code != http.StatusAccepted || bytes.Contains(out, []byte(testSecret)) {
		t.Fatalf("install: %d %s", code, out)
	}
	var res struct{ Job Job }
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatal(err)
	}
	done, raw := s.waitJob(t, res.Job.ID)
	if done.State != JobSucceeded || strings.Contains(raw, testSecret) || strings.Contains(raw, testModuleURL) {
		t.Fatalf("job: %+v %s", done, raw)
	}
	secret, err := os.ReadFile(filepath.Join(state, "secrets", "imkerei", "oidc_client_secret"))
	if err != nil || string(secret) != testSecret {
		t.Fatalf("secret file: %q %v", secret, err)
	}
	compose, err := os.ReadFile(composePath(state, "imkerei"))
	if err != nil {
		t.Fatal(err)
	}
	var f composeFile
	if err := json.Unmarshal(compose, &f); err != nil {
		t.Fatal(err)
	}
	env := f.Services["imkerei"].Environment
	if env["VOS_MODULE_URL"] != testModuleURL || env["VOS_OIDC_ISSUER"] != testIssuer || env["VOS_OIDC_CLIENT_ID"] != "imkerei" {
		t.Fatalf("environment: %v", env)
	}
	// The relay sits next to the socket of serve.
	if src := f.Services["vos_relay"].Volumes[0].Source; src != filepath.Join(filepath.Dir(s.socket), "ingress", "imkerei") {
		t.Fatalf("relay mount: %s", src)
	}
	// A new secret means a new revision: Compose recreates the module.
	rev := f.Services["imkerei"].Labels["org.vereinos.sign-in"]
	code, out = s.post(t, JobsPath, body("imkerei", map[string]any{"client_secret": strings.Repeat("z", 43)}))
	if code != http.StatusAccepted {
		t.Fatalf("again: %d %s", code, out)
	}
	_ = json.Unmarshal(out, &res)
	if done, _ := s.waitJob(t, res.Job.ID); done.State != JobSucceeded {
		t.Fatalf("again: %+v", done)
	}
	compose, _ = os.ReadFile(composePath(state, "imkerei"))
	_ = json.Unmarshal(compose, &f)
	if f.Services["imkerei"].Labels["org.vereinos.sign-in"] == rev {
		t.Fatal("same revision for a new secret")
	}
	// The secret is nowhere but in its file.
	res2 := s.stop()
	for name, text := range map[string]string{"log": res2.stderr, "compose.json": string(compose)} {
		if strings.Contains(text, testSecret) || strings.Contains(text, strings.Repeat("z", 43)) {
			t.Errorf("%s shows the secret", name)
		}
	}
	for _, v := range env {
		if strings.Contains(v, testSecret) {
			t.Error("environment holds the secret")
		}
	}
}

func TestServeCatalogEntry(t *testing.T) {
	s, _ := serveWithCatalog(t, newFake())
	code, h, body := s.do(t, http.MethodGet, CatalogPath+"/imkerei")
	if code != http.StatusOK || h.Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s", code, body)
	}
	var res struct{ Manifest json.RawMessage }
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&res); err != nil {
		t.Fatal(err)
	}
	if m := parseManifest(t, res.Manifest); m.ID != "imkerei" || bytes.Contains(body, []byte("module.json")) {
		t.Fatalf("manifest: %s", body)
	}
	for _, path := range []string{CatalogPath + "/kasse", CatalogPath + "/..", CatalogPath + "/core", CatalogPath + "/imkerei/x", CatalogPath + "/"} {
		if code, _, body := s.do(t, http.MethodGet, path); code != http.StatusNotFound {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
	if code, _, _ := s.do(t, http.MethodPost, CatalogPath+"/imkerei"); code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", code)
	}
}

// The relay belongs to the platform: neither its limits nor its usage
// count towards the module, so the numbers match the manifest.
func TestCollectLeavesOutRelay(t *testing.T) {
	d := newFake()
	dir, _ := installWithSignIn(t, d, imkereiIngress(t))
	mods, complete, err := collect(t.Context(), d, dir, true, time.Now(), slog.New(slog.DiscardHandler))
	if err != nil || !complete || len(mods) != 1 {
		t.Fatalf("collect: %+v %v %v", mods, complete, err)
	}
	m := mods[0]
	names := d.statsCalls[len(d.statsCalls)-1]
	if !slices.Equal(names, []string{"vos-imkerei-imkerei-1"}) {
		t.Fatalf("stats for %v", names)
	}
	if m.Resources.MemoryLimitMB != 384 || m.Resources.CPULimit != 1 || *m.Resources.MemoryUsedBytes != 64<<20 || m.State != "running" {
		t.Fatalf("module: %+v", m.Resources)
	}
}

// After a reboot /run is empty: serve makes the socket directories of the
// relays again and starts the relays of running modules; start does the
// same for its module.
func TestRestoreRelaysAfterReboot(t *testing.T) {
	for name, tc := range map[string]struct {
		module string
		wantUp bool
	}{
		"running module": {"running", true},
		"stopped module": {"exited", false},
	} {
		t.Run(name, func(t *testing.T) {
			d := newFake()
			dir, idir := installWithSignIn(t, d, imkereiIngress(t))
			if err := os.RemoveAll(idir); err != nil {
				t.Fatal(err)
			}
			d.psState = tc.module
			d.serviceStates = map[string]string{relayService: "exited"}
			s := startServe(t, d, dir, newClock().now)
			up := "up " + Project("imkerei") + " " + composePath(dir, "imkerei") + " " + relayService
			deadline := time.Now().Add(5 * time.Second)
			for {
				d.mu.Lock()
				called := slices.Contains(d.calls, up)
				d.mu.Unlock()
				fi, err := os.Lstat(filepath.Join(idir, "imkerei"))
				if err == nil && fi.Mode()&os.ModeSticky != 0 && fi.Mode().Perm() == 0o733 && (called || !tc.wantUp) {
					if called != tc.wantUp {
						t.Fatalf("relay started: %v", called)
					}
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("not restored: dir %v %v, calls %v", fi, err, d.calls)
				}
				time.Sleep(10 * time.Millisecond)
			}
			res := s.stop()
			assertNoLock(t, dir)
			if tc.wantUp && !strings.Contains(res.stderr, "relay started again") {
				t.Errorf("log: %s", res.stderr)
			}
		})
	}
	t.Run("start", func(t *testing.T) {
		d := newFake()
		dir, idir := installWithSignIn(t, d, imkereiIngress(t))
		if err := os.RemoveAll(idir); err != nil {
			t.Fatal(err)
		}
		if r := runMain(t, d, "start", "imkerei", "--dir", dir); r.code != 0 {
			t.Fatalf("start: exit %d %s", r.code, r.stderr)
		}
		if fi, err := os.Lstat(filepath.Join(idir, "imkerei")); err != nil || fi.Mode() != os.ModeDir|os.ModeSticky|0o733 {
			t.Fatalf("socket directory: %v %v", fi, err)
		}
	})
}

// A socket directory of an older supervisor (0713) gets the sticky bit
// with the next start and when serve starts, so vos-core can create its
// socket next to the relay's.
func TestOldModuleIngressDirGetsSticky(t *testing.T) {
	want := os.ModeDir | os.ModeSticky | 0o733
	old := func(t *testing.T, idir string) string {
		t.Helper()
		path := filepath.Join(idir, "imkerei")
		if err := os.Chmod(path, 0o713); err != nil {
			t.Fatal(err)
		}
		return path
	}
	t.Run("start", func(t *testing.T) {
		d := newFake()
		dir, idir := installWithSignIn(t, d, imkereiIngress(t))
		path := old(t, idir)
		if r := runMain(t, d, "start", "imkerei", "--dir", dir); r.code != 0 {
			t.Fatalf("start: exit %d %s", r.code, r.stderr)
		}
		if fi, err := os.Lstat(path); err != nil || fi.Mode() != want {
			t.Fatalf("socket directory: %v %v", fi.Mode(), err)
		}
	})
	t.Run("serve", func(t *testing.T) {
		d := newFake()
		dir, idir := installWithSignIn(t, d, imkereiIngress(t))
		path := old(t, idir)
		s := startServe(t, d, dir, newClock().now)
		deadline := time.Now().Add(5 * time.Second)
		for {
			fi, err := os.Lstat(path)
			if err == nil && fi.Mode() == want {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("socket directory: %v %v", fi, err)
			}
			time.Sleep(10 * time.Millisecond)
		}
		s.stop()
	})
}

// The setgid bit of <ingress_dir> (from tmpfiles in the package) gives
// <id> the group of vos-core; ensureIngressDir must not clear it, but a
// directory the umask left at 0700 still gets 0750.
func TestIngressDirKeepsSetgid(t *testing.T) {
	cases := []struct {
		name string
		mode os.FileMode
		want os.FileMode
	}{
		{"setgid", os.ModeSetgid | 0o750, os.ModeDir | os.ModeSetgid | 0o750},
		{"umask", 0o700, os.ModeDir | 0o750},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			idir := ingressDirFor(t)
			mkdirMode(t, idir, tc.mode)
			path, err := ensureIngressDir(idir, "imkerei")
			if err != nil {
				t.Fatal(err)
			}
			fi, err := os.Lstat(idir)
			if err != nil || fi.Mode() != tc.want {
				t.Fatalf("ingress directory: %v %v, want %v", fi.Mode(), err, tc.want)
			}
			parent, err := pathGroup(idir)
			if err != nil {
				t.Fatal(err)
			}
			if child, err := pathGroup(path); err != nil || child != parent {
				t.Errorf("group of %s: %d %v, want %d", path, child, err, parent)
			}
		})
	}
}
