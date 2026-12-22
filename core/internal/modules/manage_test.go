package modules

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/store/storetest"
)

func do(t *testing.T, h http.Handler, who, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Test", who)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var e struct{ Error string }
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatalf("no JSON error: %d %s", rec.Code, rec.Body)
	}
	return e.Error
}

var manageRequests = []struct{ method, path, body string }{
	{http.MethodGet, CatalogPath, ""},
	{http.MethodGet, JobsPath, ""},
	{http.MethodPost, Prefix + "/imkerei/install", installBody},
	{http.MethodPost, Prefix + "/imkerei/update", installBody},
	{http.MethodPost, Prefix + "/imkerei/remove", `{"purge":false}`},
	{http.MethodPost, Prefix + "/imkerei/start", ""},
	{http.MethodPost, Prefix + "/imkerei/stop", ""},
	{http.MethodPost, BackupsPath, `{"module":"imkerei"}`},
	{http.MethodPost, BackupsPath, `{"all":true}`},
}

func TestManageRights(t *testing.T) {
	sup := &fakeSup{}
	h := newTestHandler(t, Options{Supervisor: sup})
	for _, req := range manageRequests {
		for _, tc := range []struct {
			who    string
			status int
			code   string
		}{
			{"", http.StatusUnauthorized, "unauthenticated"},
			{"member", http.StatusForbidden, "forbidden"},
			// core.system.read shows the modules, it does not manage them.
			{"viewer", http.StatusForbidden, "forbidden"},
			{"broken", http.StatusInternalServerError, "internal"},
		} {
			rec := do(t, h, tc.who, req.method, req.path, req.body)
			if rec.Code != tc.status || errorCode(t, rec) != tc.code || rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("%s %s as %q: %d %s", req.method, req.path, tc.who, rec.Code, rec.Body)
			}
		}
		// Changes need a fresh confirmation, reading does not.
		rec := do(t, h, "stale", req.method, req.path, req.body)
		if req.method == http.MethodPost {
			if rec.Code != http.StatusForbidden || errorCode(t, rec) != "reauth_required" {
				t.Errorf("%s %s stale: %d %s", req.method, req.path, rec.Code, rec.Body)
			}
		} else if rec.Code != http.StatusOK {
			t.Errorf("%s %s stale: %d %s", req.method, req.path, rec.Code, rec.Body)
		}
	}
	if len(sup.started) != 0 {
		t.Fatalf("jobs started without right or confirmation: %+v", sup.started)
	}
	// Who applies a transport follows its job, and nothing else.
	for _, req := range manageRequests {
		rec := do(t, h, "transporter", req.method, req.path, req.body)
		if want := req.path == JobsPath; (rec.Code == http.StatusOK) != want {
			t.Errorf("%s %s as transporter: %d %s", req.method, req.path, rec.Code, rec.Body)
		}
	}
	rec := do(t, h, "member", http.MethodGet, JobsPath, "")
	if body := rec.Body.String(); !strings.Contains(body, `"core.modules.manage"`) || !strings.Contains(body, `"core.transport.apply"`) || !strings.Contains(body, `"any":true`) {
		t.Errorf("forbidden jobs: %s", body)
	}
	// Other methods on the new paths.
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, CatalogPath}, {http.MethodDelete, JobsPath}, {http.MethodGet, Prefix + "/imkerei/install"},
	} {
		if rec := do(t, h, "admin", tc.method, tc.path, ""); rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s: %d", tc.method, tc.path, rec.Code)
		}
	}
}

func TestManageWithoutSupervisor(t *testing.T) {
	a := &fakeAudit{}
	h := newTestHandler(t, Options{Audit: a})
	for _, req := range manageRequests {
		rec := do(t, h, "admin", req.method, req.path, req.body)
		if rec.Code != http.StatusServiceUnavailable || errorCode(t, rec) != "supervisor_off" {
			t.Errorf("%s %s: %d %s", req.method, req.path, rec.Code, rec.Body)
		}
	}
	if len(a.all()) != 0 {
		t.Fatalf("audit: %+v", a.all())
	}
}

func TestManageCatalog(t *testing.T) {
	sup := &fakeSup{catalog: []CatalogModule{{ID: "imkerei", Name: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, Version: "2026.10.0",
		Database: "postgres", Egress: true, Ingress: true, MemoryMB: 384, CPU: 1, Permissions: []string{"core.members.read"}, Installed: true,
		Publisher: "acme", ManifestSHA256: testSHA, InstalledVersion: "2026.9.0", UpdateAvailable: true, Consent: []string{"permissions"},
		Image: "ghcr.io/vereinos/vereinos-imkerei", IngressPath: "/app",
		Previous: &CatalogPrevious{Version: "2026.9.0", Image: "ghcr.io/vereinos/vereinos-imkerei", IngressPath: "/", BrowserOrigins: []string{"https://tile.openstreetmap.org"}, Contract: 1},
		Contract: 2, Capabilities: []string{"wasm", "offline"},
		BrowserOrigins: []string{"https://tile.openstreetmap.org", "https://nominatim.openstreetmap.org"},
		Ledger:         []CatalogLedgerKind{{Kind: "donations.single", Name: map[string]string{"de": "Einzelspende", "en": "Single donation"}, Personal: true}}},
		{ID: "kasse", Name: map[string]string{"en": "Till"}, Version: "2026.10.0", MemoryMB: 128, CPU: 0.5, Image: "ghcr.io/vereinos/vereinos-kasse"}},
		tooNew: []TooNewModule{{ID: "zukunft", Version: "2027.4.0", Publisher: "acme"}}}
	st := storetest.New(t)
	if _, err := st.DB().Exec(`INSERT INTO module_address_consents (module_id, granted_at, granted_by) VALUES ('imkerei', '2026-11-24T08:00:00Z', 'admin')`); err != nil {
		t.Fatal(err)
	}
	// Granted counts only for the publisher of the entry.
	if _, err := st.DB().Exec(`INSERT INTO module_capability_grants (module_id, capability, publisher, source, origin, granted_at, granted_by) VALUES
		('imkerei', 'wasm', 'acme', 'consent', 'publisher', '2026-11-24T08:00:00Z', 'admin'), ('imkerei', 'offline', 'vereinos', 'consent', 'project', '2026-11-24T08:00:00Z', 'admin')`); err != nil {
		t.Fatal(err)
	}
	h := newTestHandler(t, Options{Supervisor: sup, Store: st})
	rec := do(t, h, "admin", http.MethodGet, CatalogPath, "")
	want := `{"modules":[{"id":"imkerei","name":{"de":"Imkerei","en":"Beekeeping"},"version":"2026.10.0","database":"postgres","egress":true,"ingress":true,"resources":{"memory_mb":384,"cpu":1},"permissions":["core.members.read"],"installed":true,"publisher":"acme","manifest_sha256":"` + testSHA + `","installed_version":"2026.9.0","update_available":true,"consent":["permissions"],"address_consented":true,` +
		`"image":"ghcr.io/vereinos/vereinos-imkerei","ingress_path":"/app","unsupported":[],"previous":{"version":"2026.9.0","image":"ghcr.io/vereinos/vereinos-imkerei","egress":false,"ingress_path":"/","permissions":[],"guest_rights":[],"ledger":[],"browser_origins":["https://tile.openstreetmap.org"],"contract":1,"capabilities":["offline"]},"role_hints":[],"guest_rights":[],"guest_right_names":{},` +
		`"ledger":[{"kind":"donations.single","name":{"de":"Einzelspende","en":"Single donation"},"personal":true}],` +
		`"browser_origins":["https://tile.openstreetmap.org","https://nominatim.openstreetmap.org"],"contract":2,"capabilities":["offline","wasm"],"capabilities_granted":["wasm"]},` +
		`{"id":"kasse","name":{"en":"Till"},"version":"2026.10.0","database":"","egress":false,"ingress":false,"resources":{"memory_mb":128,"cpu":0.5},"permissions":null,"installed":false,"publisher":"","manifest_sha256":"","installed_version":"","update_available":false,"consent":[],"address_consented":false,` +
		`"image":"ghcr.io/vereinos/vereinos-kasse","ingress_path":"","unsupported":[],"previous":null,"role_hints":[],"guest_rights":[],"guest_right_names":{},"ledger":[],"browser_origins":[],"contract":0,"capabilities":[],"capabilities_granted":[]}],` +
		`"too_new":[{"id":"zukunft","version":"2027.4.0","publisher":"acme"}],"address_wait":false}`
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	sup.catalogErr = ErrUnreachable
	if rec = do(t, h, "admin", http.MethodGet, CatalogPath, ""); rec.Code != http.StatusServiceUnavailable || errorCode(t, rec) != "supervisor_unavailable" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestManageInstallAndRemove(t *testing.T) {
	sup := &fakeSup{}
	a := &fakeAudit{}
	h := newTestHandler(t, Options{Supervisor: sup, Audit: a})

	rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/install", installBody)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", rec.Code, rec.Body)
	}
	var res struct{ Job map[string]any }
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	installJob, _ := res.Job["id"].(string)
	if res.Job["state"] != JobRunning || res.Job["action"] != ActionInstall || res.Job["finished_at"] != nil || res.Job["started_at"] != "2026-10-26T09:00:00Z" {
		t.Fatalf("job: %v", res.Job)
	}
	admin := audit.Actor{Type: audit.ActorUser, ID: "a"}
	target := audit.Target{Type: "module", ID: "imkerei"}
	e := a.all()
	if len(e) != 2 || e[0].Action != ActionInstallRequested || e[0].Actor != admin || e[0].Target != target ||
		!reflect.DeepEqual(e[0].Details, map[string]string{"via": ViaWeb, "purge": "false", "version": "2026.10.0",
			"manifest_sha256": ManifestSHA256([]byte(testManifest)), "publisher": "vereinos"}) {
		t.Fatalf("requested: %+v", e)
	}
	if got := sup.started[0]; got.Publisher != "vereinos" {
		t.Fatalf("request: %+v", got)
	}
	if e[1].Action != ActionJobStarted || e[1].Actor != admin || e[1].Target != target || e[1].Details["job"] != installJob ||
		e[1].Details["action"] != ActionInstall || e[1].Details["purge"] != "false" || e[1].Details["request"] != "1" {
		t.Fatalf("started: %+v", e)
	}

	for _, tc := range []struct {
		name, path, body string
		status           int
		code             string
	}{
		{"install with a body", Prefix + "/imkerei/install", `{"manifest":{}}`, http.StatusBadRequest, "invalid_request"},
		{"install without a body", Prefix + "/imkerei/install", "", http.StatusBadRequest, "invalid_request"},
		{"install without hash", Prefix + "/imkerei/install", `{"version":"2026.10.0"}`, http.StatusBadRequest, "invalid_request"},
		{"install with a tag", Prefix + "/imkerei/install", `{"version":"latest","manifest_sha256":"` + testSHA + `","publisher":"vereinos"}`, http.StatusBadRequest, "invalid_request"},
		{"install without publisher", Prefix + "/imkerei/install", `{"version":"2026.10.0","manifest_sha256":"` + testSHA + `"}`, http.StatusBadRequest, "invalid_request"},
		{"install with publisher null", Prefix + "/imkerei/install", `{"version":"2026.10.0","manifest_sha256":"` + testSHA + `","publisher":null}`, http.StatusBadRequest, "invalid_request"},
		{"install with an invalid publisher", Prefix + "/imkerei/install", `{"version":"2026.10.0","manifest_sha256":"` + testSHA + `","publisher":"Acme"}`, http.StatusBadRequest, "invalid_request"},
		{"install with publisher vereinos-x", Prefix + "/imkerei/install", `{"version":"2026.10.0","manifest_sha256":"` + testSHA + `","publisher":"vereinos-x"}`, http.StatusBadRequest, "invalid_request"},
		{"install with a path as publisher", Prefix + "/imkerei/install", `{"version":"2026.10.0","manifest_sha256":"` + testSHA + `","publisher":"../x"}`, http.StatusBadRequest, "invalid_request"},
		{"update without publisher", Prefix + "/imkerei/update", `{"version":"2026.10.0","manifest_sha256":"` + testSHA + `"}`, http.StatusBadRequest, "invalid_request"},
		{"update with a number as publisher", Prefix + "/imkerei/update", `{"version":"2026.10.0","manifest_sha256":"` + testSHA + `","publisher":1}`, http.StatusBadRequest, "invalid_request"},
		{"install with a short hash", Prefix + "/imkerei/install", `{"version":"2026.10.0","manifest_sha256":"0123"}`, http.StatusBadRequest, "invalid_request"},
		{"install with an unknown field", Prefix + "/imkerei/install", `{"version":"2026.10.0","manifest_sha256":"` + testSHA + `","image":"x"}`, http.StatusBadRequest, "invalid_request"},
		{"update without a body", Prefix + "/imkerei/update", "", http.StatusBadRequest, "invalid_request"},
		{"update with two objects", Prefix + "/imkerei/update", installBody + "{}", http.StatusBadRequest, "invalid_request"},
		{"update with an unknown field", Prefix + "/imkerei/update", `{"version":"2026.10.0","manifest_sha256":"` + testSHA + `","purge":true}`, http.StatusBadRequest, "invalid_request"},
		{"update of an invalid ID", Prefix + "/core/update", installBody, http.StatusBadRequest, "invalid_module"},
		{"invalid ID", Prefix + "/Imkerei/install", "", http.StatusBadRequest, "invalid_module"},
		{"reserved ID", Prefix + "/core/remove", `{"purge":false}`, http.StatusBadRequest, "invalid_module"},
		{"wrong confirmation", Prefix + "/imkerei/remove", `{"purge":true,"confirm":"imkere"}`, http.StatusBadRequest, "confirm_mismatch"},
		{"no confirmation", Prefix + "/imkerei/remove", `{"purge":true}`, http.StatusBadRequest, "confirm_mismatch"},
		{"purge missing", Prefix + "/imkerei/remove", `{"confirm":"imkerei"}`, http.StatusBadRequest, "invalid_request"},
		{"unknown field", Prefix + "/imkerei/remove", `{"purge":false,"image":"x"}`, http.StatusBadRequest, "invalid_request"},
		{"two objects", Prefix + "/imkerei/remove", `{"purge":false}{}`, http.StatusBadRequest, "invalid_request"},
		{"too large", Prefix + "/imkerei/remove", `{"purge":false,"confirm":"` + strings.Repeat("x", 2000) + `"}`, http.StatusRequestEntityTooLarge, "too_large"},
	} {
		rec := do(t, h, "admin", http.MethodPost, tc.path, tc.body)
		if rec.Code != tc.status || errorCode(t, rec) != tc.code {
			t.Errorf("%s: %d %s", tc.name, rec.Code, rec.Body)
		}
	}
	if len(sup.started) != 1 {
		t.Fatalf("refused requests reached the supervisor: %+v", sup.started)
	}

	rec = do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/remove", `{"purge":true,"confirm":"imkerei"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	if got := sup.started[1]; !reflect.DeepEqual(got, JobRequest{Action: ActionRemove, Module: "imkerei", Purge: true, Confirm: "imkerei"}) {
		t.Fatalf("request: %+v", got)
	}
	e = a.all()
	if len(e) != 4 || e[2].Action != ActionRemoveRequested || e[2].Details["purge"] != "true" ||
		e[3].Action != ActionJobStarted || e[3].Details["action"] != ActionRemove || e[3].Details["purge"] != "true" || e[3].Details["job"] == "" {
		t.Fatalf("audit: %+v", e)
	}
}

// Without the request entry no job is started: nothing runs unrecorded.
func TestManageAuditFailsBeforeJob(t *testing.T) {
	for _, req := range []struct{ path, body string }{
		{Prefix + "/imkerei/install", installBody},
		{Prefix + "/imkerei/update", installBody},
		{Prefix + "/imkerei/remove", `{"purge":false}`},
		{Prefix + "/imkerei/remove", `{"purge":true,"confirm":"imkerei"}`},
	} {
		sup := &fakeSup{}
		a := &fakeAudit{err: errors.New("disk full")}
		h := newTestHandler(t, Options{Supervisor: sup, Audit: a})
		rec := do(t, h, "admin", http.MethodPost, req.path, req.body)
		if rec.Code != http.StatusInternalServerError || errorCode(t, rec) != "internal" {
			t.Errorf("%s %s: %d %s", req.path, req.body, rec.Code, rec.Body)
		}
		if sup.calls != 0 || len(sup.started) != 0 {
			t.Errorf("%s %s: the supervisor was called: %+v", req.path, req.body, sup.started)
		}
	}
}

// Once the supervisor accepted, a failed job_started entry keeps the 202,
// and job_finished still names who asked.
func TestManageJobStartedFails(t *testing.T) {
	sup := &fakeSup{}
	a := &fakeAudit{err: errors.New("database is locked"), failAction: ActionJobStarted}
	h := newTestHandler(t, Options{Supervisor: sup, Audit: a})
	rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/remove", `{"purge":true,"confirm":"imkerei"}`)
	var res struct{ Job struct{ ID string } }
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	sup.finish(res.Job.ID, JobSucceeded, "")
	do(t, h, "admin", http.MethodGet, JobsPath, "")
	e := a.all()
	if len(e) != 2 || e[0].Action != ActionRemoveRequested || e[0].Actor.ID != "a" || e[0].Details["purge"] != "true" ||
		e[1].Action != ActionJobFinished || e[1].Details["job"] != res.Job.ID || e[1].Actor != (audit.Actor{Type: audit.ActorUser, ID: "a"}) {
		t.Fatalf("audit: %+v", e)
	}
}

func TestManagePassesSupervisorErrors(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{ErrBusy, http.StatusConflict, "busy"},
		{ErrNotInCatalog, http.StatusNotFound, "not_in_catalog"},
		{ErrConfirmMismatch, http.StatusBadRequest, "confirm_mismatch"},
		{ErrCatalogDiffers, http.StatusConflict, "catalog_differs"},
		{ErrUnreachable, http.StatusServiceUnavailable, "supervisor_unavailable"},
		{ErrTooLarge, http.StatusServiceUnavailable, "supervisor_unavailable"},
		{ErrInvalid, http.StatusServiceUnavailable, "supervisor_unavailable"},
	} {
		a := &fakeAudit{}
		h := newTestHandler(t, Options{Supervisor: &fakeSup{startErr: tc.err}, Audit: a})
		rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/install", installBody)
		if rec.Code != tc.status || errorCode(t, rec) != tc.code {
			t.Errorf("%v: %d %s", tc.err, rec.Code, rec.Body)
		}
		// The request stays recorded: after a timeout the job may run anyway.
		if e := a.all(); len(e) != 1 || e[0].Action != ActionInstallRequested {
			t.Errorf("%v: audit %+v", tc.err, e)
		}
	}
}

func TestManageRecordsJobEndOnce(t *testing.T) {
	sup := &fakeSup{jobs: []Job{{ID: strings.Repeat("e", 32), Action: ActionInstall, Module: "kasse", State: JobFailed, Code: "failed",
		StartedAt: fixedTime(), FinishedAt: ptr(fixedTime())}}}
	a := &fakeAudit{}
	h := newTestHandler(t, Options{Supervisor: sup, Audit: a})
	rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/install", installBody)
	var res struct{ Job struct{ ID string } }
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	finished := func() []audit.Entry {
		var out []audit.Entry
		for _, e := range a.all() {
			if e.Action == ActionJobFinished {
				out = append(out, e)
			}
		}
		return out
	}

	// Running: nothing to record. A job of someone else (CLI, other core) never.
	if rec = do(t, h, "admin", http.MethodGet, JobsPath, ""); rec.Code != http.StatusOK || len(finished()) != 0 {
		t.Fatalf("%d %s %+v", rec.Code, rec.Body, finished())
	}
	var list struct{ Jobs []map[string]any }
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Jobs) != 2 || list.Jobs[0]["state"] != JobRunning || list.Jobs[1]["code"] != "failed" {
		t.Fatalf("jobs: %s", rec.Body)
	}

	sup.finish(res.Job.ID, JobFailed, "pull_failed")
	// The audit log fails once: the end is recorded on the next request.
	a.mu.Lock()
	a.err = errors.New("database is locked")
	a.mu.Unlock()
	do(t, h, "admin", http.MethodGet, JobsPath, "")
	a.mu.Lock()
	a.err = nil
	a.mu.Unlock()

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if rec := do(t, h, "admin", http.MethodGet, JobsPath, ""); rec.Code != http.StatusOK {
				t.Errorf("%d %s", rec.Code, rec.Body)
			}
		})
	}
	wg.Wait()
	do(t, h, "admin", http.MethodGet, JobsPath, "")
	f := finished()
	if len(f) != 1 {
		t.Fatalf("job_finished %d times: %+v", len(f), f)
	}
	if _, ok := f[0].Details["requested_by"]; ok || f[0].Actor != (audit.Actor{Type: audit.ActorUser, ID: "a"}) || f[0].Details["reported_by"] != "system" ||
		f[0].Target != (audit.Target{Type: "module", ID: "imkerei"}) ||
		f[0].Details["result"] != JobFailed || f[0].Details["code"] != "pull_failed" || f[0].Details["job"] != res.Job.ID {
		t.Fatalf("entry: %+v", f[0])
	}

	sup.jobsErr = ErrStatus
	if rec = do(t, h, "admin", http.MethodGet, JobsPath, ""); rec.Code != http.StatusServiceUnavailable || errorCode(t, rec) != "supervisor_unavailable" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

// cancelingSup gives up the request, as a client that closes its tab,
// while the supervisor accepts the job.
type cancelingSup struct {
	*fakeSup
	cancel context.CancelFunc
	ctxErr error
}

func (s *cancelingSup) StartJob(ctx context.Context, in JobRequest) (Job, error) {
	s.cancel()
	s.ctxErr = ctx.Err()
	return s.fakeSup.StartJob(ctx, in)
}

// ctxAudit records the state of the context of each action.
type ctxAudit struct {
	*fakeAudit
	ctxErrs map[string]error
}

func (a *ctxAudit) Append(ctx context.Context, e audit.Entry) (int64, error) {
	a.mu.Lock()
	a.ctxErrs[e.Action] = ctx.Err()
	a.mu.Unlock()
	return a.fakeAudit.Append(ctx, e)
}

// A closed tab leaves no job without its entries: from StartJob on, the
// core does not use the context of the request any more.
func TestManageStartOutlivesRequest(t *testing.T) {
	inner, prov, _, _ := provisionSetup(t)
	sup := &cancelingSup{fakeSup: inner}
	a := &ctxAudit{fakeAudit: &fakeAudit{}, ctxErrs: map[string]error{}}
	h := newTestHandler(t, Options{Supervisor: sup, Provisioner: prov, Audit: a})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sup.cancel = cancel
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, Prefix+"/imkerei/install", strings.NewReader(installBody))
	req.Header.Set("X-Test", "admin")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted || ctx.Err() == nil {
		t.Fatalf("%d %s, request context %v", rec.Code, rec.Body, ctx.Err())
	}
	if sup.ctxErr != nil {
		t.Fatalf("StartJob ran with a canceled context: %v", sup.ctxErr)
	}
	if err, ok := a.ctxErrs[ActionJobStarted]; !ok || err != nil {
		t.Fatalf("job_started: recorded %t, context %v", ok, err)
	}
	if got := prov.list(); !strings.Contains(got, "register imkerei") {
		t.Fatalf("calls: %s", got)
	}

	sup.finish(inner.jobs[0].ID, JobSucceeded, "")
	for range 2 {
		do(t, h, "admin", http.MethodGet, JobsPath, "")
	}
	n := 0
	for _, e := range a.all() {
		if e.Action == ActionJobFinished {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("job_finished %d times: %+v", n, a.all())
	}
}

// Only a remove with purge that succeeded tells Purged, once, with the
// time it finished, but never a time before the core took the job (and
// dropped the route): otherwise erasure_kept_modules would keep the module.
func TestManagePurged(t *testing.T) {
	future := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	for _, tc := range []struct {
		name, body, state string
		finished          *time.Time // nil: 2026-10-26T09:01:00Z, before the job was taken
		want              bool
	}{
		{"purge succeeded", `{"purge":true,"confirm":"imkerei"}`, JobSucceeded, &future, true},
		{"purge succeeded before the job was taken", `{"purge":true,"confirm":"imkerei"}`, JobSucceeded, nil, true},
		{"purge failed", `{"purge":true,"confirm":"imkerei"}`, JobFailed, nil, false},
		{"data kept", `{"purge":false}`, JobSucceeded, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sup := &fakeSup{}
			var mu sync.Mutex
			var got []time.Time
			h := newTestHandler(t, Options{Supervisor: sup, Audit: &fakeAudit{}, Purged: func(_ context.Context, id string, finished time.Time) error {
				mu.Lock()
				defer mu.Unlock()
				if id != "imkerei" {
					t.Errorf("Purged(%q)", id)
				}
				got = append(got, finished)
				return nil
			}})
			taken := time.Now()
			rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/remove", tc.body)
			var res struct{ Job struct{ ID string } }
			if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != http.StatusAccepted {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			do(t, h, "admin", http.MethodGet, JobsPath, "")
			code := ""
			if tc.state == JobFailed {
				code = "failed"
			}
			sup.finish(res.Job.ID, tc.state, code)
			if tc.finished != nil {
				sup.mu.Lock()
				for i := range sup.jobs {
					sup.jobs[i].FinishedAt = tc.finished
				}
				sup.mu.Unlock()
			}
			do(t, h, "admin", http.MethodGet, JobsPath, "")
			do(t, h, "admin", http.MethodGet, JobsPath, "")
			mu.Lock()
			defer mu.Unlock()
			if !tc.want {
				if len(got) != 0 {
					t.Fatalf("Purged calls = %v", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("Purged calls = %v", got)
			}
			if tc.finished != nil {
				if !got[0].Equal(*tc.finished) {
					t.Fatalf("Purged at %v, want %v", got[0], *tc.finished)
				}
			} else if got[0].Before(taken) || got[0].After(time.Now()) {
				t.Fatalf("Purged at %v, want the time the job was taken (after %v)", got[0], taken)
			}
		})
	}
}

// A body that names another manifest or version than the catalog has now
// gives 409 catalog_differs before Prepare and before the supervisor.
func TestManageBindsToCatalog(t *testing.T) {
	other := `{"version":"2026.10.0","manifest_sha256":"` + testSHA + `","publisher":"vereinos"}`
	newer := `{"version":"2026.11.0","manifest_sha256":"` + ManifestSHA256([]byte(testManifest)) + `","publisher":"vereinos"}`
	for _, path := range []string{Prefix + "/imkerei/install", Prefix + "/imkerei/update"} {
		for _, body := range []string{other, newer} {
			sup, prov, aud, h := provisionSetup(t)
			rec := do(t, h, "admin", http.MethodPost, path, body)
			if rec.Code != http.StatusConflict || errorCode(t, rec) != "catalog_differs" {
				t.Fatalf("%s %s: %d %s", path, body, rec.Code, rec.Body)
			}
			if prov.list() != "" || len(sup.started) != 0 {
				t.Fatalf("%s: calls %q, jobs %+v", path, prov.list(), sup.started)
			}
			if es := aud.all(); len(es) != 1 || !strings.HasSuffix(es[0].Action, "_requested") {
				t.Fatalf("audit %+v", es)
			}
		}
	}
	// Not in the catalog any more.
	sup, _, _, h := provisionSetup(t)
	sup.manifests = map[string]string{}
	if rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/update", installBody); rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_in_catalog" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

// An update asks the supervisor for exactly the version and manifest of
// the request, records who asked, and its end; the core sets up nothing.
func TestManageUpdate(t *testing.T) {
	sup, prov, aud, h := provisionSetup(t)
	sup.mods = []Status{{ID: "imkerei", Version: "2026.9.0", State: StateRunning}}
	// The publisher the page showed goes on to the supervisor, which
	// checks it; the core only checks its shape.
	body := strings.Replace(installBody, `"publisher":"vereinos"`, `"publisher":"acme"`, 1)
	rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/update", body)
	var res struct{ Job map[string]any }
	if rec.Code != http.StatusAccepted || json.Unmarshal(rec.Body.Bytes(), &res) != nil || res.Job["action"] != ActionUpdate {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	sha := ManifestSHA256([]byte(testManifest))
	if got := sup.started[0]; !reflect.DeepEqual(got, JobRequest{Action: ActionUpdate, Module: "imkerei", Version: "2026.10.0", ManifestSHA256: sha, Publisher: "acme"}) {
		t.Fatalf("request: %+v", got)
	}
	if prov.list() != "" {
		t.Fatalf("provisioner: %s", prov.list())
	}
	admin := audit.Actor{Type: audit.ActorUser, ID: "a"}
	target := audit.Target{Type: "module", ID: "imkerei"}
	e := aud.all()
	if len(e) != 2 || e[0].Action != ActionUpdateRequested || e[0].Actor != admin || e[0].Target != target ||
		!reflect.DeepEqual(e[0].Details, map[string]string{"via": ViaWeb, "version": "2026.10.0", "manifest_sha256": sha, "publisher": "acme", "consent": ""}) {
		t.Fatalf("requested: %+v", e)
	}
	if e[1].Action != ActionJobStarted || e[1].Details["action"] != ActionUpdate || e[1].Details["job"] != res.Job["id"] || e[1].Details["request"] != "1" {
		t.Fatalf("started: %+v", e)
	}
	sup.finish(sup.jobs[0].ID, JobFailed, "consent_required")
	do(t, h, "admin", http.MethodGet, JobsPath, "")
	e = aud.all()
	if len(e) != 3 || e[2].Action != ActionJobFinished || e[2].Actor != admin || e[2].Details["code"] != "consent_required" ||
		e[2].Details["result"] != JobFailed || e[2].Details["action"] != ActionUpdate {
		t.Fatalf("finished: %+v", e)
	}
	// A failed update leaves sign-in and address alone.
	if prov.list() != "" {
		t.Fatalf("provisioner: %s", prov.list())
	}
}
