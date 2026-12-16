package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// runOIDC runs `vos-core oidc-client args…` as the owner of core.db.
func (f *recoverFixture) runOIDC(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runOIDCClient(context.Background(), args, recoverEnv{
		environ: f.environ,
		stdout:  &out,
		stderr:  &errOut,
		euid:    os.Geteuid,
		now:     func() time.Time { return f.now },
	})
	return code, out.String(), errOut.String()
}

// manifestFile writes the imkerei manifest and returns its path.
func (f *recoverFixture) manifestFile() string { return f.writeManifest(imkereiManifest()) }

// writeManifest writes m to a temporary module.json and returns its path.
func (f *recoverFixture) writeManifest(m *manifest.Manifest) string {
	f.t.Helper()
	data, err := json.Marshal(m)
	if err != nil {
		f.t.Fatal(err)
	}
	path := filepath.Join(f.t.TempDir(), "module.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		f.t.Fatal(err)
	}
	return path
}

func (f *recoverFixture) auditActions(action string) []audit.Record {
	f.t.Helper()
	log, err := audit.New(f.st, audit.Options{Key: testKey})
	if err != nil {
		f.t.Fatal(err)
	}
	recs, err := log.List(context.Background(), audit.Filter{Action: action})
	if err != nil {
		f.t.Fatal(err)
	}
	return recs
}

func TestOIDCClientSet(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	path := f.manifestFile()
	code, stdout, stderr := f.runOIDC("set", "--manifest", path, "--redirect-uri", wiredRedirect, "--redirect-uri", "http://localhost:3000/cb")
	if code != 0 {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
	secret := strings.TrimSuffix(stdout, "\n")
	if len(secret) != 43 || strings.Count(stdout, "\n") != 1 {
		t.Fatalf("stdout = %q, want only the secret", stdout)
	}
	if strings.Contains(stderr, secret) {
		t.Fatal("the secret reached stderr")
	}
	for _, want := range []string{`"imkerei"`, "client_id:     imkerei", oidc.DiscoveryPath, "Restart vos-core"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	var hash []byte
	var uris string
	if err := f.st.DB().QueryRow(`SELECT secret_sha256, redirect_uris FROM oidc_clients WHERE id = 'imkerei'`).Scan(&hash, &uris); err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256([]byte(secret)); !bytes.Equal(hash, sum[:]) {
		t.Fatal("stored hash is not SHA-256 of the printed secret")
	}
	if uris != `["http://localhost:3000/cb","`+wiredRedirect+`"]` {
		t.Fatalf("redirect_uris = %s", uris)
	}
	recs := f.auditActions(oidc.ActionClientSet)
	if len(recs) != 1 || recs[0].Actor != cliActor || recs[0].Target != (audit.Target{Type: oidc.TargetClient, ID: "imkerei"}) {
		t.Fatalf("audit = %+v", recs)
	}

	// set again replaces the secret.
	_, again, _ := f.runOIDC("set", "--manifest", path, "--redirect-uri", wiredRedirect)
	if again == stdout {
		t.Fatal("the second set printed the same secret")
	}

	code, list, _ := f.runOIDC("list")
	if code != 0 || !strings.Contains(list, "imkerei") || !strings.Contains(list, wiredRedirect) || !strings.Contains(list, "2026-10-22T09:00:00Z") ||
		strings.Contains(list, strings.TrimSpace(again)) || strings.Contains(list, "localhost:3000") {
		t.Fatalf("list (exit %d):\n%s", code, list)
	}
}

func TestOIDCClientSetRejects(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	path := f.manifestFile()
	coreM := imkereiManifest()
	coreM.ID, coreM.Provides.Rights = "core", []string{"core.members.read"}
	corePath := f.writeManifest(coreM)
	longPath := f.writeManifest(longRightManifest())
	for name, args := range map[string][]string{
		"http on a remote host": {"set", "--manifest", path, "--redirect-uri", "http://imkerei.verein.example/cb"},
		"fragment":              {"set", "--manifest", path, "--redirect-uri", wiredRedirect + "#x"},
		"no redirect URI":       {"set", "--manifest", path},
		"no manifest":           {"set", "--redirect-uri", wiredRedirect},
		"missing manifest file": {"set", "--manifest", filepath.Join(t.TempDir(), "nope.json"), "--redirect-uri", wiredRedirect},
		"no subcommand":         {},
		"unknown subcommand":    {"rotate"},
		"remove without id":     {"remove"},
		"list with argument":    {"list", "x"},
		"reserved id core":      {"set", "--manifest", corePath, "--redirect-uri", wiredRedirect},
		"right too long":        {"set", "--manifest", longPath, "--redirect-uri", wiredRedirect},
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, _ := f.runOIDC(args...)
			if code != exitConfig || stdout != "" {
				t.Fatalf("exit %d, stdout %q; want 2 and nothing on stdout", code, stdout)
			}
		})
	}
	var n int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM oidc_clients`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d clients stored (%v)", n, err)
	}
}

func TestOIDCClientRemove(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	if code, _, stderr := f.runOIDC("set", "--manifest", f.manifestFile(), "--redirect-uri", wiredRedirect); code != 0 {
		t.Fatalf("set: %s", stderr)
	}
	for _, q := range []string{
		`INSERT INTO oidc_codes (code_hash, client_id, account_id, redirect_uri, code_challenge, nonce, auth_time, expires_at)
		 VALUES (zeroblob(32), 'imkerei', '` + accountA + `', '` + wiredRedirect + `', '` + strings.Repeat("a", 43) + `', '', '2026-10-22T09:00:00Z', '2099-01-01T00:00:00Z')`,
		`INSERT INTO oidc_tokens (token_hash, client_id, account_id, expires_at) VALUES (zeroblob(32), 'imkerei', '` + accountA + `', '2099-01-01T00:00:00Z')`,
	} {
		if _, err := f.st.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	code, stdout, stderr := f.runOIDC("remove", "imkerei")
	if code != 0 || stdout != "" || !strings.Contains(stderr, "removed") {
		t.Fatalf("exit %d, stdout %q, stderr %s", code, stdout, stderr)
	}
	var n int
	if err := f.st.DB().QueryRow(`SELECT (SELECT COUNT(*) FROM oidc_clients) + (SELECT COUNT(*) FROM oidc_codes) + (SELECT COUNT(*) FROM oidc_tokens)`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d rows left (%v)", n, err)
	}
	if recs := f.auditActions(oidc.ActionClientRemove); len(recs) != 1 || recs[0].Target.ID != "imkerei" || recs[0].Actor != cliActor {
		t.Fatalf("audit = %+v", recs)
	}
	if code, _, stderr := f.runOIDC("remove", "imkerei"); code != exitRuntime || !strings.Contains(stderr, "no client") {
		t.Fatalf("second remove: exit %d, %s", code, stderr)
	}
}

// Without a database the command does not create one.
func TestOIDCClientNeedsDatabase(t *testing.T) {
	f := newRecoverFixture(t)
	f.environ = []string{f.environ[0], "VOS_DATA_DIR=" + t.TempDir()}
	if code, _, stderr := f.runOIDC("list"); code != exitRuntime || !strings.Contains(stderr, "there is no database") {
		t.Fatalf("exit %d, %s", code, stderr)
	}
}

// set and remove write audit entries and need the existing core.key; they
// never create one. list reads no audit entry and works without it.
func TestOIDCClientNeedsCoreKey(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	if code, _, stderr := f.runOIDC("set", "--manifest", f.manifestFile(), "--redirect-uri", wiredRedirect); code != 0 {
		t.Fatalf("set: %s", stderr)
	}
	keyPath := filepath.Join(f.dir, auth.KeyFile)
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"set", "--manifest", f.manifestFile(), "--redirect-uri", wiredRedirect},
		{"remove", "imkerei"},
	} {
		code, stdout, stderr := f.runOIDC(args...)
		if code != exitConfig || stdout != "" || !strings.Contains(stderr, "core.key") {
			t.Fatalf("%s: exit %d, stdout %q, stderr:\n%s", args[0], code, stdout, stderr)
		}
		if _, err := os.Stat(keyPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s created %s (%v)", args[0], keyPath, err)
		}
	}
	code, stdout, stderr := f.runOIDC("list")
	if code != 0 || !strings.Contains(stdout, "imkerei") {
		t.Fatalf("list: exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
	if recs := f.auditActions(oidc.ActionClientRemove); len(recs) != 0 {
		t.Fatalf("remove without core.key wrote %+v", recs)
	}
}

// A stored module the catalog cannot take (registered before set checked
// the catalog) does not block set for other modules; it is left out as at
// start.
func TestOIDCClientSetBesideBadStoredClient(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	log, err := audit.New(f.st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oidc.SetClient(context.Background(), f.st, log, cliActor, longRightManifest(), []string{wiredRedirect}, f.now); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := f.runOIDC("set", "--manifest", f.manifestFile(), "--redirect-uri", wiredRedirect); code != 0 {
		t.Fatalf("exit %d:\n%s", code, stderr)
	}
	code, _, stderr := f.runOIDC("set", "--manifest", f.writeManifest(longRightManifest()), "--redirect-uri", wiredRedirect)
	if code != exitConfig || !strings.Contains(stderr, "rights catalog") {
		t.Fatalf("exit %d:\n%s", code, stderr)
	}
}

// list marks a client whose stored manifest no longer validates.
func TestPrintClientsMarksInvalidManifest(t *testing.T) {
	var out bytes.Buffer
	printClients(&out, "http://localhost:8300", []oidc.Client{{ID: "core", RedirectURIs: []string{wiredRedirect}}, {ID: "imkerei", Manifest: imkereiManifest()}}, nil)
	lines := strings.Split(out.String(), "\n")
	if !strings.Contains(lines[1], "core (invalid manifest") || strings.Contains(lines[2], "invalid") {
		t.Fatalf("list:\n%s", out.String())
	}
}

// A counter of the top bar belongs to one module (acceptance 2): set
// refuses a second provider with exit code 2 and a hint, and leaves the
// first one registered.
func TestOIDCClientSetCounterTaken(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	withChat := func(id string) *manifest.Manifest {
		m := imkereiManifest()
		m.ID, m.Provides = id, manifest.Provides{Counters: []string{"chat"}}
		m.Permissions = []string{manifest.CountersWrite}
		return m
	}
	if code, _, stderr := f.runOIDC("set", "--manifest", f.writeManifest(withChat("chat")), "--redirect-uri", wiredRedirect); code != 0 {
		t.Fatalf("first provider: exit %d:\n%s", code, stderr)
	}
	code, stdout, stderr := f.runOIDC("set", "--manifest", f.writeManifest(withChat("anderer")), "--redirect-uri", wiredRedirect)
	if code != exitConfig || stdout != "" || !strings.Contains(stderr, `"chat" is provided by "chat"`) || !strings.Contains(stderr, "provides.counters") {
		t.Fatalf("second provider: exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
	if code, _, stderr := f.runOIDC("set", "--manifest", f.writeManifest(withChat("chat")), "--redirect-uri", wiredRedirect); code != 0 {
		t.Fatalf("first provider again: exit %d:\n%s", code, stderr)
	}
	var n int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM oidc_clients`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d clients stored (%v), want 1", n, err)
	}
}

func TestResolveRedirectURIs(t *testing.T) {
	cases := []struct {
		name, publicURL, moduleURL string
		uris                       []string
		want                       []string
		bad                        int
	}{
		{"path on localhost subdomain", "http://verein.localhost:8300", "http://imkerei-x.verein.localhost:8300/",
			[]string{"/callback"}, []string{"http://imkerei-x.verein.localhost:8300/callback"}, 0},
		{"other module host refused", "http://verein.localhost:8300", "http://imkerei-x.verein.localhost:8300/",
			[]string{"http://other.verein.localhost:8300/cb"}, []string{}, 1},
		{"own module host", "https://verein.example", "https://imkerei-x.verein.example/",
			[]string{"https://imkerei-x.verein.example/cb"}, []string{"https://imkerei-x.verein.example/cb"}, 0},
		{"without surface", "https://verein.example", "",
			[]string{"https://imkerei.verein.example/cb"}, []string{"https://imkerei.verein.example/cb"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, bad := resolveRedirectURIs(tc.publicURL, tc.moduleURL, tc.uris)
			if !slices.Equal(got, tc.want) || len(bad) != tc.bad {
				t.Fatalf("got %q, errors %v; want %q and %d errors", got, bad, tc.want, tc.bad)
			}
			for _, err := range bad {
				if !errors.Is(err, oidc.ErrInvalidRedirectURI) {
					t.Errorf("error %v does not wrap ErrInvalidRedirectURI", err)
				}
			}
		})
	}
}
