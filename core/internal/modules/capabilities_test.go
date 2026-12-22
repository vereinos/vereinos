package modules

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/capability"
	"vereinos.org/vereinos/core/internal/manifest"
)

// capManifest is imkerei in version with contract 2 and caps.
func capManifest(version string, caps ...string) string {
	list, _ := json.Marshal(caps)
	return strings.Replace(strings.Replace(testManifest, `"version":"2026.10.0"`, `"version":"`+version+`"`, 1),
		`{"id"`, `{"contract":2,"capabilities":`+string(list)+`,"id"`, 1)
}

// capRows returns the grants of imkerei: capability → publisher/job.
func (e *updateEnv) capRows(t *testing.T) map[string]capability.Grant {
	t.Helper()
	g, err := capability.Grants(context.Background(), e.st.DB())
	if err != nil {
		t.Fatal(err)
	}
	return g["imkerei"]
}

func (e *updateEnv) capEntries(action string) []audit.Entry {
	var out []audit.Entry
	for _, a := range e.aud.all() {
		if a.Action == action {
			out = append(out, a)
		}
	}
	return out
}

func (e *updateEnv) addGrant(t *testing.T, c, publisher, source string) {
	t.Helper()
	by := any("earlier")
	if source == capability.SourceGrandfathered {
		by = nil
	}
	if _, err := e.st.DB().Exec(`INSERT INTO module_capability_grants (module_id, capability, publisher, source, origin, granted_at, granted_by)
		VALUES ('imkerei', ?, ?, ?, ?, '2026-11-01T08:00:00Z', ?)`, c, publisher, source, catalogOrigin(publisher), by); err != nil {
		t.Fatal(err)
	}
}

// Detail keys of the audit entries of capabilities, closed (criterion 5):
// module (target), capability, publisher, and nothing with names or contents.
var capabilityDetailKeys = map[string][]string{
	capability.ActionGranted:       {"capability", "job", "publisher", "via"},
	capability.ActionRevoked:       {"capability", "publisher", "reason"},
	capability.ActionGrandfathered: {"capability", "core_version", "publisher"},
}

func checkCapabilityEntries(t *testing.T, entries []audit.Entry) {
	t.Helper()
	for _, en := range entries {
		allowed, ok := capabilityDetailKeys[en.Action]
		if !ok {
			continue
		}
		if en.Target.Type != "module" || !manifest.ValidID(en.Target.ID) {
			t.Errorf("%s: target %+v", en.Action, en.Target)
		}
		for k := range en.Details {
			if !slices.Contains(allowed, k) {
				t.Errorf("%s: detail %q not in %v", en.Action, k, allowed)
			}
		}
		for _, k := range []string{"capability", "publisher"} {
			if en.Details[k] == "" {
				t.Errorf("%s: no %s: %+v", en.Action, k, en.Details)
			}
		}
	}
}

// Install allows what the person ticked, tied to the job, and a failed
// install takes it back; an update grants it only once it succeeded, a
// failed one grants nothing; consent to something the manifest does not
// ask for is refused.
func TestCapabilityConsentOnJobs(t *testing.T) {
	install := capManifest("2026.10.0", "offline", "wasm")
	update := capManifest("2026.11.0", "offline", "wasm")
	for _, tc := range []struct {
		name, action, raw, version, extra string
		state                             string
		status                            int
		want                              []string // capabilities with a row afterwards
		job                               bool     // rows still tied to the job
	}{
		{"install without consent", "install", install, "2026.10.0", "", "", http.StatusAccepted, nil, false},
		{"install allows offline", "install", install, "2026.10.0", `,"capability_consent":["offline"]`, "", http.StatusAccepted, []string{"offline"}, true},
		{"install succeeds", "install", install, "2026.10.0", `,"capability_consent":["offline","wasm"]`, JobSucceeded, http.StatusAccepted, []string{"offline", "wasm"}, false},
		{"install fails", "install", install, "2026.10.0", `,"capability_consent":["offline"]`, JobFailed, http.StatusAccepted, nil, false},
		{"update allows wasm", "update", update, "2026.11.0", `,"consent":["permissions"],"capability_consent":["wasm"]`, JobSucceeded, http.StatusAccepted, []string{"wasm"}, false},
		{"update waits", "update", update, "2026.11.0", `,"consent":["permissions"],"capability_consent":["wasm"]`, "", http.StatusAccepted, nil, false},
		{"update fails", "update", update, "2026.11.0", `,"consent":["permissions"],"capability_consent":["wasm"]`, JobFailed, http.StatusAccepted, nil, false},
		{"not asked for", "install", testManifest, "2026.10.0", `,"capability_consent":["wasm"]`, "", http.StatusBadRequest, nil, false},
		{"unknown", "install", install, "2026.10.0", `,"capability_consent":["camera"]`, "", http.StatusBadRequest, nil, false},
		{"twice", "install", install, "2026.10.0", `,"capability_consent":["wasm","wasm"]`, "", http.StatusBadRequest, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newUpdateEnv(t)
			e.sup.manifests = map[string]string{"imkerei": tc.raw}
			if tc.action == "install" {
				e.sup.mods = nil
			}
			rec := do(t, e.h, "admin", http.MethodPost, Prefix+"/imkerei/"+tc.action, bindBody(tc.version, tc.raw, tc.extra))
			if rec.Code != tc.status {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if tc.state != "" {
				e.sup.finish(e.sup.jobs[0].ID, tc.state, "")
				do(t, e.h, "admin", http.MethodGet, JobsPath, "")
				if tc.action == "update" {
					e.sup.mods = []Status{{ID: "imkerei", Version: tc.version, State: StateRunning}}
					do(t, e.h, "admin", http.MethodGet, JobsPath, "")
				}
			}
			rows := e.capRows(t)
			got := slices.Sorted(maps.Keys(rows))
			if !slices.Equal(got, tc.want) {
				t.Fatalf("rows %v, want %v", got, tc.want)
			}
			for _, g := range rows {
				if (g.JobID != "") != tc.job || g.Publisher != "vereinos" || g.GrantedBy != "a" || g.Source != capability.SourceConsent {
					t.Fatalf("row %+v", g)
				}
			}
			granted := e.capEntries(capability.ActionGranted)
			if (len(granted) != 0) != (tc.status == http.StatusAccepted && strings.Contains(tc.extra, "capability_consent") && (tc.action == "install" || tc.state == JobSucceeded)) {
				t.Fatalf("granted %+v", granted)
			}
			for _, en := range granted {
				if en.Actor != (audit.Actor{Type: audit.ActorUser, ID: "a"}) || en.Details["via"] != tc.action || en.Details["job"] == "" {
					t.Fatalf("granted %+v", en)
				}
			}
			revoked := e.capEntries(capability.ActionRevoked)
			if tc.state == JobFailed && tc.action == "install" && (len(revoked) == 0 || revoked[0].Details["reason"] != capability.ReasonJobFailed) {
				t.Fatalf("revoked %+v", revoked)
			}
			if tc.action == "update" && len(revoked) != 0 {
				t.Fatalf("revoked on update %+v", revoked)
			}
			checkCapabilityEntries(t, e.aud.all())
		})
	}
}

// Criterion 9: the update of one of the four to a version with contract
// 2 asks nothing, the takeover's grant counts for the same publisher; an
// update from another publisher asks again and drops the old grant only
// once it succeeded: while it runs or after it failed, the module
// installed before keeps it.
func TestCapabilityUpdatePublisher(t *testing.T) {
	update := capManifest("2026.12.1", "offline")
	for _, tc := range []struct {
		name, publisher, state string
		consent                bool
		keep                   bool   // the grant of vereinos stays
		want                   string // publisher of the offline grant at the end, "" for none
	}{
		{"same publisher", "vereinos", JobSucceeded, false, true, "vereinos"},
		{"other publisher fails", "acme", JobFailed, true, true, "vereinos"},
		{"other publisher succeeds", "acme", JobSucceeded, false, false, ""},
		{"other publisher succeeds with consent", "acme", JobSucceeded, true, false, "acme"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newUpdateEnv(t)
			e.sup.manifests = map[string]string{"imkerei": update}
			e.addGrant(t, "offline", "vereinos", capability.SourceGrandfathered)
			e.sup.catalog = []CatalogModule{{ID: "imkerei", Name: map[string]string{"en": "Beekeeping"}, Version: "2026.12.1", Installed: true,
				Publisher: tc.publisher, ManifestSHA256: ManifestSHA256([]byte(update)), InstalledVersion: "2026.10.0", UpdateAvailable: true,
				Image: "ghcr.io/vereinos/vereinos-imkerei", Contract: 2, Capabilities: []string{"offline"}, Previous: &CatalogPrevious{Version: "2026.10.0", Contract: 1}}}
			rec := do(t, e.h, "admin", http.MethodGet, CatalogPath, "")
			var cat struct {
				Modules []struct {
					Capabilities        []string `json:"capabilities"`
					CapabilitiesGranted []string `json:"capabilities_granted"`
				}
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &cat); err != nil || len(cat.Modules) != 1 {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if asks := !slices.Contains(cat.Modules[0].CapabilitiesGranted, "offline"); asks == (tc.publisher == "vereinos") {
				t.Fatalf("catalog %+v", cat.Modules[0])
			}
			extra := `,"consent":["permissions"]`
			if tc.consent {
				extra += `,"capability_consent":["offline"]`
			}
			body := strings.Replace(bindBody("2026.12.1", update, extra), `"publisher":"vereinos"`, `"publisher":"`+tc.publisher+`"`, 1)
			if rec := do(t, e.h, "admin", http.MethodPost, Prefix+"/imkerei/update", body); rec.Code != http.StatusAccepted {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			// While the job runs nothing changes.
			if g, ok := e.capRows(t)["offline"]; !ok || g.Publisher != "vereinos" {
				t.Fatalf("grant while the job runs %+v %v", g, ok)
			}
			e.sup.finish(e.sup.jobs[0].ID, tc.state, "")
			do(t, e.h, "admin", http.MethodGet, JobsPath, "")
			g, ok := e.capRows(t)["offline"]
			if got := map[bool]string{true: g.Publisher}[ok]; got != tc.want {
				t.Fatalf("grant at the end %+v %v, want %q", g, ok, tc.want)
			}
			revoked := e.capEntries(capability.ActionRevoked)
			if tc.keep && len(revoked) != 0 {
				t.Fatalf("revoked %+v", revoked)
			}
			if !tc.keep && (len(revoked) != 1 || revoked[0].Details["reason"] != capability.ReasonPublisherChanged || revoked[0].Details["publisher"] != "vereinos") {
				t.Fatalf("revoked %+v", revoked)
			}
			granted := e.capEntries(capability.ActionGranted)
			if (len(granted) == 1) != (tc.want == "acme") || (len(granted) == 1 && (granted[0].Details["publisher"] != "acme" || granted[0].Details["via"] != "update")) {
				t.Fatalf("granted %+v", granted)
			}
			checkCapabilityEntries(t, e.aud.all())
		})
	}
}

// A capability switched off in the module view while an update that
// allows it runs stays off once the update succeeded; what else the
// update allows is granted.
func TestCapabilityRevokedDuringUpdate(t *testing.T) {
	update := capManifest("2026.11.0", "offline", "wasm")
	stored, err := manifest.Parse([]byte(capManifest("2026.10.0", "offline", "wasm")))
	if err != nil {
		t.Fatal(err)
	}
	e := newUpdateEnv(t)
	e.sup.manifests = map[string]string{"imkerei": update}
	e.h = newTestHandler(t, Options{Supervisor: e.sup, Provisioner: e.prov, Audit: e.aud, Store: e.st, Now: e.clock.now,
		InstalledManifest: func(context.Context, string) (*manifest.Manifest, error) { return stored, nil }})
	e.addGrant(t, "offline", "vereinos", capability.SourceConsent)
	body := bindBody("2026.11.0", update, `,"consent":["permissions"],"capability_consent":["offline","wasm"]`)
	if rec := do(t, e.h, "admin", http.MethodPost, Prefix+"/imkerei/update", body); rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(t, e.h, "admin", http.MethodDelete, Prefix+"/imkerei/capabilities/offline", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("switch off %d %s", rec.Code, rec.Body)
	}
	if rows := e.rows(t); len(rows) != 1 || !slices.Equal(rows[0].capabilities, []string{"wasm"}) {
		t.Fatalf("pending update %+v", rows)
	}
	e.sup.finish(e.sup.jobs[0].ID, JobSucceeded, "")
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	e.sup.mods = []Status{{ID: "imkerei", Version: "2026.11.0", State: StateRunning}}
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if len(e.rows(t)) != 0 {
		t.Fatal("update still pending")
	}
	if got := slices.Sorted(maps.Keys(e.capRows(t))); !slices.Equal(got, []string{"wasm"}) {
		t.Fatalf("grants %v, want [wasm]", got)
	}
	for _, en := range e.capEntries(capability.ActionGranted) {
		if en.Details["capability"] == "offline" {
			t.Fatalf("offline granted again %+v", en)
		}
	}
	checkCapabilityEntries(t, e.aud.all())
}

// The module view allows and switches off; only with
// core.modules.manage and a fresh confirmation, only what the stored
// manifest asks for, only for the publisher the supervisor names.
func TestCapabilityEndpoints(t *testing.T) {
	e := newUpdateEnv(t)
	stored, err := manifest.Parse([]byte(capManifest("2026.10.0", "offline")))
	if err != nil {
		t.Fatal(err)
	}
	reloads := 0
	e.sup.mods = []Status{{ID: "imkerei", Version: "2026.10.0", State: StateRunning, Publisher: "acme"}}
	e.h = newTestHandler(t, Options{Supervisor: e.sup, Audit: e.aud, Store: e.st, Now: e.clock.now,
		Reload: func(context.Context) { reloads++ },
		InstalledManifest: func(_ context.Context, id string) (*manifest.Manifest, error) {
			if id != "imkerei" {
				return nil, ErrNotInstalled
			}
			return stored, nil
		}})
	path := Prefix + "/imkerei/capabilities/"
	for _, tc := range []struct {
		name, who, method, path, body string
		status                        int
		code                          string
	}{
		{"viewer", "viewer", http.MethodPut, path + "offline", `{"publisher":"acme","origin":"publisher"}`, http.StatusForbidden, "forbidden"},
		{"stale", "stale", http.MethodPut, path + "offline", `{"publisher":"acme","origin":"publisher"}`, http.StatusForbidden, "reauth_required"},
		{"stale switch off", "stale", http.MethodDelete, path + "offline", "", http.StatusForbidden, "reauth_required"},
		{"unknown capability", "admin", http.MethodPut, path + "camera", `{"publisher":"acme","origin":"publisher"}`, http.StatusBadRequest, "invalid_request"},
		{"not asked for", "admin", http.MethodPut, path + "wasm", `{"publisher":"acme","origin":"publisher"}`, http.StatusConflict, "not_requested"},
		{"other publisher", "admin", http.MethodPut, path + "offline", `{"publisher":"vereinos","origin":"project"}`, http.StatusConflict, "publisher_differs"},
		{"other origin", "admin", http.MethodPut, path + "offline", `{"publisher":"acme","origin":"project"}`, http.StatusConflict, "origin_differs"},
		{"no origin", "admin", http.MethodPut, path + "offline", `{"publisher":"acme"}`, http.StatusBadRequest, "invalid_request"},
		{"unknown origin", "admin", http.MethodPut, path + "offline", `{"publisher":"acme","origin":"catalog"}`, http.StatusBadRequest, "invalid_request"},
		{"no publisher", "admin", http.MethodPut, path + "offline", `{}`, http.StatusBadRequest, "invalid_request"},
		{"not installed", "admin", http.MethodPut, Prefix + "/chat/capabilities/offline", `{"publisher":"acme","origin":"publisher"}`, http.StatusNotFound, "not_installed"},
	} {
		rec := do(t, e.h, tc.who, tc.method, tc.path, tc.body)
		if rec.Code != tc.status || errorCode(t, rec) != tc.code {
			t.Errorf("%s: %d %s", tc.name, rec.Code, rec.Body)
		}
	}
	if len(e.capRows(t)) != 0 || reloads != 0 {
		t.Fatalf("refused calls changed something: %+v, %d reloads", e.capRows(t), reloads)
	}
	if rec := do(t, e.h, "manager", http.MethodPut, path+"offline", `{"publisher":"acme","origin":"publisher"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("allow: %d %s", rec.Code, rec.Body)
	}
	if g := e.capRows(t)["offline"]; g.Publisher != "acme" || g.GrantedBy != "m" || g.JobID != "" || reloads != 1 {
		t.Fatalf("grant %+v, %d reloads", g, reloads)
	}
	if en := e.capEntries(capability.ActionGranted); len(en) != 1 || en[0].Details["via"] != capability.ViaModuleView || en[0].Details["publisher"] != "acme" {
		t.Fatalf("granted %+v", en)
	}
	// Allowing again records nothing new.
	do(t, e.h, "manager", http.MethodPut, path+"offline", `{"publisher":"acme","origin":"publisher"}`)
	if en := e.capEntries(capability.ActionGranted); len(en) != 1 {
		t.Fatalf("granted twice: %+v", en)
	}
	if rec := do(t, e.h, "manager", http.MethodDelete, path+"offline", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("switch off: %d %s", rec.Code, rec.Body)
	}
	if len(e.capRows(t)) != 0 {
		t.Fatalf("rows %+v", e.capRows(t))
	}
	if en := e.capEntries(capability.ActionRevoked); len(en) != 1 || en[0].Details["reason"] != capability.ReasonSwitchedOff || en[0].Actor.ID != "m" {
		t.Fatalf("revoked %+v", en)
	}
	// Switching off what is off is no error and records nothing.
	if rec := do(t, e.h, "manager", http.MethodDelete, path+"offline", ""); rec.Code != http.StatusNoContent || len(e.capEntries(capability.ActionRevoked)) != 1 {
		t.Fatalf("second switch off: %d", rec.Code)
	}
	checkCapabilityEntries(t, e.aud.all())
}

// GET Prefix tells per module what it asks for, has and uses, the hints
// of the takeover and the grace period.
func TestListCapabilities(t *testing.T) {
	legacy, err := manifest.Parse([]byte(testManifest))
	if err != nil {
		t.Fatal(err)
	}
	contract2, err := manifest.Parse([]byte(strings.Replace(capManifest("2026.12.1", "offline", "wasm"), `"id":"imkerei"`, `"id":"acme-lager"`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	const published = "sha256:6a02e6330dec197f4feedffcf0cc4956fdf111fa7a573693dcc3ebcf2d0bf83c"
	const foreign = "sha256:9999999999999999999999999999999999999999999999999999999999999999"
	first := time.Date(2027, 1, 10, 8, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name      string
		grace     string // "", "running", "lapsed", "done"
		digest    string
		grant     bool
		at        time.Time
		hint      string
		graceJSON bool
		expired   bool
		origin    string
	}{
		{"within the grace period", "running", published, false, first.Add(time.Hour), "grace", true, false, ShownProject},
		{"after the grace period", "lapsed", published, false, first.Add(25 * time.Hour), "lapsed", true, true, ShownProject},
		{"taken over", "done", published, true, first.Add(time.Hour), "", false, false, ShownProject},
		{"not on the list", "done", foreign, false, first.Add(time.Hour), "not_from_catalog", false, false, ShownUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newUpdateEnv(t)
			e.clock.t = tc.at
			e.sup.mods = []Status{{ID: "imkerei", Version: "2026.10.0", State: StateRunning, Publisher: "vereinos", Digest: tc.digest},
				{ID: "acme-lager", Version: "2026.12.1", State: StateRunning, Publisher: "acme"}}
			reg := []Registered{{ID: "imkerei", Manifest: legacy}, {ID: "acme-lager", Manifest: contract2}, {ID: "zukunft", TooNew: true}}
			if tc.grace != "" {
				var done any
				mods := "[]"
				if tc.grace == "done" {
					done = "2027-01-10T08:30:00Z"
					if tc.grant {
						mods = `["imkerei"]`
					}
				}
				if _, err := e.st.DB().Exec(`INSERT INTO capability_grandfathering (id, first_seen_at, grace_until, core_version, done_at, modules)
					VALUES (1, '2027-01-10T08:00:00Z', '2027-01-11T08:00:00Z', 'test', ?, ?)`, done, mods); err != nil {
					t.Fatal(err)
				}
			}
			if tc.grant {
				e.addGrant(t, "offline", "vereinos", capability.SourceGrandfathered)
			}
			h := newTestHandler(t, Options{Supervisor: e.sup, Audit: e.aud, Store: e.st, Now: e.clock.now, Published: publishedDigests(t),
				Registered: func(context.Context) ([]Registered, error) { return reg, nil }, URLs: func() map[string]string { return nil }})
			rec := do(t, h, "admin", http.MethodGet, Prefix, "")
			var out struct {
				CapabilityGrace *struct {
					Until   string
					Expired bool
					Modules []string
				} `json:"capability_grace"`
				Grandfathered []string
				Modules       []struct {
					ID           string
					Publisher    string
					Origin       string
					TooNew       bool `json:"too_new"`
					Capabilities struct{ Requested, Granted, Effective []string }
					OfflineHint  string `json:"offline_hint"`
				}
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if (out.CapabilityGrace != nil) != tc.graceJSON || tc.graceJSON && (out.CapabilityGrace.Expired != tc.expired ||
				out.CapabilityGrace.Until != "2027-01-11T08:00:00Z" || !slices.Equal(out.CapabilityGrace.Modules, []string{"imkerei"})) {
				t.Fatalf("grace %+v", out.CapabilityGrace)
			}
			byID := map[string]int{}
			for i, m := range out.Modules {
				byID[m.ID] = i
			}
			imk := out.Modules[byID["imkerei"]]
			if imk.OfflineHint != tc.hint || imk.Origin != tc.origin || imk.Publisher != "vereinos" ||
				!slices.Equal(imk.Capabilities.Requested, []string{"offline"}) {
				t.Fatalf("imkerei %+v", imk)
			}
			works := tc.grace == "running" || tc.grant
			if slices.Contains(imk.Capabilities.Effective, "offline") != works {
				t.Fatalf("imkerei effective %v", imk.Capabilities.Effective)
			}
			lager := out.Modules[byID["acme-lager"]]
			if lager.Origin != ShownPublisher || lager.OfflineHint != "" || !slices.Equal(lager.Capabilities.Requested, []string{"offline", "wasm"}) ||
				len(lager.Capabilities.Effective) != 0 || lager.Capabilities.Granted == nil {
				t.Fatalf("acme-lager %+v", lager)
			}
			if z := out.Modules[byID["zukunft"]]; !z.TooNew {
				t.Fatalf("zukunft %+v", z)
			}
		})
	}
}

// Every module has an origin, whatever its ID: a stored one always wins,
// and only a missing one is settled by the digest.
func TestListOrigin(t *testing.T) {
	const published = "sha256:6a02e6330dec197f4feedffcf0cc4956fdf111fa7a573693dcc3ebcf2d0bf83c"
	const other = "sha256:9999999999999999999999999999999999999999999999999999999999999999"
	contract1 := func(id string) string { return strings.Replace(testManifest, `"id":"imkerei"`, `"id":"`+id+`"`, 1) }
	contract2 := func(id string) string {
		return strings.Replace(capManifest("2026.10.0", "offline"), `"id":"imkerei"`, `"id":"`+id+`"`, 1)
	}
	for _, tc := range []struct {
		name, id, manifest, publisher, stored, digest string
		want, hint                                    string
	}{
		{"by hand, another ID", "kegelbahn", contract2("kegelbahn"), "vereinos", OriginManual, other, ShownManual, ""},
		{"by hand, one of the four", "imkerei", contract1("imkerei"), "vereinos", OriginManual, other, ShownManual, "not_from_catalog"},
		{"by hand with a published image", "imkerei", contract1("imkerei"), "vereinos", OriginManual, published, ShownManual, "not_from_catalog"},
		{"catalog, another ID", "kegelbahn", contract2("kegelbahn"), "vereinos", OriginCatalog, other, ShownProject, ""},
		{"catalog, newer than the list", "imkerei", contract1("imkerei"), "vereinos", OriginCatalog, other, ShownProject, ""},
		{"catalog, image not checked", "imkerei", contract1("imkerei"), "vereinos", OriginUnverified, published, ShownUnknown, "not_from_catalog"},
		{"stored none, on the list", "imkerei", contract1("imkerei"), "vereinos", "", published, ShownProject, ""},
		{"stored none, not on the list", "imkerei", contract1("imkerei"), "vereinos", "", other, ShownUnknown, "not_from_catalog"},
		{"stored none, another ID", "kegelbahn", contract2("kegelbahn"), "vereinos", "", published, ShownUnknown, ""},
		{"another publisher", "kegelbahn", contract2("kegelbahn"), "acme", OriginCatalog, other, ShownPublisher, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := manifest.Parse([]byte(tc.manifest))
			if err != nil {
				t.Fatal(err)
			}
			e := newUpdateEnv(t)
			if _, err := e.st.DB().Exec(`INSERT INTO capability_grandfathering (id, first_seen_at, grace_until, core_version, done_at, modules)
				VALUES (1, '2026-01-10T08:00:00Z', '2026-01-11T08:00:00Z', 'test', '2026-01-10T08:30:00Z', '[]')`); err != nil {
				t.Fatal(err)
			}
			e.sup.mods = []Status{{ID: tc.id, Version: "2026.10.0", State: StateRunning, Publisher: tc.publisher, Origin: tc.stored, Digest: tc.digest}}
			h := newTestHandler(t, Options{Supervisor: e.sup, Audit: e.aud, Store: e.st, Now: e.clock.now, Published: publishedDigests(t),
				Registered: func(context.Context) ([]Registered, error) { return []Registered{{ID: tc.id, Manifest: m}}, nil },
				URLs:       func() map[string]string { return nil }})
			rec := do(t, h, "admin", http.MethodGet, Prefix, "")
			var out struct {
				Modules []struct {
					Origin      string
					OfflineHint string `json:"offline_hint"`
				}
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK || len(out.Modules) != 1 {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if got := out.Modules[0]; got.Origin != tc.want || got.OfflineHint != tc.hint {
				t.Fatalf("origin %q, hint %q; want %q, %q", got.Origin, got.OfflineHint, tc.want, tc.hint)
			}
		})
	}
}

// A module the supervisor does not run has no origin to show; an origin of
// a newer supervisor is not settled by the digest.
func TestOriginEdges(t *testing.T) {
	if got := shownOrigin(Status{}, publishedDigests(t)); got != ShownUnknown {
		t.Errorf("not run by the supervisor: %q", got)
	}
	for _, tc := range []struct{ in, want string }{{"", ""}, {"catalog", OriginCatalog}, {"manual", OriginManual}, {"unverified", OriginUnverified}, {"notarised", OriginUnverified}} {
		if got := storedOrigin(tc.in); got != tc.want {
			t.Errorf("storedOrigin(%q) = %q", tc.in, got)
		}
	}
}

// publishedDigests reads the file vos-core embeds.
func publishedDigests(t *testing.T) map[string]map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "packaging", "published-module-digests.json"))
	if err != nil {
		t.Fatal(err)
	}
	pub, err := capability.ParsePublished(raw)
	if err != nil {
		t.Fatal(err)
	}
	return pub
}
