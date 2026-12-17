package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// replaceIn returns raw with old replaced by new once; the manifest must
// hold old.
func replaceIn(t *testing.T, raw []byte, old, new string) []byte {
	t.Helper()
	if !strings.Contains(string(raw), old) {
		t.Fatalf("manifest lacks %q", old)
	}
	return []byte(strings.Replace(string(raw), old, new, 1))
}

// addSelfService gives the manifest raw a page for every member.
func addSelfService(t *testing.T, raw []byte) []byte {
	return replaceIn(t, raw, `"imkerei.nachweise.drucken"]`, `"imkerei.nachweise.drucken"], "self_service": `+selfServiceJSON)
}

// withFeeLedger is noDatabase with a provides.ledger of one kind that
// is not personal.
func withFeeLedger(t *testing.T) []byte {
	return replaceIn(t, noDatabase(t), `"imkerei.nachweise.drucken"]`, `"imkerei.nachweise.drucken"], `+ledgerJSON(feeKind))
}

// addDonationKind adds a personal kind to the provides.ledger of raw.
func addDonationKind(t *testing.T, raw []byte) []byte {
	return replaceIn(t, raw, feeKind, feeKind+", "+donationKind)
}

// updateWithConsent runs the work of an update job of imkerei in e for
// the entry of the catalog with consent, as serve would.
func updateWithConsent(t *testing.T, e *updateEnv, consent []string) error {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	entry, ok := findCatalog(readCatalog(catalogSource{dir: e.catalog}, log), "imkerei")
	if !ok {
		t.Fatal("imkerei not in the catalog")
	}
	o := updateOptions{catalog: catalogSource{dir: e.catalog}, recipients: e.recipients, outDir: e.out,
		version: entry.m.Version, manifestSHA256: manifestSHA256(entry.raw), consent: consent}
	env := Env{Docker: e.d, Stdout: io.Discard, Stderr: io.Discard, Getenv: func(string) string { return "" },
		Now:         func() time.Time { return time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC) },
		WaitTimeout: 200 * time.Millisecond, PollInterval: 10 * time.Millisecond, SettleTime: 20 * time.Millisecond, Executable: fakeExecutable(t)}
	return updateJob(context.Background(), env, log, e.dir, "imkerei", o)
}

// Acceptance 1: an update with consent runs only when the consent is
// exactly what changes; another database and a surface that comes or
// goes are refused with any consent. Neither refusal pulls.
func TestUpdateConsent(t *testing.T) {
	perms := func(t *testing.T, raw []byte) []byte { return replaceIn(t, raw, `"core.ai.use"`, `"core.mail.send"`) }
	cases := []struct {
		name      string
		installed func(t *testing.T) []byte
		// offered changes the installed manifest; the version is newer.
		offered func(t *testing.T, raw []byte) []byte
		consent []string
		code    string
		// check looks at the files after a succeeded update.
		check func(t *testing.T, e *updateEnv)
		// recreated: the network changes its internet access, so the
		// update takes the module down before it starts the new version.
		recreated bool
	}{
		{name: "permissions with consent", installed: noDatabase, offered: perms, consent: []string{"permissions"}},
		{name: "permissions without consent", installed: noDatabase, offered: perms, code: CodeConsentRequired},
		{name: "permissions, empty consent", installed: noDatabase, offered: perms, consent: []string{}, code: CodeConsentRequired},
		{name: "too much consent", installed: noDatabase, offered: perms, consent: []string{"permissions", "egress"}, code: CodeConsentRequired},
		{name: "too little consent", installed: noDatabase, offered: func(t *testing.T, raw []byte) []byte {
			return replaceIn(t, perms(t, raw), `"egress": true`, `"egress": false`)
		}, consent: []string{"permissions"}, code: CodeConsentRequired},
		{name: "consent to what does not change", installed: noDatabase, offered: func(t *testing.T, raw []byte) []byte {
			return withMemory(t, raw)
		}, consent: []string{"image"}, code: CodeConsentRequired},
		{name: "egress and permissions in any order", installed: noDatabase, offered: func(t *testing.T, raw []byte) []byte {
			return replaceIn(t, perms(t, raw), `"egress": true`, `"egress": false`)
		}, consent: []string{"permissions", "egress"}, recreated: true, check: func(t *testing.T, e *updateEnv) {
			if !networkInternal(t, e.dir) {
				t.Fatal("the network of the module still reaches the internet")
			}
		}},
		{name: "ingress port with consent", installed: imkereiIngress, offered: func(t *testing.T, raw []byte) []byte {
			return replaceIn(t, raw, `"port": 3000`, `"port": 3001`)
		}, consent: []string{"ingress"}, check: func(t *testing.T, e *updateEnv) {
			if to := relayTarget(t, e.dir); to != "imkerei:3001" {
				t.Fatalf("relay forwards to %s", to)
			}
		}},
		// A page for every member (K-S1): added or changed only with the
		// consent to provides.
		{name: "self-service page without consent", installed: imkereiIngress, offered: addSelfService, code: CodeConsentRequired},
		{name: "self-service page with consent", installed: imkereiIngress, offered: addSelfService, consent: []string{"provides"}},
		{name: "self-service page changed without consent", installed: func(t *testing.T) []byte { return addSelfService(t, imkereiIngress(t)) }, offered: func(t *testing.T, raw []byte) []byte {
			return replaceIn(t, raw, `"/mine"`, `"/meine"`)
		}, code: CodeConsentRequired},
		{name: "self-service page changed with consent", installed: func(t *testing.T) []byte { return addSelfService(t, imkereiIngress(t)) }, offered: func(t *testing.T, raw []byte) []byte {
			return replaceIn(t, raw, `"/mine"`, `"/meine"`)
		}, consent: []string{"provides"}},
		// Origins the surface loads from in the browser: added, removed or
		// changed only with the consent to browser_origins.
		{name: "browser origins added without consent", installed: imkereiIngress, offered: addBrowserOrigins, code: CodeConsentRequired},
		{name: "browser origins added with consent", installed: imkereiIngress, offered: addBrowserOrigins, consent: []string{"browser_origins"}},
		{name: "browser origin changed without consent", installed: func(t *testing.T) []byte { return addBrowserOrigins(t, imkereiIngress(t)) }, offered: func(t *testing.T, raw []byte) []byte {
			return replaceIn(t, raw, `"https://tile.openstreetmap.org"`, `"https://tiles.example.org"`)
		}, code: CodeConsentRequired},
		{name: "browser origins reordered", installed: func(t *testing.T) []byte { return addBrowserOrigins(t, imkereiIngress(t)) }, offered: func(t *testing.T, raw []byte) []byte {
			return replaceIn(t, raw, `["https://tile.openstreetmap.org", "https://nominatim.openstreetmap.org"]`, `["https://nominatim.openstreetmap.org", "https://tile.openstreetmap.org"]`)
		}},
		{name: "browser origins removed with consent", installed: func(t *testing.T) []byte { return addBrowserOrigins(t, imkereiIngress(t)) }, offered: func(t *testing.T, raw []byte) []byte {
			return replaceIn(t, raw, `"browser_origins": ["https://tile.openstreetmap.org", "https://nominatim.openstreetmap.org"], `, ``)
		}, consent: []string{"browser_origins"}},
		// Booking suggestions for the cash book (K-F3): a new kind, or a
		// kind that becomes personal, only with the consent to provides.
		{name: "ledger kind added without consent", installed: withFeeLedger, offered: addDonationKind, code: CodeConsentRequired},
		{name: "ledger kind added with consent", installed: withFeeLedger, offered: addDonationKind, consent: []string{"provides"}},
		{name: "ledger kind becomes personal without consent", installed: withFeeLedger, offered: func(t *testing.T, raw []byte) []byte {
			return replaceIn(t, raw, `"personal": false`, `"personal": true`)
		}, code: CodeConsentRequired},
		{name: "database, with consent", installed: noDatabase, offered: func(t *testing.T, raw []byte) []byte {
			return replaceIn(t, perms(t, raw), `"database": ""`, `"database": "sqlite"`)
		}, consent: []string{"permissions"}, code: CodeUpdateUnsupported},
		{name: "database, without consent", installed: imkerei, offered: func(t *testing.T, raw []byte) []byte {
			return replaceIn(t, raw, `"database": "sqlite"`, `"database": "postgres"`)
		}, code: CodeUpdateUnsupported},
		{name: "ingress added, with consent", installed: imkerei, offered: func(t *testing.T, raw []byte) []byte {
			return replaceIn(t, raw, `"database"`, `"ingress": { "port": 3000, "path": "/" }, "database"`)
		}, consent: []string{"ingress"}, code: CodeUpdateUnsupported},
		{name: "ingress removed, with consent", installed: imkereiIngress, offered: func(t *testing.T, raw []byte) []byte {
			return replaceIn(t, raw, ingressLine, "")
		}, consent: []string{"ingress"}, code: CodeUpdateUnsupported},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			installed := tc.installed(t)
			e := newUpdateEnv(t, installed)
			offered := tc.offered(t, withVersion(installed, newVersion))
			e.offer(t, offered, otherDigest)
			before := moduleFileContents(t, e.dir)
			err := updateWithConsent(t, e, tc.consent)
			if tc.code != "" {
				if code := jobCode(context.Background(), err); code != tc.code {
					t.Fatalf("code %q, want %q: %v", code, tc.code, err)
				}
				e.assertUnchanged(t, before)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			st, err := readState(moduleDir(e.dir, "imkerei"))
			if err != nil || st.Version != newVersion {
				t.Fatalf("state %+v %v", st, err)
			}
			stored, _ := os.ReadFile(manifestPath(e.dir, "imkerei"))
			if !bytes.Equal(bytes.TrimSpace(stored), bytes.TrimSpace(offered)) {
				t.Fatalf("stored manifest:\n%s", stored)
			}
			if tc.check != nil {
				tc.check(t, e)
			}
			want := []string{"up"}
			if tc.recreated {
				want = []string{"down", "up"}
			}
			if got := e.d.downUp(); !slices.Equal(got, want) {
				t.Fatalf("docker %q, want %q", got, want)
			}
		})
	}
}

// downUp lists the compose down and up calls of d in order.
func (f *fakeDocker) downUp() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(f.seq), func(s string) bool { return s != "down" && s != "up" })
}

// Acceptance 2: an update with consent that does not keep running goes
// back to the old compose.json, network and relay included.
func TestUpdateConsentRollsBackCompose(t *testing.T) {
	installed := imkereiIngress(t)
	e := newUpdateEnv(t, installed)
	offered := replaceIn(t, replaceIn(t, withVersion(installed, newVersion), `"port": 3000`, `"port": 3001`), `"egress": false`, `"egress": true`)
	e.offer(t, offered, otherDigest)
	before := moduleFileContents(t, e.dir)
	e.d.imageStates = map[string]string{newRef: "restarting"}
	err := updateWithConsent(t, e, []string{"egress", "ingress"})
	if err == nil || !strings.Contains(err.Error(), "update of module imkerei to 2026.11.0 failed") {
		t.Fatalf("err %v", err)
	}
	after := moduleFileContents(t, e.dir)
	if !bytes.Equal(before[composeName], after[composeName]) || !bytes.Equal(before[manifestName], after[manifestName]) {
		t.Fatalf("not rolled back:\n%s", after[composeName])
	}
	if !networkInternal(t, e.dir) || relayTarget(t, e.dir) != "imkerei:3000" {
		t.Fatal("network or relay not rolled back")
	}
	// The network is recreated for the update and again for the rollback,
	// each time with the compose.json of the old version in place; then
	// the old version starts with the data of its snapshot.
	if got := e.d.downUp(); !slices.Equal(got, []string{"down", "up", "down", "up"}) {
		t.Fatalf("docker %q", got)
	}
	e.d.mu.Lock()
	downs := slices.Clone(e.d.downFiles)
	e.d.mu.Unlock()
	for i, f := range downs {
		if internal, err := composeInternal([]byte(f), "imkerei"); err != nil || !internal {
			t.Fatalf("down %d with internal %v (%v):\n%s", i, internal, err, f)
		}
	}
	if len(downs) != 2 {
		t.Fatalf("%d downs", len(downs))
	}
}

// When the down of a rollback fails, the files are already back; the
// second rollback still recreates the network the new version made,
// although the compose.json in place no longer differs.
func TestUpdateConsentRollbackDownFails(t *testing.T) {
	installed := replaceIn(t, noDatabase(t), `"egress": true`, `"egress": false`)
	e := newUpdateEnv(t, installed)
	e.offer(t, replaceIn(t, withVersion(installed, newVersion), `"egress": false`, `"egress": true`), otherDigest)
	before := moduleFileContents(t, e.dir)
	e.d.imageStates = map[string]string{newRef: "restarting"}
	downs := 0
	e.d.afterDown = func(string) {
		if downs++; downs == 2 {
			e.d.downErr = fmt.Errorf("docker compose down: no answer")
		}
	}
	err := updateWithConsent(t, e, []string{"egress"})
	if err == nil || !strings.Contains(err.Error(), "its network was not recreated") {
		t.Fatalf("err %v", err)
	}
	if after := moduleFileContents(t, e.dir); !bytes.Equal(before[composeName], after[composeName]) {
		t.Fatalf("not rolled back:\n%s", after[composeName])
	}
	if mk, err := readUpdateMarker(e.dir, "imkerei"); err != nil || mk == nil {
		t.Fatalf("mark %+v, %v", mk, err)
	}
	e.d.mu.Lock()
	e.d.afterDown, e.d.downErr, e.d.imageStates, e.d.seq, e.d.downFiles = nil, nil, nil, nil, nil
	e.d.mu.Unlock()
	if r := runMain(t, e.d, "update", "imkerei", "--rollback", "--dir", e.dir); r.code != 0 {
		t.Fatalf("rollback: %d %s", r.code, r.stderr)
	}
	if got := e.d.downUp(); !slices.Equal(got, []string{"down", "up"}) {
		t.Fatalf("docker %q", got)
	}
	if internal, err := composeInternal([]byte(e.d.downFiles[0]), "imkerei"); err != nil || !internal {
		t.Fatalf("down with internal %v (%v)", internal, err)
	}
}

// A failed down stops the update before anything is written; the module
// goes back to the old version.
func TestUpdateConsentNetworkDownFails(t *testing.T) {
	installed := noDatabase(t)
	e := newUpdateEnv(t, installed)
	offered := replaceIn(t, withVersion(installed, newVersion), `"egress": true`, `"egress": false`)
	e.offer(t, offered, otherDigest)
	before := moduleFileContents(t, e.dir)
	e.d.downErr = fmt.Errorf("network in use")
	err := updateWithConsent(t, e, []string{"egress"})
	if err == nil || !strings.Contains(err.Error(), "recreating the network of module imkerei failed") {
		t.Fatalf("err %v", err)
	}
	after := moduleFileContents(t, e.dir)
	if !bytes.Equal(before[composeName], after[composeName]) || !bytes.Equal(before[manifestName], after[manifestName]) {
		t.Fatalf("not rolled back:\n%s", after[composeName])
	}
}

// readCompose reads compose.json of imkerei.
func readCompose(t *testing.T, dir string) composeFile {
	t.Helper()
	data, err := os.ReadFile(composePath(dir, "imkerei"))
	if err != nil {
		t.Fatal(err)
	}
	var f composeFile
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func networkInternal(t *testing.T, dir string) bool {
	t.Helper()
	return readCompose(t, dir).Networks[Network("imkerei")].Internal
}

// relayTarget is the --to of the relay of imkerei.
func relayTarget(t *testing.T, dir string) string {
	t.Helper()
	cmd := readCompose(t, dir).Services[relayService].Command
	i := slices.Index(cmd, "--to")
	if i < 0 || i+1 >= len(cmd) {
		t.Fatalf("relay command %q", cmd)
	}
	return cmd[i+1]
}

// Acceptance 3: consent goes only with update, from the fixed list, each
// once; otherwise 400 and no job.
func TestServeConsentChecked(t *testing.T) {
	e := newTransportEnv(t, noDatabase(t))
	shown := catalogModule(t, getCatalog(t, e.h), "imkerei")
	bound := func(action, consent string) string {
		return strings.TrimSuffix(boundRequest(action, shown), "}") + `,"consent":` + consent + `}`
	}
	for name, body := range map[string]string{
		"install":   bound(ActionInstall, `["permissions"]`),
		"start":     `{"action":"start","module":"imkerei","consent":[]}`,
		"backup":    `{"action":"backup","module":"imkerei","consent":["egress"]}`,
		"transport": `{"action":"transport","updates":[{"module":"imkerei","version":"2026.11.0"}],"consent":[]}`,
		"unknown":   bound(ActionUpdate, `["permissions","network"]`),
		"database":  bound(ActionUpdate, `["database"]`),
		"duplicate": bound(ActionUpdate, `["permissions","permissions"]`),
		"no list":   bound(ActionUpdate, `"permissions"`),
		"null item": bound(ActionUpdate, `[null]`),
	} {
		t.Run(name, func(t *testing.T) {
			rec := post(e.h, body)
			if rec.Code != http.StatusBadRequest || errorOf(t, rec) != "invalid_request" {
				t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
			}
			if jobs := e.h.runner.list(); len(jobs) != 0 {
				t.Fatalf("jobs %+v", jobs)
			}
		})
	}
	// With consent that fits, the update runs.
	path := e.catalog + "/imkerei/module.json"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, withPermissions(t, raw), 0o644); err != nil {
		t.Fatal(err)
	}
	shown = catalogModule(t, getCatalog(t, e.h), "imkerei")
	rec := post(e.h, bound(ActionUpdate, `["permissions"]`))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	e.h.runner.wait()
	if j := e.h.runner.list()[0]; j.State != JobSucceeded {
		t.Fatalf("job %+v\n%s", j, e.logs.String())
	}
}

// Acceptance 2: egress turns internal of the module network, another
// ingress.port the target of the relay; everything else stays as install
// would write it for the new version.
func TestUpdatedComposeEgressAndPort(t *testing.T) {
	signIn := &SignInFiles{ModuleURL: "https://imkerei-abcdefgh.verein.example", Issuer: "https://verein.example", SecretFile: "/state/secrets/imkerei/oidc", Rev: "r1"}
	cases := []struct {
		name string
		raw  []byte
		db   DBFiles
		ing  *Ingress
	}{
		{"sqlite with surface and sign-in", imkereiIngress(t), DBFiles{}, &Ingress{RelayImage: otherDigest, Dir: "/run/ingress/imkerei", SignIn: signIn}},
		{"postgres with relay over TCP", imkereiPGIngress(t), testDBFiles(t), &Ingress{RelayImage: otherDigest, Port: 20000}},
	}
	for _, tc := range cases {
		for _, egress := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, egress %v", tc.name, egress), func(t *testing.T) {
				oldRaw := tc.raw
				newRaw := replaceIn(t, withVersion(tc.raw, newVersion), `"port": 3000`, `"port": 3001`)
				if egress {
					newRaw = replaceIn(t, newRaw, `"egress": false`, `"egress": true`)
				} else {
					oldRaw = replaceIn(t, oldRaw, `"egress": false`, `"egress": true`)
				}
				old, err := Compose(parseManifest(t, oldRaw), imkereiRepo+"@"+testDigest, tc.db, tc.ing, nil)
				if err != nil {
					t.Fatal(err)
				}
				newM := parseManifest(t, newRaw)
				want, err := Compose(newM, newRef, tc.db, tc.ing, nil)
				if err != nil {
					t.Fatal(err)
				}
				got, stale, err := updatedCompose(old, newM, newRef, nil)
				if err != nil || stale != nil || !bytes.Equal(got, want) {
					t.Fatalf("updated: %v %v\n%s\nwant\n%s", err, stale, got, want)
				}
				var f composeFile
				if err := json.Unmarshal(got, &f); err != nil {
					t.Fatal(err)
				}
				if f.Networks[Network("imkerei")].Internal == egress {
					t.Fatalf("internal %v with egress %v", f.Networks[Network("imkerei")].Internal, egress)
				}
				cmd := f.Services[relayService].Command
				if i := slices.Index(cmd, "--to"); i < 0 || cmd[i+1] != "imkerei:3001" {
					t.Fatalf("relay %q", cmd)
				}
			})
		}
	}
	// A relay the new version has no surface for, or one without --to.
	oldM := parseManifest(t, imkereiIngress(t))
	old, err := Compose(oldM, imkereiRepo+"@"+testDigest, DBFiles{}, &Ingress{RelayImage: otherDigest, Dir: "/run/ingress/imkerei"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := updatedCompose(old, parseManifest(t, imkerei(t)), newRef, nil); err == nil {
		t.Fatal("relay without surface accepted")
	}
	// The derivation needs --to; the file Compose writes has it anyway.
	broken := bytes.Replace(old, []byte(`"--to"`), []byte(`"--from"`), 1)
	if _, err := derivedCompose(broken, oldM, newRef, nil); err == nil {
		t.Fatal("relay without --to accepted")
	}
	if got, stale, err := updatedCompose(broken, oldM, newRef, nil); err != nil || stale != nil || !bytes.Contains(got, []byte(`"--to"`)) {
		t.Fatalf("relay without --to not refreshed: %v %v", err, stale)
	}
}

// An update job to the version installed succeeds only as "up to date"
// with the very module.json installed: the core takes over the manifest
// of a succeeded job, so the same version must not succeed with another
// one, consent or not. Neither case pulls or touches Docker.
func TestUpdateConsentSameVersion(t *testing.T) {
	perms := func(t *testing.T, raw []byte) []byte { return replaceIn(t, raw, `"core.ai.use"`, `"core.mail.send"`) }
	for _, tc := range []struct {
		name    string
		offered func(t *testing.T, raw []byte) []byte
		digest  string
		consent []string
		code    string
	}{
		{name: "same manifest", offered: func(_ *testing.T, raw []byte) []byte { return raw }, digest: testDigest},
		{name: "permissions with consent", offered: perms, digest: testDigest, consent: []string{"permissions"}, code: CodeNotNewer},
		{name: "resources only", offered: withMemory, digest: testDigest, code: CodeNotNewer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installed := noDatabase(t)
			e := newUpdateEnv(t, installed)
			e.offer(t, tc.offered(t, installed), tc.digest)
			before := moduleFileContents(t, e.dir)
			err := updateWithConsent(t, e, tc.consent)
			if tc.code == "" && err != nil {
				t.Fatal(err)
			}
			if code := jobCode(context.Background(), err); tc.code != "" && code != tc.code {
				t.Fatalf("code %q, want %q: %v", code, tc.code, err)
			}
			e.assertUnchanged(t, before)
			e.d.mu.Lock()
			defer e.d.mu.Unlock()
			if len(e.d.pulls) != 0 || len(e.d.seq) != 0 {
				t.Fatalf("pulls %q, docker %q", e.d.pulls, e.d.seq)
			}
		})
	}
}

// addBrowserOrigins gives the manifest raw the browser origins of the
// imkerei.
func addBrowserOrigins(t *testing.T, raw []byte) []byte {
	return replaceIn(t, raw, `"database"`, `"browser_origins": ["https://tile.openstreetmap.org", "https://nominatim.openstreetmap.org"], "database"`)
}
