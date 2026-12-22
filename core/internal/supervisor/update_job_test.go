package supervisor

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// withPermissions returns raw with core.ai.use replaced by core.mail.send.
func withPermissions(t *testing.T, raw []byte) []byte {
	t.Helper()
	out := bytes.Replace(raw, []byte(`"core.ai.use"`), []byte(`"core.mail.send"`), 1)
	if bytes.Equal(out, raw) {
		t.Fatal("no core.ai.use in the manifest")
	}
	return out
}

// withMemory returns raw with 512 MB instead of 384.
func withMemory(t *testing.T, raw []byte) []byte {
	t.Helper()
	out := bytes.Replace(raw, []byte(`"memory_mb": 384`), []byte(`"memory_mb": 512`), 1)
	if bytes.Equal(out, raw) {
		t.Fatal("no memory_mb 384 in the manifest")
	}
	return out
}

// getCatalog answers GET /v1/catalog with h, strictly decoded.
func getCatalog(t *testing.T, h *jobsHandler) []CatalogModule {
	t.Helper()
	rec := httptest.NewRecorder()
	h.catalogList(rec, httptest.NewRequest(http.MethodGet, CatalogPath, nil))
	var res struct {
		Modules []CatalogModule
		TooNew  []TooNewModule `json:"too_new"`
	}
	dec := json.NewDecoder(rec.Body)
	dec.DisallowUnknownFields()
	if rec.Code != http.StatusOK || dec.Decode(&res) != nil {
		t.Fatalf("GET %s: %d", CatalogPath, rec.Code)
	}
	return res.Modules
}

func catalogModule(t *testing.T, mods []CatalogModule, id string) CatalogModule {
	t.Helper()
	for _, m := range mods {
		if m.ID == id {
			return m
		}
	}
	t.Fatalf("%s not in the catalog %+v", id, mods)
	return CatalogModule{}
}

// boundRequest is the body of an install or update of m as the catalog shows it.
// Without Publisher it names vereinos.
func boundRequest(action string, m CatalogModule) string {
	return fmt.Sprintf(`{"action":%q,"module":%q,"version":%q,"manifest_sha256":%q,"publisher":%q}`,
		action, m.ID, m.Version, m.ManifestSHA256, cmp.Or(m.Publisher, catalogPublisher))
}

// post runs POST /v1/jobs with h.
func post(h *jobsHandler, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.create(rec, httptest.NewRequest(http.MethodPost, JobsPath, strings.NewReader(body)))
	return rec
}

func errorOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var e struct{ Error string }
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return e.Error
}

// Acceptance 1: what GET /v1/catalog tells about updates, and that
// manifest_sha256 is over the manifest GET /v1/catalog/{id} returns.
func TestCatalogUpdateFields(t *testing.T) {
	installed := noDatabase(t)
	const image = "ghcr.io/vereinos/vereinos-imkerei"
	prev := func(change func(p *CatalogPrevious)) *CatalogPrevious {
		p := &CatalogPrevious{Version: "2026.10.0", Image: image, Egress: true,
			Permissions: []string{"core.members.read", "core.roles.read", "core.events.subscribe", "core.ai.use"}, GuestRights: []string{}, Ledger: []CatalogLedgerKind{},
			BrowserOrigins: []string{}}
		if change != nil {
			change(p)
		}
		return p
	}
	upd := func(consent, unsupported []string) CatalogModule {
		return CatalogModule{Installed: true, InstalledVersion: "2026.10.0", UpdateAvailable: true, Image: image,
			Consent: consent, Unsupported: unsupported, Previous: prev(nil)}
	}
	none := []string{}
	cases := []struct {
		name string
		// entry is the catalog entry; pinned gives it an image.json.
		entry   []byte
		pinned  bool
		noPull  bool
		tamper  func(t *testing.T, dir string)
		id      string
		want    CatalogModule
		wantLog string
	}{
		{name: "installed and older", entry: withVersion(installed, newVersion), pinned: true, id: "imkerei", want: upd(none, none)},
		{name: "installed and the same", entry: installed, pinned: true, id: "imkerei",
			want: CatalogModule{Installed: true, InstalledVersion: "2026.10.0", Image: image, Consent: none, Unsupported: none, Previous: prev(nil)}},
		{name: "not installed", entry: withID(t, "kasse"), pinned: true, id: "kasse",
			want: CatalogModule{Image: "ghcr.io/vereinos/vereinos-kasse", Consent: none, Unsupported: none}},
		{name: "newer with other permissions", entry: withPermissions(t, withVersion(installed, newVersion)), pinned: true, id: "imkerei",
			want: upd([]string{"permissions"}, none)},
		{name: "newer without internet", entry: replaceIn(t, withVersion(installed, newVersion), `"egress": true`, `"egress": false`), pinned: true, id: "imkerei",
			want: upd([]string{"egress"}, none)},
		{name: "newer from another image", entry: replaceIn(t, withVersion(installed, newVersion), image, image+"-neu"), pinned: true, id: "imkerei",
			want: func() CatalogModule {
				m := upd([]string{"image"}, none)
				m.Image = image + "-neu"
				return m
			}()},
		{name: "newer with a database", entry: replaceIn(t, withVersion(installed, newVersion), `"database": ""`, `"database": "sqlite"`), pinned: true, id: "imkerei",
			want: upd([]string{"database"}, []string{"database"})},
		{name: "newer, not pinned", entry: withVersion(installed, newVersion), id: "imkerei",
			want: CatalogModule{Installed: true, InstalledVersion: "2026.10.0", Image: image, Consent: none, Unsupported: none, Previous: prev(nil)}},
		{name: "newer, not pinned, --no-pull", entry: withVersion(installed, newVersion), noPull: true, id: "imkerei", want: upd(none, none)},
		{name: "older in the catalog", entry: withVersion(installed, "2026.9.0"), pinned: true, id: "imkerei",
			want: CatalogModule{Installed: true, InstalledVersion: "2026.10.0", Image: image, Consent: none, Unsupported: none, Previous: prev(nil)}},
		{name: "stored manifest unreadable", entry: withVersion(installed, newVersion), pinned: true, id: "imkerei",
			tamper: func(t *testing.T, dir string) {
				if err := os.WriteFile(manifestPath(dir, "imkerei"), []byte("{"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			want: CatalogModule{Installed: true, InstalledVersion: "2026.10.0", Image: image, Consent: none, Unsupported: none,
				Previous: &CatalogPrevious{Version: "2026.10.0", Permissions: none, GuestRights: none, Ledger: []CatalogLedgerKind{}, BrowserOrigins: none}},
			wantLog: "module=imkerei"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := privateDir(t)
			if r := runMain(t, newFake(), "install", "--manifest", writeManifest(t, installed), "--dir", dir); r.code != 0 {
				t.Fatalf("install: %s", r.stderr)
			}
			if tc.tamper != nil {
				tc.tamper(t, dir)
			}
			digest := ""
			if tc.pinned {
				digest = otherDigest
			}
			var logs bytes.Buffer
			h := &jobsHandler{catalog: catalogSource{dir: pinnedCatalog(t, tc.entry, digest)}, dir: dir, noPull: tc.noPull,
				log: slog.New(slog.NewTextHandler(&logs, nil))}
			got := catalogModule(t, getCatalog(t, h), tc.id)
			// Only the fields of updates and the comparison count here.
			cmp := got
			cmp.ID, cmp.Name, cmp.Version, cmp.Database, cmp.Egress, cmp.Ingress = "", nil, "", "", false, false
			cmp.Resources, cmp.Permissions, cmp.ManifestSHA256, cmp.RoleHints = CatalogResources{}, nil, "", nil
			cmp.GuestRights, cmp.GuestRightNames, cmp.Ledger, cmp.BrowserOrigins = nil, nil, nil, nil
			// Contract and capabilities: TestCatalogCapabilities.
			if cmp.Contract != 1 || cmp.Capabilities == nil || len(cmp.Capabilities) != 0 {
				t.Fatalf("contract %d, capabilities %v", cmp.Contract, cmp.Capabilities)
			}
			cmp.Contract, cmp.Capabilities = 0, nil
			if p := cmp.Previous; p != nil {
				prev := *p
				prev.Contract, prev.Capabilities = 0, nil
				cmp.Previous = &prev
			}
			if cmp.Publisher != catalogPublisher {
				t.Fatalf("publisher %q", cmp.Publisher)
			}
			cmp.Publisher = ""
			if !reflect.DeepEqual(cmp, tc.want) {
				t.Fatalf("got %+v (previous %+v), want %+v (previous %+v); log:\n%s", got, got.Previous, tc.want, tc.want.Previous, logs.String())
			}
			if tc.wantLog != "" && !strings.Contains(logs.String(), "stored module.json is unreadable") ||
				tc.wantLog != "" && !strings.Contains(logs.String(), tc.wantLog) {
				t.Fatalf("log:\n%s", logs.String())
			}

			rec := httptest.NewRecorder()
			h.catalogEntry(rec, tc.id)
			var res struct{ Manifest json.RawMessage }
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &res) != nil {
				t.Fatalf("GET catalog entry: %d %s", rec.Code, rec.Body)
			}
			sum := sha256.Sum256(res.Manifest)
			if got.ManifestSHA256 != hex.EncodeToString(sum[:]) {
				t.Fatalf("manifest_sha256 %s is not over the manifest served", got.ManifestSHA256)
			}
			// The manifest goes out as the catalog holds it, not reformatted.
			if !bytes.Equal(res.Manifest, bytes.TrimSpace(tc.entry)) {
				t.Fatalf("served manifest differs from the catalog:\n%s", res.Manifest)
			}
		})
	}
}

// Guest rights: the catalog names those of the catalog version with
// their names and those of the installed version under previous; new
// guest rights need the consent "provides".
func TestCatalogGuestRights(t *testing.T) {
	installed := noDatabase(t)
	const rights = `"rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben", "imkerei.nachweise.drucken"]`
	newer := replaceIn(t, withVersion(installed, newVersion), rights, rights+`,
    "right_names": {"imkerei.staende.schreiben": {"de": "Stände pflegen", "en": "Manage apiaries"}},
    "guest_rights": ["imkerei.staende.schreiben", "imkerei.staende.lesen"]`)
	dir := privateDir(t)
	if r := runMain(t, newFake(), "install", "--manifest", writeManifest(t, installed), "--dir", dir); r.code != 0 {
		t.Fatalf("install: %s", r.stderr)
	}
	h := &jobsHandler{catalog: catalogSource{dir: pinnedCatalog(t, newer, otherDigest)}, dir: dir, log: slog.New(slog.DiscardHandler)}
	got := catalogModule(t, getCatalog(t, h), "imkerei")
	if !slices.Equal(got.GuestRights, []string{"imkerei.staende.schreiben", "imkerei.staende.lesen"}) ||
		!reflect.DeepEqual(got.GuestRightNames, map[string]map[string]string{"imkerei.staende.schreiben": {"de": "Stände pflegen", "en": "Manage apiaries"}}) {
		t.Fatalf("guest rights %v %v", got.GuestRights, got.GuestRightNames)
	}
	if got.Previous == nil || got.Previous.GuestRights == nil || len(got.Previous.GuestRights) != 0 || !slices.Equal(got.Consent, []string{"provides"}) {
		t.Fatalf("previous %+v, consent %v", got.Previous, got.Consent)
	}
}

// Browser origins: the catalog names those of the catalog version and
// those of the installed version under previous, [] without; a change
// needs the consent "browser_origins".
func TestCatalogBrowserOrigins(t *testing.T) {
	installed := noDatabase(t)
	with := func(raw []byte, list string) []byte {
		return replaceIn(t, raw, `"database"`, `"browser_origins": `+list+`, "database"`)
	}
	for _, tc := range []struct {
		name                     string
		installed, offered       []byte
		want, wantPrev, wantCons []string
	}{
		{"added", installed, with(withVersion(installed, newVersion), `["https://tile.openstreetmap.org"]`),
			[]string{"https://tile.openstreetmap.org"}, []string{}, []string{"browser_origins"}},
		{"removed", with(installed, `["https://tile.openstreetmap.org"]`), withVersion(installed, newVersion),
			[]string{}, []string{"https://tile.openstreetmap.org"}, []string{"browser_origins"}},
		{"reordered", with(installed, `["https://a.example", "https://b.example"]`), with(withVersion(installed, newVersion), `["https://b.example", "https://a.example"]`),
			[]string{"https://b.example", "https://a.example"}, []string{"https://a.example", "https://b.example"}, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := privateDir(t)
			if r := runMain(t, newFake(), "install", "--manifest", writeManifest(t, tc.installed), "--dir", dir); r.code != 0 {
				t.Fatalf("install: %s", r.stderr)
			}
			h := &jobsHandler{catalog: catalogSource{dir: pinnedCatalog(t, tc.offered, otherDigest)}, dir: dir, log: slog.New(slog.DiscardHandler)}
			got := catalogModule(t, getCatalog(t, h), "imkerei")
			if !slices.Equal(got.BrowserOrigins, tc.want) || got.BrowserOrigins == nil || got.Previous == nil ||
				!slices.Equal(got.Previous.BrowserOrigins, tc.wantPrev) || got.Previous.BrowserOrigins == nil || !slices.Equal(got.Consent, tc.wantCons) {
				t.Fatalf("origins %q, previous %+v, consent %q", got.BrowserOrigins, got.Previous, got.Consent)
			}
		})
	}
}

// ledgerJSON is a provides.ledger with the kinds given as JSON.
func ledgerJSON(kinds ...string) string {
	return `"ledger": {"kinds": [` + strings.Join(kinds, ", ") + `]}`
}

const (
	donationKind = `{"kind": "donations.single", "name": {"de": "Einzelspende", "en": "Single donation"}, "personal": true}`
	feeKind      = `{"kind": "fees.collection", "name": {"de": "Einzug", "en": "Collection"}, "personal": false}`
)

// Acceptance 3: the catalog names the kinds of provides.ledger of the
// catalog version in their order and those of the installed version
// under previous, [] without; new kinds need the consent "provides".
func TestCatalogLedger(t *testing.T) {
	const rights = `"imkerei.nachweise.drucken"]`
	installed := replaceIn(t, noDatabase(t), rights, rights+", "+ledgerJSON(feeKind))
	newer := replaceIn(t, withVersion(noDatabase(t), newVersion), rights, rights+", "+ledgerJSON(donationKind, feeKind))
	fee := CatalogLedgerKind{Kind: "fees.collection", Name: map[string]string{"de": "Einzug", "en": "Collection"}}
	donation := CatalogLedgerKind{Kind: "donations.single", Name: map[string]string{"de": "Einzelspende", "en": "Single donation"}, Personal: true}
	cases := []struct {
		name               string
		installed, offered []byte
		tamper             bool
		want, wantPrevious []CatalogLedgerKind
		wantConsent        []string
	}{
		{name: "kind added", installed: installed, offered: newer,
			want: []CatalogLedgerKind{donation, fee}, wantPrevious: []CatalogLedgerKind{fee}, wantConsent: []string{"provides"}},
		{name: "none before", installed: noDatabase(t), offered: newer,
			want: []CatalogLedgerKind{donation, fee}, wantPrevious: []CatalogLedgerKind{}, wantConsent: []string{"provides"}},
		{name: "none offered", installed: noDatabase(t), offered: withVersion(noDatabase(t), newVersion),
			want: []CatalogLedgerKind{}, wantPrevious: []CatalogLedgerKind{}, wantConsent: []string{}},
		{name: "stored manifest unreadable", installed: installed, offered: newer, tamper: true,
			want: []CatalogLedgerKind{donation, fee}, wantPrevious: []CatalogLedgerKind{}, wantConsent: []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := privateDir(t)
			if r := runMain(t, newFake(), "install", "--manifest", writeManifest(t, tc.installed), "--dir", dir); r.code != 0 {
				t.Fatalf("install: %s", r.stderr)
			}
			if tc.tamper {
				if err := os.WriteFile(manifestPath(dir, "imkerei"), []byte("{"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			h := &jobsHandler{catalog: catalogSource{dir: pinnedCatalog(t, tc.offered, otherDigest)}, dir: dir, log: slog.New(slog.DiscardHandler)}
			got := catalogModule(t, getCatalog(t, h), "imkerei")
			if !reflect.DeepEqual(got.Ledger, tc.want) {
				t.Fatalf("ledger %+v, want %+v", got.Ledger, tc.want)
			}
			if got.Previous == nil || !reflect.DeepEqual(got.Previous.Ledger, tc.wantPrevious) {
				t.Fatalf("previous %+v, want ledger %+v", got.Previous, tc.wantPrevious)
			}
			if !slices.Equal(got.Consent, tc.wantConsent) {
				t.Fatalf("consent %q, want %q", got.Consent, tc.wantConsent)
			}
		})
	}
	// Not installed: no previous, the kinds of the catalog version.
	h := &jobsHandler{catalog: catalogSource{dir: pinnedCatalog(t, newer, otherDigest)}, dir: privateDir(t), log: slog.New(slog.DiscardHandler)}
	if got := catalogModule(t, getCatalog(t, h), "imkerei"); got.Previous != nil || len(got.Ledger) != 2 {
		t.Fatalf("not installed: previous %+v, ledger %+v", got.Previous, got.Ledger)
	}
}

// Acceptance 3: a signed catalog imported between the catalog the
// administration saw and the job makes install and update refuse.
func TestJobRefusesCatalogImportedMeanwhile(t *testing.T) {
	e := newMergeEnv(t, true)
	d := newFake()
	var logs lockedBuffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	h := &jobsHandler{runner: &jobRunner{base: context.Background(), now: time.Now, log: log}, catalog: e.source(), dir: e.dir,
		env: Env{Docker: d, Stdout: io.Discard, Stderr: io.Discard, Now: time.Now}, log: log}

	shown := catalogModule(t, getCatalog(t, h), "imkerei")
	newer := withPermissions(t, withVersion(imkerei(t), newVersion))
	if r := e.k.importCatalog(t, e.dir, catalogJSON(t, issued1, signedModule(t, newer, otherDigest))); r.code != 0 {
		t.Fatal(r.stderr)
	}
	if rec := post(h, boundRequest(ActionInstall, shown)); rec.Code != http.StatusConflict || errorOf(t, rec) != "catalog_differs" {
		t.Fatalf("install: %d %s", rec.Code, rec.Body)
	}
	if jobs := h.runner.list(); len(jobs) != 0 || len(d.calls) != 0 || len(d.pulls) != 0 {
		t.Fatalf("jobs %+v, calls %v, pulls %v", jobs, d.calls, d.pulls)
	}
	// The log names module, version and hash, nothing of the manifest.
	if l := logs.String(); !strings.Contains(l, "module=imkerei") || !strings.Contains(l, shown.ManifestSHA256) || strings.Contains(l, "core.mail.send") {
		t.Fatalf("log:\n%s", l)
	}

	// Installed in 2026.10.0, the update to the signed version is shown;
	// then a newer catalog comes.
	if r := runMain(t, newFake(), "install", "--manifest", writeManifest(t, imkerei(t)), "--dir", e.dir); r.code != 0 {
		t.Fatalf("install: %s", r.stderr)
	}
	shown = catalogModule(t, getCatalog(t, h), "imkerei")
	if shown.Version != newVersion || !shown.UpdateAvailable || !slices.Equal(shown.Consent, []string{"permissions"}) {
		t.Fatalf("catalog: %+v", shown)
	}
	newest := withPermissions(t, withVersion(imkerei(t), "2026.11.1"))
	if r := e.k.importCatalog(t, e.dir, catalogJSON(t, issued2, signedModule(t, newest, otherDigest))); r.code != 0 {
		t.Fatal(r.stderr)
	}
	if rec := post(h, boundRequest(ActionUpdate, shown)); rec.Code != http.StatusConflict || errorOf(t, rec) != "catalog_differs" {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	if jobs := h.runner.list(); len(jobs) != 0 {
		t.Fatalf("jobs %+v", jobs)
	}

	// The import comes after the job was accepted: the job checks again
	// under the lock and ends with the code.
	shown = catalogModule(t, getCatalog(t, h), "imkerei")
	if r := e.k.importCatalog(t, e.dir, catalogJSON(t, issued3, signedModule(t, withVersion(imkerei(t), "2026.11.2"), otherDigest))); r.code != 0 {
		t.Fatal(r.stderr)
	}
	o := updateOptions{catalog: h.catalog, version: shown.Version, manifestSHA256: shown.ManifestSHA256}
	err := updateJob(context.Background(), h.env, log, e.dir, "imkerei", o)
	if code := jobCode(context.Background(), err); code != CodeCatalogDiffers {
		t.Fatalf("code %q: %v", code, err)
	}
	assertNoLock(t, e.dir)
	if st, _ := readState(moduleDir(e.dir, "imkerei")); st == nil || st.Version != "2026.10.0" {
		t.Fatalf("state %+v", st)
	}
}

// The same version with another manifest (the package changed under the
// job) is refused too: the hash binds, not only the version.
func TestUpdateJobManifestChanged(t *testing.T) {
	e := newTransportEnv(t, noDatabase(t))
	shown := catalogModule(t, getCatalog(t, e.h), "imkerei")
	path := filepath.Join(e.catalog, "imkerei", "module.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, withMemory(t, raw), 0o644); err != nil {
		t.Fatal(err)
	}
	o := updateOptions{catalog: e.h.catalog, recipients: e.recipients, version: shown.Version, manifestSHA256: shown.ManifestSHA256}
	err = updateJob(context.Background(), e.h.env, e.h.log, e.dir, "imkerei", o)
	if code := jobCode(context.Background(), err); code != CodeCatalogDiffers {
		t.Fatalf("code %q: %v", code, err)
	}
	if len(e.d.pulls) != 0 || len(e.d.seq) != 0 || e.version(t, "imkerei") != "2026.10.0" {
		t.Fatalf("changed: pulls %q seq %q", e.d.pulls, e.d.seq)
	}
	// Synchronously the same.
	if rec := post(e.h, boundRequest(ActionUpdate, shown)); rec.Code != http.StatusConflict || errorOf(t, rec) != "catalog_differs" {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
}

// runUpdate posts an update of module id as the catalog shows it and
// waits for the job.
func (e *transportEnv) runUpdate(t *testing.T, id string) Job {
	t.Helper()
	rec := post(e.h, boundRequest(ActionUpdate, catalogModule(t, getCatalog(t, e.h), id)))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("update %s: %d %s", id, rec.Code, rec.Body)
	}
	var res struct{ Job Job }
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Job.Action != ActionUpdate || res.Job.Module != id || res.Job.State != JobRunning || res.Job.All || res.Job.Purge || len(res.Job.Steps) != 0 {
		t.Fatalf("new job: %+v", res.Job)
	}
	e.h.runner.wait()
	jobs := e.h.runner.list()
	if jobs[0].ID != res.Job.ID {
		t.Fatalf("jobs %+v", jobs)
	}
	assertNoLock(t, e.dir)
	return jobs[0]
}

// Acceptance 4: an update job over the socket.
func TestUpdateJob(t *testing.T) {
	t.Run("resources only, without database", func(t *testing.T) {
		e := newTransportEnv(t, noDatabase(t))
		path := filepath.Join(e.catalog, "imkerei", "module.json")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, withMemory(t, raw), 0o644); err != nil {
			t.Fatal(err)
		}
		j := e.runUpdate(t, "imkerei")
		if j.State != JobSucceeded || j.Code != "" {
			t.Fatalf("job %+v\n%s", j, e.logs.String())
		}
		st, err := readState(moduleDir(e.dir, "imkerei"))
		if err != nil || st.Version != newVersion || st.Image != imkereiRepo+"@"+otherDigest {
			t.Fatalf("state %+v %v", st, err)
		}
		if got := e.ev.list(); !slices.Equal(got, []string{"up imkerei"}) {
			t.Fatalf("events %q", got)
		}
		compose, _ := os.ReadFile(composePath(e.dir, "imkerei"))
		if !bytes.Contains(compose, []byte(fmt.Sprint(512*1024*1024))) {
			t.Fatalf("compose.json without the new limit:\n%s", compose)
		}
		if n := len(ageBackups(t, e.out)); n != 0 {
			t.Fatalf("%d backups", n)
		}
		if v := e.version(t, "kasse"); v != "2026.10.0" {
			t.Fatalf("kasse at %s", v)
		}
	})
	t.Run("with database", func(t *testing.T) {
		e := newTransportEnv(t, noDatabase(t))
		j := e.runUpdate(t, "kasse")
		if j.State != JobSucceeded || j.Code != "" {
			t.Fatalf("job %+v\n%s", j, e.logs.String())
		}
		st, err := readState(moduleDir(e.dir, "kasse"))
		if err != nil || st.Version != newVersion || st.Image != kasseRepo+"@"+otherDigest {
			t.Fatalf("state %+v %v", st, err)
		}
		if got := e.ev.list(); !slices.Equal(got, []string{"backup", "up kasse"}) {
			t.Fatalf("events %q", got)
		}
		if n := len(ageBackups(t, e.out)); n != 1 {
			t.Fatalf("%d backups", n)
		}
	})

	refused := []struct {
		name  string
		setup func(t *testing.T, e *transportEnv)
		code  string
	}{
		{"other permissions", func(t *testing.T, e *transportEnv) {
			path := filepath.Join(e.catalog, "kasse", "module.json")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, withPermissions(t, raw), 0o644); err != nil {
				t.Fatal(err)
			}
		}, CodeConsentRequired},
		{"update.json", func(t *testing.T, e *transportEnv) {
			if err := writeUpdateMarker(e.dir, updateMarker{ID: "kasse", From: "2026.10.0", To: newVersion, StartedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}, CodeUpdating},
		{"restore pending", func(t *testing.T, e *transportEnv) {
			if err := writeUpdateMarker(e.dir, updateMarker{ID: "kasse", From: "2026.10.0", To: newVersion, Phase: phaseRestorePending, StartedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}, CodeUpdating},
		{"not installed", func(t *testing.T, e *transportEnv) {
			if err := os.RemoveAll(moduleDir(e.dir, "kasse")); err != nil {
				t.Fatal(err)
			}
		}, CodeNotInstalled},
	}
	for _, tc := range refused {
		t.Run(tc.name, func(t *testing.T) {
			e := newTransportEnv(t, noDatabase(t))
			tc.setup(t, e)
			j := e.runUpdate(t, "kasse")
			if j.State != JobFailed || j.Code != tc.code {
				t.Fatalf("job %+v, want %s\n%s", j, tc.code, e.logs.String())
			}
			if len(e.d.pulls) != 0 || len(e.d.seq) != 0 || len(e.d.execs) != 0 || len(ageBackups(t, e.out)) != 0 {
				t.Fatalf("changed: pulls %q seq %q execs %q", e.d.pulls, e.d.seq, e.d.execs)
			}
			if _, err := os.Lstat(previousDir(e.dir, "kasse")); err == nil {
				t.Fatal("kasse has previous/")
			}
		})
	}
}

func TestServeUpdateBusy(t *testing.T) {
	d := newFake()
	d.pullStarted, d.pullRelease = make(chan struct{}, 1), make(chan struct{})
	s, _ := serveWithCatalog(t, d)
	j := s.startJob(t, s.bind(t, `{"action":"install","module":"imkerei"}`))
	<-d.pullStarted
	code, out := s.post(t, JobsPath, s.bind(t, `{"action":"update","module":"imkerei"}`))
	close(d.pullRelease)
	if code != http.StatusConflict || !strings.Contains(string(out), `"busy"`) {
		t.Fatalf("%d %s", code, out)
	}
	s.waitJob(t, j.ID)
}

// GET /v1/catalog names contract and capabilities of the catalog version
// and of the installed one, so the core asks before it allows one.
func TestCatalogCapabilities(t *testing.T) {
	installed := noDatabase(t)
	dir := privateDir(t)
	if r := runMain(t, newFake(), "install", "--manifest", writeManifest(t, installed), "--dir", dir); r.code != 0 {
		t.Fatalf("install: %s", r.stderr)
	}
	entry := []byte(strings.Replace(string(withVersion(installed, "2026.12.1")), `{`, `{"contract": 2, "capabilities": ["offline", "wasm"],`, 1))
	h := &jobsHandler{catalog: catalogSource{dir: pinnedCatalog(t, entry, otherDigest)}, dir: dir, log: slog.New(slog.DiscardHandler)}
	got := catalogModule(t, getCatalog(t, h), "imkerei")
	if got.Contract != 2 || !slices.Equal(got.Capabilities, []string{"offline", "wasm"}) || got.Previous == nil ||
		got.Previous.Contract != 1 || got.Previous.Capabilities == nil || len(got.Previous.Capabilities) != 0 {
		t.Fatalf("got %+v (previous %+v)", got, got.Previous)
	}
}
