package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/backup"
)

func (s served) post(t *testing.T, path, body string) (int, []byte) {
	t.Helper()
	resp, err := s.client.Post("http://supervisor"+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, out
}

// startJob posts body and expects 202 with a running job.
func (s served) startJob(t *testing.T, body string) Job {
	t.Helper()
	code, out := s.post(t, JobsPath, body)
	if code != http.StatusAccepted {
		t.Fatalf("POST %s: %d %s", body, code, out)
	}
	var res struct{ Job Job }
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatal(err)
	}
	j := res.Job
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(j.ID) || j.State != JobRunning || j.Code != "" || j.FinishedAt != nil || j.StartedAt.IsZero() {
		t.Fatalf("new job: %+v", j)
	}
	return j
}

func (s served) jobs(t *testing.T) ([]Job, string) {
	t.Helper()
	code, h, body := s.do(t, http.MethodGet, JobsPath)
	if code != http.StatusOK || h.Get("Cache-Control") != "no-store" {
		t.Fatalf("GET jobs: %d %s", code, body)
	}
	var res struct{ Jobs []Job }
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&res); err != nil {
		t.Fatalf("jobs: %v: %s", err, body)
	}
	return res.Jobs, string(body)
}

// waitJob waits until job id is no longer running and returns it with the
// raw answer of GET /v1/jobs.
func (s served) waitJob(t *testing.T, id string) (Job, string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		jobs, raw := s.jobs(t)
		for _, j := range jobs {
			if j.ID == id && j.State != JobRunning {
				return j, raw
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %s still running: %s", id, raw)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (s served) catalog(t *testing.T) []CatalogModule {
	t.Helper()
	code, _, body := s.do(t, http.MethodGet, CatalogPath)
	if code != http.StatusOK {
		t.Fatalf("GET catalog: %d %s", code, body)
	}
	// The image only by name: never a digest or a path.
	if bytes.Contains(body, []byte("sha256:")) || bytes.Contains(body, []byte("@")) || bytes.Contains(body, []byte("module.json")) {
		t.Fatalf("catalog shows a digest or path: %s", body)
	}
	var res struct {
		Modules []CatalogModule
		TooNew  []TooNewModule `json:"too_new"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&res); err != nil {
		t.Fatalf("catalog: %v: %s", err, body)
	}
	return res.Modules
}

// bind adds version, manifest_sha256 and publisher of the module's catalog entry, as
// GET /v1/catalog tells them, to an install or update request; other
// requests and modules the catalog lacks stay as they are.
func (s served) bind(t *testing.T, body string) string {
	t.Helper()
	var req map[string]any
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatalf("bind %s: %v", body, err)
	}
	if req["action"] != ActionInstall && req["action"] != ActionUpdate {
		return body
	}
	for _, m := range s.catalog(t) {
		if m.ID == req["module"] {
			req["version"], req["manifest_sha256"], req["publisher"] = m.Version, m.ManifestSHA256, m.Publisher
		}
	}
	out, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// serveWithCatalog runs serve on an empty state directory with a catalog
// holding the imkerei module (sqlite).
func serveWithCatalog(t *testing.T, d *fakeDocker, extra ...string) (served, string) {
	t.Helper()
	dir := filepath.Join(privateDir(t), "state")
	args := append([]string{"--catalog", pinnedCatalogDir(t, imkerei(t))}, extra...)
	return startServe(t, d, dir, newClock().now, args...), dir
}

func TestServeJobInstallAndRemove(t *testing.T) {
	d := newFake()
	s, dir := serveWithCatalog(t, d)
	if mods := s.modules(t); len(mods) != 0 {
		t.Fatalf("modules before: %+v", mods)
	}
	if c := s.catalog(t); len(c) != 1 || c[0].ID != "imkerei" || c[0].Installed {
		t.Fatalf("catalog: %+v", c)
	}

	j := s.startJob(t, s.bind(t, `{"action":"install","module":"imkerei"}`))
	if j.Action != ActionInstall || j.Module != "imkerei" || j.Purge {
		t.Fatalf("job: %+v", j)
	}
	done, _ := s.waitJob(t, j.ID)
	if done.State != JobSucceeded || done.Code != "" || done.FinishedAt == nil {
		t.Fatalf("install: %+v", done)
	}
	if _, err := os.Stat(filepath.Join(dir, "modules", "imkerei", "state.json")); err != nil {
		t.Fatalf("state.json: %v", err)
	}
	// The catalog said nothing about pulls: the operator decides.
	if len(d.pulls) != 1 || d.ups != 1 {
		t.Fatalf("pulls %v, ups %d", d.pulls, d.ups)
	}
	if c := s.catalog(t); !c[0].Installed {
		t.Fatalf("catalog after install: %+v", c)
	}
	// The cached state (empty, same clock) was dropped.
	if mods := s.modules(t); len(mods) != 1 || mods[0].ID != "imkerei" || mods[0].State != "running" {
		t.Fatalf("modules after install: %+v", mods)
	}
	assertNoLock(t, dir)

	// remove keeps the data volume.
	j = s.startJob(t, `{"action":"remove","module":"imkerei","purge":false}`)
	if done, _ = s.waitJob(t, j.ID); done.State != JobSucceeded {
		t.Fatalf("remove: %+v", done)
	}
	if slices.ContainsFunc(d.calls, func(c string) bool { return strings.HasPrefix(c, "volume rm") }) {
		t.Fatalf("remove without purge deleted a volume: %v", d.calls)
	}
	if exists(filepath.Join(dir, "modules", "imkerei")) {
		t.Fatal("module directory left")
	}
	if mods := s.modules(t); len(mods) != 0 {
		t.Fatalf("modules after remove: %+v", mods)
	}

	// With purge and the right confirmation the data goes too.
	j = s.startJob(t, `{"action":"remove","module":"imkerei","purge":true,"confirm":"imkerei"}`)
	if done, _ = s.waitJob(t, j.ID); done.State != JobSucceeded || !done.Purge {
		t.Fatalf("purge: %+v", done)
	}
	if !slices.Contains(d.calls, "volume rm "+Volume("imkerei")) {
		t.Fatalf("purge kept the volume: %v", d.calls)
	}

	jobs, _ := s.jobs(t)
	if len(jobs) != 3 || jobs[0].ID != j.ID || jobs[2].Action != ActionInstall {
		t.Fatalf("jobs, newest first: %+v", jobs)
	}
	res := s.stop()
	for _, want := range []string{"job started", "job succeeded", "module=imkerei", "purge=true"} {
		if !strings.Contains(res.stderr, want) {
			t.Errorf("log lacks %q", want)
		}
	}
	// The core removes the client itself after a job; no hint to do it.
	if strings.Contains(res.stderr, "oidc-client remove") {
		t.Errorf("log tells to remove the client: %s", res.stderr)
	}
}

func TestServeJobRefused(t *testing.T) {
	d := newFake()
	s, _ := serveWithCatalog(t, d)
	c := s.catalog(t)[0]
	hash, otherHash := c.ManifestSHA256, strings.Repeat("0", 64)
	bound := func(action, module, version, sha string) string {
		return `{"action":"` + action + `","module":"` + module + `","version":"` + version + `","manifest_sha256":"` + sha + `","publisher":"vereinos"}`
	}
	// withPublisher replaces the publisher of a bound body.
	withPublisher := func(body, p string) string {
		return strings.Replace(body, `"publisher":"vereinos"`, p, 1)
	}
	for _, tc := range []struct {
		name, body string
		status     int
		code       string
	}{
		{"not in catalog", bound("install", "kasse", c.Version, hash), http.StatusNotFound, "not_in_catalog"},
		{"manifest in the body", s.bind(t, `{"action":"install","module":"imkerei","manifest":{"image":"evil"}}`), http.StatusBadRequest, "invalid_request"},
		{"image in the body", s.bind(t, `{"action":"install","module":"imkerei","image":"evil/x"}`), http.StatusBadRequest, "invalid_request"},
		{"purge for install", s.bind(t, `{"action":"install","module":"imkerei","purge":false}`), http.StatusBadRequest, "invalid_request"},
		{"confirm for install", s.bind(t, `{"action":"install","module":"imkerei","confirm":"imkerei"}`), http.StatusBadRequest, "invalid_request"},
		// Install and update name the catalog entry they were shown.
		{"install without version and hash", `{"action":"install","module":"imkerei"}`, http.StatusBadRequest, "invalid_request"},
		{"install without hash", `{"action":"install","module":"imkerei","version":"` + c.Version + `","publisher":"vereinos"}`, http.StatusBadRequest, "invalid_request"},
		{"install without version", `{"action":"install","module":"imkerei","manifest_sha256":"` + hash + `"}`, http.StatusBadRequest, "invalid_request"},
		{"install with a hash in capitals", bound("install", "imkerei", c.Version, strings.ToUpper(hash)), http.StatusBadRequest, "invalid_request"},
		{"install with a tag as version", bound("install", "imkerei", "latest", hash), http.StatusBadRequest, "invalid_request"},
		{"install with another hash", bound("install", "imkerei", c.Version, otherHash), http.StatusConflict, "catalog_differs"},
		{"install with another version", bound("install", "imkerei", "2026.9.0", hash), http.StatusConflict, "catalog_differs"},
		{"install without publisher", `{"action":"install","module":"imkerei","version":"` + c.Version + `","manifest_sha256":"` + hash + `"}`, http.StatusBadRequest, "invalid_request"},
		{"install with publisher null", withPublisher(bound("install", "imkerei", c.Version, hash), `"publisher":null`), http.StatusBadRequest, "invalid_request"},
		{"install with an invalid publisher", withPublisher(bound("install", "imkerei", c.Version, hash), `"publisher":"Acme"`), http.StatusBadRequest, "invalid_request"},
		{"install with publisher vereinos-x", withPublisher(bound("install", "imkerei", c.Version, hash), `"publisher":"vereinos-x"`), http.StatusBadRequest, "invalid_request"},
		{"install with a path as publisher", withPublisher(bound("install", "imkerei", c.Version, hash), `"publisher":"../acme"`), http.StatusBadRequest, "invalid_request"},
		{"install with another publisher", withPublisher(bound("install", "imkerei", c.Version, hash), `"publisher":"acme"`), http.StatusConflict, "catalog_differs"},
		{"update without publisher", `{"action":"update","module":"imkerei","version":"` + c.Version + `","manifest_sha256":"` + hash + `"}`, http.StatusBadRequest, "invalid_request"},
		{"update with an invalid publisher", withPublisher(bound("update", "imkerei", c.Version, hash), `"publisher":""`), http.StatusBadRequest, "invalid_request"},
		{"update with another publisher", withPublisher(bound("update", "imkerei", c.Version, hash), `"publisher":"acme"`), http.StatusConflict, "catalog_differs"},
		{"publisher for start", `{"action":"start","module":"imkerei","publisher":"vereinos"}`, http.StatusBadRequest, "invalid_request"},
		{"publisher for remove", `{"action":"remove","module":"imkerei","purge":false,"publisher":"vereinos"}`, http.StatusBadRequest, "invalid_request"},
		{"publisher for backup", `{"action":"backup","module":"imkerei","publisher":"vereinos"}`, http.StatusBadRequest, "invalid_request"},
		{"publisher for transport", `{"action":"transport","updates":[{"module":"imkerei","version":"2026.11.0"}],"publisher":"vereinos"}`, http.StatusBadRequest, "invalid_request"},
		{"update without version and hash", `{"action":"update","module":"imkerei"}`, http.StatusBadRequest, "invalid_request"},
		{"update without hash", `{"action":"update","module":"imkerei","version":"` + c.Version + `"}`, http.StatusBadRequest, "invalid_request"},
		{"update with another hash", bound("update", "imkerei", c.Version, otherHash), http.StatusConflict, "catalog_differs"},
		{"update with another version", bound("update", "imkerei", "2026.11.0", hash), http.StatusConflict, "catalog_differs"},
		{"update not in catalog", bound("update", "kasse", c.Version, hash), http.StatusNotFound, "not_in_catalog"},
		{"update of an invalid module", bound("update", "../etc", c.Version, hash), http.StatusBadRequest, "invalid_module"},
		{"update with purge", s.bind(t, `{"action":"update","module":"imkerei","purge":false}`), http.StatusBadRequest, "invalid_request"},
		{"update with sign-in", s.bind(t, `{"action":"update","module":"imkerei","module_url":"https://x","issuer":"https://y","client_secret":"z"}`), http.StatusBadRequest, "invalid_request"},
		{"update with a relay port", s.bind(t, `{"action":"update","module":"imkerei","relay_port":20000}`), http.StatusBadRequest, "invalid_request"},
		{"version for remove", `{"action":"remove","module":"imkerei","purge":false,"version":"` + c.Version + `"}`, http.StatusBadRequest, "invalid_request"},
		{"hash for start", `{"action":"start","module":"imkerei","manifest_sha256":"` + hash + `"}`, http.StatusBadRequest, "invalid_request"},
		{"version for transport", `{"action":"transport","updates":[{"module":"imkerei","version":"2026.11.0"}],"version":"2026.11.0"}`, http.StatusBadRequest, "invalid_request"},
		{"purge with wrong confirm", `{"action":"remove","module":"imkerei","purge":true,"confirm":"imkere"}`, http.StatusBadRequest, "confirm_mismatch"},
		{"purge without confirm", `{"action":"remove","module":"imkerei","purge":true}`, http.StatusBadRequest, "confirm_mismatch"},
		{"purge missing", `{"action":"remove","module":"imkerei"}`, http.StatusBadRequest, "invalid_request"},
		{"confirm without purge", `{"action":"remove","module":"imkerei","confirm":"imkerei"}`, http.StatusBadRequest, "invalid_request"},
		{"unknown action", `{"action":"upgrade","module":"imkerei"}`, http.StatusBadRequest, "invalid_action"},
		{"backup of a module and all", `{"action":"backup","module":"imkerei","all":true}`, http.StatusBadRequest, "invalid_request"},
		{"backup of nothing", `{"action":"backup"}`, http.StatusBadRequest, "invalid_request"},
		{"backup, all false", `{"action":"backup","all":false}`, http.StatusBadRequest, "invalid_request"},
		{"all for stop", `{"action":"stop","all":true}`, http.StatusBadRequest, "invalid_request"},
		{"all for remove", `{"action":"remove","module":"imkerei","purge":false,"all":true}`, http.StatusBadRequest, "invalid_request"},
		{"purge for stop", `{"action":"stop","module":"imkerei","purge":false}`, http.StatusBadRequest, "invalid_request"},
		{"confirm for start", `{"action":"start","module":"imkerei","confirm":"imkerei"}`, http.StatusBadRequest, "invalid_request"},
		{"sign-in for backup", `{"action":"backup","module":"imkerei","module_url":"https://x","issuer":"https://y","client_secret":"z"}`, http.StatusBadRequest, "invalid_request"},
		{"relay port for start", `{"action":"start","module":"imkerei","relay_port":20000}`, http.StatusBadRequest, "invalid_request"},
		{"invalid module for stop", `{"action":"stop","module":"../etc"}`, http.StatusBadRequest, "invalid_module"},
		{"stop without module", `{"action":"stop"}`, http.StatusBadRequest, "invalid_request"},
		{"invalid module", `{"action":"remove","module":"../etc","purge":false}`, http.StatusBadRequest, "invalid_module"},
		{"reserved module", `{"action":"remove","module":"core","purge":false}`, http.StatusBadRequest, "invalid_module"},
		{"two objects", `{"action":"remove","module":"imkerei"}{}`, http.StatusBadRequest, "invalid_request"},
		{"no JSON", `action=install`, http.StatusBadRequest, "invalid_request"},
		{"too large", `{"action":"install","module":"imkerei","x":"` + strings.Repeat("a", 2100) + `"}`, http.StatusRequestEntityTooLarge, "too_large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, body := s.post(t, JobsPath, tc.body)
			var e struct{ Error string }
			if code != tc.status || json.Unmarshal(body, &e) != nil || e.Error != tc.code {
				t.Fatalf("%d %s, want %d %s", code, body, tc.status, tc.code)
			}
		})
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.calls) != 0 || len(d.pulls) != 0 || d.ups != 0 || len(d.objectCalls) != 0 {
		t.Fatalf("Docker was asked: calls %v, pulls %v, ups %d", d.calls, d.pulls, d.ups)
	}
	if jobs, _ := s.jobs(t); len(jobs) != 0 {
		t.Fatalf("jobs: %+v", jobs)
	}
}

// A request of the core's ingress that reached the supervisor socket (a
// visitor's host, X-Forwarded-*) never starts a job or reads anything.
func TestServeRefusesIngressRequests(t *testing.T) {
	d := newFake()
	s, _ := serveWithCatalog(t, d)
	body := `{"action":"remove","module":"imkerei","purge":true,"confirm":"imkerei"}`
	for _, tc := range []struct {
		name, method, host string
		header             map[string]string
	}{
		{"module host", http.MethodPost, "imkerei-a1b2c3d4.verein.example", nil},
		{"localhost", http.MethodPost, "localhost", nil},
		{"host with port", http.MethodPost, "supervisor:80", nil},
		{"forwarded proto", http.MethodPost, Host, map[string]string{"X-Forwarded-Proto": "https"}},
		{"forwarded host", http.MethodPost, Host, map[string]string{"X-Forwarded-Host": "imkerei-a1b2c3d4.verein.example"}},
		{"empty forwarded proto", http.MethodPost, Host, map[string]string{"X-Forwarded-Proto": ""}},
		{"read with module host", http.MethodGet, "imkerei-a1b2c3d4.verein.example", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := JobsPath
			if tc.method == http.MethodGet {
				path = ModulesPath
			}
			req, err := http.NewRequest(tc.method, "http://supervisor"+path, strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Host = tc.host
			for k, v := range tc.header {
				req.Header[k] = []string{v}
			}
			resp, err := s.client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			out, _ := io.ReadAll(resp.Body)
			var e struct{ Error string }
			if resp.StatusCode != http.StatusForbidden || json.Unmarshal(out, &e) != nil || e.Error != "not_for_supervisor" {
				t.Fatalf("%d %s", resp.StatusCode, out)
			}
		})
	}
	if jobs, _ := s.jobs(t); len(jobs) != 0 {
		t.Fatalf("jobs: %+v", jobs)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.calls) != 0 || d.ups != 0 || len(d.objectCalls) != 0 {
		t.Fatalf("Docker was asked: calls %v, ups %d", d.calls, d.ups)
	}
}

func TestServeOneJobAtATime(t *testing.T) {
	d := newFake()
	d.pullStarted, d.pullRelease = make(chan struct{}, 1), make(chan struct{})
	s, dir := serveWithCatalog(t, d)
	first := s.startJob(t, s.bind(t, `{"action":"install","module":"imkerei"}`))
	<-d.pullStarted
	if code, body := s.post(t, JobsPath, `{"action":"remove","module":"imkerei","purge":false}`); code != http.StatusConflict || !strings.Contains(string(body), `"busy"`) {
		t.Fatalf("second job: %d %s", code, body)
	}
	if jobs, _ := s.jobs(t); len(jobs) != 1 || jobs[0].State != JobRunning {
		t.Fatalf("jobs while running: %+v", jobs)
	}
	close(d.pullRelease)
	if j, _ := s.waitJob(t, first.ID); j.State != JobSucceeded {
		t.Fatalf("first job: %+v", j)
	}
	// Free again.
	j := s.startJob(t, `{"action":"remove","module":"imkerei","purge":false}`)
	s.waitJob(t, j.ID)

	// A CLI run holds the lock file: the job fails with locked.
	if err := os.WriteFile(filepath.Join(dir, "lock"), []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	j = s.startJob(t, s.bind(t, `{"action":"install","module":"imkerei"}`))
	if j, _ = s.waitJob(t, j.ID); j.State != JobFailed || j.Code != CodeLocked {
		t.Fatalf("locked: %+v", j)
	}
	if _, err := os.Stat(filepath.Join(dir, "lock")); err != nil {
		t.Fatalf("the job took the lock of another run: %v", err)
	}
}

func TestServeJobCodesHideErrors(t *testing.T) {
	const secret = "/run/user/1000/docker.sock"
	for _, tc := range []struct {
		name  string
		body  string
		setup func(*fakeDocker)
		code  string
	}{
		{"docker down", `{"action":"install","module":"imkerei"}`, func(d *fakeDocker) {
			d.infoErr = errors.New("docker info: Cannot connect to the Docker daemon at unix://" + secret)
		}, CodeDockerUnavailable},
		{"rootful", `{"action":"install","module":"imkerei"}`, func(d *fakeDocker) { d.info.SecurityOptions = nil }, CodeRootful},
		{"pull", `{"action":"install","module":"imkerei"}`, func(d *fakeDocker) {
			d.pullErr = errors.New("docker pull: open " + secret + ": permission denied")
		}, CodePullFailed},
		{"image not found", `{"action":"install","module":"imkerei"}`, func(d *fakeDocker) {
			d.pullErr = errors.New("Error response from daemon: manifest for " + secret + " not found: manifest unknown: manifest unknown")
		}, CodeImageNotFound},
		{"foreign volume", `{"action":"install","module":"imkerei"}`, func(d *fakeDocker) {
			d.objects = map[string]string{kindVolume + " " + Volume("imkerei"): ""}
		}, CodeForeignObject},
		{"not running", `{"action":"install","module":"imkerei"}`, func(d *fakeDocker) { d.psState = "restarting" }, CodeStartTimeout},
		{"up fails", `{"action":"install","module":"imkerei"}`, func(d *fakeDocker) { d.upErr = errors.New("compose up " + secret) }, CodeFailed},
		{"not installed", `{"action":"remove","module":"imkerei","purge":false}`, nil, CodeNotInstalled},
		{"down fails", `{"action":"remove","module":"imkerei","purge":true,"confirm":"imkerei"}`, func(d *fakeDocker) {
			d.downErr = errors.New("compose down " + secret)
		}, CodeFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newFake()
			if tc.setup != nil {
				tc.setup(d)
			}
			// A short wait: "not running" ends after the 30 s of install otherwise.
			dir := filepath.Join(privateDir(t), "state")
			s := startServeEnv(t, d, dir, Env{WaitTimeout: 100 * time.Millisecond, PollInterval: 10 * time.Millisecond},
				"--catalog", pinnedCatalogDir(t, imkerei(t)))
			j := s.startJob(t, s.bind(t, tc.body))
			got, raw := s.waitJob(t, j.ID)
			if got.State != JobFailed || got.Code != tc.code {
				t.Fatalf("job %+v, want code %s", got, tc.code)
			}
			if strings.ContainsAny(raw, "/ ") || strings.Contains(raw, "Cannot") || strings.Contains(raw, "permission") || strings.Contains(raw, "manifest") {
				t.Fatalf("answer shows an error text or path: %s", raw)
			}
			res := s.stop()
			if !strings.Contains(res.stderr, "job failed") || !strings.Contains(res.stderr, "code="+tc.code) {
				t.Fatalf("log: %s", res.stderr)
			}
			assertNoLock(t, dir)
		})
	}
}

// Only the module's own image can be a missing version; a missing
// PostgreSQL image is a problem of the supervisor, not of the catalog.
func TestServeJobPostgresPullStaysPullFailed(t *testing.T) {
	d := newFake()
	d.pullErrs = map[string]error{postgresPullRef: errors.New("Error response from daemon: manifest unknown: manifest unknown")}
	s := startServe(t, d, filepath.Join(privateDir(t), "state"), newClock().now, "--catalog", pinnedCatalogDir(t, imkereiPG(t)))
	j := s.startJob(t, s.bind(t, `{"action":"install","module":"imkerei"}`))
	got, raw := s.waitJob(t, j.ID)
	if got.State != JobFailed || got.Code != CodePullFailed || strings.Contains(raw, "manifest") {
		t.Fatalf("job %+v: %s", got, raw)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if !slices.Contains(d.pulls, postgresPullRef) {
		t.Fatalf("pulls %v", d.pulls)
	}
}

func TestServeJobInterrupted(t *testing.T) {
	d := newFake()
	d.pullStarted, d.pullRelease = make(chan struct{}, 1), make(chan struct{})
	s, dir := serveWithCatalog(t, d)
	s.startJob(t, s.bind(t, `{"action":"install","module":"imkerei"}`))
	<-d.pullStarted
	res := s.stop()
	if res.code != 0 || !strings.Contains(res.stderr, "code="+CodeInterrupted) {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	assertNoLock(t, dir)
	if exists(filepath.Join(dir, "modules", "imkerei", "state.json")) {
		t.Fatal("interrupted install wrote state.json")
	}
}

func TestServeKeepsTenJobs(t *testing.T) {
	s, _ := serveWithCatalog(t, newFake())
	var ids []string
	for range maxJobs + 2 {
		j := s.startJob(t, `{"action":"remove","module":"imkerei","purge":false}`)
		s.waitJob(t, j.ID)
		ids = append(ids, j.ID)
	}
	jobs, _ := s.jobs(t)
	if len(jobs) != maxJobs {
		t.Fatalf("%d jobs", len(jobs))
	}
	for i, j := range jobs {
		if j.ID != ids[len(ids)-1-i] || j.Code != CodeNotInstalled {
			t.Fatalf("job %d: %+v", i, j)
		}
	}
}

func TestServeAllowUnverifiedPeerOnlyWithoutPeerCheck(t *testing.T) {
	if !peerCheck {
		t.Skip("this system cannot tell the peer")
	}
	r := runServe(t, "--socket", filepath.Join(socketDir(t), "s.sock"), "--dir", privateDir(t), "--allow-unverified-peer")
	if r.code != 2 || !strings.Contains(r.stderr, "SO_PEERCRED") {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
}

// start, stop and backup run the same work as the CLI, through the same
// one-job rule, and report the codes of the CLI's refusals.
func TestServeModuleJobs(t *testing.T) {
	d := newFake()
	s, dir := serveWithCatalog(t, d)
	j := s.startJob(t, s.bind(t, `{"action":"install","module":"imkerei"}`))
	if done, _ := s.waitJob(t, j.ID); done.State != JobSucceeded {
		t.Fatalf("install: %+v", done)
	}

	j = s.startJob(t, `{"action":"stop","module":"imkerei"}`)
	if j.Action != ActionStop || j.Module != "imkerei" || j.All || j.Purge {
		t.Fatalf("stop job: %+v", j)
	}
	if done, _ := s.waitJob(t, j.ID); done.State != JobSucceeded {
		t.Fatalf("stop: %+v", done)
	}
	compose := filepath.Join(dir, "modules", "imkerei", "compose.json")
	d.mu.Lock()
	stopped := slices.Contains(d.calls, "stop vos-imkerei "+compose)
	ups := d.ups
	d.mu.Unlock()
	if !stopped {
		t.Fatalf("no compose stop: %v", d.calls)
	}

	j = s.startJob(t, `{"action":"start","module":"imkerei"}`)
	if done, _ := s.waitJob(t, j.ID); done.State != JobSucceeded {
		t.Fatalf("start: %+v", done)
	}
	d.mu.Lock()
	if d.ups != ups+1 {
		t.Errorf("start did not run compose up: %d, before %d", d.ups, ups)
	}
	d.mu.Unlock()
	assertNoLock(t, dir)

	for _, tc := range []struct {
		name, body string
		setup      func(t *testing.T)
		code       string
	}{
		{"stop of a module not installed", `{"action":"stop","module":"kasse"}`, nil, CodeNotInstalled},
		{"start of a module not installed", `{"action":"start","module":"kasse"}`, nil, CodeNotInstalled},
		{"start amid an update", `{"action":"start","module":"imkerei"}`, func(t *testing.T) {
			if err := writeUpdateMarker(dir, updateMarker{ID: "imkerei", From: "1", To: "2", StartedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Remove(updateMarkerPath(dir, "imkerei")) })
		}, CodeUpdating},
		{"stop while the CLI runs", `{"action":"stop","module":"imkerei"}`, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, "lock"), []byte("1\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Remove(filepath.Join(dir, "lock")) })
		}, CodeLocked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.setup != nil {
				tc.setup(t)
			}
			j := s.startJob(t, tc.body)
			if done, _ := s.waitJob(t, j.ID); done.State != JobFailed || done.Code != tc.code {
				t.Fatalf("%+v, want code %s", done, tc.code)
			}
		})
	}
	if res := s.stop(); res.stdout != "" {
		t.Fatalf("serve wrote to stdout: %q", res.stdout)
	}
}

// A backup job takes the defaults of backup create: the backup directory
// of VOS_BACKUP_DIR and the recipients file of serve. It prints no path,
// and refuses a module amid an update with updating.
func TestJobBackup(t *testing.T) {
	e := newBackupEnv(t, imkerei(t))
	var stdout lockedBuffer
	// Each backup a minute later: the file names hold the second.
	var mu sync.Mutex
	at := time.Now()
	now := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		at = at.Add(time.Minute)
		return at
	}
	env := Env{Docker: e.d, Stdout: &stdout, Stderr: io.Discard, Now: now,
		Getenv: func(k string) string {
			if k == "VOS_BACKUP_DIR" {
				return e.out
			}
			return ""
		}}
	var logs lockedBuffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	h := &jobsHandler{runner: &jobRunner{base: context.Background(), now: time.Now, log: log}, dir: e.dir, recipients: e.recipients, env: env, log: log}
	run := func(t *testing.T, body string) Job {
		t.Helper()
		rec := httptest.NewRecorder()
		h.create(rec, httptest.NewRequest(http.MethodPost, JobsPath, strings.NewReader(body)))
		if rec.Code != http.StatusAccepted {
			t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
		}
		h.runner.wait()
		jobs := h.runner.list()
		return jobs[0]
	}
	if j := run(t, `{"action":"backup","module":"imkerei"}`); j.State != JobSucceeded || j.Module != "imkerei" || j.All {
		t.Fatalf("backup: %+v", j)
	}
	if j := run(t, `{"action":"backup","all":true}`); j.State != JobSucceeded || j.Module != "" || !j.All {
		t.Fatalf("backup all: %+v\n%s", j, logs.String())
	}
	files, err := filepath.Glob(filepath.Join(e.out, "vereinos-module-imkerei-*.age"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no backup in %s: %v", e.out, err)
	}
	if j := run(t, `{"action":"backup","module":"kasse"}`); j.State != JobFailed || j.Code != CodeNotInstalled {
		t.Fatalf("backup of a module not installed: %+v", j)
	}
	if err := writeUpdateMarker(e.dir, updateMarker{ID: "imkerei", From: "1", To: "2", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if j := run(t, `{"action":"backup","module":"imkerei"}`); j.State != JobFailed || j.Code != CodeUpdating {
		t.Fatalf("backup amid an update: %+v", j)
	}
	if stdout.String() != "" {
		t.Fatalf("a job wrote to stdout: %q", stdout.String())
	}
}

// A backup without a key pair fails as a job with no_recipients; the CLI
// keeps exit 2 and its keygen hint.
func TestBackupNoRecipients(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		missing, all  bool
	}{
		{"missing file", "", true, false},
		{"empty file", "", false, false},
		{"only comments", "# board\n\n", false, false},
		{"missing file, all modules", "", true, true},
		{"empty file, all modules", "", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newBackupEnv(t, imkerei(t))
			recipients := filepath.Join(t.TempDir(), "recipients.txt")
			if !tc.missing {
				if err := os.WriteFile(recipients, []byte(tc.content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			log := slog.New(slog.NewTextHandler(io.Discard, nil))
			env := Env{Docker: e.d, Stdout: io.Discard, Stderr: io.Discard, Now: time.Now, Getenv: func(string) string { return "" }}
			ctx := context.Background()
			err := createBackups(ctx, env, log, e.dir, "imkerei", tc.all, backupOptions{outDir: e.out, keepDays: backup.DefaultKeepDays, recipients: recipients})
			if code := jobCode(ctx, err); code != CodeNoRecipients {
				t.Fatalf("code %s, want %s: %v", code, CodeNoRecipients, err)
			}
			args := []string{"backup", "create", "imkerei"}
			if tc.all {
				args = []string{"backup", "create", "--all"}
			}
			r := runMain(t, e.d, append(args, "--dir", e.dir, "--out-dir", e.out, "--recipients", recipients)...)
			if r.code != exitUsage || !strings.Contains(r.stderr, "vos-core backup keygen") {
				t.Fatalf("exit %d, want %d with keygen hint: %s", r.code, exitUsage, r.stderr)
			}
		})
	}
}

// A recipients file the supervisor may not read fails the job with
// recipients_unreadable, not as a server error.
func TestBackupRecipientsUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	e := newBackupEnv(t, imkerei(t))
	recipients := filepath.Join(t.TempDir(), "recipients.txt")
	if _, _, err := backup.Keygen(recipients, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(recipients, 0o200); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	env := Env{Docker: e.d, Stdout: io.Discard, Stderr: io.Discard, Now: time.Now, Getenv: func(string) string { return "" }}
	ctx := context.Background()
	for _, all := range []bool{false, true} {
		err := createBackups(ctx, env, log, e.dir, "imkerei", all, backupOptions{outDir: e.out, keepDays: backup.DefaultKeepDays, recipients: recipients})
		if code := jobCode(ctx, err); code != CodeRecipientsUnreadable {
			t.Fatalf("all=%v: code %s, want %s: %v", all, code, CodeRecipientsUnreadable, err)
		}
	}
}

func TestJobTimeouts(t *testing.T) {
	for _, tc := range []struct {
		job  Job
		want time.Duration
	}{
		{Job{Action: ActionBackup, All: true}, 60 * time.Minute},
		{Job{Action: ActionBackup, Module: "imkerei"}, 15 * time.Minute},
		{Job{Action: ActionStart, Module: "imkerei"}, 15 * time.Minute},
		{Job{Action: ActionStop, Module: "imkerei"}, 15 * time.Minute},
		{Job{Action: ActionInstall, Module: "imkerei"}, 15 * time.Minute},
		{Job{Action: ActionRemove, Module: "imkerei"}, 15 * time.Minute},
		{Job{Action: ActionUpdate, Module: "imkerei"}, 60 * time.Minute},
	} {
		jr := &jobRunner{base: context.Background(), now: time.Now, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
		var left time.Duration
		start := time.Now()
		if _, err := jr.start(tc.job, func(ctx context.Context, _ string) error {
			deadline, _ := ctx.Deadline()
			left = deadline.Sub(start)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		jr.wait()
		if left < tc.want-time.Minute || left > tc.want+time.Second {
			t.Errorf("%+v: deadline in %v, want %v", tc.job, left, tc.want)
		}
	}
}
