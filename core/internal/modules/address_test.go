package modules

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
)

// addressManifest is imkerei in version with the permissions perms (JSON).
func addressManifest(version, perms string) string {
	return strings.Replace(strings.Replace(testManifest, `"version":"2026.10.0"`, `"version":"`+version+`"`, 1),
		`"permissions":[]`, `"permissions":`+perms, 1)
}

const withAddress = `["core.register.read","core.register.address"]`

// bindBody binds an install or update to raw; extra is added to the object.
func bindBody(version, raw, extra string) string {
	return `{"version":"` + version + `","manifest_sha256":"` + ManifestSHA256([]byte(raw)) + `","publisher":"vereinos"` + extra + `}`
}

func (e *updateEnv) consent(t *testing.T) (bool, string) {
	t.Helper()
	var by string
	err := e.st.DB().QueryRow(`SELECT granted_by FROM module_address_consents WHERE module_id = 'imkerei'`).Scan(&by)
	if err != nil {
		return false, ""
	}
	return true, by
}

func (e *updateEnv) consentEntries() []audit.Entry {
	var out []audit.Entry
	for _, a := range e.aud.all() {
		if a.Action == ActionAddressConsented {
			out = append(out, a)
		}
	}
	return out
}

func (e *updateEnv) grant(t *testing.T) {
	t.Helper()
	if _, err := e.st.DB().Exec(`INSERT INTO module_address_consents (module_id, granted_at, granted_by) VALUES ('imkerei', '2026-11-01T08:00:00Z', 'earlier')`); err != nil {
		t.Fatal(err)
	}
}

// Acceptance 2: install and update to a version with core.register.address
// need the tick unless the module has the consent; with it the core
// stores the row and module.address_consented.
func TestAddressConsentOnJobs(t *testing.T) {
	install := addressManifest("2026.10.0", withAddress)
	update := addressManifest("2026.11.0", withAddress)
	for _, tc := range []struct {
		name, path, raw, version, extra string
		installed, granted              bool
		status                          int
		code                            string
		consentBy                       string // "" for no row afterwards
		entries                         int
	}{
		{"install without tick", "install", install, "2026.10.0", "", false, false, http.StatusConflict, "consent_required", "", 0},
		{"install with tick", "install", install, "2026.10.0", `,"address_consent":true`, false, false, http.StatusAccepted, "", "a", 1},
		{"install with false", "install", install, "2026.10.0", `,"address_consent":false`, false, false, http.StatusConflict, "consent_required", "", 0},
		{"install again with consent", "install", install, "2026.10.0", "", false, true, http.StatusAccepted, "", "earlier", 0},
		// "Set up" of an installed module after a move or the CLI.
		{"set up without tick", "install", install, "2026.10.0", "", true, false, http.StatusConflict, "consent_required", "", 0},
		{"set up with tick", "install", install, "2026.10.0", `,"address_consent":true`, true, false, http.StatusAccepted, "", "a", 1},
		{"tick again changes nothing", "install", install, "2026.10.0", `,"address_consent":true`, false, true, http.StatusAccepted, "", "earlier", 0},
		{"update without tick", "update", update, "2026.11.0", `,"consent":["permissions"]`, true, false, http.StatusConflict, "consent_required", "", 0},
		{"update with tick", "update", update, "2026.11.0", `,"consent":["permissions"],"address_consent":true`, true, false, http.StatusAccepted, "", "a", 1},
		{"update with consent", "update", update, "2026.11.0", "", true, true, http.StatusAccepted, "", "earlier", 0},
		{"wrong type", "install", install, "2026.10.0", `,"address_consent":"yes"`, false, false, http.StatusBadRequest, "invalid_request", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newUpdateEnv(t)
			e.sup.manifests = map[string]string{"imkerei": tc.raw}
			if !tc.installed {
				e.sup.mods = nil
			}
			if tc.granted {
				e.grant(t)
			}
			rec := do(t, e.h, "admin", http.MethodPost, Prefix+"/imkerei/"+tc.path, bindBody(tc.version, tc.raw, tc.extra))
			if rec.Code != tc.status || (tc.code != "" && errorCode(t, rec) != tc.code) {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if started := len(e.sup.started); (tc.status == http.StatusAccepted) != (started == 1) {
				t.Fatalf("%d jobs started", started)
			}
			has, by := e.consent(t)
			if has != (tc.consentBy != "") || by != tc.consentBy {
				t.Fatalf("consent %v by %q", has, by)
			}
			for _, en := range e.aud.all() {
				if en.Action == ActionInstallRequested || en.Action == ActionUpdateRequested {
					ticked := strings.Contains(tc.extra, `"address_consent":true`)
					if v, ok := en.Details["address_consent"]; ok != ticked || (ok && v != "true") {
						t.Fatalf("request details %+v", en.Details)
					}
				}
			}
			entries := e.consentEntries()
			if len(entries) != tc.entries {
				t.Fatalf("entries %+v", entries)
			}
			if tc.entries == 1 {
				en := entries[0]
				if en.Actor != (audit.Actor{Type: audit.ActorUser, ID: "a"}) || en.Target != (audit.Target{Type: "module", ID: "imkerei"}) ||
					en.Details["version"] != tc.version || en.Details["job"] == "" {
					t.Fatalf("entry %+v", en)
				}
			}
		})
	}
}

// A version without the permission needs no tick and drops a consent on
// install; on update once its manifest is taken over.
func TestAddressConsentDropped(t *testing.T) {
	without := addressManifest("2026.10.0", `[]`)
	e := newUpdateEnv(t)
	e.sup.manifests, e.sup.mods = map[string]string{"imkerei": without}, nil
	e.grant(t)
	if rec := do(t, e.h, "admin", http.MethodPost, Prefix+"/imkerei/install", bindBody("2026.10.0", without, "")); rec.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", rec.Code, rec.Body)
	}
	if has, _ := e.consent(t); has {
		t.Fatal("install without the permission kept the consent")
	}

	e = newUpdateEnv(t)
	dropped := addressManifest("2026.11.0", `["core.register.read"]`)
	e.sup.manifests = map[string]string{"imkerei": dropped}
	e.grant(t)
	rec := do(t, e.h, "admin", http.MethodPost, updatePath, bindBody("2026.11.0", dropped, `,"consent":["permissions"]`))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	if has, _ := e.consent(t); !has {
		t.Fatal("consent gone before the update succeeded")
	}
	e.sup.finish(e.sup.jobs[0].ID, JobSucceeded, "")
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if has, _ := e.consent(t); has {
		t.Fatal("consent kept after the update dropped the permission")
	}
}

// Acceptance 3: removing the module deletes the consent.
func TestAddressConsentRemoved(t *testing.T) {
	e := newUpdateEnv(t)
	e.grant(t)
	if rec := do(t, e.h, "admin", http.MethodPost, Prefix+"/imkerei/remove", `{"purge":false}`); rec.Code != http.StatusAccepted {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	if has, _ := e.consent(t); has {
		t.Fatal("consent kept after removing")
	}
}

// Without module.address_consented there is no consent.
func TestAddressConsentAuditFails(t *testing.T) {
	install := addressManifest("2026.10.0", withAddress)
	e := newUpdateEnv(t)
	e.sup.manifests, e.sup.mods = map[string]string{"imkerei": install}, nil
	e.aud.err, e.aud.failAction = errors.New("disk full"), ActionAddressConsented
	rec := do(t, e.h, "admin", http.MethodPost, Prefix+"/imkerei/install", bindBody("2026.10.0", install, `,"address_consent":true`))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if has, _ := e.consent(t); has {
		t.Fatal("consent stored without its audit entry")
	}
	if ok, err := e.h.addressConsented(context.Background(), "imkerei"); ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
}

func (e *updateEnv) consentJob(t *testing.T) (bool, *string) {
	t.Helper()
	var job *string
	err := e.st.DB().QueryRow(`SELECT job_id FROM module_address_consents WHERE module_id = 'imkerei'`).Scan(&job)
	if err != nil {
		return false, nil
	}
	return true, job
}

// A consent holds only for a version that arrived: it goes with a failed
// sign-in, a failed install and a failed update, and a consent from
// before stays when an update fails.
func TestAddressConsentFollowsJob(t *testing.T) {
	install := addressManifest("2026.10.0", withAddress)
	update := addressManifest("2026.11.0", withAddress)
	for _, tc := range []struct {
		name           string
		action         string
		granted        bool
		regErr         error
		state          string // "" leaves the job running
		wantRow, wantJ bool
	}{
		{"sign-in fails", "install", false, errors.New("disk full"), "", false, false},
		{"install runs", "install", false, nil, "", true, true},
		{"install succeeds", "install", false, nil, JobSucceeded, true, false},
		{"install fails", "install", false, nil, JobFailed, false, false},
		{"update succeeds", "update", false, nil, JobSucceeded, true, false},
		{"update fails", "update", false, nil, JobFailed, false, false},
		{"update fails, consent from before", "update", true, nil, JobFailed, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newUpdateEnv(t)
			raw, version, extra := install, "2026.10.0", `,"address_consent":true`
			if tc.action == "update" {
				raw, version, extra = update, "2026.11.0", `,"consent":["permissions"],"address_consent":true`
			} else {
				e.sup.mods = nil
				e.prov.signIn = &SignIn{ModuleURL: "https://imkerei-k7m2qx9a.verein.example", Issuer: "https://verein.example", ClientSecret: strings.Repeat("s", 43)}
				e.prov.regErr = tc.regErr
			}
			e.sup.manifests = map[string]string{"imkerei": raw}
			if tc.granted {
				e.grant(t)
			}
			rec := do(t, e.h, "admin", http.MethodPost, Prefix+"/imkerei/"+tc.action, bindBody(version, raw, extra))
			if rec.Code != http.StatusAccepted {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if tc.state != "" {
				e.sup.finish(e.sup.jobs[0].ID, tc.state, "")
				do(t, e.h, "admin", http.MethodGet, JobsPath, "")
			}
			has, job := e.consentJob(t)
			if has != tc.wantRow || (job != nil) != tc.wantJ {
				t.Fatalf("row %v, job %v", has, job)
			}
		})
	}
}
