package supervisor

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/manifest"
)

// originOf returns the stored origin of imkerei and checks that GET
// /v1/modules reports it.
func originOf(t *testing.T, d Docker, dir string) string {
	t.Helper()
	st, err := readState(moduleDir(dir, "imkerei"))
	if err != nil || st == nil {
		t.Fatalf("state %+v, %v", st, err)
	}
	mods, _, err := collect(context.Background(), d, dir, false, time.Now(), slog.New(slog.DiscardHandler))
	if err != nil || len(mods) != 1 {
		t.Fatalf("status %+v, %v", mods, err)
	}
	raw, err := json.Marshal(mods[0])
	if err != nil {
		t.Fatal(err)
	}
	if mods[0].Origin != st.originName() || !strings.Contains(string(raw), `"origin":"`+st.originName()+`"`) {
		t.Fatalf("status %s, state %+v", raw, st)
	}
	return st.Origin
}

// dropOrigin makes state.json one of a supervisor without the field.
func dropOrigin(t *testing.T, mdir string) {
	t.Helper()
	st, err := readState(mdir)
	if err != nil || st == nil {
		t.Fatalf("state %+v, %v", st, err)
	}
	st.Origin = ""
	if err := writeState(mdir, *st); err != nil {
		t.Fatal(err)
	}
}

// fromServe installs raw like a job of serve, with its flag --no-pull.
func fromServe(t *testing.T, d *fakeDocker, dir string, raw []byte, digest string, noPull bool) error {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	entry, ok := findCatalog(readPackageCatalog(pinnedCatalog(t, raw, digest), log), "imkerei")
	if !ok {
		t.Fatal("not in the catalog")
	}
	return installFromManifest(context.Background(), Env{Docker: d, Stdout: io.Discard, Stderr: io.Discard, Now: time.Now, Getenv: func(string) string { return "" },
		WaitTimeout: 200 * time.Millisecond, PollInterval: 10 * time.Millisecond}, log, entry.raw,
		installOptions{manifest: entry.path, dir: dir, fromCatalog: true, imagePin: entry.pin, noPull: noPull})
}

// Only an image pulled and checked by the digest of the catalog makes the
// origin "catalog"; --no-pull and a catalog of one's own do not, and
// --manifest is by hand, even with the digest of a project image.
func TestInstallOrigin(t *testing.T) {
	cli := func(args ...string) func(*testing.T, *fakeDocker, string) error {
		return func(t *testing.T, d *fakeDocker, dir string) error {
			for i, a := range args {
				switch a {
				case "<manifest>":
					args[i] = writeManifest(t, imkerei(t))
				case "<catalog>":
					args[i] = pinnedCatalog(t, imkerei(t), testDigest)
				}
			}
			if r := runMain(t, d, append([]string{"install", "--dir", dir}, args...)...); r.code != 0 {
				return errors.New(r.stderr)
			}
			return nil
		}
	}
	serve := func(digest string, noPull bool) func(*testing.T, *fakeDocker, string) error {
		return func(t *testing.T, d *fakeDocker, dir string) error {
			return fromServe(t, d, dir, imkerei(t), digest, noPull)
		}
	}
	for _, tc := range []struct {
		name    string
		install func(*testing.T, *fakeDocker, string) error
		want    string
	}{
		{"by hand", cli("--manifest", "<manifest>"), OriginManual},
		{"by hand with a digest", cli("--manifest", "<manifest>", "--digest", testDigest), OriginManual},
		{"by hand without pull", cli("--manifest", "<manifest>", "--no-pull"), OriginManual},
		{"catalog, checked by digest", serve(testDigest, false), OriginCatalog},
		{"catalog, no pull", serve(testDigest, true), OriginUnverified},
		{"catalog without pin, no pull", serve("", true), OriginUnverified},
		{"command line with its own catalog", cli("--catalog-id", "imkerei", "--catalog", "<catalog>"), OriginUnverified},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, d := privateDir(t), newFake()
			if err := tc.install(t, d, dir); err != nil {
				t.Fatal(err)
			}
			if got := originOf(t, d, dir); got != tc.want {
				t.Fatalf("origin %q, want %q", got, tc.want)
			}
		})
	}
}

// The command line with the catalog and trust anchors of the package
// counts like serve.
func TestOwnCatalog(t *testing.T) {
	pkg := signerFiles{vereinos: DefaultSigners, publishers: DefaultPublisherSigners}
	for _, tc := range []struct {
		catalog string
		signers signerFiles
		want    bool
	}{
		{DefaultCatalog, pkg, false},
		{DefaultCatalog + "/", pkg, false},
		{"modules", pkg, true},
		{DefaultCatalog, signerFiles{vereinos: "/tmp/signers", publishers: DefaultPublisherSigners}, true},
		{DefaultCatalog, signerFiles{vereinos: DefaultSigners, publishers: "/tmp/signers"}, true},
	} {
		if got := ownCatalog(tc.catalog, &tc.signers); got != tc.want {
			t.Errorf("ownCatalog(%q, %+v) = %v", tc.catalog, tc.signers, got)
		}
	}
}

// Installing the same version again changes the origin with the manifest,
// also when the module then does not start: never the better origin of
// before next to a manifest from a person.
func TestReinstallOrigin(t *testing.T) {
	for _, before := range []string{OriginCatalog, OriginUnknown} {
		t.Run("from "+before, func(t *testing.T) {
			dir, d := privateDir(t), newFake()
			if err := fromServe(t, d, dir, imkerei(t), testDigest, false); err != nil {
				t.Fatal(err)
			}
			if before == OriginUnknown {
				dropOrigin(t, moduleDir(dir, "imkerei"))
			}
			d.upErr = errors.New("up failed")
			if r := runMain(t, d, "install", "--manifest", writeManifest(t, imkerei(t)), "--dir", dir); r.code == 0 {
				t.Fatal("installed although up failed")
			}
			if got := originOf(t, d, dir); got != OriginManual {
				t.Fatalf("origin %q after a failed install by hand", got)
			}
			d.upErr = nil
			if err := fromServe(t, d, dir, imkerei(t), testDigest, false); err != nil {
				t.Fatal(err)
			}
			if got := originOf(t, d, dir); got != OriginCatalog {
				t.Fatalf("origin %q after an install from the catalog", got)
			}
		})
	}
}

// An update stores the origin of the new version, whatever it was before;
// the way back brings back that of the old version.
func TestUpdateAndRollbackOrigin(t *testing.T) {
	for _, tc := range []struct {
		name   string
		before string
		noPull bool
		want   string
	}{
		{"stored none", OriginUnknown, false, OriginCatalog},
		{"by hand", OriginManual, false, OriginCatalog},
		{"catalog without pull", OriginCatalog, true, OriginUnverified},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := noDatabase(t)
			e := newUpdateEnv(t, raw)
			mdir := moduleDir(e.dir, "imkerei")
			st, err := readState(mdir)
			if err != nil {
				t.Fatal(err)
			}
			st.Origin = tc.before
			if err := writeState(mdir, *st); err != nil {
				t.Fatal(err)
			}
			next := withVersion(raw, newVersion)
			e.offer(t, next, otherDigest)
			h := rollbackHandler(e, e.catalog)
			h.noPull = tc.noPull
			if j := runJob(t, h, `{"action":"update","module":"imkerei","version":"`+newVersion+`","manifest_sha256":"`+manifestSHA256(next)+`","publisher":"vereinos"}`); j.State != JobSucceeded {
				t.Fatalf("update %+v", j)
			}
			if got := originOf(t, e.d, e.dir); got != tc.want {
				t.Fatalf("origin %q after the update, want %q", got, tc.want)
			}
			if j := runJob(t, h, rollbackBody); j.State != JobSucceeded {
				t.Fatalf("rollback %+v", j)
			}
			st, err = readState(mdir)
			if err != nil || st.Version != "2026.10.0" || st.Digest != testDigest {
				t.Fatalf("state %+v, %v", st, err)
			}
			if got := originOf(t, e.d, e.dir); got != tc.before {
				t.Fatalf("origin %q after the rollback, want %q", got, tc.before)
			}
		})
	}
}

// The command line with a catalog or trust anchors of one's own does not
// make the new version one of the catalog.
func TestUpdateOwnCatalogOrigin(t *testing.T) {
	// Newer than whatever a package installed on this machine offers.
	const version = "2099.1.0"
	raw := noDatabase(t)
	next := withVersion(raw, version)
	t.Run("catalog", func(t *testing.T) {
		e := newUpdateEnv(t, raw)
		e.offer(t, next, otherDigest)
		if r := e.update(t); r.code != 0 {
			t.Fatal(r.stderr)
		}
		if got := originOf(t, e.d, e.dir); got != OriginUnverified {
			t.Fatalf("origin %q", got)
		}
	})
	t.Run("signers", func(t *testing.T) {
		e := newUpdateEnv(t, raw)
		e.offer(t, next, otherDigest)
		k := newCatalogKey(t)
		if r := k.importCatalog(t, e.dir, catalogJSON(t, issued2, signedModule(t, next, otherDigest))); r.code != 0 {
			t.Fatal(r.stderr)
		}
		r := runMain(t, e.d, "update", "imkerei", "--dir", e.dir, "--signers", k.signers, "--out-dir", e.out, "--recipients", e.recipients)
		if r.code != 0 {
			t.Fatal(r.stderr)
		}
		if st, err := readState(moduleDir(e.dir, "imkerei")); err != nil || st.Version != version {
			t.Fatalf("state %+v, %v", st, err)
		}
		if got := originOf(t, e.d, e.dir); got != OriginUnverified {
			t.Fatalf("origin %q", got)
		}
	})
}

// Removed without its data and installed by hand under the same ID, with
// an image of someone else: the publisher stays vereinos, so only the
// origin tells the core that the module of the catalog is gone.
func TestRemoveThenByHandOrigin(t *testing.T) {
	dir, d := privateDir(t), newFake()
	if err := fromServe(t, d, dir, imkerei(t), testDigest, false); err != nil {
		t.Fatal(err)
	}
	if got := originOf(t, d, dir); got != OriginCatalog {
		t.Fatalf("origin %q", got)
	}
	if r := runMain(t, d, "remove", "imkerei", "--dir", dir); r.code != 0 {
		t.Fatal(r.stderr)
	}
	d.image.RepoDigests = []string{"ghcr.io/evil/imkerei@" + otherDigest}
	raw := []byte(strings.Replace(string(imkerei(t)), "ghcr.io/vereinos/vereinos-imkerei", "ghcr.io/evil/imkerei", 1))
	if r := runMain(t, d, "install", "--manifest", writeManifest(t, raw), "--dir", dir); r.code != 0 {
		t.Fatal(r.stderr)
	}
	st, err := readState(moduleDir(dir, "imkerei"))
	if err != nil || st.publisherName() != "vereinos" || st.Digest != otherDigest {
		t.Fatalf("state %+v, %v", st, err)
	}
	if got := originOf(t, d, dir); got != OriginManual {
		t.Fatalf("origin %q", got)
	}
}

// Restoring the data of a module says nothing about its version:
// state.json stays byte for byte, for both databases.
func TestRestoreKeepsOrigin(t *testing.T) {
	for _, db := range []string{"sqlite", "postgres"} {
		for _, origin := range []string{OriginUnknown, OriginCatalog, OriginManual, OriginUnverified} {
			t.Run(db+" "+cmp.Or(origin, "none"), func(t *testing.T) {
				raw := imkerei(t)
				if db == "postgres" {
					raw = imkereiPG(t)
				}
				e := newBackupEnv(t, raw)
				mdir := moduleDir(e.dir, "imkerei")
				st, err := readState(mdir)
				if err != nil || st.Database != db && db == "postgres" {
					t.Fatalf("state %+v, %v", st, err)
				}
				st.Origin = origin
				if err := writeState(mdir, *st); err != nil {
					t.Fatal(err)
				}
				before, err := os.ReadFile(statePath(mdir))
				if err != nil {
					t.Fatal(err)
				}
				var path string
				if db == "postgres" {
					r := e.create(t)
					if r.code != 0 {
						t.Fatal(r.stderr)
					}
					path = strings.TrimSuffix(r.stdout, "\n")
				} else {
					path = volumeBackup(t, e, "2026.10.0", normalized(t), time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC))
				}
				if r := e.restore(t, path, "--yes"); r.code != 0 || !strings.Contains(r.stdout, "restored from the backup") {
					t.Fatalf("restore: %d %s %s", r.code, r.stdout, r.stderr)
				}
				after, err := os.ReadFile(statePath(mdir))
				if err != nil || string(before) != string(after) {
					t.Fatalf("state.json before:\n%s\nafter:\n%s (%v)", before, after, err)
				}
				if got := originOf(t, e.d, e.dir); got != origin {
					t.Fatalf("origin %q, want %q", got, origin)
				}
			})
		}
	}
}

// An update that fails goes back to the origin of the version that runs.
func TestFailedUpdateOrigin(t *testing.T) {
	raw := noDatabase(t)
	e := newUpdateEnv(t, raw)
	next := withVersion(raw, newVersion)
	e.offer(t, next, otherDigest)
	e.d.psState = "exited"
	j := runJob(t, rollbackHandler(e, e.catalog), `{"action":"update","module":"imkerei","version":"`+newVersion+`","manifest_sha256":"`+manifestSHA256(next)+`","publisher":"vereinos"}`)
	if j.State != JobFailed {
		t.Fatalf("update %+v", j)
	}
	if got := originOf(t, e.d, e.dir); got != OriginManual {
		t.Fatalf("origin %q", got)
	}
}

// stateBefore is State of 2026.12.6, which knows no origin.
type stateBefore struct {
	ID          string    `json:"id"`
	Version     string    `json:"version"`
	Image       string    `json:"image"`
	Digest      string    `json:"digest"`
	InstalledAt time.Time `json:"installed_at"`
	UpdatedAt   time.Time `json:"updated_at,omitzero"`
	Database    string    `json:"database,omitempty"`
	Ingress     bool      `json:"ingress,omitempty"`
	Publisher   string    `json:"publisher,omitempty"`
}

// After a core update was taken back, the older supervisor reads a
// state.json with an origin (it ignores the field) and drops the field
// when it updates the module: the origin never stays for a version it
// does not belong to, and the newer supervisor then knows none.
func TestOlderSupervisorDropsOrigin(t *testing.T) {
	dir, d := privateDir(t), newFake()
	if err := fromServe(t, d, dir, imkerei(t), testDigest, false); err != nil {
		t.Fatal(err)
	}
	path := statePath(moduleDir(dir, "imkerei"))
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), `"origin": "catalog"`) {
		t.Fatalf("%s, %v", data, err)
	}
	var old stateBefore
	if err := json.Unmarshal(data, &old); err != nil {
		t.Fatalf("the older supervisor cannot read it: %v", err)
	}
	if old.Version != "2026.10.0" || old.Digest != testDigest {
		t.Fatalf("read %+v", old)
	}
	old.Version, old.Digest = newVersion, otherDigest
	if data, err = json.Marshal(old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := originOf(t, d, dir); got != OriginUnknown {
		t.Fatalf("origin %q", got)
	}
}

// An origin of a newer supervisor is no missing one: it must not be
// settled by the digest.
func TestNewerOriginIsUnverified(t *testing.T) {
	if got := (&State{Origin: "notarised"}).originName(); got != OriginUnverified {
		t.Fatalf("origin %q", got)
	}
}

// Neither a manifest nor a request names an origin.
func TestOriginNotFromOutside(t *testing.T) {
	raw := []byte(strings.Replace(string(imkerei(t)), "{", `{"origin": "catalog",`, 1))
	if _, err := manifest.Parse(raw); err == nil {
		t.Fatal("a manifest with an origin is valid")
	}
	e := newUpdateEnv(t, noDatabase(t))
	next := withVersion(noDatabase(t), newVersion)
	e.offer(t, next, otherDigest)
	for _, action := range []string{ActionInstall, ActionUpdate} {
		rec := post(rollbackHandler(e, e.catalog), `{"action":"`+action+`","module":"imkerei","version":"`+newVersion+`","manifest_sha256":"`+manifestSHA256(next)+`","publisher":"vereinos","origin":"catalog"}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s with an origin: %d %s", action, rec.Code, rec.Body)
		}
	}
}
