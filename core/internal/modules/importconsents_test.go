package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/capability"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/manifest"
)

// dogsList is a list with a member field; the replacements of the tests
// change what the text of the consent names.
const dogsList = `{"kind":"dogs","name":{"de":"Hunde","en":"Dogs"},"right":"imkerei.pflegen","unique":["chip"],"fields":[
	{"key":"chip","name":{"de":"Chip","en":"Chip"},"type":"text","required":true},
	{"key":"holder","name":{"de":"Halter","en":"Holder"},"type":"member"}]}`

const stockList = `{"kind":"stock","name":{"de":"Lager","en":"Stock"},"right":"imkerei.pflegen","unique":["name"],"fields":[
	{"key":"name","name":{"de":"Name","en":"Name"},"type":"text","required":true}]}`

func listManifest(version string, lists ...string) string {
	return strings.NewReplacer(`"version":"2026.10.0"`, `"version":"`+version+`"`, `{"id"`, `{"contract":3,"id"`,
		`"provides":{"rights":[]}`, `"provides":{"rights":["imkerei.pflegen"],"imports":[`+strings.Join(lists, ",")+`]}`).Replace(testManifest)
}

type importEnv struct {
	*updateEnv
	stored *manifest.Manifest
}

// newImportEnv is imkerei of the publisher acme with a list with members
// and one without.
func newImportEnv(t *testing.T) *importEnv {
	t.Helper()
	e := &importEnv{updateEnv: newUpdateEnv(t)}
	e.store(t, listManifest("2026.10.0", dogsList, stockList))
	e.sup.mods = []Status{{ID: "imkerei", Version: "2026.10.0", State: StateRunning, Publisher: "acme"}}
	if _, err := e.st.DB().Exec(`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
		VALUES ('imkerei', '{}', '["https://imkerei.verein.example/callback"]', zeroblob(32), '2026-12-29T08:00:00Z', '2026-12-29T08:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	e.h = newTestHandler(t, Options{Supervisor: e.sup, Provisioner: e.prov, Audit: e.aud, Store: e.st, Now: e.clock.now,
		Registered: func(context.Context) ([]Registered, error) {
			return []Registered{{ID: "imkerei", Manifest: e.stored}}, nil
		},
		InstalledManifest: func(_ context.Context, id string) (*manifest.Manifest, error) {
			if id != "imkerei" {
				return nil, ErrNotInstalled
			}
			return e.stored, nil
		}})
	return e
}

func (e *importEnv) store(t *testing.T, raw string) {
	t.Helper()
	m, err := manifest.Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	e.stored = m
}

func (e *importEnv) shown(t *testing.T) string {
	t.Helper()
	k, ok := e.stored.ImportKind("dogs")
	if !ok {
		t.Fatal("no list dogs")
	}
	return importgate.ShownSHA256(k)
}

func (e *importEnv) body(t *testing.T, publisher string) string {
	t.Helper()
	return e.bodyFrom(t, publisher, ShownPublisher)
}

func (e *importEnv) bodyFrom(t *testing.T, publisher, origin string) string {
	t.Helper()
	return `{"publisher":"` + publisher + `","origin":"` + origin + `","shown_sha256":"` + e.shown(t) + `"}`
}

// listed is the consent of dogs in GET /api/v1/modules.
func (e *importEnv) listed(t *testing.T) importConsentJSON {
	t.Helper()
	rec := do(t, e.h, "viewer", http.MethodGet, Prefix, "")
	var out struct {
		Modules []struct {
			ImportConsents []importConsentJSON `json:"import_consents"`
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Modules) != 1 || len(out.Modules[0].ImportConsents) != 1 {
		t.Fatalf("modules: %d %s", rec.Code, rec.Body)
	}
	return out.Modules[0].ImportConsents[0]
}

func (e *importEnv) importEntries(action string) []audit.Entry {
	var out []audit.Entry
	for _, en := range e.aud.all() {
		if en.Action == action {
			out = append(out, en)
		}
	}
	return out
}

const dogsConsent = Prefix + "/imkerei/import-consents/dogs"

func TestImportConsentEndpoints(t *testing.T) {
	e := newImportEnv(t)
	l := e.listed(t)
	if l.Kind != "dogs" || l.State != importgate.StateMissing || l.Name["de"] != "Hunde" || l.Right != "imkerei.pflegen" || l.ShownSHA256 != e.shown(t) ||
		len(l.Fields) != 2 || l.Fields[1].Type != manifest.ImportMember || l.Fields[1].Name["de"] != "Halter" || l.GrantedAt != "" {
		t.Fatalf("listed %+v", l)
	}
	good, old := e.body(t, "acme"), `{"publisher":"acme","origin":"publisher","shown_sha256":"`+strings.Repeat("0", 64)+`"}`
	for _, tc := range []struct {
		name, who, method, path, body string
		status                        int
		code                          string
	}{
		{"no right", "viewer", http.MethodPut, dogsConsent, good, http.StatusForbidden, "forbidden"},
		{"no right to transport either", "transporter", http.MethodPut, dogsConsent, good, http.StatusForbidden, "forbidden"},
		{"not fresh", "stale", http.MethodPut, dogsConsent, good, http.StatusForbidden, "reauth_required"},
		{"revoke without right", "viewer", http.MethodDelete, dogsConsent, "", http.StatusForbidden, "forbidden"},
		{"revoke not fresh", "stale", http.MethodDelete, dogsConsent, "", http.StatusForbidden, "reauth_required"},
		{"other publisher", "admin", http.MethodPut, dogsConsent, e.body(t, "other"), http.StatusConflict, "publisher_differs"},
		{"other origin", "admin", http.MethodPut, dogsConsent, e.bodyFrom(t, "acme", ShownManual), http.StatusConflict, "origin_differs"},
		{"no origin", "admin", http.MethodPut, dogsConsent, strings.Replace(good, `"origin":"publisher",`, "", 1), http.StatusBadRequest, "invalid_request"},
		{"invalid origin", "admin", http.MethodPut, dogsConsent, e.bodyFrom(t, "acme", "catalog"), http.StatusBadRequest, "invalid_request"},
		{"old list", "admin", http.MethodPut, dogsConsent, old, http.StatusConflict, "list_changed"},
		{"list without members", "admin", http.MethodPut, Prefix + "/imkerei/import-consents/stock", good, http.StatusConflict, "not_requested"},
		{"unknown list", "admin", http.MethodPut, Prefix + "/imkerei/import-consents/cats", good, http.StatusConflict, "not_requested"},
		{"unknown module", "admin", http.MethodPut, Prefix + "/chat/import-consents/dogs", good, http.StatusNotFound, "not_installed"},
		{"no publisher", "admin", http.MethodPut, dogsConsent, `{"origin":"publisher","shown_sha256":"` + e.shown(t) + `"}`, http.StatusBadRequest, "invalid_request"},
		{"no hash", "admin", http.MethodPut, dogsConsent, `{"publisher":"acme","origin":"publisher"}`, http.StatusBadRequest, "invalid_request"},
		{"unknown field", "admin", http.MethodPut, dogsConsent, strings.Replace(good, "{", `{"all":true,`, 1), http.StatusBadRequest, "invalid_request"},
	} {
		rec := do(t, e.h, tc.who, tc.method, tc.path, tc.body)
		if rec.Code != tc.status || errorCode(t, rec) != tc.code {
			t.Errorf("%s: %d %s", tc.name, rec.Code, rec.Body)
		}
	}
	e.aud.err = errors.New("disk full")
	if rec := do(t, e.h, "admin", http.MethodPut, dogsConsent, good); rec.Code != http.StatusInternalServerError {
		t.Fatalf("allow without audit entry: %d %s", rec.Code, rec.Body)
	}
	e.aud.err = nil
	if s := e.listed(t).State; s != importgate.StateMissing || len(e.aud.all()) != 0 {
		t.Fatalf("refused calls changed something: %q %+v", s, e.aud.all())
	}

	if rec := do(t, e.h, "manager", http.MethodPut, dogsConsent, good); rec.Code != http.StatusNoContent {
		t.Fatalf("allow: %d %s", rec.Code, rec.Body)
	}
	if l := e.listed(t); l.State != importgate.StateGiven || l.GrantedAt == "" {
		t.Fatalf("after allowing %+v", l)
	}
	if en := e.importEntries(importgate.ActionAllowed); len(en) != 1 || en[0].Actor.ID != "m" || en[0].Target.ID != "imkerei" || en[0].Details["kind"] != "dogs" || en[0].Details["publisher"] != "acme" {
		t.Fatalf("allowed %+v", en)
	}
	// Taking it back works without the supervisor, and twice.
	e.sup.err = ErrUnreachable
	e.aud.err = errors.New("disk full")
	if rec := do(t, e.h, "manager", http.MethodDelete, dogsConsent, ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("revoke without audit entry: %d %s", rec.Code, rec.Body)
	}
	e.aud.err = nil
	for range 2 {
		if rec := do(t, e.h, "manager", http.MethodDelete, dogsConsent, ""); rec.Code != http.StatusNoContent {
			t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
		}
	}
	e.sup.err = nil
	if s := e.listed(t).State; s != importgate.StateMissing {
		t.Fatalf("after revoking %q", s)
	}
	if en := e.importEntries(importgate.ActionRevoked); len(en) != 1 || en[0].Details["reason"] != importgate.ReasonWithdrawn {
		t.Fatalf("revoked %+v", en)
	}
}

// An update keeps the consent only if publisher and everything the text
// named stay; agreeing to the update is no consent.
func TestImportConsentAfterUpdate(t *testing.T) {
	for _, tc := range []struct {
		name, list, publisher, want string
	}{
		{"nothing visible", dogsList, "acme", importgate.StateGiven},
		{"help text", strings.Replace(dogsList, `"type":"text"`, `"type":"text","description":{"de":"Nummer","en":"Number"}`, 1), "acme", importgate.StateGiven},
		{"name of a field", strings.Replace(dogsList, `"de":"Chip"`, `"de":"Chipnummer"`, 1), "acme", importgate.StateChanged},
		{"new field", strings.Replace(dogsList, `"fields":[`, `"fields":[{"key":"born","name":{"de":"Geboren","en":"Born"},"type":"date"},`, 1), "acme", importgate.StateChanged},
		{"other publisher", dogsList, "vereinos", importgate.StateMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newImportEnv(t)
			if rec := do(t, e.h, "admin", http.MethodPut, dogsConsent, e.body(t, "acme")); rec.Code != http.StatusNoContent {
				t.Fatalf("allow: %d %s", rec.Code, rec.Body)
			}
			if tc.publisher != "acme" {
				e.sup.mods[0].Publisher = tc.publisher
			}
			next := listManifest("2026.11.0", tc.list, stockList)
			m, err := manifest.Parse([]byte(next))
			if err != nil {
				t.Fatal(err)
			}
			u := pendingUpdate{module: "imkerei", version: "2026.11.0", publisher: tc.publisher, accountID: "a", manifest: []byte(next), sha: ManifestSHA256([]byte(next))}
			e.h.applyUpdate(t.Context(), u)
			if got := e.updates(); len(got) != 1 {
				t.Fatalf("updates taken over: %v", got)
			}
			e.stored = m
			if got := e.listed(t).State; got != tc.want {
				t.Fatalf("state %q, want %q", got, tc.want)
			}
			revoked := e.importEntries(importgate.ActionRevoked)
			if (len(revoked) == 1) != (tc.want == importgate.StateMissing) {
				t.Fatalf("revoked %+v", revoked)
			}
			if len(revoked) == 1 && (revoked[0].Details["reason"] != importgate.ReasonPublisherChanged || revoked[0].Details["publisher"] != "acme") {
				t.Fatalf("revoked %+v", revoked)
			}
			if len(e.importEntries(importgate.ActionAllowed)) != 1 {
				t.Fatal("the update gave a consent")
			}
		})
	}
}

// The publisher of a rollback is not stored: without an answer of the
// supervisor the consent is not settled, with one it stays only for the
// same publisher.
func TestImportConsentAfterRollback(t *testing.T) {
	e := newImportEnv(t)
	if rec := do(t, e.h, "admin", http.MethodPut, dogsConsent, e.body(t, "acme")); rec.Code != http.StatusNoContent {
		t.Fatalf("allow: %d %s", rec.Code, rec.Body)
	}
	u := pendingUpdate{module: "imkerei", version: "2026.9.0", accountID: "a"}
	e.sup.err = ErrUnreachable
	if err := e.h.dropForeignImportConsents(t.Context(), u); err == nil {
		t.Fatal("settled without the supervisor")
	}
	e.sup.err = nil
	if err := e.h.dropForeignImportConsents(t.Context(), u); err != nil || e.listed(t).State != importgate.StateGiven {
		t.Fatalf("same publisher: %v, %q", err, e.listed(t).State)
	}
	e.sup.mods[0].Publisher = "other"
	if err := e.h.dropForeignImportConsents(t.Context(), u); err != nil || len(e.importEntries(importgate.ActionRevoked)) != 1 {
		t.Fatalf("other publisher: %v, %+v", err, e.aud.all())
	}
}

// A module replaced by hand loses the consent when the core compares with
// the supervisor; without an answer it stays.
func TestReconcileImportConsents(t *testing.T) {
	e := newImportEnv(t)
	if rec := do(t, e.h, "admin", http.MethodPut, dogsConsent, e.body(t, "acme")); rec.Code != http.StatusNoContent {
		t.Fatalf("allow: %d %s", rec.Code, rec.Body)
	}
	e.h.ReconcileOrigins(t.Context())
	e.sup.err = ErrUnreachable
	e.h.ReconcileOrigins(t.Context())
	e.sup.err = nil
	if s := e.listed(t).State; s != importgate.StateGiven {
		t.Fatalf("same publisher: %q", s)
	}
	e.sup.err = ErrUnreachable
	if s := e.listed(t).State; s != importgate.StateMissing {
		t.Fatalf("shown without the supervisor: %q", s)
	}
	e.sup.err = nil
	e.sup.mods[0].Publisher = "other"
	if s := e.listed(t).State; s != importgate.StateMissing {
		t.Fatalf("shown for another publisher: %q", s)
	}
	// One answer serves the capabilities and the consents.
	e.addGrantFor(t, "offline", "acme", capability.SourceConsent, ShownProject)
	e.sup.calls = 0
	e.h.ReconcileOrigins(t.Context())
	if e.sup.calls != 1 {
		t.Fatalf("the supervisor was asked %d times", e.sup.calls)
	}
	e.sup.mods[0].Publisher = "acme"
	if en := e.importEntries(importgate.ActionRevoked); len(en) != 1 || en[0].Actor.Type != audit.ActorSystem || e.listed(t).State != importgate.StateMissing {
		t.Fatalf("revoked %+v", en)
	}
}

// An install from another publisher takes the consent back as soon as its
// job is accepted, before the new code runs.
func TestImportConsentAfterInstallFromAnotherPublisher(t *testing.T) {
	e := newImportEnv(t)
	if rec := do(t, e.h, "admin", http.MethodPut, dogsConsent, e.body(t, "acme")); rec.Code != http.StatusNoContent {
		t.Fatalf("allow: %d %s", rec.Code, rec.Body)
	}
	raw := listManifest("2026.10.0", dogsList, stockList)
	e.sup.manifests = map[string]string{"imkerei": raw}
	if rec := do(t, e.h, "admin", http.MethodPost, Prefix+"/imkerei/install", bindBody("2026.10.0", raw, "")); rec.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", rec.Code, rec.Body)
	}
	en := e.importEntries(importgate.ActionRevoked)
	if len(en) != 1 || en[0].Details["reason"] != importgate.ReasonPublisherChanged || e.listed(t).State != importgate.StateMissing {
		t.Fatalf("revoked %+v, state %q", en, e.listed(t).State)
	}
}

// A module installed by hand under the same ID reports the same publisher:
// the consent for the one of the catalog does not count from the first
// answer on, and the comparison takes it back.
func TestImportConsentAfterInstallByHand(t *testing.T) {
	for _, tc := range []struct {
		name, publisher, shown, stored string
		revoked                        bool
	}{
		{"by hand", "vereinos", ShownProject, OriginManual, true},
		{"not checked", "vereinos", ShownProject, OriginUnverified, true},
		{"other publisher, not checked", "acme", ShownPublisher, OriginUnverified, true},
		{"origin unknown", "vereinos", ShownProject, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newImportEnv(t)
			e.sup.mods[0].Publisher, e.sup.mods[0].Origin = tc.publisher, OriginCatalog
			if rec := do(t, e.h, "admin", http.MethodPut, dogsConsent, e.bodyFrom(t, tc.publisher, tc.shown)); rec.Code != http.StatusNoContent {
				t.Fatalf("allow: %d %s", rec.Code, rec.Body)
			}
			e.h.ReconcileOrigins(t.Context())
			if s := e.listed(t).State; s != importgate.StateGiven {
				t.Fatalf("from the catalog: %q", s)
			}
			e.sup.mods[0].Origin = tc.stored
			if s := e.listed(t).State; s != importgate.StateMissing || len(e.importEntries(importgate.ActionRevoked)) != 0 {
				t.Fatalf("before the comparison: %q", s)
			}
			e.h.ReconcileOriginsSlow(t.Context())
			en := e.importEntries(importgate.ActionRevoked)
			if (len(en) == 1) != tc.revoked || e.listed(t).State != importgate.StateMissing {
				t.Fatalf("after the comparison: %q, %+v", e.listed(t).State, en)
			}
			if !tc.revoked {
				return
			}
			if en[0].Actor.Type != audit.ActorSystem || en[0].Details["reason"] != importgate.ReasonOriginChanged {
				t.Fatalf("revoked %+v", en)
			}
			// Back in the catalog the old consent does not return.
			e.sup.mods[0].Origin = OriginCatalog
			if s := e.listed(t).State; s != importgate.StateMissing {
				t.Fatalf("back in the catalog: %q", s)
			}
		})
	}
}

// While the jobs cannot be read but the modules can, the warning comes once,
// not with every comparison; after an answer to both it may come again.
func TestReconcileWarnsOnce(t *testing.T) {
	e := newImportEnv(t)
	var logs bytes.Buffer
	e.h.log = slog.New(slog.NewTextHandler(&logs, nil))
	if rec := do(t, e.h, "admin", http.MethodPut, dogsConsent, e.body(t, "acme")); rec.Code != http.StatusNoContent {
		t.Fatalf("allow: %d %s", rec.Code, rec.Body)
	}
	e.addGrantFor(t, "offline", "acme", capability.SourceConsent, ShownProject)
	if _, err := e.st.DB().Exec(`UPDATE module_capability_grants SET job_id = 'job'`); err != nil {
		t.Fatal(err)
	}
	warned := func() int { return strings.Count(logs.String(), "the origin of the modules is unavailable") }
	e.sup.jobsErr = ErrUnreachable
	for range 3 {
		e.h.ReconcileOrigins(t.Context())
	}
	if n := warned(); n != 1 {
		t.Fatalf("%d warnings, want 1:\n%s", n, logs.String())
	}
	e.sup.jobsErr = nil
	e.h.ReconcileOrigins(t.Context())
	e.sup.jobsErr = ErrUnreachable
	e.h.ReconcileOrigins(t.Context())
	if n := warned(); n != 2 {
		t.Fatalf("%d warnings after a second outage, want 2", n)
	}
}
