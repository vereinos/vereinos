package modules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
)

const testManifest = `{"id":"imkerei","version":"2026.10.0","name":{"en":"Beekeeping"},"image":"ghcr.io/vereinos/vereinos-imkerei",
	"ingress":{"port":3000,"path":"/"},"permissions":[],"provides":{"rights":[]},"database":"sqlite",
	"resources":{"memory_mb":64,"cpu":0.5},"egress":false}`

// installBody is the body of an install or update of imkerei as the
// catalog of fakeSup shows it.
var installBody = `{"version":"2026.10.0","manifest_sha256":"` + ManifestSHA256([]byte(testManifest)) + `","publisher":"vereinos"}`

func TestClientCatalogManifest(t *testing.T) {
	logger, _ := newLogger()
	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"ok":             {200, `{"manifest":` + testManifest + `}`, nil},
		"not in catalog": {404, `{"error":"not_in_catalog"}`, ErrNotInCatalog},
		"other 404":      {404, `{"error":"not_found"}`, ErrStatus},
		"other module":   {200, `{"manifest":` + strings.ReplaceAll(testManifest, `"imkerei"`, `"kasse"`) + `}`, ErrInvalid},
		"invalid":        {200, `{"manifest":{"id":"imkerei"}}`, ErrInvalid},
		"no manifest":    {200, `{}`, ErrInvalid},
		"no JSON":        {200, `manifest`, ErrInvalid},
		"too large":      {200, `{"manifest":"` + strings.Repeat("a", maxManifest) + `"}`, ErrInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/catalog/imkerei": fixed(tc.status, tc.body)})), logger)
			m, raw, err := c.CatalogManifest(context.Background(), "imkerei")
			if !errors.Is(err, tc.want) || (tc.want == nil && (m == nil || m.ID != "imkerei" || m.Ingress == nil)) {
				t.Fatalf("%+v %v, want %v", m, err, tc.want)
			}
			// The bytes as they came, not reformatted.
			if tc.want == nil && string(raw) != testManifest {
				t.Fatalf("raw %s", raw)
			}
		})
	}
	c := NewClient(fakeSupervisor(t, route(nil)), logger)
	if _, _, err := c.CatalogManifest(context.Background(), "../etc"); !errors.Is(err, ErrNotInCatalog) {
		t.Fatalf("invalid ID: %v", err)
	}
}

func TestClientStartJobSignIn(t *testing.T) {
	var got []map[string]any
	logger, logs := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"POST /v1/jobs": func(body []byte) (int, string) {
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		got = append(got, m)
		return 202, `{"job":` + fmt.Sprintf(runningJob, m["action"], m["module"], false) + `}`
	}})), logger)
	s := &SignIn{ModuleURL: "https://imkerei-k7m2qx9a.verein.example", Issuer: "https://verein.example", ClientSecret: strings.Repeat("s", 43)}
	if _, err := c.StartJob(context.Background(), JobRequest{Action: ActionInstall, Module: "imkerei", SignIn: s}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.StartJob(context.Background(), JobRequest{Action: ActionRemove, Module: "imkerei", SignIn: s}); err != nil {
		t.Fatal(err)
	}
	if got[0]["module_url"] != s.ModuleURL || got[0]["issuer"] != s.Issuer || got[0]["client_secret"] != s.ClientSecret {
		t.Fatalf("install: %v", got[0])
	}
	if _, ok := got[1]["client_secret"]; ok {
		t.Fatalf("remove carries sign-in: %v", got[1])
	}
	if strings.Contains(logs.String(), s.ClientSecret) {
		t.Fatal("log holds the secret")
	}
}

// fakeProvisioner records the calls of the handler.
type fakeProvisioner struct {
	mu        sync.Mutex
	calls     []string
	signIn    *SignIn
	prepErr   error
	regErr    error
	byActors  []audit.Actor
	details   []map[string]string
	unregErrs error
	updated   []*manifest.Manifest
	updateErr error
}

func (p *fakeProvisioner) add(call string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, call)
}

func (p *fakeProvisioner) Prepare(_ context.Context, m *manifest.Manifest) (*SignIn, error) {
	p.add("prepare " + m.ID)
	return p.signIn, p.prepErr
}

func (p *fakeProvisioner) Register(_ context.Context, by audit.Actor, m *manifest.Manifest, s SignIn) error {
	p.add("register " + m.ID + " " + s.ModuleURL)
	p.mu.Lock()
	p.byActors = append(p.byActors, by)
	p.mu.Unlock()
	return p.regErr
}

func (p *fakeProvisioner) Abort(_ context.Context, id string) error {
	p.add("abort " + id)
	return nil
}

func (p *fakeProvisioner) Unregister(_ context.Context, by audit.Actor, id string, details map[string]string) error {
	p.add("unregister " + id)
	p.mu.Lock()
	p.byActors = append(p.byActors, by)
	p.details = append(p.details, details)
	p.mu.Unlock()
	return p.unregErrs
}

func (p *fakeProvisioner) UpdateManifest(_ context.Context, by audit.Actor, m *manifest.Manifest) error {
	p.add("update " + m.ID + " " + m.Version)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.byActors = append(p.byActors, by)
	p.updated = append(p.updated, m)
	return p.updateErr
}

func (p *fakeProvisioner) list() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return strings.Join(p.calls, "; ")
}

func provisionSetup(t *testing.T) (*fakeSup, *fakeProvisioner, *fakeAudit, http.Handler) {
	sup := &fakeSup{manifests: map[string]string{"imkerei": testManifest}}
	prov := &fakeProvisioner{signIn: &SignIn{ModuleURL: "https://imkerei-k7m2qx9a.verein.example", Issuer: "https://verein.example",
		ClientSecret: strings.Repeat("s", 43)}}
	aud := &fakeAudit{}
	return sup, prov, aud, newTestHandler(t, Options{Supervisor: sup, Provisioner: prov, Audit: aud})
}

func TestManageInstallProvisions(t *testing.T) {
	sup, prov, aud, h := provisionSetup(t)
	rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/install", installBody)
	if rec.Code != http.StatusAccepted || strings.Contains(rec.Body.String(), "sign_in_failed") || strings.Contains(rec.Body.String(), "sss") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if got := prov.list(); got != "prepare imkerei; register imkerei https://imkerei-k7m2qx9a.verein.example" {
		t.Fatalf("calls: %s", got)
	}
	if sup.started[0].SignIn != prov.signIn || prov.byActors[0] != (audit.Actor{Type: audit.ActorUser, ID: "a"}) {
		t.Fatalf("job %+v, actor %+v", sup.started[0], prov.byActors)
	}
	// Register comes after job_started.
	if es := aud.all(); len(es) != 2 || es[1].Action != ActionJobStarted {
		t.Fatalf("audit: %+v", es)
	}

	// Remove takes client and address away, recorded as the account.
	if rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/remove", `{"purge":false}`); rec.Code != http.StatusAccepted {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	if got := prov.list(); !strings.HasSuffix(got, "; unregister imkerei") || prov.details[0] != nil || prov.byActors[1].ID != "a" {
		t.Fatalf("calls: %s %+v", got, prov.details)
	}
}

func TestManageInstallProvisionFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		setup  func(*fakeSup, *fakeProvisioner)
		status int
		code   string
		calls  string
		jobs   int
	}{
		"busy": {func(s *fakeSup, _ *fakeProvisioner) { s.startErr = ErrBusy }, http.StatusConflict, "busy",
			"prepare imkerei; abort imkerei", 1},
		"supervisor gone": {func(s *fakeSup, _ *fakeProvisioner) { s.startErr = ErrUnreachable }, http.StatusServiceUnavailable, "supervisor_unavailable",
			"prepare imkerei; abort imkerei", 1},
		"not in catalog": {func(s *fakeSup, _ *fakeProvisioner) { s.manifests = map[string]string{} }, http.StatusNotFound, "not_in_catalog", "", 0},
		"manifest unreadable": {func(s *fakeSup, _ *fakeProvisioner) { s.manifestErr = ErrInvalid }, http.StatusServiceUnavailable,
			"supervisor_unavailable", "", 0},
		"prepare fails": {func(_ *fakeSup, p *fakeProvisioner) { p.prepErr = errors.New("database locked") }, http.StatusInternalServerError,
			"internal", "prepare imkerei; abort imkerei", 0},
	} {
		t.Run(name, func(t *testing.T) {
			sup, prov, _, h := provisionSetup(t)
			tc.setup(sup, prov)
			rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/install", installBody)
			if rec.Code != tc.status || errorCode(t, rec) != tc.code {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if got := prov.list(); got != tc.calls || len(sup.started) != tc.jobs {
				t.Fatalf("calls %q, jobs %d", got, len(sup.started))
			}
		})
	}
	t.Run("no sign-in", func(t *testing.T) {
		sup, prov, _, h := provisionSetup(t)
		prov.signIn = nil
		if rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/install", installBody); rec.Code != http.StatusAccepted {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		if got := prov.list(); got != "prepare imkerei" || sup.started[0].SignIn != nil {
			t.Fatalf("calls %q, job %+v", got, sup.started[0])
		}
	})
	t.Run("register fails", func(t *testing.T) {
		_, prov, _, h := provisionSetup(t)
		prov.regErr = errors.New("database locked")
		rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/install", installBody)
		var res struct {
			Job          map[string]any
			SignInFailed bool `json:"sign_in_failed"`
		}
		if rec.Code != http.StatusAccepted || json.Unmarshal(rec.Body.Bytes(), &res) != nil || !res.SignInFailed || res.Job["id"] == nil {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		if got := prov.list(); !strings.HasSuffix(got, "; abort imkerei") {
			t.Fatalf("calls %q", got)
		}
	})
}

// A failed install of a module the supervisor does not run: client and
// address go, once, recorded for the account, reported by the system. So do
// they when the job gave a module the supervisor still runs a new secret:
// the core cannot tell whether the module has it.
func TestManageFailedInstallCleansUp(t *testing.T) {
	installed := func(s *fakeSup, _ *fakeProvisioner) { s.mods = []Status{{ID: "imkerei"}} }
	for name, tc := range map[string]struct {
		setup func(*fakeSup, *fakeProvisioner)
		state string
		want  bool
	}{
		"not installed":                    {func(*fakeSup, *fakeProvisioner) {}, JobFailed, true},
		"installed before, new secret":     {installed, JobFailed, true},
		"supervisor unknown, new secret":   {func(s *fakeSup, _ *fakeProvisioner) { s.err = ErrUnreachable }, JobFailed, true},
		"installed before, no sign-in":     {func(s *fakeSup, p *fakeProvisioner) { installed(s, p); p.signIn = nil }, JobFailed, false},
		"installed before, register fails": {func(s *fakeSup, p *fakeProvisioner) { installed(s, p); p.regErr = errors.New("locked") }, JobFailed, false},
		"supervisor unknown, no sign-in":   {func(s *fakeSup, p *fakeProvisioner) { s.err = ErrUnreachable; p.signIn = nil }, JobFailed, false},
		"not installed, no sign-in":        {func(_ *fakeSup, p *fakeProvisioner) { p.signIn = nil }, JobFailed, true},
		"install succeeded":                {func(*fakeSup, *fakeProvisioner) {}, JobSucceeded, false},
		"other module failed":              {func(s *fakeSup, _ *fakeProvisioner) { s.mods = []Status{{ID: "kasse"}} }, JobFailed, true},
	} {
		t.Run(name, func(t *testing.T) {
			sup, prov, aud, h := provisionSetup(t)
			tc.setup(sup, prov)
			do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/install", installBody)
			code := ""
			if tc.state == JobFailed {
				code = "pull_failed"
			}
			sup.finish(sup.jobs[0].ID, tc.state, code)
			for range 3 {
				do(t, h, "admin", http.MethodGet, JobsPath, "")
			}
			n := strings.Count(prov.list(), "unregister imkerei")
			if (n == 1) != tc.want || n > 1 {
				t.Fatalf("unregister %d times: %s", n, prov.list())
			}
			if tc.want && (prov.byActors[len(prov.byActors)-1] != (audit.Actor{Type: audit.ActorUser, ID: "a"}) ||
				!maps.Equal(prov.details[0], map[string]string{"job": sup.jobs[0].ID, "reported_by": "system"})) {
				t.Fatalf("actor %+v, details %+v", prov.byActors, prov.details)
			}
			if es := aud.all(); es[len(es)-1].Action != ActionJobFinished {
				t.Fatalf("audit: %+v", es)
			}
		})
	}
}

// Job 1 (install, new secret) fails without anybody looking; then the
// supervisor accepts job 2 for the same module. Job 1 has ended before
// job 2 began: its end is recorded, but cleaning up after it would take
// away what job 2 set up. A job of another module does not supersede it.
func TestManageNewerJobSupersedesCleanUp(t *testing.T) {
	jobFinished := func(aud *fakeAudit, id string) int {
		n := 0
		for _, e := range aud.all() {
			if e.Action == ActionJobFinished && e.Details["job"] == id {
				n++
			}
		}
		return n
	}
	for name, tc := range map[string]struct {
		second  func(t *testing.T, h http.Handler)
		cleanUp bool
	}{
		"same module": {func(t *testing.T, h http.Handler) {
			if rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/install", installBody); rec.Code != http.StatusAccepted {
				t.Fatalf("job 2: %d %s", rec.Code, rec.Body)
			}
		}, false},
		"other module": {func(t *testing.T, h http.Handler) {
			if rec := do(t, h, "admin", http.MethodPost, Prefix+"/kasse/remove", `{"purge":false}`); rec.Code != http.StatusAccepted {
				t.Fatalf("job 2: %d %s", rec.Code, rec.Body)
			}
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			sup, prov, aud, h := provisionSetup(t)
			if rec := do(t, h, "admin", http.MethodPost, Prefix+"/imkerei/install", installBody); rec.Code != http.StatusAccepted {
				t.Fatalf("job 1: %d %s", rec.Code, rec.Body)
			}
			first := sup.jobs[0].ID
			sup.finish(first, JobFailed, "pull_failed")
			tc.second(t, h)

			rec := do(t, h, "admin", http.MethodGet, JobsPath, "")
			var list struct{ Jobs []map[string]any }
			if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Jobs) != 2 ||
				list.Jobs[1]["id"] != first || list.Jobs[1]["state"] != JobFailed {
				t.Fatalf("jobs: %s", rec.Body)
			}
			if n := jobFinished(aud, first); n != 1 {
				t.Fatalf("job_finished for job 1: %d", n)
			}
			if got := strings.Contains(prov.list(), "unregister imkerei"); got != tc.cleanUp {
				t.Fatalf("calls: %s", prov.list())
			}
		})
	}
}
