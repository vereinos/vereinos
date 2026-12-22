package modules

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/capability"
	"vereinos.org/vereinos/core/internal/manifest"
)

const foreignDigest = "sha256:9999999999999999999999999999999999999999999999999999999999999999"

// newOriginEnv returns an updateEnv whose installed imkerei asks for offline and
// wasm; reloads counts how often the ingress was built again.
func newOriginEnv(t *testing.T, installed Status) (*updateEnv, *int) {
	t.Helper()
	stored, err := manifest.Parse([]byte(capManifest("2026.10.0", "offline", "wasm")))
	if err != nil {
		t.Fatal(err)
	}
	e, reloads := newUpdateEnv(t), new(int)
	installed.ID, installed.Version, installed.State = "imkerei", "2026.10.0", StateRunning
	e.sup.mods = []Status{installed}
	e.h = newTestHandler(t, Options{Supervisor: e.sup, Provisioner: e.prov, Audit: e.aud, Store: e.st, Now: e.clock.now, Published: publishedDigests(t),
		Reload:            func(context.Context) { *reloads++ },
		InstalledManifest: func(context.Context, string) (*manifest.Manifest, error) { return stored, nil },
		Registered: func(context.Context) ([]Registered, error) {
			return []Registered{{ID: "imkerei", Manifest: stored}}, nil
		}})
	return e, reloads
}

func (e *updateEnv) addGrantFor(t *testing.T, c, publisher, source, origin string) {
	t.Helper()
	e.addGrant(t, c, publisher, source)
	if _, err := e.st.DB().Exec(`UPDATE module_capability_grants SET origin = ? WHERE capability = ?`, origin, c); err != nil {
		t.Fatal(err)
	}
}

// What was allowed for a module of the project catalog goes once the
// supervisor says the module no longer comes from there, also what the
// takeover allowed; nothing goes without a clear answer, and a consent
// given with the warning stays.
func TestReconcileOrigins(t *testing.T) {
	for _, tc := range []struct {
		name          string
		source        string
		grant, stored string
		err           error
		absent        bool
		revoked       bool
	}{
		{name: "consent, by hand", source: capability.SourceConsent, grant: ShownProject, stored: OriginManual, revoked: true},
		{name: "consent, not checked", source: capability.SourceConsent, grant: ShownProject, stored: OriginUnverified, revoked: true},
		{name: "consent, catalog", source: capability.SourceConsent, grant: ShownProject, stored: OriginCatalog},
		{name: "consent, stored none", source: capability.SourceConsent, grant: ShownProject},
		{name: "takeover, by hand", source: capability.SourceGrandfathered, grant: ShownProject, stored: OriginManual, revoked: true},
		{name: "takeover, not checked", source: capability.SourceGrandfathered, grant: ShownProject, stored: OriginUnverified, revoked: true},
		{name: "takeover, catalog", source: capability.SourceGrandfathered, grant: ShownProject, stored: OriginCatalog},
		{name: "takeover, stored none", source: capability.SourceGrandfathered, grant: ShownProject},
		{name: "allowed by hand", source: capability.SourceConsent, grant: ShownManual, stored: OriginManual},
		{name: "allowed as unknown, now by hand", source: capability.SourceConsent, grant: ShownUnknown, stored: OriginManual},
		{name: "supervisor does not answer", source: capability.SourceConsent, grant: ShownProject, stored: OriginManual, err: ErrUnreachable},
		{name: "not listed", source: capability.SourceConsent, grant: ShownProject, absent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, reloads := newOriginEnv(t, Status{Publisher: "vereinos", Origin: tc.stored, Digest: foreignDigest})
			e.addGrantFor(t, "offline", "vereinos", tc.source, tc.grant)
			e.sup.err = tc.err
			if tc.absent {
				e.sup.mods = nil
			}
			for range 2 { // the second time there is nothing left to do
				e.h.ReconcileOrigins(context.Background())
			}
			entries := e.capEntries(capability.ActionRevoked)
			if !tc.revoked {
				if len(e.capRows(t)) != 1 || len(entries) != 0 || *reloads != 0 {
					t.Fatalf("rows %+v, entries %+v, %d reloads", e.capRows(t), entries, *reloads)
				}
				return
			}
			if len(e.capRows(t)) != 0 || *reloads != 1 || len(entries) != 1 {
				t.Fatalf("rows %+v, entries %+v, %d reloads", e.capRows(t), entries, *reloads)
			}
			if en := entries[0]; en.Actor != (audit.Actor{Type: audit.ActorSystem, ID: "modules"}) ||
				!maps.Equal(en.Details, map[string]string{"capability": "offline", "publisher": "vereinos", "reason": capability.ReasonOriginChanged}) {
				t.Fatalf("entry %+v", en)
			}
			checkCapabilityEntries(t, e.aud.all())
		})
	}
}

// While nothing was allowed for a module of the project catalog, the
// supervisor is not asked.
func TestReconcileOriginsAsksOnlyWhenNeeded(t *testing.T) {
	e, _ := newOriginEnv(t, Status{Publisher: "acme", Origin: OriginManual})
	e.addGrantFor(t, "offline", "acme", capability.SourceConsent, ShownPublisher)
	e.sup.calls = 0
	e.h.ReconcileOrigins(context.Background())
	if e.sup.calls != 0 {
		t.Fatalf("%d calls", e.sup.calls)
	}
	newTestHandler(t, Options{}).ReconcileOrigins(context.Background()) // without a supervisor
}

// The consent of an install from the catalog over a module installed by
// hand waits for its job: until then the supervisor reports the old one.
func TestReconcileOriginsWaitsForInstall(t *testing.T) {
	e, _ := newOriginEnv(t, Status{Publisher: "vereinos", Origin: OriginManual})
	raw := capManifest("2026.10.0", "offline", "wasm")
	e.sup.manifests = map[string]string{"imkerei": raw}
	if rec := do(t, e.h, "admin", http.MethodPost, Prefix+"/imkerei/install", bindBody("2026.10.0", raw, `,"capability_consent":["offline"]`)); rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	job := e.sup.jobs[0].ID
	e.h.ReconcileOrigins(context.Background())
	e.sup.jobsErr = ErrUnreachable
	e.h.ReconcileOrigins(context.Background())
	e.sup.jobsErr = nil
	if g := e.capRows(t)["offline"]; g.Origin != ShownProject || g.JobID != job {
		t.Fatalf("grant while the job runs %+v", g)
	}
	// It succeeded without a check of the image (serve --no-pull).
	e.sup.mods[0].Origin = OriginUnverified
	e.sup.finish(job, JobSucceeded, "")
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if en := e.capEntries(capability.ActionRevoked); len(e.capRows(t)) != 0 || len(en) != 1 || en[0].Details["reason"] != capability.ReasonOriginChanged {
		t.Fatalf("rows %+v, revoked %+v", e.capRows(t), en)
	}
}

// Opening the modules page takes back at once what no longer fits and
// says why; a module of the four then names its origin although the
// takeover had it.
func TestListReconcilesOrigins(t *testing.T) {
	legacy, err := manifest.Parse([]byte(testManifest))
	if err != nil {
		t.Fatal(err)
	}
	e, _ := newOriginEnv(t, Status{Publisher: "vereinos", Origin: OriginManual, Digest: foreignDigest})
	e.h.opts.Registered = func(context.Context) ([]Registered, error) {
		return []Registered{{ID: "imkerei", Manifest: legacy}}, nil
	}
	if _, err := e.st.DB().Exec(`INSERT INTO capability_grandfathering (id, first_seen_at, grace_until, core_version, done_at, modules)
		VALUES (1, '2026-01-10T08:00:00Z', '2026-01-11T08:00:00Z', 'test', '2026-01-10T08:30:00Z', '["imkerei"]')`); err != nil {
		t.Fatal(err)
	}
	e.addGrant(t, "offline", "vereinos", capability.SourceGrandfathered)
	rec := do(t, e.h, "admin", http.MethodGet, Prefix, "")
	var out struct {
		Modules []struct {
			Origin       string
			OfflineHint  string `json:"offline_hint"`
			Capabilities struct{ Granted, Effective []string }
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Modules) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if m := out.Modules[0]; m.Origin != ShownManual || m.OfflineHint != "not_from_catalog" || len(m.Capabilities.Granted)+len(m.Capabilities.Effective) != 0 {
		t.Fatalf("module %+v", m)
	}
}

// Switched off by the administration before the module was replaced by
// hand: the page does not name the origin as the reason.
func TestHintNotAfterSwitchedOff(t *testing.T) {
	legacy, err := manifest.Parse([]byte(testManifest))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, hint string
		reasons    []string // "capability reason", oldest first
	}{
		{"never allowed", "not_from_catalog", nil},
		{"switched off", "", []string{"offline switched_off"}},
		{"switched off, then another capability went", "", []string{"offline switched_off", "wasm origin_changed"}},
		{"another capability switched off", "not_from_catalog", []string{"wasm switched_off"}},
		{"allowed again, then replaced by hand", "not_from_catalog", []string{"offline switched_off", "offline origin_changed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := newOriginEnv(t, Status{Publisher: "vereinos", Origin: OriginManual, Digest: foreignDigest})
			e.h.opts.Registered = func(context.Context) ([]Registered, error) {
				return []Registered{{ID: "imkerei", Manifest: legacy}}, nil
			}
			if _, err := e.st.DB().Exec(`INSERT INTO capability_grandfathering (id, first_seen_at, grace_until, core_version, done_at, modules)
				VALUES (1, '2026-01-10T08:00:00Z', '2026-01-11T08:00:00Z', 'test', '2026-01-10T08:30:00Z', '["imkerei"]')`); err != nil {
				t.Fatal(err)
			}
			for _, r := range tc.reasons {
				c, reason, _ := strings.Cut(r, " ")
				if _, err := e.aud.Append(context.Background(), audit.Entry{Action: capability.ActionRevoked, Target: jobTarget("imkerei", false),
					Details: map[string]string{"capability": c, "reason": reason}}); err != nil {
					t.Fatal(err)
				}
			}
			rec := do(t, e.h, "admin", http.MethodGet, Prefix, "")
			var out struct {
				Modules []struct {
					OfflineHint string `json:"offline_hint"`
				}
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Modules) != 1 || out.Modules[0].OfflineHint != tc.hint {
				t.Fatalf("%d %s, want hint %q", rec.Code, rec.Body, tc.hint)
			}
		})
	}
}

// While a slow supervisor is asked, nothing else waits, and what was
// allowed meanwhile stays: the answer may be older.
func TestReconcileOriginsSlowKeepsNewGrant(t *testing.T) {
	e, _ := newOriginEnv(t, Status{Publisher: "vereinos", Origin: OriginManual})
	e.addGrantFor(t, "offline", "vereinos", capability.SourceConsent, ShownProject)
	e.addGrantFor(t, "wasm", "vereinos", capability.SourceConsent, ShownProject)
	e.sup.whileSlow = func() {
		if !e.h.updates.TryLock() {
			t.Error("installs and consents wait for the supervisor")
			return
		}
		e.h.updates.Unlock()
		if _, err := e.st.DB().Exec(`UPDATE module_capability_grants SET granted_at = '2027-05-01T08:00:00Z' WHERE capability = 'offline'`); err != nil {
			t.Error(err)
		}
	}
	e.h.ReconcileOriginsSlow(context.Background())
	if rows := e.capRows(t); len(rows) != 1 || rows["offline"].Origin != ShownProject {
		t.Fatalf("rows %+v", rows)
	}
}

// The module view stores the origin the person saw, only if it is the one
// that follows from the answer of the supervisor.
func TestSetCapabilityOrigin(t *testing.T) {
	const published = "sha256:6a02e6330dec197f4feedffcf0cc4956fdf111fa7a573693dcc3ebcf2d0bf83c"
	for _, tc := range []struct {
		name  string
		s     Status
		shown string
	}{
		{"catalog", Status{Publisher: "vereinos", Origin: OriginCatalog}, ShownProject},
		{"by hand", Status{Publisher: "vereinos", Origin: OriginManual}, ShownManual},
		{"not checked", Status{Publisher: "vereinos", Origin: OriginUnverified, Digest: published}, ShownUnknown},
		{"stored none", Status{Publisher: "vereinos"}, ShownUnknown},
		{"stored none, published", Status{Publisher: "vereinos", Digest: published}, ShownProject},
		{"another publisher", Status{Publisher: "acme", Origin: OriginCatalog}, ShownPublisher},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := newOriginEnv(t, tc.s)
			for _, origin := range []string{ShownProject, ShownPublisher, ShownManual, ShownUnknown} {
				if origin == tc.shown {
					continue
				}
				rec := do(t, e.h, "admin", http.MethodPut, Prefix+"/imkerei/capabilities/offline", `{"publisher":"`+tc.s.Publisher+`","origin":"`+origin+`"}`)
				if rec.Code != http.StatusConflict || errorCode(t, rec) != "origin_differs" || len(e.capRows(t)) != 0 {
					t.Fatalf("%s: %d %s", origin, rec.Code, rec.Body)
				}
			}
			rec := do(t, e.h, "admin", http.MethodPut, Prefix+"/imkerei/capabilities/offline", `{"publisher":"`+tc.s.Publisher+`","origin":"`+tc.shown+`"}`)
			if g := e.capRows(t)["offline"]; rec.Code != http.StatusNoContent || g.Origin != tc.shown {
				t.Fatalf("%d %s, grant %+v", rec.Code, rec.Body, g)
			}
			e.h.ReconcileOrigins(context.Background())
			if len(e.capRows(t)) != 1 {
				t.Fatal("taken back at once")
			}
		})
	}
}

// A consent given with the warning replaces the one of the calm dialog,
// never the other way round: the module may go back to the version by hand.
func TestStoreGrantOrigin(t *testing.T) {
	e, _ := newOriginEnv(t, Status{Publisher: "vereinos"})
	by := audit.Actor{Type: audit.ActorUser, ID: "a"}
	for _, tc := range []struct {
		origin, want string
		entries      int
	}{{ShownProject, ShownProject, 1}, {ShownManual, ShownManual, 2}, {ShownProject, ShownManual, 2}} {
		if err := e.h.storeCapabilityGrant(context.Background(), by, "imkerei", "offline", "vereinos", tc.origin, "", capability.ViaModuleView); err != nil {
			t.Fatal(err)
		}
		if g, n := e.capRows(t)["offline"], len(e.capEntries(capability.ActionGranted)); g.Origin != tc.want || n != tc.entries {
			t.Fatalf("after %s: %+v, %d entries", tc.origin, g, n)
		}
	}
}

// An outage of the supervisor is one line in the log, not one a minute.
func TestReconcileOriginsLogsOutageOnce(t *testing.T) {
	e, _ := newOriginEnv(t, Status{Publisher: "vereinos", Origin: OriginCatalog})
	logger, logs := newLogger()
	e.h.log = logger
	e.addGrant(t, "offline", "vereinos", capability.SourceConsent)
	e.sup.err = errors.New("down")
	e.h.ReconcileOrigins(context.Background())
	if len(logs.String()) == 0 {
		t.Fatal("not logged")
	}
	first := len(logs.String())
	e.h.ReconcileOrigins(context.Background())
	if len(logs.String()) != first {
		t.Fatalf("logged again: %s", logs.String())
	}
	e.sup.err = nil
	e.h.ReconcileOrigins(context.Background())
	e.sup.err = errors.New("down")
	e.h.ReconcileOrigins(context.Background())
	if len(logs.String()) == first {
		t.Fatal("the next outage is not logged")
	}
}
