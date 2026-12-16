package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
)

const kasseRepo = "ghcr.io/vereinos/vereinos-kasse"

// transportEnv has module imkerei (without database) and module kasse
// (sqlite) installed in version 2026.10.0, a catalog with both in
// newVersion pinned to otherDigest, and a jobs handler like serve's.
type transportEnv struct {
	dir, out, recipients, catalog string
	d                             *fakeDocker
	h                             *jobsHandler
	logs                          *lockedBuffer
	ev                            *updateEvents
}

func newTransportEnv(t *testing.T, imkereiRaw []byte) *transportEnv {
	t.Helper()
	e := &transportEnv{dir: privateDir(t), out: privateDir(t), d: newFake(), logs: &lockedBuffer{}, ev: &updateEvents{}}
	kasseRaw := withID(t, "kasse")
	e.d.image.RepoDigests = []string{imkereiRepo + "@" + testDigest, kasseRepo + "@" + testDigest}
	for _, raw := range [][]byte{imkereiRaw, kasseRaw} {
		if r := runMain(t, e.d, "install", "--manifest", writeManifest(t, raw), "--dir", e.dir); r.code != 0 {
			t.Fatalf("install: %d %s", r.code, r.stderr)
		}
	}
	e.recipients = filepath.Join(t.TempDir(), "recipients.txt")
	if _, _, err := backup.Keygen(e.recipients, time.Now()); err != nil {
		t.Fatal(err)
	}
	e.catalog = catalogDir(t, withVersion(imkereiRaw, newVersion), withVersion(kasseRaw, newVersion))
	for _, id := range []string{"imkerei", "kasse"} {
		addPin(t, e.catalog, id, pinJSON(newVersion, otherDigest))
	}
	e.d.seq, e.d.pulls, e.d.execs, e.d.upFiles = nil, nil, nil, nil
	e.d.image.RepoDigests = []string{imkereiRepo + "@" + otherDigest, kasseRepo + "@" + otherDigest}
	e.d.afterUp = func() {
		// Called with the lock of the fake held.
		if n := len(e.d.upFiles); n > 0 {
			e.ev.add("up " + strings.TrimPrefix(strings.Fields(e.d.upFiles[n-1])[0], "vos-"))
		}
	}
	e.d.copyFrom = func(_ context.Context, w io.Writer) error {
		e.ev.add("backup")
		_, err := w.Write(defaultVolumeTar)
		return err
	}
	// Each backup a minute later: the file names hold the second.
	var mu sync.Mutex
	at := time.Now()
	now := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		at = at.Add(time.Minute)
		return at
	}
	env := Env{Docker: e.d, Stdout: io.Discard, Stderr: io.Discard, Now: now,
		WaitTimeout: 200 * time.Millisecond, PollInterval: 10 * time.Millisecond, SettleTime: 20 * time.Millisecond,
		Getenv: func(k string) string {
			if k == "VOS_BACKUP_DIR" {
				return e.out
			}
			return ""
		}}
	log := slog.New(slog.NewTextHandler(e.logs, nil))
	e.h = &jobsHandler{runner: &jobRunner{base: context.Background(), now: time.Now, log: log}, dir: e.dir, catalog: catalogSource{dir: e.catalog},
		recipients: e.recipients, env: env, log: log}
	return e
}

// run posts body, waits for the job and returns it.
func (e *transportEnv) run(t *testing.T, body string) Job {
	t.Helper()
	rec := httptest.NewRecorder()
	e.h.create(rec, httptest.NewRequest(http.MethodPost, JobsPath, strings.NewReader(body)))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
	}
	var res struct{ Job Job }
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Job.Action != ActionTransport || res.Job.State != JobRunning || len(res.Job.Steps) == 0 || res.Job.Steps[0].State != StepPending {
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

func (e *transportEnv) version(t *testing.T, id string) string {
	t.Helper()
	st, err := readState(moduleDir(e.dir, id))
	if err != nil || st == nil {
		t.Fatalf("state of %s: %+v %v", id, st, err)
	}
	return st.Version
}

const bothUpdates = `{"action":"transport","updates":[{"module":"imkerei","version":"2026.11.0"},{"module":"kasse","version":"2026.11.0"}]}`

func TestTransportJobSucceeds(t *testing.T) {
	e := newTransportEnv(t, noDatabase(t))
	j := e.run(t, bothUpdates)
	want := []JobStep{
		{Module: "imkerei", From: "2026.10.0", To: newVersion, State: StepSucceeded},
		{Module: "kasse", From: "2026.10.0", To: newVersion, State: StepSucceeded},
	}
	if j.State != JobSucceeded || j.Code != "" || !slices.Equal(j.Steps, want) {
		t.Fatalf("job %+v\n%s", j, e.logs.String())
	}
	// The backup of every module first (kasse has a database, imkerei
	// none), then imkerei, then kasse with its own backup before the update.
	wantEv := []string{"backup", "up imkerei", "backup", "up kasse"}
	if got := e.ev.list(); !slices.Equal(got, wantEv) {
		t.Fatalf("events %q, want %q", got, wantEv)
	}
	if !slices.Equal(e.d.pulls, []string{imkereiRepo + "@" + otherDigest, kasseRepo + "@" + otherDigest}) {
		t.Fatalf("pulls %q", e.d.pulls)
	}
	for _, id := range []string{"imkerei", "kasse"} {
		if v := e.version(t, id); v != newVersion {
			t.Fatalf("%s at %s", id, v)
		}
	}
	if n := len(ageBackups(t, e.out)); n != 2 {
		t.Fatalf("%d backups", n)
	}
	// The timeout covers the backup and both updates.
	if got := timeoutOf(j); got != backupAllTimeout+2*jobTimeout {
		t.Fatalf("timeout %v", got)
	}
}

func TestTransportJobStepFails(t *testing.T) {
	cases := []struct {
		name    string
		imkerei func(t *testing.T) []byte
		// restorePending: imkerei has a database and waits for its restore.
		restorePending bool
		// loseSnapshot leaves the rollback no snapshot to put back.
		loseSnapshot bool
	}{
		{"without database", noDatabase, false, false},
		{"sqlite, back with its data", imkerei, false, false},
		{"sqlite without snapshot", imkerei, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTransportEnv(t, tc.imkerei(t))
			kasseBefore, _ := os.ReadFile(composePath(e.dir, "kasse"))
			e.d.imageStates = map[string]string{imkereiRepo + "@" + otherDigest: "restarting"}
			if tc.loseSnapshot {
				loseSnapshot(e.d, e.dir)
			}
			j := e.run(t, bothUpdates)
			if j.State != JobFailed || j.Code != CodeFailed {
				t.Fatalf("job %+v", j)
			}
			want := []JobStep{
				{Module: "imkerei", From: "2026.10.0", To: newVersion, State: StepFailed, Code: CodeFailed},
				{Module: "kasse", From: "2026.10.0", To: newVersion, State: StepSkipped},
			}
			if !slices.Equal(j.Steps, want) {
				t.Fatalf("steps %+v", j.Steps)
			}
			if v := e.version(t, "imkerei"); v != "2026.10.0" {
				t.Fatalf("imkerei at %s", v)
			}
			mk, err := readUpdateMarker(e.dir, "imkerei")
			if err != nil || (mk != nil && mk.restorePending()) != tc.restorePending || (mk == nil) == tc.restorePending {
				t.Fatalf("mark %+v %v", mk, err)
			}
			if v := e.version(t, "kasse"); v != "2026.10.0" {
				t.Fatalf("kasse at %s", v)
			}
			if after, _ := os.ReadFile(composePath(e.dir, "kasse")); string(after) != string(kasseBefore) {
				t.Fatal("kasse changed")
			}
			if slices.Contains(e.d.pulls, kasseRepo+"@"+otherDigest) {
				t.Fatalf("kasse pulled: %q", e.d.pulls)
			}
		})
	}
}

// Every check runs before any change: a refused transport neither backs
// up nor calls Docker, and no module changes.
func TestTransportJobRefusedBeforeAnyChange(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, e *transportEnv)
		body  string
		code  string
		// failed is the index of the failed step.
		failed int
	}{
		{name: "not installed", body: `{"action":"transport","updates":[{"module":"imkerei","version":"2026.11.0"},{"module":"chat","version":"2026.11.0"}]}`,
			code: CodeNotInstalled, failed: 1},
		{name: "update.json", setup: func(t *testing.T, e *transportEnv) {
			if err := writeUpdateMarker(e.dir, updateMarker{ID: "kasse", From: "2026.10.0", To: newVersion, StartedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}, body: bothUpdates, code: CodeUpdating, failed: 1},
		{name: "restore pending", setup: func(t *testing.T, e *transportEnv) {
			if err := writeUpdateMarker(e.dir, updateMarker{ID: "imkerei", From: "2026.10.0", To: newVersion, Phase: phaseRestorePending, StartedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}, body: bothUpdates, code: CodeUpdating, failed: 0},
		{name: "catalog has another version", body: `{"action":"transport","updates":[{"module":"imkerei","version":"2026.11.1"}]}`,
			code: CodeCatalogDiffers, failed: 0},
		{name: "not in the catalog", setup: func(t *testing.T, e *transportEnv) {
			if err := os.RemoveAll(filepath.Join(e.catalog, "kasse")); err != nil {
				t.Fatal(err)
			}
		}, body: bothUpdates, code: CodeCatalogDiffers, failed: 1},
		{name: "not pinned", setup: func(t *testing.T, e *transportEnv) {
			if err := os.Remove(filepath.Join(e.catalog, "kasse", "image.json")); err != nil {
				t.Fatal(err)
			}
		}, body: bothUpdates, code: CodeNotPinned, failed: 1},
		{name: "not newer", setup: func(t *testing.T, e *transportEnv) {
			st, err := readState(moduleDir(e.dir, "kasse"))
			if err != nil {
				t.Fatal(err)
			}
			st.Version = newVersion
			if err := writeState(moduleDir(e.dir, "kasse"), *st); err != nil {
				t.Fatal(err)
			}
		}, body: bothUpdates, code: CodeNotNewer, failed: 1},
		{name: "consent required", setup: func(t *testing.T, e *transportEnv) {
			path := filepath.Join(e.catalog, "kasse", "module.json")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			changed := strings.Replace(string(raw), `"egress": false`, `"egress": true`, 1)
			if changed == string(raw) {
				t.Fatal("no egress in the manifest")
			}
			if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
				t.Fatal(err)
			}
		}, body: bothUpdates, code: CodeConsentRequired, failed: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTransportEnv(t, noDatabase(t))
			if tc.setup != nil {
				tc.setup(t, e)
			}
			j := e.run(t, tc.body)
			if j.State != JobFailed || j.Code != tc.code {
				t.Fatalf("job %+v, want code %s\n%s", j, tc.code, e.logs.String())
			}
			for i, s := range j.Steps {
				want := StepSkipped
				if i == tc.failed {
					want = StepFailed
				}
				if s.State != want || (i == tc.failed) != (s.Code == tc.code) {
					t.Fatalf("step %d %+v, steps %+v", i, s, j.Steps)
				}
			}
			if len(e.d.seq) != 0 || len(e.d.pulls) != 0 || len(e.d.execs) != 0 || len(ageBackups(t, e.out)) != 0 {
				t.Fatalf("changed: seq %q pulls %q execs %q", e.d.seq, e.d.pulls, e.d.execs)
			}
			for _, id := range []string{"imkerei", "kasse"} {
				if _, err := os.Lstat(previousDir(e.dir, id)); err == nil {
					t.Fatalf("%s has previous/", id)
				}
			}
		})
	}
}

// The catalog may change between the check of a transport step and its
// update: updateModule then refuses instead of installing another version.
func TestUpdateModuleCatalogChanged(t *testing.T) {
	e := newTransportEnv(t, noDatabase(t))
	st, err := readState(moduleDir(e.dir, "imkerei"))
	if err != nil || st == nil {
		t.Fatalf("state %+v %v", st, err)
	}
	o := updateOptions{catalog: catalogSource{dir: e.catalog}, recipients: e.recipients, version: "2026.11.1"}
	err = updateModule(context.Background(), e.h.env, e.h.log, e.dir, o.catalog, st, o)
	if code := jobCode(context.Background(), err); code != CodeCatalogDiffers {
		t.Fatalf("code %q, err %v", code, err)
	}
	if len(e.d.seq) != 0 || len(e.d.pulls) != 0 || e.version(t, "imkerei") != "2026.10.0" {
		t.Fatalf("changed: seq %q pulls %q", e.d.seq, e.d.pulls)
	}
	if _, err := os.Lstat(previousDir(e.dir, "imkerei")); err == nil {
		t.Fatal("imkerei has previous/")
	}
}

func TestTransportJobBackupFails(t *testing.T) {
	e := newTransportEnv(t, noDatabase(t))
	e.h.recipients = filepath.Join(t.TempDir(), "missing.txt")
	j := e.run(t, bothUpdates)
	if j.State != JobFailed || j.Code != CodeNoRecipients {
		t.Fatalf("job %+v", j)
	}
	for _, s := range j.Steps {
		if s.State != StepSkipped || s.Code != "" || s.From != "2026.10.0" {
			t.Fatalf("steps %+v", j.Steps)
		}
	}
	if len(e.d.pulls) != 0 || len(e.d.upFiles) != 0 {
		t.Fatalf("docker called: %q %q", e.d.pulls, e.d.upFiles)
	}
	for _, id := range []string{"imkerei", "kasse"} {
		if v := e.version(t, id); v != "2026.10.0" {
			t.Fatalf("%s at %s", id, v)
		}
	}

	// The backup itself fails: nothing is updated either.
	e = newTransportEnv(t, noDatabase(t))
	e.d.copyFrom = func(context.Context, io.Writer) error { return fmt.Errorf("docker cp: no space left") }
	j = e.run(t, bothUpdates)
	if j.State != JobFailed || j.Code != CodeFailed || len(e.d.pulls) != 0 {
		t.Fatalf("job %+v, pulls %q", j, e.d.pulls)
	}
	for _, id := range []string{"imkerei", "kasse"} {
		if v := e.version(t, id); v != "2026.10.0" {
			t.Fatalf("%s at %s", id, v)
		}
	}
}

func TestServeTransportRefused(t *testing.T) {
	update := func(id, v string) string { return `{"module":"` + id + `","version":"` + v + `"}` }
	many := make([]string, 33)
	for i := range many {
		many[i] = update(fmt.Sprintf("m%02d-%s", i, strings.Repeat("x", 28)), "2026.11.0")
	}
	big := `{"action":"transport","updates":[` + strings.Join(many[:32], ",") + `]}`
	if len(big) <= maxJobBody {
		t.Fatalf("32 updates take only %d bytes", len(big))
	}
	d := newFake()
	s, _ := serveWithCatalog(t, d)
	for _, tc := range []struct {
		name, body string
		status     int
		code       string
	}{
		{"no updates", `{"action":"transport","updates":[]}`, http.StatusBadRequest, "invalid_request"},
		{"updates missing", `{"action":"transport"}`, http.StatusBadRequest, "invalid_request"},
		{"updates null", `{"action":"transport","updates":null}`, http.StatusBadRequest, "invalid_request"},
		{"33 updates", `{"action":"transport","updates":[` + strings.Join(many, ",") + `]}`, http.StatusBadRequest, "invalid_request"},
		{"twice the same module", `{"action":"transport","updates":[` + update("imkerei", "2026.11.0") + "," + update("imkerei", "2026.11.1") + `]}`, http.StatusBadRequest, "invalid_request"},
		{"invalid module", `{"action":"transport","updates":[` + update("../x", "2026.11.0") + `]}`, http.StatusBadRequest, "invalid_module"},
		{"the core", `{"action":"transport","updates":[` + update("core", "2026.11.0") + `]}`, http.StatusBadRequest, "invalid_module"},
		{"invalid version", `{"action":"transport","updates":[` + update("imkerei", "2026.11.0; rm -rf /") + `]}`, http.StatusBadRequest, "invalid_version"},
		{"tag as version", `{"action":"transport","updates":[` + update("imkerei", "latest") + `]}`, http.StatusBadRequest, "invalid_version"},
		{"unknown field of an update", `{"action":"transport","updates":[{"module":"imkerei","version":"2026.11.0","digest":"sha256:00"}]}`, http.StatusBadRequest, "invalid_request"},
		{"unknown field", `{"action":"transport","updates":[` + update("imkerei", "2026.11.0") + `],"image":"evil"}`, http.StatusBadRequest, "invalid_request"},
		{"with a module", `{"action":"transport","module":"imkerei","updates":[` + update("imkerei", "2026.11.0") + `]}`, http.StatusBadRequest, "invalid_request"},
		{"with all", `{"action":"transport","all":true,"updates":[` + update("imkerei", "2026.11.0") + `]}`, http.StatusBadRequest, "invalid_request"},
		{"updates for another action", `{"action":"start","module":"imkerei","updates":[` + update("imkerei", "2026.11.0") + `]}`, http.StatusBadRequest, "invalid_request"},
		{"large body of another action", `{"action":"stop","module":"imkerei","confirm":"` + strings.Repeat("x", maxJobBody) + `"}`, http.StatusRequestEntityTooLarge, "too_large"},
		{"too large", `{"action":"transport","updates":[` + strings.Repeat(update("imkerei", "2026.11.0")+",", 300) + `]}`, http.StatusRequestEntityTooLarge, "too_large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, out := s.post(t, JobsPath, tc.body)
			if code != tc.status || !strings.Contains(string(out), `"`+tc.code+`"`) {
				t.Fatalf("%d %s, want %d %s", code, out, tc.status, tc.code)
			}
		})
	}
	// 32 updates are fine; they fail in the check, nothing is installed.
	j := s.startJob(t, big)
	if len(j.Steps) != 32 {
		t.Fatalf("steps %+v", j.Steps)
	}
	if done, _ := s.waitJob(t, j.ID); done.State != JobFailed || done.Code != CodeNotInstalled || done.Steps[0].Code != CodeNotInstalled {
		t.Fatalf("job %+v", done)
	}
}

func TestServeTransportBusy(t *testing.T) {
	d := newFake()
	d.pullStarted, d.pullRelease = make(chan struct{}, 1), make(chan struct{})
	s, _ := serveWithCatalog(t, d)
	j := s.startJob(t, s.bind(t, `{"action":"install","module":"imkerei"}`))
	<-d.pullStarted
	code, out := s.post(t, JobsPath, `{"action":"transport","updates":[{"module":"imkerei","version":"2026.11.0"}]}`)
	close(d.pullRelease)
	if code != http.StatusConflict || !strings.Contains(string(out), `"busy"`) {
		t.Fatalf("%d %s", code, out)
	}
	s.waitJob(t, j.ID)
}
