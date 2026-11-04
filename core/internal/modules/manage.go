package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// Endpoints for access.ModulesManage below Prefix.
const (
	CatalogPath = Prefix + "/catalog"
	JobsPath    = Prefix + "/jobs"
)

// Audit actions of the jobs. The target is "module/<id>".
const (
	ActionInstallRequested = "module.install_requested"
	ActionRemoveRequested  = "module.remove_requested"
	ActionJobStarted       = "module.job_started"
	ActionJobFinished      = "module.job_finished"
)

// maxManageBody limits the body of install and remove.
const maxManageBody = 1 << 10

// maxPending bounds the jobs the core waits for; older ones are dropped.
const maxPending = 64

// pendingJobs are jobs this core started whose end it has not recorded
// yet. They live in memory only: after a restart of the core only their
// module.job_finished entry is missing.
type pendingJobs struct {
	mu   sync.Mutex
	jobs []pendingJob // oldest first
}

// pendingJob remembers who asked for the job: job_finished names them.
// rekeyed: the core stored a new client secret for the job. superseded:
// the supervisor accepted a newer job for the module; it runs one job at
// a time, so this one has ended, and cleaning up after it would undo the
// newer one. added is when the core took the job, after it dropped the
// route of a removed module.
type pendingJob struct {
	id, module, action, requestedBy string
	rekeyed, superseded             bool
	added                           time.Time
}

func (p *pendingJobs) add(j pendingJob) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.jobs = append(p.jobs, j)
	if len(p.jobs) > maxPending {
		p.jobs = p.jobs[len(p.jobs)-maxPending:]
	}
}

// supersede marks the jobs of module superseded: the supervisor just
// accepted a newer one.
func (p *pendingJobs) supersede(module string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.jobs {
		if p.jobs[i].module == module {
			p.jobs[i].superseded = true
		}
	}
}

// take removes job id and reports whether it was pending, so two
// requests never record the same end.
func (p *pendingJobs) take(id string) (pendingJob, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, j := range p.jobs {
		if j.id == id {
			p.jobs = append(p.jobs[:i:i], p.jobs[i+1:]...)
			return j, true
		}
	}
	return pendingJob{}, false
}

// manage runs next only for a principal with access.ModulesManage and,
// with fresh, a freshly confirmed session; both before the body is read.
func (h *handler) manage(fresh bool, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := h.auth.Authorize(r, access.ModulesManage)
		switch {
		case err == nil:
		case errors.Is(err, access.ErrForbidden):
			writeError(w, http.StatusForbidden, "forbidden")
			return
		case errors.Is(err, access.ErrUnauthenticated):
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		default:
			h.log.ErrorContext(r.Context(), "modules api: authorization failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
			return
		}
		if fresh && !p.Fresh {
			writeError(w, http.StatusForbidden, "reauth_required")
			return
		}
		next(w, r, p)
	}
}

// supervisor returns the supervisor, or answers 503 supervisor_off.
func (h *handler) supervisor(w http.ResponseWriter) Supervisor {
	if h.opts.Supervisor == nil {
		writeError(w, http.StatusServiceUnavailable, "supervisor_off")
	}
	return h.opts.Supervisor
}

func (h *handler) unavailable(w http.ResponseWriter, r *http.Request, what string, err error) {
	h.log.WarnContext(r.Context(), "modules api: "+what+" failed", "err", err)
	writeError(w, http.StatusServiceUnavailable, "supervisor_unavailable")
}

type catalogJSON struct {
	ID          string            `json:"id"`
	Name        map[string]string `json:"name"`
	Version     string            `json:"version"`
	Database    string            `json:"database"`
	Egress      bool              `json:"egress"`
	Ingress     bool              `json:"ingress"`
	Resources   catalogResources  `json:"resources"`
	Permissions []string          `json:"permissions"`
	Installed   bool              `json:"installed"`
}

type catalogResources struct {
	MemoryMB int     `json:"memory_mb"`
	CPU      float64 `json:"cpu"`
}

func (h *handler) catalog(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	sup := h.supervisor(w)
	if sup == nil {
		return
	}
	mods, err := sup.Catalog(r.Context())
	if err != nil {
		h.unavailable(w, r, "reading the catalog", err)
		return
	}
	out := make([]catalogJSON, 0, len(mods))
	for _, m := range mods {
		out = append(out, catalogJSON{ID: m.ID, Name: m.Name, Version: m.Version, Database: m.Database, Egress: m.Egress,
			Ingress: m.Ingress, Resources: catalogResources{MemoryMB: m.MemoryMB, CPU: m.CPU}, Permissions: m.Permissions, Installed: m.Installed})
	}
	writeJSON(w, http.StatusOK, struct {
		Modules []catalogJSON `json:"modules"`
	}{out})
}

type jobJSON struct {
	ID         string  `json:"id"`
	Action     string  `json:"action"`
	Module     string  `json:"module"`
	Purge      bool    `json:"purge"`
	State      string  `json:"state"`
	Code       string  `json:"code"`
	StartedAt  string  `json:"started_at"`
	FinishedAt *string `json:"finished_at"`
}

func toJobJSON(j Job) jobJSON {
	out := jobJSON{ID: j.ID, Action: j.Action, Module: j.Module, Purge: j.Purge, State: j.State, Code: j.Code,
		StartedAt: j.StartedAt.UTC().Format(time.RFC3339)}
	if j.FinishedAt != nil {
		f := j.FinishedAt.UTC().Format(time.RFC3339)
		out.FinishedAt = &f
	}
	return out
}

// jobs lists the jobs of the supervisor and records the end of each job
// this core started, once.
func (h *handler) jobs(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	sup := h.supervisor(w)
	if sup == nil {
		return
	}
	jobs, err := sup.Jobs(r.Context())
	if err != nil {
		h.unavailable(w, r, "reading the jobs", err)
		return
	}
	out := make([]jobJSON, 0, len(jobs))
	for _, j := range jobs {
		if j.State != JobRunning {
			h.recordEnd(r, j)
		}
		out = append(out, toJobJSON(j))
	}
	writeJSON(w, http.StatusOK, struct {
		Jobs []jobJSON `json:"jobs"`
	}{out})
}

func (h *handler) recordEnd(r *http.Request, j Job) {
	p, ok := h.pending.take(j.ID)
	if !ok || p.module != j.Module || p.action != j.Action {
		if ok {
			h.log.WarnContext(r.Context(), "modules api: the supervisor reports another job under a known ID", "job", j.ID)
		}
		return
	}
	details := map[string]string{"job": j.ID, "action": j.Action, "result": j.State, "code": j.Code, "purge": strconv.FormatBool(j.Purge),
		"reported_by": audit.ActorSystem}
	if _, err := h.opts.Audit.Append(r.Context(), audit.Entry{Actor: p.actor(), Action: ActionJobFinished,
		Target: audit.Target{Type: "module", ID: j.Module}, Details: details}); err != nil {
		h.log.ErrorContext(r.Context(), "modules api: recording the end of a job failed; trying again on the next request", "job", j.ID, "err", err)
		h.pending.add(p)
		return
	}
	if j.Action == ActionInstall && j.State == JobFailed && !p.superseded && h.opts.Provisioner != nil {
		h.cleanUpFailedInstall(context.WithoutCancel(r.Context()), j, p)
	}
	// Even a superseded job has deleted the data once it succeeded.
	if j.Action == ActionRemove && j.Purge && j.State == JobSucceeded && j.FinishedAt != nil && h.opts.Purged != nil {
		// A job that ends before the core drops the route, or a supervisor
		// clock behind ours, would report a time before the route went
		// away; the data is gone either way, so the later time counts.
		finished := *j.FinishedAt
		if p.added.After(finished) {
			finished = p.added
		}
		if err := h.opts.Purged(context.WithoutCancel(r.Context()), j.Module, finished); err != nil {
			h.log.ErrorContext(r.Context(), "modules api: closing the erasures of a purged module failed; they wait until the module is installed again", "module", j.Module, "err", err)
		}
	}
}

// cleanUpFailedInstall removes client and address of a module whose
// install failed. A module the supervisor still runs (an earlier install
// of the same version) keeps them only if the job left its client as it
// was: after a new secret nobody knows whether the module got it, so the
// overview says "not set up" and "Set up" makes a new one. Without an
// answer of the supervisor an unchanged client stays until the next
// install or remove of the module.
func (h *handler) cleanUpFailedInstall(ctx context.Context, j Job, p pendingJob) {
	if !p.rekeyed {
		mods, err := h.opts.Supervisor.Modules(ctx)
		if err != nil {
			h.log.WarnContext(ctx, "modules api: a failed install left sign-in and address of the module; the next install or remove cleans them up", "module", j.Module, "err", err)
			return
		}
		if slices.ContainsFunc(mods, func(s Status) bool { return s.ID == j.Module }) {
			return
		}
	}
	details := map[string]string{"job": j.ID, "reported_by": audit.ActorSystem}
	if err := h.opts.Provisioner.Unregister(ctx, p.actor(), j.Module, details); err != nil {
		h.log.ErrorContext(ctx, "modules api: removing sign-in and address after a failed install failed; the next install or remove cleans them up", "module", j.Module, "err", err)
	}
}

// actor is the account that asked for the job. What the core records
// after the supervisor did the work carries it, with reported_by=system:
// so an access request (Art. 15 GDPR) of the account finds the end of
// its job.
func (p pendingJob) actor() audit.Actor { return audit.Actor{Type: audit.ActorUser, ID: p.requestedBy} }

func (h *handler) install(w http.ResponseWriter, r *http.Request, p access.Principal) {
	id := r.PathValue("id")
	if !manifest.ValidID(id) {
		writeError(w, http.StatusBadRequest, "invalid_module")
		return
	}
	body, ok := readManageBody(w, r)
	if !ok {
		return
	}
	if len(bytes.TrimSpace(body)) != 0 {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	h.start(w, r, p, JobRequest{Action: ActionInstall, Module: id})
}

func (h *handler) remove(w http.ResponseWriter, r *http.Request, p access.Principal) {
	id := r.PathValue("id")
	if !manifest.ValidID(id) {
		writeError(w, http.StatusBadRequest, "invalid_module")
		return
	}
	body, ok := readManageBody(w, r)
	if !ok {
		return
	}
	var in struct {
		Purge   *bool  `json:"purge"`
		Confirm string `json:"confirm"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Purge == nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if *in.Purge && in.Confirm != id {
		writeError(w, http.StatusBadRequest, "confirm_mismatch")
		return
	}
	h.start(w, r, p, JobRequest{Action: ActionRemove, Module: id, Purge: *in.Purge, Confirm: in.Confirm})
}

// readManageBody reads at most maxManageBody bytes; ok is false after an
// error answer.
func readManageBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxManageBody))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large")
		} else {
			writeError(w, http.StatusBadRequest, "invalid_request")
		}
		return nil, false
	}
	return body, true
}

// start records the request in the audit log, asks the supervisor for the
// job, records its ID and remembers the job to record its end. Without the
// request entry the supervisor is not called: no job runs unrecorded, and
// one that the supervisor accepted after the client gave up still has it.
func (h *handler) start(w http.ResponseWriter, r *http.Request, p access.Principal, in JobRequest) {
	sup := h.supervisor(w)
	if sup == nil {
		return
	}
	actor := audit.Actor{Type: audit.ActorUser, ID: p.ID}
	target := audit.Target{Type: "module", ID: in.Module}
	purge := strconv.FormatBool(in.Purge)
	action := ActionInstallRequested
	if in.Action == ActionRemove {
		action = ActionRemoveRequested
	}
	seq, err := h.opts.Audit.Append(r.Context(), audit.Entry{Actor: actor, Action: action, Target: target,
		Details: map[string]string{"purge": purge}})
	if err != nil {
		h.log.ErrorContext(r.Context(), "modules api: recording a job request failed; the job was not started", "module", in.Module, "action", in.Action, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	prov := h.opts.Provisioner
	var m *manifest.Manifest
	if in.Action == ActionInstall && prov != nil {
		if m, err = sup.CatalogManifest(r.Context(), in.Module); errors.Is(err, ErrNotInCatalog) {
			writeError(w, http.StatusNotFound, "not_in_catalog")
			return
		} else if err != nil {
			h.unavailable(w, r, "reading the manifest of the module", err)
			return
		}
		if in.SignIn, err = prov.Prepare(r.Context(), m); err != nil {
			h.log.ErrorContext(r.Context(), "modules api: preparing the address of a module failed; the job was not started", "module", in.Module, "err", err)
			h.abort(r, in.Module)
			writeError(w, http.StatusInternalServerError, "internal")
			return
		}
	}
	// From here on the job may run: what the core records and keeps of
	// it follows, even if the client goes away. The client of the
	// supervisor still gives up after its own time limit.
	ctx := context.WithoutCancel(r.Context())
	j, err := sup.StartJob(ctx, in)
	if err != nil && in.SignIn != nil {
		h.abort(r, in.Module)
	}
	switch {
	case errors.Is(err, ErrBusy):
		writeError(w, http.StatusConflict, "busy")
		return
	case errors.Is(err, ErrNotInCatalog):
		writeError(w, http.StatusNotFound, "not_in_catalog")
		return
	case errors.Is(err, ErrConfirmMismatch):
		writeError(w, http.StatusBadRequest, "confirm_mismatch")
		return
	case err != nil:
		h.unavailable(w, r, "starting a job", err)
		return
	}
	// Before anything else: a request for the jobs must not clean up
	// after an older job of the module what this one sets up.
	h.pending.supersede(j.Module)
	// The job runs already: a failed entry is logged, the answer stays 202.
	if _, err := h.opts.Audit.Append(ctx, audit.Entry{Actor: actor, Action: ActionJobStarted, Target: target,
		Details: map[string]string{"job": j.ID, "action": in.Action, "purge": purge, "request": strconv.FormatInt(seq, 10)}}); err != nil {
		h.log.ErrorContext(ctx, "modules api: recording a started job failed", "job", j.ID, "module", in.Module, "action", in.Action, "err", err)
	}
	signInFailed := false
	switch {
	case in.SignIn != nil:
		if err := prov.Register(ctx, actor, m, *in.SignIn); err != nil {
			h.log.ErrorContext(ctx, "modules api: storing sign-in and upstream of a module failed; install it again to set them up", "module", in.Module, "err", err)
			signInFailed = true
			h.abort(r, in.Module)
		}
	case in.Action == ActionRemove && prov != nil:
		if err := prov.Unregister(ctx, actor, in.Module, nil); err != nil {
			h.log.ErrorContext(ctx, "modules api: removing sign-in and address of a module failed", "module", in.Module, "err", err)
		}
	}
	h.pending.add(pendingJob{id: j.ID, module: j.Module, action: j.Action, requestedBy: p.ID,
		rekeyed: in.SignIn != nil && !signInFailed, added: time.Now()})
	h.log.InfoContext(r.Context(), "modules api: job started", "job", j.ID, "module", in.Module, "action", in.Action, "purge", in.Purge)
	writeJSON(w, http.StatusAccepted, struct {
		Job jobJSON `json:"job"`
		// SignInFailed: the module installs, but the core could not store
		// its sign-in; installing it again sets it up.
		SignInFailed bool `json:"sign_in_failed,omitempty"`
	}{toJobJSON(j), signInFailed})
}

// abort drops the address made for module id if nothing uses it.
func (h *handler) abort(r *http.Request, id string) {
	if err := h.opts.Provisioner.Abort(context.WithoutCancel(r.Context()), id); err != nil {
		h.log.ErrorContext(r.Context(), "modules api: deleting an unused module address failed", "module", id, "err", err)
	}
}
