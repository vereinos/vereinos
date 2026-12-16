package modules

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// updatedManifest is imkerei 2026.11.0 with a core permission more.
var updatedManifest = strings.Replace(strings.Replace(testManifest, `"version":"2026.10.0"`, `"version":"2026.11.0"`, 1),
	`"permissions":[]`, `"permissions":["core.members.read"]`, 1)

// updateBody is the body of an update to updatedManifest with consent
// (JSON, "" for none).
func updateBody(consent string) string {
	body := `{"version":"2026.11.0","manifest_sha256":"` + ManifestSHA256([]byte(updatedManifest)) + `","publisher":"vereinos"`
	if consent != "" {
		body += `,"consent":` + consent
	}
	return body + "}"
}

const updatePath = Prefix + "/imkerei/update"

// fakeClock is a clock tests move by hand.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type updateEnv struct {
	sup   *fakeSup
	prov  *fakeProvisioner
	aud   *fakeAudit
	st    *store.Store
	clock *fakeClock
	h     *Handler
}

func newUpdateEnv(t *testing.T) *updateEnv {
	t.Helper()
	e := &updateEnv{sup: &fakeSup{manifests: map[string]string{"imkerei": updatedManifest},
		mods: []Status{{ID: "imkerei", Version: "2026.10.0", State: StateRunning}}},
		prov: &fakeProvisioner{}, aud: &fakeAudit{}, st: storetest.New(t),
		clock: &fakeClock{t: time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)}}
	e.h = e.handler(t)
	return e
}

// handler is a new handler on the store of e, as after a restart of the core.
func (e *updateEnv) handler(t *testing.T) *Handler {
	t.Helper()
	return newTestHandler(t, Options{Supervisor: e.sup, Provisioner: e.prov, Audit: e.aud, Store: e.st, Now: e.clock.now})
}

// rows returns the pending updates.
func (e *updateEnv) rows(t *testing.T) []pendingUpdate {
	t.Helper()
	rows, err := e.h.queryUpdates(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func (e *updateEnv) updates() []string {
	e.prov.mu.Lock()
	defer e.prov.mu.Unlock()
	var out []string
	for _, m := range e.prov.updated {
		out = append(out, m.ID+" "+m.Version)
	}
	return out
}

// start asks for the update with consent ["permissions"] and returns the job ID.
func (e *updateEnv) start(t *testing.T) string {
	t.Helper()
	rec := do(t, e.h, "admin", http.MethodPost, updatePath, updateBody(`["permissions"]`))
	var res struct{ Job struct{ ID string } }
	if rec.Code != http.StatusAccepted || json.Unmarshal(rec.Body.Bytes(), &res) != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return res.Job.ID
}

// Acceptance 4: the rights and the fresh confirmation of an update with
// consent.
func TestUpdateConsentRights(t *testing.T) {
	for _, tc := range []struct {
		who    string
		status int
		code   string
	}{
		{"", http.StatusUnauthorized, "unauthenticated"},
		{"stale", http.StatusForbidden, "reauth_required"},
		{"viewer", http.StatusForbidden, "forbidden"},
		{"member", http.StatusForbidden, "forbidden"},
	} {
		e := newUpdateEnv(t)
		rec := do(t, e.h, tc.who, http.MethodPost, updatePath, updateBody(`["permissions"]`))
		if rec.Code != tc.status || errorCode(t, rec) != tc.code {
			t.Fatalf("%q: %d %s", tc.who, rec.Code, rec.Body)
		}
		if len(e.sup.started) != 0 || len(e.rows(t)) != 0 || len(e.aud.all()) != 0 {
			t.Fatalf("%q: jobs %+v, rows %+v, audit %+v", tc.who, e.sup.started, e.rows(t), e.aud.all())
		}
	}
}

// Acceptance 4: consent is checked before anything happens; another
// database is refused with update_unsupported.
func TestUpdateConsentRefused(t *testing.T) {
	for _, tc := range []struct {
		name, path, body string
		status           int
		code             string
	}{
		{"database", updatePath, updateBody(`["database"]`), http.StatusConflict, "update_unsupported"},
		{"database and permissions", updatePath, updateBody(`["permissions","database"]`), http.StatusConflict, "update_unsupported"},
		{"unknown", updatePath, updateBody(`["network"]`), http.StatusBadRequest, "invalid_request"},
		{"duplicate", updatePath, updateBody(`["egress","egress"]`), http.StatusBadRequest, "invalid_request"},
		{"no list", updatePath, updateBody(`"egress"`), http.StatusBadRequest, "invalid_request"},
		{"install", Prefix + "/imkerei/install", updateBody(`["permissions"]`), http.StatusBadRequest, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newUpdateEnv(t)
			rec := do(t, e.h, "admin", http.MethodPost, tc.path, tc.body)
			if rec.Code != tc.status || errorCode(t, rec) != tc.code {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if len(e.sup.started) != 0 || len(e.rows(t)) != 0 || len(e.aud.all()) != 0 || e.prov.list() != "" {
				t.Fatalf("jobs %+v, rows %+v, audit %+v, provisioner %s", e.sup.started, e.rows(t), e.aud.all(), e.prov.list())
			}
		})
	}
}

// Acceptance 4: a hash the catalog no longer has stores no row and
// records no consent.
func TestUpdateConsentCatalogDiffers(t *testing.T) {
	e := newUpdateEnv(t)
	body := strings.Replace(updateBody(`["permissions"]`), ManifestSHA256([]byte(updatedManifest)), testSHA, 1)
	rec := do(t, e.h, "admin", http.MethodPost, updatePath, body)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "catalog_differs" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if es := e.aud.all(); len(es) != 1 || es[0].Action != ActionUpdateRequested || es[0].Details["consent"] != "permissions" {
		t.Fatalf("audit %+v", es)
	}
	if len(e.sup.started) != 0 || len(e.rows(t)) != 0 {
		t.Fatalf("jobs %+v, rows %+v", e.sup.started, e.rows(t))
	}
}

// Acceptance 4: requested, consented, started, in this order; the row
// holds the checked manifest, and nothing is applied yet.
func TestUpdateConsentStarts(t *testing.T) {
	e := newUpdateEnv(t)
	rec := do(t, e.h, "admin", http.MethodPost, updatePath, updateBody(`["provides","permissions"]`))
	var res struct{ Job struct{ ID string } }
	if rec.Code != http.StatusAccepted || json.Unmarshal(rec.Body.Bytes(), &res) != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	sha := ManifestSHA256([]byte(updatedManifest))
	if got := e.sup.started; len(got) != 1 || !slices.Equal(got[0].Consent, []string{"provides", "permissions"}) || got[0].ManifestSHA256 != sha {
		t.Fatalf("jobs %+v", got)
	}
	admin := audit.Actor{Type: audit.ActorUser, ID: "a"}
	es := e.aud.all()
	var actions []string
	for _, en := range es {
		actions = append(actions, en.Action)
	}
	if !slices.Equal(actions, []string{ActionUpdateRequested, ActionUpdateConsented, ActionJobStarted}) {
		t.Fatalf("actions %q", actions)
	}
	if es[0].Details["consent"] != "permissions,provides" {
		t.Fatalf("requested %+v", es[0])
	}
	want := map[string]string{"via": ViaWeb, "version": "2026.11.0", "manifest_sha256": sha, "changes": "permissions,provides"}
	if es[1].Actor != admin || es[1].Target != (audit.Target{Type: "module", ID: "imkerei"}) || !maps.Equal(es[1].Details, want) {
		t.Fatalf("consented %+v", es[1])
	}
	rows := e.rows(t)
	if len(rows) != 1 {
		t.Fatalf("rows %+v", rows)
	}
	u := rows[0]
	if u.module != "imkerei" || u.version != "2026.11.0" || u.fromVersion != "2026.10.0" || u.sha != sha || string(u.manifest) != updatedManifest || u.changes != "permissions,provides" ||
		u.accountID != "a" || u.jobID != res.Job.ID || !u.createdAt.Equal(e.clock.now()) {
		t.Fatalf("row %+v", u)
	}
	if len(e.updates()) != 0 {
		t.Fatalf("applied before the update ran: %v", e.updates())
	}
	// An update without consent stores a row too, records no consent.
	e = newUpdateEnv(t)
	plain := strings.Replace(testManifest, `"version":"2026.10.0"`, `"version":"2026.11.0"`, 1)
	e.sup.manifests = map[string]string{"imkerei": plain}
	body := `{"version":"2026.11.0","manifest_sha256":"` + ManifestSHA256([]byte(plain)) + `","publisher":"vereinos"}`
	if rec := do(t, e.h, "admin", http.MethodPost, updatePath, body); rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rows := e.rows(t); len(rows) != 1 || rows[0].changes != "" || rows[0].version != "2026.11.0" {
		t.Fatalf("rows %+v", rows)
	}
	for _, en := range e.aud.all() {
		if en.Action == ActionUpdateConsented {
			t.Fatalf("consent recorded: %+v", en)
		}
	}
}

// Acceptance 4: without the consent entry, or when the supervisor refuses
// the job, nothing stays.
func TestUpdateConsentFails(t *testing.T) {
	e := newUpdateEnv(t)
	e.aud.err, e.aud.failAction = errors.New("disk full"), ActionUpdateConsented
	rec := do(t, e.h, "admin", http.MethodPost, updatePath, updateBody(`["permissions"]`))
	if rec.Code != http.StatusInternalServerError || len(e.sup.started) != 0 || len(e.rows(t)) != 0 {
		t.Fatalf("%d %s, jobs %+v, rows %+v", rec.Code, rec.Body, e.sup.started, e.rows(t))
	}

	e = newUpdateEnv(t)
	e.sup.startErr = ErrBusy
	rec = do(t, e.h, "admin", http.MethodPost, updatePath, updateBody(`["permissions"]`))
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "busy" || len(e.rows(t)) != 0 {
		t.Fatalf("%d %s, rows %+v", rec.Code, rec.Body, e.rows(t))
	}
}

// Acceptance 5: a succeeded update gives the module the manifest agreed
// to, once, as the account that asked; then the row is gone.
func TestSettleSucceeded(t *testing.T) {
	e := newUpdateEnv(t)
	id := e.start(t)
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if len(e.updates()) != 0 || len(e.rows(t)) != 1 {
		t.Fatalf("running job settled: %v %+v", e.updates(), e.rows(t))
	}
	e.sup.finish(id, JobSucceeded, "")
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if got := e.updates(); !slices.Equal(got, []string{"imkerei 2026.11.0"}) || len(e.rows(t)) != 0 {
		t.Fatalf("updates %v, rows %+v", got, e.rows(t))
	}
	m := e.prov.updated[0]
	if !slices.Equal(m.Permissions, []string{"core.members.read"}) || e.prov.byActors[0] != (audit.Actor{Type: audit.ActorUser, ID: "a"}) {
		t.Fatalf("manifest %+v by %+v", m, e.prov.byActors)
	}
}

// Acceptance 5: a failed update applies nothing and drops the row.
func TestSettleFailed(t *testing.T) {
	e := newUpdateEnv(t)
	id := e.start(t)
	e.sup.finish(id, JobFailed, "consent_required")
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if len(e.updates()) != 0 || len(e.rows(t)) != 0 {
		t.Fatalf("updates %v, rows %+v", e.updates(), e.rows(t))
	}
}

// Acceptance 5: when UpdateManifest fails, the row stays and the next
// settling applies it.
func TestSettleRetries(t *testing.T) {
	e := newUpdateEnv(t)
	id := e.start(t)
	e.sup.finish(id, JobSucceeded, "")
	e.prov.updateErr = errors.New("counter taken")
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if len(e.updates()) != 1 || len(e.rows(t)) != 1 {
		t.Fatalf("updates %v, rows %+v", e.updates(), e.rows(t))
	}
	e.prov.mu.Lock()
	e.prov.updateErr = nil
	e.prov.mu.Unlock()
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if len(e.updates()) != 2 || len(e.rows(t)) != 0 {
		t.Fatalf("updates %v, rows %+v", e.updates(), e.rows(t))
	}
}

// Acceptance 5: after a restart of the core (and the supervisor, which
// forgot the job) the settling at the start, or with GET jobs, applies
// the update once the module runs its version.
func TestSettleAfterRestart(t *testing.T) {
	for _, via := range []string{"start", "jobs"} {
		t.Run(via, func(t *testing.T) {
			e := newUpdateEnv(t)
			e.start(t)
			e.sup.mu.Lock()
			e.sup.jobs = nil
			e.sup.mu.Unlock()
			h := e.handler(t)
			settle := func() {
				if via == "start" {
					h.SettleUpdates(context.Background())
				} else {
					do(t, h, "admin", http.MethodGet, JobsPath, "")
				}
			}
			settle()
			if len(e.updates()) != 0 || len(e.rows(t)) != 1 {
				t.Fatalf("old version settled: %v %+v", e.updates(), e.rows(t))
			}
			// The new version runs, but its update is not finished.
			e.sup.mu.Lock()
			e.sup.mods = []Status{{ID: "imkerei", Version: "2026.11.0", State: StateRunning, Update: UpdateRunning}}
			e.sup.mu.Unlock()
			settle()
			if len(e.updates()) != 0 {
				t.Fatalf("unfinished update settled: %v", e.updates())
			}
			e.sup.mu.Lock()
			e.sup.mods[0].Update = ""
			e.sup.mu.Unlock()
			settle()
			if got := e.updates(); !slices.Equal(got, []string{"imkerei 2026.11.0"}) || len(e.rows(t)) != 0 {
				t.Fatalf("updates %v, rows %+v", got, e.rows(t))
			}
		})
	}
}

// Acceptance 5: a row older than 7 days goes without applying anything,
// even without a supervisor.
func TestSettleExpired(t *testing.T) {
	e := newUpdateEnv(t)
	e.start(t)
	e.clock.add(updateRetention)
	e.h.SettleUpdates(context.Background())
	if len(e.rows(t)) != 1 {
		t.Fatal("row gone after exactly 7 days")
	}
	e.clock.add(time.Second)
	h := newTestHandler(t, Options{Audit: e.aud, Store: e.st, Now: e.clock.now})
	h.SettleUpdates(context.Background())
	if len(e.updates()) != 0 || len(e.rows(t)) != 0 {
		t.Fatalf("updates %v, rows %+v", e.updates(), e.rows(t))
	}
}

// Acceptance 7: a second update while the first is not settled is busy;
// once it is, the next one starts.
func TestUpdateBusyWhilePending(t *testing.T) {
	e := newUpdateEnv(t)
	id := e.start(t)
	rec := do(t, e.h, "admin", http.MethodPost, updatePath, updateBody(`["permissions"]`))
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "busy" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rows := e.rows(t); len(e.sup.started) != 1 || len(rows) != 1 || rows[0].jobID != id {
		t.Fatalf("jobs %+v, rows %+v", e.sup.started, rows)
	}
	// The first one failed meanwhile: the request settles it and starts.
	e.sup.finish(id, JobFailed, "pull_failed")
	if second := e.start(t); second == id || len(e.sup.started) != 2 {
		t.Fatalf("jobs %+v", e.sup.started)
	}
	if rows := e.rows(t); len(rows) != 1 || rows[0].jobID == id || len(e.updates()) != 0 {
		t.Fatalf("rows %+v, updates %v", rows, e.updates())
	}
}

// An update to the version the module already runs is refused before
// anything is stored: the version it runs settles an unknown job, so an
// update must change it.
func TestUpdateSameVersion(t *testing.T) {
	e := newUpdateEnv(t)
	e.sup.mods[0].Version = "2026.11.0"
	rec := do(t, e.h, "admin", http.MethodPost, updatePath, updateBody(`["permissions"]`))
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "not_newer" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if len(e.sup.started) != 0 || len(e.rows(t)) != 0 {
		t.Fatalf("jobs %+v, rows %+v", e.sup.started, e.rows(t))
	}
	if es := e.aud.all(); len(es) != 1 || es[0].Action != ActionUpdateRequested {
		t.Fatalf("audit %+v", es)
	}
	// Nor for a module the supervisor does not list.
	e = newUpdateEnv(t)
	e.sup.mods = nil
	rec = do(t, e.h, "admin", http.MethodPost, updatePath, updateBody(`["permissions"]`))
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "not_installed" || len(e.sup.started) != 0 || len(e.rows(t)) != 0 {
		t.Fatalf("%d %s, jobs %+v, rows %+v", rec.Code, rec.Body, e.sup.started, e.rows(t))
	}
	// Without the list of modules nothing starts either.
	e = newUpdateEnv(t)
	e.sup.err = errors.New("socket gone")
	rec = do(t, e.h, "admin", http.MethodPost, updatePath, updateBody(`["permissions"]`))
	if rec.Code != http.StatusServiceUnavailable || len(e.sup.started) != 0 || len(e.rows(t)) != 0 {
		t.Fatalf("%d %s, jobs %+v, rows %+v", rec.Code, rec.Body, e.sup.started, e.rows(t))
	}
}

// A job the supervisor no longer knows counts as succeeded only if the
// module runs the version of the row and ran another before: a failed
// update, rolled back or never begun, applies nothing.
func TestSettleUnknownJob(t *testing.T) {
	sha := ManifestSHA256([]byte(updatedManifest))
	for _, tc := range []struct {
		name, from, running, job string
		applied                  bool
	}{
		{"updated", "2026.10.0", "2026.11.0", strings.Repeat("0f", 16), true},
		{"updated, job ID never stored", "2026.10.0", "2026.11.0", "", true},
		{"failed and rolled back", "2026.10.0", "2026.10.0", strings.Repeat("0f", 16), false},
		{"failed, job ID never stored", "2026.10.0", "2026.10.0", "", false},
		{"same version before", "2026.11.0", "2026.11.0", strings.Repeat("0f", 16), false},
		{"no version before", "", "2026.11.0", strings.Repeat("0f", 16), false},
		{"no version before, job ID never stored", "", "2026.11.0", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newUpdateEnv(t)
			e.sup.mods[0].Version = tc.running
			u := pendingUpdate{module: "imkerei", version: "2026.11.0", fromVersion: tc.from, sha: sha, manifest: []byte(updatedManifest),
				changes: "permissions", accountID: "a", jobID: tc.job, createdAt: e.clock.now()}
			if err := e.h.insertUpdate(context.Background(), u); err != nil {
				t.Fatal(err)
			}
			e.h.SettleUpdates(context.Background())
			do(t, e.h, "admin", http.MethodGet, JobsPath, "")
			if applied := len(e.updates()) == 1; applied != tc.applied || (len(e.rows(t)) == 0) != applied {
				t.Fatalf("updates %v, rows %+v", e.updates(), e.rows(t))
			}
		})
	}
}

// A failed job the supervisor still knows applies nothing, even when the
// module runs the version of the row.
func TestSettleFailedSameVersion(t *testing.T) {
	e := newUpdateEnv(t)
	id := e.start(t)
	e.sup.finish(id, JobFailed, "start_timeout")
	e.sup.mods[0].Version = "2026.11.0"
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if len(e.updates()) != 0 || len(e.rows(t)) != 0 {
		t.Fatalf("updates %v, rows %+v", e.updates(), e.rows(t))
	}
}

// Removing or installing the module drops a row still waiting: the
// manifest agreed to back then must not overwrite the one of the module
// installed now.
func TestInstallRemoveDropUpdate(t *testing.T) {
	for _, tc := range []struct{ action, body string }{
		{"remove", `{"purge":false}`},
		{"install", installBody},
	} {
		t.Run(tc.action, func(t *testing.T) {
			e := newUpdateEnv(t)
			e.start(t)
			e.sup.manifests = map[string]string{"imkerei": testManifest}
			rec := do(t, e.h, "admin", http.MethodPost, Prefix+"/imkerei/"+tc.action, tc.body)
			if rec.Code != http.StatusAccepted || len(e.rows(t)) != 0 {
				t.Fatalf("%d %s, rows %+v", rec.Code, rec.Body, e.rows(t))
			}
			// A job the supervisor refuses leaves the row alone.
			e = newUpdateEnv(t)
			e.start(t)
			e.sup.manifests = map[string]string{"imkerei": testManifest}
			e.sup.startErr = ErrBusy
			if rec := do(t, e.h, "admin", http.MethodPost, Prefix+"/imkerei/"+tc.action, tc.body); rec.Code != http.StatusConflict || len(e.rows(t)) != 1 {
				t.Fatalf("%d %s, rows %+v", rec.Code, rec.Body, e.rows(t))
			}
		})
	}
}

// An UpdateManifest that keeps failing is logged as an error once per
// row, not with every poll of the jobs.
func TestSettleLogsFailureOnce(t *testing.T) {
	e := newUpdateEnv(t)
	logger, logs := newLogger()
	e.h.log = logger
	id := e.start(t)
	e.sup.finish(id, JobSucceeded, "")
	e.prov.updateErr = errors.New("counter taken")
	for range 3 {
		do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	}
	const msg = "taking over the manifest of an updated module failed"
	if n := strings.Count(logs.String(), msg); n != 1 || !strings.Contains(logs.String(), "level=ERROR") {
		t.Fatalf("logged %d times:\n%s", n, logs)
	}
	if len(e.updates()) != 3 || len(e.rows(t)) != 1 {
		t.Fatalf("updates %v, rows %+v", e.updates(), e.rows(t))
	}
	// Once the row is gone, a new update that fails is logged again.
	e.prov.mu.Lock()
	e.prov.updateErr = nil
	e.prov.mu.Unlock()
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	e.sup.mods[0].Version = "2026.10.0"
	id = e.start(t)
	e.sup.finish(id, JobSucceeded, "")
	e.prov.mu.Lock()
	e.prov.updateErr = errors.New("counter taken")
	e.prov.mu.Unlock()
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if n := strings.Count(logs.String(), msg); n != 2 {
		t.Fatalf("logged %d times:\n%s", n, logs)
	}
}
