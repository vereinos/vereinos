package supervisor

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"

	"vereinos.org/vereinos/core/internal/backup"
	"vereinos.org/vereinos/core/internal/manifest"
)

// Endpoints of serve besides ModulesPath.
const (
	CatalogPath = "/v1/catalog"
	JobsPath    = "/v1/jobs"
)

// Actions and states of a job.
const (
	ActionInstall = "install"
	ActionRemove  = "remove"
	ActionStart   = "start"
	ActionStop    = "stop"
	ActionBackup  = "backup"
	// ActionTransport updates modules one after the other, after a backup
	// of every module (transport.go).
	ActionTransport = "transport"
	// ActionUpdate updates one module to the version of the catalog the
	// request names, like vos-supervisor update.
	ActionUpdate = "update"
	// ActionRollback takes back the last update of one module: an
	// interrupted one, or a succeeded one within rollbackWindow
	// (rollback.go). The request names the version it goes back to.
	ActionRollback = "rollback"

	JobRunning   = "running"
	JobSucceeded = "succeeded"
	JobFailed    = "failed"
)

const (
	// jobTimeout bounds one job; a pull may take minutes.
	jobTimeout = 15 * time.Minute
	// backupAllTimeout bounds a backup of every module, one after the other.
	backupAllTimeout = 60 * time.Minute
	// maxJobs is how many jobs GET /v1/jobs lists, the newest.
	maxJobs = 10
	// maxJobBody is the largest body POST /v1/jobs takes; maxTransportBody
	// that of a transport, with its list of updates.
	maxJobBody       = 2 << 10
	maxTransportBody = 8 << 10
)

// Job is one install, remove, start, stop, backup, transport or update started
// through POST /v1/jobs. It holds no error message and no path: Code
// tells the kind of failure. A backup of every module has All and no
// Module; a transport has no Module and one entry in Steps per update.
type Job struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	Module string `json:"module"`
	All    bool   `json:"all"`
	Purge  bool   `json:"purge"`
	State  string `json:"state"`
	// Code is one of JobCodes for a failed job, "" otherwise.
	Code       string     `json:"code"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Steps      []JobStep  `json:"steps,omitempty"`
}

// jobWork is the work of job id; it runs under ctx.
type jobWork func(ctx context.Context, id string) error

// jobRunner runs one job at a time and remembers the last maxJobs, in
// memory only.
type jobRunner struct {
	// base ends when serve stops (SIGTERM); a running job is then cancelled.
	base context.Context
	// timeout, if set, bounds every job instead of timeoutOf (tests).
	timeout time.Duration
	now     func() time.Time
	log     *slog.Logger
	// finished runs after every job, e.g. to drop the cached module state.
	finished func()

	mu      sync.Mutex
	running bool
	jobs    []Job // newest first
	wg      sync.WaitGroup
}

var errBusy = errors.New("another job is running")

// start runs work for j in its own goroutine unless a job is running.
func (jr *jobRunner) start(j Job, work jobWork) (Job, error) {
	id, err := newJobID()
	if err != nil {
		return Job{}, err
	}
	jr.mu.Lock()
	defer jr.mu.Unlock()
	if jr.running {
		return Job{}, errBusy
	}
	j.ID, j.State, j.Code, j.StartedAt, j.FinishedAt = id, JobRunning, "", jr.now().UTC().Truncate(time.Second), nil
	jr.running = true
	stored := j
	stored.Steps = slices.Clone(j.Steps)
	jr.jobs = append([]Job{stored}, jr.jobs...)
	if len(jr.jobs) > maxJobs {
		jr.jobs = jr.jobs[:maxJobs]
	}
	jr.wg.Add(1)
	go jr.run(j, work)
	return j, nil
}

// setSteps replaces the steps of job id with a copy of steps.
func (jr *jobRunner) setSteps(id string, steps []JobStep) {
	jr.mu.Lock()
	defer jr.mu.Unlock()
	for i := range jr.jobs {
		if jr.jobs[i].ID == id {
			jr.jobs[i].Steps = slices.Clone(steps)
		}
	}
}

func (jr *jobRunner) run(j Job, work jobWork) {
	defer jr.wg.Done()
	timeout := jr.timeout
	if timeout == 0 {
		timeout = timeoutOf(j)
	}
	ctx, cancel := context.WithTimeout(jr.base, timeout)
	defer cancel()
	jr.log.Info("job started", "job", j.ID, "action", j.Action, "module", j.Module, "all", j.All, "purge", j.Purge)
	err := work(ctx, j.ID)
	state, code := JobSucceeded, ""
	if err != nil {
		state, code = JobFailed, jobCode(ctx, err)
		// The message may name paths: it goes to the log only.
		jr.log.Error("job failed", "job", j.ID, "action", j.Action, "module", j.Module, "all", j.All, "purge", j.Purge, "code", code, "err", err)
	} else {
		jr.log.Info("job succeeded", "job", j.ID, "action", j.Action, "module", j.Module, "all", j.All, "purge", j.Purge)
	}
	if jr.finished != nil {
		jr.finished()
	}
	at := jr.now().UTC().Truncate(time.Second)
	jr.mu.Lock()
	defer jr.mu.Unlock()
	for i := range jr.jobs {
		if jr.jobs[i].ID == j.ID {
			jr.jobs[i].State, jr.jobs[i].Code, jr.jobs[i].FinishedAt = state, code, &at
		}
	}
	jr.running = false
}

// timeoutOf bounds job j: a backup of every module runs one module after
// the other, a transport such a backup and then one update per step. An
// update backs up and pulls one module; that takes no longer than a
// backup of every module.
func timeoutOf(j Job) time.Duration {
	switch {
	case j.Action == ActionTransport:
		return backupAllTimeout + time.Duration(len(j.Steps))*jobTimeout
	case j.Action == ActionBackup && j.All, j.Action == ActionUpdate, j.Action == ActionRollback:
		return backupAllTimeout
	}
	return jobTimeout
}

// list returns the remembered jobs, newest first.
func (jr *jobRunner) list() []Job {
	jr.mu.Lock()
	defer jr.mu.Unlock()
	out := make([]Job, len(jr.jobs))
	copy(out, jr.jobs)
	for i := range out {
		out[i].Steps = slices.Clone(out[i].Steps)
	}
	return out
}

// wait returns when no job runs any more; serve calls it after base ended.
func (jr *jobRunner) wait() { jr.wg.Wait() }

// newJobID returns 16 random bytes, hex-encoded.
func newJobID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// jobRequest is the body of POST /v1/jobs. Purge and Confirm are pointers
// to tell a missing field from false or "". ModuleURL, Issuer and
// ClientSecret come together or not at all, only for install. All is only
// for backup, instead of Module. Updates is only for transport, without
// Module. Version and ManifestSHA256 are required for install and update
// and only there, like Publisher: the catalog entry the administration
// saw and who publishes it. Consent is only for update: what the
// administration agreed the update may change.
type jobRequest struct {
	Action       string  `json:"action"`
	Module       string  `json:"module"`
	All          *bool   `json:"all"`
	Purge        *bool   `json:"purge"`
	Confirm      *string `json:"confirm"`
	ModuleURL    *string `json:"module_url"`
	Issuer       *string `json:"issuer"`
	ClientSecret *string `json:"client_secret"`
	// RelayPort is h of the relay over TCP, only with --dev-relay-ports.
	RelayPort      *int               `json:"relay_port"`
	Updates        *[]TransportUpdate `json:"updates"`
	Version        *string            `json:"version"`
	ManifestSHA256 *string            `json:"manifest_sha256"`
	Publisher      *string            `json:"publisher"`
	Consent        *[]string          `json:"consent"`
	// DataKey is the data key of a module with "data_key": true,
	// base64url; only for install and update. Never logged.
	DataKey *string `json:"data_key"`
}

// dataKey returns the decoded data key, nil without one; decodeJobRequest
// has checked it.
func (in jobRequest) dataKey() []byte {
	if in.DataKey == nil {
		return nil
	}
	k, _ := decodeDataKey(*in.DataKey)
	return k
}

// bound reports whether the request names a version, manifest hash or
// publisher.
func (in jobRequest) bound() bool {
	return in.Version != nil || in.ManifestSHA256 != nil || in.Publisher != nil
}

// matches reports whether catalog entry e is the one the request names.
func (in jobRequest) matches(e catalogEntry) bool {
	return e.m.Version == *in.Version && manifestSHA256(e.raw) == *in.ManifestSHA256 && e.publisherName() == *in.Publisher
}

// signIn returns the sign-in of an install request, nil without one.
func (in jobRequest) signIn() *SignIn {
	if in.ModuleURL == nil {
		return nil
	}
	return &SignIn{ModuleURL: *in.ModuleURL, Issuer: *in.Issuer, ClientSecret: *in.ClientSecret}
}

// jobsHandler answers GET and POST /v1/jobs and GET /v1/catalog.
type jobsHandler struct {
	runner *jobRunner
	// catalog is the module catalog; dir the state directory and
	// ingressDir <ingress_dir> (both absolute).
	catalog         catalogSource
	dir, ingressDir string
	// noPull and allowRootful are what the operator gave serve; a request
	// never sets them.
	noPull, allowRootful bool
	// devRelayPorts is --dev-relay-ports, 0 without.
	devRelayPorts int
	// recipients is the recipients file of backups, the default of
	// backup create.
	recipients string
	env        Env
	log        *slog.Logger
}

func (h *jobsHandler) catalogList(w http.ResponseWriter, _ *http.Request) {
	entries, tooNew := readCatalogAll(h.catalog, h.log)
	mods := catalogModules(entries, h.dir, h.noPull, h.log)
	writeStatusJSON(w, http.StatusOK, struct {
		Modules []CatalogModule `json:"modules"`
		TooNew  []TooNewModule  `json:"too_new"`
	}{mods, tooNew})
}

// catalogEntry answers GET /v1/catalog/{id} with the manifest of module
// id as the catalog holds it (at most maxCatalogFile bytes, no path).
func (h *jobsHandler) catalogEntry(w http.ResponseWriter, id string) {
	if !manifest.ValidID(id) {
		writeStatusError(w, http.StatusNotFound, "not_in_catalog")
		return
	}
	entry, ok := h.servedEntry(id)
	if !ok {
		writeStatusError(w, http.StatusNotFound, "not_in_catalog")
		return
	}
	// Written by hand: an encoder would compact the manifest, and
	// manifest_sha256 is over the bytes the core reads here.
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	body := append([]byte(`{"manifest":`), servedManifest(entry.raw)...)
	_, _ = w.Write(append(body, "}\n"...))
}

func (h *jobsHandler) list(w http.ResponseWriter, _ *http.Request) {
	writeStatusJSON(w, http.StatusOK, struct {
		Jobs []Job `json:"jobs"`
	}{h.runner.list()})
}

func (h *jobsHandler) create(w http.ResponseWriter, r *http.Request) {
	in, status, code := decodeJobRequest(w, r)
	if code != "" {
		writeStatusError(w, status, code)
		return
	}
	j := Job{Action: in.Action, Module: in.Module, All: in.All != nil && *in.All}
	var work jobWork
	switch in.Action {
	case ActionInstall:
		entry, ok := h.boundEntry(w, in)
		if !ok {
			return
		}
		signIn := in.signIn()
		// Sign-in needs a surface: the module opens at module_url. The
		// port of a relay over TCP comes from the range of serve only.
		if (signIn != nil && entry.m.Ingress == nil) || !checkRelayPort(h.devRelayPorts, entry.m.Ingress != nil, in.RelayPort) ||
			(in.DataKey != nil && !entry.m.DataKey) {
			writeStatusError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		opts := installOptions{manifest: entry.path, noPull: h.noPull, allowRootful: h.allowRootful, dir: h.dir,
			ingressDir: h.ingressDir, signIn: signIn, fromCatalog: true, imagePin: entry.pin, dataKey: in.dataKey()}
		if p := entry.publisherName(); p != catalogPublisher {
			opts.publisher = p
		}
		if in.RelayPort != nil {
			opts.relayPort = *in.RelayPort
		}
		work = func(ctx context.Context, _ string) error {
			return installFromManifest(ctx, h.env, h.log, entry.raw, opts)
		}
	case ActionRemove:
		j.Purge = *in.Purge
		id, purge := in.Module, j.Purge
		work = func(ctx context.Context, _ string) error {
			return removeModule(ctx, h.env, h.log, h.dir, h.ingressDir, id, purge)
		}
	case ActionStart:
		id := in.Module
		work = func(ctx context.Context, _ string) error {
			_, err := startInstalled(ctx, h.env, h.log, h.dir, id)
			return err
		}
	case ActionStop:
		id := in.Module
		work = func(ctx context.Context, _ string) error { return stopInstalled(ctx, h.env, h.log, h.dir, id) }
	case ActionBackup:
		id, all := in.Module, j.All
		// The defaults of backup create; a job has no options.
		work = func(ctx context.Context, _ string) error {
			return createBackups(ctx, h.env, h.log, h.dir, id, all, backupOptions{keepDays: backup.DefaultKeepDays, recipients: h.recipients})
		}
	case ActionUpdate:
		entry, ok := h.boundEntry(w, in)
		if !ok {
			return
		}
		if in.DataKey != nil && !entry.m.DataKey {
			writeStatusError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		o := updateOptions{catalog: h.catalog, recipients: h.recipients, noPull: h.noPull, allowRootful: h.allowRootful,
			version: *in.Version, manifestSHA256: *in.ManifestSHA256, dataKey: in.dataKey()}
		if in.Consent != nil {
			o.consent = slices.Clone(*in.Consent)
		}
		id := in.Module
		work = func(ctx context.Context, _ string) error { return updateJob(ctx, h.env, h.log, h.dir, id, o) }
	case ActionRollback:
		id, version := in.Module, *in.Version
		// Checked again under the lock; this answers at once.
		rb := rollbackStatus(h.dir, id, h.env.Now())
		switch {
		case rb == nil:
			writeStatusError(w, http.StatusConflict, CodeNoRollback)
			return
		case rb.Version != version:
			h.log.Warn("job refused: the rollback goes back to another version", "module", id, "version", version, "rollback_version", rb.Version)
			writeStatusError(w, http.StatusConflict, CodeRollbackDiffers)
			return
		}
		work = func(ctx context.Context, _ string) error { return rollbackJob(ctx, h.env, h.log, h.dir, id, version) }
	case ActionTransport:
		t := &transport{env: h.env, log: h.log, dir: h.dir, catalog: h.catalog, recipients: h.recipients,
			noPull: h.noPull, allowRootful: h.allowRootful, updates: *in.Updates}
		j.Steps = t.initialSteps()
		work = func(ctx context.Context, id string) error {
			return t.run(ctx, func(steps []JobStep) { h.runner.setSteps(id, steps) })
		}
	}
	started, err := h.runner.start(j, work)
	switch {
	case errors.Is(err, errBusy):
		writeStatusError(w, http.StatusConflict, "busy")
		return
	case err != nil:
		h.log.Error("starting a job failed", "err", err)
		writeStatusError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeStatusJSON(w, http.StatusAccepted, struct {
		Job Job `json:"job"`
	}{started})
}

// servedEntry is the catalog entry of module id as serve offers it
// (servedOnSocket). With a state.json that cannot be read, only an entry
// of vereinos is offered, as readCatalog does.
func (h *jobsHandler) servedEntry(id string) (catalogEntry, bool) {
	entry, ok := findCatalog(readCatalog(h.catalog, h.log), id)
	if !ok {
		return catalogEntry{}, false
	}
	st, err := readState(moduleDir(h.dir, id))
	if err != nil {
		return entry, entry.publisherName() == catalogPublisher
	}
	if !servedOnSocket(entry, st) {
		return catalogEntry{}, false
	}
	return entry, true
}

// boundEntry returns the catalog entry of an install or update request
// if it is still the version, manifest and publisher the request names;
// otherwise it answers 404 not_in_catalog or 409 catalog_differs.
func (h *jobsHandler) boundEntry(w http.ResponseWriter, in jobRequest) (catalogEntry, bool) {
	entry, ok := h.servedEntry(in.Module)
	switch {
	case !ok:
		writeStatusError(w, http.StatusNotFound, "not_in_catalog")
		return catalogEntry{}, false
	case !in.matches(entry):
		h.log.Warn("job refused: the catalog differs from the request", "module", in.Module, "action", in.Action,
			"version", *in.Version, "manifest_sha256", *in.ManifestSHA256, "publisher", *in.Publisher)
		writeStatusError(w, http.StatusConflict, "catalog_differs")
		return catalogEntry{}, false
	}
	return entry, true
}

// updateJob is the work of an update job: like vos-supervisor update
// without flags, for the version and manifest of the request.
func updateJob(ctx context.Context, env Env, log *slog.Logger, dir, id string, o updateOptions) (err error) {
	st, unlock, err := lockInstalled(dir, id, true)
	if err != nil {
		return err
	}
	defer releaseLock(unlock, &err)
	return updateModule(ctx, env, log, dir, o.catalog, st, o)
}

// rollbackJob is the work of a rollback job: like vos-supervisor update
// --rollback (--yes), bound to version.
func rollbackJob(ctx context.Context, env Env, log *slog.Logger, dir, id, version string) (err error) {
	exists, unlock, err := lockModule(dir, id)
	if err != nil {
		return err
	}
	defer releaseLock(unlock, &err)
	if !exists {
		return withCode(CodeNotInstalled, usagef("module %s is not installed", id))
	}
	return rollbackModule(ctx, env, log, dir, id, version, true)
}

// previousManifest answers GET /v1/modules/{id}/previous with the
// manifest of the version a rollback of module id goes back to
// (previous/module.json, at most maxCatalogFile bytes), only while it
// has a way back; otherwise 404 no_rollback.
func (h *jobsHandler) previousManifest(w http.ResponseWriter, id string) {
	if !manifest.ValidID(id) || rollbackStatus(h.dir, id, h.env.Now()) == nil {
		writeStatusError(w, http.StatusNotFound, CodeNoRollback)
		return
	}
	raw, err := readLimited(filepath.Join(previousDir(h.dir, id), manifestName), maxCatalogFile)
	if err != nil {
		h.log.Error("reading the manifest of the previous version failed", "module", id, "err", err)
		writeStatusError(w, http.StatusInternalServerError, "internal")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	body := append([]byte(`{"manifest":`), servedManifest(raw)...)
	_, _ = w.Write(append(body, "}\n"...))
}

// decodeJobRequest reads and checks the body of POST /v1/jobs; code is ""
// when it is fine.
func decodeJobRequest(w http.ResponseWriter, r *http.Request) (jobRequest, int, string) {
	var in jobRequest
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxTransportBody))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return in, http.StatusRequestEntityTooLarge, "too_large"
		}
		return in, http.StatusBadRequest, "invalid_request"
	}
	// Only a transport, with its list of updates, may be larger.
	if len(body) > maxJobBody {
		var head struct {
			Action string `json:"action"`
		}
		if json.Unmarshal(body, &head) != nil || head.Action != ActionTransport {
			return in, http.StatusRequestEntityTooLarge, "too_large"
		}
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return in, http.StatusBadRequest, "invalid_request"
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return in, http.StatusBadRequest, "invalid_request"
	}
	if !jobActions[in.Action] {
		return in, http.StatusBadRequest, "invalid_action"
	}
	if in.Consent != nil && in.Action != ActionUpdate {
		return in, http.StatusBadRequest, "invalid_request"
	}
	if in.DataKey != nil {
		if _, ok := decodeDataKey(*in.DataKey); !ok || (in.Action != ActionInstall && in.Action != ActionUpdate) {
			return in, http.StatusBadRequest, "invalid_request"
		}
	}
	if in.Action == ActionTransport {
		return in, http.StatusBadRequest, checkTransport(in)
	}
	if in.Updates != nil {
		return in, http.StatusBadRequest, "invalid_request"
	}
	if in.Action == ActionStart || in.Action == ActionStop || in.Action == ActionBackup {
		status, code := checkModuleAction(in)
		return in, status, code
	}
	if in.Action == ActionUpdate {
		return in, http.StatusBadRequest, checkUpdate(in)
	}
	if in.Action == ActionRollback {
		return in, http.StatusBadRequest, checkRollback(in)
	}
	switch {
	case in.Action == ActionInstall && !validBinding(in):
		return in, http.StatusBadRequest, "invalid_request"
	case in.Action != ActionInstall && in.bound():
		return in, http.StatusBadRequest, "invalid_request"
	}
	switch {
	case !manifest.ValidID(in.Module):
		return in, http.StatusBadRequest, "invalid_module"
	case in.All != nil:
		return in, http.StatusBadRequest, "invalid_request"
	case in.Action == ActionInstall && (in.Purge != nil || in.Confirm != nil):
		return in, http.StatusBadRequest, "invalid_request"
	case in.Action != ActionInstall && in.RelayPort != nil:
		return in, http.StatusBadRequest, "invalid_request"
	// A missing purge must not silently mean "keep the data".
	case in.Action == ActionRemove && in.Purge == nil:
		return in, http.StatusBadRequest, "invalid_request"
	case in.Purge != nil && *in.Purge && (in.Confirm == nil || *in.Confirm != in.Module):
		return in, http.StatusBadRequest, "confirm_mismatch"
	}
	n := 0
	for _, f := range []*string{in.ModuleURL, in.Issuer, in.ClientSecret} {
		if f != nil {
			n++
		}
	}
	switch {
	case n == 0:
	case n != 3, in.Action != ActionInstall, !checkSignIn(in.Module, *in.signIn()):
		return in, http.StatusBadRequest, "invalid_request"
	}
	return in, 0, ""
}

// jobActions are the actions of POST /v1/jobs.
var jobActions = map[string]bool{ActionInstall: true, ActionRemove: true, ActionStart: true, ActionStop: true, ActionBackup: true,
	ActionTransport: true, ActionUpdate: true, ActionRollback: true}

// manifestHashPattern is the shape of manifestSHA256.
var manifestHashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// validBinding reports whether the request has a version YYYY.M.N, a
// manifest hash of the right shape and vereinos or a publisher name.
func validBinding(in jobRequest) bool {
	if in.Version == nil || in.ManifestSHA256 == nil || in.Publisher == nil || len(*in.Version) > 32 {
		return false
	}
	if p := *in.Publisher; p != catalogPublisher && !validPublisher(p) {
		return false
	}
	_, err := parseVersion(*in.Version)
	return err == nil && manifestHashPattern.MatchString(*in.ManifestSHA256)
}

// checkUpdate checks an update request: a module, its version, manifest
// hash and publisher, the consent if any, nothing else. It returns the error code, "" if fine.
func checkUpdate(in jobRequest) string {
	switch {
	case in.All != nil || in.Purge != nil || in.Confirm != nil || in.ModuleURL != nil || in.Issuer != nil || in.ClientSecret != nil || in.RelayPort != nil:
		return "invalid_request"
	case !manifest.ValidID(in.Module):
		return "invalid_module"
	case !validBinding(in), in.Consent != nil && !validConsent(*in.Consent):
		return "invalid_request"
	}
	return ""
}

// checkRollback checks a rollback request: a module and the version it
// goes back to, nothing else. It returns the error code, "" if fine.
func checkRollback(in jobRequest) string {
	switch {
	case in.All != nil || in.Purge != nil || in.Confirm != nil || in.ModuleURL != nil || in.Issuer != nil || in.ClientSecret != nil ||
		in.RelayPort != nil || in.ManifestSHA256 != nil || in.Publisher != nil || in.Consent != nil || in.DataKey != nil:
		return "invalid_request"
	case !manifest.ValidID(in.Module):
		return "invalid_module"
	case in.Version == nil || len(*in.Version) > 32:
		return "invalid_request"
	}
	if _, err := parseVersion(*in.Version); err != nil {
		return "invalid_request"
	}
	return ""
}

// consentKinds are what an update may change with the consent of the
// administration (consentChanges without the database, which no update
// changes).
var consentKinds = []string{"browser_origins", "egress", "image", "ingress", "permissions", "provides"}

// validConsent reports whether cs holds only consentKinds, each once.
func validConsent(cs []string) bool {
	seen := map[string]bool{}
	for _, c := range cs {
		if !slices.Contains(consentKinds, c) || seen[c] {
			return false
		}
		seen[c] = true
	}
	return true
}

// checkModuleAction checks a start, stop or backup request; they take a
// module, or for backup "all":true instead, and nothing else. It returns
// the status of the error answer, 0 if fine.
func checkModuleAction(in jobRequest) (int, string) {
	if in.Purge != nil || in.Confirm != nil || in.ModuleURL != nil || in.Issuer != nil || in.ClientSecret != nil || in.RelayPort != nil || in.bound() {
		return http.StatusBadRequest, "invalid_request"
	}
	if in.All != nil {
		if in.Action != ActionBackup || !*in.All || in.Module != "" {
			return http.StatusBadRequest, "invalid_request"
		}
		return 0, ""
	}
	if in.Module == "" {
		return http.StatusBadRequest, "invalid_request"
	}
	if !manifest.ValidID(in.Module) {
		return http.StatusBadRequest, "invalid_module"
	}
	return 0, ""
}

func writeStatusJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
